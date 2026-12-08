--!strict
-- Unit tests for pure z-nile/lib/locallimit.luau (c0441).
local locallimit = require("@znile/lib/locallimit")
local t = require("@tests/lib/t")

local function makeLocals(topCount: number, indentedCount: number): string
	local lines = { "--!strict" }
	for i = 1, topCount do
		table.insert(lines, `local x{i} = {i}`)
	end
	if indentedCount > 0 then
		table.insert(lines, "local function inner()")
		for i = 1, indentedCount do
			table.insert(lines, `\tlocal y{i} = {i}`)
		end
		table.insert(lines, "end")
	end
	table.insert(lines, "return 1")
	return table.concat(lines, "\n") .. "\n"
end

return t.spec("locallimit pure counter and checker", function(it)
	it(
		"counts column-0 local declarations and ignores indented, commented, or identifier-prefix lines",
		function()
			local sample = table.concat({
				"--!strict",
				"-- local commented = 1",
				"local a = 1",
				"local\tb = 2",
				"local function fn()",
				"\tlocal nested = 3",
				"  local spaceIndented = 4",
				"end",
				"localize = 5",
				"local_var = 6",
				"return a",
			}, "\n")
			t.expect(locallimit.MAX).toBe(150)
			t.expect(locallimit.count(sample)).toBe(3)
			t.expect(locallimit.count("")).toBe(0)
		end
	)

	it("accepts exact bound 150 and rejects 151 sorted by file path", function()
		local files = {
			["z-nile/engine/at-bound.luau"] = makeLocals(150, 0),
			["z-nile/engine/cmd/indented.luau"] = makeLocals(10, 200),
			["z-nile/engine/cmd/zeta.luau"] = makeLocals(151, 0),
			["z-nile/engine/alpha.luau"] = makeLocals(160, 0),
		}
		local violations = locallimit.check(files)
		t.expect(violations).toEqual({
			{ file = "z-nile/engine/alpha.luau", count = 160, limit = 150 },
			{ file = "z-nile/engine/cmd/zeta.luau", count = 151, limit = 150 },
		})
	end)

	it("supports custom max override and formats violations one per line", function()
		local files = {
			["a.luau"] = makeLocals(5, 0),
			["b.luau"] = makeLocals(6, 0),
		}
		local violations = locallimit.check(files, 5)
		t.expect(#violations).toBe(1)
		t.expect(locallimit.format(violations)).toBe("b.luau: 6 lines start with local (limit 5)")
		t.expect(locallimit.format({})).toBe("")
	end)
end)
