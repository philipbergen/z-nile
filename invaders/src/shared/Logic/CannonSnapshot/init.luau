--!strict
-- CannonSnapshot: compact JSON-safe snapshot encoding, viewer-frame projection, box helpers,
-- and structural safety validation for Invaders (f0218).
local Barriers = require("./Barriers")
local Classic = require("./Classic")
local Formation = require("./Formation")
local Mystery = require("./Mystery")
local TwoPlayer = require("./TwoPlayer")

export type Mode = "solo" | "pair"
export type Event = {
	kind: string,
	player: number?,
	shooter: number?,
	points: number?,
	row: number?,
	col: number?,
	slot: number?,
	lives: number?,
	wave: number?,
	reason: string?,
	interval: number?,
}
export type FormationSnap = {
	x: number,
	d: number,
	rows: number,
	cols: number,
	colSpacing: number,
	rowSpacing: number,
	width: number,
	depth: number,
}
export type SideSnap = {
	player: number,
	mirrored: boolean,
	phase: string,
	out: boolean,
	score: number,
	lives: number,
	revives: number,
	cannon: number,
	shot: { x: number, d: number }?,
	bombs: { { x: number, d: number, slot: number } },
	formation: FormationSnap,
	alive: string,
	blocks: string,
	bunkerRows: number,
	bunkerCols: number,
	bunkerBlock: number,
	bunkerNear: number,
	bunkerLefts: { number },
}
export type FlyerSnap = {
	player: number,
	row: number,
	col: number,
	x0: number,
	d0: number,
	x1: number,
	d1: number,
}
export type MysterySnap = { x: number, d: number, width: number, depth: number }
export type Snapshot = {
	seq: number,
	mode: Mode,
	you: number,
	phase: string,
	wave: number,
	fieldWidth: number,
	fieldDepth: number,
	sides: { SideSnap },
	flyers: { FlyerSnap },
	mystery: MysterySnap?,
	events: { Event },
}

local CannonSnapshot = {}

local function finite(v: any): boolean
	return type(v) == "number" and v == v and v ~= math.huge and v ~= -math.huge
end

local function isDenseArray(v: any): boolean
	if type(v) ~= "table" then
		return false
	end
	local count = 0
	local maxIndex = 0
	for k in v do
		if type(k) ~= "number" or k < 1 or k ~= math.floor(k) then
			return false
		end
		count += 1
		if k > maxIndex then
			maxIndex = k
		end
	end
	return count == maxIndex
end

local function isBitstring(v: any): boolean
	return type(v) == "string" and string.match(v, "^[01]*$") ~= nil
end

function CannonSnapshot.packBits(bits: { boolean }): string
	local chars = table.create(#bits)
	for i = 1, #bits do
		chars[i] = if bits[i] then "1" else "0"
	end
	return table.concat(chars)
end

function CannonSnapshot.unpackBits(str: string): { boolean }
	local out = table.create(#str)
	for i = 1, #str do
		out[i] = string.byte(str, i) == 49
	end
	return out
end

local function packBarriers(b: Barriers.Barriers): string
	local bits: { boolean } = {}
	local n = b.layout.rows * b.layout.cols
	for i = 1, #b.layout.lefts do
		local grid = b.blocks[i]
		for k = 1, n do
			table.insert(bits, if grid then grid[k] == true else false)
		end
	end
	return CannonSnapshot.packBits(bits)
end

local function packFormation(f: Formation.Formation, waiting: { boolean }?): string
	local n = f.config.rows * f.config.cols
	local bits = table.create(n)
	for k = 1, n do
		if waiting ~= nil then
			bits[k] = f.alive[k] == true and not waiting[k]
		else
			bits[k] = f.alive[k] == true
		end
	end
	return CannonSnapshot.packBits(bits)
end

local function cloneEvents(events: { any }?): { Event }
	local out: { Event } = {}
	if events == nil then
		return out
	end
	for _, ev in events do
		table.insert(out, {
			kind = ev.kind,
			player = ev.player,
			shooter = ev.shooter,
			points = ev.points,
			row = ev.row,
			col = ev.col,
			slot = ev.slot,
			lives = ev.lives,
			wave = ev.wave,
			reason = ev.reason,
			interval = ev.interval,
		})
	end
	return out
end

local function flipPoint(
	x: number,
	d: number,
	fieldWidth: number,
	fieldDepth: number,
	mirrored: boolean
): (number, number)
	if not mirrored then
		return x, d
	end
	return fieldWidth - 1 - x, fieldDepth - 1 - d
end

local function flipBox(
	x0: number,
	d0: number,
	x1: number,
	d1: number,
	fieldWidth: number,
	fieldDepth: number,
	mirrored: boolean
): (number, number, number, number)
	if not mirrored then
		return x0, d0, x1, d1
	end
	return fieldWidth - x1, fieldDepth - d1, fieldWidth - x0, fieldDepth - d0
end

function CannonSnapshot.alienBox(
	side: SideSnap,
	row: number,
	col: number,
	fieldWidth: number,
	fieldDepth: number
): (number, number, number, number)
	local f = side.formation
	local x0 = f.x + (col - 1) * f.colSpacing
	local d0 = f.d + (row - 1) * f.rowSpacing
	return flipBox(x0, d0, x0 + f.width, d0 + f.depth, fieldWidth, fieldDepth, side.mirrored)
end

function CannonSnapshot.bunkerBlockBox(
	side: SideSnap,
	bunker: number,
	row: number,
	col: number,
	fieldWidth: number,
	fieldDepth: number
): (number, number, number, number)
	local left = side.bunkerLefts[bunker] or 0
	local block = side.bunkerBlock
	local x0 = left + (col - 1) * block
	local d0 = side.bunkerNear + (row - 1) * block
	return flipBox(x0, d0, x0 + block, d0 + block, fieldWidth, fieldDepth, side.mirrored)
end

local function encodeSide(
	run: Classic.Game,
	player: number,
	phase: string,
	out: boolean,
	mirrored: boolean,
	fieldWidth: number,
	fieldDepth: number,
	waiting: { boolean }?
): SideSnap
	local fc = run.formation.config
	local bl = run.barriers.layout
	local shot: { x: number, d: number }? = nil
	if run.shot ~= nil then
		local sx, sd = flipPoint(run.shot.x, run.shot.d, fieldWidth, fieldDepth, mirrored)
		shot = { x = sx, d = sd }
	end
	local bombs: { { x: number, d: number, slot: number } } = {}
	for _, b in run.bombs do
		local bx, bd = flipPoint(b.x, b.d, fieldWidth, fieldDepth, mirrored)
		table.insert(bombs, { x = bx, d = bd, slot = b.slot })
	end
	local cx = if mirrored then fieldWidth - 1 - run.cannon else run.cannon
	local lefts = table.create(#bl.lefts)
	for i = 1, #bl.lefts do
		lefts[i] = bl.lefts[i]
	end
	return {
		player = player,
		mirrored = mirrored,
		phase = phase,
		out = out,
		score = run.score,
		lives = run.lives,
		revives = run.revives,
		cannon = cx,
		shot = shot,
		bombs = bombs,
		formation = {
			x = run.formation.x,
			d = run.formation.d,
			rows = fc.rows,
			cols = fc.cols,
			colSpacing = fc.colSpacing,
			rowSpacing = fc.rowSpacing,
			width = fc.width,
			depth = fc.depth,
		},
		alive = packFormation(run.formation, waiting),
		blocks = packBarriers(run.barriers),
		bunkerRows = bl.rows,
		bunkerCols = bl.cols,
		bunkerBlock = bl.block,
		bunkerNear = bl.near,
		bunkerLefts = lefts,
	}
end

local function encodeMystery(
	m: Mystery.Mystery,
	fieldWidth: number,
	fieldDepth: number,
	mirrored: boolean
): MysterySnap?
	local mx = m.x
	if mx == nil then
		return nil
	end
	local mc = m.config
	local x0, d0 = flipBox(mx, mc.lane, mx + mc.width, mc.lane + mc.depth, fieldWidth, fieldDepth, mirrored)
	return { x = x0, d = d0, width = mc.width, depth = mc.depth }
end

function CannonSnapshot.fromClassic(seq: number, run: Classic.Game, events: { Event }?): Snapshot
	local w = run.config.fieldWidth
	local d = run.config.fieldDepth
	return {
		seq = seq,
		mode = "solo",
		you = 1,
		phase = run.phase,
		wave = run.wave,
		fieldWidth = w,
		fieldDepth = d,
		sides = {
			encodeSide(run, 1, run.phase, false, false, w, d, nil),
		},
		flyers = {},
		mystery = encodeMystery(run.mystery, w, d, false),
		events = cloneEvents(events),
	}
end

function CannonSnapshot.fromTwoPlayer(
	seq: number,
	m: TwoPlayer.Match,
	viewerSlot: number,
	events: { Event }?
): Snapshot
	local w = m.config.pair.fieldWidth
	local d = m.config.fieldDepth
	local viewerMirrored = viewerSlot == 2
	local sides: { SideSnap } = {}
	for p = 1, #m.sides do
		local side = m.sides[p]
		local mirrored = p ~= viewerSlot
		table.insert(
			sides,
			encodeSide(side.run, p, TwoPlayer.phaseOf(m, p), side.out, mirrored, w, d, side.waiting)
		)
	end
	local flyers: { FlyerSnap } = {}
	for _, fl in m.flyers do
		local fx0, fd0, fx1, fd1 = TwoPlayer.flyerBox(m, fl)
		local vx0, vd0, vx1, vd1 = flipBox(fx0, fd0, fx1, fd1, w, d, viewerMirrored)
		table.insert(flyers, {
			player = fl.player,
			row = fl.row,
			col = fl.col,
			x0 = vx0,
			d0 = vd0,
			x1 = vx1,
			d1 = vd1,
		})
	end
	return {
		seq = seq,
		mode = "pair",
		you = viewerSlot,
		phase = if m.phase == "over" then "gameover" else m.phase,
		wave = m.wave,
		fieldWidth = w,
		fieldDepth = d,
		sides = sides,
		flyers = flyers,
		mystery = encodeMystery(m.mystery, w, d, viewerMirrored),
		events = cloneEvents(events),
	}
end

local function isFormationSafe(f: any): boolean
	if type(f) ~= "table" then
		return false
	end
	return finite(f.x)
		and finite(f.d)
		and finite(f.rows)
		and finite(f.cols)
		and finite(f.colSpacing)
		and finite(f.rowSpacing)
		and finite(f.width)
		and finite(f.depth)
end

local function isSideSafe(side: any): boolean
	if type(side) ~= "table" then
		return false
	end
	if
		not finite(side.player)
		or type(side.mirrored) ~= "boolean"
		or type(side.phase) ~= "string"
		or type(side.out) ~= "boolean"
		or not finite(side.score)
		or not finite(side.lives)
		or not finite(side.revives)
		or not finite(side.cannon)
		or not isFormationSafe(side.formation)
		or not isBitstring(side.alive)
		or not isBitstring(side.blocks)
		or not finite(side.bunkerRows)
		or not finite(side.bunkerCols)
		or not finite(side.bunkerBlock)
		or not finite(side.bunkerNear)
		or not isDenseArray(side.bunkerLefts)
		or not isDenseArray(side.bombs)
	then
		return false
	end
	for _, lx in side.bunkerLefts do
		if not finite(lx) then
			return false
		end
	end
	if side.shot ~= nil then
		if type(side.shot) ~= "table" or not finite(side.shot.x) or not finite(side.shot.d) then
			return false
		end
	end
	for _, b in side.bombs do
		if type(b) ~= "table" or not finite(b.x) or not finite(b.d) or not finite(b.slot) then
			return false
		end
	end
	return true
end

function CannonSnapshot.isSafe(snap: any): boolean
	if type(snap) ~= "table" then
		return false
	end
	if
		not finite(snap.seq)
		or (snap.mode ~= "solo" and snap.mode ~= "pair")
		or not finite(snap.you)
		or type(snap.phase) ~= "string"
		or not finite(snap.wave)
		or not finite(snap.fieldWidth)
		or not finite(snap.fieldDepth)
		or not isDenseArray(snap.sides)
		or not isDenseArray(snap.flyers)
		or not isDenseArray(snap.events)
	then
		return false
	end
	for _, side in snap.sides do
		if not isSideSafe(side) then
			return false
		end
	end
	for _, fl in snap.flyers do
		if
			type(fl) ~= "table"
			or not finite(fl.player)
			or not finite(fl.row)
			or not finite(fl.col)
			or not finite(fl.x0)
			or not finite(fl.d0)
			or not finite(fl.x1)
			or not finite(fl.d1)
		then
			return false
		end
	end
	if snap.mystery ~= nil then
		local ms = snap.mystery
		if
			type(ms) ~= "table"
			or not finite(ms.x)
			or not finite(ms.d)
			or not finite(ms.width)
			or not finite(ms.depth)
		then
			return false
		end
	end
	for _, ev in snap.events do
		if type(ev) ~= "table" or type(ev.kind) ~= "string" then
			return false
		end
	end
	return true
end

return CannonSnapshot
