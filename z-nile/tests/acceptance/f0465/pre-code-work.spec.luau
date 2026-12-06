--!strict
-- f0465 AC3: on an active raft, ./zn work next hands out no coding action (returns wait) for a normal or risky member
-- that has no layer commit yet unless its approval holds; once its layer has a non-start commit, a build-time guess
-- does not stop work next until done; easy tickets build with no approval.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ROOT = ".trackers/z-nile"
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'
local REVIEW = "# Design Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
local TODAY = os.date("!%Y-%m-%d") :: string

local GH = [=[#!/bin/sh
case "$1 $2" in
  "pr list") case "$*" in *number*) echo 1 ;; esac; exit 0 ;;
  "pr create") echo https://github.com/x/y/pull/1; exit 0 ;;
  "pr edit") exit 0 ;;
  "pr view") echo body; exit 0 ;;
esac
exit 0
]=]

local TERMINAL: { [string]: string } = {
	ZN_DISPATCH = "",
	ZN_APPROVE_SESSION = "",
	ZN_APPROVE_RUN = "",
	ZN_HEADLESS = "",
	ZN_PUBLISH_BROKER = "",
	ZN_PUBLISH_TOKEN = "",
	CLAUDECODE = "",
	AI_AGENT = "",
	CURSOR_AGENT = "",
	GROK_SESSION_ID = "",
	CLAUDE_CODE_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	KIMI_CODE_SESSION_ID = "",
	ANTIGRAVITY_AGENT = "",
	ANTIGRAVITY_CONVERSATION_ID = "",
}

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

local function say(r: fixture.Result): string
	return (string.gsub(r.stderr .. r.stdout, "\r", ""))
end

local function expectOk(r: fixture.Result, what: string): string
	if not r.ok then
		error(`expected {what} to succeed ({r.code}): {say(r)}`, 2)
	end
	return say(r)
end

local function issueDoc(id: string, risk: string, raft: string): string
	local note = if risk == "easy"
		then "\n### Short note\n- Problem: missing\n- Change: add it\n- Files: `z-nile/engine/x.luau`\n- Test: `z-nile/tests/tooling/x.spec.luau`\n- Risk: none\n"
		else ""
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} title`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		"emergent: false",
		"design: ready",
		`risk: {risk}`,
		"size: 20",
		"created: 2026-11-27",
		"idea: challenged",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: {id} title`,
		"",
		"## Problem",
		"Missing behavior.",
		"",
		"## Solution",
		"Add behavior.",
		"",
		"## Design",
		"Concrete design." .. note,
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- spec :: case -> AC1",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"- AC1: behavior holds",
		"",
	}, "\n")
end

local function raftDoc(id: string, issues: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} raft`,
		`slug: {id}`,
		"single: false",
		`issues: [{issues}]`,
		"design: ready",
		"created: 2026-11-27",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: {id} raft`,
		"",
		"## Theme",
		"Test raft.",
		"",
		"## Order & dependencies",
		string.gsub(issues, ", ", "\n"),
		"",
	}, "\n")
end

return t.spec("f0465 work next pre-code approval gate on active rafts", function(it)
	it(
		"AC3: normal member waits before coding when unapproved, proceeds after real layer commit despite build-time guess; easy builds unapproved",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			}
			local function addIssue(id: string, risk: string, raft: string)
				seed[`{ROOT}/issues/{id}/{id}.md`] = issueDoc(id, risk, raft)
				seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
				seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
			end
			addIssue("c0010", "normal", "R0010")
			seed[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0010")
			seed[`{ROOT}/rafts/R0010/check.sh`] = CHECK
			addIssue("c0020", "easy", "R0020")
			seed[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0020")
			seed[`{ROOT}/rafts/R0020/check.sh`] = CHECK

			local fx = trackerfix.new("f0465-pre-code-work", seed)
			-- Remove seeded approval on easy c0020 so we verify easy builds unapproved
			local easyApp = `{fx.main}/{ROOT}/issues/c0020/approval.md`
			if fs.isFile(easyApp) then
				fs.removeFile(easyApp)
				fixture.git(fx.main, { "add", "-A" })
				fixture.git(fx.main, { "commit", "-qm", "drop c0020 approval" })
				fixture.git(fx.main, { "push", "-q", "origin", "HEAD:main" })
			end

			local bin = `{fx.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(`{bin}/gh`, GH)
			process.exec("chmod", { "+x", `{bin}/gh` })

			local function envWith(extra: { [string]: string }?): { [string]: string }
				local e = table.clone(TERMINAL)
				e.PATH = `{bin}:{process.env.PATH or ""}`
				e.HOME = process.env.HOME or ""
				if extra then
					for k, v in extra do
						e[k] = v
					end
				end
				return e
			end
			local function tr(dir: string, args: { string }): fixture.Result
				return trackerfix.tr(fx, dir, args, envWith())
			end
			local function human(dir: string, args: { string }): fixture.Result
				local argv = { "-q", "/dev/null", "./zn" }
				for _, a in args do
					table.insert(argv, a)
				end
				return fixture.exec(dir, "script", argv, { env = envWith() })
			end

			-- Easy raft R0020 readies with no approval and work next immediately offers implement
			expectOk(tr(fx.main, { "ready", "R0020" }), "ready R0020")
			local wEasy = expectOk(tr(fx.main, { "work", "next", "R0020", "--one" }), "work next R0020")
			t.expect(has(wEasy, "implement")).toBe(true)

			-- Normal raft R0010 (already approved by seed): ready R0010, then start layer 1 (onlyStart commit)
			expectOk(tr(fx.main, { "ready", "R0010" }), "ready R0010")
			local wt =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0010" }), "worktree R0010"), "%s+$", "")
			expectOk(tr(wt, { "start", "R0010" }), "start R0010")

			-- Invalidate c0010's approval before any implementation commit (amend start commit so onlyStart=true)
			fs.writeFile(
				`{wt}/{ROOT}/issues/active/c0010/guesses.md`,
				`# guesses\n- G1 (design, {TODAY}): Open. Chose: X. Why: Reason.\n`
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "--amend", "--no-edit", "-q" })

			-- work next on R0010 must return wait (NOT implement) because c0010 is normal, has no implementation commit yet, and approval does not hold
			local wBlocked = expectOk(tr(wt, { "work", "next", "R0010", "--one" }), "work next blocked")
			t.expect(has(wBlocked, "wait")).toBe(true)
			t.expect(has(wBlocked, "./zn approve c0010")).toBe(true)
			t.expect(has(wBlocked, "implement")).toBe(false)

			-- Now approve c0010 on the top layer -> work next offers implement
			fixture.git(wt, { "push", "-f", "-q", "origin", "HEAD" })
			expectOk(human(fx.main, { "approve", "c0010" }), "approve c0010 on layer")
			local wGo = expectOk(tr(wt, { "work", "next", "R0010", "--one" }), "work next approved")
			t.expect(has(wGo, "implement")).toBe(true)

			-- Make a real implementation commit AND record a build-time guess during build
			fs.writeFile(`{wt}/feature.txt`, "impl\n")
			expectOk(
				tr(wt, {
					"guess",
					"c0010",
					"--step",
					"build",
					"--open",
					"Build choice.",
					"--chose",
					"Y.",
					"--why",
					"Works.",
				}),
				"guess c0010"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "impl c0010 with build guess" })

			-- Once the layer has a real commit, the build-time guess does NOT stop work next (offers finish, not wait)
			local wAfter = expectOk(tr(wt, { "work", "next", "R0010", "--one" }), "work next after commit")
			t.expect(has(wAfter, "finish")).toBe(true)
			t.expect(has(wAfter, "wait")).toBe(false)
		end
	)
end)
