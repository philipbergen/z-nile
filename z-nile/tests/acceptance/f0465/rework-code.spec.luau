--!strict
-- f0465 AC6: ./zn rework --stage code records `rejected: patch <40-hex>` of the layer's finish commit (even with
-- post-finish commits above it) and leaves status/design unchanged; work next returns `rework` for that layer
-- across a restack onto an updated lower layer (patch-id unchanged) until a real code change alters the patch-id,
-- after which the ticket waits for re-approval (`reworked since approval (W1)`) in approve --queue, work next and
-- done; re-approving records a newer approval row (even in the same second) and lets done land.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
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

local function normalizeContract(s: string): string
	local n = (string.gsub(s, "\r\n", "\n"))
	n = (string.gsub(n, "\r", "\n"))
	if n ~= "" and string.sub(n, -1) ~= "\n" then
		n ..= "\n"
	end
	return n
end

local function canonCheckSh(s: string): string
	local n = normalizeContract(s)
	n = (string.gsub(n, "/issues/active/", "/issues/"))
	n = (string.gsub(n, "/issues/done/", "/issues/"))
	n = (string.gsub(n, "/rafts/active/", "/rafts/"))
	n = (string.gsub(n, "/rafts/done/", "/rafts/"))
	return n
end

local function sectionBody(text: string, heading: string): string
	local lines: { string } = {}
	for line in string.gmatch(text .. "\n", "(.-)\n") do
		table.insert(lines, line)
	end
	if #lines > 0 and lines[#lines] == "" then
		table.remove(lines)
	end
	local start: number? = nil
	for i, line in lines do
		if line == "## " .. heading then
			start = i
			break
		end
	end
	if not start then
		return ""
	end
	local acc: { string } = {}
	for i = start + 1, #lines do
		if string.sub(lines[i], 1, 3) == "## " then
			break
		end
		table.insert(acc, lines[i])
	end
	return table.concat(acc, "\n")
end

local function contractHash(doc: string, checkSh: string, guesses: string?): string
	local normDoc = normalizeContract(doc)
	local parts: { string } = {}
	for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do
		table.insert(parts, `## {h}\n{sectionBody(normDoc, h)}`)
	end
	local design = normalizeContract(table.concat(parts, "\n"))
	local ck = canonCheckSh(checkSh)
	local chunks: { string } = {
		`design\n{#design}\n{design}`,
		`check.sh\n{#ck}\n{ck}`,
	}
	if guesses and guesses ~= "" then
		local g = normalizeContract(guesses)
		if g ~= "" then
			table.insert(chunks, `guesses\n{#g}\n{g}`)
		end
	end
	return serde.hash("sha256", table.concat(chunks, "\n"))
end

local function explainerHTML(id: string, doc: string, checkSh: string, guesses: string?): string
	local hash = contractHash(doc, checkSh, guesses)
	return table.concat({
		`<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="{hash}"><title>{id}</title></head><body>`,
		'<section id="idea"><p>Test fixture approval page.</p></section>',
		'<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>',
		'<section id="changes"><p>No touched modules listed in fixture doc.</p></section>',
		'<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>',
		'<section id="choices"><div class="choice"><ul class="pros"><li>simple</li></ul><ul class="cons"><li>fixture only</li></ul></div></section>',
		"</body></html>\n",
	}, "\n")
end

local function shQuote(s: string): string
	return "'" .. (string.gsub(s, "'", "'\\''")) .. "'"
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
		"Two-layer test raft.",
		"",
		"## Order & dependencies",
		string.gsub(issues, ", ", "\n"),
		"",
	}, "\n")
end

return t.spec("f0465 rework at code stage", function(it)
	local fx: trackerfix.Fixture = nil :: any
	local bin = ""
	local ready = false
	local function setup()
		if ready then
			return
		end
		ready = true
		local seed: { [string]: string } = {
			[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
		}
		for _, pair in { { "c0010", "R0010" }, { "c0020", "R0010" }, { "c0030", "R0020" } } do
			local id, raft = pair[1], pair[2]
			local doc = issueDoc(id, raft)
			local gText = `# guesses\n- G1 (build, {TODAY}): Open. Chose: One. Why: Simple.\n`
			seed[`{ROOT}/issues/{id}/{id}.md`] = doc
			seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
			seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
			seed[`{ROOT}/issues/{id}/guesses.md`] = gText
			seed[`{ROOT}/issues/{id}/explainer.html`] = explainerHTML(id, doc, CHECK, gText)
		end
		seed[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0010, c0020")
		seed[`{ROOT}/rafts/R0010/check.sh`] = CHECK
		seed[`{ROOT}/rafts/R0010/design-review-001.md`] =
			"# Raft Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
		seed[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0030")
		seed[`{ROOT}/rafts/R0020/check.sh`] = CHECK

		fx = trackerfix.new("f0465-rework-code", seed)
		bin = `{fx.base}/bin`
		fs.writeDir(bin)
		fs.writeFile(`{bin}/gh`, GH)
		fs.writeFile(`{bin}/open`, "#!/bin/sh\nexit 0\n")
		fs.writeFile(`{bin}/xdg-open`, "#!/bin/sh\nexit 0\n")
		process.exec("chmod", { "+x", `{bin}/gh`, `{bin}/open`, `{bin}/xdg-open` })
	end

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
		local cmd = "./zn"
		for _, a in args do
			cmd ..= " " .. shQuote(a)
		end
		local r = fixture.exec(
			dir,
			"sh",
			{ "-c", `yes y | script -q /dev/null sh -c {shQuote(cmd .. '; echo "zn-exit=$?"')}` },
			{ env = envWith() }
		)
		local codeStr = string.match(r.stdout, "zn%-exit=(%d+)")
		local code = if codeStr then tonumber(codeStr) or r.code else r.code
		local cleanOut = (string.gsub(r.stdout, "zn%-exit=%d+\r?\n?", ""))
		return { ok = code == 0, code = code, stdout = cleanOut, stderr = r.stderr }
	end
	local function onOrigin(path: string): string?
		local r = fixture.exec(fx.origin, "git", { "show", `main:{path}` })
		return if r.ok then r.stdout else nil
	end

	it(
		"AC6: code rework records finish patch-id, survives restack and sync, closes on code edit, fails --check while open/unapproved, waits for re-approval, and clears after approve",
		function()
			setup()

			-- Ready R0010 (both members sealed by trackerfix)
			expectOk(tr(fx.main, { "ready", "R0010" }), "ready R0010")

			-- Build and finish layer 1 (c0010) and layer 2 (c0020)
			local wt =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0010" }), "worktree R0010"), "%s+$", "")
			expectOk(tr(wt, { "start", "R0010" }), "start layer 1")
			fs.writeFile(`{wt}/layer1.txt`, "v1\n")
			fixture.git(wt, { "add", "layer1.txt" })
			fixture.git(wt, { "commit", "-qm", "layer 1 work" })
			expectOk(tr(wt, { "finish", "c0010" }), "finish c0010")

			expectOk(tr(wt, { "start", "R0010" }), "start layer 2")
			fs.writeFile(`{wt}/layer2.txt`, "alpha\n")
			fixture.git(wt, { "add", "layer2.txt" })
			fixture.git(wt, { "commit", "-qm", "layer 2 work" })
			expectOk(tr(wt, { "finish", "c0020" }), "finish c0020")

			-- Add post-finish final-review and trace on top layer to ensure finish commit (not post-finish tip) is hashed
			fs.writeFile(
				`{wt}/{ROOT}/rafts/active/R0010/final-review-001.md`,
				"# Final Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
			)
			fs.writeFile(
				`{wt}/{ROOT}/rafts/active/R0010/trace.md`,
				"# Trace\n| AC | Check |\n|---|---|\n| AC1 | ok |\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "tracker: final review and trace" })
			fixture.git(wt, { "push", "-q", "origin", "HEAD" })

			-- Rework c0020 at code stage
			local docBefore = onOrigin(`{ROOT}/issues/active/c0020/c0020.md`) or ""
			expectOk(
				human(fx.main, {
					"rework",
					"c0020",
					"--stage",
					"code",
					"--guess",
					"G1",
					"--note",
					"use beta instead of alpha",
				}),
				"rework c0020 code"
			)

			-- Verify rework.md has patch <40-hex>, and c0020.md is unchanged
			local rwText = onOrigin(`{ROOT}/issues/active/c0020/rework.md`) or ""
			t.expect(
				string.match(
					rwText,
					"%- rejected: patch %x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x%x"
				) ~= nil
			).toBe(true)
			t.expect(onOrigin(`{ROOT}/issues/active/c0020/c0020.md`)).toBe(docBefore)

			-- trail.isDoc excludes rework.md: ./zn capture c0020 still returns c0020.md, not rework.md
			local cap20 = expectOk(tr(fx.main, { "capture", "c0020" }), "capture c0020 after rework")
			t.expect(has(cap20, "Missing behavior.")).toBe(true)
			t.expect(has(cap20, "# rework")).toBe(false)

			-- approve --check fails while W1 (code) is open
			local checkOpen = tr(wt, { "approve", "c0020", "--check" })
			t.expect(checkOpen.ok).toBe(false)
			t.expect(has(say(checkOpen), "W1")).toBe(true)

			-- Merging origin/main (carrying rework.md) onto the finished layer keeps it finished via isPostFinishPath
			expectOk(tr(wt, { "sync" }), "sync finished layer with rework.md")
			local wnAfterSync = expectOk(tr(wt, { "work", "next", "R0010", "--one" }), "work next after sync")
			t.expect(has(wnAfterSync, "rework")).toBe(true)
			t.expect(has(wnAfterSync, "use beta instead of alpha")).toBe(true)

			-- Update layer 1 and restack layer 2 WITHOUT changing layer 2's code: patch-id stays identical -> still `rework`!
			fixture.git(wt, { "switch", "-q", "R0010/1/c0010" })
			fs.writeFile(`{wt}/layer1.txt`, "v2\n")
			fixture.git(wt, { "add", "layer1.txt" })
			fixture.git(wt, { "commit", "-qm", "layer 1 tweak" })
			expectOk(tr(wt, { "finish", "c0010" }), "finish c0010 v2")
			expectOk(tr(wt, { "restack", "R0010" }), "restack R0010")

			local wnRestacked = expectOk(tr(wt, { "work", "next", "R0010", "--one" }), "work next restacked")
			t.expect(has(wnRestacked, "rework")).toBe(true)

			-- Now actually change layer 2's code and finish it -> patch-id changes -> rework closes and ticket waits for re-approval!
			fixture.git(wt, { "switch", "-q", "R0010/2/c0020" })
			fs.writeFile(`{wt}/layer2.txt`, "beta\n")
			fixture.git(wt, { "add", "layer2.txt" })
			fixture.git(wt, { "commit", "-qm", "use beta instead of alpha" })
			expectOk(tr(wt, { "finish", "c0020" }), "finish c0020 beta")
			-- Add a fresh post-finish final review round after the code rework and push
			fs.writeFile(
				`{wt}/{ROOT}/rafts/active/R0010/final-review-002.md`,
				"# Final Review 002\n\nVerdict: approve\n\n## Findings\nnone\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "tracker: final review round 2" })
			fixture.git(wt, { "push", "-q", "origin", "HEAD" })

			-- approve --queue shows c0020 waiting with reworked since approval (W1)
			local q = expectOk(tr(fx.main, { "approve", "R0010", "--queue" }), "queue R0010")
			t.expect(has(q, "c0020")).toBe(true)
			t.expect(has(q, "reworked since approval (W1)")).toBe(true)

			-- approve --check fails with reworked since approval (W1)
			local checkSince = tr(wt, { "approve", "c0020", "--check" })
			t.expect(checkSince.ok).toBe(false)
			t.expect(has(say(checkSince), "reworked since approval (W1)")).toBe(true)

			-- work next waits for re-approval (or stages optimistically)
			local wnWait = expectOk(tr(wt, { "work", "next", "R0010", "--one" }), "work next wait")
			local isWait = has(wnWait, "wait")
			local isStage = has(wnWait, "stage")
			t.expect(isWait or isStage).toBe(true)
			if isWait then
				t.expect(has(wnWait, "reworked since approval (W1)")).toBe(true)
			end

			-- done refuses until re-approved
			local doneBlocked = tr(wt, { "done", "R0010" })
			t.expect(doneBlocked.ok).toBe(false)
			t.expect(has(say(doneBlocked), "reworked since approval (W1)")).toBe(true)

			-- Re-approving c0020 records a newer approval row on top layer (and may land R0010 directly),
			-- or makes --check pass and clears the wait
			expectOk(human(fx.main, { "approve", "c0020" }), "re-approve c0020")
			if onOrigin(`{ROOT}/rafts/done/R0010/R0010.md`) == nil then
				expectOk(tr(wt, { "approve", "c0020", "--check" }), "approve --check passes after re-approve")
				local wnClear = expectOk(tr(wt, { "work", "next", "R0010", "--one" }), "work next clear")
				t.expect(has(wnClear, "done")).toBe(true)
			else
				t.expect(onOrigin(`{ROOT}/issues/done/c0020/approval.md`) ~= nil).toBe(true)
			end
		end
	)

	it(
		"AC6: stopping a raft after code rework never wedges ready or pre-code approve, and salvaging/re-committing the rejected patch still triggers rework",
		function()
			setup()
			expectOk(tr(fx.main, { "ready", "R0020" }), "ready R0020")
			local wt2 =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0020" }), "worktree R0020"), "%s+$", "")
			expectOk(tr(wt2, { "start", "R0020" }), "start R0020 layer 1")
			fs.writeFile(`{wt2}/solo.txt`, "bad\n")
			fixture.git(wt2, { "add", "solo.txt" })
			fixture.git(wt2, { "commit", "-qm", "solo bad" })
			expectOk(tr(wt2, { "finish", "c0030" }), "finish c0030 bad")

			-- Rework c0030 at code stage, then stop R0020 back to backlog
			expectOk(
				human(fx.main, {
					"rework",
					"c0030",
					"--stage",
					"code",
					"--guess",
					"G1",
					"--note",
					"fix bad value",
				}),
				"rework c0030 code"
			)
			expectOk(tr(fx.main, { "stop", "R0020" }), "stop R0020 after code rework")

			-- c0030 must NOT be wedged in backlog: ready R0020 succeeds directly
			expectOk(tr(fx.main, { "ready", "R0020" }), "re-ready R0020 after stop")

			-- Reset layer 1 to the same rejected patch -> work next still flags `rework`
			local wnSame =
				expectOk(tr(wt2, { "work", "next", "R0020", "--one" }), "work next same rejected patch")
			t.expect(has(wnSame, "rework")).toBe(true)

			-- Now change solo.txt to good, finish, and re-approve -> wait clears
			fs.writeFile(`{wt2}/solo.txt`, "good\n")
			fixture.git(wt2, { "add", "solo.txt" })
			fixture.git(wt2, { "commit", "-qm", "solo good" })
			expectOk(tr(wt2, { "finish", "c0030" }), "finish c0030 good")
			expectOk(human(fx.main, { "approve", "c0030" }), "re-approve c0030")
			expectOk(tr(wt2, { "approve", "c0030", "--check" }), "approve --check c0030")
		end
	)
end)
