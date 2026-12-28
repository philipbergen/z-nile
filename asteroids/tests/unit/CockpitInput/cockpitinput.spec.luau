--!strict
-- Unit edge cases for CockpitInput beyond the acceptance specs.
local CockpitInput = require("@logic/CockpitInput")
local t = require("@tests/lib/t")

return t.spec("CockpitInput unit", function(it)
	it("ignores unknown keys, pad buttons, and touch buttons cleanly", function()
		local s = CockpitInput.new()
		CockpitInput.setKey(s, "Z", true, false)
		CockpitInput.setPadButton(s, "ButtonX", true, false)
		CockpitInput.setTouchButton(s, "jump", true, false)
		local i = CockpitInput.consume(s)
		t.expect(i.turn).toBe(0)
		t.expect(i.thrust).toBe(false)
		t.expect(i.fire).toBe(false)
		t.expect(i.hyperspace).toBe(false)
	end)

	it("combines keyboard, pad, and touch turn inputs and cancels opposites", function()
		local s = CockpitInput.new()
		CockpitInput.setKey(s, "A", true, false)
		CockpitInput.setPadSteer(s, "right", false)
		t.expect(CockpitInput.consume(s).turn).toBe(0)
		CockpitInput.setKey(s, "A", false, false)
		t.expect(CockpitInput.consume(s).turn).toBe(-1)
		CockpitInput.setTouchButton(s, "rotateLeft", true, false)
		t.expect(CockpitInput.consume(s).turn).toBe(0)
	end)

	it("keeps Space and Shift releases harmless when purchaseOpen is true", function()
		local s = CockpitInput.new()
		CockpitInput.setKey(s, "Space", true, false)
		CockpitInput.setKey(s, "LeftShift", true, false)
		CockpitInput.setKey(s, "Space", false, true)
		CockpitInput.setKey(s, "LeftShift", false, true)
		local i = CockpitInput.consume(s)
		t.expect(i.fire).toBe(true)
		t.expect(i.hyperspace).toBe(true)
	end)

	it("keeps ACTION_PRIORITY strictly below 3000", function()
		t.expect(CockpitInput.ACTION_PRIORITY).toBe(2000)
		t.expect(CockpitInput.ACTION_PRIORITY < 3000).toBe(true)
	end)

	it("maps Left/Right/Up arrow keys to steer and thrust independently of A/D/W (d0841)", function()
		local s = CockpitInput.new()
		CockpitInput.setKey(s, "Left", true, false)
		t.expect(CockpitInput.consume(s).turn).toBe(1)

		-- releasing Left while holding A keeps turning left
		CockpitInput.setKey(s, "A", true, false)
		CockpitInput.setKey(s, "Left", false, false)
		t.expect(CockpitInput.consume(s).turn).toBe(1)

		-- opposing A + Right cancels
		CockpitInput.setKey(s, "Right", true, false)
		t.expect(CockpitInput.consume(s).turn).toBe(0)
		CockpitInput.setKey(s, "A", false, false)
		t.expect(CockpitInput.consume(s).turn).toBe(-1)

		-- Up thrusts independently of W
		CockpitInput.setKey(s, "Up", true, false)
		CockpitInput.setKey(s, "W", true, false)
		CockpitInput.setKey(s, "Up", false, false)
		t.expect(CockpitInput.consume(s).thrust).toBe(true)
		CockpitInput.setKey(s, "W", false, false)
		t.expect(CockpitInput.consume(s).thrust).toBe(false)

		-- purchaseOpen blocks new arrow presses while allowing releases
		CockpitInput.setKey(s, "Left", true, true)
		CockpitInput.setKey(s, "Up", true, true)
		local blocked = CockpitInput.consume(s)
		t.expect(blocked.turn).toBe(-1)
		t.expect(blocked.thrust).toBe(false)
		CockpitInput.setKey(s, "Right", false, true)
		t.expect(CockpitInput.consume(s).turn).toBe(0)

		-- reset clears arrow keys too
		CockpitInput.setKey(s, "Left", true, false)
		CockpitInput.setKey(s, "Up", true, false)
		CockpitInput.reset(s)
		local cleared = CockpitInput.consume(s)
		t.expect(cleared.turn).toBe(0)
		t.expect(cleared.thrust).toBe(false)
	end)
end)
