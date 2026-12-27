--!strict
-- RunEnd: pure state machine for end-of-run revive offers, pre-arrival death holds,
-- bounded receipt waits, board submission triggers, pair retirement, and portal return (f0219).
-- Zero engine words in this module.

export type Mode = "solo" | "pair"
export type Reason = "lives" | "invasion"
export type Phase = "playing" | "offer" | "over"
export type Arrival = "pending" | "allowed" | "refused"
export type Snapshot = { score: number, wave: number, revives: number, reason: Reason }
export type Event = {
	kind: "Offer" | "Revive" | "Submit" | "Retire",
	run: number?,
	score: number?,
	wave: number?,
	revives: number?,
	reason: Reason?,
	ticks: number?,
}
export type View = {
	phase: Phase,
	reason: Reason?,
	score: number,
	wave: number,
	revives: number,
	secondsLeft: number,
	held: boolean,
	waitingReceipt: boolean,
	price: string,
	canReturn: boolean,
}
export type State = {
	mode: Mode,
	phase: Phase,
	arrival: Arrival,
	waitingArrival: boolean,
	offerTicks: number,
	timer: number,
	held: boolean,
	waiting: number,
	run: number,
	snapshot: Snapshot?,
	submitted: boolean,
	retired: boolean,
	refused: boolean,
	left: boolean,
}

local RunEnd = {}
RunEnd.TICK_RATE = 60
RunEnd.OFFER_TICKS = 600 -- 10 s at 60 Hz
RunEnd.RECEIPT_WAIT_TICKS = 1800 -- 30 s at 60 Hz
RunEnd.REVIVE_LIVES = 3
RunEnd.RETURN_PRIORITY = 1000 -- strictly below OFFER_PRIORITY
RunEnd.OFFER_PRIORITY = 2000 -- strictly below TestPurchase.PRIORITY (3000)

local function whole(v: any): boolean
	return type(v) == "number" and v == v and v ~= math.huge and v ~= -math.huge and v == math.floor(v)
end

local function cloneSnapshot(snap: Snapshot): Snapshot
	return {
		score = snap.score,
		wave = snap.wave,
		revives = snap.revives,
		reason = snap.reason,
	}
end

local function emitFinish(s: State, allowSubmit: boolean): { Event }
	local events: { Event } = {}
	local snap = s.snapshot
	if allowSubmit and snap ~= nil and not s.submitted and not s.refused then
		s.submitted = true
		table.insert(events, {
			kind = "Submit",
			run = s.run,
			score = snap.score,
			wave = snap.wave,
			revives = snap.revives,
			reason = snap.reason,
		})
	end
	if s.mode == "pair" and not s.retired then
		s.retired = true
		table.insert(events, { kind = "Retire" })
	end
	return events
end

function RunEnd.new(mode: Mode, offerTicks: number?): State
	if mode ~= "solo" and mode ~= "pair" then
		error(`RunEnd.new: invalid mode "{tostring(mode)}"`, 2)
	end
	local arrival: Arrival = "pending"
	local resolvedTicks = 0
	if offerTicks ~= nil then
		if not whole(offerTicks) or offerTicks < 0 then
			error(`RunEnd.new: offerTicks must be a whole number >= 0`, 2)
		end
		arrival = "allowed"
		resolvedTicks = offerTicks
	end
	return {
		mode = mode,
		phase = "playing",
		arrival = arrival,
		waitingArrival = false,
		offerTicks = resolvedTicks,
		timer = 0,
		held = false,
		waiting = 0,
		run = 1,
		snapshot = nil,
		submitted = false,
		retired = false,
		refused = false,
		left = false,
	}
end

function RunEnd.validSnapshot(raw: any): boolean
	if type(raw) ~= "table" then
		return false
	end
	return whole(raw.score)
		and raw.score >= 0
		and whole(raw.wave)
		and raw.wave >= 1
		and whole(raw.revives)
		and raw.revives >= 0
		and (raw.reason == "lives" or raw.reason == "invasion")
end

function RunEnd.allowOffer(s: State, ticks: number): (boolean, { Event })
	if s.refused or s.left or not whole(ticks) or ticks < 0 then
		return false, {}
	end
	s.offerTicks = ticks
	s.arrival = "allowed"
	if s.waitingArrival then
		s.waitingArrival = false
		s.held = false
		s.waiting = 0
		if ticks > 0 then
			s.timer = ticks
			local snap = s.snapshot
			return true,
				{ { kind = "Offer", ticks = ticks, reason = if snap ~= nil then snap.reason else nil } }
		end
		s.timer = 0
		s.phase = "over"
		return true, emitFinish(s, true)
	end
	return true, {}
end

function RunEnd.enterGameOver(s: State, snap: Snapshot): (boolean, { Event })
	if s.phase ~= "playing" or not RunEnd.validSnapshot(snap) then
		return false, {}
	end
	if s.arrival == "refused" then
		return false, {}
	end
	local copy = cloneSnapshot(snap)
	s.snapshot = copy
	if s.arrival == "pending" then
		s.phase = "offer"
		s.waitingArrival = true
		s.held = true
		s.timer = 0
		s.waiting = 0
		return true, {}
	end
	if s.offerTicks > 0 then
		s.phase = "offer"
		s.waitingArrival = false
		s.timer = s.offerTicks
		s.held = false
		s.waiting = 0
		return true, { { kind = "Offer", ticks = s.offerTicks, reason = copy.reason } }
	end
	s.phase = "over"
	s.waitingArrival = false
	s.timer = 0
	s.held = false
	s.waiting = 0
	return true, emitFinish(s, true)
end

function RunEnd.hold(s: State, on: boolean)
	if s.phase ~= "offer" or s.waitingArrival then
		return
	end
	if on then
		s.held = true
	else
		s.held = false
		s.waiting = 0
	end
end

function RunEnd.awaitReceipt(s: State)
	if s.phase ~= "offer" or s.waitingArrival then
		return
	end
	s.held = true
	s.waiting = RunEnd.RECEIPT_WAIT_TICKS
end

function RunEnd.decline(s: State): boolean
	if s.phase ~= "offer" or s.waitingArrival then
		return false
	end
	s.timer = 1
	s.held = false
	s.waiting = 0
	return true
end

function RunEnd.revive(s: State): (boolean, { Event })
	if s.phase ~= "offer" or s.waitingArrival then
		return false, {}
	end
	s.phase = "playing"
	s.timer = 0
	s.held = false
	s.waiting = 0
	s.snapshot = nil
	s.submitted = false
	s.retired = false
	return true, { { kind = "Revive" } }
end

function RunEnd.leave(s: State): { Event }
	local allowSubmit = not s.waitingArrival
	s.left = true
	s.waitingArrival = false
	s.phase = "over"
	s.timer = 0
	s.held = false
	s.waiting = 0
	return emitFinish(s, allowSubmit)
end

function RunEnd.refuse(s: State): { Event }
	s.refused = true
	s.submitted = true
	s.arrival = "refused"
	s.waitingArrival = false
	s.offerTicks = 0
	s.timer = 0
	s.held = false
	s.waiting = 0
	s.phase = "over"
	return emitFinish(s, false)
end

function RunEnd.step(s: State): { Event }
	if s.phase ~= "offer" or s.waitingArrival then
		return {}
	end
	if s.waiting > 0 then
		s.waiting -= 1
		if s.waiting == 0 then
			s.held = false
		end
		return {}
	end
	if s.held then
		return {}
	end
	s.timer -= 1
	if s.timer <= 0 then
		s.timer = 0
		s.phase = "over"
		return emitFinish(s, true)
	end
	return {}
end

function RunEnd.canReturn(s: State): boolean
	return s.phase == "over" and not s.refused and not s.left
end

function RunEnd.view(s: State, price: string): View
	local snap = s.snapshot
	local secondsLeft = if s.phase == "offer" and not s.waitingArrival
		then math.ceil(math.max(0, s.timer) / RunEnd.TICK_RATE)
		else 0
	return {
		phase = s.phase,
		reason = if snap ~= nil then snap.reason else nil,
		score = if snap ~= nil then snap.score else 0,
		wave = if snap ~= nil then snap.wave else 0,
		revives = if snap ~= nil then snap.revives else 0,
		secondsLeft = secondsLeft,
		held = s.held,
		waitingReceipt = s.waiting > 0,
		price = price,
		canReturn = RunEnd.canReturn(s),
	}
end

function RunEnd.offerPrice(mode: string?, status: { revives: number }?, price: string): string
	if status ~= nil and status.revives >= 1 then
		if status.revives > 1 then
			return `USE 1 HELD REVIVE ({status.revives} HELD)`
		end
		return "USE 1 HELD REVIVE"
	end
	if mode == "closed" then
		return "REVIVES UNAVAILABLE"
	end
	if mode == "test" then
		return `{price} (TEST)`
	end
	return price
end

function RunEnd.rankText(known: boolean, rank: number?, missed: number?): string
	if not known then
		return "RANKING..."
	end
	if rank ~= nil then
		return `RANK #{rank}`
	end
	if missed ~= nil then
		return `OUTSIDE TOP {missed}`
	end
	return "UNRANKED"
end

return RunEnd
