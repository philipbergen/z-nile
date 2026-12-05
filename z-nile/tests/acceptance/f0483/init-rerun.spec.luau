--!strict
-- f0483 AC2: re-running `zn init` shows previous answers as defaults, applies only changed settings,
-- and writes nothing when nothing changed.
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

local function mtime(path: string): string
	return trim(process.exec("perl", { "-e", "print((stat($ARGV[0]))[9])", path }).stdout)
end

local function backdate(path: string, stamp: number)
	process.exec("perl", { "-e", "utime($ARGV[0], $ARGV[0], $ARGV[1])", tostring(stamp), path })
end

-- Scripted PTY driver: matches prompt substrings from RULES env ("substr=reply;...") or sends newline.
local PTY_DRIVER = [[
import fcntl, os, pty, select, subprocess, sys, termios, time
rules = []
for pair in os.environ.get("PTY_RULES", "").split(";;"):
    if "=" in pair:
        k, v = pair.split("=", 1)
        rules.append((k.lower(), v))
cmd = sys.argv[1:]
m, s = pty.openpty()
def setup():
    os.setsid()
    fcntl.ioctl(s, termios.TIOCSCTTY, 0)
p = subprocess.Popen(cmd, stdin=s, stdout=s, stderr=s, preexec_fn=setup, close_fds=True)
os.close(s)
out = bytearray()
chunk = ""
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
            chunk += d.decode("utf-8", "replace")
            last_read = time.monotonic()
        except OSError:
            break
    else:
        if p.poll() is not None:
            break
        if len(out) > 0 and time.monotonic() - last_read >= 0.08 and sent < 20:
            low = chunk.lower()
            reply = ""
            for k, v in rules:
                if k in low:
                    reply = v
                    break
            chunk = ""
            try:
                os.write(m, (reply + "\n").encode("utf-8"))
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

return t.spec("f0483 AC2 re-runnable zn init defaults and minimal apply", function(it)
	it("shows prior answers as defaults, writes nothing on no-op, and writes only changed files", function()
		local here = checkout()
		if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
			error("missing z-nile/go/internal/setup package", 0)
		end
		local base = fresh(`{homeDir()}/.cache/f0483-init-rerun`)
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
			"TestRerun|TestPlanApply",
			"./internal/setup",
		}, { cwd = godir, env = env })
		assertGoTestPassed(r1, "go test ./internal/setup rerun")

		local r2 = process.exec("perl", {
			"-e",
			'$SIG{HUP} = "DEFAULT"; exec @ARGV',
			"go",
			"test",
			"-v",
			"-count=1",
			"-run",
			"TestInitRerun",
			"./cmd/zn",
		}, { cwd = godir, env = env })
		assertGoTestPassed(r2, "go test ./cmd/zn TestInitRerun")

		-- End-to-end PTY re-run verification with real binary.
		local bin = `{base}/zn-bin`
		local build = process.exec("go", { "build", "-o", bin, "./cmd/zn" }, { cwd = godir, env = env })
		if not build.ok then
			error(`go build ./cmd/zn failed: {build.stderr}`, 0)
		end
		local repo = `{base}/repo`
		fs.writeDir(repo)
		process.exec("git", { "init", "-q", "-b", "main" }, { cwd = repo, env = env })
		fs.writeFile(`{repo}/go.mod`, "module example.invalid/demo\n\ngo 1.24\n")
		fixture.git(repo, { "add", "go.mod" })
		fixture.git(repo, { "commit", "-q", "-m", "seed" })

		-- Run 1: select in-repo mode and accept defaults.
		local run1Env = table.clone(env)
		run1Env.PTY_RULES = "tracker=in-repo;;test command=go test -v ./..."
		local res1 = process.exec("python3", { "-c", PTY_DRIVER, bin, "init" }, { cwd = repo, env = run1Env })
		if res1.code ~= 0 then
			error(`first zn init failed ({res1.code}):\n{res1.stdout}\n{res1.stderr}`, 0)
		end
		local settingsPath = `{repo}/z-nile/settings.toml`
		local modelsPath = `{repo}/.models.toml`
		t.expect(fs.isFile(settingsPath)).toBe(true)
		t.expect(fs.isFile(modelsPath)).toBe(true)
		t.expect(string.find(fs.readFile(settingsPath), "go test -v ./...", 1, true) ~= nil).toBe(true)

		-- Backdate files so any rewrite changes mtime detectably.
		backdate(settingsPath, 1700000000)
		backdate(modelsPath, 1700000000)

		-- Run 2: accept all defaults -> prior answers shown, zero files written.
		local run2Env = table.clone(env)
		run2Env.PTY_RULES = ""
		local res2 = process.exec("python3", { "-c", PTY_DRIVER, bin, "init" }, { cwd = repo, env = run2Env })
		if res2.code ~= 0 then
			error(`second zn init failed ({res2.code}):\n{res2.stdout}\n{res2.stderr}`, 0)
		end
		t.expect(string.find(res2.stdout, "go test -v ./...", 1, true) ~= nil).toBe(true)
		t.expect(string.find(string.lower(res2.stdout), "nothing changed", 1, true) ~= nil).toBe(true)
		t.expect(mtime(settingsPath)).toBe("1700000000")
		t.expect(mtime(modelsPath)).toBe("1700000000")

		-- Run 3: change only test command -> settings.toml updated, .models.toml untouched.
		local run3Env = table.clone(env)
		run3Env.PTY_RULES = "test command=go test -race ./..."
		local res3 = process.exec("python3", { "-c", PTY_DRIVER, bin, "init" }, { cwd = repo, env = run3Env })
		if res3.code ~= 0 then
			error(`third zn init failed ({res3.code}):\n{res3.stdout}\n{res3.stderr}`, 0)
		end
		t.expect(string.find(fs.readFile(settingsPath), "go test -race ./...", 1, true) ~= nil).toBe(true)
		t.expect(mtime(settingsPath) ~= "1700000000").toBe(true)
		t.expect(mtime(modelsPath)).toBe("1700000000")
	end)
end)
