--!strict
-- Touch: unit tests for the touch circle controls (d0149) beyond the acceptance specs.
local Touch = require("@logic/Touch")
local t = require("@tests/lib/t")

local function layoutBox(w: number, h: number): Touch.Box
	return {
		textSize = 10,
		margin = 5,
		iconSize = 10,
		barWidth = 40,
		barHeight = 4,
		safeX = 0,
		safeY = 0,
		safeW = w,
		safeH = h,
	}
end

return t.spec("Touch extras", function(it)
	it("places the circles at 30% of the safe short side, clamped to 96..160 px", function()
		local small = Touch.buttons(layoutBox(200, 100))
		t.expect(small.steer.r).toBe(48) -- 96 / 2
		t.expect(small.look.r).toBe(48)
		local mid = Touch.buttons(layoutBox(800, 400))
		t.expect(mid.steer.r).toBe(60) -- 120 / 2
		t.expect(mid.look.r).toBe(60)
		local large = Touch.buttons(layoutBox(1920, 1080))
		t.expect(large.steer.r).toBe(80) -- 160 / 2
		t.expect(large.look.r).toBe(80)
	end)

	it("Touch.zone checks fire, then pick, then steer and look circles, and nil outside", function()
		local r: Touch.Rect = { x = 10, y = 10, w = 20, h = 20 }
		local c: Touch.Circle = { x = 20, y = 20, r = 15 }
		t.expect(Touch.zone(15, 15, { fire = r, pick = r, steer = c, look = c })).toBe("fire")
		t.expect(Touch.zone(15, 15, { pick = r, steer = c, look = c })).toBe("pick")
		t.expect(Touch.zone(15, 15, { steer = c, look = c })).toBe("steer")
		t.expect(Touch.zone(15, 15, { look = c })).toBe("look")
		t.expect(Touch.zone(15, 15, {})).toBe(nil)
		t.expect(Touch.zone(35, 20, { steer = c })).toBe(nil) -- rim is outside
		t.expect(Touch.zone(30, 15, { fire = r })).toBe(nil) -- half-open: x + w is outside
	end)

	it("Touch.pull returns a normalized tilt and handles bad circles", function()
		local c: Touch.Circle = { x = 100, y = 100, r = 50 }
		local x, y = Touch.pull(c, 125, 75)
		t.expect(x).toBeNear(0.5, 1e-9)
		t.expect(y).toBeNear(0.5, 1e-9)
		x, y = Touch.pull({ x = 0, y = 0, r = 0 }, 10, 10)
		t.expect(x).toBe(0)
		t.expect(y).toBe(0)
	end)

	it("Touch.quarters maps cardinal pulls and respects LOOK_DEAD", function()
		t.expect(Touch.quarters(0, 1)).toBeNear(0, 1e-9)
		t.expect(Touch.quarters(-1, 0)).toBeNear(1, 1e-9)
		t.expect(Touch.quarters(1, 0)).toBeNear(-1, 1e-9)
		t.expect(Touch.quarters(0, -1)).toBeNear(2, 1e-9)
		t.expect(Touch.quarters(0.1, 0.1)).toBe(nil)
		t.expect(Touch.quarters(0 / 0, 1)).toBe(nil)
	end)

	it("a begin leaves Touch.empty() as it was", function()
		local empty = Touch.empty()
		local steer: Touch.Circle = { x = 100, y = 100, r = 50 }
		local next = Touch.track(
			empty,
			{ id = 1, phase = "begin", x = 100, y = 100, t = 0 },
			{ steer = steer }
		)
		t.expect(next.fingers[1].zone).toBe("steer")
		t.expect(empty.fingers[1]).toBe(nil)
	end)

	it("Touch.same compares places by value and treats missing controls as distinct", function()
		local a = Touch.buttons(layoutBox(844, 390))
		local b = Touch.buttons(layoutBox(844, 390))
		t.expect(Touch.same(a, b)).toBe(true)
		t.expect(Touch.same(a, nil)).toBe(false)
		t.expect(Touch.same(nil, nil)).toBe(true)
		b.fire.x += 1
		t.expect(Touch.same(a, b)).toBe(false)
		t.expect(Touch.same({ steer = a.steer }, { steer = a.steer, look = a.look })).toBe(false)
	end)

	it("Touch.hold promotes only an undecided look finger without mutating input state", function()
		local look: Touch.Circle = { x = 500, y = 300, r = 50 }
		local ctx: Touch.Context = { look = look }
		local s0 = Touch.empty()
		local s1 = Touch.track(s0, { id = 7, phase = "begin", x = 540, y = 300, t = 1 }, ctx)
		local s2, eff = Touch.hold(s1, 7, ctx)
		t.expect(s1.fingers[7].looking).toBe(false)
		t.expect(s2.fingers[7].looking).toBe(true)
		t.expect(#eff).toBe(1)
		t.expect(eff[1].kind).toBe("point")
		local _, effAgain = Touch.hold(s2, 7, ctx)
		t.expect(#effAgain).toBe(0)
	end)
end)
