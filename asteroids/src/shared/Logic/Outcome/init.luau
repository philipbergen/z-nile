--!strict
-- Outcome: pure leaf state machine for one player's post-run revive offer, countdown hold,
-- 30 s receipt wait, decline, leave-immediate submission, arrival refusal, overlay text,
-- key maps, and rank/miss tracking. Zero requires; zero engine words.
export type Phase = "playing" | "offer" | "gameover"
export type TravelPhase = "idle" | "going" | "cooling"
export type Trip = { phase: TravelPhase, configured: boolean }
export type State = {
	phase: Phase,
	offerTicks: number,
	timer: number,
	held: boolean,
	waiting: number,
	score: number,
	wave: number,
	revives: number,
	refused: boolean,
}
export type Event = {
	kind: string,
	ticks: number?,
	score: number?,
	level: number?,
	revives: number?,
}
export type OfferReport = { mode: string?, held: number }
export type Overlay = {
	banner: string?,
	detail: string?,
	fade: number,
	prompt: string?,
	revivesLine: string?,
	offer: boolean,
	tap: boolean,
	cursor: boolean,
}
export type RankView = {
	over: number,
	rank: number?,
	pending: number?,
	pendingRun: number?,
	missed: number?,
	pendingMissed: number?,
}

local Outcome = {}

Outcome.TITLE = "asteroids"
Outcome.TICK_RATE = 60
Outcome.OFFER_TICKS = 600
Outcome.RECEIPT_WAIT_TICKS = 1800
Outcome.REVIVE_LIVES = 3
Outcome.RETURN_PRIORITY = 2400
Outcome.OFFER_PRIORITY = 2600
Outcome.FADE_MAX = 0.6
Outcome.NO_REPORT = table.freeze({ phase = "idle", configured = true } :: Trip)
Outcome.PROMPT = table.freeze({
	idle = "TAP TO RETURN TO THE PORTAL",
	going = "RETURNING TO THE PORTAL...",
	cooling = "Could not return. Try again in a moment.",
	unset = "The portal is not set up yet.",
})
Outcome.OFFER = table.freeze({
	buy = "REVIVE",
	no = "END GAME",
	price = "1 R$",
	held = "YOU HOLD A REVIVE",
	test = "1 R$ (TEST: NOTHING IS CHARGED)",
	closed = "STORE UNAVAILABLE",
})
Outcome.OFFER_KEYS = table.freeze({
	ask = table.freeze({ "Return", "KeypadEnter", "ButtonA" }),
	decline = table.freeze({ "Backspace", "ButtonB" }),
})
Outcome.RETURN_KEYS = table.freeze({ "Return", "KeypadEnter", "ButtonA" })

local function validNonNegWhole(v: any): boolean
	return type(v) == "number" and v == v and math.abs(v) ~= math.huge and v >= 0 and v % 1 == 0
end

local function validPosWhole(v: any): boolean
	return type(v) == "number" and v == v and math.abs(v) ~= math.huge and v >= 1 and v % 1 == 0
end

function Outcome.new(offerTicks: number?): State
	local ticks = if validNonNegWhole(offerTicks) then offerTicks :: number else 0
	return {
		phase = "playing",
		offerTicks = ticks,
		timer = 0,
		held = false,
		waiting = 0,
		score = 0,
		wave = 1,
		revives = 0,
		refused = false,
	}
end

function Outcome.allowOffer(s: State, ticks: number)
	if validNonNegWhole(ticks) then
		s.offerTicks = ticks
	end
end

local function overEvent(s: State): Event
	return { kind = "GameOver", score = s.score, level = s.wave, revives = s.revives }
end

function Outcome.onRunOver(s: State, score: number, wave: number, revives: number): { Event }
	if s.phase ~= "playing" or s.refused then
		return {}
	end
	s.score = score
	s.wave = wave
	s.revives = revives
	if s.offerTicks > 0 then
		s.phase = "offer"
		s.timer = s.offerTicks
		s.held = false
		s.waiting = 0
		return { { kind = "Offer", ticks = s.offerTicks } }
	end
	s.phase = "gameover"
	s.timer = 0
	s.held = false
	s.waiting = 0
	return { overEvent(s) }
end

function Outcome.tick(s: State): { Event }
	if s.phase ~= "offer" then
		return {}
	end
	if s.waiting > 0 then
		s.waiting -= 1
		if s.waiting <= 0 then
			s.waiting = 0
			s.held = false
		end
		return {}
	end
	if s.held then
		return {}
	end
	s.timer -= 1
	if s.timer <= 0 then
		s.phase = "gameover"
		s.timer = 0
		s.held = false
		s.waiting = 0
		return { overEvent(s) }
	end
	return {}
end

function Outcome.offering(s: State): boolean
	return s.phase == "offer"
end

function Outcome.holding(s: State): boolean
	return s.held
end

function Outcome.isOver(s: State): boolean
	return s.phase == "gameover"
end

function Outcome.hold(s: State, on: boolean)
	if s.phase ~= "offer" then
		return
	end
	if on then
		s.held = true
	else
		s.held = false
		s.waiting = 0
	end
end

function Outcome.awaitReceipt(s: State)
	if s.phase ~= "offer" then
		return
	end
	s.held = true
	s.waiting = Outcome.RECEIPT_WAIT_TICKS
end

function Outcome.decline(s: State): boolean
	if s.phase ~= "offer" then
		return false
	end
	s.timer = 1
	s.held = false
	s.waiting = 0
	return true
end

function Outcome.revive(s: State, revives: number?): boolean
	if s.phase ~= "offer" then
		return false
	end
	s.phase = "playing"
	s.timer = 0
	s.held = false
	s.waiting = 0
	if validNonNegWhole(revives) then
		s.revives = revives :: number
	else
		s.revives += 1
	end
	return true
end

function Outcome.leave(s: State): { Event }
	if s.phase ~= "offer" or s.refused then
		return {}
	end
	s.phase = "gameover"
	s.timer = 0
	s.held = false
	s.waiting = 0
	return { overEvent(s) }
end

function Outcome.refuse(s: State)
	s.phase = "gameover"
	s.offerTicks = 0
	s.timer = 0
	s.held = false
	s.waiting = 0
	s.refused = true
end

function Outcome.offerSeconds(timer: number): number
	if type(timer) ~= "number" or timer ~= timer or timer <= 0 then
		return 0
	end
	return math.ceil(timer / Outcome.TICK_RATE)
end

function Outcome.offerPrice(report: OfferReport?): string
	if report ~= nil and report.held > 0 then
		return Outcome.OFFER.held
	end
	if report ~= nil and report.mode == "closed" then
		return Outcome.OFFER.closed
	end
	if report ~= nil and report.mode == "live" then
		return Outcome.OFFER.price
	end
	return Outcome.OFFER.test
end

function Outcome.offerKey(name: string): ("ask" | "decline")?
	if name == "Return" or name == "KeypadEnter" or name == "ButtonA" then
		return "ask"
	elseif name == "Backspace" or name == "ButtonB" then
		return "decline"
	end
	return nil
end

function Outcome.isReturnKey(name: string): boolean
	return name == "Return" or name == "KeypadEnter" or name == "ButtonA"
end

function Outcome.revivesText(revives: any): string
	if validNonNegWhole(revives) then
		return string.format("REVIVES %d", revives :: number)
	end
	return "REVIVES 0"
end

function Outcome.overlay(s: State, trip: Trip?): Overlay
	if s.phase == "offer" then
		return {
			banner = "REVIVE?",
			detail = string.format("SCORE %d   WAVE %d", s.score, s.wave),
			prompt = string.format("3 NEW LIVES   %d", Outcome.offerSeconds(s.timer)),
			revivesLine = Outcome.revivesText(s.revives),
			fade = Outcome.FADE_MAX,
			offer = true,
			tap = false,
			cursor = true,
		}
	elseif s.phase == "gameover" then
		local t: Trip = trip or Outcome.NO_REPORT
		local prompt: string
		if not t.configured then
			prompt = Outcome.PROMPT.unset
		elseif t.phase == "going" then
			prompt = Outcome.PROMPT.going
		elseif t.phase == "cooling" then
			prompt = Outcome.PROMPT.cooling
		else
			prompt = Outcome.PROMPT.idle
		end
		return {
			banner = "GAME OVER",
			detail = string.format("SCORE %d   WAVE %d", s.score, s.wave),
			prompt = prompt,
			revivesLine = Outcome.revivesText(s.revives),
			fade = Outcome.FADE_MAX,
			offer = false,
			tap = t.configured and t.phase == "idle",
			cursor = true,
		}
	end
	return { fade = 0, offer = false, tap = false, cursor = false }
end

function Outcome.rankLine(rank: number?): string?
	if validPosWhole(rank) then
		return string.format("ALL-TIME #%d", rank :: number)
	end
	return nil
end

function Outcome.missLine(top: number?): string?
	if validPosWhole(top) then
		return string.format("NOT IN THE ALL-TIME TOP %d", top :: number)
	end
	return nil
end

function Outcome.newRankView(): RankView
	return {
		over = 0,
		rank = nil,
		pending = nil,
		pendingRun = nil,
		missed = nil,
		pendingMissed = nil,
	}
end

function Outcome.follow(view: RankView, isOver: boolean, wasOver: boolean): (RankView, boolean)
	if isOver and not wasOver then
		local nextOver = view.over + 1
		local matchedRank = if view.pendingRun == nextOver then view.pending else nil
		local matchedMiss = if view.pendingRun == nextOver then view.pendingMissed else nil
		return {
			over = nextOver,
			rank = matchedRank,
			pending = nil,
			pendingRun = nil,
			missed = matchedMiss,
			pendingMissed = nil,
		},
			true
	elseif not isOver and wasOver then
		return {
			over = view.over,
			rank = nil,
			pending = view.pending,
			pendingRun = view.pendingRun,
			missed = nil,
			pendingMissed = view.pendingMissed,
		},
			false
	end
	return view, wasOver
end

function Outcome.hearRank(view: RankView, run: number, rank: number?, isOver: boolean): RankView
	if not validPosWhole(run) then
		return view
	end
	if isOver and run == view.over then
		return {
			over = view.over,
			rank = rank,
			pending = view.pending,
			pendingRun = view.pendingRun,
			missed = nil,
			pendingMissed = view.pendingMissed,
		}
	elseif run == view.over + 1 then
		return {
			over = view.over,
			rank = view.rank,
			pending = rank,
			pendingRun = run,
			missed = view.missed,
			pendingMissed = nil,
		}
	end
	return view
end

function Outcome.hearMiss(view: RankView, run: number, top: number?, isOver: boolean): RankView
	if not validPosWhole(run) then
		return view
	end
	if isOver and run == view.over then
		return {
			over = view.over,
			rank = nil,
			pending = view.pending,
			pendingRun = view.pendingRun,
			missed = top,
			pendingMissed = view.pendingMissed,
		}
	elseif run == view.over + 1 then
		return {
			over = view.over,
			rank = view.rank,
			pending = nil,
			pendingRun = run,
			missed = view.missed,
			pendingMissed = top,
		}
	end
	return view
end

function Outcome.shownRank(view: RankView, isOver: boolean): string?
	if not isOver then
		return nil
	end
	if view.rank ~= nil then
		return Outcome.rankLine(view.rank)
	end
	if view.missed ~= nil then
		return Outcome.missLine(view.missed)
	end
	return nil
end

return Outcome
