package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"znile/internal/host"
)

// engineRun is what a host-allowed command run in a tracker saw: the folder it ran in and its environment.
type engineRun struct {
	dir string
	env []string
}

// watchHost records, through the fake's onHostNative, where a command run in a host's tracker runs and with what.
func watchHost(t *testing.T, f *fake) *engineRun {
	t.Helper()
	r := &engineRun{}
	f.d.onHostNative = func(dir string, env []string) { r.dir, r.env = dir, env }
	return r
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // bounded, like every process a test starts
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var env []string
	for _, e := range os.Environ() { // N10(c): no GIT_* of the caller's, a hook's GIT_DIR included
		if !strings.HasPrefix(e, "GIT_") {
			env = append(env, e)
		}
	}
	cmd.Env = append(env, "GIT_TEMPLATE_DIR="+gitTemplate(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@x.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@x.invalid")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\n%s%s", args, err, out, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func openHost(t *testing.T, dir string) *host.Repo {
	t.Helper()
	r, err := host.Open(dir, dir, filepath.Join(dir, ".cache", "nohooks"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A, B: in a host with a tracker, the capture and tracker-only commands read and write the tracker, publish to the
// tracker's origin/main, and leave the host's tree, refs and config exactly as they were. The engine is the real one.
func TestTrackerCommandsWorkFromAHostAndLeaveItUntouched(t *testing.T) {
	t.Parallel()
	f, hostDir, bare := initHost(t)
	if code := run([]string{"init", bare}, f.d); code != 0 {
		t.Fatalf("init: exit %d: %s", code, f.errOut.String())
	}
	f.out.Reset()
	os.MkdirAll(filepath.Join(hostDir, "src"), 0o755)
	f.d.cwd = func() (string, error) { return filepath.Join(hostDir, "src"), nil }
	eng := watchHost(t, f)
	hostSnap, err := openHost(t, hostDir).Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	step := func(args ...string) string {
		t.Helper()
		f.out.Reset()
		f.errOut.Reset()
		if code := run(args, f.d); code != 0 {
			t.Fatalf("zn %v: exit %d\nstdout %s\nstderr %s", args, code, f.out.String(), f.errOut.String())
		}
		if st := gitOut(t, hostDir, "status", "--porcelain"); st != "" {
			t.Errorf("zn %v: host status %q", args, st)
		}
		after, err := openHost(t, hostDir).Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if d := host.Diff(hostSnap, after); len(d) != 0 {
			t.Errorf("zn %v changed the host: %v", args, d)
		}
		return f.out.String()
	}
	out := step("new", "issue", "f", "first-thing", "--desc", "a first thing")
	m := regexp.MustCompile(`^/\S+/(\.trackers/up/issues/(f0001))/f0001\.md\n$`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("new printed %q", out)
	}
	id, item := m[2], m[1]+"/"+m[2]+".md"
	if eng.dir != filepath.Join(hostDir, ".trackers", ".worktree", "zn") {
		t.Errorf("the command ran in %s", eng.dir)
	}
	if !strings.Contains(strings.Join(eng.env, "\n")+"\n", "ZN_TOP="+eng.dir+"\n") {
		t.Errorf("ZN_TOP is not the standing worktree: %v", eng.env)
	}
	if files := gitOut(t, bare, "ls-tree", "-r", "--name-only", "main"); !strings.Contains(files, item) {
		t.Errorf("the tracker's main lacks the new ticket:\n%s", files)
	}
	if gitOut(t, bare, "log", "-1", "--format=%s", "main") == "" || gitOut(t, bare, "rev-list", "--count", "main") != "2" {
		t.Errorf("the tracker's main has %s commits, want the skeleton and the new ticket", gitOut(t, bare, "rev-list", "--count", "main"))
	}
	if out := step("list"); !strings.Contains(out, id) || !strings.Contains(out, "First thing") {
		t.Errorf("list: %q", out)
	}
	if out := step("audit"); !strings.Contains(out, "0 errors") {
		t.Errorf("audit: %q", out)
	}
	step("status", id)
	if out := step("guesses", id); !strings.Contains(out, id) {
		t.Errorf("guesses: %q", out)
	}
	// a second machine's view: another clone of the tracker lists the same ticket
	other := filepath.Join(resolved(t), "other")
	gitOut(t, filepath.Dir(other), "clone", "-q", bare, other)
	if !strings.Contains(gitOut(t, other, "ls-tree", "-r", "--name-only", "origin/main"), id) {
		t.Error("a fresh clone of the tracker does not hold the ticket")
	}
}

// A: in a repository without a host .trackers/, a command runs at the physical top with ZN_TOP and a relative ZN_CWD;
// outside every repository it runs in the caller's folder with neither. An unknown command is refused (exit 1).
func TestWithNoTrackerACommandRunsAtTheTop(t *testing.T) {
	t.Parallel()
	plain := resolved(t)
	gitOut(t, plain, "init", "-q", "-b", "main")
	like := resolved(t)
	gitOut(t, like, "init", "-q", "-b", "main")
	os.MkdirAll(filepath.Join(like, ".trackers", "z-nile", "issues"), 0o755)
	os.MkdirAll(filepath.Join(like, "z-nile", "go", "cmd", "zn"), 0o755)
	os.WriteFile(filepath.Join(like, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644)
	os.WriteFile(filepath.Join(like, "z-nile", "projects.toml"), []byte("x"), 0o644)
	outside := resolved(t)
	for p := outside; p != filepath.Dir(p); p = filepath.Dir(p) {
		if _, err := os.Stat(filepath.Join(p, ".trackers")); err == nil {
			if dir, err := filepath.EvalSymlinks("/bin"); err == nil {
				outside = dir
			}
			break
		}
	}
	cases := []struct {
		name    string
		dir     string
		wantTop string
		wantCwd string
	}{
		{"plain", plain, plain, ""},
		{"like pickman", like, like, ""},
		{"like pickman, inside", filepath.Join(like, "z-nile"), like, "z-nile"},
		{"outside", outside, "", ""},
	}
	for _, c := range cases {
		f := newFake(t, true)
		f.d.cwd = func() (string, error) { return c.dir, nil }
		if code := run([]string{"no-such-command", "--all"}, f.d); code != 1 || !strings.HasPrefix(f.errOut.String(), "unknown command: no-such-command\n") {
			t.Errorf("%s: exit %d: %q", c.name, code, f.errOut.String())
		}
		dir, env := topEnv(f.d, f.d.env)
		gotTop, gotCwd := envLookup(env, "ZN_TOP"), envLookup(env, "ZN_CWD")
		if c.wantTop == "" {
			if dir != c.dir || gotTop != "" || gotCwd != "" {
				t.Errorf("%s: ran in %q with ZN_TOP=%q ZN_CWD=%q, want the caller's folder and neither", c.name, dir, gotTop, gotCwd)
			}
		} else if dir != c.wantTop || gotTop != c.wantTop || gotCwd != c.wantCwd {
			t.Errorf("%s: ran in %q with ZN_TOP=%q ZN_CWD=%q, want (%q, %q)", c.name, dir, gotTop, gotCwd, c.wantTop, c.wantCwd)
		}
	}
}

// G4, c0524: a checkout's zn started by the root ./zn shim runs in the shim's checkout (ZN_LAUNCHER_TOP), whatever the
// caller's folder (the caller's folder relative to it when inside, else its root), and passes ZN_LAUNCHER_TOP to no
// program; `work` from another worktree of the same repository runs in that worktree. A standalone zn ignores
// ZN_LAUNCHER_TOP and ZN_CALLER_CWD and resolves from the caller's folder alone (f0480).
func TestTheLauncherNamesTheCheckout(t *testing.T) {
	t.Parallel()
	checkout := resolved(t)
	gitOut(t, checkout, "init", "-q", "-b", "main")
	gitOut(t, checkout, "commit", "-q", "--allow-empty", "-m", "seed")
	sub := filepath.Join(checkout, "pickman", "src")
	os.MkdirAll(sub, 0o755)
	other := resolved(t)
	gitOut(t, other, "init", "-q", "-b", "main")
	wt := filepath.Join(resolved(t), "wt")
	gitOut(t, checkout, "worktree", "add", "-q", "--detach", wt)
	outside := resolved(t)
	cases := []struct {
		name, cwd, cmd   string
		assets           bool
		wantTop, wantRel string
	}{
		{"inside", sub, "list", false, checkout, "pickman/src"},
		{"outside every repository", outside, "list", false, checkout, ""},
		{"another repository", other, "list", false, checkout, ""},
		{"another worktree", wt, "list", false, checkout, ""},
		{"work from another worktree", wt, "work", false, wt, ""},
		{"standalone ignores the launcher", other, "list", true, other, ""},
	}
	for _, c := range cases {
		f := newFake(t, c.assets)
		f.d.env = append(f.d.env, "ZN_LAUNCHER_TOP="+checkout, "ZN_CALLER_CWD="+checkout)
		f.d.cwd = func() (string, error) { return c.cwd, nil }
		d := withLauncher([]string{c.cmd}, f.d)
		if envLookup(d.env, "ZN_LAUNCHER_TOP") != "" {
			t.Errorf("%s: ZN_LAUNCHER_TOP reaches the commands", c.name)
		}
		if c.assets && envLookup(d.env, "ZN_CALLER_CWD") != "" {
			t.Errorf("%s: a standalone zn passes ZN_CALLER_CWD on", c.name)
		}
		dir, env := topEnv(d, d.env)
		if dir != c.wantTop || envLookup(env, "ZN_TOP") != c.wantTop || envLookup(env, "ZN_CWD") != c.wantRel {
			t.Errorf("%s: ran in %q with ZN_TOP=%q ZN_CWD=%q, want (%q, %q)", c.name, dir, envLookup(env, "ZN_TOP"), envLookup(env, "ZN_CWD"), c.wantTop, c.wantRel)
		}
	}
}

// C: a tracker that cannot be used stops the command before it runs, naming the cause (exit 4), and changes nothing;
// --help still prints.
func TestARefusedTrackerStopsBeforeTheEngine(t *testing.T) {
	t.Parallel()
	f, hostDir, bare := initHost(t)
	if code := run([]string{"init", bare}, f.d); code != 0 {
		t.Fatalf("init: %s", f.errOut.String())
	}
	tr := filepath.Join(hostDir, ".trackers")
	// round 3 (N4(a)): the registry is judged on the main Prepare fetched, so the removal is pushed, not only made local
	gitOut(t, tr, "rm", "-q", "z-nile/projects.toml")
	gitOut(t, tr, "commit", "-q", "-m", "drop it")
	gitOut(t, tr, "push", "-q", "origin", "HEAD:main")
	f = &fake{d: f.d}
	f.out.Reset()
	f.d.stdout, f.d.stderr = &f.out, &f.errOut
	eng := watchHost(t, f)
	hostBefore, _ := openHost(t, hostDir).Snapshot()
	if code := run([]string{"status"}, f.d); code != exitRefused {
		t.Errorf("exit %d", code)
	}
	if eng.dir != "" {
		t.Error("the command ran")
	}
	if !strings.Contains(f.errOut.String(), "z-nile/projects.toml") {
		t.Errorf("stderr %q does not name the missing registry", f.errOut.String())
	}
	if _, err := os.Lstat(filepath.Join(tr, ".worktree")); err == nil {
		t.Error("a refusal made a worktree")
	}
	after, _ := openHost(t, hostDir).Snapshot()
	if d := host.Diff(hostBefore, after); len(d) != 0 {
		t.Errorf("host changed: %v", d)
	}
	f.errOut.Reset()
	if code := run([]string{"--help"}, f.d); code != 0 || !strings.Contains(f.out.String(), "usage: ./zn <command>") {
		t.Errorf("--help: exit %d: %q", code, f.out.String())
	}
}

func TestProjectForResolvesTrackersSubdir(t *testing.T) {
	t.Parallel()
	work := resolved(t)
	homes := []string{"pickman", "z-nile"}
	cases := []struct {
		cwd  string
		want string
	}{
		{filepath.Join(work, "pickman", "src"), "pickman"},
		{filepath.Join(work, ".trackers", "pickman"), "pickman"},
		{filepath.Join(work, ".trackers", "pickman", "issues", "c0001"), "pickman"},
		{filepath.Join(work, ".trackers", "z-nile", "rafts"), "z-nile"},
		{filepath.Join(work, ".trackers"), ""},
		{filepath.Join(work, ".trackers", "other"), ""},
	}
	for _, c := range cases {
		if got := projectFor(homes, c.cwd, work); got != c.want {
			t.Errorf("projectFor(%q) = %q, want %q", c.cwd, got, c.want)
		}
	}
}

func TestProjectForRootCatchAll(t *testing.T) {
	t.Parallel()
	work := resolved(t)
	hostDir := resolved(t)
	cases := []struct {
		name  string
		homes []string
		cwd   string
		want  string
	}{
		{"root tracker dir with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, ".trackers", "__root__"), ".trackers/__root__"},
		{"root tracker issue with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, ".trackers", "__root__", "issues", "f0001"), ".trackers/__root__"},
		{"named tracker dir with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, ".trackers", "pickman", "issues", "c0001"), "pickman"},
		{"named home dir with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, "pickman", "src"), "pickman"},
		{"shared .trackers parent with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, ".trackers"), ".trackers"},
		{"unregistered .trackers subdir with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, ".trackers", "other"), ".trackers"},
		{"unowned subdir inside work with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, "docs"), "docs"},
		{"nested unowned subdir inside work with root home", []string{".", "pickman", "z-nile"}, filepath.Join(work, "oldproj", ".tracker"), "oldproj/.tracker"},
		{"worktree root with root home", []string{".", "pickman", "z-nile"}, work, ""},
		{"multi-project host dir with root home", []string{".", "pickman"}, filepath.Join(hostDir, "src"), ".trackers"},
		{"root tracker dir without root home", []string{"pickman", "z-nile"}, filepath.Join(work, ".trackers", "__root__"), ""},
		{"root tracker issue without root home", []string{"pickman", "z-nile"}, filepath.Join(work, ".trackers", "__root__", "issues", "f0001"), ""},
		{"shared .trackers parent without root home", []string{"pickman", "z-nile"}, filepath.Join(work, ".trackers"), ""},
		{"multi-project host dir without root home", []string{"pickman", "z-nile"}, filepath.Join(hostDir, "src"), ""},
		{"sole root project at worktree root returns empty", []string{"."}, work, ""},
		{"sole root project in host dir returns empty", []string{"."}, filepath.Join(hostDir, "src"), ""},
		{"sole root project in unowned work subdir returns rel", []string{"."}, filepath.Join(work, "docs"), "docs"},
		{"sole root project in .trackers parent returns .trackers", []string{"."}, filepath.Join(work, ".trackers"), ".trackers"},
		{"sole root project inside .trackers/__root__", []string{"."}, filepath.Join(work, ".trackers", "__root__", "issues", "f0001"), ".trackers/__root__"},
	}
	for _, c := range cases {
		if got := projectFor(c.homes, c.cwd, work); got != c.want {
			t.Errorf("%s: projectFor(%v, %q) = %q, want %q", c.name, c.homes, c.cwd, got, c.want)
		}
	}
}
