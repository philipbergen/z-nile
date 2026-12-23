--!strict
-- f0187 AC1: Flow.PROMPT names the portal in place of the lobby, preserving cooling wording and overlay rules.
local Flow = require("@logic/Flow")
local Game = require("@logic/Game")
local Session = require("@logic/Session")
local t = require("@tests/lib/t")

local OVER = {
	phase = "gameover",
	level = 2,
	score = 500,
	lives = 0,
	timer = 0,
	frightened = 0,
} :: Session.PlayFrame

return t.spec("f0187 Flow portal wording", function(it)
	it("names the portal in Flow.PROMPT and keeps overlay tap and cursor rules", function()
		t.expect(Flow.PROMPT.idle).toBe("TAP TO RETURN TO THE PORTAL")
		t.expect(Flow.PROMPT.going).toBe("RETURNING TO THE PORTAL...")
		t.expect(Flow.PROMPT.cooling).toBe("Could not return. Try again in a moment.")
		t.expect(Flow.PROMPT.unset).toBe("The portal is not set up yet.")
		for _, text in { Flow.PROMPT.idle, Flow.PROMPT.going, Flow.PROMPT.cooling, Flow.PROMPT.unset } do
			t.expect((string.find(string.lower(text), "lobby", 1, true))).toBe(nil)
		end

		local idle = Flow.overlay(OVER, Game.CLASSIC_CONFIG, { phase = "idle", configured = true })
		t.expect(idle.prompt).toBe("TAP TO RETURN TO THE PORTAL")
		t.expect(idle.tap).toBe(true)
		t.expect(idle.cursor).toBe(true)

		local going = Flow.overlay(OVER, Game.CLASSIC_CONFIG, { phase = "going", configured = true })
		t.expect(going.prompt).toBe("RETURNING TO THE PORTAL...")
		t.expect(going.tap).toBe(false)
		t.expect(going.cursor).toBe(true)

		local cooling = Flow.overlay(OVER, Game.CLASSIC_CONFIG, { phase = "cooling", configured = true })
		t.expect(cooling.prompt).toBe("Could not return. Try again in a moment.")
		t.expect(cooling.tap).toBe(false)
		t.expect(cooling.cursor).toBe(true)

		local unset = Flow.overlay(OVER, Game.CLASSIC_CONFIG, { phase = "idle", configured = false })
		t.expect(unset.prompt).toBe("The portal is not set up yet.")
		t.expect(unset.tap).toBe(false)
		t.expect(unset.cursor).toBe(true)
	end)
end)
