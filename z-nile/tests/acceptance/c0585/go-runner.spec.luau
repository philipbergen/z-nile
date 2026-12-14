--!strict
-- c0585 AC2: the Go runner (z-nile/go/internal/cmd/run and internal/proc) keeps parity with bounded.pl: `--time` up
-- to 129600 (MaxTime) and refused past it, `--cpu` capped at 3600 (MaxCPU), an omitted `--cpu` taking `--time` only
-- up to 3600, and proc.RunBounded accepting a 129600-second timeout. A test file is added to a copy of z-nile/go
-- under .cache/c0585-go-runner and run with `go test`; nothing waits for a limit.
-- Requires only @lune/* and @tests/lib/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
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

local RUN_GO = [==[
package run_test

import (
	"bytes"
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	cmdrun "znile/internal/cmd/run"
	"znile/internal/proc"
)

func TestC0585Limits(t *testing.T) {
	if cmdrun.MaxTime != 129600 || cmdrun.MaxCPU != 3600 {
		t.Fatalf("MaxTime=%d MaxCPU=%d, want 129600 and 3600", cmdrun.MaxTime, cmdrun.MaxCPU)
	}
	if proc.MaxTimeout != 129600*time.Second {
		t.Fatalf("proc.MaxTimeout=%v, want 36h", proc.MaxTimeout)
	}
	p, err := cmdrun.ParseArgs([]string{"--time", "129600", "--cpu", "3600", "--", "true"})
	if err != nil || p.TimeSec != 129600 || p.CPUSec != 3600 {
		t.Fatalf("max limits = %+v, err=%v", p, err)
	}
	for _, tc := range []struct{ time string; cpu int }{{"7200", 3600}, {"129600", 3600}, {"3600", 3600}, {"20", 20}} {
		q, err := cmdrun.ParseArgs([]string{"--time", tc.time, "--", "true"})
		if err != nil || strconv.Itoa(q.TimeSec) != tc.time || q.CPUSec != tc.cpu {
			t.Fatalf("--time %s without --cpu = %+v, err=%v (want cpu %d)", tc.time, q, err, tc.cpu)
		}
	}
	bad := []struct {
		args []string
		want string
	}{
		{[]string{"--time", "129601", "--", "true"}, "--time must be 1..129600 seconds (got 129601)"},
		{[]string{"--cpu", "3601", "--", "true"}, "--cpu must be 1..3600 seconds (got 3601)"},
		{[]string{"--time", "7200", "--cpu", "7200", "--", "true"}, "--cpu must be 1..3600 seconds (got 7200)"},
	}
	for _, tc := range bad {
		var errBuf bytes.Buffer
		code := cmdrun.Run(context.Background(), tc.args, cmdrun.Options{Stderr: &errBuf})
		if code != cmdrun.ExitUsage || !strings.Contains(errBuf.String(), tc.want) {
			t.Fatalf("args %v: exit %d stderr %q, want 2 and %q", tc.args, code, errBuf.String(), tc.want)
		}
		if !strings.Contains(errBuf.String(), "--time 1..129600, default 60") {
			t.Fatalf("args %v: usage %q does not name --time 1..129600", tc.args, errBuf.String())
		}
	}
}

func TestC0585LongRuns(t *testing.T) {
	if _, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "exit 0"}, proc.RunOptions{Timeout: 129600 * time.Second}); err != nil {
		t.Fatalf("RunBounded at 129600 s: %v", err)
	}
	if _, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "exit 0"}, proc.RunOptions{Timeout: 129601 * time.Second}); err == nil {
		t.Fatal("RunBounded at 129601 s succeeded")
	}
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	before := time.Now().Unix()
	code := cmdrun.Run(context.Background(), []string{"--time", "7200", "--", "sh", "-c", `printf %s "$ZN_BOUNDED_DEADLINE"`}, cmdrun.Options{
		Dir:    dir,
		Env:    []string{"PATH=" + os.Getenv("PATH"), "ZN_MEASURED=1"},
		Stdout: &out,
		Stderr: &errBuf,
		GitTop: func(string, []string) (string, string, string, bool) { return dir, "prep", "abc123", true },
	})
	if code != 0 {
		t.Fatalf("--time 7200: exit %d stderr %q", code, errBuf.String())
	}
	dl, err := strconv.ParseInt(out.String(), 10, 64)
	if err != nil || dl < before+7200 || dl > time.Now().Unix()+7201 {
		t.Fatalf("--time 7200 deadline %q, want about now+7200", out.String())
	}
}
]==]

return t.spec("c0585 AC2 the Go runner's 36-hour wall-clock limit", function(it)
	it("internal/cmd/run and internal/proc take --time up to 129600 and keep --cpu at 3600", function()
		local top = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
		local home = fixture.physical(".") :: string
		local base = `{home}/.cache/c0585-go-runner`
		if fs.isDir(base) then
			fs.removeDir(base)
		end
		fs.writeDir(base)
		local godir = `{base}/go`
		local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
		t.expect(cp.ok).toBe(true)
		local env = goEnv(base)

		local own = runGoTest(godir, env, { "-count=1", "./internal/cmd/run", "./internal/proc" })
		if not own.ok then
			error(`internal/cmd/run or internal/proc unit tests failed:\n{own.stdout}\n{own.stderr}`, 2)
		end

		fs.writeFile(`{godir}/internal/cmd/run/c0585_acceptance_test.go`, RUN_GO)
		local acc = runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0585", "./internal/cmd/run" })
		if not acc.ok then
			error(`c0585 Go acceptance failed:\n{acc.stdout}\n{acc.stderr}`, 2)
		end
		t.expect(string.find(acc.stdout, "--- PASS: TestC0585Limits ", 1, true) ~= nil).toBe(true)
		t.expect(string.find(acc.stdout, "--- PASS: TestC0585LongRuns ", 1, true) ~= nil).toBe(true)
	end)
end)
