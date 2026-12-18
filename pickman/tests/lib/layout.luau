--!strict
-- c0650: where Pickman's game place keeps its parts, in either of its two layouts, so a promoted spec checks the same
-- behaviour before and after f0568 (Pickman in the shared place) moves them. The layout is read once, from the game
-- project file (default.project.json in the home a spec runs from), never guessed per lookup:
--   * legacy: ReplicatedStorage.Shared holds Logic, ReplicatedStorage.Remotes the remotes, ServerScriptService.Server
--     the server adapters with Main.server.luau, StarterPlayerScripts.Client the client adapters with Main.client.luau;
--   * namespaced (f0568): ReplicatedStorage.Pickman holds Logic and its own Remotes folder, ServerStorage.Games.pickman
--     the server adapters under the server's init.luau, ReplicatedStorage.Games.pickman the client adapters under the
--     client's init.luau. Each init module returns its entry, and its `start` runs what Main ran at load.
-- A tree that is half of each (both roots, or neither, or entry files that do not match the project file) is an
-- error, so no spec passes on a half-moved place. The lobby place (lobby.project.json) keeps the legacy names in both.
-- `layout.get` keeps what it read per working directory, so each home a process runs specs from is read once and
-- never handed another home's layout.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")

local layout = {}

export type Layout = {
	namespaced: boolean,
	-- the ReplicatedStorage child that holds Pickman's Logic: "Pickman" or "Shared"
	root: string,
	-- the require prefix of a Pickman Logic module, up to its name
	logic: string,
	-- paths of instances in the built game place
	remotes: { string },
	server: { string },
	client: { string },
	-- the entry each side runs: the folder's own init module (namespaced) or its Main script (legacy)
	serverMain: { string },
	clientMain: { string },
	-- the same entries as source files, from the home
	serverMainFile: string,
	clientMainFile: string,
}

local LEGACY: Layout = {
	namespaced = false,
	root = "Shared",
	logic = "@game/ReplicatedStorage/Shared/Logic/",
	remotes = { "ReplicatedStorage", "Remotes" },
	server = { "ServerScriptService", "Server" },
	client = { "StarterPlayer", "StarterPlayerScripts", "Client" },
	serverMain = { "ServerScriptService", "Server", "Main" },
	clientMain = { "StarterPlayer", "StarterPlayerScripts", "Client", "Main" },
	serverMainFile = "src/server/Main.server.luau",
	clientMainFile = "src/client/Main.client.luau",
}

local NAMESPACED: Layout = {
	namespaced = true,
	root = "Pickman",
	logic = "@game/ReplicatedStorage/Pickman/Logic/",
	remotes = { "ReplicatedStorage", "Pickman", "Remotes" },
	server = { "ServerStorage", "Games", "pickman" },
	client = { "ReplicatedStorage", "Games", "pickman" },
	serverMain = { "ServerStorage", "Games", "pickman" },
	clientMain = { "ReplicatedStorage", "Games", "pickman" },
	serverMainFile = "src/server/init.luau",
	clientMainFile = "src/client/init.luau",
}

local INITS: { string } = { "src/server/init.luau", "src/client/init.luau" }
local MAINS: { string } = { "src/server/Main.server.luau", "src/client/Main.client.luau" }

-- The layout a game project file (decoded) maps, checked against the entry files `isFile` says are there (paths from
-- the home)
function layout.of(project: any, isFile: (path: string) -> boolean): Layout
	local storage = project.tree.ReplicatedStorage or {}
	local shared, pickman = storage.Shared ~= nil, storage.Pickman ~= nil
	if shared == pickman then
		error(
			`layout: default.project.json maps {if shared then "both" else "neither"} of Shared and Pickman`,
			0
		)
	end
	local want: { string } = if pickman then INITS else MAINS
	local gone: { string } = if pickman then MAINS else INITS
	for _, path in want do
		if not isFile(path) then
			error(`layout: {path} is missing for the project's layout`, 0)
		end
	end
	for _, path in gone do
		if isFile(path) then
			error(`layout: {path} is left over from the other layout`, 0)
		end
	end
	return if pickman then NAMESPACED else LEGACY
end

-- the layouts `layout.get` has read, by working directory
local read: { [string]: Layout } = {}

-- Pickman's layout, from default.project.json and the entry files beside it, in the home the spec runs from
function layout.get(): Layout
	local home = process.cwd
	local found = read[home]
	if not found then
		found = layout.of(serde.decode("json", fs.readFile("default.project.json")), fs.isFile)
		read[home] = found
	end
	return found
end

-- the instance at `path` under `root` (a built place), or nil
function layout.find(root: any, path: { string }): any
	local node = root
	for _, name in path do
		node = node and node:FindFirstChild(name)
	end
	return node
end

-- `path` and then `more`, as one path
function layout.under(path: { string }, ...: string): { string }
	local out = table.clone(path)
	for _, name in { ... } do
		table.insert(out, name)
	end
	return out
end

-- What a spec's stub ReplicatedStorage:WaitForChild(name) hands back, given `folder`, its stub of the remotes folder
-- (whose name those stubs never checked): in the namespaced layout the name "Pickman" gets a Pickman folder that holds
-- `folder` as its Remotes (asking it for any other child is an error, as the real wait would never end); any other
-- name gets `folder`, as before, because a stub may serve the lobby's code too, which keeps ReplicatedStorage.Remotes.
function layout.nest(l: Layout, name: string, folder: any): any
	if l.namespaced and name == "Pickman" then
		return {
			Name = "Pickman",
			WaitForChild = function(_: any, child: string): any
				assert(child == "Remotes", `stub: Pickman:WaitForChild("{child}") would wait for ever`)
				return folder
			end,
		}
	end
	return folder
end

-- Starts what an entry's source returned (`entry`) as its place starts it: a legacy Main ran everything at load and
-- returns nothing; a namespaced init returns its entry, whose `start` the host (or the standalone bootstrap) calls,
-- here with `...` (the server's admission context; the client's takes none). Either one returning the other's shape
-- is an error.
function layout.start(l: Layout, entry: any, ...: any)
	if not l.namespaced then
		assert(entry == nil, "layout: a legacy Main returns nothing")
		return
	end
	assert(type(entry) == "table" and type(entry.start) == "function", "layout: an init entry returns start")
	entry.start(...)
end

return layout
