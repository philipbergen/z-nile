--!strict
-- Tracker CLI command `spend`, split from z-nile/engine/main.luau (c0441).
local autospend = require("../autospend")
local buffer = require("../buffer")
local cliLib = require("../cli")
local costrow = require("../costrow")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local ledger = require("../ledger")
local liveemit = require("../liveemit")
local modelcmd = require("../modelcmd")
local originLib = require("../origin")
local process = require("@lune/process")
local recording = require("../recording")
local reviewrec = require("../reviewrec")
local sessionread = require("../sessionread")
local sessions = require("../sessions")
local sh = require("../../lib/sh")
local spend = require("../spend")
local statusLib = require("../status")
local stdio = require("@lune/stdio")
local store = require("../store")

local SPEND_PHASES = { "capture", "prep", "design-review", "deliver" }

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	if gitroot.hasOrigin() and gitroot.inMainCheckout() then
		cliLib.fail(
			"spend writes its row on the work branch: run it in that worktree (./zn worktree <id>), not the main checkout"
		)
	end
	if not guardLib.publishing() then
		cliLib.fail(
			"spend needs an origin remote (PICKMAN_PUBLISH=0 disables it); inside a raft, record with ./zn commit --phase"
		)
	end
	local id = pos[1]
	if not id or not (store.isIssueId(id) or store.isRaftId(id)) then
		cliLib.fail(
			"usage: spend <id> --phase capture|prep|design-review|deliver [--begin] [--model <id>] [--note <text>]"
		)
	end
	local phase = opts["--phase"] and opts["--phase"][1] or ""
	if phase == "build" or phase == "code-review" then
		cliLib.fail(`{phase} is recorded with ./zn commit --phase`)
	elseif not table.find(SPEND_PHASES, phase) then
		cliLib.fail("spend --phase is capture, prep, design-review or deliver")
	end
	if opts["--time"] or opts["--tokens"] then
		stdio.ewrite("spend: --time and --tokens are ignored; cost is measured\n")
	end
	local minutes = 0
	local tokens: number? = nil
	local model = recording.modelOption("spend", opts)
	local note = phase
	if opts["--note"] and opts["--note"][1] ~= "" then
		note = opts["--note"][1]
	end
	if store.isRaftId(id) and phase == "design-review" then
		note = autospend.raftSubject(id, note)
	end
	local targets: { store.Item } = {}
	local raftItem: store.Item? = nil
	if store.isRaftId(id) then
		raftItem = store.find(id)
		targets = if raftItem then store.members(id) else {}
		if not raftItem or #targets == 0 then
			cliLib.fail("run ./zn sync first")
		end
	else
		local item = store.find(id)
		if item then
			targets = { item }
		end
	end
	local stats: { { path: string, added: number, removed: number } } = {}
	local owners: { [string]: { string } }? = nil
	if phase == "prep" then
		local fetched = sh.run("git", { "fetch", "-q", "origin", "main" })
		if not fetched.ok then
			cliLib.fail("could not fetch origin/main: " .. sh.trim(fetched.stderr))
		end
		if store.isIssueId(id) then
			if #targets == 1 then
				stats, owners = spend.prepStats(targets, nil)
			end
		else
			stats, owners = spend.prepStats(targets, raftItem)
		end
	end
	local issues = targets
	if store.isIssueId(id) and #targets == 0 then
		-- looked up on origin/main inside the publish; it need not exist in this checkout
		issues = {
			{
				id = id,
				kind = "issue" :: "issue",
				state = "backlog" :: "backlog",
				dir = "",
				doc = "",
				slug = "",
				root = "",
			},
		}
	end
	local shares = spend.attribute(
		issues,
		if phase == "prep" then stats else {},
		minutes :: number,
		"spend",
		tokens,
		if phase == "prep" then owners else nil
	)
	local kept: { spend.Share } = shares
	if #kept == 0 then
		cliLib.fail("nothing to record")
	end
	-- one stamp for every retry of the publish, so a lost race appends the same row
	local when = os.date("!%Y-%m-%d %H:%M", os.time()) :: string
	local function activeThere(doc: string, text: string): boolean
		return string.find(doc, "/active/", 1, true) ~= nil
			or statusLib.effective(frontLib.frontOf(text), frontLib.stateOfPath(doc)) == "active"
	end
	local function activeReason(target: string): string
		if phase == "capture" or phase == "deliver" then
			return `{target} is active on origin/main: inside its raft, record with ./zn commit --phase`
		end
		return `{target} was readied before its {phase} spend was recorded: record nothing and report it`
	end
	-- The row is committed on this branch and pushed nowhere. It reaches main with the branch (a pull request, or
	-- `./zn land` when the commit is already in the capture tree). An item that is active on origin/main is still
	-- refused: inside a raft, `./zn commit --phase` records it.
	originLib.refuseStale()
	if guardLib.publishing() then
		local fetched = sh.run("git", { "fetch", "-q", "origin", "main" })
		if not fetched.ok then
			cliLib.fail("could not fetch origin/main: " .. sh.trim(fetched.stderr))
		end
		local readable, pathsOnOrigin = originLib.originTree()
		if not readable then
			cliLib.fail("could not read origin/main")
		end
		local function originText(doc: string): string?
			local shown = sh.run("git", { "show", `origin/main:{doc}` })
			return if shown.ok then shown.stdout else nil
		end
		if store.isRaftId(id) then
			local doc = frontLib.docPath(pathsOnOrigin, id)
			local text = if doc then originText(doc) else nil
			if doc and text and activeThere(doc, text) then
				cliLib.fail(activeReason(id))
			end
		end
		for _, share in kept do
			local doc = frontLib.docPath(pathsOnOrigin, share.id)
			local text = if doc then originText(doc) else nil
			if not doc or not text then
				cliLib.fail(`{share.id} is not on origin/main`)
			end
			if activeThere(doc :: string, text :: string) then
				cliLib.fail(activeReason(share.id))
			end
			local localItem = store.find(share.id)
			if not localItem then
				cliLib.fail(`{share.id} is not in this checkout: run ./zn sync first`)
			end
			if frontLib.stateOfPath(doc :: string) ~= (localItem :: store.Item).state then
				cliLib.fail(
					`{share.id} is {frontLib.stateOfPath(doc :: string)} on origin/main and {(
						localItem :: store.Item
					).state} in this checkout: run ./zn sync first`
				)
			end
		end
	end
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local branch, head = costrow.branchOf(top)
	if opts["--begin"] then
		local began = costrow.append(top, {
			ms = 0,
			kind = "begin",
			phase = phase,
			subject = note,
			id = id,
			branch = branch,
			head = head,
		})
		if not began then
			cliLib.fail("spend: could not record the stage start")
		end
		for _, share in kept do
			print(string.format("%s %s +%d/-%d began", share.id, phase, share.added, share.removed))
		end
		return
	end
	local ai: number? = nil
	local tok: number? = nil
	local modelId = model
	local modelRead = false -- the session file named the span's model (then it is not only declared)
	local noteText = note
	local openCells = "ai,tokens"
	local buf = ""
	local bufPath = costrow.bufferFile(top)
	if fs.isFile(bufPath) then
		buf = fs.readFile(bufPath)
	end
	local since: buffer.Line? = nil
	-- f0459 final-review-001 F1: an interactive agy session's span is read from its transcript too
	local spendEnv = modelcmd.envNow()
	local agySpan = modelcmd.agySession(spendEnv)
	for _, line in buffer.parse(buf) do
		if line.kind == "begin" and line.phase == phase then
			local match = line.id == id
			if not match and line.id == "" then
				match = (line.branch ~= "" and line.branch == branch)
					or (line.branch == "" and line.head ~= "" and line.head == head)
			end
			if match then
				since = line
			end
		end
	end
	if since then
		local sec = math.floor(since.ms / 1000)
		local stamped = (os.date("!%Y-%m-%dT%H:%M:%S", sec) :: string) .. ".000Z"
		local untilIso = (os.date("!%Y-%m-%dT%H:%M:%S") :: string) .. ".999Z"
		local sinceUnix = sessions.unix(stamped) or 0
		local untilUnix = sessions.unix(untilIso) or sinceUnix
		local readOk, reading =
			pcall(sessionread.span, process.cwd, stamped, sinceUnix, untilIso, untilUnix, spendEnv, agySpan)
		if readOk and reading then
			local got = reading :: any
			ai = got.ai
			tok = got.tokens
			if got.model then
				modelId = got.model
				modelRead = true
			end
			if type(got.note) == "string" and got.note ~= "" then
				noteText = `{note} {got.note}`
			end
			openCells = if type(got.unmeasured) == "string" then got.unmeasured else ""
		end
	end
	-- f0459 final-review-001 F1: with no finished agy step in the span the row takes the transcript's live model; a transcript
	-- that cannot be read leaves the typed model, marked (declared): declaredNote answers nil for agy, whose model is read
	if not modelRead and agySpan then
		local live = sessionread.agyModel(spendEnv)
		if live ~= nil then
			modelId = live
			modelRead = true
		elseif modelId ~= nil and modelId ~= "" then
			noteText = `{noteText} (declared)`
		end
	end
	-- f0421 slice 3: a model the engine neither read nor started, and no session file read for this span, is marked on its row
	if not modelRead then
		local declared = modelcmd.declaredNote(modelId, process.env :: any)
		if declared ~= nil then
			noteText = `{noteText} {declared}`
		end
	end
	if phase == "design-review" and modelId ~= nil and modelId ~= "" then
		-- a design review on the model that wrote the design is allowed, and the record says so (reviewrec, the one note)
		local reviewed = store.find(id)
		local same = if reviewed ~= nil then reviewrec.noteFor(reviewed, "prep", modelId, ".") else nil
		if same ~= nil then
			noteText = `{noteText} {same}`
		end
	end
	local homes: { [string]: string } = {}
	local extra: { [string]: { ledger.Row } } = {}
	local memberIds: { string } = {}
	for _, share in kept do
		table.insert(memberIds, share.id)
	end
	table.sort(memberIds)
	local primary = memberIds[1]
	for _, share in kept do
		local item = store.find(share.id)
		if not item then
			cliLib.fail(`{share.id} is not in this checkout: run ./zn sync first`)
		end
		local here = item :: store.Item
		homes[share.id] = here.dir
		local useAi, useTok = ai, tok
		local cellFlags = openCells
		if share.id ~= primary then
			useAi, useTok = nil, nil
			cellFlags = buffer.flags(`{cellFlags},tokens,ai`) or "tokens,ai"
		end
		extra[share.id] = {
			{
				when = when,
				subject = noteText,
				added = share.added,
				removed = share.removed,
				minutes = 0,
				how = "measured",
				phase = phase,
				tokens = useTok,
				model = modelId,
				ai = useAi,
				unmeasured = if cellFlags ~= "" then cellFlags else nil,
			},
		}
	end
	if store.isRaftId(id) then
		local raft = store.find(id)
		if raft then
			homes[id] = raft.dir
		end
	end
	local planned = costrow.plan(top, homes, extra, true)
	local wrote = costrow.writeFiles(planned)
	if #wrote == 0 then
		cliLib.fail("spend: could not write the measured row")
	end
	local addArgs = { "add", "--" }
	local commitArgs = { "commit", "-q", "--only", "-m", `tracker: spend {id} {phase}`, "--" }
	for _, path in wrote do
		table.insert(addArgs, path)
		table.insert(commitArgs, path)
	end
	local added = sh.run("git", addArgs)
	if not added.ok then
		costrow.restore(planned)
		cliLib.fail(`spend: could not stage the row: {sh.trim(added.stderr)}`)
	end
	local committed = sh.run("git", commitArgs)
	if not committed.ok then
		costrow.restore(planned)
		cliLib.fail(`spend: could not commit the row: {sh.trim(committed.stderr .. committed.stdout)}`)
	end
	costrow.writeBuffer(top, planned)
	for _, share in kept do
		liveemit.spent(
			share.id,
			phase,
			modelId,
			if share.id == primary then tok else nil,
			if share.id == primary then ai else nil
		)
		print(string.format("%s %s +%d/-%d measured", share.id, phase, share.added, share.removed))
	end
	print(sh.git({ "rev-parse", "HEAD" }))
end
