--!strict
-- Touch: the PICK button beside FIRE and the look circle (f0126, d0149).
local Touch = require("@logic/Touch")
local t = require("@tests/lib/t")

return t.spec("Touch pick", function(it)
	local box: Touch.Box = {
		textSize = 10,
		margin = 5,
		iconSize = 10,
		barWidth = 40,
		barHeight = 4,
		safeX = 0,
		safeY = 0,
		safeW = 800,
		safeH = 400,
	}

	it("PICK is FIRE's size, one margin left of it, level with it", function()
		local b = Touch.buttons(box)
		local fire, pick = b.fire, b.pick
		t.expect(pick.w).toBe(fire.w)
		t.expect(pick.h).toBe(fire.h)
		t.expect(pick.y).toBe(fire.y)
		t.expect(pick.x + pick.w + box.margin).toBe(fire.x)
	end)

	it("a point on PICK is the pick zone, and without it nothing responds", function()
		local pick = Touch.buttons(box).pick
		local x, y = pick.x + 1, pick.y + 1
		t.expect(Touch.zone(x, y, { pick = pick })).toBe("pick")
		t.expect(Touch.zone(x, y, {})).toBe(nil)
	end)
end)
