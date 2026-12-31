--!strict
local Pad: any = require("@logic/Pad")
local t = require("@tests/lib/t")

return t.spec("Pad", function(it)
	it("maps arcade directions to Pickman movement intents and nil to nil", function()
		t.expect(Pad.intent("up")).toBe("Forward")
		t.expect(Pad.intent("down")).toBe("Back")
		t.expect(Pad.intent("left")).toBe("Left")
		t.expect(Pad.intent("right")).toBe("Right")
		t.expect(Pad.intent(nil)).toBe(nil)
		t.expect(function()
			Pad.DIRS.up = "Back"
		end).toThrow()
	end)

	it("deletes generic pad folds and constants moved to Arcade", function()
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
	end)
end)
