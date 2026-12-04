--!strict
-- f0461: edge adapter for `checkdesign`: reads the ticket files, origin/main acceptance paths, pending acceptance
-- paths, and project registry, and runs `./zn check-design <id|R-id>` and the refusal in `./zn status ... prepared`.
local checkdesign = require("./checkdesign")
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("./projects")
local stdio = require("@lune/stdio")
local store = require("./store")

local checkdesigncmd = {}

type Shared = {
	reg: projects.Registry,
	homes: { string },
	basePaths: { string },
	pending: { string },
}

local function readTreeFiles(dir: string, prefix: string, out: { [string]: string })
	if not fs.isDir(dir) then
		return
	end
	for _, name in fs.readDir(dir) do
		local full = `{dir}/{name}`
		local key = if prefix == "" then name else `{prefix}/{name}`
		if fs.isDir(full) then
			readTreeFiles(full, key, out)
		elseif fs.isFile(full) then
			out[key] = fs.readFile(full)
		end
	end
end

local function listTreePaths(dir: string, prefix: string, out: { string })
	if not fs.isDir(dir) then
		return
	end
	for _, name in fs.readDir(dir) do
		local full = `{dir}/{name}`
		local key = if prefix == "" then name else `{prefix}/{name}`
		if fs.isDir(full) then
			listTreePaths(full, key, out)
		elseif fs.isFile(full) then
			table.insert(out, key)
		end
	end
end

local function loadShared(): Shared
	local reg = projects.load()
	local homes: { string } = {}
	for _, p in reg.projects do
		table.insert(homes, p.home)
	end
	local roots = projects.acceptanceRoots(reg)
	local listed = process.exec("git", { "ls-tree", "-r", "--name-only", "origin/main" })
	if not listed.ok then
		stdio.ewrite(if listed.stderr ~= "" then listed.stderr else "git ls-tree origin/main failed\n")
		process.exit(2)
	end
	local basePaths: { string } = {}
	for line in string.gmatch(listed.stdout, "[^\n]+") do
		for _, r in roots do
			if string.sub(line, 1, #r + 1) == r .. "/" then
				table.insert(basePaths, line)
				break
			end
		end
	end
	local pending: { string } = {}
	for _, other in store.all("issue") do
		if other.state ~= "done" then
			local accDir = `{other.dir}/acceptance`
			if fs.isDir(accDir) then
				local promoted = projects.promotedDir(reg, other.root, other.id)
				local rels: { string } = {}
				listTreePaths(accDir, "", rels)
				for _, rel in rels do
					table.insert(pending, `{promoted}/{rel}`)
				end
			end
		end
	end
	return { reg = reg, homes = homes, basePaths = basePaths, pending = pending }
end

-- Builds the pure checkdesign.Input for `item`.
function checkdesigncmd.inputOf(item: store.Item, shared: Shared?): checkdesign.Input
	local s = shared or loadShared()
	local doc = if fs.isFile(item.doc) then fs.readFile(item.doc) else ""
	local checkPath = `{item.dir}/check.sh`
	local checkSh = if fs.isFile(checkPath) then fs.readFile(checkPath) else ""
	local acceptance: { [string]: string } = {}
	readTreeFiles(`{item.dir}/acceptance`, "", acceptance)
	return {
		id = item.id,
		doc = doc,
		checkSh = checkSh,
		acceptance = acceptance,
		basePaths = s.basePaths,
		pending = s.pending,
		home = projects.homeOf(s.reg, item.doc),
		homes = s.homes,
	}
end

-- Returns nil for a raft or a clean issue; otherwise the problem lines and the re-run hint.
function checkdesigncmd.refusal(item: store.Item): string?
	if item.kind == "raft" then
		return nil
	end
	local probs = checkdesign.problems(checkdesigncmd.inputOf(item))
	if #probs == 0 then
		return nil
	end
	return table.concat(probs, "\n") .. `\nfix them, or run ./zn check-design {item.id} to see them again`
end

-- Runs `./zn check-design <id|R-id>`.
function checkdesigncmd.run(pos: { string })
	local id = pos[1]
	if not id or id == "" then
		stdio.ewrite("usage: ./zn check-design <id|R-id>\n")
		process.exit(1)
	end
	local item = store.get(id)
	local shared = loadShared()
	if item.kind == "issue" then
		local probs = checkdesign.problems(checkdesigncmd.inputOf(item, shared))
		if #probs > 0 then
			stdio.write(table.concat(probs, "\n") .. "\n")
			process.exit(1)
		end
		return
	end
	local members: { store.Item } = {}
	local seen: { [string]: boolean } = {}
	for _, mid in store.idList(store.readFront(item.doc).issues) do
		if not seen[mid] then
			seen[mid] = true
			table.insert(members, store.get(mid))
		end
	end
	for _, m in store.members(item.id) do
		if not seen[m.id] then
			seen[m.id] = true
			table.insert(members, m)
		end
	end
	local out: { string } = {}
	for _, m in members do
		for _, p in checkdesign.problems(checkdesigncmd.inputOf(m, shared)) do
			table.insert(out, `{m.id}: {p}`)
		end
	end
	if #out > 0 then
		stdio.write(table.concat(out, "\n") .. "\n")
		process.exit(1)
	end
end

return checkdesigncmd
