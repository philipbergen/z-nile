--!strict
-- c0166 AC2: `./zn lessons --check` rejects invalid `paths:` frontmatter, reserved/unlisted tags,
-- unreachable lessons, title-repeating checks, and short (<4 word) checks while passing clean trees
-- and fixtures without `z-nile/lesson-areas.md`.
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/c0166-check-actionable.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local AREAS = table.concat({
	"core: process, review",
	"mode design: z-design, zz-review",
	"mode raft: z-design, z-raft, zz-review",
	"mode final: zz-execute, zz-review",
	"skill zz-arch: z-nile/engine",
	"process: @skill",
	"review: @skill",
	"engine: z-nile/engine",
	"",
}, "\n")

local function lesson(title: string, tags: string, check: string, paths: string?): string
	local lines = {
		"---",
		`title: {title}`,
		"when: design",
		`tags: [{tags}]`,
		`check: {check}`,
	}
	if paths then
		table.insert(lines, `paths: [{paths}]`)
	end
	table.insert(lines, "from: user 2026-12-06: seeded")
	table.insert(lines, "---")
	table.insert(lines, "Body.")
	table.insert(lines, "")
	return table.concat(lines, "\n")
end

return t.spec("c0166 lessons --check concreteness and reachability", function(it)
	it(
		"rejects invalid paths frontmatter, reserved or unlisted tags, unreachable lessons, title-repeating checks, and short checks while passing clean trees and trees without lesson-areas.md",
		function()
			local f = trackerfix.new("c0166-check-actionable", {
				["z-nile/lesson-areas.md"] = AREAS,
				["z-nile/skills/zz-arch/lessons/good-lesson.md"] = lesson(
					"Pure engine parser",
					"engine",
					"Does the parser avoid filesystem reads?",
					"z-nile/engine"
				),
				["z-nile/skills/legacy-lessons.txt"] = "zz-arch/good-lesson\n",
			}, { noLessons = true })

			local clean = trackerfix.tr(f, f.main, { "lessons", "--check" })
			t.expect(clean.ok).toBe(true)

			-- Invalid paths frontmatter (`..` traversal)
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/bad-path.md`,
				lesson("Bad path", "engine", "Does the path stay inside the repo?", "../outside")
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/legacy-lessons.txt`,
				"zz-arch/good-lesson\nzz-arch/bad-path\n"
			)
			local rBadPath = trackerfix.tr(f, f.main, { "lessons", "--check" })
			t.expect(rBadPath.ok).toBe(false)
			t.expect(has(rBadPath.stdout .. rBadPath.stderr, "not a repository path")).toBe(true)
			fs.removeFile(`{f.main}/z-nile/skills/zz-arch/lessons/bad-path.md`)

			-- Unlisted tag when paths is absent
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/unlisted-tag.md`,
				lesson("Unlisted tag lesson", "mystery-tag", "Does every tag appear in the area table?")
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/legacy-lessons.txt`,
				"zz-arch/good-lesson\nzz-arch/unlisted-tag\n"
			)
			local rUnlisted = trackerfix.tr(f, f.main, { "lessons", "--check" })
			t.expect(rUnlisted.ok).toBe(false)
			t.expect(has(rUnlisted.stdout .. rUnlisted.stderr, "unlisted tag mystery-tag")).toBe(true)
			fs.removeFile(`{f.main}/z-nile/skills/zz-arch/lessons/unlisted-tag.md`)

			-- Reserved tag `core`
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/reserved-tag.md`,
				lesson("Reserved tag lesson", "core", "Does a lesson avoid reserved table keywords?")
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/legacy-lessons.txt`,
				"zz-arch/good-lesson\nzz-arch/reserved-tag\n"
			)
			local rReserved = trackerfix.tr(f, f.main, { "lessons", "--check" })
			t.expect(rReserved.ok).toBe(false)
			t.expect(has(rReserved.stdout .. rReserved.stderr, "reserved tag core")).toBe(true)
			fs.removeFile(`{f.main}/z-nile/skills/zz-arch/lessons/reserved-tag.md`)

			-- Title-repeating check and short (<4 word) check
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/repeat-title.md`,
				lesson("Keep parsers pure", "engine", "Keep parsers pure?")
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/short-check.md`,
				lesson("Short check lesson", "engine", "Is it clean?")
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/legacy-lessons.txt`,
				"zz-arch/good-lesson\nzz-arch/repeat-title\nzz-arch/short-check\n"
			)
			local rQuality = trackerfix.tr(f, f.main, { "lessons", "--check" })
			t.expect(rQuality.ok).toBe(false)
			local qOut = rQuality.stdout .. rQuality.stderr
			t.expect(has(qOut, "check repeats the title")).toBe(true)
			t.expect(has(qOut, "check is not concrete")).toBe(true)

			-- Fixture without lesson-areas.md stays green on unlisted tags
			local noAreas = trackerfix.new("c0166-check-no-areas", {
				["z-nile/skills/zz-arch/lessons/free-tag.md"] = lesson(
					"Free tag without area table",
					"anything-goes",
					"Does a fixture without lesson-areas stay green?"
				),
				["z-nile/skills/legacy-lessons.txt"] = "zz-arch/free-tag\n",
			}, { noLessons = true })
			local rNoAreas = trackerfix.tr(noAreas, noAreas.main, { "lessons", "--check" })
			t.expect(rNoAreas.ok).toBe(true)
		end
	)
end)
