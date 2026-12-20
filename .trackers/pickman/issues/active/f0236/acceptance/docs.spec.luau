--!strict
-- f0236 AC6: game-design.md records the regular-pill glows as one (prep) bullet after Power pellet beacons (f0235),
-- and architecture.md's View row names them (f0236).
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function bullet(): string
	local text = fs.readFile("game-design.md")
	return string.match(text, "\n(%- %*%*Regular pill glows%*%* %(f0236%)[^\n]*)") or ""
end

return t.spec("f0236 the game design records the regular pill glows", function(it)
	it("has one Regular pill glows bullet for f0236, a (prep) decision the user may veto", function()
		local row = bullet()
		t.expect(row ~= "").toBe(true)
		t.expect(string.find(row, "**(prep)**", 1, true) ~= nil).toBe(true)
		t.expect(string.find(row, "veto", 1, true) ~= nil).toBe(true)
		local text = fs.readFile("game-design.md")
		local n = 0
		for _ in string.gmatch(text, "%*%*Regular pill glows%*%* %(f0236%)") do
			n += 1
		end
		t.expect(n).toBe(1)
	end)

	it("comes after Power pellet beacons (f0235)", function()
		local text = fs.readFile("game-design.md")
		local beacons = string.find(text, "- **Power pellet beacons** (f0235)", 1, true)
		local glows = string.find(text, "- **Regular pill glows** (f0236)", 1, true)
		t.expect(beacons ~= nil and glows ~= nil and (glows :: number) > (beacons :: number)).toBe(true)
	end)

	it(
		"states purpose, numbers, distinct colour and shape, airborne-only rule, dimming, clearance and pellets back",
		function()
			local row = bullet()
			for _, want in
				{
					"regular pills",
					"7",
					"9.2",
					"0.5",
					"emerald",
					"40, 230, 120",
					"f0235",
					"distinct",
					"dim",
					"eaten",
					"above the wall tops",
					"never standing",
					"pellets back",
					"clear",
				}
			do
				t.expect(string.find(row, want, 1, true) ~= nil).toBe(true)
			end
		end
	)

	it("architecture.md's View row names the regular pill glows", function()
		local text = fs.readFile("architecture.md")
		local row = string.match(text, "\n(| View |[^\n]*)") or ""
		t.expect(row ~= "").toBe(true)
		t.expect(string.find(row, "regular pills", 1, true) ~= nil).toBe(true)
		t.expect(string.find(row, "(f0236)", 1, true) ~= nil).toBe(true)
	end)
end)
