--!strict
-- d0634 AC2: in-process Go tests refuse os.Executable() live-daemon autostart in livecmd.autostart
-- whenever testing.Testing() is true or the executable basename ends with .test, returning
-- ExitUnavailable (3), unless ZN_LIVE_BIN names an explicit non-.test daemon binary, while
-- production znlive autostart stays unchanged.
-- Uses an init() recursion sentinel so unfixed main fails safely without fork-bombing, keeps
-- sockets inside the runner's short jailed TMPDIR, avoids setuid /bin/ps, and waits for every
-- Setsid: true daemon to exit before cleaning up its state directory.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0634-livecmd-autostart.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		-- Keep TMPDIR on the runner's short jailed runTemp so Unix socket paths stay <= 100 bytes
		-- and never trigger where.SocketPathIn's /tmp fallback (which the macOS jail denies).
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

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local GETSID_BSD_GO = [==[
//go:build darwin || freebsd || netbsd || openbsd

package livecmd_test

import "syscall"

func d0634Getsid(pid int) (int, error) { return syscall.Getsid(pid) }
]==]

local GETSID_LINUX_GO = [==[
//go:build linux

package livecmd_test

import "syscall"

func d0634Getsid(pid int) (int, error) {
	sid, _, e := syscall.RawSyscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	if e != 0 {
		return 0, e
	}
	return int(sid), nil
}
]==]

local LIVECMD_TEST_GO = [==[
package livecmd_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/livecmd"
	"znile/internal/proc"
)

const (
	d0634ActiveFlag  = "__ACTIVE_FLAG__"
	d0634SpawnedFlag = "__SPAWNED_FLAG__"
)

func init() {
	if _, err := os.Stat(d0634ActiveFlag); err == nil {
		_ = os.WriteFile(d0634SpawnedFlag, []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o600)
		os.Exit(0)
	}
}

func stopDaemon(t *testing.T, znliveBin, stateDir string, env []string) {
	t.Helper()
	sockRaw, _ := os.ReadFile(filepath.Join(stateDir, "socket"))
	sockPath := strings.TrimSpace(string(sockRaw))
	cmd := exec.Command(znliveBin, "status", "--dir", stateDir)
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		if sockPath != "" {
			_ = os.Remove(sockPath)
		}
		return
	}
	var parsed map[string]any
	if json.Unmarshal(out, &parsed) != nil {
		if sockPath != "" {
			_ = os.Remove(sockPath)
		}
		return
	}
	pf, _ := parsed["pid"].(float64)
	pid := int(pf)
	shut := exec.Command(znliveBin, "shutdown", "--dir", stateDir)
	shut.Env = env
	_ = shut.Run()
	if pid > 1 {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) && proc.ProbePID(pid) == nil {
			time.Sleep(15 * time.Millisecond)
		}
		if proc.ProbePID(pid) == nil {
			_ = proc.SignalPID(pid, syscall.SIGKILL)
			killDeadline := time.Now().Add(time.Second)
			for time.Now().Before(killDeadline) && proc.ProbePID(pid) == nil {
				time.Sleep(15 * time.Millisecond)
			}
		}
	}
	if sockPath != "" {
		_ = os.Remove(sockPath)
	}
}

func TestD0634LivecmdRefusesGoTestAutostartAndHonorsExplicitLiveBin(t *testing.T) {
	home := os.Getenv("HOME")
	if err := os.WriteFile(d0634ActiveFlag, []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(d0634ActiveFlag); _ = os.Remove(d0634SpawnedFlag) })

	short, err := os.MkdirTemp("", "d0634lc")
	if err != nil {
		t.Fatal(err)
	}
	// Registered first so LIFO t.Cleanup removes short only after every stopDaemon has finished.
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	// Keep sockDir short enough (<= 70 bytes on macOS under runTemp via /var -> /private/var) so
	// where.SocketPathIn never hits its 100-byte sun_path limit and falls back to unwritable /tmp.
	sockDir := strings.TrimRight(os.TempDir(), "/")
	if strings.HasPrefix(sockDir, "/private/var/") {
		sockDir = strings.TrimPrefix(sockDir, "/private")
	}
	stateDir := filepath.Join(short, "live")
	t.Setenv("ZN_LIVE_SOCKDIR", sockDir)
	t.Setenv("ZN_LIVE_CALL_BUDGET", "5")
	t.Setenv("ZN_LIVE_NO_START", "")
	t.Setenv("ZN_LIVE_BIN", "")

	// 1. Without ZN_LIVE_BIN, livecmd.RunLive write op must refuse os.Executable() autostart and return ExitUnavailable (3).
	var outBuf, errBuf bytes.Buffer
	code := livecmd.RunLive([]string{"emit", "landed", "--dir", stateDir}, livecmd.Options{
		ServePrefix: []string{"live"},
		Stdout:      &outBuf,
		Stderr:      &errBuf,
		Env:         []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != livecmd.ExitUnavailable {
		t.Fatalf("livecmd.RunLive without ZN_LIVE_BIN: exit %d, want %d (stderr=%q)", code, livecmd.ExitUnavailable, errBuf.String())
	}
	if raw, err := os.ReadFile(d0634SpawnedFlag); err == nil {
		t.Fatalf("livecmd.autostart recursively spawned *.test binary (pid %s)", strings.TrimSpace(string(raw)))
	}
	if _, err := os.Stat(filepath.Join(stateDir, "daemon.log")); err == nil {
		t.Fatalf("livecmd.autostart opened daemon.log even though test autostart must be refused before spawn")
	}

	// 2. ZN_LIVE_BIN pointing to a *.test binary (or a symlink to one) must also be refused.
	dotTestMarker := filepath.Join(short, "lc-dottest-ran")
	dotTestBin := filepath.Join(short, "runner.test")
	if err := os.WriteFile(dotTestBin, []byte("#!/bin/sh\necho ran > '"+dotTestMarker+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dotTestLink := filepath.Join(short, "lc-alias")
	if err := os.Symlink(dotTestBin, dotTestLink); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{dotTestBin, dotTestLink} {
		errBuf.Reset()
		code = livecmd.RunLive([]string{"emit", "landed", "--dir", stateDir}, livecmd.Options{
			ServePrefix: []string{"live"},
			Stdout:      &outBuf,
			Stderr:      &errBuf,
			Env:         []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "ZN_LIVE_SOCKDIR=" + sockDir, "ZN_LIVE_BIN=" + bad},
		})
		if code != livecmd.ExitUnavailable {
			t.Fatalf("livecmd.RunLive with .test ZN_LIVE_BIN=%s: exit %d, want %d", bad, code, livecmd.ExitUnavailable)
		}
		if _, err := os.Stat(dotTestMarker); err == nil {
			t.Fatalf("livecmd.autostart executed .test ZN_LIVE_BIN=%s", bad)
		}
	}

	// 3. Explicit non-.test ZN_LIVE_BIN (a real built znlive binary) is allowed to autostart and answer.
	znliveBin := filepath.Join(short, "znlive")
	build := exec.Command("go", "build", "-o", znliveBin, "../../cmd/znlive")
	if out, berr := build.CombinedOutput(); berr != nil {
		t.Fatalf("go build znlive: %v\n%s", berr, out)
	}
	daemonCleanEnv := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"TMPDIR=" + sockDir,
		"ZN_LIVE_SOCKDIR=" + sockDir,
		"ZN_LIVE_CALL_BUDGET=5",
	}
	liveState := filepath.Join(short, "live-real")
	t.Cleanup(func() { stopDaemon(t, znliveBin, liveState, daemonCleanEnv) })
	errBuf.Reset()
	outBuf.Reset()
	code = livecmd.RunLive([]string{"emit", "landed", "--dir", liveState, "--idle-exit", "15s"}, livecmd.Options{
		ServePrefix: []string{"live"},
		Stdout:      &outBuf,
		Stderr:      &errBuf,
		Env:         append(append([]string{}, daemonCleanEnv...), "ZN_LIVE_BIN="+znliveBin),
	})
	if code != livecmd.ExitOK {
		t.Fatalf("livecmd.RunLive with explicit non-.test ZN_LIVE_BIN: exit %d, want 0 (stderr=%q)", code, errBuf.String())
	}
	if sockRaw, err := os.ReadFile(filepath.Join(liveState, "socket")); err != nil || !strings.HasPrefix(strings.TrimSpace(string(sockRaw)), sockDir+"/") {
		t.Fatalf("liveState socket = (%q, %v), want prefix %q (no /tmp fallback)", strings.TrimSpace(string(sockRaw)), err, sockDir+"/")
	}

	// 4. Non-goal 1: production znlive binary (with ZN_LIVE_BIN unset) keeps read-no-start and detached write autostart unchanged.
	prodState := filepath.Join(short, "live-prod")
	t.Cleanup(func() { stopDaemon(t, znliveBin, prodState, daemonCleanEnv) })
	readCmd := exec.Command(znliveBin, "status", "--dir", prodState)
	readCmd.Env = daemonCleanEnv
	readErr := readCmd.Run()
	var exitErr *exec.ExitError
	if !errors.As(readErr, &exitErr) || exitErr.ExitCode() != livecmd.ExitUnavailable {
		t.Fatalf("production znlive status with no daemon: err=%v, want exit %d", readErr, livecmd.ExitUnavailable)
	}
	if _, err := os.Stat(filepath.Join(prodState, "socket")); err == nil {
		t.Fatal("production znlive read op started a daemon")
	}
	writeCmd := exec.Command(znliveBin, "emit", "landed", "--dir", prodState, "--idle-exit", "15s")
	writeCmd.Env = daemonCleanEnv
	if out, err := writeCmd.CombinedOutput(); err != nil {
		t.Fatalf("production znlive emit autostart failed: %v\n%s", err, string(out))
	}
	if sockRaw, err := os.ReadFile(filepath.Join(prodState, "socket")); err != nil || !strings.HasPrefix(strings.TrimSpace(string(sockRaw)), sockDir+"/") {
		t.Fatalf("prodState socket = (%q, %v), want prefix %q (no /tmp fallback)", strings.TrimSpace(string(sockRaw)), err, sockDir+"/")
	}
	statCmd := exec.Command(znliveBin, "status", "--dir", prodState)
	statCmd.Env = daemonCleanEnv
	statOut, err := statCmd.Output()
	if err != nil {
		t.Fatalf("production znlive status after autostart failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(statOut, &parsed); err != nil {
		t.Fatalf("parse production znlive status: %v (%q)", err, string(statOut))
	}
	pid := int(parsed["pid"].(float64))
	if sid, serr := d0634Getsid(pid); serr != nil || sid != pid {
		t.Fatalf("production daemon session id = (%d, %v), want its own pid %d", sid, serr, pid)
	}
	if logRaw, err := os.ReadFile(filepath.Join(prodState, "daemon.log")); err != nil || !strings.Contains(string(logRaw), "serving") {
		t.Fatalf("production daemon.log: err=%v body=%q", err, string(logRaw))
	}
}
]==]

return t.spec(
	"d0634 AC2: livecmd.autostart refuses go test autostart and preserves production autostart",
	function(it)
		it(
			"AC2: livecmd.autostart refuses os.Executable() in go test, rejects .test ZN_LIVE_BIN, honors non-.test ZN_LIVE_BIN, and preserves production znlive autostart",
			function()
				local home = fixture.physical(".") :: string
				local base = `{home}/.cache/d0634-livecmd-autostart`
				if fs.isDir(base) then
					fs.removeDir(base)
				end
				fs.writeDir(base)
				local godir = `{base}/go`
				local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
				t.expect(cp.ok).toBe(true)

				local env = goEnv(base)
				local testSrc = string.gsub(LIVECMD_TEST_GO, "__ACTIVE_FLAG__", `{base}/active.flag`)
				testSrc = string.gsub(testSrc, "__SPAWNED_FLAG__", `{base}/spawned.flag`)
				fs.writeFile(`{godir}/internal/livecmd/d0634_getsid_bsd_test.go`, GETSID_BSD_GO)
				fs.writeFile(`{godir}/internal/livecmd/d0634_getsid_linux_test.go`, GETSID_LINUX_GO)
				fs.writeFile(`{godir}/internal/livecmd/d0634_acceptance_test.go`, testSrc)
				local res =
					runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestD0634", "./internal/livecmd" })
				if not res.ok then
					error(`livecmd autostart guard acceptance failed:\n{res.stdout}\n{res.stderr}`, 2)
				end
				t.expect(
					string.find(
						res.stdout,
						"--- PASS: TestD0634LivecmdRefusesGoTestAutostartAndHonorsExplicitLiveBin ",
						1,
						true
					) ~= nil
				).toBe(true)
			end
		)
	end
)
