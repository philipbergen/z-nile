--!strict
-- Unit edge cases for Saucers beyond the acceptance specs.
local Saucers = require("@logic/Saucers")
local t = require("@tests/lib/t")

local F = { width = 1024, height = 768 }
local C = Saucers.CLASSIC

return t.spec("Saucers unit", function(it)
	it("moves a small saucer entering from the right edge across the field", function()
		local seq = { 1, 2, 101 } -- small (1 <= 1), side 2 (right, heading left), y = 100
		local i = 0
		local s = Saucers.appear(C, F, 1, function(_n: number): number
			i += 1
			return seq[i]
		end)
		t.expect(s.kind).toBe("small")
		t.expect(s.vx).toBe(-3)
		t.expect(s.vy).toBe(0)
		t.expect(s.x).toBe(0)
		t.expect(s.y).toBe(100)
		-- 341 ticks leaves it 1 unit short of a full crossing
		local left = false
		for _ = 1, 341 do
			left = Saucers.move(s, C, F, function(_n: number): number
				return 2 -- level
			end)
		end
		t.expect(left).toBe(false)
		t.expect(s.travelled).toBe(1023)
		-- tick 342 crosses the full width (1026 >= 1024)
		left = Saucers.move(s, C, F, function(_n: number): number
			return 2
		end)
		t.expect(left).toBe(true)
		t.expect(s.travelled).toBe(1026)
	end)

	it("clamps smallShare to the last entry beyond the share table", function()
		t.expect(Saucers.smallShare(C, 7)).toBe(7)
		t.expect(Saucers.smallShare(C, 99)).toBe(7)
		local seq = { 7, 1, 1 } -- draw 7 <= 7 -> small
		local i = 0
		local s = Saucers.appear(C, F, 50, function(_n: number): number
			i += 1
			return seq[i]
		end)
		t.expect(s.kind).toBe("small")
		local seq2 = { 8, 1, 1 } -- draw 8 > 7 -> large
		i = 0
		local s2 = Saucers.appear(C, F, 50, function(_n: number): number
			i += 1
			return seq2[i]
		end)
		t.expect(s2.kind).toBe("large")
	end)
end)
