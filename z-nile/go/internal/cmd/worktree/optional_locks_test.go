package worktree

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/gitx"
)

func TestWorktreeStatusPassesNoOptionalLocksBeforeStatus(t *testing.T) {
	t.Parallel()

	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	baseEnv := append(slices.Clone(gittest.Env(t)), "GIT_OPTIONAL_LOCKS=1")
	realGit := gitx.PreferRealGit(gittest.RealGit(t))
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command(realGit, args...)
		cmd.Dir = dir
		cmd.Env = baseEnv
		if out, gerr := cmd.CombinedOutput(); gerr != nil {
			t.Fatalf("git %v in %s: %v\n%s", args, dir, gerr, string(out))
		}
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if mkerr := os.MkdirAll(filepath.Dir(full), 0o755); mkerr != nil {
			t.Fatal(mkerr)
		}
		if werr := os.WriteFile(full, []byte(content), 0o644); werr != nil {
			t.Fatal(werr)
		}
	}

	runGit(repo, "init", "-q", "-b", "main")
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/active/R0001/R0001.md", "---\nid: R0001\nslug: demo\nissues: [c0001]\nstatus: active\n---\n")
	write(".trackers/z-nile/issues/active/c0001/c0001.md", "---\nid: c0001\nraft: R0001\nstatus: active\n---\n")
	write("file.txt", "clean\n")
	runGit(repo, "add", "-A")
	runGit(repo, "commit", "-qm", "init")
	runGit(repo, "branch", "R0001/1/c0001", "main")
	runGit(repo, "branch", "other", "main")
	wt := filepath.Join(repo, ".worktree", "R0001")
	runGit(repo, "worktree", "add", "-q", wt, "other")

	// Install a recording git shim on PATH.
	shimDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "git.log")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	script := "#!/usr/bin/env bash\nset -euo pipefail\nprintf '%s\\n' \"$*\" >> " + quote(logPath) + "\nexec " + quote(realGit) + " \"$@\"\n"
	if werr := os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o755); werr != nil {
		t.Fatal(werr)
	}
	shimEnv := make([]string, 0, len(baseEnv)+1)
	for _, kv := range baseEnv {
		if pv, ok := strings.CutPrefix(kv, "PATH="); ok {
			shimEnv = append(shimEnv, "PATH="+shimDir+string(os.PathListSeparator)+pv)
		} else {
			shimEnv = append(shimEnv, kv)
		}
	}

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: shimEnv, Stdout: &out, Stderr: &errBuf}, []string{"R0001"})
	if code != 0 {
		t.Fatalf("worktree R0001 failed (%d): %s", code, errBuf.String())
	}

	rawLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read shim log: %v", err)
	}
	sawStatus := false
	for _, line := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
		fields := strings.Fields(line)
		si := slices.Index(fields, "status")
		if si < 0 {
			continue
		}
		sawStatus = true
		ni := slices.Index(fields, "--no-optional-locks")
		if ni < 0 || ni > si {
			t.Fatalf("git status invocation %q missing --no-optional-locks before status", line)
		}
	}
	if !sawStatus {
		t.Fatalf("expected git status invocation in shim log, got:\n%s", string(rawLog))
	}
}
