package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func makePreEditRepo(t *testing.T) (mainDir, wtDir, stageDir string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mainDir = filepath.Join(base, "main")
	wtDir = filepath.Join(mainDir, ".worktree", "R0010")
	stageDir = filepath.Join(mainDir, ".cache", "plumbing", "d0738")
	env = gittest.Env(t)
	gittest.Run(t, base, env, "init", "-q", "-b", "main", mainDir)
	if err := os.WriteFile(filepath.Join(mainDir, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, mainDir, env, "add", "-A")
	gittest.Run(t, mainDir, env, "commit", "-q", "-m", "seed")
	gittest.Run(t, mainDir, env, "worktree", "add", "-q", "-b", "R0010/1/d0001", wtDir, "HEAD")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return mainDir, wtDir, stageDir, env
}

func runPreEditCall(t *testing.T, env []string, cwd, payload string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := RunWith(context.Background(), guardutil.Env{
		RelCwd:  cwd,
		Environ: env,
		Stdin:   strings.NewReader(payload),
		Stdout:  &out,
		Stderr:  &errb,
	}, []string{"pre-edit"}, Deps{})
	return code, out.String(), errb.String()
}

func TestPreEditRoutingAndFormats(t *testing.T) {
	t.Parallel()
	mainDir, wtDir, stageDir, baseEnv := makePreEditRepo(t)
	escape := filepath.Join(mainDir, ".cache", "escape")
	if err := os.Symlink(mainDir, escape); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(mainDir, ".cache", "dangling-new")
	if err := os.Symlink(filepath.Join(mainDir, "new.md"), dangling); err != nil {
		t.Fatal(err)
	}
	loopA := filepath.Join(mainDir, ".cache", "loop-a")
	loopB := filepath.Join(mainDir, ".cache", "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}
	fxRepo := filepath.Join(mainDir, ".cache", "fx")
	if err := os.MkdirAll(fxRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, fxRepo, baseEnv, "init", "-q", "-b", "main", fxRepo)
	subDir := filepath.Join(mainDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subLink := filepath.Join(mainDir, ".cache", "sublink")
	if err := os.Symlink(subDir, subLink); err != nil {
		t.Fatal(err)
	}

	mustJSON := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	wtEnv := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+wtDir)
	dispEnv := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+mainDir, "ZN_DISPATCH=1", "ZN_STAGE_DIR="+stageDir, "ZN_STAGE_ROOT="+mainDir)
	dispHomeEnv := append(append([]string{}, baseEnv...), "ZN_DISPATCH=1", "ZN_DISPATCH_HOME="+filepath.Join(mainDir, ".cache", "dispatch"))
	humanEnv := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+mainDir)

	refused := []struct {
		name    string
		env     []string
		cwd     string
		payload string
		isAgy   bool
	}{
		{"claude Edit main", wtEnv, wtDir, mustJSON(map[string]any{"tool_name": "Edit", "cwd": wtDir, "tool_input": map[string]any{"file_path": filepath.Join(mainDir, "README.md")}}), false},
		{"claude Write relative main", wtEnv, wtDir, mustJSON(map[string]any{"tool_name": "Write", "cwd": wtDir, "tool_input": map[string]any{"file_path": "../../README.md"}}), false},
		{"claude MultiEdit main", wtEnv, wtDir, mustJSON(map[string]any{"tool_name": "MultiEdit", "cwd": wtDir, "tool_input": map[string]any{"file_path": filepath.Join(mainDir, "README.md")}}), false},
		{"claude NotebookEdit main", wtEnv, wtDir, mustJSON(map[string]any{"tool_name": "NotebookEdit", "cwd": wtDir, "tool_input": map[string]any{"notebook_path": filepath.Join(mainDir, "n.ipynb")}}), false},
		{"claude worktree moved to main", wtEnv, mainDir, mustJSON(map[string]any{"tool_name": "Edit", "cwd": mainDir, "tool_input": map[string]any{"file_path": filepath.Join(mainDir, "README.md")}}), false},
		{"agy TargetFile main", wtEnv, wtDir, mustJSON(map[string]any{"hookEventName": "PreToolUse", "cwd": wtDir, "toolCall": map[string]any{"args": map[string]any{"TargetFile": filepath.Join(mainDir, "README.md")}}}), true},
		{"agy filePath symlink escape", wtEnv, wtDir, mustJSON(map[string]any{"hookEventName": "PreToolUse", "cwd": wtDir, "toolCall": map[string]any{"args": map[string]any{"filePath": filepath.Join(escape, "README.md")}}}), true},
		{"agy Path relative main", dispEnv, mainDir, mustJSON(map[string]any{"hookEventName": "PreToolUse", "cwd": mainDir, "toolCall": map[string]any{"args": map[string]any{"Path": "README.md"}}}), true},
		{"claude dangling symlink into main", dispEnv, mainDir, mustJSON(map[string]any{"tool_name": "Write", "cwd": mainDir, "tool_input": map[string]any{"file_path": dangling}}), false},
		{"claude symlink loop fails closed", dispEnv, mainDir, mustJSON(map[string]any{"tool_name": "Write", "cwd": mainDir, "tool_input": map[string]any{"file_path": loopA}}), false},
		{"claude dispatched cwd in fixture repo->main", dispHomeEnv, fxRepo, mustJSON(map[string]any{"tool_name": "Write", "cwd": fxRepo, "tool_input": map[string]any{"file_path": filepath.Join(mainDir, "README.md")}}), false},
		{"claude abs sublink/../README.md bypass", wtEnv, wtDir, mustJSON(map[string]any{"tool_name": "Write", "cwd": wtDir, "tool_input": map[string]any{"file_path": subLink + "/../README.md"}}), false},
		{"claude rel sublink/../README.md bypass", dispEnv, filepath.Join(mainDir, ".cache"), mustJSON(map[string]any{"tool_name": "Write", "cwd": filepath.Join(mainDir, ".cache"), "tool_input": map[string]any{"file_path": "sublink/../README.md"}}), false},
	}
	for _, tc := range refused {
		t.Run("refuse/"+tc.name, func(t *testing.T) {
			t.Parallel()
			code, out, errText := runPreEditCall(t, tc.env, tc.cwd, tc.payload)
			if tc.isAgy {
				if code != 0 || !strings.Contains(out, `"decision":"deny"`) || !strings.Contains(out, "main-checkout") {
					t.Fatalf("expected agy deny, got code=%d out=%q err=%q", code, out, errText)
				}
				return
			}
			if code != 2 || !strings.Contains(errText, "refused by z-nile (main-checkout)") {
				t.Fatalf("expected exit 2 refusal, got code=%d out=%q err=%q", code, out, errText)
			}
		})
	}

	allowed := []struct {
		name    string
		env     []string
		cwd     string
		payload string
	}{
		{"malformed json fails open", wtEnv, wtDir, "{not-json"},
		{"empty payload fails open", wtEnv, wtDir, ""},
		{"no file path fails open", wtEnv, wtDir, mustJSON(map[string]any{"tool_name": "Edit", "cwd": wtDir, "tool_input": map[string]any{}})},
		{"worktree own file", wtEnv, wtDir, mustJSON(map[string]any{"tool_name": "Edit", "cwd": wtDir, "tool_input": map[string]any{"file_path": filepath.Join(wtDir, "README.md")}})},
		{"cache file", dispEnv, mainDir, mustJSON(map[string]any{"tool_name": "Write", "cwd": mainDir, "tool_input": map[string]any{"file_path": filepath.Join(mainDir, ".cache", "note.txt")}})},
		{"stage file", dispEnv, mainDir, mustJSON(map[string]any{"hookEventName": "PreToolUse", "cwd": mainDir, "toolCall": map[string]any{"args": map[string]any{"TargetFile": filepath.Join(stageDir, "doc.md")}}})},
		{"human main checkout", humanEnv, mainDir, mustJSON(map[string]any{"tool_name": "Edit", "cwd": mainDir, "tool_input": map[string]any{"file_path": filepath.Join(mainDir, "README.md")}})},
	}
	for _, tc := range allowed {
		t.Run("allow/"+tc.name, func(t *testing.T) {
			t.Parallel()
			code, out, errText := runPreEditCall(t, tc.env, tc.cwd, tc.payload)
			if code != 0 || out != "" || errText != "" {
				t.Fatalf("expected silent allow, got code=%d out=%q err=%q", code, out, errText)
			}
		})
	}
}
