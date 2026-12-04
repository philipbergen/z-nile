--!strict
-- f0465 AC8: ./zn approve --apply <run> runs ./zn rework for each confirmed (y) change ruling, marks outcome
-- `reworked` in applied.tsv, leaves the ticket unchanged on n, refuses a changed contract hash, stops an active
-- raft from main checkout for idea/design change rulings, and preserves --ruling's --lesson/--ask rule.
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

local function issueDoc(id: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} title`,
		`slug: {id}`,
		"raft: ",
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
		"Missing.",
		"",
		"## Solution",
		"Add.",
		"",
		"## Design",
		"Original design.",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- spec :: case -> AC1",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"- AC1: ok",
		"",
	}, "\n")
end

return t.spec("f0465 approve --apply executes change rulings via zn rework", function(it)
	it(
		"AC8: --apply runs rework on y (including multiple change rulings on one ticket), records reworked in applied.tsv, leaves unchanged on n, refuses changed contract, and preserves --ruling lesson/ask check",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			}
			for _, id in { "c0010", "c0011" } do
				seed[`{ROOT}/issues/{id}/{id}.md`] = issueDoc(id)
				seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
				seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
				seed[`{ROOT}/issues/{id}/guesses.md`] =
					`# guesses\n- G1 (design, {TODAY}): Open. Chose: One. Why: Simple.\n- G2 (design, {TODAY}): Second choice. Chose: Two. Why: Fast.\n`
			end
			local fx = trackerfix.new("f0465-approve-apply-rework", seed)
			-- Drop trackerfix's seeded approvals so c0010 and c0011 wait for approval
			for _, id in { "c0010", "c0011" } do
				local p = `{fx.main}/{ROOT}/issues/{id}/approval.md`
				if fs.isFile(p) then
					fs.removeFile(p)
				end
			end
			fixture.git(fx.main, { "add", "-A" })
			fixture.git(fx.main, { "commit", "-qm", "drop seeded approvals" })
			fixture.git(fx.main, { "push", "-q", "origin", "HEAD:main" })

			local function envWith(): { [string]: string }
				local e = table.clone(TERMINAL)
				e.PATH = process.env.PATH or ""
				e.HOME = process.env.HOME or ""
				return e
			end
			local function tr(dir: string, args: { string }): fixture.Result
				return trackerfix.tr(fx, dir, args, envWith())
			end
			local function onTerminal(cwd: string, line: string, answer: string): fixture.Result
				local cmd = `yes '{answer}' | script -q /dev/null sh -c './zn {line}; echo "zn-exit=$?"'`
				local r = fixture.exec(cwd, "sh", { "-c", cmd }, { env = envWith() })
				local code = string.match(r.stdout, "zn%-exit=(%d+)")
				return {
					ok = code == "0",
					code = tonumber(code or "1") or 1,
					stdout = r.stdout,
					stderr = r.stderr,
				}
			end
			local function onOrigin(path: string): string?
				local r = fixture.exec(fx.origin, "git", { "show", `main:{path}` })
				return if r.ok then r.stdout else nil
			end

			-- Queue c0010 and write a change ruling
			local q = expectOk(tr(fx.main, { "approve", "--walk", "c0010", "--queue" }), "queue c0010")
			local runId = string.match(q, "approval run ([%w%-]+):")
			t.expect(runId ~= nil).toBe(true)

			-- NG4: --ruling still refuses --lesson without --ask
			local badRuling = tr(fx.main, {
				"approve",
				"--ruling",
				runId :: string,
				"c0010",
				"change",
				"--stage",
				"design",
				"--guess",
				"G1",
				"--note",
				"use the simpler shape",
				"--lesson",
				"Rule without ask.",
			})
			t.expect(badRuling.ok).toBe(false)
			t.expect(has(say(badRuling), "--lesson and --ask together")).toBe(true)

			-- Two valid change rulings on the same ticket (G1 and G2) in one run
			expectOk(
				tr(fx.main, {
					"approve",
					"--ruling",
					runId :: string,
					"c0010",
					"change",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"use the simpler shape",
					"--lesson",
					"Prefer simpler shape.",
					"--ask",
					"Is a simpler shape enough?",
				}),
				"write change ruling G1"
			)
			expectOk(
				tr(fx.main, {
					"approve",
					"--ruling",
					runId :: string,
					"c0010",
					"change",
					"--stage",
					"design",
					"--guess",
					"G2",
					"--note",
					"avoid premature cache",
					"--lesson",
					"Avoid premature cache.",
					"--ask",
					"Is the cache proven necessary?",
				}),
				"write change ruling G2"
			)

			-- Answer n: nothing written, ticket stays ready, both rulings wait
			local declined = expectOk(onTerminal(fx.main, `approve --apply {runId}`, "n"), "apply n")
			t.expect(has(declined, "2 left waiting")).toBe(true)
			t.expect(onOrigin(`{ROOT}/issues/c0010/rework.md`)).toBe(nil)
			t.expect(has(onOrigin(`{ROOT}/issues/c0010/c0010.md`) or "", "\ndesign: ready\n")).toBe(true)

			-- Answer y: runs ./zn rework for BOTH G1 and G2, writes W1 and W2 with walkthrough run id, records both in applied.tsv
			local applied = expectOk(onTerminal(fx.main, `approve --apply {runId}`, "y"), "apply y")
			t.expect(has(applied, "2 reworked")).toBe(true)
			local rw = onOrigin(`{ROOT}/issues/c0010/rework.md`) or ""
			t.expect(has(rw, "## W1 (design, ")).toBe(true)
			t.expect(has(rw, "## W2 (design, ")).toBe(true)
			t.expect(has(rw, `walkthrough {runId}`)).toBe(true)
			t.expect(has(rw, "- owner: use the simpler shape")).toBe(true)
			t.expect(has(rw, "- owner: avoid premature cache")).toBe(true)
			t.expect(has(onOrigin(`{ROOT}/issues/c0010/c0010.md`) or "", "\ndesign: draft\n")).toBe(true)

			local appliedTsv = fs.readFile(`{fx.main}/.cache/approve/{runId}/applied.tsv`)
			t.expect(has(appliedTsv, "c0010\tG1\treworked\t")).toBe(true)
			t.expect(has(appliedTsv, "c0010\tG2\treworked\t")).toBe(true)

			-- Running --apply again does not re-ask the already applied change ruling
			local second = expectOk(onTerminal(fx.main, `approve --apply {runId}`, "y"), "apply second")
			t.expect(has(second, "no rulings waiting to be applied")).toBe(true)

			-- Changed contract hash since walkthrough is refused on --apply
			local q11 = expectOk(tr(fx.main, { "approve", "--walk", "c0011", "--queue" }), "queue c0011")
			local run11 = string.match(q11, "approval run ([%w%-]+):") :: string
			expectOk(
				tr(fx.main, {
					"approve",
					"--ruling",
					run11,
					"c0011",
					"change",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"change it",
				}),
				"write ruling c0011"
			)
			-- Edit c0011 on origin/main after queueing
			expectOk(tr(fx.other, { "sync" }), "sync other")
			local doc11 = fs.readFile(`{fx.other}/{ROOT}/issues/c0011/c0011.md`)
			fs.writeFile(
				`{fx.other}/{ROOT}/issues/c0011/c0011.md`,
				(string.gsub(doc11, "Original design.", "Changed design."))
			)
			fixture.git(fx.other, { "add", "-A" })
			fixture.git(fx.other, { "commit", "-qm", "edit c0011 design" })
			fixture.git(fx.other, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main")
			local stale = onTerminal(fx.main, `approve --apply {run11}`, "y")
			t.expect(stale.ok).toBe(false)
			t.expect(has(say(stale), "contract changed since the walkthrough")).toBe(true)
			t.expect(onOrigin(`{ROOT}/issues/c0011/rework.md`)).toBe(nil)
		end
	)
end)
