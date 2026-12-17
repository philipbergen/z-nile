--!strict
-- c0447 AC7: Whole-file pins (pin.digest) for the two promoted specs narrowed by c0447 so they do not
-- contain synthetic nonexistent engine Luau alias literals, while keeping every assertion intact.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

-- c0524 narrowed c0193/finishes onto Go (owner ruling Q1, every case kept): pinned to that text
local PIN_FINISHES = "46eeb9e65605e4e3c38e3b732a1b957a5244ed45e7acdfe4fe008ad8c10725a8"
local PIN_REQUIRES = "1489dc693119171f893391a4641f0357efca6f1cc0bbc5dc7f8980ba633aa829"

return t.spec("c0447 narrowed promoted spec pins", function(it)
	it(
		"pins z-nile/tests/acceptance/c0193/finishes.spec.luau whole after replacing its synthetic missing alias",
		function()
			local text = fs.readFile(`{TOP}/z-nile/tests/acceptance/c0193/finishes.spec.luau`)
			t.expect(pin.digest(text)).toBe(PIN_FINISHES)
			local joined = pin.joined(
				text,
				"-- a scanner shaped like raftcheck's word() when PR #125 shipped: the stop helper returns its start on a backslash"
			)
			t.expect(pin.digest(joined) == PIN_FINISHES).toBe(false)
			local dropped =
				pin.without(text, 't.expect(has(r.message, "the sweep driver could not run")).toBe(true)')
			t.expect(pin.digest(dropped) == PIN_FINISHES).toBe(false)
		end
	)

	it(
		"pins z-nile/tests/acceptance/c0460/requires.spec.luau whole after replacing its synthetic foreign aliases",
		function()
			local text = fs.readFile(`{TOP}/z-nile/tests/acceptance/c0460/requires.spec.luau`)
			t.expect(pin.digest(text)).toBe(PIN_REQUIRES)
			local joined = pin.joined(
				text,
				"-- the quote and the alias are built apart, so this file's own text holds no require of another alias"
			)
			t.expect(pin.digest(joined) == PIN_REQUIRES).toBe(false)
			local dropped = pin.without(text, "t.expect(#files > 0).toBe(true)")
			t.expect(pin.digest(dropped) == PIN_REQUIRES).toBe(false)
		end
	)
end)
