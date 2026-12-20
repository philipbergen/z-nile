--!strict
-- f0222 AC2: round top-down radar centered on the viewer ship, rotated to heading, wrapping and clamping cleanly.
local Field = require("@logic/Field")
local Radar = require("@logic/Radar")
local t = require("@tests/lib/t")

local F = Field.CLASSIC

return t.spec("f0222 radar projection", function(it)
	it("places blips ahead at +ry and to the right at +rx relative to ship heading", function()
		-- heading 64 is +y (up)
		local inputs: { Radar.InputBlip } = {
			{ kind = "rock", x = 512, y = 384 + 320, size = "large" },
			{ kind = "saucer", x = 512 + 160, y = 384 },
			{ kind = "ally", x = 512 - 320, y = 384 },
		}
		local blips = Radar.project(F, 512, 384, 64, inputs, { range = 640 })
		t.expect(#blips).toBe(3)
		t.expect(math.abs(blips[1].rx) < 1e-6).toBe(true)
		t.expect(math.abs(blips[1].ry - 0.5) < 1e-6).toBe(true)
		t.expect(blips[1].clamped).toBe(false)
		t.expect(blips[1].size).toBe("large")
		t.expect(math.abs(blips[2].rx - 0.25) < 1e-6).toBe(true)
		t.expect(math.abs(blips[2].ry) < 1e-6).toBe(true)
		t.expect(math.abs(blips[3].rx + 0.5) < 1e-6).toBe(true)
		t.expect(math.abs(blips[3].ry) < 1e-6).toBe(true)
	end)

	it("rotates coordinates with heading 0 (+x forward, -y right)", function()
		local inputs: { Radar.InputBlip } = {
			{ kind = "rock", x = 512 + 320, y = 384, size = "small" },
			{ kind = "shot", x = 512, y = 384 - 160 },
		}
		local blips = Radar.project(F, 512, 384, 0, inputs, { range = 640 })
		t.expect(#blips).toBe(2)
		t.expect(math.abs(blips[1].rx) < 1e-6).toBe(true)
		t.expect(math.abs(blips[1].ry - 0.5) < 1e-6).toBe(true)
		t.expect(math.abs(blips[2].rx - 0.25) < 1e-6).toBe(true)
		t.expect(math.abs(blips[2].ry) < 1e-6).toBe(true)
	end)

	it("uses the shortest wrapped offset across field edges", function()
		-- heading 0 (+x forward); viewer near x=1000, blip at x=24 is +48 ahead across wrap
		local blips = Radar.project(F, 1000, 384, 0, {
			{ kind = "saucerShot", x = 24, y = 384 },
		}, { range = 640 })
		t.expect(#blips).toBe(1)
		t.expect(math.abs(blips[1].rx) < 1e-6).toBe(true)
		t.expect(math.abs(blips[1].ry - 48 / 640) < 1e-6).toBe(true)
		t.expect(blips[1].clamped).toBe(false)
	end)

	it("clamps blips beyond radar range onto the unit circle and sets clamped = true", function()
		local blips = Radar.project(F, 512, 384, 64, {
			{ kind = "rock", x = 512, y = 384 + 300, size = "medium" },
		}, { range = 150 })
		t.expect(#blips).toBe(1)
		t.expect(blips[1].clamped).toBe(true)
		local len = math.sqrt(blips[1].rx * blips[1].rx + blips[1].ry * blips[1].ry)
		t.expect(math.abs(len - 1) < 1e-6).toBe(true)
		t.expect(blips[1].ry > 0.99).toBe(true)
	end)

	it(
		"skips non-finite blip coordinates cleanly and preserves Radar.DEFAULT range covering the full field",
		function()
			t.expect(Radar.DEFAULT.range >= 640).toBe(true)
			local blips = Radar.project(F, 512, 384, 64, {
				{ kind = "rock", x = 0 / 0, y = 384, size = "small" },
				{ kind = "rock", x = 512, y = math.huge, size = "small" },
				{ kind = "rock", x = 512, y = 384, size = "small" },
			})
			t.expect(#blips).toBe(1)
			t.expect(blips[1].rx).toBe(0)
			t.expect(blips[1].ry).toBe(0)
		end
	)
end)
