--!strict
-- f0616 AC1: znlive bounded pre-jailed test worker pool lifecycle, key isolation across
-- checkouts/worktrees/homes/kinds/pins, warm worker reuse, default-daemon checkout scope,
-- rejection of non-test general shell commands, lossless Unix-socket streaming, disconnect
-- cancellation, can_sandbox==false ExitUnavailable fallback, daemonEnv purity, named-dir
-- pool flags, and ZN_BOUNDED_DEADLINE pool rule.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/f0616-pool-lifecycle.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = process.env.TMPDIR or tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function copyGoTree(base: string): string
	local dst = `{base}/go`
	if fs.isDir(dst) then
		fs.removeDir(dst)
	end
	local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, dst })
	t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
	return dst
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local POOL_LIFECYCLE_TEST_GO = [==[
package testpool_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"znile/internal/proc"
	"znile/internal/testpool"
)

func TestF0616WorkerHelper(t *testing.T) {
	if os.Getenv("F0616_HELPER") != "1" {
		return
	}
	os.Exit(testpool.RunWorkerWith(testpool.WorkerConfig{
		Kind:        os.Getenv("F0616_KIND"),
		ScratchRoot: os.Getenv("F0616_SCRATCH"),
		ParentPID:   os.Getppid(),
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Sweep:       func(_, _ int) (int, error) { return 0, nil },
	}))
}

type cmdHandle struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (h *cmdHandle) PID() int              { return h.cmd.Process.Pid }
func (h *cmdHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *cmdHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *cmdHandle) Wait() error           { return h.cmd.Wait() }
func (h *cmdHandle) Kill() error           { return proc.KillGroup(h.cmd.Process.Pid, 100*time.Millisecond) }

func makeFakeCheckout(t *testing.T, root string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{"pickman", "z-nile"} {
		if err := os.MkdirAll(filepath.Join(root, home, ".cache"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func makeFakeTools(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	lune := filepath.Join(dir, "lune")
	goBin := filepath.Join(dir, "go")
	script := "#!/bin/sh\necho \"TOOL:$0:$*\"\nexit 0\n"
	for _, p := range []string{lune, goBin} {
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func helperSpawner() testpool.Spawner {
	return func(_ context.Context, spec testpool.SpawnSpec) (testpool.WorkerHandle, error) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestF0616WorkerHelper$")
		cmd.Env = append(os.Environ(),
			"F0616_HELPER=1",
			"F0616_KIND="+spec.Key.Kind,
			"F0616_SCRATCH="+spec.ScratchRoot,
		)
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
		return &cmdHandle{cmd: cmd, stdin: in, stdout: out}, nil
	}
}

func TestF0616PoolLifecycle(t *testing.T) {
	toolsDir := makeFakeTools(t)
	base := t.TempDir()
	co1 := makeFakeCheckout(t, filepath.Join(base, "repo1"))
	co2 := makeFakeCheckout(t, filepath.Join(base, "repo2"))

	// Cold default-dir autostart predicate catches both signal-confining and file-only outer sandboxes
	probeCalled := false
	if testpool.CanAutostartDefault(func() bool { return true }, func() bool { probeCalled = true; return true }) {
		t.Fatalf("CanAutostartDefault must return false when outerConfined is true")
	}
	if probeCalled {
		t.Fatalf("CanAutostartDefault must short-circuit probeSandbox when outerConfined is true")
	}
	if testpool.CanAutostartDefault(func() bool { return false }, func() bool { return false }) {
		t.Fatalf("CanAutostartDefault must return false for file-only outer sandbox (probeSandbox=false)")
	}
	if !testpool.CanAutostartDefault(func() bool { return false }, func() bool { return true }) {
		t.Fatalf("CanAutostartDefault must return true when unjailed and probeSandbox=true")
	}

	// Non-macOS refuses cleanly with ErrUnsupportedOS
	linuxPool, err := testpool.New(testpool.Config{
		GOOS:        "linux",
		StateDir:    filepath.Join(base, "linux-state"),
		ScratchRoot: filepath.Join(base, "linux-scratch"),
		Spawner:     helperSpawner(),
	})
	if err != nil {
		t.Fatalf("New linux pool: %v", err)
	}
	defer linuxPool.Close()
	if _, err := linuxPool.Exec(context.Background(), testpool.ExecRequest{
		CheckoutRoot: co1,
		Home:         "pickman",
		Kind:         testpool.KindSpec,
		ToolPin:      "pin1",
		Cwd:          filepath.Join(co1, "pickman"),
		Command:      []string{filepath.Join(toolsDir, "lune"), "run", "tests/run", "--", "tests/a.spec.luau"},
	}, nil); !errors.Is(err, testpool.ErrUnsupportedOS) {
		t.Fatalf("expected ErrUnsupportedOS on linux, got %v", err)
	}

	// Reject non-test general shell commands before spawning
	if err := testpool.ValidateCommand(testpool.KindSpec, []string{"/bin/sh", "-c", "echo hi"}); !errors.Is(err, testpool.ErrDisallowedCommand) {
		t.Fatalf("expected ErrDisallowedCommand for sh in spec kind, got %v", err)
	}
	if err := testpool.ValidateCommand(testpool.KindSignal, []string{"bash", "-c", "echo hi"}); !errors.Is(err, testpool.ErrDisallowedCommand) {
		t.Fatalf("expected ErrDisallowedCommand for bash in signal kind, got %v", err)
	}
	if err := testpool.ValidateCommand(testpool.KindSignal, []string{"curl", "https://example.invalid"}); !errors.Is(err, testpool.ErrDisallowedCommand) {
		t.Fatalf("expected ErrDisallowedCommand for curl, got %v", err)
	}
	if err := testpool.ValidateCommand(testpool.KindSpec, []string{filepath.Join(toolsDir, "lune"), "run", "tests/run", "--", "a.spec.luau"}); err != nil {
		t.Fatalf("valid lune spec command rejected: %v", err)
	}
	if err := testpool.ValidateCommand(testpool.KindSignal, []string{filepath.Join(toolsDir, "go"), "test", "./..."}); err != nil {
		t.Fatalf("valid go test command rejected: %v", err)
	}

	// Bounded pool (MaxWorkers=2, MaxPerKey=1) scoped to co1
	scratchRoot := filepath.Join(base, "pool-scratch")
	p, err := testpool.New(testpool.Config{
		GOOS:         "darwin",
		MainCheckout: co1,
		StateDir:     filepath.Join(base, "state"),
		SockPath:     filepath.Join(base, "test.sock"),
		ScratchRoot:  scratchRoot,
		MaxWorkers:   2,
		MaxPerKey:    1,
		IdleTimeout:  30 * time.Second,
		Spawner:      helperSpawner(),
	})
	if err != nil {
		t.Fatalf("New darwin pool: %v", err)
	}

	// Default-daemon checkout containment refuses co2 (different repository)
	if _, err := p.Exec(context.Background(), testpool.ExecRequest{
		CheckoutRoot: co2,
		Home:         "pickman",
		Kind:         testpool.KindSpec,
		ToolPin:      "pin1",
		Cwd:          filepath.Join(co2, "pickman"),
		Command:      []string{filepath.Join(toolsDir, "lune"), "run", "tests/run", "--", "tests/a.spec.luau"},
	}, nil); !errors.Is(err, testpool.ErrCheckoutScope) {
		t.Fatalf("expected ErrCheckoutScope for foreign repo, got %v", err)
	}

	// Two sequential requests for same key reuse 1 warm worker
	reqPickman := testpool.ExecRequest{
		CheckoutRoot: co1,
		Home:         "pickman",
		Kind:         testpool.KindSpec,
		ToolPin:      "pin1",
		Cwd:          filepath.Join(co1, "pickman"),
		Command:      []string{filepath.Join(toolsDir, "lune"), "run", "tests/run", "--", "tests/a.spec.luau"},
		Env:          []string{"PATH=" + toolsDir + ":/usr/bin:/bin"},
		Ceilings:     []string{co1, filepath.Join(co1, "pickman")},
	}
	var out1 bytes.Buffer
	r1, err := p.Exec(context.Background(), reqPickman, func(stream string, data []byte) error {
		if stream == "stdout" {
			out1.Write(data)
		}
		return nil
	})
	if err != nil || r1.ExitCode != 0 || r1.SandboxReused {
		t.Fatalf("r1 unexpected: res=%+v err=%v", r1, err)
	}
	r2, err := p.Exec(context.Background(), reqPickman, nil)
	if err != nil || r2.ExitCode != 0 || !r2.SandboxReused || r2.WorkerID != r1.WorkerID {
		t.Fatalf("r2 should reuse worker %s: res=%+v err=%v", r1.WorkerID, r2, err)
	}

	// Different project home (z-nile) must NOT share pickman's worker
	reqZnile := reqPickman
	reqZnile.Home = "z-nile"
	reqZnile.Cwd = filepath.Join(co1, "z-nile")
	r3, err := p.Exec(context.Background(), reqZnile, nil)
	if err != nil || r3.ExitCode != 0 || r3.WorkerID == r1.WorkerID {
		t.Fatalf("different home must get distinct worker: r1=%s r3=%+v err=%v", r1.WorkerID, r3, err)
	}

	// Different kind (signal) triggers LRU eviction because MaxWorkers=2
	reqSig := testpool.ExecRequest{
		CheckoutRoot: co1,
		Kind:         testpool.KindSignal,
		ToolPin:      "sigpin1",
		Cwd:          co1,
		Command:      []string{filepath.Join(toolsDir, "go"), "test", "./..."},
		Env:          []string{"PATH=" + toolsDir + ":/usr/bin:/bin"},
	}
	r4, err := p.Exec(context.Background(), reqSig, nil)
	if err != nil || r4.ExitCode != 0 || r4.WorkerID == r1.WorkerID || r4.WorkerID == r3.WorkerID {
		t.Fatalf("signal kind must get distinct worker: r4=%+v err=%v", r4, err)
	}

	st := p.Status()
	if len(st.Workers) > 2 {
		t.Fatalf("bounded pool exceeded MaxWorkers=2: got %d", len(st.Workers))
	}
	if st.TotalSpawns != 3 || st.TotalReuses != 1 || st.RecycleReasons["evict"] != 1 {
		t.Fatalf("unexpected pool metrics: %+v", st)
	}

	// Drain recycles idle workers cleanly
	drained := p.Drain("", "")
	if drained != 2 {
		t.Fatalf("expected 2 drained workers, got %d", drained)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Lstat(scratchRoot); !os.IsNotExist(err) {
		t.Fatalf("scratchRoot %s should be removed on Close, lstat err=%v", scratchRoot, err)
	}
}
]==]

local LIVECMD_POOL_TEST_GO = [==[
package livecmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/livecmd"
	"znile/internal/proc"
	"znile/internal/testpool"
	"znile/internal/wire"
)

func TestF0616WireWorkerHelper(t *testing.T) {
	if os.Getenv("F0616_WIRE_HELPER") != "1" {
		return
	}
	os.Exit(testpool.RunWorkerWith(testpool.WorkerConfig{
		Kind:        os.Getenv("F0616_KIND"),
		ScratchRoot: os.Getenv("F0616_SCRATCH"),
		ParentPID:   os.Getppid(),
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Sweep:       func(_, _ int) (int, error) { return 0, nil },
	}))
}

type wireHandle struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (h *wireHandle) PID() int              { return h.cmd.Process.Pid }
func (h *wireHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *wireHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *wireHandle) Wait() error           { return h.cmd.Wait() }
func (h *wireHandle) Kill() error           { return proc.KillGroup(h.cmd.Process.Pid, 100*time.Millisecond) }

func TestF0616LivePoolWire(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "znlive")
	buildCmd := exec.Command("go", "build", "-o", bin, "../../cmd/znlive")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build znlive: %v\n%s", err, out)
	}

	// 1. Named-dir guard: --pool-max refused on default state dir (exit 2)
	var outBuf, errBuf bytes.Buffer
	code := livecmd.RunLive([]string{"pool-status", "--pool-max", "2"}, livecmd.Options{
		Stdout: &outBuf,
		Stderr: &errBuf,
		Env:    []string{"PATH=/usr/bin:/bin", "HOME=" + tmp},
	})
	if code != livecmd.ExitUsage {
		t.Fatalf("expected ExitUsage (2) for --pool-max on default dir, got %d stderr=%s", code, errBuf.String())
	}

	// 2. Live znlive serve inside tests/run jail (can_sandbox == false):
	//    - pool-status reports ok + max_workers + max_per_key + can_sandbox field
	//    - /bin/sh rejected as not pooled BEFORE can_sandbox check
	//    - valid go test returns ExitUnavailable (3) WITHOUT writing --status-file
	//    - pool-drain succeeds
	stateDir := filepath.Join(tmp, "state")
	srv := exec.Command(bin, "serve", "--dir", stateDir, "--idle-exit", "20s", "--pool-max", "4", "--pool-per-key", "2", "--pool-idle", "10s")
	srv.Env = append(os.Environ(), "TMPDIR="+os.Getenv("TMPDIR"), "ZN_LIVE_DIR="+filepath.Join(tmp, "unused"))
	if err := srv.Start(); err != nil {
		t.Fatalf("start serve: %v", err)
	}
	defer func() {
		_ = exec.Command(bin, "shutdown", "--dir", stateDir).Run()
		_ = srv.Wait()
	}()

	var statusRep map[string]any
	for i := 0; i < 200; i++ {
		c := exec.Command(bin, "pool-status", "--dir", stateDir)
		c.Env = srv.Env
		out, err := c.Output()
		if err == nil {
			var rep map[string]any
			if json.Unmarshal(out, &rep) == nil && rep["ok"] == true {
				statusRep = rep
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	if statusRep == nil {
		t.Fatalf("daemon did not answer pool-status")
	}
	if int(statusRep["max_workers"].(float64)) != 4 || int(statusRep["max_per_key"].(float64)) != 2 {
		t.Fatalf("unexpected pool-status limits: %v", statusRep)
	}
	if _, hasCan := statusRep["can_sandbox"]; !hasCan {
		t.Fatalf("pool-status missing can_sandbox: %v", statusRep)
	}

	co := filepath.Join(tmp, "repo")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	co, _ = filepath.EvalSymlinks(co)

	bad := exec.Command(bin, "pool-exec", "--dir", stateDir, "--kind", "signal", "--checkout", co, "--cwd", co, "--", "/bin/sh", "-c", "echo no")
	bad.Env = srv.Env
	badOut, badErr := bad.CombinedOutput()
	if badErr == nil {
		t.Fatalf("expected pool-exec to reject /bin/sh, got ok: %s", badOut)
	}
	if !strings.Contains(string(badOut), "not pooled") && !strings.Contains(string(badOut), "refused") {
		t.Fatalf("expected refusal message naming pool rule, got: %s", badOut)
	}

	if canSB, _ := statusRep["can_sandbox"].(bool); !canSB {
		sf := filepath.Join(tmp, "unavail-status.json")
		unavail := exec.Command(bin, "pool-exec", "--dir", stateDir, "--kind", "signal", "--checkout", co, "--cwd", co, "--status-file", sf, "--", "go", "test", "./...")
		unavail.Env = srv.Env
		var uErr bytes.Buffer
		unavail.Stderr = &uErr
		err := unavail.Run()
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != livecmd.ExitUnavailable {
			t.Fatalf("expected ExitUnavailable (3) when can_sandbox=false, got err=%v stderr=%q", err, uErr.String())
		}
		if _, statErr := os.Lstat(sf); !os.IsNotExist(statErr) {
			t.Fatalf("--status-file must NOT be written on ExitUnavailable")
		}
		if strings.TrimSpace(uErr.String()) != "" {
			t.Fatalf("pool-exec --status-file must suppress stderr chatter on pre-execution ExitUnavailable, got %q", uErr.String())
		}

		// Cold default-dir pool-status --autostart inside an outer sandbox must exit 3 and NOT create <fakeMain>/.cache/live
		fakeMain := filepath.Join(tmp, "fake-main")
		_ = os.MkdirAll(filepath.Join(fakeMain, ".git"), 0o755)
		coldCmd := exec.Command(bin, "pool-status", "--autostart")
		coldCmd.Dir = fakeMain
		coldEnv := make([]string, 0, len(srv.Env)+2)
		for _, kv := range srv.Env {
			if !strings.HasPrefix(kv, "ZN_LIVE_DIR=") && !strings.HasPrefix(kv, "ZN_LIVE_ALLOW_DEFAULT=") && !strings.HasPrefix(kv, "ZN_LIVE_NO_START=") {
				coldEnv = append(coldEnv, kv)
			}
		}
		coldCmd.Env = append(coldEnv, "ZN_LIVE_DIR=", "ZN_LIVE_ALLOW_DEFAULT=1")
		coldErr := coldCmd.Run()
		var coldEE *exec.ExitError
		if !errors.As(coldErr, &coldEE) || coldEE.ExitCode() != livecmd.ExitUnavailable {
			t.Fatalf("expected ExitUnavailable (3) for cold default-dir pool-status --autostart inside outer sandbox, got err=%v", coldErr)
		}
		if _, lerr := os.Lstat(filepath.Join(fakeMain, ".cache", "live")); !os.IsNotExist(lerr) {
			t.Fatalf("cold outer-sandboxed pool-status --autostart must NOT create <fakeMain>/.cache/live, lstat=%v", lerr)
		}
	}

	dr := exec.Command(bin, "pool-drain", "--dir", stateDir)
	dr.Env = srv.Env
	drOut, err := dr.CombinedOutput()
	if err != nil {
		t.Fatalf("pool-drain failed: %v\n%s", err, drOut)
	}
	var drRep map[string]any
	if err := json.Unmarshal(drOut, &drRep); err != nil || drRep["ok"] != true {
		t.Fatalf("bad pool-drain reply: %s", drOut)
	}

	// 3. Full Unix-socket wire streaming, --status-file, non-zero exit propagation, and client-disconnect cancellation
	if runtime.GOOS != "darwin" {
		return
	}
	wsDir := filepath.Join(tmp, "ws-state")
	_ = os.MkdirAll(wsDir, 0o700)
	wsReal, _ := filepath.EvalSymlinks(wsDir)
	sock := filepath.Join(os.Getenv("TMPDIR"), "f0616-w-"+strconv.Itoa(os.Getpid())+".sock")
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	defer func() {
		ln.Close()
		_ = os.Remove(sock)
	}()
	_ = os.WriteFile(filepath.Join(wsReal, "socket"), []byte(sock+"\n"), 0o600)

	canTrue := true
	pool, err := testpool.New(testpool.Config{
		GOOS:        "darwin",
		StateDir:    wsReal,
		SockPath:    sock,
		ScratchRoot: filepath.Join(tmp, "ws-scratch"),
		MaxWorkers:  2,
		MaxPerKey:   2,
		IdleTimeout: 30 * time.Second,
		CanSandbox:  &canTrue,
		Spawner: func(_ context.Context, spec testpool.SpawnSpec) (testpool.WorkerHandle, error) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestF0616WireWorkerHelper$")
			cmd.Env = append(os.Environ(),
				"F0616_WIRE_HELPER=1",
				"F0616_KIND="+spec.Key.Kind,
				"F0616_SCRATCH="+spec.ScratchRoot,
			)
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
			return &wireHandle{cmd: cmd, stdin: in, stdout: out}, nil
		},
	})
	if err != nil {
		t.Fatalf("New wire pool: %v", err)
	}
	defer pool.Close()

	core := live.New(live.Config{})
	ws := &wire.Server{
		Core:       core,
		Dir:        wsReal,
		SockPath:   sock,
		PoolExec:   livecmd.WirePoolExec(pool),
		PoolStatus: livecmd.WirePoolStatus(pool),
		PoolDrain:  livecmd.WirePoolDrain(pool),
	}
	sctx, scancel := context.WithCancel(context.Background())
	sDone := make(chan error, 1)
	go func() { sDone <- ws.Serve(sctx, ln) }()
	defer func() {
		scancel()
		<-sDone
	}()

	toolsDir := t.TempDir()
	fakeGo := filepath.Join(toolsDir, "go")
	pidFile := filepath.Join(tmp, "slow.pid")
	script := `#!/bin/sh
if [ "$F0616_WIRE_MODE" = "exit7" ]; then
  printf 'ARROW_OUT:\342\206\222\n'
  printf 'ERR_LINE\n' >&2
  exit 7
fi
if [ "$F0616_WIRE_MODE" = "sleep" ]; then
  echo $$ > "` + pidFile + `"
  printf 'STARTED\n'
  sleep 30
  exit 0
fi
exit 0
`
	if err := os.WriteFile(fakeGo, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// 3a. Streaming stdout/stderr + non-zero exit + --status-file
	sf := filepath.Join(tmp, "ran-status.json")
	var cOut, cErr bytes.Buffer
	rc := livecmd.RunLive([]string{
		"pool-exec", "--dir", wsReal, "--kind", "signal", "--checkout", co, "--cwd", co,
		"--status-file", sf, "--", fakeGo, "test", "./...",
	}, livecmd.Options{
		Stdout: &cOut,
		Stderr: &cErr,
		Env:    []string{"PATH=" + toolsDir + ":/usr/bin:/bin", "F0616_WIRE_MODE=exit7"},
	})
	if rc != 7 {
		t.Fatalf("expected child exit 7, got %d stdout=%q stderr=%q", rc, cOut.String(), cErr.String())
	}
	if !strings.Contains(cOut.String(), "ARROW_OUT:→") || !strings.Contains(cErr.String(), "ERR_LINE") {
		t.Fatalf("stream mismatch stdout=%q stderr=%q", cOut.String(), cErr.String())
	}
	sfBytes, err := os.ReadFile(sf)
	if err != nil {
		t.Fatalf("status-file missing: %v", err)
	}
	var sfDoc map[string]any
	if err := json.Unmarshal(sfBytes, &sfDoc); err != nil || sfDoc["ran"] != true || int(sfDoc["exit_code"].(float64)) != 7 {
		t.Fatalf("bad status-file: %s", sfBytes)
	}

	// 3b. Client disconnect cancels in-flight worker request and kills child process
	conn, err := wire.Dial(sock, "")
	if err != nil {
		t.Fatalf("dial sock: %v", err)
	}
	reqLine, _ := json.Marshal(live.Request{
		Op: "pool-exec", Dir: wsReal, Proto: live.Proto, Timeout: 30,
		Pool: &live.PoolRequest{
			CheckoutRoot: co, Kind: testpool.KindSignal, ToolPin: "wire-pin", Cwd: co,
			Command: []string{fakeGo, "test", "./..."},
			Env:     []string{"PATH=" + toolsDir + ":/usr/bin:/bin", "F0616_WIRE_MODE=sleep"},
		},
	})
	_, _ = conn.Write(append(reqLine, '\n'))
	// Wait until child wrote its pidFile, then hang up the socket!
	var childPID int
	for i := 0; i < 200; i++ {
		if b, err := os.ReadFile(pidFile); err == nil {
			if p, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && p > 1 {
				childPID = p
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	if childPID == 0 {
		t.Fatalf("sleep child did not start")
	}
	_ = conn.Close()
	dead := false
	for i := 0; i < 200; i++ {
		if proc.ProbePID(childPID) != nil {
			dead = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !dead {
		_ = proc.KillGroup(childPID, 100*time.Millisecond)
		t.Fatalf("child pid %d survived client disconnect cancellation", childPID)
	}
}
]==]

return t.spec("f0616 AC1 bounded pre-jailed worker pool lifecycle", function(it)
	it(
		"AC1: testpool bounds workers, isolates keys by checkout/home/kind/pin, reuses warm workers, enforces default-daemon checkout scope, rejects general shell commands, and cleans up on Close",
		function()
			t.assert(
				fs.isDir(`{TOP}/z-nile/go/internal/testpool`),
				"missing z-nile/go/internal/testpool package"
			)
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-pool-lifecycle/unit`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local ok, err = pcall(function()
				local goDir = copyGoTree(base)
				fs.writeFile(`{goDir}/internal/testpool/f0616_ac1_test.go`, POOL_LIFECYCLE_TEST_GO)
				local r = runGoTest(
					goDir,
					goEnv(base),
					{ "-count=1", "-v", "-run", "^TestF0616PoolLifecycle$", "./internal/testpool" }
				)
				t.assert(r.ok, `TestF0616PoolLifecycle failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
				t.expect(string.find(r.stdout, "PASS: TestF0616PoolLifecycle", 1, true) ~= nil).toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)

	it(
		"AC1: znlive pool-exec, pool-status, and pool-drain stream losslessly over Unix socket, cancel on client disconnect, return ExitUnavailable without status-file when can_sandbox is false, keep daemonEnv clean, enforce named-dir pool flags, and honor ZN_BOUNDED_DEADLINE pool rules",
		function()
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/livecmd/pool.go`),
				"missing z-nile/go/internal/livecmd/pool.go"
			)
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-pool-lifecycle/wire`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local ok, err = pcall(function()
				local goDir = copyGoTree(base)
				fs.writeFile(`{goDir}/internal/livecmd/f0616_ac1_wire_test.go`, LIVECMD_POOL_TEST_GO)
				local r = runGoTest(
					goDir,
					goEnv(base),
					{ "-count=1", "-v", "-run", "^TestF0616LivePoolWire$", "./internal/livecmd" }
				)
				t.assert(r.ok, `TestF0616LivePoolWire failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
				t.expect(string.find(r.stdout, "PASS: TestF0616LivePoolWire", 1, true) ~= nil).toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)
end)
