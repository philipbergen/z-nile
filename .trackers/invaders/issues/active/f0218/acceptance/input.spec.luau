--!strict
-- f0218 AC1: CannonInput maps keyboard (per-key a/d/left/right), gamepad (horizontal stick held), and touch
-- LEFT/RIGHT/FIRE into Invaders intents, respects TestPurchase.PRIORITY (3000), drops presses while a purchase
-- screen is open while letting releases clear held state, and lays out non-overlapping bottom-region touch
-- targets >= 44 px across landscape and narrow portrait screens.
local CannonInput = require("@logic/CannonInput")
local Pad = require("@arcade/Logic/Pad")
local Touch = require("@arcade/Logic/Touch")
local t = require("@tests/lib/t")

local TEST_PURCHASE_PRIORITY = 3000

local function checkLayout(w: number, h: number)
	local rects = CannonInput.touchLayout(w, h)
	t.expect(#rects).toBe(3)
	local byName: { [string]: any } = {}
	for _, r in rects do
		byName[r.name] = r
		t.expect(r.w >= CannonInput.MIN_TARGET).toBe(true)
		t.expect(r.h >= CannonInput.MIN_TARGET).toBe(true)
		t.expect(r.x >= 0 and r.y >= h / 2).toBe(true)
		t.expect(r.x + r.w <= w and r.y + r.h <= h).toBe(true)
	end
	t.expect(byName.left ~= nil and byName.right ~= nil and byName.fire ~= nil).toBe(true)
	t.expect(byName.left.side).toBe("left")
	t.expect(byName.right.side).toBe("left")
	t.expect(byName.fire.side).toBe("right")
	t.expect(byName.left.x + byName.left.w <= w / 2).toBe(true)
	t.expect(byName.right.x + byName.right.w <= w / 2).toBe(true)
	t.expect(byName.fire.x >= w / 2).toBe(true)
	t.expect(byName.fire.w).toBe(byName.fire.h)
	for i = 1, #rects do
		for j = i + 1, #rects do
			local a, b = rects[i], rects[j]
			local sep = a.x + a.w <= b.x or b.x + b.w <= a.x or a.y + a.h <= b.y or b.y + b.h <= a.y
			t.expect(sep).toBe(true)
		end
	end
	local btns = {}
	for _, r in rects do
		table.insert(btns, { name = r.name, rect = { x = r.x, y = r.y, w = r.w, h = r.h } })
	end
	local ctx: Touch.Context = { width = w, buttons = btns, left = "none", right = "none" }
	local hitLeft = Touch.zone(ctx, byName.left.x + 1, byName.left.y + 1)
	local hitRight = Touch.zone(ctx, byName.right.x + 1, byName.right.y + 1)
	local hitFire = Touch.zone(ctx, byName.fire.x + 1, byName.fire.y + 1)
	t.expect(hitLeft).toBe("left")
	t.expect(hitRight).toBe("right")
	t.expect(hitFire).toBe("fire")
end

return t.spec("f0218 CannonInput", function(it)
	it(
		"constants keep action priority below TestPurchase and min target at least Touch.MIN_TARGET",
		function()
			t.expect(CannonInput.ACTION_PRIORITY < TEST_PURCHASE_PRIORITY).toBe(true)
			t.expect(CannonInput.MIN_TARGET >= Touch.MIN_TARGET).toBe(true)
		end
	)

	it("maps A/D and Left/Right independently with opposite cancellation and Space fire edge", function()
		local s = CannonInput.new()
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

		CannonInput.setKey(s, "A", true)
		t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })
		CannonInput.setKey(s, "D", true)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
		CannonInput.setKey(s, "A", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })
		CannonInput.setKey(s, "D", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

		-- Holding A + Left together and releasing A keeps Left active (and same for D + Right)
		CannonInput.setKey(s, "A", true)
		CannonInput.setKey(s, "Left", true)
		CannonInput.setKey(s, "A", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })
		CannonInput.setKey(s, "Left", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

		CannonInput.setKey(s, "D", true)
		CannonInput.setKey(s, "Right", true)
		CannonInput.setKey(s, "Right", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })
		CannonInput.setKey(s, "D", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

		CannonInput.setKey(s, "Space", true)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = true })
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
		CannonInput.setKey(s, "Space", false)
		t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
	end)

	it(
		"drives gamepad horizontal steer continuously from Pad steer.held, plus D-pad, A and R2 fire",
		function()
			local tuning = Pad.tune({ axes = "horizontal" })
			local steer = Pad.steerStart()
			local s = CannonInput.new()

			steer = Pad.steer(steer, -0.9, 0, tuning)
			CannonInput.setPadSteer(s, steer.held)
			t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })

			local nextSteer, edge = Pad.steer(steer, -0.9, 0, tuning)
			t.expect(edge).toBe(nil)
			CannonInput.setPadSteer(s, nextSteer.held)
			t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })

			steer = Pad.steer(nextSteer, 0, 0, tuning)
			CannonInput.setPadSteer(s, steer.held)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

			CannonInput.setPadButton(s, "DPadRight", true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })
			CannonInput.setPadButton(s, "DPadLeft", true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
			CannonInput.setPadButton(s, "DPadRight", false)
			t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })
			CannonInput.setPadButton(s, "DPadLeft", false)

			CannonInput.setPadButton(s, "ButtonA", true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = true })
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
			CannonInput.setPadButton(s, "ButtonA", false)

			CannonInput.setPadButton(s, "ButtonR2", true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = true })
			CannonInput.setPadButton(s, "ButtonR2", false)
		end
	)

	it(
		"maps touch LEFT/RIGHT/FIRE buttons and drops presses while allowing releases during purchaseOpen",
		function()
			local s = CannonInput.new()
			CannonInput.setTouchButton(s, "left", true)
			t.expect(CannonInput.consume(s)).toEqual({ move = -1, fire = false })
			CannonInput.setTouchButton(s, "right", true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
			CannonInput.setTouchButton(s, "left", false)
			t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })
			CannonInput.setTouchButton(s, "fire", true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = true })
			CannonInput.setTouchButton(s, "fire", false)

			-- While purchaseOpen is true, new presses are dropped, but releases clear held inputs
			CannonInput.setKey(s, "A", true, true)
			CannonInput.setKey(s, "Space", true, true)
			CannonInput.setPadSteer(s, "left", true)
			CannonInput.setPadButton(s, "ButtonA", true, true)
			CannonInput.setTouchButton(s, "fire", true, true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })

			CannonInput.setTouchButton(s, "right", false, true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

			CannonInput.setPadSteer(s, "right", false)
			t.expect(CannonInput.consume(s)).toEqual({ move = 1, fire = false })
			CannonInput.setPadSteer(s, nil, true)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })

			CannonInput.setKey(s, "D", true)
			CannonInput.setKey(s, "Space", true)
			CannonInput.reset(s)
			t.expect(CannonInput.consume(s)).toEqual({ move = 0, fire = false })
		end
	)

	it(
		"lays out LEFT/RIGHT and square FIRE disc without overlap on landscape and narrow portrait screens",
		function()
			checkLayout(844, 390)
			checkLayout(320, 568)
		end
	)
end)
