--!strict
-- c0204 AC2: Duplicate generic helpers are deleted from Pickman's Logic/Pad, Logic/Touch and Logic/View;
-- Pad maps Arcade Dir to Movement.Intent, Touch.track injects Arcade Pad.steer/steerStart, and View keeps
-- lookDir, pointQuarters and aim with d0149's point support.
local ArcadePad = require("@arcade/Logic/Pad")
local Pad: any = require("@logic/Pad")
local Touch: any = require("@logic/Touch")
local View: any = require("@logic/View")
local t = require("@tests/lib/t")

return t.spec("c0204 slimmed Pad, Touch and View Logic", function(it)
	it(
		"deletes duplicate generic helpers from Pad/Touch/View and preserves Pickman-specific maps and injected folds",
		function()
			-- 1. Pad deletes generic helpers/constants and adds Dir -> Movement.Intent mapping
			for _, removed in
				{
					"isPad",
					"track",
					"steerStart",
					"steer",
					"look",
					"STEER_ON",
					"STEER_OFF",
					"STEER_MARGIN",
					"LOOK_DEAD",
					"LOOK_YAW",
					"LOOK_PITCH",
					"INVERT",
				}
			do
				t.expect(Pad[removed]).toBe(nil)
			end
			t.expect(Pad.action("ButtonA")).toBe("Jump")
			t.expect(Pad.CONTINUE).toBe("ButtonA")
			t.expect(Pad.intent("up")).toBe("Forward")
			t.expect(Pad.intent("down")).toBe("Back")
			t.expect(Pad.intent("left")).toBe("Left")
			t.expect(Pad.intent("right")).toBe("Right")
			t.expect(Pad.intent(nil)).toBe(nil)

			-- 2. Touch deletes toScreen/screenSize and injects steerFold into Touch.track
			t.expect(Touch.toScreen).toBe(nil)
			t.expect(Touch.screenSize).toBe(nil)
			local ctx = { steer = { x = 100, y = 300, r = 50 } }
			t.expect(function()
				Touch.track(Touch.empty(), { id = 1, phase = "begin", x = 100, y = 300 }, ctx)
			end).toThrow()
			local steerFold = { start = ArcadePad.steerStart, step = ArcadePad.steer }
			local st, eff =
				Touch.track(Touch.empty(), { id = 1, phase = "begin", x = 100, y = 300 }, ctx, steerFold)
			t.expect(#eff).toBe(0)
			local _, eff2 = Touch.track(st, { id = 1, phase = "move", x = 100, y = 260 }, ctx, steerFold)
			t.expect(#eff2).toBe(1)
			t.expect(eff2[1].kind).toBe("turn")
			t.expect(eff2[1].intent).toBe("Forward")

			-- 3. View deletes generic look helpers/constants and keeps lookDir, pointQuarters and aim
			for _, removed in
				{
					"TURN_SECONDS",
					"MAX_PITCH",
					"MOUSE_RADIANS_PER_PIXEL",
					"alpha",
					"approachYaw",
					"turnRate",
					"look",
					"snap",
					"press",
					"arrowQuarters",
					"steer",
				}
			do
				t.expect(View[removed]).toBe(nil)
			end
			t.expect(View.lookDir("LookUp")).toBe("up")
			t.expect(View.lookDir("LookLeft")).toBe("left")
			t.expect(View.lookDir("Forward")).toBe(nil)
			t.expect(View.pointQuarters(1, -1)).toBe(1) -- held arrow wins over touch point
			t.expect(View.pointQuarters(nil, 0.5)).toBe(0.5)
			t.expect(View.pointQuarters(nil, 0 / 0)).toBe(nil)
			t.expect(View.aim("N", 0, 1)).toBe("W")
			t.expect(View.aim("N", 0, 0.5)).toBe("N") -- tie goes ahead
			t.expect(View.aim("N", math.pi / 2, nil)).toBe("W")
		end
	)
end)
