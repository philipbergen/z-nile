--!strict
-- c0609 AC4: Luau CLI ceremony switches from origin/main:z-nile/settings.toml:
--   - mutants = "suspended" skips finish's mutants.md refusal (ignored when working-tree only)
--   - lessons_harvest = "suspended" skips --uncovered, --unattributed, and --check (keeping flag validation and search)
--   - pre_code_approval = "off" removes pre-code approval stops in ready, work next, and approve (keeping rework & stale guards)
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function makePreparedDoc(id: string, risk: string, raft: string): string
	return `---\nid: {id}\ntype: chore\ntitle: Sample {id}\nslug: sample-{id}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: {risk}\ncreated: 2026-12-15\nidea: challenged\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}: Sample {id}\n\n## Problem\n- Something needs doing.\n\n## Non-goals\n- None.\n\n## Solution\n- Do the thing.\n\n## Design\nOne change.\n\n### Touched modules\n- \`z-nile/x.luau\`\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- a :: b -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: holds\n\n### Judged\nnone\n\n### Observed\nnone\n\n## Open to the human\nnone\n`
end

local function makeCheck(): string
	return '#!/usr/bin/env bash\nHERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"\nsource "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: holds" true\nfinish\n'
end

local function pushSettings(f: trackerfix.Fixture, text: string?)
	trackerfix.elsewhere(f, {
		["z-nile/settings.toml"] = text or '[tracker]\nmode = "in-repo"\n',
	}, "update settings.toml")
	fixture.git(f.main, { "fetch", "-q", "origin", "main" })
end

return t.spec("c0609 AC4: ceremony switches from origin/main", function(it)
	it(
		"mutants = suspended on origin/main skips finish mutants.md refusal while working-tree switch still refuses",
		function()
			local f = trackerfix.new("c0609-ceremony-mutants", nil, { noLessons = true })
			local id = "c0901"
			local rid = "R0901"
			local issueDir = `.trackers/z-nile/issues/active/{id}`
			local raftDir = `.trackers/z-nile/rafts/active/{rid}`
			trackerfix.elsewhere(f, {
				[`{issueDir}/{id}.md`] = makePreparedDoc(id, "normal", rid),
				[`{issueDir}/check.sh`] = makeCheck(),
				[`{issueDir}/idea-review-001.md`] = "# Idea review 001\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n",
				[`{raftDir}/{rid}.md`] = `---\nid: {rid}\ntype: chore\ntitle: Sample\nslug: sample\nsingle: true\nissues: [{id}]\ndesign: ready\ncreated: 2026-12-15\nstatus: active-quiet-copper-falcon\n---\n\n# {rid}: Sample\n`,
				[`{raftDir}/check.sh`] = makeCheck(),
			}, `tracker: ready {rid} {id}`)
			fixture.git(f.main, { "pull", "-q", "--ff-only", "origin", "main" })
			local wt = trackerfix.trOk(f, f.main, { "worktree", rid })
			fixture.git(wt, { "checkout", "-q", "-b", `{rid}/1/{id}` })
			writeFile(`{wt}/z-nile/sample_c0609.luau`, "--!strict\nreturn 1\n")
			fixture.git(wt, { "add", "z-nile/sample_c0609.luau" })
			fixture.git(wt, { "commit", "-q", "-m", "add code without mutants.md" })

			-- Working-tree-only settings.toml must NOT suspend mutants.md enforcement.
			writeFile(
				`{wt}/z-nile/settings.toml`,
				'[tracker]\nmode = "in-repo"\n\n[gate]\nmutants = "suspended"\n'
			)
			fixture.git(wt, { "add", "z-nile/settings.toml" })
			fixture.git(wt, { "commit", "-q", "-m", "wt-only switch" })
			local r1 = trackerfix.tr(f, wt, { "finish", id })
			t.expect(r1.ok).toBe(false)
			t.expect(has(r1.stderr, "owes mutants.md")).toBe(true)

			-- Remove working-tree edit and push mutants = "suspended" to origin/main -> finish succeeds with suspended note.
			fixture.git(wt, { "reset", "--hard", "HEAD~1" })
			pushSettings(f, '[tracker]\nmode = "in-repo"\n\n[gate]\nmutants = "suspended"\n')
			fixture.git(wt, { "fetch", "-q", "origin", "main" })
			local r2 = trackerfix.tr(f, wt, { "finish", id })
			t.assert(r2.ok, `finish failed with mutants = suspended:\n{r2.stdout}\n{r2.stderr}`)
			t.expect(has(r2.stdout, "mutants.md check suspended")).toBe(true)
		end
	)

	it(
		"lessons_harvest = suspended on origin/main skips --uncovered, --unattributed, and --check while keeping flag validation and search",
		function()
			local f = trackerfix.new("c0609-ceremony-harvest", nil, { noLessons = true })
			local id = "c0902"
			local review =
				"# Review 001: c0902 (design mode)\n\n### F1 [medium] Missing case\nWhere: x\nEvidence: y\nCritique: z\nConsequences: none\nRecommendation: fix\nErred: z-design\nUpstream: none\n\nVerdict: changes\n"
			trackerfix.elsewhere(f, {
				[`.trackers/z-nile/issues/{id}/{id}.md`] = makePreparedDoc(id, "normal", ""),
				[`.trackers/z-nile/issues/{id}/design-review-001.md`] = review,
			}, "add unharvested review")
			fixture.git(f.main, { "pull", "-q", "--ff-only", "origin", "main" })

			-- Working-tree-only switch must NOT skip --uncovered.
			writeFile(
				`{f.main}/z-nile/settings.toml`,
				'[tracker]\nmode = "in-repo"\n\n[gate]\nlessons_harvest = "suspended"\n'
			)
			local r1 = trackerfix.tr(f, f.main, { "lessons", "--uncovered", id })
			t.expect(r1.ok).toBe(false)
			t.expect(has(r1.stdout, "design-review-001")).toBe(true)
			fs.removeFile(`{f.main}/z-nile/settings.toml`)

			-- Committed on origin/main -> --uncovered, --unattributed, and --check exit 0 with SKIP harvest.
			pushSettings(f, '[tracker]\nmode = "in-repo"\n\n[gate]\nlessons_harvest = "suspended"\n')
			for _, flag in { "--uncovered", "--unattributed", "--check" } do
				local args = if flag == "--check" then { "lessons", flag } else { "lessons", flag, id }
				local r = trackerfix.tr(f, f.main, args)
				t.assert(r.ok, `lessons {flag} failed when suspended: {r.stdout}{r.stderr}`)
				t.expect(has(r.stdout, "SKIP harvest")).toBe(true)
			end

			-- Bad flag still exits 2 (usage validation runs before suspension).
			local bad = trackerfix.tr(f, f.main, { "lessons", "--unknown-flag" })
			t.expect(bad.code).toBe(2)

			-- ZN_LESSONS_HARVEST=on overrides suspension and fails on uncovered again.
			local forced = trackerfix.tr(
				f,
				f.main,
				{ "lessons", "--uncovered", id },
				{ ZN_LESSONS_HARVEST = "on" }
			)
			t.expect(forced.ok).toBe(false)
		end
	)

	it(
		"pre_code_approval = off on origin/main removes pre-code stops in ready, work next, and approve while keeping rework and stale-approval guards",
		function()
			local f = trackerfix.new("c0609-ceremony-precode", nil, { noLessons = true })
			local id = "c0903"
			local issueDir = `.trackers/z-nile/issues/{id}`
			trackerfix.elsewhere(f, {
				[`{issueDir}/{id}.md`] = makePreparedDoc(id, "normal", ""),
				[`{issueDir}/check.sh`] = makeCheck(),
				[`{issueDir}/idea-review-001.md`] = "# Idea review 001\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n",
			}, "add prepared normal issue")
			fixture.git(f.main, { "pull", "-q", "--ff-only", "origin", "main" })

			-- Default (pre_code_approval on): ready refuses unapproved normal issue, and approve --queue lists it.
			local rBefore = trackerfix.tr(f, f.main, { "ready", id })
			t.expect(rBefore.ok).toBe(false)
			t.expect(has(rBefore.stderr, "approval")).toBe(true)
			local qBefore = trackerfix.tr(f, f.main, { "approve", "--walk", id, "--queue" })
			t.assert(qBefore.ok, `approve --queue failed: {qBefore.stderr}`)
			t.expect(has(qBefore.stdout, id)).toBe(true)

			-- Working-tree-only switch must NOT bypass pre-code approval.
			writeFile(
				`{f.main}/z-nile/settings.toml`,
				'[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "off"\n'
			)
			local rWt = trackerfix.tr(f, f.main, { "ready", id })
			t.expect(rWt.ok).toBe(false)
			fs.removeFile(`{f.main}/z-nile/settings.toml`)

			-- Committed on origin/main: approve --queue shows nothing waiting, and ready succeeds for unapproved normal issue!
			pushSettings(f, '[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "off"\n')
			fixture.git(f.main, { "pull", "-q", "--ff-only", "origin", "main" })
			local qAfter = trackerfix.tr(f, f.main, { "approve", "--walk", id, "--queue" })
			t.assert(qAfter.ok, `approve --queue after off failed: {qAfter.stderr}`)
			t.expect(has(qAfter.stdout, "no approval (0 guesses)")).toBe(false)

			local rAfter = trackerfix.tr(f, f.main, { "ready", id })
			t.assert(rAfter.ok, `ready failed with pre_code_approval = off: {rAfter.stdout}{rAfter.stderr}`)

			-- After ready, work next does NOT stop with "waits for the person before coding".
			local wn = trackerfix.tr(f, f.main, { "work", "next", id })
			t.assert(wn.ok, `work next failed: {wn.stdout}{wn.stderr}`)
			t.expect(has(wn.stdout, "waits for the person before coding")).toBe(false)

			-- Open rework on a second ticket still blocks ready even when pre_code_approval = "off".
			local idRw = "c0904"
			local rwDir = `.trackers/z-nile/issues/{idRw}`
			trackerfix.elsewhere(f, {
				[`{rwDir}/{idRw}.md`] = makePreparedDoc(idRw, "normal", ""),
				[`{rwDir}/check.sh`] = makeCheck(),
				[`{rwDir}/idea-review-001.md`] = "# Idea review 001\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n",
				[`{rwDir}/rework.md`] = "# Rework\n\n## W1 (2026-12-15, design)\n- guess: none\n- rejected: 000000000000\n- note: fix design\n",
			}, "add issue with rework")
			fixture.git(f.main, { "pull", "-q", "--ff-only", "origin", "main" })
			local rRw = trackerfix.tr(f, f.main, { "ready", idRw })
			t.expect(rRw.ok).toBe(false)
			t.expect(has(rRw.stderr, "rework")).toBe(true)
		end
	)
end)
