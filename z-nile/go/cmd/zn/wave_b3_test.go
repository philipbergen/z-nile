package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// waveB3Remote is a repository with an origin, so that a sync in it succeeds.
func waveB3Remote(t *testing.T) string {
	t.Helper()
	repo, origin := setupWaveCRepo(t), filepath.Join(resolved(t), "origin.git")
	gitOut(t, filepath.Dir(origin), "init", "-q", "--bare", "-b", "main", origin)
	gitOut(t, repo, "remote", "add", "origin", origin)
	gitOut(t, repo, "push", "-q", "-u", "origin", "main")
	return repo
}

func TestWaveB3(t *testing.T) {
	t.Parallel()
	checkNative(t, setupWaveCRepo(t), []portedCall{
		{[]string{"sync", "--fetch"}, 1, "tracker sync: git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main: "},
		{[]string{"publish"}, 1, "publish is for capture worktrees"},
		{[]string{"land"}, 1, "note: './zn land' is now './zn publish' (alias kept for compatibility)\npublish is for capture worktrees"},
		{[]string{"approve", "--help"}, 0, ""},
		{[]string{"go-status", "extra"}, 1, "usage: zn go-status"},
		{[]string{"merge-ready", "--help"}, 0, ""},
		{[]string{"questions", "--help"}, 0, ""},
		{[]string{"taste"}, 1, "usage: taste mine [--last N]"},
	})
}

func TestWaveB3GuardRepoRoot(t *testing.T) {
	t.Parallel()
	checkRepoGuard(t, [][]string{{"sync"}, {"publish"}, {"land"}, {"approve", "--check", "c0001"}}, false)
	checkRepoGuard(t, [][]string{{"go-status", "extra"}, {"merge-ready", "--help"}}, true)
}

// A sync that worked renews the installed binary, whose failure is then the command's; one that failed renews nothing.
func TestWaveB3SyncRefresh(t *testing.T) {
	t.Parallel()
	repo := waveB3Remote(t)
	for _, c := range []struct {
		name     string
		args     []string
		broken   bool // the binary cannot be rebuilt
		code     int
		rebuilds int
	}{
		{"works", []string{"sync", "--fetch"}, false, 0, 1},
		{"works, the rebuild does not", []string{"sync", "--fetch"}, true, 1, 1},
	} {
		f, _ := portedFake(t, repo)
		rebuilds := 0
		f.d.getuid = func() int { return 501 }
		f.d.originZnileCommit = func(string) string { return strings.Repeat("a", 40) }
		f.d.statOwner = func(path string) (bool, int) { return path != f.d.sysBinPath, 501 }
		f.d.binVersionCommit = func(string) string { return strings.Repeat("b", 12) }
		f.d.sysBinPath = "/no/such/zn"
		f.d.rebuildZn = func(top, _, _ string) error {
			rebuilds++
			if top != repo {
				t.Errorf("rebuilt from %s", top)
			}
			if c.broken {
				return errors.New("the build broke")
			}
			return nil
		}
		f.d.refreshSkills = func(string, string) error { return nil }
		if code := run(c.args, f.d); code != c.code || rebuilds != c.rebuilds {
			t.Errorf("%s: exit %d, %d rebuilds (%s)", c.name, code, rebuilds, f.errOut.String())
		}
	}

	gitOut(t, repo, "remote", "remove", "origin")
	f, _ := portedFake(t, repo)
	f.d.originZnileCommit = func(string) string { t.Error("a sync that failed renewed the binary"); return "" }
	if code := run([]string{"sync"}, f.d); code != 1 {
		t.Errorf("a sync without an origin: exit %d", code)
	}
}

// What records an approval is refused before any work where no person can be at the terminal; what only reads is not.
func TestWaveB3ApproveEnvGuards(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	for _, c := range []struct {
		env  string
		args []string
		tty  bool
		want string
	}{
		{"ZN_DISPATCH=1", []string{"c0001"}, true, "approve is refused while ZN_DISPATCH is set"},
		{"ZN_APPROVE_SESSION=20260101T000000Z-0001", []string{"c0001"}, true, "approve is refused inside a walkthrough session"},
		{"ZN_LIVE=off", []string{"c0001"}, false, "approve is refused without a terminal on stdin"},
		{"ZN_LIVE=off", []string{"--apply", "20260101T000000Z-0001"}, false, "without a terminal"},
	} {
		f, starts := portedFake(t, repo, c.env)
		f.d.stdinIsTTY = func() bool { return c.tty }
		if code := run(append([]string{"approve"}, c.args...), f.d); code != 1 || *starts != 0 || !strings.Contains(f.errOut.String(), c.want) {
			t.Errorf("%s approve %v: exit %d, stderr %q", c.env, c.args, code, f.errOut.String())
		}
	}
	for _, args := range [][]string{{"--help"}, {"c0001", "--check"}, {"--queue"}, {"--ruling", "20260101T000000Z-0001", "c0001", "approve"}} {
		f, _ := portedFake(t, repo)
		f.d.stdinIsTTY = func() bool { return false }
		run(append([]string{"approve"}, args...), f.d)
		if strings.Contains(f.errOut.String(), "without a terminal") {
			t.Errorf("approve %v asks for a terminal: %q", args, f.errOut.String())
		}
	}
	// Outside a git checkout (d.cwd = nil), approve still refuses ZN_DISPATCH, ZN_APPROVE_SESSION,
	// agent markers, and non-TTY stdin before calling git worktree list.
	for _, c := range []struct {
		env  string
		args []string
		tty  bool
		want string
	}{
		{"ZN_DISPATCH=1", []string{}, true, "approve is refused while ZN_DISPATCH is set"},
		{"ZN_DISPATCH=1", []string{"R0001"}, true, "approve is refused while ZN_DISPATCH is set"},
		{"ZN_APPROVE_SESSION=S1", []string{"--apply", "S1"}, true, "approve is refused inside a walkthrough session"},
		{"CLAUDE_CODE_SESSION_ID=1", []string{"c0001"}, false, "approve is refused inside an agent session (CLAUDE_CODE_SESSION_ID is set)"},
		{"ZN_LIVE=off", []string{}, false, "approve is refused without a terminal on stdin"},
	} {
		f, starts := portedFake(t, repo, c.env)
		f.d.cwd = nil
		f.d.stdinIsTTY = func() bool { return c.tty }
		if code := run(append([]string{"approve"}, c.args...), f.d); code != 1 || *starts != 0 || !strings.Contains(f.errOut.String(), c.want) {
			t.Errorf("no-cwd %s approve %v: exit %d, stderr %q", c.env, c.args, code, f.errOut.String())
		}
	}
}

func TestWaveB3HostRefusal(t *testing.T) {
	t.Parallel()
	checkHostRefusal(t, []string{"sync", "publish", "land", "approve", "go-status", "merge-ready"})
}

func TestWaveB3PureGoNoPayloadExtract(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	checkExtracts(t, repo, [][]string{{"sync"}, {"approve", "--help"}, {"go-status", "extra"}, {"publish"}, {"land"}, {"merge-ready", "--help"}})
}
