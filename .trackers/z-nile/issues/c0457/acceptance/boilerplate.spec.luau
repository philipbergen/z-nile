--!strict
-- c0457: the `## Lessons` text and the `## Headless (under `./zn dispatch`)` section each have one full copy, in
-- zz-rules; every other non-alias skill keeps the heading with one pointer line under it. Reads the real files;
-- writes nothing.
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local skills = require("@znile/engine/skills")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local RULES = "z-nile/skills/zz-rules"
local LESSONS_POINTER = "Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
local HEADLESS = "## Headless (under `./zn dispatch`)"
local HEADLESS_POINTER =
	"Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step."
local DISPATCH_STEPS = { "z-idea", "z-design", "z-raft", "z-code" }

-- every non-alias skill's folder, repository-relative, from the registry
local function nonAlias(): { string }
	local out = {}
	for _, folder in skills.folders(projects.load(TOP)) do
		local names = fs.readDir(`{TOP}/{folder.path}`)
		table.sort(names)
		for _, name in names do
			if
				string.sub(name, 1, 1) ~= "."
				and fs.isDir(`{TOP}/{folder.path}/{name}`)
				and skills.MOVED[name] == nil
			then
				table.insert(out, `{folder.path}/{name}`)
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
		-- only the text every landing order keeps: c0291 rewrites the lead bullet's note sentence and c0394 rewrites the
		-- role bullets, so the bullets' own wording is not pinned here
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
		-- the shared core: what binds every dispatched step, however c0250 and c0252 split the step paragraphs
		for _, phrase in
			{
				"Never decide what you would ask the user, and never guess a ruling.",
				"Never `git push` to `main` and never merge a pull request",
				"the dispatcher pushes that tracker state to `main` for you",
				"with the agent's own GitHub credential",
				"Do not pass `--time` or `--tokens`",
				"`./zn dispatch zz-review <id> --mode <design|raft|code|stream>`",
				"give that one command a two-hour timeout",
				"Record your spend as the skill of your step says",
				-- c0250's and c0252's own sentences, which they pin in the item steps' skills and which move here word for word:
				-- both "here"s mean "under the dispatcher" and the "below" means the stacked layers
				"the dispatcher lands the layers below (c0252)",
				"`./zn done` here runs every check",
				"`./zn block` here only leaves a request",
			}
		do
			t.expect(has(h, phrase)).toBe(true)
		end
		-- the text lives in zz-rules now, so a self-reference to "this skill" or the Dispatch section of "zz-rules skill" is wrong
		t.expect(has(h, "Record your spend as this skill says")).toBe(false)
		t.expect(has(h, "(zz-rules skill, Dispatch)")).toBe(false)
		-- every step that has a pointer is named, in a paragraph that starts "In <steps>" (a step's own rule, as c0250 splits them)
		for _, step in DISPATCH_STEPS do
			local found = false
			for para in string.gmatch(h, "[^\n]+") do
				if string.sub(para, 1, 3) == "In " or string.sub(para, 1, 7) == "- **In " then
					local head = string.match(para, "^[^:]*") :: string
					if has(head, step) then
						found = true
						if step == "z-idea" then
							-- a capture has no item to block: its paragraph keeps the question file
							t.expect(has(para, "$ZN_DISPATCH_DIR/questions.md")).toBe(true)
						end
					end
				end
			end
			t.expect(found).toBe(true)
		end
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
				t.expect(
					(string.find(text, "\n" .. HEADLESS .. "\n", 1, true) :: number)
						< string.find(text, "\n## Lessons\n", 1, true) :: number
				).toBe(true)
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
						t.expect(has(text, "\n" .. HEADLESS .. "\n")).toBe(false)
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
		for name in skills.MOVED do
			local doc = `{TOP}/z-nile/skills/{name}/SKILL.md`
			if fs.isFile(doc) then
				local text = fs.readFile(doc)
				t.expect(select(2, string.gsub(text, "\n", "\n")) < 12).toBe(true)
				t.expect((string.find(text, "\n## ", 1, true))).toBe(nil)
			end
		end
	end)
end)
