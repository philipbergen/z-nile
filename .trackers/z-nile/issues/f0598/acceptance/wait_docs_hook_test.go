package f0598_acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func repoRootAC3(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		if _, err := os.Stat(filepath.Join(root, "z-nile", "go", "go.mod")); err == nil {
			return root
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate repo root from %s", wd)
	return ""
}

func readFileAC3(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func sectionBodyAC3(t *testing.T, text, heading string) string {
	t.Helper()
	needle := "\n" + heading + "\n"
	idx := strings.Index(text, needle)
	if idx < 0 {
		t.Fatalf("missing heading %q", heading)
	}
	after := idx + len(needle)
	rest := text[after:]
	if next := strings.Index(rest, "\n## "); next >= 0 {
		return rest[:next]
	}
	return rest
}

func assertAllAC3(t *testing.T, where, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s missing %q", where, n)
		}
	}
}

func assertNoneAC3(t *testing.T, where, text string, forbidden ...string) {
	t.Helper()
	for _, f := range forbidden {
		if strings.Contains(text, f) {
			t.Errorf("%s must not contain %q", where, f)
		}
	}
}

func runGuardBashAC3(t *testing.T, znBin, repoRoot string, payload map[string]any) (string, string, int) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, znBin, "guard-bash")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "ZN_CHECKOUT="+repoRoot, "ZN_LIVE=off")
	cmd.Stdin = bytes.NewReader(raw)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run guard-bash: %v", err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func TestAC3_DocsAndPreToolUseHookCompatibility(t *testing.T) {
	root := repoRootAC3(t)

	// 1. AGENTS.md **Approval monitor on wait:** replaces inline bash loop with ./zn approve --wait
	agents := readFileAC3(t, root, "AGENTS.md")
	mark := strings.Index(agents, "**Approval monitor on wait:**")
	if mark < 0 {
		t.Fatalf("AGENTS.md missing **Approval monitor on wait:** paragraph")
	}
	para := agents[mark:]
	if end := strings.Index(para, "\n\n"); end >= 0 {
		para = para[:end]
	}
	assertAllAC3(t, "AGENTS.md approval monitor", para,
		"./zn approve <id>",
		"./zn approve --wait",
		"--time 7200",
		"--deadline",
		"129600",
		"exit 124",
		"exit 3",
		"60",
		"ZN_DISPATCH=1",
		"run_in_background: true",
		"timeout: 7200000",
		"schedule",
		"Monitor",
		"z-nile/skills/zz-rules/SKILL.md",
		"## Approval monitor on wait",
	)
	assertNoneAC3(t, "AGENTS.md approval monitor", para, "20 seconds", "sleep 20", "bash -c")

	// 2. zz-rules/SKILL.md ordering, canonical ./zn approve --wait command, lists, and preserved c0369 row
	rules := readFileAC3(t, root, "z-nile/skills/zz-rules/SKILL.md")
	matAt := strings.Index(rules, "\n## Autonomy Matrix\n")
	monAt := strings.Index(rules, "\n## Approval monitor on wait\n")
	hdAt := strings.Index(rules, "\n## Headless (under `./zn dispatch`)\n")
	lsAt := strings.Index(rules, "\n## Lessons\n")
	if !(matAt >= 0 && monAt > matAt && hdAt > monAt && lsAt > hdAt) {
		t.Fatalf("zz-rules section ordering broken: mat=%d mon=%d hd=%d ls=%d", matAt, monAt, hdAt, lsAt)
	}
	sec := sectionBodyAC3(t, rules, "## Approval monitor on wait")
	bashRe := regexp.MustCompile("(?s)```bash\\n(.*?)\\n```")
	m := bashRe.FindStringSubmatch(sec)
	if m == nil {
		t.Fatalf("zz-rules ## Approval monitor on wait missing fenced ```bash command")
	}
	cmdText := strings.TrimSpace(m[1])
	expectedCmd := `./zn approve --wait --time 7200 --deadline "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]`
	if cmdText != expectedCmd {
		t.Errorf("canonical wait command =\n  %q\nwant:\n  %q", cmdText, expectedCmd)
	}
	assertAllAC3(t, "zz-rules ## Approval monitor on wait", sec,
		"7200 seconds",
		"129600 seconds (36 hours)",
		"`timeout: 7200000`",
		"`approval monitor: until <epoch>`",
		"at most 18 arms",
		"exit `124`",
		"exit `3`",
		"exit `2`",
		"ZN_DISPATCH=1",
		"prep-",
		"./zn worktree",
		"main checkout",
		"run_in_background",
		"WaitMsBeforeAsync",
		"Monitor",
		"schedule",
		"60",
	)
	assertNoneAC3(t, "zz-rules ## Approval monitor on wait", sec, "bash -c '", "sleep 20")

	// Main-checkout command list and Other commands mention approve --wait; c0369 approve table row preserved
	otherSec := sectionBodyAC3(t, rules, "## Other commands")
	assertAllAC3(t, "zz-rules ## Other commands", otherSec, "./zn approve --wait")
	wtSec := sectionBodyAC3(t, rules, "## Worktrees")
	assertAllAC3(t, "zz-rules ## Worktrees", wtSec, "approve --wait")
	assertAllAC3(t, "zz-rules c0369 approve row", rules,
		`| approve | `+"`./zn approve <issue-id> [--check\\|--publish]`"+` | one command, with a terminal on stdin, and not while `+"`ZN_DISPATCH`"+` is set.`,
	)

	// 3. Native Go guard-bash accepts the exact documented command and refuses forbidden forms
	baseCache := filepath.Join(root, "z-nile", ".cache")
	if err := os.MkdirAll(baseCache, 0o755); err != nil {
		t.Fatal(err)
	}
	tmpDir, err := os.MkdirTemp(baseCache, "f0598-ac3-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmpDir) })

	znBin := filepath.Join(tmpDir, "zn-bin")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", znBin, "./cmd/zn")
	build.Dir = filepath.Join(root, "z-nile", "go")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn failed (%v):\n%s", err, string(out))
	}

	concrete := strings.Replace(cmdText, "<id1> [<id2> ...]", "f0598 c0599", 1)

	// Claude Code background Bash
	_, stderr, code := runGuardBashAC3(t, znBin, root, map[string]any{
		"tool_name":  "Bash",
		"cwd":        root,
		"tool_input": map[string]any{"command": concrete, "run_in_background": true},
	})
	if code != 0 {
		t.Errorf("Claude background Bash refused canonical wait command (%d): %s", code, stderr)
	}

	// Antigravity background run_command
	stdout, stderr, code := runGuardBashAC3(t, znBin, root, map[string]any{
		"hookEventName": "PreToolUse",
		"cwd":           root,
		"toolCall": map[string]any{
			"args": map[string]any{
				"CommandLine":       concrete,
				"WaitMsBeforeAsync": 500,
			},
		},
	})
	if code != 0 || strings.Contains(stdout, `"deny"`) {
		t.Errorf("Antigravity background run_command refused canonical wait command (code=%d stdout=%q stderr=%q)", code, stdout, stderr)
	}

	// Claude Code Monitor
	_, stderr, code = runGuardBashAC3(t, znBin, root, map[string]any{
		"tool_name":  "Monitor",
		"cwd":        root,
		"tool_input": map[string]any{"command": concrete},
	})
	if code != 0 {
		t.Errorf("Claude Monitor refused canonical wait command (%d): %s", code, stderr)
	}

	// Negative checks: --wait combined with --publish or --apply, bare approve, and bare while loop stay refused
	for _, tc := range []struct {
		name string
		cmd  string
	}{
		{"wait plus publish", "./zn approve --wait --publish --time 10 f0598"},
		{"wait plus apply", "./zn approve --wait --apply R0010 --time 10 f0598"},
		{"bare approve", "./zn approve f0598"},
		{"bare while loop", "while true; do sleep 20; done"},
	} {
		_, _, rc := runGuardBashAC3(t, znBin, root, map[string]any{
			"tool_name":  "Bash",
			"cwd":        root,
			"tool_input": map[string]any{"command": tc.cmd, "run_in_background": true},
		})
		if rc != 2 {
			t.Errorf("%s: guard-bash exited %d, want 2 (refused)", tc.name, rc)
		}
	}
}
