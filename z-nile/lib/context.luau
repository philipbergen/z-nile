--!strict
-- The one reader of a select.Context: each home's watch files. Adapter: reads files. Shared by affected.luau and
-- specs.luau so selection is made from the same facts. A watch file that does not parse, or that names a missing
-- path, fails the whole read (nil and a reason): the gate fails closed.

local fs = require("@lune/fs")
local graph = require("./graph")
local process = require("@lune/process")
local projects = require("../engine/projects")
local select = require("./select")
local stack = require("../engine/stack")
local store = require("../engine/store")
local watch = require("./watch")

local context = {}

local EMPTY: graph.Graph = { files = {}, deps = {}, unresolved = {}, dynamic = {} }

-- `graphOnly` is accepted and ignored: the require graph is no longer an input of selection.
function context.build(reg: projects.Registry, _graphOnly: boolean?): (select.Context?, string?)
	local rules = select.rules(reg)
	local watches: { [string]: { string } } = {}
	local problems: { string } = {}
	local reader: watch.Reader = {
		isDir = function(path: string): boolean
			return fs.isDir(path)
		end,
		isFile = function(path: string): boolean
			return fs.isFile(path)
		end,
		readDir = function(path: string): { string }
			return fs.readDir(path)
		end,
		readFile = function(path: string): string
			return fs.readFile(path)
		end,
	}
	for _, h in rules.homes do
		if h.prefix ~= "" or h.name == rules.rootHome then
			local found, why = watch.collect(reader, h.prefix)
			for spec, paths in found do
				watches[spec] = paths
			end
			for _, p in why do
				table.insert(problems, p)
			end
		end
	end
	if #problems > 0 then
		return nil, table.concat(problems, "\n")
	end
	return {
		rules = rules,
		graph = EMPTY,
		inputs = {},
		places = {},
		watches = watches,
		current = {},
	},
		nil
end

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

-- The acceptance specs of the item the checkout's branch is for (a select.Context's `current`), and only when the
-- change includes a source file (a tracker file, a skill or a lesson adds none, so those changes select nothing on
-- their own). The one reader of a branch's own specs: z-nile/affected.luau's selection and z-nile/lib/proofcache.luau's
-- gate key both read them here (R0310 final-review-001 F4, F5). On a layer branch (R0010/1/c0010) it is that ticket's
-- promoted and sequestered specs when the ticket has no watch file yet, and only when one of its watch files names a
-- changed path once the watches exist (a watch file that exists decides; none yet means the ticket is still being
-- written). On an old raft branch (R####-…) it is every member's.
-- `root` is the checkout (its branch is read there, and the folders under it); `changed` are root-relative paths.
-- Spec paths come back root-relative.
function context.currentSpecs(root: string, reg: projects.Registry, changed: { string }): { string }
	local source = false
	for _, f in changed do
		if watch.isSource(f) then
			source = true
			break
		end
	end
	if not source then
		return {}
	end
	local branch = process.exec("git", { "rev-parse", "--abbrev-ref", "HEAD" }, { cwd = root })
	if not branch.ok then
		return {}
	end
	local name = trim(branch.stdout)
	local out: { string } = {}
	local function addDir(dir: string)
		local abs = `{root}/{dir}`
		if not fs.isDir(abs) then
			return
		end
		for _, specName in fs.readDir(abs) do
			if string.sub(specName, -10) == ".spec.luau" then
				table.insert(out, `{dir}/{specName}`)
			end
		end
	end
	local function watches(dir: string): (boolean, boolean)
		local abs = `{root}/{dir}`
		if not fs.isDir(abs) then
			return false, false
		end
		local any = false
		local hit = false
		for _, specName in fs.readDir(abs) do
			if specName == "watch.txt" or string.sub(specName, -10) == ".watch.txt" then
				any = true
				local text = fs.readFile(`{abs}/{specName}`)
				for _, f in changed do
					if string.find("\n" .. text, "\n" .. f .. "\n", 1, true) then
						hit = true
					end
				end
			end
		end
		return any, hit
	end
	local layer = stack.parse(name)
	if layer then
		local m = store.find(layer.issue)
		if not m then
			return {}
		end
		local dirs = { projects.promotedDir(reg, m.root, m.id), `{m.dir}/acceptance` }
		local any, hit = false, false
		for _, dir in dirs do
			local saw, named = watches(dir)
			any = any or saw
			hit = hit or named
		end
		if not any or hit then
			for _, dir in dirs do
				addDir(dir)
			end
		end
		return out
	end
	local raftId = string.match(name, "^(R%d%d%d%d)%-")
	if not raftId then
		return {}
	end
	local raft = store.find(raftId)
	if not raft or raft.kind ~= "raft" then
		return {}
	end
	for _, m in store.members(raftId) do
		addDir(projects.promotedDir(reg, m.root, m.id))
		addDir(`{m.dir}/acceptance`)
	end
	return out
end

return context
