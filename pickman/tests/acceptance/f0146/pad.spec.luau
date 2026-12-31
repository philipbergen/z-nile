--!strict
-- f0146 AC1 and AC2 (updated by c0204): Pickman's Logic/Pad keeps the button map, CONTINUE and action, plus
-- DIRS/intent mapping Arcade/Logic/Pad directions to Movement.Intent. Generic stick folds, look rates and
-- active-controller tracking live in Arcade/Logic/Pad and Arcade/Logic/Look.
local ArcadeLook = require("@arcade/Logic/Look")
local ArcadePad = require("@arcade/Logic/Pad")
local Pad = require("@logic/Pad")
local View = require("@logic/View")
local t = require("@tests/lib/t")

local NAN = 0 / 0

local function near(a: number, b: number)
	t.expect(math.abs(a - b) < 1e-9).toBe(true)
end

local function steer(s: ArcadePad.Steer, x: number, y: number): (ArcadePad.Steer, string?)
	local nextState, dir: Pad.Dir? = ArcadePad.steer(s, x, y)
	return nextState, Pad.intent(dir)
end

return t.spec("f0146 Pad", function(it)
	it("the constants and the button map", function()
		local want: { [string]: string } = {
			ButtonA = "Jump",
			ButtonR2 = "Fire",
			ButtonR3 = "Snap",
			DPadUp = "Forward",
			DPadDown = "Back",
			DPadLeft = "Left",
			DPadRight = "Right",
		}
		for key, action in want do
			t.expect(Pad.BUTTONS[key]).toBe(action)
		end
		t.expect(Pad.CONTINUE).toBe("ButtonA")
		t.expect(ArcadePad.DEFAULT.on).toBe(0.6)
		t.expect(ArcadePad.DEFAULT.off).toBe(0.4)
		t.expect(ArcadePad.DEFAULT.margin).toBe(15)
		t.expect(ArcadePad.DEFAULT.lookDead).toBe(0.15)
		t.expect(ArcadePad.DEFAULT.lookYaw).toBe(3)
		t.expect(ArcadePad.DEFAULT.lookPitch).toBe(2)
		t.expect(ArcadePad.DEFAULT.invert).toBe(false)
		t.expect(Pad.action("ButtonA")).toBe("Jump")
		t.expect(Pad.action("ButtonX")).toBe(nil)
		t.expect(Pad.action("W")).toBe(nil)
		for key in Pad.BUTTONS do
			t.expect(View.action(key)).toBe(nil)
		end
	end)

	it("a push engages a sector once, heading-relative, ties vertical", function()
		type Case = { x: number, y: number, want: string }
		local cases: { Case } = {
			{ x = 0, y = 1, want = "Forward" },
			{ x = 0, y = -1, want = "Back" },
			{ x = -1, y = 0, want = "Left" },
			{ x = 1, y = 0, want = "Right" },
			{ x = 0.5, y = 0.5, want = "Forward" },
			{ x = -0.5, y = -0.5, want = "Back" },
			{ x = 0.7, y = 0.3, want = "Right" },
		}
		for _, case in cases do
			local _, intent = steer(ArcadePad.steerStart(), case.x, case.y)
			t.expect(intent).toBe(case.want)
		end
		local s, intent = steer(ArcadePad.steerStart(), 0, ArcadePad.DEFAULT.on - 0.01)
		t.expect(intent).toBe(nil)
		t.expect(s.held).toBe(nil)
		s, intent = steer(s, 0, ArcadePad.DEFAULT.on)
		t.expect(intent).toBe("Forward")
		t.expect(Pad.intent(s.held)).toBe("Forward")
	end)

	it(
		"holding emits nothing more; a push into another sector moves at once; between the thresholds keeps the sector",
		function()
			local s, intent = steer(ArcadePad.steerStart(), -1, 0)
			t.expect(intent).toBe("Left")
			for _ = 1, 5 do
				s, intent = steer(s, -0.9, 0.1)
				t.expect(intent).toBe(nil)
			end
			s, intent = steer(s, 0, 0.9)
			t.expect(intent).toBe("Forward")
			s, intent = steer(s, 0.5, 0)
			t.expect(intent).toBe(nil)
			t.expect(Pad.intent(s.held)).toBe("Forward")
		end
	)

	it("below off releases, and the next push emits again; non-finite releases", function()
		local s, intent = steer(ArcadePad.steerStart(), 1, 0)
		s, intent = steer(s, ArcadePad.DEFAULT.off - 0.01, 0)
		t.expect(intent).toBe(nil)
		t.expect(s.held).toBe(nil)
		s, intent = steer(s, 1, 0)
		t.expect(intent).toBe("Right")
		s, intent = steer(s, NAN, 0)
		t.expect(intent).toBe(nil)
		t.expect(s.held).toBe(nil)
		s, intent = steer(s, 1, 0)
		t.expect(intent).toBe("Right")
	end)

	it("look: the dead zone, the squared response, the directions, dt, non-finite", function()
		local dyaw, dpitch = ArcadePad.look(0.1, 0.1, 1 / 60)
		t.expect(dyaw).toBe(0)
		t.expect(dpitch).toBe(0)
		dyaw, dpitch = ArcadePad.look(1, 0, 0.5)
		near(dyaw, -ArcadePad.DEFAULT.lookYaw * 0.5)
		near(dpitch, 0)
		dyaw, dpitch = ArcadePad.look(0, 1, 0.5)
		near(dyaw, 0)
		near(dpitch, ArcadePad.DEFAULT.lookPitch * 0.5)
		local upDyaw, upDpitch = ArcadePad.look(0, 1, 0.1)
		local after = ArcadeLook.turn(ArcadeLook.snap(), upDyaw, upDpitch)
		t.expect(after.pitch > 0).toBe(true)
		local rightDyaw, rightDpitch = ArcadePad.look(1, 0, 0.1)
		local right = ArcadeLook.turn(ArcadeLook.snap(), rightDyaw, rightDpitch)
		t.expect(right.yaw < 0).toBe(true)
		local half = ArcadePad.DEFAULT.lookDead + (1 - ArcadePad.DEFAULT.lookDead) / 2
		dyaw = ArcadePad.look(half, 0, 1)
		near(dyaw, -0.25 * ArcadePad.DEFAULT.lookYaw)
		local one = ArcadePad.look(1, 0, 0.1)
		local two = ArcadePad.look(1, 0, 0.2)
		near(two, 2 * one)
		near((ArcadePad.look(2, 0, 0.1)), one)
		local bad: { { number } } =
			{ { NAN, 0, 0.1 }, { 1, 0, NAN }, { 1, 0, 0 }, { 1, 0, -0.1 }, { 1, math.huge, 0.1 } }
		for _, b in bad do
			local bx, by = ArcadePad.look(b[1], b[2], b[3])
			t.expect(bx).toBe(0)
			t.expect(by).toBe(0)
		end
	end)

	it(
		"an engaged stick leaves its sector only 15 degrees past the diagonal: a wobble on it emits once",
		function()
			local function at(deg: number): (number, number)
				return 0.9 * math.cos(math.rad(deg)), 0.9 * math.sin(math.rad(deg))
			end
			local s, intent = steer(ArcadePad.steerStart(), at(136))
			t.expect(intent).toBe("Left")
			local more = 0
			for i = 1, 12 do
				local x, y = at(if i % 2 == 0 then 136 else 134)
				s, intent = steer(s, x, y)
				if intent then
					more += 1
				end
			end
			t.expect(more).toBe(0)
			t.expect(Pad.intent(s.held)).toBe("Left")
			s, intent = steer(ArcadePad.steerStart(), at(90))
			t.expect(intent).toBe("Forward")
			local emitted: { string } = {}
			for deg = 91, 179 do
				s, intent = steer(s, at(deg))
				if intent then
					table.insert(emitted, `{intent}@{deg}`)
				end
			end
			t.expect(emitted).toEqual({ "Left@151" })
			local _, tie = steer(ArcadePad.steerStart(), at(135))
			t.expect(tie).toBe("Forward")
		end
	)

	it(
		"track: a controller's button or a stick past off takes over; drift, keys and touches keep the one before",
		function()
			t.expect(ArcadePad.track(nil, "Gamepad1", 1)).toBe("Gamepad1")
			t.expect(ArcadePad.track("Gamepad1", "Gamepad2", 1)).toBe("Gamepad2")
			t.expect(ArcadePad.track("Gamepad1", "Gamepad2", ArcadePad.DEFAULT.off)).toBe("Gamepad2")
			t.expect(ArcadePad.track("Gamepad1", "Gamepad2", ArcadePad.DEFAULT.off - 0.01)).toBe("Gamepad1")
			t.expect(ArcadePad.track("Gamepad1", "Gamepad2", 0 / 0)).toBe("Gamepad1")
			t.expect(ArcadePad.track("Gamepad2", "Keyboard", 1)).toBe("Gamepad2")
			t.expect(ArcadePad.track("Gamepad2", "Touch", 1)).toBe("Gamepad2")
			t.expect(ArcadePad.track(nil, "MouseMovement", 1)).toBe(nil)
			t.expect(ArcadePad.track("Gamepad3", "GamepadX", 1)).toBe("Gamepad3")
		end
	)

	it("isPad names the gamepads only", function()
		for i = 1, 8 do
			t.expect(ArcadePad.isPad(`Gamepad{i}`)).toBe(true)
		end
		for _, v in { "Gamepad0", "Gamepad9", "GamepadX", "Gamepad", "Keyboard", "Touch", "MouseButton1", "" } do
			t.expect(ArcadePad.isPad(v)).toBe(false)
		end
	end)
end)
