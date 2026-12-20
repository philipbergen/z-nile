--!strict
-- f0222 AC4: CockpitInput maps keyboard, gamepad (via steer.held), and all 5 touch controls (including bottom layout
-- and look halves) and respects TestPurchase priority 3000.
local CockpitInput = require("@logic/CockpitInput")
local Look = require("@arcade/Logic/Look")
local Pad = require("@arcade/Logic/Pad")
local Touch = require("@arcade/Logic/Touch")
local t = require("@tests/lib/t")

return t.spec("f0222 cockpit input mapping", function(it)
	it("maps A/D rotate, W thrust, Space fire, Shift hyperspace, and arrow look keys", function()
		local s = CockpitInput.new()
		CockpitInput.setKey(s, "A", true)
		local i1 = CockpitInput.consume(s)
		t.expect(i1.turn).toBe(1)
		t.expect(i1.thrust).toBe(false)
		t.expect(i1.fire).toBe(false)
		t.expect(i1.hyperspace).toBe(false)

		-- opposite rotate keys cancel
		CockpitInput.setKey(s, "D", true)
		t.expect(CockpitInput.consume(s).turn).toBe(0)
		CockpitInput.setKey(s, "A", false)
		t.expect(CockpitInput.consume(s).turn).toBe(-1)
		CockpitInput.setKey(s, "D", false)

		CockpitInput.setKey(s, "W", true)
		CockpitInput.setKey(s, "Space", true)
		CockpitInput.setKey(s, "LeftShift", true)
		local i2 = CockpitInput.consume(s)
		t.expect(i2.thrust).toBe(true)
		t.expect(i2.fire).toBe(true)
		t.expect(i2.hyperspace).toBe(true)

		-- fire and hyperspace are edge-triggered: consumed once per press
		local i3 = CockpitInput.consume(s)
		t.expect(i3.thrust).toBe(true)
		t.expect(i3.fire).toBe(false)
		t.expect(i3.hyperspace).toBe(false)

		-- RightShift also triggers hyperspace
		CockpitInput.setKey(s, "RightShift", true)
		t.expect(CockpitInput.consume(s).hyperspace).toBe(true)

		t.expect(CockpitInput.arrowDir("Up")).toBe("up")
		t.expect(CockpitInput.arrowDir("Down")).toBe("down")
		t.expect(CockpitInput.arrowDir("Left")).toBe("left")
		t.expect(CockpitInput.arrowDir("Right")).toBe("right")
		t.expect(CockpitInput.arrowDir("W")).toBe(nil)
	end)

	it(
		"wires arcade Pad steer.held continuously across frames, RT/A/B, right stick look, and purchaseOpen",
		function()
			local tune = Pad.tune({ axes = "horizontal" })
			local steer = Pad.steerStart()
			local edgeDir
			-- frame 1: tilt left past threshold
			steer, edgeDir = Pad.steer(steer, -0.9, 0, tune)
			t.expect(edgeDir).toBe("left")
			t.expect(steer.held).toBe("left")
			local s = CockpitInput.new()
			CockpitInput.setPadSteer(s, steer.held, false)
			t.expect(CockpitInput.consume(s).turn).toBe(1)

			-- frame 2: stick stays tilted left; edgeDir is nil, steer.held stays "left"
			steer, edgeDir = Pad.steer(steer, -0.9, 0, tune)
			t.expect(edgeDir).toBe(nil)
			t.expect(steer.held).toBe("left")
			CockpitInput.setPadSteer(s, steer.held, false)
			t.expect(CockpitInput.consume(s).turn).toBe(1)

			-- release to center clears steer.held and turn
			steer, edgeDir = Pad.steer(steer, 0, 0, tune)
			t.expect(steer.held).toBe(nil)
			CockpitInput.setPadSteer(s, steer.held, false)
			t.expect(CockpitInput.consume(s).turn).toBe(0)

			-- tilt right continuously
			steer = Pad.steer(steer, 0.9, 0, tune)
			t.expect(steer.held).toBe("right")
			CockpitInput.setPadSteer(s, steer.held, false)
			t.expect(CockpitInput.consume(s).turn).toBe(-1)

			-- purchaseOpen blocks new non-nil tilt while allowing nil release
			CockpitInput.setPadSteer(s, nil, true)
			t.expect(CockpitInput.consume(s).turn).toBe(0)
			CockpitInput.setPadSteer(s, "left", true)
			t.expect(CockpitInput.consume(s).turn).toBe(0)

			CockpitInput.setPadButton(s, "ButtonR2", true, false)
			CockpitInput.setPadButton(s, "ButtonA", true, false)
			CockpitInput.setPadButton(s, "ButtonB", true, false)
			local intent = CockpitInput.consume(s)
			t.expect(intent.thrust).toBe(true)
			t.expect(intent.fire).toBe(true)
			t.expect(intent.hyperspace).toBe(true)
			local nextIntent = CockpitInput.consume(s)
			t.expect(nextIntent.fire).toBe(false)
			t.expect(nextIntent.hyperspace).toBe(false)
			-- release RT while purchaseOpen clears thrust
			CockpitInput.setPadButton(s, "ButtonR2", false, true)
			t.expect(CockpitInput.consume(s).thrust).toBe(false)
			-- look stick feeds Look.turn
			local dyaw, dpitch = Pad.look(0.8, 0.5, 0.1, tune)
			local looked = Look.turn(Look.snap(), dyaw, dpitch)
			t.expect(looked.yaw < 0).toBe(true)
			t.expect(looked.pitch > 0).toBe(true)
		end
	)

	it("maps all 5 touch buttons positively with cancel, release, and edge consumption", function()
		local s = CockpitInput.new()
		CockpitInput.setTouchButton(s, "rotateLeft", true, false)
		t.expect(CockpitInput.consume(s).turn).toBe(1)
		CockpitInput.setTouchButton(s, "rotateRight", true, false)
		t.expect(CockpitInput.consume(s).turn).toBe(0)
		CockpitInput.setTouchButton(s, "rotateLeft", false, false)
		t.expect(CockpitInput.consume(s).turn).toBe(-1)
		CockpitInput.setTouchButton(s, "rotateRight", false, false)
		t.expect(CockpitInput.consume(s).turn).toBe(0)

		CockpitInput.setTouchButton(s, "thrust", true, false)
		CockpitInput.setTouchButton(s, "fire", true, false)
		CockpitInput.setTouchButton(s, "hyper", true, false)
		local i1 = CockpitInput.consume(s)
		t.expect(i1.thrust).toBe(true)
		t.expect(i1.fire).toBe(true)
		t.expect(i1.hyperspace).toBe(true)

		local i2 = CockpitInput.consume(s)
		t.expect(i2.thrust).toBe(true)
		t.expect(i2.fire).toBe(false)
		t.expect(i2.hyperspace).toBe(false)

		CockpitInput.setTouchButton(s, "thrust", false, true)
		t.expect(CockpitInput.consume(s).thrust).toBe(false)
	end)

	it(
		"lays out 5 non-overlapping bottom-region touch buttons >= 44px with look halves outside buttons",
		function()
			t.expect(CockpitInput.TOUCH_LEFT_USE).toBe("look")
			t.expect(CockpitInput.TOUCH_RIGHT_USE).toBe("look")
			t.expect(Touch.MIN_TARGET).toBe(44)
			for _, dims in { { 800, 600 }, { 375, 240 } } do
				local w, h = dims[1], dims[2]
				local rects = CockpitInput.touchLayout(w, h)
				t.expect(#rects).toBe(5)
				local byName: { [string]: CockpitInput.TouchRect } = {}
				for _, r in rects do
					byName[r.name] = r
					t.expect(r.w >= CockpitInput.MIN_TARGET).toBe(true)
					t.expect(r.h >= CockpitInput.MIN_TARGET).toBe(true)
					t.expect(r.x >= 0 and r.y >= h / 2).toBe(true)
					t.expect(r.x + r.w <= w and r.y + r.h <= h).toBe(true)
					if r.side == "left" then
						t.expect(r.x + r.w <= w / 2).toBe(true)
					else
						t.expect(r.x >= w / 2).toBe(true)
					end
				end
				t.expect(byName.rotateLeft and byName.rotateLeft.side).toBe("left")
				t.expect(byName.rotateRight and byName.rotateRight.side).toBe("left")
				t.expect(byName.thrust and byName.thrust.side).toBe("right")
				t.expect(byName.fire and byName.fire.side).toBe("right")
				t.expect(byName.hyper and byName.hyper.side).toBe("right")
				for i = 1, #rects do
					for j = i + 1, #rects do
						local a, b = rects[i], rects[j]
						local overlap = a.x < b.x + b.w
							and a.x + a.w > b.x
							and a.y < b.y + b.h
							and a.y + a.h > b.y
						t.expect(overlap).toBe(false)
					end
				end
				local buttons: { Touch.Button } = {}
				for _, r in rects do
					table.insert(buttons, { name = r.name, rect = { x = r.x, y = r.y, w = r.w, h = r.h } })
				end
				local ctx: Touch.Context = {
					width = w,
					buttons = buttons,
					left = "look",
					right = "look",
				}
				local bName, _, bUse = Touch.zone(ctx, byName.fire.x + 1, byName.fire.y + 1)
				t.expect(bName).toBe("fire")
				t.expect(bUse).toBe("none")
				local lName, _, lUse = Touch.zone(ctx, 10, 10)
				t.expect(lName).toBe(nil)
				t.expect(lUse).toBe("look")
				local rName, _, rUse = Touch.zone(ctx, w - 10, 10)
				t.expect(rName).toBe(nil)
				t.expect(rUse).toBe("look")
			end
		end
	)

	it(
		"binds below TestPurchase priority 3000, blocks presses while purchaseOpen, and allows releases",
		function()
			t.expect(CockpitInput.ACTION_PRIORITY < 3000).toBe(true)
			local s = CockpitInput.new()
			CockpitInput.setKey(s, "W", true, false)
			CockpitInput.setKey(s, "Space", true, true)
			CockpitInput.setPadButton(s, "ButtonB", true, true)
			CockpitInput.setTouchButton(s, "fire", true, true)
			local i = CockpitInput.consume(s)
			t.expect(i.thrust).toBe(true)
			t.expect(i.fire).toBe(false)
			t.expect(i.hyperspace).toBe(false)
			-- releasing W while purchaseOpen clears it so thrust never sticks
			CockpitInput.setKey(s, "W", false, true)
			t.expect(CockpitInput.consume(s).thrust).toBe(false)
			-- reset clears everything
			CockpitInput.setKey(s, "A", true, false)
			CockpitInput.setKey(s, "Space", true, false)
			CockpitInput.reset(s)
			local r = CockpitInput.consume(s)
			t.expect(r.turn).toBe(0)
			t.expect(r.fire).toBe(false)
		end
	)
end)
