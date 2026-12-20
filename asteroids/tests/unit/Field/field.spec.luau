--!strict
-- Unit edge cases for Field beyond the acceptance specs.
local Field = require("@logic/Field")
local t = require("@tests/lib/t")

local F = Field.CLASSIC

return t.spec("Field unit", function(it)
	it("maps each axis direction and one ulp off to the expected heading", function()
		t.expect(Field.heading(1, 0)).toBe(0)
		t.expect(Field.heading(0, 1)).toBe(64)
		t.expect(Field.heading(-1, 0)).toBe(128)
		t.expect(Field.heading(0, -1)).toBe(192)
		-- one tiny step off +x wraps to 0 on either side
		t.expect(Field.heading(1, 1e-15)).toBe(0)
		t.expect(Field.heading(1, -1e-15)).toBe(0)
		-- one tiny step off +y / -x / -y
		t.expect(Field.heading(-1e-15, 1)).toBe(64)
		t.expect(Field.heading(-1, -1e-15)).toBe(128)
		t.expect(Field.heading(1e-15, -1)).toBe(192)
		-- halfway between 0 and 1 rounds to 1
		local half = 0.5 * 2 * math.pi / Field.HEADINGS
		t.expect(Field.heading(math.cos(half), math.sin(half))).toBe(1)
	end)

	it("sweeps a move longer than the radius in both directions", function()
		-- left-to-right across a circle of radius 5 centred at (200, 100)
		t.expect(Field.sweep(F, 150, 100, 100, 0, 200, 100, 5)).toBeNear(0.45, 1e-12)
		-- right-to-left across the same circle
		t.expect(Field.sweep(F, 250, 100, -100, 0, 200, 100, 5)).toBeNear(0.45, 1e-12)
		-- bottom-to-top and top-to-bottom across the same circle
		t.expect(Field.sweep(F, 200, 50, 0, 100, 200, 100, 5)).toBeNear(0.45, 1e-12)
		t.expect(Field.sweep(F, 200, 150, 0, -100, 200, 100, 5)).toBeNear(0.45, 1e-12)
		-- diagonal across the wrap edge, aimed straight through the centre
		-- delta (1010, 762) -> (6, 4) is (20, 10), move is (40, 20)
		local len = math.sqrt(40 * 40 + 20 * 20)
		t.expect(Field.sweep(F, 1010, 762, 40, 20, 6, 4, 5)).toBeNear(0.5 - 5 / len, 1e-12)
	end)

	it("wraps negative values more than one field width away", function()
		local x, y = Field.wrap(F, -1025, -769)
		t.expect(x).toBe(1023)
		t.expect(y).toBe(767)
	end)
end)
