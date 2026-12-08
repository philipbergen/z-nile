--!strict
-- Tracker CLI command `renumber`, split from z-nile/engine/main.luau (c0441).
local audit = require("../audit")
local cliLib = require("../cli")
local compactLib = require("../compact")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local idalloc = require("../idalloc")
local idsLib = require("../ids")
local originLib = require("../origin")
local projects = require("../projects")
local sh = require("../../lib/sh")
local store = require("../store")

-- Rewrites `old` to `new` as a whole id in every .md and .sh file under `dir`.
local function rewriteUnder(dir: string, old: string, new: string)
	for _, name in fs.readDir(dir) do
		local p = `{dir}/{name}`
		if fs.isDir(p) then
			rewriteUnder(p, old, new)
		elseif string.match(name, "%.md$") or string.match(name, "%.sh$") then
			local text = fs.readFile(p)
			local replaced, n = string.gsub(text, `%f[%w]{old}%f[^%w]`, new)
			if n > 0 then
				fs.writeFile(p, replaced)
			end
		end
	end
end

-- `renumber <old> [<new>]`, or `renumber <item directory> [<new>]` for one copy of a duplicated id: only that folder
-- moves, and ids are rewritten only inside it, because every other reference means the other copy (c0880).
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	gitroot.refuseInMainCheckout("renumber")
	local arg, new = pos[1], pos[2]
	if not arg then
		cliLib.fail("usage: renumber <old> [<new>] (same type prefix)")
	end
	local item: store.Item
	local byDir = string.find(arg, "/", 1, true) ~= nil
	if byDir then
		local path = string.gsub(arg, "/+$", "")
		local root, under = projects.rootOf(path, store.roots())
		local kindDir, state, id = nil, nil, nil
		if root and under then
			kindDir, state, id = string.match(under, "^(%a+)/(%a+)/([^/]+)$")
			if not kindDir then
				kindDir, id = string.match(under, "^(%a+)/([^/]+)$")
				state = nil
			end
		end
		local space = id and idsLib.spaceOf(id)
		local want = if kindDir == "issues" then "issue" elseif kindDir == "rafts" then "raft" else nil
		local okState = state == nil or state == "active" or state == "done"
		if not (id and space and space == want and okState and fs.isFile(`{path}/{id}.md`)) then
			cliLib.fail(
				`renumber: {arg} is not an item directory (<root>/<issues|rafts>/[active/|done/]<id>)`
			)
		end
		if state == "done" then
			local others: { string } = {}
			for _, f in audit.scan(".") do
				if f.id == id and f.path ~= path then
					table.insert(others, f.path)
				end
			end
			cliLib.fail(
				`renumber: {path} is done (its specs are promoted under its id); renumber the copy that is not in done/: {table.concat(
					others,
					", "
				)}`
			)
		end
		local st: store.State = if state then state :: string else "backlog"
		item = {
			id = id :: string,
			kind = space :: string,
			state = st,
			dir = path,
			doc = `{path}/{id}.md`,
			slug = "",
			root = root :: string,
		}
	else
		local ok, got = pcall(store.get, arg)
		if not ok then
			local why = tostring(got)
			if string.find(why, "duplicate id", 1, true) then
				cliLib.fail(
					`{why}\nrenumber one copy by its directory: ./zn renumber <directory> (not the one in done/)`
				)
			end
			cliLib.fail(why)
		end
		item = got
	end
	local old = item.id
	if new and string.sub(old, 1, 1) ~= string.sub(new, 1, 1) then
		cliLib.fail("usage: renumber <old> [<new>] (same type prefix)")
	end
	if new and store.find(new) then
		cliLib.fail(`{new} already exists`)
	end
	if not new then
		originLib.refuseStale()
		local kind = item.kind
		local n: number? = nil
		if guardLib.publishing() then
			n = idalloc.reserveOnOrigin(kind, idalloc.localIds(kind))
		elseif idalloc.localCounters() then
			local used = idalloc.localIds(kind)
			for _, id in originLib.originMainIds(kind) do
				table.insert(used, id)
			end
			n = idsLib.nextFree(cliLib.asSpace(kind), idalloc.localCounters() :: idsLib.Counters, used)
		end
		if not n then
			n = store.nextAbove(kind, originLib.originMainIds(kind))
		end
		if (n :: number) > 9999 then
			cliLib.fail("no number above 9999 is free")
		end
		new = store.formatId(string.sub(old, 1, 1), n :: number)
	end
	local dest = store.dirFor(item.kind, item.state, new :: string, item.root)
	if fs.isDir(dest) then
		cliLib.fail(`{new} already exists`)
	end
	-- c0116 (review 003 F4): a grouped raft keeps its record of every member the rename touches
	idalloc.keepRecords(".", { [old] = new :: string }, function()
		local tracked = sh.run("git", { "ls-files", "--error-unmatch", item.doc }).ok
		if tracked then
			sh.git({ "mv", item.dir, dest })
			sh.git({ "mv", `{dest}/{old}.md`, `{dest}/{new}.md` })
		else
			fs.move(item.dir, dest)
			fs.move(`{dest}/{old}.md`, `{dest}/{new}.md`)
		end
		if not byDir then
			-- c0136: the stream reviews of this issue, in whichever raft folder holds them, take the new id too
			local folders: { string } = {}
			for _, found in audit.scan(".") do
				table.insert(folders, found.path)
			end
			compactLib.moveStreams(".", folders, { [old] = new :: string })
		end
		if byDir then
			rewriteUnder(dest, old, new :: string)
		else
			-- every reference, in every project's documents: ids are unique across the roots
			for _, r in store.roots() do
				if fs.isDir(r) then
					rewriteUnder(r, old, new :: string)
				end
			end
		end
	end)
	print(`{old} -> {new}`)
end
