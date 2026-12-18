--!strict
-- f0169 AC4: .github/workflows/deploy-live.yml is manual-only (workflow_dispatch), uses ROBLOX_LIVE_* variables,
-- runs scripts/deploy-live and scripts/runtime-test-live, and .github/workflows/deploy.yml stays Beta-only.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

return t.spec("f0169 live deploy workflow", function(it)
	it(
		"defines a manual-only deploy-live.yml wired to scripts/deploy-live and scripts/runtime-test-live",
		function()
			local livePath = "../.github/workflows/deploy-live.yml"
			t.expect(fs.isFile(livePath)).toBe(true)
			local yml = fs.readFile(livePath)
			t.expect(string.find(yml, "workflow_dispatch:", 1, true) ~= nil).toBe(true)
			t.expect((string.find(yml, "pull_request:", 1, true))).toBe(nil)
			t.expect((string.find(yml, "\n  push:", 1, true))).toBe(nil)
			t.expect(string.find(yml, "lune run scripts/deploy-live", 1, true) ~= nil).toBe(true)
			t.expect(string.find(yml, "lune run scripts/runtime-test-live", 1, true) ~= nil).toBe(true)
			for _, var in
				{
					"ROBLOX_LIVE_API_KEY",
					"ROBLOX_LIVE_UNIVERSE_ID",
					"ROBLOX_LIVE_PLACE_ID",
					"ROBLOX_LIVE_GAME_PLACE_ID",
					"ROBLOX_LIVE_PLAY_PRODUCT_ID",
					"ROBLOX_LIVE_CONTINUE_PRODUCT_ID",
				}
			do
				t.expect(string.find(yml, var, 1, true) ~= nil).toBe(true)
			end
		end
	)

	it("keeps .github/workflows/deploy.yml Beta-only with no live variables", function()
		local betaYml = fs.readFile("../.github/workflows/deploy.yml")
		t.expect(string.find(betaYml, "lune run scripts/deploy-beta", 1, true) ~= nil).toBe(true)
		t.expect((string.find(betaYml, "ROBLOX_LIVE_", 1, true))).toBe(nil)
	end)
end)
