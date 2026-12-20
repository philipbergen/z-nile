--!strict
-- f0715 AC6: when a final-review `Level:` raise hits one member of an active raft, >= 2 salvageable unraised
-- siblings remain grouped with `cohort: salvage-<r-lower>` (isolated from tributary+Touched and depends_on
-- edges back to the raised ticket) and successor-raft salvage instructions, blocked-by-raised siblings stay
-- ungrouped, and <= 1 surviving unraised sibling keeps the solo `./zn ready <id>` line with no cohort stamp.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function issue(id: string, risk: string, deps: string, raft: string, extraFront: string?): string
	local kind = if string.sub(id, 1, 1) == "f" then "feature" else "chore"
	local note = if risk == "easy"
		then "\n### Short note\n- Problem: missing\n- Change: add\n- Files: `pickman/src/a.luau`\n- Test: `tests/unit/a.spec.luau`\n- Risk: low\n"
		else ""
	local extra = extraFront or ""
	return `---\nid: {id}\ntype: {kind}\ntitle: {id}\nslug: {id}\nraft: {raft}\ndepends_on: [{deps}]\ntributary: maze\n{extra}risk: {risk}\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Design\n{note}\n### Touched modules\n- \`pickman/src/Maze\`\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n`
end

local function readDoc(root: string, id: string): string
	return fs.readFile(`{root}/.trackers/pickman/issues/{id}/{id}.md`)
end

return t.spec("f0715 resilient Level: raise survivor grouping", function(it)
	it(
		"AC6: stamps cohort: salvage-r0010 on >=2 salvageable unraised siblings, isolates them from raised ticket, and leaves blocked-by-raised ungrouped",
		function()
			local f = trackerfix.new("f0715-raise-group", {
				[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
				["pickman/architecture.md"] = "# Architecture\n",
				["z-nile/settings.toml"] = '[gate]\npre_code_approval = "off"\n',
				[".trackers/pickman/tributaries.toml"] = '[[tributary]]\nname = "maze"\npurpose = "maze work"\n',
				[".trackers/pickman/rafts/R0010/R0010.md"] = `---\nid: R0010\ntype: feature\ntitle: demo\nslug: demo\nsingle: false\nissues: [f0010, f0011, f0012, f0013]\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# R0010: demo\n\n## Theme\nDemo.\n\n## Order & dependencies\nf0010, f0011, f0012, f0013\n`,
				[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
				[".trackers/pickman/rafts/R0010/design-review-001.md"] = "# Review\nGrouped: []\n## Verdict\napprove\n",
				[".trackers/pickman/issues/f0010/f0010.md"] = issue(
					"f0010",
					"normal",
					"",
					"R0010",
					"cohort: maze-core\n"
				),
				[".trackers/pickman/issues/f0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/f0011/f0011.md"] = issue(
					"f0011",
					"normal",
					"",
					"R0010",
					"cohort: maze-core\n"
				),
				[".trackers/pickman/issues/f0011/check.sh"] = CHECK,
				[".trackers/pickman/issues/f0012/f0012.md"] = issue(
					"f0012",
					"easy",
					"",
					"R0010",
					"cohort: maze-core\n"
				),
				[".trackers/pickman/issues/f0012/check.sh"] = CHECK,
				[".trackers/pickman/issues/f0013/f0013.md"] = issue(
					"f0013",
					"normal",
					"f0010, f0012",
					"R0010",
					"cohort: maze-core\n"
				),
				[".trackers/pickman/issues/f0013/check.sh"] = CHECK,
			})
			trackerfix.trOk(f, f.main, { "ready", "R0010" })
			local wt = trackerfix.trOk(f, f.main, { "worktree", "R0010" })
			trackerfix.trOk(f, wt, { "start", "R0010" })
			fs.writeFile(
				`{wt}/.trackers/pickman/rafts/active/R0010/final-review-001.md`,
				"# Final review 001\n\nLevel: f0012 risky\n\n## Verdict\n\nVerdict: changes\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "R0010: final-review-001" })
			fixture.git(wt, { "push", "-q", "origin", "R0010/1/f0010" })

			local out = trackerfix.trOk(f, f.main, { "stop", "R0010" })
			t.expect(has(out, "cohort: salvage-r0010")).toBe(true)
			t.expect(has(out, "./zn salvage")).toBe(true)
			t.expect(has(out, "f0010 is prepared with no raft: ./zn ready f0010 readies it alone"))
				.toBe(false)
			t.expect(has(out, "f0013 depends on raised ticket f0012")).toBe(true)
			t.expect(has(readDoc(f.main, "f0010"), "cohort: salvage-r0010")).toBe(true)
			t.expect(has(readDoc(f.main, "f0011"), "cohort: salvage-r0010")).toBe(true)
			t.expect(has(readDoc(f.main, "f0012"), "risk: risky")).toBe(true)
			t.expect(has(readDoc(f.main, "f0012"), "design: draft")).toBe(true)
			t.expect(has(readDoc(f.main, "f0012"), "cohort: maze-core")).toBe(false)
			t.expect(has(readDoc(f.main, "f0013"), "cohort: salvage-r0010")).toBe(false)

			-- raft-plan must propose rafting [f0010, f0011] without waiting on raised f0012 or blocked f0013
			local plan = trackerfix.trOk(f, f.main, { "raft-plan" })
			t.expect(has(plan, "new raft feature coupled-f0010 f0010 f0011 --project pickman")).toBe(true)
			t.expect(has(plan, "skip f0010:")).toBe(false)
			t.expect(has(plan, "skip f0011:")).toBe(false)
			t.expect(has(plan, "skip f0013: coupled with f0012")).toBe(true)
		end
	)

	it("AC6: keeps solo ./zn ready wording and no cohort stamp when <=1 unraised sibling survives", function()
		local f = trackerfix.new("f0715-raise-single-survivor", {
			[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
			["pickman/architecture.md"] = "# Architecture\n",
			["z-nile/settings.toml"] = '[gate]\npre_code_approval = "off"\n',
			[".trackers/pickman/tributaries.toml"] = '[[tributary]]\nname = "maze"\npurpose = "maze work"\n',
			[".trackers/pickman/rafts/R0020/R0020.md"] = `---\nid: R0020\ntype: feature\ntitle: pair\nslug: pair\nsingle: false\nissues: [f0020, f0021]\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# R0020: pair\n\n## Theme\nPair.\n\n## Order & dependencies\nf0020, f0021\n`,
			[".trackers/pickman/rafts/R0020/check.sh"] = CHECK,
			[".trackers/pickman/rafts/R0020/design-review-001.md"] = "# Review\nGrouped: []\n## Verdict\napprove\n",
			[".trackers/pickman/issues/f0020/f0020.md"] = issue("f0020", "normal", "", "R0020"),
			[".trackers/pickman/issues/f0020/check.sh"] = CHECK,
			[".trackers/pickman/issues/f0021/f0021.md"] = issue("f0021", "easy", "", "R0020"),
			[".trackers/pickman/issues/f0021/check.sh"] = CHECK,
		})
		trackerfix.trOk(f, f.main, { "ready", "R0020" })
		local wt = trackerfix.trOk(f, f.main, { "worktree", "R0020" })
		trackerfix.trOk(f, wt, { "start", "R0020" })
		fs.writeFile(
			`{wt}/.trackers/pickman/rafts/active/R0020/final-review-001.md`,
			"# Final review 001\n\nLevel: f0021 risky\n\n## Verdict\n\nVerdict: changes\n"
		)
		fixture.git(wt, { "add", "-A" })
		fixture.git(wt, { "commit", "-q", "-m", "R0020: final-review-001" })
		fixture.git(wt, { "push", "-q", "origin", "R0020/1/f0020" })

		local out = trackerfix.trOk(f, f.main, { "stop", "R0020" })
		t.expect(has(out, "f0020 is prepared with no raft: ./zn ready f0020 readies it alone")).toBe(true)
		t.expect(has(out, "cohort: salvage-r0020")).toBe(false)
		t.expect(has(readDoc(f.main, "f0020"), "cohort: salvage-r0020")).toBe(false)
	end)
end)
