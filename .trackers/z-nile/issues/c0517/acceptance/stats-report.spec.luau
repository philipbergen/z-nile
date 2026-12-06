--!strict
-- c0517 AC1: `./zn lessons --stats` classifies committed active lessons into `ineffective`,
-- `graduate-candidate`, `active`, and `unused` based on committed `harvest.md` catch citations and
-- committed shipped (`done/`) defect tickets strictly after the lesson's first git commit date
-- matching `c0166` path metadata (counting 0 when path metadata or `Touched modules` is absent).
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/c0517-stats-report.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local AREAS = table.concat({
	"core: process, review",
	"mode design: z-design, zz-review",
	"mode raft: z-design, z-raft, zz-review",
	"mode final: zz-execute, zz-review",
	"skill zz-arch: z-nile/engine",
	"process: @skill",
	"review: @skill",
	"engine: z-nile/engine",
	"unmapped-meta: @skill",
	"",
}, "\n")

local function mkLesson(title: string, tags: string, check: string, paths: string?): string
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
	table.insert(lines, "from: user 2026-11-01: seeded")
	table.insert(lines, "---")
	table.insert(lines, "Body.")
	table.insert(lines, "")
	return table.concat(lines, "\n")
end

local function mkDefect(id: string, created: string, touched: { string }): string
	local lines = {
		"---",
		`id: {id}`,
		"type: defect",
		`title: Defect {id}`,
		`slug: defect-{id}`,
		"raft: ",
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"risk: normal",
		`created: {created}`,
		"status: done",
		"---",
		"",
		`# {id}: Defect`,
		"",
		"## Design",
	}
	if #touched > 0 then
		table.insert(lines, "### Touched modules")
		for _, p in touched do
			table.insert(lines, `- \`{p}\``)
		end
	end
	table.insert(lines, "")
	return table.concat(lines, "\n")
end

local function parseRows(out: string): { [string]: { catch: number, defects: number, status: string } }
	local rows: { [string]: { catch: number, defects: number, status: string } } = {}
	local first = true
	for line in string.gmatch(out, "[^\n]+") do
		if first then
			t.expect(line).toBe("lesson_id\tcatch_citations\tpost_lesson_defects\tstatus")
			first = false
		else
			local id, c, d, st = string.match(line, "^([^\t]+)\t(%d+)\t(%d+)\t([^\t]+)$")
			t.expect(id ~= nil).toBe(true)
			rows[id :: string] = {
				catch = tonumber(c) or -1,
				defects = tonumber(d) or -1,
				status = st :: string,
			}
		end
	end
	return rows
end

return t.spec("c0517 lesson effectiveness stats report", function(it)
	it(
		"classifies active lessons into ineffective, graduate-candidate, active, and unused using committed harvest citations and strictly post-lesson shipped defects matching c0166 path metadata",
		function()
			local f = trackerfix.new("c0517-stats-report", {
				["z-nile/lesson-areas.md"] = AREAS,
				["z-nile/skills/legacy-lessons.txt"] = table.concat({
					"zz-arch/grad-lesson",
					"zz-arch/ineff-lesson",
					"zz-arch/active-lesson",
					"zz-arch/unused-lesson",
					"zz-arch/no-path-lesson",
					"",
				}, "\n"),
			}, { noLessons = true })

			-- Commit all 5 lessons with explicit commit date 2026-11-10
			local commitEnv = {
				GIT_AUTHOR_DATE = "2026-11-10T12:00:00Z",
				GIT_COMMITTER_DATE = "2026-11-10T12:00:00Z",
			}
			fs.writeDir(`{f.main}/z-nile/skills/zz-arch/lessons`)
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/grad-lesson.md`,
				mkLesson(
					"Grad candidate",
					"engine",
					"Does grad lesson catch repeated issues?",
					"z-nile/lib/grad"
				)
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/ineff-lesson.md`,
				mkLesson(
					"Ineffective lesson",
					"engine",
					"Does ineff lesson stop defects in main?",
					"z-nile/engine/main.luau"
				)
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/active-lesson.md`,
				mkLesson(
					"Active lesson",
					"engine",
					"Does active lesson guide engine parsers?",
					"z-nile/engine/parse.luau"
				)
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/unused-lesson.md`,
				mkLesson(
					"Unused lesson",
					"engine",
					"Does unused lesson prevent rare edge bugs?",
					"z-nile/engine/unused.luau"
				)
			)
			fs.writeFile(
				`{f.main}/z-nile/skills/zz-arch/lessons/no-path-lesson.md`,
				mkLesson(
					"No path metadata lesson",
					"unmapped-meta",
					"Does a lesson without path metadata count zero defects?"
				)
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "add 5 lessons on 2026-11-10" }, commitEnv)

			-- Seed 5 distinct items citing grad-lesson, 2 citing ineff-lesson, 1 citing active-lesson
			for i = 1, 5 do
				local id = string.format("c%04d", 100 + i)
				fs.writeDir(`{f.main}/.trackers/z-nile/issues/done/{id}`)
				fs.writeFile(
					`{f.main}/.trackers/z-nile/issues/done/{id}/design-review-001.md`,
					"# Review 001\n\n### F1 [low] x\nErred: zz-arch\nUpstream: none\n\nVerdict: approve\n"
				)
				local harvestLines = { `- design-review-001 F1 (erred zz-arch): zz-arch/grad-lesson` }
				if i <= 2 then
					table.insert(harvestLines, "- note extra (erred zz-arch): zz-arch/ineff-lesson")
				end
				if i == 1 then
					table.insert(harvestLines, "- note one (erred zz-arch): zz-arch/active-lesson")
				end
				fs.writeFile(
					`{f.main}/.trackers/z-nile/issues/done/{id}/harvest.md`,
					table.concat(harvestLines, "\n") .. "\n"
				)
			end

			-- Shipped defects:
			-- d0201 (2026-11-10, SAME day as lesson -> NOT strictly after -> must NOT count)
			-- d0202 (2026-11-11, strictly after, touches z-nile/engine/main.luau -> counts for ineff-lesson)
			-- d0203 (2026-11-12, strictly after, NO Touched modules -> must NOT count)
			-- d0204 (2026-11-12, backlog not done/ -> must NOT count as shipped)
			fs.writeDir(`{f.main}/.trackers/z-nile/issues/done/d0201`)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/done/d0201/d0201.md`,
				mkDefect("d0201", "2026-11-10", { "z-nile/engine/main.luau" })
			)
			fs.writeDir(`{f.main}/.trackers/z-nile/issues/done/d0202`)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/done/d0202/d0202.md`,
				mkDefect("d0202", "2026-11-11", { "z-nile/engine/main.luau" })
			)
			fs.writeDir(`{f.main}/.trackers/z-nile/issues/done/d0203`)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/done/d0203/d0203.md`,
				mkDefect("d0203", "2026-11-12", {})
			)
			fs.writeDir(`{f.main}/.trackers/z-nile/issues/d0204`)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/d0204/d0204.md`,
				mkDefect("d0204", "2026-11-12", { "z-nile/lib/grad/x.luau" })
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "seed harvests and defects" })

			local r = trackerfix.tr(f, f.main, { "lessons", "--stats" })
			t.expect(r.ok).toBe(true)
			local rows = parseRows(r.stdout)

			t.expect(rows["zz-arch/grad-lesson"]).toEqual({
				catch = 5,
				defects = 0,
				status = "graduate-candidate",
			})
			t.expect(rows["zz-arch/ineff-lesson"]).toEqual({
				catch = 2,
				defects = 1,
				status = "ineffective",
			})
			t.expect(rows["zz-arch/active-lesson"]).toEqual({
				catch = 1,
				defects = 0,
				status = "active",
			})
			t.expect(rows["zz-arch/unused-lesson"]).toEqual({
				catch = 0,
				defects = 0,
				status = "unused",
			})
			t.expect(rows["zz-arch/no-path-lesson"]).toEqual({
				catch = 0,
				defects = 0,
				status = "unused",
			})
		end
	)
end)
