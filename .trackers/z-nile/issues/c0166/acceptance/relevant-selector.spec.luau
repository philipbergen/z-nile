--!strict
-- c0166 AC1: `./zn lessons --for <id>`, `--diff`, `--paths`, and `--mode <design|raft|final>` select relevant
-- lessons via `paths:` frontmatter and `z-nile/lesson-areas.md`, isolate projects, emit stderr count,
-- warn and fall back on empty or non-repo-relative Touched modules, and reject unsupported modes.
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/c0166-relevant-selector.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local AREAS = table.concat({
	"core: process, review, scope, sequestration",
	"mode design: z-design, zz-review, zz-test",
	"mode raft: z-design, z-raft, zz-review",
	"mode final: zz-execute, zz-review, zz-test",
	"skill zz-arch: z-nile/engine, z-nile/lib",
	"skill pickman-arch: pickman/src",
	"process: @skill",
	"review: @skill",
	"scope: @skill",
	"sequestration: @skill",
	"engine: z-nile/engine",
	"maze: pickman/src/shared/Logic",
	"tracker-item: @item",
	"",
}, "\n")

local function lesson(title: string, when: string, tags: string, check: string, paths: string?): string
	local lines = {
		"---",
		`title: {title}`,
		`when: {when}`,
		`tags: [{tags}]`,
		`check: {check}`,
	}
	if paths then
		table.insert(lines, `paths: [{paths}]`)
	end
	table.insert(lines, "from: user 2026-12-06: seeded for c0166")
	table.insert(lines, "---")
	table.insert(lines, "Body.")
	table.insert(lines, "")
	return table.concat(lines, "\n")
end

local function issueDoc(id: string, touched: { string }): string
	local lines = {
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} sample`,
		`slug: {id}-sample`,
		"raft: ",
		"depends_on: []",
		"emergent: false",
		"design: draft",
		"risk: normal",
		"created: 2026-12-06",
		"status: new-quiet-copper-falcon",
		"---",
		"",
		`# {id}: sample`,
		"",
		"## Problem",
		"- Sample problem.",
		"",
		"## Solution",
		"- Sample solution.",
		"",
		"## Design",
		"### Touched modules",
	}
	for _, p in touched do
		table.insert(lines, `- \`{p}\``)
	end
	table.insert(lines, "")
	return table.concat(lines, "\n")
end

return t.spec("c0166 relevant lesson selector", function(it)
	it(
		"selects lessons by core tag, explicit paths, area table tags, mode skills, and diff while isolating projects and warning on missing or non-repo-relative touched paths",
		function()
			local f = trackerfix.new("c0166-relevant-selector", {
				["z-nile/lesson-areas.md"] = AREAS,
				["z-nile/skills/zz-review/lessons/core-rule.md"] = lesson(
					"Core review rule",
					"both",
					"review",
					"Did the reviewer check every scope outcome?"
				),
				["z-nile/skills/zz-arch/lessons/engine-explicit.md"] = lesson(
					"Engine explicit path",
					"both",
					"engine",
					"Does the engine module stay pure over texts?",
					"z-nile/engine"
				),
				["z-nile/skills/zz-test/lessons/item-only.md"] = lesson(
					"Item folder check",
					"design",
					"tracker-item",
					"Does the tracker item folder contain valid checks?"
				),
				["pickman/skills/pickman-arch/SKILL.md"] = "---\nname: pickman-arch\n---\n# pickman-arch\n",
				["pickman/skills/pickman-arch/lessons/maze-only.md"] = lesson(
					"Maze logic rule",
					"both",
					"maze",
					"Does the maze grid keep wall symmetry intact?"
				),
				["z-nile/skills/legacy-lessons.txt"] = table.concat({
					"zz-review/core-rule",
					"zz-arch/engine-explicit",
					"zz-test/item-only",
					"pickman-arch/maze-only",
					"",
				}, "\n"),
				[".trackers/z-nile/issues/c0010/c0010.md"] = issueDoc("c0010", { "z-nile/engine/main.luau" }),
				[".trackers/z-nile/issues/c0011/c0011.md"] = issueDoc("c0011", {}),
				[".trackers/z-nile/issues/c0012/c0012.md"] = issueDoc(
					"c0012",
					{ "src/shared/Logic/Maze.luau" }
				),
			}, { noLessons = true })

			local r = trackerfix.tr(
				f,
				f.main,
				{ "lessons", "--for", "c0010", "--mode", "design", "--when", "design" }
			)
			t.expect(r.ok).toBe(true)
			t.expect(has(r.stdout, "zz-review/core-rule")).toBe(true)
			t.expect(has(r.stdout, "zz-arch/engine-explicit")).toBe(true)
			t.expect(has(r.stdout, "zz-test/item-only")).toBe(true)
			t.expect(has(r.stdout, "pickman-arch/maze-only")).toBe(false)
			t.expect(has(r.stderr, "lessons:")).toBe(true)
			t.expect(has(r.stderr, "for c0010")).toBe(true)
			t.expect(has(r.stderr, "core)")).toBe(true)

			-- Explicit --paths matches pickman without --for project filter
			local pRes =
				trackerfix.tr(f, f.main, { "lessons", "--paths", "pickman/src/shared/Logic/Maze.luau" })
			t.expect(pRes.ok).toBe(true)
			t.expect(has(pRes.stdout, "pickman-arch/maze-only")).toBe(true)
			t.expect(has(pRes.stdout, "zz-review/core-rule")).toBe(true)
			t.expect(has(pRes.stdout, "zz-arch/engine-explicit")).toBe(false)

			-- Empty Touched modules warns and falls back to unfiltered (within project)
			local emptyRes = trackerfix.tr(f, f.main, { "lessons", "--for", "c0011" })
			t.expect(emptyRes.ok).toBe(true)
			t.expect(has(emptyRes.stderr, "has no Touched modules; no path filter")).toBe(true)
			t.expect(has(emptyRes.stdout, "zz-arch/engine-explicit")).toBe(true)

			-- Non-repo-relative Touched path warns and falls back
			local relRes = trackerfix.tr(f, f.main, { "lessons", "--for", "c0012" })
			t.expect(relRes.ok).toBe(true)
			t.expect(has(relRes.stderr, "is not repository-relative; no path filter")).toBe(true)

			-- --diff unions committed diff paths
			fs.writeFile(`{f.main}/pickman/src/shared/Logic/Grid.luau`, "-- grid\n")
			fixture.git(f.main, { "add", "pickman/src/shared/Logic/Grid.luau" })
			fixture.git(f.main, { "commit", "-qm", "touch maze grid" })
			local diffRes = trackerfix.tr(f, f.main, { "lessons", "--diff", "--mode", "final" })
			t.expect(diffRes.ok).toBe(true)
			t.expect(has(diffRes.stdout, "pickman-arch/maze-only")).toBe(true)

			-- Unsupported review modes (old code/stream) exit 2
			local badMode = trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--mode", "code" })
			t.expect(badMode.code).toBe(2)
			local badStream = trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--mode", "stream" })
			t.expect(badStream.code).toBe(2)
		end
	)
end)
