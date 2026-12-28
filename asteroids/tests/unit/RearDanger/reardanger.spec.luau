--!strict
-- Unit edge cases for RearDanger beyond the acceptance specs.
local RearDanger = require("@logic/RearDanger")
local t = require("@tests/lib/t")

local F = { width = 1024, height = 768 }

return t.spec("RearDanger unit", function(it)
	it("ignores zero-distance overlapping threats without NaN", function()
		local alert = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384, vx = 5, vy = 5, radius = 40 },
		})
		t.expect(alert.intensity).toBe(0)
		t.expect(alert.side).toBe("none")
	end)

	it("breaks equal-score ties by smaller edge distance", function()
		-- saucershot weight 1.0 at ed = 100 -> score (1 - 100/260) * 1.0
		-- rock weight 0.85 at same score needs smaller ed
		local edShot = 100
		local score = 1 - edShot / RearDanger.DEFAULT.maxDist
		local edRock = RearDanger.DEFAULT.maxDist * (1 - score / 0.85)
		local alert = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "saucershot", x = 512, y = 384 - edShot, vx = 0, vy = 2, radius = 0 },
			{ kind = "rock", x = 512, y = 384 - edRock, vx = 0, vy = 2, radius = 0 },
		})
		t.expect(alert.kind).toBe("rock")
		t.expect(alert.distance and math.abs(alert.distance - edRock) < 1e-6).toBe(true)
	end)

	it("clamps edge distance to 0 when overlapping inside threat radius", function()
		local alert = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "saucershot", x = 512, y = 384 - 10, vx = 0, vy = 2, radius = 20 },
		})
		t.expect(alert.distance).toBe(0)
		t.expect(alert.intensity).toBe(1)
	end)

	it("returns none at exact boundary ed == maxDist and active at ed == maxDist - 1", function()
		local maxD = RearDanger.DEFAULT.maxDist
		local atEdge = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 - (maxD + 20), vx = 0, vy = 2, radius = 20 },
		})
		t.expect(atEdge.intensity).toBe(0)
		t.expect(atEdge.side).toBe("none")
		t.expect(atEdge.kind).toBe(nil)
		t.expect(atEdge.distance).toBe(nil)

		local inside = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 - (maxD + 19), vx = 0, vy = 2, radius = 20 },
		})
		t.expect(inside.intensity > 0).toBe(true)
		t.expect(inside.side).toBe("center")
		t.expect(inside.kind).toBe("rock")
	end)
end)
