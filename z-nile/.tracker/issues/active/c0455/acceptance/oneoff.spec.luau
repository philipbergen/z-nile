--!strict
-- c0455 AC5: `- note <text> (erred <skill>): one-off: <reason>` is a harvest entry the engine accepts; it names no lesson.
-- Pure over texts.
local lessons = require("@znile/engine/lessons")
local t = require("@tests/lib/t")

return t.spec("c0455 a note can be a one-off", function(it)
	it("parseHarvest reads a one-off note with its step group and its reason", function()
		local entries, problems =
			lessons.parseHarvest("R0010", "- note told so (erred z-design): one-off: said once\n")
		t.expect(problems).toEqual({})
		t.expect(#entries).toBe(1)
		t.expect(entries[1].note).toBe("told so")
		t.expect(entries[1].oneOff).toBe("said once")
		t.expect(entries[1].erred).toBe("z-design")
		t.expect(#entries[1].lessons).toBe(0)
	end)

	it("a reason may hold a colon, and erred none is allowed for a one-off note", function()
		local entries, problems =
			lessons.parseHarvest("R0010", "- note told so (erred none): one-off: note: it was fine\n")
		t.expect(problems).toEqual({})
		t.expect(entries[1].oneOff).toBe("note: it was fine")
		t.expect(entries[1].erred).toBe("none")
	end)

	it("a one-off note with no reason, or with no step group, is a problem", function()
		local _, empty = lessons.parseHarvest("R0010", "- note told so (erred z-design): one-off:\n")
		t.expect(#empty).toBe(1)
		local _, bare = lessons.parseHarvest("R0010", "- note told so: one-off: said once\n")
		t.expect(#bare).toBe(1)
	end)

	it("a note naming lesson ids reads as before, and a one-off note is no source of any lesson", function()
		local entries =
			lessons.parseHarvest("R0010", "- note told so (erred z-design): z-design/x, z-design/y\n")
		t.expect(entries[1].lessons).toEqual({ "z-design/x", "z-design/y" })
		t.expect(entries[1].oneOff).toBe(nil)
		local items: { lessons.Item } =
			{ { id = "R0010", reviews = {}, harvest = "- note told so (erred z-design): one-off: once\n" } }
		t.expect(lessons.sources(items)).toEqual({})
	end)

	it(
		"check accepts a one-off note and --uncovered/--unattributed treat it as an attributed entry",
		function()
			local items: { lessons.Item } = {
				{ id = "R0010", reviews = {}, harvest = "- note told so (erred z-design): one-off: once\n" },
			}
			local base: any = {
				lessons = {},
				found = { R0010 = true },
				skills = { ["z-design"] = true },
				items = items,
				problems = {},
			}
			t.expect(lessons.check(base :: lessons.Tree)).toEqual({})
			t.expect(lessons.unattributed(items)).toEqual({})
			t.expect(lessons.uncovered(items)).toEqual({})
		end
	)
end)
