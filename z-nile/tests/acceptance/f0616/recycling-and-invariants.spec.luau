--!strict
-- f0616 AC3: worker recycling on tool-pin change, idle timeout, abnormal exit, and sweep
-- failure; BuildSpecProfile/BuildSignalProfile invariants (write, symlink, network, znlive
-- socket deny, signal confinement); ReadGuardLog symlink/FIFO protection; pure SweepSandbox
-- and SelectEPERMAnchor interlocks; unjailed RunWorker startup refusal; and pipe-EOF lifeline.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/f0616-recycling.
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

local RECYCLE_TEST_GO = [==[
package testpool_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
	"znile/internal/testpool"
)

func TestF0616RecycleWorkerHelper(t *testing.T) {
	if os.Getenv("F0616_HELPER") != "1" {
		return
	}
	sweepFn := func(_, _ int) (int, error) { return 0, nil }
	if os.Getenv("F0616_FAIL_SWEEP") == "1" {
		sweepFn = func(_, _ int) (int, error) { return 0, errors.New("simulated sweep interlock failure") }
	}
	os.Exit(testpool.RunWorkerWith(testpool.WorkerConfig{
		Kind:        os.Getenv("F0616_KIND"),
		ScratchRoot: os.Getenv("F0616_SCRATCH"),
		ParentPID:   os.Getppid(),
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Sweep:       sweepFn,
	}))
}

type recHandle struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (h *recHandle) PID() int              { return h.cmd.Process.Pid }
func (h *recHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *recHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *recHandle) Wait() error           { return h.cmd.Wait() }
func (h *recHandle) Kill() error           { return proc.KillGroup(h.cmd.Process.Pid, 100*time.Millisecond) }

func TestF0616Recycling(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool test")
	}
	base := t.TempDir()
	co := filepath.Join(base, "repo")
	home := filepath.Join(co, "pickman")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	_ = os.MkdirAll(filepath.Join(home, ".cache"), 0o755)
	co, _ = filepath.EvalSymlinks(co)
	home = filepath.Join(co, "pickman")

	secretFile := filepath.Join(base, "outside-secret.txt")
	if err := os.WriteFile(secretFile, []byte("TOP_SECRET_TOKEN_F0616"), 0o600); err != nil {
		t.Fatal(err)
	}

	toolsDir := t.TempDir()
	lune := filepath.Join(toolsDir, "lune")
	script := `#!/bin/sh
if [ "$F0616_MODE" = "kill-parent" ]; then
  kill -KILL "$PPID" 2>/dev/null || true
  sleep 1
fi
if [ "$F0616_MODE" = "open-browser" ]; then
  open https://example.invalid
fi
if [ "$F0616_MODE" = "symlink-log" ]; then
  ln -sf "` + secretFile + `" "$TMPDIR/guard/opened.log"
fi
echo "OK"
exit 0
`
	if err := os.WriteFile(lune, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	failNextSweep := false
	p, err := testpool.New(testpool.Config{
		GOOS:        "darwin",
		StateDir:    filepath.Join(base, "state"),
		SockPath:    filepath.Join(base, "test.sock"),
		ScratchRoot: filepath.Join(base, "scratch"),
		MaxWorkers:  4,
		MaxPerKey:   2,
		IdleTimeout: 150 * time.Millisecond,
		Spawner: func(_ context.Context, spec testpool.SpawnSpec) (testpool.WorkerHandle, error) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestF0616RecycleWorkerHelper$")
			env := append(os.Environ(),
				"F0616_HELPER=1",
				"F0616_KIND="+spec.Key.Kind,
				"F0616_SCRATCH="+spec.ScratchRoot,
			)
			if failNextSweep {
				env = append(env, "F0616_FAIL_SWEEP=1")
				failNextSweep = false
			}
			cmd.Env = env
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
			return &recHandle{cmd: cmd, stdin: in, stdout: out}, nil
		},
	})
	if err != nil {
		t.Fatalf("New pool: %v", err)
	}
	defer p.Close()

	runPin := func(pin, mode string) (testpool.ExecResult, string, error) {
		var out bytes.Buffer
		env := []string{"PATH=" + toolsDir + ":/usr/bin:/bin"}
		if mode != "" {
			env = append(env, "F0616_MODE="+mode)
		}
		res, err := p.Exec(context.Background(), testpool.ExecRequest{
			CheckoutRoot: co,
			Home:         "pickman",
			Kind:         testpool.KindSpec,
			ToolPin:      pin,
			Cwd:          home,
			Command:      []string{lune, "run", "tests/run", "--", "tests/a.spec.luau"},
			Env:          env,
			Ceilings:     []string{co, home},
		}, func(_ string, data []byte) error {
			out.Write(data)
			return nil
		})
		return res, out.String(), err
	}

	// 1. Tool-pin change recycles old idle worker
	r1, _, err := runPin("pin-A", "")
	if err != nil || r1.ExitCode != 0 {
		t.Fatalf("pin-A failed: %+v %v", r1, err)
	}
	r2, _, err := runPin("pin-B", "")
	if err != nil || r2.ExitCode != 0 || r2.WorkerID == r1.WorkerID {
		t.Fatalf("pin-B should spawn new worker: r1=%s r2=%+v err=%v", r1.WorkerID, r2, err)
	}
	if p.Status().RecycleReasons["tool-pin"] < 1 {
		t.Fatalf("expected tool-pin recycle >= 1, got %+v", p.Status().RecycleReasons)
	}

	// 2. Idle timeout recycles idle worker
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if p.Status().RecycleReasons["idle"] >= 1 && len(p.Status().Workers) == 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	st := p.Status()
	if st.RecycleReasons["idle"] < 1 || len(st.Workers) != 0 {
		t.Fatalf("expected idle recycle and 0 workers, got %+v", st)
	}

	// 3. Browser guard fails request with exact message and exit code 1
	rb, outB, err := runPin("pin-C", "open-browser")
	if err != nil {
		t.Fatalf("browser guard returned transport err instead of exit 1: %v", err)
	}
	if rb.ExitCode != 1 || !rb.BrowserViolated || !strings.Contains(outB, "FAIL a spec started a browser") {
		t.Fatalf("browser guard did not catch open: res=%+v out=%s", rb, outB)
	}

	// 4. Symlinked opened.log fails closed as BrowserViolated WITHOUT leaking target secret
	rSym, outSym, err := runPin("pin-C", "symlink-log")
	if err != nil {
		t.Fatalf("symlink-log returned transport err instead of exit 1: %v", err)
	}
	if rSym.ExitCode != 1 || !rSym.BrowserViolated {
		t.Fatalf("symlinked opened.log must fail closed with BrowserViolated: res=%+v out=%s", rSym, outSym)
	}
	if strings.Contains(outSym, "TOP_SECRET_TOKEN_F0616") {
		t.Fatalf("ReadGuardLog followed symlink and leaked host secret: %s", outSym)
	}

	// 5. Abnormal worker exit mid-request recycles worker, returns exit 1, and next request recovers
	rBad, _, _ := runPin("pin-C", "kill-parent")
	if rBad.ExitCode == 0 || rBad.RecycledReason != "abnormal-exit" {
		t.Fatalf("expected abnormal-exit non-zero result, got %+v", rBad)
	}
	if p.Status().RecycleReasons["abnormal-exit"] < 1 {
		t.Fatalf("expected abnormal-exit recycle metric, got %+v", p.Status().RecycleReasons)
	}

	// 6. Sweep failure recycles worker and returns non-zero, then next request recovers
	failNextSweep = true
	rSweep, _, _ := runPin("pin-D", "")
	if rSweep.ExitCode == 0 || rSweep.RecycledReason != "sweep-failed" {
		t.Fatalf("expected sweep-failed non-zero result, got %+v", rSweep)
	}
	if p.Status().RecycleReasons["sweep-failed"] < 1 {
		t.Fatalf("expected sweep-failed recycle metric, got %+v", p.Status().RecycleReasons)
	}
	rRecover, _, err := runPin("pin-D", "")
	if err != nil || rRecover.ExitCode != 0 || rRecover.WorkerID == rSweep.WorkerID {
		t.Fatalf("pool did not recover cleanly after sweep failure: %+v %v", rRecover, err)
	}
}

func TestF0616InvariantsAndInterlock(t *testing.T) {
	// 1. BuildSpecProfile invariants
	base := t.TempDir()
	cache := filepath.Join(base, "home", ".cache")
	scratch := filepath.Join(base, "scratch", "w-1")
	sock := filepath.Join(base, "zl.sock")
	_ = os.MkdirAll(cache, 0o755)
	_ = os.MkdirAll(scratch, 0o700)
	prof, err := testpool.BuildSpecProfile(cache, scratch, sock)
	if err != nil {
		t.Fatalf("BuildSpecProfile: %v", err)
	}
	for _, needle := range []string{
		"(deny network-outbound (remote ip))",
		`(allow network-outbound (remote ip "localhost:*"))`,
		`(deny file-write* (subpath "/"))`,
		`(allow file-write* (subpath "/dev"))`,
		`(deny file-write* (literal "`,
		"(vnode-type SYMLINK)",
		`(deny network-outbound (literal "` + sock + `"))`,
		"(deny signal (with no-log))",
		"(allow signal (target same-sandbox))",
	} {
		if !strings.Contains(prof, needle) {
			t.Fatalf("BuildSpecProfile missing %q:\n%s", needle, prof)
		}
	}

	// 2. BuildSignalProfile invariants
	sigProf := testpool.BuildSignalProfile()
	for _, needle := range []string{
		"(allow file-write-setugid)",
		"(deny signal (with no-log))",
		"(allow signal (target same-sandbox))",
	} {
		if !strings.Contains(sigProf, needle) {
			t.Fatalf("BuildSignalProfile missing %q: %s", needle, sigProf)
		}
	}

	// 3. ReadGuardLog refuses FIFO without blocking
	fifoReq := filepath.Join(base, "fifo-req")
	_ = os.MkdirAll(filepath.Join(fifoReq, "guard"), 0o755)
	fifoPath := filepath.Join(fifoReq, "guard", "opened.log")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	violated, _, _ := testpool.ReadGuardLog(fifoReq)
	if !violated {
		t.Fatalf("ReadGuardLog must fail closed on FIFO opened.log")
	}

	// 4. SweepSandbox pure interlock refuses when anchor does NOT return EPERM (no real kills!)
	var signaled []int
	recFn := func(target int, sig syscall.Signal) error {
		if sig != 0 {
			signaled = append(signaled, target)
		}
		return nil
	}
	if _, err := testpool.SweepSandbox(5000, 6000, func() ([]int, error) { return []int{5000, 6000, 7000}, nil }, recFn); err == nil {
		t.Fatalf("SweepSandbox must refuse when anchor does not return EPERM")
	}
	if len(signaled) != 0 {
		t.Fatalf("SweepSandbox signaled PIDs %v despite failed interlock", signaled)
	}

	// 5. SweepSandbox sweeps only signalable in-sandbox PIDs when anchor returns EPERM
	var kills []int
	dead := map[int]bool{}
	confinedFn := func(target int, sig syscall.Signal) error {
		if target == 5000 || target == 8000 {
			return syscall.EPERM
		}
		if dead[target] {
			return syscall.ESRCH
		}
		if sig == syscall.SIGKILL {
			dead[target] = true
			kills = append(kills, target)
		}
		return nil
	}
	n, err := testpool.SweepSandbox(5000, 6000, func() ([]int, error) { return []int{5000, 6000, 7000, 8000}, nil }, confinedFn)
	if err != nil {
		t.Fatalf("SweepSandbox valid sweep failed: %v", err)
	}
	if n != 1 || len(kills) != 1 || kills[0] != 7000 {
		t.Fatalf("expected only in-sandbox pid 7000 swept, got n=%d kills=%v", n, kills)
	}

	// 6. SelectEPERMAnchor handles SIGKILL reparenting (parent ESRCH -> selects another same-UID EPERM anchor; unjailed -> error)
	reparentFn := func(target int, _ syscall.Signal) error {
		if target == 5000 {
			return syscall.ESRCH // parent znlive died via SIGKILL
		}
		if target == 8000 {
			return syscall.EPERM // another same-UID process outside sandbox
		}
		return nil
	}
	anc, needSweep, err := testpool.SelectEPERMAnchor(5000, 6000, func() ([]int, error) { return []int{6000, 7000, 8000}, nil }, reparentFn)
	if err != nil || !needSweep || anc != 8000 {
		t.Fatalf("SelectEPERMAnchor reparented failed: anc=%d need=%v err=%v", anc, needSweep, err)
	}
	if _, _, err := testpool.SelectEPERMAnchor(5000, 6000, func() ([]int, error) { return []int{6000, 7000}, nil }, recFn); err == nil {
		t.Fatalf("SelectEPERMAnchor must refuse unjailed process where no same-UID PID returns EPERM")
	}

	// 7. Production RunWorker refuses missing/invalid --parent-pid AND unjailed real parentPID immediately at startup
	if code := testpool.RunWorker([]string{"--kind", "spec", "--scratch", scratch, "--parent-pid", "0"}, strings.NewReader(""), io.Discard, io.Discard); code == 0 {
		t.Fatalf("RunWorker must refuse --parent-pid 0")
	}
	// Invoking RunWorker in-process with our real same-sandbox parent PID (where ProbePID returns nil, not EPERM) must refuse at startup
	if code := testpool.RunWorker([]string{"--kind", "spec", "--scratch", scratch, "--parent-pid", strconv.Itoa(os.Getppid())}, strings.NewReader(""), io.Discard, io.Discard); code == 0 {
		t.Fatalf("RunWorker must refuse startup when parentPID is signalable (not EPERM)")
	}

	// 8. Pipe-EOF lifeline: closing stdin makes worker exit cleanly
	cmd := exec.Command(os.Args[0], "-test.run=^TestF0616RecycleWorkerHelper$")
	cmd.Env = append(os.Environ(),
		"F0616_HELPER=1",
		"F0616_KIND=spec",
		"F0616_SCRATCH="+scratch,
	)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = in.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("test-worker did not exit cleanly on stdin EOF: %v", err)
		}
	case <-time.After(3 * time.Second):
		_ = proc.KillGroup(cmd.Process.Pid, 100*time.Millisecond)
		t.Fatalf("test-worker hung after stdin EOF (broken parent-death lifeline)")
	}
}
]==]

return t.spec("f0616 AC3 recycling and security invariants", function(it)
	it(
		"AC3: workers recycle cleanly on tool-pin change, idle timeout, abnormal worker exit, and sweep failure while preserving subsequent requests",
		function()
			t.assert(
				fs.isDir(`{TOP}/z-nile/go/internal/testpool`),
				"missing z-nile/go/internal/testpool package"
			)
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-recycling/recycle`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local ok, err = pcall(function()
				local goDir = copyGoTree(base)
				fs.writeFile(`{goDir}/internal/testpool/f0616_ac3_test.go`, RECYCLE_TEST_GO)
				local r = runGoTest(
					goDir,
					goEnv(base),
					{ "-count=1", "-v", "-run", "^TestF0616Recycling$", "./internal/testpool" }
				)
				t.assert(r.ok, `TestF0616Recycling failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
				t.expect(string.find(r.stdout, "PASS: TestF0616Recycling", 1, true) ~= nil).toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)

	it(
		"AC3: BuildSpecProfile, BuildSignalProfile, ReadGuardLog symlink/FIFO protection, SweepSandbox and SelectEPERMAnchor interlocks, startup unjailed refusal, and pipe-EOF lifeline preserve all fence.luau and pickman_signal_jail invariants",
		function()
			t.assert(
				fs.isDir(`{TOP}/z-nile/go/internal/testpool`),
				"missing z-nile/go/internal/testpool package"
			)
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-recycling/invariants`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local ok, err = pcall(function()
				local goDir = copyGoTree(base)
				fs.writeFile(`{goDir}/internal/testpool/f0616_ac3_test.go`, RECYCLE_TEST_GO)
				local r = runGoTest(goDir, goEnv(base), {
					"-count=1",
					"-v",
					"-run",
					"^TestF0616InvariantsAndInterlock$",
					"./internal/testpool",
				})
				t.assert(r.ok, `TestF0616InvariantsAndInterlock failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
				t.expect(string.find(r.stdout, "PASS: TestF0616InvariantsAndInterlock", 1, true) ~= nil)
					.toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)
end)
