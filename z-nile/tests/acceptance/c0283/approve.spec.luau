--!strict
-- c0283 AC1 & AC2: `./zn approve` writes an `approved` row to the issue's `provenance.md` in the same
-- `tracker: approve <id>` commit as `approval.md`, and publishes both together onto `origin/main` in one
-- commit (built from `origin/main`'s live `provenance.md`), so `./zn who` and `./zn board` show the approver.
-- Every recording fixture carries an explainer page with `zn-contract`, stub `open`/`xdg-open` first on PATH,
-- and `yes y |` on a terminal so the spec passes before and after f0339. Requires only @tests/lib/* and @lune/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NAME = "c0283-approve"
local PUBLISH_NAME = "c0283-approve-publish"
local ID = "c0001"
local SLUG = "hold"
local ROOT = ".trackers/z-nile"
local ISSUE = `{ROOT}/issues/{ID}`
local PAGE = `{ISSUE}/explainer.html`
local HEAD =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
local CHECK = HEAD .. 'check "AC1: holds" true\n' .. `# {ROOT}/issues/{ID}/check.sh\n` .. "finish\n"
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

-- Mirrors contract.hash(contract.build(docText, CHECK, { ["hold.spec.luau"] = SPEC })) without requiring @znile.
local function contractHash(docText: string): string
	local normDoc = normalize(docText)
	local chunks: { string } = {}
	for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do
		table.insert(chunks, `## {h}\n{bodyOf(normDoc, h)}`)
	end
	local design = normalize(table.concat(chunks, "\n"))
	local check = normalize(CHECK)
	local spec = normalize(SPEC)
	local blob = table.concat({
		`design\n{#design}\n{design}`,
		`check.sh\n{#check}\n{check}`,
		`hold.spec.luau\n{#spec}\n{spec}`,
	}, "\n")
	return serde.hash("sha256", blob)
end

local function doc(design: string, ready: boolean?): string
	return `---\nid: {ID}\ntype: chore\ntitle: Hold\nslug: {SLUG}\nraft: \ndepends_on: []\nemergent: false\ndesign: {if ready
			== false
		then "draft"
		else "ready"}\ncreated: 2026-11-10\nstatus: preparing-quiet-copper-falcon\n---\n\n# {ID}\n\n## Problem\nThe gate cannot see an approval.\n\n## Solution\nRecord a hash.\n\n## Design\n{design}\n\n## Acceptance criteria\n- AC1: The hash is checked.\n\n## Test plan\nSpecs cover the gates.\n`
end

local function page(text: string): string
	local hash = contractHash(text)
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

local function say(r: fixture.Result): string
	return r.stderr .. r.stdout
end

local function stubOpeners(base: string, repo: string): string
	local stubs = `{base}/stubs`
	if not fs.isDir(stubs) then
		fs.writeDir(stubs)
		for _, name in { "open", "xdg-open" } do
			fs.writeFile(`{stubs}/{name}`, "#!/bin/sh\nexit 0\n")
			fixture.exec(repo, "chmod", { "+x", `{stubs}/{name}` })
		end
	end
	return stubs
end

local function runApprove(
	cwd: string,
	stubs: string,
	extra: { string }?,
	env: { [string]: string }?
): fixture.Result
	local merged = table.clone(TERMINAL)
	merged.PATH = `{stubs}:{process.env.PATH or ""}`
	merged.HOME = process.env.HOME or ""
	if env then
		for k, v in env do
			merged[k] = v
		end
	end
	local more: { string } = extra or {}
	local line =
		`yes y | script -q /dev/null sh -c './zn approve {ID} {table.concat(more, " ")}; echo "zn-exit=$?"'`
	local r = fixture.exec(cwd, "sh", { "-c", line }, { env = merged })
	local code = string.match(r.stdout, "zn%-exit=(%d+)")
	return { ok = code == "0", code = tonumber(code or "1") or 1, stdout = r.stdout, stderr = r.stderr }
end

local function linesOf(path: string): { string }
	local out: { string } = {}
	for line in string.gmatch(fs.readFile(path), "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

return t.spec("c0283 approve writes and publishes the approved provenance row", function(it)
	local f: trackerfix.Fixture
	local wt = ""
	local stubs = ""

	local function head(): string
		return fixture.git(wt, { "rev-parse", "HEAD" })
	end

	local function commit(message: string)
		fixture.git(wt, { "add", "-A" })
		fixture.git(wt, { "commit", "-q", "-m", message })
	end

	it("records approval.md and the approved provenance row together on a prep branch", function()
		f = trackerfix.new(NAME, {
			[`{ISSUE}/{ID}.md`] = doc("Hash the contract.", false),
			[`{ISSUE}/check.sh`] = CHECK,
			[`{ISSUE}/acceptance/hold.spec.luau`] = SPEC,
		})
		stubs = stubOpeners(f.base, f.main)
		wt = `{f.main}/.worktree/prep-{SLUG}`
		fixture.git(f.main, { "worktree", "add", "-q", "-b", `prep-{SLUG}`, wt, "origin/main" })
		local d = doc("Hash the contract.")
		fs.writeFile(`{wt}/{ISSUE}/{ID}.md`, d)
		fs.writeFile(`{wt}/{PAGE}`, page(d))
		commit("design ready")

		local r = runApprove(f.main, stubs)
		if not r.ok then
			error(say(r))
		end
		local hash = string.match(r.stdout, `approved {ID} (%x+)`) :: string
		t.expect(#hash).toBe(64)
		t.expect(fixture.git(wt, { "log", "-1", "--format=%an|%s" })).toBe(`{NAME}|tracker: approve {ID}`)
		t.expect(fixture.git(wt, { "show", "--name-only", "--format=", "HEAD" }))
			.toBe(`{ISSUE}/approval.md\n{ISSUE}/provenance.md`)
		local rows = linesOf(`{wt}/{ISSUE}/provenance.md`)
		t.expect(#rows).toBe(4)
		t.expect(string.match(rows[4], "^| %d%d%d%d%-%d%d%-%d%d %d%d:%d%d | approved | ") ~= nil).toBe(true)
		t.expect(has(rows[4], ` | approved | human:{NAME} | design={string.sub(hash, 1, 12)} |`)).toBe(true)
		t.expect(fixture.git(wt, { "status", "--porcelain" })).toBe("")
	end)

	it(
		"appends a second approved row on redesign and carries walkthrough attribution from ZN_APPROVE_RUN",
		function()
			local d = doc("Hash the contract, revised.")
			fs.writeFile(`{wt}/{ISSUE}/{ID}.md`, d)
			fs.writeFile(`{wt}/{PAGE}`, page(d))
			commit("a redesign")

			local runId = "20261112T090000Z-abcd"
			local r = runApprove(f.main, stubs, nil, { ZN_APPROVE_RUN = runId })
			if not r.ok then
				error(say(r))
			end
			local hash = string.match(r.stdout, `approved {ID} (%x+)`) :: string
			local rows = linesOf(`{wt}/{ISSUE}/provenance.md`)
			t.expect(#rows).toBe(5)
			t.expect(
				has(
					rows[5],
					` | approved | human:{NAME} (walkthrough {runId}) | design={string.sub(hash, 1, 12)} |`
				)
			).toBe(true)
			t.expect(has(rows[4], `design={string.sub(hash, 1, 12)} |`)).toBe(false)
			local appRows = linesOf(`{wt}/{ISSUE}/approval.md`)
			t.expect(has(appRows[#appRows], hash)).toBe(true)
		end
	)

	it("refuses an uncommitted, staged, or unparseable provenance.md before writing approval.md", function()
		local d = doc("A third design.")
		fs.writeFile(`{wt}/{ISSUE}/{ID}.md`, d)
		fs.writeFile(`{wt}/{PAGE}`, page(d))
		commit("a third design")
		local before = head()
		local prevApproval = fs.readFile(`{wt}/{ISSUE}/approval.md`)
		local good = fs.readFile(`{wt}/{ISSUE}/provenance.md`)
		local row = "| 2026-11-12 09:00 | unblocked | human:Ann | block=x |\n"

		-- unstaged modification to provenance.md
		fs.writeFile(`{wt}/{ISSUE}/provenance.md`, good .. row)
		local dirty = runApprove(wt, stubs)
		t.expect(dirty.ok).toBe(false)
		t.expect(has(say(dirty), "provenance.md first")).toBe(true)

		-- staged modification to provenance.md
		fixture.git(wt, { "add", `{ISSUE}/provenance.md` })
		local staged = runApprove(wt, stubs)
		t.expect(staged.ok).toBe(false)
		t.expect(has(say(staged), "provenance.md first")).toBe(true)
		t.expect(head()).toBe(before)
		t.expect(fs.readFile(`{wt}/{ISSUE}/approval.md`)).toBe(prevApproval)

		-- committed unparseable provenance.md
		fixture.git(wt, { "reset", "-q", "--hard", before })
		fs.writeFile(`{wt}/{ISSUE}/provenance.md`, good .. "| stray\n")
		commit("junk in the record")
		local junk = head()
		local bad = runApprove(wt, stubs)
		t.expect(bad.ok).toBe(false)
		t.expect(has(say(bad), "line")).toBe(true)
		t.expect(head()).toBe(junk)
		t.expect(fs.readFile(`{wt}/{ISSUE}/approval.md`)).toBe(prevApproval)
		fixture.git(wt, { "reset", "-q", "--hard", before })
	end)

	it(
		"publishes approval.md and the approved row together to origin/main, visible in who and board",
		function()
			local g = trackerfix.new(PUBLISH_NAME, {
				[`{ISSUE}/{ID}.md`] = doc("Merged design.", false),
				[`{ISSUE}/check.sh`] = CHECK,
				[`{ISSUE}/acceptance/hold.spec.luau`] = SPEC,
			})
			local gStubs = stubOpeners(g.base, g.main)
			local d1 = doc("Merged design.")
			trackerfix.elsewhere(g, {
				[`{ISSUE}/{ID}.md`] = d1,
				[PAGE] = page(d1),
				[`{ISSUE}/provenance.md`] = `# Provenance: {ID}\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-11-11 08:00 | ranked | human:Cy | rank=1 |\n`,
			}, "prep PR merged with ranked row")
			fixture.git(g.main, { "pull", "-q", "origin", "main" })

			-- approve from the main checkout: records in scratch worktree and publishes both files in one commit
			local before = tonumber(fixture.git(g.origin, { "rev-list", "--count", "main" })) :: number
			local res = runApprove(g.main, gStubs)
			if not res.ok then
				error(say(res))
			end
			local hash = string.match(res.stdout, `approved {ID} (%x+)`) :: string
			t.expect(has(res.stdout, `published {ID} to origin/main: it counts now`)).toBe(true)
			t.expect(tonumber(fixture.git(g.origin, { "rev-list", "--count", "main" }))).toBe(before + 1)
			t.expect(fixture.git(g.origin, { "show", "--name-only", "--format=%s", "main" }))
				.toBe(`tracker: approve {ID}\n\n{ISSUE}/approval.md\n{ISSUE}/provenance.md`)
			local recOnMain = fixture.git(g.origin, { "show", `main:{ISSUE}/provenance.md` })
			t.expect(has(recOnMain, "| 2026-11-11 08:00 | ranked | human:Cy | rank=1 |")).toBe(true)
			t.expect(
				has(recOnMain, ` | approved | human:{PUBLISH_NAME} | design={string.sub(hash, 1, 12)} |`)
			)
				.toBe(true)

			-- retry with --publish says already approved and publishes nothing more
			local again = runApprove(g.main, gStubs, { "--publish" })
			t.expect(again.ok).toBe(true)
			t.expect(has(say(again), "already approved")).toBe(true)
			t.expect(tonumber(fixture.git(g.origin, { "rev-list", "--count", "main" }))).toBe(before + 1)

			-- `./zn who` and `./zn board -O` both surface the approved row
			fixture.git(g.main, { "pull", "-q", "origin", "main" })
			local whoRes = fixture.exec(g.main, "./zn", { "who", ID })
			if not whoRes.ok then
				error(say(whoRes))
			end
			t.expect(has(whoRes.stdout, "approved")).toBe(true)
			t.expect(has(whoRes.stdout, `human:{PUBLISH_NAME}`)).toBe(true)
			t.expect(has(whoRes.stdout, `design={string.sub(hash, 1, 12)}`)).toBe(true)

			local boardOut = `{g.base}/board.html`
			local boardRes = fixture.exec(g.main, "./zn", { "board", "-O", "--out", boardOut })
			if not boardRes.ok then
				error(say(boardRes))
			end
			local html = fs.readFile(boardOut)
			local jsonText =
				string.match(html, '<script type="application/json" id="board%-data">(.-)</script>')
			t.expect(jsonText ~= nil).toBe(true)
			local boardData = serde.decode("json", jsonText :: string)
			local function findItem(node: any): any
				if type(node) == "table" then
					if node.id == ID and node.title ~= nil and node.kind ~= nil then
						return node
					end
					for _, v in node do
						local hit = findItem(v)
						if hit then
							return hit
						end
					end
				end
				return nil
			end
			local boardItem = findItem(boardData)
			t.expect(boardItem ~= nil).toBe(true)
			local sawApproved = false
			for _, e in (boardItem.provenance or {}) :: { any } do
				if
					e.event == "approved"
					and e.actor == `human:{PUBLISH_NAME}`
					and e.detail == `design={string.sub(hash, 1, 12)}`
					and e.source == "record"
				then
					sawApproved = true
				end
			end
			t.expect(sawApproved).toBe(true)

			-- replacing an unparseable approval.md on origin/main also appends the matching approved row
			local d2 = doc("Replacement after corrupt approval.")
			trackerfix.elsewhere(g, {
				[`{ISSUE}/{ID}.md`] = d2,
				[PAGE] = page(d2),
				[`{ISSUE}/approval.md`] = "not an approval\n",
			}, "corrupt approval.md on main")
			local rep = runApprove(g.main, gStubs)
			if not rep.ok then
				error(say(rep))
			end
			local hash2 = string.match(rep.stdout, `approved {ID} (%x+)`) :: string
			local recAfter = fixture.git(g.origin, { "show", `main:{ISSUE}/provenance.md` })
			t.expect(
				has(recAfter, ` | approved | human:{PUBLISH_NAME} | design={string.sub(hash2, 1, 12)} |`)
			)
				.toBe(true)

			-- `./zn provenance record` (in a worktree) still cannot publish an approved row
			local gWt = `{g.base}/wt`
			fixture.git(g.main, { "worktree", "add", "-q", "-b", "try-record", gWt, "origin/main" })
			local forged = fixture.exec(
				gWt,
				"./zn",
				{ "provenance", "record", ID, "approved", "--actor", `human:{PUBLISH_NAME}` }
			)
			t.expect(forged.ok).toBe(false)
			t.expect(has(say(forged), "approved")).toBe(true)
		end
	)
end)
