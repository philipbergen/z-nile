--!strict
-- f0550 AC2: the arcade's Places reads the game table. The experience has two places (owner, 2026-12-08): the
-- portal (the start place) and the one shared game place, Games, so Places.NAMES is { "Portal", "Games" } and their
-- attributes PortalPlaceId and GamesPlaceId (0 or anything that is not a place id: not published, as before).
-- (Places :: any).game(ids, name) is the id of the place the game table puts that game in, nil for a game the table does not
-- have or a place that is not published. Places requires Travel and the game table, nothing else. The expected ids
-- are written out here, never computed with Travel.destination.
local GameTable = require("@arcade/GameTable")
local Places = require("@arcade/Places")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local function reader(values: { [string]: any }): ((string) -> any, { string })
	local asked: { string } = {}
	return function(attribute: string): any
		table.insert(asked, attribute)
		return values[attribute]
	end,
		asked
end

local function count(ids: { [any]: any }): number
	local n = 0
	for _ in ids do
		n += 1
	end
	return n
end

return t.spec("f0550 places", function(it)
	it("the places are the portal and the shared game place, in that order, frozen", function()
		t.expect(Places.NAMES).toEqual({ "Portal", "Games" })
		t.expect(table.isfrozen(Places.NAMES)).toBe(true)
	end)

	it(
		"their attributes are PortalPlaceId and GamesPlaceId, a per-game place is no place any more",
		function()
			t.expect(Places.attribute("Portal")).toBe("PortalPlaceId")
			t.expect(Places.attribute("Games" :: any)).toBe("GamesPlaceId")
			for _, bad in { "Pickman", "Snake", "Invaders", "Asteroids", "Lobby", "games", "" } do
				local ok, err = pcall(Places.attribute, bad :: any)
				t.expect(ok).toBe(false)
				t.expect(string.find(tostring(err), `"{bad}"`, 1, true) ~= nil).toBe(true)
			end
		end
	)

	it("read reads the two attributes once each, in order, and nothing else", function()
		local read, asked = reader({ PickmanPlaceId = 7, LobbyPlaceId = 8, GamePlaceId = 9 })
		local ids = Places.read(read)
		t.expect(asked).toEqual({ "PortalPlaceId", "GamesPlaceId" })
		t.expect(count(ids)).toBe(0)
	end)

	it("a published place's id comes back under its name, through the place-id check", function()
		local ids: any = Places.read((reader({ PortalPlaceId = "101", GamesPlaceId = 202 })))
		t.expect(ids.Portal).toBe(101)
		t.expect(ids.Games).toBe(202)
		t.expect(count(ids)).toBe(2)
		local none: any = Places.read((reader({ PortalPlaceId = 0, GamesPlaceId = 1.5 })))
		t.expect(count(none)).toBe(0)
		t.expect(table.isfrozen(ids)).toBe(true)
	end)

	it("game answers the id of the place the table puts the game in: every game in Games", function()
		local ids: any = Places.read((reader({ PortalPlaceId = 101, GamesPlaceId = 202 })))
		for _, e in GameTable.LIST do
			t.expect(`{e.name} {tostring((Places :: any).game(ids, e.name))}`).toBe(`{e.name} 202`)
		end
	end)

	it("game is nil when the game's place is not published, even if the portal is", function()
		local ids: any = Places.read((reader({ PortalPlaceId = 101 })))
		for _, e in GameTable.LIST do
			t.expect((Places :: any).game(ids, e.name)).toBe(nil)
		end
	end)

	it("game is nil for a name the table does not have, the portal's own name included", function()
		local ids: any = Places.read((reader({ PortalPlaceId = 101, GamesPlaceId = 202 })))
		for _, bad in { "tetris", "Pickman", "Portal", "Games", "", 202 } :: { any } do
			t.expect((Places :: any).game(ids, bad)).toBe(nil)
		end
	end)

	it("game follows the table, not the game's name: it reads the entry's place", function()
		-- every entry's place is Games today; a stand-in ids table with only that key proves the lookup goes
		-- through the entry (a name-based guess such as ids[name] or ids.Pickman answers nil here)
		for _, e in GameTable.LIST do
			local ids: any = { [e.place] = 4242 }
			t.expect((Places :: any).game(ids, e.name)).toBe(4242)
		end
	end)

	it("in the built library place Places requires Travel and the game table, and nothing else", function()
		local built = place.load()
		local arcade = built:GetService("ReplicatedStorage"):FindFirstChild("Arcade")
		local node = arcade and arcade:FindFirstChild("Places")
		t.expect(node ~= nil).toBe(true)
		local wanted = {
			[(arcade :: any):FindFirstChild("GameTable")] = "GameTable",
			[(arcade :: any):FindFirstChild("Logic"):FindFirstChild("Travel")] = "Travel",
		}
		local targets = {}
		for _, spec in place.requireSpecs((node :: any).Source) do
			local target = place.resolveRequire(node :: any, spec)
			table.insert(targets, if target ~= nil and wanted[target] then wanted[target] else `other {spec}`)
		end
		table.sort(targets)
		t.expect(targets).toEqual({ "GameTable", "Travel" })
	end)
end)
