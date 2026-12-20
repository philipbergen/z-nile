--!strict
-- Unit edge cases for Rocks beyond the acceptance specs.
local Rocks = require("@logic/Rocks")
local t = require("@tests/lib/t")

return t.spec("Rocks unit", function(it)
	it("computes steps 1 and 8 of every size range", function()
		t.expect(Rocks.speed("large", 1)).toBeNear(0.75, 1e-12)
		t.expect(Rocks.speed("large", 8)).toBeNear(1.5, 1e-12)
		t.expect(Rocks.speed("medium", 1)).toBeNear(1, 1e-12)
		t.expect(Rocks.speed("medium", 8)).toBeNear(2.25, 1e-12)
		t.expect(Rocks.speed("small", 1)).toBeNear(1.25, 1e-12)
		t.expect(Rocks.speed("small", 8)).toBeNear(3, 1e-12)
	end)

	it("splits a small rock into an empty list", function()
		local small: Rocks.Rock = { id = 7, size = "small", x = 100, y = 200, vx = 1, vy = -1 }
		local draws = 0
		local pieces = Rocks.split(small, 8, function(_n: number): number
			draws += 1
			return 1
		end)
		t.expect(#pieces).toBe(0)
		t.expect(draws).toBe(0)
	end)

	it("numbers split pieces sequentially from firstId at the parent centre", function()
		local large: Rocks.Rock = { id = 1, size = "large", x = 300, y = 400, vx = 2, vy = 2 }
		local i = 0
		local seq = { 1, 1, 65, 8 }
		local pieces = Rocks.split(large, 42, function(_n: number): number
			i += 1
			return seq[i]
		end)
		t.expect(#pieces).toBe(2)
		t.expect(pieces[1].id).toBe(42)
		t.expect(pieces[1].size).toBe("medium")
		t.expect(pieces[1].x).toBe(300)
		t.expect(pieces[1].y).toBe(400)
		t.expect(pieces[1].vx).toBeNear(1, 1e-12)
		t.expect(pieces[2].id).toBe(43)
		t.expect(pieces[2].vy).toBeNear(2.25, 1e-12)
	end)
end)
