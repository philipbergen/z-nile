--!strict
-- Tracker CLI command `rework`, split from z-nile/engine/main.luau (c0441).
local approverun = require("../approverun")
local approvewalk = require("../approvewalk")
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local closing = require("../closing")
local contract = require("../contract")
local frontLib = require("../front")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local guesscheck = require("../guesscheck")
local layergit = require("../layergit")
local mainguards = require("../mainguards")
local originLib = require("../origin")
local process = require("@lune/process")
local projects = require("../projects")
local publish = require("../publish")
local sendback = require("../sendback")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local stopCmd = require("./stop")
local store = require("../store")

-- `rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons` (f0465):
-- sends an issue back to idea, design or code stage by publishing a rework.md entry to origin/main (human terminal only).
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local usage =
		'usage: rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons'
	local REWORK_OPTS: { [string]: boolean } = {
		["--stage"] = true,
		["--guess"] = true,
		["--note"] = true,
		["--lesson"] = true,
		["--ask"] = true,
		["--into"] = true,
		["--lessons"] = true,
		["--help"] = true,
	}
	for k in opts do
		if not REWORK_OPTS[k] then
			cliLib.fail(`{usage} (unknown option {k})`)
		end
	end
	if opts["--help"] then
		print(usage)
		return
	end
	if opts["--lessons"] then
		cliLib.fail("rework: --lessons is not built yet (f0423)")
	end
	local id = pos[1] or ""
	local hint = if id ~= ""
		then `./zn rework {id} --stage idea|design|code --note "..."`
		else `./zn rework <issue-id> --stage idea|design|code --note "..."`
	approvewalk.refuseAgentFor({
		fail = cliLib.fail,
		terminal = cliLib.stdinIsTerminal,
		hasOrigin = gitroot.hasOrigin,
		worktrees = gitroot.worktrees,
		projectRoot = function(): string?
			return nil
		end,
	}, "rework", id, hint)
	if #pos ~= 1 or not store.isIssueId(id) then
		cliLib.fail(usage)
	end
	local stage = if opts["--stage"] then sh.trim(opts["--stage"][1]) else ""
	if stage ~= "idea" and stage ~= "design" and stage ~= "code" then
		cliLib.fail(`{id}: --stage must be idea, design, or code (got "{stage}")`)
	end
	local note = if opts["--note"] then sh.trim(opts["--note"][1]) else ""
	if note == "" then
		cliLib.fail(`{id}: --note must be non-empty`)
	end
	local guess = if opts["--guess"] then sh.trim(opts["--guess"][1]) else "none"
	if guess == "" then
		guess = "none"
	end
	if guess ~= "none" and not string.match(guess, "^G[1-9]%d*$") then
		cliLib.fail(`{id}: --guess must be G<n> or none (got "{guess}")`)
	end
	local rawLesson = if opts["--lesson"] then sh.trim(opts["--lesson"][1]) else ""
	local rawAsk = if opts["--ask"] then sh.trim(opts["--ask"][1]) else ""
	local rawInto = if opts["--into"] then sh.trim(opts["--into"][1]) else ""
	local lesson: string? = if rawLesson ~= "" then rawLesson else nil
	local ask: string? = if rawAsk ~= "" then rawAsk else nil
	local into: string? = if rawInto ~= "" then rawInto else nil
	if (lesson ~= nil) ~= (ask ~= nil) then
		cliLib.fail(`{id}: --lesson and --ask must be given together`)
	end
	if ask and not string.find(ask, "?", 1, true) then
		cliLib.fail(`{id}: --ask must contain a question mark (?)`)
	end
	if into and not lesson then
		cliLib.fail(`{id}: --into requires --lesson and --ask`)
	end
	local walkRun: string? = process.env.ZN_APPROVE_RUN
	if walkRun == "" then
		walkRun = nil
	end
	if walkRun and not approverun.validRun(walkRun) then
		cliLib.fail(`{id}: ZN_APPROVE_RUN is not a run id (YYYYMMDDTHHMMSSZ-xxxx)`)
	end
	if not guardLib.publishing() then
		cliLib.fail("rework needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	end
	sh.run("git", { "fetch", "-q", "origin" })
	local reg, regErr = projects.at("origin/main")
	if not reg then
		cliLib.fail(`{id}: cannot read projects at origin/main: {regErr}`)
	end
	local roots = projects.roots(reg :: projects.Registry)
	local itemDir: string? = nil
	local itemRoot: string? = nil
	local itemState: store.State? = nil
	for _, r in roots do
		for _, st in { "active", "backlog", "done" } :: { store.State } do
			local d = store.dirFor("issue", st, id, r)
			if sh.run("git", { "cat-file", "-e", `origin/main:{d}/{id}.md` }).ok then
				itemDir, itemRoot, itemState = d, r, st
				break
			end
		end
		if itemDir then
			break
		end
	end
	if not itemDir or not itemRoot or not itemState then
		cliLib.fail(`{id} is not an issue on origin/main`)
	end
	if itemState == "done" then
		cliLib.fail(`{id} is done on origin/main: cannot rework a done issue`)
	end
	local originDoc = sh.git({ "show", `origin/main:{itemDir}/{id}.md` })
	if closing.closedDoc(originDoc) then
		cliLib.fail(`{id} is closed (won't do) on origin/main: cannot rework a closed issue`)
	end
	local originFront = frontLib.frontOf(originDoc)
	local raftId = originFront.raft or ""

	-- Read guesses.md from origin/main and (when active) the raft's top layer, plus any layer approval timestamp
	local originGuessRes = sh.run("git", { "show", `origin/main:{itemDir}/{guesscheck.lib.FILE}` })
	local originGuessText: string? = if originGuessRes.ok then originGuessRes.stdout else nil
	local layerGuessText: string? = nil
	local layerAppWhen: string? = nil
	local topLayerName: string? = nil
	if itemState == "active" and raftId ~= "" then
		local layers = layergit.layersOf(raftId)
		local topLayer = layers[#layers]
		if topLayer then
			topLayerName = topLayer.name
			local tip = layergit.layerTip(topLayer)
			if tip then
				local lg = sh.run("git", { "show", `{tip}:{itemDir}/{guesscheck.lib.FILE}` })
				if lg.ok then
					layerGuessText = lg.stdout
				end
				local la = sh.run("git", { "show", `{tip}:{itemDir}/{contract.FILE}` })
				if la.ok then
					layerAppWhen = sendback.lastApprovalWhen(la.stdout)
				end
			end
		end
	end
	if guess ~= "none" then
		if not (guesscheck.lib.has(originGuessText, guess) or guesscheck.lib.has(layerGuessText, guess)) then
			cliLib.fail(`{id}: guess {guess} is not in guesses.md`)
		end
	end
	local layerOnlyGuess = guess ~= "none" and not guesscheck.lib.has(originGuessText, guess)

	local codeRejected: string? = nil
	if stage == "code" then
		if itemState ~= "active" or raftId == "" then
			cliLib.fail(`{id}: code rework requires an active issue with a finished layer`)
		end
		local pid = layergit.finishPatchId(raftId, id)
		if not pid then
			cliLib.fail(
				`{id}: has no finished layer in {raftId} (run ./zn finish {id} first, or rework at design/idea stage)`
			)
		end
		codeRejected = `patch {pid}`
	else
		if itemState == "active" then
			if raftId == "" then
				cliLib.fail(`{id} is active on origin/main with no raft: stop it first`)
			end
			if not gitroot.inMainCheckout() then
				cliLib.fail(
					`{id} is active in {raftId}: run ./zn rework {id} --stage {stage} from the main checkout, or run ./zn stop {raftId} first`
				)
			end
			stopCmd({ raftId }, {}, "")
			if layerOnlyGuess and topLayerName then
				local slug = originFront.slug or id
				print(
					`Note: {guess} was recorded on layer branch {topLayerName}; carry {guess} into guesses.md during prep-{slug}.`
				)
			end
		end
	end

	local chosenN = 0
	originLib.refuseStale()
	local r = boardrefresh.published(publish.commit(".", function(paths, read, _roots, _counter)
		local doc = frontLib.docPath(paths, id)
		local curDoc = doc and read(doc)
		if not doc or not curDoc then
			return `{id} is not on origin/main`
		end
		local stNow = frontLib.stateOfPath(doc)
		if stNow == "done" then
			return `{id} is done on origin/main: cannot rework a done issue`
		end
		if closing.closedDoc(curDoc) then
			return `{id} is closed (won't do) on origin/main: cannot rework a closed issue`
		end
		if stage == "code" and (stNow :: string) ~= "active" then
			return `{id} is {stNow} on origin/main: code rework requires an active issue`
		end
		if stage ~= "code" and (stNow :: string) ~= "backlog" then
			return `{id} is {stNow} on origin/main: {stage} rework requires a backlog issue`
		end
		local curDir = string.sub(doc, 1, #doc - #id - 4)
		local existingRw = read(`{curDir}/{sendback.FILE}`)
		local existingApp = read(`{curDir}/{contract.FILE}`)
		local afterWhen = sendback.lastApprovalWhen(existingApp)
		if layerAppWhen and (not afterWhen or layerAppWhen > afterWhen) then
			afterWhen = layerAppWhen
		end
		if existingRw then
			local prev, perr = sendback.parse(existingRw)
			if not prev then
				return `{id}: {sendback.FILE} does not parse: {perr}`
			end
			if #prev > 0 then
				local lastRw = prev[#prev].when
				if not afterWhen or lastRw > afterWhen then
					afterWhen = lastRw
				end
			end
		end
		local rejected = codeRejected
		if not rejected then
			local parts = guesscheck.treeParts(id, curDir, paths, read)
			if not parts then
				return `{id}: cannot build contract hash on origin/main`
			end
			rejected = contract.hash(parts)
		end
		local when = sendback.afterIso(os.date("!%Y-%m-%dT%H:%M:%SZ") :: string, afterWhen)
		local newRw, n, aerr = sendback.append(existingRw, {
			stage = stage :: "idea" | "design" | "code",
			when = when,
			guess = guess,
			rejected = rejected :: string,
			owner = note,
			lesson = lesson,
			ask = ask,
			into = into,
			run = walkRun,
		})
		if not newRw or not n then
			return `{id}: {aerr or "cannot build rework.md"}`
		end
		chosenN = n
		local changes: { publish.Change } = {
			{ path = `{curDir}/{sendback.FILE}`, content = newRw },
		}
		if stage == "idea" or stage == "design" then
			local f = frontLib.frontOf(curDoc)
			local updated = frontLib.withFront(curDoc, "design", "draft")
			if statusLib.effective(f, "backlog") ~= "preparing" then
				updated = frontLib.withFront(updated, "status", stamps.stamp("new"))
			end
			table.insert(changes, { path = doc, content = updated })
		end
		return changes
	end, function()
		return `tracker: rework {id} {stage} W{chosenN}`
	end))
	if not r.ok then
		cliLib.fail(r.reason or `rework {id}: publish failed`)
	end
	if gitroot.inMainCheckout() then
		mainguards.pullMain()
	end
	print(`reworked {id} at {stage} stage (W{chosenN})`)
end
