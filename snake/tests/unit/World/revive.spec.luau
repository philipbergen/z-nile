--!strict
local Maps = require("@logic/Maps")
local World = require("@logic/World")
local t = require("@tests/lib/t")

local function seeded(seed: number): Maps.Draw
	local s = seed
	return function(n: number): number
		s = (s * 48271) % 2147483647
		return (s % n) + 1
	end
end

return t.spec("World.revive unit", function(it)
	it("restores lives and resets turn buffer, grow, boost, and shedTimer", function()
		local d = seeded(42)
		local w = World.new(1, d)
		local s = w.snakes[1]
		s.lives = 0
		s.state = "over"
		s.score = 333
		s.turns = { "Left" }
		s.grow = 4
		s.boosting = true
		s.shedTimer = 0.05
		w.phase = "over"

		local ok, events = World.revive(w, 1, d)
		t.expect(ok).toBe(true)
		t.expect(#events >= 2).toBe(true)
		t.expect(w.phase).toBe("play")
		t.expect(s.lives).toBe(World.TUNING.lives)
		t.expect(s.score).toBe(333)
		t.expect(s.turns).toEqual({})
		t.expect(s.grow).toBe(0)
		t.expect(s.boosting).toBe(false)
		t.expect(s.shedTimer).toBe(World.TUNING.boostShedSeconds)
	end)

	it("returns false for out-of-range id and non-over snake", function()
		local d = seeded(7)
		local w = World.new(1, d)
		local ok1, ev1 = World.revive(w, 0, d)
		t.expect(ok1).toBe(false)
		t.expect(#ev1).toBe(0)
		local ok2, ev2 = World.revive(w, 1, d)
		t.expect(ok2).toBe(false)
		t.expect(#ev2).toBe(0)
	end)
end)
