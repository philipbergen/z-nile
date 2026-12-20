package stateutil

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
)

func TestClipLiveReason(t *testing.T) {
	t.Parallel()
	if got := ClipLiveReason("hello\nworld"); got != "hello world" {
		t.Fatalf("unexpected clip: %q", got)
	}
	long := strings.Repeat("a", 600)
	if got := ClipLiveReason(long); len(got) != 500 {
		t.Fatalf("expected clipped length 500, got %d", len(got))
	}
}

func TestLiveEmitOffAndLatch(t *testing.T) {
	t.Parallel()
	em := NewEmitter()
	now := time.Unix(1000, 0)
	em.now = func() time.Time { return now }

	// ZN_LIVE=off suppresses all calls and returns LiveUnavailable (3).
	envOff := guardutil.Env{
		RepoRoot: t.TempDir(),
		Environ:  []string{"ZN_LIVE=off", "ZN_LIVE_BIN=/nonexistent/zn-live"},
	}
	if code := em.Emit(context.Background(), envOff, "spent", map[string]any{"unit": "c0001"}); code != LiveUnavailable {
		t.Fatalf("expected %d with ZN_LIVE=off, got %d", LiveUnavailable, code)
	}
	if code := em.Poke(context.Background(), envOff, "reason", ""); code != LiveUnavailable {
		t.Fatalf("expected %d poke with ZN_LIVE=off, got %d", LiveUnavailable, code)
	}

	// An unavailable ZN_LIVE_BIN trips the first-failure latch: the second call does not invoke the binary.
	tmp := t.TempDir()
	logFile := filepath.Join(tmp, "calls.log")
	stub := filepath.Join(tmp, "fake-live")
	script := "#!/bin/sh\necho call >> " + logFile + "\nexit 3\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	envStub := guardutil.Env{
		RepoRoot: tmp,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE_BIN=" + stub, "ZN_LIVE_CALL_BUDGET=10"},
	}
	em.Reset()
	if code := em.Emit(context.Background(), envStub, "spent", map[string]any{"unit": "c0001"}); code != LiveUnavailable {
		t.Fatalf("expected exit 3 from unavailable stub, got %d", code)
	}
	if code := em.Emit(context.Background(), envStub, "spent", map[string]any{"unit": "c0001"}); code != LiveUnavailable {
		t.Fatalf("expected latched exit 3, got %d", code)
	}
	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(string(raw)), "\n"); len(lines) != 1 {
		t.Fatalf("expected exactly 1 stub invocation due to latch, got %d (%q)", len(lines), string(raw))
	}
}

// F8 (final-review-001): ZN_LIVE_BIN gets livecall.luau's argv for every event kind, sorted flags, unknown fields
// dropped, a poke's reason clipped, and a release only for the claim the daemon reports.
func TestLiveBinArgvPerEventKind(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	logFile := filepath.Join(tmp, "argv.log")
	stub := filepath.Join(tmp, "fake-live")
	script := "#!/bin/sh\necho \"$*\" >> " + logFile + "\n" +
		"if [ \"$1\" = claims ]; then echo '{\"ok\":true,\"claims\":[{\"unit\":\"R0001\",\"worker\":\"w1\"},{\"unit\":\"R0002\",\"worker\":\"w2\"}]}'; fi\n" +
		"exit 0\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env := guardutil.Env{
		RepoRoot: tmp,
		Environ:  []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE_BIN=" + stub, "ZN_LIVE_CALL_BUDGET=10"},
	}
	em := NewEmitter()
	ctx := context.Background()
	if code := em.Emit(ctx, env, "landed", map[string]any{"raft": "R0001", "project": "z-nile", "bogus": "x", "round": 2}); code != 0 {
		t.Fatalf("emit: exit %d", code)
	}
	if code := em.Poke(ctx, env, "tracker: ready\nR0001", "abc123"); code != 0 {
		t.Fatalf("poke: exit %d", code)
	}
	em.ReleaseUnit(ctx, env, "R0001", "done")
	LiveEmit(ctx, env, "design-started", LiveFields{Unit: "c0001", Activity: "design"})
	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"emit landed --project z-nile --raft R0001 --round 2",
		"poke --reason tracker: ready R0001 --ref abc123",
		"claims",
		"release --worker w1 --unit R0001 --outcome done",
		"emit design-started --activity design --unit c0001",
	}, "\n") + "\n"
	if string(raw) != want {
		t.Fatalf("argv log:\n%s\nwant:\n%s", raw, want)
	}
}

// F8: a spec run (a check fence marker) never reaches the person's default .cache/live daemon.
// serial: changes the process's environment (t.Setenv)
func TestInProcessLiveDirRefusesDefaultUnderFence(t *testing.T) {
	t.Setenv("ZN_LIVE_ROOT", "")
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil { // where.MainCheckout needs only the folder
		t.Fatal(err)
	}
	for _, marker := range []string{"PICKMAN_FENCE_SPECS=1", "PICKMAN_TEST_FENCE=1", "ZN_BOUNDED_DEADLINE=99"} {
		if _, _, err := ResolveInProcessLiveDir(repo, []string{marker}); err == nil || !strings.Contains(err.Error(), "refusing default live state directory") {
			t.Fatalf("%s: default dir not refused: %v", marker, err)
		}
	}
	named := filepath.Join(t.TempDir(), "live")
	dir, isNamed, err := ResolveInProcessLiveDir(repo, []string{"PICKMAN_FENCE_SPECS=1", "ZN_LIVE_DIR=" + named})
	if err != nil || !isNamed || dir == "" {
		t.Fatalf("a named ZN_LIVE_DIR under the fence: %q %v %v", dir, isNamed, err)
	}
	if _, _, err := ResolveInProcessLiveDir(repo, []string{"PICKMAN_FENCE_SPECS=1", "ZN_LIVE_ALLOW_DEFAULT=1"}); err != nil {
		t.Fatalf("ZN_LIVE_ALLOW_DEFAULT=1 must allow the default dir: %v", err)
	}
	if _, _, err := ResolveInProcessLiveDir(repo, []string{"ZN_LIVE_DIR=relative/live"}); err == nil {
		t.Fatal("a relative ZN_LIVE_DIR must be refused")
	}
}

// F8: with no daemon, a poke (and a release's claims query) never starts one; an emit may, unless ZN_LIVE_NO_START=1.
// serial: swaps the package-level startLiveDaemon
func TestOnlyWriteOpsAutostartTheDaemon(t *testing.T) {
	starts := 0
	saved := startLiveDaemon
	startLiveDaemon = func(string, bool, []string, time.Duration) (net.Conn, error) {
		starts++
		return nil, os.ErrNotExist
	}
	t.Cleanup(func() { startLiveDaemon = saved })
	// No socket is made (the start is stubbed and nothing listens), so the test's own folder serves; the spec runner's
	// jail refuses writes under /tmp.
	short := t.TempDir()
	env := guardutil.Env{
		RepoRoot: t.TempDir(),
		Environ:  []string{"ZN_LIVE_DIR=" + filepath.Join(short, "live"), "ZN_LIVE_SOCKDIR=" + short, "ZN_LIVE_CALL_BUDGET=1"},
	}
	ctx := context.Background()
	NewEmitter().Poke(ctx, env, "tracker: x", "")
	NewEmitter().ReleaseUnit(ctx, env, "R0001", "done")
	if starts != 0 {
		t.Fatalf("poke or claims started a daemon (%d starts)", starts)
	}
	NewEmitter().Emit(ctx, env, "landed", map[string]any{"raft": "R0001"})
	if starts != 1 {
		t.Fatalf("emit with no daemon must try to start one, got %d starts", starts)
	}
	noStart := env
	noStart.Environ = append(append([]string{}, env.Environ...), "ZN_LIVE_NO_START=1")
	NewEmitter().Emit(ctx, noStart, "landed", map[string]any{"raft": "R0001"})
	if starts != 1 {
		t.Fatalf("ZN_LIVE_NO_START=1 must stop the autostart, got %d starts", starts)
	}
}

func TestCheckAutostartExecutableAndDotTestLiveBin(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	dotTest := filepath.Join(tmp, "pkg.test")
	if err := os.WriteFile(dotTest, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dotTestLink := filepath.Join(tmp, "alias-live")
	if err := os.Symlink(dotTest, dotTestLink); err != nil {
		t.Fatal(err)
	}
	realBin := filepath.Join(tmp, "znlive")
	if err := os.WriteFile(realBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := checkAutostartExecutable(realBin, true); err == nil {
		t.Fatal("checkAutostartExecutable(inTest=true) must refuse")
	}
	if err := checkAutostartExecutable(dotTest, false); err == nil {
		t.Fatal("checkAutostartExecutable(.test) must refuse")
	}
	if err := checkAutostartExecutable(dotTestLink, false); err == nil {
		t.Fatal("checkAutostartExecutable(symlink->.test) must refuse")
	}
	if err := checkAutostartExecutable(realBin, false); err != nil {
		t.Fatalf("checkAutostartExecutable(realBin, false) = %v, want nil", err)
	}

	// RunLiveBin must reject .test binaries and symlinks to .test binaries before executing.
	marker := filepath.Join(tmp, "ran")
	if err := os.WriteFile(dotTest, []byte("#!/bin/sh\necho ran > '"+marker+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := guardutil.Env{RepoRoot: tmp, Environ: []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE_CALL_BUDGET=2"}}
	for _, bin := range []string{dotTest, dotTestLink} {
		if code, _ := RunLiveBin(context.Background(), env, bin, "emit", []string{"landed"}); code != LiveUnavailable {
			t.Fatalf("RunLiveBin(%s) = %d, want %d", bin, code, LiveUnavailable)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("RunLiveBin(%s) executed a .test binary", bin)
		}
	}
}
