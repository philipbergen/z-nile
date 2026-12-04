--!strict
-- f0483 AC5: `zn app --owner` mints a 32-byte token (refusing non-TTY or agent env markers) and
-- `/api/setup` enforces Host, Origin, Sec-Fetch-Site, and constant-time token auth while other routes stay GET-only.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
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
	env.ZN_LIVE_DIR = ""
	env.ZN_LIVE_ROOT = ""
	env.ZN_LIVE_SOCKDIR = ""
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

local function curl(l: live.Live, method: string, url: string, extra: { string }?): live.Result
	local argv = { "-sS", "--max-time", "5", "-i", "-X", method }
	if extra then
		for _, a in extra do
			table.insert(argv, a)
		end
	end
	table.insert(argv, url)
	return fixture.exec(l.repo, "curl", argv, { env = l.env })
end

local PTY_RUN = [[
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
while time.monotonic() < deadline:
    r, _, _ = select.select([m], [], [], 0.1)
    if r:
        try:
            d = os.read(m, 4096)
            if not d:
                break
            out.extend(d)
        except OSError:
            break
    elif p.poll() is not None:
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

local function cleanHumanEnv(base: { [string]: string }): { [string]: string }
	local env = table.clone(base)
	for _, k in
		{
			"CLAUDECODE",
			"AI_AGENT",
			"CLAUDE_CODE_SESSION_ID",
			"CURSOR_AGENT",
			"GROK_SESSION_ID",
			"KIMI_SESSION_ID",
			"KIMI_CODE_SESSION_ID",
			"ANTIGRAVITY_AGENT",
			"ANTIGRAVITY_CONVERSATION_ID",
			"ZN_DISPATCH",
			"ZN_APPROVE_SESSION",
		}
	do
		env[k] = nil
	end
	return env
end

return t.spec("f0483 AC5 owner token issuance and /api/setup HTTP security", function(it)
	it("verifies owner token minting, TTY/agent guards, and /api/setup auth in Go tests", function()
		local here = checkout()
		if not fs.isFile(`{here}/z-nile/go/internal/web/setup.go`) then
			error("missing z-nile/go/internal/web/setup.go", 0)
		end
		local base = fresh(`{homeDir()}/.cache/f0483-setup-web-go`)
		local godir = `{base}/go`
		local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
		if not cp.ok then
			error(`cp z-nile/go failed: {cp.stderr}`, 0)
		end
		local env = goEnv(base)
		assertGoTestPassed(
			process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"./internal/web",
			}, { cwd = godir, env = env }),
			"go test ./internal/web"
		)
		assertGoTestPassed(
			process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"TestOwner",
				"./internal/livecmd",
			}, { cwd = godir, env = env }),
			"go test ./internal/livecmd TestOwner"
		)
		assertGoTestPassed(
			process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"./internal/wire",
			}, { cwd = godir, env = env }),
			"go test ./internal/wire"
		)
	end)

	it("gates live /api/setup and refuses `zn app --owner` without a clean human TTY", function()
		live.with("f0483-setup-web", nil, function(l)
			local app = fixture.exec(
				l.repo,
				"bash",
				{ `{l.root}/zn`, "app", "--idle-exit", "20", "--tick-every", "0.3" },
				{ env = l.env }
			)
			if app.code ~= 0 then
				error(`zn app failed ({app.code}): {app.stdout}{app.stderr}`, 0)
			end
			local url = string.match(app.stdout, "^(http://127%.0%.0%.1:%d+/)") :: string
			t.expect(url ~= nil).toBe(true)
			local origin = string.sub(url, 1, -2)

			-- 1. Unauthenticated GET/POST /api/setup refused (401/403) with Cache-Control: no-store.
			local getNoTok = curl(l, "GET", url .. "api/setup")
			t.expect(
				string.find(getNoTok.stdout, "HTTP/1.1 401", 1, true) ~= nil
					or string.find(getNoTok.stdout, "HTTP/1.1 403", 1, true) ~= nil
			).toBe(true)
			t.expect(string.find(string.lower(getNoTok.stdout), "cache-control: no-store", 1, true) ~= nil)
				.toBe(true)

			local postNoTok = curl(l, "POST", url .. "api/setup", {
				"-H",
				"Sec-Fetch-Site: same-origin",
				"-H",
				"Origin: " .. origin,
				"-d",
				"{}",
			})
			t.expect(
				string.find(postNoTok.stdout, "HTTP/1.1 401", 1, true) ~= nil
					or string.find(postNoTok.stdout, "HTTP/1.1 403", 1, true) ~= nil
			).toBe(true)

			-- 2. Existing GET-only routes still refuse POST with 405.
			local postApr = curl(l, "POST", url .. "api/approvals", { "-d", "{}" })
			t.expect(string.find(postApr.stdout, "HTTP/1.1 405", 1, true) ~= nil).toBe(true)

			-- 3. `zn app --owner` without a terminal refuses non-zero and prints no token.
			local ownerNoTty = fixture.exec(
				l.repo,
				"bash",
				{ `{l.root}/zn`, "app", "--owner", "--idle-exit", "20", "--tick-every", "0.3" },
				{ env = cleanHumanEnv(l.env) }
			)
			t.expect(ownerNoTty.code ~= 0).toBe(true)
			t.expect(string.find(ownerNoTty.stdout, "#t=", 1, true) == nil).toBe(true)

			-- 4. `zn app --owner` in a PTY with CLAUDECODE=1 refuses non-zero and prints no token.
			local agentEnv = cleanHumanEnv(l.env)
			agentEnv.CLAUDECODE = "1"
			local ownerAgent = process.exec("python3", {
				"-c",
				PTY_RUN,
				"bash",
				`{l.root}/zn`,
				"app",
				"--owner",
				"--idle-exit",
				"20",
				"--tick-every",
				"0.3",
			}, { cwd = l.repo, env = agentEnv })
			t.expect(ownerAgent.code ~= 0).toBe(true)
			t.expect(string.find(ownerAgent.stdout, "#t=", 1, true) == nil).toBe(true)

			-- 5. `zn app --owner` in a clean human PTY mints a 64-hex-char token and unlocks /api/setup.
			local ownerOk = process.exec("python3", {
				"-c",
				PTY_RUN,
				"bash",
				`{l.root}/zn`,
				"app",
				"--owner",
				"--idle-exit",
				"20",
				"--tick-every",
				"0.3",
			}, { cwd = l.repo, env = cleanHumanEnv(l.env) })
			if ownerOk.code ~= 0 then
				error(
					`zn app --owner in clean PTY failed ({ownerOk.code}):\n{ownerOk.stdout}\n{ownerOk.stderr}`,
					0
				)
			end
			local tok = string.match(ownerOk.stdout, "#t=(%x+)") :: string?
			t.expect(tok ~= nil and #tok == 64).toBe(true)

			-- Authenticated GET /api/setup returns 200; wrong token or cross-site POST is refused.
			local getAuthed = curl(l, "GET", url .. "api/setup", { "-H", "X-Zn-Token: " .. (tok :: string) })
			t.expect(string.find(getAuthed.stdout, "HTTP/1.1 200", 1, true) ~= nil).toBe(true)

			local badTok = curl(l, "GET", url .. "api/setup", { "-H", "X-Zn-Token: " .. string.rep("0", 64) })
			t.expect(
				string.find(badTok.stdout, "HTTP/1.1 401", 1, true) ~= nil
					or string.find(badTok.stdout, "HTTP/1.1 403", 1, true) ~= nil
			).toBe(true)

			local crossPost = curl(l, "POST", url .. "api/setup", {
				"-H",
				"X-Zn-Token: " .. (tok :: string),
				"-H",
				"Sec-Fetch-Site: cross-site",
				"-H",
				"Origin: " .. origin,
				"-d",
				"{}",
			})
			t.expect(string.find(crossPost.stdout, "HTTP/1.1 403", 1, true) ~= nil).toBe(true)
		end)
	end)
end)
