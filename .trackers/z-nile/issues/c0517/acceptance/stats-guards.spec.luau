--!strict
-- c0517 AC2: `./zn lessons --stats` reads committed HEAD only (ignoring uncommitted working-tree
-- changes), modifies no files, exits 2 when combined with other flags or positional args, leaves
-- `./zn lessons --graduate` unchanged, and documents `--stats` in `LESSONS_USAGE` and `zz-rules`.
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/c0517-stats-guards.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

return t.spec("c0517 lessons --stats guards and committed-tree isolation", function(it)
	it(
		"ignores uncommitted working-tree state, rejects extra flags on --stats with exit 2, preserves --graduate, and updates docs",
		function()
			local f = trackerfix.new("c0517-stats-guards", {
				["z-nile/lesson-areas.md"] = "core: review\nmode design: zz-review\nmode raft: zz-review\nmode final: zz-review\nreview: @skill\nengine: z-nile/engine\n",
				["z-nile/skills/zz-arch/lessons/stable-lesson.md"] = table.concat({
					"---",
					"title: Stable lesson",
					"when: design",
					"tags: [engine]",
					"check: Does the stable lesson stay committed?",
					"paths: [z-nile/engine]",
					"from: user 2026-11-01: seeded",
					"---",
					"Body.",
					"",
				}, "\n"),
				["z-nile/skills/legacy-lessons.txt"] = "zz-arch/stable-lesson\n",
			}, { noLessons = true })

			local before = trackerfix.tr(f, f.main, { "lessons", "--stats" })
			t.expect(before.ok).toBe(true)
			t.expect(has(before.stdout, "zz-arch/stable-lesson\t0\t0\tunused")).toBe(true)

			-- Write uncommitted untracked lesson AND uncommitted shipped defect on disk
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/uncommitted-lesson.md`,
				"---\ntitle: Dirty\nwhen: design\ntags: [engine]\ncheck: Should dirty files be ignored?\nfrom: user 2026-12-06: dirty\n---\nBody.\n"
			)
			fs.writeDir(`{f.main}/.trackers/z-nile/issues/done/d0999`)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/done/d0999/d0999.md`,
				"---\nid: d0999\ntype: defect\ntitle: Dirty defect\nslug: dirty-defect\nraft: \ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-30\nstatus: done\n---\n\n# d0999\n\n## Design\n### Touched modules\n- `z-nile/engine/main.luau`\n"
			)

			local after = trackerfix.tr(f, f.main, { "lessons", "--stats" })
			t.expect(after.ok).toBe(true)
			t.expect(after.stdout).toBe(before.stdout)
			t.expect(has(after.stdout, "uncommitted-lesson")).toBe(false)

			-- Clean up dirty files and verify working tree stayed untouched
			fs.removeFile(`{f.main}/z-nile/skills/zz-arch/lessons/uncommitted-lesson.md`)
			fs.removeDir(`{f.main}/.trackers/z-nile/issues/done/d0999`)
			t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")

			-- Exclusive mode refusals (exit 2)
			t.expect(trackerfix.tr(f, f.main, { "lessons", "--stats", "--when", "design" }).code).toBe(2)
			t.expect(trackerfix.tr(f, f.main, { "lessons", "--stats", "extra" }).code).toBe(2)
			t.expect(trackerfix.tr(f, f.main, { "lessons", "--stats", "--graduate" }).code).toBe(2)

			-- --graduate still works unchanged
			local grad = trackerfix.tr(f, f.main, { "lessons", "--graduate" })
			t.expect(grad.ok).toBe(true)

			-- Docs and LESSONS_USAGE name --stats
			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(rules, "--stats")).toBe(true)
			local main = fs.readFile(`{TOP}/z-nile/engine/main.luau`)
			local usage = string.match(main, "LESSONS_USAGE = (.-)\n\n") or ""
			t.expect(has(usage, "--stats")).toBe(true)
		end
	)
end)
