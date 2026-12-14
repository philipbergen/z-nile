--!strict
-- Tracker CLI command `stop`, split from z-nile/engine/main.luau (c0441).
local audit = require("../audit")
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local dc = require("../discardedge")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local hb = require("../heartbeatedge")
local heartbeat = require("../heartbeat")
local layergit = require("../layergit")
local lightgit = require("../lightgit")
local mainguards = require("../mainguards")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local stdio = require("@lune/stdio")
local store = require("../store")
local workerlive = require("../workerlive")

-- A status-only publish: every id's document on origin/main gets `status` (no move). `verify(id, effectiveStatus)`
-- refuses an id, inside the build, with a reason.
local function restampOnOrigin(
	ids: { string },
	status: string,
	message: string,
	verify: (id: string, st: string) -> string?
): publish.Result
	originLib.refuseStale()
	return boardrefresh.published(publish.commit(".", function(paths, read)
		local changes: { publish.Change } = {}
		for _, id in ids do
			local doc = frontLib.docPath(paths, id)
			local text = doc and read(doc)
			if not doc or not text then
				return `{id} is not on origin/main`
			end
			local refusal = verify(id, statusLib.effective(frontLib.frontOf(text), frontLib.stateOfPath(doc)))
			if refusal then
				return refusal
			end
			table.insert(changes, { path = doc, content = frontLib.withFront(text, "status", status) })
		end
		return changes
	end, message))
end

-- `stop <issue>` (R0050 code review 003 F1): gives back one active issue whose raft is retired, missing or empty (a
-- dead raft can't be stopped as a raft): the same published move to the backlog, stamped prepared, check.sh paths
-- rewritten back, that stop gives a member. Its raft: line is left: audit then names `unfold` for it (a backlog
-- issue), which clears it in a rafting PR. An issue whose raft is live is refused: stop the raft.
local function stopIssue(id: string)
	if not store.isIssueId(id) then
		cliLib.fail(`{id} is neither a raft nor an issue`)
	end
	mainguards.mainCheckoutGuards("stop")
	local pulled = mainguards.pullMain()
	if pulled then
		cliLib.fail(`stop: cannot fast-forward the main checkout: {pulled}`)
	end
	local issue = store.get(id)
	if issue.state ~= "active" then
		cliLib.fail(`{id} is in {issue.dir} on origin/main: stop <issue> gives back an active issue only`)
	end
	local fm = store.readFront(issue.doc)
	local raftId = fm.raft or ""
	-- the one rule audit uses too (audit.raftHolds, review 004 F1): refused only when stop <R-id> takes it
	local raft = if store.isRaftId(raftId) then store.find(raftId) else nil
	local raftStatus = if raft then store.readFront(raft.doc).status else nil
	if audit.raftHolds(fm, if raft then raft.dir else nil, raftStatus) then
		cliLib.fail(`{id} is held by its raft {raftId}: use ./zn stop {raftId}`)
	end
	local function stillActive(item: string, now: string): string?
		return if now == "active" then nil else `{item} is {now} on origin/main, not active: nothing to stop`
	end
	local why = if raftId == "" then "no raft" else `raft {raftId} doesn't hold it`
	local r = frontLib.moveOnOrigin(
		{ id },
		"backlog",
		stamps.stamp("prepared"),
		`tracker: stop {id} ({why})`,
		stillActive
	)
	if not r.ok then
		cliLib.fail(`stop: {r.reason}`)
	end
	local failed = mainguards.pullMain()
	if failed then
		cliLib.fail(`stopped on origin/main, but pulling the main checkout failed: {failed}`)
	end
	workerlive.releaseUnit(id, "back")
	print(`gave back {id} ({why}): it is in the backlog, prepared`)
end

-- `stop <R-id>`: gives back a readied raft (moves it and its members to the backlog on origin/main, stamped prepared,
-- check.sh paths rewritten back) or a raft claimed by the legacy `start` (a status-only publish). Removes prompt.md,
-- pulls the main checkout and names the raft's branch and PR, which are left as they are.
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local raftId = pos[1] or cliLib.fail("usage: stop <R-id> | stop <issue>")
	if not store.isRaftId(raftId) then
		stopIssue(raftId)
		return
	end
	mainguards.mainCheckoutGuards("stop")
	local pulled = mainguards.pullMain()
	if pulled then
		cliLib.fail(`stop: cannot fast-forward the main checkout: {pulled}`)
	end
	local raft = store.get(raftId) -- looked up after the pull: the tree is now origin/main
	local st = statusLib.effective(frontLib.frontOf(fs.readFile(raft.doc)), raft.state)
	-- Who is given back is decided by the claim, not by membership fields (review 003 F3, the third finding on
	-- membership): `ready` and `start` stamp the raft and every issue they claim with one fresh `active-…` value, so
	-- the claimed set is exactly the issues carrying the raft's own stamp. Neither the issues: list nor a raft: edit
	-- made since can add or drop one. An issue that names the raft but carries another status was never claimed
	-- with it (filed after the claim, say): it is left as it is and named in a warning.
	local claim = frontLib.frontOf(fs.readFile(raft.doc)).status
	local ids: { string } = {}
	local left: { string } = {}
	local rtitle = store.readFront(raft.doc).title or raft.slug
	local value = stamps.stamp("prepared")
	local r: publish.Result
	if not ((raft.state == "active" or raft.state == "backlog") and st == "active") then
		cliLib.fail(
			`{raft.id} is {st} in {raft.dir} on origin/main: only a readied or started raft is stopped`
		)
	end
	if not claim or not string.match(claim, "^active%-") then
		cliLib.fail(
			`{raft.id} has no claim stamp on origin/main (status: {claim or "none"}): give it back by hand`
		)
	end
	for _, issue in store.all("issue") do
		local raw = frontLib.frontOf(fs.readFile(issue.doc)).status
		-- a done issue of another raft that once carried this value (claims are unique only since R0025) is not ours
		local foreignDone = issue.state == "done" and store.readFront(issue.doc).raft ~= raft.id
		if raw == claim and not foreignDone then
			if issue.state ~= raft.state then
				cliLib.fail(
					`{issue.id} is in {issue.dir} on origin/main, not beside {raft.id}: stop does not move it back`
				)
			end
			table.insert(ids, issue.id)
		elseif store.readFront(issue.doc).raft == raft.id and issue.state ~= "done" then
			table.insert(left, issue.id)
		end
	end
	local all = { raft.id }
	for _, id in ids do
		table.insert(all, id)
	end
	-- checked again inside the build: an item that left `active` since the pull (merged, done) is never touched
	local function stillActive(id: string, now: string): string?
		return if now == "active" then nil else `{id} is {now} on origin/main, not active: nothing to stop`
	end
	-- c0274: the subject records the claim that was given back and its verdict (live or parked, lost, unjudged), so a
	-- takeover of a lost readied raft (stop, then ready) is traceable in git log. The verdict is a record only (the user:
	-- "Drop in-place re-adoption"): it is read before the give-back and fails closed
	local note = heartbeat.stopNote(claim :: string, "unknown", 0)
	-- hb.beatPaths returns the failure (originPaths would exit the process)
	local judgedStop: hb.Judged? = nil
	local stopPaths = hb.beatPaths()
	if stopPaths then
		local okCall, got = pcall(function(): hb.Judged
			return hb.judgeAll(stopPaths)
		end)
		judgedStop = if okCall then got else nil
	end
	-- unreadable pull requests leave only the stale verdicts unsettled (a live one stays live); unreadable beats leave none
	if judgedStop and not judgedStop.beatsError then
		for _, v in judgedStop.verdicts do
			if v.id == raft.id and v.stamp == claim then
				note = heartbeat.stopNote(claim :: string, v.kind, v.silent)
			end
		end
	end
	local raised, levelProblem = lightgit.raisedOf(raft)
	if levelProblem then
		cliLib.fail(`stop: {raft.id}: {levelProblem}: fix the review's Level line before stopping the raft`)
	end
	if raft.state == "active" and raised ~= nil and next(raised) ~= nil then
		-- c0435, c0458: a final review raised tickets. One published move gives the raft back emptied (it holds no ticket
		-- now): each raised ticket gets its risk: raised, design: draft and an empty raft:, and every other member stays
		-- prepared with an empty raft:, so ./zn ready <id> readies it alone (f0464). The raise lives on origin/main,
		-- and a failed publish leaves origin as it was (stop is simply run again).
		local raisedMap = raised :: { [string]: string }
		local ticketStamp = stamps.stamp("new")
		local edits: { [string]: { [string]: string } } = { [raft.id] = { issues = "[]" } }
		local released: { string } = {}
		local named: { string } = {}
		for _, id in ids do
			local level = raisedMap[id]
			if level then
				edits[id] = { status = ticketStamp, risk = level, design = "draft", raft = "" }
				table.insert(named, `{id} raised to {level}`)
			else
				edits[id] = { raft = "" }
				table.insert(released, id)
			end
		end
		for ticket in raisedMap do
			if not table.find(ids, ticket) then
				cliLib.fail(
					`stop: {raft.id}: a final review raised {ticket}, which was not claimed with the raft`
				)
			end
		end
		r = frontLib.moveOnOrigin(
			all,
			"backlog",
			value,
			`tracker: stop {raft.id} {rtitle} ({table.concat(named, ", ")})`,
			stillActive,
			nil,
			edits,
			{ raise = { raft = raft.id, raised = raisedMap, released = released } }
		)
		if r.ok then
			for _, id in ids do
				local level = raisedMap[id]
				if level then
					print(
						`{id} raised to {level}: risk: {level}, design: draft, no raft; z-design takes it from the start{if level
								== "risky"
							then " (a risky ticket needs a design review)"
							else ""}`
					)
				else
					print(`{id} is prepared with no raft: ./zn ready {id} readies it alone`)
				end
			end
		end
	elseif raft.state == "active" then
		r = frontLib.moveOnOrigin(
			all,
			"backlog",
			value,
			`tracker: stop {raft.id} {rtitle} {note}`,
			stillActive
		)
	else
		-- a legacy start claimed in place (backlog, status active): a status-only give-back, no move
		r = restampOnOrigin(all, value, `tracker: {raft.id} prepared`, stillActive)
	end
	if not r.ok then
		cliLib.fail(`stop: {r.reason}`)
	end
	if #left > 0 then
		stdio.ewrite(
			`warning: {table.concat(left, ", ")} name {raft.id} but were not claimed with it; left as they are\n`
		)
	end
	local prompt = gitroot.promptPath(raft.root, raft.id)
	if fs.isFile(prompt) then
		fs.removeFile(prompt)
	end
	workerlive.releaseUnit(raft.id, "back")
	local failed = mainguards.pullMain()
	if failed then
		cliLib.fail(`stopped on origin/main, but pulling the main checkout failed: {failed}`)
	end
	stamps.dropStamp(raft.id) -- the stamp memory and the c0116 claim file
	hb.ended(raft.id, claim) -- c0275: after the verdict above was read from the branch it judged; the branch goes with the claim
	sh.run("git", { "fetch", "--quiet", "--prune", "origin" })
	local layers = layergit.layersOf(raft.id)
	local branch = if #layers > 0 then layers[#layers].name else gitroot.raftBranch(raft)
	local exists = false
	if #layers > 0 then
		exists = true
		local names: { string } = {}
		for _, layer in layers do
			table.insert(names, layer.name)
		end
		branch = table.concat(names, ", ")
	else
		exists = sh.run("git", { "show-ref", "--verify", "--quiet", `refs/heads/{branch}` }).ok
			or sh.run("git", { "show-ref", "--verify", "--quiet", `refs/remotes/origin/{branch}` }).ok
	end
	if exists then
		local pr = "its pull request, if any"
		local head = if #layers > 0 then layers[1].name else branch
		if gitroot.onGitHub() then
			local g = sh.run(
				"gh",
				{ "pr", "list", "--head", head, "--state", "open", "--json", "url", "-q", ".[0].url" }
			)
			local url = if g.ok then sh.trim(g.stdout) else ""
			if url ~= "" and url ~= "null" then
				pr = `its pull request {url}`
			end
		end
		print(`{branch} and {pr} are left as they are: close or keep them yourself`)
	end
	-- c0277: the raft is given back: the worktrees discarded for it go (unless they still hold unrecovered work)
	local swept, sweep = pcall(dc.sweepDiscarded, true)
	if swept then
		dc.sweepSay(sweep :: any, false)
	end
	print(`stopped {raft.id} ({table.concat(ids, ", ")})`)
end
