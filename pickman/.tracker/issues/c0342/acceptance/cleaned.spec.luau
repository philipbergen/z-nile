--!strict
-- c0342: f0125's speeds.spec.luau removes pre-f0147 compatibility shims and loops the player-speed case
-- to levelsOf(Session.GAME_CONFIG) + 1; c0177's narrowed.spec.luau updates the guard count to 0.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local SPEEDS = "tests/acceptance/f0125/speeds.spec.luau"
local NARROWED = "tests/acceptance/c0177/narrowed.spec.luau"

local function count(text: string, needle: string): number
	local n, at = 0, 1
	while true do
		local from, to = string.find(text, needle, at, true)
		if not from then
			return n
		end
		n += 1
		at = (to :: number) + 1
	end
end

return t.spec("c0342 speeds spec ramp cleanup", function(it)
	it("speeds.spec removes pre-f0147 shims and loops player speed to ramp top", function()
		local src = fs.readFile(SPEEDS)
		t.expect(count(src, "(c :: any).ramp")).toBe(0)
		t.expect(count(src, "(set :: any).ramp")).toBe(0)
		t.expect(count(src, "(Session.GAME_CONFIG :: any).ramp")).toBe(0)
		t.expect(count(src, "Levels :: any")).toBe(0)
		t.expect(count(src, "levels.ghostRate or levels.ghostSpeed")).toBe(0)
		t.expect(count(src, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(0)
		t.expect(count(src, "Levels.ghostRate(") >= 2).toBe(true)

		-- Player speed case loops to levelsOf(Session.GAME_CONFIG) + 1, not LAST
		local startIdx = string.find(
			src,
			"the player's speed in the shipped config stays within one tile a tick on every level, frightened or not",
			1,
			true
		)
		t.expect(startIdx ~= nil).toBe(true)
		local nextCase =
			string.find(src, "a shipped session's ghosts run at the speeds", startIdx :: number, true)
		t.expect(nextCase ~= nil).toBe(true)
		local playerBlock = string.sub(src, startIdx :: number, nextCase :: number)
		t.expect(count(playerBlock, "for level = 1, levelsOf(Session.GAME_CONFIG) + 1 do")).toBe(1)
		t.expect(count(playerBlock, "for level = 1, LAST do")).toBe(0)
	end)

	it("c0177 narrowed.spec updates the guard count to 0", function()
		local src = fs.readFile(NARROWED)
		t.expect(count(src, 't.expect(count(src, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(0)'))
			.toBe(1)
		t.expect(count(src, 't.expect(count(src, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(1)'))
			.toBe(0)
	end)
end)
