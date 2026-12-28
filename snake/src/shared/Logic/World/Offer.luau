--!strict
-- Pure revive-offer state machine and overlay text helpers for Snake (f0215).
-- Leaf module: zero requires, shared by both solo and arena runs.
export type Phase = "playing" | "offer" | "gameover"
export type Mode = "solo" | "arena"
export type Status = "idle" | "going" | "cooling"
export type Trip = { phase: Status, configured: boolean }
export type PayReport = { mode: string?, held: number }
export type RankView = {
	over: number,
	rank: number?,
	missed: number?,
	pending: number?,
	pendingRun: number?,
	pendingMissed: number?,
}
export type Offer = {
	phase: Phase,
	mode: Mode,
	timer: number,
	holding: boolean,
	awaiting: boolean,
	awaitTimer: number,
	allowed: boolean,
	score: number,
	map: number,
	revives: number,
	emitted: boolean,
}
export type StepEvent = { kind: string, score: number, level: number, revives: number }
export type Overlay = {
	phase: Phase,
	banner: string?,
	detail: string?,
	prompt: string?,
	priceText: string?,
	revivesText: string?,
	rankText: string?,
	offer: boolean,
	gameover: boolean,
	tap: boolean,
	cursor: boolean,
}

local Offer = {}

Offer.OFFER_SECONDS = 10
Offer.AWAIT_SECONDS = 30
Offer.LEAVE_WINDOW = 90
Offer.KEYS = table.freeze({
	ask = table.freeze({ "Return", "KeypadEnter", "ButtonA" }),
	decline = table.freeze({ "Backspace", "ButtonB" }),
})
Offer.RETURN_KEYS = table.freeze({ "Return", "KeypadEnter", "ButtonA" })
Offer.TEXT = table.freeze({
	buy = "REVIVE",
	no = "END GAME",
	title = "REVIVE?",
	over = "GAME OVER",
	price = "1 R$",
	held = "YOU HOLD A REVIVE",
	test = "1 R$ (TEST: NOTHING IS CHARGED)",
	closed = "STORE UNAVAILABLE",
})
Offer.PROMPT = table.freeze({
	idle = "TAP TO RETURN TO THE PORTAL",
	going = "RETURNING TO THE PORTAL...",
	cooling = "Could not return. Try again in a moment.",
	unset = "The portal is not set up yet.",
})

local EPS = 1e-9

local function emitOver(o: Offer): { StepEvent }
	if o.emitted then
		return {}
	end
	o.emitted = true
	return {
		{
			kind = "GameOver",
			score = o.score,
			level = math.max(1, math.floor(o.map)),
			revives = o.revives,
		},
	}
end

function Offer.new(mode: Mode): Offer
	return {
		phase = "playing",
		mode = mode,
		timer = 0,
		holding = false,
		awaiting = false,
		awaitTimer = 0,
		allowed = false,
		score = 0,
		map = 1,
		revives = 0,
		emitted = false,
	}
end

function Offer.allow(o: Offer)
	o.allowed = true
end

function Offer.onOver(o: Offer, score: number, map: number): { StepEvent }
	if o.emitted or o.phase == "gameover" then
		return {}
	end
	o.score = score
	o.map = math.max(1, math.floor(map))
	o.holding = false
	o.awaiting = false
	o.awaitTimer = 0
	if o.allowed then
		o.phase = "offer"
		o.timer = Offer.OFFER_SECONDS
		return {}
	end
	o.phase = "gameover"
	o.timer = 0
	return emitOver(o)
end

function Offer.hold(o: Offer, on: boolean)
	o.holding = on
	if not on then
		o.awaiting = false
		o.awaitTimer = 0
	end
end

function Offer.awaitReceipt(o: Offer)
	o.holding = true
	o.awaiting = true
	o.awaitTimer = Offer.AWAIT_SECONDS
end

function Offer.decline(o: Offer): { StepEvent }
	if o.phase ~= "offer" then
		return {}
	end
	o.phase = "gameover"
	o.timer = 0
	o.holding = false
	o.awaiting = false
	o.awaitTimer = 0
	return emitOver(o)
end

function Offer.revive(o: Offer): boolean
	if o.phase ~= "offer" then
		return false
	end
	o.phase = "playing"
	o.timer = 0
	o.holding = false
	o.awaiting = false
	o.awaitTimer = 0
	o.revives += 1
	o.emitted = false
	return true
end

function Offer.refund(o: Offer)
	o.revives = math.max(0, o.revives - 1)
end

function Offer.left(o: Offer): { StepEvent }
	if o.phase ~= "offer" then
		return {}
	end
	o.phase = "gameover"
	o.timer = 0
	o.holding = false
	o.awaiting = false
	o.awaitTimer = 0
	return emitOver(o)
end

function Offer.refuse(o: Offer)
	o.phase = "gameover"
	o.timer = 0
	o.holding = false
	o.awaiting = false
	o.awaitTimer = 0
	o.emitted = true
end

function Offer.tick(o: Offer, dt: number): { StepEvent }
	if o.phase ~= "offer" then
		return {}
	end
	if type(dt) ~= "number" or dt ~= dt or dt == math.huge or dt == -math.huge or dt <= 0 then
		return {}
	end
	if o.holding then
		if o.awaiting then
			o.awaitTimer -= dt
			if o.awaitTimer <= EPS then
				o.awaitTimer = 0
				o.awaiting = false
				o.holding = false
			end
		end
		return {}
	end
	o.timer -= dt
	if o.timer <= EPS then
		o.timer = 0
		o.phase = "gameover"
		return emitOver(o)
	end
	return {}
end

function Offer.validatePayload(kind: any): boolean
	return kind == "ask" or kind == "decline"
end

function Offer.key(name: string): ("ask" | "decline")?
	if table.find(Offer.KEYS.ask, name) ~= nil then
		return "ask"
	end
	if table.find(Offer.KEYS.decline, name) ~= nil then
		return "decline"
	end
	return nil
end

function Offer.isReturnKey(name: string): boolean
	return table.find(Offer.RETURN_KEYS, name) ~= nil
end

function Offer.priceText(report: PayReport?): string
	if report == nil then
		return Offer.TEXT.test
	end
	if report.held > 0 then
		return Offer.TEXT.held
	end
	if report.mode == "closed" then
		return Offer.TEXT.closed
	end
	if report.mode == "live" then
		return Offer.TEXT.price
	end
	return Offer.TEXT.test
end

function Offer.revivesLine(revives: number?): string
	local n = if type(revives) == "number" and revives > 0 then math.floor(revives) else 0
	return `REVIVES {n}`
end

function Offer.rankLine(rank: number?): string?
	if type(rank) ~= "number" or rank < 1 then
		return nil
	end
	return `ALL-TIME #{math.floor(rank)}`
end

function Offer.missLine(top: number?): string?
	if type(top) ~= "number" or top < 1 then
		return nil
	end
	return `NOT IN THE ALL-TIME TOP {math.floor(top)}`
end

function Offer.follow(view: RankView, gameOver: boolean, wasOver: boolean): (RankView, boolean)
	local nextView: RankView = {
		over = view.over,
		rank = view.rank,
		missed = view.missed,
		pending = view.pending,
		pendingRun = view.pendingRun,
		pendingMissed = view.pendingMissed,
	}
	if gameOver and not wasOver then
		nextView.over += 1
		if nextView.pendingRun == nextView.over then
			nextView.rank = nextView.pending
			nextView.missed = nextView.pendingMissed
			nextView.pending = nil
			nextView.pendingRun = nil
			nextView.pendingMissed = nil
		else
			nextView.rank = nil
			nextView.missed = nil
		end
	elseif not gameOver and wasOver then
		nextView.rank = nil
		nextView.missed = nil
	end
	return nextView, gameOver
end

function Offer.hearRank(view: RankView, run: number, rank: number?, gameOver: boolean): RankView
	local nextView: RankView = {
		over = view.over,
		rank = view.rank,
		missed = view.missed,
		pending = view.pending,
		pendingRun = view.pendingRun,
		pendingMissed = view.pendingMissed,
	}
	if gameOver and run == nextView.over then
		nextView.rank = rank
		nextView.missed = nil
	elseif run > nextView.over then
		nextView.pending = rank
		nextView.pendingRun = run
		nextView.pendingMissed = nil
	end
	return nextView
end

function Offer.hearMiss(view: RankView, run: number, top: number?, gameOver: boolean): RankView
	local nextView: RankView = {
		over = view.over,
		rank = view.rank,
		missed = view.missed,
		pending = view.pending,
		pendingRun = view.pendingRun,
		pendingMissed = view.pendingMissed,
	}
	if gameOver and run == nextView.over then
		nextView.rank = nil
		nextView.missed = top
	elseif run > nextView.over then
		nextView.pending = nil
		nextView.pendingRun = run
		nextView.pendingMissed = top
	end
	return nextView
end

function Offer.shownRank(view: RankView, gameOver: boolean): string?
	if not gameOver then
		return nil
	end
	if view.rank ~= nil then
		return Offer.rankLine(view.rank)
	end
	if view.missed ~= nil then
		return Offer.missLine(view.missed)
	end
	return nil
end

function Offer.overlay(o: Offer, trip: Trip?, pay: PayReport?, rankText: string?): Overlay
	if o.phase == "offer" then
		return {
			phase = "offer",
			banner = Offer.TEXT.title,
			detail = `SCORE {o.score}   MAP {o.map}`,
			prompt = nil,
			priceText = Offer.priceText(pay),
			revivesText = Offer.revivesLine(o.revives),
			rankText = nil,
			offer = true,
			gameover = false,
			tap = false,
			cursor = true,
		}
	elseif o.phase == "gameover" then
		local prompt: string
		local tap = false
		if trip == nil or not trip.configured then
			prompt = Offer.PROMPT.unset
		elseif trip.phase == "going" then
			prompt = Offer.PROMPT.going
		elseif trip.phase == "cooling" then
			prompt = Offer.PROMPT.cooling
		else
			prompt = Offer.PROMPT.idle
			tap = true
		end
		return {
			phase = "gameover",
			banner = Offer.TEXT.over,
			detail = `SCORE {o.score}   MAP {o.map}`,
			prompt = prompt,
			priceText = nil,
			revivesText = Offer.revivesLine(o.revives),
			rankText = rankText,
			offer = false,
			gameover = true,
			tap = tap,
			cursor = true,
		}
	end
	return {
		phase = "playing",
		banner = nil,
		detail = nil,
		prompt = nil,
		priceText = nil,
		revivesText = nil,
		rankText = nil,
		offer = false,
		gameover = false,
		tap = false,
		cursor = false,
	}
end

return Offer
