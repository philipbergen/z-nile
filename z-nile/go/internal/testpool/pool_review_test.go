package testpool_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/testpool"
	"znile/internal/where"
)

// TestPoolExecHelperProcess is test-exec for the helper workers: the worker runs <test binary> -test.run=... --
// test-exec --cpu N -- <cmd>, and this execs the command under the lowered limit.
// serial: a subprocess helper that other tests start
func TestPoolExecHelperProcess(t *testing.T) {
	if os.Getenv("ZN_TP_EXEC_CHILD") != "1" {
		return
	}
	for i, a := range os.Args {
		if a == "test-exec" {
			os.Exit(testpool.RunExec(os.Args[i+1:], os.Stderr))
		}
	}
	os.Exit(2)
}

type reviewPool struct {
	p    *testpool.Pool
	co   string
	tool string
}

// newReviewPool is a darwin pool on helper workers (no sandbox) with a fake lune and go that print what they see.
func newReviewPool(t *testing.T, cfg testpool.Config) *reviewPool {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool test")
	}
	base := t.TempDir()
	co := filepath.Join(base, "repo")
	for _, d := range []string{".git", "a/.cache", "b/.cache"} {
		if err := os.MkdirAll(filepath.Join(co, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	co, _ = filepath.EvalSymlinks(co)
	tools := t.TempDir()
	script := "#!/bin/sh\necho \"TMP=$TMPDIR\"\necho \"GOTMP=$GOTMPDIR\"\necho \"CPU=$(ulimit -t)\"\necho \"PWD=$(pwd -P)\"\nexit 0\n"
	for _, name := range []string{"lune", "go"} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg.GOOS = "darwin"
	cfg.StateDir = filepath.Join(base, "state")
	cfg.SockPath = filepath.Join(base, "zl.sock")
	if cfg.MaxWorkers == 0 {
		cfg.MaxWorkers, cfg.MaxPerKey = 4, 2
	}
	cfg.IdleTimeout = 30 * time.Second
	if cfg.Spawner == nil {
		cfg.Spawner = newHelperSpawner(nil)
	}
	p, err := testpool.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return &reviewPool{p: p, co: co, tool: tools}
}

func (rp *reviewPool) run(t *testing.T, req testpool.ExecRequest) (testpool.ExecResult, map[string]string, error) {
	t.Helper()
	if req.CheckoutRoot == "" {
		req.CheckoutRoot = rp.co
	}
	if req.Cwd == "" {
		req.Cwd = filepath.Join(rp.co, "a")
	}
	if req.ToolPin == "" {
		req.ToolPin = "pin"
	}
	if req.Command == nil {
		tool := "lune"
		if req.Kind == testpool.KindSignal {
			tool = "go"
		}
		req.Command = []string{filepath.Join(rp.tool, tool), "run", "tests/run"}
		if req.Kind == testpool.KindSignal {
			req.Command = []string{filepath.Join(rp.tool, tool), "test", "./..."}
		}
	}
	req.Env = append([]string{"PATH=" + rp.tool + ":/usr/bin:/bin"}, req.Env...)
	if req.Kind == testpool.KindSpec && req.Ceilings == nil {
		req.Ceilings = []string{rp.co, req.Cwd}
	}
	var out bytes.Buffer
	res, err := rp.p.Exec(context.Background(), req, func(s string, b []byte) error {
		if s == "stdout" {
			out.Write(b)
		}
		return nil
	})
	seen := map[string]string{}
	for _, line := range strings.Split(out.String(), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			seen[k] = v
		}
	}
	return res, seen, err
}

// final-review-001 F1: the default pooled TMPDIR leaves a named daemon's socket inside it (no /tmp fallback, which the
// jail closes), and is shorter than the direct path's <user temp folder>/pickman-run.XXXXXX by a wide margin.
func TestPooledTmpdirLeavesRoomForANestedDaemonSocket(t *testing.T) {
	t.Parallel()
	// the layout, in a parent the test names (final-review-002 F4: the real /private/tmp/zp-<uid> is a live daemon's)
	parent := t.TempDir()
	rp := newReviewPool(t, testpool.Config{PrivateRootParent: parent})
	res, seen, err := rp.run(t, testpool.ExecRequest{Kind: testpool.KindSpec})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("run: %+v %v", res, err)
	}
	tmp := seen["TMP"]
	want := `^` + regexp.QuoteMeta(parent) + `/zp-[0-9]+/[0-9a-f]{12}/w-[0-9]+/pickman-run\.r[0-9]+$`
	if !regexp.MustCompile(want).MatchString(tmp) {
		t.Fatalf("pooled TMPDIR %q is not <parent>/zp-<uid>/<h12>/w-<n>/pickman-run.r<seq>", tmp)
	}
	// the length, by arithmetic on the production layout: no folder is made
	prod := filepath.Join(testpool.DefaultPrivateRootParent("darwin"), fmt.Sprintf("zp-%d", os.Getuid()), "0123456789ab",
		"w-9999", "pickman-run.r99999999")
	if !where.SocketFitsIn(prod) {
		t.Fatalf("a named daemon's socket does not fit the default pooled TMPDIR %q", prod)
	}
	if userTemp, err := where.StableDir(); err == nil {
		direct := filepath.Join(userTemp, "pickman-run.XXXXXX")
		short := filepath.Join(testpool.DefaultPrivateRootParent("darwin"), fmt.Sprintf("zp-%d", os.Getuid()), "0123456789ab", "w-1", "pickman-run.r1")
		// room for the request counter to grow by eight digits before it reaches the direct path's length
		if len(short)+8 > len(direct) {
			t.Fatalf("pooled TMPDIR %q (%d bytes) is not shorter than the direct path's %q (%d bytes) by 8", short, len(short), direct, len(direct))
		}
	}
}

// TestPrivateScratchRootRefusesWhatOthersCouldOwn: the default root is made 0700, and a folder open to others, a
// symlink or a plain file in its place is refused (final-review-002 F2 and F4), all in temp folders.
func TestPrivateScratchRootRefusesWhatOthersCouldOwn(t *testing.T) {
	t.Parallel()
	name := fmt.Sprintf("zp-%d", os.Getuid())
	fresh := t.TempDir()
	root, err := testpool.PrivateScratchRoot(fresh)
	if err != nil || root != filepath.Join(fresh, name) {
		t.Fatalf("fresh root: %q %v", root, err)
	}
	if st, err := os.Lstat(root); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("%s is not 0700: %v %v", root, st, err)
	}
	open := t.TempDir()
	if err := os.Mkdir(filepath.Join(open, name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(open, name), 0o755); err != nil {
		t.Fatal(err)
	}
	link := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(link, name)); err != nil {
		t.Fatal(err)
	}
	file := t.TempDir()
	if err := os.WriteFile(filepath.Join(file, name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for label, parent := range map[string]string{"open to others": open, "a symlink": link, "a plain file": file} {
		if _, err := testpool.PrivateScratchRoot(parent); err == nil {
			t.Fatalf("a root that is %s was accepted", label)
		}
	}
}

// TestSocketRoomRule: a pooled TMPDIR with no room for a daemon socket is refused only where the direct path's has room
// (final-review-002 F1).
func TestSocketRoomRule(t *testing.T) {
	t.Parallel()
	short, long := "/s", "/"+strings.Repeat("l", 90)
	for _, tc := range []struct {
		pooled, direct string
		refused        bool
	}{
		{short, short, false},
		{long, short, true},
		{long, long, false},
		{short, long, false},
	} {
		err := testpool.SocketRoomForTest(tc.pooled, tc.direct)
		if (err != nil) != tc.refused || (err != nil && !errors.Is(err, testpool.ErrNoSocketRoom)) {
			t.Fatalf("socketRoom(%d bytes, %d bytes) = %v, want refused %v", len(tc.pooled), len(tc.direct), err, tc.refused)
		}
		if err != nil && (!strings.Contains(err.Error(), strconv.Itoa(len(tc.pooled))) || !strings.Contains(err.Error(), strconv.Itoa(len(tc.direct)))) {
			t.Fatalf("the refusal does not give both lengths: %v", err)
		}
	}
}

// TestSocketListenHelper is the tool a pooled spec request runs in TestScratchFolderLengthsAndANestedDaemon: it listens
// where a named daemon would (where.SocketPathIn in its TMPDIR) and says where.
// serial: a subprocess helper that other tests start
func TestSocketListenHelper(t *testing.T) {
	if os.Getenv("ZN_TP_LISTEN") != "1" {
		return
	}
	path := where.SocketPathIn(os.Getenv("TMPDIR"), "/a/state/folder")
	l, err := net.Listen("unix", path)
	if err != nil {
		fmt.Printf("LISTENERR=%v\n", err)
		os.Exit(0)
	}
	_ = l.Close()
	fmt.Printf("LISTEN=%s\nTMP=%s\n", path, os.Getenv("TMPDIR"))
	os.Exit(0)
}

// TestScratchFolderLengthsAndANestedDaemon: under a ZN_SCRATCH_DIR base, a short folder runs pooled and a daemon started
// in the request listens inside its TMPDIR; a folder in the band where only the direct path has room answers
// ErrNoSocketRoom and starts no worker; a folder too long for both runs pooled (final-review-002 F1). The short and
// band folders need a short parent, so they are made in a fresh folder under /private/tmp, never the pool's own root.
func TestScratchFolderLengthsAndANestedDaemon(t *testing.T) {
	t.Parallel()
	rp := newReviewPool(t, testpool.Config{})
	listenTools := t.TempDir()
	lune := "#!/bin/sh\nexec \"$ZN_TP_LISTEN_BIN\" -test.run='^TestSocketListenHelper$'\n"
	if err := os.WriteFile(filepath.Join(listenTools, "lune"), []byte(lune), 0o755); err != nil {
		t.Fatal(err)
	}
	listenReq := func(scratchDir string) testpool.ExecRequest {
		return testpool.ExecRequest{Kind: testpool.KindSpec, ScratchDir: scratchDir,
			Command: []string{filepath.Join(listenTools, "lune"), "run", "tests/run"},
			Env:     []string{"ZN_TP_LISTEN=1", "ZN_TP_LISTEN_BIN=" + os.Args[0]}}
	}
	shortParent, err := os.MkdirTemp("/private/tmp", "zt")
	if err != nil {
		t.Skipf("no short folder for the length cases (TestSocketRoomRule holds the rule): %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortParent) })

	// short: pooled, and the nested daemon's socket is in TMPDIR and listens
	res, seen, err := rp.run(t, listenReq(shortParent))
	if err != nil || res.ExitCode != 0 || seen["LISTEN"] == "" || !strings.HasPrefix(seen["LISTEN"], seen["TMP"]+"/") {
		t.Fatalf("short scratch folder %q: %+v %v %v", shortParent, res, err, seen)
	}

	// the band: pooled TMPDIR too long for a socket, the direct path's not
	band := filepath.Join(shortParent, strings.Repeat("b", 45-len(shortParent)-1))
	if err := os.Mkdir(band, 0o700); err != nil {
		t.Fatal(err)
	}
	spawns := rp.p.Status().TotalSpawns
	if _, _, err := rp.run(t, listenReq(band)); !errors.Is(err, testpool.ErrNoSocketRoom) {
		t.Fatalf("scratch folder of %d bytes: want ErrNoSocketRoom, got %v", len(band), err)
	}
	if st := rp.p.Status(); st.TotalSpawns != spawns {
		t.Fatalf("a refused request started a worker: %d -> %d", spawns, st.TotalSpawns)
	}

	// too long for both: the pool is no worse than the direct path and runs
	long := filepath.Join(t.TempDir(), strings.Repeat("l", 60))
	if err := os.Mkdir(long, 0o700); err != nil {
		t.Fatal(err)
	}
	if res, _, err := rp.run(t, testpool.ExecRequest{Kind: testpool.KindSpec, ScratchDir: long}); err != nil || res.ExitCode != 0 {
		t.Fatalf("scratch folder too long for both: %+v %v", res, err)
	}
}

// final-review-001 F8: two folders of one checkout with the same home label never share a worker, and each run
// writes its own .cache.
func TestKeyHoldsTheCacheFolder(t *testing.T) {
	t.Parallel()
	rp := newReviewPool(t, testpool.Config{ScratchRoot: filepath.Join(t.TempDir(), "scratch")})
	ra, sa, err := rp.run(t, testpool.ExecRequest{Kind: testpool.KindSpec, Home: "same", Cwd: filepath.Join(rp.co, "a")})
	if err != nil || ra.ExitCode != 0 {
		t.Fatalf("a: %+v %v", ra, err)
	}
	rb, sb, err := rp.run(t, testpool.ExecRequest{Kind: testpool.KindSpec, Home: "same", Cwd: filepath.Join(rp.co, "b")})
	if err != nil || rb.ExitCode != 0 {
		t.Fatalf("b: %+v %v", rb, err)
	}
	if rb.SandboxReused || rb.WorkerID == ra.WorkerID || rp.p.Status().TotalSpawns != 2 {
		t.Fatalf("folder b reused folder a's worker: a=%+v b=%+v status=%+v", ra, rb, rp.p.Status())
	}
	if sa["PWD"] != filepath.Join(rp.co, "a") || sb["PWD"] != filepath.Join(rp.co, "b") {
		t.Fatalf("runs did not start in their own folders: %v %v", sa, sb)
	}
	rc, _, err := rp.run(t, testpool.ExecRequest{Kind: testpool.KindSpec, Home: "same", Cwd: filepath.Join(rp.co, "a")})
	if err != nil || !rc.SandboxReused || rc.WorkerID != ra.WorkerID {
		t.Fatalf("folder a did not reuse its own worker: %+v %v", rc, err)
	}
}

// final-review-001 F3: the child's CPU limit is the lowest of the caller's and --cpu, and a daemon whose own limit is
// lower than that refuses before it touches a worker.
func TestChildCPULimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind   string
		cpu    int
		caller int64
		own    uint64
		want   uint64
		err    bool
	}{
		{testpool.KindSpec, 0, -1, 0, testpool.DefaultCPULimit, false},
		{testpool.KindSpec, 0, 100, 0, 100, false},
		{testpool.KindSpec, 300, -1, 0, 300, false},
		{testpool.KindSpec, 300, 200, 0, 200, false},
		{testpool.KindSignal, 0, -1, 0, 0, false},
		{testpool.KindSignal, 0, 60, 0, 60, false},
		{testpool.KindSignal, 0, -1, 1800, 0, true},
		{testpool.KindSignal, 0, 3600, 1800, 0, true},
		{testpool.KindSignal, 0, 1800, 1800, 1800, false},
		{testpool.KindSpec, 0, -1, 1800, testpool.DefaultCPULimit, false},
		{testpool.KindSpec, 0, -1, 60, 0, true},
		// not sent (an in-process caller, an older client): the earlier rule, never refused
		{testpool.KindSignal, 0, 0, 1800, 0, false},
		{testpool.KindSpec, 0, 0, 60, testpool.DefaultCPULimit, false},
	} {
		got, err := testpool.ChildCPULimit(tc.kind, tc.cpu, tc.caller, tc.own)
		if (err != nil) != tc.err || (err != nil && !errors.Is(err, testpool.ErrCPULimit)) || got != tc.want {
			t.Fatalf("ChildCPULimit(%s, %d, %d, %d) = %d, %v; want %d, err %v", tc.kind, tc.cpu, tc.caller, tc.own, got, err, tc.want, tc.err)
		}
	}
}

// serial: changes the process's environment (t.Setenv)
func TestCallerCPULimitReachesTheChildAndAHigherOneIsRefused(t *testing.T) {
	t.Setenv("ZN_TP_WITH_EXEC", "1")
	rp := newReviewPool(t, testpool.Config{ScratchRoot: filepath.Join(t.TempDir(), "scratch"), OwnCPULimit: func() uint64 { return 1500 }})
	res, seen, err := rp.run(t, testpool.ExecRequest{Kind: testpool.KindSignal, CallerCPU: 100, Env: []string{"ZN_TP_EXEC_CHILD=1"}})
	if err != nil || res.ExitCode != 0 || seen["CPU"] != "100" {
		t.Fatalf("caller at 100 s: child saw %q (%+v %v)", seen["CPU"], res, err)
	}
	res, seen, err = rp.run(t, testpool.ExecRequest{Kind: testpool.KindSpec, CallerCPU: testpool.CallerUnlimited, Env: []string{"ZN_TP_EXEC_CHILD=1"}})
	if want := inheritedCap(t, testpool.DefaultCPULimit); err != nil || seen["CPU"] != strconv.FormatUint(want, 10) {
		t.Fatalf("spec default: child saw %q (%+v %v)", seen["CPU"], res, err)
	}
	spawns := rp.p.Status().TotalSpawns
	for _, req := range []testpool.ExecRequest{
		{Kind: testpool.KindSignal, CallerCPU: testpool.CallerUnlimited}, // unlimited caller, daemon at 1500
		{Kind: testpool.KindSignal, CallerCPU: 2000},                     // caller above the daemon
		{Kind: testpool.KindSpec, CallerCPU: testpool.CallerUnlimited, CPULimit: 2000},
	} {
		if _, _, err := rp.run(t, req); !errors.Is(err, testpool.ErrCPULimit) {
			t.Fatalf("%+v: want ErrCPULimit, got %v", req, err)
		}
	}
	if st := rp.p.Status(); st.TotalSpawns != spawns || st.CPULimit != 1500 {
		t.Fatalf("a refused request touched a worker or the status lost the daemon's limit: %+v", st)
	}
}

// final-review-001 F4: the signal kind keeps the caller's TMPDIR and GOTMPDIR (Go's test cache keys on them), the same
// on every request.
func TestSignalKindKeepsTheCallersTempFolders(t *testing.T) {
	t.Parallel()
	env := testpool.SanitizeSignalEnvForTest([]string{
		"TMPDIR=/caller/tmp",
		"GOTMPDIR=/caller/gotmp",
		"PICKMAN_SIGNAL_JAIL=x",
		"ZN_LIVE=on",
		"ZN_LIVE_DIR=/real/live",
		"ZN_BIND_MEMBERS=c0999",
		"ZN_BIND_EARLY=1",
		"KEEP=1",
	}, "w-1")
	want := map[string]bool{"TMPDIR=/caller/tmp": true, "GOTMPDIR=/caller/gotmp": true, "PICKMAN_SIGNAL_JAIL=sandbox-pool": true, "KEEP=1": true}
	for _, kv := range env {
		delete(want, kv)
		if kv == "PICKMAN_SIGNAL_JAIL=x" {
			t.Fatalf("caller's PICKMAN_SIGNAL_JAIL kept: %v", env)
		}
		if kv == "ZN_LIVE=on" || kv == "ZN_LIVE_DIR=/real/live" {
			t.Fatalf("caller's ZN_LIVE leaked into signal env: %v", env)
		}
		if kv == "ZN_BIND_MEMBERS=c0999" || kv == "ZN_BIND_EARLY=1" {
			t.Fatalf("caller's bind env leaked into signal env: %v", env)
		}
	}
	if len(want) != 0 {
		t.Fatalf("signal env lost %v: %v", want, env)
	}
	rp := newReviewPool(t, testpool.Config{ScratchRoot: filepath.Join(t.TempDir(), "scratch")})
	var tmps []string
	for i := 0; i < 2; i++ {
		res, seen, err := rp.run(t, testpool.ExecRequest{Kind: testpool.KindSignal, Env: []string{"TMPDIR=/caller/tmp", "GOTMPDIR=/caller/gotmp"}})
		if err != nil || res.ExitCode != 0 || res.ScratchMode == "" || !res.ScratchRemoved {
			t.Fatalf("signal run %d: %+v %v", i, res, err)
		}
		tmps = append(tmps, seen["TMP"]+"|"+seen["GOTMP"])
	}
	if tmps[0] != "/caller/tmp|/caller/gotmp" || tmps[1] != tmps[0] {
		t.Fatalf("signal runs saw temp folders %v, want the caller's on both", tmps)
	}
}

// final-review-001 F9: the worker's startup refusals are tested with a fake parent, probe and sweep: nothing here can
// signal a real process.
func TestWorkerStartRefusalsSendNoSignal(t *testing.T) {
	t.Parallel()
	args := []string{"--kind", "spec", "--scratch", t.TempDir(), "--parent-pid", "4242"}
	var sweeps int
	sweep := func(parent, self int) (int, error) {
		sweeps++
		if parent != 4242 {
			t.Errorf("sweep anchored on %d, want 4242", parent)
		}
		return 0, nil
	}
	ppid := func() int { return 4242 }
	unjailed := func(int) error { return nil }
	jailed := func(int) error { return syscall.EPERM }
	if code := testpool.RunWorkerEntryForTest(args, strings.NewReader(""), io.Discard, io.Discard, ppid, unjailed, sweep); code != 70 || sweeps != 0 {
		t.Fatalf("unjailed start: code %d sweeps %d, want 70 and none", code, sweeps)
	}
	if code := testpool.RunWorkerEntryForTest(args, strings.NewReader(""), io.Discard, io.Discard, func() int { return 7 }, jailed, sweep); code != 70 || sweeps != 0 {
		t.Fatalf("parent mismatch: code %d sweeps %d, want 70 and none", code, sweeps)
	}
	if code := testpool.RunWorkerEntryForTest(args, strings.NewReader(""), io.Discard, io.Discard, ppid, jailed, sweep); code != 0 || sweeps != 1 {
		t.Fatalf("jailed start: code %d sweeps %d, want 0 and the one end-of-input sweep (the fake)", code, sweeps)
	}
}

// final-review-001 F11d: the Go copy of fence.STEP_VARS and fence.CLI_VARS still names every variable fence.luau does.
func TestStrippedSpecVarsMatchFenceLuau(t *testing.T) {
	t.Parallel()
	// affected: z-nile/tests/lib
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "lib", "fence.luau"))
	if err != nil {
		t.Skipf("fence.luau not beside this tree (a copied Go tree): %v", err)
	}
	stripped := testpool.StrippedSpecVarsForTest()
	for _, list := range []string{"STEP_VARS", "CLI_VARS"} {
		m := regexp.MustCompile(`(?s)fence\.` + list + ` = \{(.*?)\n\}`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("fence.%s not found in fence.luau", list)
		}
		names := regexp.MustCompile(`(?m)^\s*"([A-Za-z_][A-Za-z0-9_]*)",`).FindAllSubmatch(m[1], -1)
		if len(names) == 0 {
			t.Fatalf("fence.%s has no names", list)
		}
		for _, n := range names {
			if !stripped[string(n[1])] {
				t.Errorf("fence.%s names %s, which SanitizeSpecEnv does not strip", list, n[1])
			}
		}
	}
}

// TestRealSweepNeedsAConfinedStart: the real sweep is built only by a start whose probe found its parent EPERM-confined;
// built without that, it refuses before any probe or signal, and a worker run with no Sweep sends none at all
// (final-review-001 F9). Neither case reaches a real signal: the refusal comes first, and a nil Sweep has no path to one.
func TestRealSweepNeedsAConfinedStart(t *testing.T) {
	t.Parallel()
	if n, err := testpool.ConfinedSweepForTest(false)(os.Getppid(), os.Getpid()); err == nil || n != 0 {
		t.Fatalf("an unconfined start's sweep must refuse: n=%d err=%v", n, err)
	}
	code := testpool.RunWorkerWith(testpool.WorkerConfig{
		Kind:        testpool.KindSpec,
		ScratchRoot: t.TempDir(),
		ParentPID:   os.Getppid(),
		Stdin:       strings.NewReader(""),
		Stdout:      io.Discard,
		Stderr:      io.Discard,
	})
	if code != 0 {
		t.Fatalf("a worker with no Sweep must end cleanly at end of input, got %d", code)
	}
}

// inheritedCap is want lowered to the CPU limit this test already runs under (a `./zn run --time` bound, a gate's own
// limit): a child never sees more than its parent's limit.
func inheritedCap(t *testing.T, want uint64) uint64 {
	t.Helper()
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err != nil {
		t.Fatal(err)
	}
	if rl.Cur < math.MaxInt64 && rl.Cur < want { // RLIM_INFINITY is the largest signed value on Darwin, the largest unsigned on Linux
		return rl.Cur
	}
	return want
}

// TestRemoveTreeWritableStaysInTheTree: a tree with folders a spec made unwritable, unreadable or closed is removed, and
// a symlink in it to a folder outside leaves that folder's mode alone (final-review-002 F6a, final-review-003 F3). A
// folder swapped for a symlink mid-walk cannot be timed in a test: os.Root is what keeps the walk inside the tree.
func TestRemoveTreeWritableStaysInTheTree(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	if err := os.Chmod(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "tree")
	// folders a spec left read-only, write-only and closed, each holding a file and a folder (final-review-003 F3b: the
	// last two need their mode changed from the parent before they can be opened)
	modes := map[string]os.FileMode{"locked": 0o555, "noread": 0o300, "closed": 0o000}
	for name := range modes {
		inner := filepath.Join(tree, "a", name, "inner")
		if err := os.MkdirAll(inner, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tree, "a", name, "f"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inner, "g"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(tree, "a", "out")); err != nil {
		t.Fatal(err)
	}
	for name, mode := range modes {
		if err := os.Chmod(filepath.Join(tree, "a", name, "inner"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(tree, "a", name), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := testpool.RemoveTreeWritableForTest(tree); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Lstat(tree); !os.IsNotExist(err) {
		t.Fatalf("the tree is still there: %v", err)
	}
	if st, err := os.Stat(outside); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("the folder outside the tree changed: %v %v", st, err)
	}
}
