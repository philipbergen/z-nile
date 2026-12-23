--!strict
-- f0465 AC1, AC2: outside ./zn dispatch, ./zn ready (raft and raftless <issue-id>) refuses normal and risky members
-- unless approval.standing is holds (including 0-guess unapproved and guesses-since-approval), and leaves them in
-- ./zn approve --queue; easy tickets ready with no approval and with a guess since approval (done asks); under
-- ZN_DISPATCH=1 every risk level (easy included) still needs an approval that holds.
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

local function human(bin: string, dir: string, args: { string }): fixture.Result
	local env = table.clone(TERMINAL)
	env.PATH = `{bin}:{process.env.PATH or ""}`
	env.HOME = process.env.HOME or ""
	local cmd = "./zn"
	for _, a in args do
		cmd ..= " " .. shQuote(a)
	end
	local r = fixture.exec(
		dir,
		"sh",
		{ "-c", `yes y | script -q /dev/null sh -c {shQuote(cmd .. '; echo "zn-exit=$?"')}` },
		{ env = env }
	)
	local codeStr = string.match(r.stdout, "zn%-exit=(%d+)")
	local code = if codeStr then tonumber(codeStr) or r.code else r.code
	local cleanOut = (string.gsub(r.stdout, "zn%-exit=%d+\r?\n?", ""))
	return { ok = code == 0, code = code, stdout = cleanOut, stderr = r.stderr }
end

local function tr(
	fx: trackerfix.Fixture,
	dir: string,
	args: { string },
	extra: { [string]: string }?
): fixture.Result
	local env = table.clone(TERMINAL)
	env.PATH = process.env.PATH or ""
	env.HOME = process.env.HOME or ""
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return trackerfix.tr(fx, dir, args, env)
end

return t.spec("f0465 pre-code approval at ready", function(it)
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
		local function addIssue(id: string, risk: string, raft: string)
			local doc = issueDoc(id, risk, raft)
			seed[`{ROOT}/issues/{id}/{id}.md`] = doc
			seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
			seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
			seed[`{ROOT}/issues/{id}/explainer.html`] = explainerHTML(id, doc, CHECK, nil, risk)
		end
		addIssue("c0010", "normal", "")
		addIssue("c0011", "risky", "")
		addIssue("c0012", "easy", "")
		addIssue("c0013", "easy", "")
		addIssue("c0020", "normal", "R0010")
		seed[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0020")
		seed[`{ROOT}/rafts/R0010/check.sh`] = CHECK
		addIssue("c0021", "easy", "R0020")
		seed[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0021")
		seed[`{ROOT}/rafts/R0020/check.sh`] = CHECK
		fx = trackerfix.new("f0465-pre-code-ready", seed)
		bin = `{fx.base}/bin`
		fs.writeDir(bin)
		fs.writeFile(`{bin}/open`, "#!/bin/sh\nexit 0\n")
		fs.writeFile(`{bin}/xdg-open`, "#!/bin/sh\nexit 0\n")
		process.exec("chmod", { "+x", `{bin}/open`, `{bin}/xdg-open` })
		-- trackerfix auto-seals seeded design: ready issues; strip approval.md so these start unapproved
		for _, id in { "c0010", "c0011", "c0012", "c0013", "c0020", "c0021" } do
			local p = `{fx.main}/{ROOT}/issues/{id}/approval.md`
			if fs.isFile(p) then
				fs.removeFile(p)
			end
		end
		fixture.git(fx.main, { "add", "-A" })
		fixture.git(fx.main, { "commit", "-qm", "drop seeded approvals" })
		fixture.git(fx.main, { "push", "-q", "origin", "HEAD:main" })
		expectOk(tr(fx, fx.other, { "sync" }), "sync other")
	end

	it(
		"AC1: outside dispatch, ready refuses unapproved normal and risky tickets (raft and raftless) and leaves 0-guess tickets in approve --queue",
		function()
			setup()
			-- Normal raftless c0010 (0 guesses): refused by ready, present in approve --queue
			local r10 = tr(fx, fx.main, { "ready", "c0010" })
			t.expect(r10.ok).toBe(false)
			t.expect(has(say(r10), "c0010 has no approval")).toBe(true)
			local q10 = expectOk(tr(fx, fx.main, { "approve", "--walk", "c0010", "--queue" }), "queue c0010")
			t.expect(has(q10, "c0010")).toBe(true)
			t.expect(has(q10, "no approval (0 guesses)")).toBe(true)

			-- Risky raftless c0011 (0 guesses): refused by ready, present in approve --queue
			local r11 = tr(fx, fx.main, { "ready", "c0011" })
			t.expect(r11.ok).toBe(false)
			t.expect(has(say(r11), "c0011 has no approval")).toBe(true)
			local q11 = expectOk(tr(fx, fx.main, { "approve", "--walk", "c0011", "--queue" }), "queue c0011")
			t.expect(has(q11, "c0011")).toBe(true)

			-- Normal raft R0010 (c0020): refused by ready, present in approve --queue
			local rRaft = tr(fx, fx.main, { "ready", "R0010" })
			t.expect(rRaft.ok).toBe(false)
			t.expect(has(say(rRaft), "c0020 has no approval")).toBe(true)
			local qRaft = expectOk(tr(fx, fx.main, { "approve", "R0010", "--queue" }), "queue R0010")
			t.expect(has(qRaft, "c0020")).toBe(true)
		end
	)

	it(
		"AC1: outside dispatch, a guess recorded since approval causes ready to refuse normal/risky until re-approved",
		function()
			setup()
			-- Approve c0010 first
			expectOk(human(bin, fx.main, { "approve", "c0010" }), "approve c0010")
			expectOk(tr(fx, fx.main, { "sync" }), "sync main")

			-- Record a guess on c0010 and push to origin/main (contract standing is now "guesses")
			expectOk(tr(fx, fx.other, { "sync" }), "sync other")
			local g10 = `# guesses\n- G1 (design, {TODAY}): Open. Chose: A. Why: Simpler.\n`
			fs.writeFile(`{fx.other}/{ROOT}/issues/c0010/guesses.md`, g10)
			fs.writeFile(
				`{fx.other}/{ROOT}/issues/c0010/explainer.html`,
				explainerHTML(
					"c0010",
					fs.readFile(`{fx.other}/{ROOT}/issues/c0010/c0010.md`),
					CHECK,
					g10,
					"normal"
				)
			)
			fixture.git(fx.other, { "add", "-A" })
			fixture.git(fx.other, { "commit", "-qm", "tracker: guess c0010" })
			fixture.git(fx.other, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx, fx.main, { "sync" }), "sync main after guess")

			-- Ready refuses c0010 because standing is "guesses", not "holds"
			local refused = tr(fx, fx.main, { "ready", "c0010" })
			t.expect(refused.ok).toBe(false)
			t.expect(has(say(refused), "contract changed since approval: guesses")).toBe(true)
			-- c0010 is in the approve queue
			local q =
				expectOk(tr(fx, fx.main, { "approve", "--walk", "c0010", "--queue" }), "queue c0010 guess")
			t.expect(has(q, "changed: guesses")).toBe(true)

			-- Re-approve c0010 -> standing is now "holds" -> ready succeeds
			expectOk(human(bin, fx.main, { "approve", "c0010" }), "re-approve c0010")
			expectOk(tr(fx, fx.main, { "sync" }), "sync main after re-approve")
			local accepted = expectOk(tr(fx, fx.main, { "ready", "c0010" }), "ready c0010")
			t.expect(has(accepted, "readied")).toBe(true)
		end
	)

	it(
		"AC2: easy tickets ready with no approval and with a guess since approval outside dispatch, while ZN_DISPATCH still requires approval for easy",
		function()
			setup()
			-- Under ZN_DISPATCH=1, easy ticket c0013 is still refused without approval (NG1)
			local dispRefused = tr(fx, fx.main, { "ready", "c0013" }, { ZN_DISPATCH = "1" })
			t.expect(dispRefused.ok).toBe(false)
			t.expect(has(say(dispRefused), "c0013 has no approval")).toBe(true)

			-- Outside dispatch, unapproved easy raftless c0012 readies immediately (S3)
			expectOk(tr(fx, fx.main, { "ready", "c0012" }), "ready easy c0012")

			-- Outside dispatch, approved easy raft R0020 (c0021) with a guess recorded since approval still readies
			expectOk(human(bin, fx.main, { "approve", "c0021" }), "approve c0021")
			expectOk(tr(fx, fx.other, { "sync" }), "sync other")
			local g21 = `# guesses\n- G1 (design, {TODAY}): Open. Chose: B. Why: Fast.\n`
			fs.writeFile(`{fx.other}/{ROOT}/issues/c0021/guesses.md`, g21)
			fs.writeFile(
				`{fx.other}/{ROOT}/issues/c0021/explainer.html`,
				explainerHTML(
					"c0021",
					fs.readFile(`{fx.other}/{ROOT}/issues/c0021/c0021.md`),
					CHECK,
					g21,
					"easy"
				)
			)
			fixture.git(fx.other, { "add", "-A" })
			fixture.git(fx.other, { "commit", "-qm", "tracker: guess c0021" })
			fixture.git(fx.other, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx, fx.main, { "sync" }), "sync main after c0021 guess")
			expectOk(tr(fx, fx.main, { "ready", "R0020" }), "ready easy R0020 with guess")
		end
	)
end)
