--!strict
-- c0166 AC4: Reviewer, harvest, and stats skills plus `z-nile/check.sh --plan` document and wire
-- `--for`, `--mode`, `--stale`, `--rounds`, `paths:`, and `z-nile/lesson-areas.md` while preserving
-- `c0111`, `c0117`, `c0455`, and `c0458` pins.
-- Requires only @tests/lib/* and @lune/*; read-only over repository files.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

return t.spec("c0166 skills and check.sh wiring", function(it)
	it(
		"updates reviewer, harvest, stats skills and check.sh plan with filtered selector, --stale, and --rounds while keeping c0111 and c0458 pins intact",
		function()
			t.expect(fs.isFile(`{TOP}/z-nile/lesson-areas.md`)).toBe(true)

			local review = read("z-nile/skills/zz-review/SKILL.md")
			t.expect(has(review, "--for <id> --mode design --when design --full")).toBe(true)
			t.expect(has(review, "--mode final --when build --full")).toBe(true)
			-- c0111 negative pin preserved
			t.expect(has(review, "lessons --when design --full")).toBe(false)

			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			t.expect(has(rules, "--for")).toBe(true)
			t.expect(has(rules, "--stale")).toBe(true)
			t.expect(has(rules, "--rounds")).toBe(true)
			t.expect(has(rules, "z-nile/lesson-areas.md")).toBe(true)

			local design = read("z-nile/skills/z-design/SKILL.md")
			t.expect(has(design, "--rounds")).toBe(true)
			t.expect(has(design, "lessons --when design --full")).toBe(false)

			local execSkill = read("z-nile/skills/zz-execute/SKILL.md")
			t.expect(has(execSkill, "--rounds")).toBe(true)

			local stats = read("z-nile/skills/zz-stats/SKILL.md")
			t.expect(has(stats, "Review rounds at max")).toBe(true)
			t.expect(has(stats, "Lesson recurrence")).toBe(true)

			local plan = process.exec(
				"bash",
				{ `{TOP}/z-nile/check.sh`, "--project", "z-nile", "--plan" },
				{ cwd = TOP }
			)
			t.expect(plan.ok).toBe(true)
			t.expect(has(plan.stdout, "lessons: stale sources")).toBe(true)
		end
	)
end)
