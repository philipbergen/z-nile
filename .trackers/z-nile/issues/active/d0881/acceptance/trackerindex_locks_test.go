package trackerindex

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/gitx"
	"znile/internal/stageproof"
)

func d0881BaseEnv() []string {
	var kept []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, p)
	}
	return []string{
		"PATH=" + strings.Join(kept, string(os.PathListSeparator)),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	}
}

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

func d0881RealGit(env []string) string {
	for _, kv := range env {
		if pv, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, d := range filepath.SplitList(pv) {
				cand := filepath.Join(d, "git")
				if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
					return gitx.PreferRealGit(cand)
				}
			}
		}
	}
	return "/usr/bin/git"
}

func d0881InstallGitShim(t *testing.T, baseEnv []string) (shimEnv []string, logFile string) {
	t.Helper()
	shimDir := t.TempDir()
	logFile = filepath.Join(t.TempDir(), "git.log")
	realGit := d0881RealGit(baseEnv)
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
	return d0881WithEnv(baseEnv, "PATH="+pathVal), logFile
}

func d0881ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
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

func d0881InitLinkedWorktree(t *testing.T) (repo, wt, wtGitDir, raftDir, projRoot, mainSHA string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(base, "repo")
	wt = filepath.Join(base, "wt")
	env = d0881BaseEnv()
	gitBin := d0881RealGit(env)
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
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "init", "-q", "-b", "main")
	projRoot = ".trackers/z-nile"
	raftID := "R0020"
	issueID := "c0020"
	raftDir = projRoot + "/rafts/active/" + raftID
	issueDir := projRoot + "/issues/active/" + issueID
	write := func(dir, rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(repo, "tracked.txt", "clean\n")
	write(repo, raftDir+"/"+raftID+".md", "---\nid: "+raftID+"\nissues: ["+issueID+"]\nstatus: active\n---\n")
	write(repo, issueDir+"/"+issueID+".md", "---\nid: "+issueID+"\nraft: "+raftID+"\nstatus: active\n---\n")
	write(repo, raftDir+"/trace.md", "# Trace: "+raftID+"\n")
	write(repo, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	runGit(repo, "add", "-A")
	runGit(repo, "commit", "-qm", "base")
	mainSHA = runGit(repo, "rev-parse", "HEAD")

	runGit(repo, "worktree", "add", "-q", "-b", raftID+"/1/"+issueID, wt, "main")
	wtGitDir = runGit(wt, "rev-parse", "--git-dir")
	if !filepath.IsAbs(wtGitDir) {
		wtGitDir = filepath.Join(wt, wtGitDir)
	}
	lsOut, _, err := gitx.RunEnv(context.Background(), wt, env, nil, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	if err != nil {
		t.Fatalf("ls-tree: %v", err)
	}
	treeHash, err := stageproof.NonApprovalTreeHash(lsOut, raftDir, []string{issueDir})
	if err != nil {
		t.Fatalf("NonApprovalTreeHash: %v", err)
	}
	proof := stageproof.Render(stageproof.Proof{
		Raft: raftID,
		Main: mainSHA,
		Tree: treeHash,
		Gate: stageproof.GateAffected,
		When: "2026-12-31T00:00:00Z",
	})
	write(wt, raftDir+"/"+stageproof.File, proof)
	runGit(wt, "add", raftDir+"/"+stageproof.File)
	runGit(wt, "commit", "-qm", "stage")
	return repo, wt, wtGitDir, raftDir, projRoot, mainSHA, env
}

func d0881MakeStatCacheStale(t *testing.T, wt, wtGitDir string, env []string) {
	t.Helper()
	target := filepath.Join(wt, "tracked.txt")
	cmd := exec.Command(d0881RealGit(env), "update-index", "--refresh")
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
	if _, err := os.Stat(filepath.Join(wtGitDir, "index")); err != nil {
		t.Fatal(err)
	}
}

func TestD0881AC1_TrackerIndexNoOptionalLocks(t *testing.T) {
	t.Parallel()

	t.Run("env_omitted_defaults_and_no_optional_locks", func(t *testing.T) {
		t.Parallel()
		_, wt, wtGitDir, raftDir, projRoot, mainSHA, env := d0881InitLinkedWorktree(t)
		shimEnv, logFile := d0881InstallGitShim(t, env)
		d0881MakeStatCacheStale(t, wt, wtGitDir, env)
		before := d0881StatIndex(t, wtGitDir)

		idx := &Index{cfg: Config{Env: shimEnv}}
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
		after := d0881StatIndex(t, wtGitDir)

		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready, got %+v", st)
		}
		if after != before {
			t.Fatalf("evalWorktreeStaged refreshed worktree index (acquired index.lock): before=%+v after=%+v", before, after)
		}
		rows := d0881ReadLog(t, logFile)
		sawStatus := false
		for _, row := range rows {
			if len(row) < 3 {
				continue
			}
			opt, args := row[0], row[2:]
			if opt != "OPT=0" {
				t.Fatalf("trackerindex git call %v ran with %s, want OPT=0", args, opt)
			}
			si := d0881ArgIndex(args, "status")
			if si >= 0 {
				sawStatus = true
				ni := d0881ArgIndex(args, "--no-optional-locks")
				if ni < 0 || ni > si {
					t.Fatalf("evalWorktreeStaged status call %v missing --no-optional-locks before status", args)
				}
			}
		}
		if !sawStatus {
			t.Fatalf("expected shim to observe git status call, saw %v", rows)
		}
	})

	t.Run("env_nil_does_not_refresh_index", func(t *testing.T) {
		t.Parallel()
		_, wt, wtGitDir, raftDir, projRoot, mainSHA, env := d0881InitLinkedWorktree(t)
		d0881MakeStatCacheStale(t, wt, wtGitDir, env)
		before := d0881StatIndex(t, wtGitDir)

		idx := &Index{cfg: Config{Env: nil}}
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
		after := d0881StatIndex(t, wtGitDir)

		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready with nil Env, got %+v", st)
		}
		if after != before {
			t.Fatalf("evalWorktreeStaged with nil Env refreshed worktree index (acquired index.lock): before=%+v after=%+v", before, after)
		}
	})

	t.Run("explicit_opt_locks_1_still_no_refresh_and_detects_dirty", func(t *testing.T) {
		t.Parallel()
		_, wt, wtGitDir, raftDir, projRoot, mainSHA, env := d0881InitLinkedWorktree(t)
		shimBase, logFile := d0881InstallGitShim(t, env)
		shimEnv := d0881WithEnv(shimBase, "GIT_OPTIONAL_LOCKS=1")
		d0881MakeStatCacheStale(t, wt, wtGitDir, env)
		before := d0881StatIndex(t, wtGitDir)

		idx := &Index{cfg: Config{Env: shimEnv}}
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
		after := d0881StatIndex(t, wtGitDir)

		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready with explicit GIT_OPTIONAL_LOCKS=1, got %+v", st)
		}
		if after != before {
			t.Fatalf("evalWorktreeStaged refreshed index despite GIT_OPTIONAL_LOCKS=1 override: before=%+v after=%+v", before, after)
		}
		rows := d0881ReadLog(t, logFile)
		sawStatus := false
		for _, row := range rows {
			if len(row) < 3 {
				continue
			}
			opt, args := row[0], row[2:]
			if opt != "OPT=1" {
				t.Fatalf("expected explicit GIT_OPTIONAL_LOCKS=1 to be preserved, got %s on %v", opt, args)
			}
			si := d0881ArgIndex(args, "status")
			if si >= 0 {
				sawStatus = true
				ni := d0881ArgIndex(args, "--no-optional-locks")
				if ni < 0 || ni > si {
					t.Fatalf("status call %v missing --no-optional-locks before status", args)
				}
			}
		}
		if !sawStatus {
			t.Fatalf("expected shim to observe status call, saw %v", rows)
		}

		// Real content modification must still be detected as unclean without refreshing index.
		if err := os.WriteFile(filepath.Join(wt, "tracked.txt"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		dirtySt := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
		afterDirty := d0881StatIndex(t, wtGitDir)
		if dirtySt.Ready || !strings.Contains(dirtySt.Why, "clean") {
			t.Fatalf("expected dirty worktree to be reported not ready, got %+v", dirtySt)
		}
		if afterDirty != before {
			t.Fatalf("dirty evalWorktreeStaged refreshed index: before=%+v after=%+v", before, afterDirty)
		}
	})

	t.Run("run_git_and_batch_cat_file_default_env_without_mutating_cfg", func(t *testing.T) {
		t.Parallel()
		repo, _, _, _, _, _, env := d0881InitLinkedWorktree(t)
		shimEnv, logFile := d0881InstallGitShim(t, env)
		origSnapshot := append([]string(nil), shimEnv...)

		idx := &Index{cfg: Config{RepoRoot: repo, Env: shimEnv}}
		ctx := context.Background()
		if _, err := idx.runGit(ctx, "log", "-1", "--format=%s"); err != nil {
			t.Fatalf("runGit log: %v", err)
		}
		if _, err := idx.batchCatFile(ctx, []string{"HEAD"}); err != nil {
			t.Fatalf("batchCatFile HEAD: %v", err)
		}
		if len(idx.cfg.Env) != len(origSnapshot) {
			t.Fatalf("cfg.Env mutated: len %d -> %d", len(origSnapshot), len(idx.cfg.Env))
		}
		for i := range origSnapshot {
			if idx.cfg.Env[i] != origSnapshot[i] {
				t.Fatalf("cfg.Env[%d] mutated: %q -> %q", i, origSnapshot[i], idx.cfg.Env[i])
			}
		}
		rows := d0881ReadLog(t, logFile)
		sawLog, sawCat := false, false
		for _, row := range rows {
			if len(row) < 3 {
				continue
			}
			opt, args := row[0], row[2:]
			if opt != "OPT=0" {
				t.Fatalf("trackerindex helper %v ran with %s, want OPT=0", args, opt)
			}
			if d0881ArgIndex(args, "log") >= 0 {
				sawLog = true
			}
			if d0881ArgIndex(args, "cat-file") >= 0 {
				sawCat = true
			}
		}
		if !sawLog || !sawCat {
			t.Fatalf("expected both log and cat-file calls in shim log, sawLog=%v sawCat=%v rows=%v", sawLog, sawCat, rows)
		}
	})
}
