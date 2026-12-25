package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/release"
)

func TestPathWarning(t *testing.T) {
	t.Parallel()
	userBin := "/Users/alice/.local/bin"
	sysBin := "/usr/local/bin"
	cases := []struct {
		name       string
		pathEnv    string
		wantPres   bool
		wantBefore bool
	}{
		{"user before sys", userBin + ":" + sysBin + ":/usr/bin", true, true},
		{"sys before user", sysBin + ":" + userBin + ":/usr/bin", true, false},
		{"user missing", sysBin + ":/usr/bin:/bin", false, false},
		{"user present without sys", userBin + ":/usr/bin:/bin", true, true},
		{"trailing slash normalized", userBin + "/:" + sysBin + "/", true, true},
		{"empty path", "", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pres, before := parsePathOrder(c.pathEnv, userBin, sysBin)
			if pres != c.wantPres || before != c.wantBefore {
				t.Fatalf("parsePathOrder(%q) = (%v, %v), want (%v, %v)", c.pathEnv, pres, before, c.wantPres, c.wantBefore)
			}
		})
	}
}

func TestInstallRootWritesSystemBin(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	src := filepath.Join(dir, "zn-src")
	if err := os.WriteFile(src, []byte("zn-binary-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	sysBin := filepath.Join(dir, "usr", "local", "bin", "zn")
	var out, errOut bytes.Buffer
	d := deps{
		hasAssets:  func() bool { return true },
		env:        []string{"HOME=" + filepath.Join(dir, "root"), "PATH=/usr/local/bin:/usr/bin:/bin"},
		stdout:     &out,
		stderr:     &errOut,
		getuid:     func() int { return 0 },
		executable: func() (string, error) { return src, nil },
		sysBinPath: sysBin,
		cwd:        func() (string, error) { return dir, nil },
	}
	if code := runInstall(d, nil); code != 0 {
		t.Fatalf("runInstall root exit %d: %s", code, errOut.String())
	}
	got, err := os.ReadFile(sysBin)
	if err != nil {
		t.Fatalf("missing %s: %v", sysBin, err)
	}
	if string(got) != "zn-binary-bytes" {
		t.Fatalf("content %q", got)
	}
	st, err := os.Stat(sysBin)
	if err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v err=%v, want 0755", st.Mode().Perm(), err)
	}
	if strings.Contains(errOut.String(), ".local/bin") {
		t.Fatalf("root install emitted non-root PATH warning: %q", errOut.String())
	}
}

func TestInstallUserWritesLocalBinAndPathWarning(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	src := filepath.Join(dir, "zn-src")
	if err := os.WriteFile(src, []byte("zn-user-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	// each subtest installs into a home of its own, so the two runs beside each other never share userBin (final-review-001 F3)
	newHome := func(t *testing.T) (home, userBinDir, userBin string) {
		home = filepath.Join(resolved(t), "home")
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		userBinDir = filepath.Join(home, ".local", "bin")
		return home, userBinDir, filepath.Join(userBinDir, "zn")
	}

	t.Run("warns when /usr/local/bin precedes ~/.local/bin", func(t *testing.T) {
		t.Parallel()
		home, userBinDir, userBin := newHome(t)
		var out, errOut bytes.Buffer
		d := deps{
			hasAssets:  func() bool { return true },
			env:        []string{"HOME=" + home, "PATH=/usr/local/bin:" + userBinDir + ":/usr/bin"},
			stdout:     &out,
			stderr:     &errOut,
			getuid:     func() int { return 501 },
			executable: func() (string, error) { return src, nil },
			sysBinPath: "/usr/local/bin/zn",
			cwd:        func() (string, error) { return dir, nil },
		}
		if code := runInstall(d, nil); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		st, err := os.Stat(userBin)
		if err != nil || st.Mode().Perm() != 0o755 {
			t.Fatalf("mode %v err=%v", st.Mode().Perm(), err)
		}
		if !strings.Contains(errOut.String(), ".local/bin") || !strings.Contains(errOut.String(), "/usr/local/bin") {
			t.Fatalf("expected PATH warning naming both dirs, got %q", errOut.String())
		}
	})

	t.Run("silent when ~/.local/bin precedes /usr/local/bin", func(t *testing.T) {
		t.Parallel()
		home, userBinDir, _ := newHome(t)
		var out, errOut bytes.Buffer
		d := deps{
			hasAssets:  func() bool { return true },
			env:        []string{"HOME=" + home, "PATH=" + userBinDir + ":/usr/local/bin:/usr/bin"},
			stdout:     &out,
			stderr:     &errOut,
			getuid:     func() int { return 501 },
			executable: func() (string, error) { return src, nil },
			sysBinPath: "/usr/local/bin/zn",
			cwd:        func() (string, error) { return dir, nil },
		}
		if code := runInstall(d, nil); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		if strings.Contains(errOut.String(), "/usr/local/bin") {
			t.Fatalf("unexpected PATH warning: %q", errOut.String())
		}
	})
}

func TestPlanRefresh(t *testing.T) {
	t.Parallel()
	c1 := strings.Repeat("a", 40)
	c2 := strings.Repeat("b", 40)
	cases := []struct {
		name string
		in   refreshInput
		want RefreshPlan
	}{
		{
			name: "current user and system match",
			in: refreshInput{
				CurrentUID:        501,
				OriginZnileCommit: c1,
				UserBinExists:     true,
				UserBinOwner:      501,
				UserBinCommit:     c1[:12],
				SystemBinExists:   true,
				SystemBinOwner:    0,
				SystemBinCommit:   c1,
			},
			want: RefreshPlan{},
		},
		{
			name: "user stale and owned by current user",
			in: refreshInput{
				CurrentUID:        501,
				OriginZnileCommit: c2,
				UserBinExists:     true,
				UserBinOwner:      501,
				UserBinCommit:     c1,
			},
			want: RefreshPlan{RebuildUser: true},
		},
		{
			name: "user binary owned by foreign user is never written",
			in: refreshInput{
				CurrentUID:        501,
				OriginZnileCommit: c2,
				UserBinExists:     true,
				UserBinOwner:      502,
				UserBinCommit:     c1,
			},
			want: RefreshPlan{WarnUserForeign: true},
		},
		{
			name: "root system binary older prompts sudo zn install",
			in: refreshInput{
				CurrentUID:        501,
				OriginZnileCommit: c2,
				SystemBinExists:   true,
				SystemBinOwner:    0,
				SystemBinCommit:   c1,
			},
			want: RefreshPlan{PrintSudoInstall: true},
		},
		{
			name: "no origin z-nile commit is no-op",
			in: refreshInput{
				CurrentUID:      501,
				UserBinExists:   true,
				UserBinOwner:    501,
				SystemBinExists: true,
				SystemBinOwner:  0,
			},
			want: RefreshPlan{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := planRefresh(c.in)
			if got != c.want {
				t.Fatalf("planRefresh(%+v) = %+v, want %+v", c.in, got, c.want)
			}
		})
	}
}

func TestRefreshNeverWritesSystemBinaryOwnedByRootOrOtherUser(t *testing.T) {
	t.Parallel()
	c1 := strings.Repeat("1", 40)
	c2 := strings.Repeat("2", 40)
	for _, owner := range []int{0, 999} {
		dir := resolved(t)
		home := filepath.Join(dir, "home")
		os.MkdirAll(home, 0o755)
		sysBin := filepath.Join(dir, "usr-local-bin-zn")
		if err := os.WriteFile(sysBin, []byte("original-system-bytes"), 0o755); err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		rebuilt := false
		d := deps{
			hasAssets:  func() bool { return true },
			env:        []string{"HOME=" + home, "PATH=/usr/bin:/bin"},
			stderr:     &errOut,
			getuid:     func() int { return 501 },
			sysBinPath: sysBin,
			originZnileCommit: func(string) string {
				return c2
			},
			statOwner: func(path string) (bool, int) {
				if path == sysBin {
					return true, owner
				}
				return false, 0
			},
			binVersionCommit: func(path string) string {
				if path == sysBin {
					return c1[:12]
				}
				return ""
			},
			rebuildZn: func(top, commit, out string) error {
				rebuilt = true
				return nil
			},
		}
		refreshAfterExit0(d, dir, "done")
		if rebuilt {
			t.Fatalf("owner %d: refresh tried to rebuild for system binary", owner)
		}
		got, _ := os.ReadFile(sysBin)
		if string(got) != "original-system-bytes" {
			t.Fatalf("owner %d: system binary was modified", owner)
		}
		if !strings.Contains(errOut.String(), "sudo zn install") {
			t.Fatalf("owner %d: expected sudo zn install notice, got %q", owner, errOut.String())
		}
	}
}

func TestRefreshSkipsNoticeWhenSystemBinaryMatchesOriginMain(t *testing.T) {
	t.Parallel()
	c1 := strings.Repeat("a", 40)
	dir := resolved(t)
	home := filepath.Join(dir, "home")
	os.MkdirAll(home, 0o755)
	sysBin := filepath.Join(dir, "usr-local-bin-zn")
	if err := os.WriteFile(sysBin, []byte("current-system-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	d := deps{
		hasAssets:  func() bool { return true },
		env:        []string{"HOME=" + home, "PATH=/usr/bin:/bin"},
		stderr:     &errOut,
		getuid:     func() int { return 501 },
		sysBinPath: sysBin,
		originZnileCommit: func(string) string {
			return c1
		},
		statOwner: func(path string) (bool, int) {
			if path == sysBin {
				return true, 0
			}
			return false, 0
		},
		binVersionCommit: func(path string) string {
			if path == sysBin {
				return c1
			}
			return ""
		},
	}
	refreshAfterExit0(d, dir, "sync")
	if strings.Contains(errOut.String(), "sudo zn install") {
		t.Fatalf("unexpected sudo zn install notice when system binary is current: %q", errOut.String())
	}
}

func TestInstallRootFromUserBinRebuildsFromOriginMain(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	origin := filepath.Join(dir, "origin.git")
	gitOut(t, dir, "init", "--bare", "-q", "-b", "main", origin)
	repo := filepath.Join(dir, "repo")
	gitOut(t, dir, "clone", "-q", origin, repo)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "lib", "znbuild.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-q", "-m", "seed znbuild")
	gitOut(t, repo, "push", "-q", "-u", "origin", "main")
	wantCommit := gitStdout(t, repo, "log", "-1", "--format=%H", "origin/main", "--", "z-nile")

	home := filepath.Join(dir, "home")
	userBin := filepath.Join(home, ".local", "bin", "zn")
	if err := os.MkdirAll(filepath.Dir(userBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userBin, []byte("old-user-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	sysBin := filepath.Join(dir, "usr", "local", "bin", "zn")

	var out, errOut bytes.Buffer
	var rebuiltTop, rebuiltCommit, rebuiltOut string
	d := deps{
		hasAssets:  func() bool { return true },
		env:        []string{"HOME=" + home, "PATH=" + filepath.Dir(userBin) + ":/usr/local/bin:/usr/bin"},
		stdout:     &out,
		stderr:     &errOut,
		getuid:     func() int { return 0 },
		executable: func() (string, error) { return userBin, nil },
		sysBinPath: sysBin,
		cwd:        func() (string, error) { return repo, nil },
		rebuildZn: func(top, commit, dst string) error {
			rebuiltTop, rebuiltCommit, rebuiltOut = top, commit, dst
			return os.MkdirAll(filepath.Dir(dst), 0o755)
		},
	}
	if code := runInstall(d, nil); code != 0 {
		t.Fatalf("runInstall root from userBin exit %d: %s", code, errOut.String())
	}
	if rebuiltTop != repo || rebuiltCommit != wantCommit || rebuiltOut != sysBin {
		t.Fatalf("rebuildZn = (%q, %q, %q), want (%q, %q, %q)", rebuiltTop, rebuiltCommit, rebuiltOut, repo, wantCommit, sysBin)
	}
}

func gitStdout(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(cleanGitEnv(os.Environ()), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func TestParseVersionCommit(t *testing.T) {
	t.Parallel()
	sha := "0123456789abcdef0123456789abcdef01234567"
	cases := []struct {
		name string
		out  string
		want string
	}{
		{"full z-nile field", "zn " + sha[:12] + " darwin/arm64 payload abcd lune ef01 (bin pin) z-nile " + sha + "\n", sha},
		{"short prefix only", "zn " + sha[:12] + " darwin/arm64 payload abcd lune ef01 (bin pin)\n", sha[:12]},
		{"non-hex build id", "zn dev darwin/arm64 payload none\n", ""},
		{"empty output", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := release.ParseVersionCommit(c.out); got != c.want {
				t.Fatalf("release.ParseVersionCommit(%q) = %q, want %q", c.out, got, c.want)
			}
		})
	}
}

// c0524: a checkout's zn carries no assets, so install never copies it: it builds origin/main's zn with origin/main's
// znbuild.sh onto the target, and refuses (exit 4) a checkout with no origin/main holding znbuild.sh.
func TestInstallFromACheckoutBuildsOriginMain(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	repo := filepath.Join(dir, "repo")
	gitOut(t, dir, "init", "-q", "-b", "main", repo)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "lib", "znbuild.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-q", "-m", "seed znbuild")
	home := filepath.Join(dir, "home")
	userBin := filepath.Join(home, ".local", "bin", "zn")
	self := filepath.Join(repo, ".cache", "bin", "zn")
	var errOut bytes.Buffer
	var rebuilt []string
	d := deps{
		hasAssets:  func() bool { return false },
		env:        []string{"HOME=" + home, "PATH=" + filepath.Dir(userBin) + ":/usr/local/bin:/usr/bin"},
		stdout:     &bytes.Buffer{},
		stderr:     &errOut,
		getuid:     func() int { return 501 },
		executable: func() (string, error) { return self, nil },
		sysBinPath: filepath.Join(dir, "usr", "local", "bin", "zn"),
		cwd:        func() (string, error) { return repo, nil },
		shimTop:    repo,
		rebuildZn: func(top, commit, dst string) error {
			rebuilt = append(rebuilt, top, commit, dst)
			return nil
		},
		refreshSkills: func(bin, h string) error {
			return nil
		},
	}
	if code := runInstall(d, nil); code != exitRefused || !strings.Contains(errOut.String(), "no origin/main") || rebuilt != nil {
		t.Fatalf("no origin: exit %d, rebuilt %v, stderr %q", code, rebuilt, errOut.String())
	}
	origin := filepath.Join(dir, "origin.git")
	gitOut(t, dir, "init", "--bare", "-q", "-b", "main", origin)
	gitOut(t, repo, "remote", "add", "origin", origin)
	gitOut(t, repo, "push", "-q", "-u", "origin", "main")
	want := gitStdout(t, repo, "log", "-1", "--format=%H", "origin/main", "--", "z-nile")
	errOut.Reset()
	if code := runInstall(d, nil); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if len(rebuilt) != 3 || rebuilt[0] != repo || rebuilt[1] != want || rebuilt[2] != userBin {
		t.Fatalf("rebuilt %v, want [%s %s %s]", rebuilt, repo, want, userBin)
	}
	if _, err := os.Stat(userBin); err == nil {
		t.Error("the checkout's own zn was copied")
	}
}

func TestInstallSkillsOnlyRefusesCheckoutBinary(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	var errOut bytes.Buffer
	d := deps{
		hasAssets: func() bool { return false },
		env:       []string{"HOME=" + filepath.Join(dir, "home")},
		stdout:    &bytes.Buffer{},
		stderr:    &errOut,
		getuid:    func() int { return 501 },
	}
	if code := runInstall(d, []string{"--skills-only"}); code != exitRefused || !strings.Contains(errOut.String(), "./zn install") {
		t.Fatalf("checkout --skills-only: code=%d stderr=%q", code, errOut.String())
	}
}

func TestInstallRebuiltStandaloneRefreshesFromTarget(t *testing.T) {
	t.Parallel()
	dir := resolved(t)
	repo := filepath.Join(dir, "repo")
	origin := filepath.Join(dir, "origin.git")
	gitOut(t, dir, "init", "--bare", "-q", "-b", "main", origin)
	gitOut(t, dir, "clone", "-q", origin, repo)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "lib", "znbuild.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-q", "-m", "seed")
	gitOut(t, repo, "push", "-q", "-u", "origin", "main")

	home := filepath.Join(dir, "home")
	userBin := filepath.Join(home, ".local", "bin", "zn")
	if err := os.MkdirAll(filepath.Dir(userBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userBin, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var refreshedBin, refreshedHome string
	embeddedCalled := false
	d := deps{
		hasAssets:  func() bool { return true },
		env:        []string{"HOME=" + home, "PATH=" + filepath.Dir(userBin) + ":/usr/local/bin:/usr/bin"},
		stdout:     &bytes.Buffer{},
		stderr:     &bytes.Buffer{},
		getuid:     func() int { return 501 },
		executable: func() (string, error) { return userBin, nil },
		sysBinPath: filepath.Join(dir, "usr", "local", "bin", "zn"),
		cwd:        func() (string, error) { return repo, nil },
		rebuildZn:  func(top, commit, dst string) error { return nil },
		embeddedSkills: func() map[string][]byte {
			embeddedCalled = true
			return map[string][]byte{"z-idea/SKILL.md": []byte("stale")}
		},
		refreshSkills: func(bin, h string) error {
			refreshedBin, refreshedHome = bin, h
			return nil
		},
	}
	if code := runInstall(d, nil); code != 0 {
		t.Fatalf("runInstall rebuilt standalone exit %d", code)
	}
	if embeddedCalled {
		t.Fatal("rebuilt standalone must refresh skills from target, not old embedded skills")
	}
	if refreshedBin != userBin || refreshedHome != home {
		t.Fatalf("refreshSkills(%q, %q), want (%q, %q)", refreshedBin, refreshedHome, userBin, home)
	}
}

func TestPlanSkillRefreshAndEdgeCases(t *testing.T) {
	t.Parallel()
	c1 := strings.Repeat("a", 40)
	c2 := strings.Repeat("b", 40)
	// Foreign-owned binary never refreshes skills.
	if p := planSkillRefresh(skillRefreshInput{CurrentUID: 501, OriginZnileCommit: c2, UserBinExists: true, UserBinOwner: 502, UserSkillsCurrent: false}); p.RefreshUserSkills {
		t.Fatal("foreign owner must not refresh skills")
	}
	// Root never refreshes user skills.
	if p := planSkillRefresh(skillRefreshInput{CurrentUID: 0, OriginZnileCommit: c2, UserBinExists: true, UserBinOwner: 0, BinaryRebuilt: true}); p.RefreshUserSkills {
		t.Fatal("root must not refresh user skills")
	}
	// Current skills and not rebuilt -> skip.
	if p := planSkillRefresh(skillRefreshInput{CurrentUID: 501, OriginZnileCommit: c1, UserBinExists: true, UserBinOwner: 501, UserSkillsCurrent: true}); p.RefreshUserSkills {
		t.Fatal("current skills must not refresh")
	}
	// Failed rebuild skips refreshSkillsFor.
	dir := resolved(t)
	home := filepath.Join(dir, "home")
	os.MkdirAll(home, 0o755)
	userBin := filepath.Join(home, ".local", "bin", "zn")
	refreshCalls := 0
	d := deps{
		env:               []string{"HOME=" + home, "PATH=/usr/bin:/bin"},
		stderr:            &bytes.Buffer{},
		getuid:            func() int { return 501 },
		sysBinPath:        filepath.Join(dir, "sys-zn"),
		originZnileCommit: func(string) string { return c2 },
		statOwner:         func(p string) (bool, int) { return p == userBin, 501 },
		binVersionCommit:  func(string) string { return c1 },
		rebuildZn:         func(string, string, string) error { return os.ErrPermission },
		refreshSkills:     func(string, string) error { refreshCalls++; return nil },
	}
	if rc := refreshAfterExit0(d, dir, "sync"); rc != 1 || refreshCalls != 0 {
		t.Fatalf("failed rebuild: rc=%d refreshCalls=%d (want 1, 0)", rc, refreshCalls)
	}
	// Matching commit with missing/stale skills refreshes from userBin without rebuild.
	rebuildCalls := 0
	d.originZnileCommit = func(string) string { return c1 }
	d.rebuildZn = func(string, string, string) error { rebuildCalls++; return nil }
	d.userSkillsCurrent = func(string, string) bool { return false }
	if rc := refreshAfterExit0(d, dir, "done"); rc != 0 || rebuildCalls != 0 || refreshCalls != 1 {
		t.Fatalf("stale skills: rc=%d rebuildCalls=%d refreshCalls=%d (want 0, 0, 1)", rc, rebuildCalls, refreshCalls)
	}
}

func TestWithinFenceCachePrefixAndSymlinkEscape(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	realFence := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(filepath.Join(realFence, ".cache", "fx"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	// Symlinked prefix to fence with fresh non-existent HOME/.claude/skills inside .cache.
	fenceAlias := filepath.Join(base, "repo-alias")
	if err := os.Symlink(realFence, fenceAlias); err != nil {
		t.Fatal(err)
	}
	freshTarget := filepath.Join(fenceAlias, ".cache", "fx", "home", ".claude", "skills")
	if !withinFenceCache(fenceAlias, freshTarget) {
		t.Fatalf("fresh target %q under symlinked fence prefix %q should be allowed", freshTarget, fenceAlias)
	}
	// Symlinked HOME inside .cache pointing outside must be refused.
	escapeHome := filepath.Join(realFence, ".cache", "link-home")
	if err := os.Symlink(outside, escapeHome); err != nil {
		t.Fatal(err)
	}
	escapeTarget := filepath.Join(escapeHome, ".claude", "skills")
	if withinFenceCache(realFence, escapeTarget) {
		t.Fatalf("symlink escape target %q must be refused under fence %q", escapeTarget, realFence)
	}
}

func TestOsRefreshSkillsForwardsWarningsWithoutDuplicatingErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	warnBin := filepath.Join(dir, "warn-zn")
	if err := os.WriteFile(warnBin, []byte("#!/bin/sh\necho 'zn install: warning: collision' >&2\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	if err := osRefreshSkills(warnBin, dir, os.Environ(), &errOut); err != nil {
		t.Fatalf("warnBin err=%v", err)
	}
	if !strings.Contains(errOut.String(), "warning: collision") {
		t.Fatalf("expected collision warning forwarded, got %q", errOut.String())
	}
	failBin := filepath.Join(dir, "fail-zn")
	if err := os.WriteFile(failBin, []byte("#!/bin/sh\necho 'zn install: boom' >&2\nexit 4\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	err := osRefreshSkills(failBin, dir, os.Environ(), &errOut)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom error, got %v", err)
	}
	if errOut.Len() != 0 {
		t.Fatalf("non-zero exit must not also write directly to stderr (got %q)", errOut.String())
	}
}
