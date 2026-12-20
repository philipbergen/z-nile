--!strict
-- Unit edge cases for TwoPlayer beyond the acceptance specs.
local TwoPlayer = require("@logic/TwoPlayer")
local t = require("@tests/lib/t")

local function quietMatch(): TwoPlayer.Match
	local m = TwoPlayer.new(1)
	m.rocks = {}
	m.waveTimer = 1e9
	m.saucerElapsed = -1e9
	return m
end

return t.spec("TwoPlayer unit", function(it)
	it("does not bounce ships at exactly 24 apart, and bounces them at 23.9", function()
		-- exactly 24 apart (two radii) at rest: no bounce, positions unchanged
		local m = quietMatch()
		m.pilots[1].ship.x, m.pilots[1].ship.y, m.pilots[1].ship.vx, m.pilots[1].ship.vy = 400, 384, 0, 0
		m.pilots[2].ship.x, m.pilots[2].ship.y, m.pilots[2].ship.vx, m.pilots[2].ship.vy = 424, 384, 0, 0
		local events = TwoPlayer.step(m, nil)
		t.expect(#events).toBe(0)
		t.expect(m.pilots[1].ship.x).toBe(400)
		t.expect(m.pilots[2].ship.x).toBe(424)

		-- 23.9 apart (after moving 0.05 closing? set at rest so positions stay 23.9 apart)
		local m2 = quietMatch()
		m2.pilots[1].ship.x, m2.pilots[1].ship.y, m2.pilots[1].ship.vx, m2.pilots[1].ship.vy = 400, 384, 0, 0
		m2.pilots[2].ship.x, m2.pilots[2].ship.y, m2.pilots[2].ship.vx, m2.pilots[2].ship.vy =
			423.9, 384, 0, 0
		local e2 = TwoPlayer.step(m2, nil)
		t.expect(#e2).toBe(1)
		t.expect(e2[1].kind).toBe("Bounce")
		t.expect(m2.pilots[1].ship.x).toBeNear(399.95, 1e-12)
		t.expect(m2.pilots[2].ship.x).toBeNear(423.95, 1e-12)
	end)

	it("refuses revive and leave for slots 0 and 3", function()
		local m = quietMatch()
		t.expect(TwoPlayer.revive(m, 0)).toBe(false)
		t.expect(TwoPlayer.revive(m, 3)).toBe(false)
		t.expect(TwoPlayer.leave(m, 0)).toBe(false)
		t.expect(TwoPlayer.leave(m, 3)).toBe(false)
		t.expect(m.phase).toBe("playing")
		t.expect(m.pilots[1].left).toBe(false)
		t.expect(m.pilots[2].left).toBe(false)
	end)

	it("treats a string inputs argument as no input for either player", function()
		local m = quietMatch()
		local h1, h2 = m.pilots[1].ship.heading, m.pilots[2].ship.heading
		local bad: any = "not-a-table"
		local events = TwoPlayer.step(m, bad)
		t.expect(#events).toBe(0)
		t.expect(m.pilots[1].ship.heading).toBe(h1)
		t.expect(m.pilots[2].ship.heading).toBe(h2)
		t.expect(#m.pilots[1].shots).toBe(0)
		t.expect(#m.pilots[2].shots).toBe(0)
	end)
end)
