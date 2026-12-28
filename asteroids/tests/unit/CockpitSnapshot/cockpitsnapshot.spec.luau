--!strict
-- Unit edge cases for CockpitSnapshot beyond the acceptance specs.
local CockpitSnapshot = require("@logic/CockpitSnapshot")
local t = require("@tests/lib/t")

local F = { width = 1024, height = 768 }

return t.spec("CockpitSnapshot unit", function(it)
	it("clamps blend alpha to [0, 1] and treats NaN as 1", function()
		local x0, y0 = CockpitSnapshot.blendPos(F, 100, 100, 200, 200, -1)
		t.expect(x0).toBeNear(100, 1e-6)
		t.expect(y0).toBeNear(100, 1e-6)
		local x1, y1 = CockpitSnapshot.blendPos(F, 100, 100, 200, 200, 5)
		t.expect(x1).toBeNear(200, 1e-6)
		t.expect(y1).toBeNear(200, 1e-6)
		local xn, yn = CockpitSnapshot.blendPos(F, 100, 100, 200, 200, 0 / 0)
		t.expect(xn).toBeNear(200, 1e-6)
		t.expect(yn).toBeNear(200, 1e-6)
		t.expect(CockpitSnapshot.blendHeading(10, 50, 0 / 0)).toBeNear(50, 1e-6)
	end)

	it("rejects outcome with wrong field types in isSafe", function()
		local snap: any = {
			seq = 1,
			mode = "solo",
			you = 1,
			phase = "playing",
			wave = 1,
			fieldW = 1024,
			fieldH = 768,
			ships = {
				{
					slot = 1,
					x = 512,
					y = 384,
					vx = 0,
					vy = 0,
					heading = 64,
					state = "alive",
					protect = 0,
					lives = 3,
					score = 0,
					phase = "playing",
				},
			},
			rocks = {},
			saucer = nil,
			shots = {},
			saucerShots = {},
			events = {},
			outcome = {
				phase = "offer",
				offerTicks = 600,
				timer = 300,
				held = "yes",
				waiting = 0,
				score = 0,
				wave = 1,
				revives = 0,
				refused = false,
			},
		}
		t.expect(CockpitSnapshot.isSafe(snap)).toBe(false)
		snap.outcome.held = false
		t.expect(CockpitSnapshot.isSafe(snap)).toBe(true)
		snap.outcome.refused = 1
		t.expect(CockpitSnapshot.isSafe(snap)).toBe(false)
	end)
end)
