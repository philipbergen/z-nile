--!strict
-- f0482 AC3: end-to-end authenticated POST actions (/api/approve, /api/answer, /api/rework, /api/ideas),
-- dispatched-starter daemon recovery, tracker issue & raft questions.md publishing + unblocking,
-- and /api/approvals blocking questions.md surfacing.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local trackerfix = require("@tests/lib/trackerfix")

local HEAD =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
local CHECK = HEAD .. 'check "AC1: holds" true\nfinish\n'
local SPEC =
	'--!strict\nlocal t = require("@tests/lib/t")\nreturn t.spec("h", function(it) it("ok", function() t.expect(true).toBe(true) end) end)\n'

local function readAgentVars(repoRoot: string): ({ string }, { string })
	local src = fs.readFile(`{repoRoot}/z-nile/engine/agentenv.luau`)
	local ownersBlock = string.match(src, "agentenv%.OWNERS%s*=%s*{(.-)\n}")
	if not ownersBlock then
		error("agentenv.luau missing OWNERS", 0)
	end
	local markers: { string } = {}
	for varName in string.gmatch(ownersBlock :: string, '{%s*"([^"]+)"%s*,%s*"[^"]+"%s*}') do
		table.insert(markers, varName)
	end
	local ownBlock = string.match(src, "agentenv%.OWN%s*=%s*{(.-)}")
	if not ownBlock then
		error("agentenv.luau missing OWN", 0)
	end
	local own: { string } = {}
	for varName in string.gmatch(ownBlock :: string, '"([^"]+)"') do
		table.insert(own, varName)
	end
	return markers, own
end

local function issueDoc(
	id: string,
	slug: string,
	raft: string,
	status: string,
	design: string,
	extra: string?,
	openBlock: string?
): string
	local openSec = if openBlock
		then `\n## Open to the human\n{openBlock}\n`
		else "\n## Open to the human\nnone\n"
	return `---\nid: {id}\ntype: chore\ntitle: {slug}\nslug: {slug}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: {design}\ncreated: 2026-11-28\nstatus: {status}\n---\n\n# {id}\n\n## Problem\nInitial problem {extra or "text"}.\n\n## Solution\nSolve {slug}.\n\n## Design\nDesign details for {slug}.\n\n## Acceptance criteria\n### Checked\n- AC1: holds\n\n## Test plan\n- specs pass\n{openSec}`
end

local function raftDoc(id: string, issues: string): string
	return `---\nid: {id}\ntype: chore\ntitle: Raft {id}\nslug: raft-{id}\nsingle: true\nissues: [{issues}]\ndesign: ready\ncreated: 2026-11-28\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n\n## Theme\nTheme text.\n\n## Order & dependencies\n1. {issues}\n`
end

local function cleanOwnerEnv(
	markers: { string },
	own: { string },
	baseEnv: { [string]: string },
	pathVal: string
): { [string]: string }
	local env = table.clone(baseEnv)
	for _, k in markers do
		env[k] = ""
	end
	for _, k in own do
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

local function findTicketHash(ap: any, id: string): string?
	for _, th in (ap.facts.themes or {}) do
		for _, rf in (th.rafts or {}) do
			for _, tk in (rf.tickets or {}) do
				if tk.id == id and type(tk.hash) == "string" and #tk.hash == 64 then
					return tk.hash
				end
			end
		end
	end
	return nil
end

local function shQuote(s: string): string
	return "'" .. string.gsub(s, "'", "'\\''") .. "'"
end

-- First autostart the daemon under a simulated dispatched environment (fake z-nile/bin/git refusal wrapper
-- on PATH + empty throwaway HOME) so attaching with `./zn app --owner` proves recovery.
local function startDispatchedThenAttachOwner(
	f: trackerfix.Fixture,
	stateDir: string,
	markers: { string },
	own: { string }
): (string, string, { [string]: string }, () -> ())
	fs.writeDir(stateDir)
	local dispBin = `{f.base}/dispatch-fake/z-nile/bin`
	fs.writeDir(`{f.base}/dispatch-fake`)
	fs.writeDir(`{f.base}/dispatch-fake/z-nile`)
	fs.writeDir(dispBin)
	fs.writeFile(`{dispBin}/git`, "#!/bin/sh\necho 'wrapped dispatch git refused' >&2\nexit 99\n")
	process.exec("chmod", { "+x", `{dispBin}/git` })
	local dispHome = `{f.base}/dispatch-empty-home`
	fs.writeDir(dispHome)

	local dispEnv = {
		ZN_LIVE_ALLOW_DEFAULT = "",
		ZN_LIVE_NO_START = "",
		ZN_LIVE_CALL_BUDGET = "",
		ZN_LIVE = "",
		ZN_LIVE_BIN = live.binary(),
		ZN_LIVE_DIR = stateDir,
		ZN_LIVE_ROOT = f.main,
		ZN_LIVE_SOCKDIR = "",
		ZN_WORKER = "",
		HOME = dispHome,
		PATH = `{dispBin}:{process.env.PATH or "/usr/bin:/bin"}`,
	}
	local seedReg = fixture.exec(
		f.main,
		`{f.main}/zn`,
		{ "live", "emit", "note", "--idle-exit", "30", "--tick-every", "0.3" },
		{ env = dispEnv }
	)
	if seedReg.code ~= 0 then
		error(`failed to autostart daemon as dispatched starter: {seedReg.stdout}{seedReg.stderr}`, 0)
	end

	local bin = `{f.base}/post-stubs`
	fs.writeDir(bin)
	local openLog = `{f.base}/post-opened.log`
	for _, name in { "open", "xdg-open" } do
		fs.writeFile(`{bin}/{name}`, `#!/bin/sh\nprintf '%s\\n' "$1" > "{openLog}"\n`)
		process.exec("chmod", { "+x", `{bin}/{name}` })
	end
	local env = cleanOwnerEnv(markers, own, {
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
	local inner =
		`{shQuote(`{f.main}/zn`)} app --owner --repo {shQuote(f.main)} --idle-exit 30 --tick-every 0.3; echo "zn-exit=$?"`
	local r = fixture.exec(
		f.main,
		"sh",
		{ "-c", 'printf "" | script -q /dev/null sh -c "$1"', "_", inner },
		{ env = env }
	)
	local out = r.stdout .. r.stderr
	if tonumber(string.match(out, "zn%-exit=(%d+)")) ~= 0 then
		error(`failed to attach owner to running daemon: {out}`, 0)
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
		"verifies dispatched-starter recovery, POST security guards, /api/approve, /api/approvals questions, /api/answer (dispatch+issue+raft+unblock), /api/rework, and /api/ideas",
		function()
			local c0001Doc =
				issueDoc("c0001", "approve-one", "R0001", "prepared-quiet-copper-falcon", "ready")
			local c0002Doc = issueDoc("c0002", "tracker-q", "", "new-amber-otter-lynx", "draft")
			local c0003Doc = issueDoc("c0003", "rework-one", "R0003", "prepared-quiet-copper-falcon", "ready")
			local c0004Doc = issueDoc("c0004", "done-one", "R0004", "done", "ready")
			local c0005Doc = issueDoc(
				"c0005",
				"unruled-one",
				"R0006",
				"prepared-quiet-copper-falcon",
				"ready",
				nil,
				"- F1: Unruled finding. Answer: deferred. Decision: approve or reject"
			)
			local c0006Doc =
				issueDoc("c0006", "raft-q-member", "R0005", "prepared-quiet-copper-falcon", "ready")
			local qTracker =
				"## Q1: Storage backend\nPick where state lives.\n\n- **Option A** (cost: fast): In memory\n- **Option B** (cost: durable): On disk\n"
			local qRaft =
				"## Q1: Rollout order\nShip raft now?\n\n- **Now** (cost: low): Proceed\n- **Later** (cost: wait): Defer\n"
			local f = trackerfix.new("f0482-post-actions", {
				["pickman/.tracker/rafts/R0001/R0001.md"] = raftDoc("R0001", "c0001"),
				["pickman/.tracker/rafts/R0001/check.sh"] = HEAD .. 'check "RC0: holds" true\nfinish\n',
				["pickman/.tracker/issues/c0001/c0001.md"] = c0001Doc,
				["pickman/.tracker/issues/c0001/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0001/acceptance/h.spec.luau"] = SPEC,
				["pickman/.tracker/issues/c0002/c0002.md"] = c0002Doc,
				["pickman/.tracker/issues/c0002/questions.md"] = qTracker,
				["pickman/.tracker/rafts/R0003/R0003.md"] = raftDoc("R0003", "c0003"),
				["pickman/.tracker/rafts/R0003/check.sh"] = HEAD .. 'check "RC0: holds" true\nfinish\n',
				["pickman/.tracker/issues/c0003/c0003.md"] = c0003Doc,
				["pickman/.tracker/issues/c0003/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0003/acceptance/h.spec.luau"] = SPEC,
				["pickman/.tracker/rafts/done/R0004/R0004.md"] = `---\nid: R0004\ntype: chore\ntitle: Done raft\nslug: done-raft\nsingle: true\nissues: [c0004]\ndesign: ready\ncreated: 2026-11-28\nstatus: done\n---\n\n# R0004\n`,
				["pickman/.tracker/issues/done/c0004/c0004.md"] = c0004Doc,
				["pickman/.tracker/rafts/R0005/R0005.md"] = raftDoc("R0005", "c0006"),
				["pickman/.tracker/rafts/R0005/check.sh"] = HEAD .. 'check "RC0: holds" true\nfinish\n',
				["pickman/.tracker/rafts/R0005/questions.md"] = qRaft,
				["pickman/.tracker/issues/c0006/c0006.md"] = c0006Doc,
				["pickman/.tracker/issues/c0006/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0006/acceptance/h.spec.luau"] = SPEC,
				["pickman/.tracker/rafts/R0006/R0006.md"] = raftDoc("R0006", "c0005"),
				["pickman/.tracker/rafts/R0006/check.sh"] = HEAD .. 'check "RC0: holds" true\nfinish\n',
				["pickman/.tracker/issues/c0005/c0005.md"] = c0005Doc,
				["pickman/.tracker/issues/c0005/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0005/acceptance/h.spec.luau"] = SPEC,
			})
			local markers, own = readAgentVars(f.main)

			-- Drop seed approval.md on c0001, c0003, and c0005 so c0001/c0003 wait in GET /api/approvals
			-- (exposing their live contract hashes) and c0005 remains unapproved.
			local apPath = `{f.main}/pickman/.tracker/issues/c0001/approval.md`
			local apPath3 = `{f.main}/pickman/.tracker/issues/c0003/approval.md`
			local apPath5 = `{f.main}/pickman/.tracker/issues/c0005/approval.md`
			local changedSeed = false
			for _, p in { apPath, apPath3, apPath5 } do
				if fs.isFile(p) then
					fs.removeFile(p)
					changedSeed = true
				end
			end
			if changedSeed then
				fixture.git(f.main, { "add", "-A" })
				fixture.git(f.main, { "commit", "-q", "-m", "drop c0001/c0003/c0005 approval" })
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
			local url, token, env, stopDaemon = startDispatchedThenAttachOwner(f, stateDir, markers, own)
			local ok, err = pcall(function()
				-- Confirm R0005 is initially blocked by its unanswered questions.md via ./zn ready
				local readyBefore = fixture.exec(f.main, `{f.main}/zn`, { "ready", "R0005" }, { env = env })
				t.expect(readyBefore.ok).toBe(false)
				t.expect(
					string.find(readyBefore.stdout .. readyBefore.stderr, "questions.md", 1, true) ~= nil
				)
					.toBe(true)

				local originHdr = `Origin: {string.gsub(url, "/$", "")}`
				local authHeaders = {
					originHdr,
					"Sec-Fetch-Site: same-origin",
					`X-Zn-Token: {token}`,
					"Content-Type: application/json",
				}

				-- Refresh queue
				local qCmd = fixture.exec(f.main, `{f.main}/zn`, { "approve", "--queue" }, { env = env })
				t.expect(qCmd.code).toBe(0)

				local stGet, rawApprovals = httpCall(f.main, env, "GET", `{url}api/approvals`, {})
				t.expect(stGet).toBe(200)
				local ap = serde.decode("json" :: "json", rawApprovals)
				t.expect(ap.state).toBe("ok")
				t.expect(type(ap.facts.projects) == "table" and #ap.facts.projects >= 1).toBe(true)

				-- Dispatch, issue, and raft blocking questions all appear with parsed ## Q<n> options
				local qById: { [string]: any } = {}
				for _, q in (ap.facts.questions or {}) do
					qById[`{q.id}:{q.source}`] = q
				end
				t.expect(qById["f0010:dispatch"] ~= nil).toBe(true)
				t.expect(qById["c0002:tracker"] ~= nil).toBe(true)
				t.expect(qById["R0005:tracker"] ~= nil).toBe(true)
				t.expect(#qById["f0010:dispatch"].sections).toBe(2)
				t.expect(#qById["f0010:dispatch"].sections[1].options).toBe(2)
				t.expect(#qById["c0002:tracker"].sections[1].options).toBe(2)
				t.expect(#qById["R0005:tracker"].sections[1].options).toBe(2)

				local c1Hash = findTicketHash(ap, "c0001")
				local c3Hash = findTicketHash(ap, "c0003")
				t.expect(c1Hash ~= nil).toBe(true)
				t.expect(c3Hash ~= nil).toBe(true)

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
					{ "Sec-Fetch-Site: same-origin", `X-Zn-Token: {token}` },
					"{}"
				)
				t.expect(cNoOrigin).toBe(403)
				local cNoFetch, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					{ originHdr, `X-Zn-Token: {token}` },
					"{}"
				)
				t.expect(cNoFetch).toBe(403)
				local cBadToken, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					{ originHdr, "Sec-Fetch-Site: same-origin", `X-Zn-Token: {string.rep("0", 64)}` },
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

				-- Stale hash, draft ticket, and unruled Open-to-the-human ticket refused 409 without recording
				local cWrongHash, bWrongHash = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					authHeaders,
					serde.encode("json" :: "json", { id = "c0001", hash = string.rep("a", 64) })
				)
				t.expect(cWrongHash).toBe(409)
				t.expect(string.find(string.lower(bWrongHash), "hash", 1, true) ~= nil).toBe(true)
				t.expect(fs.isFile(apPath)).toBe(false)

				local cDraftRefuse, bDraftRefuse = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					authHeaders,
					serde.encode("json" :: "json", { id = "c0002", hash = string.rep("1", 64) })
				)
				t.expect(cDraftRefuse).toBe(409)
				t.expect(string.find(string.lower(bDraftRefuse), "draft", 1, true) ~= nil).toBe(true)
				t.expect(fs.isFile(`{f.main}/pickman/.tracker/issues/c0002/approval.md`)).toBe(false)

				local cUnruledRefuse, bUnruledRefuse = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/approve`,
					authHeaders,
					serde.encode("json" :: "json", { id = "c0005", hash = string.rep("2", 64) })
				)
				t.expect(cUnruledRefuse).toBe(409)
				t.expect(
					string.find(string.lower(bUnruledRefuse), "open to the human", 1, true) ~= nil
						or string.find(string.lower(bUnruledRefuse), "ruling", 1, true) ~= nil
				).toBe(true)
				t.expect(fs.isFile(apPath5)).toBe(false)

				-- Valid /api/approve records & publishes cleanly even after dispatched starter, and refreshes stateDir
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
				t.expect(fs.isFile(`{stateDir}/approvals.json`)).toBe(true)
				t.expect(fs.isFile(`{f.main}/` .. "." .. "cache/live/approvals.json")).toBe(false)

				-- /api/answer rejects stale hash 409 and answers dispatch, issue, and raft questions + unblocks raft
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

				local rqHash = qById["R0005:tracker"].sha256
				local cRaftOk, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/answer`,
					authHeaders,
					serde.encode("json" :: "json", {
						id = "R0005",
						source = "tracker",
						hash = rqHash,
						answers = { { key = "Q1", choice = "Now" } },
					})
				)
				t.expect(cRaftOk).toBe(200)
				t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
				local afterRQ = fs.readFile(`{f.main}/pickman/.tracker/rafts/R0005/questions.md`)
				t.expect(string.find(afterRQ, "**Answer:** Now", 1, true) ~= nil).toBe(true)

				-- Answered raft questions.md clears unanswered state in /api/approvals and unblocks ./zn ready R0005
				local _, rawAp2 = httpCall(f.main, env, "GET", `{url}api/approvals`, {})
				local ap2 = serde.decode("json" :: "json", rawAp2)
				local r5StillUnanswered = false
				for _, q in (ap2.facts.questions or {}) do
					if q.id == "R0005" and not q.answered then
						r5StillUnanswered = true
					end
				end
				t.expect(r5StillUnanswered).toBe(false)
				local readyAfter = fixture.exec(f.main, `{f.main}/zn`, { "ready", "R0005" }, { env = env })
				t.expect(string.find(readyAfter.stdout .. readyAfter.stderr, "questions.md", 1, true) == nil)
					.toBe(true)
				t.expect(readyAfter.ok).toBe(true)

				-- Plain ./zn new in main checkout still refuses; POST /api/ideas validates project, preserves title & text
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

				local cIdeaNoProj, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/ideas`,
					authHeaders,
					'{"kind":"feature","title":"No Project","desc":"Missing project in multi-project repo"}'
				)
				t.expect(cIdeaNoProj).toBe(400)

				local cIdeaOk, bIdeaOk = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/ideas`,
					authHeaders,
					serde.encode("json" :: "json", {
						kind = "feature",
						title = "Owner Captured Badge",
						desc = "Capture first line.\nKeep 100% of %s detail.\n## Injected\nStill problem text.",
						project = "pickman",
					})
				)
				t.expect(cIdeaOk).toBe(200)
				local ideaRes = serde.decode("json" :: "json", bIdeaOk)
				t.expect(ideaRes.ok).toBe(true)
				t.expect(string.match(ideaRes.id, "^f%d%d%d%d$") ~= nil).toBe(true)
				t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
				local captured = fs.readFile(`{f.main}/{ideaRes.path}`)
				t.expect(string.find(captured, "title: Owner Captured Badge", 1, true) ~= nil).toBe(true)
				t.expect(string.find(captured, "Keep 100% of %s detail.", 1, true) ~= nil).toBe(true)
				t.expect(string.find(captured, "\n## Injected\n", 1, true) == nil).toBe(true)

				-- /api/rework validates stage, reason & hash (400), rejects stale hash & done (409), and calls f0465 ./zn rework
				local cRwBadStage, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					serde.encode(
						"json" :: "json",
						{ id = "c0003", stage = "build", reason = "fix", hash = c3Hash }
					)
				)
				t.expect(cRwBadStage).toBe(400)
				local cRwNoReason, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					serde.encode(
						"json" :: "json",
						{ id = "c0003", stage = "design", reason = "", hash = c3Hash }
					)
				)
				t.expect(cRwNoReason).toBe(400)
				local cRwNoHash, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					'{"id":"c0003","stage":"design","reason":"missing hash"}'
				)
				t.expect(cRwNoHash).toBe(400)
				local cRwStaleHash, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					serde.encode(
						"json" :: "json",
						{ id = "c0003", stage = "design", reason = "stale tab", hash = string.rep("c", 64) }
					)
				)
				t.expect(cRwStaleHash).toBe(409)
				t.expect(fs.isFile(`{f.main}/pickman/.tracker/issues/c0003/rework.md`)).toBe(false)

				local cRwDone, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					serde.encode(
						"json" :: "json",
						{ id = "c0004", stage = "design", reason = "too late", hash = string.rep("d", 64) }
					)
				)
				t.expect(cRwDone).toBe(409)

				local cRwOk, _ = httpCall(
					f.main,
					env,
					"POST",
					`{url}api/rework`,
					authHeaders,
					serde.encode(
						"json" :: "json",
						{ id = "c0003", stage = "design", reason = "Split the retry path", hash = c3Hash }
					)
				)
				t.expect(cRwOk).toBe(200)
				t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
				t.expect(fs.isFile(`{f.main}/pickman/.tracker/issues/c0003/rework.md`)).toBe(true)
			end)
			stopDaemon()
			if not ok then
				error(err, 0)
			end
		end
	)
end)
