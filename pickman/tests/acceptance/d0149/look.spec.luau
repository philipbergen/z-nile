--!strict
-- d0149 AC4: the look circle's point in View (decided with the user 2026-10-31: "Points the view"):
-- View.pointQuarters prefers held arrows over point (ignoring non-finite point), View.pointStep turns toward
-- the point at ArcadeLook.rate() with pitch level, ArcadeLook.spring springs back when point is nil, and View.aim
-- aims by the resulting quarters. Held arrows win over it. Without a point every arrow rule is as f0104 pinned it.
local ArcadeLook = require("@arcade/Logic/Look")
local View: any = require("@logic/View")
local t = require("@tests/lib/t")

local PI = math.pi
local NONE = ArcadeLook.arrows()

local function arrows(left: boolean?): ArcadeLook.Arrows
	return { up = false, down = false, left = left == true, right = false }
end

local function stepLook(
	s: ArcadeLook.Spring,
	a: ArcadeLook.Arrows,
	point: number?,
	dt: number
): ArcadeLook.Spring
	local q = ArcadeLook.quarters(a)
	if q == nil and point ~= nil and point == point and math.abs(point) ~= math.huge then
		return {
			look = View.pointStep(s.look, point, ArcadeLook.rate() * dt, ArcadeLook.approach),
			spring = true,
		}
	end
	return ArcadeLook.spring(s, s.look, a, dt)
end

return t.spec("d0149 the look circle's point", function(it)
	it("pointQuarters is the point while no arrow is held, and nil without one", function()
		t.expect(View.pointQuarters(ArcadeLook.quarters(NONE), 0.5)).toBe(0.5)
		t.expect(View.pointQuarters(ArcadeLook.quarters(NONE), 2)).toBe(2)
		t.expect(View.pointQuarters(ArcadeLook.quarters(NONE), nil)).toBe(nil)
		t.expect(View.pointQuarters(nil, nil)).toBe(nil)
		t.expect(View.pointQuarters(ArcadeLook.quarters(NONE), 0 / 0)).toBe(nil)
		t.expect(View.pointQuarters(ArcadeLook.quarters(NONE), math.huge)).toBe(nil)
	end)

	it("a held arrow wins over the point", function()
		t.expect(View.pointQuarters(ArcadeLook.quarters(arrows(true)), -1)).toBe(1)
	end)

	it(
		"the look turns toward the point at the arrows' rate, pitch level, and springs back when it goes",
		function()
			local s: ArcadeLook.Spring = { look = { yaw = 0, pitch = 0.3 }, spring = false }
			local dt = 0.01
			local step = ArcadeLook.rate() * dt
			s = stepLook(s, NONE, 1, dt)
			t.expect(s.look.yaw).toBeNear(step, 1e-9)
			t.expect(s.look.pitch).toBeNear(0.3 - step, 1e-9)
			for _ = 1, 200 do
				s = stepLook(s, NONE, 1, dt)
			end
			t.expect(s.look.yaw).toBeNear(PI / 2, 1e-9)
			t.expect(s.look.pitch).toBeNear(0, 1e-9)
			t.expect(s.spring).toBe(true)
			s = stepLook(s, NONE, nil, dt)
			t.expect(s.look.yaw).toBeNear(PI / 2 - step, 1e-9) -- let go: back toward the heading
			for _ = 1, 200 do
				s = stepLook(s, NONE, nil, dt)
			end
			t.expect(s.look.yaw).toBeNear(0, 1e-9)
			t.expect(s.spring).toBe(false)
		end
	)

	it(
		"a shot aims by the point, rounded to the nearest heading, and a tie goes the way of travel",
		function()
			t.expect(View.aim("N", 0, View.pointQuarters(nil, 1))).toBe("W")
			t.expect(View.aim("N", 0, View.pointQuarters(nil, -0.6))).toBe("E")
			t.expect(View.aim("N", 0, View.pointQuarters(nil, 1.8))).toBe("S")
			t.expect(View.aim("N", 0, View.pointQuarters(nil, 0.5))).toBe("N") -- exactly half way: ahead
			t.expect(View.aim("N", 0, View.pointQuarters(nil, 1.5))).toBe("S") -- exactly half way behind: behind
			t.expect(View.aim("N", 0, View.pointQuarters(nil, nil))).toBe("N")
		end
	)
end)
