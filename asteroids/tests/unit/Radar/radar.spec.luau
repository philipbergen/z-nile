--!strict
-- Unit edge cases for Radar beyond the acceptance specs.
local Radar = require("@logic/Radar")
local t = require("@tests/lib/t")

local F = { width = 1024, height = 768 }

return t.spec("Radar unit", function(it)
	it("returns an empty list for zero blips", function()
		t.expect(#Radar.project(F, 512, 384, 64, {})).toBe(0)
	end)

	it("projects a blip behind the ship to -ry and keeps unit-circle boundary unclamped", function()
		local blips = Radar.project(F, 512, 384, 64, {
			{ kind = "rock", x = 512, y = 384 - 640, size = "large" },
		}, { range = 640 })
		-- y = -256 wraps to dy = +128 across height 768; test exact range 256
		t.expect(#blips).toBe(1)
		local exact = Radar.project(F, 512, 384, 64, {
			{ kind = "saucer", x = 512, y = 384 - 200 },
		}, { range = 200 })
		t.expect(exact[1].clamped).toBe(false)
		t.expect(exact[1].rx).toBeNear(0, 1e-6)
		t.expect(exact[1].ry).toBeNear(-1, 1e-6)
	end)

	it("skips NaN and -huge coordinates", function()
		local blips = Radar.project(F, 512, 384, 0, {
			{ kind = "shot", x = -math.huge, y = 0 },
			{ kind = "ally", x = 512, y = 0 / 0 },
		})
		t.expect(#blips).toBe(0)
	end)
end)
