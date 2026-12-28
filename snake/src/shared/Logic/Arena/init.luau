--!strict
-- Pure shared N-player Snake arena state around one World (f0212).
-- Manages slot allocation/compaction, mid-map joins, map-clear winner bonus/banner,
-- top-3 lengths, per-player intent validation/rate limiting, and compact flat-packed snapshots.
local Maps = require("./Maps")
local World = require("./World")

local Arena = {}

export type Winner = { id: number, name: string, map: number }
export type TopEntry = { id: number, name: string, length: number }
export type HudData = { winnerBanner: string, top3: { TopEntry } }
export type Event =
	World.Event
	| { kind: "joined", playerId: string, id: number, name: string }
	| { kind: "left", playerId: string, id: number }

export type CompactSnapshot = {
	q: number, -- seq
	m: number, -- map
	p: World.Phase,
	t: number, -- timer rounded to 0.01 s
	a: { number }, -- flat [x1, y1, ...] apples
	gld: { number }?, -- optional [x, y, timer] golden apple
	c: { number }, -- flat [x1, y1, ...] crumbs
	s: { { any } }, -- { id, flatBody, heading, lives, score, stateCode, boostCode }
	w: string?, -- winnerBanner ("" when none)
	t3: { TopEntry }, -- top 3 lengths
	d: number?, -- static: side
	g: number?, -- static: goal
	wl: { number }?, -- static: flat [x, y, dirCode(0=H,1=V), length, ...]
	n: { [number]: string }?, -- static: snake id -> display name
}

export type PendingJoin = { playerId: string, name: string }

export type Arena = {
	world: World.World?,
	slots: { [string]: number },
	names: { [number]: string },
	departed: { [number]: boolean },
	pendingJoins: { PendingJoin },
	lastIntentAt: { [string]: number },
	winner: Winner?,
	started: boolean,
	seq: number,
	mapSeq: number,
	rosterSeq: number,
}

Arena.CAP = 24
Arena.WIN_BONUS = 250
Arena.MAX_DT = 0.1
Arena.INTENT_MIN_GAP = 0.02
Arena.SNAPSHOT_RATE = 10

local EPS = 1e-9

local STATE_CODE: { [World.SnakeState]: number } = {
	ready = 0,
	alive = 1,
	dying = 2,
	over = 3,
}

local function round2(n: number): number
	return math.floor(n * 100 + 0.5) / 100
end

local function clearFoodUnderBody(w: World.World, body: { Maps.Tile })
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
		local kept: { Maps.Tile } = {}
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

local function makeBodyAt(sp: Maps.Spawn): { Maps.Tile }
	local v = Maps.step(sp.heading)
	local body: { Maps.Tile } = table.create(Maps.TUNING.startLength)
	for i = 0, Maps.TUNING.startLength - 1 do
		body[i + 1] = { x = sp.x - v.x * i, y = sp.y - v.y * i }
	end
	return body
end

local function makeFreshSnake(id: number, heading: Maps.Heading): World.Snake
	return {
		id = id,
		body = {},
		heading = heading,
		turns = {},
		grow = 0,
		lives = World.TUNING.lives,
		score = 0,
		state = "ready",
		timer = World.TUNING.readySeconds,
		boosting = false,
		shedTimer = World.TUNING.boostShedSeconds,
	}
end

local function lowestDeparted(departed: { [number]: boolean }): number?
	local best: number? = nil
	for id, isDep in departed do
		if isDep and (best == nil or id < best) then
			best = id
		end
	end
	return best
end

local function isPending(a: Arena, playerId: string): number?
	for i, pj in a.pendingJoins do
		if pj.playerId == playerId then
			return i
		end
	end
	return nil
end

local function placeMidMap(a: Arena, w: World.World, playerId: string, name: string): (boolean, number?)
	local reused = lowestDeparted(a.departed)
	local slotId = if reused ~= nil then reused else #w.snakes + 1
	local sp = World.safest(w, slotId)
	if sp == nil then
		return false, nil
	end
	local body = makeBodyAt(sp)
	local snake: World.Snake = {
		id = slotId,
		body = body,
		heading = sp.heading,
		turns = {},
		grow = 0,
		lives = World.TUNING.lives,
		score = 0,
		state = "ready",
		timer = World.TUNING.readySeconds,
		boosting = false,
		shedTimer = World.TUNING.boostShedSeconds,
	}
	w.snakes[slotId] = snake
	clearFoodUnderBody(w, body)
	if reused ~= nil then
		a.departed[reused] = nil
	end
	a.slots[playerId] = slotId
	a.names[slotId] = name
	a.rosterSeq += 1
	return true, slotId
end

local function shuffleSpawns(spawns: { Maps.Spawn }, draw: Maps.Draw)
	for i = #spawns, 2, -1 do
		local j = draw(i)
		spawns[i], spawns[j] = spawns[j], spawns[i]
	end
end

local function resetIdle(a: Arena)
	a.world = nil
	a.slots = {}
	a.names = {}
	a.departed = {}
	a.pendingJoins = {}
	a.lastIntentAt = {}
	a.winner = nil
	a.started = false
end

local function startNextMap(a: Arena, w: World.World, draw: Maps.Draw, events: { Event })
	-- Collect active seated players (ordered by previous slot id for determinism)
	local seated: { { playerId: string, oldId: number, snake: World.Snake, name: string } } = {}
	for playerId, oldId in a.slots do
		local s = w.snakes[oldId]
		if s ~= nil and not a.departed[oldId] then
			table.insert(seated, {
				playerId = playerId,
				oldId = oldId,
				snake = s,
				name = a.names[oldId] or "",
			})
		end
	end
	table.sort(seated, function(x, y)
		return x.oldId < y.oldId
	end)

	local pending = a.pendingJoins
	a.pendingJoins = {}
	local activeCount = #seated + #pending
	if activeCount == 0 then
		resetIdle(a)
		return
	end

	local newSnakes: { World.Snake } = table.create(activeCount)
	local newSlots: { [string]: number } = {}
	local newNames: { [number]: string } = {}
	for i, rec in seated do
		local s = rec.snake
		s.id = i
		newSnakes[i] = s
		newSlots[rec.playerId] = i
		newNames[i] = rec.name
	end
	for i, pj in pending do
		local id = #seated + i
		local s = makeFreshSnake(id, "E")
		newSnakes[id] = s
		newSlots[pj.playerId] = id
		newNames[id] = pj.name
	end

	local layout = Maps.roll(w.map + 1, activeCount, draw)
	shuffleSpawns(layout.spawns, draw)

	w.snakes = newSnakes
	a.slots = newSlots
	a.names = newNames
	a.departed = {}
	a.winner = nil

	for _, e in World.start(w, layout, draw) do
		table.insert(events, e)
	end
	w.shared = true
	a.mapSeq += 1
	a.rosterSeq += 1
end

local function retryPendingJoins(a: Arena, w: World.World, events: { Event })
	if #a.pendingJoins == 0 or w.phase ~= "play" then
		return
	end
	local kept: { PendingJoin } = {}
	for _, pj in a.pendingJoins do
		local placed, slotId = placeMidMap(a, w, pj.playerId, pj.name)
		if placed and slotId ~= nil then
			table.insert(events, { kind = "joined", playerId = pj.playerId, id = slotId, name = pj.name })
		else
			table.insert(kept, pj)
		end
	end
	a.pendingJoins = kept
end

function Arena.new(): Arena
	return {
		world = nil,
		slots = {},
		names = {},
		departed = {},
		pendingJoins = {},
		lastIntentAt = {},
		winner = nil,
		started = false,
		seq = 0,
		mapSeq = 0,
		rosterSeq = 0,
	}
end

function Arena.count(a: Arena): number
	local n = #a.pendingJoins
	for _ in a.slots do
		n += 1
	end
	return n
end

function Arena.join(a: Arena, playerId: string, name: string, draw: Maps.Draw): (boolean, string?)
	if a.slots[playerId] ~= nil or isPending(a, playerId) ~= nil then
		return false, "already joined"
	end
	if Arena.count(a) >= Arena.CAP then
		return false, "full"
	end

	local w = a.world
	if w == nil then
		local nw = World.new(1, draw)
		nw.shared = true
		a.world = nw
		a.slots[playerId] = 1
		a.names[1] = name
		a.departed = {}
		a.pendingJoins = {}
		a.winner = nil
		a.started = false
		a.mapSeq += 1
		a.rosterSeq += 1
		return true, nil
	end

	if not a.started and w.map == 1 and w.phase == "play" and lowestDeparted(a.departed) == nil then
		local id = #w.snakes + 1
		table.insert(w.snakes, makeFreshSnake(id, "E"))
		a.slots[playerId] = id
		a.names[id] = name
		local layout = Maps.roll(1, #w.snakes, draw)
		World.start(w, layout, draw)
		w.shared = true
		a.mapSeq += 1
		a.rosterSeq += 1
		return true, nil
	end

	if w.phase == "clear" then
		table.insert(a.pendingJoins, { playerId = playerId, name = name })
		a.rosterSeq += 1
		return true, nil
	end

	if w.phase == "over" then
		w.phase = "play"
	end

	local placed = placeMidMap(a, w, playerId, name)
	if not placed then
		table.insert(a.pendingJoins, { playerId = playerId, name = name })
		a.rosterSeq += 1
	end
	return true, nil
end

function Arena.leave(a: Arena, playerId: string): boolean
	local pendingIdx = isPending(a, playerId)
	if pendingIdx ~= nil then
		table.remove(a.pendingJoins, pendingIdx)
		a.lastIntentAt[playerId] = nil
		a.rosterSeq += 1
		if Arena.count(a) == 0 then
			resetIdle(a)
		end
		return true
	end

	local slot = a.slots[playerId]
	if slot == nil then
		return false
	end

	local w = a.world
	if w ~= nil and w.snakes[slot] ~= nil then
		w.snakes[slot].state = "over"
		w.snakes[slot].timer = 0
		w.snakes[slot].boosting = false
		w.snakes[slot].turns = {}
	end
	a.departed[slot] = true
	a.started = true
	a.slots[playerId] = nil
	a.lastIntentAt[playerId] = nil
	a.rosterSeq += 1

	if Arena.count(a) == 0 then
		resetIdle(a)
	end
	return true
end

function Arena.intent(a: Arena, playerId: string, kind: any, value: any, now: number): boolean
	local w = a.world
	if w == nil then
		return false
	end
	local slot = a.slots[playerId]
	if slot == nil then
		return false
	end
	local isTurn = kind == "turn" and (value == "Left" or value == "Right")
	local isBoost = kind == "boost" and type(value) == "boolean"
	if not isTurn and not isBoost then
		return false
	end
	local isBoostRelease = isBoost and value == false
	if not isBoostRelease then
		local last = a.lastIntentAt[playerId]
		if last ~= nil and now - last < Arena.INTENT_MIN_GAP then
			return false
		end
		a.lastIntentAt[playerId] = now
	end
	if isTurn then
		return World.turn(w, slot, value)
	end
	return World.boost(w, slot, value)
end

function Arena.step(a: Arena, dt: number, draw: Maps.Draw): { Event }
	local w = a.world
	if w == nil then
		return {}
	end
	if type(dt) ~= "number" or dt ~= dt or dt == math.huge or dt == -math.huge or dt <= 0 then
		return {}
	end
	local events: { Event } = {}
	local left = math.min(dt, Arena.MAX_DT)

	while left > EPS do
		local cur = a.world
		if cur == nil then
			break
		end
		if cur.phase == "clear" then
			local slice = if cur.timer < left then cur.timer else left
			left -= slice
			cur.timer -= slice
			if cur.timer <= EPS then
				cur.timer = 0
				startNextMap(a, cur, draw, events)
			end
		else
			local preScores: { [number]: number } = {}
			for _, s in cur.snakes do
				preScores[s.id] = s.score
			end
			local stepEvents = World.advance(cur, left, draw)
			left = 0
			for _, e in stepEvents do
				table.insert(events, e)
				if e.kind == "cleared" and #e.ids > 0 then
					local bestId = e.ids[1]
					local bestScore = preScores[bestId] or 0
					for i = 2, #e.ids do
						local cid = e.ids[i]
						local cscore = preScores[cid] or 0
						if cscore > bestScore or (cscore == bestScore and cid < bestId) then
							bestId = cid
							bestScore = cscore
						end
					end
					local extra = (Arena.WIN_BONUS - World.TUNING.clearBonus) * e.map
					local ws = cur.snakes[bestId]
					if ws ~= nil then
						ws.score += extra
					end
					a.winner = {
						id = bestId,
						name = a.names[bestId] or "",
						map = e.map,
					}
				end
			end
			for _, s in cur.snakes do
				if s.state == "alive" or s.state == "dying" then
					a.started = true
					break
				end
			end
			if cur.phase == "play" then
				retryPendingJoins(a, cur, events)
			end
		end
	end
	return events
end

function Arena.top3(a: Arena): { TopEntry }
	local w = a.world
	if w == nil then
		return {}
	end
	local items: { { id: number, name: string, length: number, score: number } } = {}
	for _, s in w.snakes do
		if not a.departed[s.id] then
			table.insert(items, {
				id = s.id,
				name = a.names[s.id] or "",
				length = #s.body,
				score = s.score,
			})
		end
	end
	table.sort(items, function(x, y)
		if x.length ~= y.length then
			return x.length > y.length
		end
		if x.score ~= y.score then
			return x.score > y.score
		end
		return x.id < y.id
	end)
	local out: { TopEntry } = {}
	local n = math.min(3, #items)
	for i = 1, n do
		local it = items[i]
		out[i] = { id = it.id, name = it.name, length = it.length }
	end
	return out
end

function Arena.hud(a: Arena): HudData
	local banner = if a.winner ~= nil
		then string.format("%s WINS MAP %d!", a.winner.name, a.winner.map)
		else ""
	return {
		winnerBanner = banner,
		top3 = Arena.top3(a),
	}
end

function Arena.snapshot(a: Arena, includeStatic: boolean): CompactSnapshot?
	local w = a.world
	if w == nil then
		return nil
	end
	a.seq += 1

	local apples: { number } = table.create(#w.apples * 2)
	for i, ap in w.apples do
		apples[i * 2 - 1] = ap.x
		apples[i * 2] = ap.y
	end

	local gld: { number }? = nil
	if w.golden ~= nil then
		gld = { w.golden.x, w.golden.y, round2(w.golden.timer) }
	end

	local crumbs: { number } = table.create(#w.crumbs * 2)
	for i, cr in w.crumbs do
		crumbs[i * 2 - 1] = cr.x
		crumbs[i * 2] = cr.y
	end

	local snakes: { { any } } = table.create(#w.snakes)
	for i, s in w.snakes do
		local flat: { number } = table.create(#s.body * 2)
		for bi, tile in s.body do
			flat[bi * 2 - 1] = tile.x
			flat[bi * 2] = tile.y
		end
		snakes[i] = {
			s.id,
			flat,
			s.heading,
			s.lives,
			s.score,
			STATE_CODE[s.state],
			if s.boosting then 1 else 0,
		}
	end

	local snap: CompactSnapshot = {
		q = a.seq,
		m = w.map,
		p = w.phase,
		t = round2(w.timer),
		a = apples,
		gld = gld,
		c = crumbs,
		s = snakes,
		w = if a.winner ~= nil then string.format("%s WINS MAP %d!", a.winner.name, a.winner.map) else "",
		t3 = Arena.top3(a),
	}

	if includeStatic then
		snap.d = w.layout.side
		snap.g = Maps.goal(w.map)
		local wl: { number } = table.create(#w.layout.walls * 4)
		for i, wall in w.layout.walls do
			local base = (i - 1) * 4
			wl[base + 1] = wall.x
			wl[base + 2] = wall.y
			wl[base + 3] = if wall.dir == "H" then 0 else 1
			wl[base + 4] = wall.length
		end
		snap.wl = wl
		snap.n = table.clone(a.names)
	end

	return snap
end

return Arena
