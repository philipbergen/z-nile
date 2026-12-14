--!strict
-- Tracker CLI command `list`, split from z-nile/engine/main.luau (c0441).
local audit = require("../audit")
local cliLib = require("../cli")
local closing = require("../closing")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local idsLib = require("../ids")
local process = require("@lune/process")
local projroot = require("../projroot")
local stdio = require("@lune/stdio")
local store = require("../store")
local tributaries = require("../tributaries")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local only = projroot.listedRoot(opts)
	local found = audit.scan(".")
	-- the words: at most one state and at most one tributary, in either order
	local stateWord: string? = nil
	local tributary: string? = nil
	if #pos > 0 then
		local known = projroot.listTributaries(only)
		for _, word in pos do
			if
				table.find({ "backlog", "active", "done", "closed", "retired" }, word)
				and stateWord == nil
			then
				stateWord = word
			elseif table.find(known, word) and tributary == nil then
				tributary = word
			else
				cliLib.fail(
					`list: {word} is not a state or a tributary here, or repeats one; states: backlog, active, done, closed, retired; tributaries: {table.concat(
						known,
						", "
					)}`
				)
			end
		end
	end
	local raftIds: { [string]: boolean } = {}
	for _, f in found do
		if f.kind == "raft" and not string.find(f.path .. "/", "/rafts/retired/", 1, true) then
			raftIds[f.id] = true
		end
	end
	if only then
		local kept = {}
		for _, f in found do
			if string.sub(f.path, 1, #only + 1) == only .. "/" then
				table.insert(kept, f)
			end
		end
		found = kept
	end
	table.sort(found, function(a, b)
		return if a.id == b.id then a.path < b.path else a.id < b.id
	end)
	-- f0437: a raft belongs to its own tributary and to every one its members name (tributaries.themesOf, the one rule the board,
	-- the home view, the Approvals filter and `./zn work <tributary>` share), so the members' own lines are read first
	local lineOf: { [string]: string } = {}
	for _, f in found do
		if f.kind == "issue" and fs.isFile(`{f.path}/{f.id}.md`) then
			lineOf[f.id] = store.readFront(`{f.path}/{f.id}.md`).tributary or ""
		end
	end
	for _, kind in { "raft", "issue" } do
		for _, f in found do
			local doc = `{f.path}/{f.id}.md`
			if f.kind == kind and idsLib.spaceOf(f.id) == kind and fs.isFile(doc) then
				-- review 003 F3: a retired raft is shown as retired, never as a live backlog raft no command takes
				local state = if string.find(f.path .. "/", "/rafts/retired/", 1, true)
					then "retired"
					else frontLib.stateOfPath(f.path .. "/")
				-- c0278: a closed issue is shown as closed, and only when asked for (list closed)
				local fm = store.readFront(doc)
				if kind == "issue" and state == "backlog" and closing.isClosed(fm) then
					state = "closed"
				end
				local show = if stateWord then stateWord == state else state ~= "closed"
				if show and tributary then
					-- a unit is a raft, or an issue in no raft; its tributary is its own line, else unsorted or earlier-work
					local unit = if kind == "raft"
						then state ~= "retired"
						else state ~= "closed" and raftIds[fm.raft or ""] == nil
					local own = tributaries.nameOf(fm.tributary, state == "done")
					local names = { own }
					if kind == "raft" then
						local lines: { string } = {}
						for member in string.gmatch(fm.issues or "", "[%w%-_]+") do
							table.insert(lines, lineOf[member] or "")
						end
						names = tributaries.themesOf(own, lines) -- f0437 override: own plus members' (f0422 pinned own only)
					end
					show = unit and table.find(names, tributary) ~= nil
				end
				if show then
					local ftype = if kind == "issue"
						then store.TYPES[string.sub(f.id, 1, 1)]
						else (fm.type or "?")
					print(
						string.format(
							"%-6s %-8s %-8s %-7s %s",
							f.id,
							state,
							ftype,
							fm.raft or "",
							fm.title or fm.slug or ""
						)
							.. (
								if state == "closed" then `  (won't do: {closing.reasonOf(fm) or ""})` else ""
							)
					)
				end
			end
		end
	end
	local broken = 0
	for _, p in audit.run(".") do
		if audit.ITEM_CODES[p.code] then
			if process.env.ZN_ABSOLUTE_PATHS == "1" then -- started by a host's front door: the caller is outside this checkout
				p.path = gitroot.callerPath(p.path)
			end
			stdio.ewrite(audit.format(p) .. "\n")
			broken += 1
		end
	end
	if broken > 0 then
		process.exit(1)
	end
	-- f0420 and c0420 share a number (issues have one number space): harmless, but worth a warning
	local byNumber: { [string]: { string } } = {}
	for _, issue in store.all("issue") do
		local n = string.sub(issue.id, 2)
		byNumber[n] = byNumber[n] or {}
		table.insert(byNumber[n], issue.id)
	end
	local shared: { string } = {}
	for n, ids in byNumber do
		if #ids > 1 then
			table.insert(shared, n)
		end
	end
	table.sort(shared)
	for _, n in shared do
		stdio.ewrite(`warning: number {n} is used by {table.concat(byNumber[n], ", ")}\n`)
	end
end
