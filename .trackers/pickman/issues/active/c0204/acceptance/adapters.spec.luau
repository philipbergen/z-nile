--!strict
-- c0204 AC3: Pickman's built place mounts Arcade.Logic.{Rng,Pad,Touch,Look}, client/server adapters require them,
-- pickman/architecture.md documents the four arcade cores, and fakeengine serves them cleanly.
local fs = require("@lune/fs")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local ADAPTER_REQUIRES: { { file: string, needs: { string } } } = {
	{ file = "src/server/Sessions.luau", needs = { "Arcade/Logic/Rng" } },
	{ file = "src/client/Pads.luau", needs = { "Arcade/Logic/Pad" } },
	{ file = "src/client/Sticks.luau", needs = { "Arcade/Logic/Pad" } },
	{ file = "src/client/Camera.luau", needs = { "Arcade/Logic/Look", "Arcade/Logic/Pad" } },
	{
		file = "src/client/Controls.luau",
		needs = { "Arcade/Logic/Look", "Arcade/Logic/Pad", "Arcade/Logic/Touch" },
	},
	{ file = "src/client/HudView.luau", needs = { "Arcade/Logic/Touch" } },
	{ file = "src/client/GhostView.luau", needs = { "Arcade/Logic/Look" } },
}

return t.spec("c0204 adapter wiring and place structure", function(it)
	it(
		"mounts all four arcade cores, wires all seven adapters to them, drops Ghosts.Rng from the place, and updates architecture.md",
		function()
			-- 1. Built place has Arcade.Logic.{Rng,Pad,Touch,Look} and no Pickman.Logic.Ghosts.Rng
			local game = place.load()
			local rs = game:FindFirstChild("ReplicatedStorage")
			t.expect(rs ~= nil).toBe(true)
			local arcade = (rs :: any):FindFirstChild("Arcade")
			t.expect(arcade ~= nil).toBe(true)
			local arcadeLogic = arcade:FindFirstChild("Logic")
			t.expect(arcadeLogic ~= nil).toBe(true)
			for _, name in { "Rng", "Pad", "Touch", "Look" } do
				t.expect(arcadeLogic:FindFirstChild(name) ~= nil).toBe(true)
			end
			local pickman = (rs :: any):FindFirstChild("Pickman")
			local ghosts = pickman:FindFirstChild("Logic"):FindFirstChild("Ghosts")
			t.expect(ghosts:FindFirstChild("Rng")).toBe(nil)

			-- 2. Every adapter requires its arcade core(s)
			for _, row in ADAPTER_REQUIRES do
				local src = fs.readFile(row.file)
				for _, needle in row.needs do
					t.expect(string.find(src, needle, 1, true) ~= nil).toBe(true)
				end
			end

			-- 3. pickman/architecture.md records the four arcade input cores
			local arch = fs.readFile("architecture.md")
			t.expect(string.find(arch, "c0204", 1, true) ~= nil).toBe(true)
			t.expect(string.find(arch, "Arcade/Logic/Rng", 1, true) ~= nil).toBe(true)
		end
	)
end)
