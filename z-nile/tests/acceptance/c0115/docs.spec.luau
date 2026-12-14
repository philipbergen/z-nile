--!strict
-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
-- c0115 AC8: the renamed skills say what they now hold: z-code launches (launch-raft) and hands off to zz-execute
-- (execute-raft); zz-test keeps the gate,
-- check.sh, sequestration and the guards, and pickman-test the game's tiers; zz-arch holds the tooling's rules and
-- pickman-arch the game's; z-design reads its three checklists; zz-rules states the skill folders, the links, the
-- naming rule and the `skills` command in every list a command joins; every skill's lessons paragraph names the real
-- folder; AGENTS.md and SETUP.md name the new skills and commands; `./zn`'s usage names `skills`. Reads the real tree.
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local realfs = require("@lune/fs")
local skills = require("@znile/engine/skills")
-- c0115 runs from its project's home, z-nile/ (c0120): every path this spec reads is the repository's, from its top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local function top(p: string): string
	return if string.sub(p, 1, 1) == "/" then p else `{TOP}/{p}`
end
local fs = {
	readFile = function(p: string): string
		return realfs.readFile(top(p))
	end,
	isFile = function(p: string): boolean
		return realfs.isFile(top(p))
	end,
	isDir = function(p: string): boolean
		return realfs.isDir(top(p))
	end,
	readDir = function(p: string): { string }
		return realfs.readDir(top(p))
	end,
}
local t = require("@tests/lib/t")

local function read(path: string): string
	return fs.readFile(path)
end
local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
local function at(text: string, needle: string, where: string)
	if not has(text, needle) then
		error(`{where} is missing: {needle}`, 2)
	end
end
local function section(text: string, heading: string): string
	local a = string.find(text, "\n" .. heading, 1, true)
	if not a then
		error(`no section {heading}`, 2)
	end
	local b = string.find(text, "\n## ", (a :: number) + 1, true)
	return string.sub(text, a :: number, (b or 0) - 1)
end
local Z = "z-nile/skills"
local ALL = {
	-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
	"z-idea",
	"z-design",
	"z-ready",
	-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
	"z-code",
	"z-stop",
	"zz-execute",
	"zz-review",
	"zz-rules",
	"zz-arch",
	"zz-test",
	"zz-stats",
}

return t.spec("c0115 the renamed skills say what they hold", function(it)
	-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
	it("z-code launches and hands off; zz-execute is the protocol it hands off to", function()
		local run = read(`{Z}/z-code/SKILL.md`)
		at(run, "`./zn prompt <R> --path`", "z-code")
		at(run, "run `/z-ready <R>`", "z-code")
		at(run, 'cd "$(./zn worktree <R>)"', "z-code")
		at(
			run,
			"**Hand off.** Follow the prompt as your instructions, from its first line: it names `z-nile/skills/zz-execute/SKILL.md`",
			-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
			"z-code"
		)
		local exec = read(`{Z}/zz-execute/SKILL.md`)
		at(exec, "\n## Phase 0: Claim", "zz-execute")
		at(exec, "\n## Stop conditions", "zz-execute")
		at(
			read("z-nile/templates/prompt.md"),
			"1. **Follow `z-nile/skills/zz-execute/SKILL.md` step by step.**",
			"the prompt template"
		)
	end)

	it(
		"zz-test keeps the gate, check.sh, sequestration and the guards; pickman-test the game's tiers",
		function()
			local zt = read(`{Z}/zz-test/SKILL.md`)
			for _, h in
				{
					"## Running tests",
					"## Affected selection",
					"## Acceptance checks (`check.sh`)",
					"## Speed",
					"## Specs never touch the real repository",
				}
			do
				at(zt, "\n" .. h, "zz-test")
			end
			t.expect(has(zt, "## Simulations")).toBe(false)
			t.expect(has(zt, "| `tests/scenario/`")).toBe(false)
			local pt = read("pickman/skills/pickman-test/SKILL.md")
			for _, needle in
				{
					"\n## Spec tiers",
					"| `tests/unit/<Feature>/` |",
					"| `tests/runtime/` |",
					"scripts/runtime-test",
					"Open Cloud",
					"\n## Simulations (`@tests/lib/sim`)",
					"`@tests/lib/fakeengine`",
					"in the zz-test skill",
				}
			do
				at(pt, needle, "pickman-test")
			end
		end
	)

	it("zz-arch holds the tooling's rules and checklist; pickman-arch the game's", function()
		local za = read(`{Z}/zz-arch/SKILL.md`)
		for _, needle in
			{
				"**One reader per format.**",
				"**Guards fail closed.**",
				"**Pure over texts, reads at the edge.**",
				"`@znile` names `z-nile/`",
				"## Design checklist (answer these in every tooling issue's Design section)",
			}
		do
			at(za, needle, "zz-arch")
		end
		local pa = read("pickman/skills/pickman-arch/SKILL.md")
		for _, needle in { "**Logic is pure.**", "## Design checklist", "`pickman/architecture.md`" } do
			at(pa, needle, "pickman-arch")
		end
	end)

	it("z-design reads the checklist of the issue's type", function()
		at(
			read(`{Z}/z-design/SKILL.md`),
			"First read the checklist for the issue's type, `checklists/<feature|defect|chore>.md` beside this skill",
			"z-design"
		)
	end)

	it(
		"zz-rules states the folders, the links, the naming rule and the skills command in each list",
		function()
			local zr = read(`{Z}/zz-rules/SKILL.md`)
			at(
				zr,
				"- **Skills**: z-nile's skills live in `z-nile/skills/<name>/SKILL.md`, a project's own in `<project>/skills/<name>/SKILL.md`",
				"zz-rules"
			)
			at(zr, "which `./zn skills` writes and `./zn skills --check` (in the gate) checks", "zz-rules")
			at(zr, "a project's skill is named `<project>-…`", "zz-rules")
			at(zr, "| skills | `./zn skills [--check]` |", "zz-rules command table")
			at(zr, "`skills --check` and `capture <id>` (they only read)", "zz-rules main-checkout list")
			at(zr, "`compact`, `remap` and `skills` (without `--check`) refuse", "zz-rules refusal list")
			at(zr, "- `./zn skills [--check]`\n", "zz-rules Other commands")
			-- design review 013 F3: the busy row states every move's freeze, c0115's included
			at(
				zr,
				-- c0441 override: FREEZES moved from main.luau to cmd/busy.luau
				"Each move's freeze (`FREEZES` in `z-nile/engine/cmd/busy.luau`) is on only while every path given lies inside the move's own",
				"zz-rules busy row"
			)
			at(zr, "the move's own active raft", "zz-rules busy row")
			at(
				zr,
				"A branch from before c0115 that added a file inside an old skill folder (`.claude/skills/<old>/`) gets the same conflict",
				"zz-rules Conflicts"
			)
			local usage = process.exec("bash", { `{TOP}/zn` })
			at(usage.stdout, "skills [--check]", "./zn usage")
		end
	)

	-- c0457 override: zz-rules holds the one full Lessons text; every other non-alias skill points to it
	it("every skill's lessons paragraph names the real folder", function()
		local LESSONS_POINTER =
			"Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
		local dirs = {}
		-- c0184 / c0457: walk every registered project's skills folder from the registry, skipping dot-entries and aliases
		for _, folder in skills.folders(projects.load(TOP)) do
			local names = realfs.readDir(`{TOP}/{folder.path}`)
			table.sort(names)
			for _, n in names do
				if
					string.sub(n, 1, 1) ~= "."
					and skills.MOVED[n] == nil
					and realfs.isDir(`{TOP}/{folder.path}/{n}`)
				then
					table.insert(dirs, `{folder.path}/{n}`)
				end
			end
		end
		local sawRules = false
		local n = 0
		for _, d in dirs do
			local text = read(`{d}/SKILL.md`)
			if d == `{Z}/zz-rules` then
				sawRules = true
				local s = section(text, "## Lessons")
				at(
					s,
					"writes it in `<skills folder>/<the skill the lesson improves>/lessons/<slug>.md` (the real folder:",
					d
				)
				at(s, "never through a `.claude/skills/` link, which git can't add through", d)
				at(
					s,
					"Search with `./zn lessons <terms>` when you are about to do something a lesson might cover.",
					d
				)
				t.expect(string.find(s, "--full", 1, true) == nil).toBe(true)
			else
				n += 1
				local a, b = string.find(text, "\n## Lessons\n", 1, true)
				if not a then
					error(`no section ## Lessons in {d}`, 2)
				end
				local nxt = string.find(text, "\n## ", (b :: number) + 1, true)
				local body = string.sub(text, (b :: number) + 1, if nxt then nxt - 1 else #text)
				local trimmed = (string.gsub(body, "^%s+", ""):gsub("%s+$", ""))
				t.expect(trimmed).toBe(LESSONS_POINTER)
			end
		end
		t.expect(sawRules).toBe(true)
		t.expect(n >= 25).toBe(true)
	end)

	it(
		-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
		"AGENTS.md lists every skill by its real path and starts execution with /z-code; SETUP.md too",
		function()
			local agents = read("AGENTS.md")
			-- c0476 override: 17-row skill table removed from AGENTS.md; README is the map
			local readme = read("z-nile/README.md")
			for _, n in ALL do
				at(readme, `\`{n}\``, "z-nile/README.md")
			end
			at(agents, "`z-nile/skills/`", "AGENTS.md")
			at(agents, "`<project>/skills/`", "AGENTS.md")
			-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
			at(agents, "Start execution with `/z-code <R-id>`", "AGENTS.md")
			at(agents, "`z-nile/README.md` is the map", "AGENTS.md")
			local setup = read("SETUP.md")
			-- c0436 override: z-idea and z-code are the renamed z-ticket and z-run; the old names are aliases
			at(setup, "/z-code R0010", "SETUP.md")
			at(setup, "`/z-ready` writes it", "SETUP.md")
		end
	)
end)
