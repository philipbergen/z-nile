package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/cmd/stateutil"
	"znile/internal/fxtree"
	"znile/internal/gitx"
	"znile/internal/livecmd"
)

// fake is a run with a recording replaceWith (the live launcher's exec) and a controlled environment.
type fake struct {
	d      deps
	out    bytes.Buffer
	errOut bytes.Buffer
	execs  []execCall
	err    error // what the fake replaceWith returns
}

type execCall struct {
	path string
	argv []string
	env  []string
}

// newFake is a run of a standalone zn (one that carries its assets) or of a checkout's.
func newFake(t *testing.T, standalone bool) *fake {
	f := &fake{}
	f.d = deps{
		hasAssets: func() bool { return standalone },
		extractApp: func(cacheRoot string, _ int) (string, error) { // a test binary carries no app: a stand-in
			root := filepath.Join(cacheRoot, "zn", "test")
			if err := os.MkdirAll(filepath.Join(root, "z-nile", "app"), 0o700); err != nil {
				return "", err
			}
			return root, os.WriteFile(appPageOf(root), []byte("<html></html>\n"), 0o600)
		},
		replaceWith: func(path string, argv, env []string) error {
			f.execs = append(f.execs, execCall{path, argv, env})
			return f.err
		},
		env:    []string{"HOME=" + resolved(t), "PATH=/usr/bin:/bin"},
		cwd:    func() (string, error) { return resolved(t), nil },
		stdout: &f.out,
		stderr: &f.errOut,
	}
	return f
}

// gitTemplate is the init template of every fixture repository (TestMain), a folder of its own, given to the test helpers'
// own git calls through GIT_TEMPLATE_DIR. It is in no git config: the HOME the code under test sees holds an identity only.
var gitTemplatePath string

var gitTemplateOnce sync.Once

// gitTemplate is the folder, made on first use (the helper processes the tests start run TestMain too, and must leave nothing
// behind): an exclude file and an empty hooks folder, which a test writes a hook into. A failure to make it stops the run.
func gitTemplate() string {
	gitTemplateOnce.Do(func() {
		d, err := os.MkdirTemp("", "zn-gittemplate-")
		if err == nil {
			gitTemplatePath = d
			err = os.MkdirAll(filepath.Join(d, "info"), 0o755)
		}
		if err == nil {
			err = os.MkdirAll(filepath.Join(d, "hooks"), 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(d, "info", "exclude"), []byte("# fixture\n"), 0o644)
		}
		if err != nil {
			panic(fmt.Sprintf("the git template of the fixtures could not be made: %v", err))
		}
	})
	return gitTemplatePath
}

// TestMain gives every test of this package one environment, set before any test runs, so the tests can run in
// parallel without setting a variable: PATH with a decoy lune and perl first (each logs its calls to decoyCalls, so a
// test sees zn never ran them) and a stub ssh (no test reaches a network), and a HOME whose git config holds an
// identity and nothing else (zn init commits as the user). The PATH the binary started with stays in startPath.
func TestMain(m *testing.M) {
	startPath = os.Getenv("PATH")
	fxtree.Sweep(os.TempDir(), time.Hour) // the templates of killed runs, which never released them (c0179)
	decoy, err := os.MkdirTemp("", "zn-decoy-")
	if err == nil {
		decoyCalls = filepath.Join(decoy, "calls.log")
		err = os.WriteFile(filepath.Join(decoy, "lune"), []byte("#!/bin/sh\necho \"lune $*\" >> '"+decoyCalls+"'\nexit 97\n"), 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(decoy, "perl"), []byte("#!/bin/sh\necho \"perl $*\" >> '"+decoyCalls+"'\nexec /usr/bin/perl \"$@\"\n"), 0o755)
	}
	if err == nil { // and an ssh that never reaches a network: it refuses, as a key nobody can unlock would (decoySSH)
		decoySSHPids = filepath.Join(decoy, "pids")
		err = os.WriteFile(filepath.Join(decoy, "ssh"), []byte(decoySSH(decoy)), 0o755)
	}
	home, err2 := os.MkdirTemp("", "zn-home-")
	if err2 == nil {
		home, err2 = filepath.EvalSymlinks(home)
	}
	if err2 == nil {
		err2 = os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = T\n\temail = t@users.noreply.github.com\n"), 0o644)
	}
	if err != nil || err2 != nil {
		fmt.Fprintln(os.Stderr, err, err2)
		os.Exit(2)
	}
	os.Setenv("PATH", gitx.PreferRealGitPath(decoy+":/usr/bin:/bin"))
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	// a test binary carries no templates (no -tags zn_assets): a host's tracker gets this checkout's
	stateutil.Templates = checkoutTemplate
	code := m.Run()
	for _, d := range []string{hostTemplate.dir, initedTemplate.dir, gitTemplatePath} {
		if d != "" {
			fxtree.Release(d)
		}
	}
	os.RemoveAll(decoy)
	os.RemoveAll(home)
	os.Exit(code)
}

// resolved is a fresh folder with no link in its path (macOS's /var is one), so paths in messages are comparable.
func resolved(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// startPath is the PATH the test binary started with (TestMain), where a test that builds zn finds go.
var startPath string

// checkoutRoot is the checkout this module is in: the first folder up from here holding z-nile/go/cmd/zn/main.go.
func checkoutRoot(t *testing.T) string {
	t.Helper()
	// affected: zn, z-nile/lib
	d, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for ; d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "cmd", "zn", "main.go")); err == nil {
			return d
		}
	}
	t.Fatal("no checkout holds this module")
	return ""
}

// checkoutTemplate reads z-nile/templates/<rel> of the checkout this module is in.
func checkoutTemplate(rel string) ([]byte, bool) {
	// affected: z-nile/templates
	d, err := filepath.Abs(".")
	if err != nil {
		return nil, false
	}
	for ; d != filepath.Dir(d); d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, "z-nile", "templates", filepath.FromSlash(rel))); err == nil {
			return b, true
		}
	}
	return nil, false
}

func homeOf(f *fake) string {
	for _, e := range f.d.env {
		if v, ok := strings.CutPrefix(e, "HOME="); ok {
			return v
		}
	}
	return ""
}

// c0524: version runs in Go, names the platform and "native", and writes nothing, in a standalone zn and a checkout's.
func TestVersionRunsInGoWithoutExtracting(t *testing.T) {
	t.Parallel()
	for _, standalone := range []bool{true, false} {
		f := newFake(t, standalone)
		if code := run([]string{"version"}, f.d); code != 0 {
			t.Fatalf("exit %d: %s", code, f.errOut.String())
		}
		if got, want := f.out.String(), versionLine()+"\n"; got != want || !strings.HasPrefix(got, "zn ") || !strings.Contains(got, " native") || strings.Contains(got, "lune") {
			t.Fatalf("version printed %q, want %q", got, want)
		}
		if len(f.execs) != 0 {
			t.Fatal("version started a program")
		}
		if _, err := os.Stat(filepath.Join(homeOf(f), ".cache")); err == nil {
			t.Fatal("version wrote a cache")
		}
		if code := run([]string{"version", "--x"}, f.d); code != 2 {
			t.Errorf("version with an argument: exit %d", code)
		}
	}
}

// c0524: a stamped build names its z-nile commit; an unstamped one does not.
func TestVersionLineNamesTheCommit(t *testing.T) {
	t.Parallel()
	line := versionLine()
	if znileCommit == "" && strings.Contains(line, "z-nile") {
		t.Errorf("an unstamped build: %q", line)
	}
	if !strings.HasSuffix(strings.SplitN(line, " z-nile ", 2)[0], " native") {
		t.Errorf("%q does not end its platform with native", line)
	}
}

// c0524: bare zn, -h, --help and help print the usage on stdout and exit 0; it names the new commands and never the
// removed gate-queue.
func TestHelpPrintsTheUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"-h"}, {"--help"}, {"help"}} {
		f := newFake(t, false)
		if code := run(args, f.d); code != 0 || f.errOut.Len() != 0 {
			t.Fatalf("%q: exit %d: %s", args, code, f.errOut.String())
		}
		out := f.out.String()
		if !strings.HasPrefix(out, "usage: zn <command>") {
			t.Fatalf("%q printed %q", args, out)
		}
		for _, name := range []string{"reach-check", "replace-file", "wrap", "settings", "proof-cache", "static-cache", "local-limit", "watch-trace"} {
			if !strings.Contains(out, "\n  "+name+" ") {
				t.Errorf("%q: the usage does not name %s", args, name)
			}
		}
		if strings.Contains(out, "gate-queue") {
			t.Errorf("%q: the usage names gate-queue", args)
		}
	}
}

// c0524: an unknown command, the removed gate-queue among them, is refused on stderr with exit 1 and a hint.
func TestAnUnknownCommandIsRefused(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"gate-queue", "no-such-command"} {
		f := newFake(t, true)
		if code := run([]string{name, "--all"}, f.d); code != 1 {
			t.Errorf("%s: exit %d", name, code)
		}
		if want := "unknown command: " + name + "\n"; !strings.HasPrefix(f.errOut.String(), want) || !strings.Contains(f.errOut.String(), "--help") || f.out.Len() != 0 {
			t.Errorf("%s: stdout %q stderr %q", name, f.out.String(), f.errOut.String())
		}
	}
}

func TestWorkUI(t *testing.T) {
	t.Parallel()
	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "z-nile", "skills", "z-work", "SKILL.md"), "# Work\n")
	inRepo := func(t *testing.T) *fake {
		f := newFake(t, true)
		f.d.cwd = func() (string, error) { return repo, nil }
		return f
	}
	// 1. Clean human TTY passes --owner, --open, --url-stderr.
	var gotArgs []string
	f := inRepo(t)
	f.d.stdinIsTTY = func() bool { return true }
	f.d.stdoutIsTTY = func() bool { return true }
	f.d.runApp = func(args []string, opts livecmd.Options) int {
		gotArgs = append([]string(nil), args...)
		return 0
	}
	if code := run([]string{"work", "--ui"}, f.d); code != 0 {
		t.Fatalf("clean TTY work --ui: code=%d err=%s", code, f.errOut.String())
	}
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "--open") || !strings.Contains(joined, "--url-stderr") || !strings.Contains(joined, "--owner") {
		t.Fatalf("expected --open --url-stderr --owner, got %v", gotArgs)
	}

	// 2. Non-TTY omits --owner.
	gotArgs = nil
	g := inRepo(t)
	g.d.stdinIsTTY = func() bool { return false }
	g.d.stdoutIsTTY = func() bool { return false }
	g.d.runApp = func(args []string, opts livecmd.Options) int {
		gotArgs = append([]string(nil), args...)
		return 0
	}
	if code := run([]string{"work", "--ui"}, g.d); code != 0 {
		t.Fatalf("non-TTY work --ui: code=%d err=%s", code, g.errOut.String())
	}
	for _, a := range gotArgs {
		if a == "--owner" {
			t.Fatalf("non-TTY work --ui must not pass --owner, got %v", gotArgs)
		}
	}

	// 3. Agent env in TTY omits --owner.
	for _, marker := range []string{"CLAUDECODE=1", "ZN_DISPATCH=1", "AI_AGENT=1", "ZN_WORKER=claude-1"} {
		gotArgs = nil
		h := inRepo(t)
		h.d.stdinIsTTY = func() bool { return true }
		h.d.stdoutIsTTY = func() bool { return true }
		h.d.env = append(append([]string(nil), h.d.env...), marker)
		h.d.runApp = func(args []string, opts livecmd.Options) int {
			gotArgs = append([]string(nil), args...)
			return 0
		}
		if code := run([]string{"work", "--ui"}, h.d); code != 0 {
			t.Fatalf("%s work --ui: code=%d", marker, code)
		}
		for _, a := range gotArgs {
			if a == "--owner" {
				t.Fatalf("%s work --ui must not pass --owner, got %v", marker, gotArgs)
			}
		}
	}

	// 4. ZN_LIVE=off skips app and warns on stderr.
	called := false
	k := inRepo(t)
	k.d.stdinIsTTY = func() bool { return true }
	k.d.stdoutIsTTY = func() bool { return true }
	k.d.env = append(append([]string(nil), k.d.env...), "ZN_LIVE=off")
	k.d.runApp = func(args []string, opts livecmd.Options) int {
		called = true
		return 0
	}
	if code := run([]string{"work", "--ui"}, k.d); code != 0 {
		t.Fatalf("ZN_LIVE=off work --ui: code=%d", code)
	}
	if called || !strings.Contains(k.errOut.String(), "ZN_LIVE=off") {
		t.Fatalf("ZN_LIVE=off: called=%v err=%q", called, k.errOut.String())
	}

	// 5. Subcommands (next, queue, status, graph) never launch runApp.
	for _, sub := range []string{"next", "queue", "status", "graph"} {
		called = false
		s := inRepo(t)
		s.d.stdinIsTTY = func() bool { return true }
		s.d.stdoutIsTTY = func() bool { return true }
		s.d.runApp = func(args []string, opts livecmd.Options) int {
			called = true
			return 0
		}
		_ = run([]string{"work", sub, "--ui"}, s.d)
		if called {
			t.Fatalf("work %s --ui launched app", sub)
		}
	}
}

func TestReworkNeedsTerminal(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"plain rework", []string{"c0010", "--stage", "design", "--note", "fix"}, true},
		{"standalone lessons", []string{"c0010", "--lessons"}, false},
		{"standalone help", []string{"--help"}, false},
		{"spoof note lessons", []string{"c0010", "--stage", "design", "--note", "--lessons"}, true},
		{"spoof note help", []string{"c0010", "--stage", "design", "--note", "--help"}, true},
		{"spoof stage lessons", []string{"c0010", "--stage", "--lessons"}, true},
		{"spoof unknown flag", []string{"c0010", "--stage", "design", "--note", "hi", "-x", "--lessons"}, true},
		{"spoof dash-dash", []string{"c0010", "--", "--lessons"}, true},
		{"spoof equals flag", []string{"c0010", "--stage=design", "--lessons"}, true},
		{"missing value fails closed", []string{"c0010", "--lessons", "--note"}, true},
		{"unknown flag after lessons", []string{"c0010", "--lessons", "-x"}, true},
	}
	for _, tc := range cases {
		if got := reworkNeedsTerminal(tc.args); got != tc.want {
			t.Errorf("%s (%v): got %v, want %v", tc.name, tc.args, got, tc.want)
		}
	}
}

func TestReworkEnvGuards(t *testing.T) {
	t.Parallel()
	if allowedInAHost([]string{"rework", "c0010", "--stage", "design", "--note", "fix"}) {
		t.Fatal("rework must not be allowed in a host repository")
	}
	// Non-terminal refused
	f := newFake(t, true)
	f.d.cwd = nil
	f.d.stdinIsTTY = func() bool { return false }
	if code := run([]string{"rework", "c0010", "--stage", "design", "--note", "fix"}, f.d); code != 1 {
		t.Fatalf("non-tty exit %d, want 1 (stderr: %q)", code, f.errOut.String())
	}
	if !strings.Contains(f.errOut.String(), "rework is refused without a terminal on stdin") || len(f.execs) != 0 {
		t.Fatalf("unexpected non-tty output %q execs %d", f.errOut.String(), len(f.execs))
	}

	// ZN_DISPATCH refused even with TTY
	f2 := newFake(t, true)
	f2.d.cwd = nil
	f2.d.stdinIsTTY = func() bool { return true }
	f2.d.env = append(f2.d.env, "ZN_DISPATCH=1")
	if code := run([]string{"rework", "c0010", "--stage", "design", "--note", "--lessons"}, f2.d); code != 1 {
		t.Fatalf("dispatch exit %d, want 1 (stderr: %q)", code, f2.errOut.String())
	}
	if !strings.Contains(f2.errOut.String(), "rework is refused while ZN_DISPATCH is set") || len(f2.execs) != 0 {
		t.Fatalf("unexpected dispatch output %q execs %d", f2.errOut.String(), len(f2.execs))
	}

	// ZN_APPROVE_SESSION refused even with TTY
	f3 := newFake(t, true)
	f3.d.cwd = nil
	f3.d.stdinIsTTY = func() bool { return true }
	f3.d.env = append(f3.d.env, "ZN_APPROVE_SESSION=20261120T184000Z-a1b2")
	if code := run([]string{"rework", "c0010", "--stage", "design", "--note", "fix"}, f3.d); code != 1 {
		t.Fatalf("session exit %d, want 1 (stderr: %q)", code, f3.errOut.String())
	}
	if !strings.Contains(f3.errOut.String(), "ZN_APPROVE_SESSION") || len(f3.execs) != 0 {
		t.Fatalf("unexpected session output %q execs %d", f3.errOut.String(), len(f3.execs))
	}

	// Standalone --lessons and --help bypass wrapper terminal guard and run natively in Go
	f4 := newFake(t, true)
	f4Dir := resolved(t)
	if err := os.MkdirAll(filepath.Join(f4Dir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f4Dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f4IssueDir := filepath.Join(f4Dir, ".trackers", "z-nile", "issues", "c0010")
	if err := os.MkdirAll(f4IssueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f4Dir, ".trackers", "next"), []byte("issue 20 a-b-c\nraft 2 d-e-f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f4IssueDir, "c0010.md"), []byte("---\nid: c0010\ntype: chore\ntitle: Demo\nslug: demo\nrisk: easy\nstatus: new-a-b-c\n---\n# c0010\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f4IssueDir, "rework.md"), []byte("# rework\n\n## W1 (design, 2026-12-27T00:00:00Z)\n- guess: none\n- rejected: "+strings.Repeat("0", 64)+"\n- owner: fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, f4Dir, "init", "-q", "-b", "main")
	gitOut(t, f4Dir, "add", "-A")
	gitOut(t, f4Dir, "commit", "-q", "-m", "seed")
	f4.d.cwd = func() (string, error) { return f4Dir, nil }
	f4.d.stdinIsTTY = func() bool { return false }
	if code := run([]string{"rework", "c0010", "--lessons"}, f4.d); code != 0 || len(f4.execs) != 0 || strings.Contains(f4.errOut.String(), "without a terminal") {
		t.Fatalf("--lessons exit %d execs %d err %q", code, len(f4.execs), f4.errOut.String())
	}
	f5 := newFake(t, true)
	f5.d.cwd = nil
	f5.d.stdinIsTTY = func() bool { return false }
	if code := run([]string{"rework", "--help"}, f5.d); code != 0 || len(f5.execs) != 0 || !strings.Contains(f5.out.String(), "usage: rework") {
		t.Fatalf("--help exit %d execs %d out %q err %q", code, len(f5.execs), f5.out.String(), f5.errOut.String())
	}
}

func TestWorkUIOpenAppRefusesDotTestLiveBin(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	marker := filepath.Join(tmp, "ran")
	dotTest := filepath.Join(tmp, "fake.test")
	if err := os.WriteFile(dotTest, []byte("#!/bin/sh\necho ran > '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "alias-bin")
	if err := os.Symlink(dotTest, link); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{dotTest, link} {
		f := newFake(t, false)
		f.d.env = append(f.d.env, "ZN_LIVE_BIN="+bin)
		openApp([]string{"--open"}, f.d)
		if !strings.Contains(f.errOut.String(), "refusing .test ZN_LIVE_BIN") {
			t.Fatalf("openApp(%s): stderr = %q, want refusal", bin, f.errOut.String())
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("openApp(%s) executed a .test binary", bin)
		}
	}
}

func makeMainGitStub(t *testing.T, root, logFile string, failing bool) string {
	t.Helper()
	stubDir := filepath.Join(root, "git-stub")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var body string
	if failing {
		body = fmt.Sprintf("#!/bin/sh\nprintf 'GIT:%%s\\n' \"$*\" >> '%s'\nexit 99\n", logFile)
	} else {
		realGit := gitx.PreferRealGit("/usr/bin/git")
		if _, err := os.Stat(realGit); err != nil {
			realGit = "/usr/bin/git"
		}
		body = fmt.Sprintf("#!/bin/sh\nprintf 'GIT:%%s\\n' \"$*\" >> '%s'\nexec '%s' \"$@\"\n", logFile, realGit)
	}
	if err := os.WriteFile(filepath.Join(stubDir, "git"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return stubDir
}

func TestGitRepoTopNoGitSpawn(t *testing.T) {
	t.Parallel()
	root := resolved(t)
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "sub", "leaf"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a.txt"), "x\n")
	gitOut(t, repo, "add", "a.txt")
	gitOut(t, repo, "commit", "-q", "-m", "seed")

	logFile := filepath.Join(root, "git.log")
	stubDir := makeMainGitStub(t, root, logFile, true)
	env := []string{"PATH=" + stubDir + ":/usr/bin:/bin", "GIT_CEILING_DIRECTORIES=" + root}

	top, rel, ok := gitRepoTop(filepath.Join(repo, "sub", "leaf"), env)
	if !ok || top != repo || rel != "sub/leaf" {
		t.Fatalf("gitRepoTop(sub/leaf) = (%q, %q, %v), want (%q, %q, true)", top, rel, ok, repo, "sub/leaf")
	}
	top, rel, ok = gitRepoTop(repo, env)
	if !ok || top != repo || rel != "" {
		t.Fatalf("gitRepoTop(repo) = (%q, %q, %v), want (%q, \"\", true)", top, rel, ok, repo)
	}
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := gitRepoTop(outside, env); ok {
		t.Fatal("gitRepoTop(outside) unexpectedly succeeded")
	}
	if b, err := os.ReadFile(logFile); err == nil && len(b) > 0 {
		t.Fatalf("gitRepoTop spawned git:\n%s", string(b))
	}
}

func TestGitCommonDirNoGitSpawn(t *testing.T) {
	t.Parallel()
	root := resolved(t)
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a.txt"), "x\n")
	gitOut(t, repo, "add", "a.txt")
	gitOut(t, repo, "commit", "-q", "-m", "seed")
	wt := filepath.Join(root, "wt")
	gitOut(t, repo, "worktree", "add", "-q", "--detach", wt)

	logFile := filepath.Join(root, "git.log")
	stubDir := makeMainGitStub(t, root, logFile, true)
	env := []string{"PATH=" + stubDir + ":/usr/bin:/bin", "GIT_CEILING_DIRECTORIES=" + root}

	got := gitCommonDir(wt, env)
	want := filepath.Join(repo, ".git")
	if got != want {
		t.Fatalf("gitCommonDir(wt) = %q, want %q", got, want)
	}
	if b, err := os.ReadFile(logFile); err == nil && len(b) > 0 {
		t.Fatalf("gitCommonDir spawned git:\n%s", string(b))
	}
}

func TestGitCommonDirAsksGitOnUnknown(t *testing.T) {
	t.Parallel()
	root := resolved(t)
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a.txt"), "x\n")
	gitOut(t, repo, "add", "a.txt")
	gitOut(t, repo, "commit", "-q", "-m", "seed")
	moved := filepath.Join(root, "real-git")
	if err := os.Rename(filepath.Join(repo, ".git"), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}

	logFile := filepath.Join(root, "git.log")
	stubDir := makeMainGitStub(t, root, logFile, false)
	env := []string{"PATH=" + stubDir + ":/usr/bin:/bin"}

	got := gitCommonDir(repo, env)
	if got != moved {
		t.Fatalf("gitCommonDir(symlinked .git) = %q, want %q", got, moved)
	}
	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("expected git stub log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "rev-parse") {
		t.Fatalf("expected 1 git rev-parse call, got %d:\n%s", len(lines), string(b))
	}
}

func TestGitCommonDirStandaloneBareRepo(t *testing.T) {
	t.Parallel()
	root := resolved(t)
	bare := filepath.Join(root, "bare.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, bare, "init", "-q", "--bare")

	logFile := filepath.Join(root, "git.log")
	stubDir := makeMainGitStub(t, root, logFile, false)
	env := []string{"PATH=" + stubDir + ":/usr/bin:/bin"}

	got := gitCommonDir(bare, env)
	if got != bare {
		t.Fatalf("gitCommonDir(bare.git) = %q, want %q", got, bare)
	}
	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("expected git stub log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "rev-parse") {
		t.Fatalf("expected 1 git rev-parse call for bare.git, got %d:\n%s", len(lines), string(b))
	}
}
