--!strict
-- f0483 AC4: Setup detects the project's test command for confirmation and stores an optional
-- https:// webhook URL in notify.toml without committing secrets.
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

return t.spec("f0483 AC4 test command detection and optional webhook URL", function(it)
	it(
		"detects project test commands, validates https webhooks, and writes notify.toml outside git",
		function()
			local here = checkout()
			if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
				error("missing z-nile/go/internal/setup package", 0)
			end
			local base = fresh(`{homeDir()}/.cache/f0483-init-webhook`)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			if not cp.ok then
				error(`cp z-nile/go failed: {cp.stderr}`, 0)
			end
			local env = goEnv(base)
			local r = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"TestInspectTestCommand|TestValidateWebhookURL|TestNotifyTomlSecretIsolation",
				"./internal/setup",
			}, { cwd = godir, env = env })
			assertGoTestPassed(r, "go test ./internal/setup test/webhook")

			-- End-to-end PTY test: detects `go test ./...` and stores https webhook only in notify.toml (mode 0600).
			local bin = `{base}/zn-bin`
			local build = process.exec("go", { "build", "-o", bin, "./cmd/zn" }, { cwd = godir, env = env })
			if not build.ok then
				error(`go build ./cmd/zn failed: {build.stderr}`, 0)
			end
			local repo = `{base}/repo`
			fs.writeDir(repo)
			process.exec("git", { "init", "-q", "-b", "main" }, { cwd = repo, env = env })
			fs.writeFile(`{repo}/go.mod`, "module example.invalid/wh\n\ngo 1.24\n")
			fixture.git(repo, { "add", "go.mod" })
			fixture.git(repo, { "commit", "-q", "-m", "seed" })

			local secretUrl = "https://hooks.slack.com/services/T00/B00/SECRET_TOKEN_XYZ"
			local runEnv = table.clone(env)
			runEnv.PTY_RULES = `tracker=in-repo;;webhook={secretUrl}`
			local runRes = process.exec(
				"python3",
				{ "-c", PTY_DRIVER, bin, "init" },
				{ cwd = repo, env = runEnv }
			)
			if runRes.code ~= 0 then
				error(`zn init webhook flow failed ({runRes.code}):\n{runRes.stdout}\n{runRes.stderr}`, 0)
			end
			t.expect(string.find(runRes.stdout, "go test ./...", 1, true) ~= nil).toBe(true)
			local settings = fs.readFile(`{repo}/z-nile/settings.toml`)
			t.expect(string.find(settings, "go test ./...", 1, true) ~= nil).toBe(true)
			t.expect(string.find(settings, "SECRET_TOKEN_XYZ", 1, true) == nil).toBe(true)
			t.expect(string.find(settings, "webhook_url", 1, true) == nil).toBe(true)

			local notifyPath = `{base}/live-state/notify.toml`
			t.expect(fs.isFile(notifyPath)).toBe(true)
			local notifyText = fs.readFile(notifyPath)
			t.expect(string.find(notifyText, secretUrl, 1, true) ~= nil).toBe(true)
			local mode = trim(
				process.exec("perl", { "-e", 'printf "%04o", (stat($ARGV[0]))[2] & 07777', notifyPath }).stdout
			)
			t.expect(mode).toBe("0600")
		end
	)
end)
