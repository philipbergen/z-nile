--!strict
-- Touch: the phone's controls (d0149) as a pure fold over begin, move and end events, engine-free. Two fixed circles
-- and two buttons, each a finger's zone from the moment it goes down:
-- - the steer circle (lower left): a pull from its centre is a stick tilt, folded by Pad.steer, so each push left,
--   down, up or right sends one Left, Back, Forward or Right, as A, S, W and D do;
-- - the look circle (lower right): the pull's direction from its centre is where the view points, relative to the
--   heading (up ahead, left a quarter turn left, down behind), and letting go points it back; a short tap hops;
-- - the FIRE and PICK buttons, left of the look circle: each acts once, when the finger goes down.
-- A finger that lands on no control does nothing (decided with the user, 2026-10-31).
--
-- Every point and rectangle here is in screen pixels (origin the top-left of the device screen).
local Pad = require("./Pad")

export type Zone = "steer" | "look" | "fire" | "pick"
export type Rect = { x: number, y: number, w: number, h: number } -- half-open [x, x+w) x [y, y+h)
export type Circle = { x: number, y: number, r: number } -- centre and radius; open: a point at r is outside
export type Point = { x: number, y: number }
export type Phase = "begin" | "move" | "end"
-- t: the event's time in seconds on any one clock (Controls passes os.clock()); nil counts as 0
export type Event = { id: number, phase: Phase, x: number, y: number, t: number? }
export type Finger = {
	zone: Zone,
	x0: number,
	y0: number,
	t0: number,
	x: number,
	y: number,
	far: boolean, -- it has been TAP_SLOP or more from where it went down
	looking: boolean, -- a look finger decided to be a pull (far, or held TAP_SECONDS): it points the view
	steer: Pad.Steer, -- the steer circle's fold (a fresh one for every other zone)
}
export type State = { fingers: { [number]: Finger } }
export type Turn = "Left" | "Right" | "Back" | "Forward"
export type Effect =
	{ kind: "turn", intent: Turn }
	| { kind: "point", quarters: number? } -- where the view points, quarter turns from the heading, positive left
	| { kind: "hop" }
	| { kind: "fire" }
	| { kind: "pick" }
-- The touch controls, as Touch.buttons places them.
export type Buttons = { steer: Circle, look: Circle, fire: Rect, pick: Rect }
-- What the fold hit-tests against: Touch.buttons' controls, any of them absent (nil: nothing there).
export type Context = { steer: Circle?, look: Circle?, fire: Rect?, pick: Rect? }
-- Where each circle's knob is drawn: the finger's point, held inside the circle; nil when no finger holds it.
export type Knobs = { steer: Point?, look: Point? }
-- Min/Max, the shape of an inset area.
export type Area = { Min: { X: number, Y: number }, Max: { X: number, Y: number } }
-- The HUD's sizes and its safe rectangle, as Hud.layout reports them.
export type Box = {
	margin: number,
	iconSize: number,
	textSize: number,
	barWidth: number,
	barHeight: number,
	safeX: number,
	safeY: number,
	safeW: number,
	safeH: number,
}

local Touch = {}
Touch.MIN_TARGET = 44 -- px, the smallest side of a touch control
Touch.CIRCLE_SHARE = 0.3 -- a circle's diameter, of the safe rectangle's smaller side (the user, 2026-10-31)
Touch.CIRCLE_MIN = 96 -- px
Touch.CIRCLE_MAX = 160 -- px
Touch.BUTTON_SHARE = 0.45 -- FIRE's and PICK's side, of a circle's diameter (at least MIN_TARGET)
Touch.TAP_SECONDS = 0.25 -- a look finger that lifts sooner than this ...
Touch.TAP_SLOP = 12 -- px ... having never been this far from where it went down, is a tap: a hop
Touch.LOOK_DEAD = 0.25 -- of the look circle's radius: a pull shorter than this points nowhere (the heading)

local function finite(v: number): boolean
	return v == v and math.abs(v) ~= math.huge
end

local function round(v: number): number
	return math.floor(v + 0.5)
end

function Touch.empty(): State
	return { fingers = {} }
end

local function inRect(r: Rect?, x: number, y: number): boolean
	return r ~= nil and x >= r.x and y >= r.y and x < r.x + r.w and y < r.y + r.h
end

local function inCircle(c: Circle?, x: number, y: number): boolean
	if c == nil then
		return false
	end
	local dx, dy = x - c.x, y - c.y
	return dx * dx + dy * dy < c.r * c.r
end

-- The control a finger going down at (x, y) takes, or nil: FIRE, then PICK, then the steer and look circles.
function Touch.zone(x: number, y: number, ctx: Context): Zone?
	if not finite(x) or not finite(y) then
		return nil
	end
	if inRect(ctx.fire, x, y) then
		return "fire"
	end
	if inRect(ctx.pick, x, y) then
		return "pick"
	end
	if inCircle(ctx.steer, x, y) then
		return "steer"
	end
	if inCircle(ctx.look, x, y) then
		return "look"
	end
	return nil
end

-- A finger at (x, y) as a stick tilt of circle c: x right, y up, its length the distance from the centre over the
-- radius, at most 1. A bad point or circle is no tilt.
function Touch.pull(c: Circle, x: number, y: number): (number, number)
	if not (finite(x) and finite(y) and finite(c.x) and finite(c.y) and finite(c.r)) or c.r <= 0 then
		return 0, 0
	end
	local px, py = (x - c.x) / c.r, (c.y - y) / c.r
	local len = math.sqrt(px * px + py * py)
	if len > 1 then
		return px / len, py / len
	end
	return px, py
end

-- Where a tilt (x right, y up) points the view: quarter turns from the heading, positive left (up 0, left 1,
-- right -1, down 2), in (-2, 2]; nil inside LOOK_DEAD.
function Touch.quarters(x: number, y: number): number?
	if not finite(x) or not finite(y) or math.sqrt(x * x + y * y) < Touch.LOOK_DEAD then
		return nil
	end
	local q = math.atan2(-x, y) / (math.pi / 2)
	return if q <= -2 then q + 4 else q -- straight down is 2, whichever side of zero x is
end

local function distance(ax: number, ay: number, bx: number, by: number): number
	return math.sqrt((ax - bx) ^ 2 + (ay - by) ^ 2)
end

-- Folds one event into a fresh state and the effects it causes. The given state is never changed.
function Touch.track(state: State, event: Event, ctx: Context): (State, { Effect })
	local fingers: { [number]: Finger } = table.clone(state.fingers)
	local effects: { Effect } = {}
	local finger: Finger? = fingers[event.id]
	local t = if event.t and finite(event.t) then event.t else 0

	local function steerTo(f: Finger, c: Circle): Pad.Steer
		local px, py = Touch.pull(c, event.x, event.y)
		local s, emitted = Pad.steer(f.steer, px, py)
		if emitted then
			table.insert(effects, { kind = "turn", intent = emitted :: Turn })
		end
		return s
	end
	local function pointTo(c: Circle)
		local px, py = Touch.pull(c, event.x, event.y)
		table.insert(effects, { kind = "point", quarters = Touch.quarters(px, py) })
	end

	if event.phase == "begin" then
		local zone: Zone? = if finger == nil then Touch.zone(event.x, event.y, ctx) else nil
		local taken = false
		for _, f in fingers do
			taken = taken or f.zone == zone
		end
		if zone ~= nil and not taken then
			local z: Zone = zone
			local f: Finger = {
				zone = z,
				x0 = event.x,
				y0 = event.y,
				t0 = t,
				x = event.x,
				y = event.y,
				far = false,
				looking = false,
				steer = Pad.steerStart(),
			}
			if zone == "fire" then
				table.insert(effects, { kind = "fire" })
			elseif zone == "pick" then
				table.insert(effects, { kind = "pick" })
			elseif zone == "steer" and ctx.steer then
				f.steer = steerTo(f, ctx.steer)
			end
			-- a look finger points nothing yet: it may be a tap (decided with the user, 2026-10-31: a tap only hops)
			fingers[event.id] = f
		end
	elseif event.phase == "move" then
		if finger and finite(event.x) and finite(event.y) then
			local moved: Finger = table.clone(finger)
			moved.x, moved.y = event.x, event.y
			moved.far = finger.far or distance(event.x, event.y, finger.x0, finger.y0) >= Touch.TAP_SLOP
			if finger.zone == "steer" and ctx.steer then
				moved.steer = steerTo(finger, ctx.steer)
			elseif finger.zone == "look" and ctx.look then
				moved.looking = finger.looking or moved.far or t - finger.t0 >= Touch.TAP_SECONDS
				if moved.looking then
					pointTo(ctx.look)
				end
			end
			fingers[event.id] = moved
		end
	elseif event.phase == "end" then
		if finger then
			fingers[event.id] = nil
			if finger.zone == "look" then
				if finger.looking then
					table.insert(effects, { kind = "point", quarters = nil })
				end
				local far = finger.far
					or not (finite(event.x) and finite(event.y))
					or distance(event.x, event.y, finger.x0, finger.y0) >= Touch.TAP_SLOP
				if not finger.looking and not far and t - finger.t0 < Touch.TAP_SECONDS then
					table.insert(effects, { kind = "hop" })
				end
			end
		end
	end
	return { fingers = fingers }, effects
end

-- A tap's time has passed for finger `id` (Controls' timer, started when a look finger goes down: a thumb that
-- rests without moving sends no events). If that finger is still down on the look circle and not yet looking, it is
-- no tap: it starts pointing the view from where it rests. Anything else (lifted, let go, already looking, another
-- control) does nothing. The timer is the witness that the time passed, so no clock is compared. The given state is
-- never changed.
function Touch.hold(state: State, id: number, ctx: Context): (State, { Effect })
	local fingers: { [number]: Finger } = table.clone(state.fingers)
	local effects: { Effect } = {}
	local f = state.fingers[id]
	local c = ctx.look
	if f and c and f.zone == "look" and not f.looking then
		local held: Finger = table.clone(f)
		held.looking = true
		fingers[id] = held
		local px, py = Touch.pull(c, f.x, f.y)
		table.insert(effects, { kind = "point", quarters = Touch.quarters(px, py) })
	end
	return { fingers = fingers }, effects
end

-- Whether two sets of controls are in the same places (a re-layout that moved nothing is no change), any of them
-- possibly absent. Nil is only the same as nil.
function Touch.same(a: Context?, b: Context?): boolean
	if a == nil or b == nil then
		return a == b
	end
	-- a missing control only matches a missing one
	local function circle(p: Circle?, q: Circle?): boolean
		if p == nil or q == nil then
			return p == q
		end
		return p.x == q.x and p.y == q.y and p.r == q.r
	end
	local function rect(p: Rect?, q: Rect?): boolean
		if p == nil or q == nil then
			return p == q
		end
		return p.x == q.x and p.y == q.y and p.w == q.w and p.h == q.h
	end
	return circle(a.steer, b.steer)
		and circle(a.look, b.look)
		and rect(a.fire, b.fire)
		and rect(a.pick, b.pick)
end

-- Where each circle's knob is drawn now.
function Touch.knobs(state: State, ctx: Context): Knobs
	local out: Knobs = {}
	for _, f in state.fingers do
		local c: Circle? = if f.zone == "steer" then ctx.steer elseif f.zone == "look" then ctx.look else nil
		if c then
			local px, py = Touch.pull(c, f.x, f.y)
			local p: Point = { x = c.x + px * c.r, y = c.y - py * c.r }
			if f.zone == "steer" then
				out.steer = p
			else
				out.look = p
			end
		end
	end
	return out
end

-- An input position (measured from the core-UI area's top-left) in screen pixels. A nil area is the
-- identity; a non-finite origin component counts as 0 on its axis.
function Touch.toScreen(none: Area?, x: number, y: number): (number, number)
	if none == nil then
		return x, y
	end
	local ox = if finite(none.Min.X) then none.Min.X else 0
	local oy = if finite(none.Min.Y) then none.Min.Y else 0
	return x - ox, y - oy
end

-- The four HUD blocks in the margin bands of the safe rectangle: score top-left, level top-right, lives
-- bottom-left, the power bar bottom-right.
function Touch.blocks(box: Box): { score: Rect, level: Rect, lives: Rect, power: Rect }
	local x, y, w, h, m = box.safeX, box.safeY, box.safeW, box.safeH, box.margin
	local half = math.max(0, w / 2 - 2 * m)
	return {
		score = { x = x + m, y = y + m, w = half, h = box.textSize },
		level = { x = x + w / 2 + m, y = y + m, w = half, h = box.textSize },
		lives = { x = x + m, y = y + h - m - box.iconSize, w = math.max(0, w / 2 - m), h = box.iconSize },
		power = {
			x = x + w - m - box.barWidth,
			y = y + h - m - box.barHeight,
			w = box.barWidth,
			h = box.barHeight,
		},
	}
end

-- The touch controls in the safe rectangle. Each circle's diameter is CIRCLE_SHARE of the rectangle's smaller side,
-- whole pixels, between CIRCLE_MIN and CIRCLE_MAX. The look circle's right edge is one margin in from the
-- rectangle's, its bottom one margin above the power bar (where the corner radar's own bottom rule puts it); the
-- steer circle's left edge is one margin in, its bottom one margin above the lives row. FIRE and PICK are squares of
-- BUTTON_SHARE of the diameter (at least MIN_TARGET), bottom-aligned with the look circle: FIRE one margin left of
-- it, PICK one margin left of FIRE, so the row reads PICK, FIRE, look.
function Touch.buttons(box: Box): Buttons
	local m = box.margin
	local d = math.clamp(
		round(Touch.CIRCLE_SHARE * math.max(0, math.min(box.safeW, box.safeH))),
		Touch.CIRCLE_MIN,
		Touch.CIRCLE_MAX
	)
	local r = d / 2
	local lookRight = box.safeX + box.safeW - m
	local lookBottom = box.safeY + box.safeH - m - box.barHeight
	local rowBottom = box.safeY + box.safeH - 2 * m - math.max(box.iconSize, box.barHeight)
	local side = math.max(Touch.MIN_TARGET, round(Touch.BUTTON_SHARE * d))
	local fire: Rect = { x = lookRight - d - m - side, y = rowBottom - side, w = side, h = side }
	return {
		steer = { x = box.safeX + m + r, y = rowBottom - r, r = r },
		look = { x = lookRight - r, y = lookBottom - r, r = r },
		fire = fire,
		pick = { x = fire.x - m - side, y = fire.y, w = side, h = side },
	}
end

-- The screen's size from the full-screen area, or the fallback while that area is empty or bad.
function Touch.screenSize(none: Area?, fallbackW: number, fallbackH: number): (number, number)
	if none then
		local w = none.Max.X - none.Min.X
		local h = none.Max.Y - none.Min.Y
		if finite(w) and finite(h) and w > 0 and h > 0 then
			return w, h
		end
	end
	return fallbackW, fallbackH
end

return Touch
