--!strict
-- c0188 AC3: architecture.md removes Lobby row and Flow -> Lobby edge.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

return t.spec("c0188 architecture map removes Lobby", function(it)
	it("drops the Lobby feature row and Flow -> Lobby dependency edge", function()
		local arch = fs.readFile("architecture.md")
		t.expect((string.find(arch, "\n| Lobby |", 1, true))).toBe(nil)
		local deps = "\n" .. (string.match(arch, "```deps\n(.-)```") or "")
		t.expect((string.find(deps, "\nFlow -> Lobby\n", 1, true))).toBe(nil)
		t.expect((string.find(deps, "\nFlow -> Game\n", 1, true)) ~= nil).toBe(true)
		t.expect((string.find(deps, "\nFlow -> Session\n", 1, true)) ~= nil).toBe(true)
	end)
end)
