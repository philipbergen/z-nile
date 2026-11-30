--!strict
-- c0455 AC2: legacy-lessons.txt lists the ids the staging rule leaves alone. `lessons.check` fails a line that names no
-- lesson file, a repeated or malformed line, and a file of more than lessons.LEGACY_MAX lines (170): nothing can be added
-- past what the prune wrote. Pure over texts.
local lessons = require("@znile/engine/lessons")
local t = require("@tests/lib/t")

local function lessonText(): string
	return "---\ntitle: T\nwhen: both\ntags: [wiring]\ncheck: Is it pinned?\nfrom: a user\n---\nBody.\n"
end

local function has(problems: { string }, needle: string): boolean
	return string.find(table.concat(problems, "\n"), needle, 1, true) ~= nil
end

local function tree(legacy: string?, files: { [string]: string }): lessons.Tree
	local base: any = {
		lessons = files,
		found = {},
		skills = { ["z-design"] = true },
		items = { { id = "R0010", reviews = {}, harvest = "- note a (erred z-design): z-design/x\n" } },
		problems = {},
		legacy = legacy,
	}
	return base :: lessons.Tree
end

return t.spec("c0455 legacy-lessons.txt", function(it)
	it("LEGACY_MAX is 170", function()
		t.expect(lessons.LEGACY_MAX).toBe(170)
	end)

	it("a line naming a lesson file passes, and parseLegacy returns the ids in file order", function()
		local ids, problems = lessons.parseLegacy("z-design/x\nz-design/y\n")
		t.expect(problems).toEqual({})
		t.expect(ids).toEqual({ "z-design/x", "z-design/y" })
		t.expect(lessons.check(tree("z-design/x\n", { ["z-design/x"] = lessonText() }))).toEqual({})
	end)

	it("a line that names no lesson file fails, naming the file and the line", function()
		local problems = lessons.check(tree("z-design/x\nz-design/nope\n", { ["z-design/x"] = lessonText() }))
		t.expect(has(problems, "legacy-lessons.txt line 2")).toBe(true)
		t.expect(has(problems, "z-design/nope")).toBe(true)
	end)

	it("a blank, repeated, spaced or malformed line fails", function()
		for _, text in
			{
				"z-design/x\n\nz-design/y\n",
				"z-design/x\nz-design/x\n",
				" z-design/x\n",
				"x\n",
				"z-design/x # why\n",
			}
		do
			local _, problems = lessons.parseLegacy(text)
			if #problems == 0 then
				error(`no problem for {text}`)
			end
		end
	end)

	it("more than 170 lines fails even when every line names a lesson", function()
		local files: { [string]: string } = {}
		local lines: { string } = {}
		for i = 1, 171 do
			local id = `z-design/l{i}`
			files[id] = lessonText()
			table.insert(lines, id)
		end
		local problems = lessons.check(tree(table.concat(lines, "\n") .. "\n", files))
		t.expect(has(problems, "legacy-lessons.txt")).toBe(true)
		t.expect(has(problems, "170")).toBe(true)
		table.remove(lines)
		t.expect(has(lessons.check(tree(table.concat(lines, "\n") .. "\n", files)), "170")).toBe(false)
	end)
end)
