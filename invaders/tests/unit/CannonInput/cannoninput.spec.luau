--!strict
-- CannonInput unit specs: constants, per-key keyboard tracking, gamepad steer/button mapping,
-- touch button mapping with purchaseOpen gating, reset, and touch layout bounds.
local CannonInput = require("@logic/CannonInput")
local t = require("@tests/lib/t")

return t.spec("CannonInput unit", function(it)
	it("exposes ACTION_PRIORITY below 3000 and MIN_TARGET 44", function()
		t.expect(CannonInput.ACTION_PRIORITY).toBe(2000)
		t.expect(CannonInput.MIN_TARGET).toBe(44)
	end)

	it("tracks A/D and Left/Right independently with opposite cancellation", function()
		local s = CannonInput.new()
		CannonInput.setKey(s, "A", true)
		CannonInput.setKey(s, "Left", true)
		CannonInput.setKey(s, "A", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })

		CannonInput.setKey(s, "D", true)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

		CannonInput.setKey(s, "Left", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })

		CannonInput.setKey(s, "Right", true)
		CannonInput.setKey(s, "D", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })

		CannonInput.setKey(s, "Right", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
	end)

	it("latches Space, ButtonA, ButtonR2, and touch fire as single-use edges", function()
		local s = CannonInput.new()
		CannonInput.setKey(s, "Space", true)
		t.expect(CannonInput.consume(s).fire).toBe(true)
		t.expect(CannonInput.consume(s).fire).toBe(false)

		CannonInput.setPadButton(s, "ButtonA", true)
		t.expect(CannonInput.consume(s).fire).toBe(true)
		t.expect(CannonInput.consume(s).fire).toBe(false)

		CannonInput.setPadButton(s, "ButtonR2", true)
		t.expect(CannonInput.consume(s).fire).toBe(true)
		t.expect(CannonInput.consume(s).fire).toBe(false)

		CannonInput.setTouchButton(s, "fire", true)
		t.expect(CannonInput.consume(s).fire).toBe(true)
		t.expect(CannonInput.consume(s).fire).toBe(false)
	end)

	it("drops presses while purchaseOpen is true and lets releases clear held state", function()
		local s = CannonInput.new()
		CannonInput.setKey(s, "A", true)
		CannonInput.setPadSteer(s, "left")
		CannonInput.setPadButton(s, "DPadLeft", true)
		CannonInput.setTouchButton(s, "left", true)

		-- While open, presses are ignored
		CannonInput.setKey(s, "D", true, true)
		CannonInput.setKey(s, "Space", true, true)
		CannonInput.setPadSteer(s, "right", true)
		CannonInput.setPadButton(s, "ButtonA", true, true)
		CannonInput.setTouchButton(s, "right", true, true)
		CannonInput.setTouchButton(s, "fire", true, true)
		t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })

		-- Releases still clear held state
		CannonInput.setKey(s, "A", false, true)
		CannonInput.setPadSteer(s, nil, true)
		CannonInput.setPadButton(s, "DPadLeft", false, true)
		CannonInput.setTouchButton(s, "left", false, true)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
	end)

	it("clears all held state and pending fire on reset", function()
		local s = CannonInput.new()
		CannonInput.setKey(s, "D", true)
		CannonInput.setPadSteer(s, "left")
		CannonInput.setPadButton(s, "DPadRight", true)
		CannonInput.setTouchButton(s, "left", true)
		CannonInput.setKey(s, "Space", true)
		CannonInput.reset(s)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
	end)

	it("ignores unknown keys, buttons, and pad directions", function()
		local s = CannonInput.new()
		CannonInput.setKey(s, "Q", true)
		CannonInput.setPadSteer(s, "up")
		CannonInput.setPadButton(s, "ButtonX", true)
		CannonInput.setTouchButton(s, "jump", true)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
	end)

	it("lays out left, right, and square fire buttons without overlap on small and wide screens", function()
		for _, dims in { { 844, 390 }, { 320, 568 }, { 1920, 1080 } } do
			local w, h = dims[1], dims[2]
			local rects = CannonInput.touchLayout(w, h)
			t.expect(#rects).toBe(3)
			local byName: { [string]: CannonInput.TouchRect } = {}
			for _, r in rects do
				byName[r.name] = r
				t.expect(r.w >= CannonInput.MIN_TARGET).toBe(true)
				t.expect(r.h >= CannonInput.MIN_TARGET).toBe(true)
				t.expect(r.x >= 0 and r.x + r.w <= w).toBe(true)
				t.expect(r.y >= h / 2 and r.y + r.h <= h).toBe(true)
			end
			t.expect(byName.left.x + byName.left.w <= w / 2).toBe(true)
			t.expect(byName.right.x + byName.right.w <= w / 2).toBe(true)
			t.expect(byName.left.x + byName.left.w <= byName.right.x).toBe(true)
			t.expect(byName.fire.x >= w / 2).toBe(true)
			t.expect(byName.fire.w).toBe(byName.fire.h)
		end
	end)
end)
