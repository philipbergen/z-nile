--!strict
-- f0461 AC1: check (a), the criteria of `### Checked` and the `check "ACn: ..."` lines of check.sh pair one to one.
local checkdesign = require("@znile/engine/checkdesign")
local d = require("./doc-lib")
local t = require("@tests/lib/t")

return t.spec("f0461 check (a)", function(it)
	it("matching ACs and check lines report nothing", function()
		local i = d.input(
			{ checked = { "- AC1: one", "- AC2: two" }, overrides = "Overrides: none" },
			{ "AC1", "AC2" }
		)
		t.expect(checkdesign.problems(i)).toEqual({})
	end)

	it("a Checked AC with no check line is reported (a)", function()
		local i = d.input({ checked = { "- AC1: one", "- AC2: two" } }, { "AC1" })
		local got = d.kind(checkdesign.problems(i), "a")
		t.expect(#got).toBe(1)
		t.expect(d.has(got, "AC2")).toBe(true)
	end)

	it("a check line with no Checked AC is reported (a)", function()
		local i = d.input({ checked = { "- AC1: one" } }, { "AC1", "AC7" })
		local got = d.kind(checkdesign.problems(i), "a")
		t.expect(#got).toBe(1)
		t.expect(d.has(got, "AC7")).toBe(true)
	end)

	it("an empty check.sh leaves every AC reported (a)", function()
		local i = d.input({ checked = { "- AC1: one", "- AC2: two" } }, {})
		i.checkSh = ""
		t.expect(#d.kind(checkdesign.problems(i), "a")).toBe(2)
	end)

	it("a comment in the template and ACs under Judged are not Checked ACs", function()
		local i = d.input({ checked = { "- AC1: one" }, overrides = "Overrides: none" }, { "AC1" })
		i.doc = i.doc .. "- JC1: a rubric\n- AC9: not checked, it sits under Observed\n"
		t.expect(checkdesign.problems(i)).toEqual({})
	end)

	it("a comment or a fenced block holding a well-formed AC is not a Checked AC", function()
		local i = d.input({ checked = { "- AC1: one" }, overrides = "Overrides: none" }, { "AC1" })
		i.doc = d.after(
			i.doc,
			"### Checked",
			"<!--\n- AC8: in a comment\n-->\n```\n- AC9: fenced\n## Fake heading\n```"
		)
		t.expect(checkdesign.problems(i)).toEqual({})
	end)

	it("the bold form counts, and a second Checked section is not read", function()
		local i = d.input({ checked = { "- **AC1**: one" }, overrides = "Overrides: none" }, { "AC1" })
		i.doc = i.doc .. "\n### Checked\n- AC5: a second section\n"
		t.expect(checkdesign.problems(i)).toEqual({})
	end)

	it("an easy ticket with no Checked heading reads the lines of Acceptance criteria", function()
		local i = d.input({ checked = { "- AC1: one" }, overrides = "Overrides: none" }, { "AC1" })
		i.doc = string.gsub(i.doc, "### Checked\n", "") :: string
		t.expect(checkdesign.problems(i)).toEqual({})
		i.checkSh = d.checkSh({})
		t.expect(#d.kind(checkdesign.problems(i), "a")).toBe(1)
	end)

	it("problems come in the order a, b, c, d", function()
		local i = d.input({
			checked = { "- AC1: one" },
			plan = { "- `gone.spec.luau` :: x -> AC1" },
			unknowns = { "- E1: no state" },
		}, {})
		local kinds = {}
		for _, l in checkdesign.problems(i) do
			table.insert(kinds, string.sub(l, 2, 2))
		end
		t.expect(kinds).toEqual({ "a", "b", "c", "d" })
	end)
end)
