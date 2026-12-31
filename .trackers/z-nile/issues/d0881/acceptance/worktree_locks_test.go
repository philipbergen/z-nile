package worktree_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/worktree"
	"znile/internal/gittest"
	"znile/internal/gitx"
)

func d0881WithEnv(base []string, overrides ...string) []string {
	skip := make(map[string]bool, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			skip[k] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && skip[k] {
			continue
		}
		out = append(out, kv)
	}
	for _, kv := range overrides {
		if strings.HasSuffix(kv, "=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func d0881ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func d0881InstallGitShim(t *testing.T, baseEnv []string) (shimEnv []string, logFile string) {
	t.Helper()
	shimDir := t.TempDir()
	logFile = filepath.Join(t.TempDir(), "git.log")
	realGit := gitx.PreferRealGit(gittest.RealGit(t))
	script := `#!/usr/bin/env bash
set -euo pipefail
opt="${GIT_OPTIONAL_LOCKS-<UNSET>}"
{
  printf 'OPT=%s\tCWD=%s' "$opt" "$(pwd -P)"
  for a in "$@"; do
    printf '\t%s' "$a"
  done
  printf '\n'
} >> ` + d0881ShellQuote(logFile) + `
exec ` + d0881ShellQuote(realGit) + ` "$@"
`
	if err := os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	pathVal := shimDir
	for _, kv := range baseEnv {
		if pv, ok := strings.CutPrefix(kv, "PATH="); ok {
			pathVal = shimDir + string(os.PathListSeparator) + pv
			break
		}
	}
	return d0881WithEnv(baseEnv, "PATH="+pathVal, "GIT_OPTIONAL_LOCKS=1"), logFile
}

func d0881ReadLog(t *testing.T, logFile string) [][]string {
	t.Helper()
	raw, err := os.ReadFile(logFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

func d0881ArgIndex(args []string, want string) int {
	for i, a := range args {
		if a == want {
			return i
		}
	}
	return -1
}

type d0881IndexStat struct {
	ino     uint64
	modTime time.Time
}

func d0881StatIndex(t *testing.T, wtGitDir string) d0881IndexStat {
	t.Helper()
	p := filepath.Join(wtGitDir, "index")
	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat %s: %v", p, err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("expected *syscall.Stat_t for %s", p)
	}
	return d0881IndexStat{ino: st.Ino, modTime: info.ModTime()}
}

func d0881InitWorktreeFixture(t *testing.T) (repo, wt, wtGitDir string, env []string) {
	t.Helper()
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env = d0881WithEnv(gittest.Env(t), "GIT_OPTIONAL_LOCKS=1")
	gitBin := gitx.PreferRealGit(gittest.RealGit(t))
	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(repo, "init", "-q", "-b", "main")
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/active/R0001/R0001.md", "---\nid: R0001\nslug: demo\nissues: [c0001]\nstatus: active\n---\n")
	write(".trackers/z-nile/issues/active/c0001/c0001.md", "---\nid: c0001\nraft: R0001\nstatus: active\n---\n")
	write("tracked.txt", "clean\n")
	write("stale.txt", "unchanged\n")
	runGit(repo, "add", "-A")
	runGit(repo, "commit", "-qm", "init")

	runGit(repo, "branch", "R0001/1/c0001", "main")
	runGit(repo, "branch", "other", "main")
	wt = filepath.Join(repo, ".worktree", "R0001")
	runGit(repo, "worktree", "add", "-q", wt, "other")
	wtGitDir = runGit(wt, "rev-parse", "--git-dir")
	if !filepath.IsAbs(wtGitDir) {
		wtGitDir = filepath.Join(wt, wtGitDir)
	}
	return repo, wt, wtGitDir, env
}

func d0881BranchOf(t *testing.T, dir string, env []string) string {
	t.Helper()
	cmd := exec.Command(gitx.PreferRealGit(gittest.RealGit(t)), "branch", "--show-current")
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("branch --show-current: %v\n%s", err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func d0881MakeStatCacheStale(t *testing.T, wt string, env []string) {
	t.Helper()
	target := filepath.Join(wt, "stale.txt")
	cmd := exec.Command(gitx.PreferRealGit(gittest.RealGit(t)), "update-index", "--refresh")
	cmd.Dir = wt
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("update-index --refresh: %v\n%s", err, string(out))
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	future := info.ModTime().Add(10 * time.Second)
	if err := os.Chtimes(target, future, future); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
}

func TestD0881AC2_WorktreeNoOptionalLocks(t *testing.T) {
	t.Parallel()

	t.Run("dirty_worktree_no_optional_locks_no_index_refresh_no_switch", func(t *testing.T) {
		t.Parallel()
		repo, wt, wtGitDir, env := d0881InitWorktreeFixture(t)
		shimEnv, logFile := d0881InstallGitShim(t, env)
		d0881MakeStatCacheStale(t, wt, env)
		if err := os.WriteFile(filepath.Join(wt, "tracked.txt"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := d0881StatIndex(t, wtGitDir)

		var out, errBuf bytes.Buffer
		code := worktree.Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: shimEnv, Stdout: &out, Stderr: &errBuf}, []string{"R0001"})
		after := d0881StatIndex(t, wtGitDir)

		if code != 0 {
			t.Fatalf("worktree R0001 failed (%d): %s", code, errBuf.String())
		}
		if got := strings.TrimSpace(out.String()); got != wt {
			t.Fatalf("worktree output = %q, want %q", got, wt)
		}
		if after != before {
			t.Fatalf("worktree R0001 refreshed index on dirty worktree: before=%+v after=%+v", before, after)
		}
		if br := d0881BranchOf(t, wt, env); br != "other" {
			t.Fatalf("dirty worktree unexpectedly switched to %q", br)
		}
		rows := d0881ReadLog(t, logFile)
		sawStatus := false
		for _, row := range rows {
			if len(row) < 3 {
				continue
			}
			args := row[2:]
			if d0881ArgIndex(args, "switch") >= 0 {
				t.Fatalf("dirty worktree unexpectedly invoked git switch: %v", args)
			}
			si := d0881ArgIndex(args, "status")
			if si >= 0 {
				sawStatus = true
				ni := d0881ArgIndex(args, "--no-optional-locks")
				if ni < 0 || ni > si {
					t.Fatalf("zn worktree status call %v missing --no-optional-locks before status", args)
				}
			}
		}
		if !sawStatus {
			t.Fatalf("expected shim to observe git status call, saw %v", rows)
		}
	})

	t.Run("clean_stale_mtime_switches_with_no_optional_locks", func(t *testing.T) {
		t.Parallel()
		repo, wt, _, env := d0881InitWorktreeFixture(t)
		shimEnv, logFile := d0881InstallGitShim(t, env)
		d0881MakeStatCacheStale(t, wt, env)

		var out, errBuf bytes.Buffer
		code := worktree.Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: shimEnv, Stdout: &out, Stderr: &errBuf}, []string{"R0001"})
		if code != 0 {
			t.Fatalf("worktree R0001 failed (%d): %s", code, errBuf.String())
		}
		if br := d0881BranchOf(t, wt, env); br != "R0001/1/c0001" {
			t.Fatalf("clean stale-mtime worktree branch = %q, want R0001/1/c0001", br)
		}
		rows := d0881ReadLog(t, logFile)
		sawStatus := false
		for _, row := range rows {
			if len(row) < 3 {
				continue
			}
			args := row[2:]
			si := d0881ArgIndex(args, "status")
			if si >= 0 {
				sawStatus = true
				ni := d0881ArgIndex(args, "--no-optional-locks")
				if ni < 0 || ni > si {
					t.Fatalf("zn worktree status call %v missing --no-optional-locks before status", args)
				}
			}
		}
		if !sawStatus {
			t.Fatalf("expected shim to observe git status call, saw %v", rows)
		}
	})
}
