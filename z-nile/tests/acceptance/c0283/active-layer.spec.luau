--!strict
-- c0283 AC3: approving an active issue on its raft's finished top layer commits both approval.md and
-- provenance.md, keeps the layer finished (`./zn stack`), and keeps `trace.md` valid (`./zn trace --check`).
-- Requires only @tests/lib/* and @lune/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NAME = "c0283-active-layer"
local ID = "c0001"
local RAFT = "R0001"
local ROOT = ".trackers/z-nile"
local ISSUE = `{ROOT}/issues/{ID}`
local ACTIVE = `{ROOT}/issues/active/{ID}`
local CHECK = "#!/usr/bin/env bash\n"
	.. 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: holds" true\n'
	.. "finish\n"
local SPEC = "--!strict\n"
	.. 'local t = require("@tests/lib/t")\n'
	.. 'return t.spec("holds", function(it)\n'
	.. '\tit("holds", function()\n'
	.. "\t\tt.expect(true).toBe(true)\n"
	.. "\tend)\n"
	.. "end)\n"
local TERMINAL: { [string]: string } = {
	ZN_DISPATCH = "",
	ZN_APPROVE_SESSION = "",
	ZN_APPROVE_RUN = "",
	ZN_HEADLESS = "",
	CLAUDECODE = "",
	AI_AGENT = "",
	CURSOR_AGENT = "",
	GROK_SESSION_ID = "",
	CLAUDE_CODE_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	KIMI_CODE_SESSION_ID = "",
	ANTIGRAVITY_AGENT = "",
}

local function normalize(text: string): string
	local n = (string.gsub(text, "\r\n", "\n"))
	n = (string.gsub(n, "\r", "\n"))
	if n ~= "" and string.sub(n, -1) ~= "\n" then
		n ..= "\n"
	end
	return n
end

local function bodyOf(text: string, heading: string): string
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

local function pageFor(docText: string): string
	local normDoc = normalize(docText)
	local chunks: { string } = {}
	for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do
		table.insert(chunks, `## {h}\n{bodyOf(normDoc, h)}`)
	end
	local design = normalize(table.concat(chunks, "\n"))
	local check = normalize(CHECK)
	local spec = normalize(SPEC)
	local hash = serde.hash(
		"sha256",
		table.concat({
			`design\n{#design}\n{design}`,
			`check.sh\n{#check}\n{check}`,
			`hold.spec.luau\n{#spec}\n{spec}`,
		}, "\n")
	)
	return `<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="{hash}"><title>{ID}</title></head><body>`
		.. '<section id="idea"><p>Show the person a page before they say yes.</p></section>'
		.. '<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>'
		.. '<section id="changes"><ul><li><code>z-nile/engine/hold.luau</code>: hold()</li></ul></section>'
		.. '<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>'
		.. '<section id="choices"><div class="choice"><ul class="pros"><li>plain</li></ul><ul class="cons"><li>one more file</li></ul></div></section>'
		.. "</body></html>\n"
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0283 active-layer approval keeps layer finished and trace valid", function(it)
	it("commits approval.md and provenance.md on the top layer after finish and trace", function()
		local doc =
			`---\nid: {ID}\ntype: chore\ntitle: Hold\nslug: hold\nraft: {RAFT}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-11-10\nstatus: prepared-quiet-copper-falcon\n---\n\n# {ID}\n\n## Problem\nThe gate cannot see an approval.\n\n## Solution\nRecord a hash.\n\n## Design\nHash the contract.\n\n## Acceptance criteria\n- AC1: The hash is checked.\n\n## Test plan\nSpecs cover the gates.\n`
		local raftDoc =
			`---\nid: {RAFT}\ntype: chore\ntitle: Hold\nslug: hold\nsingle: true\nissues: [{ID}]\ndesign: ready\ncreated: 2026-11-10\nstatus: prepared-quiet-copper-falcon\n---\n\n# {RAFT}\n\n## Theme\nThe contract stays put.\n`
		local f = trackerfix.new(NAME, {
			[`{ROOT}/rafts/{RAFT}/{RAFT}.md`] = raftDoc,
			[`{ROOT}/rafts/{RAFT}/check.sh`] = CHECK,
			[`{ISSUE}/{ID}.md`] = doc,
			[`{ISSUE}/check.sh`] = CHECK,
			[`{ISSUE}/acceptance/hold.spec.luau`] = SPEC,
			[`{ISSUE}/explainer.html`] = pageFor(doc),
		})
		-- keep the sealed pre-code approval so `./zn ready` succeeds; after finish we add a build guess
		-- so the active layer requires re-approval on the finished top layer after trace.md
		local readied = fixture.exec(f.main, "./zn", { "ready", RAFT })
		if not readied.ok then
			error(`ready failed: {readied.stderr}{readied.stdout}`)
		end
		local wtRes = fixture.exec(f.main, "./zn", { "worktree", RAFT })
		if not wtRes.ok then
			error(`worktree failed: {wtRes.stderr}{wtRes.stdout}`)
		end
		local wt = (string.gsub(wtRes.stdout, "%s+$", ""))
		local started = fixture.exec(wt, "./zn", { "start", RAFT })
		if not started.ok then
			error(`start failed: {started.stderr}{started.stdout}`)
		end
		-- record a build guess on the layer so the contract changes and requires re-approval after finish + trace
		local guessed = fixture.exec(wt, "./zn", {
			"guess",
			ID,
			"--step",
			"build",
			"--open",
			"which format",
			"--chose",
			"table row",
			"--why",
			"matches provenance grammar",
		})
		if not guessed.ok then
			error(`guess failed: {guessed.stderr}{guessed.stdout}`)
		end
		local guessesText = fs.readFile(`{wt}/{ACTIVE}/guesses.md`)
		-- update explainer.html for the new contract including guesses.md (for f0339 compatibility)
		local normDoc = normalize(doc)
		local chunks: { string } = {}
		for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do
			table.insert(chunks, `## {h}\n{bodyOf(normDoc, h)}`)
		end
		local dPart = normalize(table.concat(chunks, "\n"))
		local cPart = normalize(CHECK)
		local gPart = normalize(guessesText)
		local sPart = normalize(SPEC)
		local newHash = serde.hash(
			"sha256",
			table.concat({
				`design\n{#dPart}\n{dPart}`,
				`check.sh\n{#cPart}\n{cPart}`,
				`guesses\n{#gPart}\n{gPart}`,
				`hold.spec.luau\n{#sPart}\n{sPart}`,
			}, "\n")
		)
		fs.writeFile(
			`{wt}/{ACTIVE}/explainer.html`,
			(string.gsub(pageFor(doc), 'content="%x+"', `content="{newHash}"`, 1))
		)
		fixture.git(wt, { "add", `{ACTIVE}/guesses.md`, `{ACTIVE}/explainer.html` })
		fixture.git(wt, { "commit", "-q", "-m", "record build guess" })
		local finished = fixture.exec(wt, "./zn", { "finish", ID })
		if not finished.ok then
			error(`finish failed: {finished.stderr}{finished.stdout}`)
		end
		-- write valid trace.md and final-review-001.md on top of the finish commit
		seal.trace(wt, RAFT)
		local traceBefore = fixture.exec(wt, "./zn", { "trace", RAFT, "--check" })
		if not traceBefore.ok then
			error(`trace --check before approve failed: {traceBefore.stderr}{traceBefore.stdout}`)
		end

		-- approve from the main checkout: records approval.md and provenance.md on the top layer after trace.md
		local stubs = `{f.base}/stubs`
		fs.writeDir(stubs)
		for _, name in { "open", "xdg-open" } do
			fs.writeFile(`{stubs}/{name}`, "#!/bin/sh\nexit 0\n")
			fixture.exec(f.main, "chmod", { "+x", `{stubs}/{name}` })
		end
		local env = table.clone(TERMINAL)
		env.PATH = `{stubs}:{process.env.PATH or ""}`
		env.HOME = process.env.HOME or ""
		env.ZN_APPROVE_NO_DONE = "1" -- defer f0512 approve-runs-done so this spec verifies active-layer approve only
		local line = `yes y | script -q /dev/null sh -c './zn approve {ID}; echo "zn-exit=$?"'`
		local app = fixture.exec(f.main, "sh", { "-c", line }, { env = env })
		t.expect(string.match(app.stdout, "zn%-exit=(%d+)")).toBe("0")
		t.expect(has(app.stdout .. app.stderr, `It lands with {RAFT}: pushed to {RAFT}/1/{ID}`)).toBe(true)

		local files = fixture.git(wt, { "show", "--name-only", "--format=", "HEAD" })
		t.expect(files).toBe(`{ACTIVE}/approval.md\n{ACTIVE}/provenance.md`)
		local rec = fs.readFile(`{wt}/{ACTIVE}/provenance.md`)
		t.expect(has(rec, ` | approved | human:{NAME} | design=`)).toBe(true)

		-- the layer stays finished in `./zn stack` and `trace --check` still passes
		local st = fixture.exec(wt, "./zn", { "stack", RAFT })
		if not st.ok then
			error(`stack failed: {st.stderr}{st.stdout}`)
		end
		t.expect(has(st.stdout, `{RAFT}/1/{ID} {ID} finished`)).toBe(true)

		local traceAfter = fixture.exec(wt, "./zn", { "trace", RAFT, "--check" })
		if not traceAfter.ok then
			error(`trace --check after approve failed: {traceAfter.stderr}{traceAfter.stdout}`)
		end
		t.expect(traceAfter.ok).toBe(true)
	end)
end)
