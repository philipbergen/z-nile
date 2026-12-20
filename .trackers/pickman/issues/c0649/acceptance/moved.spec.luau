--!strict
-- c0649 AC1: tests/lib/moved.luau, the helper the narrowed place pins find Pickman's paths through. A path is written
-- in today's layout; the helper finds it as written or where f0568 moves it, so a spec's checks hold on both layouts,
-- and a tree that holds it at both (half-moved) is an error. Run on plain fake trees (no Rojo build).
local moved = require("@tests/lib/moved")
local t = require("@tests/lib/t")

-- a fake instance tree: nodes with a Name and children, answering FindFirstChild like Roblox (nil when absent)
local function tree(paths: { { string } }): any
	local function node(name: string): any
		local n: any = { Name = name, children = {} }
		n.FindFirstChild = function(self: any, child: string): any
			return self.children[child]
		end
		return n
	end
	local root = node("game")
	for _, path in paths do
		local at = root
		for _, name in path do
			at.children[name] = at.children[name] or node(name)
			at = at.children[name]
		end
	end
	return root
end

local function nameOf(node: any): string?
	return node and node.Name
end

local TODAY = {
	{ "ReplicatedStorage", "Shared", "Logic", "Maze" },
	{ "ReplicatedStorage", "Remotes", "Intent" },
	{ "ServerScriptService", "Server", "Main" },
	{ "ServerScriptService", "Server", "Sessions" },
	{ "StarterPlayer", "StarterPlayerScripts", "Client", "Main" },
	{ "StarterPlayer", "StarterPlayerScripts", "Client", "Camera" },
}

local F0568 = {
	{ "ReplicatedStorage", "Pickman", "Logic", "Maze" },
	{ "ReplicatedStorage", "Pickman", "Remotes", "Intent" },
	{ "ServerStorage", "Games", "pickman", "Sessions" },
	{ "ReplicatedStorage", "Games", "pickman", "Camera" },
	{ "ServerScriptService", "Bootstrap", "Main" },
	{ "StarterPlayer", "StarterPlayerScripts", "Bootstrap", "Main" },
}

-- every move a path written in today's layout takes, with the path f0568 puts it at
local MOVES: { { from: { string }, to: { string } } } = {
	{
		from = { "ReplicatedStorage", "Shared", "Logic", "Maze" },
		to = { "ReplicatedStorage", "Pickman", "Logic", "Maze" },
	},
	{
		from = { "ReplicatedStorage", "Remotes", "Intent" },
		to = { "ReplicatedStorage", "Pickman", "Remotes", "Intent" },
	},
	{
		from = { "ServerScriptService", "Server", "Sessions" },
		to = { "ServerStorage", "Games", "pickman", "Sessions" },
	},
	{ from = { "ServerScriptService", "Server", "Main" }, to = { "ServerStorage", "Games", "pickman" } },
	{
		from = { "StarterPlayer", "StarterPlayerScripts", "Client", "Camera" },
		to = { "ReplicatedStorage", "Games", "pickman", "Camera" },
	},
	{
		from = { "StarterPlayer", "StarterPlayerScripts", "Client", "Main" },
		to = { "ReplicatedStorage", "Games", "pickman" },
	},
	{ from = { "ServerScriptService", "Server" }, to = { "ServerStorage", "Games", "pickman" } },
	{
		from = { "StarterPlayer", "StarterPlayerScripts", "Client" },
		to = { "ReplicatedStorage", "Games", "pickman" },
	},
	{ from = { "ReplicatedStorage", "Shared" }, to = { "ReplicatedStorage", "Pickman" } },
	{ from = { "ReplicatedStorage", "Remotes" }, to = { "ReplicatedStorage", "Pickman", "Remotes" } },
}

return t.spec("c0649 moved: today's Pickman paths, or where f0568 moves them", function(it)
	it(
		"translates each of today's roots to f0568's, a Main to its entry module, and keeps the tail",
		function()
			for _, m in MOVES do
				t.expect(moved.translate(m.from)).toEqual(m.to)
			end
		end
	)

	it("translates nothing outside Pickman's four roots, and no root by a prefix of its name", function()
		for _, path in
			{
				{ "Workspace", "Maze" },
				{ "ReplicatedStorage", "Arcade", "Logic", "Travel" },
				{ "ServerStorage", "Arcade", "Wallet" },
				{ "ReplicatedStorage", "SharedX", "Logic" },
				{ "ServerScriptService", "ServerX" },
				{ "StarterPlayer", "StarterPlayerScripts", "Lobby", "LobbyPad" },
				{ "ReplicatedStorage" },
				{},
			}
		do
			t.expect(moved.translate(path)).toBe(nil)
		end
	end)

	it("finds a path as written on today's tree, and says where it found it", function()
		local game = tree(TODAY)
		for _, path in TODAY do
			local node, at = moved.resolve(game, path)
			t.expect(nameOf(node)).toBe(path[#path])
			t.expect(at).toEqual(path)
			t.expect(moved.find(game, path)).toBe(node)
		end
	end)

	it("finds each path where f0568 moved it, on f0568's tree", function()
		local game = tree(F0568)
		for _, m in MOVES do
			local node, at = moved.resolve(game, m.from)
			t.expect(node ~= nil).toBe(true)
			t.expect(at).toEqual(m.to)
			t.expect(nameOf(node)).toBe(m.to[#m.to])
		end
	end)

	it("raises on a tree that holds a path in both layouts, and finds nothing that neither holds", function()
		local both = { table.unpack(TODAY) }
		for _, path in F0568 do
			table.insert(both, path)
		end
		local game = tree(both)
		for _, m in MOVES do
			t.expect(function()
				moved.resolve(game, m.from)
			end).toThrow("half%-moved")
			t.expect(function()
				moved.find(game, m.from)
			end).toThrow("half%-moved")
		end
		-- one moved path is enough: today's Remotes beside f0568's Pickman.Remotes
		local remotes = tree({ TODAY[2], F0568[2] })
		t.expect(function()
			moved.alias(remotes, { "ReplicatedStorage", "Remotes", "Intent" })
		end).toThrow("half%-moved")
		for _, game2 in { tree(TODAY), tree(F0568), tree({}) } do
			local node, at = moved.resolve(game2, { "ReplicatedStorage", "Shared", "Logic", "Nope" })
			t.expect(node).toBe(nil)
			t.expect(at).toBe(nil)
			t.expect(moved.find(game2, { "Workspace", "Nope" })).toBe(nil)
			t.expect(moved.alias(game2, { "ServerScriptService", "Server", "Nope" })).toBe(nil)
		end
	end)

	it("spells the found path as an @game alias", function()
		local today, f0568 = tree(TODAY), tree(F0568)
		local logic = { "ReplicatedStorage", "Shared", "Logic" }
		t.expect(moved.alias(today, logic)).toBe("@game/ReplicatedStorage/Shared/Logic")
		t.expect(moved.alias(f0568, logic)).toBe("@game/ReplicatedStorage/Pickman/Logic")
	end)

	it("boot is the script that runs at load: today's Main, else f0568's Bootstrap.Main, else nil", function()
		local today, f0568 = tree(TODAY), tree(F0568)
		t.expect(moved.boot(today, "server"))
			.toBe(today.children.ServerScriptService.children.Server.children.Main)
		t.expect(moved.boot(f0568, "server"))
			.toBe(f0568.children.ServerScriptService.children.Bootstrap.children.Main)
		local sps = "StarterPlayerScripts"
		t.expect(moved.boot(today, "client"))
			.toBe(today.children.StarterPlayer.children[sps].children.Client.children.Main)
		t.expect(moved.boot(f0568, "client"))
			.toBe(f0568.children.StarterPlayer.children[sps].children.Bootstrap.children.Main)
		t.expect(moved.boot(tree({}), "server")).toBe(nil)
		t.expect(function()
			moved.boot(tree({ TODAY[3], F0568[5] }), "server")
		end).toThrow("half%-moved")
		t.expect(function()
			moved.boot(tree({ TODAY[5], F0568[6] }), "client")
		end).toThrow("half%-moved")
		t.expect(function()
			moved.boot(today, "lobby")
		end).toThrow()
	end)

	it(
		"roots are today's three while ServerScriptService.Server exists, else f0568's five, never both",
		function()
			t.expect(moved.roots(tree(TODAY))).toEqual({
				"ReplicatedStorage.Shared.",
				"ServerScriptService.Server.",
				"StarterPlayer.StarterPlayerScripts.Client.",
			})
			local namespaced = {
				"ReplicatedStorage.Pickman.",
				"ServerStorage.Games.pickman.",
				"ReplicatedStorage.Games.pickman.",
				"ServerScriptService.Bootstrap.",
				"StarterPlayer.StarterPlayerScripts.Bootstrap.",
			}
			t.expect(moved.roots(tree(F0568))).toEqual(namespaced)
			-- a caller's edit of the list it got never reaches the next caller
			local got = moved.roots(tree(F0568))
			table.insert(got, "Workspace.")
			t.expect(moved.roots(tree(F0568))).toEqual(namespaced)
			t.expect(function()
				moved.roots(tree({ TODAY[4], F0568[3] }))
			end).toThrow("half%-moved")
		end
	)

	it(
		"key reads a slash-path map at today's key or at f0568's, nil at neither, and raises at both",
		function()
			local today =
				{ ["ReplicatedStorage/Shared"] = "src/shared", ["ServerScriptService/Server"] = "src/server" }
			local f0568 = {
				["ReplicatedStorage/Pickman"] = "src/shared",
				["ServerStorage/Games/pickman"] = "src/server",
			}
			t.expect(moved.key(today, "ReplicatedStorage/Shared")).toBe("src/shared")
			t.expect(moved.key(f0568, "ReplicatedStorage/Shared")).toBe("src/shared")
			t.expect(moved.key(f0568, "ServerScriptService/Server")).toBe("src/server")
			t.expect(function()
				moved.key(
					{ ["ReplicatedStorage/Shared"] = "a", ["ReplicatedStorage/Pickman"] = "b" },
					"ReplicatedStorage/Shared"
				)
			end).toThrow("half%-moved")
			t.expect(moved.key(f0568, "StarterPlayer/StarterPlayerScripts/Client")).toBe(nil)
			t.expect(moved.key(today, "Workspace/Maze")).toBe(nil)
		end
	)

	it("logic names the feature of a Logic require under either alias, and nothing else", function()
		t.expect(moved.logic("@game/ReplicatedStorage/Shared/Logic/Maze")).toBe("Maze")
		t.expect(moved.logic("@game/ReplicatedStorage/Pickman/Logic/Hop_2")).toBe("Hop_2")
		for _, spec in
			{
				"@game/ReplicatedStorage/Shared/Logic/Maze/Grid",
				"@game/ReplicatedStorage/Shared/Logic/",
				"@game/ReplicatedStorage/Shared/Logic",
				"@game/ReplicatedStorage/SharedX/Logic/Maze",
				"@game/ReplicatedStorage/Arcade/Logic/Travel",
				"@game/ReplicatedStorage/Games/pickman/Logic/Maze",
				"@logic/Maze",
				"./Maze",
				"@game/ReplicatedStorage/Pickman/Remotes",
			}
		do
			t.expect(moved.logic(spec)).toBe(nil)
		end
	end)

	it("modules answers each feature under both Logic aliases and nothing else", function()
		local Maze, Hop = { name = "Maze" }, { name = "Hop" }
		t.expect(moved.modules({ Maze = Maze, Hop = Hop })).toEqual({
			["@game/ReplicatedStorage/Shared/Logic/Maze"] = Maze,
			["@game/ReplicatedStorage/Pickman/Logic/Maze"] = Maze,
			["@game/ReplicatedStorage/Shared/Logic/Hop"] = Hop,
			["@game/ReplicatedStorage/Pickman/Logic/Hop"] = Hop,
		})
	end)

	it(
		"the stub WaitForChild binds to the built place layout and raises for the other layout, neither, or both",
		function()
			local remotes = {}
			local todayStorage: any = { WaitForChild = moved.waitForRemotes(tree(TODAY), remotes) }
			t.expect(todayStorage:WaitForChild("Remotes")).toBe(remotes)
			t.expect(function()
				todayStorage:WaitForChild("Pickman")
			end).toThrow()
			t.expect(function()
				todayStorage:WaitForChild("Shared")
			end).toThrow()
			local f0568Storage: any = { WaitForChild = moved.waitForRemotes(tree(F0568), remotes) }
			t.expect(f0568Storage:WaitForChild("Pickman"):WaitForChild("Remotes")).toBe(remotes)
			t.expect(function()
				f0568Storage:WaitForChild("Remotes")
			end).toThrow()
			t.expect(function()
				f0568Storage:WaitForChild("Pickman"):WaitForChild("Logic")
			end).toThrow()
			t.expect(function()
				f0568Storage:WaitForChild("Shared")
			end).toThrow()
			t.expect(function()
				moved.waitForRemotes(tree({}), remotes)
			end).toThrow()
			t.expect(function()
				moved.waitForRemotes(tree({ TODAY[2], F0568[2] }), remotes)
			end).toThrow("half%-moved")
		end
	)

	it("standIn holds a value at a path in nested plain tables", function()
		local v = {}
		t.expect(moved.standIn({ "ReplicatedStorage", "Pickman", "Remotes" }, v)).toEqual({
			ReplicatedStorage = { Pickman = { Remotes = v } },
		})
		t.expect(moved.standIn({ "ReplicatedStorage", "Remotes" }, v).ReplicatedStorage.Remotes).toBe(v)
	end)
end)
