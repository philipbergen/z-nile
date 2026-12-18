--!strict
-- c0648 AC2: the require graph (z-nile/tests/lib/graph.luau) resolves a file's @game requires through the project file of
-- its place folder (the nearest folder with a default.project.json) that maps the file: default.project.json when it maps
-- it, else the first other place by name that does; a home with only its default place resolves as before, and roots a
-- caller passes still win. The Go resolver (z-nile/go/internal/watchmap) keeps the same rule in its own tests (check.sh
-- AC2). Fixtures under .cache/c0648-graph (this home's, the spec runs from z-nile/): the homes of home.spec.luau.
local fs = require("@lune/fs")
local graph = require("@tests/lib/graph")
local t = require("@tests/lib/t")

local BASE = ".cache/c0648-graph"

local function put(rel: string, text: string)
	local path = `{BASE}/{rel}`
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

local PORTAL_DEFAULT = [[{ "name": "portal", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Shared": { "$path": "src/shared" }, "Arcade": { "$path": "../arcade/src/shared" } },
  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" } },
  "ServerScriptService": { "Server": { "$path": "src/server" } } } }]]

type Nodes = { server: string?, client: string?, shared: string? }

-- the shared game place with pickman mounted at its three nodes; `nodes` overrides one or more
local function games(nodes: Nodes?): string
	local n: Nodes = nodes or {}
	local client = n.client or "../pickman/src/client"
	local shared = n.shared or "../pickman/src/shared"
	local server = n.server or "../pickman/src/server"
	return '{ "name": "games", "tree": { "$className": "DataModel",\n'
		.. '  "ReplicatedStorage": { "Arcade": { "$path": "../arcade/src/shared" },\n'
		.. '    "Games": { "$className": "Folder", "pickman": { "$path": "'
		.. client
		.. '" } },\n'
		.. '    "Pickman": { "$path": "'
		.. shared
		.. '" } },\n'
		.. '  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" },\n'
		.. '    "Games": { "$className": "Folder", "pickman": { "$path": "'
		.. server
		.. '" } } },\n'
		.. '  "ServerScriptService": { "Host": { "$path": "src/games/server" } } } }'
end

-- the fixture tree; `over` replaces or adds files by path
local function build(over: { [string]: string }?)
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	local files: { [string]: string } = {
		["arcade/src/shared/Info.luau"] = "--!strict\nreturn {}\n",
		["arcade/src/server/Host.luau"] = "--!strict\nreturn {}\n",
		["arcade/default.project.json"] = [[{ "name": "arcade", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Arcade": { "$path": "src/shared" } }, "ServerStorage": { "Arcade": { "$path": "src/server" } } } }]],
		["pickman/src/shared/A.luau"] = "--!strict\nreturn {}\n",
		["pickman/src/server/init.luau"] = "--!strict\nreturn {}\n",
		["pickman/src/client/init.luau"] = "--!strict\nreturn {}\n",
		["pickman/src/lobby/server/L.luau"] = "--!strict\nreturn {}\n",
		["pickman/tests/unit/x.spec.luau"] = "--!strict\nreturn {}\n",
		["pickman/default.project.json"] = [[{ "name": "pickman", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Pickman": { "$path": "src/shared" }, "Arcade": { "$path": "../arcade/src/shared" } },
  "ServerStorage": { "Games": { "$className": "Folder", "pickman": { "$path": "src/server" } } } } }]],
		["pickman/lobby.project.json"] = [[{ "name": "lobby", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Shared": { "$path": "src/shared" } },
  "ServerScriptService": { "Lobby": { "$path": "src/lobby/server" } } } }]],
		["portal/default.project.json"] = PORTAL_DEFAULT,
		["portal/games.project.json"] = games(),
		["portal/src/shared/S.luau"] = "--!strict\nreturn {}\n",
		["portal/src/server/X.luau"] = "--!strict\nreturn {}\n",
		["portal/src/games/server/Main.server.luau"] = "--!strict\n",
		["snake/src/server/S.luau"] = "--!strict\nreturn {}\n",
		["snake/default.project.json"] = [[{ "name": "snake", "tree": { "$className": "DataModel",
  "ServerScriptService": { "Server": { "$path": "src/server" } } } }]],
	}
	local extra: { [string]: string } = over or {}
	for rel, text in extra do
		files[rel] = text
	end
	for rel, text in files do
		if text ~= "" then
			put(rel, text)
		end
	end
end

return t.spec("c0648 @game resolves through the place that maps the requiring file", function(it)
	it(
		"AC2: @game resolves through the place that maps the requiring file, default.project.json first",
		function()
			build()
			local from = `{BASE}/portal/src/games/server/Main.server.luau`
			-- the shared game place's own file: its mounted game and the library, through games.project.json
			t.expect(graph.resolve(from, "@game/ServerStorage/Games/pickman"))
				.toBe(`{BASE}/pickman/src/server/init.luau`)
			t.expect(graph.resolve(from, "@game/ReplicatedStorage/Pickman/A"))
				.toBe(`{BASE}/pickman/src/shared/A.luau`)
			t.expect(graph.resolve(from, "@game/ServerStorage/Arcade/Host"))
				.toBe(`{BASE}/arcade/src/server/Host.luau`)
			-- a file the default place maps resolves through it alone
			t.expect(graph.resolve(`{BASE}/portal/src/server/X.luau`, "@game/ServerStorage/Games/pickman"))
				.toBe(nil)
			t.expect(graph.resolve(`{BASE}/portal/src/server/X.luau`, "@game/ReplicatedStorage/Shared/S"))
				.toBe(`{BASE}/portal/src/shared/S.luau`)
			-- a file only a second place maps resolves through that place
			local lobby = `{BASE}/pickman/src/lobby/server/L.luau`
			t.expect(graph.resolve(lobby, "@game/ReplicatedStorage/Shared/A"))
				.toBe(`{BASE}/pickman/src/shared/A.luau`)
			t.expect(graph.resolve(lobby, "@game/ReplicatedStorage/Pickman/A")).toBe(nil)
			-- a file both places map goes with default.project.json
			local shared = `{BASE}/pickman/src/shared/A.luau`
			t.expect(graph.resolve(shared, "@game/ReplicatedStorage/Pickman/A")).toBe(shared)
			t.expect(graph.resolve(shared, "@game/ReplicatedStorage/Shared/A")).toBe(nil)
			-- a home with only its default place resolves exactly as before
			t.expect(graph.resolve(`{BASE}/snake/src/server/S.luau`, "@game/ServerScriptService/Server/S"))
				.toBe(`{BASE}/snake/src/server/S.luau`)
			-- an explicit set of roots still wins over the places
			t.expect(graph.resolve(from, "@game/ServerStorage/Games/pickman", {})).toBe(nil)
			fs.removeDir(BASE)
		end
	)
end)
