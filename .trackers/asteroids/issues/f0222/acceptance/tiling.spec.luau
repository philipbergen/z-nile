--!strict
-- f0222 AC1: tiled wrap-around copy selection at true shortest distance and deterministic 3-D rock tumble.
local Field = require("@logic/Field")
local Tiling = require("@logic/Tiling")
local t = require("@tests/lib/t")

local F = Field.CLASSIC

local function findCopy(copies: { Tiling.Copy }, id: number, tx: number, ty: number): Tiling.Copy?
	for _, c in copies do
		if c.id == id and c.tileX == tx and c.tileY == ty then
			return c
		end
	end
	return nil
end

return t.spec("f0222 tiling and rock tumble", function(it)
	it("places a rock near the opposite edge at its true shortest wrapped distance", function()
		t.expect(Tiling.DEFAULT.tileRange).toBe(1)
		t.expect(Tiling.DEFAULT.drawRadius).toBe(900)
		t.expect(Tiling.DEFAULT.maxCopies).toBe(128)
		local bodies: { Tiling.Body } = {
			{ id = 1, kind = "rock", x = 1000, y = 384, radius = 40, size = "large" },
		}
		local copies = Tiling.copies(F, 24, 384, bodies, { drawRadius = 500, maxCopies = 64, tileRange = 1 })
		t.expect(#copies >= 1).toBe(true)
		-- base delta from x=24 to x=1000 across width 1024 is -48
		local base = findCopy(copies, 1, 0, 0)
		t.expect(base ~= nil).toBe(true)
		t.expect(base and math.abs(base.dx + 48) < 1e-6).toBe(true)
		t.expect(base and math.abs(base.dy) < 1e-6).toBe(true)
		t.expect(base and math.abs(base.dist - 48) < 1e-6).toBe(true)
	end)

	it("includes wrap-around tile copies across cardinal and diagonal corner boundaries", function()
		local bodies: { Tiling.Body } = {
			{ id = 7, kind = "rock", x = 50, y = 50, radius = 40, size = "large" },
		}
		-- Viewer at (50, 50); diagonal copies sit at sqrt(1024^2 + 768^2) = 1280
		local copies = Tiling.copies(F, 50, 50, bodies, { drawRadius = 1300, maxCopies = 64, tileRange = 1 })
		local center = findCopy(copies, 7, 0, 0)
		local right = findCopy(copies, 7, 1, 0)
		local left = findCopy(copies, 7, -1, 0)
		local up = findCopy(copies, 7, 0, 1)
		local down = findCopy(copies, 7, 0, -1)
		local ne = findCopy(copies, 7, 1, 1)
		local nw = findCopy(copies, 7, -1, 1)
		local se = findCopy(copies, 7, 1, -1)
		local sw = findCopy(copies, 7, -1, -1)
		t.expect(center ~= nil).toBe(true)
		t.expect(right ~= nil).toBe(true)
		t.expect(left ~= nil).toBe(true)
		t.expect(up ~= nil).toBe(true)
		t.expect(down ~= nil).toBe(true)
		t.expect(ne ~= nil and ne.tileX == 1 and ne.tileY == 1).toBe(true)
		t.expect(nw ~= nil and nw.tileX == -1 and nw.tileY == 1).toBe(true)
		t.expect(se ~= nil and se.tileX == 1 and se.tileY == -1).toBe(true)
		t.expect(sw ~= nil and sw.tileX == -1 and sw.tileY == -1).toBe(true)
		t.expect(right and math.abs(right.dx - 1024) < 1e-6).toBe(true)
		t.expect(up and math.abs(up.dy - 768) < 1e-6).toBe(true)
		t.expect(ne and math.abs(ne.dist - 1280) < 1e-6).toBe(true)
	end)

	it("culls copies strictly beyond drawRadius + body.radius", function()
		local bodies: { Tiling.Body } = {
			{ id = 2, kind = "rock", x = 500, y = 384, radius = 10, size = "small" },
		}
		local copies = Tiling.copies(F, 100, 384, bodies, { drawRadius = 300, maxCopies = 64, tileRange = 1 })
		-- distance is 400, > 300 + 10
		t.expect(#copies).toBe(0)
		local edgeCopies =
			Tiling.copies(F, 100, 384, bodies, { drawRadius = 390, maxCopies = 64, tileRange = 1 })
		-- distance is 400, == 390 + 10 (inclusive)
		t.expect(#edgeCopies).toBe(1)
	end)

	it("sorts by ascending distance with id/tile tie-breaks and caps output at maxCopies", function()
		local bodies: { Tiling.Body } = {
			{ id = 10, kind = "rock", x = 300, y = 384, radius = 20, size = "medium" },
			{ id = 20, kind = "rock", x = 150, y = 384, radius = 20, size = "medium" },
			{ id = 30, kind = "rock", x = 200, y = 384, radius = 20, size = "medium" },
			{ id = 40, kind = "saucer", x = 120, y = 384, radius = 20 },
			-- tie on distance with id 40: lower id wins tie-break
			{ id = 5, kind = "rock", x = 80, y = 384, radius = 20, size = "medium" },
		}
		local copies = Tiling.copies(F, 100, 384, bodies, { drawRadius = 500, maxCopies = 3, tileRange = 1 })
		t.expect(#copies).toBe(3)
		t.expect(copies[1].id).toBe(5)
		t.expect(copies[2].id).toBe(40)
		t.expect(copies[3].id).toBe(20)
		t.expect(copies[1].dist <= copies[2].dist).toBe(true)
		t.expect(copies[2].dist <= copies[3].dist).toBe(true)
	end)

	it("wraps out-of-bounds body coordinates before computing offsets", function()
		local bodies: { Tiling.Body } = {
			{ id = 3, kind = "shot", x = 1024 + 50, y = -10, radius = 2 },
		}
		local copies = Tiling.copies(F, 40, 758, bodies, { drawRadius = 200, maxCopies = 16, tileRange = 1 })
		local c = findCopy(copies, 3, 0, 0)
		t.expect(c ~= nil).toBe(true)
		t.expect(c and math.abs(c.dx - 10) < 1e-6).toBe(true)
		t.expect(c and math.abs(c.dy) < 1e-6).toBe(true)
	end)

	it("computes deterministic unwrapped 3-D tumble angles per rock id advancing with elapsed", function()
		local cfg = Tiling.TUMBLE_DEFAULT
		local a0 = Tiling.tumble(1, 0, cfg)
		local a1 = Tiling.tumble(1, 0, cfg)
		t.expect(a0.rx).toBe(a1.rx)
		t.expect(a0.ry).toBe(a1.ry)
		t.expect(a0.rz).toBe(a1.rz)
		local aLater = Tiling.tumble(1, 1.0, cfg)
		local aTwo = Tiling.tumble(1, 2.0, cfg)
		-- unwrapped linear progression: phase + rate * elapsed
		local drx = aLater.rx - a0.rx
		local dry = aLater.ry - a0.ry
		local drz = aLater.rz - a0.rz
		t.expect(math.abs((aTwo.rx - aLater.rx) - drx) < 1e-6).toBe(true)
		t.expect(math.abs((aTwo.ry - aLater.ry) - dry) < 1e-6).toBe(true)
		t.expect(math.abs((aTwo.rz - aLater.rz) - drz) < 1e-6).toBe(true)
		t.expect(math.abs(drx) >= cfg.minRate - 1e-6 and math.abs(drx) <= cfg.maxRate + 1e-6).toBe(true)
		t.expect(math.abs(dry) >= cfg.minRate - 1e-6 and math.abs(dry) <= cfg.maxRate + 1e-6).toBe(true)
		t.expect(math.abs(drz) >= cfg.minRate - 1e-6 and math.abs(drz) <= cfg.maxRate + 1e-6).toBe(true)
		local b0 = Tiling.tumble(2, 0, cfg)
		local differs = b0.rx ~= a0.rx or b0.ry ~= a0.ry or b0.rz ~= a0.rz
		t.expect(differs).toBe(true)
		-- non-finite elapsed treated as 0
		local bad = Tiling.tumble(1, 0 / 0, cfg)
		t.expect(bad.rx).toBe(a0.rx)
		t.expect(bad.ry).toBe(a0.ry)
		t.expect(bad.rz).toBe(a0.rz)
	end)
end)
