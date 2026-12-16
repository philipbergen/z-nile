--!strict
-- d0634 AC1: in-process Go tests refuse os.Executable() live-daemon autostart in stateutil
-- whenever testing.Testing() is true or the executable basename ends with .test, returning
-- LiveUnavailable (3), and refuse .test ZN_LIVE_BIN while still running explicit non-.test ZN_LIVE_BIN.
-- Uses a zero-recursion $HOME sentinel so unfixed main fails safely without fork-bombing.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0634-stateutil-autostart.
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

local STATEUTIL_TEST_GO = [==[
package stateutil_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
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

func TestD0634StateutilRefusesGoTestAutostartAndDotTestBin(t *testing.T) {
	home := os.Getenv("HOME")
	if err := os.WriteFile(d0634ActiveFlag, []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(d0634ActiveFlag); _ = os.Remove(d0634SpawnedFlag) })

	short := t.TempDir()
	liveDir := filepath.Join(short, "live")
	env := guardutil.Env{
		RepoRoot: short,
		Environ: []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + home,
			"ZN_LIVE_DIR=" + liveDir,
			"ZN_LIVE_SOCKDIR=" + short,
			"ZN_LIVE_CALL_BUDGET=0.3",
		},
	}

	// 1. Without ZN_LIVE_BIN, in-process Emit must refuse autostart and return LiveUnavailable without spawning *.test.
	code := stateutil.NewEmitter().Emit(context.Background(), env, "landed", map[string]any{"raft": "R0001"})
	if code != stateutil.LiveUnavailable {
		t.Fatalf("Emit without ZN_LIVE_BIN: exit %d, want %d (LiveUnavailable)", code, stateutil.LiveUnavailable)
	}
	if raw, err := os.ReadFile(d0634SpawnedFlag); err == nil {
		t.Fatalf("autostartLiveDaemon recursively spawned *.test binary (pid %s)", strings.TrimSpace(string(raw)))
	}
	if _, err := os.Stat(filepath.Join(liveDir, "daemon.log")); err == nil {
		t.Fatalf("autostartLiveDaemon opened daemon.log even though test autostart must be refused before spawn")
	}

	// 2. ZN_LIVE_BIN pointing to a *.test binary (or a symlink to one) must also be refused and never executed.
	dotTestMarker := filepath.Join(short, "dottest-ran")
	dotTestBin := filepath.Join(short, "fake.test")
	if err := os.WriteFile(dotTestBin, []byte("#!/bin/sh\necho ran > '"+dotTestMarker+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dotTestLink := filepath.Join(short, "alias-live")
	if err := os.Symlink(dotTestBin, dotTestLink); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{dotTestBin, dotTestLink} {
		badEnv := guardutil.Env{
			RepoRoot: short,
			Environ: []string{
				"PATH=" + os.Getenv("PATH"),
				"HOME=" + home,
				"ZN_LIVE_BIN=" + bad,
				"ZN_LIVE_CALL_BUDGET=2",
			},
		}
		if c := stateutil.NewEmitter().Emit(context.Background(), badEnv, "landed", map[string]any{"raft": "R0001"}); c != stateutil.LiveUnavailable {
			t.Fatalf("Emit with ZN_LIVE_BIN=%s: exit %d, want %d", bad, c, stateutil.LiveUnavailable)
		}
		if _, err := os.Stat(dotTestMarker); err == nil {
			t.Fatalf("ZN_LIVE_BIN=%s executed a .test binary", bad)
		}
	}

	// 3. Explicit non-.test ZN_LIVE_BIN is still invoked normally.
	okMarker := filepath.Join(short, "ok-ran")
	okBin := filepath.Join(short, "fake-znlive")
	if err := os.WriteFile(okBin, []byte("#!/bin/sh\necho \"$*\" > '"+okMarker+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	okEnv := guardutil.Env{
		RepoRoot: short,
		Environ: []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + home,
			"ZN_LIVE_BIN=" + okBin,
			"ZN_LIVE_CALL_BUDGET=5",
		},
	}
	if c := stateutil.NewEmitter().Emit(context.Background(), okEnv, "landed", map[string]any{"raft": "R0001"}); c != 0 {
		t.Fatalf("Emit with explicit non-.test ZN_LIVE_BIN: exit %d, want 0", c)
	}
	if raw, err := os.ReadFile(okMarker); err != nil || !strings.Contains(string(raw), "emit landed") {
		t.Fatalf("explicit non-.test ZN_LIVE_BIN did not run as expected: %v %q", err, string(raw))
	}
}
]==]

return t.spec("d0634 AC1: stateutil refuses go test live-daemon autostart", function(it)
	it(
		"AC1: stateutil refuses os.Executable() autostart in go test and rejects .test ZN_LIVE_BIN while allowing non-.test ZN_LIVE_BIN",
		function()
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0634-stateutil-autostart`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local testSrc = string.gsub(STATEUTIL_TEST_GO, "__ACTIVE_FLAG__", `{base}/active.flag`)
			testSrc = string.gsub(testSrc, "__SPAWNED_FLAG__", `{base}/spawned.flag`)
			fs.writeFile(`{godir}/internal/cmd/stateutil/d0634_acceptance_test.go`, testSrc)
			local res = runGoTest(
				godir,
				goEnv(base),
				{ "-v", "-count=1", "-run", "^TestD0634", "./internal/cmd/stateutil" }
			)
			if not res.ok then
				error(`stateutil autostart guard acceptance failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(
				string.find(
					res.stdout,
					"--- PASS: TestD0634StateutilRefusesGoTestAutostartAndDotTestBin ",
					1,
					true
				) ~= nil
			).toBe(true)
		end
	)
end)
