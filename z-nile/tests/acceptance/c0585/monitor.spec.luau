--!strict
-- c0585 AC4: the approval monitor's arm, taken as written from z-nile/skills/zz-rules/SKILL.md
-- (## Approval monitor on wait), runs through `./zn run` and ends by its deadline: exit 3 once the deadline it was
-- given has passed (before any poll when it already has), 0 once every id passes, 124 when the arm's own `--time`
-- ends first (the re-arm case), and 2 for a missing or non-numeric deadline or no ids. Its first-arm deadline
-- expression gives now + 129600, and its first output line names the deadline a re-arm reuses.
-- The fixture is a repository under .cache/c0585-monitor with a stand-in `./zn` (logs its calls; `approve <id>
-- --check` passes when `approved/<id>` exists) and no origin, so `git fetch` fails quietly. `sleep 20` is run as
-- `sleep 1`, as c0560's spec does; no case waits more than a few seconds.
-- Requires only @tests/lib/* and @lune/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local ZN = `{TOP}/zn`
local BASE = `{trim(process.exec("pwd", { "-P" }).stdout)}/.cache/c0585-monitor`

local STANDIN = [[#!/bin/sh
echo "$*" >> calls
if [ "$1" = approve ] && [ "$3" = --check ] && [ -f "approved/$2" ]; then exit 0; fi
exit 1
]]

local function command(): string
	local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
	local start = string.find(rules, "\n## Approval monitor on wait\n", 1, true)
	t.assert(start ~= nil, "missing heading: ## Approval monitor on wait")
	local after = (start :: number) + #"\n## Approval monitor on wait\n"
	local nxt = string.find(rules, "\n## ", after, true)
	local sec = string.sub(rules, after, if nxt then nxt - 1 else #rules)
	local cmd = string.match(sec, "```bash\n(.-)\n```")
	t.assert(cmd ~= nil, "missing fenced bash command in ## Approval monitor on wait")
	return trim(cmd :: string)
end

local function isInline(): boolean
	return string.match(command(), "bash %-c '(.-)'") ~= nil
end

local function body(): string
	local b = string.match(command(), "bash %-c '(.-)'")
	t.assert(b ~= nil, "cannot extract the bash -c body")
	t.assert(string.find(b :: string, "sleep 20", 1, true) ~= nil, "the arm must sleep 20 between polls")
	return (string.gsub(b :: string, "sleep 20", "sleep 1", 1))
end

local function fresh(name: string): string
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	local init = process.exec("git", { "init", "-q", "-b", "main" }, { cwd = dir })
	t.assert(init.ok, `git init failed: {init.stderr}`)
	fixture.git(dir, { "config", "user.name", "c0585" })
	fixture.git(dir, { "config", "user.email", "c0585@example.invalid" })
	fixture.git(dir, { "commit", "-q", "--allow-empty", "-m", "seed" })
	fs.writeFile(`{dir}/zn`, STANDIN)
	fixture.exec(dir, "chmod", { "+x", "zn" })
	fs.writeDir(`{dir}/approved`)
	return dir
end

local function issueDoc(id: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Fixture {id}`,
		`slug: fixture-{id}`,
		"raft:",
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"risk: normal",
		"created: 2026-12-08",
		"idea: challenged",
		"status: prepared-quiet-copper-falcon",
		"---",
		"",
		`# {id}: Fixture`,
		"",
		"## Problem",
		`- Fixture problem for {id}.`,
		"",
		"## Solution",
		`- Fixture solution for {id}.`,
		"",
		"## Design",
		`- Fixture design for {id}.`,
		"",
		"## Acceptance criteria",
		"### Checked",
		`- AC1: {id} works`,
		"",
		"## Test plan",
		"Mutants: mutants.md",
		"",
	}, "\n")
end

local REAL_GIT = trim(process.exec("sh", { "-c", "command -v git" }).stdout)

local function freshWait(name: string, approved: { [string]: boolean }): string
	local dir = fresh(name)
	fs.writeDir(`{dir}/z-nile`)
	fs.writeFile(`{dir}/z-nile/projects.toml`, fs.readFile(`{TOP}/z-nile/projects.toml`))
	fs.writeDir(`{dir}/.trackers`)
	fs.writeFile(`{dir}/.trackers/next`, "issue 50 seed-word\nraft 10 seed-raft\n")
	for _, id in { "c0010", "c0020" } do
		fs.writeDir(`{dir}/.trackers/z-nile/issues/{id}`)
		fs.writeFile(`{dir}/.trackers/z-nile/issues/{id}/{id}.md`, issueDoc(id))
		fs.writeFile(
			`{dir}/.trackers/z-nile/issues/{id}/check.sh`,
			'#!/usr/bin/env bash\ncheck "AC1: ok" true\nfinish\n'
		)
	end
	seal.stamp(dir, "owner")
	for _, id in { "c0010", "c0020" } do
		if not approved[id] then
			local app = `{dir}/.trackers/z-nile/issues/{id}/approval.md`
			if fs.isFile(app) then
				fs.removeFile(app)
			end
		end
	end
	fs.writeDir(`{dir}/bin`)
	fs.writeFile(
		`{dir}/bin/git`,
		`#!/bin/sh\nif [ "$1" = fetch ]; then echo "$*" >> "{dir}/git-fetches"; fi\nexec "{REAL_GIT}" "$@"\n`
	)
	fixture.exec(dir, "chmod", { "+x", "bin/git" })
	fixture.git(dir, { "add", "-A" })
	fixture.git(dir, { "commit", "-q", "-m", "tracker: seed" })
	return dir
end

-- c0524/c0721: invoke the compiled Go zn binary directly (without ZN_LAUNCHER_TOP) so approve --wait
-- inspects the fixture repository at dir instead of the launcher's checkout.
local function znBin(): string
	for _, name in { "ZN_GO_BIN", "ZN_PREBUILT_ZN" } do
		local v = process.env[name]
		if v ~= nil and v ~= "" then
			return v
		end
	end
	local bin = `{TOP}/.cache/bin/zn`
	if not fs.isFile(bin) then
		process.exec("bash", { `{TOP}/zn`, "version" }, { cwd = TOP })
	end
	return bin
end

local function runWait(dir: string, time: string, args: { string }): process.ExecResult
	local bin = znBin()
	local argv = { "run", "--time", time, "--", bin, "approve", "--wait" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec(
		bin,
		argv,
		{ cwd = dir, env = { PATH = `{dir}/bin:{process.env.PATH}`, ZN_LAUNCHER_TOP = "" } }
	)
end

local function arm(dir: string, time: string, args: { string }): process.ExecResult
	if isInline() then
		local argv = { "run", "--time", time, "--", "bash", "-c", body(), "_" }
		for _, a in args do
			table.insert(argv, a)
		end
		return process.exec(ZN, argv, { cwd = dir })
	end
	local waitArgs: { string } = {}
	if #args >= 1 then
		table.insert(waitArgs, "--until")
		table.insert(waitArgs, args[1])
		for i = 2, #args do
			table.insert(waitArgs, args[i])
		end
	end
	return runWait(dir, time, waitArgs)
end

local function calls(dir: string): string
	return if fs.isFile(`{dir}/calls`) then fs.readFile(`{dir}/calls`) else ""
end

local function fetches(dir: string): string
	return if fs.isFile(`{dir}/git-fetches`) then fs.readFile(`{dir}/git-fetches`) else ""
end

return t.spec("c0585 AC4 the approval monitor arm ends by its deadline", function(it)
	it("the first arm's deadline is now + 129600, and the arm names it first", function()
		local inline = isInline()
		local expr = if inline
			then string.match(command(), '\' _ ("%$%(%(.-%)%)") <id1>')
			else string.match(command(), '--until ("%$%(%(.-%)%)") <id1>')
		t.assert(expr ~= nil, "the arm passes no deadline expression before <id1>")
		local before = os.time()
		local r = process.exec("bash", { "-c", `printf %s {expr}` })
		t.expect(r.code).toBe(0)
		local dl = tonumber(r.stdout)
		t.assert(dl ~= nil, `the deadline expression printed {r.stdout} {r.stderr}`)
		t.expect((dl :: number) >= before + 129600 and (dl :: number) <= os.time() + 129600).toBe(true)

		local dir = if inline then fresh("names") else freshWait("names", {})
		local deadline = tostring(os.time() - 1)
		local past = arm(dir, "30", { deadline, "c0010" })
		t.expect(string.match(past.stdout, "^[^\n]*") :: string).toBe(`approval monitor: until {deadline}`)
	end)

	it("exits 3 at once, before any poll, when the deadline has passed", function()
		if isInline() then
			local dir = fresh("past")
			fs.writeFile(`{dir}/approved/c0010`, "")
			local r = arm(dir, "30", { tostring(os.time() - 1), "c0010" })
			t.expect(r.code).toBe(3)
			t.expect(calls(dir)).toBe("")
		else
			local dir = freshWait("past", { c0010 = true })
			local r = arm(dir, "30", { tostring(os.time() - 1), "c0010" })
			t.expect(r.code).toBe(3)
			t.expect(fetches(dir)).toBe("")
		end
	end)

	it("exits 3 when the deadline passes while an id is still unapproved, before the arm's --time", function()
		if isInline() then
			local dir = fresh("expires")
			fs.writeFile(`{dir}/approved/c0010`, "")
			local started = os.time()
			local r = arm(dir, "30", { tostring(os.time() + 2), "c0010", "c0020" })
			t.expect(r.code).toBe(3)
			t.expect(os.time() - started < 20).toBe(true)
			t.assert(string.find(calls(dir), "approve c0020 --check", 1, true) ~= nil, calls(dir))
		else
			local dir = freshWait("expires", { c0010 = true })
			local started = os.time()
			local r = arm(dir, "30", { tostring(os.time() + 2), "c0010", "c0020" })
			t.expect(r.code).toBe(3)
			t.expect(os.time() - started < 20).toBe(true)
		end
	end)

	it("exits 0 once every id passes, and never approves anything itself", function()
		if isInline() then
			local dir = fresh("approved")
			fs.writeFile(`{dir}/approved/c0010`, "")
			fs.writeFile(`{dir}/approved/c0020`, "")
			local r = arm(dir, "30", { tostring(os.time() + 129600), "c0010", "c0020" })
			t.expect(r.code).toBe(0)
			for line in string.gmatch(calls(dir), "[^\n]+") do
				t.assert(
					string.match(line, "^approve c00%d0 %-%-check$") ~= nil,
					`unexpected ./zn call: {line}`
				)
			end
		else
			local dir = freshWait("approved", { c0010 = true, c0020 = true })
			local app1 = fs.readFile(`{dir}/.trackers/z-nile/issues/c0010/approval.md`)
			local app2 = fs.readFile(`{dir}/.trackers/z-nile/issues/c0020/approval.md`)
			local r = arm(dir, "30", { tostring(os.time() + 129600), "c0010", "c0020" })
			t.expect(r.code).toBe(0)
			t.expect(fs.readFile(`{dir}/.trackers/z-nile/issues/c0010/approval.md`)).toBe(app1)
			t.expect(fs.readFile(`{dir}/.trackers/z-nile/issues/c0020/approval.md`)).toBe(app2)
			t.expect(fixture.git(dir, { "status", "--short" })).toBe("")
		end
	end)

	it("exits 124 when the arm's --time ends before the deadline (the re-arm case)", function()
		local dir = if isInline() then fresh("rearm") else freshWait("rearm", {})
		local r = arm(dir, "2", { tostring(os.time() + 129600), "c0010" })
		t.expect(r.code).toBe(124)
	end)

	it("exits 2 with no deadline, a deadline that is not a whole number, or no ids", function()
		if isInline() then
			local dir = fresh("usage")
			t.expect(arm(dir, "30", {}).code).toBe(2)
			t.expect(arm(dir, "30", { "soon", "c0010" }).code).toBe(2)
			t.expect(arm(dir, "30", { "c0010" }).code).toBe(2)
			t.expect(arm(dir, "30", { tostring(os.time() + 129600) }).code).toBe(2)
			t.expect(calls(dir)).toBe("")
		else
			local dir = freshWait("usage", {})
			t.expect(runWait(dir, "30", {}).code).toBe(2)
			t.expect(runWait(dir, "30", { "--until", "soon", "c0010" }).code).toBe(2)
			t.expect(runWait(dir, "30", { "c0010" }).code).toBe(2)
			t.expect(runWait(dir, "30", { "--until", tostring(os.time() + 129600) }).code).toBe(2)
			t.expect(fetches(dir)).toBe("")
		end
	end)
end)
