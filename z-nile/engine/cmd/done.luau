--!strict
-- Tracker CLI command `done`, split from z-nile/engine/main.luau (c0441).
local approval = require("../approval")
local boardrefresh = require("../boardrefresh")
local checks = require("../checks")
local cliLib = require("../cli")
local dc = require("../discardedge")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gateLib = require("../gate")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local guesscheck = require("../guesscheck")
local hb = require("../heartbeatedge")
local heartbeat = require("../heartbeat")
local layergit = require("../layergit")
local ledger = require("../ledger")
local lifecycle = require("../lifecycle")
local lightgit = require("../lightgit")
local liveemit = require("../liveemit")
local modelcmd = require("../modelcmd")
local openlist = require("../openlist")
local pathsLib = require("../paths")
local process = require("@lune/process")
local projects = require("../projects")
local promotedLib = require("../promoted")
local recording = require("../recording")
local selLib = require("../../lib/select")
local sendback = require("../sendback")
local sessionread = require("../sessionread")
local sh = require("../../lib/sh")
local stack = require("../stack")
local stamps = require("../stamps")
local stdio = require("@lune/stdio")
local store = require("../store")
local treehash = require("../treehash")
local workerlive = require("../workerlive")

-- Latest review round must be resolved: verdict approve, or a same-numbered refute file that
-- answers every finding id with "fixed", "refuted" or a valid "deferred <id>: <why>", or a human
-- ruling under ## Open to the human in the raft's document.
local function reviewProblem(raft: store.Item): string?
	local reviewPrefix, refutePrefix, latest = layergit.latestReview(raft)
	if latest == 0 then
		return "no final-review-NNN.md (no review-NNN.md may stand in for the final review): run the final review first"
	end
	local num = string.format("%03d", latest)
	local reviewName = `{reviewPrefix}-{num}.md`
	local refuteName = `{refutePrefix}-{num}.md`
	local review = "\n" .. fs.readFile(`{raft.dir}/{reviewName}`)
	local verdict = string.match(review, "\n[Vv]erdict:%s*(%a+)")
	if verdict == "approve" then
		return nil
	end
	local raftDoc = if fs.isFile(raft.doc) then fs.readFile(raft.doc) else ""
	local refutePath = `{raft.dir}/{refuteName}`
	return openlist.unanswered({
		review = string.sub(review, 2),
		refute = if fs.isFile(refutePath) then fs.readFile(refutePath) else "",
		doc = raftDoc,
		reviewName = reviewName,
		refuteName = refuteName,
		isBacklog = function(id: string): boolean
			local item = store.find(id)
			return item ~= nil and item.kind == "issue" and item.state == "backlog"
		end,
	})
end

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	checks.refuseListMode()
	local raft = store.get(pos[1] or cliLib.fail("usage: done <R-id>"))
	if raft.kind ~= "raft" or raft.state ~= "active" then
		cliLib.fail(`{raft.id} must be an active raft`)
	end
	-- c0274 ("refuse"): the old lead of a readied raft that was taken over (stop, then ready) is refused. Only the work
	-- claim (active-…) this checkout adopted counts; where origin cannot be read there is nothing to compare
	local workStamp = stamps.stampMemory(raft.id)
	if string.match(workStamp, "^active%-") and guardLib.publishing() and not guardLib.guarded(true) then
		local paths = hb.beatPaths()
		if paths then
			local at = hb.claimStampOf(paths, raft.id)
			local held = heartbeat.holds(workStamp, at)
			if held == "taken" or held == "ended" then
				cliLib.fail(
					`{heartbeat.lostText(raft.id, at)}: this checkout's work is no longer the claim's; stop here (./zn lost lists lost work to pick up)`
				)
			end
		end
	end
	-- c0282: every member gets a `delivered` row naming who ran done; read before anything changes
	local actor = lifecycle.who(opts)
	for _, m in store.members(raft.id) do
		lifecycle.check(m.dir)
	end
	if sh.git({ "status", "--porcelain" }) ~= "" then
		cliLib.fail("commit everything first (./zn commit); done needs a clean tree")
	end
	local whyOld = layergit.oldShapeRefusal(raft)
	if whyOld then
		cliLib.fail(whyOld)
	end
	if gitroot.hasOrigin() then
		sh.git({ "fetch", "--quiet", "origin" })
	end
	local issues = layergit.orderedMembers(raft)
	local layers = layergit.layersOf(raft.id)
	if #layers == 0 then
		cliLib.fail(`{raft.id} has no layers: ./zn start {raft.id}`)
	end
	-- f0399: right after the fetch, as the Design says and land.spec pins (a guess removed in a commit not yet
	-- pushed is named as that, before the tree is compared with the published top layer)
	for _, m in issues do
		local dropped = guesscheck.guessesKept(m, { "origin/main", `origin/{layers[#layers].name}` })
		if dropped then
			cliLib.fail(dropped)
		end
	end
	-- The commit that will be merged is the published top layer. The working tree has to be that
	-- commit before any check reads it: a lower layer, or a top layer behind origin, is a different tree.
	local topLayer = layers[#layers]
	local land = layergit.layerTip(topLayer) or cliLib.fail(`{topLayer.name} has no tip`)
	local here = sh.git({ "rev-parse", "HEAD" })
	local hereName = sh.git({ "branch", "--show-current" })
	if hereName == "" then
		hereName = "detached HEAD"
	end
	if here ~= land then
		cliLib.fail(`{hereName} is {here} and {topLayer.name} is {land}: done checks the commit it lands`)
	end
	-- c0435, c0458: a review that raised tickets is named first: their other findings are the full path's business
	local lightVerdict = lightgit.of(raft)
	if lightVerdict.levelProblem then
		cliLib.fail(
			`{raft.id}: {lightVerdict.levelProblem}: fix the review's Level line (easy, normal or risky) before anything lands`
		)
	end
	if lightVerdict.raised then
		local named: { string } = {}
		for ticket, level in lightVerdict.raised :: { [string]: string } do
			table.insert(named, `{ticket} to {level}`)
		end
		table.sort(named)
		cliLib.fail(
			`{raft.id}: a final review raised {table.concat(named, ", ")}: nothing lands. Run ./zn stop {raft.id} (it empties the raft and gives it back to the backlog, publishes each raised risk: and sets each raised ticket back to design: draft; the other members stay prepared with no raft), then z-design in full for each raised ticket (every section, acceptance specs, experiments and size; a design review only for a risky ticket), then ./zn ready <id> (it readies the ticket alone).`
		)
	end
	local problem = reviewProblem(raft)
	if problem then
		cliLib.fail(problem)
	end
	-- c0488: fail fast on an origin/main merge conflict before running slow raft check.sh
	local preOnto, preOntoPr = layergit.raftBase(raft.id)
	if preOntoPr == "main" then
		local clean, conflictDetail = layergit.canMergeCleanly(preOnto, land)
		if not clean then
			cliLib.fail(stack.doneConflict(topLayer.name, raft.id, conflictDetail))
		end
	end
	if not checks.runCheck(raft) then
		sh.exitIfNotStarted()
		cliLib.fail(`{raft.id} check.sh failed; not done`)
	end
	local unnamedGuess = guesscheck.guessedGap(raft)
	if unnamedGuess then
		cliLib.fail(unnamedGuess)
	end
	for _, m in issues do
		local memberGuess = guesscheck.guessedGap(m)
		if memberGuess then
			cliLib.fail(memberGuess)
		end
	end
	local sendbackDone = sendback
	if layergit.readyRecord(raft.id).lands then
		-- f0399, f0465: nothing lands without an approval that holds in the tree being landed and no open/unreapproved rework
		local waiting: { string } = {}
		for _, m in issues do
			local appPath = approval.file(m)
			local appText = if fs.isFile(appPath) then fs.readFile(appPath) else nil
			local rw = guesscheck.reworkStateFor(m, sendbackDone.lastApprovalWhen(appText))
			if rw.open then
				cliLib.fail(
					`{raft.id}: {m.id} has open rework W{rw.openEntry.n} ({rw.openEntry.stage}): finish the rework before ./zn done {raft.id}`
				)
			end
			local gap = guesscheck.approvalGap(m)
			if gap then
				table.insert(waiting, `{m.id} ({gap})`)
			elseif rw.since ~= nil then
				table.insert(waiting, `{m.id} (reworked since approval (W{rw.since}))`)
			end
		end
		if #waiting > 0 then
			cliLib.fail(
				`{raft.id} waits for approval: {table.concat(waiting, ", ")}. The person runs ./zn approve <id> in a terminal, from anywhere in the checkout; ./zn guesses {raft.id} lists what to review.`
			)
		end
	else
		for _, m in store.members(raft.id) do
			-- An approval `ready` published stays required: deleting approval.md on the branch is not a way
			-- past the check. An item readied before approval has none on origin/main and is left alone.
			local onMain =
				sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{approval.file(m)}` }).ok
			local drift = approval.refusal(".", m, onMain)
			if drift then
				cliLib.fail(drift)
			end
			local appPath = approval.file(m)
			local appText = if fs.isFile(appPath) then fs.readFile(appPath) else nil
			local rw = guesscheck.reworkStateFor(m, sendbackDone.lastApprovalWhen(appText))
			if rw.open then
				cliLib.fail(
					`{raft.id}: {m.id} has open rework W{rw.openEntry.n} ({rw.openEntry.stage}): finish the rework before ./zn done {raft.id}`
				)
			end
			if rw.since ~= nil then
				cliLib.fail(`{m.id}: reworked since approval (W{rw.since}). Run ./zn approve {m.id} again.`)
			end
		end
	end
	local verdict = layergit.reviewVerdict(raft)
	if not verdict then
		cliLib.fail(`{raft.id} has no Verdict line: a verdict nobody wrote is not recorded`)
	end
	if #layers ~= #issues then
		cliLib.fail(`{raft.id} has {#layers} layer(s) for {#issues} issue(s)`)
	end
	local onto, ontoPr = layergit.raftBase(raft.id)
	if ontoPr ~= "main" then
		local on = layergit.readyRecord(raft.id).on :: string
		cliLib.fail(
			`{raft.id} is built on {on}, which has not landed: ./zn done {on} first, then ./zn restack {raft.id}`
		)
	end
	onto = (
		layergit.layerOneBase(
			raft.id,
			layergit.layerTip(layers[1]) or cliLib.fail(`{layers[1].name} has no tip`)
		)
	)
	local forkBase = onto
	for i, layer in layers do
		if layer.position ~= i or layer.issue ~= issues[i].id then
			cliLib.fail(`{raft.id} layer {i} is {layer.name}, expected {issues[i].id}`)
		end
		local tip = layergit.layerTip(layer) or cliLib.fail(`{layer.name} has no tip`)
		if not sh.run("git", { "merge-base", "--is-ancestor", onto, tip }).ok then
			cliLib.fail(`{layer.name} is not stacked on the layer below: ./zn restack {raft.id}`)
		end
		if not layergit.layerFinished(layer, onto) then
			cliLib.fail(`{layer.issue} is not finished: ./zn finish {layer.issue}`)
		end
		onto = tip
	end
	local traceFindings = frontLib.traceProblems(raft)
	if #traceFindings > 0 then
		cliLib.fail(`{raft.id} trace --check failed:\n{table.concat(traceFindings, "\n")}`)
	end
	local bindIds: { string } = {}
	for _, issue in issues do
		table.insert(bindIds, issue.id)
	end
	local landing = raft
	local raftDiff = layergit.diffPaths(forkBase)
	local function surfaceAt(rev: string): string?
		local revReg = projects.at(rev)
		if not revReg then
			return nil
		end
		local rProj = projects.projectOf(revReg, landing.root)
		local rName = if rProj then rProj.name else ""
		local extra: { string } | string = if treehash.touchesUnowned(raftDiff, revReg)
			then "ALL"
			else selLib.staticProjects(selLib.rules(revReg), raftDiff)
		return treehash.blastRadius(rev, rName, revReg, extra)
	end
	local forkSurface = surfaceAt(forkBase)
	local testedSurface: string? = nil
	local lostRows: { [string]: { ledger.Row } } = {}
	for attempt = 1, stack.DONE_ATTEMPTS do
		local attemptRows: { [string]: { ledger.Row } } = {}
		raft = landing
		local layerBranch = sh.git({ "branch", "--show-current" })
		local baseRef = if layergit.shaOf("origin/main")
			then "origin/main"
			elseif layergit.shaOf("main") then "main"
			else layergit.mainTip()
		local mergedOnto = layergit.shaOf(baseRef) or ""
		sh.git({ "switch", "--detach", baseRef })
		local top = topLayer.name
		local merged = sh.run("git", { "merge", "--no-ff", "--no-commit", land })
		if not merged.ok then
			sh.run("git", { "merge", "--abort" })
			if layerBranch ~= "" then
				sh.git({ "switch", "--quiet", layerBranch })
			end
			cliLib.fail(stack.doneConflict(top, raft.id, sh.trim(merged.stderr .. merged.stdout)))
		end
		local bound = false
		-- Promote sequestered acceptance specs into the permanent suite, then prove they still pass
		-- there (type check + structural meta spec + spec-isolation + the specs themselves). Roll back on failure.
		local promoted: { string } = {}
		for _, m in store.members(raft.id) do
			local acc = `{m.dir}/acceptance`
			if fs.isDir(acc) and #fs.readDir(acc) > 0 then
				local dest = promotedLib.promotedDir(m)
				fs.writeDir(string.match(dest, "^(.*)/[^/]+$") :: string)
				sh.git({ "mv", acc, dest })
				for _, name in fs.readDir(dest) do
					if string.match(name, "%.spec%.luau$") then
						table.insert(promoted, `{dest}/{name}`)
					end
				end
			end
		end
		-- Move everything to done/ now, so the gate sees the final tree. A rollback (git reset --hard HEAD) undoes
		-- both the promotion and the moves, since nothing is committed yet.
		local members = store.members(raft.id)
		local movedDirs: { string } = {}
		for _, m in members do
			table.insert(movedDirs, store.dirFor(m.kind, "done", m.id, m.root))
		end
		table.insert(movedDirs, store.dirFor(raft.kind, "done", raft.id, raft.root))
		local function rollback()
			if bound then
				sh.git({ "reset", "--hard", layerBranch })
			else
				sh.run("git", { "merge", "--abort" })
			end
			if layerBranch ~= "" then
				sh.run("git", { "switch", "--quiet", layerBranch })
			end
			-- git removes the folders it empties; if one is left, store.find would see a duplicate id
			for _, dir in movedDirs do
				if fs.isDir(dir) and #fs.readDir(dir) == 0 then
					fs.removeDir(dir)
				end
			end
		end
		-- every moved item's check.sh follows the move: its own item paths name done/ from now on (c0067)
		local doneDirs: { [string]: string } =
			{ [raft.id] = store.dirFor("raft", "done", raft.id, raft.root) }
		for _, m in members do
			doneDirs[m.id] = store.dirFor("issue", "done", m.id, m.root)
		end
		local movedItems: { store.Item } = {}
		for _, m in members do
			table.insert(movedItems, gitroot.move(m, "done"))
		end
		-- c0282: the rows are staged with the moves, so a rollback (git merge --abort / reset --hard) removes them and a retry appends once
		local rowsOk, rowsErr = pcall(function()
			local detail = lifecycle.prov().raftDetail(raft.id, nil)
			for _, item in movedItems do
				lifecycle.append(item.dir, item.id, "delivered", actor, detail)
			end
		end)
		if not rowsOk then
			rollback()
			cliLib.fail(`a delivered row could not be written (rolled back): {rowsErr}`)
		end
		raft = gitroot.move(raft, "done")
		table.insert(movedItems, raft)
		for _, item in movedItems do
			local check = `{item.dir}/check.sh`
			if fs.isFile(check) then
				local text = fs.readFile(check)
				local rewritten = pathsLib.rewrite(text, doneDirs)
				if rewritten ~= text then
					fs.writeFile(check, rewritten)
					sh.git({ "add", check })
				end
			end
		end
		-- finish already wrote each layer's watch from that layer's own files. Capturing again, from the
		-- merge, would give every ticket the whole stack: a finish commit's subject is not an Issue: trailer.
		local curSurface = surfaceAt(mergedOnto)
		local skipGate = testedSurface ~= nil and curSurface ~= nil and curSurface == testedSurface
		if skipGate then
			print(stack.doneSkipGate(landing.id, attempt))
		elseif gateLib.doneGate(process.env) == "promoted" then
			print("done: inside a spec run, so the gate is skipped; checking the promoted specs")
			if #promoted > 0 then
				print("\n=== promoted acceptance specs: type check + meta + spec-isolation + run")
				if not promotedLib.promotedChecksAll(raft, promoted, true) then
					rollback()
					cliLib.fail(
						"promoted acceptance specs fail in tests/acceptance (rolled back); fix and retry done"
							.. stack.restackHint(landing.id)
					)
				end
			end
		else
			print("\n=== affected gate on the done tree")
			local gateOk: boolean
			if stack.doneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) then
				gateOk = sh.stream("bash", { "z-nile/check.sh", "--affected", "--base", forkBase })
			else
				gateOk = sh.stream("bash", { "z-nile/check.sh", "--affected" })
			end
			if not gateOk then
				rollback()
				sh.exitIfNotStarted()
				cliLib.fail(
					"the affected gate fails on the done tree (rolled back); fix and retry done"
						.. stack.restackHint(landing.id)
				)
			end
		end
		if not skipGate and curSurface ~= nil then
			testedSurface = curSurface
		end
		if fs.isFile(recording.FOCUS_FILE) then
			fs.removeFile(recording.FOCUS_FILE)
		end
		local doneTracePath = `{store.dirFor("raft", "done", raft.id, raft.root)}/trace.md`
		local reading = sessionread.running(nil, modelcmd.agySession(modelcmd.envNow()))
		local committed, commitErr = pcall(function()
			attemptRows = recording.recordAndCommit(
				raft,
				stack.bindMessage(raft.id, bindIds, verdict :: string, doneTracePath),
				{},
				nil,
				true,
				"deliver",
				nil,
				nil,
				reading,
				lostRows
			)
		end)
		if not committed then
			rollback()
			cliLib.fail(`binding commit failed (rolled back): {commitErr}`)
		end
		bound = true
		-- Remember each pull request's base, retarget it to main, and put that base back if the push fails.
		-- GitHub marks a pull request merged when its head is reachable from its base; base main does that
		-- once the binding commit is on main. Retargeting first and then failing the push would leave the
		-- pull request pointing at main while main does not have the commit.
		local retargeted: { { number: string, base: string, layer: string } } = {}
		local lostBases: { string } = {}
		local function restoreBases()
			local unrestored: { string } = {}
			for _, row in retargeted do
				if row.base ~= "main" then
					local back = sh.run("gh", { "pr", "edit", row.number, "--base", row.base })
					if not back.ok then
						table.insert(unrestored, row.layer)
						table.insert(lostBases, `gh pr edit {row.number} --base {row.base}`)
					end
				end
			end
			return unrestored
		end
		if gitroot.onGitHub() then
			for _, layer in layers do
				local listed = sh.run("gh", {
					"pr",
					"list",
					"--head",
					layer.name,
					"--state",
					"open",
					"--json",
					"number",
					"-q",
					".[0].number",
				})
				local number = if listed.ok then sh.trim(listed.stdout) else ""
				if number ~= "" and number ~= "null" then
					local viewed = sh.run("gh", {
						"pr",
						"view",
						number,
						"--json",
						"baseRefName",
						"-q",
						".baseRefName",
					})
					local oldBase = if viewed.ok then sh.trim(viewed.stdout) else ""
					if oldBase == "" then
						rollback()
						cliLib.fail(`could not read the pull request base for {layer.name} (rolled back)`)
					end
					local edited = sh.run("gh", { "pr", "edit", number, "--base", "main" })
					if not edited.ok then
						local unrestored = restoreBases()
						rollback()
						local extra = if #unrestored > 0
							then `; could not put back {table.concat(unrestored, ", ")}`
							else ""
						cliLib.fail(
							`could not retarget the pull request for {layer.name} (rolled back){extra}`
						)
					end
					table.insert(retargeted, { number = number, base = oldBase, layer = layer.name })
				end
			end
		end
		if gitroot.hasOrigin() then
			-- HEAD is detached, so the destination has to be a full ref. This is the binding commit on main.
			local pushed = sh.run("git", { "push", "--quiet", "origin", "HEAD:refs/heads/main" })
			if not pushed.ok then
				sh.run("git", { "fetch", "--quiet", "origin" })
				local now = layergit.shaOf("origin/main") or mergedOnto
				if now == sh.git({ "rev-parse", "HEAD" }) then
					-- the push reached origin and reported failure (the connection dropped after it): it landed
					print(stack.donePushLanded(landing.id))
				else
					local unrestored = restoreBases()
					rollback()
					local extra = if #unrestored > 0
						then `; could not put back {table.concat(unrestored, ", ")}`
						else ""
					local next = stack.doneRetry(now ~= mergedOnto, attempt, #unrestored == 0)
					if next == "again" then
						lostRows = attemptRows
						local nextSurface = surfaceAt(now)
						if testedSurface ~= nil and nextSurface ~= nil and nextSurface == testedSurface then
							print(stack.doneAgainSkip(landing.id, attempt + 1))
						else
							print(stack.doneAgain(landing.id, attempt + 1))
						end
						continue
					elseif next == "lost" then
						cliLib.fail(stack.doneLost(landing.id, lostBases))
					elseif next == "moved" then
						cliLib.fail(stack.doneMoved(landing.id))
					end
					cliLib.fail(
						`could not push the binding commit to main (rolled back){extra}: {sh.trim(
							pushed.stderr
						)}`
					)
				end
			end
		end
		break
	end
	-- The work claim ends with the raft, after the last step that can roll back: a rolled-back done keeps its memory,
	-- and a finished worktree is never told it was taken over.
	stamps.dropStamp(raft.id)
	-- c0275: the raft and its issues are finished: no mark, no beater work, and the work claim's heartbeat branch goes
	for _, finished in { raft.id, table.unpack(bindIds) } do
		hb.dropMark(finished)
	end
	if sh.run("git", { "branch", "-f", "main", "HEAD" }).ok then
		sh.git({ "switch", "--quiet", "main" })
	else
		-- main is checked out in the main checkout. Fast-forward that checkout; this one stays on the commit.
		local root = gitroot.mainRoot()
		local before = sh.git({ "-C", root, "rev-parse", "HEAD" })
		local pulled = sh.run("git", { "-C", root, "pull", "--ff-only", "--quiet" })
		if pulled.ok then
			boardrefresh.sweepStale(root, before, sh.git({ "-C", root, "rev-parse", "HEAD" }))
		else
			stdio.ewrite(
				`landed on origin/main, but pulling the main checkout failed: {sh.trim(pulled.stderr)}\n`
			)
		end
	end
	liveemit.emit("landed", { raft = raft.id, project = liveemit.projectOf(raft.root) })
	workerlive.releaseUnit(raft.id, "done")
	-- c0275: the work claim's heartbeat branch goes once the delivery is on main (it is no claim there any more)
	if workStamp ~= "" then
		hb.dropBranch(workStamp)
	end
	-- c0277: the raft is finished: the worktrees discarded for it go (unless they still hold unrecovered work)
	local swept, sweep = pcall(dc.sweepDiscarded, true)
	if swept then
		dc.sweepSay(sweep :: any, false)
	end
	print(`landed {raft.id}`)
end
