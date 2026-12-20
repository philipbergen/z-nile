--!strict
-- Pure arena and map-generation rules for Snake.
-- Coordinates: x grows east, y grows south; playable tiles are 1..side on both axes.
local Maps = {}

export type Draw = (n: number) -> number -- whole number in 1..n
export type Heading = "N" | "E" | "S" | "W"
export type Dir = "H" | "V"
export type Tile = { x: number, y: number }
export type Wall = { x: number, y: number, dir: Dir, length: number } -- `length` tiles east (H) or south (V)
export type Spawn = { x: number, y: number, heading: Heading } -- head tile; body trails behind it
export type Layout = { map: number, side: number, walls: { Wall }, spawns: { Spawn } }

Maps.TUNING = table.freeze({
	baseArea = 400,
	areaPerPlayer = 250,
	speedStart = 4,
	speedStep = 0.25,
	speedCap = 7,
	goalBase = 10,
	goalStep = 2,
	startLength = 4,
	clearAhead = 3,
	wallMin = 3,
	wallMaxFloor = 4,
	middleReach = 2,
	wallTries = 100,
	grow = 2,
})

local HEADINGS: { Heading } = { "N", "E", "S", "W" }
Maps.HEADINGS = table.freeze(HEADINGS)

local STEP: { [Heading]: Tile } = {
	N = { x = 0, y = -1 },
	E = { x = 1, y = 0 },
	S = { x = 0, y = 1 },
	W = { x = -1, y = 0 },
}

local LEFT: { [Heading]: Heading } = { N = "W", W = "S", S = "E", E = "N" }
local RIGHT: { [Heading]: Heading } = { N = "E", E = "S", S = "W", W = "N" }

local function requirePosInt(fn: string, n: number)
	if type(n) ~= "number" or n < 1 or n ~= math.floor(n) then
		error(`Maps.{fn}: expected a whole number of at least 1, got {n}`, 3)
	end
end

function Maps.step(h: Heading): Tile
	local v = STEP[h]
	return { x = v.x, y = v.y }
end

function Maps.turn(h: Heading, side: "Left" | "Right"): Heading
	return if side == "Left" then LEFT[h] else RIGHT[h]
end

function Maps.side(players: number): number
	requirePosInt("side", players)
	return math.ceil(math.sqrt(Maps.TUNING.baseArea + Maps.TUNING.areaPerPlayer * (players - 1)))
end

function Maps.speed(map: number): number
	requirePosInt("speed", map)
	return math.min(Maps.TUNING.speedCap, Maps.TUNING.speedStart + Maps.TUNING.speedStep * (map - 1))
end

function Maps.goal(map: number): number
	requirePosInt("goal", map)
	return Maps.TUNING.goalBase + Maps.TUNING.goalStep * map
end

function Maps.wallCount(map: number): number
	requirePosInt("wallCount", map)
	return map - 1
end

function Maps.wallMax(side: number): number
	return math.max(Maps.TUNING.wallMaxFloor, math.floor(side / 3))
end

function Maps.wallTiles(w: Wall): { Tile }
	local out = table.create(w.length)
	if w.dir == "H" then
		for i = 0, w.length - 1 do
			out[i + 1] = { x = w.x + i, y = w.y }
		end
	else
		for i = 0, w.length - 1 do
			out[i + 1] = { x = w.x, y = w.y + i }
		end
	end
	return out
end

function Maps.spawnTiles(s: Spawn): { Tile }
	local v = STEP[s.heading]
	local out = table.create(Maps.TUNING.startLength + Maps.TUNING.clearAhead)
	local k = 0
	for i = 0, Maps.TUNING.startLength - 1 do
		k += 1
		out[k] = { x = s.x - v.x * i, y = s.y - v.y * i }
	end
	for i = 1, Maps.TUNING.clearAhead do
		k += 1
		out[k] = { x = s.x + v.x * i, y = s.y + v.y * i }
	end
	return out
end

function Maps.spawns(side: number, players: number): { Spawn }
	requirePosInt("spawns", players)
	local cols = math.ceil(math.sqrt(players))
	local rows = math.ceil(players / cols)
	local out = table.create(players)
	for i = 1, players do
		local col = (i - 1) % cols
		local row = math.floor((i - 1) / cols)
		local x0 = math.floor(col * side / cols) + 1
		local y0 = math.floor(row * side / rows) + 1
		local y1 = math.floor((row + 1) * side / rows)
		out[i] = {
			x = x0 + Maps.TUNING.startLength - 1,
			y = math.floor((y0 + y1) / 2),
			heading = "E" :: Heading,
		}
	end
	return out
end

function Maps.nearMiddle(w: Wall, side: number): boolean
	local c = (side + 1) / 2
	local mx = if w.dir == "H" then w.x + (w.length - 1) / 2 else w.x
	local my = if w.dir == "V" then w.y + (w.length - 1) / 2 else w.y
	return math.abs(mx - c) <= Maps.TUNING.middleReach and math.abs(my - c) <= Maps.TUNING.middleReach
end

local function markAround(blocked: { boolean }, side: number, x: number, y: number)
	local x0 = math.max(1, x - 1)
	local x1 = math.min(side, x + 1)
	local y0 = math.max(1, y - 1)
	local y1 = math.min(side, y + 1)
	for py = y0, y1 do
		local row = (py - 1) * side
		for px = x0, x1 do
			blocked[row + px] = true
		end
	end
end

local function wallFits(
	blocked: { boolean },
	side: number,
	x: number,
	y: number,
	dir: Dir,
	len: number
): boolean
	if x < 2 or y < 2 then
		return false
	end
	if dir == "H" then
		if x + len - 1 > side - 1 or y > side - 1 then
			return false
		end
		local row = (y - 1) * side
		for i = 0, len - 1 do
			if blocked[row + x + i] then
				return false
			end
		end
	else
		if x > side - 1 or y + len - 1 > side - 1 then
			return false
		end
		for i = 0, len - 1 do
			if blocked[(y + i - 1) * side + x] then
				return false
			end
		end
	end
	return true
end

local function markWall(blocked: { boolean }, side: number, w: Wall)
	if w.dir == "H" then
		for i = 0, w.length - 1 do
			markAround(blocked, side, w.x + i, w.y)
		end
	else
		for i = 0, w.length - 1 do
			markAround(blocked, side, w.x, w.y + i)
		end
	end
end

local function rollCandidate(map: number, side: number, draw: Draw): Wall?
	local dir: Dir = if draw(2) == 1 then "H" else "V"
	local minLen = Maps.TUNING.wallMin
	local maxLen = Maps.wallMax(side)
	local len = minLen - 1 + draw(maxLen - minLen + 1)
	if map == 2 then
		local c = (side + 1) / 2
		local reach = Maps.TUNING.middleReach
		local xLo, xHi, yLo, yHi
		if dir == "H" then
			local half = (len - 1) / 2
			xLo = math.max(2, math.ceil(c - reach - half))
			xHi = math.min(side - len, math.floor(c + reach - half))
			yLo = math.max(2, math.ceil(c - reach))
			yHi = math.min(side - 1, math.floor(c + reach))
		else
			local half = (len - 1) / 2
			xLo = math.max(2, math.ceil(c - reach))
			xHi = math.min(side - 1, math.floor(c + reach))
			yLo = math.max(2, math.ceil(c - reach - half))
			yHi = math.min(side - len, math.floor(c + reach - half))
		end
		if xLo > xHi or yLo > yHi then
			return nil
		end
		return {
			x = xLo - 1 + draw(xHi - xLo + 1),
			y = yLo - 1 + draw(yHi - yLo + 1),
			dir = dir,
			length = len,
		}
	end
	local span = side - 2
	if dir == "H" then
		local xSpan = side - len - 1
		if xSpan < 1 or span < 1 then
			return nil
		end
		return { x = 1 + draw(xSpan), y = 1 + draw(span), dir = dir, length = len }
	else
		local ySpan = side - len - 1
		if span < 1 or ySpan < 1 then
			return nil
		end
		return { x = 1 + draw(span), y = 1 + draw(ySpan), dir = dir, length = len }
	end
end

local function scanFit(blocked: { boolean }, map: number, side: number): Wall?
	local len = Maps.TUNING.wallMin
	for di = 1, 2 do
		local d: Dir = if di == 1 then "H" else "V"
		for y = 2, side - 1 do
			for x = 2, side - 1 do
				if wallFits(blocked, side, x, y, d, len) then
					local w: Wall = { x = x, y = y, dir = d, length = len }
					if map ~= 2 or Maps.nearMiddle(w, side) then
						return w
					end
				end
			end
		end
	end
	return nil
end

function Maps.roll(map: number, players: number, draw: Draw): Layout
	requirePosInt("roll", map)
	requirePosInt("roll", players)
	local side = Maps.side(players)
	local need = Maps.wallCount(map)
	while true do
		local spawns = Maps.spawns(side, players)
		local blocked = table.create(side * side, false)
		for _, s in spawns do
			for _, st in Maps.spawnTiles(s) do
				markAround(blocked, side, st.x, st.y)
			end
		end
		local walls: { Wall } = table.create(need)
		local ok = true
		for _ = 1, need do
			local placed: Wall? = nil
			for _ = 1, Maps.TUNING.wallTries do
				local cand = rollCandidate(map, side, draw)
				if
					cand ~= nil
					and wallFits(blocked, side, cand.x, cand.y, cand.dir, cand.length)
					and (map ~= 2 or Maps.nearMiddle(cand, side))
				then
					placed = cand
					break
				end
			end
			if placed == nil then
				placed = scanFit(blocked, map, side)
			end
			if placed == nil then
				ok = false
				break
			end
			table.insert(walls, placed)
			markWall(blocked, side, placed)
		end
		if ok then
			return { map = map, side = side, walls = walls, spawns = spawns }
		end
		side += Maps.TUNING.grow
	end
end

return Maps
