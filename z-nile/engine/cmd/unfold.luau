--!strict
-- Tracker CLI command `unfold`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local frontLib = require("../front")
local fs = require("@lune/fs")
local hb = require("../heartbeatedge")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local store = require("../store")

-- `unfold <R-id> <issue>...` (c0116, review 002 F3): takes members out of a backlog raft. It claims the raft as `fold`
-- does (its status only, published; this checkout's own claim is resumed), then clears each issue's `raft:`, drops it
-- from the raft's `issues:` and `grouped:` here and commits; z-raft then prepares the raft again (carried) and lands the
-- PR. A member of a landed raft goes back to z-design this way: once the PR lands, its claim is open again.
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local raftId = pos[1]
	if not raftId or not store.isRaftId(raftId) or #pos < 2 then
		cliLib.fail("usage: unfold <R-id> <issue>...")
	end
	frontLib.raftingStart("unfold")
	-- R0050 code review 002 F1: a raft that is retired or missing can't be claimed, so its members' raft: lines are
	-- cleared here with no claim (audit's dead-raft error names this command); the rafting PR carries them
	if not store.find(raftId) then
		local dead = "missing"
		for _, root in store.roots() do
			if fs.isDir(stamps.retiredDir(root, raftId)) then
				dead = "retired"
			end
		end
		local gone: { string } = {}
		for i = 2, #pos do
			local issue = store.get(pos[i])
			if (store.readFront(issue.doc).raft or "") ~= raftId then
				cliLib.fail(`{issue.id} is not a member of {raftId}`)
			end
			if issue.state == "done" then
				cliLib.fail(`{issue.id} is done: its raft: is history`)
			end
			-- review 003 F1: an active issue leaves active/ only by a published move, never in a branch
			if issue.state == "active" then
				cliLib.fail(
					`{issue.id} is in active/: use ./zn stop {issue.id} (it gives the issue back to the backlog)`
				)
			end
			table.insert(gone, issue.id)
		end
		for _, id in gone do
			local doc = store.get(id).doc
			store.setFront(doc, "raft", "")
			sh.git({ "add", doc })
		end
		sh.git({
			"commit",
			"--quiet",
			"-m",
			`tracker: unfold {table.concat(gone, " ")} from {raftId} ({dead}: no claim)`,
		})
		print(`unfolded {table.concat(gone, ", ")} from {raftId} ({dead}: nothing to claim)`)
		return
	end
	local raft = store.get(raftId)
	if raft.kind ~= "raft" or raft.state ~= "backlog" then
		cliLib.fail(`{raftId} is in {raft.dir}: unfold takes a backlog raft`)
	end
	local ids: { string } = {}
	for i = 2, #pos do
		local issue = store.get(pos[i])
		if (store.readFront(issue.doc).raft or "") ~= raftId then
			cliLib.fail(`{issue.id} is not a member of {raftId}`)
		end
		table.insert(ids, issue.id)
	end
	local mine = stamps.rememberedClaim(raftId)
	local claim = boardrefresh.freshStamp("preparing")
	local resumed = false
	originLib.refuseStale()
	local r = boardrefresh.published(publish.commit(".", function(paths, read)
		resumed = false
		local rp = frontLib.docPath(paths, raftId)
		local rt = rp and read(rp)
		if not rp or not rt then
			return `{raftId} is not on origin/main`
		end
		local rf = frontLib.frontOf(rt)
		local st = statusLib.effective(rf, frontLib.stateOfPath(rp))
		if st == "preparing" and mine ~= "" and rf.status == mine then
			resumed = true
			return {}
		elseif st ~= "prepared" then
			return `{raftId} is {st} on origin/main: unfold takes a prepared raft (or one this checkout claimed)`
		end
		return { { path = rp, content = frontLib.withFront(rt, "status", claim) } }
	end, `tracker: unfold from {raftId} (claim)`))
	if not r.ok then
		cliLib.fail(`unfold: {r.reason}`)
	end
	if not resumed then
		stamps.rememberClaim(raftId, claim)
		hb.firstBeat(raftId, claim)
		originLib.mergeOrigin()
	end
	raft = store.get(raftId)
	local left: { string } = {}
	for _, id in store.idList(store.readFront(raft.doc).issues) do
		if not table.find(ids, id) then
			table.insert(left, id)
		end
	end
	for _, id in ids do
		local doc = store.get(id).doc
		store.setFront(doc, "raft", "")
		sh.git({ "add", doc })
	end
	store.setFront(raft.doc, "issues", frontLib.listValue(left))
	frontLib.recordGrouped(raft.doc, ids, true)
	sh.git({ "add", raft.doc })
	sh.git({ "commit", "--quiet", "-m", `tracker: unfold {table.concat(ids, " ")} from {raftId}` })
	print(`unfolded {table.concat(ids, ", ")} from {raftId}`)
end
