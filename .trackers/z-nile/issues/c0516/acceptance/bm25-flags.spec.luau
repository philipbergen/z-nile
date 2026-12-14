--!strict
-- c0516 AC2: `./zn lessons` rejects invalid, negative, repeated, or standalone `--limit` with exit 2
-- and documents `--limit` in `LESSONS_USAGE` and `z-nile/skills/zz-rules/SKILL.md`.
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/c0516-bm25-flags.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

return t.spec("c0516 --limit flag validation and docs", function(it)
	it(
		"rejects negative, non-integer, repeated, or standalone --limit with exit 2 and keeps zz-rules docs updated",
		function()
			local f = trackerfix.new("c0516-bm25-flags", nil, { noLessons = true })

			local standalone = trackerfix.tr(f, f.main, { "lessons", "--limit", "5" })
			t.expect(standalone.code).toBe(2)

			local neg = trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--limit", "-1" })
			t.expect(neg.code).toBe(2)

			local alpha = trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--limit", "abc" })
			t.expect(alpha.code).toBe(2)

			local dup =
				trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--limit", "3", "--limit", "4" })
			t.expect(dup.code).toBe(2)

			local withCheck = trackerfix.tr(f, f.main, { "lessons", "--check", "--limit", "5" })
			t.expect(withCheck.code).toBe(2)

			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(rules, "--limit")).toBe(true)

			local main = fs.readFile(`{TOP}/z-nile/engine/main.luau`)
			local usage = string.match(main, "LESSONS_USAGE = (.-)\n\n") or ""
			t.expect(has(usage, "--limit")).toBe(true)
		end
	)
end)
