--!strict
-- f0715 AC1 & AC2: `work next` checks for coupled open backlog siblings before readying a prepared ticket solo,
-- designs undesigned siblings first, blocks eager solo readying when a sibling is preparing/blocked, emits
-- rafting once the cluster is prepared, reserves solo `ready` for standalone or `solo: true` tickets, and keeps
-- `--on` for unmet dependencies already in a finished active raft.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local PREPARED = "prepared-quiet-copper-falcon"
local NEW_ST = "new-quiet-copper-falcon"
local PREP_ST = "preparing-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local REVIEW = "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n"
local KINDS = { f = "feature", d = "defect", c = "chore" }

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function issue(
	id: string,
	status: string,
	design: string,
	extraFront: string,
	touched: { string }?
): string
	local list = ""
	local paths: { string } = touched or {}
	for _, p in paths do
		list ..= `- \`{p}\`\n`
	end
	return `---\nid: {id}\ntype: {KINDS[string.sub(id, 1, 1)]}\ntitle: {id}\nslug: {id}\nraft: \nidea: challenged\n{extraFront}emergent: false\ndesign: {design}\ncreated: 2026-12-19\nstatus: {status}\n---\n\n# {id}\n\n## Problem\n- {id} needs work.\n\n## Solution\n- Implement {id}.\n\n## Design\n\n### Touched modules\n{list}\n### Affected specs\n\n## Unknowns & experiments\n\n## Regression guard\nOverrides: none\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n`
end

local function seedOf(docs: { [string]: string }): { [string]: string }
	local seed: { [string]: string } = {
		[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
		["pickman/architecture.md"] = "# Architecture\n",
		["z-nile/settings.toml"] = '[gate]\npre_code_approval = "off"\n',
		[".trackers/pickman/tributaries.toml"] = '[[tributary]]\nname = "maze"\npurpose = "maze work"\n',
	}
	for path, text in docs do
		seed[path] = text
		seed[(string.gsub(path, "/[^/]+$", "/check.sh"))] = CHECK
		seed[(string.gsub(path, "/[^/]+$", "/idea-review-001.md"))] = REVIEW
	end
	return seed
end

local function workNext(f: trackerfix.Fixture, extra: { string }?): string
	local args = { "work", "next" }
	if extra then
		for _, a in extra do
			table.insert(args, a)
		end
	end
	local r = trackerfix.tr(f, f.main, args, { ZN_LIVE = "off" })
	t.expect(r.ok).toBe(true)
	return r.stdout
end

return t.spec("f0715 work next coupled backlog clustering", function(it)
	it("AC1: designs undesigned sibling in a cohort cluster before readying a prepared sibling", function()
		local f = trackerfix.new(
			"f0715-work-cohort-draft",
			seedOf({
				[".trackers/pickman/issues/f0010/f0010.md"] = issue(
					"f0010",
					PREPARED,
					"ready",
					"depends_on: []\ncohort: maze-core\nrisk: normal\n",
					{ "pickman/src/Maze/a.luau" }
				),
				[".trackers/pickman/issues/f0011/f0011.md"] = issue(
					"f0011",
					NEW_ST,
					"draft",
					"depends_on: []\ncohort: maze-core\nrisk: normal\n",
					{ "pickman/src/Maze/b.luau" }
				),
			})
		)
		local out = workNext(f)
		t.expect(has(out, "f0011: draft")).toBe(true)
		t.expect(has(out, "f0010: ready")).toBe(false)
		t.expect(has(out, "cluster")).toBe(true)
		t.expect(has(out, "has no approval")).toBe(false)
	end)

	it("AC1: blocks eager solo ready when a coupled sibling is preparing in another terminal", function()
		local f = trackerfix.new(
			"f0715-work-blocked-sibling",
			seedOf({
				[".trackers/pickman/issues/f0020/f0020.md"] = issue(
					"f0020",
					PREPARED,
					"ready",
					"depends_on: []\ntributary: maze\nrisk: normal\n",
					{ "pickman/src/Maze" }
				),
				[".trackers/pickman/issues/f0021/f0021.md"] = issue(
					"f0021",
					PREP_ST,
					"draft",
					"depends_on: []\ntributary: maze\nrisk: normal\n",
					{ "pickman/src/Maze/grid.luau" }
				),
			})
		)
		local out = workNext(f)
		t.expect(has(out, "f0020: ready")).toBe(false)
		t.expect(has(out, "waits for coupled sibling f0021")).toBe(true)
		t.expect(has(out, "has no approval")).toBe(false)
	end)

	it("AC1: emits rafting once a dependency-chain cluster is fully prepared", function()
		local f = trackerfix.new(
			"f0715-work-raft-cluster",
			seedOf({
				[".trackers/pickman/issues/f0030/f0030.md"] = issue(
					"f0030",
					PREPARED,
					"ready",
					"depends_on: []\nrisk: normal\n",
					{ "pickman/src/Alpha.luau" }
				),
				[".trackers/pickman/issues/c0031/c0031.md"] = issue(
					"c0031",
					PREPARED,
					"ready",
					"depends_on: [f0030]\nrisk: easy\n",
					{ "pickman/src/Beta.luau" }
				),
			})
		)
		local out = workNext(f)
		t.expect(has(out, "rafting")).toBe(true)
		t.expect(has(out, "new raft feature")).toBe(true)
		t.expect(has(out, "f0030")).toBe(true)
		t.expect(has(out, "c0031")).toBe(true)
	end)

	it("AC2: keeps standalone and solo: true prepared issues on solo ./zn ready", function()
		local f = trackerfix.new(
			"f0715-work-standalone-solo",
			seedOf({
				[".trackers/pickman/issues/f0040/f0040.md"] = issue(
					"f0040",
					PREPARED,
					"ready",
					"depends_on: []\ncohort: split\nsolo: true\nrisk: normal\n",
					{ "pickman/src/Solo.luau" }
				),
				[".trackers/pickman/issues/f0041/f0041.md"] = issue(
					"f0041",
					PREPARED,
					"ready",
					"depends_on: []\ncohort: split\nrisk: normal\n",
					{ "pickman/src/Solo.luau" }
				),
			})
		)
		local out = workNext(f)
		t.expect(has(out, "f0040: ready")).toBe(true)
		t.expect(has(out, "./zn ready f0040")).toBe(true)
		t.expect(has(out, "f0040: rafting")).toBe(false)

		-- Standalone non-solo issue (no coupled siblings) also stays on solo ./zn ready
		local f2 = trackerfix.new(
			"f0715-work-standalone-plain",
			seedOf({
				[".trackers/pickman/issues/f0042/f0042.md"] = issue(
					"f0042",
					PREPARED,
					"ready",
					"depends_on: []\nrisk: normal\n",
					{ "pickman/src/Alone.luau" }
				),
			})
		)
		local out2 = workNext(f2)
		t.expect(has(out2, "f0042: ready")).toBe(true)
		t.expect(has(out2, "./zn ready f0042")).toBe(true)
		t.expect(has(out2, "f0042: rafting")).toBe(false)
	end)

	it("AC2: preserves ./zn ready --on when unmet dependency is in a finished active raft", function()
		local f = trackerfix.new(
			"f0715-work-on-base",
			seedOf({
				[".trackers/pickman/issues/f0050/f0050.md"] = issue(
					"f0050",
					PREPARED,
					"ready",
					"depends_on: []\nrisk: easy\n",
					{ "pickman/src/Base.luau" }
				),
				[".trackers/pickman/issues/f0051/f0051.md"] = issue(
					"f0051",
					PREPARED,
					"ready",
					"depends_on: [f0050]\nrisk: normal\n",
					{ "pickman/src/Top.luau" }
				),
			})
		)
		-- Ready f0050 into an active raft, start and finish its layer so f0051 uses --on
		local said = trackerfix.trOk(f, f.main, { "ready", "f0050" })
		local base = string.match(said, "readied (R%d+)") :: string
		t.assert(base ~= nil, "expected active base raft id")
		local wt = trackerfix.trOk(f, f.main, { "worktree", base })
		trackerfix.trOk(f, wt, { "start", base })
		fs.writeDir(`{wt}/pickman/src`)
		fs.writeFile(`{wt}/pickman/src/Base.luau`, "--!strict\nreturn true\n")
		fixture.git(wt, { "add", "pickman/src/Base.luau" })
		fixture.git(wt, { "commit", "-q", "-m", "f0050: base work" })
		trackerfix.trOk(f, wt, { "finish", "f0050" })
		local out = workNext(f)
		t.expect(has(out, `./zn ready f0051 --on {base}`)).toBe(true)
	end)
end)
