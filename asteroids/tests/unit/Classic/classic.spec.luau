--!strict
-- Unit edge cases for Classic beyond the acceptance specs.
local Classic = require("@logic/Classic")
local t = require("@tests/lib/t")

return t.spec("Classic unit", function(it)
	it("ignores extra keys on the input table", function()
		local g = Classic.new(42)
		local extra: any = { turn = -1, thrust = false, fire = false, hyperspace = false, cheat = true }
		local before = g.ship.heading
		Classic.step(g, extra)
		t.expect(g.ship.heading).toBe((before - 3) % 256)
		t.expect(#g.shots).toBe(0)
		t.expect(g.shipState).toBe("alive")
	end)

	it("treats a seed of -0 the same as 0", function()
		local a = Classic.new(-0)
		local b = Classic.new(0)
		t.expect(a.rng).toBe(b.rng)
		t.expect(#a.rocks).toBe(#b.rocks)
		for i = 1, #a.rocks do
			t.expect(a.rocks[i].x).toBe(b.rocks[i].x)
			t.expect(a.rocks[i].y).toBe(b.rocks[i].y)
			t.expect(a.rocks[i].vx).toBe(b.rocks[i].vx)
			t.expect(a.rocks[i].vy).toBe(b.rocks[i].vy)
		end
	end)

	it("caps rockCount at maxRocks", function()
		t.expect(Classic.rockCount(Classic.CONFIG, 1)).toBe(4)
		t.expect(Classic.rockCount(Classic.CONFIG, 2)).toBe(6)
		t.expect(Classic.rockCount(Classic.CONFIG, 5)).toBe(11)
		t.expect(Classic.rockCount(Classic.CONFIG, 99)).toBe(11)
	end)
end)
