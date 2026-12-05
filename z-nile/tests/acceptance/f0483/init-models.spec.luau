--!strict
-- f0483 AC3: `zn init` and `zn init --models` scan installed CLIs, recommend Gemini 4 Cost-Optimal
-- (falling back to claude), mark new models, warn on xhigh, flag same-family reviews, and write valid .models.toml.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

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

local function validateModelsThroughEngine(fxName: string, cli: string, modelsToml: string)
	local f = trackerfix.new(fxName, { [".models.toml"] = modelsToml })
	local extraEnv: { [string]: string }? = nil
	if cli == "agy" then
		local agyDir = fresh(`{homeDir()}/.cache/f0483-init-models-agy/{fxName}`)
		local conv = "f0483-ac3"
		local logs = `{agyDir}/brain/{conv}/.system_generated/logs`
		fs.writeDir(logs)
		fs.writeFile(
			`{logs}/transcript.jsonl`,
			'{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T10:00:00Z","model":"gemini-4-neon-high","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n'
		)
		extraEnv = { ANTIGRAVITY_APP_DATA_DIR = agyDir, ANTIGRAVITY_CONVERSATION_ID = conv }
	end
	local checks = {
		{ "design", "easy" },
		{ "design-review", "easy" },
		{ "design", "normal" },
		{ "design-review", "normal" },
		{ "design", "risky" },
		{ "design-review", "risky" },
		{ "code", "normal" },
		{ "final-review", "normal" },
		{ "code", "risky" },
		{ "final-review", "risky" },
	}
	for _, c in checks do
		local r = trackerfix.tr(f, f.main, { "model", c[1], "--risk", c[2], "--cli", cli }, extraEnv)
		if not r.ok then
			error(`./zn model {c[1]} --risk {c[2]} --cli {cli} failed:\n{r.stdout}\n{r.stderr}`, 0)
		end
		t.expect(string.find(r.stdout, "same-model=yes", 1, true) == nil).toBe(true)
		t.expect(string.find(r.stdout, "xhigh", 1, true) == nil).toBe(true)
	end
end

return t.spec(
	"f0483 AC3 live CLI scanning, presets, new-model marks, xhigh and same-family checks",
	function(it)
		it(
			"verifies CLI scanning, presets, new marks, xhigh warning, and same-family flags in Go tests",
			function()
				local here = checkout()
				if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
					error("missing z-nile/go/internal/setup package", 0)
				end
				local base = fresh(`{homeDir()}/.cache/f0483-init-models`)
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
					"TestScanCLIs|TestPresets|TestNewModels|TestXHighWarning|TestSameFamily|TestWizardModels",
					"./internal/setup",
				}, { cwd = godir, env = env })
				assertGoTestPassed(r1, "go test ./internal/setup models")

				local r2 = process.exec("perl", {
					"-e",
					'$SIG{HUP} = "DEFAULT"; exec @ARGV',
					"go",
					"test",
					"-v",
					"-count=1",
					"-run",
					"TestInitModels",
					"./cmd/zn",
				}, { cwd = godir, env = env })
				assertGoTestPassed(r2, "go test ./cmd/zn TestInitModels")
			end
		)

		it(
			"refuses non-TTY --models, emits engine-valid Gemini 4 Cost-Optimal & Claude presets, and marks new models NEW",
			function()
				local here = checkout()
				local base = fresh(`{homeDir()}/.cache/f0483-models-e2e`)
				local godir = `{base}/go`
				local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
				if not cp.ok then
					error(`cp z-nile/go failed: {cp.stderr}`, 0)
				end
				local env = goEnv(base)
				local bin = `{base}/zn-bin`
				local build = process.exec(
					"go",
					{ "build", "-o", bin, "./cmd/zn" },
					{ cwd = godir, env = env }
				)
				if not build.ok then
					error(`go build ./cmd/zn failed: {build.stderr}`, 0)
				end

				-- 1. Non-TTY `zn init --models` refuses with exit 2.
				local notty = `{base}/notty`
				fs.writeDir(notty)
				local res = process.exec(bin, { "init", "--models" }, { cwd = notty, env = env })
				t.expect(res.code).toBe(2)
				t.expect(string.find(res.stderr, "terminal", 1, true) ~= nil).toBe(true)

				-- 2. PTY `zn init --models` with fake `agy` on PATH writes Gemini 4 Cost-Optimal (zero xhigh).
				local agyBin = `{base}/bin-agy`
				fs.writeDir(agyBin)
				fs.writeFile(
					`{agyBin}/agy`,
					"#!/bin/sh\n"
						.. "echo 'gemini-3.8-flash-high  Gemini 3.8 Flash High'\n"
						.. "echo 'gemini-4-hydrogen-high  Gemini 4 Hydrogen High'\n"
						.. "echo 'gemini-4-neon-high  Gemini 4 Neon High'\n"
						.. "echo 'gemini-4-argon-high  Gemini 4 Argon High'\n"
						.. "echo 'gemini-4-carbon-high  Gemini 4 Carbon High'\n"
				)
				process.exec("chmod", { "+x", `{agyBin}/agy` })
				local agyRepo = `{base}/repo-agy`
				fs.writeDir(agyRepo)
				process.exec("git", { "init", "-q", "-b", "main" }, { cwd = agyRepo, env = env })
				local agyEnv = table.clone(env)
				agyEnv.PATH = `{agyBin}:/usr/bin:/bin`
				local agyRun = process.exec(
					"python3",
					{ "-c", PTY_DRIVER, bin, "init", "--models" },
					{ cwd = agyRepo, env = agyEnv }
				)
				if agyRun.code ~= 0 then
					error(
						`zn init --models (agy) failed ({agyRun.code}):\n{agyRun.stdout}\n{agyRun.stderr}`,
						0
					)
				end
				t.expect(fs.isFile(`{agyRepo}/.models.toml`)).toBe(true)
				local agyToml = fs.readFile(`{agyRepo}/.models.toml`)
				t.expect(string.find(agyToml, "gemini-3.8-flash-high", 1, true) ~= nil).toBe(true)
				t.expect(string.find(agyToml, "gemini-4-hydrogen-high", 1, true) ~= nil).toBe(true)
				t.expect(string.find(agyToml, "gemini-4-neon-high", 1, true) ~= nil).toBe(true)
				t.expect(string.find(agyToml, "gemini-4-argon-high", 1, true) ~= nil).toBe(true)
				t.expect(string.find(agyToml, "gemini-4-carbon-high", 1, true) ~= nil).toBe(true)
				t.expect(string.find(agyToml, "xhigh", 1, true) == nil).toBe(true)
				validateModelsThroughEngine("f0483-models-agy-eng", "agy", agyToml)

				-- 3. Re-run after adding a new model to fake `agy` marks the new model NEW.
				fs.writeFile(
					`{agyBin}/agy`,
					"#!/bin/sh\n"
						.. "echo 'gemini-3.8-flash-high  Gemini 3.8 Flash High'\n"
						.. "echo 'gemini-4-hydrogen-high  Gemini 4 Hydrogen High'\n"
						.. "echo 'gemini-4-neon-high  Gemini 4 Neon High'\n"
						.. "echo 'gemini-4-argon-high  Gemini 4 Argon High'\n"
						.. "echo 'gemini-4-carbon-high  Gemini 4 Carbon High'\n"
						.. "echo 'gemini-4-xenon-high  Gemini 4 Xenon High'\n"
				)
				process.exec("chmod", { "+x", `{agyBin}/agy` })
				local agyRun2 = process.exec(
					"python3",
					{ "-c", PTY_DRIVER, bin, "init", "--models" },
					{ cwd = agyRepo, env = agyEnv }
				)
				if agyRun2.code ~= 0 then
					error(
						`zn init --models rerun failed ({agyRun2.code}):\n{agyRun2.stdout}\n{agyRun2.stderr}`,
						0
					)
				end
				t.expect(string.find(agyRun2.stdout, "gemini-4-xenon-high", 1, true) ~= nil).toBe(true)
				t.expect(string.find(string.upper(agyRun2.stdout), "NEW", 1, true) ~= nil).toBe(true)

				-- 4. Without `agy`, with fake `claude` -> falls back to Claude Cost-Optimal (zero xhigh).
				local claudeBin = `{base}/bin-claude`
				fs.writeDir(claudeBin)
				fs.writeFile(`{claudeBin}/claude`, "#!/bin/sh\necho claude\n")
				process.exec("chmod", { "+x", `{claudeBin}/claude` })
				local claudeRepo = `{base}/repo-claude`
				fs.writeDir(claudeRepo)
				process.exec("git", { "init", "-q", "-b", "main" }, { cwd = claudeRepo, env = env })
				local claudeEnv = table.clone(env)
				claudeEnv.PATH = `{claudeBin}:/usr/bin:/bin`
				local claudeRun = process.exec(
					"python3",
					{ "-c", PTY_DRIVER, bin, "init", "--models" },
					{ cwd = claudeRepo, env = claudeEnv }
				)
				if claudeRun.code ~= 0 then
					error(
						`zn init --models (claude) failed ({claudeRun.code}):\n{claudeRun.stdout}\n{claudeRun.stderr}`,
						0
					)
				end
				local claudeToml = fs.readFile(`{claudeRepo}/.models.toml`)
				t.expect(string.find(claudeToml, "claude-opus-5-5", 1, true) ~= nil).toBe(true)
				t.expect(string.find(claudeToml, "xhigh", 1, true) == nil).toBe(true)
				validateModelsThroughEngine("f0483-models-claude-eng", "claude", claudeToml)
			end
		)
	end
)
