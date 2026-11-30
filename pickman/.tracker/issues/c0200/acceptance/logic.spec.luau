--!strict
-- c0200 AC2: Lobby and Flow do not require Travel and accept every Travel.Phase from @arcade/Logic/Travel
-- with unchanged button and overlay behaviour.
local Flow = require("@logic/Flow")
local Game = require("@logic/Game")
local Lobby = require("@logic/Lobby")
local Session = require("@logic/Session")
local Travel = require("@arcade/Logic/Travel")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function stripped(path: string): string
	return (string.gsub(fs.readFile(path), "%-%-[^\n]*", ""))
end

local function gameover(): Session.PlayFrame
	return { phase = "gameover", level = 2, score = 450, lives = 0, timer = 0, frightened = 0 }
end

return t.spec("c0200 Logic uses TravelPhase without requiring Travel", function(it)
	it("Lobby and Flow do not require Travel", function()
		for _, path in { "src/shared/Logic/Lobby/init.luau", "src/shared/Logic/Flow/init.luau" } do
			local text = stripped(path)
			t.expect((string.find(text, 'Travel"', 1, true))).toBe(nil)
			t.expect((string.find(text, "/Travel", 1, true))).toBe(nil)
		end
	end)

	it("Lobby.button and Flow.overlay handle every arcade Travel.Phase", function()
		local tr = Travel.new()
		local idle: Travel.Phase = Travel.status(tr, "p1", 0)
		t.expect(idle).toBe("idle")
		Travel.request(tr, "p1", 0)
		local going: Travel.Phase = Travel.status(tr, "p1", 1)
		t.expect(going).toBe("going")
		Travel.failed(tr, "p1", 2)
		local cooling: Travel.Phase = Travel.status(tr, "p1", 3)
		t.expect(cooling).toBe("cooling")

		t.expect(Lobby.button(idle, true)).toEqual({ text = "START GAME", enabled = true })
		t.expect(Lobby.button(idle, true, 3)).toEqual({ text = "START LEVEL 3", enabled = true })
		t.expect(Lobby.button(going, true)).toEqual({ text = "STARTING...", enabled = false })
		t.expect(Lobby.button(cooling, true))
			.toEqual({ text = "START GAME", enabled = false, message = "Could not start. Try again in a moment." })
		t.expect(Lobby.button(idle, false))
			.toEqual({ text = "UNAVAILABLE", enabled = false, message = "Starting is not set up yet." })

		local rules = Game.CLASSIC_CONFIG
		local f = gameover()
		local oIdle = Flow.overlay(f, rules, { phase = idle, configured = true })
		t.expect(oIdle.prompt).toBe(Flow.PROMPT.idle)
		t.expect(oIdle.tap).toBe(true)

		local oGoing = Flow.overlay(f, rules, { phase = going, configured = true })
		t.expect(oGoing.prompt).toBe(Flow.PROMPT.going)
		t.expect(oGoing.tap).toBe(false)

		local oCooling = Flow.overlay(f, rules, { phase = cooling, configured = true })
		t.expect(oCooling.prompt).toBe(Flow.PROMPT.cooling)
		t.expect(oCooling.tap).toBe(false)

		local oUnset = Flow.overlay(f, rules, { phase = idle, configured = false })
		t.expect(oUnset.prompt).toBe(Flow.PROMPT.unset)
		t.expect(oUnset.tap).toBe(false)
	end)
end)
