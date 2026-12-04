--!strict
-- c0455 AC6: `./zn lessons --graduate` lists every lesson cited by 5 or more different items (`from:` does not count),
-- most items first, then by id. Pure part over texts; the flag itself in a tracker fixture under .cache/c0455-graduate
-- (tests/lib/trackerfix): the fixture's own commands run in its own repository; nothing else is written.
local lessons = require("@znile/engine/lessons")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function skill(name: string): string
	return `---\nname: {name}\ndescription: x\n---\n\n# {name}\n`
end
local function lessonText(from: string?): string
	local fromLine = if from then `from: {from}\n` else ""
	return `---\ntitle: T\nwhen: both\ntags: [wiring]\ncheck: Is it pinned?\n{fromLine}---\nBody.\n`
end

-- items R0010.. each citing the given lessons by one note
local function cites(spec: { [string]: number }): { [string]: string }
	local files: { [string]: string } = {}
	local perItem: { [number]: { string } } = {}
	for id, n in spec do
		for i = 1, n do
			perItem[i] = perItem[i] or {}
			table.insert(perItem[i], id)
		end
	end
	for i, ids in perItem do
		table.sort(ids)
		files[`.trackers/pickman/rafts/R{string.format("%04d", 9 + i)}/harvest.md`] =
			`- note n{i} (erred z-design): {table.concat(ids, ", ")}\n`
	end
	return files
end

local SEED: { [string]: string } = {
	["z-nile/skills/z-design/SKILL.md"] = skill("z-design"),
	["z-nile/skills/z-design/lessons/five.md"] = lessonText(),
	["z-nile/skills/z-design/lessons/four.md"] = lessonText(),
	["z-nile/skills/z-design/lessons/six.md"] = lessonText("a user"),
}
for path, text in cites({ ["z-design/five"] = 5, ["z-design/four"] = 4, ["z-design/six"] = 6 }) do
	SEED[path] = text
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local f: trackerfix.Fixture
local function run(args: { string }): (number, string, string)
	local argv = { "lessons" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = trackerfix.tr(f, f.main, argv)
	return r.code, r.stdout, r.stderr
end

return t.spec("c0455 lessons --graduate", function(it)
	it("GRADUATE_ITEMS is 5", function()
		t.expect(lessons.GRADUATE_ITEMS).toBe(5)
	end)

	it("graduate counts different items, not citations, and not from:", function()
		local function l(id: string, from: string?): lessons.Lesson
			return lessons.parse(id, lessonText(from)) :: lessons.Lesson
		end
		local all = { l("z-design/a"), l("z-design/b"), l("z-design/c", "a user"), l("z-design/d") }
		-- a: 5 items, b: 5 citations from 4 items, c: 4 items and a from, d: 6 items
		local sources: { [string]: { string } } = {
			["z-design/a"] = { "R1 n", "R2 n", "R3 n", "R4 n", "R5 n" },
			["z-design/b"] = { "R1 n", "R1 m", "R2 n", "R3 n", "R4 n" },
			["z-design/c"] = { "R1 n", "R2 n", "R3 n", "R4 n" },
			["z-design/d"] = { "R1 n", "R2 n", "R3 n", "R4 n", "R5 n", "R6 n" },
		}
		local out = lessons.graduate(all, sources)
		local ids = {}
		for _, row in out do
			table.insert(ids, `{row.lesson.id}={row.items}`)
		end
		t.expect(ids).toEqual({ "z-design/d=6", "z-design/a=5" })
	end)

	it("ties break by id", function()
		local function l(id: string): lessons.Lesson
			return lessons.parse(id, lessonText()) :: lessons.Lesson
		end
		local src = { "R1 n", "R2 n", "R3 n", "R4 n", "R5 n" }
		local out = lessons.graduate(
			{ l("z-design/b"), l("z-design/a") },
			{ ["z-design/a"] = src, ["z-design/b"] = src }
		)
		t.expect(out[1].lesson.id).toBe("z-design/a")
	end)

	it("sets up a tracker fixture", function()
		f = trackerfix.new("c0455-graduate", SEED, { noLessons = true })
	end)

	it(
		"the flag lists the lessons of 5 or more items with their item count, most first, and exits 0",
		function()
			local code, out = run({ "--graduate" })
			t.expect(code).toBe(0)
			t.expect(has(out, "z-design/five")).toBe(true)
			t.expect(has(out, "5 items")).toBe(true)
			t.expect(has(out, "z-design/four")).toBe(false)
			t.expect(has(out, "z-design/six")).toBe(true)
			-- six has a from and 6 items: from does not count, the 6 items do
			t.expect(has(out, "6 items")).toBe(true)
			local six = string.find(out, "z-design/six", 1, true) or 0
			local five = string.find(out, "z-design/five", 1, true) or 0
			t.expect(six > 0 and six < five).toBe(true)
		end
	)

	it("the flag takes no other option or word, with exit 2 and the usage line", function()
		for _, args in
			{
				{ "--graduate", "--full" },
				{ "--graduate", "--check" },
				{ "--graduate", "five" },
				{ "--graduate", "--tag", "x" },
			}
		do
			local code, _, err = run(args)
			if code ~= 2 then
				error(`lessons {table.concat(args, " ")} exited {code}`)
			end
			t.expect(has(err, "--graduate")).toBe(true)
		end
	end)
end)
