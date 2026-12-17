--!strict
-- f0550 AC1: the one editable game table (arcade/src/shared/GameTable.luau, a config module outside Logic that
-- requires nothing, so every place, the portal's adapters and the Lune deploy scripts load it the same way). One entry
-- per paid-play title of the arcade's Catalog, in the Catalog's order: the game's place (a place of the arcade's
-- Places, never the portal; all four in the one shared place "Games", owner 2026-12-08) and its seats: each play mode
-- once (solo first) with the most players one server of that mode takes. Pair servers take 2, arena servers 24 (the
-- owner's values); every other cap is one editable number per game (solo 8 now, decided 2026-12-08, set later by a
-- load test), so no case here pins it. There is no open flag: whether a game plays is what the shared place contains
-- (Hosted, decided 2026-12-08). Every seat has its button in the portal's Modes (Guess G6). The lookups answer nil
-- for anything that is not in the table.
local GameTable = require("@arcade/GameTable")
local Places = require("@arcade/Places")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

-- the arcade's Catalog is server-only (ServerStorage.Arcade.Catalog): read its names from the built place
local function catalog(): { string }
	local built = place.load()
	local node = built:GetService("ServerStorage"):FindFirstChild("Arcade"):FindFirstChild("Catalog")
	assert(node ~= nil, "ServerStorage.Arcade.Catalog is in the built place")
	local names = {}
	for name in string.gmatch((node :: any).Source, 'name%s*=%s*"([%w_]+)"') do
		table.insert(names, name)
	end
	return names
end

local function whole(n: any): boolean
	return type(n) == "number" and n == n and n ~= math.huge and n == math.floor(n)
end

return t.spec("f0550 the game table", function(it)
	it("one entry per Catalog title, in the Catalog's order, and the table is frozen", function()
		local names = {}
		for _, e in GameTable.LIST do
			table.insert(names, e.name)
		end
		t.expect(table.concat(names, " ")).toBe(table.concat(catalog(), " "))
		t.expect(#names >= 4).toBe(true)
		t.expect(table.isfrozen(GameTable.LIST)).toBe(true)
		for _, e in GameTable.LIST do
			t.expect(table.isfrozen(e)).toBe(true)
			t.expect(table.isfrozen(e.seats)).toBe(true)
		end
	end)

	it("each game's place is a place of the arcade's Places and never the portal", function()
		for _, e in GameTable.LIST do
			t.expect(`{e.name} {tostring(table.find(Places.NAMES, e.place :: any) ~= nil)}`)
				.toBe(`{e.name} true`)
			t.expect(`{e.name} {e.place}` ~= `{e.name} Portal`).toBe(true)
		end
	end)

	it("all four games are in the one shared game place, Games (owner, 2026-12-08)", function()
		local where = {}
		for _, e in GameTable.LIST do
			table.insert(where, `{e.name}={e.place}`)
		end
		t.expect(table.concat(where, " ")).toBe("pickman=Games snake=Games invaders=Games asteroids=Games")
	end)

	it(
		"no entry carries an open flag: whether a game plays is the shared place's contents (decided 2026-12-08)",
		function()
			for _, e in GameTable.LIST do
				t.expect(`{e.name} open={tostring((e :: any).open)}`).toBe(`{e.name} open=nil`)
			end
		end
	)

	it("each game has solo first, each mode at most once, every mode one of solo, pair and arena", function()
		t.expect(GameTable.MODES).toEqual({ "solo", "pair", "arena" })
		for _, e in GameTable.LIST do
			t.expect(#e.seats >= 1).toBe(true)
			t.expect(e.seats[1].mode).toBe("solo")
			local seen: { [string]: boolean } = {}
			for _, s in e.seats do
				t.expect(table.find(GameTable.MODES, s.mode) ~= nil).toBe(true)
				t.expect(`{e.name} {s.mode} twice: {tostring(seen[s.mode] == true)}`)
					.toBe(`{e.name} {s.mode} twice: false`)
				seen[s.mode] = true
			end
		end
	end)

	it(
		"every cap is a whole number of players, at least 1, pair is 2 and arena 24 wherever they appear",
		function()
			for _, e in GameTable.LIST do
				for _, s in e.seats do
					t.expect(whole(s.cap) and s.cap >= 1).toBe(true)
					if s.mode == "pair" then
						t.expect(s.cap).toBe(2)
					elseif s.mode == "arena" then
						t.expect(s.cap).toBe(24)
					end
				end
			end
		end
	)

	it("entry finds a game by its name, and nothing else", function()
		local snake = GameTable.entry("snake")
		t.expect(snake ~= nil and snake.name).toBe("snake")
		t.expect(snake == GameTable.LIST[2]).toBe(true)
		for _, bad in { "Snake", "tetris", "", 1, {}, true } :: { any } do
			t.expect(GameTable.entry(bad)).toBe(nil)
		end
		t.expect(GameTable.entry(nil)).toBe(nil)
	end)

	it(
		"cap is the table's limit for each of a game's seats, nil for a mode the game lacks or anything unknown",
		function()
			for _, e in GameTable.LIST do
				for _, mode in GameTable.MODES do
					local want: number? = nil
					for _, seat in e.seats do
						if seat.mode == mode then
							want = seat.cap
						end
					end
					t.expect(`{e.name} {mode} {tostring(GameTable.cap(e.name, mode))}`)
						.toBe(`{e.name} {mode} {tostring(want)}`)
				end
			end
			t.expect(GameTable.cap("pickman", "pair")).toBe(nil)
			t.expect(GameTable.cap("tetris", "solo")).toBe(nil)
			t.expect(GameTable.cap("pickman", "SOLO")).toBe(nil)
			t.expect(GameTable.cap(nil :: any, "solo")).toBe(nil)
			t.expect(GameTable.cap("pickman", nil :: any)).toBe(nil)
		end
	)

	it(
		"every seat of the table has its button in Modes, and Modes names no game the table lacks (Guess G6)",
		function()
			local Modes = require("@shared/Modes") :: any
			for _, e in GameTable.LIST do
				for _, s in e.seats do
					local buttons = Modes[e.name] or {}
					t.expect(`{e.name} {s.mode} button: {tostring(table.find(buttons, s.mode) ~= nil)}`)
						.toBe(`{e.name} {s.mode} button: true`)
				end
			end
			for name in Modes do
				t.expect(`{name} in the table: {tostring(GameTable.entry(name) ~= nil)}`)
					.toBe(`{name} in the table: true`)
			end
		end
	)

	it("the table requires nothing, so a Lune deploy script loads it as @arcade/GameTable", function()
		local built = place.load()
		local node =
			built:GetService("ReplicatedStorage"):FindFirstChild("Arcade"):FindFirstChild("GameTable")
		t.expect(node ~= nil and (node :: any).ClassName).toBe("ModuleScript")
		t.expect(place.requireSpecs((node :: any).Source)).toEqual({})
	end)
end)
