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

local function arm(dir: string, time: string, args: { string }): process.ExecResult
	local argv = { "run", "--time", time, "--", "bash", "-c", body(), "_" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec(ZN, argv, { cwd = dir })
end

local function calls(dir: string): string
	return if fs.isFile(`{dir}/calls`) then fs.readFile(`{dir}/calls`) else ""
end

return t.spec("c0585 AC4 the approval monitor arm ends by its deadline", function(it)
	it("the first arm's deadline is now + 129600, and the arm names it first", function()
		local expr = string.match(command(), '\' _ ("%$%(%(.-%)%)") <id1>')
		t.assert(expr ~= nil, "the arm passes no deadline expression before <id1>")
		local before = os.time()
		local r = process.exec("bash", { "-c", `printf %s {expr}` })
		t.expect(r.code).toBe(0)
		local dl = tonumber(r.stdout)
		t.assert(dl ~= nil, `the deadline expression printed {r.stdout} {r.stderr}`)
		t.expect((dl :: number) >= before + 129600 and (dl :: number) <= os.time() + 129600).toBe(true)

		local dir = fresh("names")
		local deadline = tostring(os.time() - 1)
		local past = arm(dir, "30", { deadline, "c0010" })
		t.expect(string.match(past.stdout, "^[^\n]*") :: string).toBe(`approval monitor: until {deadline}`)
	end)

	it("exits 3 at once, before any poll, when the deadline has passed", function()
		local dir = fresh("past")
		fs.writeFile(`{dir}/approved/c0010`, "")
		local r = arm(dir, "30", { tostring(os.time() - 1), "c0010" })
		t.expect(r.code).toBe(3)
		t.expect(calls(dir)).toBe("")
	end)

	it("exits 3 when the deadline passes while an id is still unapproved, before the arm's --time", function()
		local dir = fresh("expires")
		fs.writeFile(`{dir}/approved/c0010`, "")
		local started = os.time()
		local r = arm(dir, "30", { tostring(os.time() + 2), "c0010", "c0020" })
		t.expect(r.code).toBe(3)
		t.expect(os.time() - started < 20).toBe(true)
		t.assert(string.find(calls(dir), "approve c0020 --check", 1, true) ~= nil, calls(dir))
	end)

	it("exits 0 once every id passes, and never approves anything itself", function()
		local dir = fresh("approved")
		fs.writeFile(`{dir}/approved/c0010`, "")
		fs.writeFile(`{dir}/approved/c0020`, "")
		local r = arm(dir, "30", { tostring(os.time() + 129600), "c0010", "c0020" })
		t.expect(r.code).toBe(0)
		for line in string.gmatch(calls(dir), "[^\n]+") do
			t.assert(string.match(line, "^approve c00%d0 %-%-check$") ~= nil, `unexpected ./zn call: {line}`)
		end
	end)

	it("exits 124 when the arm's --time ends before the deadline (the re-arm case)", function()
		local dir = fresh("rearm")
		local r = arm(dir, "2", { tostring(os.time() + 129600), "c0010" })
		t.expect(r.code).toBe(124)
	end)

	it("exits 2 with no deadline, a deadline that is not a whole number, or no ids", function()
		local dir = fresh("usage")
		t.expect(arm(dir, "30", {}).code).toBe(2)
		t.expect(arm(dir, "30", { "soon", "c0010" }).code).toBe(2)
		t.expect(arm(dir, "30", { "c0010" }).code).toBe(2)
		t.expect(arm(dir, "30", { tostring(os.time() + 129600) }).code).toBe(2)
		t.expect(calls(dir)).toBe("")
	end)
end)
