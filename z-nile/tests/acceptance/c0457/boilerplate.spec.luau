--!strict
-- c0457: the `## Lessons` text and the `## Headless (under `./zn dispatch`)` section each have one full copy, in
-- zz-rules; every other non-alias skill keeps the heading with one pointer line under it. Reads the real files;
-- writes nothing. Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local RULES = "z-nile/skills/zz-rules"
local LESSONS_POINTER = "Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
local HEADLESS = "## Headless (under `./zn dispatch`)"
local HEADLESS_POINTER =
	"Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step."
local DISPATCH_STEPS = { "z-idea", "z-design", "z-raft", "z-code" }
local ALIASES: { [string]: boolean } = { ["z-run"] = true, ["z-ticket"] = true }

-- every registered project's skills folder, from z-nile/roots (the registry reader)
-- c0524 override: the registry reader is the Go zn's `./zn roots` (z-nile/roots.luau is deleted)
local function skillFolders(): { string }
	local r = process.exec(`{TOP}/zn`, { "roots", "--projects" }, { cwd = TOP })
	if not r.ok then
		error(`zn roots failed: {r.stderr}`, 2)
	end
	local out: { string } = {}
	for line in string.gmatch(r.stdout .. "\n", "([^\n]*)\n") do
		local _, home = string.match(line, "^([^\t]+)\t([^\t]+)\t")
		if home then
			local dir = if home == "." then "skills" else `{home}/skills`
			if fs.isDir(`{TOP}/{dir}`) then
				table.insert(out, dir)
			end
		end
	end
	table.sort(out)
	return out
end

-- every non-alias skill's folder, repository-relative, from the registry
local function nonAlias(): { string }
	local out: { string } = {}
	for _, folder in skillFolders() do
		local names = fs.readDir(`{TOP}/{folder}`)
		table.sort(names)
		for _, name in names do
			if
				string.sub(name, 1, 1) ~= "."
				and fs.isDir(`{TOP}/{folder}/{name}`)
				and ALIASES[name] == nil
			then
				table.insert(out, `{folder}/{name}`)
			end
		end
	end
	return out
end

local function read(dir: string): string
	return fs.readFile(`{TOP}/{dir}/SKILL.md`)
end

-- the body of a `## ` section, from the line after its heading to the next `## ` heading (or the end)
local function body(text: string, heading: string): string
	local a, b = string.find(text, "\n" .. heading .. "\n", 1, true)
	if not a then
		error(`no "{heading}" section`, 2)
	end
	local nxt = string.find(text, "\n## ", b :: number, true)
	return string.sub(text, (b :: number) + 1, if nxt then nxt - 1 else #text)
end

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(text: string, phrase: string): boolean
	return string.find(text, phrase, 1, true) ~= nil
end

return t.spec("c0457 skill boilerplate has one source", function(it)
	it("AC1: zz-rules holds the one full Lessons text", function()
		local s = body(read(RULES), "## Lessons")
		for _, phrase in
			{
				"Search with `./zn lessons <terms>` when you are about to do something a lesson might cover.",
				"A lesson goes to the step that erred",
				"(erred <skill>[, upstream <skill>])",
				"- **A subagent** (",
				"/lessons/<slug>.md",
				"never through a `.claude/skills/` link, which git can't add through",
			}
		do
			t.expect(has(s, phrase)).toBe(true)
		end
		t.expect(#s > 1500).toBe(true) -- the full text, not a pointer
	end)

	it("AC2: every other non-alias skill's Lessons section is the one pointer line", function()
		local n = 0
		for _, dir in nonAlias() do
			if dir ~= RULES then
				n += 1
				t.expect(trim(body(read(dir), "## Lessons"))).toBe(LESSONS_POINTER)
			end
		end
		t.expect(n >= 25).toBe(true) -- a floor: a new skill is checked by the loop, an empty walk is not a pass
	end)

	it("AC3: zz-rules holds the one full Headless section, before its Lessons", function()
		local text = read(RULES)
		local h = body(text, HEADLESS)
		for _, phrase in
			{
				"When `ZN_DISPATCH=1` is set you run headless and unattended, with the agent's own GitHub credential, and nobody answers a question.",
				"Never decide what you would ask the user, and never guess a ruling.",
				"write the questions to `$ZN_DISPATCH_DIR/questions.md`",
				"./zn dispatch retry <id>",
				"written under `## Open to the human` in the item's document",
				"the dispatcher pushes that tracker state to `main` for you",
				"Never `git push` to `main` and never merge a pull request",
				"Do not pass `--time` or `--tokens`",
				"`./zn dispatch zz-review <id> --mode <design|raft|final>`",
				"(the Dispatch section above)",
				"give that one command a two-hour timeout",
				"Record your spend as the skill of your step says",
			}
		do
			t.expect(has(h, phrase)).toBe(true)
		end
		-- the text lives in zz-rules now, so a self-reference to "this skill" or "zz-rules skill" is wrong,
		-- and c0458's retired modes must not reappear
		t.expect(has(h, "Record your spend as this skill says")).toBe(false)
		t.expect(has(h, "(zz-rules skill, Dispatch)")).toBe(false)
		t.expect(has(h, "--mode <design|raft|code|stream>")).toBe(false)
		t.expect(
			(string.find(text, "\n" .. HEADLESS .. "\n", 1, true) :: number)
				< string.find(text, "\n## Lessons\n", 1, true) :: number
		).toBe(true)
	end)

	it(
		"AC4: the four dispatch-step skills hold the Headless heading, one pointer line, before Lessons",
		function()
			for _, name in DISPATCH_STEPS do
				local text = read(`z-nile/skills/{name}`)
				t.expect(trim(body(text, HEADLESS))).toBe(HEADLESS_POINTER)
				local hdAt = string.find(text, "\n" .. HEADLESS .. "\n", 1, true) :: number
				local lsAt = string.find(text, "\n## Lessons\n", 1, true) :: number
				t.expect(hdAt < lsAt).toBe(true)
				local gmAt = string.find(text, "\n## Guess mode\n", 1, true)
				if gmAt then
					t.expect((gmAt :: number) < hdAt).toBe(true)
				end
			end
		end
	)

	it(
		"AC5: no skill outside the four steps and zz-rules has a Headless heading, and none keeps the rules anywhere",
		function()
			for _, dir in nonAlias() do
				local name = string.match(dir, "([^/]+)$") :: string
				if dir ~= RULES then
					local text = read(dir)
					if not table.find(DISPATCH_STEPS, name) then
						t.expect(has(text, "\n## Headless")).toBe(false)
					end
					-- the rules' own sentences are in zz-rules only, under any heading (a copy under another heading is a copy)
					for _, phrase in
						{
							"Never decide what you would ask the user, and never guess a ruling.",
							"give that one command a two-hour timeout",
							"A lesson goes to the step that erred",
						}
					do
						t.expect(has(text, phrase)).toBe(false)
					end
				end
			end
		end
	)

	it("AC5: an alias skill stays one thin line with no section", function()
		local seen = 0
		for name in ALIASES do
			local doc = `{TOP}/z-nile/skills/{name}/SKILL.md`
			t.expect(fs.isFile(doc)).toBe(true)
			local text = fs.readFile(doc)
			t.expect(select(2, string.gsub(text, "\n", "\n")) < 12).toBe(true)
			t.expect((string.find(text, "\n## ", 1, true))).toBe(nil)
			seen += 1
		end
		t.expect(seen).toBe(2)
	end)
end)
