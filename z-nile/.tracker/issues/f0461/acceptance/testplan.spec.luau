--!strict
-- f0461 AC2: check (b), a Test plan entry that names the ticket's own spec names a file of acceptance/ and a case in it.
local checkdesign = require("@znile/engine/checkdesign")
local d = require("./doc-lib")
local t = require("@tests/lib/t")

local function plan(line: string): { string }
	local i = d.input({ plan = { line }, checked = { "- AC1: one" } }, { "AC1" })
	return d.kind(checkdesign.problems(i), "b")
end

return t.spec("f0461 check (b)", function(it)
	it("an own spec with its case passes, by bare name and by acceptance/ path", function()
		t.expect(plan("- `x.spec.luau` :: case one -> AC1")).toEqual({})
		t.expect(plan("- `acceptance/x.spec.luau` :: case two → AC1")).toEqual({})
	end)

	it("an own spec missing from acceptance/ is reported (b)", function()
		local got = plan("- `gone.spec.luau` :: case one -> AC1")
		t.expect(#got).toBe(1)
		t.expect(d.has(got, "gone.spec.luau")).toBe(true)
	end)

	it("an own spec without the named case is reported (b)", function()
		local got = plan("- `x.spec.luau` :: a case nobody wrote -> AC1")
		t.expect(#got).toBe(1)
		t.expect(d.has(got, "a case nobody wrote")).toBe(true)
	end)

	it("a case list holds only when every part names a case", function()
		t.expect(plan("- `x.spec.luau` :: case one; case two -> AC1")).toEqual({})
		t.expect(#plan("- `x.spec.luau` :: case one; no such case -> AC1")).toBe(1)
	end)

	it("a spec outside the ticket's acceptance folder is not judged", function()
		t.expect(plan("- `z-nile/tests/tooling/dispatch-texts.spec.luau` :: anything at all -> AC1"))
			.toEqual({})
		t.expect(plan("- `tests/acceptance/c0115/absence.spec.luau` :: anything -> AC1")).toEqual({})
	end)

	it(
		"a row of a Rules and mutants table inside Test plan, and a comment or a fence, are not entries",
		function()
			local i = d.input({
				checked = { "- AC1: one" },
				table = {
					"| rule | spec :: case | mutant | checked |",
					"|---|---|---|---|",
					"| r | `nope.spec.luau` :: nothing | m | run |",
				},
			}, { "AC1" })
			i.doc = d.after(
				i.doc,
				"## Test plan",
				"<!--\n- `nope.spec.luau` :: in a comment -> AC1\n-->\n```\n- `nope.spec.luau` :: fenced -> AC1\n```"
			)
			t.expect(d.kind(checkdesign.problems(i), "b")).toEqual({})
		end
	)

	it("an entry that lists several own specs finds its case in any of them", function()
		local i = d.input(
			{ plan = { "- `x.spec.luau` and `y.spec.luau` :: only in y -> AC1" }, checked = { "- AC1: one" } },
			{ "AC1" }
		)
		i.acceptance["y.spec.luau"] = 'it("only in y", function() end)\n'
		t.expect(d.kind(checkdesign.problems(i), "b")).toEqual({})
		i.acceptance["y.spec.luau"] = nil
		t.expect(#d.kind(checkdesign.problems(i), "b")).toBe(1) -- y is missing
	end)
end)
