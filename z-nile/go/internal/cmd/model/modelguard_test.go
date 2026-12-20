package model

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/statebus"
)

func testCleanPathForModel() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func testRealGitForModel(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return gitx.PreferRealGit(rg)
	}
	for _, seg := range filepath.SplitList(testCleanPathForModel()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return gitx.PreferRealGit(cand)
		}
	}
	t.Fatal("git not found")
	return ""
}

func runModelGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(testRealGitForModel(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\nstderr: %s", args, err, errBuf.String())
	}
	return string(out)
}

func writeModelFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckGuardRules(t *testing.T) {
	t.Parallel()
	if msg := CheckGuard(GuardFacts{Command: "status-preparing", ID: "c0010", Dispatched: true, CLI: "agy"}); msg != "" {
		t.Fatalf("dispatched must bypass guard, got %q", msg)
	}
	if msg := CheckGuard(GuardFacts{Command: "status-preparing", ID: "c0010", CLI: "claude"}); msg != "" {
		t.Fatalf("non-agy CLI must bypass guard, got %q", msg)
	}
	if msg := CheckGuard(GuardFacts{Command: "status-preparing", ID: "c0010", CLI: "agy", Expected: "gemini-4", Session: "gemini-4"}); msg != "" {
		t.Fatalf("matching session model must pass, got %q", msg)
	}
	msg := CheckGuard(GuardFacts{Command: "status-preparing", ID: "c0010", CLI: "agy", Expected: "gemini-4-pro", Session: "gemini-4-flash"})
	if !strings.Contains(msg, "nothing is claimed") || !strings.Contains(msg, "./zn dispatch z-design c0010 --cli agy") {
		t.Fatalf("unexpected status-preparing refusal: %q", msg)
	}
	msg2 := CheckGuard(GuardFacts{Command: "status-prepared", ID: "c0010", CLI: "agy", Expected: "gemini-4-pro", Session: "gemini-4-flash", Worktree: "prep-foo"})
	if !strings.Contains(msg2, "prep-foo") || !strings.Contains(msg2, "./zn dispatch z-design c0010 --cli agy") {
		t.Fatalf("unexpected status-prepared refusal: %q", msg2)
	}
	agentMsg := CheckGuard(GuardFacts{Command: "finish", ID: "c0010", Raft: "R0001", CLI: "agent", Expected: "gemini-4-neon", Session: "grok-4.7"})
	if !strings.Contains(agentMsg, "this agent session runs grok-4.7") || !strings.Contains(agentMsg, "./zn dispatch z-code R0001 --cli agent") {
		t.Fatalf("unexpected agent finish refusal: %q", agentMsg)
	}
}

func TestPrepStatsUncommittedAndUntracked(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(base, "wt")
	env := []string{
		"PATH=" + testCleanPathForModel(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
	}

	runModelGit(t, base, env, "init", "--bare", "-b", "main", bare)
	runModelGit(t, base, env, "clone", bare, mainDir)
	runModelGit(t, mainDir, env, "checkout", "-b", "main")
	writeModelFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeModelFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Demo\nslug: demo\nraft:\ndepends_on: []\ndesign: ready\nstatus: preparing-amber-otter-lynx\n---\n\n# c0010\n")
	writeModelFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\necho old\nfinish\n")
	runModelGit(t, mainDir, env, "add", ".")
	runModelGit(t, mainDir, env, "commit", "-m", "init")
	runModelGit(t, mainDir, env, "push", "-u", "origin", "main")
	runModelGit(t, mainDir, env, "worktree", "add", "-b", "prep-demo", wtDir, "main")

	// Uncommitted working-tree edit to check.sh (+2/-1), untracked acceptance spec (5 lines with trailing newline),
	// untracked experiment file (2 lines without trailing newline), and empty untracked file (0 lines).
	writeModelFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\necho new1\necho new2\nfinish\n")
	writeModelFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/acceptance/a.spec.luau"), "l1\nl2\nl3\nl4\nl5\n")
	writeModelFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/experiments/e1.txt"), "e1\ne2")
	writeModelFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/experiments/empty.txt"), "")

	// Dispatched mode ("lines") writes added=9 (2+5+2), removed=1 to refs/zn/state/spend with zero spend.d files.
	dispEnv := append(append([]string{}, env...), "ZN_DISPATCH=1")
	var errBuf bytes.Buffer
	AutospendRow(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: dispEnv, Stderr: &errBuf, SkipBeat: true}, "c0010", "prep", "")
	if spendFiles, _ := filepath.Glob(filepath.Join(wtDir, ".trackers/demo/issues/c0010/spend.d/*.tsv")); len(spendFiles) != 0 {
		t.Fatalf("expected zero spend.d tsv files in dispatched mode, got %v", spendFiles)
	}
	bus := &statebus.Bus{RepoRoot: wtDir, Remote: "origin", Env: env}
	blobs, err := bus.ReadSpendForItem(context.Background(), "c0010")
	if err != nil || len(blobs) != 1 {
		t.Fatalf("expected 1 spend bus entry in dispatched mode, got %v err=%v stderr=%q", blobs, err, errBuf.String())
	}
	var raw string
	for _, v := range blobs {
		raw = v
	}
	if !strings.Contains(raw, "\tprep lines; measure in dispatch row\t9\t1\tprep\t") {
		t.Fatalf("expected dispatched prep row with added=9 removed=1, got:\n%s", raw)
	}

	// Interactive mode (no ZN_DISPATCH) writes added=9, removed=1 too.
	runModelGit(t, wtDir, env, "update-ref", "-d", "refs/zn/state/spend")
	errBuf.Reset()
	AutospendRow(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stderr: &errBuf, SkipBeat: true}, "c0010", "prep", "")
	if spendFiles, _ := filepath.Glob(filepath.Join(wtDir, ".trackers/demo/issues/c0010/spend.d/*.tsv")); len(spendFiles) != 0 {
		t.Fatalf("expected zero spend.d tsv files in interactive mode, got %v", spendFiles)
	}
	blobs, err = bus.ReadSpendForItem(context.Background(), "c0010")
	if err != nil || len(blobs) != 1 {
		t.Fatalf("expected 1 spend bus entry in interactive mode, got %v err=%v stderr=%q", blobs, err, errBuf.String())
	}
	for _, v := range blobs {
		raw = v
	}
	if !strings.Contains(raw, "\t9\t1\tprep\t") {
		t.Fatalf("expected interactive prep row with added=9 removed=1, got:\n%s", raw)
	}

	// Offline repo without origin/main falls back to HEAD and still counts uncommitted/untracked files.
	offlineDir := filepath.Join(base, "offline")
	runModelGit(t, base, env, "init", "-b", "main", offlineDir)
	writeModelFile(t, filepath.Join(offlineDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeModelFile(t, filepath.Join(offlineDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\nold\n")
	runModelGit(t, offlineDir, env, "add", ".")
	runModelGit(t, offlineDir, env, "commit", "-m", "init")
	writeModelFile(t, filepath.Join(offlineDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\nnew1\nnew2\n")
	writeModelFile(t, filepath.Join(offlineDir, ".trackers/demo/issues/c0010/acceptance/b.spec.luau"), "a\nb\nc")
	r, rerr := newAutoSpendRunner(context.Background(), guardutil.Env{RepoRoot: offlineDir, Environ: env, Stderr: &errBuf, SkipBeat: true}, "c0010")
	if rerr != nil {
		t.Fatalf("newAutoSpendRunner: %v", rerr)
	}
	added, removed := r.prepStats(".trackers/demo/issues/c0010")
	if added != 5 || removed != 1 {
		t.Fatalf("offline prepStats = (%d, %d), want (5, 1)", added, removed)
	}
}
