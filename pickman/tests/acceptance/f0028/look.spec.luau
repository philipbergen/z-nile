--!strict
-- Narrowed by c0182: dropped the right-half drag-look delta case and Touch.track drag call (replaced by d0149's look
-- circle in d0149/acceptance/fold.spec and look.spec). Keeps Look.mouse's pitch clamp, yaw wrap and constants (c0204).
-- f0028 AC1: a look-zone move is a pixel delta, applied by Arcade/Logic/Look (pitch clamp, yaw wrap).
local Look = require("@arcade/Logic/Look")
local t = require("@tests/lib/t")

local PI = math.pi

local function inRange(yaw: number): boolean
	return yaw > -PI and yaw <= PI
end

return t.spec("f0028 look deltas", function(it)
	it("a large look delta clamps pitch at maxPitch and keeps yaw in (-pi, pi]", function()
		t.expect(Look.mouse({ yaw = 0, pitch = 0 }, 0, 10000).pitch).toBe(-Look.DEFAULT.maxPitch)
		t.expect(Look.mouse({ yaw = 0, pitch = 0 }, 0, -10000).pitch).toBe(Look.DEFAULT.maxPitch)
		local spun = Look.mouse({ yaw = 0, pitch = 0 }, -100000, 0)
		t.expect(inRange(spun.yaw)).toBe(true)
		t.expect(Look.DEFAULT.radiansPerPixel).toBe(0.004)
		t.expect(Look.DEFAULT.maxPitch > 0 and Look.DEFAULT.maxPitch < PI / 2).toBe(true)
	end)
end)
