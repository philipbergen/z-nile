--!strict
-- Pure solo session wrapper around one Snake World: intent validation, rate limiting without throttling
-- boost release, dt clamping, table-cloned snapshots, and 15 Hz steady cap with immediate transition pushes.
local Maps = require("./Maps")
local World = require("./World")

export type SnakeSnap = {
	id: number,
	name: string,
	body: { Maps.Tile },
	heading: Maps.Heading,
	lives: number,
	score: number,
	state: World.SnakeState,
	timer: number,
	boosting: boolean,
}
export type GoldenSnap = { x: number, y: number, timer: number }
export type Snapshot = {
	seq: number,
	map: number,
	side: number,
	goal: number,
	phase: World.Phase,
	timer: number,
	walls: { Maps.Wall }?,
	apples: { Maps.Tile },
	golden: GoldenSnap?,
	crumbs: { Maps.Tile },
	snakes: { SnakeSnap },
	selfId: number,
	mapChanged: boolean,
}
export type Session = {
	world: World.World,
	playerName: string,
	seq: number,
	sentMap: number,
	lastSnapshotAt: number,
	lastIntentAt: number,
	dirty: boolean,
	lastPhase: World.Phase,
	lastState: World.SnakeState,
	lastLives: number,
	lastScore: number,
}

local SnakeSession = {}

SnakeSession.MAX_DT = 0.1
SnakeSession.INTENT_MIN_GAP = 0.02
SnakeSession.SNAPSHOT_RATE = 15

local DIRTY_EVENTS: { [string]: boolean } = {
	map = true,
	placed = true,
	go = true,
	died = true,
	over = true,
	cleared = true,
	goldenSpawned = true,
	goldenExpired = true,
	shed = true,
	ate = true,
	ateGolden = true,
	ateCrumb = true,
}

local function finite(v: any): boolean
	return type(v) == "number" and v == v and math.abs(v) ~= math.huge
end

local function cloneTiles(src: { Maps.Tile }): { Maps.Tile }
	local out: { Maps.Tile } = table.create(#src)
	for i, pt in src do
		out[i] = { x = pt.x, y = pt.y }
	end
	return out
end

local function cloneWalls(src: { Maps.Wall }): { Maps.Wall }
	local out: { Maps.Wall } = table.create(#src)
	for i, w in src do
		out[i] = { x = w.x, y = w.y, dir = w.dir, length = w.length }
	end
	return out
end

function SnakeSession.new(playerName: string, draw: Maps.Draw): Session
	local world = World.new(1, draw)
	local s = world.snakes[1]
	return {
		world = world,
		playerName = playerName,
		seq = 0,
		sentMap = 0,
		lastSnapshotAt = -math.huge,
		lastIntentAt = -math.huge,
		dirty = true,
		lastPhase = world.phase,
		lastState = s.state,
		lastLives = s.lives,
		lastScore = s.score,
	}
end

function SnakeSession.validateIntent(kind: any, value: any): (boolean, ("turn" | "boost")?, any)
	if kind == "turn" and (value == "Left" or value == "Right") then
		return true, "turn", value
	end
	if kind == "boost" and type(value) == "boolean" then
		return true, "boost", value
	end
	return false, nil, nil
end

function SnakeSession.intent(s: Session, kind: any, value: any, now: number): boolean
	local ok, validKind, validValue = SnakeSession.validateIntent(kind, value)
	if not ok or not finite(now) then
		return false
	end
	local isRelease = validKind == "boost" and validValue == false
	if not isRelease and now - s.lastIntentAt < SnakeSession.INTENT_MIN_GAP then
		return false
	end
	local snake = s.world.snakes[1]
	local prevBoost = if snake ~= nil then snake.boosting else false
	local accepted = false
	if validKind == "turn" then
		accepted = World.turn(s.world, 1, validValue)
	elseif validKind == "boost" then
		accepted = World.boost(s.world, 1, validValue)
	end
	if not accepted then
		return false
	end
	if not isRelease then
		s.lastIntentAt = now
	end
	if validKind == "boost" and snake ~= nil and snake.boosting ~= prevBoost then
		s.dirty = true
	end
	return true
end

function SnakeSession.step(s: Session, dt: number, draw: Maps.Draw): { World.Event }
	if not finite(dt) or dt <= 0 then
		return {}
	end
	local clamped = math.min(dt, SnakeSession.MAX_DT)
	local events = World.advance(s.world, clamped, draw)
	local snake = s.world.snakes[1]
	local changed = s.world.map ~= s.sentMap
		or s.world.phase ~= s.lastPhase
		or snake.state ~= s.lastState
		or snake.lives ~= s.lastLives
		or snake.score ~= s.lastScore
	if not changed then
		for _, e in events do
			if DIRTY_EVENTS[e.kind] then
				changed = true
				break
			end
		end
	end
	if changed then
		s.dirty = true
	end
	s.lastPhase = s.world.phase
	s.lastState = snake.state
	s.lastLives = snake.lives
	s.lastScore = snake.score
	return events
end

function SnakeSession.snapshot(s: Session, forceStatic: boolean): Snapshot
	s.seq += 1
	local w = s.world
	local mapChanged = forceStatic or w.map ~= s.sentMap
	local walls: { Maps.Wall }? = if mapChanged then cloneWalls(w.layout.walls) else nil
	local golden: GoldenSnap? = nil
	if w.golden ~= nil then
		golden = { x = w.golden.x, y = w.golden.y, timer = w.golden.timer }
	end
	local snakes: { SnakeSnap } = table.create(#w.snakes)
	for i, sn in w.snakes do
		snakes[i] = {
			id = sn.id,
			name = if sn.id == 1 then s.playerName else `Snake {sn.id}`,
			body = cloneTiles(sn.body),
			heading = sn.heading,
			lives = sn.lives,
			score = sn.score,
			state = sn.state,
			timer = sn.timer,
			boosting = sn.boosting,
		}
	end
	return {
		seq = s.seq,
		map = w.map,
		side = w.layout.side,
		goal = World.goal(w),
		phase = w.phase,
		timer = w.timer,
		walls = walls,
		apples = cloneTiles(w.apples),
		golden = golden,
		crumbs = cloneTiles(w.crumbs),
		snakes = snakes,
		selfId = 1,
		mapChanged = mapChanged,
	}
end

function SnakeSession.takeSnapshot(s: Session, now: number, force: boolean): Snapshot?
	local urgent = force or s.dirty or s.sentMap ~= s.world.map
	if not urgent then
		if not finite(now) then
			return nil
		end
		if now - s.lastSnapshotAt < 1 / SnakeSession.SNAPSHOT_RATE then
			return nil
		end
	end
	local snap = SnakeSession.snapshot(s, force)
	s.dirty = false
	s.sentMap = s.world.map
	if finite(now) then
		s.lastSnapshotAt = now
	end
	return snap
end

return SnakeSession
