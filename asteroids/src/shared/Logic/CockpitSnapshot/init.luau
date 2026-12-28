--!strict
-- CockpitSnapshot: JSON-safe snapshot encoding for solo and pair modes, respawn flicker,
-- wrap-aware client interpolation, and defensive shape/finiteness validation.
local Classic = require("./Classic")
local Field = require("./Field")
local TwoPlayer = require("./TwoPlayer")

export type Mode = "solo" | "pair"
export type OutcomeSnap = {
	phase: string,
	offerTicks: number,
	timer: number,
	held: boolean,
	waiting: number,
	score: number,
	wave: number,
	revives: number,
	refused: boolean,
}
export type ShipSnap = {
	slot: number,
	x: number,
	y: number,
	vx: number,
	vy: number,
	heading: number,
	state: string,
	protect: number,
	lives: number,
	score: number,
	phase: string,
	revives: number?,
}
export type RockSnap = { id: number, size: string, x: number, y: number, vx: number, vy: number }
export type SaucerSnap = { kind: string, x: number, y: number, vx: number, vy: number }
export type ShotSnap = { slot: number, x: number, y: number, vx: number, vy: number }
export type SaucerShotSnap = { x: number, y: number, vx: number, vy: number }
export type Snapshot = {
	seq: number,
	mode: Mode,
	you: number,
	phase: string,
	wave: number,
	fieldW: number,
	fieldH: number,
	ships: { ShipSnap },
	rocks: { RockSnap },
	saucer: SaucerSnap?,
	shots: { ShotSnap },
	saucerShots: { SaucerShotSnap },
	events: { Classic.Event },
	outcome: OutcomeSnap?,
}

local CockpitSnapshot = {}

CockpitSnapshot.FLICKER_TICKS = 6

local function finite(v: any): boolean
	return type(v) == "number" and v == v and math.abs(v) ~= math.huge
end

local function isDenseArray(v: any): boolean
	if type(v) ~= "table" then
		return false
	end
	local count = 0
	for k in v do
		if type(k) ~= "number" or k < 1 or k % 1 ~= 0 then
			return false
		end
		count += 1
	end
	return count == #v
end

local function copyEvents(events: { Classic.Event }?): { Classic.Event }
	local out: { Classic.Event } = {}
	if events ~= nil then
		for _, e in events do
			table.insert(out, table.clone(e))
		end
	end
	return out
end

local function copyRocks(rocks: { Classic.Rock }): { RockSnap }
	local out: { RockSnap } = {}
	for _, r in rocks do
		table.insert(out, {
			id = r.id,
			size = r.size :: string,
			x = r.x,
			y = r.y,
			vx = r.vx,
			vy = r.vy,
		})
	end
	return out
end

local function copySaucer(s: Classic.Saucer?): SaucerSnap?
	if s == nil then
		return nil
	end
	return {
		kind = s.kind :: string,
		x = s.x,
		y = s.y,
		vx = s.vx,
		vy = s.vy,
	}
end

local function copySaucerShots(shots: { Classic.Shot }): { SaucerShotSnap }
	local out: { SaucerShotSnap } = {}
	for _, s in shots do
		table.insert(out, { x = s.x, y = s.y, vx = s.vx, vy = s.vy })
	end
	return out
end

local function appendShots(out: { ShotSnap }, slot: number, shots: { Classic.Shot })
	for _, s in shots do
		table.insert(out, { slot = slot, x = s.x, y = s.y, vx = s.vx, vy = s.vy })
	end
end

function CockpitSnapshot.fromClassic(seq: number, run: Classic.Game, events: { Classic.Event }?): Snapshot
	local shots: { ShotSnap } = {}
	appendShots(shots, 1, run.shots)
	local f = run.config.field
	local mode: Mode = "solo"
	return {
		seq = seq,
		mode = mode,
		you = 1,
		phase = run.phase :: string,
		wave = run.wave,
		fieldW = f.width,
		fieldH = f.height,
		ships = {
			{
				slot = 1,
				x = run.ship.x,
				y = run.ship.y,
				vx = run.ship.vx,
				vy = run.ship.vy,
				heading = run.ship.heading,
				state = run.shipState :: string,
				protect = run.protect,
				lives = run.lives,
				score = run.score,
				phase = run.phase :: string,
				revives = nil,
			},
		},
		rocks = copyRocks(run.rocks),
		saucer = copySaucer(run.saucer),
		shots = shots,
		saucerShots = copySaucerShots(run.saucerShots),
		events = copyEvents(events),
		outcome = nil,
	}
end

function CockpitSnapshot.fromTwoPlayer(
	seq: number,
	m: TwoPlayer.Match,
	viewerSlot: number,
	events: { Classic.Event }?
): Snapshot
	local ships: { ShipSnap } = {}
	local shots: { ShotSnap } = {}
	for i, p in m.pilots do
		local slot = p.slot or i
		table.insert(ships, {
			slot = slot,
			x = p.ship.x,
			y = p.ship.y,
			vx = p.ship.vx,
			vy = p.ship.vy,
			heading = p.ship.heading,
			state = p.shipState :: string,
			protect = p.protect,
			lives = p.lives,
			score = p.score,
			phase = p.phase :: string,
			revives = p.revives,
		})
		appendShots(shots, slot, p.shots)
	end
	local f = m.config.field
	local mode: Mode = "pair"
	return {
		seq = seq,
		mode = mode,
		you = viewerSlot,
		phase = m.phase :: string,
		wave = m.wave,
		fieldW = f.width,
		fieldH = f.height,
		ships = ships,
		rocks = copyRocks(m.rocks),
		saucer = copySaucer(m.saucer),
		shots = shots,
		saucerShots = copySaucerShots(m.saucerShots),
		events = copyEvents(events),
		outcome = nil,
	}
end

function CockpitSnapshot.flickerVisible(protectTicks: number): boolean
	if protectTicks <= 0 then
		return true
	end
	return math.floor(protectTicks / CockpitSnapshot.FLICKER_TICKS) % 2 == 0
end

function CockpitSnapshot.blendPos(
	f: Field.Field,
	ax: number,
	ay: number,
	bx: number,
	by: number,
	alpha: number
): (number, number)
	local a = if alpha ~= alpha then 1 else math.clamp(alpha, 0, 1)
	local dx, dy = Field.delta(f, ax, ay, bx, by)
	return Field.wrap(f, ax + dx * a, ay + dy * a)
end

function CockpitSnapshot.blendHeading(a: number, b: number, alpha: number): number
	local t = if alpha ~= alpha then 1 else math.clamp(alpha, 0, 1)
	local diff = (b - a + 128) % 256 - 128
	return (a + diff * t) % 256
end

local function isSafeOutcome(o: any): boolean
	if type(o) ~= "table" then
		return false
	end
	if o.phase ~= "playing" and o.phase ~= "offer" and o.phase ~= "gameover" then
		return false
	end
	if type(o.held) ~= "boolean" or type(o.refused) ~= "boolean" then
		return false
	end
	return finite(o.offerTicks)
		and finite(o.timer)
		and finite(o.waiting)
		and finite(o.score)
		and finite(o.wave)
		and finite(o.revives)
end

function CockpitSnapshot.isSafe(snap: any): boolean
	if type(snap) ~= "table" then
		return false
	end
	if snap.mode ~= "solo" and snap.mode ~= "pair" then
		return false
	end
	if not (finite(snap.seq) and finite(snap.you) and finite(snap.wave)) then
		return false
	end
	if not (finite(snap.fieldW) and finite(snap.fieldH)) then
		return false
	end
	if type(snap.phase) ~= "string" then
		return false
	end
	if
		not (
			isDenseArray(snap.ships)
			and isDenseArray(snap.rocks)
			and isDenseArray(snap.shots)
			and isDenseArray(snap.saucerShots)
			and isDenseArray(snap.events)
		)
	then
		return false
	end
	for _, s in snap.ships do
		if
			type(s) ~= "table"
			or not (finite(s.slot) and finite(s.x) and finite(s.y) and finite(s.vx) and finite(s.vy) and finite(
				s.heading
			) and finite(s.protect) and finite(s.lives) and finite(s.score))
			or type(s.state) ~= "string"
			or type(s.phase) ~= "string"
			or (s.revives ~= nil and not finite(s.revives))
		then
			return false
		end
	end
	for _, r in snap.rocks do
		if
			type(r) ~= "table"
			or not (finite(r.id) and finite(r.x) and finite(r.y) and finite(r.vx) and finite(r.vy))
			or type(r.size) ~= "string"
		then
			return false
		end
	end
	if snap.saucer ~= nil then
		local sa = snap.saucer
		if
			type(sa) ~= "table"
			or type(sa.kind) ~= "string"
			or not (finite(sa.x) and finite(sa.y) and finite(sa.vx) and finite(sa.vy))
		then
			return false
		end
	end
	for _, sh in snap.shots do
		if
			type(sh) ~= "table"
			or not (finite(sh.slot) and finite(sh.x) and finite(sh.y) and finite(sh.vx) and finite(sh.vy))
		then
			return false
		end
	end
	for _, ss in snap.saucerShots do
		if type(ss) ~= "table" or not (finite(ss.x) and finite(ss.y) and finite(ss.vx) and finite(ss.vy)) then
			return false
		end
	end
	if snap.outcome ~= nil and not isSafeOutcome(snap.outcome) then
		return false
	end
	return true
end

return CockpitSnapshot
