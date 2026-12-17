--!strict
-- GameTable (f0550): the one editable table mapping every game (Catalog title) to its place and server mode caps.
-- Outside Logic and requires nothing, so every place, the portal's adapters and Lune deploy scripts load it directly.
export type Mode = "solo" | "pair" | "arena"
export type Seat = { mode: Mode, cap: number }
export type Entry = { name: string, place: string, seats: { Seat } }

local function seat(mode: Mode, cap: number): Seat
	return table.freeze({ mode = mode, cap = cap })
end

local function makeEntry(name: string, place: string, seats: { Seat }): Entry
	return table.freeze({
		name = name,
		place = place,
		seats = table.freeze(seats),
	})
end

local MODES: { Mode } = table.freeze({ "solo", "pair", "arena" } :: { Mode })

local LIST: { Entry } = table.freeze({
	makeEntry("pickman", "Games", { seat("solo", 8) }),
	makeEntry("snake", "Games", { seat("solo", 8), seat("arena", 24) }),
	makeEntry("invaders", "Games", { seat("solo", 8), seat("pair", 2) }),
	makeEntry("asteroids", "Games", { seat("solo", 8), seat("pair", 2) }),
})

local byName: { [string]: Entry } = {}
for _, e in LIST do
	byName[e.name] = e
end

local GameTable = {}
GameTable.MODES = MODES
GameTable.LIST = LIST

function GameTable.entry(name: any): Entry?
	if type(name) ~= "string" then
		return nil
	end
	return byName[name]
end

function GameTable.cap(name: any, mode: any): number?
	if type(mode) ~= "string" then
		return nil
	end
	local e = GameTable.entry(name)
	if e == nil then
		return nil
	end
	for _, s in e.seats do
		if s.mode == mode then
			return s.cap
		end
	end
	return nil
end

return table.freeze(GameTable)
