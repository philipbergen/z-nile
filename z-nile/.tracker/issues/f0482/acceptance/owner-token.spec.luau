--!strict
-- f0482 AC1: ./zn app --owner enforces stdin+stdout TTY and agentenv markers/OWN with exit 2,
-- issues and rotates an in-memory 32-byte secret opened as #t=<token>, clears it on non-checkout
-- --page swap or daemon exit, and keeps plain ./zn app unprivileged.
local agentenv = require("@znile/engine/agentenv")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")

local function cleanOwnerEnv(
	baseEnv: { [string]: string },
	extra: { [string]: string }?
): { [string]: string }
	local env = table.clone(baseEnv)
	for _, k in agentenv.MARKERS do
		env[k] = ""
	end
	for _, k in agentenv.OWN do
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

local function makeOpener(l: live.Live, logFile: string): string
	local bin = `{l.base}/fakebin`
	fs.writeDir(bin)
	for _, name in { "open", "xdg-open" } do
		fs.writeFile(`{bin}/{name}`, `#!/bin/sh\nprintf '%s\\n' "$1" >> "{logFile}"\n`)
		process.exec("chmod", { "+x", `{bin}/{name}` })
	end
	return `{bin}:{process.env.PATH or "/usr/bin:/bin"}`
end

-- Run `./zn app --owner ...` in a pseudo-terminal, printing `zn-exit=<code>` to capture exact Go exit status
-- across BSD/macOS and GNU `script`.
local function runPtyApp(
	l: live.Live,
	args: { string },
	env: { [string]: string },
	extraShell: string?
): (number, string)
	local quoted = {}
	table.insert(quoted, string.format("%q", `{l.root}/zn`))
	table.insert(quoted, "app")
	table.insert(quoted, "--idle-exit")
	table.insert(quoted, "20")
	table.insert(quoted, "--tick-every")
	table.insert(quoted, "0.3")
	for _, a in args do
		table.insert(quoted, string.format("%q", a))
	end
	local cmd = table.concat(quoted, " ") .. (extraShell or "")
	local inner = `{cmd}; echo "zn-exit=$?"`
	local r = fixture.exec(
		l.repo,
		"sh",
		{ "-c", `printf '' | script -q /dev/null sh -c {string.format("%q", inner)}` },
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
		`X-ZN-Owner: {token}`,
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
			local logFile = `{l.base}/opened-guards.log`
			local pathEnv = makeOpener(l, logFile)
			local baseEnv = cleanOwnerEnv(l.env, { PATH = pathEnv })

			-- 1. Non-TTY stdin (direct exec under fixture has piped stdin & stdout)
			local noTty = fixture.exec(
				l.repo,
				`{l.root}/zn`,
				{ "app", "--owner", "--idle-exit", "20", "--tick-every", "0.3" },
				{ env = baseEnv }
			)
			t.expect(noTty.code).toBe(2)
			t.expect(fs.isFile(logFile)).toBe(false)

			-- 2. TTY stdin but piped stdout inside PTY
			local pipedOutCode, pipedOut = runPtyApp(l, { "--owner" }, baseEnv, " | cat")
			t.expect(pipedOutCode).toBe(2)
			t.expect(string.find(pipedOut, "terminal", 1, true) ~= nil).toBe(true)
			t.expect(fs.isFile(logFile)).toBe(false)

			-- 3. Valid PTY, but every single agentenv.MARKERS and agentenv.OWN variable is refused with exit 2
			local allVars: { string } = {}
			for _, k in agentenv.MARKERS do
				table.insert(allVars, k)
			end
			for _, k in agentenv.OWN do
				table.insert(allVars, k)
			end
			for _, v in allVars do
				local markedEnv = cleanOwnerEnv(l.env, { PATH = pathEnv, [v] = "1" })
				local mCode, mOut = runPtyApp(l, { "--owner" }, markedEnv)
				t.expect(`{v}:{mCode}`).toBe(`{v}:2`)
				t.expect(string.find(mOut, v, 1, true) ~= nil).toBe(true)
			end
			t.expect(fs.isFile(logFile)).toBe(false)
		end)
	end)

	it(
		"opens #t=<64-hex> via opener, supersedes older tokens, clears on non-checkout --page and exit, leaves plain app read-only",
		function()
			live.with("f0482-owner-token", nil, function(l)
				local logFile = `{l.base}/opened-owner.log`
				local pathEnv = makeOpener(l, logFile)
				local ownerEnv = cleanOwnerEnv(l.env, { PATH = pathEnv })

				-- 1. First --owner opens browser with #t=<64-hex> and keeps stdout token-free
				local c1, out1 = runPtyApp(l, { "--owner" }, ownerEnv)
				t.expect(c1).toBe(0)
				local baseUrl = string.match(out1, "(http://127%.0%.0%.1:%d+/)") :: string
				t.expect(baseUrl ~= nil).toBe(true)
				t.expect(string.find(out1, "#t=", 1, true) == nil).toBe(true)

				local opened1 = fs.readFile(logFile)
				local tok1 = string.match(opened1, "http://127%.0%.0%.1:%d+/#t=([0-9a-f]+)\n$") :: string
				t.expect(tok1 ~= nil).toBe(true)
				t.expect(#(tok1 :: string)).toBe(64)
				-- Passes auth gate (invalid payload -> 400 rather than 401)
				t.expect(postCheck(l, baseUrl, tok1)).toBe(400)

				-- 2. Plain ./zn app stays unprivileged, opens no URL, leaves active session intact
				local plain = fixture.exec(
					l.repo,
					`{l.root}/zn`,
					{ "app", "--idle-exit", "20", "--tick-every", "0.3" },
					{ env = ownerEnv }
				)
				t.expect(plain.code).toBe(0)
				t.expect(string.find(plain.stdout, "#t=", 1, true) == nil).toBe(true)
				t.expect(fs.readFile(logFile)).toBe(opened1)
				t.expect(postCheck(l, baseUrl, tok1)).toBe(400)

				-- 3. Second --owner rotates secret and immediately supersedes tok1
				local c2, _ = runPtyApp(l, { "--owner" }, ownerEnv)
				t.expect(c2).toBe(0)
				local lines = {}
				for line in string.gmatch(fs.readFile(logFile), "[^\n]+") do
					table.insert(lines, line)
				end
				t.expect(#lines).toBe(2)
				local tok2 = string.match(lines[2], "#t=([0-9a-f]+)$") :: string
				t.expect(tok2 ~= nil and #tok2 == 64).toBe(true)
				t.expect(tok2 ~= tok1).toBe(true)
				t.expect(postCheck(l, baseUrl, tok2)).toBe(400)
				t.expect(postCheck(l, baseUrl, tok1)).toBe(401)

				-- 4. Custom non-checkout --page refused with --owner (exit 2) and clears token on plain app --page swap
				local customDir = `{l.base}/custom-page/z-nile/app`
				fs.writeDir(`{l.base}/custom-page`)
				fs.writeDir(`{l.base}/custom-page/z-nile`)
				fs.writeDir(customDir)
				fs.writeFile(`{customDir}/index.html`, "<p>custom</p>")
				fs.writeFile(`{customDir}/live.js`, "var x;")

				local refuseCustom, _ = runPtyApp(l, { "--owner", `--page={customDir}/index.html` }, ownerEnv)
				t.expect(refuseCustom).toBe(2)
				t.expect(postCheck(l, baseUrl, tok2)).toBe(400)

				local swap = fixture.exec(
					l.repo,
					`{l.root}/zn`,
					{ "app", "--idle-exit", "20", "--tick-every", "0.3", `--page={customDir}/index.html` },
					{ env = ownerEnv }
				)
				t.expect(swap.code).toBe(0)
				t.expect(postCheck(l, baseUrl, tok2)).toBe(401)

				-- 5. Rotate again, verify no token persisted on disk in state dir, shutdown clears in-memory secret
				local c3, _ = runPtyApp(l, { "--owner" }, ownerEnv)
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
					`{l.root}/zn`,
					{ "app", "--idle-exit", "20", "--tick-every", "0.3" },
					{ env = ownerEnv }
				)
				t.expect(after.code).toBe(0)
				local afterUrl = string.match(after.stdout, "^(http://127%.0%.0%.1:%d+/)\n$") :: string
				t.expect(postCheck(l, afterUrl, tok3)).toBe(401)
			end)
		end
	)
end)
