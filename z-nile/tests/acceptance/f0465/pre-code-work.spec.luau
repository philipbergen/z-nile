--!strict
-- f0465 AC3: on an active raft, ./zn work next hands out no coding action (returns wait) for a normal or risky member
-- that has no layer commit yet unless its approval holds; once its layer has a non-start commit, a build-time guess
-- does not stop work next until done; easy tickets build with no approval.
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

local function contractHash(doc: string, checkSh: string, guesses: string?, risk: string?): string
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
	if risk and risk ~= "" and risk ~= "normal" then
		table.insert(chunks, `risk\n{#risk}\n{risk}`)
	end
	return serde.hash("sha256", table.concat(chunks, "\n"))
end

local function explainerHTML(
	id: string,
	doc: string,
	checkSh: string,
	guesses: string?,
	risk: string?
): string
	local hash = contractHash(doc, checkSh, guesses, risk)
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
				local doc = issueDoc(id, risk, raft)
				seed[`{ROOT}/issues/{id}/{id}.md`] = doc
				seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
				seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
				seed[`{ROOT}/issues/{id}/explainer.html`] = explainerHTML(id, doc, CHECK, nil, risk)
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
			fs.writeFile(`{bin}/open`, "#!/bin/sh\nexit 0\n")
			fs.writeFile(`{bin}/xdg-open`, "#!/bin/sh\nexit 0\n")
			process.exec("chmod", { "+x", `{bin}/gh`, `{bin}/open`, `{bin}/xdg-open` })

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
			local g10 = `# guesses\n- G1 (design, {TODAY}): Open. Chose: X. Why: Reason.\n`
			fs.writeFile(`{wt}/{ROOT}/issues/active/c0010/guesses.md`, g10)
			fs.writeFile(
				`{wt}/{ROOT}/issues/active/c0010/explainer.html`,
				explainerHTML(
					"c0010",
					fs.readFile(`{wt}/{ROOT}/issues/active/c0010/c0010.md`),
					CHECK,
					g10,
					"normal"
				)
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
