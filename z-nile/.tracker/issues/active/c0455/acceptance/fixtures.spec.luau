--!strict
-- c0455 AC11: a tracker fixture never inherits the real graduated.tsv or legacy-lessons.txt (they name the real
-- lessons), so a fixture with no seed and no lessons checks `ok`, and one that keeps the copied lessons has neither file.
-- Fixtures under .cache/c0455-fixture-* (tests/lib/trackerfix): nothing else is written.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0455 fixtures never inherit the real ledger or legacy list", function(it)
	it("a fixture with no lessons has neither file and its lessons --check prints ok", function()
		local f = trackerfix.new("c0455-fixture-empty", nil, { noLessons = true })
		t.expect(fs.isFile(`{f.main}/z-nile/skills/graduated.tsv`)).toBe(false)
		t.expect(fs.isFile(`{f.main}/z-nile/skills/legacy-lessons.txt`)).toBe(false)
		t.expect(
			has(
				trackerfix.trOk(f, f.main, { "lessons", "--check" }),
				"lessons: 0 lessons, 0 harvest entries, ok"
			)
		).toBe(true)
	end)

	it("a fixture that keeps the copied lessons has neither file either", function()
		local f = trackerfix.new("c0455-fixture-kept")
		t.expect(fs.isFile(`{f.main}/z-nile/skills/graduated.tsv`)).toBe(false)
		t.expect(fs.isFile(`{f.main}/z-nile/skills/legacy-lessons.txt`)).toBe(false)
	end)

	it("a fixture whose seed gives the files has them", function()
		local f = trackerfix.new("c0455-fixture-seeded", {
			["z-nile/skills/legacy-lessons.txt"] = "z-design/x\n",
		}, { noLessons = true })
		t.expect(fs.readFile(`{f.main}/z-nile/skills/legacy-lessons.txt`)).toBe("z-design/x\n")
	end)
end)
