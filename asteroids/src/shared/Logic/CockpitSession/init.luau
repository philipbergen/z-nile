--!strict
-- CockpitSession: pure server session coordinator running fixed 60 Hz ticks for solo and pair modes,
-- with per-seat throttling, event coalescing, ready gating, ghost-free pair start, and revive resume.
local Classic = require("./Classic")
local CockpitSnapshot = require("./CockpitSnapshot")
local Pilot = require("./Pilot")
local TwoPlayer = require("./TwoPlayer")

export type Mode = "solo" | "pair"
export type Intent = { turn: number, thrust: boolean, fire: boolean, hyperspace: boolean }
export type SoloSeat = {
	playerId: string,
	run: Classic.Game,
	pending: Intent,
	events: { Classic.Event },
	ticksSinceEmit: number,
	emitNow: boolean,
	doneSent: boolean,
	ready: boolean,
}
export type Emission = { playerId: string, snapshot: CockpitSnapshot.Snapshot }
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
	pairPending: { [number]: Intent },
	pairEvents: { Classic.Event },
	pairTicksSinceEmit: number,
	pairEmitNow: boolean,
	pairDoneSent: boolean,
	pairReady: { [number]: boolean },
	pairWaitElapsed: number,
	pairStarted: boolean,
}

local CockpitSession = {}

CockpitSession.MAX_DT = 0.1
CockpitSession.MAX_TICKS_PER_STEP = 6
CockpitSession.SNAPSHOT_EVERY = 2
CockpitSession.PAIR_WAIT_SECONDS = 10

local function emptyIntent(): Intent
	return { turn = 0, thrust = false, fire = false, hyperspace = false }
end

local function appendEvents(dst: { Classic.Event }, src: { Classic.Event })
	for _, e in src do
		table.insert(dst, e)
	end
end

local function checkPairStart(s: Session)
	if s.pairStarted or s.mode ~= "pair" or s.pair == nil then
		return
	end
	local admittedCount = 0
	local readyCount = 0
	for _, slot in s.pairSlots do
		admittedCount += 1
		if s.pairReady[slot] then
			readyCount += 1
		end
	end
	if admittedCount == 2 and readyCount == 2 then
		s.pairStarted = true
	elseif admittedCount == 1 and readyCount == 1 then
		local m = s.pair
		local hasLeft = false
		for slot = 1, 2 do
			if m.pilots[slot].left then
				hasLeft = true
			end
		end
		if hasLeft then
			s.pairStarted = true
		end
	end
end

local function anyPairReady(s: Session): boolean
	for _, slot in s.pairSlots do
		if s.pairReady[slot] then
			return true
		end
	end
	return false
end

local function retireUnreadyPairSlots(s: Session)
	local m = s.pair
	if m == nil then
		return
	end
	local activeBySlot: { [number]: string } = {}
	for pid, slot in s.pairSlots do
		activeBySlot[slot] = pid
	end
	for slot = 1, 2 do
		local pid = activeBySlot[slot]
		if pid == nil or not s.pairReady[slot] then
			TwoPlayer.leave(m, slot)
			if pid ~= nil then
				s.pairSlots[pid] = nil
				s.pairReady[slot] = nil
			end
		end
	end
	s.pairStarted = true
end

function CockpitSession.new(mode: Mode, cap: number, baseSeed: number): Session
	local pair: TwoPlayer.Match? = if mode == "pair" then TwoPlayer.new(baseSeed) else nil
	return {
		mode = mode,
		cap = if mode == "pair" then math.min(cap, 2) else cap,
		tickRate = Classic.TICK_RATE,
		accumulator = 0,
		seq = 0,
		seed = baseSeed,
		nextSeed = 0,
		solo = {},
		soloOrder = {},
		pair = pair,
		pairSlots = {},
		pairPending = { [1] = emptyIntent(), [2] = emptyIntent() },
		pairEvents = {},
		pairTicksSinceEmit = 0,
		pairEmitNow = false,
		pairDoneSent = false,
		pairReady = {},
		pairWaitElapsed = 0,
		pairStarted = false,
	}
end

function CockpitSession.admit(s: Session, playerId: string): number?
	if s.mode == "solo" then
		if s.solo[playerId] ~= nil then
			return 1
		end
		if #s.soloOrder >= s.cap then
			return nil
		end
		local seed = s.seed + s.nextSeed
		s.nextSeed += 1
		s.solo[playerId] = {
			playerId = playerId,
			run = Classic.new(seed),
			pending = emptyIntent(),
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
	if s.pairStarted or s.pair == nil then
		return nil
	end
	local taken: { [number]: boolean } = {}
	local count = 0
	for _, slot in s.pairSlots do
		taken[slot] = true
		count += 1
	end
	if count >= s.cap then
		return nil
	end
	for slot = 1, 2 do
		if not taken[slot] and not s.pair.pilots[slot].left then
			s.pairSlots[playerId] = slot
			s.pairPending[slot] = emptyIntent()
			return slot
		end
	end
	return nil
end

function CockpitSession.ready(s: Session, playerId: string): boolean
	if s.mode == "solo" then
		local seat = s.solo[playerId]
		if seat == nil then
			return false
		end
		seat.ready = true
		return true
	end
	local slot = s.pairSlots[playerId]
	if slot == nil then
		return false
	end
	s.pairReady[slot] = true
	checkPairStart(s)
	return true
end

function CockpitSession.leave(s: Session, playerId: string): boolean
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
	if slot == nil or s.pair == nil then
		return false
	end
	s.pairSlots[playerId] = nil
	s.pairReady[slot] = nil
	TwoPlayer.leave(s.pair, slot)
	checkPairStart(s)
	return true
end

function CockpitSession.input(s: Session, playerId: string, raw: any): boolean
	local pending: Intent? = nil
	if s.mode == "solo" then
		local seat = s.solo[playerId]
		if seat == nil then
			return false
		end
		pending = seat.pending
	else
		local slot = s.pairSlots[playerId]
		if slot == nil then
			return false
		end
		pending = s.pairPending[slot]
	end
	local c = Pilot.controls(raw)
	if pending ~= nil then
		pending.turn = c.turn
		pending.thrust = c.thrust
		pending.fire = pending.fire or c.fire
		pending.hyperspace = pending.hyperspace or c.hyperspace
	end
	return true
end

local function isGameOver(phase: string): boolean
	return phase == "gameover"
end

local function stepSolo(s: Session, ticks: number): { Emission }
	local emissions: { Emission } = {}
	for _, pid in s.soloOrder do
		local seat = s.solo[pid]
		if seat ~= nil then
			if seat.doneSent and seat.run.phase ~= "gameover" then
				seat.doneSent = false
				seat.emitNow = true
			end
			if seat.ready and not seat.doneSent then
				for _ = 1, ticks do
					if isGameOver(seat.run.phase) then
						seat.emitNow = true
						break
					end
					local intent: Classic.Input = {
						turn = seat.pending.turn,
						thrust = seat.pending.thrust,
						fire = seat.pending.fire,
						hyperspace = seat.pending.hyperspace,
					}
					seat.pending.fire = false
					seat.pending.hyperspace = false
					local events = Classic.step(seat.run, intent)
					if #events > 0 then
						appendEvents(seat.events, events)
						seat.emitNow = true
					end
					seat.ticksSinceEmit += 1
					if seat.ticksSinceEmit >= CockpitSession.SNAPSHOT_EVERY then
						seat.emitNow = true
					end
					if isGameOver(seat.run.phase) then
						seat.emitNow = true
						break
					end
				end
				if seat.emitNow then
					s.seq += 1
					table.insert(emissions, {
						playerId = pid,
						snapshot = CockpitSnapshot.fromClassic(s.seq, seat.run, seat.events),
					})
					seat.events = {}
					seat.ticksSinceEmit = 0
					seat.emitNow = false
					if isGameOver(seat.run.phase) then
						seat.doneSent = true
					end
				end
			end
		end
	end
	return emissions
end

local function stepPair(s: Session, clampedDt: number, ticks: number): { Emission }
	local m = s.pair
	if m == nil then
		return {}
	end
	if not s.pairStarted then
		if anyPairReady(s) then
			s.pairWaitElapsed += clampedDt
			if s.pairWaitElapsed >= CockpitSession.PAIR_WAIT_SECONDS then
				retireUnreadyPairSlots(s)
			end
		end
		if not s.pairStarted then
			return {}
		end
	end
	if s.pairDoneSent and m.phase ~= "gameover" then
		s.pairDoneSent = false
		s.pairEmitNow = true
	end
	if s.pairDoneSent then
		return {}
	end
	for _ = 1, ticks do
		if isGameOver(m.phase) then
			s.pairEmitNow = true
			break
		end
		local p1 = s.pairPending[1]
		local p2 = s.pairPending[2]
		local inputs: { Classic.Input? } = {
			{
				turn = p1.turn,
				thrust = p1.thrust,
				fire = p1.fire,
				hyperspace = p1.hyperspace,
			},
			{
				turn = p2.turn,
				thrust = p2.thrust,
				fire = p2.fire,
				hyperspace = p2.hyperspace,
			},
		}
		p1.fire = false
		p1.hyperspace = false
		p2.fire = false
		p2.hyperspace = false
		local events = TwoPlayer.step(m, inputs)
		if #events > 0 then
			appendEvents(s.pairEvents, events)
			s.pairEmitNow = true
		end
		s.pairTicksSinceEmit += 1
		if s.pairTicksSinceEmit >= CockpitSession.SNAPSHOT_EVERY then
			s.pairEmitNow = true
		end
		if isGameOver(m.phase) then
			s.pairEmitNow = true
			break
		end
	end
	local emissions: { Emission } = {}
	if s.pairEmitNow then
		local ordered: { { playerId: string, slot: number } } = {}
		for pid, slot in s.pairSlots do
			table.insert(ordered, { playerId = pid, slot = slot })
		end
		table.sort(ordered, function(a, b)
			return a.slot < b.slot
		end)
		for _, entry in ordered do
			s.seq += 1
			table.insert(emissions, {
				playerId = entry.playerId,
				snapshot = CockpitSnapshot.fromTwoPlayer(s.seq, m, entry.slot, s.pairEvents),
			})
		end
		s.pairEvents = {}
		s.pairTicksSinceEmit = 0
		s.pairEmitNow = false
		if isGameOver(m.phase) then
			s.pairDoneSent = true
		end
	end
	return emissions
end

function CockpitSession.step(s: Session, dt: number): { Emission }
	local clamped = if type(dt) == "number"
			and dt == dt
			and math.abs(dt) ~= math.huge
			and dt > 0
		then math.min(dt, CockpitSession.MAX_DT)
		else 0
	local stepDt = 1 / s.tickRate
	s.accumulator += clamped
	local ticks = 0
	while ticks < CockpitSession.MAX_TICKS_PER_STEP and s.accumulator + 1e-9 >= stepDt do
		s.accumulator = math.max(0, s.accumulator - stepDt)
		ticks += 1
	end
	if s.accumulator >= stepDt then
		s.accumulator = 0
	end
	if s.mode == "solo" then
		return stepSolo(s, ticks)
	end
	return stepPair(s, clamped, ticks)
end

function CockpitSession.finished(s: Session): boolean
	if s.mode == "solo" then
		return false
	end
	return s.pair ~= nil and s.pair.phase == "gameover"
end

return CockpitSession
