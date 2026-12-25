--!strict
-- f0465 AC7: ./zn rework refuses, naming the way out: code stage with no finished layer, idea/design on an active
-- member outside main checkout, unknown guess id, empty note, --lesson/--ask mismatch or ask without `?`,
-- --lessons (deferred to f0423), and non-terminal / ZN_DISPATCH / ZN_APPROVE_SESSION / agent-marker invocations.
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
		"Missing.",
		"",
		"## Solution",
		"Add.",
		"",
		"## Design",
		"Design.",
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
		"Test.",
		"",
		"## Order & dependencies",
		string.gsub(issues, ", ", "\n"),
		"",
	}, "\n")
end

return t.spec("f0465 rework refusals and terminal/agent guards", function(it)
	it(
		"AC7: refuses invalid stages, missing finished layer, active outside main checkout, unknown guess, empty note, lesson/ask mismatch, --lessons, flag-value spoofing, and agent/non-terminal calls",
		function()
			local seed: { [string]: string } = {}
			for _, pair in { { "c0010", "" }, { "c0020", "R0010" } } do
				local id, r = pair[1], pair[2]
				local doc = issueDoc(id, r)
				local gText = `# guesses\n- G1 (design, {TODAY}): Open. Chose: A. Why: Simple.\n`
				seed[`{ROOT}/issues/{id}/{id}.md`] = doc
				seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
				seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
				seed[`{ROOT}/issues/{id}/guesses.md`] = gText
				seed[`{ROOT}/issues/{id}/explainer.html`] = explainerHTML(id, doc, CHECK, gText)
			end
			seed[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0020")
			seed[`{ROOT}/rafts/R0010/check.sh`] = CHECK

			local fx = trackerfix.new("f0465-rework-guards", seed)
			local bin = `{fx.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(`{bin}/open`, "#!/bin/sh\nexit 0\n")
			fs.writeFile(`{bin}/xdg-open`, "#!/bin/sh\nexit 0\n")
			process.exec("chmod", { "+x", `{bin}/open`, `{bin}/xdg-open` })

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
			local function human(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
				local cmd = "./zn"
				for _, a in args do
					cmd ..= " " .. shQuote(a)
				end
				local r = fixture.exec(
					dir,
					"sh",
					{ "-c", `yes y | script -q /dev/null sh -c {shQuote(cmd .. '; echo "zn-exit=$?"')}` },
					{ env = envWith(extra) }
				)
				local codeStr = string.match(r.stdout, "zn%-exit=(%d+)")
				local code = if codeStr then tonumber(codeStr) or r.code else r.code
				local cleanOut = (string.gsub(r.stdout, "zn%-exit=%d+\r?\n?", ""))
				return { ok = code == 0, code = code, stdout = cleanOut, stderr = r.stderr }
			end
			local function bare(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
				return trackerfix.tr(fx, dir, args, envWith(extra))
			end

			-- Non-terminal (no script) refused
			local noTty = bare(fx.main, { "rework", "c0010", "--stage", "design", "--note", "change" })
			t.expect(noTty.ok).toBe(false)
			t.expect(has(say(noTty), "terminal")).toBe(true)

			-- ZN_DISPATCH refused even with terminal
			local disp = human(
				fx.main,
				{ "rework", "c0010", "--stage", "design", "--note", "change" },
				{ ZN_DISPATCH = "1" }
			)
			t.expect(disp.ok).toBe(false)
			t.expect(has(say(disp), "ZN_DISPATCH")).toBe(true)

			-- ZN_APPROVE_SESSION refused even with terminal
			local sess = human(
				fx.main,
				{ "rework", "c0010", "--stage", "design", "--note", "change" },
				{ ZN_APPROVE_SESSION = "20261120T184000Z-a1b2" }
			)
			t.expect(sess.ok).toBe(false)
			t.expect(has(say(sess), "ZN_APPROVE_SESSION")).toBe(true)

			-- Flag-value spoofing (--note --lessons / --note --help) must NOT bypass wrapper non-TTY / env guards
			local spoofNoTty =
				bare(fx.main, { "rework", "c0010", "--stage", "design", "--note", "--lessons" })
			t.expect(spoofNoTty.ok).toBe(false)
			t.expect(has(say(spoofNoTty), "terminal")).toBe(true)
			local spoofHelp = bare(fx.main, { "rework", "c0010", "--stage", "design", "--note", "--help" })
			t.expect(spoofHelp.ok).toBe(false)
			t.expect(has(say(spoofHelp), "terminal")).toBe(true)
			local spoofDisp = human(
				fx.main,
				{ "rework", "c0010", "--stage", "design", "--note", "--lessons" },
				{ ZN_DISPATCH = "1" }
			)
			t.expect(spoofDisp.ok).toBe(false)
			t.expect(has(say(spoofDisp), "ZN_DISPATCH")).toBe(true)
			local spoofSess = human(
				fx.main,
				{ "rework", "c0010", "--stage", "design", "--note", "--lessons" },
				{ ZN_APPROVE_SESSION = "20261120T184000Z-a1b2" }
			)
			t.expect(spoofSess.ok).toBe(false)
			t.expect(has(say(spoofSess), "ZN_APPROVE_SESSION")).toBe(true)

			-- Unknown-flag and `--` spoofing (-x --lessons / -- --lessons) must fail closed in the wrapper
			local spoofUnknown =
				bare(fx.main, { "rework", "c0010", "--stage", "design", "--note", "hi", "-x", "--lessons" })
			t.expect(spoofUnknown.ok).toBe(false)
			t.expect(has(say(spoofUnknown), "terminal")).toBe(true)
			local spoofDashDash = bare(fx.main, { "rework", "c0010", "--", "--lessons" })
			t.expect(spoofDashDash.ok).toBe(false)
			t.expect(has(say(spoofDashDash), "terminal")).toBe(true)

			-- Unknown option on terminal is refused by cmd.rework naming the option
			local unknownOpt =
				human(fx.main, { "rework", "c0010", "--stage", "design", "--note", "hi", "--bogus", "1" })
			t.expect(unknownOpt.ok).toBe(false)
			t.expect(has(say(unknownOpt), "--bogus")).toBe(true)

			-- Agent marker refused even with terminal, naming `rework` (not `approve`)
			local agent = human(
				fx.main,
				{ "rework", "c0010", "--stage", "design", "--note", "change" },
				{ CLAUDECODE = "1" }
			)
			t.expect(agent.ok).toBe(false)
			t.expect(has(say(agent), "rework is refused inside an agent session (CLAUDECODE is set)"))
				.toBe(true)

			-- c0736 override: --lessons is either deferred (f0423) or implemented with its terminal exemption (refused in main checkout / requires a worktree)
			local lessons = bare(fx.main, { "rework", "c0010", "--lessons" })
			local lessonsOut = say(lessons)
			t.expect(lessons.ok).toBe(false)
			t.expect(
				has(lessonsOut, "f0423") or has(lessonsOut, "worktree") or has(lessonsOut, "main checkout")
			)
				.toBe(true)
			t.expect(has(lessonsOut, "without a terminal")).toBe(false)

			-- Invalid or missing --stage refused
			local badStage = human(fx.main, { "rework", "c0010", "--stage", "bogus", "--note", "fix" })
			t.expect(badStage.ok).toBe(false)
			t.expect(has(say(badStage), "--stage")).toBe(true)
			local noStage = human(fx.main, { "rework", "c0010", "--note", "fix" })
			t.expect(noStage.ok).toBe(false)
			t.expect(has(say(noStage), "--stage")).toBe(true)

			-- Empty note refused
			local emptyNote = human(fx.main, { "rework", "c0010", "--stage", "design", "--note", "   " })
			t.expect(emptyNote.ok).toBe(false)
			t.expect(has(say(emptyNote), "--note")).toBe(true)

			-- Unknown guess id refused
			local badGuess =
				human(fx.main, { "rework", "c0010", "--stage", "design", "--guess", "G9", "--note", "fix" })
			t.expect(badGuess.ok).toBe(false)
			t.expect(has(say(badGuess), "G9")).toBe(true)

			-- --lesson without --ask and --ask without ? refused (NG4)
			local noAsk = human(
				fx.main,
				{ "rework", "c0010", "--stage", "design", "--note", "fix", "--lesson", "Always check." }
			)
			t.expect(noAsk.ok).toBe(false)
			t.expect(has(say(noAsk), "--ask")).toBe(true)

			local noQ = human(fx.main, {
				"rework",
				"c0010",
				"--stage",
				"design",
				"--note",
				"fix",
				"--lesson",
				"Always check.",
				"--ask",
				"Did you check",
			})
			t.expect(noQ.ok).toBe(false)
			t.expect(has(say(noQ), "?")).toBe(true)

			-- Code stage on backlog ticket refused
			local codeBacklog = human(fx.main, { "rework", "c0010", "--stage", "code", "--note", "fix code" })
			t.expect(codeBacklog.ok).toBe(false)
			t.expect(has(say(codeBacklog), "finished layer")).toBe(true)

			-- Ready R0010 (c0020) with no layers:
			t.expect(human(fx.main, { "approve", "c0020" }).ok).toBe(true)
			t.expect(bare(fx.main, { "sync" }).ok).toBe(true)
			t.expect(bare(fx.main, { "ready", "R0010" }).ok).toBe(true)
			-- Code stage on active ticket with no finished layer refused
			local codeNoLayer = human(fx.main, { "rework", "c0020", "--stage", "code", "--note", "fix code" })
			t.expect(codeNoLayer.ok).toBe(false)
			t.expect(has(say(codeNoLayer), "no finished layer")).toBe(true)

			-- Idea and design stage on active ticket outside main checkout refused, naming ./zn stop R0010
			local wt = string.gsub(bare(fx.main, { "worktree", "R0010" }).stdout, "%s+$", "")
			local activeDesign = human(wt, { "rework", "c0020", "--stage", "design", "--note", "redesign" })
			t.expect(activeDesign.ok).toBe(false)
			t.expect(has(say(activeDesign), "./zn stop R0010")).toBe(true)
			local activeIdea = human(wt, { "rework", "c0020", "--stage", "idea", "--note", "rethink" })
			t.expect(activeIdea.ok).toBe(false)
			t.expect(has(say(activeIdea), "./zn stop R0010")).toBe(true)
		end
	)

	it("AC7: Go zn wrapper tests cover rework terminal/env guards and flag-value skipping", function()
		if not process.exec("sh", { "-c", "command -v go" }).ok then
			error("Go is required to verify z-nile/go/cmd/zn rework guards", 2)
		end
		local home = fixture.physical(".") :: string
		local base = `{home}/.cache/f0465-rework-guards-go`
		if fs.isDir(base) then
			fs.removeDir(base)
		end
		fs.writeDir(base)
		local godir = `{base}/go`
		local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
		if not cp.ok then
			error(`cp z-nile/go failed: {cp.stderr}`, 2)
		end
		fs.writeDir(`{base}/home`)
		fs.writeDir(`{base}/gocache`)
		fs.writeDir(`{base}/gopath`)
		fs.writeDir(`{base}/gotmp`)
		local r = process.exec("perl", {
			"-e",
			'$SIG{HUP} = "DEFAULT"; exec @ARGV',
			"go",
			"test",
			"-v",
			"-count=1",
			"-run",
			"^TestRework",
			"./cmd/zn",
		}, {
			cwd = godir,
			env = {
				PATH = process.env.PATH or "",
				HOME = `{base}/home`,
				GOCACHE = `{base}/gocache`,
				GOPATH = `{base}/gopath`,
				GOTMPDIR = `{base}/gotmp`,
				GOFLAGS = "-modcacherw",
				GOTELEMETRY = "off",
			},
		})
		local out = r.stdout .. r.stderr
		t.expect(r.ok).toBe(true)
		t.expect(has(out, "no tests to run")).toBe(false)
		t.expect(has(out, "PASS")).toBe(true)
	end)
end)
