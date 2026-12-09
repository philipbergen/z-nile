--!strict
-- f0512 acceptance: optimistic pre-merge staging (`./zn done <R-id> --stage`), affected-gate failure rollback,
-- `trace --check` green after staging, idempotent retry, `restack --continue` on a staged raft (`notePushed`),
-- `work next` offering `stage` before `wait`, immediate in-process `done` on `./zn approve <id>` and
-- `./zn approve --apply <run>` skipping the already-proven gate when `staged.md` matches non-approval tree +
-- `origin/main` HEAD (verified via exact gateLog invocation counts), full-gate fallback when `origin/main` moves,
-- and no auto-merge for backlog or partial multi-member approvals.
-- Requires only @tests/lib/* and @lune/*; fixture under .cache/f0512-optimistic-done.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NAME = "f0512-optimistic-done"
local ROOT = ".trackers/pickman"
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local AGENT_ENV_CLEAR = {
	"ZN_DISPATCH",
	"ZN_HEADLESS",
	"ZN_APPROVE_SESSION",
	"ZN_APPROVE_RUN",
	"ZN_WORKER",
	"CLAUDECODE",
	"AI_AGENT",
	"CURSOR_AGENT",
	"GROK_SESSION_ID",
	"CLAUDE_CODE_SESSION_ID",
	"KIMI_SESSION_ID",
	"KIMI_CODE_SESSION_ID",
	"ANTIGRAVITY_AGENT",
	"ANTIGRAVITY_CONVERSATION_ID",
}

local GH = [=[#!/bin/sh
case "$1 $2" in
  "pr list") case "$*" in *number*) echo 1 ;; esac; exit 0 ;;
  "pr create") echo https://github.com/x/y/pull/1; exit 0 ;;
  "pr edit") exit 0 ;;
  "pr view") echo body; exit 0 ;;
esac
exit 0
]=]

-- Stub affected gate (c0488/done-cas-skip pattern): logs each invocation to $GATE_LOG and passes
-- iff flag.txt trimmed equals "green". Exercises the real `gate: affected` path (`PICKMAN_DONE_GATE=1`)
-- and lets us assert exact gate run counts without running the real test suite inside the fixture.
local STUB_GATE = [=[#!/usr/bin/env bash
set -euo pipefail
if [ -n "${GATE_LOG:-}" ]; then
  echo "gate: $*" >> "$GATE_LOG"
fi
val=""
if [ -f "flag.txt" ]; then
  val="$(tr -d ' \t\r\n' < flag.txt)"
fi
if [ "$val" != "green" ]; then
  echo "stub-gate: flag.txt is '$val' (want green)" >&2
  exit 1
fi
echo "GATE PASSED (affected)"
]=]

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local function say(r: fixture.Result): string
	return (string.gsub(r.stderr .. r.stdout, "\r", ""))
end

local function linesOf(s: string): { string }
	local out = {}
	for line in string.gmatch((string.gsub(s, "\r", "")), "[^\n]+") do
		if line ~= "" then
			table.insert(out, line)
		end
	end
	return out
end

local function issueDoc(id: string, raft: string, risk: string?): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} title`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		`risk: {risk or "easy"}`,
		"emergent: false",
		"design: ready",
		"created: 2026-12-06",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Problem",
		"The staging proof is missing.",
		"",
		"## Solution",
		"Stage before approval and merge on approve.",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Acceptance criteria",
		"- AC1: ok",
		"",
	}, "\n")
end

local function raftDoc(id: string, issues: string, single: boolean?): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} raft`,
		`slug: {id}`,
		`single: {if single == false then "false" else "true"}`,
		`issues: [{issues}]`,
		"design: ready",
		"created: 2026-12-06",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Order & dependencies",
		string.gsub(issues, ", ", "\n"),
		"",
	}, "\n")
end

local fx: trackerfix.Fixture
local env: { [string]: string } = {}
local gateEnv: { [string]: string } = {}
local gateLog = ""
local wt1, wt2, wt3 = "", "", ""

local function gateCount(): number
	if not fs.isFile(gateLog) then
		return 0
	end
	return #linesOf(fs.readFile(gateLog))
end

local function tr(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
	local merged = table.clone(env)
	if extra then
		for k, v in extra do
			merged[k] = v
		end
	end
	return trackerfix.tr(fx, dir, args, merged)
end

local function must(r: fixture.Result, label: string): string
	if not r.ok then
		error(`{label} failed ({r.code}): {say(r)}`, 2)
	end
	return say(r)
end

local function humanApprove(dir: string, args: { string }, yesInput: boolean?): fixture.Result
	local merged: { [string]: string } = {
		PATH = env.PATH,
		HOME = process.env.HOME or "",
		PICKMAN_DONE_GATE = "1",
		GATE_LOG = gateLog,
	}
	for _, k in AGENT_ENV_CLEAR do
		merged[k] = ""
	end
	if yesInput then
		local cmd =
			`yes y | script -q /dev/null sh -c './zn approve {table.concat(args, " ")}; echo "zn-exit=$?"'`
		local r = fixture.exec(dir, "sh", { "-c", cmd }, { env = merged })
		local code = string.match(r.stdout, "zn%-exit=(%d+)")
		return { ok = code == "0", code = tonumber(code or "1") or 1, stdout = r.stdout, stderr = r.stderr }
	end
	local argv = { "-q", "/dev/null", "./zn", "approve" }
	for _, a in args do
		table.insert(argv, a)
	end
	return fixture.exec(dir, "script", argv, { env = merged })
end

local function onOrigin(path: string): string?
	local r = fixture.exec(fx.origin, "git", { "show", `main:{path}` })
	return if r.ok then r.stdout else nil
end

local function notePushedBranch(wt: string)
	local branch = fixture.git(wt, { "symbolic-ref", "--short", "HEAD" })
	local sha = fixture.git(wt, { "rev-parse", "HEAD" })
	fixture.git(wt, { "update-ref", `refs/zn/pushed/{branch}`, sha })
end

-- Keep PICKMAN_DONE_GATE unset during finish calls inside setupReviewedRaft (main.luau:4961-4978).
local function setupReviewedRaft(raftId: string, issueId: string, fileName: string, content: string): string
	must(tr(fx.main, { "ready", raftId }), `ready {raftId}`)
	local wt = string.gsub(must(tr(fx.main, { "worktree", raftId }), `worktree {raftId}`), "%s+$", "")
	must(tr(wt, { "start", raftId }), `start {raftId}`)
	fs.writeFile(`{wt}/{fileName}`, content)
	fixture.git(wt, { "add", fileName })
	fixture.git(wt, { "commit", "-qm", `{issueId}: change {fileName}` })
	must(tr(wt, { "finish", issueId }), `finish {issueId}`)
	fs.writeFile(
		`{wt}/{ROOT}/rafts/active/{raftId}/final-review-001.md`,
		"# Final Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
	)
	fixture.git(wt, { "add", "-A" })
	fixture.git(wt, { "commit", "-qm", `{raftId}: final-review-001` })
	fixture.git(wt, { "push", "-q", "origin", "HEAD" })
	seal.trace(wt, raftId)
	notePushedBranch(wt)
	return wt
end

return t.spec("f0512 optimistic done and merge on approve", function(it)
	it(
		"sets up a tracker fixture with unapproved easy rafts, a 2-member raft, and a backlog issue",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = ".cache/\n.worktree/\nprompt.md\n",
				["flag.txt"] = "red\n",
				["z-nile/check.sh"] = STUB_GATE,
				[`{ROOT}/issues/c0010/c0010.md`] = issueDoc("c0010", "R0010", "easy"),
				[`{ROOT}/issues/c0010/check.sh`] = CHECK,
				[`{ROOT}/issues/c0010/acceptance/.gitkeep`] = "",
				[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0010", true),
				[`{ROOT}/rafts/R0010/check.sh`] = CHECK,
				[`{ROOT}/issues/c0020/c0020.md`] = issueDoc("c0020", "R0020", "easy"),
				[`{ROOT}/issues/c0020/check.sh`] = CHECK,
				[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0020", true),
				[`{ROOT}/rafts/R0020/check.sh`] = CHECK,
				[`{ROOT}/issues/c0030/c0030.md`] = issueDoc("c0030", "", "normal"),
				[`{ROOT}/issues/c0030/check.sh`] = CHECK,
				[`{ROOT}/issues/c0040/c0040.md`] = issueDoc("c0040", "R0030", "easy"),
				[`{ROOT}/issues/c0040/check.sh`] = CHECK,
				[`{ROOT}/rafts/R0030/R0030.md`] = raftDoc("R0030", "c0040", true),
				[`{ROOT}/rafts/R0030/check.sh`] = CHECK,
				[`{ROOT}/issues/c0050/c0050.md`] = issueDoc("c0050", "R0040", "easy"),
				[`{ROOT}/issues/c0050/check.sh`] = CHECK,
				[`{ROOT}/issues/c0051/c0051.md`] = issueDoc("c0051", "R0040", "easy"),
				[`{ROOT}/issues/c0051/check.sh`] = CHECK,
				[`{ROOT}/rafts/R0040/R0040.md`] = raftDoc("R0040", "c0050, c0051", false),
				[`{ROOT}/rafts/R0040/check.sh`] = CHECK,
				[`{ROOT}/issues/c0060/c0060.md`] = issueDoc("c0060", "R0050", "easy"),
				[`{ROOT}/issues/c0060/check.sh`] = CHECK,
				[`{ROOT}/rafts/R0050/R0050.md`] = raftDoc("R0050", "c0060", true),
				[`{ROOT}/rafts/R0050/check.sh`] = CHECK,
			}
			fx = trackerfix.new(NAME, seed)
			local bin = `{fx.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(`{bin}/gh`, GH)
			fixture.exec(fx.main, "chmod", { "+x", `{bin}/gh` })
			env = { PATH = `{bin}:{process.env.PATH or ""}` }
			gateLog = `{fx.base}/gate.log`
			gateEnv = { PICKMAN_DONE_GATE = "1", GATE_LOG = gateLog }
			local prep = `{fx.base}/strip`
			fixture.git(fx.main, { "clone", "-q", fx.origin, prep })
			for _, id in { "c0010", "c0020", "c0030", "c0040", "c0050", "c0051", "c0060" } do
				fixture.git(prep, { "rm", "-q", "-f", `{ROOT}/issues/{id}/approval.md` })
			end
			fixture.git(prep, { "commit", "-qm", "strip approvals" })
			fixture.git(prep, { "push", "-q", "origin", "HEAD:main" })
			fixture.git(fx.main, { "pull", "-q", "origin", "main" })
			t.expect(onOrigin(`{ROOT}/issues/c0010/approval.md`)).toBe(nil)
		end
	)

	it(
		"work next returns stage before wait on an unstaged reviewed raft, and done --stage rolls back merge and promotion cleanly without writing staged.md when affected gate fails",
		function()
			wt1 = setupReviewedRaft("R0010", "c0010", "alpha.txt", "one\n")
			-- Branch merges cleanly with origin/main (flag.txt is still "red"), so work next must offer "stage"
			local wnBefore =
				must(tr(wt1, { "work", "next", "R0010", "--one" }, gateEnv), "work next unstaged")
			t.expect(has(wnBefore, "stage")).toBe(true)
			t.expect(has(wnBefore, "wait")).toBe(false)
			-- done --stage runs merge rehearsal + acceptance/ move + STUB_GATE -> fails because flag.txt is "red"
			local beforeGate = gateCount()
			local failed = tr(wt1, { "done", "R0010", "--stage" }, gateEnv)
			t.expect(failed.ok).toBe(false)
			t.expect(gateCount() - beforeGate).toBe(1)
			-- Verify rollback() restored top layer branch, removed done/ and promoted spec dirs, and wrote no staged.md
			t.expect(fixture.git(wt1, { "symbolic-ref", "--short", "HEAD" })).toBe("R0010/1/c0010")
			t.expect(fixture.git(wt1, { "status", "--porcelain" })).toBe("")
			t.expect(fs.isDir(`{wt1}/{ROOT}/rafts/done/R0010`)).toBe(false)
			t.expect(fs.isDir(`{wt1}/pickman/tests/acceptance/c0010`)).toBe(false)
			t.expect(fs.isFile(`{wt1}/{ROOT}/rafts/active/R0010/staged.md`)).toBe(false)
			t.expect(onOrigin(`{ROOT}/rafts/done/R0010/R0010.md`)).toBe(nil)
		end
	)

	it(
		"done --stage succeeds, rolls back cleanly, commits staged.md with trace --check green and idempotent retry, and work next returns wait",
		function()
			-- Flip flag.txt on origin/main to "green" (non-conflicting), then stage R0010
			trackerfix.elsewhere(fx, { ["flag.txt"] = "green\n" }, "make flag green on main")
			local beforeStage = gateCount()
			local staged = must(tr(wt1, { "done", "R0010", "--stage" }, gateEnv), "done R0010 --stage")
			t.expect(has(staged, "staged R0010")).toBe(true)
			t.expect(gateCount() - beforeStage).toBe(1)
			t.expect(fixture.git(wt1, { "symbolic-ref", "--short", "HEAD" })).toBe("R0010/1/c0010")
			t.expect(fixture.git(wt1, { "status", "--porcelain" })).toBe("")
			t.expect(fs.isFile(`{wt1}/{ROOT}/rafts/active/R0010/staged.md`)).toBe(true)
			t.expect(onOrigin(`{ROOT}/rafts/done/R0010/R0010.md`)).toBe(nil)
			-- F1: trace --check must stay green right after staged.md is committed
			must(tr(wt1, { "trace", "R0010", "--check" }), "trace R0010 --check after stage")
			-- F3: second done --stage on unchanged tree/main is idempotent (exit 0, HEAD unchanged, 0 extra gate runs)
			local headAfterStage = fixture.git(wt1, { "rev-parse", "HEAD" })
			local beforeRetry = gateCount()
			local again =
				must(tr(wt1, { "done", "R0010", "--stage" }, gateEnv), "idempotent done R0010 --stage")
			t.expect(has(again, "already staged R0010")).toBe(true)
			t.expect(fixture.git(wt1, { "rev-parse", "HEAD" })).toBe(headAfterStage)
			t.expect(gateCount() - beforeRetry).toBe(0)
			-- Now work next returns wait for owner approval
			local wnAfter =
				must(tr(wt1, { "work", "next", "R0010", "--one" }, gateEnv), "work next after stage")
			t.expect(has(wnAfter, "wait")).toBe(true)
			t.expect(has(wnAfter, "./zn approve c0010")).toBe(true)
		end
	)

	it(
		"approve on a staged active raft immediately invokes done in the same process and skips re-running the affected gate",
		function()
			local beforeApprove = gateCount()
			local approved = must(humanApprove(fx.main, { "c0010" }), "approve c0010")
			t.expect(has(approved, "done: staged proof matches")).toBe(true)
			t.expect(has(approved, "landed R0010")).toBe(true)
			t.expect(gateCount() - beforeApprove).toBe(0)
			t.expect(onOrigin(`{ROOT}/rafts/done/R0010/R0010.md`) ~= nil).toBe(true)
			t.expect(onOrigin(`{ROOT}/issues/done/c0010/approval.md`) ~= nil).toBe(true)
		end
	)

	it(
		"when origin/main advances after staging, approve falls back to full gate and restack --continue works on a conflicting staged raft",
		function()
			wt2 = setupReviewedRaft("R0020", "c0020", "beta.txt", "two\n")
			must(tr(wt2, { "done", "R0020", "--stage" }, gateEnv), "done R0020 --stage")
			-- Advance origin/main with an unrelated file after staging so staged.main no longer matches
			trackerfix.elsewhere(fx, { ["unrelated.txt"] = "moved\n" }, "advance main after staging")
			local beforeFallback = gateCount()
			local approved = must(humanApprove(fx.main, { "c0020" }), "approve c0020 after main moved")
			t.expect(has(approved, "done: staged proof matches")).toBe(false)
			t.expect(has(approved, "landed R0020")).toBe(true)
			t.expect(gateCount() - beforeFallback).toBe(1)
			t.expect(onOrigin(`{ROOT}/rafts/done/R0020/R0020.md`) ~= nil).toBe(true)

			-- F3: conflicting main advance after done --stage still allows restack --continue (notePushed recorded)
			wt3 = setupReviewedRaft("R0030", "c0040", "gamma.txt", "three\n")
			must(tr(wt3, { "done", "R0030", "--stage" }, gateEnv), "done R0030 --stage")
			trackerfix.elsewhere(fx, { ["gamma.txt"] = "main-three\n" }, "conflicting gamma on main")
			local stopped = tr(wt3, { "restack", "R0030" })
			t.expect(stopped.code).toBe(3)
			fs.writeFile(`{wt3}/gamma.txt`, "main-three\nthree\n")
			fixture.git(wt3, { "add", "gamma.txt" })
			must(tr(wt3, { "restack", "R0030", "--continue" }), "restack R0030 --continue after stage")
		end
	)

	it(
		"approve --apply from main lands a staged active raft while backlog and partial multi-member approvals never auto-merge",
		function()
			-- Backlog approval never auto-merges
			local backlogRes = must(humanApprove(fx.main, { "c0030" }), "approve backlog c0030")
			t.expect(has(backlogRes, "landed")).toBe(false)
			t.expect(onOrigin(`{ROOT}/issues/c0030/approval.md`) ~= nil).toBe(true)

			-- Multi-member active raft R0040 (c0050, c0051): approving c0050 alone records & pushes with exact line, no merge;
			-- approving c0051 immediately merges R0040.
			must(tr(fx.main, { "ready", "R0040" }), "ready R0040")
			local wt4 = string.gsub(must(tr(fx.main, { "worktree", "R0040" }), "worktree R0040"), "%s+$", "")
			must(tr(wt4, { "start", "R0040" }), "start R0040 layer 1")
			fs.writeFile(`{wt4}/m1.txt`, "1\n")
			fixture.git(wt4, { "add", "m1.txt" })
			fixture.git(wt4, { "commit", "-qm", "c0050: m1" })
			must(tr(wt4, { "finish", "c0050" }), "finish c0050")
			must(tr(wt4, { "start", "R0040" }), "start R0040 layer 2")
			fs.writeFile(`{wt4}/m2.txt`, "2\n")
			fixture.git(wt4, { "add", "m2.txt" })
			fixture.git(wt4, { "commit", "-qm", "c0051: m2" })
			must(tr(wt4, { "finish", "c0051" }), "finish c0051")
			fs.writeFile(
				`{wt4}/{ROOT}/rafts/active/R0040/final-review-001.md`,
				"# Final Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
			)
			fixture.git(wt4, { "add", "-A" })
			fixture.git(wt4, { "commit", "-qm", "R0040: final-review-001" })
			fixture.git(wt4, { "push", "-q", "origin", "HEAD" })
			seal.trace(wt4, "R0040")
			notePushedBranch(wt4)
			must(tr(wt4, { "done", "R0040", "--stage" }, gateEnv), "done R0040 --stage")

			local partial = must(humanApprove(fx.main, { "c0050" }), "approve c0050 partial")
			t.expect(has(partial, "landed R0040")).toBe(false)
			local partialLines = linesOf(partial)
			t.expect(partialLines[#partialLines])
				.toBe("It lands with R0040: pushed to R0040/2/c0051, nothing to publish.")
			t.expect(onOrigin(`{ROOT}/rafts/done/R0040/R0040.md`)).toBe(nil)

			local finalApp = must(humanApprove(fx.main, { "c0051" }), "approve c0051 completes R0040")
			t.expect(has(finalApp, "landed R0040")).toBe(true)
			t.expect(onOrigin(`{ROOT}/rafts/done/R0040/R0040.md`) ~= nil).toBe(true)

			-- F5 / R2-F2: ./zn approve --apply <run> from main checkout lands a staged active raft (R0050) in one pass
			local wt5 = setupReviewedRaft("R0050", "c0060", "delta.txt", "five\n")
			must(tr(wt5, { "done", "R0050", "--stage" }, gateEnv), "done R0050 --stage")
			local qOut = must(tr(fx.main, { "approve", "R0050", "--queue" }), "queue R0050")
			local runId = string.match(qOut, "run%s+([%w%-]+)")
				or string.match(qOut, "/z%-approve%s+([%w%-]+)")
			t.expect(runId ~= nil).toBe(true)
			must(
				tr(fx.main, { "approve", "--ruling", runId :: string, "c0060", "approve" }),
				"ruling c0060 approve"
			)
			local beforeApply = gateCount()
			local applied = must(humanApprove(fx.main, { "--apply", runId :: string }, true), "apply runId")
			t.expect(has(applied, "landed R0050")).toBe(true)
			t.expect(gateCount() - beforeApply).toBe(0)
			t.expect(onOrigin(`{ROOT}/rafts/done/R0050/R0050.md`) ~= nil).toBe(true)
		end
	)
end)
