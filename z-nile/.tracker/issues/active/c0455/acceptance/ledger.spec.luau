--!strict
-- c0455 AC1: graduated.tsv is the ledger of retired lessons: one row per id (id, title, reason, items). `lessons.check`
-- accepts a citation of a ledger id only in the harvest.md of an item the row lists, fails one from any other item,
-- and fails a lesson file whose id is in the ledger. Pure over texts.
local lessons = require("@znile/engine/lessons")
local t = require("@tests/lib/t")

local function has(problems: { string }, needle: string): boolean
	return string.find(table.concat(problems, "\n"), needle, 1, true) ~= nil
end

local function tree(ledger: string?, files: { [string]: string }, items: { lessons.Item }): lessons.Tree
	local base: any = {
		lessons = files,
		found = { R0010 = true, R0020 = true, c0030 = true },
		skills = { ["z-design"] = true },
		items = items,
		problems = {},
		ledger = ledger,
	}
	return base :: lessons.Tree
end

local ROW = "z-design/gone\tA gone lesson\tpruned\tR0010,c0030\n"

return t.spec("c0455 graduated.tsv, the ledger of retired lessons", function(it)
	it(
		"parseLedger reads a row's id, title, reason and item ids, and a graduated reason names where",
		function()
			local rows, problems =
				lessons.parseLedger(ROW .. "z-design/up\tUp\tgraduated: z-design checklist 4\tR0020\n")
			t.expect(problems).toEqual({})
			t.expect(#rows).toBe(2)
			t.expect(rows[1].id).toBe("z-design/gone")
			t.expect(rows[1].title).toBe("A gone lesson")
			t.expect(rows[1].reason).toBe("pruned")
			t.expect(rows[1].items).toEqual({ "R0010", "c0030" })
			t.expect(rows[2].reason).toBe("graduated: z-design checklist 4")
		end
	)

	it(
		"parseLedger refuses a row that is not four columns, a bad reason, a bad item id, no items, a repeated id",
		function()
			local bad = {
				"z-design/gone\tA gone lesson\tpruned\n",
				"z-design/gone\tA gone lesson\tpruned\tR0010\textra\n",
				"z-design/gone\tA gone lesson\tretired\tR0010\n",
				"z-design/gone\tA gone lesson\tgraduated:\tR0010\n",
				"z-design/gone\tA gone lesson\tpruned\tR10\n",
				"z-design/gone\tA gone lesson\tpruned\t\n",
				"gone\tA gone lesson\tpruned\tR0010\n",
				"z-design/gone\t\tpruned\tR0010\n",
				ROW .. ROW,
			}
			for _, text in bad do
				local _, problems = lessons.parseLedger(text)
				if #problems == 0 then
					error(`no problem for {text}`)
				end
			end
		end
	)

	it(
		"a citation of a ledger id passes in the item its row lists, whatever the item's kind, review entry or note",
		function()
			local review = "# Review 001\n\n### F1 [low] claim\nEvidence: x\n\nVerdict: changes\n"
			local items: { lessons.Item } = {
				{
					id = "R0010",
					reviews = { ["design-review-001"] = review },
					harvest = "- design-review-001 F1 (erred z-design): z-design/gone\n",
				},
				{ id = "c0030", reviews = {}, harvest = "- note once (erred z-design): z-design/gone\n" },
			}
			t.expect(lessons.check(tree(ROW, {}, items))).toEqual({})
		end
	)

	it(
		"a citation of a ledger id from an item its row does not list fails, naming the id and the item",
		function()
			local items: { lessons.Item } =
				{ { id = "R0020", reviews = {}, harvest = "- note once (erred z-design): z-design/gone\n" } }
			local problems = lessons.check(tree(ROW, {}, items))
			t.expect(has(problems, "z-design/gone")).toBe(true)
			t.expect(has(problems, "R0020")).toBe(true)
			t.expect(has(problems, "graduated.tsv")).toBe(true)
		end
	)

	it("without the ledger the same citation is a lesson that does not exist", function()
		local items: { lessons.Item } =
			{ { id = "R0010", reviews = {}, harvest = "- note once (erred z-design): z-design/gone\n" } }
		t.expect(has(lessons.check(tree(nil, {}, items)), "no lesson z-design/gone")).toBe(true)
	end)

	it("a lesson file whose id is in the ledger fails", function()
		local file =
			"---\ntitle: T\nwhen: both\ntags: [wiring]\ncheck: Is it pinned?\nfrom: a user\n---\nBody.\n"
		local problems = lessons.check(tree(ROW, { ["z-design/gone"] = file }, {}))
		t.expect(has(problems, "z-design/gone")).toBe(true)
		t.expect(has(problems, "graduated.tsv")).toBe(true)
	end)

	it("a malformed ledger fails check, naming the file and the line", function()
		local problems = lessons.check(tree("z-design/gone\tA gone lesson\tpruned\n", {}, {}))
		t.expect(has(problems, "graduated.tsv line 1")).toBe(true)
	end)
end)
