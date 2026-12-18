--!strict
-- c0648 AC1: the shared game place may mount a registered game's code. The home rule (z-nile/tests/lib/home.luau)
-- lets portal/games.project.json map a registered game home's src/shared, src/server and src/client at that game's three
-- shared-place nodes and nowhere else, and still refuses every other $path out of a home (graph.spec.luau holds AC2,
-- where @game resolves). Fixtures under .cache/c0648-home (this home's, the spec runs from z-nile/): a library
-- `arcade`, a game `pickman` with a second place, `portal` with its default place and the shared game place, and `snake`.
-- Promoted, so it pins the rule and not today's set of games.
local fs = require("@lune/fs")
local home = require("@tests/lib/home")
local process = require("@lune/process")
local projects = require("@tests/lib/testprojects")
local t = require("@tests/lib/t")

local BASE = ".cache/c0648-home"

local function put(rel: string, text: string)
	local path = `{BASE}/{rel}`
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

local REGISTRY = '[[project]]\nname = "arcade"\nroot = ".trackers/arcade"\n\n'
	.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
	.. '[[project]]\nname = "portal"\nroot = ".trackers/portal"\n\n'
	.. '[[project]]\nname = "snake"\nroot = ".trackers/snake"\n\n'
	.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'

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

-- the home rule's lines about project files for one home (the fixture homes lack the rest of the scaffold on purpose)
local function placeLines(name: string): { string }
	local reg, err = projects.parse(REGISTRY)
	t.expect(err).toBe(nil)
	local top = (string.gsub(process.exec("pwd", { "-P" }, { cwd = BASE }).stdout, "%s+$", ""))
	local found = home.problems(top, reg :: projects.Registry, name)
	local out: { string } = {}
	for _, line in found do
		if string.find(line, "project.json", 1, true) then
			table.insert(out, line)
		end
	end
	return out
end

local function hasLine(lines: { string }, needle: string): boolean
	for _, line in lines do
		if string.find(line, needle, 1, true) then
			return true
		end
	end
	return false
end

return t.spec("c0648 the shared game place may mount a registered game's code", function(it)
	it(
		"AC1: portal/games.project.json may map a registered game's src/shared, src/server and src/client at its three nodes",
		function()
			build()
			t.expect(table.concat(placeLines("portal"), "\n")).toBe("")
		end
	)

	it(
		"AC1: a mounted folder at another of the three nodes is reported, naming the node it must sit at",
		function()
			local cases: { { over: Nodes, want: string } } = {
				{ over = { server = "../pickman/src/client" }, want = "ReplicatedStorage/Games/pickman" },
				{ over = { client = "../pickman/src/server" }, want = "ServerStorage/Games/pickman" },
				{ over = { shared = "../pickman/src/client" }, want = "ReplicatedStorage/Games/pickman" },
			}
			for _, case in cases do
				build({ ["portal/games.project.json"] = games(case.over) })
				local lines = placeLines("portal")
				t.expect(hasLine(lines, "which is not its shared-place node")).toBe(true)
				t.expect(hasLine(lines, `({case.want})`)).toBe(true)
			end
		end
	)

	it("AC1: a mounted folder that is missing, or a link out of its game's home, is reported", function()
		build({ ["pickman/src/client/init.luau"] = "" })
		t.expect(
			hasLine(placeLines("portal"), "maps $path ../pickman/src/client, which is no folder of pickman")
		)
			.toBe(true)
		build({ ["pickman/src/client/init.luau"] = "" })
		put("elsewhere/init.luau", "--!strict\nreturn {}\n")
		process.exec("ln", { "-s", "../../elsewhere", `{BASE}/pickman/src/client` })
		t.expect(
			hasLine(placeLines("portal"), "maps $path ../pickman/src/client, which is a link out of pickman")
		)
			.toBe(true)
	end)

	it(
		"AC1: every other $path out of a home stays refused: another file, another home, an unregistered folder, other folders",
		function()
			-- portal's default place may not mount a game
			build({
				["portal/default.project.json"] = string.gsub(
					PORTAL_DEFAULT,
					'"Arcade": { "$path": "../arcade/src/server" }',
					'"Arcade": { "$path": "../arcade/src/server" }, "Games": { "pickman": { "$path": "../pickman/src/server" } }'
				),
			})
			t.expect(
				hasLine(
					placeLines("portal"),
					"default.project.json maps $path ../pickman/src/server, which is outside the home"
				)
			).toBe(true)
			-- a shared game place in another home is no exception
			build({ ["snake/games.project.json"] = string.gsub(games(), "src/games/server", "src/server") })
			t.expect(
				hasLine(
					placeLines("snake"),
					"games.project.json maps $path ../pickman/src/server, which is outside the home"
				)
			).toBe(true)
			-- a folder of no registered home, a game's other folder, the tooling's folder
			for _, bad in { "../ghost/src/server", "../pickman/tests", "../pickman/src", "../z-nile/tests" } do
				build({ ["portal/games.project.json"] = games({ server = bad }) })
				t.expect(
					hasLine(
						placeLines("portal"),
						`games.project.json maps $path {bad}, which is outside the home`
					)
				).toBe(true)
			end
		end
	)
end)
