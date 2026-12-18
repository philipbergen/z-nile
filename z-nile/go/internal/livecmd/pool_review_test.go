package livecmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/proc"
	"znile/internal/testpool"
	"znile/internal/wire"
)

// stateWithSocket makes a named state folder whose socket pointer names a socket in a short folder.
func stateWithSocket(t *testing.T) (state, sock string) {
	t.Helper()
	short, err := os.MkdirTemp("", "zl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(short) })
	short, _ = filepath.EvalSymlinks(short)
	state = filepath.Join(short, "state")
	if err := os.Mkdir(state, 0o700); err != nil {
		t.Fatal(err)
	}
	sock = filepath.Join(short, "s.sock")
	if err := os.WriteFile(filepath.Join(state, "socket"), []byte(sock+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return state, sock
}

// fakePoolDaemon answers one pool-exec with the lines given, then closes the connection.
func fakePoolDaemon(t *testing.T, sock string, lines ...string) {
	t.Helper()
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { // owner: fakeDaemon; ends after one connection
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = bufio.NewReader(c).ReadBytes('\n')
		for _, l := range lines {
			_, _ = c.Write([]byte(l + "\n"))
		}
	}()
	t.Cleanup(func() { ln.Close(); <-done })
}

func runPoolExecCLI(t *testing.T, state, sf string, env ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	args := []string{"pool-exec", "--dir", state, "--kind", "signal", "--checkout", "/co", "--cwd", "/co", "--tool-pin", "p"}
	if sf != "" {
		args = append(args, "--status-file", sf)
	}
	args = append(args, "--", "go", "test")
	code := RunLive(args, Options{Stdout: &out, Stderr: &errb, Env: append([]string{"PATH=/usr/bin:/bin", "ZN_LIVE_NO_START=1"}, env...)})
	return code, out.String(), errb.String()
}

func readStatus(t *testing.T, sf string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(sf)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("status file not JSON: %q", b)
	}
	return m
}

// final-review-001 F7: a daemon lost after it accepted the run fails it with a message naming the lost pool, and the
// status file says it ran, so no caller runs it again; one lost before it accepted still falls back silently.
// serial: changes the process's working folder
func TestPoolExecLostAfterStartIsNotRunAgain(t *testing.T) {
	state, sock := stateWithSocket(t)
	fakePoolDaemon(t, sock, `{"accepted":true}`, `{"stream":"stdout","data_b64":"aGFsZgo="}`)
	sf := filepath.Join(t.TempDir(), "sf.json")
	code, out, errs := runPoolExecCLI(t, state, sf)
	st := readStatus(t, sf)
	if code != ExitRefused || out != "half\n" || !strings.Contains(errs, "lost after it started the run") || st["ran"] != true || st["lost"] != true {
		t.Fatalf("lost after start: code=%d out=%q err=%q status=%v", code, out, errs, st)
	}

	state2, sock2 := stateWithSocket(t)
	fakePoolDaemon(t, sock2)
	sf2 := filepath.Join(t.TempDir(), "sf.json")
	code, _, errs = runPoolExecCLI(t, state2, sf2)
	if code != ExitUnavailable || errs != "" || readStatus(t, sf2) != nil {
		t.Fatalf("lost before start: code=%d err=%q status=%v", code, errs, readStatus(t, sf2))
	}
}

// final-review-001 F6: a run the pool stopped at its limit says so in words and exits 124; the limit is the time left
// to ZN_BOUNDED_DEADLINE when the caller names none.
// serial: changes the process's working folder
func TestPoolExecTimedOutSaysSo(t *testing.T) {
	state, sock := stateWithSocket(t)
	fakePoolDaemon(t, sock, `{"accepted":true}`, `{"ok":true,"exit_code":124,"timed_out":true,"worker_id":"w-1"}`)
	sf := filepath.Join(t.TempDir(), "sf.json")
	code, _, errs := runPoolExecCLI(t, state, sf)
	if code != ExitTimedOut || !strings.Contains(errs, "the pool stopped the run at its time limit") || readStatus(t, sf)["exit_code"] != float64(ExitTimedOut) {
		t.Fatalf("timed out: code=%d err=%q status=%v", code, errs, readStatus(t, sf))
	}
	now := time.Unix(1000, 0)
	for in, want := range map[string]float64{"": 0, "x": 0, "1600": 600, "999": 1, "1000": 1} {
		if got := boundedTimeLeft(in, now); got != want {
			t.Fatalf("boundedTimeLeft(%q) = %v, want %v", in, got, want)
		}
	}
}

// final-review-001 F6: the pool's own deadline is reported as a run that ran and timed out, not as a refusal.
func TestWirePoolExecReportsDeadlineAsTimedOut(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool")
	}
	base := t.TempDir()
	co := filepath.Join(base, "co")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	co, _ = filepath.EvalSymlinks(co)
	canSB := true
	p, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(base, "state"), ScratchRoot: filepath.Join(base, "scratch"),
		CanSandbox: &canSB, Spawner: silentWorker})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	rep, err := WirePoolExec(p)(ctx, live.PoolRequest{CheckoutRoot: co, Cwd: co, Kind: "signal", ToolPin: "p", Command: []string{"go", "test"}}, nil)
	if err != nil || rep["ok"] != true || rep["timed_out"] != true || rep["exit_code"] != ExitTimedOut {
		t.Fatalf("deadline reply: %v %v", rep, err)
	}
}

// silentWorker reads requests and never answers: a run that only its deadline ends.
func silentWorker(_ context.Context, _ testpool.SpawnSpec) (testpool.WorkerHandle, error) {
	cmd := exec.Command("/bin/sh", "-c", "while read l; do :; done")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &shHandle{cmd: cmd, in: in, out: out}, nil
}

type shHandle struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out io.ReadCloser
}

func (h *shHandle) PID() int              { return h.cmd.Process.Pid }
func (h *shHandle) Stdin() io.WriteCloser { return h.in }
func (h *shHandle) Stdout() io.ReadCloser { return h.out }
func (h *shHandle) Wait() error           { return h.cmd.Wait() }
func (h *shHandle) Kill() error           { return proc.KillGroup(h.cmd.Process.Pid, 100*time.Millisecond) }

// TestJailedPoolClientHelper is the client a jailed process runs (re-executed under sandbox-exec).
// serial: a subprocess helper that other tests start
func TestJailedPoolClientHelper(t *testing.T) {
	if os.Getenv("ZN_LC_JAILED_HELPER") != "1" {
		return
	}
	code, _, _ := runPoolExecCLI(t, os.Getenv("ZN_LC_STATE"), os.Getenv("ZN_LC_SF"))
	os.Exit(code)
}

// final-review-001 F2: a write-jailed process that reaches the daemon's socket cannot answer its challenge, so the
// daemon runs nothing for it (exit 3, no status file); the same client unjailed runs.
func TestJailedClientCannotRunThroughThePool(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" || !testpool.ProbeSandboxExec() {
		t.Skip("needs sandbox-exec outside any sandbox")
	}
	state, sock := stateWithSocket(t)
	chal := strings.TrimSuffix(sock, ".sock") + ".chal"
	if err := os.Mkdir(chal, 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var ran atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	srv := &wire.Server{Core: live.New(live.Config{}), Dir: state, PoolChallengeDir: chal,
		PoolExec: func(context.Context, live.PoolRequest, func(string, []byte) error) (live.Reply, error) {
			ran.Add(1)
			return live.Reply{"ok": true, "exit_code": 0}, nil
		}}
	done := make(chan struct{})
	go func() { srv.Serve(ctx, ln); close(done) }()
	defer func() { cancel(); <-done }()

	allowed := t.TempDir()
	allowed, _ = filepath.EvalSymlinks(allowed)
	profile := `(version 1)(allow default)(deny file-write* (subpath "/"))(allow file-write* (subpath "/dev"))` +
		`(allow file-write* (subpath "` + allowed + `"))`
	if exec.Command("/usr/bin/sandbox-exec", "-p", profile, "/usr/bin/true").Run() != nil {
		t.Skip("sandbox-exec cannot apply a profile here (inside another sandbox)")
	}
	run := func(jailed bool) (int, string) {
		sf := filepath.Join(allowed, "sf.json")
		_ = os.Remove(sf)
		argv := []string{os.Args[0], "-test.run=^TestJailedPoolClientHelper$"}
		if jailed {
			argv = append([]string{"/usr/bin/sandbox-exec", "-p", profile}, argv...)
		}
		c := exec.Command(argv[0], argv[1:]...)
		c.Env = append(os.Environ(), "ZN_LC_JAILED_HELPER=1", "ZN_LC_STATE="+state, "ZN_LC_SF="+sf, "TMPDIR="+allowed) // TestMain makes a home in TMPDIR
		var outb bytes.Buffer
		c.Stdout, c.Stderr = &outb, &outb
		err := c.Run()
		t.Logf("jailed=%v: %s", jailed, outb.String())
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		_, serr := os.Lstat(sf)
		return code, map[bool]string{true: "status", false: "none"}[serr == nil]
	}
	if code, sf := run(true); code != ExitUnavailable || sf != "none" || ran.Load() != 0 {
		t.Fatalf("jailed client: code %d status %s ran %d; want 3, none, 0", code, sf, ran.Load())
	}
	if code, sf := run(false); code != 0 || sf != "status" || ran.Load() != 1 {
		t.Fatalf("unjailed client: code %d status %s ran %d; want 0, status, 1", code, sf, ran.Load())
	}
}

// TestAutostartUnderCPULimitHelper asks for the shared daemon from a process under a hard CPU-time limit.
// serial: a subprocess helper that other tests start
func TestAutostartUnderCPULimitHelper(t *testing.T) {
	if os.Getenv("ZN_LC_AUTOSTART_HELPER") != "1" {
		return
	}
	var errb bytes.Buffer
	code := RunLive([]string{"pool-status", "--autostart"}, Options{Stdout: &bytes.Buffer{}, Stderr: &errb, Env: os.Environ()})
	os.Stderr.WriteString(errb.String())
	os.Exit(code)
}

// final-review-001 F3: a pool op under a hard CPU-time limit (./zn run, ./zn itself) never starts the shared daemon,
// which would pass that limit to every later pooled run.
func TestNoSharedDaemonStartedUnderACPULimit(t *testing.T) {
	t.Parallel()
	fakeMain := t.TempDir()
	if err := os.Mkdir(filepath.Join(fakeMain, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// any hard limit will do: a lower one inherited (AC7 of c0524 runs the suite under 360 s) is kept
	c := exec.Command("/bin/sh", "-c", `{ ulimit -t 600 || ulimit -t "$(ulimit -Ht)"; } 2>/dev/null && exec "$0" -test.run='^TestAutostartUnderCPULimitHelper$'`, os.Args[0])
	c.Dir = fakeMain
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "ZN_LIVE") {
			env = append(env, kv)
		}
	}
	c.Env = append(env, "ZN_LC_AUTOSTART_HELPER=1", "ZN_LIVE_ALLOW_DEFAULT=1")
	var errb bytes.Buffer
	c.Stderr = &errb
	err := c.Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != ExitUnavailable {
		t.Fatalf("want exit 3, got %v: %s", err, errb.String())
	}
	if _, err := os.Lstat(filepath.Join(fakeMain, ".cache", "live")); !os.IsNotExist(err) {
		t.Fatalf("a refused autostart made the state folder: %v", err)
	}
	msg := errb.String()
	if strings.Contains(msg, "outer sandbox prevents") {
		// inside a jail sandbox-exec cannot apply a profile and the other guard refuses first; the CPU rule is proved by
		// TestDefaultAutostartRefusal's table (final-review-002 F3)
		t.Skip("the outer-sandbox guard refused first: " + strings.TrimSpace(msg))
	}
	if !strings.Contains(msg, "under a CPU-time limit of 600 s") {
		t.Fatalf("refusal does not name the CPU-time limit: %s", msg)
	}
}

// TestDefaultAutostartRefusal is the table of why a pool call may not start the shared daemon, over fake readers: no
// daemon is started and nothing is probed (final-review-002 F3).
func TestDefaultAutostartRefusal(t *testing.T) {
	t.Parallel()
	yes := func() bool { return true }
	no := func() bool { return false }
	hard := func(n uint64) func() uint64 { return func() uint64 { return n } }
	for _, tc := range []struct {
		name          string
		outer, usable func() bool
		cpu           func() uint64
		want          string
	}{
		{"free to start", no, yes, hard(0), ""},
		{"under a hard CPU limit", no, yes, hard(600), "under a CPU-time limit of 600 s"},
		{"outer sandbox", yes, yes, hard(0), "outer sandbox prevents"},
		{"outer sandbox and a CPU limit", yes, yes, hard(600), "outer sandbox prevents"},
		{"sandbox-exec unusable", no, no, hard(0), "outer sandbox prevents"},
	} {
		err := defaultAutostartRefusal(tc.outer, tc.usable, tc.cpu)
		if tc.want == "" {
			if err != nil {
				t.Fatalf("%s: want leave to start, got %v", tc.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: want %q, got %v", tc.name, tc.want, err)
		}
	}
}

// TestSetupFailureLetsTheCallerRunDirectly: a scratch root the pool refuses (here zp-<uid> open to others, in a parent
// the test names) answers unavailable, which sends the caller to its direct path; no worker is started, the count shows
// in pool-status and the daemon's log says it once (final-review-002 F2).
func TestSetupFailureLetsTheCallerRunDirectly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool")
	}
	base := t.TempDir()
	co := filepath.Join(base, "co")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	co, _ = filepath.EvalSymlinks(co)
	parent := filepath.Join(base, "parent")
	if err := os.MkdirAll(filepath.Join(parent, fmt.Sprintf("zp-%d", os.Getuid())), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(parent, fmt.Sprintf("zp-%d", os.Getuid())), 0o755); err != nil {
		t.Fatal(err)
	}
	canSB := true
	spawns := 0
	var logb bytes.Buffer
	p, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(base, "state"), PrivateRootParent: parent,
		CanSandbox: &canSB, Log: &logb, Spawner: func(ctx context.Context, s testpool.SpawnSpec) (testpool.WorkerHandle, error) {
			spawns++
			return silentWorker(ctx, s)
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for i := 0; i < 2; i++ {
		rep, err := WirePoolExec(p)(context.Background(), live.PoolRequest{CheckoutRoot: co, Cwd: co, Kind: "signal", ToolPin: "p", Command: []string{"go", "test"}}, nil)
		if err != nil || rep["ok"] != false || rep["refused"] != "unavailable" || !strings.Contains(fmt.Sprint(rep["why"]), "not a private folder") {
			t.Fatalf("a refused scratch root must answer unavailable: %v %v", rep, err)
		}
	}
	if spawns != 0 {
		t.Fatalf("a setup failure started %d workers", spawns)
	}
	if st := WirePoolStatus(p)(); st["setup_failed"] != int64(2) {
		t.Fatalf("pool-status setup_failed = %v, want 2", st["setup_failed"])
	}
	if n := strings.Count(logb.String(), "setup failed (scratch-root)"); n != 1 {
		t.Fatalf("the daemon's log named the cause %d times, want once: %q", n, logb.String())
	}
}

// countingHandle is a worker handle that counts what the pool writes to the worker: a request it never got has 0.
type countingHandle struct {
	testpool.WorkerHandle
	n *int
}

type countingWriter struct {
	io.WriteCloser
	n *int
}

func (w countingWriter) Write(b []byte) (int, error) {
	*w.n += len(b)
	return w.WriteCloser.Write(b)
}

func (h countingHandle) Stdin() io.WriteCloser {
	return countingWriter{h.WorkerHandle.Stdin(), h.n}
}

// TestEveryFallbackAnswersUnavailable: one row per way the pool sends a caller to its direct path, each through
// WirePoolExec: the reply is refused unavailable, no worker got the command, the count in pool-status rises and the
// daemon's log names the cause (final-review-002 F2, final-review-003 F1, F2).
func TestEveryFallbackAnswersUnavailable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool")
	}
	shortParent, err := os.MkdirTemp("/private/tmp", "zt")
	if err != nil {
		t.Skipf("no short folder for the socket-room row: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortParent) })
	type row struct {
		name    string
		kind    string
		cfg     func(base string, cfg *testpool.Config)
		spawner func(base string, inner testpool.Spawner) testpool.Spawner
		prepare func(base string) string // returns the request's ScratchDir
		status  string
		logs    string
	}
	plain := func(_ string, inner testpool.Spawner) testpool.Spawner { return inner }
	rows := []row{
		{name: "scratch root", kind: "signal", status: "setup_failed", logs: "setup failed (scratch-root)",
			cfg: func(base string, cfg *testpool.Config) {
				zp := filepath.Join(base, "parent", fmt.Sprintf("zp-%d", os.Getuid()))
				_ = os.MkdirAll(zp, 0o700)
				_ = os.Chmod(zp, 0o755)
				cfg.ScratchRoot, cfg.PrivateRootParent = "", filepath.Join(base, "parent")
			}, spawner: plain},
		{name: "socket room", kind: "spec", status: "no_socket_room", logs: "(socket-room)", spawner: plain,
			prepare: func(string) string {
				band := filepath.Join(shortParent, strings.Repeat("b", 45-len(shortParent)-1))
				_ = os.Mkdir(band, 0o700)
				return band
			}},
		{name: "worker start", kind: "signal", status: "setup_failed", logs: "setup failed (worker-start)",
			spawner: func(string, testpool.Spawner) testpool.Spawner {
				return func(context.Context, testpool.SpawnSpec) (testpool.WorkerHandle, error) {
					return nil, errors.New("sandbox-exec: cannot run")
				}
			}},
		{name: "template", kind: "signal", status: "setup_failed", logs: "setup failed (template)",
			spawner: func(base string, inner testpool.Spawner) testpool.Spawner {
				return func(ctx context.Context, s testpool.SpawnSpec) (testpool.WorkerHandle, error) {
					tmpl := filepath.Join(base, "scratch", "template-signal")
					_ = os.RemoveAll(tmpl)
					_ = os.WriteFile(tmpl, nil, 0o600)
					return inner(ctx, s)
				}
			}},
		{name: "clone", kind: "signal", status: "setup_failed", logs: "setup failed (clone)", spawner: plain,
			cfg: func(base string, _ *testpool.Config) {
				_ = os.MkdirAll(filepath.Join(base, "scratch", "w-1", "pickman-run.r1"), 0o700)
			}},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			co := filepath.Join(base, "co")
			_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
			co, _ = filepath.EvalSymlinks(co)
			canSB := true
			written := 0
			var logb bytes.Buffer
			cfg := testpool.Config{GOOS: "darwin", StateDir: filepath.Join(base, "state"), ScratchRoot: filepath.Join(base, "scratch"),
				CanSandbox: &canSB, Log: &logb}
			if r.cfg != nil {
				r.cfg(base, &cfg)
			}
			counting := func(ctx context.Context, s testpool.SpawnSpec) (testpool.WorkerHandle, error) {
				h, err := silentWorker(ctx, s)
				if err != nil {
					return nil, err
				}
				return countingHandle{h, &written}, nil
			}
			cfg.Spawner = r.spawner(base, counting)
			p, err := testpool.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			req := live.PoolRequest{CheckoutRoot: co, Cwd: co, Kind: r.kind, ToolPin: "p", Command: []string{"go", "test"}}
			if r.kind == "spec" {
				req.Command = []string{"lune", "run", "tests/run"}
			}
			if r.prepare != nil {
				req.ScratchDir = r.prepare(base)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			rep, err := WirePoolExec(p)(ctx, req, nil)
			if err != nil || rep["ok"] != false || rep["refused"] != "unavailable" {
				t.Fatalf("want refused unavailable, got %v %v", rep, err)
			}
			if written != 0 {
				t.Fatalf("a worker was sent the command (%d bytes)", written)
			}
			if st := WirePoolStatus(p)(); st[r.status] != int64(1) {
				t.Fatalf("pool-status %s = %v, want 1 (%v)", r.status, st[r.status], st)
			}
			if !strings.Contains(logb.String(), r.logs) {
				t.Fatalf("the daemon's log does not name %q: %q", r.logs, logb.String())
			}
		})
	}
}

// TestAWorkerThatDiesAtItsStartFailsTheRun: a worker whose process starts and exits at once (how sandbox-exec fails
// when it cannot apply a profile) is an abnormal exit, not a setup failure: the run fails with exit 1, the worker is
// recycled, and the next request starts another (final-review-003 F1, recorded as a guess).
func TestAWorkerThatDiesAtItsStartFailsTheRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool")
	}
	base := t.TempDir()
	co := filepath.Join(base, "co")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	co, _ = filepath.EvalSymlinks(co)
	canSB := true
	p, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(base, "state"), ScratchRoot: filepath.Join(base, "scratch"),
		CanSandbox: &canSB, Log: io.Discard, Spawner: func(context.Context, testpool.SpawnSpec) (testpool.WorkerHandle, error) {
			cmd := exec.Command("/usr/bin/false")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			in, err := cmd.StdinPipe()
			if err != nil {
				return nil, err
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				return nil, err
			}
			if err := cmd.Start(); err != nil {
				return nil, err
			}
			return &shHandle{cmd: cmd, in: in, out: out}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for i := 1; i <= 2; i++ {
		rep, err := WirePoolExec(p)(context.Background(), live.PoolRequest{CheckoutRoot: co, Cwd: co, Kind: "signal", ToolPin: "p", Command: []string{"go", "test"}}, nil)
		if err != nil || rep["ok"] != true || rep["exit_code"] != 1 || rep["recycled_reason"] != "abnormal-exit" {
			t.Fatalf("request %d: want exit 1 and abnormal-exit, got %v %v", i, rep, err)
		}
		if st := WirePoolStatus(p)(); st["setup_failed"] != int64(0) || st["total_spawns"] != int64(i) {
			t.Fatalf("request %d: want setup_failed 0 and %d spawns, got %v", i, i, st)
		}
	}
}
