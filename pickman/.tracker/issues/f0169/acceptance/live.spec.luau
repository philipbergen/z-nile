--!strict
-- f0169 AC1 & AC2: live publish plan, ServerScriptService attributes (PaidPlay = "live", PlayProductId,
-- ContinueProductId), fail-closed validation, and Beta staying in test mode.
local Beta = require("@scripts/lib/beta")
local Live = require("@scripts/lib/live")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function validEnv(): { [string]: string? }
	return {
		ROBLOX_LIVE_API_KEY = "secret-live-key",
		ROBLOX_LIVE_UNIVERSE_ID = "9001",
		ROBLOX_LIVE_PLACE_ID = "9002",
		ROBLOX_LIVE_GAME_PLACE_ID = "9003",
		ROBLOX_LIVE_PLAY_PRODUCT_ID = "111111",
		ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "222222",
		ROBLOX_BETA_UNIVERSE_ID = "8001",
	}
end

return t.spec("f0169 live paid play publish plan", function(it)
	it("returns nil when unconfigured (missing key, universe or start place)", function()
		t.expect(Live.plan({})).toBe(nil)
		local noKey = validEnv()
		noKey.ROBLOX_LIVE_API_KEY = ""
		t.expect(Live.plan(noKey)).toBe(nil)
		local noUni = validEnv()
		noUni.ROBLOX_LIVE_UNIVERSE_ID = nil
		t.expect(Live.plan(noUni)).toBe(nil)
	end)

	it(
		"sets PaidPlay = 'live', PlayProductId and ContinueProductId on both game and lobby targets",
		function()
			local plan = Live.plan(validEnv()) :: Live.Plan
			t.expect(plan ~= nil).toBe(true)
			t.expect(plan.split).toBe(true)
			t.expect(#plan.targets).toBe(2)

			local gameTarget = Live.target(plan, "game") :: Live.Target
			local lobbyTarget = Live.target(plan, "lobby") :: Live.Target
			t.expect(gameTarget.placeId).toBe("9003")
			t.expect(gameTarget.attributes.PaidPlay).toBe("live")
			t.expect(gameTarget.attributes.PlayProductId).toBe(111111)
			t.expect(gameTarget.attributes.ContinueProductId).toBe(222222)
			t.expect(gameTarget.attributes.LobbyPlaceId).toBe(9002)

			t.expect(lobbyTarget.placeId).toBe("9002")
			t.expect(lobbyTarget.attributes.PaidPlay).toBe("live")
			t.expect(lobbyTarget.attributes.PlayProductId).toBe(111111)
			t.expect(lobbyTarget.attributes.ContinueProductId).toBe(222222)
			t.expect(lobbyTarget.attributes.GamePlaceId).toBe(9003)

			-- Live.project writes string and number attributes onto ServerScriptService.$attributes
			local raw = serde.encode("json" :: "json", {
				name = "pickman",
				tree = {
					["$className"] = "DataModel",
					ServerScriptService = { Server = { ["$path"] = "src/server" } },
				},
			})
			local out =
				serde.decode("json" :: "json", Live.project(raw, "/repo/pickman", gameTarget.attributes))
			local attrs = out.tree.ServerScriptService["$attributes"]
			t.expect(attrs.PaidPlay).toBe("live")
			t.expect(attrs.PlayProductId).toBe(111111)
			t.expect(attrs.ContinueProductId).toBe(222222)
			t.expect(out.tree.ServerScriptService.Server["$path"]).toBe("/repo/pickman/src/server")
		end
	)

	it(
		"fails closed on missing/bad product ids, duplicate products, duplicate places, or live == beta universe",
		function()
			local missingPlay = validEnv()
			missingPlay.ROBLOX_LIVE_PLAY_PRODUCT_ID = ""
			t.expect(function()
				Live.plan(missingPlay)
			end).toThrow("ROBLOX_LIVE_PLAY_PRODUCT_ID")

			local badCont = validEnv()
			badCont.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "0"
			t.expect(function()
				Live.plan(badCont)
			end).toThrow("ROBLOX_LIVE_CONTINUE_PRODUCT_ID")

			local sameProd = validEnv()
			sameProd.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "111111"
			t.expect(function()
				Live.plan(sameProd)
			end).toThrow("distinct")

			local samePlace = validEnv()
			samePlace.ROBLOX_LIVE_GAME_PLACE_ID = "9002"
			t.expect(function()
				Live.plan(samePlace)
			end).toThrow("must differ")

			local sameUni = validEnv()
			sameUni.ROBLOX_LIVE_UNIVERSE_ID = "8001"
			t.expect(function()
				Live.plan(sameUni)
			end).toThrow("ROBLOX_BETA_UNIVERSE_ID")
		end
	)

	it("leaves Beta.plan in test mode with no PaidPlay attribute", function()
		local betaPlan = Beta.plan({
			ROBLOX_API_KEY = "beta-key",
			ROBLOX_BETA_UNIVERSE_ID = "8001",
			ROBLOX_BETA_PLACE_ID = "8002",
			ROBLOX_BETA_GAME_PLACE_ID = "8003",
		})
		t.expect(betaPlan ~= nil).toBe(true)
		for _, target in (betaPlan :: Beta.Plan).targets do
			t.expect((target.attributes :: any).PaidPlay).toBe(nil)
			t.expect((target.attributes :: any).PlayProductId).toBe(nil)
			t.expect((target.attributes :: any).ContinueProductId).toBe(nil)
		end
	end)
end)
