--!strict
-- Tracker CLI command `release`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local claimsLib = require("../claims")
local cliLib = require("../cli")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local hb = require("../heartbeatedge")
local heartbeat = require("../heartbeat")
local originLib = require("../origin")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local store = require("../store")

-- `release <R-id> [--force]`: gives back a rafting claim (`new raft`, `fold`, `status <R> preparing`, `recombine`) in
-- one published commit. Every backlog item that carries the raft's `preparing-…` stamp on origin/main goes back:
-- `prepared` when its design there is ready, else `new`. The plain `status <R> prepared` stays carried by the PR. Only
-- the claim this checkout remembers is released, unless `--force` (for a claim the user says is abandoned).
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local raftId = pos[1]
	if not raftId or not store.isRaftId(raftId) then
		cliLib.fail("usage: release <R-id> [--force]")
	end
	gitroot.refuseInMainCheckout("release")
	if not guardLib.publishing() then
		cliLib.fail("release needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	end
	originLib.refuseStale()
	local paths = originLib.originPaths()
	local rp = frontLib.docPath(paths, raftId) or cliLib.fail(`{raftId} is not on origin/main`)
	local value = frontLib.frontOf(sh.git({ "show", `origin/main:{rp}` })).status or ""
	if not string.match(value, "^preparing%-") then
		cliLib.fail(
			`{raftId} has no rafting claim on origin/main (status: {if value ~= "" then value else "none"})`
		)
	end
	-- c0274: a checkout that remembers a different stamp for the raft lost the claim, and --force (the user's word that a
	-- claim is abandoned) is not for it: it would end the taker's live claim
	if heartbeat.holds(stamps.stampMemory(raftId), value) == "taken" then
		cliLib.fail(
			`{heartbeat.lostText(raftId, value)}: this checkout's claim is gone; do not give it back (./zn lost lists lost work to pick up)`
		)
	end
	local mine = stamps.rememberedClaim(raftId)
	if mine ~= value and not opts["--force"] then
		cliLib.fail(
			`{raftId}'s claim {value} is not this checkout's: give back only your own claim (--force when the user says it is abandoned)`
		)
	end
	local carriers, err = claimsLib.carriers(".", value, nil, originLib.originRoots() or {})
	if not carriers then
		cliLib.fail(`release: cannot list what carries {value}: {err}`)
	end
	-- what goes back: every carrier of the raft's stamp, and (review 002 F4) the issue claims this checkout remembers for
	-- the raft's members here (an issue added to it with `status <id> preparing`), each with the value it must still carry
	local wanted: { { path: string, value: string } } = {}
	for _, p in carriers :: { string } do
		table.insert(wanted, { path = p, value = value })
	end
	local raftItem = store.find(raftId)
	if raftItem then
		local names: { [string]: boolean } = {}
		for _, id in store.idList(store.readFront(raftItem.doc).issues) do
			names[id] = true
		end
		for _, m in store.members(raftId) do
			names[m.id] = true
		end
		for id in names do
			local mineIssue = stamps.rememberedClaim(id)
			local item = store.find(id)
			if mineIssue ~= "" and mineIssue ~= value and item then
				table.insert(wanted, { path = item.doc, value = mineIssue })
			end
		end
	end
	local done: { string } = {}
	originLib.refuseStale()
	local r = boardrefresh.published(publish.commit(".", function(_, read)
		done = {}
		local changes: { publish.Change } = {}
		for _, w in wanted do
			local p = w.path
			local text = read(p)
			local id, rel = publish.itemPath(p)
			if not text or not id or rel ~= `{id}.md` or frontLib.stateOfPath(p) ~= "backlog" then
				continue
			end
			local front = frontLib.frontOf(text)
			if front.status ~= w.value then
				continue
			end
			local to = if front.design == "ready" then "prepared" else "new"
			table.insert(done, `{id} ({to})`)
			table.insert(
				changes,
				{ path = p, content = frontLib.withFront(text, "status", stamps.stamp(to)) }
			)
		end
		if #changes == 0 then
			return `{raftId}: nothing on origin/main carries {value}`
		end
		return changes
	end, `tracker: release {raftId}`))
	if not r.ok then
		cliLib.fail(`release: {r.reason}`)
	end
	for _, d in done do
		local id = string.match(d, "^(%S+)") :: string
		if fs.isFile(stamps.claimFile(id)) then
			fs.removeFile(stamps.claimFile(id))
		end
		stamps.dropStamp(id)
		hb.dropMark(id)
	end
	hb.dropBranch(value) -- c0275: the rafting claim is given up: its heartbeat branch goes with it
	for _, w in wanted do
		if w.value ~= value then
			hb.dropBranch(w.value)
		end
	end
	-- no merge: the branch is given up, and it may well conflict with origin/main (another rafting of its issues)
	print(`released {table.concat(done, ", ")}`)
	print(
		"this branch's own rafting commits are left as they are: reset it to origin/main or remove the worktree"
	)
end
