--!strict
-- Unit edge cases for Ship beyond the acceptance specs.
local Ship = require("@logic/Ship")
local t = require("@tests/lib/t")

local F = { width = 1024, height = 768 }
local C = Ship.CLASSIC

return t.spec("Ship unit", function(it)
	it("places the nose at headings 0 and 128", function()
		local s = Ship.new(C, 100, 200)
		s.heading = 0
		local nx, ny = Ship.nose(s, C, F)
		t.expect(nx).toBeNear(100 + C.radius, 1e-12)
		t.expect(ny).toBeNear(200, 1e-12)

		s.heading = 128
		nx, ny = Ship.nose(s, C, F)
		t.expect(nx).toBeNear(100 - C.radius, 1e-12)
		t.expect(ny).toBeNear(200, 1e-12)
	end)

	it("wraps the nose across the field edge", function()
		local s = Ship.new(C, 2, 200)
		s.heading = 128
		local nx, ny = Ship.nose(s, C, F)
		t.expect(nx).toBeNear(1024 + 2 - C.radius, 1e-12)
		t.expect(ny).toBeNear(200, 1e-12)
	end)

	it("passes once round after 86 ticks turning by 1", function()
		local s = Ship.new(C, 512, 384)
		local start = s.heading
		for _ = 1, 86 do
			Ship.fly(s, C, F, 1, false)
		end
		-- 86 * 3 = 258, wrapped past 256 leaves start + 2
		t.expect(s.heading).toBe((start + 2) % 256)
		-- after 85 ticks it has not yet passed start (255 headings)
		local s2 = Ship.new(C, 512, 384)
		for _ = 1, 85 do
			Ship.fly(s2, C, F, 1, false)
		end
		t.expect(s2.heading).toBe((start - 1) % 256)
	end)
end)
