// f0742 AC3: modelstep strips deprecated thinking.type (between_tools, disabled) from
// CLAUDE_CODE_EXTRA_BODY on claude-cli only without altering other values or runtimes,
// and claude-cli Argv emits no deprecated thinking.type flags.
// SEQUESTERED: check.sh overlays this into internal/modelstep.
package modelstep

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestF0742AC3_ThinkingSanitize(t *testing.T) {
	t.Parallel()

	adapter, err := Get("claude-cli")
	if err != nil {
		t.Fatalf("Get(claude-cli): %v", err)
	}
	argv := strings.Join(adapter.Argv(Request{Prompt: "hi", Model: "claude-sonnet-5-6", Effort: "medium", Session: "s1"}), " ")
	for _, banned := range []string{"--thinking", "thinking.type", "between_tools", "disabled"} {
		if strings.Contains(argv, banned) {
			t.Fatalf("claude-cli argv contains deprecated %q: %s", banned, argv)
		}
	}

	cleaned, changed := SanitizeClaudeExtraBody(`{"thinking":{"type":"disabled"},"keep":"yes"}`)
	if !changed {
		t.Fatal("expected disabled thinking.type to be stripped")
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(cleaned), &decoded); err != nil {
		t.Fatalf("cleaned JSON invalid: %v (%q)", err, cleaned)
	}
	if _, hasThinking := decoded["thinking"]; hasThinking || decoded["keep"] != "yes" {
		t.Fatalf("unexpected cleaned extra body: %q", cleaned)
	}

	if empty, ch := SanitizeClaudeExtraBody(`{"thinking":{"type":"between_tools","budget_tokens":1024}}`); !ch || empty != "" {
		t.Fatalf("between_tools-only body = (%q, %v), want (\"\", true)", empty, ch)
	}

	if keep, ch := SanitizeClaudeExtraBody(`{"thinking":{"type":"adaptive"},"a":1}`); ch || keep != `{"thinking":{"type":"adaptive"},"a":1}` {
		t.Fatalf("adaptive thinking body mutated: (%q, %v)", keep, ch)
	}

	// Verify Run applies SanitizeClaudeEnv to claude-cli child process without mutating caller slice.
	out := filepath.Join(t.TempDir(), "env.txt")
	binDir := fakeCLI(t, "claude", "printf '%s' \"${CLAUDE_CODE_EXTRA_BODY-UNSET}\" > "+out+"\necho '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"ok\"}'\n")
	callerEnv := []string{"HOME=" + t.TempDir(), "PATH=" + binDir + ":/usr/bin:/bin", `CLAUDE_CODE_EXTRA_BODY={"thinking":{"type":"between_tools"}}`}
	res := Run(context.Background(), RunRequest{
		Argv:         adapter.Argv(Request{Prompt: "hi", Model: "claude-sonnet-5-6", Effort: "medium", Session: "s2"}),
		Program:      filepath.Join(binDir, "claude"),
		Cwd:          t.TempDir(),
		Env:          callerEnv,
		Adapter:      adapter,
		Cap:          1000,
		StallSeconds: 30,
		ToolSeconds:  30,
		StateDir:     t.TempDir(),
	})
	if res.Outcome != "ok" {
		t.Fatalf("Run failed: %+v", res)
	}
	got, _ := os.ReadFile(out)
	if string(got) != "UNSET" {
		t.Fatalf("claude child still received CLAUDE_CODE_EXTRA_BODY=%q, want UNSET", string(got))
	}
	if !strings.Contains(callerEnv[2], "between_tools") {
		t.Fatal("Run mutated caller's env slice")
	}

	// Verify non-claude-cli runtime (grok-cli) passes CLAUDE_CODE_EXTRA_BODY through untouched.
	grokAdapter, err := Get("grok-cli")
	if err != nil {
		t.Fatalf("Get(grok-cli): %v", err)
	}
	grokOut := filepath.Join(t.TempDir(), "grok-env.txt")
	grokBinDir := fakeCLI(t, "grok", "printf '%s' \"${CLAUDE_CODE_EXTRA_BODY-UNSET}\" > "+grokOut+"\necho '{\"type\":\"end\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}'\n")
	rawExtra := `{"thinking":{"type":"between_tools"}}`
	grokEnv := []string{"HOME=" + t.TempDir(), "PATH=" + grokBinDir + ":/usr/bin:/bin", "CLAUDE_CODE_EXTRA_BODY=" + rawExtra}
	grokRes := Run(context.Background(), RunRequest{
		Argv:         grokAdapter.Argv(Request{Prompt: "hi", Model: "grok-4.7", Cwd: t.TempDir(), Session: "s3"}),
		Program:      filepath.Join(grokBinDir, "grok"),
		Cwd:          t.TempDir(),
		Env:          grokEnv,
		Adapter:      grokAdapter,
		Cap:          1000,
		StallSeconds: 30,
		ToolSeconds:  30,
		StateDir:     t.TempDir(),
	})
	if grokRes.Outcome != "ok" {
		t.Fatalf("grok Run failed: %+v", grokRes)
	}
	grokGot, _ := os.ReadFile(grokOut)
	if string(grokGot) != rawExtra {
		t.Fatalf("grok-cli modified CLAUDE_CODE_EXTRA_BODY: got %q, want %q", string(grokGot), rawExtra)
	}
}
