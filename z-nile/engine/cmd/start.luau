--!strict
-- Tracker CLI command `start`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local hb = require("../heartbeatedge")
local layergit = require("../layergit")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local store = require("../store")

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local raft = store.get(pos[1] or cliLib.fail("usage: start <R-id>"))
	if raft.kind ~= "raft" then
		cliLib.fail("only rafts are started; make a `--single` raft with `new raft ... --single` (z-design)")
	end
	if raft.state == "active" then
		-- a readied raft: ready claimed it and moved it to active/ on origin/main, so start only branches
		if sh.git({ "status", "--porcelain" }) ~= "" then
			cliLib.fail("working tree is not clean")
		end
		if gitroot.hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
			local _, originFiles = originLib.originTree()
			local theirs = frontLib.docPath(originFiles, raft.id)
			local shown = if theirs then sh.run("git", { "show", `origin/main:{theirs}` }) else nil
			local readied = shown ~= nil
				and shown.ok
				and frontLib.stateOfPath(theirs :: string) == "active"
				and statusLib.effective(frontLib.frontOf(shown.stdout), "active") == "active"
			if not readied then
				cliLib.fail(
					`{raft.id} is not readied on origin/main: run ./zn ready {raft.id} in the main checkout`
				)
			end
		end
		-- f0399: a raft readied --on an unlanded raft is cut from its base commit, not from main
		if layergit.readyRecord(raft.id).on and #layergit.layersOf(raft.id) == 0 then
			gitroot.refuseInMainCheckout("start")
			if gitroot.hasOrigin() then
				sh.run("git", { "fetch", "--quiet", "origin" })
			end
			layergit.buildBase(raft)
		end
		local issue, _, branch, startAt, prBase = layergit.startLayer(raft)
		if startAt ~= "" then
			gitroot.refuseInMainCheckout("start")
			if layergit.shaOf(`refs/heads/{branch}`) or layergit.shaOf(`refs/remotes/origin/{branch}`) then
				cliLib.fail(`{issue.id} is claimed on {branch}`)
			end
			sh.git({ "switch", "-c", branch, startAt })
			local ftitle = store.readFront(raft.doc).title or raft.slug
			sh.git({ "commit", "--quiet", "--allow-empty", "-m", `tracker: start {raft.id} {ftitle}` })
		end
		local members = store.members(raft.id)
		local ftitle = store.readFront(raft.doc).title or raft.slug
		print(`on branch {branch}; {raft.id} and {#members} issue(s) are active`)
		gitroot.pushAndOpenPr(
			raft,
			members,
			branch,
			ftitle,
			true,
			prBase,
			`{issue.id}: {layergit.issueTitle(issue)}`
		)
		return
	end
	if raft.state ~= "backlog" then
		cliLib.fail(`{raft.id} is already {raft.state}`)
	end
	if sh.git({ "status", "--porcelain" }) ~= "" then
		cliLib.fail("working tree is not clean")
	end
	if guardLib.publishing() then
		-- a worktree made before `ready` still has the raft in the backlog
		sh.git({ "fetch", "--quiet", "origin", "main" })
		local _, originFiles = originLib.originTree()
		local theirs = frontLib.docPath(originFiles, raft.id)
		if theirs and frontLib.stateOfPath(theirs) == "active" then
			cliLib.fail(`{raft.id} is readied on origin/main: run ./zn sync first`)
		end
	end
	local members = store.members(raft.id)
	for _, m in members do
		if store.readFront(m.doc).design ~= "ready" then
			cliLib.fail(`{m.id} is not design: ready (run z-design first)`)
		end
	end
	-- a dependency outside the raft must already be done: nothing else orders rafts
	local inRaft: { [string]: boolean } = {}
	for _, m in members do
		inRaft[m.id] = true
	end
	for _, m in members do
		for _, dep in store.idList(store.readFront(m.doc).depends_on) do
			if not inRaft[dep] then
				local found = store.find(dep)
				if not found or found.state ~= "done" then
					cliLib.fail(
						`{m.id} depends on {dep}, which is {if found then found.state else "unknown"} as this branch sees it: it must be done first. If it has merged, run ./zn sync (or merge origin/main by hand) and retry; never edit depends_on to get past this`
					)
				end
			end
		end
	end
	local issue, _, branch, startAt, prBase = layergit.startLayer(raft)
	local prTitle = `{issue.id}: {layergit.issueTitle(issue)}`
	-- every local precondition first: a refusal after the claim would leave origin saying `active`
	local onBranch = startAt == "" or sh.git({ "branch", "--show-current" }) == branch
	if not onBranch then
		gitroot.refuseInMainCheckout("start")
		if layergit.shaOf(`refs/heads/{branch}`) or layergit.shaOf(`refs/remotes/origin/{branch}`) then
			cliLib.fail(`{issue.id} is claimed on {branch}`)
		end
	end
	if guardLib.publishing() then
		originLib.refuseStale() -- before the claim file is written
		local ids = { raft.id }
		for _, m in members do
			table.insert(ids, m.id)
		end
		fs.writeDir(".cache")
		local mine = if fs.isFile(stamps.claimFile(raft.id))
			then sh.trim(fs.readFile(stamps.claimFile(raft.id)))
			else ""
		-- a resumed start keeps this terminal's earlier claim while the raft on origin/main still carries it, so every
		-- member it claims now carries the raft's value (review 004 F2); any other claim is new on origin/main
		local raftOnOrigin = frontLib.docPath(select(2, originLib.originTree()), raft.id)
		local carried = if raftOnOrigin
			then frontLib.frontOf(sh.run("git", { "show", `origin/main:{raftOnOrigin}` }).stdout).status
			else nil
		local claim = if mine ~= "" and carried == mine then mine else boardrefresh.claimStamp()
		-- written before the push: a start that dies right after it can then be resumed by this terminal
		sh.writeReplacing(stamps.claimFile(raft.id), claim)
		local raftPath: string? = nil
		originLib.refuseStale()
		local r = boardrefresh.published(publish.commit(".", function(paths, read)
			local changes: { publish.Change } = {}
			for _, id in ids do
				local path = frontLib.docPath(paths, id)
				if id == raft.id then
					raftPath = path
				end
				local text = path and read(path)
				if not path or not text then
					return `{id} is not on origin/main`
				end
				local raw = frontLib.frontOf(text).status
				if mine ~= "" and raw == mine then
					continue -- claimed earlier by this terminal: a retry of a failed start
				end
				local st = statusLib.effective(frontLib.frontOf(text), frontLib.stateOfPath(path))
				if not statusLib.canMove(st, "active") then
					return `{id} is {st} on origin/main, not prepared`
				end
				table.insert(changes, { path = path, content = frontLib.withFront(text, "status", claim) })
			end
			return changes
		end, `tracker: start {raft.id}`))
		-- a push that reached origin but reported failure (the connection dropped after it): origin already
		-- carries this claim, so it is ours and start goes on
		if not r.ok and raftPath then
			sh.run("git", { "fetch", "-q", "origin", "main" })
			local now = sh.run("git", { "show", `origin/main:{raftPath}` })
			if now.ok and frontLib.frontOf(now.stdout).status == claim then
				r = { ok = true, sha = sh.trim(sh.run("git", { "rev-parse", "origin/main" }).stdout) }
			end
		end
		if not r.ok or not r.sha then
			-- refused, or nothing to claim (a resumed claim): keep or restore the file accordingly
			if mine ~= "" then
				sh.writeReplacing(stamps.claimFile(raft.id), mine)
			elseif fs.isFile(stamps.claimFile(raft.id)) then
				fs.removeFile(stamps.claimFile(raft.id))
			end
		end
		if not r.ok then
			cliLib.fail(r.reason or "publish failed")
		end
		hb.firstBeat(raft.id, claim) -- c0275: the legacy claim beats like any other
		originLib.mergeOrigin()
		raft = store.get(raft.id)
		members = store.members(raft.id)
	end
	if not onBranch then
		sh.git({ "switch", "-c", branch, startAt })
	end
	raft = gitroot.move(raft, "active")
	for _, m in members do
		gitroot.move(m, "active")
	end
	local ftitle = store.readFront(raft.doc).title or raft.slug
	sh.git({ "commit", "--quiet", "-m", `tracker: start {raft.id} {ftitle}` })
	print(`on branch {branch}; {raft.id} and {#members} issue(s) are active`)
	gitroot.pushAndOpenPr(raft, members, branch, ftitle, nil, prBase, prTitle)
end
