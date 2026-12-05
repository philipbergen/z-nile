--!strict
-- f0483 AC7: `zn work --ui` opens the web app alongside the worker, issuing `--owner` only in a clean human terminal.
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

local function guardPath(): string
	local guard = process.env.PICKMAN_OPEN_GUARD
	if guard and guard ~= "" and fs.isFile(`{guard}/open`) then
		return `{guard}:/usr/bin:/bin`
	end
	error("PICKMAN_OPEN_GUARD is not set: run through tests/run", 2)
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

return t.spec("f0483 AC7 zn work --ui opens the app alongside the worker", function(it)
	it(
		"runs ./zn work --ui with fake browser openers, registers the worker, and refuses --ui on subcommands",
		function()
			live.with("f0483-work-ui", nil, function(l)
				local bin = fresh(`{homeDir()}/.cache/f0483-work-ui-bin`)
				for _, opener in { "open", "xdg-open" } do
					fs.writeFile(`{bin}/{opener}`, `#!/bin/sh\necho "$1" > "{bin}/opened.txt"\n`)
					process.exec("chmod", { "+x", `{bin}/{opener}` })
				end
				local pidRes = process.exec("sh", { "-c", "sleep 60 </dev/null >/dev/null 2>&1 & echo $!" })
				local pid = trim(pidRes.stdout)

				local env = table.clone(l.env)
				env.PATH = `{bin}:{guardPath()}`
				env.ZN_CLI = "claude"
				env.ZN_WORKER_PID = pid

				-- Subcommands must refuse --ui without opening a browser.
				local badNext = fixture.exec(
					l.repo,
					"bash",
					{ `{l.root}/zn`, "work", "next", "--ui" },
					{ env = env }
				)
				t.expect(badNext.code ~= 0).toBe(true)
				t.expect(fs.isFile(`{bin}/opened.txt`)).toBe(false)

				local badQueue = fixture.exec(
					l.repo,
					"bash",
					{ `{l.root}/zn`, "work", "queue", "--ui" },
					{ env = env }
				)
				t.expect(badQueue.code ~= 0).toBe(true)
				t.expect(fs.isFile(`{bin}/opened.txt`)).toBe(false)

				-- Plain `work --ui` opens loopback URL (no #t= in non-TTY), prints # Work, and registers worker.
				local r = fixture.exec(l.repo, "bash", { `{l.root}/zn`, "work", "--ui" }, { env = env })
				if r.code ~= 0 then
					process.exec("kill", { pid })
					error(`./zn work --ui failed ({r.code}): {r.stdout}\n{r.stderr}`, 0)
				end
				t.expect(string.find(r.stdout, "# Work", 1, true) ~= nil).toBe(true)
				t.expect(fs.isFile(`{bin}/opened.txt`)).toBe(true)
				local opened = fs.readFile(`{bin}/opened.txt`)
				t.expect(string.match(opened, "^http://127%.0%.0%.1:%d+/") ~= nil).toBe(true)
				-- Non-TTY run in spec must never leak an owner token in the opened URL.
				t.expect(string.find(opened, "#t=", 1, true) == nil).toBe(true)
				local workers = l:zn({ "workers" })
				t.expect(workers.code).toBe(0)
				t.expect(string.find(workers.stdout, `claude-{pid}`, 1, true) ~= nil).toBe(true)
				process.exec("kill", { pid })
			end)
		end
	)

	it("verifies Go unit tests for work --ui TTY/agentenv owner-token gating", function()
		local here = checkout()
		local base = fresh(`{homeDir()}/.cache/f0483-work-ui-go`)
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
			"TestWorkUI",
			"./cmd/zn",
		}, { cwd = godir, env = env })
		assertGoTestPassed(r, "go test ./cmd/zn TestWorkUI")
	end)
end)
