--!strict
-- StartLevel (f0396): pure start-level picker rules for Pickman's card in the portal. Matches Pickman's Best
-- DataStore wire format ("PickmanBest": { best, next }), computes picker visibility/stepping within 1..best,
-- maps non-conflicting keyboard/gamepad keys, formats button labels, and lays out ◀ | PLAY LEVEL n | ▶ inside the
-- card's Buttons slot.

export type Record = { best: number, next: number? }
export type Picker = { shown: boolean, level: number, down: boolean, up: boolean }
export type Slot = { x: number, y: number, width: number, height: number }
export type Slots = { down: Slot, play: Slot, up: Slot }

local StartLevel = {}

StartLevel.TITLE = "pickman"
StartLevel.STORE = "PickmanBest"
StartLevel.ATTRIBUTE = "PickmanBest"
StartLevel.CHOOSE_WAIT = 5
StartLevel.ACTION = "PortalStartLevel"
StartLevel.PRIORITY = 2500
StartLevel.ARROW_WIDTH = 0.18
StartLevel.GAP = 0.02
StartLevel.KEYS = table.freeze({
	Q = -1,
	Minus = -1,
	KeypadMinus = -1,
	DPadLeft = -1,
	E = 1,
	Equals = 1,
	KeypadPlus = 1,
	DPadRight = 1,
}) :: { [string]: number }

local function whole(v: any): boolean
	return type(v) == "number" and v == v and v == math.floor(v) and v >= 1 and v < math.huge
end

-- Decodes a PickmanBest DataStore record; missing or malformed data defaults to best = 1.
function StartLevel.decode(raw: any): Record
	if type(raw) ~= "table" or not whole(raw.best) then
		return { best = 1 }
	end
	return { best = raw.best, next = if whole(raw.next) then raw.next else nil }
end

-- Returns requested when both requested and best are finite whole numbers >= 1 and requested <= best, else nil.
function StartLevel.valid(requested: any, best: number): number?
	if whole(best) and whole(requested) and requested <= best then
		return requested
	end
	return nil
end

-- Returns the record to persist when starting a Pickman run with requested start level.
function StartLevel.choose(r: Record, requested: any): Record
	return { best = r.best, next = StartLevel.valid(requested, r.best) or 1 }
end

-- Computes picker visibility, current level (defaulting to best), and arrow enabled states.
function StartLevel.picker(best: any, chosen: any): Picker
	local b: number = if whole(best) then best else 1
	local level = StartLevel.valid(chosen, b) or b
	return { shown = b >= 2, level = level, down = level > 1, up = level < b }
end

-- Steps the chosen start level by -1, 0, or +1 (from sign of finite delta) clamped to 1..best.
function StartLevel.step(best: any, chosen: any, delta: number): number
	local p = StartLevel.picker(best, chosen)
	local b: number = if whole(best) then best else 1
	local change = if type(delta) == "number"
			and delta == delta
			and delta > -math.huge
			and delta < math.huge
		then (if delta < 0 then -1 elseif delta > 0 then 1 else 0)
		else 0
	return math.clamp(p.level + change, 1, b)
end

-- Maps a KeyCode name to -1 or +1, or nil when unbound.
function StartLevel.keyStep(keyName: any): number?
	return if type(keyName) == "string" then StartLevel.KEYS[keyName] else nil
end

-- Formats the solo button label for a valid whole level >= 1, else "PLAY".
function StartLevel.buttonText(level: any): string
	if whole(level) then
		return `PLAY LEVEL {string.format("%d", level)}`
	end
	return "PLAY"
end

-- Lays out down, play, and up across the card's Buttons slot (bottom half when a note is shown).
function StartLevel.slots(noted: boolean): Slots
	local y = if noted then 0.5 else 0
	local height = 1 - y
	local arrow = StartLevel.ARROW_WIDTH
	local gap = StartLevel.GAP
	local playX = arrow + gap
	local playWidth = 1 - 2 * arrow - 2 * gap
	return {
		down = { x = 0, y = y, width = arrow, height = height },
		play = { x = playX, y = y, width = playWidth, height = height },
		up = { x = playX + playWidth + gap, y = y, width = arrow, height = height },
	}
end

return table.freeze(StartLevel)
