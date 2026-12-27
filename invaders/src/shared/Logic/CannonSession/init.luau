--!strict
-- CannonSession: server-authoritative session coordinator for solo Classic runs and two-player
-- TwoPlayer matches at fixed 60 Hz with input sanitization, fire latching, ghost-free pair start,
-- FlyOff retire events, snapshot coalescing, and solo revive compatibility (f0218).
local CannonSnapshot = require("./CannonSnapshot")
local Classic = require("./Classic")
local TwoPlayer = require("./TwoPlayer")

export type Mode = "solo" | "pair"
export type Pending = { move: number, fire: boolean }
export type SoloSeat = {
	playerId: string,
	run: Classic.Game,
	pending: Pending,
	events: { CannonSnapshot.Event },
	ticksSinceEmit: number,
	emitNow: boolean,
	doneSent: boolean,
	ready: boolean,
}
export type Emission = { playerId: string, snapshot: CannonSnapshot.Snapshot }
export type RunInfo = { mode: Mode, slot: number, run: Classic.Game?, match: TwoPlayer.Match? }
export type Session = {
	mode: Mode,
	cap: number,
	tickRate: number,
	accumulator: number,
	seq: number,
	seed: number,
	nextSeed: number,
	solo: { [string]: SoloSeat },
	soloOrder: { string },
	pair: TwoPlayer.Match?,
	pairSlots: { [string]: number },
	pairPending: { [number]: Pending },
	pairEvents: { CannonSnapshot.Event },
	pairTicksSinceEmit: number,
	pairEmitNow: boolean,
	pairDoneSent: boolean,
	pairReady: { [number]: boolean },
	pairWaitElapsed: number,
	pairStarted: boolean,
}

local CannonSession = {}
CannonSession.MAX_DT = 0.1
CannonSession.MAX_TICKS_PER_STEP = 6
CannonSession.SNAPSHOT_EVERY = 2 -- 30 Hz steady-state snapshots
CannonSession.PAIR_WAIT_SECONDS = 10

local function finite(v: any): boolean
	return type(v) == "number" and v == v and v ~= math.huge and v ~= -math.huge
end

function CannonSession.new(mode: Mode, cap: number, baseSeed: number): Session
	if mode ~= "solo" and mode ~= "pair" then
		error(`CannonSession.new: invalid mode "{tostring(mode)}"`, 2)
	end
	local effectiveCap = if mode == "pair" then math.min(cap, 2) else cap
	return {
		mode = mode,
		cap = effectiveCap,
		tickRate = Classic.TICK_RATE,
		accumulator = 0,
		seq = 0,
		seed = baseSeed,
		nextSeed = baseSeed,
		solo = {},
		soloOrder = {},
		pair = if mode == "pair" then TwoPlayer.new(baseSeed) else nil,
		pairSlots = {},
		pairPending = {},
		pairEvents = {},
		pairTicksSinceEmit = 0,
		pairEmitNow = false,
		pairDoneSent = false,
		pairReady = {},
		pairWaitElapsed = 0,
		pairStarted = false,
	}
end

local function pairSlotTaken(s: Session, slot: number): boolean
	for _, assigned in s.pairSlots do
		if assigned == slot then
			return true
		end
	end
	return false
end

function CannonSession.admit(s: Session, playerId: string): number?
	if s.mode == "solo" then
		if s.solo[playerId] ~= nil then
			return 1
		end
		if #s.soloOrder >= s.cap then
			return nil
		end
		local run = Classic.new(s.nextSeed)
		s.nextSeed += 1
		s.solo[playerId] = {
			playerId = playerId,
			run = run,
			pending = { move = 0, fire = false },
			events = {},
			ticksSinceEmit = 0,
			emitNow = false,
			doneSent = false,
			ready = false,
		}
		table.insert(s.soloOrder, playerId)
		return 1
	end
	local existing = s.pairSlots[playerId]
	if existing ~= nil then
		return existing
	end
	if s.pairStarted then
		return nil
	end
	local match = s.pair
	for slot = 1, s.cap do
		local isOut = match ~= nil and match.sides[slot] ~= nil and match.sides[slot].out
		if not isOut and not pairSlotTaken(s, slot) then
			s.pairSlots[playerId] = slot
			s.pairPending[slot] = { move = 0, fire = false }
			return slot
		end
	end
	return nil
end

function CannonSession.ready(s: Session, playerId: string): boolean
	if s.mode == "solo" then
		local seat = s.solo[playerId]
		if seat == nil then
			return false
		end
		seat.ready = true
		seat.emitNow = true
		return true
	end
	local slot = s.pairSlots[playerId]
	if slot == nil then
		return false
	end
	s.pairReady[slot] = true
	if s.pairStarted then
		s.pairEmitNow = true
	end
	return true
end

function CannonSession.leave(s: Session, playerId: string): boolean
	if s.mode == "solo" then
		if s.solo[playerId] == nil then
			return false
		end
		s.solo[playerId] = nil
		local idx = table.find(s.soloOrder, playerId)
		if idx ~= nil then
			table.remove(s.soloOrder, idx)
		end
		return true
	end
	local slot = s.pairSlots[playerId]
	if slot == nil then
		return false
	end
	s.pairSlots[playerId] = nil
	s.pairReady[slot] = nil
	s.pairPending[slot] = nil
	local match = s.pair
	if match ~= nil and TwoPlayer.retire(match, slot) then
		table.insert(s.pairEvents, { kind = "FlyOff", player = slot })
		s.pairEmitNow = true
	end
	return true
end

function CannonSession.input(s: Session, playerId: string, raw: any): boolean
	local move, fire = Classic.sanitize(raw)
	if s.mode == "solo" then
		local seat = s.solo[playerId]
		if seat == nil then
			return false
		end
		seat.pending.move = move
		if fire then
			seat.pending.fire = true
		end
		return true
	end
	local slot = s.pairSlots[playerId]
	if slot == nil then
		return false
	end
	local pending = s.pairPending[slot]
	if pending == nil then
		pending = { move = 0, fire = false }
		s.pairPending[slot] = pending
	end
	pending.move = move
	if fire then
		pending.fire = true
	end
	return true
end

function CannonSession.runOf(s: Session, playerId: string): RunInfo?
	if s.mode == "solo" then
		local seat = s.solo[playerId]
		if seat == nil then
			return nil
		end
		return { mode = "solo", slot = 1, run = seat.run, match = nil }
	end
	local slot = s.pairSlots[playerId]
	if slot == nil then
		return nil
	end
	return { mode = "pair", slot = slot, run = nil, match = s.pair }
end

function CannonSession.finished(s: Session): boolean
	if s.mode == "solo" then
		return false
	end
	local match = s.pair
	return match == nil or match.phase == "over"
end

local function appendEvents(dst: { CannonSnapshot.Event }, src: { any })
	for _, ev in src do
		table.insert(dst, ev :: CannonSnapshot.Event)
	end
end

local function removePairSlot(s: Session, slot: number)
	for playerId, assigned in s.pairSlots do
		if assigned == slot then
			s.pairSlots[playerId] = nil
		end
	end
	s.pairReady[slot] = nil
	s.pairPending[slot] = nil
end

local function tryStartPair(s: Session, clampedDt: number)
	if s.pairStarted then
		return
	end
	local match = s.pair
	if match == nil then
		return
	end
	local r1 = s.pairReady[1] == true
	local r2 = s.pairReady[2] == true
	if not (r1 or r2) then
		return
	end
	local o1 = match.sides[1] ~= nil and match.sides[1].out
	local o2 = match.sides[2] ~= nil and match.sides[2].out
	if (r1 and r2) or (r1 and o2) or (r2 and o1) then
		s.pairStarted = true
		s.pairEmitNow = true
		return
	end
	s.pairWaitElapsed += clampedDt
	if s.pairWaitElapsed + 1e-9 >= CannonSession.PAIR_WAIT_SECONDS then
		for slot = 1, 2 do
			if s.pairReady[slot] ~= true then
				removePairSlot(s, slot)
				if TwoPlayer.retire(match, slot) then
					table.insert(s.pairEvents, { kind = "FlyOff", player = slot })
				end
			end
		end
		s.pairStarted = true
		s.pairEmitNow = true
	end
end

local function stepSolo(s: Session, ticks: number): { Emission }
	local out: { Emission } = {}
	for _, playerId in s.soloOrder do
		local seat = s.solo[playerId]
		if seat ~= nil and seat.ready then
			if seat.run.phase ~= "gameover" and seat.doneSent then
				seat.doneSent = false
				seat.emitNow = true
			end
			if not seat.doneSent then
				for _ = 1, ticks do
					if seat.run.phase == "gameover" then
						seat.emitNow = true
						break
					end
					local beforePhase = seat.run.phase
					local intent = { move = seat.pending.move, fire = seat.pending.fire }
					seat.pending.fire = false
					local evs = Classic.step(seat.run, intent)
					if #evs > 0 then
						appendEvents(seat.events, evs)
						seat.emitNow = true
					end
					if seat.run.phase ~= beforePhase then
						seat.emitNow = true
					end
					seat.ticksSinceEmit += 1
				end
				if seat.run.phase == "gameover" then
					seat.emitNow = true
				end
				if seat.emitNow or seat.ticksSinceEmit >= CannonSession.SNAPSHOT_EVERY then
					s.seq += 1
					table.insert(out, {
						playerId = playerId,
						snapshot = CannonSnapshot.fromClassic(s.seq, seat.run, seat.events),
					})
					table.clear(seat.events)
					seat.ticksSinceEmit = 0
					seat.emitNow = false
					if seat.run.phase == "gameover" then
						seat.doneSent = true
					end
				end
			end
		end
	end
	return out
end

local function stepPair(s: Session, clampedDt: number, ticks: number): { Emission }
	local out: { Emission } = {}
	local match = s.pair
	if match == nil then
		return out
	end
	tryStartPair(s, clampedDt)
	if not s.pairStarted then
		return out
	end
	if match.phase == "over" then
		if s.pairDoneSent then
			return out
		end
		s.pairDoneSent = true
		s.pairEmitNow = true
	else
		s.pairDoneSent = false
		for _ = 1, ticks do
			if (match.phase :: string) == "over" then
				s.pairEmitNow = true
				break
			end
			local beforePhase = match.phase
			local p1 = s.pairPending[1]
			local p2 = s.pairPending[2]
			local in1 = if p1 ~= nil then { move = p1.move, fire = p1.fire } else nil
			local in2 = if p2 ~= nil then { move = p2.move, fire = p2.fire } else nil
			if p1 ~= nil then
				p1.fire = false
			end
			if p2 ~= nil then
				p2.fire = false
			end
			local evs = TwoPlayer.step(match, { in1, in2 })
			if #evs > 0 then
				appendEvents(s.pairEvents, evs)
				s.pairEmitNow = true
			end
			if match.phase ~= beforePhase then
				s.pairEmitNow = true
			end
			s.pairTicksSinceEmit += 1
		end
		if (match.phase :: string) == "over" then
			s.pairEmitNow = true
			s.pairDoneSent = true
		end
	end
	if s.pairEmitNow or s.pairTicksSinceEmit >= CannonSession.SNAPSHOT_EVERY then
		local recipients: { { playerId: string, slot: number } } = {}
		for playerId, slot in s.pairSlots do
			if s.pairReady[slot] == true then
				table.insert(recipients, { playerId = playerId, slot = slot })
			end
		end
		table.sort(recipients, function(a, b)
			return a.slot < b.slot
		end)
		for _, r in recipients do
			s.seq += 1
			table.insert(out, {
				playerId = r.playerId,
				snapshot = CannonSnapshot.fromTwoPlayer(s.seq, match, r.slot, s.pairEvents),
			})
		end
		table.clear(s.pairEvents)
		s.pairTicksSinceEmit = 0
		s.pairEmitNow = false
	end
	return out
end

function CannonSession.step(s: Session, dt: number): { Emission }
	local clampedDt = if finite(dt) and dt > 0 then math.min(dt, CannonSession.MAX_DT) else 0
	s.accumulator += clampedDt
	local stepDt = 1 / s.tickRate
	local ticks = 0
	while ticks < CannonSession.MAX_TICKS_PER_STEP and s.accumulator + 1e-9 >= stepDt do
		s.accumulator = math.max(0, s.accumulator - stepDt)
		ticks += 1
	end
	if s.accumulator >= stepDt then
		-- Prevent unbounded backlog accumulation after a stall.
		s.accumulator = 0
	end
	if s.mode == "solo" then
		return stepSolo(s, ticks)
	end
	return stepPair(s, clampedDt, ticks)
end

return CannonSession
