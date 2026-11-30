--!strict
-- f0461 AC3: check (c), the Regression guard's Overrides line, read through light.luau's one reader.
local checkdesign = require("@znile/engine/checkdesign")
local d = require("./doc-lib")
local light = require("@znile/engine/light")
local t = require("@tests/lib/t")

local function over(line: string?, kind: string?): { string }
	local i = d.input({ overrides = line, type = kind, checked = { "- AC1: one" } }, { "AC1" })
	return d.kind(checkdesign.problems(i), "c")
end

return t.spec("f0461 check (c)", function(it)
	it("Overrides none passes, plain and with a reason", function()
		t.expect(over("Overrides: none")).toEqual({})
		t.expect(over("Overrides: none (nothing in tests/acceptance/ reads these files)")).toEqual({})
	end)

	it("the template's own Overrides text is reported (c)", function()
		t.expect(#over(nil)).toBe(1)
		t.expect(d.has(over(nil), "<promoted specs")).toBe(true)
	end)

	it("a missing or repeated Overrides line is reported (c)", function()
		local i = d.input({ checked = { "- AC1: one" } }, { "AC1" })
		i.doc = string.gsub(i.doc, "Overrides:[^\n]*\n", "") :: string
		t.expect(#d.kind(checkdesign.problems(i), "c")).toBe(1)
		t.expect(#over("Overrides: none\nOverrides: none")).toBe(1)
	end)

	it("a named path that is absent at the base is reported (c)", function()
		t.expect(over("Overrides: `z-nile/tests/acceptance/c0131/accept.spec.luau` (c0140 narrows it)"))
			.toEqual({})
		t.expect(over("Overrides: `tests/acceptance/c0140/a.spec.luau` (c0140 narrows it)")).toEqual({}) -- from the home
		local got = over("Overrides: `z-nile/tests/acceptance/c0999/gone.spec.luau` (c0140)")
		t.expect(#got).toBe(1)
		t.expect(d.has(got, "c0999/gone.spec.luau")).toBe(true)
	end)

	it("an entry with no chore id is reported, and this chore is accepted only in a chore", function()
		local line = "Overrides: `z-nile/tests/acceptance/c0131/accept.spec.luau` (this chore)"
		t.expect(#over(line, "feature")).toBe(1)
		t.expect(over(line, "chore")).toEqual({})
		-- the id inside the backticked path does not count as a chore id
		t.expect(#over("Overrides: `z-nile/tests/acceptance/c0131/accept.spec.luau`", "feature")).toBe(1)
	end)

	it("a path with a line number, a command and a prefix are read as the forms the tracker uses", function()
		t.expect(over("Overrides: `z-nile/tests/acceptance/c0131/accept.spec.luau:556` (c0140)")).toEqual({})
		t.expect(over("Overrides: `lune run z-nile/affected -- tests/acceptance/c0131` (c0140)")).toEqual({}) -- a command is no path
		t.expect(over("Overrides: `z-nile/tests/acceptance/c0131/` (c0140)")).toEqual({}) -- a folder holds when a base path is under it
		t.expect(#over("Overrides: `z-nile/tests/acceptance/c0777/` (c0140)")).toBe(1)
	end)

	it("an id inside a command or path span is not the chore id, a bare backticked id is", function()
		-- design review 002 F3: `rest` drops every backticked span that holds / or whitespace
		local cmd = over("Overrides: `lune run z-nile/affected -- tests/acceptance/c0131`")
		t.expect(#cmd).toBe(1)
		t.expect(string.find(cmd[1], "names no chore id", 1, true) ~= nil).toBe(true)
		t.expect(over("Overrides: `z-nile/tests/acceptance/c0131/accept.spec.luau` narrowed by `c0140`"))
			.toEqual({})
	end)

	it("an empty Overrides line is read with the list lines under it", function()
		local ok =
			"Overrides:\n- `z-nile/tests/acceptance/c0131/accept.spec.luau` (c0140)\n- `tests/acceptance/c0140/a.spec.luau` (c0140)"
		t.expect(over(ok)).toEqual({})
		local bad = "Overrides:\n- `z-nile/tests/acceptance/c0999/gone.spec.luau` (c0140)"
		t.expect(#over(bad)).toBe(1)
		t.expect(#over("Overrides:")).toBe(1) -- nothing under it: no chore id
	end)

	it("a spec an unfinished item will promote is not absent", function()
		local i = d.input({
			overrides = "Overrides: `z-nile/tests/acceptance/c0260/record.spec.luau` (c0140)",
			checked = { "- AC1: one" },
		}, { "AC1" })
		t.expect(#d.kind(checkdesign.problems(i), "c")).toBe(1)
		i.pending = { "z-nile/tests/acceptance/c0260/record.spec.luau" }
		t.expect(d.kind(checkdesign.problems(i), "c")).toEqual({})
	end)

	it("light.overridesOf reads the line and light.overridesNone still answers as it did", function()
		local r = light.overridesOf(
			d.text({ overrides = "Overrides: `tests/acceptance/c0140/a.spec.luau` (c0140)" })
		)
		t.expect(r.ok).toBe(true)
		t.expect(r.none).toBe(false)
		t.expect(r.paths).toEqual({ "tests/acceptance/c0140/a.spec.luau" })
		t.expect(light.overridesOf(d.text({ overrides = "Overrides: none" })).none).toBe(true)
		t.expect(light.overridesOf(d.text({})).ok).toBe(true)
		t.expect(light.overridesOf(d.text({})).template).toBe(true)
		t.expect(light.overridesOf("# no guard section\n").ok).toBe(false)
		t.expect(light.overridesNone(d.text({ overrides = "Overrides: none" }))).toBe(true)
		t.expect(
			light.overridesNone(
				d.text({ overrides = "Overrides: `tests/acceptance/c0140/a.spec.luau` (c0140)" })
			)
		).toBe(false)
		t.expect(light.overridesNone(d.text({}))).toBe(false)
	end)
end)
