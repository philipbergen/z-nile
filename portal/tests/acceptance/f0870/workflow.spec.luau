--!strict
-- f0870 AC4: .github/workflows/deploy-live.yml is manual-only (workflow_dispatch), runs scripts/deploy-live
-- and scripts/runtime-test-live from portal/, passes ROBLOX_LIVE_* variables and ROBLOX_BETA_UNIVERSE_ID,
-- and leaves .github/workflows/deploy.yml Beta-only.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

return t.spec("f0870 AC4 live deploy workflow", function(it)
	it(
		"defines a manual-only deploy-live.yml from portal/ with ROBLOX_LIVE_* vars and leaves deploy.yml Beta-only",
		function()
			local livePath = "../.github/workflows/deploy-live.yml"
			t.expect(fs.isFile(livePath)).toBe(true)
			local yml = fs.readFile(livePath)
			local wf: any = serde.decode("yaml" :: "yaml", yml)
			local on: any = wf["on"] or wf[true]

			-- Triggered solely by workflow_dispatch
			t.expect(on ~= nil).toBe(true)
			t.expect(on.workflow_dispatch ~= nil).toBe(true)
			t.expect(on.push).toBe(nil)
			t.expect(on.pull_request).toBe(nil)
			t.expect(on.pull_request_target).toBe(nil)

			-- Has deploy-live and runtime-test-live steps running from portal/
			local sawDeploy = false
			local sawRuntimePortal = false
			local sawRuntimeGames = false
			local requiredVars = {
				"ROBLOX_LIVE_API_KEY",
				"ROBLOX_LIVE_UNIVERSE_ID",
				"ROBLOX_LIVE_PLACE_ID",
				"ROBLOX_LIVE_GAME_PLACE_ID",
				"ROBLOX_LIVE_PLAY_PRODUCT_ID",
				"ROBLOX_LIVE_CONTINUE_PRODUCT_ID",
				"ROBLOX_BETA_UNIVERSE_ID",
			}
			for _, job in wf.jobs do
				for _, step in job.steps do
					if type(step.run) == "string" then
						if string.find(step.run, "lune run scripts/deploy-live", 1, true) then
							sawDeploy = true
							t.expect(step["working-directory"]).toBe("portal")
							for _, var in requiredVars do
								t.expect(`deploy env {var}: {step.env[var] ~= nil}`)
									.toBe(`deploy env {var}: true`)
							end
						elseif
							string.find(step.run, "lune run scripts/runtime-test-live", 1, true)
							and string.find(step.run, "--place Portal", 1, true)
						then
							sawRuntimePortal = true
							t.expect(step["working-directory"]).toBe("portal")
						elseif
							string.find(step.run, "lune run scripts/runtime-test-live", 1, true)
							and string.find(step.run, "--place Games", 1, true)
						then
							sawRuntimeGames = true
							t.expect(step["working-directory"]).toBe("portal")
						end
					end
				end
			end
			t.expect(sawDeploy).toBe(true)
			t.expect(sawRuntimePortal).toBe(true)
			t.expect(sawRuntimeGames).toBe(true)

			-- Beta workflow stays untouched and free of ROBLOX_LIVE_*
			local betaYml = fs.readFile("../.github/workflows/deploy.yml")
			t.expect(string.find(betaYml, "lune run scripts/deploy-beta", 1, true) ~= nil).toBe(true)
			t.expect((string.find(betaYml, "ROBLOX_LIVE_", 1, true))).toBe(nil)
		end
	)
end)
