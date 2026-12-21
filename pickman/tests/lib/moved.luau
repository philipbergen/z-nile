--!strict
-- Pickman's two place layouts (c0649): today's, where Pickman claims ReplicatedStorage.Shared,
-- ReplicatedStorage.Remotes, ServerScriptService.Server and StarterPlayer.StarterPlayerScripts.Client, and f0568's
-- namespaced one (ReplicatedStorage.Pickman with its Remotes, ServerStorage.Games.pickman,
-- ReplicatedStorage.Games.pickman, and a Bootstrap.Main script on each side). A spec writes every path in today's
-- layout; moved.resolve finds it as written or at its f0568 translation, so the spec's checks pass on both, and a
-- place that holds it at both (half-moved) is an error.
-- Pure over instance trees and texts: it reads nothing, and takes any tree whose nodes answer FindFirstChild.
-- The fake engine (tests/lib/fakeengine.luau) follows the layout itself (c0650); this module only finds built-place
-- paths and builds the stubs the c0649 specs hand to an adapter's source.
local moved = {}

export type Path = { string }
type Move = { from: Path, to: Path }

-- today's prefix -> f0568's, most specific first. A Main of today's Server or Client folder becomes the entry module
-- itself: f0568 moves Main's wiring into the folder's init.luau (moved.boot is the script that runs at load).
moved.MOVES = table.freeze({
	{ from = { "ServerScriptService", "Server", "Main" }, to = { "ServerStorage", "Games", "pickman" } },
	{
		from = { "StarterPlayer", "StarterPlayerScripts", "Client", "Main" },
		to = { "ReplicatedStorage", "Games", "pickman" },
	},
	{ from = { "ServerScriptService", "Server" }, to = { "ServerStorage", "Games", "pickman" } },
	{
		from = { "StarterPlayer", "StarterPlayerScripts", "Client" },
		to = { "ReplicatedStorage", "Games", "pickman" },
	},
	{ from = { "ReplicatedStorage", "Remotes" }, to = { "ReplicatedStorage", "Pickman", "Remotes" } },
	{ from = { "ReplicatedStorage", "Shared" }, to = { "ReplicatedStorage", "Pickman" } },
} :: { Move })

-- the script that runs at load on each side: today's Main, or f0568's standalone Bootstrap.Main
moved.BOOTS = table.freeze({
	server = {
		{ "ServerScriptService", "Server", "Main" },
		{ "ServerScriptService", "Bootstrap", "Main" },
	},
	client = {
		{ "StarterPlayer", "StarterPlayerScripts", "Client", "Main" },
		{ "StarterPlayer", "StarterPlayerScripts", "Bootstrap", "Main" },
	},
} :: { [string]: { Path } })

-- the full-name prefixes every script of the place sits under: today's three roots, or f0568's (Pickman's shared
-- folder, the two entry modules with their children, and the two Bootstrap folders)
moved.ROOTS = table.freeze({
	today = {
		"ReplicatedStorage.Shared.",
		"ServerScriptService.Server.",
		"StarterPlayer.StarterPlayerScripts.Client.",
	},
	namespaced = {
		"ReplicatedStorage.Pickman.",
		"ServerStorage.Games.pickman.",
		"ReplicatedStorage.Games.pickman.",
		"ServerScriptService.Bootstrap.",
		"StarterPlayer.StarterPlayerScripts.Bootstrap.",
	},
} :: { [string]: { string } })

-- the @game aliases of Pickman's Logic folder, today's first
moved.LOGIC =
	table.freeze({ "@game/ReplicatedStorage/Shared/Logic/", "@game/ReplicatedStorage/Pickman/Logic/" })

local function startsWith(path: Path, prefix: Path): boolean
	if #path < #prefix then
		return false
	end
	for i, name in prefix do
		if path[i] ~= name then
			return false
		end
	end
	return true
end

-- f0568's path for a path written in today's layout, or nil when no move applies to it
function moved.translate(path: Path): Path?
	for _, move in moved.MOVES do
		if startsWith(path, move.from) then
			local out = table.clone(move.to)
			for i = #move.from + 1, #path do
				table.insert(out, path[i])
			end
			return out
		end
	end
	return nil
end

local function walk(root: any, path: Path): any?
	local node = root
	for _, name in path do
		if node == nil then
			return nil
		end
		node = node:FindFirstChild(name)
	end
	return node
end

-- A tree that holds a path both as written and where f0568 moves it is half-moved: every lookup that meets one is an
-- error, never a pick, so no spec passes on a half-moved place (c0650's layout.luau holds its project file to the same).
local function halfMoved(what: string, today: string, there: string): never
	error(`moved: {what} is both at {today} and at {there} (a half-moved place)`, 3)
end

-- The node at `path` (today's layout) under `root`, as written or where f0568 moves it, with the path it was found at;
-- nil and nil when neither holds a node, and an error when both do.
function moved.resolve(root: any, path: Path): (any?, Path?)
	local node = walk(root, path)
	local there = moved.translate(path)
	local moved_ = if there ~= nil then walk(root, there) else nil
	if node ~= nil and moved_ ~= nil then
		halfMoved(path[#path], table.concat(path, "."), table.concat(there :: Path, "."))
	end
	if node ~= nil then
		return node, path
	end
	if moved_ ~= nil then
		return moved_, there
	end
	return nil, nil
end

function moved.find(root: any, path: Path): any?
	return (moved.resolve(root, path))
end

-- The @game require alias of the node moved.resolve finds, such as "@game/ReplicatedStorage/Shared/Logic"; nil when
-- neither layout holds it.
function moved.alias(root: any, path: Path): string?
	local _, at = moved.resolve(root, path)
	if at == nil then
		return nil
	end
	return "@game/" .. table.concat(at, "/")
end

-- The script that runs at load on `side` ("server" or "client"): today's Main or f0568's Bootstrap.Main, nil when
-- neither is there, and an error when both are.
function moved.boot(root: any, side: string): any?
	local paths = moved.BOOTS[side]
	assert(paths ~= nil, `moved.boot: no side {side}`)
	local today, there = walk(root, paths[1]), walk(root, paths[2])
	if today ~= nil and there ~= nil then
		halfMoved(`the {side} boot script`, table.concat(paths[1], "."), table.concat(paths[2], "."))
	end
	return if today ~= nil then today else there
end

-- The script roots (moved.ROOTS) of the place under `root`: today's while it has ServerScriptService.Server, else
-- f0568's, and an error when it also has ServerStorage.Games.pickman.
function moved.roots(root: any): { string }
	local today = { "ServerScriptService", "Server" }
	local there = moved.translate(today) :: Path
	if walk(root, today) ~= nil then
		if walk(root, there) ~= nil then
			halfMoved("the server folder", table.concat(today, "."), table.concat(there, "."))
		end
		return table.clone(moved.ROOTS.today)
	end
	return table.clone(moved.ROOTS.namespaced)
end

-- The value of a map keyed by slash paths (graph.gameRoots' instance paths) at `key` written in today's layout, or at
-- its f0568 translation; nil when neither key is there, and an error when both are.
function moved.key<T>(map: { [string]: T }, key: string): T?
	local found = map[key]
	local there = moved.translate(string.split(key, "/"))
	local thereKey = if there ~= nil then table.concat(there, "/") else nil
	local other = if thereKey ~= nil then map[thereKey] else nil
	if found ~= nil and other ~= nil then
		halfMoved(`the map key {key}`, key, thereKey :: string)
	end
	if found ~= nil then
		return found
	end
	return other
end

-- The feature name of a require of Pickman's Logic under either alias ("Maze" for
-- "@game/ReplicatedStorage/Pickman/Logic/Maze"), or nil for any other require.
function moved.logic(spec: string): string?
	for _, prefix in moved.LOGIC do
		if string.sub(spec, 1, #prefix) == prefix then
			return string.match(string.sub(spec, #prefix + 1), "^([%w_]+)$")
		end
	end
	return nil
end

-- A stub-require table: each feature module under both Logic aliases ({ Maze = Maze } answers
-- "@game/ReplicatedStorage/Shared/Logic/Maze" and "@game/ReplicatedStorage/Pickman/Logic/Maze").
function moved.modules(byFeature: { [string]: any }): { [string]: any }
	local out: { [string]: any } = {}
	for name, value in byFeature do
		for _, prefix in moved.LOGIC do
			out[prefix .. name] = value
		end
	end
	return out
end

-- A plain-table stand-in for a place that holds `value` at `path` (from moved.resolve, so today's or f0568's), such
-- as { ReplicatedStorage = { Pickman = { Remotes = value } } }.
function moved.standIn(path: Path, value: any): { [string]: any }
	local out: any = value
	for i = #path, 1, -1 do
		out = { [path[i]] = out }
	end
	return out
end

-- A stub ReplicatedStorage:WaitForChild bound to the layout of the built place under `root`: today's
-- WaitForChild("Remotes") when it has ReplicatedStorage.Remotes, or f0568's WaitForChild("Pickman"):WaitForChild("Remotes")
-- when it has ReplicatedStorage.Pickman.Remotes, raising for any other name (including the other layout's).
-- Raises immediately when neither exists, or when both do (half-moved).
function moved.waitForRemotes(root: any, remotes: any): (any, string) -> any
	local _, at = moved.resolve(root, { "ReplicatedStorage", "Remotes" })
	assert(
		at ~= nil,
		"moved.waitForRemotes: no ReplicatedStorage.Remotes or ReplicatedStorage.Pickman.Remotes"
	)
	if #at == 3 and at[2] == "Pickman" then
		local pickman = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Remotes", name)
				return remotes
			end,
		}
		return function(_: any, name: string): any
			assert(name == "Pickman", name)
			return pickman
		end
	end
	return function(_: any, name: string): any
		assert(name == "Remotes", name)
		return remotes
	end
end

return moved
