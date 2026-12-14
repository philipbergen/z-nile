--!strict
-- c0521 AC2: z-nile/go/internal/cmd/gatequeue implements the full gatequeue.pl and `./zn gate-queue` surface
-- on c0520's proc.AcquireLock with output and exit-code parity to gatequeue.pl.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0521-gatequeue-cmd.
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

local GATEQUEUE_ACCEPTANCE_GO = [==[
package gatequeue_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/cmd/gatequeue"
)

func TestC0521GateQueueParseAndPrintDir(t *testing.T) {
	// Bare args default to --list
	bare, err := gatequeue.ParseArgs(nil)
	if err != nil || !bare.List {
		t.Fatalf("ParseArgs(nil) = %+v, err=%v", bare, err)
	}
	// Full wrapper flags
	w, err := gatequeue.ParseArgs([]string{"--dir", "/tmp/q", "--mode", "full", "--checkout", "/repo", "--", "echo", "ok"})
	if err != nil || w.Dir != "/tmp/q" || w.Mode != "full" || w.Checkout != "/repo" || strings.Join(w.Command, " ") != "echo ok" {
		t.Fatalf("ParseArgs wrapper = %+v, err=%v", w, err)
	}
	// Bad args exit 2
	for _, bad := range [][]string{
		{"--unknown"},
		{"--dir"},
		{"--mode"},
		{"--checkout"},
		{"--mode", "full"},
	} {
		var errBuf bytes.Buffer
		if code := gatequeue.Run(context.Background(), bad, gatequeue.Options{Stderr: &errBuf}); code != gatequeue.ExitUsage {
			t.Fatalf("bad args %v: exit %d, want 2 (stderr=%q)", bad, code, errBuf.String())
		}
	}

	// DefaultDir & --print-dir
	if got := gatequeue.DefaultDir("darwin", 501); got != "/private/tmp/pickman-gate-queue-501" {
		t.Fatalf("DefaultDir darwin = %q", got)
	}
	if got := gatequeue.DefaultDir("linux", 1000); got != "/tmp/pickman-gate-queue-1000" {
		t.Fatalf("DefaultDir linux = %q", got)
	}
	var out bytes.Buffer
	code := gatequeue.Run(context.Background(), []string{"--print-dir"}, gatequeue.Options{
		Stdout: &out,
		Env:    []string{"ZN_GATE_QUEUE_DIR=/custom/dir"},
	})
	if code != 0 || out.String() != "/custom/dir\n" {
		t.Fatalf("--print-dir = %d %q", code, out.String())
	}

	// DescribeLine rejects dead PIDs and formats live PIDs
	loc := time.UTC
	dead := gatequeue.DescribeLine("pid=999\tcheckout=/x\tmode=full\tsince=1700000000\n", func(int) bool { return false }, loc)
	if dead.Valid {
		t.Fatalf("dead pid accepted: %+v", dead)
	}
	live := gatequeue.DescribeLine("pid=42\tcheckout=/x\tmode=full\tsince=1700000000\n", func(pid int) bool { return pid == 42 }, loc)
	if !live.Valid || live.PID != 42 || !strings.Contains(live.Text, "pid 42, checkout /x, mode full, since 2023-11-14") {
		t.Fatalf("live describe = %+v", live)
	}
	// Missing checkout/mode default to "?" (F4)
	partial := gatequeue.DescribeLine("pid=42\n", func(pid int) bool { return pid == 42 }, loc)
	if !partial.Valid || !strings.Contains(partial.Text, "checkout ?, mode ?, since ") {
		t.Fatalf("partial describe = %+v", partial)
	}
}

func TestC0521GateQueueContentionGuardsAndPassthrough(t *testing.T) {
	base := t.TempDir()
	qdir := filepath.Join(base, "q")

	// Empty queue lists "no gate is running\n" (bare default and --list)
	var out0 bytes.Buffer
	if code := gatequeue.Run(context.Background(), nil, gatequeue.Options{
		Env:    []string{"ZN_GATE_QUEUE_DIR=" + qdir},
		Stdout: &out0,
	}); code != 0 || out0.String() != "no gate is running\n" {
		t.Fatalf("empty bare list = %d %q", code, out0.String())
	}

	// Symlink queue dir refused with exit 1
	symDir := filepath.Join(base, "sym")
	if err := os.Symlink(qdir, symDir); err != nil {
		t.Fatal(err)
	}
	var symErr bytes.Buffer
	if code := gatequeue.Run(context.Background(), []string{"--dir", symDir, "--list"}, gatequeue.Options{Stderr: &symErr}); code != 1 || !strings.Contains(symErr.String(), "not a plain folder") {
		t.Fatalf("symlink dir = %d %q", code, symErr.String())
	}

	// Exit code & signal passthrough (3 -> 3, SIGKILL -> 137)
	c3 := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/f", "--", "sh", "-c", "exit 3"}, gatequeue.Options{
		Env: []string{"PATH=" + os.Getenv("PATH")},
	})
	if c3 != 3 {
		t.Fatalf("exit 3 -> %d", c3)
	}
	c9 := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/f", "--", "sh", "-c", "kill -9 $$"}, gatequeue.Options{
		Env: []string{"PATH=" + os.Getenv("PATH")},
	})
	if c9 != 137 {
		t.Fatalf("kill -9 -> %d, want 137", c9)
	}

	// Hold lock in background goroutine and test --list, ZN_GATE_WAIT=0 (75), ancestor deadlock (1), starter gone (123), and wait-then-proceed
	upFile := filepath.Join(base, "a.up")
	relFile := filepath.Join(base, "a.rel")
	holderDone := make(chan int, 1)
	go func() {
		holderDone <- gatequeue.Run(context.Background(), []string{
			"--dir", qdir, "--mode", "affected", "--checkout", "/fixture/a", "--",
			"sh", "-c", `echo up > "$1"; i=0; while [ ! -e "$2" ] && [ $i -lt 400 ]; do sleep 0.05; i=$((i+1)); done`,
			"sh", upFile, relFile,
		}, gatequeue.Options{
			Env: []string{"PATH=" + os.Getenv("PATH")},
		})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(upFile); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if _, err := os.Stat(upFile); err != nil {
		t.Fatal("holder did not start")
	}

	// --list shows running holder
	var listOut bytes.Buffer
	if code := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--list"}, gatequeue.Options{Stdout: &listOut}); code != 0 || !strings.Contains(listOut.String(), "running: pid ") || !strings.Contains(listOut.String(), "checkout /fixture/a") {
		t.Fatalf("held --list = %d %q", code, listOut.String())
	}

	// ZN_GATE_WAIT=0 -> exit 75 naming holder
	var w0Err bytes.Buffer
	c75 := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/fixture/b", "--", "true"}, gatequeue.Options{
		Env:    []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_WAIT=0"},
		Stderr: &w0Err,
	})
	if c75 != gatequeue.ExitNotStarted || !strings.Contains(w0Err.String(), "another gate holds this machine") || !strings.Contains(w0Err.String(), "checkout /fixture/a") {
		t.Fatalf("ZN_GATE_WAIT=0 = %d %q", c75, w0Err.String())
	}

	// Ancestor deadlock -> exit 1
	var ancErr bytes.Buffer
	cAnc := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/fixture/b", "--", "true"}, gatequeue.Options{
		Env:        []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_WAIT=5"},
		Stderr:     &ancErr,
		IsAncestor: func(int) bool { return true },
	})
	if cAnc != 1 || !strings.Contains(ancErr.String(), "is an ancestor of this one") {
		t.Fatalf("ancestor deadlock = %d %q", cAnc, ancErr.String())
	}

	// Starter gone while waiting -> exit 123
	var gone atomic.Bool
	go func() {
		time.Sleep(150 * time.Millisecond)
		gone.Store(true)
	}()
	var sgErr bytes.Buffer
	c123 := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/fixture/b", "--", "true"}, gatequeue.Options{
		Env:          []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_WAIT=10"},
		Stderr:       &sgErr,
		StarterGone:  gone.Load,
		PollInterval: 30 * time.Millisecond,
	})
	if c123 != gatequeue.ExitStarterGone || !strings.Contains(sgErr.String(), "process that started it is gone") {
		t.Fatalf("starter gone = %d %q", c123, sgErr.String())
	}

	// Seed stale unlocked waiter file, start contended waiter, verify --list shows both running + waiting and prunes stale file (F4)
	staleWaiter := filepath.Join(qdir, "waiting", "999999")
	if err := os.WriteFile(staleWaiter, []byte("pid=999999\tcheckout=/stale\tmode=full\tsince=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waiterDone := make(chan int, 1)
	var waiterErr bytes.Buffer
	go func() {
		waiterDone <- gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/fixture/c", "--", "true"}, gatequeue.Options{
			Env:          []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_WAIT=10"},
			Stderr:       &waiterErr,
			PollInterval: 30 * time.Millisecond,
		})
	}()
	// Wait for the live waiter file (other than 999999) to appear under waiting/
	waitFileSeen := false
	waitDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(waitDeadline) {
		entries, _ := os.ReadDir(filepath.Join(qdir, "waiting"))
		for _, ent := range entries {
			if ent.Name() != "999999" {
				waitFileSeen = true
				break
			}
		}
		if waitFileSeen {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !waitFileSeen {
		t.Fatal("contended waiter did not create its waiting/<pid> file")
	}
	var bothList bytes.Buffer
	if code := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--list"}, gatequeue.Options{Stdout: &bothList}); code != 0 {
		t.Fatalf("--list while contended exited %d", code)
	}
	if !strings.Contains(bothList.String(), "running: pid ") || !strings.Contains(bothList.String(), "checkout /fixture/a") ||
		!strings.Contains(bothList.String(), "waiting: pid ") || !strings.Contains(bothList.String(), "checkout /fixture/c") {
		t.Fatalf("--list while contended = %q, want both running /fixture/a and waiting /fixture/c", bothList.String())
	}
	if _, statErr := os.Stat(staleWaiter); !os.IsNotExist(statErr) {
		t.Fatalf("stale unlocked waiter 999999 was not pruned by --list (err=%v)", statErr)
	}
	_ = os.WriteFile(relFile, nil, 0o644)
	if hc := <-holderDone; hc != 0 {
		t.Fatalf("holder exit = %d", hc)
	}
	if wc := <-waiterDone; wc != 0 || !strings.Contains(waiterErr.String(), "gate: proceeding after waiting") {
		t.Fatalf("waiter = %d %q", wc, waiterErr.String())
	}
}

func TestC0521GateQueueParityWithPerl(t *testing.T) {
	plPath := os.Getenv("C0521_GATEQUEUE_PL")
	if plPath == "" {
		t.Fatal("missing C0521_GATEQUEUE_PL")
	}
	if _, err := os.Stat(plPath); err != nil {
		t.Skip("gatequeue.pl absent (post-cutover)")
	}
	qdir := filepath.Join(t.TempDir(), "q")

	// --print-dir parity (with ZN_GATE_QUEUE_DIR unset)
	plCmd := exec.Command("perl", plPath, "--print-dir")
	plCmd.Env = []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_QUEUE_DIR="}
	plOut, err := plCmd.Output()
	if err != nil {
		t.Fatalf("perl --print-dir: %v", err)
	}
	var goOut bytes.Buffer
	code := gatequeue.Run(context.Background(), []string{"--print-dir"}, gatequeue.Options{
		GOOS:   runtime.GOOS,
		UID:    os.Getuid(),
		Stdout: &goOut,
	})
	if code != 0 || goOut.String() != string(plOut) {
		t.Fatalf("--print-dir mismatch: go=(%d, %q) perl=%q", code, goOut.String(), string(plOut))
	}

	// --list parity on empty queue
	plList := exec.Command("perl", plPath, "--dir", qdir, "--list")
	plListOut, err := plList.Output()
	if err != nil {
		t.Fatalf("perl --list: %v", err)
	}
	var goList bytes.Buffer
	cList := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--list"}, gatequeue.Options{Stdout: &goList})
	if cList != 0 || goList.String() != string(plListOut) {
		t.Fatalf("--list mismatch: go=(%d, %q) perl=%q", cList, goList.String(), string(plListOut))
	}
}
]==]

return t.spec("c0521 AC2 Go internal/cmd/gatequeue", function(it)
	it(
		"z-nile/go/internal/cmd/gatequeue passes unit tests and black-box list, print-dir, lock contention, starter-exit, guard, and gatequeue.pl parity checks",
		function()
			local top = checkout()
			local pkgDir = `{top}/z-nile/go/internal/cmd/gatequeue`
			t.expect(fs.isDir(pkgDir)).toBe(true)

			local hasTest = false
			for _, name in fs.readDir(pkgDir) do
				if string.match(name, "_test%.go$") then
					hasTest = true
					break
				end
			end
			t.expect(hasTest).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0521-gatequeue-cmd`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			local own = runGoTest(godir, env, { "-v", "-count=1", "./internal/cmd/gatequeue" })
			if not own.ok then
				error(`internal/cmd/gatequeue unit tests failed:\n{own.stdout}\n{own.stderr}`, 2)
			end
			t.expect(string.find(own.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			fs.writeFile(`{godir}/internal/cmd/gatequeue/c0521_acceptance_test.go`, GATEQUEUE_ACCEPTANCE_GO)
			env.C0521_GATEQUEUE_PL = `{top}/z-nile/lib/gatequeue.pl`
			local acc =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0521", "./internal/cmd/gatequeue" })
			if not acc.ok then
				error(`internal/cmd/gatequeue acceptance failed:\n{acc.stdout}\n{acc.stderr}`, 2)
			end
			t.expect(string.find(acc.stdout, "--- PASS: TestC0521GateQueueParseAndPrintDir ", 1, true) ~= nil)
				.toBe(true)
			t.expect(
				string.find(
					acc.stdout,
					"--- PASS: TestC0521GateQueueContentionGuardsAndPassthrough ",
					1,
					true
				) ~= nil
			).toBe(true)
			t.expect(string.find(acc.stdout, "--- PASS: TestC0521GateQueueParityWithPerl ", 1, true) ~= nil)
				.toBe(true)
		end
	)
end)
