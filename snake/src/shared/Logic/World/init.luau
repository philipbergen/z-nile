--!strict
-- Pure simulation rules for one Snake arena of N snakes.
-- Plain-data state owned by the server; time and randomness arrive as parameters.
local Maps = require("./Maps")
local Offer = require("@self/Offer")

local World = {}
World.Offer = Offer

export type Draw = Maps.Draw
export type Offer = Offer.Offer
export type OfferPhase = Offer.Phase
export type OfferMode = Offer.Mode
export type OfferEvent = Offer.StepEvent
export type OfferOverlay = Offer.Overlay
export type PayReport = Offer.PayReport
export type RankView = Offer.RankView
export type Trip = Offer.Trip
export type Heading = Maps.Heading
export type Tile = Maps.Tile
export type Turn = "Left" | "Right"
export type Phase = "play" | "clear" | "over"
export type SnakeState = "ready" | "alive" | "dying" | "over"

export type GoldenApple = {
	x: number,
	y: number,
	timer: number,
}

export type Snake = {
	id: number,
	body: { Tile },
	heading: Heading,
	turns: { Turn },
	grow: number,
	lives: number,
	score: number,
	state: SnakeState,
	timer: number,
	boosting: boolean,
	shedTimer: number,
}

export type World = {
	map: number,
	layout: Maps.Layout,
	snakes: { Snake },
	apples: { Tile },
	golden: GoldenApple?,
	goldenTimer: number,
	crumbs: { Tile },
	shared: boolean,
	phase: Phase,
	timer: number,
	untilStep: number,
	halfStep: boolean,
}

export type Event =
	{ kind: "map", map: number }
	| { kind: "placed", id: number, x: number, y: number, heading: Heading }
	| { kind: "go", id: number }
	| { kind: "ate", id: number, x: number, y: number }
	| { kind: "ateGolden", id: number, x: number, y: number }
	| { kind: "ateCrumb", id: number, x: number, y: number }
	| { kind: "goldenSpawned", x: number, y: number }
	| { kind: "goldenExpired", x: number, y: number }
	| { kind: "shed", id: number, x: number, y: number }
	| { kind: "crumbs", id: number, tiles: { Tile } }
	| { kind: "died", id: number, x: number, y: number }
	| { kind: "over", id: number }
	| { kind: "revived", id: number }
	| { kind: "cleared", map: number, ids: { number } }

World.TUNING = table.freeze({
	lives = 3,
	turnBuffer = 2,
	deathSeconds = 1.5,
	readySeconds = 2,
	clearSeconds = 2,
	appleGrow = 1,
	applePoints = 10,
	clearBonus = 100,
	boostMinLength = 4,
	boostShedSeconds = 0.5,
	goldenIntervalSeconds = 20,
	goldenLifeSeconds = 6,
	goldenGrow = 3,
	goldenPoints = 50,
	crumbGrow = 1,
	crumbPoints = 5,
})

local EPS = 1e-9

local function buildWallMask(layout: Maps.Layout): { boolean }
	local side = layout.side
	local walls = table.create(side * side, false)
	for _, w in layout.walls do
		if w.dir == "H" then
			local row = (w.y - 1) * side
			for i = 0, w.length - 1 do
				local x = w.x + i
				if x >= 1 and x <= side and w.y >= 1 and w.y <= side then
					walls[row + x] = true
				end
			end
		else
			for i = 0, w.length - 1 do
				local y = w.y + i
				if w.x >= 1 and w.x <= side and y >= 1 and y <= side then
					walls[(y - 1) * side + w.x] = true
				end
			end
		end
	end
	return walls
end

local function bodyAtSpawn(sp: Maps.Spawn): { Tile }
	local v = Maps.step(sp.heading)
	local body = table.create(Maps.TUNING.startLength)
	for i = 0, Maps.TUNING.startLength - 1 do
		body[i + 1] = { x = sp.x - v.x * i, y = sp.y - v.y * i }
	end
	return body
end

local function clearFoodUnderBody(w: World, body: { Tile })
	local golden = w.golden
	if golden ~= nil then
		for _, b in body do
			if b.x == golden.x and b.y == golden.y then
				w.golden = nil
				break
			end
		end
	end
	if #w.crumbs > 0 then
		local kept: { Tile } = {}
		for _, c in w.crumbs do
			local hit = false
			for _, b in body do
				if b.x == c.x and b.y == c.y then
					hit = true
					break
				end
			end
			if not hit then
				table.insert(kept, c)
			end
		end
		w.crumbs = kept
	end
end

local function placeSnake(w: World, s: Snake, sp: Maps.Spawn, events: { Event })
	s.body = bodyAtSpawn(sp)
	s.heading = sp.heading
	s.turns = {}
	s.grow = 0
	s.boosting = false
	s.shedTimer = World.TUNING.boostShedSeconds
	s.state = "ready"
	s.timer = World.TUNING.readySeconds
	clearFoodUnderBody(w, s.body)
	table.insert(events, { kind = "placed", id = s.id, x = sp.x, y = sp.y, heading = sp.heading })
end

local function buildFoodBlocked(w: World): { boolean }
	local side = w.layout.side
	local blocked = buildWallMask(w.layout)
	for _, s in w.snakes do
		if s.state == "ready" or s.state == "alive" then
			for _, b in s.body do
				if b.x >= 1 and b.x <= side and b.y >= 1 and b.y <= side then
					blocked[(b.y - 1) * side + b.x] = true
				end
			end
		end
	end
	for _, a in w.apples do
		if a.x >= 1 and a.x <= side and a.y >= 1 and a.y <= side then
			blocked[(a.y - 1) * side + a.x] = true
		end
	end
	local golden = w.golden
	if golden ~= nil then
		if golden.x >= 1 and golden.x <= side and golden.y >= 1 and golden.y <= side then
			blocked[(golden.y - 1) * side + golden.x] = true
		end
	end
	for _, c in w.crumbs do
		if c.x >= 1 and c.x <= side and c.y >= 1 and c.y <= side then
			blocked[(c.y - 1) * side + c.x] = true
		end
	end
	return blocked
end

local function pickFreeTile(side: number, blocked: { boolean }, free: number, draw: Draw): (Tile?, number)
	if free <= 0 then
		return nil, 0
	end
	local total = side * side
	local pick = draw(free)
	local seen = 0
	for i = 1, total do
		if not blocked[i] then
			seen += 1
			if seen == pick then
				blocked[i] = true
				local x = (i - 1) % side + 1
				local y = math.floor((i - 1) / side) + 1
				return { x = x, y = y }, free - 1
			end
		end
	end
	return nil, free
end

local function freeTile(w: World, draw: Draw): Tile?
	local side = w.layout.side
	local blocked = buildFoodBlocked(w)
	local total = side * side
	local free = 0
	for i = 1, total do
		if not blocked[i] then
			free += 1
		end
	end
	local tile = pickFreeTile(side, blocked, free, draw)
	return tile
end

local function topUpApples(w: World, draw: Draw)
	local target = #w.snakes + 1
	local need = target - #w.apples
	if need <= 0 then
		return
	end
	local side = w.layout.side
	local blocked = buildFoodBlocked(w)
	local total = side * side
	local free = 0
	for i = 1, total do
		if not blocked[i] then
			free += 1
		end
	end
	for _ = 1, need do
		local tile, nextFree = pickFreeTile(side, blocked, free, draw)
		if tile == nil then
			return
		end
		free = nextFree
		table.insert(w.apples, tile)
	end
end

function World.goal(w: World): number
	return Maps.goal(w.map)
end

function World.speed(w: World): number
	return Maps.speed(w.map)
end

function World.start(w: World, layout: Maps.Layout, draw: Draw): { Event }
	w.map = layout.map
	w.layout = layout
	w.apples = {}
	w.golden = nil
	w.goldenTimer = World.TUNING.goldenIntervalSeconds
	w.crumbs = {}
	w.phase = "play"
	w.timer = 0
	w.halfStep = true
	w.untilStep = 1 / (2 * Maps.speed(layout.map))
	local events: { Event } = { { kind = "map", map = layout.map } }
	for i, s in w.snakes do
		if s.state ~= "over" then
			placeSnake(w, s, layout.spawns[i], events)
		end
	end
	topUpApples(w, draw)
	return events
end

function World.new(players: number, draw: Draw): (World, { Event })
	local layout = Maps.roll(1, players, draw)
	local snakes: { Snake } = table.create(players)
	for i = 1, players do
		snakes[i] = {
			id = i,
			body = {},
			heading = layout.spawns[i].heading,
			turns = {},
			grow = 0,
			lives = World.TUNING.lives,
			score = 0,
			state = "ready",
			timer = 0,
			boosting = false,
			shedTimer = World.TUNING.boostShedSeconds,
		}
	end
	local w: World = {
		map = 1,
		layout = layout,
		snakes = snakes,
		apples = {},
		golden = nil,
		goldenTimer = World.TUNING.goldenIntervalSeconds,
		crumbs = {},
		shared = players > 1,
		phase = "play",
		timer = 0,
		untilStep = 1 / (2 * Maps.speed(1)),
		halfStep = true,
	}
	local events = World.start(w, layout, draw)
	return w, events
end

function World.boost(w: World, id: number, on: boolean): boolean
	if w.phase ~= "play" then
		return false
	end
	if type(on) ~= "boolean" then
		return false
	end
	local s = w.snakes[id]
	if s == nil or (s.state ~= "ready" and s.state ~= "alive") then
		return false
	end
	s.boosting = on
	return true
end

function World.turn(w: World, id: number, turn: Turn): boolean
	if w.phase ~= "play" then
		return false
	end
	if turn ~= "Left" and turn ~= "Right" then
		return false
	end
	local s = w.snakes[id]
	if s == nil or (s.state ~= "ready" and s.state ~= "alive") then
		return false
	end
	if #s.turns >= World.TUNING.turnBuffer then
		return false
	end
	table.insert(s.turns, turn)
	return true
end

local function bfs4(stride: number, seeds: { number }): { number }
	local size = stride * stride
	local dist = table.create(size, -1)
	local queue = table.create(#seeds)
	for _, idx in seeds do
		if dist[idx] == -1 then
			dist[idx] = 0
			table.insert(queue, idx)
		end
	end
	local head = 1
	while head <= #queue do
		local cur = queue[head]
		head += 1
		local d = dist[cur] + 1
		local zero = cur - 1
		local x = zero % stride
		local y = math.floor(zero / stride)
		if x > 0 and dist[cur - 1] == -1 then
			dist[cur - 1] = d
			table.insert(queue, cur - 1)
		end
		if x + 1 < stride and dist[cur + 1] == -1 then
			dist[cur + 1] = d
			table.insert(queue, cur + 1)
		end
		if y > 0 and dist[cur - stride] == -1 then
			dist[cur - stride] = d
			table.insert(queue, cur - stride)
		end
		if y + 1 < stride and dist[cur + stride] == -1 then
			dist[cur + stride] = d
			table.insert(queue, cur + stride)
		end
	end
	return dist
end

local function bfs8(stride: number, seeds: { number }): { number }
	local size = stride * stride
	local dist = table.create(size, -1)
	local queue = table.create(#seeds)
	for _, idx in seeds do
		if dist[idx] == -1 then
			dist[idx] = 0
			table.insert(queue, idx)
		end
	end
	local head = 1
	while head <= #queue do
		local cur = queue[head]
		head += 1
		local d = dist[cur] + 1
		local zero = cur - 1
		local x = zero % stride
		local y = math.floor(zero / stride)
		local y0 = if y > 0 then -1 else 0
		local y1 = if y + 1 < stride then 1 else 0
		local x0 = if x > 0 then -1 else 0
		local x1 = if x + 1 < stride then 1 else 0
		for dy = y0, y1 do
			local rowOff = cur + dy * stride
			for dx = x0, x1 do
				if dx ~= 0 or dy ~= 0 then
					local nb = rowOff + dx
					if dist[nb] == -1 then
						dist[nb] = d
						table.insert(queue, nb)
					end
				end
			end
		end
	end
	return dist
end

function World.safest(w: World, id: number): Maps.Spawn?
	local side = w.layout.side
	if side < Maps.TUNING.startLength + Maps.TUNING.clearAhead then
		return nil
	end
	local stride = side + 2
	local walls = buildWallMask(w.layout)
	local blocked = table.clone(walls)
	local apples = table.create(side * side, false)
	local headSeeds = {}
	for _, s in w.snakes do
		if s.id ~= id and (s.state == "ready" or s.state == "alive") then
			for _, b in s.body do
				if b.x >= 1 and b.x <= side and b.y >= 1 and b.y <= side then
					blocked[(b.y - 1) * side + b.x] = true
				end
			end
			if #s.body > 0 then
				local h = s.body[1]
				if h.x >= 0 and h.x <= side + 1 and h.y >= 0 and h.y <= side + 1 then
					table.insert(headSeeds, h.y * stride + h.x + 1)
				end
			end
		end
	end
	for _, a in w.apples do
		if a.x >= 1 and a.x <= side and a.y >= 1 and a.y <= side then
			apples[(a.y - 1) * side + a.x] = true
		end
	end
	local wallSeeds = {}
	for x = 0, side + 1 do
		table.insert(wallSeeds, x + 1)
		table.insert(wallSeeds, (side + 1) * stride + x + 1)
	end
	for y = 1, side do
		table.insert(wallSeeds, y * stride + 1)
		table.insert(wallSeeds, y * stride + side + 2)
	end
	for y = 1, side do
		local row = (y - 1) * side
		local gRow = y * stride
		for x = 1, side do
			if walls[row + x] then
				table.insert(wallSeeds, gRow + x + 1)
			end
		end
	end
	local hasOtherHead = #headSeeds > 0
	local headDist = if hasOtherHead then bfs4(stride, headSeeds) else nil
	local wallDist = bfs8(stride, wallSeeds)
	local startLen = Maps.TUNING.startLength
	local clearAhead = Maps.TUNING.clearAhead
	local stepX = { 0, 1, 0, -1 }
	local stepY = { -1, 0, 1, 0 }
	local headings: { Heading } = Maps.HEADINGS
	local bestHead = -1
	local bestClear = -1
	local best: Maps.Spawn? = nil
	for y = 1, side do
		local row = (y - 1) * side
		local gRow = y * stride
		for x = 1, side do
			local cell = row + x
			if not blocked[cell] and not apples[cell] then
				local hd = if headDist ~= nil then headDist[gRow + x + 1] else 0
				if hd >= bestHead then
					local cd = wallDist[gRow + x + 1]
					if hd > bestHead or cd > bestClear then
						for hi = 1, 4 do
							local vx = stepX[hi]
							local vy = stepY[hi]
							local ok = true
							for i = 1, startLen - 1 do
								local bx = x - vx * i
								local by = y - vy * i
								if bx < 1 or bx > side or by < 1 or by > side then
									ok = false
									break
								end
								local bi = (by - 1) * side + bx
								if blocked[bi] or apples[bi] then
									ok = false
									break
								end
							end
							if ok then
								for i = 1, clearAhead do
									local ax = x + vx * i
									local ay = y + vy * i
									if ax < 1 or ax > side or ay < 1 or ay > side then
										ok = false
										break
									end
									if blocked[(ay - 1) * side + ax] then
										ok = false
										break
									end
								end
							end
							if ok then
								bestHead = hd
								bestClear = cd
								best = { x = x, y = y, heading = headings[hi] }
								break
							end
						end
					end
				end
			end
		end
	end
	return best
end

local function dropCrumbIfFree(w: World, tile: Tile)
	local side = w.layout.side
	if tile.x < 1 or tile.x > side or tile.y < 1 or tile.y > side then
		return
	end
	local blocked = buildFoodBlocked(w)
	if not blocked[(tile.y - 1) * side + tile.x] then
		table.insert(w.crumbs, { x = tile.x, y = tile.y })
	end
end

local function doStep(w: World, draw: Draw, events: { Event }, isHalfStep: boolean)
	if isHalfStep then
		local anyBoosting = false
		for _, s in w.snakes do
			if s.state == "alive" and s.boosting then
				anyBoosting = true
				break
			end
		end
		if not anyBoosting then
			return
		end
	end

	local side = w.layout.side
	local walls = buildWallMask(w.layout)
	local appleIdx: { [number]: number } = {}
	for i, a in w.apples do
		if a.x >= 1 and a.x <= side and a.y >= 1 and a.y <= side then
			appleIdx[(a.y - 1) * side + a.x] = i
		end
	end
	local crumbIdx: { [number]: number } = {}
	for i, c in w.crumbs do
		if c.x >= 1 and c.x <= side and c.y >= 1 and c.y <= side then
			crumbIdx[(c.y - 1) * side + c.x] = i
		end
	end
	local goldenPos: number? = nil
	if w.golden ~= nil then
		local gx, gy = w.golden.x, w.golden.y
		if gx >= 1 and gx <= side and gy >= 1 and gy <= side then
			goldenPos = (gy - 1) * side + gx
		end
	end

	local moving: { [number]: boolean } = {}
	local newBodies: { [number]: { Tile } } = {}
	local newGrows: { [number]: number } = {}
	local ateAppleTile: { [number]: Tile } = {}
	local ateApplePos: { [number]: number } = {}
	local ateGoldenTile: { [number]: Tile } = {}
	local ateCrumbTile: { [number]: Tile } = {}
	local ateCrumbPos: { [number]: number } = {}
	local counts = table.create(side * side, 0)

	for _, s in w.snakes do
		local isMoving = s.state == "alive" and (not isHalfStep or s.boosting)
		if s.state == "ready" or (s.state == "alive" and not isMoving) then
			for _, b in s.body do
				if b.x >= 1 and b.x <= side and b.y >= 1 and b.y <= side then
					local idx = (b.y - 1) * side + b.x
					counts[idx] += 1
				end
			end
		elseif isMoving then
			moving[s.id] = true
			if #s.turns > 0 then
				local turn = s.turns[1]
				table.remove(s.turns, 1)
				s.heading = Maps.turn(s.heading, if turn == "Left" then "Left" else "Right")
			end
			local v = Maps.step(s.heading)
			local head = { x = s.body[1].x + v.x, y = s.body[1].y + v.y }
			local g = s.grow
			if head.x >= 1 and head.x <= side and head.y >= 1 and head.y <= side then
				local idx = (head.y - 1) * side + head.x
				if appleIdx[idx] ~= nil then
					g += World.TUNING.appleGrow
					ateAppleTile[s.id] = head
					ateApplePos[s.id] = idx
				elseif goldenPos ~= nil and idx == goldenPos then
					g += World.TUNING.goldenGrow
					ateGoldenTile[s.id] = head
				elseif crumbIdx[idx] ~= nil then
					g += World.TUNING.crumbGrow
					ateCrumbTile[s.id] = head
					ateCrumbPos[s.id] = idx
				end
			end
			local keep = if g > 0 then #s.body else #s.body - 1
			if g > 0 then
				g -= 1
			end
			local nb: { Tile } = table.create(keep + 1)
			nb[1] = head
			for i = 1, keep do
				nb[i + 1] = s.body[i]
			end
			newBodies[s.id] = nb
			newGrows[s.id] = g
			for _, b in nb do
				if b.x >= 1 and b.x <= side and b.y >= 1 and b.y <= side then
					local idx = (b.y - 1) * side + b.x
					counts[idx] += 1
				end
			end
		end
	end

	local dead: { [number]: boolean } = {}
	for _, s in w.snakes do
		if moving[s.id] then
			local h = newBodies[s.id][1]
			if h.x < 1 or h.x > side or h.y < 1 or h.y > side then
				dead[s.id] = true
			else
				local idx = (h.y - 1) * side + h.x
				if walls[idx] or counts[idx] >= 2 then
					dead[s.id] = true
				end
			end
		end
	end

	local eatenApples: { [number]: boolean } = {}
	local eatenCrumbs: { [number]: boolean } = {}
	local anyAteApple = false
	local anyAteCrumb = false
	local deadList: { Snake } = {}
	for _, s in w.snakes do
		if dead[s.id] then
			local h = newBodies[s.id][1]
			s.lives -= 1
			s.turns = {}
			s.grow = 0
			s.boosting = false
			s.shedTimer = World.TUNING.boostShedSeconds
			table.insert(events, { kind = "died", id = s.id, x = h.x, y = h.y })
			if s.lives <= 0 then
				s.lives = 0
				s.state = "over"
				s.timer = 0
				table.insert(events, { kind = "over", id = s.id })
			else
				s.state = "dying"
				s.timer = World.TUNING.deathSeconds
			end
			table.insert(deadList, s)
		elseif moving[s.id] then
			s.body = newBodies[s.id]
			s.grow = newGrows[s.id]
			local a = ateAppleTile[s.id]
			if a ~= nil then
				s.score += World.TUNING.applePoints * w.map
				eatenApples[appleIdx[ateApplePos[s.id]]] = true
				anyAteApple = true
				table.insert(events, { kind = "ate", id = s.id, x = a.x, y = a.y })
			end
			local ga = ateGoldenTile[s.id]
			if ga ~= nil then
				s.score += World.TUNING.goldenPoints * w.map
				w.golden = nil
				table.insert(events, { kind = "ateGolden", id = s.id, x = ga.x, y = ga.y })
			end
			local cr = ateCrumbTile[s.id]
			if cr ~= nil then
				s.score += World.TUNING.crumbPoints
				eatenCrumbs[crumbIdx[ateCrumbPos[s.id]]] = true
				anyAteCrumb = true
				table.insert(events, { kind = "ateCrumb", id = s.id, x = cr.x, y = cr.y })
			end
		end
	end

	if anyAteApple then
		local kept: { Tile } = {}
		for i, a in w.apples do
			if not eatenApples[i] then
				table.insert(kept, a)
			end
		end
		w.apples = kept
	end
	if anyAteCrumb then
		local kept: { Tile } = {}
		for i, c in w.crumbs do
			if not eatenCrumbs[i] then
				table.insert(kept, c)
			end
		end
		w.crumbs = kept
	end

	if w.shared and #deadList > 0 then
		local occupied = buildFoodBlocked(w)
		for _, s in deadList do
			local dropped: { Tile } = {}
			for i = 1, #s.body, 2 do
				local b = s.body[i]
				if b.x >= 1 and b.x <= side and b.y >= 1 and b.y <= side then
					local idx = (b.y - 1) * side + b.x
					if not occupied[idx] then
						occupied[idx] = true
						local tile = { x = b.x, y = b.y }
						table.insert(w.crumbs, tile)
						table.insert(dropped, tile)
					end
				end
			end
			if #dropped > 0 then
				table.insert(events, { kind = "crumbs", id = s.id, tiles = dropped })
			end
		end
	end

	if anyAteApple then
		topUpApples(w, draw)
	end

	local clearedIds: { number } = {}
	local goal = Maps.goal(w.map)
	for _, s in w.snakes do
		if s.state == "alive" and #s.body >= goal then
			s.score += World.TUNING.clearBonus * w.map
			table.insert(clearedIds, s.id)
		end
	end
	if #clearedIds > 0 then
		w.phase = "clear"
		w.timer = World.TUNING.clearSeconds
		table.insert(events, { kind = "cleared", map = w.map, ids = clearedIds })
	end
end

function World.revive(w: World, id: number, _draw: Draw): (boolean, { Event })
	local s = w.snakes[id]
	if s == nil or s.state ~= "over" then
		return false, {}
	end
	s.lives = World.TUNING.lives
	s.turns = {}
	s.grow = 0
	s.boosting = false
	s.shedTimer = World.TUNING.boostShedSeconds
	if w.phase == "over" then
		w.phase = "play"
	end
	local events: { Event } = { { kind = "revived", id = id } }
	if w.phase == "clear" then
		s.state = "dying"
		s.timer = 0
		return true, events
	end
	local sp = World.safest(w, id)
	if sp == nil then
		s.state = "dying"
		s.timer = 0
		return true, events
	end
	placeSnake(w, s, sp, events)
	return true, events
end

function World.advance(w: World, dt: number, draw: Draw): { Event }
	local events: { Event } = {}
	if dt <= 0 or w.phase == "over" then
		return events
	end
	local left = dt
	while left > EPS and (w.phase :: Phase) ~= "over" do
		if w.phase == "clear" then
			local slice = if w.timer < left then w.timer else left
			left -= slice
			w.timer -= slice
			if w.timer <= EPS then
				w.timer = 0
				local layout = Maps.roll(w.map + 1, #w.snakes, draw)
				for _, e in World.start(w, layout, draw) do
					table.insert(events, e)
				end
			end
		else
			local nextEvent = w.untilStep
			if w.goldenTimer > EPS and w.goldenTimer < nextEvent then
				nextEvent = w.goldenTimer
			end
			local golden = w.golden
			if golden ~= nil and golden.timer > EPS and golden.timer < nextEvent then
				nextEvent = golden.timer
			end
			for _, s in w.snakes do
				if (s.state == "ready" or s.state == "dying") and s.timer > EPS and s.timer < nextEvent then
					nextEvent = s.timer
				end
				if
					s.state == "alive"
					and s.boosting
					and #s.body > World.TUNING.boostMinLength
					and s.shedTimer > EPS
					and s.shedTimer < nextEvent
				then
					nextEvent = s.shedTimer
				end
			end
			if nextEvent < 0 then
				nextEvent = 0
			end
			local slice = if nextEvent < left then nextEvent else left
			left -= slice
			w.untilStep -= slice
			if w.goldenTimer > 0 then
				w.goldenTimer -= slice
			end
			if golden ~= nil and golden.timer > 0 then
				golden.timer -= slice
			end
			local ended: { [number]: boolean } = {}
			for _, s in w.snakes do
				if (s.state == "ready" or s.state == "dying") and s.timer > 0 then
					s.timer -= slice
					if s.timer <= EPS then
						s.timer = 0
						ended[s.id] = true
					end
				end
				if
					s.state == "alive"
					and s.boosting
					and #s.body > World.TUNING.boostMinLength
					and s.shedTimer > 0
				then
					s.shedTimer -= slice
				end
			end
			local stepDue = w.untilStep <= EPS
			for _, s in w.snakes do
				if s.state == "dying" and s.timer <= EPS and (ended[s.id] or stepDue) then
					local sp = World.safest(w, s.id)
					if sp ~= nil then
						placeSnake(w, s, sp, events)
					end
				elseif s.state == "ready" and s.timer <= EPS then
					s.state = "alive"
					s.timer = 0
					table.insert(events, { kind = "go", id = s.id })
				end
			end
			for _, s in w.snakes do
				if
					s.state == "alive"
					and s.boosting
					and #s.body > World.TUNING.boostMinLength
					and s.shedTimer <= EPS
				then
					local tail = table.remove(s.body)
					s.shedTimer = math.max(0, s.shedTimer) + World.TUNING.boostShedSeconds
					if tail ~= nil then
						dropCrumbIfFree(w, tail)
						table.insert(events, { kind = "shed", id = s.id, x = tail.x, y = tail.y })
					end
				end
			end
			local curGolden = w.golden
			if curGolden ~= nil and curGolden.timer <= EPS then
				local gx, gy = curGolden.x, curGolden.y
				w.golden = nil
				table.insert(events, { kind = "goldenExpired", x = gx, y = gy })
			end
			if w.goldenTimer <= EPS then
				w.goldenTimer = math.max(0, w.goldenTimer) + World.TUNING.goldenIntervalSeconds
				local tile = freeTile(w, draw)
				if tile ~= nil then
					w.golden = { x = tile.x, y = tile.y, timer = World.TUNING.goldenLifeSeconds }
					table.insert(events, { kind = "goldenSpawned", x = tile.x, y = tile.y })
				end
			end
			if stepDue then
				local wasHalf = w.halfStep
				w.halfStep = not wasHalf
				w.untilStep += 1 / (2 * Maps.speed(w.map))
				doStep(w, draw, events, wasHalf)
			end
			local allOver = true
			for _, s in w.snakes do
				if s.state ~= "over" then
					allOver = false
					break
				end
			end
			if allOver then
				w.phase = "over"
			end
		end
	end
	return events
end

return World
