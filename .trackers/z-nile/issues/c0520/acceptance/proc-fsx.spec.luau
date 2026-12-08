--!strict
-- c0520 AC3: z-nile/go/internal/proc and z-nile/go/internal/fsx enforce process-group timeouts (124/123),
-- wall=... cpu=... timing, exclusive flock queue locking (75), O_EXCL|O_NOFOLLOW atomic replace, and SHA-256.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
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

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local PROC_ACCEPTANCE_GO = [==[
package proc_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
)

func TestC0520ProcBoundedAndTiming(t *testing.T) {
	if proc.ExitLockHeld != 75 || proc.ExitStarterGone != 123 || proc.ExitTimeout != 124 || proc.DefaultGrace != 2*time.Second {
		t.Fatalf("constants mismatch: lock=%d starter=%d timeout=%d grace=%v",
			proc.ExitLockHeld, proc.ExitStarterGone, proc.ExitTimeout, proc.DefaultGrace)
	}

	// Normal exit + ZN_BOUNDED_DEADLINE + Timing formatting
	var out bytes.Buffer
	res, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "echo $ZN_BOUNDED_DEADLINE; exit 0"}, proc.RunOptions{
		Stdout:  &out,
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("RunBounded normal: %v", err)
	}
	if res.ExitCode != 0 || res.TimedOut || res.StarterGone {
		t.Fatalf("unexpected normal result: %+v", res)
	}
	dlStr := strings.TrimSpace(out.String())
	if _, err := strconv.ParseInt(dlStr, 10, 64); err != nil {
		t.Fatalf("ZN_BOUNDED_DEADLINE not epoch int: %q", dlStr)
	}
	formatted := res.Timing.Format()
	if !regexp.MustCompile(`^wall=\d+\.\d{3} cpu=\d+\.\d{3}$`).MatchString(formatted) {
		t.Fatalf("Timing.Format() = %q", formatted)
	}
	tPath := filepath.Join(t.TempDir(), "timing.txt")
	if err := proc.WriteTiming(tPath, res.Timing); err != nil {
		t.Fatalf("WriteTiming: %v", err)
	}
	tb, err := os.ReadFile(tPath)
	if err != nil || string(tb) != formatted+"\n" {
		t.Fatalf("WriteTiming file = %q, err = %v", string(tb), err)
	}

	// Non-zero exit preserved
	resNZ, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "exit 7"}, proc.RunOptions{Timeout: 10 * time.Second})
	if err != nil || resNZ.ExitCode != 7 {
		t.Fatalf("non-zero exit = %+v, %v", resNZ, err)
	}

	// Timeout above MaxTimeout refused
	if _, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "exit 0"}, proc.RunOptions{Timeout: proc.MaxTimeout + time.Second}); err == nil {
		t.Fatal("RunBounded accepted Timeout > MaxTimeout")
	}

	// Wall-clock timeout with TERM ignored -> grace -> KILL -> exit 124, and grandchild reaped
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	t0 := time.Now()
	resTO, err := proc.RunBounded(context.Background(), "sh", []string{
		"-c",
		`trap '' TERM; sleep 30 & echo $! > "$1"; wait`,
		"sh",
		pidFile,
	}, proc.RunOptions{
		Timeout: 250 * time.Millisecond,
		Grace:   300 * time.Millisecond,
	})
	elapsed := time.Since(t0)
	if err != nil {
		t.Fatalf("RunBounded timeout: %v", err)
	}
	if resTO.ExitCode != proc.ExitTimeout || !resTO.TimedOut || !resTO.Killed {
		t.Fatalf("timeout result = %+v (want exit 124, TimedOut=true, Killed=true)", resTO)
	}
	if elapsed < 450*time.Millisecond {
		t.Fatalf("timeout returned too quickly (%v): TERM grace was skipped", elapsed)
	}
	if b, rerr := os.ReadFile(pidFile); rerr == nil {
		if gpid, perr := strconv.Atoi(strings.TrimSpace(string(b))); perr == nil && gpid > 0 {
			time.Sleep(50 * time.Millisecond)
			if syscall.Kill(gpid, 0) == nil {
				_ = syscall.Kill(gpid, syscall.SIGKILL)
				t.Fatalf("grandchild pid %d survived process-group KILL", gpid)
			}
		}
	}

	// Starter exit -> exit 123
	var gone atomic.Bool
	go func() {
		time.Sleep(150 * time.Millisecond)
		gone.Store(true)
	}()
	resSG, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "sleep 30"}, proc.RunOptions{
		Timeout:      10 * time.Second,
		Grace:        200 * time.Millisecond,
		PollInterval: 30 * time.Millisecond,
		StarterGone:  gone.Load,
	})
	if err != nil {
		t.Fatalf("RunBounded starter gone: %v", err)
	}
	if resSG.ExitCode != proc.ExitStarterGone || !resSG.StarterGone {
		t.Fatalf("starter-gone result = %+v (want exit 123, StarterGone=true)", resSG)
	}

	// Pipe-holding background child completes promptly (WaitDelay prevents Stdout pipe hang) and gets reaped
	var pipeBuf bytes.Buffer
	tPipe := time.Now()
	resPipe, err := proc.RunBounded(context.Background(), "sh", []string{
		"-c",
		`sleep 30 & echo done`,
	}, proc.RunOptions{
		Stdout:  &pipeBuf,
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("RunBounded pipe-holding bg child: %v", err)
	}
	if resPipe.ExitCode != 0 || resPipe.TimedOut {
		t.Fatalf("pipe-holding result = %+v (want exit 0, TimedOut=false)", resPipe)
	}
	if time.Since(tPipe) > 4*time.Second {
		t.Fatalf("pipe-holding command hung for %v (WaitDelay/reap missing)", time.Since(tPipe))
	}

	// Parent-death lifeline: SIGKILLing the Go runner tears down its Setpgid grandchild via pipe EOF
	helperPidFile := filepath.Join(t.TempDir(), "lifeline-grandchild.pid")
	helper := exec.Command(os.Args[0], "-test.run=^TestC0520LifelineHelper$")
	helper.Env = append(os.Environ(), "C0520_LIFELINE_HELPER=1", "C0520_LIFELINE_PIDFILE="+helperPidFile)
	if err := helper.Start(); err != nil {
		t.Fatalf("start lifeline helper: %v", err)
	}
	var gpid int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, rerr := os.ReadFile(helperPidFile); rerr == nil {
			if p, perr := strconv.Atoi(strings.TrimSpace(string(b))); perr == nil && p > 0 {
				gpid = p
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if gpid <= 0 {
		_ = helper.Process.Kill()
		_, _ = helper.Process.Wait()
		t.Fatal("lifeline helper did not write grandchild pid")
	}
	if err := helper.Process.Kill(); err != nil {
		t.Fatalf("SIGKILL lifeline helper: %v", err)
	}
	_, _ = helper.Process.Wait()
	reaped := false
	reapDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(reapDeadline) {
		if syscall.Kill(gpid, 0) != nil {
			reaped = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !reaped {
		_ = syscall.Kill(gpid, syscall.SIGKILL)
		t.Fatalf("grandchild pid %d survived SIGKILL of RunBounded caller (missing lifeline)", gpid)
	}
}

func TestC0520LifelineHelper(t *testing.T) {
	if os.Getenv("C0520_LIFELINE_HELPER") != "1" {
		return
	}
	pidFile := os.Getenv("C0520_LIFELINE_PIDFILE")
	_, _ = proc.RunBounded(context.Background(), "sh", []string{
		"-c",
		`trap '' TERM; sleep 30 & echo $! > "$1"; wait`,
		"sh",
		pidFile,
	}, proc.RunOptions{
		Timeout: 20 * time.Second,
		Grace:   200 * time.Millisecond,
	})
}

func TestC0520ProcFlockContention(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "lock")

	lk1, err := proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{
		Holder: "pid=1\tcheckout=test\tmode=affected",
	})
	if err != nil {
		t.Fatalf("first AcquireLock: %v", err)
	}

	// Contended non-blocking -> exit 75 + ErrLockHeld
	_, err = proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{Wait: 0})
	if !errors.Is(err, proc.ErrLockHeld) {
		t.Fatalf("contended AcquireLock err = %v, want ErrLockHeld", err)
	}
	var le *proc.LockError
	if !errors.As(err, &le) || le.ExitCode != proc.ExitLockHeld {
		t.Fatalf("LockError = %+v, want ExitCode 75", le)
	}
	if !strings.Contains(le.Holder, "checkout=test") {
		t.Fatalf("LockError.Holder = %q, want holder info", le.Holder)
	}

	// Starter gone while waiting -> exit 123
	var gone atomic.Bool
	go func() {
		time.Sleep(100 * time.Millisecond)
		gone.Store(true)
	}()
	_, err = proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{
		Wait:         5 * time.Second,
		PollInterval: 25 * time.Millisecond,
		StarterGone:  gone.Load,
	})
	if !errors.Is(err, proc.ErrStarterGone) {
		t.Fatalf("starter-gone lock err = %v, want ErrStarterGone", err)
	}
	var sle *proc.LockError
	if !errors.As(err, &sle) || sle.ExitCode != proc.ExitStarterGone {
		t.Fatalf("starter-gone LockError = %+v, want ExitCode 123", sle)
	}

	// Release then acquire succeeds
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = lk1.Release()
	}()
	lk2, err := proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{
		Wait:         2 * time.Second,
		PollInterval: 25 * time.Millisecond,
		Holder:       "pid=2",
	})
	if err != nil {
		t.Fatalf("AcquireLock after release: %v", err)
	}
	// Verify holder metadata was truncated/rewritten cleanly on handoff (no stale tail from lk1)
	_, err = proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{Wait: 0})
	var le2 *proc.LockError
	if !errors.As(err, &le2) || le2.ExitCode != proc.ExitLockHeld {
		t.Fatalf("post-handoff contention LockError = %+v, err=%v", le2, err)
	}
	if strings.TrimSpace(le2.Holder) != "pid=2" {
		t.Fatalf("post-handoff Holder = %q, want exact %q (stale lk1 bytes?)", le2.Holder, "pid=2")
	}
	if err := lk2.Release(); err != nil {
		t.Fatalf("second Release: %v", err)
	}

	// Symlink at lockPath refused
	symLock := filepath.Join(dir, "symlink-lock")
	if err := os.Symlink(filepath.Join(dir, "other"), symLock); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.AcquireLock(context.Background(), symLock, proc.LockOptions{}); err == nil {
		t.Fatal("AcquireLock accepted symlink lockPath")
	}
}
]==]

local FSX_ACCEPTANCE_GO = [==[
package fsx_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/fsx"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestC0520FsxReplaceAndSHA256(t *testing.T) {
	dir := t.TempDir()

	// 1. Atomic replace regular file
	dest := filepath.Join(dir, "data.txt")
	if err := fsx.ReplaceFile(dest, []byte("first\n"), 0o644); err != nil {
		t.Fatalf("ReplaceFile create: %v", err)
	}
	if err := fsx.ReplaceFile(dest, []byte("second\n"), 0o600); err != nil {
		t.Fatalf("ReplaceFile overwrite: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "second\n" {
		t.Fatalf("content = %q, err = %v", string(got), err)
	}
	st, err := os.Lstat(dest)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, err = %v", st.Mode(), err)
	}
	// No leftover temp files in dir
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("unexpected temp files left behind: %d entries", len(entries))
	}

	// 2. Symlink to a file is replaced, never followed
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("untouched\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if err := fsx.ReplaceFile(link, []byte("replaced\n"), 0o644); err != nil {
		t.Fatalf("ReplaceFile symlink: %v", err)
	}
	linfo, err := os.Lstat(link)
	if err != nil || linfo.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("link is still a symlink after ReplaceFile")
	}
	vdata, err := os.ReadFile(victim)
	if err != nil || string(vdata) != "untouched\n" {
		t.Fatalf("symlink target was modified: %q", string(vdata))
	}

	// 3. Symlink to a directory is replaced, leaving target dir untouched
	targetDir := filepath.Join(dir, "target-dir")
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(dir, "dir-link")
	if err := os.Symlink(targetDir, dirLink); err != nil {
		t.Fatal(err)
	}
	if err := fsx.ReplaceFile(dirLink, []byte("plain\n"), 0o644); err != nil {
		t.Fatalf("ReplaceFile dir symlink: %v", err)
	}
	if fi, err := os.Stat(targetDir); err != nil || !fi.IsDir() {
		t.Fatalf("targetDir damaged after replacing symlink to it")
	}

	// 3b. Dangling symlink is replaced without error
	dangling := filepath.Join(dir, "dangling-link")
	if err := os.Symlink(filepath.Join(dir, "does-not-exist"), dangling); err != nil {
		t.Fatal(err)
	}
	if err := fsx.ReplaceFile(dangling, []byte("solid\n"), 0o644); err != nil {
		t.Fatalf("ReplaceFile dangling symlink: %v", err)
	}
	if dinfo, err := os.Lstat(dangling); err != nil || dinfo.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("dangling symlink was not replaced")
	}

	// 4. Real directory and trailing-slash destinations are refused
	if err := fsx.ReplaceFile(targetDir, []byte("nope"), 0o644); err == nil {
		t.Fatal("ReplaceFile on real directory succeeded, want error")
	}
	if err := fsx.ReplaceFile(filepath.Join(dir, "trailing")+"/", []byte("nope"), 0o644); err == nil {
		t.Fatal("ReplaceFile on trailing-slash dest succeeded, want error")
	}
	if err := fsx.ReplaceFile(dirLink+"/", []byte("nope"), 0o644); err == nil {
		t.Fatal("ReplaceFile on trailing-slash symlink dest succeeded, want error")
	}

	// 4b. Mid-stream reader failure returns error and leaves no temp files behind
	failDir := t.TempDir()
	failDest := filepath.Join(failDir, "fail.txt")
	if err := fsx.ReplaceFileFromReader(failDest, errReader{}, 0o644); err == nil {
		t.Fatal("ReplaceFileFromReader with failing reader succeeded, want error")
	}
	if left, err := os.ReadDir(failDir); err != nil || len(left) != 0 {
		t.Fatalf("ReplaceFileFromReader left %d files behind on error", len(left))
	}

	// 5. SHA-256 digests
	const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	const abcHash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if h := fsx.SHA256Bytes(nil); h != emptyHash {
		t.Fatalf("SHA256Bytes(nil) = %q", h)
	}
	if h := fsx.SHA256Bytes([]byte("abc")); h != abcHash {
		t.Fatalf("SHA256Bytes(abc) = %q", h)
	}
	if h, err := fsx.SHA256Reader(strings.NewReader("abc")); err != nil || h != abcHash {
		t.Fatalf("SHA256Reader(abc) = %q, %v", h, err)
	}
	abcFile := filepath.Join(dir, "abc.txt")
	if err := fsx.ReplaceFile(abcFile, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if h, err := fsx.SHA256File(abcFile); err != nil || h != abcHash {
		t.Fatalf("SHA256File(abc) = %q, %v", h, err)
	}
}
]==]

return t.spec("c0520 AC3 Go internal/proc and internal/fsx", function(it)
	it(
		"z-nile/go/internal/proc and z-nile/go/internal/fsx pass unit tests and black-box timeout, starter-exit, timing, flock, symlink-safe replace, and SHA-256 checks",
		function()
			local top = checkout()
			local procSrc = `{top}/z-nile/go/internal/proc`
			local fsxSrc = `{top}/z-nile/go/internal/fsx`
			t.expect(fs.isDir(procSrc)).toBe(true)
			t.expect(fs.isDir(fsxSrc)).toBe(true)

			local function hasTest(dir: string): boolean
				for _, name in fs.readDir(dir) do
					if string.match(name, "_test%.go$") then
						return true
					end
				end
				return false
			end
			t.expect(hasTest(procSrc)).toBe(true)
			t.expect(hasTest(fsxSrc)).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0520-proc-fsx`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			-- 1. Own package unit tests
			for _, pkg in { "./internal/proc", "./internal/fsx" } do
				local own = runGoTest(godir, env, { "-v", "-count=1", pkg })
				if not own.ok then
					error(`{pkg} unit tests failed:\n{own.stdout}\n{own.stderr}`, 2)
				end
				t.expect(string.find(own.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)
			end

			-- 2. Sequestered black-box acceptance tests
			fs.writeFile(`{godir}/internal/proc/c0520_acceptance_test.go`, PROC_ACCEPTANCE_GO)
			fs.writeFile(`{godir}/internal/fsx/c0520_acceptance_test.go`, FSX_ACCEPTANCE_GO)

			local accProc =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0520", "./internal/proc" })
			if not accProc.ok then
				error(`proc acceptance failed:\n{accProc.stdout}\n{accProc.stderr}`, 2)
			end
			t.expect(string.find(accProc.stdout, "--- PASS: TestC0520ProcBoundedAndTiming ", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(accProc.stdout, "--- PASS: TestC0520ProcFlockContention ", 1, true) ~= nil)
				.toBe(true)

			local accFsx = runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0520", "./internal/fsx" })
			if not accFsx.ok then
				error(`fsx acceptance failed:\n{accFsx.stdout}\n{accFsx.stderr}`, 2)
			end
			t.expect(string.find(accFsx.stdout, "--- PASS: TestC0520FsxReplaceAndSHA256 ", 1, true) ~= nil)
				.toBe(true)
		end
	)
end)
