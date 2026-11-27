--!strict
-- c0342: f0125's speeds.spec.luau removes pre-f0147 compatibility shims and loops the player-speed case
-- to levelsOf(Session.GAME_CONFIG) + 1; c0177's narrowed.spec.luau updates PIN.sha and the guard count to 0.
-- Both edited promoted specs are pinned whole by SHA-256 of their exact text (CRLF -> LF, item ids masked
-- to "ID", no whitespace collapsed) so no assertion or case can be weakened or commented out.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local SPEEDS = {
	path = "tests/acceptance/f0125/speeds.spec.luau",
	sha = "827d236aeb64d618b0bcedd7fd1259d13c2d5f4db5722e07b1bdfafbcdf53402",
}
local NARROWED = {
	path = "tests/acceptance/c0177/narrowed.spec.luau",
	sha = "025851f14a41257d5052feb7eb6d0d87064729c9407ba88cd71bfa9ed63b1934",
}

local function exact(text: string): string
	text = string.gsub(text, "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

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
	it("speeds.spec matches the reviewed whole-file digest and removes pre-f0147 shims", function()
		local raw = fs.readFile(SPEEDS.path)
		local src = exact(raw)
		t.expect(serde.hash("sha256", src)).toBe(SPEEDS.sha)
		t.expect(count(raw, "(c :: any).ramp")).toBe(0)
		t.expect(count(raw, "(set :: any).ramp")).toBe(0)
		t.expect(count(raw, "(Session.GAME_CONFIG :: any).ramp")).toBe(0)
		t.expect(count(raw, "Levels :: any")).toBe(0)
		t.expect(count(raw, "levels.ghostRate or levels.ghostSpeed")).toBe(0)
		t.expect(count(raw, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(0)
		t.expect(count(raw, "Levels.ghostRate(") >= 2).toBe(true)

		-- Player speed case loops to levelsOf(Session.GAME_CONFIG) + 1, not LAST
		local startIdx = string.find(
			raw,
			"the player's speed in the shipped config stays within one tile a tick on every level, frightened or not",
			1,
			true
		)
		t.expect(startIdx ~= nil).toBe(true)
		local nextCase =
			string.find(raw, "a shipped session's ghosts run at the speeds", startIdx :: number, true)
		t.expect(nextCase ~= nil).toBe(true)
		local playerBlock = string.sub(raw, startIdx :: number, nextCase :: number)
		t.expect(count(playerBlock, "for level = 1, levelsOf(Session.GAME_CONFIG) + 1 do")).toBe(1)
		t.expect(count(playerBlock, "for level = 1, LAST do")).toBe(0)
	end)

	it("c0177 narrowed.spec matches the reviewed whole-file digest and sets guard count to 0", function()
		local raw = fs.readFile(NARROWED.path)
		local src = exact(raw)
		t.expect(serde.hash("sha256", src)).toBe(NARROWED.sha)
		t.expect(count(raw, 't.expect(count(src, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(0)'))
			.toBe(1)
		t.expect(count(raw, 't.expect(count(src, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(1)'))
			.toBe(0)
	end)

	it("a line joined onto a comment changes the pinned digest", function()
		local src = exact(fs.readFile(SPEEDS.path))
		local comment = exact("\t-- tenth of a unit on average")
		local at = string.find(src, comment .. "\n", 1, true)
		t.expect(at ~= nil).toBe(true)
		local cut = (at :: number) + #comment
		local joined = string.sub(src, 1, cut - 1) .. " " .. string.sub(src, cut + 1)
		t.expect(serde.hash("sha256", joined) == SPEEDS.sha).toBe(false)
		t.expect(exact("a\r\nb") == exact("a\nb")).toBe(true)
		t.expect(exact("-- x\nassert()") == exact("-- x assert()")).toBe(false)
	end)
end)
