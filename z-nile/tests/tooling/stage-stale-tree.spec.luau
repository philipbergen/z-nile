--!strict
-- Tooling regression spec for f0512 (final-review-001 F1, F2, F3, F6):
-- F1: non-approval post-trace change invalidates staged.md in both work next and done-on-approve.
-- F2: done --stage runs raft check.sh and fails cleanly without running the gate or writing staged.md.
-- F3: emergent branch-only member approval.md is excluded identically by done and workread (no stage loop).
-- F6: done --stage refuses detached HEAD and reverts the local stage commit on push failure (preserving prior state).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NAME = "f0512-stage-edge-guards"
local ROOT = ".trackers/pickman"
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK_OK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local CHECK_FAIL = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: fails" false\nfinish\n'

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

local STUB_GATE = [=[#!/usr/bin/env bash
set -euo pipefail
if [ -n "${GATE_LOG:-}" ]; then
  echo "gate: $*" >> "$GATE_LOG"
fi
echo "GATE PASSED (affected)"
]=]

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local function say(r: fixture.Result): string
	return (string.gsub(r.stderr .. r.stdout, "\r", ""))
end

local function issueDoc(id: string, raft: string, emergent: boolean?): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} title`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		"risk: easy",
		`emergent: {if emergent then "true" else "false"}`,
		"design: ready",
		"created: 2026-12-06",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Problem",
		"Edge check.",
		"",
		"## Solution",
		"Pin fail-safes.",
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
local gateLog = ""
local gateEnv: { [string]: string } = {}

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

local function gateCount(): number
	if not fs.isFile(gateLog) then
		return 0
	end
	local n = 0
	for line in string.gmatch(fs.readFile(gateLog), "[^\n]+") do
		if line ~= "" then
			n += 1
		end
	end
	return n
end

local function humanApprove(dir: string, args: { string }): fixture.Result
	local cmdArgs = { "run", `{fx.main}/z-nile/engine/main`, "--", "approve" }
	for _, a in args do
		table.insert(cmdArgs, a)
	end
	local envClear: { [string]: string } = table.clone(env)
	for _, k in AGENT_ENV_CLEAR do
		envClear[k] = ""
	end
	envClear.ZN_TOP = dir
	envClear.ZN_CWD = ""
	envClear.PICKMAN_DONE_GATE = "1"
	envClear.GATE_LOG = gateLog
	local parts: { string } = { "lune" }
	for _, a in cmdArgs do
		table.insert(parts, "'" .. string.gsub(a, "'", "'\\''") .. "'")
	end
	return fixture.exec(dir, "script", { "-q", "/dev/null", "sh", "-c", table.concat(parts, " ") }, {
		env = envClear,
	})
end

local function setupReviewedRaft(raftId: string, issueId: string, file: string): string
	must(tr(fx.main, { "ready", raftId }), `ready {raftId}`)
	local wt = string.gsub(must(tr(fx.main, { "worktree", raftId }), `worktree {raftId}`), "%s+$", "")
	must(tr(wt, { "start", raftId }), `start {raftId}`)
	fs.writeFile(`{wt}/{file}`, "ok\n")
	fixture.git(wt, { "add", file })
	fixture.git(wt, { "commit", "-qm", `{issueId}: change` })
	must(tr(wt, { "finish", issueId }), `finish {issueId}`)
	fs.writeFile(
		`{wt}/{ROOT}/rafts/active/{raftId}/final-review-001.md`,
		"# Final Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
	)
	fixture.git(wt, { "add", "-A" })
	fixture.git(wt, { "commit", "-qm", `{raftId}: final-review-001` })
	fixture.git(wt, { "push", "-q", "origin", "HEAD" })
	seal.trace(wt, raftId)
	return wt
end

return t.spec("f0512 stage edge guards (F1, F2, F3, F6)", function(it)
	it(
		"sets up fixture for stale-tree, failing check.sh, emergent member, and detached/push-fail checks",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = ".cache/\n.worktree/\nprompt.md\n",
				["z-nile/check.sh"] = STUB_GATE,
				[`{ROOT}/issues/c0010/c0010.md`] = issueDoc("c0010", "R0010"),
				[`{ROOT}/issues/c0010/check.sh`] = CHECK_OK,
				[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0010", true),
				[`{ROOT}/rafts/R0010/check.sh`] = CHECK_OK,
				[`{ROOT}/issues/c0020/c0020.md`] = issueDoc("c0020", "R0020"),
				[`{ROOT}/issues/c0020/check.sh`] = CHECK_OK,
				[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0020", true),
				[`{ROOT}/rafts/R0020/check.sh`] = CHECK_FAIL,
				[`{ROOT}/issues/c0030/c0030.md`] = issueDoc("c0030", "R0030"),
				[`{ROOT}/issues/c0030/check.sh`] = CHECK_OK,
				[`{ROOT}/rafts/R0030/R0030.md`] = raftDoc("R0030", "c0030", true),
				[`{ROOT}/rafts/R0030/check.sh`] = CHECK_OK,
				[`{ROOT}/issues/c0040/c0040.md`] = issueDoc("c0040", "R0040"),
				[`{ROOT}/issues/c0040/check.sh`] = CHECK_OK,
				[`{ROOT}/rafts/R0040/R0040.md`] = raftDoc("R0040", "c0040", true),
				[`{ROOT}/rafts/R0040/check.sh`] = CHECK_OK,
				[`{ROOT}/issues/c0501/c0501.md`] = issueDoc("c0501", ""),
				[`{ROOT}/issues/c0502/c0502.md`] = issueDoc("c0502", ""),
				[`{ROOT}/issues/c0503/c0503.md`] = issueDoc("c0503", ""),
				[`{ROOT}/issues/c0504/c0504.md`] = issueDoc("c0504", ""),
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
			for _, id in { "c0010", "c0020", "c0030", "c0040" } do
				fixture.git(prep, { "rm", "-q", "-f", `{ROOT}/issues/{id}/approval.md` })
			end
			fixture.git(prep, { "commit", "-qm", "strip approvals" })
			fixture.git(prep, { "push", "-q", "origin", "HEAD:main" })
			fixture.git(fx.main, { "pull", "-q", "origin", "main" })
			t.expect(fs.isDir(fx.main)).toBe(true)
		end
	)

	it(
		"F1: post-trace edit to raft doc invalidates staged proof in both work next and approve-triggered done",
		function()
			local wt = setupReviewedRaft("R0010", "c0010", "one.txt")
			local beforeStage = gateCount()
			must(tr(wt, { "done", "R0010", "--stage" }, gateEnv), "stage R0010")
			t.expect(gateCount() - beforeStage).toBe(1)

			-- Commit & push a non-approval file accepted by trace.isAllowedAfterTrace (R0010.md)
			local raftDocPath = `{wt}/{ROOT}/rafts/active/R0010/R0010.md`
			fs.writeFile(raftDocPath, fs.readFile(raftDocPath) .. "\n<!-- post-stage note -->\n")
			fixture.git(wt, { "add", "--", `{ROOT}/rafts/active/R0010/R0010.md` })
			fixture.git(wt, { "commit", "-qm", "R0010: post-stage note" })
			fixture.git(wt, { "push", "-q", "origin", "HEAD" })

			-- Trace stays green, yet work next must ask for stage again because non-approval tree changed
			must(tr(wt, { "trace", "R0010", "--check" }), "trace still green")
			local nextOut =
				must(tr(wt, { "work", "next", "R0010", "--one" }, gateEnv), "work next after tree edit")
			t.expect(has(nextOut, "R0010: stage")).toBe(true)

			-- Approving triggers done, must NOT say "staged proof matches", and must run stub gate +1
			local beforeApp = gateCount()
			local appOut = must(humanApprove(fx.main, { "c0010" }), "approve c0010 on stale tree")
			t.expect(has(appOut, "staged proof matches")).toBe(false)
			t.expect(has(appOut, "landed R0010")).toBe(true)
			t.expect(gateCount() - beforeApp).toBe(1)
		end
	)

	it(
		"F2: done --stage fails on a failing raft check.sh without running the gate or writing staged.md",
		function()
			local wt = setupReviewedRaft("R0020", "c0020", "two.txt")
			local beforeGate = gateCount()
			local res = tr(wt, { "done", "R0020", "--stage" }, gateEnv)
			t.expect(res.ok).toBe(false)
			t.expect(has(say(res), "check.sh failed")).toBe(true)
			t.expect(gateCount() - beforeGate).toBe(0)
			t.expect(fs.isFile(`{wt}/{ROOT}/rafts/active/R0020/staged.md`)).toBe(false)
			t.expect((string.gsub(fixture.git(wt, { "status", "--porcelain" }), "%s+$", ""))).toBe("")
			t.expect((string.gsub(fixture.git(wt, { "symbolic-ref", "--short", "HEAD" }), "%s+$", "")))
				.toBe("R0020/1/c0020")
			local nextOut =
				must(tr(wt, { "work", "next", "R0020", "--one" }, gateEnv), "work next after failed check.sh")
			t.expect(has(nextOut, "R0020: stage")).toBe(true)
		end
	)

	it(
		"F3: staged raft with an approved branch-only emergent member answers wait, never stage loop",
		function()
			must(tr(fx.main, { "ready", "R0030" }), "ready R0030")
			local wt = string.gsub(must(tr(fx.main, { "worktree", "R0030" }), "worktree R0030"), "%s+$", "")
			must(tr(wt, { "start", "R0030" }), "start R0030 layer 1")
			fs.writeFile(`{wt}/three.txt`, "ok\n")
			-- Add a branch-only emergent member c0099 (not on origin/main) before finishing layer 1
			local emDir = `{wt}/{ROOT}/issues/active/c0099`
			fs.writeDir(emDir)
			fs.writeFile(`{emDir}/c0099.md`, issueDoc("c0099", "R0030", true))
			fs.writeFile(`{emDir}/check.sh`, CHECK_OK)
			local r30Doc = `{wt}/{ROOT}/rafts/active/R0030/R0030.md`
			local updated = (string.gsub(fs.readFile(r30Doc), "issues: %[c0030%]", "issues: [c0030, c0099]"))
			updated = updated .. "c0099\n"
			fs.writeFile(r30Doc, updated)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "c0030: three + emergent c0099" })
			must(tr(wt, { "finish", "c0030" }), "finish c0030")
			must(tr(wt, { "start", "R0030" }), "start R0030 layer 2")
			fs.writeFile(`{wt}/emergent.txt`, "e\n")
			fixture.git(wt, { "add", "emergent.txt" })
			fixture.git(wt, { "commit", "-qm", "c0099: emergent" })
			must(tr(wt, { "finish", "c0099" }), "finish c0099")
			fs.writeFile(
				`{wt}/{ROOT}/rafts/active/R0030/final-review-001.md`,
				"# Final Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "R0030: final-review-001" })
			fixture.git(wt, { "push", "-q", "origin", "HEAD" })
			seal.trace(wt, "R0030")
			must(tr(wt, { "done", "R0030", "--stage" }, gateEnv), "stage R0030 with emergent c0099")

			-- Approve ONLY the branch-only emergent member c0099 inside the raft worktree (c0030 still waits)
			must(humanApprove(wt, { "c0099" }), "approve emergent c0099")
			-- Both done --stage and work next must agree staged.md still holds (work next returns wait, NOT stage)
			local retryStage = must(tr(wt, { "done", "R0030", "--stage" }, gateEnv), "idempotent stage R0030")
			t.expect(has(retryStage, "already staged R0030")).toBe(true)
			local nextOut = must(
				tr(wt, { "work", "next", "R0030", "--one" }, gateEnv),
				"work next R0030 after emergent approval"
			)
			t.expect(has(nextOut, "R0030: wait")).toBe(true)

			-- R2-F1: staged member lookup uses one batched git cat-file --batch and zero per-issue git show calls
			-- in both done --stage and work next (even with multiple backlog issues in the root)
			local realGit = string.gsub(process.exec("which", { "git" }).stdout, "%s+$", "")
			local spyBin = `{fx.base}/git-spy`
			local gitLog = `{fx.base}/git-spy.log`
			fs.writeDir(spyBin)
			fs.writeFile(
				`{spyBin}/git`,
				`#!/bin/sh\nprintf '%s\n' "$*" >> "{gitLog}"\nexec "{realGit}" "$@"\n`
			)
			fixture.exec(fx.main, "chmod", { "+x", `{spyBin}/git` })
			local spyEnv = table.clone(gateEnv)
			spyEnv.PATH = `{spyBin}:{env.PATH}`

			-- 1. done --stage: exactly 1 cat-file --batch for member lookup, 0 git show after ls-tree or on backlog issues
			if fs.isFile(gitLog) then
				fs.removeFile(gitLog)
			end
			must(tr(wt, { "done", "R0030", "--stage" }, spyEnv), "done --stage R0030 with git spy")
			local doneLogged = fs.readFile(gitLog)
			local doneBatches = 0
			local sawDoneLsTree = false
			local doneIssueShowsAfterLsTree = 0
			local doneBacklogShows = 0
			for line in string.gmatch(doneLogged, "[^\n]+") do
				if has(line, "ls-tree -r -z --full-tree") then
					sawDoneLsTree = true
				elseif sawDoneLsTree and has(line, "cat-file --batch") then
					doneBatches += 1
				elseif
					sawDoneLsTree
					and has(line, "show ")
					and has(line, "/issues/")
					and has(line, ".md")
				then
					doneIssueShowsAfterLsTree += 1
				end
				if has(line, "show ") and string.match(line, "/issues/c050[1-4]/") ~= nil then
					doneBacklogShows += 1
				end
			end
			t.expect(sawDoneLsTree).toBe(true)
			t.expect(doneBatches).toBe(1)
			t.expect(doneIssueShowsAfterLsTree).toBe(0)
			t.expect(doneBacklogShows).toBe(0)

			-- 2. work next: batched lookup from published tip sha, 0 per-issue git show <sha>: calls
			if fs.isFile(gitLog) then
				fs.removeFile(gitLog)
			end
			must(tr(wt, { "work", "next", "R0030", "--one" }, spyEnv), "work next R0030 with git spy")
			local workLogged = fs.readFile(gitLog)
			local sawStagedRead = false
			local batchAfterStaged = 0
			local tipIssueShows = 0
			for line in string.gmatch(workLogged, "[^\n]+") do
				if has(line, "show ") and has(line, "/R0030/staged.md") then
					sawStagedRead = true
				elseif sawStagedRead and has(line, "cat-file --batch") then
					batchAfterStaged += 1
				end
				if
					string.match(line, "show%s+%x%x%x%x%x%x%x%x+:") ~= nil
					and has(line, "/issues/")
					and has(line, ".md")
				then
					tipIssueShows += 1
				end
			end
			t.expect(sawStagedRead).toBe(true)
			t.expect(batchAfterStaged >= 1).toBe(true)
			t.expect(tipIssueShows).toBe(0)
		end
	)

	it(
		"F6: done --stage refuses detached HEAD and reverts local stage commit cleanly on push failure for both first stage and re-stage",
		function()
			local wt = setupReviewedRaft("R0040", "c0040", "four.txt")
			local tip = string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", "")

			-- Detached HEAD at top layer must be refused naming R0040/1/c0040
			fixture.git(wt, { "switch", "--detach", tip })
			local detRes = tr(wt, { "done", "R0040", "--stage" }, gateEnv)
			t.expect(detRes.ok).toBe(false)
			t.expect(has(say(detRes), "R0040/1/c0040")).toBe(true)
			t.expect(has(say(detRes), "detached HEAD")).toBe(true)
			fixture.git(wt, { "switch", "-q", "R0040/1/c0040" })

			-- Prior state 1 (first stage, no staged.md yet): pre-receive hook rejects push
			local hook = `{fx.origin}/hooks/pre-receive`
			fs.writeFile(
				hook,
				"#!/bin/sh\nwhile read o n r; do case \"$r\" in *R0040/1/c0040) echo 'rejected by test' >&2; exit 1 ;; esac; done\nexit 0\n"
			)
			fixture.exec(fx.main, "chmod", { "+x", hook })
			local pushFail = tr(wt, { "done", "R0040", "--stage" }, gateEnv)
			fs.removeFile(hook)
			t.expect(pushFail.ok).toBe(false)
			t.expect(has(say(pushFail), "./zn done R0040 --stage")).toBe(true)
			t.expect((string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))).toBe(tip)
			t.expect(fs.isFile(`{wt}/{ROOT}/rafts/active/R0040/staged.md`)).toBe(false)
			t.expect((string.gsub(fixture.git(wt, { "status", "--porcelain" }), "%s+$", ""))).toBe("")

			-- Rerunning once push works succeeds cleanly and commits the first proof
			must(tr(wt, { "done", "R0040", "--stage" }, gateEnv), "rerun stage R0040 after push fix")
			local firstStageTip = string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", "")
			local firstProof = fixture.git(wt, { "show", `HEAD:{ROOT}/rafts/active/R0040/staged.md` })

			-- Prior state 2 (R2-F2: re-stage after origin/main advances, with older staged.md already committed)
			local adv = `{fx.base}/advance-r0040`
			fixture.git(fx.main, { "clone", "-q", fx.origin, adv })
			fs.writeFile(`{adv}/unrelated-r0040.txt`, "main moved\n")
			fixture.git(adv, { "add", "unrelated-r0040.txt" })
			fixture.git(adv, { "commit", "-qm", "advance main before restage" })
			fixture.git(adv, { "push", "-q", "origin", "HEAD:main" })
			fs.writeFile(
				hook,
				"#!/bin/sh\nwhile read o n r; do case \"$r\" in *R0040/1/c0040) echo 'rejected restage' >&2; exit 1 ;; esac; done\nexit 0\n"
			)
			fixture.exec(fx.main, "chmod", { "+x", hook })
			local restageFail = tr(wt, { "done", "R0040", "--stage" }, gateEnv)
			fs.removeFile(hook)
			t.expect(restageFail.ok).toBe(false)
			t.expect(has(say(restageFail), "./zn done R0040 --stage")).toBe(true)
			t.expect((string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))).toBe(firstStageTip)
			t.expect((string.gsub(fixture.git(wt, { "status", "--porcelain" }), "%s+$", ""))).toBe("")
			t.expect(fixture.git(wt, { "show", `HEAD:{ROOT}/rafts/active/R0040/staged.md` })).toBe(firstProof)
			-- Rerun succeeds cleanly with no dirty-tree refusal
			must(tr(wt, { "done", "R0040", "--stage" }, gateEnv), "rerun restage R0040 after push fix")
		end
	)
end)
