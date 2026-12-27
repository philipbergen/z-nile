--!strict
-- c0188 AC2: Flow owns TravelPhase, REVIVES and revivesText with no Lobby dependency.
local Flow = require("@logic/Flow")
local Session = require("@logic/Session")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function frame(phase: string, revives: number?): Session.PlayFrame
	return {
		phase = phase :: any,
		level = 2,
		score = 100,
		lives = 0,
		timer = 0,
		frightened = 0,
		revives = revives,
	}
end

return t.spec("c0188 Flow owns revivesText and TravelPhase", function(it)
	it("exports REVIVES and revivesText with unchanged rules and no Lobby import", function()
		local src = string.gsub(fs.readFile("src/shared/Logic/Flow/init.luau"), "%-%-[^\n]*", "")
		t.expect((string.find(src, "./Lobby", 1, true))).toBe(nil)
		t.expect((string.find(src, "Logic/Lobby", 1, true))).toBe(nil)
		local flow: any = Flow
		t.expect(flow.REVIVES).toBe("REVIVES")
		t.expect(flow.revivesText(1)).toBe("REVIVES 1")
		t.expect(flow.revivesText(12)).toBe("REVIVES 12")
		t.expect(flow.revivesText(2 ^ 53 - 1)).toBe(`REVIVES {string.format("%d", 2 ^ 53 - 1)}`)
		t.expect(flow.revivesText(nil)).toBe("REVIVES 0")
		for _, zero in { 0, -1, 1.5, 0 / 0, math.huge, 2 ^ 53, "2", true } :: { any } do
			t.expect(flow.revivesText(zero)).toBe("REVIVES 0")
		end
		t.expect(Flow.revivesLine(frame("gameover", 3))).toBe("REVIVES 3")
		t.expect(Flow.revivesLine(frame("gameover", nil))).toBe("REVIVES 0")
		for _, phase in { "ready", "playing", "dying", "levelclear", "offer" } do
			t.expect(Flow.revivesLine(frame(phase, 3))).toBe(nil)
		end
	end)
end)
