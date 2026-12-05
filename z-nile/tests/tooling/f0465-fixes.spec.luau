--!strict
-- R0235 final-review-001 F1-F3 regression tests:
-- F1: unnamed `work next`, `--one`, `work queue`, and `work.activityOf` for open rework (raftless and backlog-raft).
-- F2: `./zn sync` on finished 1-layer and 2-layer rafts after `rework --stage code` (with unrelated main commits),
--     `trace --check` after sync, plus rejecting evil merges during a main merge.
-- F3: post-`stop` pre-code `approve` + re-committed rejected patch, and mid-rework WIP commits on active layers.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")
local work = require("@znile/engine/work")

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

local function issueDoc(id: string, raft: string): string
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
		"risk: normal",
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
		"Concrete design.",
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

local function makeIssue(id: string, overrides: { [string]: any }?): work.IssueFact
	local base: { [string]: any } = {
		id = id,
		root = ROOT,
		kind = "chore",
		status = "new",
		designReady = false,
		draftBlock = "",
		raft = "",
		deps = {},
		added = false,
		level = "normal",
	}
	if overrides then
		for k, v in overrides do
			base[k] = v
		end
	end
	return base :: any
end

local function makeRaft(id: string, issues: { string }, overrides: { [string]: any }?): work.RaftFact
	local base: { [string]: any } = {
		id = id,
		root = ROOT,
		kind = "chore",
		where = "backlog",
		status = "prepared",
		designReady = true,
		depsMet = true,
		issues = issues,
		layers = {},
		stacked = false,
		review = "none",
		finalReview = "none",
		trace = false,
		traceOk = false,
		questions = false,
		holder = "",
		level = "normal",
	}
	if overrides then
		for k, v in overrides do
			base[k] = v
		end
	end
	return base :: any
end

return t.spec("f0465 final-review-001 fixes (F1-F3)", function(it)
	it(
		"F1: unnamed work.decide, --one, queue, and activityOf handle raftless and backlog-raft open reworks",
		function()
			-- 1. Raftless open rework (tier 1): picked by unnamed decide, not hidden in queue
			local rwDesign: work.ReworkOpen = {
				summary = "W1 (design, 2026-11-27T18:00:00Z, guess G1): tighten spec",
				needsIdea = false,
				ideaRecaptured = true,
				ownerNotes = "tighten spec",
				missingGuesses = {},
			}
			local raftless = makeIssue("c0012", { reworkOpen = rwDesign, level = "risky" })
			local inputRaftless: work.Input = {
				rafts = {},
				issues = { raftless },
				branch = "main",
			}
			local d1 = work.decide(inputRaftless)
			t.expect(d1.action).toBe("draft")
			t.expect(d1.ticket).toBe("c0012")
			t.expect(has(d1.why, "tighten spec")).toBe(true)
			t.expect(#work.queue(inputRaftless)).toBe(0)

			-- 2. Backlog-raft member with design: draft (r.block = "c0010 is not design: ready"): NOT fix, offers draft
			local rwIdea: work.ReworkOpen = {
				summary = "W1 (idea, 2026-11-27T18:00:00Z, guess none): rethink goal",
				needsIdea = true,
				ideaRecaptured = false,
				ownerNotes = "rethink goal",
				missingGuesses = {},
			}
			local memberDraft = makeIssue("c0010", { raft = "R0010", reworkOpen = rwIdea, level = "risky" })
			local raftDraft = makeRaft("R0010", { "c0010" }, {
				block = "c0010 is not design: ready (run z-design first)",
				level = "normal",
			})
			t.expect(work.fixable(raftDraft, { memberDraft })).toBe(false)

			local inputRaftDraft: work.Input = {
				rafts = { raftDraft },
				issues = { memberDraft },
				branch = "main",
			}
			local d2 = work.decide(inputRaftDraft)
			t.expect(d2.action).toBe("draft")
			t.expect(d2.raft).toBe("R0010")
			t.expect(d2.ticket).toBe("c0010")
			t.expect(has(d2.why, "rethink goal")).toBe(true)
			t.expect(has(d2.why, "./zn idea c0010 --text")).toBe(true)
			t.expect(#work.queue(inputRaftDraft)).toBe(0)

			-- work.activityOf uses member.level and maps un-recaptured idea rework to "idea"
			local act, unit, lvl = work.activityOf(inputRaftDraft, d2)
			t.expect(act).toBe("idea")
			t.expect(unit).toBe("R0010")
			t.expect(lvl).toBe("risky")

			-- Once ideaRecaptured is true, activityOf maps to "design" at member.level
			memberDraft.reworkOpen = {
				summary = rwIdea.summary,
				needsIdea = true,
				ideaRecaptured = true,
				ownerNotes = rwIdea.ownerNotes,
				missingGuesses = {},
			}
			local act2, _, lvl2 = work.activityOf(inputRaftDraft, d2)
			t.expect(act2).toBe("design")
			t.expect(lvl2).toBe("risky")

			-- 3. Backlog-raft member with design: ready and unchanged rejected hash (r.block contains "rework W")
			local memberReady = makeIssue("c0011", {
				raft = "R0011",
				status = "prepared",
				designReady = true,
				reworkOpen = rwDesign,
			})
			local raftReady = makeRaft("R0011", { "c0011" }, {
				block = "c0011: rework W1 (design) is open",
			})
			local d3 = work.decide({ rafts = { raftReady }, issues = { memberReady }, branch = "main" })
			t.expect(d3.action).toBe("draft")
			t.expect(d3.raft).toBe("R0011")
			t.expect(d3.ticket).toBe("c0011")

			-- 4. --one on backlog raft and backlog-raft member returns draft (not none)
			local dOneRaft = work.decide({
				rafts = { raftDraft },
				issues = { memberDraft },
				branch = "main",
				asked = "R0010",
				one = true,
			})
			t.expect(dOneRaft.action).toBe("draft")
			t.expect(dOneRaft.ticket).toBe("c0010")

			local dOneIssue = work.decide({
				rafts = { raftDraft },
				issues = { memberDraft },
				branch = "main",
				asked = "c0010",
				one = true,
			})
			t.expect(dOneIssue.action).toBe("draft")
			t.expect(dOneIssue.ticket).toBe("c0010")
		end
	)

	it(
		"F1 CLI: unnamed work next and --one offer draft (never fix) for raftless and backlog-raft reworks",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			}
			seed[`{ROOT}/issues/c0012/c0012.md`] = issueDoc("c0012", "")
			seed[`{ROOT}/issues/c0012/check.sh`] = CHECK
			seed[`{ROOT}/issues/c0012/design-review-001.md`] = REVIEW
			seed[`{ROOT}/issues/c0012/guesses.md`] =
				`# guesses\n- G1 (design, {TODAY}): Open. Chose: One. Why: Simple.\n`
			seed[`{ROOT}/issues/c0010/c0010.md`] = issueDoc("c0010", "R0010")
			seed[`{ROOT}/issues/c0010/check.sh`] = CHECK
			seed[`{ROOT}/issues/c0010/design-review-001.md`] = REVIEW
			seed[`{ROOT}/issues/c0010/guesses.md`] =
				`# guesses\n- G1 (design, {TODAY}): Open. Chose: One. Why: Simple.\n`
			seed[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0010")
			seed[`{ROOT}/rafts/R0010/check.sh`] = CHECK

			local fx = trackerfix.new("f0465-fixes-f1-cli", seed)
			local bin = `{fx.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(`{bin}/gh`, GH)
			process.exec("chmod", { "+x", `{bin}/gh` })

			local function envWith(): { [string]: string }
				local e = table.clone(TERMINAL)
				e.PATH = `{bin}:{process.env.PATH or ""}`
				e.HOME = process.env.HOME or ""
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

			-- Rework both: R0010/c0010 at idea stage, raftless c0012 at design stage
			expectOk(
				human(
					fx.main,
					{ "rework", "c0010", "--stage", "idea", "--guess", "G1", "--note", "rethink c0010" }
				),
				"rework c0010 idea"
			)
			expectOk(
				human(
					fx.main,
					{ "rework", "c0012", "--stage", "design", "--guess", "G1", "--note", "tighten c0012" }
				),
				"rework c0012 design"
			)

			-- Unnamed work next picks backlog-raft rework R0010/c0010 as draft (NOT fix / z-raft!)
			local wn1 = expectOk(tr(fx.main, { "work", "next" }), "unnamed work next R0010")
			t.expect(has(wn1, "R0010: draft")).toBe(true)
			t.expect(has(wn1, "rethink c0010")).toBe(true)
			t.expect(has(wn1, "./zn idea c0010 --text")).toBe(true)
			t.expect(has(wn1, "R0010: fix")).toBe(false)

			-- --one on backlog raft R0010 also returns draft (not none)
			local wnOne = expectOk(tr(fx.main, { "work", "next", "R0010", "--one" }), "work next R0010 --one")
			t.expect(has(wnOne, "R0010: draft")).toBe(true)
			t.expect(has(wnOne, "rethink c0010")).toBe(true)

			local q = expectOk(tr(fx.main, { "work", "queue" }), "work queue")
			t.expect(has(q, "c0012")).toBe(false)
			t.expect(has(q, "R0010")).toBe(false)

			local wnOneC12 =
				expectOk(tr(fx.main, { "work", "next", "c0012", "--one" }), "work next c0012 --one")
			t.expect(has(wnOneC12, "c0012: draft")).toBe(true)
			t.expect(has(wnOneC12, "tighten c0012")).toBe(true)

			-- Raftless-only fixture: unnamed work next picks raftless reworked c0012 directly (and queue is empty)
			local fxSolo = trackerfix.new("f0465-fixes-f1-raftless", {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				[`{ROOT}/issues/c0012/c0012.md`] = issueDoc("c0012", ""),
				[`{ROOT}/issues/c0012/check.sh`] = CHECK,
				[`{ROOT}/issues/c0012/design-review-001.md`] = REVIEW,
				[`{ROOT}/issues/c0012/guesses.md`] = `# guesses\n- G1 (design, {TODAY}): Open. Chose: One. Why: Simple.\n`,
			})
			local binSolo = `{fxSolo.base}/bin`
			fs.writeDir(binSolo)
			fs.writeFile(`{binSolo}/gh`, GH)
			process.exec("chmod", { "+x", `{binSolo}/gh` })
			local envSolo = table.clone(TERMINAL)
			envSolo.PATH = `{binSolo}:{process.env.PATH or ""}`
			envSolo.HOME = process.env.HOME or ""
			expectOk(
				fixture.exec(fxSolo.main, "script", {
					"-q",
					"/dev/null",
					"./zn",
					"rework",
					"c0012",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"tighten c0012",
				}, { env = envSolo }),
				"rework solo c0012 design"
			)
			local wnSolo = expectOk(
				trackerfix.tr(fxSolo, fxSolo.main, { "work", "next" }, envSolo),
				"unnamed solo work next"
			)
			t.expect(has(wnSolo, "c0012: draft")).toBe(true)
			t.expect(has(wnSolo, "tighten c0012")).toBe(true)
			local qSolo =
				expectOk(trackerfix.tr(fxSolo, fxSolo.main, { "work", "queue" }, envSolo), "solo work queue")
			t.expect(has(qSolo, "c0012")).toBe(false)
		end
	)

	it(
		"F2 & F3: sync on finished 1-layer and 2-layer rafts preserves rework/trace, rejects evil merges, and post-stop pre-code approve + WIP commits behave properly",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			}
			for _, pair in { { "c0010", "R0010" }, { "c0020", "R0010" }, { "c0030", "R0020" } } do
				local id, raft = pair[1], pair[2]
				seed[`{ROOT}/issues/{id}/{id}.md`] = issueDoc(id, raft)
				seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
				seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
				seed[`{ROOT}/issues/{id}/guesses.md`] =
					`# guesses\n- G1 (build, {TODAY}): Open. Chose: One. Why: Simple.\n`
			end
			seed[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0010, c0020")
			seed[`{ROOT}/rafts/R0010/check.sh`] = CHECK
			seed[`{ROOT}/rafts/R0010/design-review-001.md`] =
				"# Raft Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
			seed[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0030")
			seed[`{ROOT}/rafts/R0020/check.sh`] = CHECK

			local fx = trackerfix.new("f0465-fixes-sync-state", seed)
			local bin = `{fx.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(`{bin}/gh`, GH)
			process.exec("chmod", { "+x", `{bin}/gh` })

			local function envWith(): { [string]: string }
				local e = table.clone(TERMINAL)
				e.PATH = `{bin}:{process.env.PATH or ""}`
				e.HOME = process.env.HOME or ""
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

			expectOk(tr(fx.main, { "ready", "R0020" }), "ready R0020")

			-- Build & finish 1-layer raft R0020/1/c0030
			local wt20 =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0020" }), "worktree R0020"), "%s+$", "")
			expectOk(tr(wt20, { "start", "R0020" }), "start R0020")
			fs.writeFile(`{wt20}/z-nile/f2-c0030.txt`, "rejected v1\n")
			fixture.git(wt20, { "add", "z-nile/f2-c0030.txt" })
			fixture.git(wt20, { "commit", "-qm", "c0030: v1" })
			expectOk(tr(wt20, { "finish", "c0030" }), "finish c0030")

			-- Fill trace.md on R0020/1/c0030 so we can verify `./zn trace R0020 --check` survives `./zn sync`
			local finishSha = string.gsub(fixture.git(wt20, { "rev-parse", "HEAD" }), "%s+$", "")
			local traceDoc = table.concat({
				"# Trace: R0020",
				"",
				`Commit: {finishSha}`,
				"",
				"## Claims",
				"",
				"| claim | design | test | code |",
				"|---|---|---|---|",
				`| c0030:P1: Missing behavior. | {ROOT}/issues/active/c0030/c0030.md:20 | {ROOT}/issues/active/c0030/check.sh:3 | z-nile/f2-c0030.txt:1 |`,
				`| c0030:S1: Add behavior. | {ROOT}/issues/active/c0030/c0030.md:23 | {ROOT}/issues/active/c0030/check.sh:3 | z-nile/f2-c0030.txt:1 |`,
				`| c0030:AC1: behavior holds | {ROOT}/issues/active/c0030/c0030.md:35 | {ROOT}/issues/active/c0030/check.sh:3 | z-nile/f2-c0030.txt:1 |`,
				"",
				"## Source files",
				"",
				"| file | claims |",
				"|---|---|",
				"| z-nile/f2-c0030.txt | c0030:P1, c0030:S1, c0030:AC1 |",
				"",
			}, "\n")
			fs.writeFile(`{wt20}/{ROOT}/rafts/active/R0020/trace.md`, traceDoc)
			expectOk(tr(wt20, { "commit", "-m", "R0020: trace" }), "commit trace")
			expectOk(tr(wt20, { "trace", "R0020", "--check" }), "trace check before sync")

			-- Advance origin/main with a real non-tracker source commit (`z-nile/unrelated-main.luau`),
			-- a tracker bump, AND code rework W1.
			local capWt = string.gsub(
				expectOk(tr(fx.main, { "worktree", "capture-bump" }), "worktree bump"),
				"%s+$",
				""
			)
			expectOk(tr(capWt, { "sync" }), "sync capWt")
			fs.writeFile(`{capWt}/z-nile/unrelated-main.luau`, "--!strict\nreturn 1\n")
			fixture.git(capWt, { "add", "z-nile/unrelated-main.luau" })
			fixture.git(capWt, { "commit", "-qm", "main: unrelated source file" })
			fixture.git(capWt, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main after unrelated source")
			expectOk(
				tr(capWt, { "new", "issue", "c", "unrelated-bump", "--project", "z-nile" }),
				"unrelated bump on main"
			)
			expectOk(
				human(
					fx.main,
					{ "rework", "c0030", "--stage", "code", "--guess", "G1", "--note", "fix 1-layer code" }
				),
				"rework c0030 code"
			)

			-- F2 part 1: ./zn sync on finished 1-layer raft (unpushed AND pushed) keeps `rework`, `trace --check`,
			-- and `trace` skeleton clean (never listing origin/main's unrelated source file)!
			expectOk(tr(wt20, { "sync" }), "sync R0020/1/c0030")
			local wnUnpushed = expectOk(tr(wt20, { "work", "next", "R0020", "--one" }), "work next unpushed")
			t.expect(has(wnUnpushed, ": rework c0030")).toBe(true)
			t.expect(has(wnUnpushed, ": finish c0030")).toBe(false)
			expectOk(tr(wt20, { "trace", "R0020", "--check" }), "trace check after unpushed sync")
			local skelAfterSync = expectOk(tr(wt20, { "trace", "R0020" }), "trace skeleton after sync")
			t.expect(has(skelAfterSync, "z-nile/f2-c0030.txt")).toBe(true)
			t.expect(has(skelAfterSync, "z-nile/unrelated-main.luau")).toBe(false)

			fixture.git(wt20, { "push", "-q", "origin", "R0020/1/c0030" })
			local wnPushed = expectOk(tr(wt20, { "work", "next", "R0020", "--one" }), "work next pushed")
			t.expect(has(wnPushed, ": rework c0030")).toBe(true)
			t.expect(has(wnPushed, ": finish c0030")).toBe(false)
			expectOk(tr(wt20, { "trace", "R0020", "--check" }), "trace check after pushed sync")

			-- F3 part 2: making an unfinished WIP commit while W1 is open fails --check, refuses approve, and shows working in --queue
			fs.writeFile(`{wt20}/z-nile/f2-c0030.txt`, "wip attempt\n")
			expectOk(tr(wt20, { "commit", "-m", "c0030: wip" }), "commit wip")
			local chkWip = tr(wt20, { "approve", "c0030", "--check" })
			t.expect(chkWip.ok).toBe(false)
			t.expect(has(say(chkWip), "rework W1 (code) is still open")).toBe(true)

			local qWip = expectOk(tr(fx.main, { "approve", "R0020", "--queue" }), "queue wip")
			t.expect(has(qWip, "1 still being worked")).toBe(true)

			local appWip = human(wt20, { "approve", "c0030" })
			t.expect(appWip.ok).toBe(false)
			t.expect(has(say(appWip), "rework W1 (code) is still open")).toBe(true)

			-- Finish after sync: must squash cleanly onto merged main (NOT fold unrelated main commits) and close W1
			fs.writeFile(`{wt20}/z-nile/f2-c0030.txt`, "changed v2\n")
			expectOk(tr(wt20, { "commit", "-m", "c0030: v2" }), "commit v2")
			expectOk(tr(wt20, { "finish", "c0030" }), "finish c0030 v2")
			local diffFiles =
				fixture.git(wt20, { "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD" })
			t.expect(has(diffFiles, "z-nile/f2-c0030.txt")).toBe(true)
			t.expect(has(diffFiles, ".trackers/next")).toBe(false)

			-- F2 part 3: evil merge on finished 1-layer raft (merging origin/main while modifying a source file) must NOT count as finished
			expectOk(
				tr(capWt, { "new", "issue", "c", "another-bump", "--project", "z-nile" }),
				"bump main for evil merge"
			)
			fixture.git(wt20, { "fetch", "-q", "origin", "main" })
			fixture.git(wt20, { "merge", "--no-ff", "--no-commit", "origin/main" })
			fs.writeFile(`{wt20}/z-nile/evil-smuggled.txt`, "smuggled\n")
			fixture.git(wt20, { "add", "z-nile/evil-smuggled.txt" })
			fixture.git(wt20, { "commit", "-q", "-m", "Merge origin/main" })
			local wnEvil = expectOk(tr(wt20, { "work", "next", "R0020", "--one" }), "work next evil")
			t.expect(has(wnEvil, ": finish c0030")).toBe(true)

			-- F3 part 1: stop -> pre-code approve (newer timestamp than W1) -> ready -> finish with EXACT rejected patch STILL triggers rework!
			expectOk(tr(fx.main, { "stop", "R0020" }), "stop R0020")
			local prepWt = string.gsub(
				expectOk(tr(fx.main, { "worktree", "prep-c0030-reapprove" }), "worktree prep"),
				"%s+$",
				""
			)
			expectOk(
				tr(prepWt, {
					"guess",
					"c0030",
					"--step",
					"design",
					"--open",
					"Re-approve?",
					"--chose",
					"Yes",
					"--why",
					"Pre-code",
				}),
				"record design guess"
			)
			fixture.git(prepWt, { "add", "-A" })
			fixture.git(prepWt, { "commit", "-q", "-m", "c0030: add design guess" })
			fixture.git(prepWt, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main")
			expectOk(human(fx.main, { "approve", "c0030" }), "pre-code approve c0030 after stop")
			expectOk(tr(fx.main, { "ready", "R0020" }), "re-ready R0020")

			-- Delete stale local/remote layer branch and recreate with the exact same rejected v1 finish commit
			-- (cherry-picking finishSha like ./zn salvage avoids minute-boundary timestamp drift in spend.d).
			fixture.git(fx.main, { "worktree", "remove", "--force", wt20 })
			fixture.git(fx.main, { "branch", "-D", "R0020/1/c0030" })
			fixture.git(fx.main, { "push", "-q", "origin", ":R0020/1/c0030" })
			local wt20b =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0020" }), "re-worktree R0020"), "%s+$", "")
			expectOk(tr(wt20b, { "start", "R0020" }), "restart R0020")
			fixture.git(wt20b, { "reset", "--hard", "HEAD~" })
			fixture.git(wt20b, { "cherry-pick", finishSha })
			fixture.git(wt20b, { "push", "--force-with-lease", "-q", "origin", "R0020/1/c0030" })

			local wnRecommit = expectOk(tr(wt20b, { "work", "next", "R0020", "--one" }), "work next recommit")
			t.expect(has(wnRecommit, "rework c0030")).toBe(true)
			local chkRecommit = tr(wt20b, { "approve", "c0030", "--check" })
			t.expect(chkRecommit.ok).toBe(false)
			t.expect(has(say(chkRecommit), "rework W1 (code) is still open")).toBe(true)

			-- Now change to a new patch -> W1 closes and post-stop pre-code approval holds
			fs.writeFile(`{wt20b}/z-nile/f2-c0030.txt`, "fresh fixed v3\n")
			fixture.git(wt20b, { "add", "z-nile/f2-c0030.txt" })
			fixture.git(wt20b, { "commit", "-qm", "c0030: v3" })
			expectOk(tr(wt20b, { "finish", "c0030" }), "finish v3")
			local wnV3 = expectOk(tr(wt20b, { "work", "next", "R0020", "--one" }), "work next v3")
			t.expect(has(wnV3, "rework c0030")).toBe(false)
			t.expect(has(wnV3, "trace")).toBe(true)
			expectOk(tr(wt20b, { "approve", "c0030", "--check" }), "approve check holds on v3")

			-- F2 part 2: 2-layer raft + unrelated source commit on main + code rework on Layer 2 + ./zn sync:
			-- keeps `rework`, refuses `./zn finish` until `./zn restack`, restack without code edit keeps W1 open,
			-- and real code edit + finish closes W1 without folding origin/main's files into Layer 2.
			expectOk(tr(fx.main, { "ready", "R0010" }), "ready R0010")
			local wt10 =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0010" }), "worktree R0010"), "%s+$", "")
			expectOk(tr(wt10, { "start", "R0010" }), "start R0010 L1")
			fs.writeFile(`{wt10}/z-nile/f2-c0010.txt`, "l1\n")
			fixture.git(wt10, { "add", "z-nile/f2-c0010.txt" })
			fixture.git(wt10, { "commit", "-qm", "c0010: l1" })
			expectOk(tr(wt10, { "finish", "c0010" }), "finish l1")
			expectOk(tr(wt10, { "start", "R0010" }), "start R0010 L2")
			fs.writeFile(`{wt10}/z-nile/f2-c0020.txt`, "l2 v1\n")
			fixture.git(wt10, { "add", "z-nile/f2-c0020.txt" })
			fixture.git(wt10, { "commit", "-qm", "c0020: l2" })
			expectOk(tr(wt10, { "finish", "c0020" }), "finish l2")
			expectOk(tr(capWt, { "sync" }), "sync capWt for L2")
			fs.writeFile(`{capWt}/z-nile/unrelated-main-l2.luau`, "--!strict\nreturn 2\n")
			fixture.git(capWt, { "add", "z-nile/unrelated-main-l2.luau" })
			fixture.git(capWt, { "commit", "-qm", "main: unrelated L2 source" })
			fixture.git(capWt, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main for L2")
			expectOk(
				human(
					fx.main,
					{ "rework", "c0020", "--stage", "code", "--guess", "G1", "--note", "fix L2 code" }
				),
				"rework c0020 code"
			)
			expectOk(tr(wt10, { "sync" }), "sync R0010 L2")
			local wnL2 = expectOk(tr(wt10, { "work", "next", "R0010", "--one" }), "work next L2")
			t.expect(has(wnL2, ": rework c0020")).toBe(true)
			t.expect(has(wnL2, ": finish c0020")).toBe(false)

			-- `./zn finish c0020` on Layer 2 after syncing origin/main ahead of Layer 1 must refuse naming `./zn restack R0010`
			local finL2Refused = tr(wt10, { "finish", "c0020" })
			t.expect(finL2Refused.ok).toBe(false)
			t.expect(has(say(finL2Refused), "./zn restack R0010")).toBe(true)

			-- Restacking without editing c0020 keeps W1 open (patch-id unchanged)
			expectOk(tr(wt10, { "restack", "R0010" }), "restack R0010 without code edit")
			local wnL2AfterRestack =
				expectOk(tr(wt10, { "work", "next", "R0010", "--one" }), "work next L2 after restack")
			t.expect(has(wnL2AfterRestack, ": rework c0020")).toBe(true)

			-- Now make a real code edit on Layer 2 + finish -> W1 closes and Layer 2 diff has only c0020's files
			fs.writeFile(`{wt10}/z-nile/f2-c0020.txt`, "l2 v2 fixed\n")
			fixture.git(wt10, { "add", "z-nile/f2-c0020.txt" })
			fixture.git(wt10, { "commit", "-qm", "c0020: l2 fixed" })
			expectOk(tr(wt10, { "finish", "c0020" }), "finish l2 fixed")
			local l2Diff = fixture.git(wt10, { "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD" })
			t.expect(has(l2Diff, "z-nile/f2-c0020.txt")).toBe(true)
			t.expect(has(l2Diff, "z-nile/unrelated-main-l2.luau")).toBe(false)
			t.expect(has(l2Diff, "rework.md")).toBe(false)
			local wnL2Fixed = expectOk(tr(wt10, { "work", "next", "R0010", "--one" }), "work next L2 fixed")
			t.expect(has(wnL2Fixed, ": rework c0020")).toBe(false)

			-- F2 part 3 (lower-layer sync): advance main, sync Layer 1, restack Layer 2 onto synced Layer 1 -> trace --check passes!
			expectOk(tr(capWt, { "sync" }), "sync capWt for L1")
			fs.writeFile(`{capWt}/z-nile/unrelated-main-l1.luau`, "--!strict\nreturn 3\n")
			fixture.git(capWt, { "add", "z-nile/unrelated-main-l1.luau" })
			fixture.git(capWt, { "commit", "-qm", "main: unrelated L1 source" })
			fixture.git(capWt, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main for L1")
			fixture.git(wt10, { "checkout", "-q", "R0010/1/c0010" })
			expectOk(tr(wt10, { "sync" }), "sync Layer 1 onto main")
			fixture.git(wt10, { "push", "-q", "origin", "R0010/1/c0010" })
			expectOk(tr(wt10, { "restack", "R0010" }), "restack Layer 2 onto synced Layer 1")
			fixture.git(wt10, { "checkout", "-q", "R0010/2/c0020" })
			local l2FinishSha = string.gsub(fixture.git(wt10, { "rev-parse", "HEAD" }), "%s+$", "")
			local r10Trace = table.concat({
				"# Trace: R0010",
				"",
				`Commit: {l2FinishSha}`,
				"",
				"## Claims",
				"",
				"| claim | design | test | code |",
				"|---|---|---|---|",
				`| c0010:P1: Missing behavior. | {ROOT}/issues/active/c0010/c0010.md:20 | {ROOT}/issues/active/c0010/check.sh:3 | z-nile/f2-c0010.txt:1 |`,
				`| c0010:S1: Add behavior. | {ROOT}/issues/active/c0010/c0010.md:23 | {ROOT}/issues/active/c0010/check.sh:3 | z-nile/f2-c0010.txt:1 |`,
				`| c0010:AC1: behavior holds | {ROOT}/issues/active/c0010/c0010.md:35 | {ROOT}/issues/active/c0010/check.sh:3 | z-nile/f2-c0010.txt:1 |`,
				`| c0020:P1: Missing behavior. | {ROOT}/issues/active/c0020/c0020.md:20 | {ROOT}/issues/active/c0020/check.sh:3 | z-nile/f2-c0020.txt:1 |`,
				`| c0020:S1: Add behavior. | {ROOT}/issues/active/c0020/c0020.md:23 | {ROOT}/issues/active/c0020/check.sh:3 | z-nile/f2-c0020.txt:1 |`,
				`| c0020:AC1: behavior holds | {ROOT}/issues/active/c0020/c0020.md:35 | {ROOT}/issues/active/c0020/check.sh:3 | z-nile/f2-c0020.txt:1 |`,
				"",
				"## Source files",
				"",
				"| file | claims |",
				"|---|---|",
				"| z-nile/f2-c0010.txt | c0010:P1, c0010:S1, c0010:AC1 |",
				"| z-nile/f2-c0020.txt | c0020:P1, c0020:S1, c0020:AC1 |",
				"",
			}, "\n")
			fs.writeFile(`{wt10}/{ROOT}/rafts/active/R0010/trace.md`, r10Trace)
			expectOk(tr(wt10, { "commit", "-m", "R0010: trace after L1 sync" }), "commit R0010 trace")
			expectOk(tr(wt10, { "trace", "R0010", "--check" }), "trace check passes after L1 sync + restack")
		end
	)
end)
