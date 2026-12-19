--!strict
-- f0213 AC2: Snake input maps and composition with arcade's Pad, Touch, and Look cores.
local Look = require("@arcade/Logic/Look")
local Pad = require("@arcade/Logic/Pad")
local SnakeView = require("@logic/SnakeView")
local Touch = require("@arcade/Logic/Touch")
local t = require("@tests/lib/t")

local function overlaps(a: SnakeView.Rect, b: SnakeView.Rect): boolean
	return a.x < b.x + b.w and b.x < a.x + a.w and a.y < b.y + b.h and b.y < a.y + a.h
end

local function buttonByName(layout: SnakeView.TouchLayout, name: string): SnakeView.Rect?
	for _, btn in layout.buttons do
		if btn.name == name then
			return btn.rect
		end
	end
	return nil
end

return t.spec("f0213 input and cores", function(it)
	it("maps keyboard A/D, arrow look, and Space boost and rejects unknown keys", function()
		t.expect(SnakeView.keyAction("A")).toBe("Left")
		t.expect(SnakeView.keyAction("D")).toBe("Right")
		t.expect(SnakeView.keyAction("Space")).toBe("Boost")
		t.expect(SnakeView.keyAction("Up")).toBe("LookUp")
		t.expect(SnakeView.keyAction("Down")).toBe("LookDown")
		t.expect(SnakeView.keyAction("Left")).toBe("LookLeft")
		t.expect(SnakeView.keyAction("Right")).toBe("LookRight")
		t.expect(SnakeView.keyAction("W")).toBe(nil)
		t.expect(SnakeView.keyAction("S")).toBe(nil)
		t.expect(SnakeView.keyAction("Back")).toBe(nil)
		t.expect(SnakeView.keyAction(nil)).toBe(nil)
	end)

	it(
		"maps gamepad D-pad and RT boost and keeps Controls priority between ReturnView and OfferView",
		function()
			t.expect(SnakeView.padAction("DPadLeft")).toBe("Left")
			t.expect(SnakeView.padAction("DPadRight")).toBe("Right")
			t.expect(SnakeView.padAction("ButtonR2")).toBe("Boost")
			t.expect(SnakeView.padAction("ButtonA")).toBe(nil)
			t.expect(SnakeView.CONTROLS_PRIORITY).toBe(2500)
			t.expect(SnakeView.CONTROLS_PRIORITY > 2400 and SnakeView.CONTROLS_PRIORITY < 2600).toBe(true)
		end
	)

	it(
		"places LEFT, RIGHT, and BOOST touch buttons >= 44 pt in bottom corners without overlap, clamps on short viewports, and enables look halves",
		function()
			local layout = SnakeView.touchLayout(800, 400)
			t.expect(layout.left).toBe("look")
			t.expect(layout.right).toBe("look")
			t.expect(#layout.buttons).toBe(3)

			local leftBtn = buttonByName(layout, "LEFT")
			local rightBtn = buttonByName(layout, "RIGHT")
			local boostBtn = buttonByName(layout, "BOOST")
			t.expect(leftBtn ~= nil and rightBtn ~= nil and boostBtn ~= nil).toBe(true)
			for _, rect in
				{ leftBtn :: SnakeView.Rect, rightBtn :: SnakeView.Rect, boostBtn :: SnakeView.Rect }
			do
				t.expect(rect.w >= SnakeView.MIN_TOUCH_TARGET).toBe(true)
				t.expect(rect.h >= SnakeView.MIN_TOUCH_TARGET).toBe(true)
				t.expect(rect.x >= 0 and rect.y >= 0).toBe(true)
				t.expect(rect.x + rect.w <= 800 and rect.y + rect.h <= 400).toBe(true)
			end
			local lb, rb, bb =
				leftBtn :: SnakeView.Rect, rightBtn :: SnakeView.Rect, boostBtn :: SnakeView.Rect
			t.expect(lb.x + lb.w <= 400).toBe(true)
			t.expect(rb.x >= 400).toBe(true)
			t.expect(bb.x >= 400).toBe(true)
			t.expect(bb.y < rb.y).toBe(true)
			t.expect(overlaps(lb, rb)).toBe(false)
			t.expect(overlaps(lb, bb)).toBe(false)
			t.expect(overlaps(rb, bb)).toBe(false)

			-- Short viewport clamps y >= 0 so BOOST never goes off-screen
			local short = SnakeView.touchLayout(640, 140)
			local sBoost = buttonByName(short, "BOOST")
			local sRight = buttonByName(short, "RIGHT")
			t.expect(sBoost ~= nil and sRight ~= nil).toBe(true)
			t.expect((sBoost :: SnakeView.Rect).y >= 0).toBe(true)
			t.expect((sBoost :: SnakeView.Rect).w >= SnakeView.MIN_TOUCH_TARGET).toBe(true)
			t.expect((sBoost :: SnakeView.Rect).h >= SnakeView.MIN_TOUCH_TARGET).toBe(true)
			t.expect(overlaps(sBoost :: SnakeView.Rect, sRight :: SnakeView.Rect)).toBe(false)
		end
	)

	it(
		"composes Touch.track for LEFT/RIGHT/BOOST hold/release, focus-loss reset, and look drags into Look.mouse",
		function()
			local layout = SnakeView.touchLayout(800, 400)
			local ctx: Touch.Context = {
				width = layout.width,
				buttons = layout.buttons :: any,
				left = layout.left,
				right = layout.right,
			}
			local boostBtn = buttonByName(layout, "BOOST") :: SnakeView.Rect
			local bx = boostBtn.x + boostBtn.w / 2
			local by = boostBtn.y + boostBtn.h / 2

			local state = Touch.empty()
			local effects: { Touch.Effect }
			state, effects = Touch.track(state, { id = 1, phase = "begin", x = bx, y = by }, ctx)
			t.expect(effects).toEqual({ { kind = "press", name = "BOOST" } })

			-- Drag on left half outside buttons looks right (+dx -> negative yaw)
			state, effects = Touch.track(state, { id = 2, phase = "begin", x = 150, y = 120 }, ctx)
			t.expect(effects).toEqual({})
			state, effects = Touch.track(state, { id = 2, phase = "move", x = 200, y = 120 }, ctx)
			t.expect(#effects).toBe(1)
			t.expect(effects[1].kind).toBe("look")
			local look = Look.mouse(Look.snap(), (effects[1] :: any).dx, (effects[1] :: any).dy)
			t.expect(look.yaw < 0).toBe(true)

			-- Reset lifts held BOOST cleanly
			local _, resetEffects = Touch.reset(state)
			t.expect(resetEffects).toEqual({ { kind = "release", name = "BOOST" } })
		end
	)

	it(
		"composes Look.ease (~120 ms turn), Look.spring (arrows), Pad.steer (horizontal), and Pad.look (right stick)",
		function()
			local tune = Look.tune({ turnSeconds = SnakeView.SCALE.turnSeconds })
			local mid = Look.ease(0, math.pi / 2, 0.06, tune)
			local done = Look.ease(0, math.pi / 2, 0.12, tune)
			t.expect(mid).toBeNear(math.pi / 4, 1e-6)
			t.expect(done).toBeNear(math.pi / 2, 1e-6)

			-- Arrow keys look left then spring back to 0
			local arrows = Look.press(Look.arrows(), "left", true)
			local s1 = Look.spring(Look.rest(), Look.snap(), arrows, 0.12, tune)
			t.expect(s1.look.yaw).toBeNear(math.pi / 2, 1e-6)
			local s2 = Look.spring(s1, s1.look, Look.arrows(), 0.12, tune)
			t.expect(s2.look.yaw).toBeNear(0, 1e-6)
			t.expect(s2.spring).toBe(false)

			-- Gamepad left stick turns horizontally once per push
			local steerCfg = Pad.tune({ axes = "horizontal" })
			local st, dir = Pad.steer(Pad.steerStart(), -0.9, 0, steerCfg)
			t.expect(dir).toBe("left")
			local _, dirAgain = Pad.steer(st, -0.9, 0, steerCfg)
			t.expect(dirAgain).toBe(nil)
			local stUp, dirUp = Pad.steer(st, 0, 0, steerCfg)
			t.expect(stUp.held).toBe(nil)
			t.expect(dirUp).toBe(nil)

			-- Gamepad right stick looks via Pad.look into Look.turn (closes f0203 snake.look.gamepad)
			local dyaw, dpitch = Pad.look(1, 0, 0.1)
			local turned = Look.turn(Look.snap(), dyaw, dpitch)
			t.expect(turned.yaw < 0).toBe(true)
		end
	)
end)
