--!strict
-- Narrowed by c0558: the Places require case accepts Travel alone (today) or Travel plus the game table
-- (f0550); nothing else. Other cases unchanged. f0550's places.spec pins the exact two-require shape.
-- f0199 AC3: in the built library place, Travel and Places are where every place's adapters will require them:
-- ModuleScripts at ReplicatedStorage.Arcade.Logic.Travel (shared, so a client screen may read its Phase type) and
-- ReplicatedStorage.Arcade.Places, reached by `@game/ReplicatedStorage/Arcade/...`, holding their sources. Travel is a
-- leaf that requires nothing and names no place (arcade-arch rule 1); Places requires Travel, and may also require
-- the game table once f0550 lands.
local fs = require("@lune/fs")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local SOURCE = "src/shared/Logic/Travel/init.luau"
local PLACES_SOURCE = "src/shared/Places.luau"

return t.spec("f0199 Travel in the built place", function(it)
	local game = place.load()

	local function at(path: { string }): any
		local node: any = game:GetService("ReplicatedStorage")
		for _, name in path do
			node = node and node:FindFirstChild(name)
		end
		return node
	end

	local function travel(): any
		return at({ "Arcade", "Logic", "Travel" })
	end

	it("ReplicatedStorage.Arcade.Logic.Travel is a ModuleScript holding the feature's source", function()
		local node = travel()
		t.expect(node ~= nil and node.ClassName).toBe("ModuleScript")
		t.expect(node.Source).toBe(fs.readFile(SOURCE))
	end)

	it("an adapter's @game/ReplicatedStorage/Arcade/Logic/Travel resolves to it", function()
		local node = travel()
		t.expect(node ~= nil).toBe(true)
		t.expect(place.resolveRequire(node, "@game/ReplicatedStorage/Arcade/Logic/Travel")).toBe(node)
	end)

	it("it is a leaf: it requires nothing, and ServerStorage.Arcade holds no Travel", function()
		local node = travel()
		t.expect(node ~= nil).toBe(true)
		t.expect(place.requireSpecs(node.Source)).toEqual({})
		local server = game:GetService("ServerStorage"):FindFirstChild("Arcade")
		t.expect(server ~= nil and server:FindFirstChild("Travel", true)).toBe(nil)
	end)

	it("Travel names no place: the place names live in Places, outside Logic", function()
		local node = travel()
		t.expect(node ~= nil).toBe(true)
		local found = {}
		for _, name in { "portal", "pickman", "snake", "invaders", "asteroids", "lobby" } do
			if string.find(string.lower(node.Source), name, 1, true) then
				table.insert(found, name)
			end
		end
		t.expect(table.concat(found, ", ")).toBe("")
	end)

	it("ReplicatedStorage.Arcade.Places is a ModuleScript holding its source, reached by @game", function()
		local node = at({ "Arcade", "Places" })
		t.expect(node ~= nil and node.ClassName).toBe("ModuleScript")
		t.expect(node.Source).toBe(fs.readFile(PLACES_SOURCE))
		t.expect(place.resolveRequire(node, "@game/ReplicatedStorage/Arcade/Places")).toBe(node)
	end)

	it("Places requires Travel, and may also require the game table, nothing else", function()
		local node = at({ "Arcade", "Places" })
		t.expect(node ~= nil).toBe(true)
		local arcade = at({ "Arcade" })
		local gameTable = arcade and arcade:FindFirstChild("GameTable")
		local wanted: { [any]: string } = {
			[travel()] = "Travel",
		}
		if gameTable ~= nil then
			wanted[gameTable] = "GameTable"
		end
		local targets: { string } = {}
		local specs = place.requireSpecs(node.Source)
		t.expect(#specs >= 1 and #specs <= 2).toBe(true)
		for _, spec in specs do
			local target = place.resolveRequire(node, spec)
			table.insert(targets, if target ~= nil and wanted[target] then wanted[target] else `other {spec}`)
		end
		table.sort(targets)
		t.expect(table.find(targets, "Travel") ~= nil).toBe(true)
		for _, name in targets do
			t.expect(name == "Travel" or name == "GameTable").toBe(true)
		end
	end)
end)
