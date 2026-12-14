--!strict
-- Tracker CLI command `recombine`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local frontLib = require("../front")
local fs = require("@lune/fs")
local hb = require("../heartbeatedge")
local lifecycle = require("../lifecycle")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local statusLib = require("../status")
local store = require("../store")

-- `recombine <keeper> <other> [<issue>...]`: moves the named members of the other backlog raft (all of them when none
-- is named) into the keeper. Both rafts are claimed with one fresh stamp (status lines only, published), so the
-- carried `status <keeper> prepared` sees the other raft as the same claim. The moves are written here and committed;
-- the other raft is retired only when it ends up empty: its folder moves to <root>/rafts/retired/ with `retired: <keeper>`
-- in this branch, so in the rafting PR.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local keeperId, otherId = pos[1], pos[2]
	if not (keeperId and otherId and store.isRaftId(keeperId) and store.isRaftId(otherId)) then
		cliLib.fail("usage: recombine <keeper R-id> <other R-id> [<issue>...]")
	end
	local actor, via = lifecycle.who(opts)
	if keeperId == otherId then
		cliLib.fail("recombine needs two different rafts")
	end
	frontLib.raftingStart("recombine")
	local keeper, other = store.get(keeperId), store.get(otherId)
	for _, r in { keeper, other } do
		if r.kind ~= "raft" or r.state ~= "backlog" then
			cliLib.fail(`{r.id} is in {r.dir}: recombine takes backlog rafts only`)
		end
		local st = statusLib.effective(frontLib.frontOf(fs.readFile(r.doc)), r.state)
		if st ~= "prepared" and st ~= "new" then
			cliLib.fail(
				`{r.id} is {st}: recombine takes a prepared or new raft, never one being prepared, active or done`
			)
		end
	end
	if keeper.root ~= other.root then
		cliLib.fail(`rafts never cross projects: {keeperId} is in {keeper.root}, {otherId} in {other.root}`)
	end
	if store.typeOf(keeper) ~= store.typeOf(other) then
		cliLib.fail(`{keeperId} is a {store.typeOf(keeper)} raft, {otherId} a {store.typeOf(other)} one`)
	end
	local inOther: { [string]: boolean } = {}
	local otherIds: { string } = {}
	for _, m in store.members(otherId) do
		inOther[m.id] = true
		table.insert(otherIds, m.id)
	end
	local moving: { string } = {}
	if #pos > 2 then
		for i = 3, #pos do
			if not inOther[pos[i]] then
				cliLib.fail(`{pos[i]} is not a member of {otherId}`)
			end
			-- R0050 code review 001 F2: a repeated id would count twice toward emptying the other raft
			if table.find(moving, pos[i]) then
				cliLib.fail(`{pos[i]} is named twice: name each member once`)
			end
			table.insert(moving, pos[i])
		end
	else
		moving = otherIds
	end
	local keeperMembers = store.members(keeperId)
	local all: { store.Item } = table.clone(keeperMembers)
	for _, id in moving do
		table.insert(all, store.get(id))
	end
	for _, m in all do
		lifecycle.check(m.dir)
		frontLib.refuseUnraftable(m, keeper)
		if store.readFront(m.doc).solo == "true" and #all > 1 then
			cliLib.fail(`{m.id} is solo: true (a recorded user decision): it is rafted alone`)
		end
	end
	-- retire only when no member of the other raft stays behind (decided by the members, never by counts: review 001 F2)
	local retire = true
	for _, id in otherIds do
		if not table.find(moving, id) then
			retire = false
			break
		end
	end
	local claim = boardrefresh.freshStamp("preparing")
	originLib.refuseStale()
	local r = boardrefresh.published(publish.commit(".", function(paths, read)
		local changes: { publish.Change } = {}
		for _, rid in { keeperId, otherId } do
			local rp = frontLib.docPath(paths, rid)
			local rt = rp and read(rp)
			if not rp or not rt then
				return `{rid} is not on origin/main`
			end
			local st = statusLib.effective(frontLib.frontOf(rt), frontLib.stateOfPath(rp))
			if frontLib.stateOfPath(rp) ~= "backlog" or (st ~= "prepared" and st ~= "new") then
				return `{rid} is {st} on origin/main: recombine takes a prepared or new backlog raft`
			end
			table.insert(changes, { path = rp, content = frontLib.withFront(rt, "status", claim) })
		end
		for _, id in moving do
			local p = frontLib.docPath(paths, id)
			local text = p and read(p)
			if not p or not text then
				return `{id} is not on origin/main`
			end
			if (frontLib.frontOf(text).raft or "") ~= otherId then
				return `{id} belongs to {frontLib.frontOf(text).raft or "no raft"} on origin/main, not {otherId}`
			end
		end
		return changes
	end, `tracker: recombine {otherId} into {keeperId} (claim)`))
	if not r.ok then
		cliLib.fail(`recombine: {r.reason}`)
	end
	stamps.rememberClaim(keeperId, claim)
	stamps.rememberClaim(otherId, claim)
	hb.dropMark(otherId) -- the other raft is retired: only the keeper is a claim, and it beats
	hb.firstBeat(keeperId, claim)
	originLib.mergeOrigin()
	keeper, other = store.get(keeperId), store.get(otherId)
	local list = store.idList(store.readFront(keeper.doc).issues)
	for _, id in moving do
		local item = store.get(id)
		local doc = item.doc
		store.setFront(doc, "raft", keeperId)
		sh.git({ "add", doc })
		lifecycle.append(item.dir, id, "rafted", actor, lifecycle.prov().raftDetail(keeperId, via))
		if not table.find(list, id) then
			table.insert(list, id)
		end
	end
	store.setFront(keeper.doc, "issues", frontLib.listValue(list))
	frontLib.recordGrouped(keeper.doc, moving)
	sh.git({ "add", keeper.doc })
	if retire then
		-- c0116 (review 001 F2): a retired raft keeps its folder (its design reviews, refutes and harvest.md, which
		-- lessons and metrics read) under <root>/rafts/retired/, with `retired: <keeper>`; store, the board and the plan
		-- never find it there; audit's scan and list show it, as retired; the bare status, which walks only publishable
		-- paths, never lists it (review 004 F2)
		local dest = stamps.retiredDir(other.root, otherId)
		local parent = string.match(dest, "^(.*)/[^/]+$") :: string
		if not fs.isDir(parent) then
			fs.writeDir(parent)
		end
		store.setFront(other.doc, "retired", keeperId)
		sh.git({ "add", other.doc })
		sh.git({ "mv", other.dir, dest })
	else
		local left: { string } = {}
		for _, id in store.idList(store.readFront(other.doc).issues) do
			if not table.find(moving, id) then
				table.insert(left, id)
			end
		end
		store.setFront(other.doc, "issues", frontLib.listValue(left))
		frontLib.recordGrouped(other.doc, moving, true)
		sh.git({ "add", other.doc })
	end
	sh.git({
		"commit",
		"--quiet",
		"-m",
		`tracker: recombine {otherId} into {keeperId} ({if #moving > 0
			then table.concat(moving, " ")
			else "no members"})`,
	})
	print(
		`recombined {otherId} into {keeperId}: {if #moving > 0
			then table.concat(moving, ", ")
			else "no members"}`
	)
	if retire then
		print(
			`retired {otherId}: its folder moves to {stamps.retiredDir(other.root, otherId)} in this branch`
		)
	else
		print(`{otherId} keeps {table.concat(store.idList(store.readFront(other.doc).issues), ", ")}`)
	end
end
