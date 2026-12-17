package f0628_acceptance_test

// AC2: calibrate needs the owner at a terminal in a worktree. Without a terminal on stdin (the real command, stdin a
// pipe), with any agent marker or agent-own variable in its environment, or in the main checkout it exits 3 before any
// CLI starts and before any question, and records nothing; a suite whose lock fails refuses first; its usage errors exit
// 2. No test opens a terminal: the terminal is the probe's StdinIsTTY.

import (
	"path/filepath"
	"testing"
)

func noRecord(t *testing.T, f *fixture, root string) {
	t.Helper()
	if exists(filepath.Join(root, "z-nile", "evals", "demo.calibration.md")) {
		t.Fatal("a refused calibrate wrote the record")
	}
	if n := len(f.callLines()); n != 0 {
		t.Fatalf("a refused calibrate started %d CLI calls: %v", n, f.callLines())
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("a refused calibrate left work folders: %v", left)
	}
}

func TestF0628AC2_NoTerminal(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	// the real command with stdin a pipe holding answers
	code, out, errOut := f.run(wt, "calibrate", "demo", "--seed", "s1")
	refused(t, f, wt, code, out, errOut, "eval: calibrate needs the owner at a terminal: stdin is not a terminal")
	// the probe with StdinIsTTY false and answers waiting: none is read
	r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, []string{"p", "p"}, true, 0, "")
	wantExit(t, r.Code, 3, r.Stdout, r.Stderr)
	contains(t, "stderr", r.Stderr, "eval: calibrate needs the owner at a terminal: stdin is not a terminal")
	if r.Served != 0 {
		t.Fatalf("a refused calibrate read %d answers", r.Served)
	}
	noRecord(t, f, wt)
}

func TestF0628AC2_AgentSession(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	// boundcmd.AgentMarkers and boundcmd.AgentOwn, read from the command's environment only
	for _, name := range []string{"CLAUDECODE", "AI_AGENT", "CLAUDE_CODE_SESSION_ID", "CURSOR_AGENT", "GROK_SESSION_ID",
		"KIMI_SESSION_ID", "KIMI_CODE_SESSION_ID", "ANTIGRAVITY_AGENT", "ZN_DISPATCH", "ZN_APPROVE_SESSION"} {
		r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, []string{"p"}, false, 0, "", name+"=1")
		if r.Code != 3 {
			t.Fatalf("%s set: exit %d, want 3\n%s%s", name, r.Code, r.Stdout, r.Stderr)
		}
		contains(t, "stderr", r.Stderr, "eval: calibrate needs the owner at a terminal: "+name+" is set")
		if r.Served != 0 {
			t.Fatalf("%s set: calibrate read %d answers", name, r.Served)
		}
	}
	noRecord(t, f, wt)
}

func TestF0628AC2_MainCheckout(t *testing.T) {
	f := newFixture(t)
	r := f.calibrate(f.Root, []string{"calibrate", "demo", "--seed", "s1"}, []string{"p"}, false, 0, "")
	wantExit(t, r.Code, 3, r.Stdout, r.Stderr)
	contains(t, "stderr", r.Stderr, "eval calibrate must run inside a worktree")
	if r.Served != 0 {
		t.Fatalf("calibrate in the main checkout read %d answers", r.Served)
	}
	noRecord(t, f, f.Root)
	if st := f.status(f.Root); st != "" {
		t.Fatalf("calibrate changed the main checkout:\n%s", st)
	}
}

func TestF0628AC2_BrokenLockFirst(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	edit(t, filepath.Join(wt, "z-nile", "evals", "demo", "cases", "c1-catch", "gold.md"), "Expected verdict", "Expected  verdict")
	r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, []string{"p"}, false, 0, "")
	wantExit(t, r.Code, 3, r.Stdout, r.Stderr)
	contains(t, "stderr", r.Stderr, "cases/c1-catch/gold.md")
	if r.Served != 0 {
		t.Fatalf("calibrate on a broken lock read %d answers", r.Served)
	}
	noRecord(t, f, wt)
}

func TestF0628AC2_Usage(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	// the valid forms parse (without the mode, f0529 refuses "calibrate demo" as a second positional, exit 2)
	for _, args := range [][]string{{"calibrate", "demo", "--dry-run", "--seed", "s1"}, {"calibrate", "demo", "--dry-run", "--holdout", "--model", "heavy"}} {
		code, out, errOut := f.run(wt, args...)
		wantExit(t, code, 0, out, errOut)
	}
	for _, args := range [][]string{
		{"calibrate"},
		{"calibrate", "demo", "other"},
		{"calibrate", "demo", "--trials", "2"},
		{"calibrate", "demo", "--case", "c1-*"},
		{"calibrate", "demo", "--model", "heavy", "--model", "light"},
		{"calibrate", "demo", "--ablate", "lessons"},
		{"calibrate", "demo", "--ab", "main", "HEAD"},
		{"calibrate", "demo", "--relock", "--reason", "x"},
		{"calibrate", "demo", "--set-baseline", "r.json"},
		{"calibrate", "demo", "--seed"},
		{"calibrate", "demo", "--seed", "bad/seed"},
		{"calibrate", "demo", "--seed", "s1", "--seed", "s2"},
		{"demo", "--seed", "s1"},
	} {
		usage(t, f, wt, args...)
	}
	noRecord(t, f, wt)
}
