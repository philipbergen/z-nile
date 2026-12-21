--!strict
-- f0715 AC3: `raft-plan` proposes concept-coupled rafts (dependency chains, shared cohort:, shared tributary +
-- Touched overlap) without a 1,500-line cap or unrelated chore bin-packing, folds into open compatible rafts,
-- skips solo/standalone/blocked-sibling/cross-project/implicit-tributary issues, stays read-only without
-- `--apply`, refuses `--apply` in main, and runs proposals in order in a worktree stopping at the first refusal.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local PREPARED = "prepared-quiet-copper-falcon"
local NEW_ST = "new-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local KINDS = { f = "feature", d = "defect", c = "chore" }

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function issue(
	id: string,
	status: string,
	design: string,
	raft: string,
	extraFront: string,
	touched: { string }?
): string
	local list = ""
	local paths: { string } = touched or {}
	for _, p in paths do
		list ..= `- \`{p}\`\n`
	end
	return `---\nid: {id}\ntype: {KINDS[string.sub(id, 1, 1)]}\ntitle: {id}\nslug: {id}\nraft: {raft}\n{extraFront}emergent: false\ndesign: {design}\ncreated: 2026-12-19\nstatus: {status}\n---\n\n# {id}\n\n## Design\n\n### Touched modules\n{list}\n### Affected specs\n\n## Unknowns & experiments\n`
end

local function raftDoc(id: string, kind: string, issues: string, single: boolean?): string
	return `---\nid: {id}\ntype: {kind}\ntitle: {id}\nslug: {string.lower(id)}\nsingle: {if single
		then "true"
		else "false"}\nissues: [{issues}]\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Theme\nSeeded.\n\n## Order & dependencies\nBy id.\n`
end

local function seedOf(docs: { [string]: string }): { [string]: string }
	local seed: { [string]: string } = {
		[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
		["pickman/architecture.md"] = "# Architecture\n",
		[".trackers/pickman/tributaries.toml"] = '[[tributary]]\nname = "maze"\npurpose = "maze work"\n',
	}
	for path, text in docs do
		seed[path] = text
		seed[(string.gsub(path, "/[^/]+$", "/check.sh"))] = CHECK
	end
	return seed
end

return t.spec("f0715 raft-plan concept-coupled proposals", function(it)
	it(
		"AC3: proposes new raft over dependency chains and shared tributary+Touched past 1,500 lines without bin-packing unrelated chores",
		function()
			local f = trackerfix.new(
				"f0715-plan-proposals",
				seedOf({
					-- Coupled pair over 1,500 summed lines (must stay one raft)
					[".trackers/pickman/issues/f0010/f0010.md"] = issue(
						"f0010",
						PREPARED,
						"ready",
						"",
						"depends_on: []\nsize: 1200\ntributary: maze\n",
						{ "pickman/src/Maze" }
					),
					[".trackers/pickman/issues/f0011/f0011.md"] = issue(
						"f0011",
						PREPARED,
						"ready",
						"",
						"depends_on: []\nsize: 1200\ntributary: maze\n",
						{ "pickman/src/Maze/wall.luau" }
					),
					-- Supporting chore coupled by depends_on
					[".trackers/pickman/issues/c0012/c0012.md"] = issue(
						"c0012",
						PREPARED,
						"ready",
						"",
						"depends_on: [f0011]\nsize: 100\n",
						{ "pickman/src/Other.luau" }
					),
					-- Two unrelated chores (must NOT be bin-packed)
					[".trackers/pickman/issues/c0020/c0020.md"] = issue(
						"c0020",
						PREPARED,
						"ready",
						"",
						"depends_on: []\nsize: 50\n",
						{ "pickman/src/ChoreA.luau" }
					),
					[".trackers/pickman/issues/c0021/c0021.md"] = issue(
						"c0021",
						PREPARED,
						"ready",
						"",
						"depends_on: []\nsize: 50\n",
						{ "pickman/src/ChoreB.luau" }
					),
					-- Implicit tributaries with overlapping Touched must NOT couple
					[".trackers/pickman/issues/c0022/c0022.md"] = issue(
						"c0022",
						PREPARED,
						"ready",
						"",
						"depends_on: []\ntributary: unsorted\n",
						{ "pickman/src/Shared.luau" }
					),
					[".trackers/pickman/issues/c0023/c0023.md"] = issue(
						"c0023",
						PREPARED,
						"ready",
						"",
						"depends_on: []\ntributary: unsorted\n",
						{ "pickman/src/Shared.luau" }
					),
					[".trackers/pickman/issues/c0024/c0024.md"] = issue(
						"c0024",
						PREPARED,
						"ready",
						"",
						"depends_on: []\ntributary: earlier-work\n",
						{ "pickman/src/Shared2.luau" }
					),
					[".trackers/pickman/issues/c0025/c0025.md"] = issue(
						"c0025",
						PREPARED,
						"ready",
						"",
						"depends_on: []\ntributary: earlier-work\n",
						{ "pickman/src/Shared2.luau" }
					),
					-- Cross-project matching cohort must NOT couple
					[".trackers/pickman/issues/f0026/f0026.md"] = issue(
						"f0026",
						PREPARED,
						"ready",
						"",
						"depends_on: []\ncohort: cross-proj\n",
						{ "pickman/src/Cross.luau" }
					),
					[".trackers/z-nile/issues/f0027/f0027.md"] = issue(
						"f0027",
						PREPARED,
						"ready",
						"",
						"depends_on: []\ncohort: cross-proj\n",
						{ "z-nile/go/cross.go" }
					),
					-- Solo issue even with matching cohort
					[".trackers/pickman/issues/f0030/f0030.md"] = issue(
						"f0030",
						PREPARED,
						"ready",
						"",
						"depends_on: []\nsolo: true\ncohort: maze-x\n",
						{ "pickman/src/Maze/x.luau" }
					),
					-- Issue coupled with an undesigned backlog sibling
					[".trackers/pickman/issues/f0040/f0040.md"] = issue(
						"f0040",
						PREPARED,
						"ready",
						"",
						"depends_on: []\ncohort: pending\n",
						{ "pickman/src/P1.luau" }
					),
					[".trackers/pickman/issues/f0041/f0041.md"] = issue(
						"f0041",
						NEW_ST,
						"draft",
						"",
						"depends_on: []\ncohort: pending\n",
						{ "pickman/src/P2.luau" }
					),
				})
			)
			local before = fixture.git(f.origin, { "rev-parse", "main" })
			local out = trackerfix.trOk(f, f.main, { "raft-plan" })
			t.expect(has(out, "new raft feature coupled-f0010 f0010 f0011 c0012 --project pickman"))
				.toBe(true)
			for _, id in { "c0020", "c0021", "c0022", "c0023", "c0024", "c0025", "f0026", "f0027" } do
				t.expect(has(out, `skip {id}: standalone`)).toBe(true)
			end
			t.expect(has(out, "skip f0030: solo: true")).toBe(true)
			t.expect(has(out, "skip f0040: coupled with f0041")).toBe(true)
			t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(before)
			t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
		end
	)

	it("AC3: proposes fold into an open compatible raft and refuses --apply in main checkout", function()
		local f = trackerfix.new(
			"f0715-plan-fold-apply",
			seedOf({
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc("R0010", "feature", "f0010"),
				[".trackers/pickman/issues/f0010/f0010.md"] = issue(
					"f0010",
					PREPARED,
					"ready",
					"R0010",
					"depends_on: []\ncohort: alpha\n",
					{ "pickman/src/A.luau" }
				),
				[".trackers/pickman/issues/c0011/c0011.md"] = issue(
					"c0011",
					PREPARED,
					"ready",
					"",
					"depends_on: []\ncohort: alpha\n",
					{ "pickman/src/B.luau" }
				),
			})
		)
		local out = trackerfix.trOk(f, f.main, { "raft-plan" })
		t.expect(has(out, "fold R0010 c0011")).toBe(true)

		local refused = trackerfix.tr(f, f.main, { "raft-plan", "--apply" })
		t.expect(refused.ok).toBe(false)
		t.expect(has(refused.stderr, "raft-plan --apply must run inside a worktree")).toBe(true)

		local wt = trackerfix.trOk(f, f.main, { "worktree", "raft-apply" })
		trackerfix.trOk(f, wt, { "raft-plan", "--apply" })
		local after = trackerfix.trOk(f, wt, { "raft-plan" })
		t.expect(after).toBe("raft-plan: nothing to raft (no prepared issue without a raft)")
	end)

	it("AC3: --apply stops at the first refusal while leaving earlier applied proposals committed", function()
		-- Commit R0020/f0020 locally in wt only (not pushed to origin/main) so raft-plan proposes both folds,
		-- then --apply commits proposal 1 (fold R0010 c0011) and stops on proposal 2 (fold R0020 c0021)
		local f = trackerfix.new(
			"f0715-plan-stop-refusal",
			seedOf({
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc("R0010", "feature", "f0010"),
				[".trackers/pickman/issues/f0010/f0010.md"] = issue(
					"f0010",
					PREPARED,
					"ready",
					"R0010",
					"depends_on: []\ncohort: alpha\n",
					{ "pickman/src/A.luau" }
				),
				[".trackers/pickman/issues/c0011/c0011.md"] = issue(
					"c0011",
					PREPARED,
					"ready",
					"",
					"depends_on: []\ncohort: alpha\n",
					{ "pickman/src/B.luau" }
				),
				[".trackers/pickman/issues/c0021/c0021.md"] = issue(
					"c0021",
					PREPARED,
					"ready",
					"",
					"depends_on: []\ncohort: beta\n",
					{ "pickman/src/D.luau" }
				),
			})
		)

		local wt = trackerfix.trOk(f, f.main, { "worktree", "raft-stop" })
		fs.writeDir(`{wt}/.trackers/pickman/rafts/R0020`)
		fs.writeFile(`{wt}/.trackers/pickman/rafts/R0020/R0020.md`, raftDoc("R0020", "feature", "f0020"))
		fs.writeFile(`{wt}/.trackers/pickman/rafts/R0020/check.sh`, CHECK)
		fs.writeDir(`{wt}/.trackers/pickman/issues/f0020`)
		fs.writeFile(
			`{wt}/.trackers/pickman/issues/f0020/f0020.md`,
			issue(
				"f0020",
				PREPARED,
				"ready",
				"R0020",
				"depends_on: []\ncohort: beta\n",
				{ "pickman/src/C.luau" }
			)
		)
		fs.writeFile(`{wt}/.trackers/pickman/issues/f0020/check.sh`, CHECK)
		fixture.git(wt, { "add", "-A" })
		fixture.git(wt, { "commit", "-q", "-m", "tracker: local unpushed R0020" })

		local r = trackerfix.tr(f, wt, { "raft-plan", "--apply" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr, "fold: R0020 is not on origin/main")).toBe(true)
		local after = trackerfix.trOk(f, wt, { "raft-plan" })
		t.expect(has(after, "fold R0010 c0011")).toBe(false)
		t.expect(has(after, "fold R0020 c0021")).toBe(true)
	end)
end)
