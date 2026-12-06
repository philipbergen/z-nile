--!strict
-- c0166 AC3: `./zn lessons --stale` (and `--uncovered`) enforce check-line updates when a branch adds a
-- later source to an existing lesson, `./zn lessons --rounds <id>` checks configured `[rounds]` caps
-- requiring a `## Prompt failure` bullet and `c0136` grouped harvest note, and `./zn metrics` prints
-- `## Review rounds at max` and `## Lesson recurrence`.
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/c0166-recurrence-rounds.
local fixture = require("@tests/lib/fixture")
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

local REVIEW =
	"# Review 001\n\n### F1 [medium] Missing check\nErred: z-design\nUpstream: none\n\nVerdict: changes\n"

return t.spec("c0166 stale recurrence, configured max rounds, and metrics", function(it)
	it(
		"enforces check-line update on later branch sources via --stale and --uncovered, checks configured max review rounds with grouped c0136 prompt-failure notes via --rounds, and reports both in metrics",
		function()
			local f = trackerfix.new("c0166-recurrence-rounds", {
				["z-nile/lesson-areas.md"] = AREAS,
				["z-nile/skills/z-design/lessons/pin-edge.md"] = table.concat({
					"---",
					"title: Pin edge cases",
					"when: design",
					"tags: [engine]",
					"check: Does the design pin every failure edge case?",
					"from: user 2026-12-01: initial rule",
					"---",
					"Body.",
					"",
				}, "\n"),
				["z-nile/skills/legacy-lessons.txt"] = "z-design/pin-edge\n",
				[".trackers/z-nile/issues/c0010/c0010.md"] = table.concat({
					"---",
					"id: c0010",
					"type: chore",
					"title: Sample normal ticket",
					"slug: sample-normal-ticket",
					"raft: ",
					"depends_on: []",
					"emergent: false",
					"design: draft",
					"risk: normal",
					"created: 2026-12-06",
					"status: new-quiet-copper-falcon",
					"---",
					"",
					"# c0010: Sample normal ticket",
					"",
				}, "\n"),
				[".trackers/z-nile/issues/c0010/design-review-001.md"] = REVIEW,
				[".trackers/z-nile/issues/c0010/harvest.md"] = "- design-review-001 F1 (erred z-design): one-off: first round\n",
			}, { noLessons = true })

			-- On clean origin/main delta is empty -> --stale passes
			local cleanStale = trackerfix.tr(f, f.main, { "lessons", "--stale" })
			t.expect(cleanStale.ok).toBe(true)

			-- Create a branch adding a second design review (reaches normal cap = 2) AND a later source
			-- to z-design/pin-edge WITHOUT changing its check line
			fixture.git(f.main, { "checkout", "-q", "-b", "prep-sample" })
			fs.writeFile(`{f.main}/.trackers/z-nile/issues/c0010/design-review-002.md`, REVIEW)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/c0010/harvest.md`,
				"- design-review-001 F1 (erred z-design): one-off: first round\n"
					.. "- design-review-002 F1 (erred z-design): z-design/pin-edge\n"
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "c0010: round 2 without check rewrite or prompt note" })

			-- --stale and --uncovered must fail because z-design/pin-edge gained a later source without check change
			local badStale = trackerfix.tr(f, f.main, { "lessons", "--stale" })
			t.expect(badStale.ok).toBe(false)
			t.expect(has(badStale.stdout .. badStale.stderr, "z-design/pin-edge")).toBe(true)
			t.expect(has(badStale.stdout .. badStale.stderr, "check line did not change")).toBe(true)

			local badUncov = trackerfix.tr(f, f.main, { "lessons", "--uncovered", "c0010" })
			t.expect(badUncov.ok).toBe(false)
			t.expect(has(badUncov.stdout .. badUncov.stderr, "z-design/pin-edge")).toBe(true)

			-- --rounds c0010 must fail because normal design cap (2) was reached without prompt-failure note
			local badRounds = trackerfix.tr(f, f.main, { "lessons", "--rounds", "c0010" })
			t.expect(badRounds.ok).toBe(false)
			t.expect(
				has(badRounds.stdout .. badRounds.stderr, "reached max (2) without a prompt-failure note")
			)
				.toBe(true)

			-- Now update the lesson's check line and add the Prompt failure bullet + grouped harvest note
			fs.writeFile(
				`{f.main}/z-nile/skills/z-design/lessons/pin-edge.md`,
				table.concat({
					"---",
					"title: Pin edge cases",
					"when: design",
					"tags: [engine]",
					"check: Does the design pin every failure and retry edge case?",
					"from: user 2026-12-01: initial rule",
					"---",
					"Body.",
					"",
				}, "\n")
			)
			local doc = fs.readFile(`{f.main}/.trackers/z-nile/issues/c0010/c0010.md`)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/c0010/c0010.md`,
				doc
					.. '\n## Prompt failure\n- design rounds reached max (2) at design-review-002.md: the design prompt was unclear: "missing edge cases".\n'
			)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/c0010/harvest.md`,
				"- design-review-001 F1 (erred z-design): one-off: first round\n"
					.. "- design-review-002 F1 (erred z-design): z-design/pin-edge\n"
					.. "- note max design rounds (2), design prompt unclear (erred z-design): z-design/pin-edge\n"
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "c0010: sharpen check and add prompt-failure note" })

			local okStale = trackerfix.tr(f, f.main, { "lessons", "--stale" })
			t.expect(okStale.ok).toBe(true)

			local okRounds = trackerfix.tr(f, f.main, { "lessons", "--rounds", "c0010" })
			t.expect(okRounds.ok).toBe(true)
			t.expect(has(okRounds.stdout, "rounds: c0010 design 2/2")).toBe(true)

			-- metrics prints both new sections and exits 0
			local met = trackerfix.tr(f, f.main, { "metrics" })
			t.expect(met.ok).toBe(true)
			t.expect(has(met.stdout, "## Review rounds at max")).toBe(true)
			t.expect(has(met.stdout, "## Lesson recurrence")).toBe(true)
			t.expect(has(met.stdout, "z-design/pin-edge: later")).toBe(true)
		end
	)
end)
