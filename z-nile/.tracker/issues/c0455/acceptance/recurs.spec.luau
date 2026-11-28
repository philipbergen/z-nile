--!strict
-- c0455 AC4: a `recurs:` key names the earlier harvest entry of the same mistake. `lessons.check` fails a key that names
-- no entry, an entry in an item whose harvest.md also cites the lesson, or an entry that is neither a `one-off:` nor a
-- citation of a ledger id. Pure over texts.
local lessons = require("@znile/engine/lessons")
local t = require("@tests/lib/t")

local function lessonText(extra: string): string
	return `---\ntitle: T\nwhen: both\ntags: [wiring]\ncheck: Is it pinned?\n{extra}---\nBody.\n`
end

local REVIEW = "# Review 001\n\n### F1 [low] claim\nEvidence: x\n\nVerdict: changes\n"

-- R0010 holds the earlier entry (`early`), R0020 the later item's citation of z-design/x
local function tree(
	recurs: string,
	early: string,
	extraLessons: { [string]: string }?,
	ledger: string?
): lessons.Tree
	local map: { [string]: string } = { ["z-design/x"] = lessonText(`recurs: {recurs}\n`) }
	local extra: { [string]: string } = extraLessons or {}
	for id, text in extra do
		map[id] = text
	end
	local reviews: { [string]: string } = { ["design-review-001"] = REVIEW }
	local none: { [string]: string } = {}
	local base: any = {
		lessons = map,
		found = { R0010 = true, R0020 = true, R0030 = true },
		skills = { ["z-design"] = true },
		items = {
			{ id = "R0010", reviews = reviews, harvest = early },
			{ id = "R0020", reviews = none, harvest = "- note later (erred z-design): z-design/x\n" },
		},
		problems = {},
		ledger = ledger,
	}
	return base :: lessons.Tree
end

local function has(problems: { string }, needle: string): boolean
	return string.find(table.concat(problems, "\n"), needle, 1, true) ~= nil
end

local ONE_OFF = "- design-review-001 F1 (erred z-design): one-off: a typo\n"

return t.spec("c0455 recurs: the later item names the earlier entry", function(it)
	it("a recurs naming a review entry that is a one-off passes", function()
		t.expect(lessons.check(tree("R0010 design-review-001 F1", ONE_OFF))).toEqual({})
	end)

	it("a recurs naming a one-off note passes", function()
		local early = "- note told so (erred z-design): one-off: said once\n"
		t.expect(lessons.check(tree("R0010 note told so", early))).toEqual({})
	end)

	it("a recurs naming an entry that cites a ledger id passes", function()
		local early = "- design-review-001 F1 (erred z-design): z-design/gone\n"
		local ledger = "z-design/gone\tGone\tpruned\tR0010\n"
		t.expect(lessons.check(tree("R0010 design-review-001 F1", early, nil, ledger))).toEqual({})
	end)

	it("a recurs naming no entry fails: an unknown item, review, finding or note", function()
		for _, key in
			{
				"R0030 design-review-001 F1",
				"R0010 design-review-002 F1",
				"R0010 design-review-001 F2",
				"R0010 note nope",
			}
		do
			t.expect(has(lessons.check(tree(key, ONE_OFF)), "z-design/x: recurs")).toBe(true)
		end
	end)

	it("a recurs that is not <item> <stem> F<n> or <item> note <text> fails", function()
		for _, key in { "R0010", "design-review-001 F1", "R0010 design-review-001", "R0010 note" } do
			t.expect(has(lessons.check(tree(key, ONE_OFF)), "z-design/x: recurs")).toBe(true)
		end
	end)

	it("a recurs naming an entry in an item whose harvest.md also cites the lesson fails", function()
		local early =
			"- design-review-001 F1 (erred z-design): one-off: a typo\n- note again (erred z-design): z-design/x\n"
		t.expect(has(lessons.check(tree("R0010 design-review-001 F1", early)), "z-design/x: recurs"))
			.toBe(true)
	end)

	it("a malformed recurs on a lesson that two items cite still fails", function()
		local bad = tree("R0010", ONE_OFF)
		table.insert(
			bad.items,
			{ id = "R0030", reviews = {}, harvest = "- note third (erred z-design): z-design/x\n" }
		)
		t.expect(has(lessons.check(bad), "z-design/x: recurs")).toBe(true)
	end)

	it("a recurs naming an entry that cites a live lesson, not a one-off or a ledger id, fails", function()
		local early = "- design-review-001 F1 (erred z-design): z-design/y\n"
		local other = { ["z-design/y"] = lessonText("from: a user\n") }
		t.expect(has(lessons.check(tree("R0010 design-review-001 F1", early, other)), "z-design/x: recurs"))
			.toBe(true)
	end)
end)
