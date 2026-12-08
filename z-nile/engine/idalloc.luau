--!strict
-- Shared tracker CLI helpers (idalloc), split from z-nile/engine/main.luau (c0441).
local approval = require("./approval")
local audit = require("./audit")
local boardrefresh = require("./boardrefresh")
local cliLib = require("./cli")
local contract = require("./contract")
local fs = require("@lune/fs")
local idsLib = require("./ids")
local originLib = require("./origin")
local projects = require("./projects")
local publish = require("./publish")
local raftplan = require("./raftplan")
local sendback = require("./sendback")
local stamps = require("./stamps")
local store = require("./store")

local idalloc = {}

-- Ids of `space` in the local tree, read without store.find, so a malformed tree still yields them.
function idalloc.localIds(space: string): { string }
	local out: { string } = {}
	for _, f in audit.scan(".") do
		if idsLib.spaceOf(f.id) == space then
			table.insert(out, f.id)
		end
	end
	return out
end

function idalloc.localCounters(): idsLib.Counters?
	-- the local copy of the live counter: .trackers/next, else the first legacy counter that parses (z-nile/next, tracker/next)
	if fs.isFile(idsLib.FILE) then
		return idsLib.parse(fs.readFile(idsLib.FILE))
	end
	for _, legacy in idsLib.LEGACY_COUNTERS do
		if fs.isFile(legacy) then
			local parsed = idsLib.parse(fs.readFile(legacy))
			if parsed then
				return parsed
			end
		end
	end
	return nil
end

-- The next number of `space` from origin's live counter `counter` (as `read` returns it; publish passes it: z-nile/next,
-- or tracker/next while origin has no registry), and the change that raises it. Both nil when origin has no counter:
-- the old numbering applies. The third result is an error.
function idalloc.reserve(
	space: string,
	used: { string },
	read: (string) -> string?,
	counter: string
): (number?, publish.Change?, string?)
	local text = read(counter)
	if not text then
		return nil, nil, nil
	end
	local c = idsLib.parse(text)
	if not c then
		return nil, nil, `{counter} on origin/main does not parse`
	end
	local n = idsLib.nextFree(cliLib.asSpace(space), c, used)
	if n > 9999 then
		return nil, nil, "no number above 9999 is free"
	end
	local raised: idsLib.Counters = { issue = c.issue, raft = c.raft }
	if space == "raft" then
		raised.raft = n + 1
	else
		raised.issue = n + 1
	end
	return n, { path = counter, content = idsLib.format(raised, stamps.phrase()) }, nil
end

-- Reserves the next number of `space` on origin/main by pushing only the raised counter; nil when origin/main has
-- no tracker/next. `extra`: ids that count besides origin's (the local tree's).
function idalloc.reserveOnOrigin(space: string, extra: { string }): number?
	local chosen: number? = nil
	originLib.refuseStale()
	local r = boardrefresh.published(publish.commit(".", function(paths, read, _roots, counter)
		local used = originLib.idsOf(paths, space)
		for _, id in extra do
			table.insert(used, id)
		end
		local n, change, err = idalloc.reserve(space, used, read, counter)
		if err then
			return err
		end
		chosen = n
		return if change then { change :: publish.Change } else {}
	end, function()
		return `tracker: reserve {space} number {chosen or "?"}`
	end))
	if not r.ok then
		cliLib.fail(`could not reserve a number on origin/main: {r.reason}`)
	end
	return chosen
end

-- c0116 (review 003 F4): runs a mechanical rewrite of ids (compact, remap, renumber) under `root`, then re-records
-- every `grouped:` entry whose member matched its record before the rewrite, in the raft's document and in the
-- `Grouped:` lines its coherence reviews quote. An entry that did not match before still does not.
function idalloc.keepRecords(root: string, idMap: { [string]: string }, rewrite: () -> ())
	local function byId(): { [string]: string }
		local out: { [string]: string } = {}
		for _, f in audit.scan(root) do
			out[f.id] = `{root}/{f.path}`
		end
		return out
	end
	local before = byId()
	-- d0298: every issue whose approval held before the rewrite, judged from what git tracks
	local reg = projects.load(root)
	local function approvalView(id: string, dir: string): ({ [string]: string }, contract.Parts?)
		local files = originLib.gitFolderFiles(dir, true)
		local itemRoot = projects.rootOf(string.sub(dir, #root + 2), projects.roots(reg))
		local promoted = if itemRoot
			then originLib.gitFolderFiles(`{root}/{projects.promotedDir(reg, itemRoot, id)}`, true)
			else {}
		local parts = approval.partsOf(id, files, promoted)
		return files, parts
	end
	local approved: { [string]: string } = {} -- id -> approval.standing before the rewrite
	local reworked: { [string]: string } = {} -- f0465: id -> contract hash before the rewrite
	for id, dir in before do
		if store.isIssueId(id) then
			local files, parts = approvalView(id, dir)
			if files["approval.md"] and parts then
				local standing = approval.standing(files["approval.md"], parts)
				if standing ~= "stale" then
					approved[id] = standing
				end
			end
			if files["rework.md"] and parts then
				reworked[id] = contract.hash(parts)
			end
		end
	end
	local kept: { { raft: string, id: string, hash: string } } = {}
	for rid, dir in before do
		local doc = `{dir}/{rid}.md`
		if store.isRaftId(rid) and fs.isFile(doc) then
			local map = raftplan.parseGrouped(store.readFront(doc).grouped)
			for mid, h in map do
				local mdir = before[mid]
				if mdir and raftplan.recordHash(mid, originLib.gitFolderFiles(mdir, true)) == h then
					table.insert(kept, { raft = rid, id = mid, hash = h })
				end
			end
		end
	end
	rewrite()
	local after = byId()
	for id, standing in approved do
		local nid = idMap[id] or id
		local dir = after[nid]
		if dir and fs.isFile(`{dir}/approval.md`) then
			local _, parts = approvalView(nid, dir)
			if parts then
				local text = approval.reseal(fs.readFile(`{dir}/approval.md`), parts, standing)
				if text then
					fs.writeFile(`{dir}/approval.md`, text)
				end
			end
		end
	end
	local sendbackReseal = sendback
	for id, oldHash in reworked do
		local nid = idMap[id] or id
		local dir = after[nid]
		if dir and fs.isFile(`{dir}/rework.md`) then
			local _, parts = approvalView(nid, dir)
			if parts then
				local text =
					sendbackReseal.reseal(fs.readFile(`{dir}/rework.md`), oldHash, contract.hash(parts))
				if text then
					fs.writeFile(`{dir}/rework.md`, text)
				end
			end
		end
	end
	for _, k in kept do
		local rid, mid = idMap[k.raft] or k.raft, idMap[k.id] or k.id
		local rdir, mdir = after[rid], after[mid]
		if rdir and mdir then
			local fresh = raftplan.recordHash(mid, originLib.gitFolderFiles(mdir, true))
			local old, new = `{mid}@{k.hash}`, `{mid}@{fresh}`
			for _, name in fs.readDir(rdir) do
				if name == `{rid}.md` or string.match(name, "^design%-review%-%d+%.md$") then
					local p = `{rdir}/{name}`
					local text = fs.readFile(p)
					local parts: { string } = {}
					local at = 1
					while true do
						local a, b = string.find(text, old, at, true)
						if not a then
							break
						end
						table.insert(parts, string.sub(text, at, a - 1) .. new)
						at = (b :: number) + 1
					end
					if #parts > 0 then
						table.insert(parts, string.sub(text, at))
						fs.writeFile(p, table.concat(parts))
					end
				end
			end
		end
	end
end

return idalloc
