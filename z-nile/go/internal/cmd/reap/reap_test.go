package reap_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/reap"
)

func TestSecondsParseAndName(t *testing.T) {
	t.Parallel()

	secCases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"05:09", 309, true},
		{"14:02:11", 14*3600 + 2*60 + 11, true},
		{"05-17:14:35", 5*86400 + 17*3600 + 14*60 + 35, true},
		{"840:12.40", 840*60 + 12, true},
		{"bad", 0, false},
		{"12", 0, false},
		{"1:2:3:4", 0, false},
	}
	for _, tc := range secCases {
		got, ok := reap.Seconds(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("Seconds(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	if got := reap.Name("-/bin/zsh -i"); got != "zsh" {
		t.Fatalf("Name login shell = %q", got)
	}
	fw := "/opt/homebrew/Frameworks/Python.framework/Versions/3.12/Resources/Python.app/Contents/MacOS/Python script.py"
	if !reap.IsFrameworkPython(fw) || reap.Name(fw) != "python3" {
		t.Fatalf("framework python = (%v, %q)", reap.IsFrameworkPython(fw), reap.Name(fw))
	}

	longCmd := strings.Repeat("a", 120)
	shown := reap.Shown(longCmd)
	if len(shown) != 103 || !strings.HasSuffix(shown, "...") {
		t.Fatalf("Shown truncated len=%d %q", len(shown), shown)
	}
}

func TestHelpersScopeAndValidation(t *testing.T) {
	t.Parallel()

	if !reap.IsToolShell("/bin/zsh -c source /Users/me/.claude/shell-snapshots/snap.sh") {
		t.Fatal("expected tool shell")
	}
	if !reap.IsAgyToolShell("/bin/zsh -c echo hi") || reap.IsAgyToolShell("/usr/bin/perl -c x") {
		t.Fatal("IsAgyToolShell mismatch")
	}
	if !reap.ValidateConversation("conv_1.2-a") || reap.ValidateConversation("") || reap.ValidateConversation("a..b") || reap.ValidateConversation("a/b") {
		t.Fatal("ValidateConversation mismatch")
	}

	sc := reap.BuildScope("/Users/me/code/pickman", "501", "/private/var/folders/x/T", nil)
	if !sc.SessionAnywhere || len(sc.Roots) != 1 || sc.Roots[0] != "/Users/me/code/pickman" {
		t.Fatalf("BuildScope default = %+v", sc)
	}
	wantScratch := []string{
		"/private/tmp/claude-501/-Users-me-code-pickman",
		"/private/var/folders/x/T/claude-501/-Users-me-code-pickman",
		"/private/var/folders/x/T/pickman-run.",
		"/private/var/folders/x/T/pickman-guard.",
	}
	if strings.Join(sc.Scratch, "\n") != strings.Join(wantScratch, "\n") {
		t.Fatalf("BuildScope scratch = %v, want %v", sc.Scratch, wantScratch)
	}

	lsof := reap.ParseLsofCwd("p100\nn/Users/me/code/pickman\np200\nn/tmp\n")
	if lsof[100] != "/Users/me/code/pickman" || lsof[200] != "/tmp" {
		t.Fatalf("ParseLsofCwd = %v", lsof)
	}

	running := reap.ParseRunning(
		"100 S Sat Oct 31 13:00:00 2026\n200 Z Sat Oct 31 13:00:00 2026\n300 S Sat Oct 31 13:01:00 2026\n",
		map[int]string{
			100: "Sat Oct 31 13:00:00 2026",
			200: "Sat Oct 31 13:00:00 2026",
			300: "Sat Oct 31 13:00:00 2026",
		},
	)
	if !running[100] || running[200] || running[300] {
		t.Fatalf("ParseRunning = %v, want only 100", running)
	}
}

func TestParseFlagsAndRunnerEdgeCases(t *testing.T) {
	t.Parallel()

	f := reap.ParseFlags([]string{"--dry-run", "--quiet", "--auto", "--session-end", "--min-age", "10", "--root", "/a", "--root", "/b", "--under", "42", "--conversation", "c-1", "--log", "/tmp/l"})
	if !f.DryRun || !f.Quiet || !f.Auto || !f.SessionEnd || !f.HasMinAge || f.MinAgeRaw != "10" || len(f.Roots) != 2 || !f.HasUnder || f.UnderRaw != "42" || !f.HasConversation || f.Conversation != "c-1" || f.LogPath != "/tmp/l" {
		t.Fatalf("ParseFlags = %+v", f)
	}

	// Non-integer --under refused with exit 2
	var errUnder bytes.Buffer
	codeUnder := reap.Run(context.Background(), []string{"--under", "notnum", "--root", "/fixture/x"}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Stderr: &errUnder,
		Exec: func(context.Context, string, []string, string, ...string) (string, string, int, error) {
			return "", "", 0, nil
		},
	})
	if codeUnder != 2 || !strings.Contains(errUnder.String(), "--under notnum is no session's process") {
		t.Fatalf("non-integer --under = (%d, %q)", codeUnder, errUnder.String())
	}

	// Stuck process triggers SIGKILL and exits 1 with COULD NOT STOP
	var stuckErr bytes.Buffer
	var sigs []syscall.Signal
	codeStuck := reap.Run(context.Background(), []string{"--min-age", "0", "--root", "/fixture/in"}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Now:    func() time.Time { return time.Unix(1793500000, 0) },
		Stderr: &stuckErr,
		Sleep:  func(time.Duration) {},
		Signal: func(_ int, sig syscall.Signal) error {
			sigs = append(sigs, sig)
			return nil
		},
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			joined := strings.Join(args, " ")
			if name == "env" && strings.Contains(joined, "lstart=,command=") {
				return "  500     1   501 05:00 0:01.00 Sat Oct 31 13:00:00 2026 perl -e sleep\n", "", 0, nil
			}
			if name == "env" && strings.Contains(joined, "pid=,stat=,lstart=") {
				return "500 S Sat Oct 31 13:00:00 2026\n", "", 0, nil
			}
			if name == "lsof" {
				return "p500\nn/fixture/in\n", "", 0, nil
			}
			return "", "", 0, nil
		},
	})
	if codeStuck != 1 || !strings.Contains(stuckErr.String(), "COULD NOT STOP") {
		t.Fatalf("stuck process = (%d, %q)", codeStuck, stuckErr.String())
	}
	if len(sigs) != 2 || sigs[0] != syscall.SIGTERM || sigs[1] != syscall.SIGKILL {
		t.Fatalf("expected TERM then KILL, got %v", sigs)
	}

	// Symlinked --log is refused safely without following symlink
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim.log")
	if err := os.WriteFile(victim, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	symLog := filepath.Join(dir, "sym.log")
	if err := os.Symlink(victim, symLog); err != nil {
		t.Fatal(err)
	}
	reap.Run(context.Background(), []string{"--dry-run", "--min-age", "0", "--root", "/fixture/in", "--log", symLog}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Now:    func() time.Time { return time.Unix(1793500000, 0) },
		Stderr: &bytes.Buffer{},
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			joined := strings.Join(args, " ")
			if name == "env" && strings.Contains(joined, "lstart=,command=") {
				return "  500     1   501 05:00 0:01.00 Sat Oct 31 13:00:00 2026 perl -e sleep\n", "", 0, nil
			}
			if name == "lsof" {
				return "p500\nn/fixture/in\n", "", 0, nil
			}
			return "", "", 0, nil
		},
	})
	vb, _ := os.ReadFile(victim)
	if string(vb) != "keep\n" {
		t.Fatalf("symlinked --log overwrote victim: %q", string(vb))
	}
}

func TestAutoDefaultGuardedChecksSignalConfinementOnDarwin(t *testing.T) {
	t.Parallel()

	var sawScript string
	var psCalled bool
	var stderr bytes.Buffer
	code := reap.Run(context.Background(), []string{"--auto"}, reap.Runner{
		GOOS:   "darwin",
		UID:    501,
		PID:    99,
		Home:   "/Users/me",
		Dir:    "/fixture/repo",
		Stderr: &stderr,
		Exec: func(_ context.Context, _ string, _ []string, name string, args ...string) (string, string, int, error) {
			if name == "git" {
				return "/fixture/repo\n", "", 0, nil
			}
			if name == "bash" && len(args) >= 2 && args[0] == "-c" {
				sawScript = args[1]
				return "guarded\n", "", 0, nil
			}
			if name == "env" {
				psCalled = true
			}
			return "", "", 0, nil
		},
	})
	if code != 0 || psCalled || stderr.String() != "" {
		t.Fatalf("auto darwin guarded = (%d, ps=%v, stderr=%q)", code, psCalled, stderr.String())
	}
	if !strings.Contains(sawScript, "_pickman_signal_jail_outer_confined") {
		t.Fatalf("darwin defaultGuarded script missing signal confinement check: %q", sawScript)
	}
}

func TestBoardRefreshShelterAndMaxAge(t *testing.T) {
	t.Parallel()
	const now = 1_800_000_000
	opts := reap.Options{
		Now:     now,
		UID:     501,
		Grace:   10,
		MinAge:  60,
		Roots:   []string{"/repo"},
		Scratch: []string{"/repo/.cache"},
	}

	boardCmd := "zn-sync-board run --time 300 -- /repo/zn sync --board-only"
	mkProcs := func(age int, deadlineChild string) []reap.Proc {
		return []reap.Proc{
			{PID: 101, PPID: 1, UID: 501, Age: age, Cwd: "/repo", Command: boardCmd},
			{PID: 102, PPID: 101, UID: 501, Age: age, Cwd: "/repo", Command: "perl -e locker"},
			{PID: 103, PPID: 101, UID: 501, Age: age, Cwd: "/repo", Command: "lune run z-nile/engine/main", Deadline: deadlineChild},
		}
	}

	// Young zn-sync-board (age 120 <= BoardMaxAge): board + unmarked child are sheltered from orphan rule,
	// while an expired ZN_BOUNDED_DEADLINE child still gets reaped.
	young := mkProcs(120, fmt.Sprintf("%d", now-20))
	youngTargets := reap.Decide(young, opts)
	if len(youngTargets) != 1 || youngTargets[0].Proc.PID != 103 || !strings.Contains(youngTargets[0].Why, "deadline") {
		t.Fatalf("young board targets=%+v want only expired deadline child 103", youngTargets)
	}

	// Expired zn-sync-board (age > BoardMaxAge): WantCwd requests pid 101's cwd and Decide reaps 101 + subtree as orphaned.
	expired := mkProcs(reap.BoardMaxAge+1, "")
	wantCwd := reap.WantCwd(expired, opts)
	saw101 := false
	for _, pid := range wantCwd {
		if pid == 101 {
			saw101 = true
		}
	}
	if !saw101 {
		t.Fatalf("WantCwd(%d) missing zn-sync-board pid 101: %v", reap.BoardMaxAge+1, wantCwd)
	}
	expTargets := reap.Decide(expired, opts)
	if len(expTargets) != 1 || expTargets[0].Proc.PID != 101 || !strings.Contains(expTargets[0].Why, "orphaned") {
		t.Fatalf("expired board targets=%+v want pid 101 orphaned", expTargets)
	}

	// Without --board-only, zn-sync-board is not sheltered even at age 120.
	nonBoard := []reap.Proc{
		{PID: 101, PPID: 1, UID: 501, Age: 120, Cwd: "/repo", Command: "zn-sync-board run --time 300 -- /repo/zn status"},
	}
	nonTargets := reap.Decide(nonBoard, opts)
	if len(nonTargets) != 1 || nonTargets[0].Proc.PID != 101 || !strings.Contains(nonTargets[0].Why, "orphaned") {
		t.Fatalf("non-board zn-sync-board targets=%+v want pid 101 orphaned", nonTargets)
	}
}

func TestIsGoTestBinaryAndScopeAndMarkedDeadline(t *testing.T) {
	t.Parallel()

	for _, yes := range []string{
		"/var/folders/x/T/go-build123/b001/stateutil.test -test.v",
		"-/tmp/go-build99/livecmd.test live serve --dir /repo/.cache/live",
		"/repo/.cache/go-build0/a.test",
	} {
		if !reap.IsGoTestBinary(yes) {
			t.Errorf("IsGoTestBinary(%q) = false, want true", yes)
		}
	}
	for _, no := range []string{
		"",
		"go-build123.test",
		"/tmp/go-build123/.test",
		"/tmp/go-build123/..test",
		"/usr/local/bin/custom.test",
		"/Applications/X.app/Contents/MacOS/go-build1/foo.test",
		"vim /tmp/go-build123/b001/foo.test",
	} {
		if reap.IsGoTestBinary(no) {
			t.Errorf("IsGoTestBinary(%q) = true, want false", no)
		}
	}

	roots := []string{"/repo"}
	scratch := []string{"/tmp/pickman-run."}
	if !reap.GoTestCommandInScope("/repo/.cache/go-build1/a.test", roots, scratch) {
		t.Error("expected exe inside root to be in scope")
	}
	if !reap.GoTestCommandInScope("/tmp/go-build1/a.test serve --dir /repo/.cache/live", roots, scratch) {
		t.Error("expected --dir inside root to be in scope")
	}
	if !reap.GoTestCommandInScope("/tmp/go-build1/a.test serve --dir=/tmp/pickman-run.Ab12/live", roots, scratch) {
		t.Error("expected --dir= inside scratch to be in scope")
	}
	if reap.GoTestCommandInScope("/tmp/go-build1/a.test serve --dir /other/.cache/live", roots, scratch) {
		t.Error("expected --dir outside scope to be out of scope")
	}
	if reap.GoTestCommandInScope("vim --dir /repo/.cache/live", roots, scratch) {
		t.Error("expected non-go-test binary never to match GoTestCommandInScope")
	}

	// Marked-deadline rule also selects expired go-build*/*.test binaries.
	const now int64 = 1_800_000_000
	opts := reap.Options{Now: now, UID: 501, Grace: 5, MinAge: 60, Roots: roots}
	marked := []reap.Proc{
		{PID: 501, PPID: 200, UID: 501, Age: 10, Cwd: "/", Deadline: fmt.Sprintf("%d", now-20),
			Command: "/tmp/go-build1/pkg.test serve --dir /repo/.cache/live"},
		{PID: 200, PPID: 1, UID: 501, Age: 100, Cwd: "/repo", Command: "/usr/local/go/bin/go test ./..."},
	}
	got := reap.Decide(marked, opts)
	if len(got) != 1 || got[0].Proc.PID != 501 || !strings.Contains(got[0].Why, "deadline") {
		t.Fatalf("marked go-test binary targets = %+v, want pid 501 past deadline", got)
	}
}

// TestMarkedDeadlineCoversZn pins that a zn process past its ./zn run deadline is reaped like the Lune and Perl
// engine it replaced (c0524), while an unmarked or ownerless zn is left alone.
func TestMarkedDeadlineCoversZn(t *testing.T) {
	t.Parallel()
	const now int64 = 1_800_000_000
	opts := reap.Options{Now: now, UID: 501, Grace: 5, MinAge: 60, Roots: []string{"/repo"}}
	procs := []reap.Proc{
		{PID: 300, PPID: 299, UID: 501, Age: 10, Cwd: "/repo", Command: "/repo/.cache/bin/zn affected --static",
			Deadline: fmt.Sprintf("%d", now-20)},
		{PID: 299, PPID: 1, UID: 501, Age: 100, Cwd: "/elsewhere", Command: "launcher"},
		{PID: 400, PPID: 1, UID: 501, Age: 1000, Cwd: "/repo", Command: "/repo/.cache/bin/zn dispatch R0001"},
	}
	got := reap.Decide(procs, opts)
	if len(got) != 1 || got[0].Proc.PID != 300 || !strings.Contains(got[0].Why, "deadline") {
		t.Fatalf("targets = %+v, want only zn pid 300 past its deadline", got)
	}
}
