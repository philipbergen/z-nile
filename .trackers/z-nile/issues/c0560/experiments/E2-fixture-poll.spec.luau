--!strict
-- E2: Prove the exact approval-monitor poll command works end-to-end through `./zn run` inside the jailed
-- spec runner (`lune run tests/run`):
-- (1) empty args -> exit 2, (2) unapproved -> exit 124, (3) partial 1/2 on origin/main -> syncs main, exit 124,
-- (4) all 2/2 on origin/main -> syncs main, exit 0, (5) prep worktree branch -> exit 124 then exit 0 without merging main.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local POLL_BODY =
	'[ "$#" -gt 0 ] || exit 2; while true; do git fetch -q origin 2>/dev/null || true; om=$(git rev-parse -q --verify origin/main 2>/dev/null) && [ "$(git branch --show-current)" = main ] && [ "$(git rev-parse HEAD)" != "$om" ] && ./zn sync >/dev/null 2>&1; ok=1; for id in "$@"; do ./zn approve "$id" --check >/dev/null 2>&1 || ok=0; done; [ "$ok" = 1 ] && exit 0; sleep 1; done'

local function issueDoc(id: string, slug: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Fixture {id}`,
		`slug: {slug}`,
		"raft:",
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"risk: normal",
		"created: 2026-12-08",
		"idea: challenged",
		"status: prepared-quiet-copper-falcon",
		"---",
		"",
		`# {id}: Fixture`,
		"",
		"## Problem",
		`- Fixture problem for {id}.`,
		"",
		"## Solution",
		`- Fixture solution for {id}.`,
		"",
		"## Design",
		`- Fixture design for {id}.`,
		"",
		"## Acceptance criteria",
		"### Checked",
		`- AC1: {id} works`,
		"",
		"## Test plan",
		"Mutants: mutants.md",
		"",
	}, "\n")
end

local CHECK_SH = '#!/usr/bin/env bash\ncheck "AC1: ok" true\nfinish\n'

return t.spec("E2 approval monitor fixture poll", function(it)
	it("bounds unapproved polls, syncs main on approval, and never merges a worktree branch", function()
		local f = trackerfix.new("c0560-e2-poll")
		for _, spec in { { id = "c0010", slug = "first-item" }, { id = "c0020", slug = "second-item" } } do
			fs.writeDir(`{f.main}/.trackers/z-nile/issues/{spec.id}`)
			fs.writeFile(
				`{f.main}/.trackers/z-nile/issues/{spec.id}/{spec.id}.md`,
				issueDoc(spec.id, spec.slug)
			)
			fs.writeFile(`{f.main}/.trackers/z-nile/issues/{spec.id}/check.sh`, CHECK_SH)
		end
		fixture.git(f.main, { "add", ".trackers/z-nile/issues/c0010", ".trackers/z-nile/issues/c0020" })
		fixture.git(f.main, { "commit", "-q", "-m", "tracker: prep c0010 c0020" })
		fixture.git(f.main, { "push", "-q", "origin", "main" })
		fixture.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })

		-- Precondition: neither issue is approved yet
		t.expect(trackerfix.tr(f, f.main, { "approve", "c0010", "--check" }).ok).toBe(false)
		t.expect(trackerfix.tr(f, f.main, { "approve", "c0020", "--check" }).ok).toBe(false)

		-- 1. Empty args fails closed with exit 2
		local rEmpty =
			fixture.exec(f.main, "./zn", { "run", "--time", "10", "--", "bash", "-c", POLL_BODY, "_" })
		t.expect(rEmpty.code).toBe(2)

		-- 2. Neither approved -> bounded timeout exit 124
		local rNone = fixture.exec(
			f.main,
			"./zn",
			{ "run", "--time", "2", "--", "bash", "-c", POLL_BODY, "_", "c0010", "c0020" }
		)
		t.expect(rNone.code).toBe(124)

		-- 3. Approve ONLY c0010 in f.other and push to origin/main -> main syncs, still exit 124 because c0020 unapproved
		t.expect(seal.stamp(f.other, "owner")).toBe(2)
		fs.removeFile(`{f.other}/.trackers/z-nile/issues/c0020/approval.md`)
		fixture.git(f.other, { "add", ".trackers/z-nile/issues/c0010/approval.md" })
		fixture.git(f.other, { "commit", "-q", "-m", "tracker: approve c0010" })
		fixture.git(f.other, { "push", "-q", "origin", "main" })

		local rPartial = fixture.exec(
			f.main,
			"./zn",
			{ "run", "--time", "4", "--", "bash", "-c", POLL_BODY, "_", "c0010", "c0020" }
		)
		t.expect(rPartial.code).toBe(124)
		t.expect(fs.isFile(`{f.main}/.trackers/z-nile/issues/c0010/approval.md`)).toBe(true)

		-- 4. Approve c0020 in f.other and push to origin/main -> main syncs and poll exits 0
		t.expect(seal.stamp(f.other, "owner")).toBe(1)
		fixture.git(f.other, { "add", ".trackers/z-nile/issues/c0020/approval.md" })
		fixture.git(f.other, { "commit", "-q", "-m", "tracker: approve c0020" })
		fixture.git(f.other, { "push", "-q", "origin", "main" })

		local rAll = fixture.exec(
			f.main,
			"./zn",
			{ "run", "--time", "15", "--", "bash", "-c", POLL_BODY, "_", "c0010", "c0020" }
		)
		t.expect(rAll.code).toBe(0)

		-- 5. Worktree branch (prep-third-item): never runs ./zn sync (no unsolicited merge), exits 124 unapproved then 0 approved
		local wt = `{f.main}/.worktree/prep-third-item`
		fixture.git(f.main, { "worktree", "add", "-q", "-b", "prep-third-item", wt, "origin/main" })
		fs.writeDir(`{wt}/.trackers/z-nile/issues/c0030`)
		fs.writeFile(`{wt}/.trackers/z-nile/issues/c0030/c0030.md`, issueDoc("c0030", "third-item"))
		fs.writeFile(`{wt}/.trackers/z-nile/issues/c0030/check.sh`, CHECK_SH)
		fixture.git(wt, { "add", ".trackers/z-nile/issues/c0030" })
		fixture.git(wt, { "commit", "-q", "-m", "tracker: prep c0030" })
		local wtHeadBefore = fixture.git(wt, { "rev-parse", "HEAD" })

		-- Advance origin/main from f.other while wt is on prep-third-item
		fs.writeFile(`{f.other}/advance.txt`, "main moved\n")
		fixture.git(f.other, { "add", "advance.txt" })
		fixture.git(f.other, { "commit", "-q", "-m", "advance main" })
		fixture.git(f.other, { "push", "-q", "origin", "main" })

		local rWtUnapp =
			fixture.exec(wt, "./zn", { "run", "--time", "2", "--", "bash", "-c", POLL_BODY, "_", "c0030" })
		t.expect(rWtUnapp.code).toBe(124)
		t.expect(fixture.git(wt, { "rev-parse", "HEAD" })).toBe(wtHeadBefore)

		-- Approve c0030 directly in prep worktree (matching `./zn approve c0030`)
		t.expect(seal.stamp(wt, "owner")).toBe(1)
		fixture.git(wt, { "add", ".trackers/z-nile/issues/c0030/approval.md" })
		fixture.git(wt, { "commit", "-q", "-m", "tracker: approve c0030" })
		local wtHeadApproved = fixture.git(wt, { "rev-parse", "HEAD" })

		local rWtApp =
			fixture.exec(wt, "./zn", { "run", "--time", "15", "--", "bash", "-c", POLL_BODY, "_", "c0030" })
		t.expect(rWtApp.code).toBe(0)
		t.expect(fixture.git(wt, { "rev-parse", "HEAD" })).toBe(wtHeadApproved)
	end)
end)
