--!strict
-- c0516 AC1: `./zn lessons --for <id>` ranks path-matched non-core lessons by Okapi BM25 over
-- `## Problem` and `## Design` (excluding `## Non-goals`), breaks ties deterministically by lesson ID,
-- caps non-core results at default K=15 and `--limit <K>`, and always preserves all core lessons.
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/c0516-bm25-ranking.
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local function lessonLines(out: string): { string }
	local ids: { string } = {}
	for line in string.gmatch(out, "[^\n]+") do
		local id = string.match(line, "^%- ([^%s]+) %(")
		if id then
			table.insert(ids, id)
		end
	end
	return ids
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

local function mkLesson(title: string, tags: string, check: string, body: string): string
	return table.concat({
		"---",
		`title: {title}`,
		"when: design",
		`tags: [{tags}]`,
		`check: {check}`,
		"paths: [z-nile/engine]",
		"from: user 2026-12-06: seeded",
		"---",
		body,
		"",
	}, "\n")
end

return t.spec("c0516 BM25 lesson ranking and top-K capping", function(it)
	it(
		"ranks path-matched non-core lessons by Okapi BM25 over Problem and Design sections, breaks ties by lesson id, caps non-core at default 15 and --limit K, and always preserves all core lessons",
		function()
			local seed: { [string]: string } = {
				["z-nile/lesson-areas.md"] = AREAS,
				["z-nile/skills/zz-review/lessons/core-alpha.md"] = mkLesson(
					"Core alpha rule",
					"review",
					"Did the review verify every core scope requirement?",
					"Always read core lesson alpha."
				),
				["z-nile/skills/zz-review/lessons/core-beta.md"] = mkLesson(
					"Core beta rule",
					"process",
					"Did the process keep all guard invariants intact?",
					"Always read core lesson beta."
				),
				["z-nile/skills/zz-arch/lessons/top-bm25-hit.md"] = mkLesson(
					"Quartz checksum verifier",
					"engine",
					"Does the quartz checksum verifier reject corrupted digest frames?",
					"Quartz checksum digest verification prevents corrupted frames in engine streams."
				),
				["z-nile/skills/zz-arch/lessons/second-bm25-hit.md"] = mkLesson(
					"Checksum frame parser",
					"engine",
					"Does the frame parser validate header lengths cleanly?",
					"Checksum parsing for frame headers."
				),
				["z-nile/skills/zz-arch/lessons/nongoal-trap.md"] = mkLesson(
					"Unrelated zebra telemetry",
					"engine",
					"Does zebra telemetry flush metrics before shutdown?",
					"Zebra telemetry unicorn widgets."
				),
			}
			local legacy: { string } = {
				"zz-review/core-alpha",
				"zz-review/core-beta",
				"zz-arch/top-bm25-hit",
				"zz-arch/second-bm25-hit",
				"zz-arch/nongoal-trap",
			}
			-- Seed 18 filler path-matched non-core lessons (total 21 non-core > default K=15)
			for i = 1, 18 do
				local slug = string.format("filler-%02d", i)
				seed[`z-nile/skills/zz-arch/lessons/{slug}.md`] = mkLesson(
					`Generic filler {slug}`,
					"engine",
					`Does generic module {slug} follow style rules?`,
					"Ordinary boilerplate advice with no special tokens."
				)
				table.insert(legacy, `zz-arch/{slug}`)
			end
			seed["z-nile/skills/legacy-lessons.txt"] = table.concat(legacy, "\n") .. "\n"
			seed[".trackers/z-nile/issues/c0010/c0010.md"] = table.concat({
				"---",
				"id: c0010",
				"type: chore",
				"title: Quartz checksum verifier",
				"slug: quartz-checksum-verifier",
				"raft: ",
				"depends_on: []",
				"emergent: false",
				"design: draft",
				"risk: normal",
				"created: 2026-12-06",
				"status: new-quiet-copper-falcon",
				"---",
				"",
				"# c0010: Quartz checksum verifier",
				"",
				"## Problem",
				"- Corrupted quartz checksum digest frames slip through the engine.",
				"",
				"## Non-goals",
				"- Zebra telemetry unicorn widgets are out of scope.",
				"",
				"## Solution",
				"- Add quartz checksum validation.",
				"",
				"## Design",
				"- Validate quartz checksum digest frames in `z-nile/engine/main.luau`.",
				"",
				"### Touched modules",
				"- `z-nile/engine/main.luau`",
				"",
			}, "\n")

			local f = trackerfix.new("c0516-bm25-ranking", seed, { noLessons = true })

			-- Default cap: 2 core + 15 non-core = 17 total
			local defRes = trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--when", "design" })
			t.expect(defRes.ok).toBe(true)
			local defIds = lessonLines(defRes.stdout)
			t.expect(#defIds).toBe(17)
			-- Both core lessons come first, followed by top-bm25-hit before second-bm25-hit
			t.expect(defIds[1]).toBe("zz-review/core-alpha")
			t.expect(defIds[2]).toBe("zz-review/core-beta")
			t.expect(defIds[3]).toBe("zz-arch/top-bm25-hit")
			t.expect(defIds[4]).toBe("zz-arch/second-bm25-hit")

			-- --limit 2 returns 2 core + 2 highest BM25 non-core; nongoal-trap must NOT outrank top hits
			local lim2 =
				trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--when", "design", "--limit", "2" })
			t.expect(lim2.ok).toBe(true)
			local lim2Ids = lessonLines(lim2.stdout)
			t.expect(lim2Ids).toEqual({
				"zz-review/core-alpha",
				"zz-review/core-beta",
				"zz-arch/top-bm25-hit",
				"zz-arch/second-bm25-hit",
			})
			t.expect(has(lim2.stdout, "nongoal-trap")).toBe(false)

			-- --limit 0 returns core lessons only
			local lim0 =
				trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--when", "design", "--limit", "0" })
			t.expect(lim0.ok).toBe(true)
			t.expect(lessonLines(lim0.stdout)).toEqual({
				"zz-review/core-alpha",
				"zz-review/core-beta",
			})

			-- Deterministic tie-break on zero-score fillers (filler-01 before filler-02)
			local lim5 =
				trackerfix.tr(f, f.main, { "lessons", "--for", "c0010", "--when", "design", "--limit", "5" })
			t.expect(lim5.ok).toBe(true)
			local lim5Ids = lessonLines(lim5.stdout)
			t.expect(#lim5Ids).toBe(7)
			t.expect(lim5Ids[5]).toBe("zz-arch/filler-01")
			t.expect(lim5Ids[6]).toBe("zz-arch/filler-02")
			t.expect(lim5Ids[7]).toBe("zz-arch/filler-03")
		end
	)
end)
