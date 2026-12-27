--!strict
-- FieldRadar unit specs: world coordinate mapping, radar projection/clamping/guards, and camera framing.
local FieldRadar = require("@logic/FieldRadar")
local t = require("@tests/lib/t")

return t.spec("FieldRadar unit", function(it)
	it("maps field center base line to origin and scales x and depth", function()
		local x, y, z = FieldRadar.toWorld(112, 0)
		t.expect(x).toBe(0)
		t.expect(y).toBe(0)
		t.expect(z).toBe(0)

		local x2, y2, z2 = FieldRadar.toWorld(224, 232, 4)
		t.expect(x2).toBe(112 * FieldRadar.SCALE)
		t.expect(y2).toBe(4)
		t.expect(z2).toBe(-232 * FieldRadar.SCALE)
	end)

	it("projects radar coordinates, clamps to [0, 1], and guards bad inputs", function()
		local u0, v0 = FieldRadar.radarNorm(0, 0, 224, 232)
		t.expect(u0).toBe(0)
		t.expect(v0).toBe(1)

		local u1, v1 = FieldRadar.radarNorm(224, 232, 224, 232)
		t.expect(u1).toBe(1)
		t.expect(v1).toBe(0)

		local uc, vc = FieldRadar.radarNorm(-10, 500, 224, 232)
		t.expect(uc).toBe(0)
		t.expect(vc).toBe(0)

		local un, vn = FieldRadar.radarNorm(0 / 0, 10, 224, 232)
		t.expect(un).toBe(0.5)
		t.expect(vn).toBe(0.5)

		local un2, vn2 = FieldRadar.radarNorm(10, math.huge, 224, 232)
		t.expect(un2).toBe(0.5)
		t.expect(vn2).toBe(0.5)

		local uw, vw = FieldRadar.radarNorm(10, 10, 0, 232)
		t.expect(uw).toBe(0.5)
		t.expect(vw).toBe(0.5)

		local ud, vd = FieldRadar.radarNorm(10, 10, 224, -1)
		t.expect(ud).toBe(0.5)
		t.expect(vd).toBe(0.5)
	end)

	it("positions camera behind and above cannon, defaulting width and guarding NaN", function()
		local f = FieldRadar.cameraFrame(112)
		t.expect(f.px).toBe(0)
		t.expect(f.py).toBe(FieldRadar.CAMERA_HEIGHT)
		t.expect(f.pz).toBe(FieldRadar.CAMERA_BACK)
		t.expect(f.tx).toBe(0)
		t.expect(f.ty).toBe(FieldRadar.CAMERA_LOOK_Y)
		t.expect(f.tz).toBe(FieldRadar.CAMERA_LOOK_Z)

		local fn = FieldRadar.cameraFrame(0 / 0)
		t.expect(fn.px).toBe(0)

		local fc = FieldRadar.cameraFrame(50, 100)
		t.expect(fc.px).toBe(0)

		local fl = FieldRadar.cameraFrame(6)
		local fr = FieldRadar.cameraFrame(217)
		t.expect(fl.px < 0).toBe(true)
		t.expect(fr.px > 0).toBe(true)
	end)
end)
