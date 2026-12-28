--!strict
-- Unit edge cases for Tiling beyond the acceptance specs.
local Tiling = require("@logic/Tiling")
local t = require("@tests/lib/t")

local F = { width = 1024, height = 768 }

return t.spec("Tiling unit", function(it)
	it("returns an empty list for zero bodies", function()
		local copies = Tiling.copies(F, 512, 384, {})
		t.expect(#copies).toBe(0)
	end)

	it("returns no copies when maxCopies is 0 or negative", function()
		local bodies: { Tiling.Body } = {
			{ id = 1, kind = "rock", x = 512, y = 384, radius = 20, size = "medium" },
		}
		t.expect(#Tiling.copies(F, 512, 384, bodies, { drawRadius = 900, maxCopies = 0, tileRange = 1 }))
			.toBe(0)
		t.expect(#Tiling.copies(F, 512, 384, bodies, { drawRadius = 900, maxCopies = -2, tileRange = 1 }))
			.toBe(0)
	end)

	it("breaks equal-distance ties by id, then tileX, then tileY", function()
		local bodies: { Tiling.Body } = {
			{ id = 1, kind = "rock", x = 0, y = 0, radius = 10, size = "small" },
		}
		local copies = Tiling.copies(F, 512, 0, bodies, { drawRadius = 600, maxCopies = 16, tileRange = 1 })
		-- viewer at (512, 0), body at (0, 0) -> bx = -512; tileX=0 gives dx=-512, tileX=1 gives dx=+512
		t.expect(#copies).toBe(2)
		t.expect(copies[1].tileX).toBe(0)
		t.expect(copies[2].tileX).toBe(1)
	end)

	it("produces unwrapped angles for large elapsed and treats inf as 0", function()
		local a0 = Tiling.tumble(99, 0)
		local a100 = Tiling.tumble(99, 100)
		local aInf = Tiling.tumble(99, math.huge)
		t.expect(aInf.rx).toBe(a0.rx)
		t.expect(aInf.ry).toBe(a0.ry)
		t.expect(aInf.rz).toBe(a0.rz)
		t.expect(math.abs(a100.rx - a0.rx) > 2 * math.pi).toBe(true)
	end)
end)
