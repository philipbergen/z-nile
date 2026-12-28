package livecmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/live"
	"znile/internal/setup"
	"znile/internal/web"
	"znile/internal/wire"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "zn-livecmd-home-")
	if err == nil {
		home, err = filepath.EvalSymlinks(home)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Test User\n\temail = test@example.invalid\n"), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var kept []string
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(strings.TrimRight(entry, "/"))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, entry)
	}
	os.Setenv("PATH", gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator))))
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	os.Setenv("ZN_LIVE_CALL_BUDGET", "20")
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func httpGet(t *testing.T, url string) (int, string) {
	t.Helper()
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// TestAppdRootRule verifies that for the default state folder the page must lie in the repository, its worktrees, or ExtraRoot.
func TestAppdRootRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	mk := func(base string) string {
		d := filepath.Join(base, "z-nile", "app")
		os.MkdirAll(d, 0o700)
		p := filepath.Join(d, "index.html")
		os.WriteFile(p, []byte("<p>"+base+"</p>"), 0o600)
		os.WriteFile(filepath.Join(d, "live.js"), []byte("var x;"), 0o600)
		return p
	}
	mainPage, wt, outside := mk(root), mk(filepath.Join(root, ".worktree", "w1")), mk(t.TempDir())
	appRoot := t.TempDir()
	appRoot, _ = filepath.EvalSymlinks(appRoot)
	embeddedPage := mk(appRoot)

	state := filepath.Join(root, ".cache", "live")
	os.MkdirAll(state, 0o700)
	ctx, cancel := context.WithCancel(context.Background())
	a := &appd{ctx: ctx, core: live.New(live.Config{}), dir: state, root: root, appRoot: appRoot, stderr: io.Discard}
	t.Cleanup(func() { cancel(); a.close() })
	if _, err := a.ensure(0, outside); err == nil || !web.IsPage(err) {
		t.Fatalf("a page outside the repository: %v", err)
	}
	if a.h != nil {
		t.Fatal("a refused first page still opened a port")
	}
	addr, err := a.ensure(0, wt)
	if err != nil {
		t.Fatal(err)
	}
	if _, body := httpGet(t, "http://"+addr+"/"); !strings.Contains(body, "w1") {
		t.Fatalf("worktree page: %q", body)
	}
	if _, err := a.ensure(0, embeddedPage); err != nil {
		t.Fatalf("embedded AppRoot page refused: %v", err)
	}
	if _, body := httpGet(t, "http://"+addr+"/"); !strings.Contains(body, appRoot) {
		t.Fatalf("embedded page: %q", body)
	}
	if _, err := a.ensure(0, outside); err == nil {
		t.Fatal("a swap to a page outside the repository was accepted")
	}
	// Restore worktree page, then delete worktree: main checkout's page answers as fallback.
	if _, err := a.ensure(0, wt); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(filepath.Join(root, ".worktree"))
	code, body := httpGet(t, "http://"+addr+"/")
	if code != 200 || body != "<p>"+root+"</p>" {
		t.Fatalf("fallback: %d %q", code, body)
	}
	_ = mainPage
}

func TestUnknownOpMessage(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	res := wire.Result{Reply: live.Reply{"ok": false, "refused": "usage", "why": "unknown op app"}}
	code := refusal("app", "/x", res, &out, &errb)
	if code != ExitUnavailable || !strings.Contains(errb.String(), "older build") {
		t.Fatalf("%d %q", code, errb.String())
	}
}

func TestDaemonEnvKeepsTZ(t *testing.T) {
	t.Parallel()
	got := daemonEnv([]string{"TZ=Asia/Kolkata", "CLAUDECODE=1", "PATH=/bin", "LC_ALL=C", "TMPDIR=/x", "ZN_WORKER=w"})
	if strings.Join(got, " ") != "TZ=Asia/Kolkata PATH=/bin LC_ALL=C" {
		t.Fatalf("%v", got)
	}
}

// serial: changes the process's working folder
func TestRunLiveUsageAndUnknown(t *testing.T) {
	var out, errb bytes.Buffer
	code := RunLive(nil, Options{Stdout: &out, Stderr: &errb})
	if code != ExitUsage || !strings.Contains(errb.String(), "|app|") {
		t.Fatalf("empty RunLive: code=%d err=%q", code, errb.String())
	}
	errb.Reset()
	code = RunLive([]string{"bogus"}, Options{Stdout: &out, Stderr: &errb})
	if code != ExitUsage || !strings.Contains(errb.String(), "unknown command") {
		t.Fatalf("unknown op: code=%d err=%q", code, errb.String())
	}
}

// serial: changes the process's environment (t.Setenv)
func TestAppPagePrefersAppRoot(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "z-nile", "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(appDir, "index.html")
	if err := os.WriteFile(idx, []byte("<h1>embedded</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Host repository without in-repo z-nile/app/index.html falls back to appRoot.
	hostRepo := t.TempDir()
	t.Setenv("ZN_LIVE_ROOT", hostRepo)
	got, err := appPage("", dir)
	if err != nil {
		t.Fatalf("appPage host fallback: %v", err)
	}
	// affected: local (the absolute form of the test's own temp file)
	want, _ := filepath.Abs(idx)
	if got != want {
		t.Fatalf("appPage host fallback = %q, want %q", got, want)
	}
	// In-repo z-nile/app/index.html takes precedence over appRoot.
	inRepoDir := filepath.Join(hostRepo, "z-nile", "app")
	if err := os.MkdirAll(inRepoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inRepoIdx := filepath.Join(inRepoDir, "index.html")
	if err := os.WriteFile(inRepoIdx, []byte("<h1>repo</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotRepo, err := appPage("", dir)
	if err != nil {
		t.Fatalf("appPage repo precedence: %v", err)
	}
	// affected: local (temp dir path created by this test)
	wantRepo, _ := filepath.Abs(inRepoIdx)
	if gotRepo != wantRepo {
		t.Fatalf("appPage repo precedence = %q, want %q", gotRepo, wantRepo)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestOwnerAppTokenAndGuards(t *testing.T) {
	yes := true
	no := false
	// 1. Non-TTY refuses with no token.
	var out, errb bytes.Buffer
	code := RunLive([]string{"app", "--owner"}, Options{
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &no,
		StdoutTTY: &no,
		Env:       []string{"PATH=/usr/bin:/bin"},
	})
	if code != ExitUsage || strings.Contains(out.String(), "#t=") || !strings.Contains(errb.String(), "interactive terminal") {
		t.Fatalf("non-TTY --owner: code=%d out=%q err=%q", code, out.String(), errb.String())
	}

	// 2. Agent environment variable refuses even in TTY.
	for _, envVar := range []string{"CLAUDECODE=1", "AI_AGENT=1", "ZN_DISPATCH=1", "ANTIGRAVITY_CONVERSATION_ID=abc"} {
		out.Reset()
		errb.Reset()
		code = RunLive([]string{"app", "--owner"}, Options{
			Stdout:    &out,
			Stderr:    &errb,
			StdinTTY:  &yes,
			StdoutTTY: &yes,
			Env:       []string{"PATH=/usr/bin:/bin", envVar},
		})
		if code != ExitUsage || strings.Contains(out.String(), "#t=") || !strings.Contains(errb.String(), "agent or dispatched session") {
			t.Fatalf("%s --owner: code=%d out=%q err=%q", envVar, code, out.String(), errb.String())
		}
	}

	// 3. Clean human TTY prints owner token hash URL when hitting live daemon, and supports --url-stderr.
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	appDir := filepath.Join(dir, "z-nile", "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "index.html"), []byte("<p>hi</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	sockDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	sockDir, _ = filepath.EvalSymlinks(sockDir)
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	t.Chdir(sockDir)
	sock := "l.sock"
	if err := os.WriteFile(filepath.Join(dir, "socket"), []byte(sock), 0o600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	core := live.New(live.Config{})
	a := &appd{ctx: ctx, core: core, dir: dir, root: dir, appRoot: dir, stderr: io.Discard}
	srv := &wire.Server{
		Core:       core,
		Dir:        dir,
		SockPath:   sock,
		PID:        os.Getpid(),
		Started:    time.Now(),
		App:        a.ensure,
		OwnerToken: a.ownerToken,
		ExtraOpen:  a.open,
	}
	done := make(chan struct{})
	go func() { srv.Serve(ctx, ln); close(done) }()
	t.Cleanup(func() {
		cancel()
		ln.Close()
		a.close()
		<-done
	})

	out.Reset()
	errb.Reset()
	t.Setenv("ZN_LIVE_SOCKDIR", sockDir)
	code = RunLive([]string{"app", "--owner", "--url-stderr", "--dir", dir}, Options{
		AppRoot:   dir,
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       []string{"PATH=/usr/bin:/bin", "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != 0 {
		t.Fatalf("clean TTY --owner: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty stdout with --url-stderr, got %q", out.String())
	}
	if !strings.Contains(errb.String(), "#t=") {
		t.Fatalf("expected #t= on stderr, got %q", errb.String())
	}
}

func TestDaemonSetupBackendLoadAndSave(t *testing.T) {
	t.Parallel()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	root := filepath.Join(dir, "repo")
	bareOrigin := filepath.Join(dir, "origin.git")
	bareTracker := filepath.Join(dir, "tracker.git")
	liveDir := filepath.Join(dir, "live")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, cmdArgs := range [][]string{
		{"init", "--bare", "-q", "-b", "main", bareOrigin},
		{"init", "--bare", "-q", "-b", "main", bareTracker},
		{"-C", root, "init", "-q", "-b", "main"},
		{"-C", root, "remote", "add", "origin", "https://github.com/owner/demo-proj.git"},
	} {
		if out, err := exec.Command("git", cmdArgs...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", cmdArgs, err, out)
		}
	}
	for _, cfg := range [][]string{
		{"-C", root, "config", "user.name", "Test User"},
		{"-C", root, "config", "user.email", "test@example.invalid"},
	} {
		if out, err := exec.Command("git", cfg...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", cfg, err, out)
		}
	}

	b := daemonSetupBackend{
		root:    root,
		liveDir: liveDir,
		lookup: func(id host.RemoteID) (host.Facts, error) {
			return host.Facts{CanPush: true, Owned: true}, nil
		},
		lookPath: func(name string) (string, error) {
			return "", os.ErrNotExist
		},
	}

	st, err := b.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.RecommendedMode != setup.ModeInRepo {
		t.Fatalf("RecommendedMode = %q, want %q (ownsOrigin)", st.RecommendedMode, setup.ModeInRepo)
	}

	// Save ModeSeparate against a local bare tracker repo (exercises Lookup wiring in host.Init).
	next, err := b.Save(setup.Update{
		Mode:           setup.ModeSeparate,
		Project:        "demo-proj",
		TrackerAddress: bareTracker,
		TestCommand:    "go test ./...",
		Preset:         "claude",
	})
	if err != nil {
		t.Fatalf("Save ModeSeparate: %v", err)
	}
	if next.Mode != setup.ModeSeparate || next.Project != "demo-proj" {
		t.Fatalf("next = %+v", next)
	}
	if _, err := os.Stat(filepath.Join(root, ".trackers", "settings.toml")); err != nil {
		t.Fatalf("missing .trackers/settings.toml: %v", err)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestOpenURLOutsideCallBudgetAndBounded(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	appDir := filepath.Join(dir, "z-nile", "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "index.html"), []byte("<p>hi</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	sockDir, err := os.MkdirTemp("", "so")
	if err != nil {
		t.Fatal(err)
	}
	sockDir, _ = filepath.EvalSymlinks(sockDir)
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	t.Chdir(sockDir)
	sock := "l.sock"
	if err := os.WriteFile(filepath.Join(dir, "socket"), []byte(sock), 0o600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	core := live.New(live.Config{})
	a := &appd{ctx: ctx, core: core, dir: dir, root: dir, appRoot: dir, stderr: io.Discard}
	srv := &wire.Server{
		Core:      core,
		Dir:       dir,
		SockPath:  sock,
		PID:       os.Getpid(),
		Started:   time.Now(),
		App:       a.ensure,
		ExtraOpen: a.open,
	}
	done := make(chan struct{})
	go func() { srv.Serve(ctx, ln); close(done) }()
	t.Cleanup(func() {
		cancel()
		ln.Close()
		a.close()
		<-done
	})

	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tool := "xdg-open"
	if runtime.GOOS == "darwin" {
		tool = "open"
	}
	fakeOpen := filepath.Join(binDir, tool)
	if err := os.WriteFile(fakeOpen, []byte("#!/bin/sh\nsleep 1.8\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Pre-warm the app HTTP listener under the package's 20s budget so part 1's tighter budget
	// measures only the warm RPC + browser launch, not cold listener startup under CPU load.
	t.Setenv("PATH", binDir+":/usr/bin:/bin")
	t.Setenv("ZN_LIVE_SOCKDIR", sockDir)
	var warmOut, warmErr bytes.Buffer
	if code := RunLive([]string{"app", "--dir", dir}, Options{
		AppRoot: dir,
		Stdout:  &warmOut,
		Stderr:  &warmErr,
		Env:     []string{"ZN_LIVE_SOCKDIR=" + sockDir},
	}); code != 0 {
		t.Fatalf("pre-warm RunLive app: code=%d out=%q err=%q", code, warmOut.String(), warmErr.String())
	}

	// 1. Slow open (> ZN_LIVE_CALL_BUDGET) must not trigger os.Exit(ExitUnavailable).
	t.Setenv("ZN_LIVE_CALL_BUDGET", "1.5")
	var out, errb bytes.Buffer
	code := RunLive([]string{"app", "--open", "--url-stderr", "--dir", dir}, Options{
		AppRoot: dir,
		Stdout:  &out,
		Stderr:  &errb,
		Env:     []string{"PATH=" + binDir + ":/usr/bin:/bin", "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != 0 {
		t.Fatalf("RunLive app --open with slow browser: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if !strings.Contains(errb.String(), "http://127.0.0.1:") {
		t.Fatalf("expected URL on stderr, got %q", errb.String())
	}

	// 2. openURL itself is bounded by openURLTimeout and prints fallback without hanging.
	if err := os.WriteFile(fakeOpen, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	origTimeout := openURLTimeout
	openURLTimeout = 120 * time.Millisecond
	t.Cleanup(func() { openURLTimeout = origTimeout })
	errb.Reset()
	start := time.Now()
	openURL("http://127.0.0.1:45678/", &errb, []string{"PATH=" + binDir + ":/usr/bin:/bin"})
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("openURL took %v, expected bounded timeout", elapsed)
	}
	if !strings.Contains(errb.String(), "cannot open a browser; open http://127.0.0.1:45678/") {
		t.Fatalf("expected fallback message, got %q", errb.String())
	}
}

func TestResolveAutostartTarget(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	realBin := filepath.Join(tmp, "znlive")
	if err := os.WriteFile(realBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	nonExec := filepath.Join(tmp, "noexec")
	if err := os.WriteFile(nonExec, []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dotTest := filepath.Join(tmp, "livecmd.test")
	if err := os.WriteFile(dotTest, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dotTestLink := filepath.Join(tmp, "alias-bin")
	if err := os.Symlink(dotTest, dotTestLink); err != nil {
		t.Fatal(err)
	}

	// Production non-test binary keeps self and ServePrefix.
	bin, prefix, err := resolveAutostartTarget(realBin, false, []string{"PATH=/usr/bin:/bin"}, []string{"live"})
	if err != nil || bin != realBin || len(prefix) != 1 || prefix[0] != "live" {
		t.Fatalf("prod self: (%q, %v, %v)", bin, prefix, err)
	}

	// inTest=true or .test self without ZN_LIVE_BIN refuses.
	if _, _, err := resolveAutostartTarget(realBin, true, []string{"PATH=/usr/bin:/bin"}, []string{"live"}); err == nil {
		t.Fatal("inTest=true without ZN_LIVE_BIN must refuse")
	}
	if _, _, err := resolveAutostartTarget(dotTest, false, []string{"PATH=/usr/bin:/bin"}, []string{"live"}); err == nil {
		t.Fatal(".test self without ZN_LIVE_BIN must refuse")
	}
	if _, _, err := resolveAutostartTarget(dotTestLink, false, []string{"PATH=/usr/bin:/bin"}, []string{"live"}); err == nil {
		t.Fatal("symlink->.test self without ZN_LIVE_BIN must refuse")
	}

	// Explicit non-.test ZN_LIVE_BIN is allowed with nil ServePrefix.
	bin, prefix, err = resolveAutostartTarget(dotTest, true, []string{"ZN_LIVE_BIN=" + realBin}, []string{"live"})
	if err != nil || bin != realBin || prefix != nil {
		t.Fatalf("explicit non-.test ZN_LIVE_BIN: (%q, %v, %v)", bin, prefix, err)
	}

	// .test, symlink->.test, missing, and non-executable ZN_LIVE_BIN are all refused.
	for _, bad := range []string{dotTest, dotTestLink, nonExec, filepath.Join(tmp, "missing")} {
		if _, _, err := resolveAutostartTarget(realBin, false, []string{"ZN_LIVE_BIN=" + bad}, []string{"live"}); err == nil {
			t.Fatalf("bad ZN_LIVE_BIN=%s must be refused", bad)
		}
	}
}
