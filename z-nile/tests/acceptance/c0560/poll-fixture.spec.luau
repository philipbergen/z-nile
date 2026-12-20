--!strict
-- c0560 AC3: The exact poll command extracted from z-nile/skills/zz-rules/SKILL.md runs through `./zn run`
-- in a fixture repository: fails closed (exit 2) with no issue IDs, exits 124 on --time expiry while
-- unapproved or only partially approved (1 of 2), syncs main and exits 0 once all pending issues pass
-- `./zn approve <id> --check`, and polls in a non-main worktree without merging origin/main.
-- Requires only @tests/lib/* and @lune/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function extractFastMonitor(): (boolean, string)
	local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
	local start = string.find(rules, "\n## Approval monitor on wait\n", 1, true)
	t.assert(start ~= nil, "missing heading: ## Approval monitor on wait")
	local after = (start :: number) + #"\n## Approval monitor on wait\n"
	local nxt = string.find(rules, "\n## ", after, true)
	local sec = string.sub(rules, after, if nxt then nxt - 1 else #rules)
	local cmd = string.match(sec, "```bash\n(.-)\n```")
	t.assert(cmd ~= nil and #(cmd :: string) > 0, "missing fenced ```bash poll command in zz-rules")
	local body = string.match(cmd :: string, "bash %-c '(.-)'")
	if body ~= nil and #(body :: string) > 0 then
		t.assert(string.find(body :: string, "sleep 20", 1, true) ~= nil, "canonical poll body must sleep 20")
		return true, (string.gsub(body :: string, "sleep 20", "sleep 1", 1))
	end
	t.assert(
		string.find(cmd :: string, "./zn run --time 7200 -- ./zn approve --wait --until", 1, true) ~= nil,
		"canonical command must be either bash -c poll loop or ./zn approve --wait"
	)
	return false, ""
end

local function runMonitor(
	isInline: boolean,
	pollBody: string,
	dir: string,
	timeLimit: string,
	deadline: string?,
	ids: { string }
): fixture.Result
	local argv: { string } = if isInline
		then { "run", "--time", timeLimit, "--", "bash", "-c", pollBody, "_" }
		else { "run", "--time", timeLimit, "--", "./zn", "approve", "--wait" }
	if deadline then
		if isInline then
			table.insert(argv, deadline)
		else
			table.insert(argv, "--until")
			table.insert(argv, deadline)
		end
	end
	for _, id in ids do
		table.insert(argv, id)
	end
	return fixture.exec(dir, "./zn", argv)
end

-- c0585: the body takes the 36-hour deadline (epoch seconds) before the ids; an hour ahead never ends these runs
local DEADLINE = tostring(os.time() + 3600)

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

return t.spec("c0560 approval monitor fixture poll", function(it)
	it(
		"fails closed on empty ids, waits until all pending issues pass, and keeps worktrees unmerged",
		function()
			local isInline, pollBody = extractFastMonitor()
			local f = trackerfix.new("c0560-approval-monitor")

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

			-- Precondition: neither issue is approved
			t.expect(trackerfix.tr(f, f.main, { "approve", "c0010", "--check" }).ok).toBe(false)
			t.expect(trackerfix.tr(f, f.main, { "approve", "c0020", "--check" }).ok).toBe(false)

			-- 1. Empty issue list fails closed with exit 2
			local rEmpty =
				runMonitor(isInline, pollBody, f.main, "10", if isInline then nil else DEADLINE, {})
			t.expect(rEmpty.code).toBe(2)

			-- 2. Neither approved -> bounded timeout exit 124
			local rNone = runMonitor(isInline, pollBody, f.main, "2", DEADLINE, { "c0010", "c0020" })
			t.expect(rNone.code).toBe(124)

			-- 3. Approve only c0010 on origin/main -> main syncs c0010, still exits 124 (c0020 pending)
			t.expect(seal.stamp(f.other, "owner")).toBe(2)
			fs.removeFile(`{f.other}/.trackers/z-nile/issues/c0020/approval.md`)
			fixture.git(f.other, { "add", ".trackers/z-nile/issues/c0010/approval.md" })
			fixture.git(f.other, { "commit", "-q", "-m", "tracker: approve c0010" })
			fixture.git(f.other, { "push", "-q", "origin", "main" })

			local rPartial = runMonitor(isInline, pollBody, f.main, "4", DEADLINE, { "c0010", "c0020" })
			t.expect(rPartial.code).toBe(124)
			t.expect(fs.isFile(`{f.main}/.trackers/z-nile/issues/c0010/approval.md`)).toBe(true)

			-- 4. Approve c0020 on origin/main -> main syncs c0020 and poll exits 0
			t.expect(seal.stamp(f.other, "owner")).toBe(1)
			fixture.git(f.other, { "add", ".trackers/z-nile/issues/c0020/approval.md" })
			fixture.git(f.other, { "commit", "-q", "-m", "tracker: approve c0020" })
			fixture.git(f.other, { "push", "-q", "origin", "main" })

			local rAll = runMonitor(isInline, pollBody, f.main, "15", DEADLINE, { "c0010", "c0020" })
			t.expect(rAll.code).toBe(0)

			-- 5. Non-main worktree branch (prep-third-item): never merges origin/main, exits 124 then 0
			local wt = `{f.main}/.worktree/prep-third-item`
			fixture.git(f.main, { "worktree", "add", "-q", "-b", "prep-third-item", wt, "origin/main" })
			fs.writeDir(`{wt}/.trackers/z-nile/issues/c0030`)
			fs.writeFile(`{wt}/.trackers/z-nile/issues/c0030/c0030.md`, issueDoc("c0030", "third-item"))
			fs.writeFile(`{wt}/.trackers/z-nile/issues/c0030/check.sh`, CHECK_SH)
			fixture.git(wt, { "add", ".trackers/z-nile/issues/c0030" })
			fixture.git(wt, { "commit", "-q", "-m", "tracker: prep c0030" })
			local wtHeadBefore = fixture.git(wt, { "rev-parse", "HEAD" })

			-- Advance origin/main while wt is on prep-third-item
			fs.writeFile(`{f.other}/advance.txt`, "main moved\n")
			fixture.git(f.other, { "add", "advance.txt" })
			fixture.git(f.other, { "commit", "-q", "-m", "advance main" })
			fixture.git(f.other, { "push", "-q", "origin", "main" })

			local rWtUnapp = runMonitor(isInline, pollBody, wt, "2", DEADLINE, { "c0030" })
			t.expect(rWtUnapp.code).toBe(124)
			t.expect(fixture.git(wt, { "rev-parse", "HEAD" })).toBe(wtHeadBefore)

			-- Approve c0030 directly in prep worktree (as `./zn approve c0030` does)
			t.expect(seal.stamp(wt, "owner")).toBe(1)
			fixture.git(wt, { "add", ".trackers/z-nile/issues/c0030/approval.md" })
			fixture.git(wt, { "commit", "-q", "-m", "tracker: approve c0030" })
			local wtHeadApproved = fixture.git(wt, { "rev-parse", "HEAD" })

			local rWtApp = runMonitor(isInline, pollBody, wt, "15", DEADLINE, { "c0030" })
			t.expect(rWtApp.code).toBe(0)
			t.expect(fixture.git(wt, { "rev-parse", "HEAD" })).toBe(wtHeadApproved)
		end
	)
end)
