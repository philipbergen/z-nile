--!strict
-- f0483 AC1: interactive `zn init` in a terminal offers in-repo (default when owning origin), separate repo,
-- and local-only modes while non-interactive forms behave unchanged.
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

local function homeDir(): string
	return fixture.physical(".") :: string
end

local function fresh(base: string): string
	if fs.isDir(base) then
		fs.removeDir(base)
	end
	fs.writeDir(base)
	return base
end

local function goEnv(base: string): { [string]: string }
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	local fhome = `{base}/home`
	fs.writeDir(fhome)
	fs.writeFile(`{fhome}/.gitconfig`, "[user]\n\tname = f0483\n\temail = f0483@example.invalid\n")
	local cache = `{base}/go-cache`
	fs.writeDir(cache)
	env.HOME = fhome
	env.XDG_DATA_HOME = `{base}/xdg-data`
	env.GOCACHE = `{cache}/go-build`
	env.GOPATH = `{cache}/gopath`
	env.GOFLAGS = "-modcacherw"
	env.GOTOOLCHAIN = "local"
	env.GOTELEMETRY = "off"
	env.GIT_OPTIONAL_LOCKS = "0"
	env.XDG_CACHE_HOME = ""
	env.ZN_CACHE = ""
	env.ZN_TOP = ""
	env.ZN_CWD = ""
	env.ZN_LIVE = ""
	env.ZN_LIVE_BIN = ""
	env.ZN_LIVE_DIR = `{base}/live-state`
	env.ZN_LIVE_ROOT = ""
	env.ZN_LIVE_SOCKDIR = ""
	local envAny = env :: any
	envAny.ZN_DISPATCH = nil
	envAny.CLAUDECODE = nil
	envAny.AI_AGENT = nil
	return env
end

local function assertGoTestPassed(res: process.ExecResult, label: string)
	if not res.ok then
		error(`{label} failed ({res.code}):\n{res.stdout}\n{res.stderr}`, 0)
	end
	if string.find(res.stdout, "no tests to run", 1, true) ~= nil then
		error(`{label} matched no tests:\n{res.stdout}`, 0)
	end
	if string.find(res.stdout, "--- PASS:", 1, true) == nil then
		error(`{label} reported no passing tests:\n{res.stdout}`, 0)
	end
end

local PTY_DRIVER = [[
import fcntl, os, pty, select, subprocess, sys, termios, time
cmd = sys.argv[1:]
m, s = pty.openpty()
def setup():
    os.setsid()
    fcntl.ioctl(s, termios.TIOCSCTTY, 0)
p = subprocess.Popen(cmd, stdin=s, stdout=s, stderr=s, preexec_fn=setup, close_fds=True)
os.close(s)
out = bytearray()
deadline = time.monotonic() + 15.0
sent = 0
last_read = time.monotonic()
while time.monotonic() < deadline:
    r, _, _ = select.select([m], [], [], 0.08)
    if r:
        try:
            d = os.read(m, 4096)
            if not d:
                break
            out.extend(d)
            last_read = time.monotonic()
        except OSError:
            break
    else:
        if p.poll() is not None:
            break
        if len(out) > 0 and time.monotonic() - last_read >= 0.08 and sent < 20:
            try:
                os.write(m, b"\n")
                sent += 1
                last_read = time.monotonic()
            except OSError:
                break
try:
    p.wait(timeout=3)
except subprocess.TimeoutExpired:
    p.kill()
    p.wait()
os.close(m)
sys.stdout.buffer.write(bytes(out))
sys.exit(p.returncode if p.returncode is not None else 1)
]]

return t.spec("f0483 AC1 interactive zn init tracker modes and non-interactive preservation", function(it)
	it(
		"runs non-vacuous Go tests for wizard modes, origin-owner defaults, local init, and in-repo locate",
		function()
			local here = checkout()
			if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
				error("missing z-nile/go/internal/setup package", 0)
			end
			local base = fresh(`{homeDir()}/.cache/f0483-init-modes`)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			if not cp.ok then
				error(`cp z-nile/go failed: {cp.stderr}`, 0)
			end
			local env = goEnv(base)
			local r1 = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"TestWizardModes|TestRecommendedMode",
				"./internal/setup",
			}, { cwd = godir, env = env })
			assertGoTestPassed(r1, "go test ./internal/setup")

			local r2 = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"TestInit",
				"./cmd/zn",
			}, { cwd = godir, env = env })
			assertGoTestPassed(r2, "go test ./cmd/zn")
		end
	)

	it(
		"preserves non-interactive walkthrough without TTY and defaults to in-repo when owning origin or local with no remotes",
		function()
			local here = checkout()
			local base = fresh(`{homeDir()}/.cache/f0483-init-modes-e2e`)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			if not cp.ok then
				error(`cp z-nile/go failed: {cp.stderr}`, 0)
			end
			local env = goEnv(base)
			local bin = `{base}/zn-bin`
			local build = process.exec("go", { "build", "-o", bin, "./cmd/zn" }, { cwd = godir, env = env })
			if not build.ok then
				error(`go build ./cmd/zn failed: {build.stderr}`, 0)
			end

			-- 1. Non-TTY `zn init` prints walkthrough and writes nothing.
			local notty = `{base}/notty-repo`
			fs.writeDir(notty)
			process.exec("git", { "init", "-q", "-b", "main" }, { cwd = notty, env = env })
			local res = process.exec(bin, { "init" }, { cwd = notty, env = env })
			t.expect(res.code).toBe(0)
			t.expect(string.find(res.stdout, "EMPTY", 1, true) ~= nil).toBe(true)
			t.expect(fs.isDir(`{notty}/.trackers`)).toBe(false)
			t.expect(fs.isFile(`{notty}/.models.toml`)).toBe(false)
			t.expect(fs.isFile(`{notty}/z-nile/settings.toml`)).toBe(false)

			-- 2. Interactive TTY with fake `gh` saying user owns origin -> defaults to in-repo.
			local fakeBin = `{base}/fakebin`
			fs.writeDir(fakeBin)
			fs.writeFile(
				`{fakeBin}/gh`,
				"#!/bin/sh\n"
					.. 'case "$*" in\n'
					.. '  *"repos/"*) echo \'{"permissions":{"push":true,"admin":true},"owner":{"login":"alice","type":"User"}}\' ;;\n'
					.. '  *" user"*) echo \'{"login":"alice"}\' ;;\n'
					.. "  *) exit 1 ;;\n"
					.. "esac\n"
			)
			process.exec("chmod", { "+x", `{fakeBin}/gh` })
			local ownedRepo = `{base}/owned-repo`
			fs.writeDir(ownedRepo)
			process.exec("git", { "init", "-q", "-b", "main" }, { cwd = ownedRepo, env = env })
			fixture.git(ownedRepo, { "remote", "add", "origin", "https://github.com/alice/demo-app.git" })
			fs.writeFile(`{ownedRepo}/README.md`, "hello\n")
			fixture.git(ownedRepo, { "add", "README.md" })
			fixture.git(ownedRepo, { "commit", "-q", "-m", "seed" })
			local headBefore = trim(fixture.git(ownedRepo, { "rev-parse", "HEAD" }))

			local ptyEnv = table.clone(env)
			ptyEnv.PATH = `{fakeBin}:{env.PATH or "/usr/bin:/bin"}`
			local ownedRun = process.exec(
				"python3",
				{ "-c", PTY_DRIVER, bin, "init" },
				{ cwd = ownedRepo, env = ptyEnv }
			)
			if ownedRun.code ~= 0 then
				error(
					`interactive zn init (owned) failed ({ownedRun.code}):\n{ownedRun.stdout}\n{ownedRun.stderr}`,
					0
				)
			end
			t.expect(fs.isFile(`{ownedRepo}/z-nile/projects.toml`)).toBe(true)
			t.expect(
				string.find(fs.readFile(`{ownedRepo}/z-nile/projects.toml`), ".trackers/__root__", 1, true)
					~= nil
			).toBe(true)
			t.expect(fs.isFile(`{ownedRepo}/.trackers/next`)).toBe(true)
			t.expect(fs.isFile(`{ownedRepo}/z-nile/settings.toml`)).toBe(true)
			t.expect(
				string.find(fs.readFile(`{ownedRepo}/z-nile/settings.toml`), 'mode = "in-repo"', 1, true)
					~= nil
			)
				.toBe(true)
			t.expect(fs.isFile(`{ownedRepo}/.models.toml`)).toBe(true)
			-- Must never auto-commit to the host branch.
			t.expect(trim(fixture.git(ownedRepo, { "rev-parse", "HEAD" }))).toBe(headBefore)

			-- 3. Interactive TTY with no remotes -> defaults to local bare tracker under XDG_DATA_HOME.
			local localRepo = `{base}/local-repo`
			fs.writeDir(localRepo)
			process.exec("git", { "init", "-q", "-b", "main" }, { cwd = localRepo, env = env })
			fs.writeFile(`{localRepo}/README.md`, "local\n")
			fixture.git(localRepo, { "add", "README.md" })
			fixture.git(localRepo, { "commit", "-q", "-m", "seed" })
			local localRun = process.exec(
				"python3",
				{ "-c", PTY_DRIVER, bin, "init" },
				{ cwd = localRepo, env = env }
			)
			if localRun.code ~= 0 then
				error(
					`interactive zn init (local) failed ({localRun.code}):\n{localRun.stdout}\n{localRun.stderr}`,
					0
				)
			end
			t.expect(fs.isFile(`{localRepo}/.trackers/settings.toml`)).toBe(true)
			t.expect(
				string.find(fs.readFile(`{localRepo}/.trackers/settings.toml`), 'mode = "local"', 1, true)
					~= nil
			).toBe(true)
			t.expect(fs.isFile(`{localRepo}/.models.toml`)).toBe(true)
			t.expect(fs.isDir(`{base}/xdg-data/zn/trackers`)).toBe(true)
		end
	)
end)
