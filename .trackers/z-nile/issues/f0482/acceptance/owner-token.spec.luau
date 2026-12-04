--!strict
-- f0482 AC1: ./zn app --owner enforces stdin+stdout TTY and agentenv markers/OWN with exit 2 (including
-- ANTIGRAVITY_CONVERSATION_ID), works from linked worktrees using the main checkout's page, prints
-- http://127.0.0.1:PORT/#t=<64-hex> on bare --owner without opening a browser and opens it on --owner --open
-- (Scope decision 2026-12-04 matching f0483), rotates and clears tokens on non-checkout --page swap or daemon exit,
-- and keeps plain ./zn app unprivileged.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")

local function readAgentVars(root: string): ({ string }, { string })
	local src = fs.readFile(`{root}/z-nile/engine/agentenv.luau`)
	local ownersBlock = string.match(src, "agentenv%.OWNERS%s*=%s*{(.-)\n}")
	if not ownersBlock then
		error("agentenv.luau missing OWNERS", 0)
	end
	local markers: { string } = {}
	for varName in string.gmatch(ownersBlock :: string, '{%s*"([^"]+)"%s*,%s*"[^"]+"%s*}') do
		table.insert(markers, varName)
	end
	local ownBlock = string.match(src, "agentenv%.OWN%s*=%s*{(.-)}")
	if not ownBlock then
		error("agentenv.luau missing OWN", 0)
	end
	local own: { string } = {}
	for varName in string.gmatch(ownBlock :: string, '"([^"]+)"') do
		table.insert(own, varName)
	end
	if #markers == 0 or #own == 0 then
		error("agentenv.luau parsed empty MARKERS or OWN", 0)
	end
	return markers, own
end

local function cleanOwnerEnv(
	markers: { string },
	own: { string },
	baseEnv: { [string]: string },
	extra: { [string]: string }?
): { [string]: string }
	local env = table.clone(baseEnv)
	for _, k in markers do
		env[k] = ""
	end
	for _, k in own do
		env[k] = ""
	end
	env.HOME = process.env.HOME or ""
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

-- Seed an isolated fixture checkout with zn, z-nile/app/{index.html,live.js}, and a linked worktree so
-- owner-token.spec never points zn or znlive at the real repository's main checkout.
local function seedFixtureRepo(l: live.Live): string
	fs.writeDir(`{l.repo}/z-nile`)
	fs.writeDir(`{l.repo}/z-nile/app`)
	fs.writeFile(`{l.repo}/zn`, fs.readFile(`{l.root}/zn`))
	process.exec("chmod", { "+x", `{l.repo}/zn` })
	fs.writeFile(
		`{l.repo}/z-nile/app/index.html`,
		'<!doctype html><title>z-nile app</title><script src="live.js"></script>\n'
	)
	fs.writeFile(`{l.repo}/z-nile/app/live.js`, "// fixture app\n")
	fixture.git(l.repo, { "add", "-A" })
	fixture.git(l.repo, { "commit", "-q", "-m", "seed fixture app" })
	local wt = `{l.base}/wt`
	fixture.git(l.repo, { "worktree", "add", "-q", "-b", "wt-branch", wt })
	return wt
end

local function makeOpener(l: live.Live, logFile: string): string
	local bin = `{l.base}/fakebin`
	fs.writeDir(bin)
	for _, name in { "open", "xdg-open" } do
		fs.writeFile(`{bin}/{name}`, `#!/bin/sh\nprintf '%s\\n' "$1" >> "{logFile}"\n`)
		process.exec("chmod", { "+x", `{bin}/{name}` })
	end
	return `{bin}:{process.env.PATH or "/usr/bin:/bin"}`
end

local function shQuote(s: string): string
	return "'" .. string.gsub(s, "'", "'\\''") .. "'"
end

-- Run `zn app ...` inside a pseudo-terminal, printing `zn-exit=<code>` from `zn`'s own `$?`.
-- When `pipeStdout` is true, fd 0 remains the PTY while fd 1 is piped to `cat` and `zn`'s own exit
-- code is captured inside the subshell (never `cat`'s 0).
local function runPtyApp(
	cwd: string,
	znBin: string,
	args: { string },
	env: { [string]: string },
	pipeStdout: boolean?
): (number, string)
	local quoted = {}
	table.insert(quoted, shQuote(znBin))
	table.insert(quoted, "app")
	table.insert(quoted, "--idle-exit")
	table.insert(quoted, "20")
	table.insert(quoted, "--tick-every")
	table.insert(quoted, "0.3")
	for _, a in args do
		table.insert(quoted, shQuote(a))
	end
	local cmd = table.concat(quoted, " ")
	local inner = if pipeStdout
		then `({cmd}; ec=$?; echo "zn-exit=$ec" >&2) | cat`
		else `{cmd}; echo "zn-exit=$?"`
	local r = fixture.exec(
		cwd,
		"sh",
		{ "-c", 'printf "" | script -q /dev/null sh -c "$1"', "_", inner },
		{ env = env }
	)
	local combined = r.stdout .. r.stderr
	local code = tonumber(string.match(combined, "zn%-exit=(%d+)"))
	return code or r.code, combined
end

local function postCheck(l: live.Live, url: string, token: string): number
	local r = fixture.exec(l.repo, "curl", {
		"-sS",
		"--max-time",
		"5",
		"-o",
		"/dev/null",
		"-w",
		"%{http_code}",
		"-X",
		"POST",
		"-H",
		`Origin: {string.gsub(url, "/$", "")}`,
		"-H",
		"Sec-Fetch-Site: same-origin",
		"-H",
		`X-Zn-Token: {token}`,
		"-H",
		"Content-Type: application/json",
		"-d",
		"{}",
		`{url}api/approve`,
	}, { env = l.env })
	return tonumber(string.match(r.stdout, "%d+")) or 0
end

return t.spec("f0482 ./zn app --owner token lifecycle and TTY/agent guards", function(it)
	it("refuses with exit 2 when stdin or stdout is not a TTY or any agentenv marker/OWN is set", function()
		live.with("f0482-owner-guards", nil, function(l)
			local markers, own = readAgentVars(l.root)
			seedFixtureRepo(l)
			local logFile = `{l.base}/opened-guards.log`
			local pathEnv = makeOpener(l, logFile)
			local baseEnv = cleanOwnerEnv(markers, own, l.env, { PATH = pathEnv, ZN_LIVE_ROOT = l.repo })
			local znBin = `{l.repo}/zn`

			-- 1. Non-TTY stdin (direct exec under fixture has piped stdin & stdout)
			local noTty = fixture.exec(
				l.repo,
				znBin,
				{ "app", "--owner", "--repo", l.repo, "--idle-exit", "20", "--tick-every", "0.3" },
				{ env = baseEnv }
			)
			t.expect(noTty.code).toBe(2)
			t.expect(string.find(noTty.stdout .. noTty.stderr, "#t=", 1, true) == nil).toBe(true)
			t.expect(fs.isFile(logFile)).toBe(false)

			-- 2. TTY stdin (t0=yes) with real piped stdout (t1=no) captures zn's own exit 2
			local pipedOutCode, pipedOut =
				runPtyApp(l.repo, znBin, { "--owner", "--repo", l.repo }, baseEnv, true)
			t.expect(pipedOutCode).toBe(2)
			t.expect(string.find(pipedOut, "terminal", 1, true) ~= nil).toBe(true)
			t.expect(string.find(pipedOut, "#t=", 1, true) == nil).toBe(true)
			t.expect(fs.isFile(logFile)).toBe(false)

			-- 3. Valid PTY, but every single agentenv.MARKERS (incl. ANTIGRAVITY_CONVERSATION_ID) and OWN variable is refused with exit 2
			t.expect(table.find(markers, "ANTIGRAVITY_CONVERSATION_ID") ~= nil).toBe(true)
			local allVars: { string } = {}
			for _, k in markers do
				table.insert(allVars, k)
			end
			for _, k in own do
				table.insert(allVars, k)
			end
			for _, v in allVars do
				local markedEnv =
					cleanOwnerEnv(markers, own, l.env, { PATH = pathEnv, ZN_LIVE_ROOT = l.repo, [v] = "1" })
				local mCode, mOut = runPtyApp(l.repo, znBin, { "--owner", "--repo", l.repo }, markedEnv)
				t.expect(`{v}:{mCode}`).toBe(`{v}:2`)
				t.expect(string.find(mOut, v, 1, true) ~= nil).toBe(true)
				t.expect(string.find(mOut, "#t=", 1, true) == nil).toBe(true)
			end
			t.expect(fs.isFile(logFile)).toBe(false)
		end)
	end)

	it(
		"prints #t=<64-hex> on --owner without opening, opens via --owner --open, works from linked worktree, supersedes older tokens, clears on non-checkout --page and exit, leaves plain app read-only",
		function()
			live.with("f0482-owner-token", nil, function(l)
				local markers, own = readAgentVars(l.root)
				local wt = seedFixtureRepo(l)
				local logFile = `{l.base}/opened-owner.log`
				local pathEnv = makeOpener(l, logFile)
				local ownerEnv = cleanOwnerEnv(markers, own, l.env, { PATH = pathEnv, ZN_LIVE_ROOT = l.repo })
				local znBin = `{l.repo}/zn`

				-- 1. Bare --owner (without --open or --repo, exercising ZN_LIVE_ROOT fallback like f0483)
				-- prints http://127.0.0.1:PORT/#t=<64-hex> to stdout and opens NO browser.
				local c1, out1 = runPtyApp(l.repo, znBin, { "--owner" }, ownerEnv)
				t.expect(c1).toBe(0)
				local baseUrl, tok1 = string.match(out1, "(http://127%.0%.0%.1:%d+/)#t=([0-9a-f]+)")
				t.expect(baseUrl ~= nil).toBe(true)
				t.expect(tok1 ~= nil and #(tok1 :: string) == 64).toBe(true)
				t.expect(fs.isFile(logFile)).toBe(false)
				-- Passes auth gate (invalid payload -> 400 rather than 401)
				t.expect(postCheck(l, baseUrl :: string, tok1 :: string)).toBe(400)

				-- 2. --owner --open launches browser with #t=<64-hex>, prints #t=<64-hex>, and supersedes tok1
				local cOpen, outOpen =
					runPtyApp(l.repo, znBin, { "--owner", "--open", "--repo", l.repo }, ownerEnv)
				t.expect(cOpen).toBe(0)
				local opened1 = fs.readFile(logFile)
				local tokOpen = string.match(opened1, "http://127%.0%.0%.1:%d+/#t=([0-9a-f]+)\n$") :: string
				t.expect(tokOpen ~= nil and #(tokOpen :: string) == 64).toBe(true)
				t.expect(string.find(outOpen, `#t={tokOpen}`, 1, true) ~= nil).toBe(true)
				t.expect(tokOpen ~= tok1).toBe(true)
				t.expect(postCheck(l, baseUrl :: string, tokOpen)).toBe(400)
				t.expect(postCheck(l, baseUrl :: string, tok1 :: string)).toBe(401)

				-- 3. Plain ./zn app stays unprivileged, opens no URL, prints no #t=, leaves active session intact
				local plain = fixture.exec(
					l.repo,
					znBin,
					{ "app", "--repo", l.repo, "--idle-exit", "20", "--tick-every", "0.3" },
					{ env = ownerEnv }
				)
				t.expect(plain.code).toBe(0)
				t.expect(string.find(plain.stdout, "#t=", 1, true) == nil).toBe(true)
				t.expect(fs.readFile(logFile)).toBe(opened1)
				t.expect(postCheck(l, baseUrl :: string, tokOpen)).toBe(400)

				-- 4. Linked worktree `./zn app --owner --open` (ZN_LIVE_ROOT unset so zn resolves commondir -> l.repo)
				-- uses l.repo's canonical checkout page, succeeds, and rotates/supersedes tokOpen.
				local wtEnv = cleanOwnerEnv(markers, own, l.env, { PATH = pathEnv, ZN_LIVE_ROOT = "" })
				local cWt, _ = runPtyApp(wt, `{wt}/zn`, { "--owner", "--open", "--repo", l.repo }, wtEnv)
				t.expect(cWt).toBe(0)
				local lines = {}
				for line in string.gmatch(fs.readFile(logFile), "[^\n]+") do
					table.insert(lines, line)
				end
				t.expect(#lines).toBe(2)
				local tok2 = string.match(lines[2], "#t=([0-9a-f]+)$") :: string
				t.expect(tok2 ~= nil and #tok2 == 64).toBe(true)
				t.expect(tok2 ~= tokOpen).toBe(true)
				t.expect(postCheck(l, baseUrl :: string, tok2)).toBe(400)
				t.expect(postCheck(l, baseUrl :: string, tokOpen)).toBe(401)

				-- Explicit linked-worktree page with --owner is still refused (exit 2)
				local refuseWtPage, refuseWtOut = runPtyApp(
					wt,
					`{wt}/zn`,
					{ "--owner", "--repo", l.repo, `--page={wt}/z-nile/app/index.html` },
					wtEnv
				)
				t.expect(refuseWtPage).toBe(2)
				t.expect(string.find(refuseWtOut, "#t=", 1, true) == nil).toBe(true)
				t.expect(postCheck(l, baseUrl :: string, tok2)).toBe(400)

				-- 5. Custom non-checkout --page refused with --owner (exit 2) and clears token on plain app --page swap
				local customDir = `{l.base}/custom-page/z-nile/app`
				fs.writeDir(`{l.base}/custom-page`)
				fs.writeDir(`{l.base}/custom-page/z-nile`)
				fs.writeDir(customDir)
				fs.writeFile(`{customDir}/index.html`, "<p>custom</p>")
				fs.writeFile(`{customDir}/live.js`, "var x;")

				local refuseCustom, refuseCustomOut = runPtyApp(
					l.repo,
					znBin,
					{ "--owner", "--repo", l.repo, `--page={customDir}/index.html` },
					ownerEnv
				)
				t.expect(refuseCustom).toBe(2)
				t.expect(string.find(refuseCustomOut, "#t=", 1, true) == nil).toBe(true)
				t.expect(postCheck(l, baseUrl :: string, tok2)).toBe(400)

				local swap = fixture.exec(l.repo, znBin, {
					"app",
					"--repo",
					l.repo,
					"--idle-exit",
					"20",
					"--tick-every",
					"0.3",
					`--page={customDir}/index.html`,
				}, { env = ownerEnv })
				t.expect(swap.code).toBe(0)
				t.expect(postCheck(l, baseUrl :: string, tok2)).toBe(401)

				-- 6. Rotate again, verify no token persisted on disk in state dir, shutdown clears in-memory secret
				local c3, _ = runPtyApp(l.repo, znBin, { "--owner", "--open", "--repo", l.repo }, ownerEnv)
				t.expect(c3).toBe(0)
				local log3 = fs.readFile(logFile)
				local tok3 = string.match(log3, "#t=([0-9a-f]+)\n$") :: string
				t.expect(tok3 ~= nil and #tok3 == 64).toBe(true)
				for _, entry in fs.readDir(l.state) do
					local p = `{l.state}/{entry}`
					if fs.isFile(p) then
						t.expect(string.find(fs.readFile(p), tok3, 1, true) == nil).toBe(true)
					end
				end
				l:znRaw({ "shutdown" })
				for _ = 1, 100 do
					if #l:pids() == 0 then
						break
					end
					task.wait(0.05)
				end
				local after = fixture.exec(
					l.repo,
					znBin,
					{ "app", "--repo", l.repo, "--idle-exit", "20", "--tick-every", "0.3" },
					{ env = ownerEnv }
				)
				t.expect(after.code).toBe(0)
				local afterUrl = string.match(after.stdout, "^(http://127%.0%.0%.1:%d+/)\n$") :: string
				t.expect(postCheck(l, afterUrl, tok3)).toBe(401)
			end)
		end
	)

	it(
		"exercises the unseamed default-dir (!named) path in an isolated fixture repo and ignores bogus --repo",
		function()
			live.with("f0482-owner-default-dir", { noDirEnv = true }, function(l)
				local markers, own = readAgentVars(l.root)
				seedFixtureRepo(l)
				local logFile = `{l.base}/opened-default.log`
				local pathEnv = makeOpener(l, logFile)
				local defEnv = cleanOwnerEnv(markers, own, l.env, { PATH = pathEnv })
				local znBin = `{l.repo}/zn`
				local cmd =
					`{shQuote(znBin)} app --owner --open --repo /nonexistent/ignored; echo "zn-exit=$?"`
				local r = fixture.exec(
					l.repo,
					"sh",
					{ "-c", 'printf "" | script -q /dev/null sh -c "$1"', "_", cmd },
					{ env = defEnv }
				)
				local combined = r.stdout .. r.stderr
				t.expect(tonumber(string.match(combined, "zn%-exit=(%d+)")) or r.code).toBe(0)
				local baseUrl, outTok = string.match(combined, "(http://127%.0%.0%.1:%d+/)#t=([0-9a-f]+)")
				t.expect(baseUrl ~= nil).toBe(true)
				t.expect(outTok ~= nil and #(outTok :: string) == 64).toBe(true)
				local opened = fs.readFile(logFile)
				local tok = string.match(opened, "#t=([0-9a-f]+)\n$") :: string
				t.expect(tok).toBe(outTok :: string)
				t.expect(postCheck(l, baseUrl :: string, tok)).toBe(400)
			end)
		end
	)
end)
