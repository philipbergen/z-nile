--!strict
-- Regression tests for f0482 review findings F1-F4:
-- F1: rework --owner-apply on prep-<slug> (rejected = prepHash), active raft with build guess (code & design),
--     and pre-stop stale --hash verification (exit 4, raft stays active).
-- F2: approve --owner-apply routed through cmd.approve (guessedGap, corrupt approval.md preserved,
--     post-rework same-second timestamp advance + unsynced mainRoot, and chosen.record == false --publish).
-- F3 & F4 DOM: app-owner-fixes.node.js (#t= URL preservation, zero-section questions.md input, partial-answer guard).
-- F4 engine: unsynced mainRoot reading tracker questions.md from origin/main in approvewalk/ownerAnswer.
local contract = require("@znile/engine/contract")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local sendback = require("@znile/engine/sendback")
local serde = require("@lune/serde")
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

local function issueDoc(
	id: string,
	raft: string,
	design: string,
	status: string,
	extraDesign: string?,
	openBlock: string?
): string
	local openText = openBlock or "none"
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} title`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		"emergent: false",
		`design: {design}`,
		"risk: normal",
		"size: 20",
		"created: 2026-11-28",
		"idea: challenged",
		`status: {status}`,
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
		extraDesign or "Concrete design.",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- spec :: case -> AC1",
		"",
		"## Acceptance criteria",
		"- AC1: behavior holds",
		"",
		"## Open to the human",
		openText,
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
		"single: true",
		`issues: [{issues}]`,
		"design: ready",
		"created: 2026-11-28",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: {id} raft`,
		"",
		"## Theme",
		"Theme text.",
		"",
		"## Order & dependencies",
		`1. {issues}`,
		"",
	}, "\n")
end

local function findTicketHash(ap: any, id: string): string?
	for _, th in (ap.themes or {}) do
		for _, rf in (th.rafts or {}) do
			for _, tk in (rf.tickets or {}) do
				if tk.id == id and type(tk.hash) == "string" and #tk.hash == 64 then
					return tk.hash
				end
			end
		end
	end
	return nil
end

local function expectConflict(r: fixture.Result, what: string): string
	if r.code ~= 3 then
		error(`expected {what} to exit 3 (conflict), got {r.code}: {say(r)}`, 2)
	end
	return say(r)
end

local function makeEnv(bin: string, liveDir: string): { [string]: string }
	local e = table.clone(TERMINAL)
	e.PATH = `{bin}:{process.env.PATH or ""}`
	e.HOME = process.env.HOME or ""
	e.ZN_LIVE_DIR = liveDir
	e.ZN_LIVE = ""
	return e
end

return t.spec("f0482 review fixes F1-F4", function(it)
	it(
		"F3 & F4 DOM: bare #t= URL preservation, zero-section free-text input, and partial-answer guard",
		function()
			local r = process.exec("node", {
				`{TOP}/z-nile/tests/tooling/app-owner-fixes.node.js`,
				`{TOP}/z-nile/app`,
			})
			t.expect(r.ok).toBe(true)
			t.expect(has(r.stdout, "app-owner-fixes: ok")).toBe(true)
		end
	)

	it(
		"F1: rework --owner-apply handles prep-<slug> hash, build guesses on active layers, and pre-stop stale hash check",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			}
			-- c0010: draft on origin/main, ready design lives in prep-c0010 worktree
			seed[`{ROOT}/issues/c0010/c0010.md`] = issueDoc("c0010", "", "draft", "new")
			-- c0011: ready on origin/main in raft R0011, will become active with a build guess on its layer
			seed[`{ROOT}/issues/c0011/c0011.md`] = issueDoc("c0011", "R0011", "ready", PREPARED)
			seed[`{ROOT}/issues/c0011/check.sh`] = CHECK
			seed[`{ROOT}/issues/c0011/design-review-001.md`] = REVIEW
			seed[`{ROOT}/rafts/R0011/R0011.md`] = raftDoc("R0011", "c0011")
			seed[`{ROOT}/rafts/R0011/check.sh`] = CHECK

			local fx = trackerfix.new("f0482-f1-rework", seed)
			local bin = `{fx.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(`{bin}/gh`, GH)
			process.exec("chmod", { "+x", `{bin}/gh` })
			local liveDir = `{fx.main}/.cache/live`
			fs.writeDir(liveDir)
			local env = makeEnv(bin, liveDir)
			local function tr(dir: string, args: { string }): fixture.Result
				return trackerfix.tr(fx, dir, args, env)
			end
			local function eng(dir: string, args: { string }, stdin: string?): fixture.Result
				local full = { "run", `{fx.main}/z-nile/engine/main.luau`, "--" }
				for _, a in args do
					table.insert(full, a)
				end
				local e = table.clone(env)
				e.ZN_TOP = dir
				e.ZN_CWD = ""
				return fixture.exec(dir, "lune", full, { env = e, stdin = stdin })
			end

			-- 1a. Build prep-c0010 worktree with design: ready + guesses.md (G1)
			local prepWt = `{fx.main}/.worktree/prep-c0010`
			fixture.git(fx.main, { "worktree", "add", "-q", "-b", "prep-c0010", prepWt, "origin/main" })
			local prepDoc = issueDoc("c0010", "", "ready", PREPARED, "Prep-only ready design.")
			local prepGuess = `# guesses\n- G1 (design, {TODAY}): Choose mode. Chose: Fast. Why: Simple.\n`
			fs.writeFile(`{prepWt}/{ROOT}/issues/c0010/c0010.md`, prepDoc)
			fs.writeFile(`{prepWt}/{ROOT}/issues/c0010/check.sh`, CHECK)
			fs.writeFile(`{prepWt}/{ROOT}/issues/c0010/guesses.md`, prepGuess)
			fixture.git(prepWt, { "add", "--", `{ROOT}/issues/c0010` })
			fixture.git(prepWt, { "commit", "-qm", "c0010: ready design in prep" })
			fixture.git(prepWt, { "push", "-q", "origin", "prep-c0010" })

			-- Refresh approvals.json so we get the exact hash the web UI sends
			expectOk(tr(fx.main, { "board", "-O" }), "refresh approvals for prep-c0010")
			local ap1 = serde.decode("json", fs.readFile(`{fx.main}/.cache/live/approvals.json`))
			local prepHash = findTicketHash(ap1, "c0010")
			t.expect(prepHash ~= nil).toBe(true)

			-- Stale hash on prep-c0010 must exit 3 (conflict) and leave origin/main untouched
			local stalePrep = eng(fx.main, {
				"rework",
				"c0010",
				"--stage",
				"design",
				"--guess",
				"G1",
				"--note",
				"stale attempt",
				"--hash",
				string.rep("0", 64),
				"--owner-apply",
			})
			expectConflict(stalePrep, "stale prep-c0010 rework")
			local noRw = fixture.exec(
				fx.main,
				"git",
				{ "cat-file", "-e", `origin/main:{ROOT}/issues/c0010/rework.md` }
			)
			t.expect(noRw.ok).toBe(false)

			-- Live prepHash + G1 must succeed and record rejected = prepHash
			expectOk(
				eng(fx.main, {
					"rework",
					"c0010",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"rethink prep design",
					"--hash",
					prepHash :: string,
					"--owner-apply",
				}),
				"rework prep-c0010 with prepHash"
			)
			local rwPrepText = fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/c0010/rework.md` })
			local rwPrepEntries, rwPrepErr = sendback.parse(rwPrepText)
			t.expect(rwPrepErr).toBe(nil)
			t.expect(rwPrepEntries ~= nil and #rwPrepEntries == 1).toBe(true)
			t.expect((rwPrepEntries :: { sendback.Entry })[1].rejected).toBe(prepHash)
			t.expect(
				sendback.entryOpen(
					(rwPrepEntries :: { sendback.Entry })[1],
					true,
					prepHash :: string,
					"backlog",
					nil
				)
			).toBe(true)

			-- 1b. Ready R0011, start layer, add a build guess G1 on the layer branch, finish c0011
			expectOk(tr(fx.main, { "ready", "R0011" }), "ready R0011")
			local wt11 =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0011" }), "worktree R0011"), "%s+$", "")
			expectOk(tr(wt11, { "start", "R0011" }), "start R0011")
			expectOk(
				tr(wt11, {
					"guess",
					"c0011",
					"--step",
					"build",
					"--open",
					"Buffer size?",
					"--chose",
					"64 KiB",
					"--why",
					"Bounded memory",
				}),
				"record build guess on R0011 layer"
			)
			fs.writeFile(`{wt11}/z-nile/f1-c0011.txt`, "impl v1\n")
			fixture.git(wt11, { "add", "z-nile/f1-c0011.txt", `{ROOT}/issues/active/c0011/guesses.md` })
			fixture.git(wt11, { "commit", "-qm", "c0011: impl with build guess" })
			expectOk(tr(wt11, { "finish", "c0011" }), "finish c0011")
			fixture.git(fx.main, { "fetch", "-q", "origin" })

			expectOk(tr(fx.main, { "board", "-O" }), "refresh approvals for active c0011")
			local ap2 = serde.decode("json", fs.readFile(`{fx.main}/.cache/live/approvals.json`))
			local activeHash = findTicketHash(ap2, "c0011")
			t.expect(activeHash ~= nil).toBe(true)

			-- Stale hash on --stage code must exit 3 (conflict)
			local staleCode = eng(fx.main, {
				"rework",
				"c0011",
				"--stage",
				"code",
				"--guess",
				"G1",
				"--note",
				"stale code rework",
				"--hash",
				string.rep("a", 64),
				"--owner-apply",
			})
			expectConflict(staleCode, "stale active code rework")

			-- Live hash on --stage code with build guess G1 succeeds
			expectOk(
				eng(fx.main, {
					"rework",
					"c0011",
					"--stage",
					"code",
					"--guess",
					"G1",
					"--note",
					"tighten build guess",
					"--hash",
					activeHash :: string,
					"--owner-apply",
				}),
				"rework active c0011 code with build guess"
			)

			-- Stale hash on --stage design must exit 3 (conflict) BEFORE stopping R0011 (R0011 stays active!)
			local staleDesign = eng(fx.main, {
				"rework",
				"c0011",
				"--stage",
				"design",
				"--guess",
				"G1",
				"--note",
				"stale design rework",
				"--hash",
				string.rep("b", 64),
				"--owner-apply",
			})
			expectConflict(staleDesign, "stale active design rework")
			local stillActive = fixture.exec(
				fx.main,
				"git",
				{ "cat-file", "-e", `origin/main:{ROOT}/issues/active/c0011/c0011.md` }
			)
			t.expect(stillActive.ok).toBe(true)

			-- Live hash on --stage design with build guess G1 succeeds and stops R0011 cleanly
			expectOk(
				eng(fx.main, {
					"rework",
					"c0011",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"redesign c0011",
					"--hash",
					activeHash :: string,
					"--owner-apply",
				}),
				"rework active c0011 design with build guess"
			)
			local backInBacklog =
				fixture.exec(fx.main, "git", { "cat-file", "-e", `origin/main:{ROOT}/issues/c0011/c0011.md` })
			t.expect(backInBacklog.ok).toBe(true)
			local rw11Text = fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/c0011/rework.md` })
			t.expect(has(rw11Text, "redesign c0011")).toBe(true)
		end
	)

	it(
		"F2 & F4: approve --owner-apply enforces cmd.approve guards (guessedGap, corrupt approval.md, post-rework timestamp, unsynced main, --publish) and origin/main tracker questions.md",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			}
			-- c0020: unrecorded Guessed (G1) marker (passes openlist.waiting; guessedGap must refuse)
			seed[`{ROOT}/issues/c0020/c0020.md`] = issueDoc(
				"c0020",
				"",
				"ready",
				PREPARED,
				"Design 20.",
				"- F1: Pick mode?\n  Guessed (agent, 2026-11-28): G1"
			)
			seed[`{ROOT}/issues/c0020/check.sh`] = CHECK
			-- c0021: corrupt approval.md on origin/main (must refuse without wiping)
			seed[`{ROOT}/issues/c0021/c0021.md`] = issueDoc("c0021", "", "ready", PREPARED, "Design 21.")
			seed[`{ROOT}/issues/c0021/check.sh`] = CHECK
			seed[`{ROOT}/issues/c0021/approval.md`] = "corrupt unparseable approval\n"
			-- c0022: reworked then updated on origin/main (same-second timestamp advance + unsynced mainRoot)
			seed[`{ROOT}/issues/c0022/c0022.md`] = issueDoc("c0022", "", "ready", PREPARED, "Design 22 v2.")
			seed[`{ROOT}/issues/c0022/check.sh`] = CHECK
			-- c0023: ready on origin/main, locally approved in worktree without publishing (chosen.record == false)
			seed[`{ROOT}/issues/c0023/c0023.md`] = issueDoc("c0023", "", "ready", PREPARED, "Design 23.")
			seed[`{ROOT}/issues/c0023/check.sh`] = CHECK
			-- c0024: tracker questions.md published to origin/main while mainRoot is unsynced
			seed[`{ROOT}/issues/c0024/c0024.md`] = issueDoc("c0024", "", "draft", "new", "Design 24.")

			local fx = trackerfix.new("f0482-f2-f4", seed)
			local bin = `{fx.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(`{bin}/gh`, GH)
			process.exec("chmod", { "+x", `{bin}/gh` })
			local liveDir = `{fx.main}/.cache/live`
			fs.writeDir(liveDir)
			local env = makeEnv(bin, liveDir)
			local function tr(dir: string, args: { string }): fixture.Result
				return trackerfix.tr(fx, dir, args, env)
			end
			local function eng(dir: string, args: { string }, stdin: string?): fixture.Result
				local full = { "run", `{fx.main}/z-nile/engine/main.luau`, "--" }
				for _, a in args do
					table.insert(full, a)
				end
				local e = table.clone(env)
				e.ZN_TOP = dir
				e.ZN_CWD = ""
				return fixture.exec(dir, "lune", full, { env = e, stdin = stdin })
			end

			local function hashOf(id: string): string
				local docText = fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/{id}/{id}.md` })
				local parts = contract.build(docText, CHECK, {}, nil)
				assert(parts ~= nil, `failed to build contract for {id}`)
				return contract.hash(parts)
			end

			-- 2a. guessedGap refusal
			local rGap = eng(fx.main, {
				"approve",
				"--owner-apply",
				"c0020",
				"--hash",
				hashOf("c0020"),
			})
			local gapOut = expectConflict(rGap, "approve c0020 guessedGap")
			if not has(gapOut, "guesses.md") then
				error(`expected guessedGap message naming guesses.md, got: {gapOut}`)
			end
			local noApp20 = fixture.exec(
				fx.main,
				"git",
				{ "cat-file", "-e", `origin/main:{ROOT}/issues/c0020/approval.md` }
			)
			t.expect(noApp20.ok).toBe(false)

			-- 2b. corrupt approval.md refused without wiping
			local rCorrupt = eng(fx.main, {
				"approve",
				"--owner-apply",
				"c0021",
				"--hash",
				hashOf("c0021"),
			})
			expectConflict(rCorrupt, "approve c0021 corrupt approval.md")
			local stillCorrupt =
				fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/c0021/approval.md` })
			t.expect(stillCorrupt).toBe("corrupt unparseable approval")

			-- 2c. Put rework.md with future/current timestamp + extra commit on origin/main from another worktree
			--     WITHOUT syncing fx.main, plus publish c0024/questions.md on origin/main without syncing fx.main!
			local otherWt = `{fx.base}/other-wt`
			fixture.git(fx.main, { "worktree", "add", "-q", "-b", "other-bump", otherWt, "origin/main" })
			local rwWhen = "2099-01-01T00:00:00Z"
			local rw22 = sendback.append(nil, {
				stage = "design",
				when = rwWhen,
				guess = "none",
				rejected = string.rep("9", 64),
				owner = "older design rejected",
			})
			assert(rw22 ~= nil, "rw22 must render")
			fs.writeFile(`{otherWt}/{ROOT}/issues/c0022/rework.md`, rw22 :: string)
			local q24Text = "## Q1: Pick layout\nChoose one.\n\n- **A**: first\n- **B**: second\n"
			fs.writeFile(`{otherWt}/{ROOT}/issues/c0024/questions.md`, q24Text)
			fixture.git(otherWt, {
				"add",
				"--",
				`{ROOT}/issues/c0022/rework.md`,
				`{ROOT}/issues/c0024/questions.md`,
			})
			if fs.isFile(`{otherWt}/{ROOT}/issues/c0023/approval.md`) then
				fs.removeFile(`{otherWt}/{ROOT}/issues/c0023/approval.md`)
				fixture.git(otherWt, { "rm", "-q", "--", `{ROOT}/issues/c0023/approval.md` })
			end
			fixture.git(
				otherWt,
				{ "commit", "-qm", "origin ahead: rework c0022, questions c0024, unapprove c0023" }
			)
			fixture.git(otherWt, { "push", "-q", "origin", "HEAD:main" })
			fixture.git(fx.main, { "fetch", "-q", "origin" })

			-- Verify fx.main is genuinely behind origin/main and lacks c0024/questions.md on disk
			t.expect(fs.isFile(`{fx.main}/{ROOT}/issues/c0024/questions.md`)).toBe(false)

			-- F4: board -O (approvals.json) MUST see c0024/questions.md from origin/main!
			expectOk(tr(fx.main, { "board", "-O" }), "refresh approvals with unsynced tracker questions.md")
			local apQ = serde.decode("json", fs.readFile(`{fx.main}/.cache/live/approvals.json`))
			local q24Hash: string? = nil
			for _, q in (apQ.questions or {}) do
				if q.id == "c0024" and q.source == "tracker" then
					q24Hash = q.sha256
				end
			end
			t.expect(q24Hash ~= nil).toBe(true)

			-- F4: approve --owner-answer answers c0024 on origin/main even before mainRoot syncs
			local ansPayload = serde.encode("json", { { key = "Q1", choice = "A" } })
			local ansRes = eng(fx.main, {
				"approve",
				"--owner-answer",
				"c0024",
				"--hash",
				q24Hash :: string,
				"--source",
				"tracker",
			}, ansPayload)
			expectOk(ansRes, "owner-answer tracker c0024 on unsynced main")
			local answered24 =
				fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/c0024/questions.md` })
			t.expect(has(answered24, "**Answer:** A")).toBe(true)

			-- Re-verify approvals.json marks c0024 answered (no longer open)
			local apAfterQ = serde.decode("json", fs.readFile(`{fx.main}/.cache/live/approvals.json`))
			local stillOpenQ24 = false
			local sawAnsweredQ24 = false
			for _, q in (apAfterQ.questions or {}) do
				if q.id == "c0024" then
					if q.answered then
						sawAnsweredQ24 = true
					else
						stillOpenQ24 = true
					end
				end
			end
			t.expect(stillOpenQ24).toBe(false)
			t.expect(sawAnsweredQ24).toBe(true)

			-- F2: approve c0022 --owner-apply advances when > rwWhen even in the same second, and fast-forwards main
			expectOk(
				eng(fx.main, {
					"approve",
					"--owner-apply",
					"c0022",
					"--hash",
					hashOf("c0022"),
				}),
				"approve c0022 after rework on unsynced main"
			)
			local app22Text =
				fixture.exec(fx.main, "git", { "show", `origin/main:{ROOT}/issues/c0022/approval.md` }).stdout
			local rows22, parseErr22 = contract.parse(app22Text)
			if not rows22 then
				error(`contract.parse(c0022/approval.md) failed ({parseErr22 or "?"}): {app22Text}`)
			end
			t.expect(#rows22 >= 1).toBe(true)
			t.expect((rows22 :: { contract.Row })[#rows22].when > rwWhen).toBe(true)
			t.expect(fs.isFile(`{fx.main}/{ROOT}/issues/c0022/approval.md`)).toBe(true)

			-- 2d. chosen.record == false (--publish): record approval.md locally in a worktree without pushing to origin/main
			local pubWt = `{fx.main}/.worktree/prep-c0023`
			fixture.git(fx.main, { "worktree", "add", "-q", "-b", "prep-c0023", pubWt, "origin/main" })
			local doc23 = fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/c0023/c0023.md` })
			local parts23 = contract.build(doc23, CHECK, {}, nil)
			assert(parts23 ~= nil, "parts23 must build")
			local h23 = contract.hash(parts23)
			local row23 = contract.render({
				{
					hash = h23,
					when = os.date("!%Y-%m-%dT%H:%M:%SZ") :: string,
					who = "Local Owner",
					parts = contract.partHashes(parts23),
				},
			})
			fs.writeFile(`{pubWt}/{ROOT}/issues/c0023/approval.md`, row23)
			fixture.git(pubWt, { "add", "--", `{ROOT}/issues/c0023/approval.md` })
			fixture.git(pubWt, { "commit", "-qm", "c0023: local unpushed approval" })

			expectOk(
				eng(fx.main, {
					"approve",
					"--owner-apply",
					"c0023",
					"--hash",
					h23,
				}),
				"publish existing worktree approval for c0023"
			)
			local pub23 = fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/c0023/approval.md` })
			t.expect(has(pub23, h23)).toBe(true)
			t.expect(has(pub23, "Local Owner")).toBe(true)
		end
	)
end)
