--!strict
-- f0482 AC3: end-to-end authenticated POST actions (/api/approve, /api/answer, /api/rework, /api/ideas)
-- and /api/approvals blocking questions.md surfacing (both dispatch state and tracker item folder).
local agentenv = require("@znile/engine/agentenv")
local contract = require("@znile/engine/contract")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local trackerfix = require("@tests/lib/trackerfix")

local HEAD =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
local CHECK = HEAD .. 'check "AC1: holds" true\nfinish\n'
local SPEC =
	'--!strict\nlocal t = require("@tests/lib/t")\nreturn t.spec("h", function(it) it("ok", function() t.expect(true).toBe(true) end) end)\n'

local function issueDoc(
	id: string,
	slug: string,
	raft: string,
	status: string,
	design: string,
	extra: string?
): string
	return `---\nid: {id}\ntype: chore\ntitle: {slug}\nslug: {slug}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: {design}\ncreated: 2026-11-28\nstatus: {status}\n---\n\n# {id}\n\n## Problem\nInitial problem {extra or "text"}.\n\n## Solution\nSolve {slug}.\n\n## Design\nDesign details for {slug}.\n\n## Acceptance criteria\n### Checked\n- AC1: holds\n\n## Test plan\n- specs pass\n`
end

local function raftDoc(id: string, issues: string): string
	return `---\nid: {id}\ntype: chore\ntitle: Raft {id}\nslug: raft-{id}\nsingle: true\nissues: [{issues}]\ndesign: ready\ncreated: 2026-11-28\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n\n## Theme\nTheme text.\n`
end

local function cleanOwnerEnv(baseEnv: { [string]: string }, pathVal: string): { [string]: string }
	local env = table.clone(baseEnv)
	for _, k in agentenv.MARKERS do
		env[k] = ""
	end
	for _, k in agentenv.OWN do
		env[k] = ""
	end
	env.HOME = process.env.HOME or ""
	env.PATH = pathVal
	return env
end

local function httpCall(
	cwd: string,
	env: { [string]: string },
	method: string,
	url: string,
	headers: { string },
	data: string?
): (number, string)
	local argv = { "-sS", "--max-time", "30", "-w", "\nHTTP_CODE:%{http_code}", "-X", method }
	for _, h in headers do
		table.insert(argv, "-H")
		table.insert(argv, h)
	end
	if data ~= nil then
		table.insert(argv, "-d")
		table.insert(argv, data)
	end
	table.insert(argv, url)
	local r = fixture.exec(cwd, "curl", argv, { env = env })
	local codeStr = string.match(r.stdout, "\nHTTP_CODE:(%d+)$") or "0"
	local body = (string.gsub(r.stdout, "\nHTTP_CODE:%d+$", ""))
	return tonumber(codeStr) or 0, body
end

local function startOwnerDaemon(
	f: trackerfix.Fixture,
	stateDir: string
): (string, string, { [string]: string }, () -> ())
	fs.writeDir(stateDir)
	local bin = `{f.base}/post-stubs`
	fs.writeDir(bin)
	local openLog = `{f.base}/post-opened.log`
	for _, name in { "open", "xdg-open" } do
		fs.writeFile(`{bin}/{name}`, `#!/bin/sh\nprintf '%s\\n' "$1" > "{openLog}"\n`)
		process.exec("chmod", { "+x", `{bin}/{name}` })
	end
	local env = cleanOwnerEnv({
		ZN_LIVE_ALLOW_DEFAULT = "",
		ZN_LIVE_NO_START = "",
		ZN_LIVE_CALL_BUDGET = "",
		ZN_LIVE = "",
		ZN_LIVE_BIN = live.binary(),
		ZN_LIVE_DIR = stateDir,
		ZN_LIVE_ROOT = f.main,
		ZN_LIVE_SOCKDIR = "",
		ZN_WORKER = "",
	}, `{bin}:{process.env.PATH or "/usr/bin:/bin"}`)
	local inner = string.format(
		'%q app --owner --repo %q --idle-exit 30 --tick-every 0.3; echo "zn-exit=$?"',
		`{f.main}/zn`,
		f.main
	)
	local r = fixture.exec(
		f.main,
		"sh",
		{ "-c", `printf '' | script -q /dev/null sh -c {string.format("%q", inner)}` },
		{ env = env }
	)
	local out = r.stdout .. r.stderr
	if tonumber(string.match(out, "zn%-exit=(%d+)")) ~= 0 then
		error(`failed to start owner daemon: {out}`, 0)
	end
	if not fs.isFile(openLog) then
		error(`owner daemon did not invoke browser opener (missing {openLog}): {out}`, 0)
	end
	local opened = fs.readFile(openLog)
	local url, token = string.match(opened, "^(http://127%.0%.0%.1:%d+/)#t=([0-9a-f]+)\n$")
	if not url or not token then
		error(`unexpected opened URL: {opened}`, 0)
	end
	local function stop()
		fixture.exec(f.main, `{f.main}/zn`, { "live", "shutdown" }, { env = env })
		for _ = 1, 60 do
			local ps = process.exec("pgrep", { "-f", `znlive.*{f.base}` })
			if not ps.ok then
				break
			end
			task.wait(0.05)
		end
	end
	return url, token, env, stop
end

return t.spec("f0482 end-to-end POST actions and questions.md integration", function(it)
	it(
		"verifies POST security guards, /api/approve hash & record, /api/approvals questions, /api/answer, /api/rework, and /api/ideas",
		function()
			local c0001Doc =
				issueDoc("c0001", "approve-one", "R0001", "prepared-quiet-copper-falcon", "ready")
			local c0003Doc = issueDoc("c0003", "rework-one", "R0003", "prepared-quiet-copper-falcon", "ready")
			local c0004Doc = issueDoc("c0004", "done-one", "R0004", "done", "ready")
			local qTracker =
				"## Q1: Storage backend\nPick where state lives.\n\n- **Option A** (cost: fast): In memory\n- **Option B** (cost: durable): On disk\n"
			local f = trackerfix.new("f0482-post-actions", {
				["pickman/.tracker/rafts/R0001/R0001.md"] = raftDoc("R0001", "c0001"),
				["pickman/.tracker/rafts/R0001/check.sh"] = HEAD .. 'check "RC0: holds" true\nfinish\n',
				["pickman/.tracker/issues/c0001/c0001.md"] = c0001Doc,
				["pickman/.tracker/issues/c0001/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0001/acceptance/h.spec.luau"] = SPEC,
				["pickman/.tracker/issues/c0002/c0002.md"] = issueDoc(
					"c0002",
					"tracker-q",
					"",
					"new-amber-otter-lynx",
					"draft"
				),
				["pickman/.tracker/issues/c0002/questions.md"] = qTracker,
				["pickman/.tracker/rafts/R0003/R0003.md"] = raftDoc("R0003", "c0003"),
				["pickman/.tracker/rafts/R0003/check.sh"] = HEAD .. 'check "RC0: holds" true\nfinish\n',
				["pickman/.tracker/issues/c0003/c0003.md"] = c0003Doc,
				["pickman/.tracker/issues/c0003/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0003/acceptance/h.spec.luau"] = SPEC,
				["pickman/.tracker/rafts/done/R0004/R0004.md"] = `---\nid: R0004\ntype: chore\ntitle: Done raft\nslug: done-raft\nsingle: true\nissues: [c0004]\ndesign: ready\ncreated: 2026-11-28\nstatus: done\n---\n\n# R0004\n`,
				["pickman/.tracker/issues/done/c0004/c0004.md"] = c0004Doc,
			})
			-- Remove seed approval.md on c0001 so c0001 waits in queue
			local apPath = `{f.main}/pickman/.tracker/issues/c0001/approval.md`
			if fs.isFile(apPath) then
				fs.removeFile(apPath)
				fixture.git(f.main, { "add", "-A" })
				fixture.git(f.main, { "commit", "-q", "-m", "drop c0001 approval" })
				fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
			end

			-- Seed a dispatch blocking question file in fixture runtime cache (never touches main repo)
			local dispatchHome = `{f.main}/` .. "." .. "cache/dispatch"
			local qDispatchDir = `{dispatchHome}/f0010`
			fs.writeDir(dispatchHome)
			fs.writeDir(qDispatchDir)
			local qDispatchText =
				"## Q1: Migration scope\nKeep legacy field?\n\n- **Keep** (cost: 10 lines): Preserves old clients\n- **Drop** (cost: breaking): Cleaner schema\n\n## Q2: Retry button\nShow inline hint?\n\n- **Yes** (cost: trivial): Clearer\n- **No** (cost: none): Minimal\n"
			fs.writeFile(`{qDispatchDir}/questions.md`, qDispatchText)

			local stateDir = `{f.base}/live-state`
			local url, token, env, stopDaemon = startOwnerDaemon(f, stateDir)
			local ok, err = pcall(function()
				local originHdr = `Origin: {string.gsub(url, "/$", "")}`
				local authHeaders = {
					originHdr,
					"Sec-Fetch-Site: same-origin",
					`X-ZN-Owner: {token}`,
					"Content-Type: application/json",
				}

				-- Refresh queue
				local qCmd = fixture.exec(f.main, `{f.main}/zn`, { "approve", "--queue" }, { env = env })
				t.expect(qCmd.code).toBe(0)

				local stGet, rawApprovals = httpCall(f.main, env, "GET", `{url}api/approvals`, {})
				t.expect(stGet).toBe(200)
				local ap = serde.decode("json" :: "json", rawApprovals)
				t.expect(ap.state).toBe("ok")

				-- Both dispatch and tracker blocking questions appear with parsed ## Q<n> options
				local qById: { [string]: any } = {}
				for _, q in (ap.facts.questions or {}) do
					qById[`{q.id}:{q.source}`] = q
				end
				t.expect(qById["f0010:dispatch"] ~= nil).toBe(true)
				t.expect(qById["c0002:tracker"] ~= nil).toBe(true)
				t.expect(#qById["f0010:dispatch"].sections).toBe(2)
				t.expect(#qById["f0010:dispatch"].sections[1].options).toBe(2)
				t.expect(#qById["c0002:tracker"].sections[1].options).toBe(2)

				local parts = contract.build(c0001Doc, CHECK, { ["h.spec.luau"] = SPEC })
				local c1Hash = contract.hash(parts :: contract.Parts)

				-- POST security guard checks
				local cGetApprove, _ = httpCall(f.main, env, "GET", `{url}api/approve`, {})
				t.expect(cGetApprove).toBe(405)
				local cPostApprovals, _ =
					httpCall(f.main, env, "POST", `{url}api/approvals`, authHeaders, "{}")
				t.expect(cPostApprovals).toBe(405)
				local cNoOrigin, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					{ "Sec-Fetch-Site: same-origin", `X-ZN-Owner: {token}` },
					"{}"
				)
				t.expect(cNoOrigin).toBe(403)
				local cNoFetch, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					{ originHdr, `X-ZN-Owner: {token}` },
					"{}"
				)
				t.expect(cNoFetch).toBe(403)
				local cBadToken, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					{ originHdr, "Sec-Fetch-Site: same-origin", `X-ZN-Owner: {string.rep("0", 64)}` },
					serde.encode("json" :: "json", { id = "c0001", hash = c1Hash })
				)
				t.expect(cBadToken).toBe(401)
				local cUnknownField, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					authHeaders,
					serde.encode("json" :: "json", { id = "c0001", hash = c1Hash, unexpected = 1 })
				)
				t.expect(cUnknownField).toBe(400)

				-- Stale hash refused 409 without recording
				local cWrongHash, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					authHeaders,
					serde.encode("json" :: "json", { id = "c0001", hash = string.rep("a", 64) })
				)
				t.expect(cWrongHash).toBe(409)
				t.expect(fs.isFile(apPath)).toBe(false)

				-- Valid /api/approve records & publishes cleanly
				local cApproveOk, bApproveOk = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					authHeaders,
					serde.encode("json" :: "json", { id = "c0001", hash = c1Hash })
				)
				t.expect(cApproveOk).toBe(200)
				t.expect(serde.decode("json" :: "json", bApproveOk).ok).toBe(true)
				t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
				local chk = fixture.exec(
					f.main,
					`{f.main}/zn`,
					{ "approve", "c0001", "--check" },
					{ env = env }
				)
				t.expect(chk.code).toBe(0)

				-- /api/answer rejects stale hash 409 and writes manual-equivalent answers for both sources
				local cAnsStale, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/answer`,
					authHeaders,
					serde.encode("json" :: "json", {
						id = "f0010",
						source = "dispatch",
						hash = string.rep("b", 64),
						answers = { { key = "Q1", choice = "Keep" } },
					})
				)
				t.expect(cAnsStale).toBe(409)

				local dqHash = qById["f0010:dispatch"].sha256
				local ansList: { any } = {
					{ key = "Q1", choice = "Keep", note = "preserve v1" },
					{ key = "Q2", choice = "Yes" },
				}
				local cAnsOk, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/answer`,
					authHeaders,
					serde.encode("json" :: "json", {
						id = "f0010",
						source = "dispatch",
						hash = dqHash,
						answers = ansList,
					})
				)
				t.expect(cAnsOk).toBe(200)
				local afterDQ = fs.readFile(`{qDispatchDir}/questions.md`)
				t.expect(string.find(afterDQ, "## Q1: Migration scope", 1, true) ~= nil).toBe(true)
				t.expect(string.find(afterDQ, "**Answer:** Keep", 1, true) ~= nil).toBe(true)
				t.expect(string.find(afterDQ, "preserve v1", 1, true) ~= nil).toBe(true)

				local tqHash = qById["c0002:tracker"].sha256
				local cTrackOk, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/answer`,
					authHeaders,
					serde.encode("json" :: "json", {
						id = "c0002",
						source = "tracker",
						hash = tqHash,
						answers = { { key = "Q1", choice = "Option B" } },
					})
				)
				t.expect(cTrackOk).toBe(200)
				t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
				local afterTQ = fs.readFile(`{f.main}/pickman/.tracker/issues/c0002/questions.md`)
				t.expect(string.find(afterTQ, "**Answer:** Option B", 1, true) ~= nil).toBe(true)

				-- Plain ./zn new in main checkout still refuses; POST /api/ideas succeeds and preserves text
				local bareNew = fixture.exec(
					f.main,
					`{f.main}/zn`,
					{ "new", "issue", "c", "bare-main", "--project", "pickman" },
					{ env = env }
				)
				t.expect(bareNew.code ~= 0).toBe(true)

				local cIdeaBad, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/ideas`,
					authHeaders,
					'{"kind":"feature","desc":"   ","project":"pickman"}'
				)
				t.expect(cIdeaBad).toBe(400)

				local cIdeaOk, bIdeaOk = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/ideas`,
					authHeaders,
					serde.encode("json" :: "json", {
						kind = "feature",
						title = "Owner Captured Badge",
						desc = "Capture first line.\nKeep 100% of %s detail.",
						project = "pickman",
					})
				)
				t.expect(cIdeaOk).toBe(200)
				local ideaRes = serde.decode("json" :: "json", bIdeaOk)
				t.expect(ideaRes.ok).toBe(true)
				t.expect(string.match(ideaRes.id, "^f%d%d%d%d$") ~= nil).toBe(true)
				t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
				local captured = fs.readFile(`{f.main}/{ideaRes.path}`)
				t.expect(string.find(captured, "Keep 100% of %s detail.", 1, true) ~= nil).toBe(true)

				-- /api/rework validates stage & reason (400), rejects done/ineligible (409), and calls f0465 ./zn rework
				local cRwBadStage, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					'{"id":"c0003","stage":"build","reason":"fix"}'
				)
				t.expect(cRwBadStage).toBe(400)
				local cRwNoReason, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					'{"id":"c0003","stage":"design","reason":""}'
				)
				t.expect(cRwNoReason).toBe(400)
				local cRwDone, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					'{"id":"c0004","stage":"design","reason":"too late"}'
				)
				t.expect(cRwDone).toBe(409)
				local cRwOk, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					'{"id":"c0003","stage":"design","reason":"Split the retry path"}'
				)
				t.expect(cRwOk).toBe(200)
				t.expect(fs.isFile(`{f.main}/pickman/.tracker/issues/c0003/rework.md`)).toBe(true)
			end)
			stopDaemon()
			if not ok then
				error(err, 0)
			end
		end
	)
end)
