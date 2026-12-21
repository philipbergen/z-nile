--!strict
-- f0568 AC5: pickman-arch Layout reflects Pickman's namespaced Roblox paths and standalone bootstraps (naming the
-- effect on sibling arcade projects), and pickman/architecture.md records Pickman's shared-place mounting and the
-- user's 2026-12-17 cross-project exception without adding Logic dependency edges.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0568 documentation", function(it)
	it("pickman-arch Layout documents Pickman's namespaced roots and standalone bootstraps", function()
		local skill = fs.readFile("skills/pickman-arch/SKILL.md")
		for _, phrase in
			{
				"ReplicatedStorage.Pickman.Logic",
				"ReplicatedStorage.Pickman.Remotes",
				"ServerStorage.Games.pickman",
				"ReplicatedStorage.Games.pickman",
				"`src/bootstrap/server/`",
				"`src/bootstrap/client/`",
				"ServerScriptService.Bootstrap",
				"StarterPlayerScripts.Bootstrap",
				"portal",
				"snake",
				"invaders",
				"asteroids",
				"artillery",
				"@game/ReplicatedStorage/Pickman/Logic/Session",
			}
		do
			t.expect(`pickman-arch has {phrase}: {tostring(has(skill, phrase))}`)
				.toBe(`pickman-arch has {phrase}: true`)
		end
		t.expect(has(skill, "those folders are the one place a `$path` leaves the home")).toBe(false)
		-- built by concatenation so the require scanner never reads it as a real require (zz-test skill)
		t.expect(has(skill, "requ" .. 'ire("@game/ReplicatedStorage/Shared/Logic/Session")')).toBe(false)
	end)

	it("pickman/architecture.md documents shared-place mounting and the cross-project exception", function()
		local arch = fs.readFile("architecture.md")
		for _, phrase in
			{
				"f0568",
				"ReplicatedStorage.Pickman",
				"ReplicatedStorage.Pickman.Remotes",
				"ServerStorage.Games.pickman",
				"ReplicatedStorage.Games.pickman",
				"portal/games.project.json",
				"Decided with the user, 2026-12-17",
			}
		do
			t.expect(`architecture.md has {phrase}: {tostring(has(arch, phrase))}`)
				.toBe(`architecture.md has {phrase}: true`)
		end
	end)
end)
