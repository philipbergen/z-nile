--!strict
-- f0465 AC4, AC5: ./zn rework --stage design and --stage idea: tracker-only commit, rework.md append-only format,
-- status/design rules (new stamped, preparing kept, design: draft), work next offering draft even inside a backlog
-- raft (quoting owner note and naming ./zn idea --text for idea stage), status preparing allowed for reworked raft
-- member, ready refusing unchanged contract hash, and active member stopped first from main checkout.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ROOT = ".trackers/z-nile"
local PREPARED = "prepared-quiet-copper-falcon"
local PREPARING = "preparing-amber-otter-marble"
local CHECK =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'
local REVIEW = "# Design Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
local IDEA_REVIEW = "# Idea Review 001\n\nVerdict: approve\n\n## Findings\nnone\n"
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

local function issueDoc(id: string, raft: string, status: string, design: string?): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} title`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		"emergent: false",
		`design: {design or "ready"}`,
		"risk: normal",
		"size: 20",
		"created: 2026-11-27",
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
		"## Steelman",
		"Premise: none found (test fixture).",
		"Simpler: minimal test fixture.",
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
		"Test raft.",
		"",
		"## Order & dependencies",
		string.gsub(issues, ", ", "\n"),
		"",
	}, "\n")
end

return t.spec("f0465 rework at design and idea stages", function(it)
	local fx: trackerfix.Fixture = nil :: any
	local ready = false
	local function setup()
		if ready then
			return
		end
		ready = true
		local seed: { [string]: string } = {
			[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
		}
		local function add(id: string, raft: string, status: string, design: string?)
			local doc = issueDoc(id, raft, status, design)
			local gText = `# guesses\n- G1 (design, {TODAY}): Open. Chose: First. Why: Simple.\n`
			seed[`{ROOT}/issues/{id}/{id}.md`] = doc
			seed[`{ROOT}/issues/{id}/check.sh`] = CHECK
			seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW
			seed[`{ROOT}/issues/{id}/idea-review-001.md`] = IDEA_REVIEW
			seed[`{ROOT}/issues/{id}/guesses.md`] = gText
			seed[`{ROOT}/issues/{id}/explainer.html`] = explainerHTML(id, doc, CHECK, gText)
		end
		add("c0010", "R0010", PREPARED)
		seed[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0010")
		seed[`{ROOT}/rafts/R0010/check.sh`] = CHECK
		add("c0011", "", PREPARING, "ready")
		add("c0012", "", PREPARED)
		add("c0013", "R0020", PREPARED)
		seed[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0013")
		seed[`{ROOT}/rafts/R0020/check.sh`] = CHECK
		add("c0014", "R0030", PREPARED)
		seed[`{ROOT}/rafts/R0030/R0030.md`] = raftDoc("R0030", "c0014")
		seed[`{ROOT}/rafts/R0030/check.sh`] = CHECK
		add("c0015", "", PREPARING, "ready")
		fx = trackerfix.new("f0465-rework-design-idea", seed)
		local bin = `{fx.base}/bin`
		fs.writeDir(bin)
		fs.writeFile(`{bin}/gh`, GH)
		fs.writeFile(`{bin}/open`, "#!/bin/sh\nexit 0\n")
		fs.writeFile(`{bin}/xdg-open`, "#!/bin/sh\nexit 0\n")
		process.exec("chmod", { "+x", `{bin}/gh`, `{bin}/open`, `{bin}/xdg-open` })
	end

	local function envWith(extra: { [string]: string }?): { [string]: string }
		local e = table.clone(TERMINAL)
		e.PATH = `{fx.base}/bin:{process.env.PATH or ""}`
		e.HOME = process.env.HOME or ""
		if extra then
			for k, v in extra do
				e[k] = v
			end
		end
		return e
	end

	local function tr(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
		return trackerfix.tr(fx, dir, args, envWith(extra))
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

	local function onOrigin(path: string): string?
		local r = fixture.exec(fx.origin, "git", { "show", `main:{path}` })
		return if r.ok then r.stdout else nil
	end

	it(
		"AC4: design rework writes append-only rework.md, sets new/draft (keeps preparing), offers draft even in backlog raft, and refuses ready until contract hash changes",
		function()
			setup()
			expectOk(
				human(fx.main, {
					"rework",
					"c0010",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"keep the old layout",
					"--lesson",
					"Check layout before guessing.",
					"--ask",
					"Does layout match?",
				}),
				"rework c0010 design"
			)

			-- Verify tracker-only commit subject
			local subj = fixture.git(fx.origin, { "log", "-1", "--format=%s", "main" })
			t.expect(subj).toBe("tracker: rework c0010 design W1")

			-- Verify rework.md format
			local rw = onOrigin(`{ROOT}/issues/c0010/rework.md`) or ""
			t.expect(has(rw, "# rework")).toBe(true)
			t.expect(has(rw, "## W1 (design, ")).toBe(true)
			t.expect(has(rw, "- guess: G1")).toBe(true)
			t.expect(has(rw, "- rejected: ")).toBe(true)
			t.expect(has(rw, "- owner: keep the old layout")).toBe(true)
			t.expect(has(rw, "- lesson: Check layout before guessing.")).toBe(true)
			t.expect(has(rw, "- ask: Does layout match?")).toBe(true)

			-- Verify status: new-... and design: draft
			local doc = onOrigin(`{ROOT}/issues/c0010/c0010.md`) or ""
			t.expect(has(doc, "\ndesign: draft\n")).toBe(true)
			t.expect(string.match(doc, "\nstatus: new%-%l+%-%l+%-%l+\n") ~= nil).toBe(true)

			-- work next offers c0010 as draft quoting the note, even inside backlog raft R0010
			local wn = expectOk(tr(fx.main, { "work", "next", "R0010" }), "work next R0010")
			t.expect(has(wn, "draft")).toBe(true)
			t.expect(has(wn, "keep the old layout")).toBe(true)

			-- status c0010 preparing is accepted from a prep worktree even though c0010 is in R0010
			local wtPrep = string.gsub(
				expectOk(tr(fx.main, { "worktree", "prep-c0010" }), "worktree prep-c0010"),
				"%s+$",
				""
			)
			expectOk(tr(wtPrep, { "status", "c0010", "preparing" }), "status c0010 preparing")

			-- Keeping preparing stamp on rework (c0011)
			expectOk(
				human(fx.main, {
					"rework",
					"c0011",
					"--stage",
					"design",
					"--guess",
					"none",
					"--note",
					"tighten interface",
				}),
				"rework c0011 W1"
			)
			local doc11 = onOrigin(`{ROOT}/issues/c0011/c0011.md`) or ""
			t.expect(has(doc11, `\nstatus: {PREPARING}\n`)).toBe(true)
			t.expect(has(doc11, "\ndesign: draft\n")).toBe(true)

			-- Append-only: second rework on c0011 appends W2 and preserves W1
			expectOk(
				human(fx.main, {
					"rework",
					"c0011",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"second note",
				}),
				"rework c0011 W2"
			)
			local rw11 = onOrigin(`{ROOT}/issues/c0011/rework.md`) or ""
			t.expect(has(rw11, "## W1 (design, ")).toBe(true)
			t.expect(has(rw11, "- owner: tighten interface")).toBe(true)
			t.expect(has(rw11, "## W2 (design, ")).toBe(true)
			t.expect(has(rw11, "- owner: second note")).toBe(true)

			-- Restoring design: ready WITHOUT changing contract hash leaves rework open -> ready refuses
			expectOk(tr(fx.other, { "sync" }), "sync other")
			local same = table.concat(
				string.split(string.gsub(doc11, "\ndesign: draft\n", "\ndesign: ready\n"), PREPARING),
				PREPARED
			)
			fs.writeFile(`{fx.other}/{ROOT}/issues/c0011/c0011.md`, same)
			fixture.git(fx.other, { "add", "-A" })
			fixture.git(fx.other, { "commit", "-qm", "restore unchanged design" })
			fixture.git(fx.other, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main")
			local stillBlocked = tr(fx.main, { "ready", "c0011" })
			t.expect(stillBlocked.ok).toBe(false)
			t.expect(has(say(stillBlocked), "rework W2 is open")).toBe(true)
		end
	)

	it(
		"AC4: active design rework naming a layer-only build guess preserves G<n> requirement into prep and keeps raft membership",
		function()
			setup()
			expectOk(tr(fx.main, { "ready", "R0030" }), "ready R0030")
			local wt =
				string.gsub(expectOk(tr(fx.main, { "worktree", "R0030" }), "worktree R0030"), "%s+$", "")
			expectOk(tr(wt, { "start", "R0030" }), "start R0030")
			expectOk(
				tr(wt, {
					"guess",
					"c0014",
					"--step",
					"build",
					"--open",
					"Layer build choice.",
					"--chose",
					"Path B.",
					"--why",
					"Needed during build.",
				}),
				"record G2 on layer"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "c0014 build guess G2" })
			fixture.git(wt, { "push", "-q", "origin", "HEAD" })

			-- Rework c0014 naming layer-only G2 at design stage from main checkout: stops R0030 and writes rework.md
			expectOk(
				human(fx.main, {
					"rework",
					"c0014",
					"--stage",
					"design",
					"--guess",
					"G2",
					"--note",
					"redesign around G2",
				}),
				"rework c0014 G2"
			)
			t.expect(has(onOrigin(`{ROOT}/issues/c0014/rework.md`) or "", "- guess: G2")).toBe(true)

			-- In prep-c0014: claiming preparing works in place; status prepared refuses while G2 is missing from guesses.md
			local wtPrep = string.gsub(
				expectOk(tr(fx.main, { "worktree", "prep-c0014" }), "worktree prep-c0014"),
				"%s+$",
				""
			)
			expectOk(tr(wtPrep, { "status", "c0014", "preparing" }), "status c0014 preparing")
			local docPath = `{wtPrep}/{ROOT}/issues/c0014/c0014.md`
			local redesigned = string.gsub(
				string.gsub(fs.readFile(docPath), "\ndesign: draft\n", "\ndesign: ready\n"),
				"Original design.",
				"Redesigned around G2."
			)
			fs.writeFile(docPath, redesigned)
			t.expect(has(redesigned, "\nraft: R0030\n")).toBe(true)

			local missingG2 = tr(wtPrep, { "status", "c0014", "prepared" })
			t.expect(missingG2.ok).toBe(false)
			t.expect(has(say(missingG2), "G2")).toBe(true)

			-- Carrying G2 into guesses.md while keeping raft: R0030 lets status prepared succeed
			local gPath = `{wtPrep}/{ROOT}/issues/c0014/guesses.md`
			fs.writeFile(
				gPath,
				fs.readFile(gPath)
					.. `- G2 (build, {TODAY}): Layer build choice. Chose: Path B. Why: Needed during build.\n`
			)
			expectOk(tr(wtPrep, { "status", "c0014", "prepared" }), "status c0014 prepared with G2")
		end
	)

	it(
		"AC5: idea rework drives end-to-end re-capture via ./zn land, updates capture, gates preparing, keeps idea precedence across multiple open entries, and stops active raft from main checkout",
		function()
			setup()
			expectOk(
				human(fx.main, {
					"rework",
					"c0012",
					"--stage",
					"idea",
					"--guess",
					"none",
					"--note",
					"rethink the user goal",
				}),
				"rework c0012 idea"
			)
			-- Append a second design rework W2 after W1 (idea): work next quotes BOTH notes and preserves idea precedence
			expectOk(
				human(fx.main, {
					"rework",
					"c0012",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"tighten spec",
				}),
				"rework c0012 design W2"
			)
			local doc12 = onOrigin(`{ROOT}/issues/c0012/c0012.md`) or ""
			t.expect(has(doc12, "\ndesign: draft\n")).toBe(true)
			local wn12 = expectOk(tr(fx.main, { "work", "next", "c0012" }), "work next c0012")
			t.expect(has(wn12, "draft")).toBe(true)
			t.expect(has(wn12, "rethink the user goal")).toBe(true)
			t.expect(has(wn12, "tighten spec")).toBe(true)
			t.expect(has(wn12, "./zn idea c0012 --text")).toBe(true)

			-- status preparing is refused while W1 (idea) has not been re-captured on origin/main
			local wtPrep12 = string.gsub(
				expectOk(tr(fx.main, { "worktree", "prep-c0012" }), "worktree prep-c0012"),
				"%s+$",
				""
			)
			local earlyClaim = tr(wtPrep12, { "status", "c0012", "preparing" })
			t.expect(earlyClaim.ok).toBe(false)
			t.expect(has(say(earlyClaim), "W1")).toBe(true)

			-- Re-capture c0012 in capture-c0012 (updating Problem/Solution and idea-review-001.md) and land via ./zn land
			-- despite c0012 already holding a pre-rework approval.md on origin/main
			local wtCap12 = string.gsub(
				expectOk(tr(fx.main, { "worktree", "capture-c0012" }), "worktree capture-c0012"),
				"%s+$",
				""
			)
			local capDoc = `{wtCap12}/{ROOT}/issues/c0012/c0012.md`
			local capDocText = (string.gsub(fs.readFile(capDoc), "Missing behavior.", "Reworked user goal."))
			fs.writeFile(capDoc, capDocText)
			fs.writeFile(
				`{wtCap12}/{ROOT}/issues/c0012/idea-review-001.md`,
				"# Idea Review 001\n\nReworked idea review.\n\nVerdict: approve\n\n## Findings\nnone\n"
			)
			fixture.git(wtCap12, { "add", "-A" })
			fixture.git(wtCap12, { "commit", "-qm", "tracker: idea c0012 non-capture subject" })
			-- ./zn land must refuse a non-`tracker: new <id>` subject during open idea rework WITHOUT pushing
			local badLand = tr(
				wtCap12,
				{ "land", "-m", "tracker: idea c0012 non-capture subject" },
				{ PICKMAN_LAND_GATE = "true" }
			)
			t.expect(badLand.ok).toBe(false)
			t.expect(has(say(badLand), "tracker: new c0012")).toBe(true)
			t.expect(has(onOrigin(`{ROOT}/issues/c0012/c0012.md`) or "", "Reworked user goal.")).toBe(false)

			-- Now land with `tracker: new c0012 ...`: succeeds even with pre-existing approval.md
			expectOk(
				tr(
					wtCap12,
					{ "land", "-m", "tracker: new c0012 reworked user goal" },
					{ PICKMAN_LAND_GATE = "true" }
				),
				"land reworked idea c0012"
			)
			expectOk(tr(fx.main, { "sync" }), "sync main after idea land")

			-- ./zn capture c0012 now returns the reworked idea
			local capOut = expectOk(tr(fx.main, { "capture", "c0012" }), "capture c0012")
			t.expect(has(capOut, "Reworked user goal.")).toBe(true)

			-- Now status preparing succeeds; include a Guess-mode design-review bullet under ## Open to the human
			-- to verify ready's post-prep idea check accepts Guessed design-review bullets once approved,
			-- and renumber c0012 -> c0099 before ready to verify trail.read + keepRecords resealing survive renumber
			expectOk(tr(wtPrep12, { "sync" }), "sync prep-c0012")
			expectOk(tr(wtPrep12, { "status", "c0012", "preparing" }), "status c0012 preparing after land")
			local pDoc12 = `{wtPrep12}/{ROOT}/issues/c0012/c0012.md`
			local updated12 = string.gsub(
				string.gsub(fs.readFile(pDoc12), "\ndesign: draft\n", "\ndesign: ready\n"),
				"Original design.",
				"Redesigned for reworked user goal."
			) .. `\n## Open to the human\n- F1: Design choice settled in guess mode. Guessed (agent, {TODAY}): G1\n`
			fs.writeFile(pDoc12, updated12)
			fs.writeFile(
				`{wtPrep12}/{ROOT}/issues/c0012/explainer.html`,
				explainerHTML(
					"c0012",
					updated12,
					CHECK,
					fs.readFile(`{wtPrep12}/{ROOT}/issues/c0012/guesses.md`)
				)
			)
			expectOk(tr(wtPrep12, { "status", "c0012", "prepared" }), "status c0012 prepared")
			fixture.git(wtPrep12, { "add", "-A" })
			fixture.git(wtPrep12, { "commit", "-qm", "tracker: prep c0012 reworked" })
			fixture.git(wtPrep12, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main after c0012 prep")
			expectOk(human(fx.main, { "approve", "c0012" }), "re-approve c0012")
			expectOk(tr(fx.main, { "sync" }), "sync main after c0012 approve")

			-- Renumber c0012 -> c0099 in a worktree and push to main; ready c0099 must succeed
			local wtRen = string.gsub(
				expectOk(tr(fx.main, { "worktree", "renum-c0012" }), "worktree renum-c0012"),
				"%s+$",
				""
			)
			expectOk(tr(wtRen, { "renumber", "c0012", "c0099" }), "renumber c0012 to c0099")
			fixture.git(wtRen, { "add", "-A" })
			fixture.git(wtRen, { "commit", "-qm", "tracker: renumber c0012 to c0099" })
			fixture.git(wtRen, { "push", "-q", "origin", "HEAD:main" })
			expectOk(tr(fx.main, { "sync" }), "sync main after renumber")
			expectOk(
				tr(fx.main, { "ready", "c0099" }),
				"ready c0099 after idea rework, guess bullet, and renumber"
			)

			-- An already-preparing ticket (c0015) reworked at --stage idea keeps its preparing stamp,
			-- so it must still be refused by `./zn status c0015 prepared` until re-captured on origin/main
			expectOk(
				human(fx.main, {
					"rework",
					"c0015",
					"--stage",
					"idea",
					"--guess",
					"none",
					"--note",
					"rethink while already preparing",
				}),
				"rework preparing c0015 idea"
			)
			local wtPrep15 = string.gsub(
				expectOk(tr(fx.main, { "worktree", "prep-c0015" }), "worktree prep-c0015"),
				"%s+$",
				""
			)
			local pDoc15 = `{wtPrep15}/{ROOT}/issues/c0015/c0015.md`
			local updated15 = string.gsub(
				string.gsub(fs.readFile(pDoc15), "\ndesign: draft\n", "\ndesign: ready\n"),
				"Original design.",
				"Attempted redesign without idea re-capture."
			)
			fs.writeFile(pDoc15, updated15)
			local bypassPrepared = tr(wtPrep15, { "status", "c0015", "prepared" })
			t.expect(bypassPrepared.ok).toBe(false)
			t.expect(has(say(bypassPrepared), "W1")).toBe(true)

			-- Ready R0020 (c0013 is already approved by seed), then rework c0013 at design stage from main checkout -> stops R0020 first
			expectOk(tr(fx.main, { "ready", "R0020" }), "ready R0020")
			t.expect(onOrigin(`{ROOT}/issues/active/c0013/c0013.md`) ~= nil).toBe(true)

			expectOk(
				human(fx.main, {
					"rework",
					"c0013",
					"--stage",
					"design",
					"--guess",
					"G1",
					"--note",
					"split the contract",
				}),
				"rework active c0013 design"
			)
			-- R0020 and c0013 are back in backlog and c0013 has rework.md + design: draft
			t.expect(onOrigin(`{ROOT}/rafts/R0020/R0020.md`) ~= nil).toBe(true)
			t.expect(onOrigin(`{ROOT}/issues/c0013/rework.md`) ~= nil).toBe(true)
			t.expect(has(onOrigin(`{ROOT}/issues/c0013/c0013.md`) or "", "\ndesign: draft\n")).toBe(true)
		end
	)
end)
