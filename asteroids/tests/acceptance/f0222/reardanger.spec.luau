--!strict
-- f0222 AC3: rear-danger edge glow alerts when rocks, saucers, or saucer shots close in from behind across the wrap.
local Field = require("@logic/Field")
local RearDanger = require("@logic/RearDanger")
local t = require("@tests/lib/t")

local F = Field.CLASSIC

return t.spec("f0222 rear-danger glow", function(it)
	it("returns zero intensity and side 'none' when there are no threats", function()
		local alert = RearDanger.compute(F, 512, 384, 0, 0, 64, {})
		t.expect(alert.intensity).toBe(0)
		t.expect(alert.side).toBe("none")
		t.expect(alert.kind).toBe(nil)
		t.expect(alert.distance).toBe(nil)
	end)

	it("lights center when a rock directly behind closes in", function()
		-- ship faces up (heading 64, +y). Rock at y=384-140 moving up (+y) at 2/tick.
		local alert = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 - 140, vx = 0, vy = 2, radius = 40 },
		})
		t.expect(alert.intensity > 0 and alert.intensity <= 1).toBe(true)
		t.expect(alert.side).toBe("center")
		t.expect(alert.kind).toBe("rock")
		t.expect(alert.distance and math.abs(alert.distance - 100) < 1e-6).toBe(true)
	end)

	it("ignores threats ahead, threats moving away, and threats beyond maxDist", function()
		local ahead = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 + 100, vx = 0, vy = -3, radius = 20 },
		})
		t.expect(ahead.intensity).toBe(0)
		local receding = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 - 100, vx = 0, vy = -2, radius = 20 },
		})
		t.expect(receding.intensity).toBe(0)
		local far = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 - 350, vx = 0, vy = 3, radius = 20 },
		})
		t.expect(far.intensity).toBe(0)
	end)

	it("distinguishes left and right rear shoulders and handles the wrap edge", function()
		-- ship at (512, 20) facing up (+y); threat wraps from top edge (y=728 -> dy=-60)
		local leftThreat = RearDanger.compute(F, 512, 20, 0, 0, 64, {
			{ kind = "saucershot", x = 512 - 60, y = 728, vx = 2, vy = 2, radius = 2 },
		})
		t.expect(leftThreat.side).toBe("left")
		t.expect(leftThreat.intensity > 0).toBe(true)
		local rightThreat = RearDanger.compute(F, 512, 20, 0, 0, 64, {
			{ kind = "saucershot", x = 512 + 60, y = 728, vx = -2, vy = 2, radius = 2 },
		})
		t.expect(rightThreat.side).toBe("right")
		t.expect(rightThreat.intensity > 0).toBe(true)
	end)

	it("prioritizes higher-weight threats at the same distance (saucershot > saucer > rock)", function()
		local alert = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 - 120, vx = 0, vy = 2, radius = 20 },
			{ kind = "saucer", x = 512, y = 384 - 120, vx = 0, vy = 2, radius = 20 },
			{ kind = "saucershot", x = 512, y = 384 - 120, vx = 0, vy = 2, radius = 20 },
		})
		t.expect(alert.kind).toBe("saucershot")
		local noShot = RearDanger.compute(F, 512, 384, 0, 0, 64, {
			{ kind = "rock", x = 512, y = 384 - 120, vx = 0, vy = 2, radius = 20 },
			{ kind = "saucer", x = 512, y = 384 - 120, vx = 0, vy = 2, radius = 20 },
		})
		t.expect(noShot.kind).toBe("saucer")
	end)

	it("accounts for ship velocity when deciding closing speed", function()
		-- ship moving up (+y) at 4, rock behind moving up at 2 -> rock is actually falling behind
		local escaping = RearDanger.compute(F, 512, 384, 0, 4, 64, {
			{ kind = "rock", x = 512, y = 384 - 100, vx = 0, vy = 2, radius = 20 },
		})
		t.expect(escaping.intensity).toBe(0)
		-- ship backing up (-y) at 2 toward stationary rock behind -> closing at 2
		local reversing = RearDanger.compute(F, 512, 384, 0, -2, 64, {
			{ kind = "rock", x = 512, y = 384 - 100, vx = 0, vy = 0, radius = 20 },
		})
		t.expect(reversing.intensity > 0).toBe(true)
	end)
end)
