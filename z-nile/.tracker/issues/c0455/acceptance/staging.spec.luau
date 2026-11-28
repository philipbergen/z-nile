--!strict
-- c0455 AC3: `lessons.check` fails every lesson, `from:` key or not, unless two different items cite it, it carries a
-- valid `cause: defect d<NNNN>`, or its id is in legacy-lessons.txt. Pure over texts: nothing is read or written.
local lessons = require("@znile/engine/lessons")
local t = require("@tests/lib/t")

local function lessonText(from: string?, extra: string?): string
	local fromLine = if from then `from: {from}\n` else ""
	return `---\ntitle: T\nwhen: both\ntags: [wiring]\ncheck: Is it pinned?\n{fromLine}{extra or ""}---\nBody.\n`
end

local function note(text: string, ids: string): string
	return `- note {text} (erred z-design): {ids}\n`
end

local function tree(lessonMap: { [string]: string }, items: { lessons.Item }, legacy: string?): lessons.Tree
	local base: any = {
		lessons = lessonMap,
		found = { R0010 = true, R0020 = true, d0001 = true, c0001 = true },
		skills = { ["z-design"] = true },
		items = items,
		problems = {},
		legacy = legacy,
	}
	return base :: lessons.Tree
end

local function item(id: string, harvest: string, reviews: { [string]: string }?): lessons.Item
	return { id = id, reviews = reviews or {}, harvest = harvest }
end

local function joined(problems: { string }): string
	return table.concat(problems, "\n")
end

local function staged(problems: { string }, id: string): boolean
	return string.find(joined(problems), `{id}: staging`, 1, true) ~= nil
end

return t.spec("c0455 staging: a lesson needs two items, a defect, a recurrence or a legacy line", function(it)
	it(
		"a lesson with no from and one citing item fails, and so does one cited twice by the same item",
		function()
			local one = tree({ ["z-design/x"] = lessonText() }, { item("R0010", note("a", "z-design/x")) })
			t.expect(staged(lessons.check(one), "z-design/x")).toBe(true)
			local same = tree(
				{ ["z-design/x"] = lessonText() },
				{ item("R0010", note("a", "z-design/x") .. note("b", "z-design/x")) }
			)
			t.expect(staged(lessons.check(same), "z-design/x")).toBe(true)
		end
	)

	it(
		"a from: key exempts nothing: a lesson with from and one citation fails, and one with from and none fails",
		function()
			local cited = tree(
				{ ["z-design/x"] = lessonText("a user") },
				{ item("R0010", note("a", "z-design/x")) }
			)
			t.expect(staged(lessons.check(cited), "z-design/x")).toBe(true)
			local bare = tree({ ["z-design/x"] = lessonText("a user") }, {})
			t.expect(staged(lessons.check(bare), "z-design/x")).toBe(true)
		end
	)

	it("two different items pass, whether the entries are review entries or notes", function()
		local review = "# Review 001\n\n### F1 [low] claim\nEvidence: x\n\nVerdict: changes\n"
		local both = tree({ ["z-design/x"] = lessonText() }, {
			item(
				"R0010",
				"- design-review-001 F1 (erred z-design): z-design/x\n",
				{ ["design-review-001"] = review }
			),
			item("R0020", note("a", "z-design/x")),
		})
		t.expect(lessons.check(both)).toEqual({})
		local notes = tree({ ["z-design/x"] = lessonText() }, {
			item("R0010", note("a", "z-design/x")),
			item("R0020", note("b", "z-design/x")),
		})
		t.expect(lessons.check(notes)).toEqual({})
	end)

	it("cause: defect d<NNNN> passes when that item folder exists, and only a d item counts", function()
		local function run(cause: string): { string }
			return lessons.check(
				tree(
					{ ["z-design/x"] = lessonText(nil, `cause: {cause}\n`) },
					{ item("R0010", note("a", "z-design/x")) }
				)
			)
		end
		t.expect(run("defect d0001")).toEqual({})
		t.expect(staged(run("defect c0001"), "z-design/x")).toBe(true) -- a chore is no defect
		t.expect(staged(run("defect d0099"), "z-design/x")).toBe(true) -- no such item folder
		t.expect(staged(run("defect"), "z-design/x")).toBe(true)
		t.expect(staged(run("d0001"), "z-design/x")).toBe(true)
	end)

	it(
		"a wrong cause: or recurs: is reported on its own line whatever the citations, and the staging line follows when no way past holds",
		function()
			local function run(extra: string, items: { lessons.Item }): string
				return joined(lessons.check(tree({ ["z-design/x"] = lessonText(nil, extra) }, items)))
			end
			local one = { item("R0010", note("a", "z-design/x")) }
			local two = { item("R0010", note("a", "z-design/x")), item("R0020", note("b", "z-design/x")) }
			-- one citing item: both the key's line and the staging line
			local text = run("cause: defect c0001\n", one)
			t.expect(string.find(text, "z-design/x: cause:", 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, "z-design/x: staging", 1, true) ~= nil).toBe(true)
			-- two citing items: the key's line only, the lesson is staged
			local twice = run("cause: defect c0001\n", two)
			t.expect(string.find(twice, "z-design/x: cause:", 1, true) ~= nil).toBe(true)
			t.expect((string.find(twice, "z-design/x: staging", 1, true))).toBe(nil)
			local recurs = run("recurs: nonsense\n", two)
			t.expect(string.find(recurs, "z-design/x: recurs:", 1, true) ~= nil).toBe(true)
			t.expect((string.find(recurs, "z-design/x: staging", 1, true))).toBe(nil)
		end
	)

	it("a legacy line passes a lesson with one citation, and a lesson not listed still fails", function()
		local items = { item("R0010", note("a", "z-design/x") .. note("b", "z-design/y")) }
		local map = { ["z-design/x"] = lessonText(), ["z-design/y"] = lessonText() }
		local problems = lessons.check(tree(map, items, "z-design/x\n"))
		t.expect(staged(problems, "z-design/x")).toBe(false)
		t.expect(staged(problems, "z-design/y")).toBe(true)
	end)

	it("a lesson key cause or recurs is read, a repeated one is refused", function()
		local ok = lessons.parse("z-design/x", lessonText(nil, "cause: defect d0001\nrecurs: R0010 note a\n"))
		t.expect(ok ~= nil).toBe(true)
		local l = ok :: any
		t.expect(l.cause).toBe("defect d0001")
		t.expect(l.recurs).toBe("R0010 note a")
		local _, err =
			lessons.parse("z-design/x", lessonText(nil, "cause: defect d0001\ncause: defect d0001\n"))
		t.expect(string.find(err or "", "cause is repeated", 1, true) ~= nil).toBe(true)
	end)
end)
