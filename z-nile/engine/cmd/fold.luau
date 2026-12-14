--!strict
-- Tracker CLI command `fold`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local frontLib = require("../front")
local hb = require("../heartbeatedge")
local lifecycle = require("../lifecycle")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local store = require("../store")
local tributaries = require("../tributaries")

-- `fold <R-id> <issue>...`: puts prepared, raftless issues into a prepared backlog raft. It publishes the raft's claim
-- (its status only), then writes each issue's `raft:` and the raft's `issues:` here and commits; z-raft then writes the
-- raft's design and runs the carried `status <R-id> prepared`. A raft this checkout already claimed is not claimed
-- again.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local raftId = pos[1]
	if not raftId or not store.isRaftId(raftId) or #pos < 2 then
		cliLib.fail("usage: fold <R-id> <issue>...")
	end
	local actor, via = lifecycle.who(opts)
	frontLib.raftingStart("fold")
	local raft = store.get(raftId)
	if raft.kind ~= "raft" or raft.state ~= "backlog" then
		cliLib.fail(`{raftId} is in {raft.dir}: fold takes a backlog raft`)
	end
	local ids: { string } = {}
	for i = 2, #pos do
		table.insert(ids, pos[i])
	end
	local members = store.members(raftId)
	local solo: string? = nil
	for _, m in members do
		if store.readFront(m.doc).solo == "true" then
			solo = m.id
		end
	end
	for _, id in ids do
		local issue = store.get(id)
		lifecycle.check(issue.dir)
		local owner = store.readFront(issue.doc).raft or ""
		if owner ~= "" then
			cliLib.fail(`{id} already belongs to {owner}`)
		end
		frontLib.refuseUnraftable(issue, raft)
		if store.readFront(issue.doc).solo == "true" and #members + #ids > 1 then
			solo = id
		end
	end
	if solo then
		cliLib.fail(`{solo} is solo: true (a recorded user decision): it is rafted alone`)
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
		elseif st ~= "prepared" then
			return `{raftId} is {st} on origin/main: fold takes a prepared raft (or one this checkout claimed)`
		end
		for _, id in ids do
			local p = frontLib.docPath(paths, id)
			local text = p and read(p)
			if not p or not text then
				return `{id} is not on origin/main`
			end
			local owner = frontLib.frontOf(text).raft or ""
			if owner ~= "" then
				return `{id} already belongs to {owner} on origin/main`
			end
		end
		if resumed then
			return {}
		end
		return { { path = rp, content = frontLib.withFront(rt, "status", claim) } }
	end, `tracker: fold into {raftId} (claim)`))
	if not r.ok then
		cliLib.fail(`fold: {r.reason}`)
	end
	if not resumed then
		stamps.rememberClaim(raftId, claim)
		hb.firstBeat(raftId, claim)
		originLib.mergeOrigin()
	end
	raft = store.get(raftId)
	local list = store.idList(store.readFront(raft.doc).issues)
	for _, id in ids do
		local item = store.get(id)
		local doc = item.doc
		store.setFront(doc, "raft", raftId)
		sh.git({ "add", doc })
		lifecycle.append(item.dir, id, "rafted", actor, lifecycle.prov().raftDetail(raftId, via))
		if not table.find(list, id) then
			table.insert(list, id)
		end
	end
	store.setFront(raft.doc, "issues", frontLib.listValue(list))
	-- f0420: the raft's tributary follows its members: their common line, empty when they differ
	local foldLines: { string? } = {}
	for _, id in list do
		table.insert(foldLines, store.readFront(store.get(id).doc).tributary)
	end
	store.setFront(raft.doc, "tributary", tributaries.common(foldLines) or "")
	frontLib.recordGrouped(raft.doc, ids)
	sh.git({ "add", raft.doc })
	sh.git({ "commit", "--quiet", "-m", `tracker: fold {table.concat(ids, " ")} into {raftId}` })
	print(`folded {table.concat(ids, ", ")} into {raftId}`)
end
