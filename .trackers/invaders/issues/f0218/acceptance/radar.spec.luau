--!strict
-- f0218 AC2: FieldRadar maps 2-D field units into Roblox 3-D world coordinates, projects the full field onto
-- normalized top-down radar coordinates with safe boundary guards, and positions the cannon-seat camera so the
-- whole formation fits in view.
local FieldRadar = require("@logic/FieldRadar")
local t = require("@tests/lib/t")

return t.spec("f0218 FieldRadar", function(it)
	it("maps field center base line to world origin, +x to +X, and +d downrange to -Z", function()
		local cx, cy, cz = FieldRadar.toWorld(112, 0)
		t.expect(cx).toBe(0)
		t.expect(cy).toBe(0)
		t.expect(cz).toBe(0)

		local rx, _, rz = FieldRadar.toWorld(224, 232)
		t.expect(rx).toBe(112 * FieldRadar.SCALE)
		t.expect(rz).toBe(-232 * FieldRadar.SCALE)

		local lx, py, lz = FieldRadar.toWorld(0, 464, 5)
		t.expect(lx).toBe(-112 * FieldRadar.SCALE)
		t.expect(py).toBe(5)
		t.expect(lz).toBe(-464 * FieldRadar.SCALE)
	end)

	it(
		"projects radar coordinates, clamps bounds, and returns (0.5, 0.5) on non-finite or non-positive inputs",
		function()
			local u0, v0 = FieldRadar.radarNorm(0, 0, 224, 232)
			t.expect(u0).toBe(0)
			t.expect(v0).toBe(1)

			local uc, vc = FieldRadar.radarNorm(112, 116, 224, 232)
			t.expect(math.abs(uc - 0.5) < 1e-6).toBe(true)
			t.expect(math.abs(vc - 0.5) < 1e-6).toBe(true)

			local u1, v1 = FieldRadar.radarNorm(224, 464, 224, 464)
			t.expect(u1).toBe(1)
			t.expect(v1).toBe(0)

			local ub, vb = FieldRadar.radarNorm(-20, 999, 224, 232)
			t.expect(ub).toBe(0)
			t.expect(vb).toBe(0)
			local uo, vo = FieldRadar.radarNorm(999, -5, 224, 232)
			t.expect(uo).toBe(1)
			t.expect(vo).toBe(1)

			-- Non-finite on both axes or a single axis
			local un1, vn1 = FieldRadar.radarNorm(0 / 0, math.huge, 224, 232)
			t.expect(un1).toBe(0.5)
			t.expect(vn1).toBe(0.5)
			local un2, vn2 = FieldRadar.radarNorm(0 / 0, 100, 224, 232)
			t.expect(un2).toBe(0.5)
			t.expect(vn2).toBe(0.5)
			local un3, vn3 = FieldRadar.radarNorm(100, -math.huge, 224, 232)
			t.expect(un3).toBe(0.5)
			t.expect(vn3).toBe(0.5)

			-- Non-positive field sizes
			local uw, vw = FieldRadar.radarNorm(50, 50, 0, 232)
			t.expect(uw).toBe(0.5)
			t.expect(vw).toBe(0.5)
			local ud, vd = FieldRadar.radarNorm(50, 50, 224, -10)
			t.expect(ud).toBe(0.5)
			t.expect(vd).toBe(0.5)
		end
	)

	it(
		"places camera behind and above the cannon with full width in 16:9 FOV and guards non-finite cannonX",
		function()
			local frameMid = FieldRadar.cameraFrame(112)
			t.expect(frameMid.px).toBe(0)
			t.expect(frameMid.py > 0).toBe(true)
			t.expect(frameMid.pz > 0).toBe(true)
			t.expect(frameMid.tz < 0).toBe(true)
			t.expect(frameMid.tx).toBe(frameMid.px)

			local frameCustom = FieldRadar.cameraFrame(50, 100)
			t.expect(frameCustom.px).toBe(0)

			local frameNaN = FieldRadar.cameraFrame(0 / 0)
			t.expect(frameNaN.px).toBe(0)

			local frameLeft = FieldRadar.cameraFrame(6)
			local frameRight = FieldRadar.cameraFrame(217)
			t.expect(frameLeft.px < frameMid.px).toBe(true)
			t.expect(frameRight.px > frameMid.px).toBe(true)

			local halfVert = math.rad(FieldRadar.CAMERA_FOV / 2)
			local halfHoriz = math.atan(math.tan(halfVert) * (16 / 9))
			local frontX0 = FieldRadar.toWorld(0, 120)
			local frontX1, _, frontZ = FieldRadar.toWorld(224, 120)
			for _, f in { frameLeft, frameMid, frameRight } do
				local dz = f.pz - frontZ
				t.expect(dz > 0).toBe(true)
				t.expect(math.atan(math.abs(frontX0 - f.px) / dz) < halfHoriz).toBe(true)
				t.expect(math.atan(math.abs(frontX1 - f.px) / dz) < halfHoriz).toBe(true)
			end
		end
	)
end)
