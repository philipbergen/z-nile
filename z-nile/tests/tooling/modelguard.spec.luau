--!strict
-- c0479: modelguard exempts done. done is not a guarded command: it is omitted from
-- modelguard.ACTIVITY and modelguard.check errors if called with command = "done".
-- AGENTS.md and zz-rules exclude done from the guarded command list.
-- Runtime cmd.done in main.luau executes without model verification under any interactive agy session.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local modelguard = require("@znile/engine/modelguard")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local G: any = modelguard

local NEXT = "issue 1 fixture\nraft 1 fixture\n"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "RC1: fixture" true\nfinish\n'
local SPEC = "--!strict\nreturn {}\n"
local CONV = "0c047900-0000-4000-8000-000000000001"

local AGY = [[
[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-xhigh" }
ultra = { model = "gemini-4-carbon-high" }
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
]]

local function write(dir: string, path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{path}`, text)
end

local function ok(f: trackerfix.Fixture, cwd: string, args: { string }, env: { [string]: string }?): string
	local r = trackerfix.tr(f, cwd, args, env)
	if not r.ok then
		error(`zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return r.stdout
end

local function agy(f: trackerfix.Fixture, model: string?): { [string]: string }
	local dir = `{f.base}/agy-data`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	fs.writeDir(logs)
	if fs.isFile(`{logs}/transcript.jsonl`) then
		fs.removeFile(`{logs}/transcript.jsonl`)
	end
	if model then
		fs.writeFile(
			`{logs}/transcript.jsonl`,
			`\{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2}\n`
		)
	end
	return { ANTIGRAVITY_CONVERSATION_ID = CONV, ANTIGRAVITY_APP_DATA_DIR = dir }
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("modelguard exempts done", function(it)
	it("omits done from modelguard.ACTIVITY", function()
		t.expect(G.ACTIVITY["done"]).toBe(nil)
		t.expect(G.ACTIVITY.done).toBe(nil)
	end)

	it("errors if modelguard.check is called with command = 'done'", function()
		local f = {
			command = "done",
			id = "R0163",
			raft = "R0163",
			cli = "agy",
			dispatched = false,
			session = "gemini-3.8-flash-high",
			expected = "gemini-4-hydrogen-high",
		}
		t.expect(function()
			G.check(f)
		end).toThrow("done is not a guarded command")
	end)

	it("AGENTS.md and zz-rules exclude done from guarded interactive agy commands", function()
		local top = string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", "")
		local agents = fs.readFile(`{top}/AGENTS.md`)
		local rules = fs.readFile(`{top}/z-nile/skills/zz-rules/SKILL.md`)

		local agentsNeedle =
			"`./zn status <id> preparing`, `status <id> prepared`, `commit` and `finish` refuse an agy session whose transcript's model is not the one the activity they record needs, and print the dispatch line to run instead. That guard is a check of the environment, not a lock:"
		local rulesNeedle =
			"`modelguard` makes `status <id> preparing`, `status <id> prepared`, `commit` and `finish` refuse an interactive agy session whose transcript's model is not the one the activity they record needs, or whose transcript cannot be read"

		t.expect(has(agents, agentsNeedle)).toBe(true)
		t.expect(has(rules, rulesNeedle)).toBe(true)

		t.expect(has(agents, "`commit`, `finish` and `done`")).toBe(false)
		t.expect(has(rules, "`commit`, `finish` and `done`")).toBe(false)
	end)

	it("cmd.done runs without model verification under any interactive agy session", function()
		local f = trackerfix.new("c0479-done-exempt", { [".trackers/next"] = NEXT, [".models.toml"] = AGY })
		fixture.git(f.main, { "remote", "remove", "origin" })
		local issue = string.match(
			ok(f, f.main, { "new", "issue", "f", "done-exempt", "--project", "pickman" }),
			"(f%d%d%d%d)"
		) :: string
		local raft = string.match(
			ok(f, f.main, { "new", "raft", "feature", "done-exempt", issue, "--project", "pickman" }),
			"(R%d%d%d%d)"
		) :: string
		local root = ".trackers/pickman"
		local function ready(d: string, risk: string?)
			local text = string.gsub(fs.readFile(`{f.main}/{d}`), "design: draft", "design: ready")
			if risk then
				text = if string.find(text, "\nrisk: ", 1, true)
					then (string.gsub(text, "\nrisk: %a+", `\nrisk: {risk}`))
					else (string.gsub(text, "\ndesign: ready\n", `\ndesign: ready\nrisk: {risk}\n`))
			end
			fs.writeFile(`{f.main}/{d}`, text)
		end
		ready(`{root}/issues/{issue}/{issue}.md`, "normal")
		ready(`{root}/rafts/{raft}/{raft}.md`, nil)
		write(f.main, `{root}/issues/{issue}/acceptance/layered.spec.luau`, SPEC)
		write(f.main, `{root}/issues/{issue}/check.sh`, CHECK)
		write(f.main, `{root}/rafts/{raft}/check.sh`, CHECK)
		require("@tests/lib/seal").prep(f.main)
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "prep" })
		ok(f, f.main, { "start", raft })
		fixture.git(f.main, { "update-ref", "refs/remotes/origin/main", "HEAD" })

		local plain = trackerfix.tr(f, f.main, { "done", raft })
		t.expect(plain.ok).toBe(false)
		t.expect(has(plain.stderr, "run the final review first")).toBe(true)

		local agyOther = trackerfix.tr(f, f.main, { "done", raft }, agy(f, "gemini-3.8-flash-high"))
		t.expect(agyOther.stderr).toBe(plain.stderr)

		local agyNoTranscript = trackerfix.tr(f, f.main, { "done", raft }, agy(f, nil))
		t.expect(agyNoTranscript.stderr).toBe(plain.stderr)

		local agyUnsetDir = trackerfix.tr(f, f.main, { "done", raft }, { ANTIGRAVITY_CONVERSATION_ID = CONV })
		t.expect(agyUnsetDir.stderr).toBe(plain.stderr)

		local agyClash = trackerfix.tr(f, f.main, { "done", raft }, {
			ANTIGRAVITY_CONVERSATION_ID = CONV,
			ANTIGRAVITY_APP_DATA_DIR = f.base .. "/agy-data",
			CLAUDE_CODE_SESSION_ID = "c1",
		})
		t.expect(agyClash.stderr).toBe(plain.stderr)

		for _, err in
			{ plain.stderr, agyOther.stderr, agyNoTranscript.stderr, agyUnsetDir.stderr, agyClash.stderr }
		do
			t.expect(has(err, "this agy session runs")).toBe(false)
			t.expect(has(err, "model guard")).toBe(false)
			t.expect(has(err, "transcript.jsonl")).toBe(false)
			t.expect(has(err, "not a guarded command")).toBe(false)
			t.expect(has(err, "are both set")).toBe(false)
		end
	end)
end)
