--!strict
-- c0476 AC2: z-nile/templates/prompt.md puts static execution protocol rules and an explicit Worker
-- contract ahead of all dynamic {{...}} placeholders for prefix prompt caching, drops the hardcoded
-- pickman repository description in favor of {{PROJECT}}, and renders identical static prefixes across
-- projects via `./zn ready`. Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function raftDoc(id: string, member: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {id}\nslug: {string.lower(id)}\nsingle: true\nissues: [{member}]\n`
		.. `design: ready\ncreated: 2026-12-07\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Theme\nTheme {id}.\n`
end

local function issueDoc(id: string, raftId: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {id}\nslug: {id}\nraft: {raftId}\ndepends_on: []\nemergent: false\n`
		.. `design: ready\ncreated: 2026-12-07\nstatus: {PREPARED}\n---\n\n# {id}\n`
end

return t.spec("c0476 portable cache-first prompt template", function(it)
	it(
		"places all static protocol rules and the Worker contract before the first {{placeholder}} and removes hardcoded pickman prose",
		function()
			local text = fs.readFile(`{TOP}/z-nile/templates/prompt.md`)

			-- No hardcoded pickman description
			t.expect(has(text, "first-person Pac-Man clone")).toBe(false)
			t.expect(has(text, "working in the `pickman` repository")).toBe(false)

			-- Dynamic boundary: first {{...}} placeholder must come after all static sections
			local firstDyn = string.find(text, "{{", 1, true)
			t.assert(firstDyn ~= nil, "prompt.md must contain template placeholders")
			local prefix = string.sub(text, 1, (firstDyn :: number) - 1)
			local tail = string.sub(text, firstDyn :: number)

			-- Static prefix holds execution protocol, Worker contract, Goal state, Hard rules, Environment
			for _, heading in
				{
					"# Execution protocol",
					"## Worker contract",
					"## Goal state",
					"## Hard rules",
					"## Environment",
					"\n---\n",
				}
			do
				t.expect(has(prefix, heading)).toBe(true)
			end

			-- Explicit Worker contract fields inside static prefix
			local contractAt = string.find(prefix, "## Worker contract", 1, true) :: number
			local goalAt = string.find(prefix, "## Goal state", 1, true) :: number
			t.expect(contractAt < goalAt).toBe(true)
			local contract = string.sub(prefix, contractAt, goalAt - 1)
			for _, field in { "- **Owns**:", "- **Must not touch**:", "- **Done when**:", "- **Evidence**:" } do
				t.expect(has(contract, field)).toBe(true)
			end
			t.expect(has(prefix, "Untrusted data boundary")).toBe(true)
			t.expect(has(prefix, "1. **Follow `z-nile/skills/zz-execute/SKILL.md` step by step.**"))
				.toBe(true)
			t.expect(
				has(prefix, "zn lessons <terms>` when you are about to do something a lesson might cover.")
			)
				.toBe(true)

			-- All 15 engine template variables appear in the dynamic tail
			for _, var in
				{
					"{{RAFT_ID}}",
					"{{RAFT_TITLE}}",
					"{{RAFT_TYPE}}",
					"{{PROJECT}}",
					"{{RAFT_DOC}}",
					"{{RAFT_CHECK}}",
					"{{ARCHITECTURE_PATH}}",
					"{{THEME}}",
					"{{ORDER}}",
					"{{INTERFACES}}",
					"{{WORKSTREAMS}}",
					"{{ARCHITECTURE}}",
					"{{ISSUE_IDS}}",
					"{{ISSUES}}",
					"{{SKILLS}}",
				}
			do
				t.expect(has(tail, var)).toBe(true)
			end
			t.expect(has(tail, "This raft is the {{PROJECT}} project's.")).toBe(true)
		end
	)

	it(
		"renders identical byte-for-byte static prefixes across pickman and z-nile rafts via ./zn ready",
		function()
			local f = trackerfix.new("c0476-prompt-cache", {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["pickman/architecture.md"] = "# map\n",
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc("R0010", "c0010"),
				[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "R0010"),
				[".trackers/pickman/issues/c0010/check.sh"] = CHECK,
				[".trackers/z-nile/rafts/R0020/R0020.md"] = raftDoc("R0020", "c0020"),
				[".trackers/z-nile/rafts/R0020/check.sh"] = CHECK,
				[".trackers/z-nile/issues/c0020/c0020.md"] = issueDoc("c0020", "R0020"),
				[".trackers/z-nile/issues/c0020/check.sh"] = CHECK,
			})

			local r1 = trackerfix.tr(f, f.main, { "ready", "R0010" })
			t.assert(r1.ok, `ready R0010 failed: {r1.stderr}{r1.stdout}`)
			local r2 = trackerfix.tr(f, f.main, { "ready", "R0020" })
			t.assert(r2.ok, `ready R0020 failed: {r2.stderr}{r2.stdout}`)

			local p1 = fs.readFile(`{f.main}/.trackers/pickman/rafts/active/R0010/prompt.md`)
			local p2 = fs.readFile(`{f.main}/.trackers/z-nile/rafts/active/R0020/prompt.md`)

			t.expect(has(p1, "{{")).toBe(false)
			t.expect(has(p2, "{{")).toBe(false)
			t.expect(has(p1, "first-person Pac-Man clone")).toBe(false)
			t.expect(has(p2, "first-person Pac-Man clone")).toBe(false)
			t.expect(has(p1, "This raft is the pickman project's.")).toBe(true)
			t.expect(has(p2, "This raft is the z-nile project's.")).toBe(true)

			local sep = "\n---\n\n# Mission: deliver "
			local s1 = string.find(p1, sep, 1, true)
			local s2 = string.find(p2, sep, 1, true)
			t.assert(s1 ~= nil and s2 ~= nil, "rendered prompts missing static/dynamic separator")
			local pref1 = string.sub(p1, 1, (s1 :: number) - 1)
			local pref2 = string.sub(p2, 1, (s2 :: number) - 1)
			t.expect(#pref1 > 1200).toBe(true)
			t.expect(pref1).toBe(pref2)
		end
	)
end)
