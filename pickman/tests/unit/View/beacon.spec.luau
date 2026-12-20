--!strict
-- Unit spec for View.BEACON, View.beacon, View.elevated and View.beacons (f0235).
local View = require("@logic/View")
local t = require("@tests/lib/t")

local WALL = View.SCALE.wallHeight
local EYE = View.SCALE.eyeHeight

return t.spec("View power pellet beacons", function(it)
	it("places a beacon on the slot's tile centre from pellet height to BEACON.top", function()
		local slot = { x = 3, y = 5, kind = "power" :: "power" }
		local b = View.beacon(slot)
		local wx, wz = View.world(3, 5)
		local bottom = View.PELLET.height
		local top = View.BEACON.top
		t.expect(b.x).toBe(wx)
		t.expect(b.z).toBe(wz)
		t.expect(b.width).toBe(View.BEACON.width)
		t.expect(b.height).toBeNear(top - bottom, 1e-6)
		t.expect(b.y).toBeNear((bottom + top) / 2, 1e-6)
	end)

	it("marks an eye as elevated strictly above wallHeight and rejects nil, NaN and inf", function()
		t.expect(View.elevated(nil)).toBe(false)
		t.expect(View.elevated(0 / 0)).toBe(false)
		t.expect(View.elevated(math.huge)).toBe(false)
		t.expect(View.elevated(-math.huge)).toBe(false)
		t.expect(View.elevated(EYE)).toBe(false)
		t.expect(View.elevated(WALL)).toBe(false)
		t.expect(View.elevated(WALL + 0.001)).toBe(true)
		t.expect(View.elevated(EYE + 14)).toBe(true)
	end)

	it("keys every power slot and no other slot", function()
		local slots: { { x: number, y: number, kind: "pellet" | "power" } } = {
			{ x = 1, y = 1, kind = "pellet" },
			{ x = 1, y = 3, kind = "power" },
			{ x = 2, y = 3, kind = "pellet" },
			{ x = 10, y = 3, kind = "power" },
		}
		local present = { true, true, true, false }
		local res = View.beacons(slots, present, true, nil)
		t.expect(res[1]).toBe(nil)
		t.expect(res[3]).toBe(nil)
		t.expect(res[2]).toBe(true)
		t.expect(res[4]).toBe(false)
	end)

	it("hides every beacon when not elevated or when presence is false/missing", function()
		local slots = {
			{ x = 1, y = 3, kind = "power" :: "power" },
			{ x = 10, y = 3, kind = "power" :: "power" },
		}
		t.expect(View.beacons(slots, { true, true }, false, nil)).toEqual({ [1] = false, [2] = false })
		t.expect(View.beacons(slots, { true }, true, nil)).toEqual({ [1] = true, [2] = false })
		t.expect(View.beacons(slots, { false, true }, true, nil)).toEqual({ [1] = false, [2] = true })
	end)

	it("hides a beacon strictly within BEACON.clear tiles of pose, showing it at the exact edge", function()
		local slots = {
			{ x = 5, y = 5, kind = "power" :: "power" },
			{ x = 20, y = 5, kind = "power" :: "power" },
		}
		local clear = View.BEACON.clear
		t.expect(View.beacons(slots, { true, true }, true, { x = 5 + clear - 0.01, y = 5 })).toEqual({
			[1] = false,
			[2] = true,
		})
		t.expect(View.beacons(slots, { true, true }, true, { x = 5 + clear, y = 5 })).toEqual({
			[1] = true,
			[2] = true,
		})
		t.expect(View.beacons(slots, { true, true }, true, { x = 5 + 1, y = 5 + 1 })).toEqual({
			[1] = false,
			[2] = true,
		})
	end)
end)
