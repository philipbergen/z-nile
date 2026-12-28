--!strict
-- BeatCue: pure audio-visual cue state for Invaders (f0218). Cycles the 4-note march beat
-- speeding up as the formation thins, ignores opponent march/hit events, and tracks mystery
-- ship activity and viewer hit-flash timer.
export type Cue = {
	kind: string,
	note: number?,
	rate: number?,
	gapSeconds: number?,
	player: number?,
	points: number?,
}
export type State = {
	viewer: number,
	note: number,
	mysteryActive: boolean,
	hitFlash: number,
}
export type RuleEvent = {
	kind: string,
	player: number?,
	interval: number?,
	points: number?,
}

local BeatCue = {}
BeatCue.TICK_RATE = 60
BeatCue.BASE_INTERVAL = 55
BeatCue.HIT_FLASH_SECONDS = 0.25
BeatCue.NOTE_COUNT = 4

local function finite(v: any): boolean
	return type(v) == "number" and v == v and v ~= math.huge and v ~= -math.huge
end

function BeatCue.new(viewer: number): State
	return {
		viewer = viewer,
		note = 0,
		mysteryActive = false,
		hitFlash = 0,
	}
end

function BeatCue.beatFor(interval: number, tickRate: number?): { gapSeconds: number, rate: number }
	local tr = if tickRate ~= nil and finite(tickRate) and tickRate > 0 then tickRate else BeatCue.TICK_RATE
	local iv = if finite(interval) and interval > 1 then interval else 1
	return {
		gapSeconds = iv / tr,
		rate = math.clamp(BeatCue.BASE_INTERVAL / iv, 0.5, 4),
	}
end

function BeatCue.apply(s: State, events: { RuleEvent }): { Cue }
	local out: { Cue } = {}
	for _, ev in events do
		local kind = ev.kind
		local mine = ev.player == nil or ev.player == s.viewer
		if kind == "March" or kind == "Advance" then
			if mine then
				s.note = s.note % BeatCue.NOTE_COUNT + 1
				local b = BeatCue.beatFor(ev.interval or BeatCue.BASE_INTERVAL)
				table.insert(out, {
					kind = "beat",
					note = s.note,
					rate = b.rate,
					gapSeconds = b.gapSeconds,
				})
			end
		elseif kind == "MysteryAppear" then
			s.mysteryActive = true
			table.insert(out, { kind = "mysteryAppear" })
		elseif kind == "MysteryLeave" then
			s.mysteryActive = false
			table.insert(out, { kind = "mysteryLeave" })
		elseif kind == "MysteryHit" then
			s.mysteryActive = false
			table.insert(out, { kind = "mysteryHit", player = ev.player, points = ev.points })
		elseif kind == "WaveClear" then
			s.mysteryActive = false
			table.insert(out, { kind = "waveClear" })
		elseif kind == "CannonHit" then
			if mine then
				s.hitFlash = BeatCue.HIT_FLASH_SECONDS
			end
			table.insert(out, { kind = "cannonHit", player = ev.player })
		elseif kind == "PlayerFire" then
			table.insert(out, { kind = "playerFire", player = ev.player })
		elseif kind == "AlienHit" then
			table.insert(out, { kind = "alienHit", player = ev.player, points = ev.points })
		elseif kind == "FlyOff" then
			table.insert(out, { kind = "flyOff", player = ev.player })
		end
	end
	return out
end

function BeatCue.tick(s: State, dt: number)
	if not finite(dt) or dt <= 0 then
		return
	end
	s.hitFlash = math.max(0, s.hitFlash - dt)
end

return BeatCue
