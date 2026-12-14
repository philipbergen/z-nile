--!strict
-- f0550 AC12: which games the shared game place contains (arcade/src/shared/Hosted.luau, outside Logic, requiring only
-- the game table). Decided with the user (2026-12-08): "a card is playable only if the shared game place actually
-- contains that game; otherwise it says coming soon", with nothing maintained by hand (Guess G7). The truth is the
-- shared place's project file: a game is in it when both its entries are mounted, its server entry at
-- tree.ServerStorage.Games.<name> and its client entry at tree.ReplicatedStorage.Games.<name>. Hosted.mounted reads
-- that list from a decoded project file, Hosted.encode writes it as the text the publisher puts in the portal's
-- GamesHosted attribute (the table's names, in the table's order, joined with ","), and Hosted.parse reads that text
-- back on the portal's server: only the table's names count, spaces around a name are ignored, anything that is not a
-- string is nothing.
local GameTable = require("@arcade/GameTable")
local Hosted = require("@arcade/Hosted")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local function names(set: { [string]: boolean }): string
	local out = {}
	for _, e in GameTable.LIST do
		if set[e.name] then
			table.insert(out, e.name)
		end
	end
	local extra = 0
	for k in set do
		if GameTable.entry(k) == nil then
			extra += 1
		end
	end
	return `{table.concat(out, ",")} extra={extra}`
end

local function project(server: { string }?, client: { string }?): any
	local tree: any = { ["$className"] = "DataModel" }
	if server ~= nil then
		local games: any = { ["$className"] = "Folder" }
		for _, n in server do
			games[n] = { ["$path"] = `../{n}/src/entry/Server.luau` }
		end
		tree.ServerStorage = { ["$className"] = "ServerStorage", Games = games }
	end
	if client ~= nil then
		local games: any = { ["$className"] = "Folder" }
		for _, n in client do
			games[n] = { ["$path"] = `../{n}/src/entry/Client.luau` }
		end
		tree.ReplicatedStorage = { ["$className"] = "ReplicatedStorage", Games = games }
	end
	return { name = "games", tree = tree }
end

return t.spec("f0550 which games the shared place contains", function(it)
	it("the attribute is GamesHosted and the folder Games", function()
		t.expect(Hosted.ATTRIBUTE).toBe("GamesHosted")
		t.expect(Hosted.FOLDER).toBe("Games")
	end)

	it(
		"parse keeps the game table's names from a comma list, spaces around ignored, and drops the rest",
		function()
			t.expect(names(Hosted.parse("pickman, snake ,tetris,,Snake,  asteroids")))
				.toBe("pickman,snake,asteroids extra=0")
			t.expect(names(Hosted.parse("invaders"))).toBe("invaders extra=0")
			t.expect(names(Hosted.parse(""))).toBe(" extra=0")
			t.expect(names(Hosted.parse("pickman snake"))).toBe(" extra=0")
		end
	)

	it("parse of anything that is not a string is empty, and its answer is frozen", function()
		-- a nil inside a table literal ends Luau's iteration, so it is called on its own
		t.expect(names(Hosted.parse(nil))).toBe(" extra=0")
		for _, bad in { 7, true, { "pickman" }, { pickman = true } } :: { any } do
			t.expect(names(Hosted.parse(bad))).toBe(" extra=0")
		end
		t.expect(table.isfrozen(Hosted.parse("pickman"))).toBe(true)
		t.expect(table.isfrozen(Hosted.parse(nil))).toBe(true)
	end)

	it("encode lists the table's names in the table's order, once each, and drops the rest", function()
		t.expect(Hosted.encode({ "asteroids", "pickman", "tetris", "pickman" })).toBe("pickman,asteroids")
		t.expect(Hosted.encode({ "Snake", "snake " })).toBe("")
		t.expect(Hosted.encode({})).toBe("")
	end)

	it("encode then parse gives back exactly the table's names", function()
		local all = {}
		for i = #GameTable.LIST, 1, -1 do
			table.insert(all, GameTable.LIST[i].name)
		end
		table.insert(all, "tetris")
		local back = Hosted.parse(Hosted.encode(all))
		for _, e in GameTable.LIST do
			t.expect(`{e.name} {tostring(back[e.name])}`).toBe(`{e.name} true`)
		end
		t.expect(back.tetris).toBe(nil)
	end)

	it("mounted names every game whose two entries the project mounts, in the table's order", function()
		local p = project({ "asteroids", "pickman", "snake" }, { "pickman", "asteroids", "tetris" })
		t.expect(Hosted.mounted(p)).toEqual({ "pickman", "asteroids" })
		local q = project({ "invaders", "snake" }, { "snake", "invaders" })
		t.expect(Hosted.mounted(q)).toEqual({ "snake", "invaders" })
	end)

	it(
		"one side only, a name outside the table, or a project with no Games folders mounts nothing",
		function()
			t.expect(Hosted.mounted(project({ "pickman" }, {}))).toEqual({})
			t.expect(Hosted.mounted(project({}, { "pickman" }))).toEqual({})
			t.expect(Hosted.mounted(project({ "pickman" }, nil))).toEqual({})
			t.expect(Hosted.mounted(project({ "tetris" }, { "tetris" }))).toEqual({})
			t.expect(Hosted.mounted(project(nil, nil))).toEqual({})
			local flat = project({ "pickman" }, { "pickman" })
			flat.tree.ServerStorage.Games.pickman = "../pickman/src/entry/Server.luau"
			t.expect(Hosted.mounted(flat)).toEqual({})
			t.expect(Hosted.mounted(nil)).toEqual({})
			for _, bad in { "games", 7, {}, { tree = "x" } } :: { any } do
				t.expect(Hosted.mounted(bad)).toEqual({})
			end
		end
	)

	it("Hosted requires only the game table, so a Lune deploy script loads it as @arcade/Hosted", function()
		local built = place.load()
		local arcade = built:GetService("ReplicatedStorage"):FindFirstChild("Arcade")
		local node = arcade and arcade:FindFirstChild("Hosted")
		t.expect(node ~= nil and (node :: any).ClassName).toBe("ModuleScript")
		local targets = {}
		for _, spec in place.requireSpecs((node :: any).Source) do
			local target = place.resolveRequire(node :: any, spec)
			table.insert(
				targets,
				if target ~= nil and target == (arcade :: any):FindFirstChild("GameTable")
					then "GameTable"
					else `other {spec}`
			)
		end
		t.expect(targets).toEqual({ "GameTable" })
	end)
end)
