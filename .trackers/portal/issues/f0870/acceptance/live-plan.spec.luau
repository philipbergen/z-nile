--!strict
-- f0870 AC1: Live.plan, Live.attributes, and Live.project set PaidPlay = "live", Pickman's PlayProductId and
-- ContinueProductId, and 0 (closed mode) for snake/invaders/asteroids on Games and Portal targets; fail closed
-- on missing/invalid/duplicate/Beta-matching IDs without leaking ROBLOX_LIVE_API_KEY; and skip when unconfigured.
local Experience = require("@portal_scripts/lib/experience")
local Live = require("@portal_scripts/lib/live")
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local SECRET = "secret-live-key-f0870"

local function validEnv(): { [string]: string? }
	return {
		ROBLOX_LIVE_API_KEY = SECRET,
		ROBLOX_LIVE_UNIVERSE_ID = "9001",
		ROBLOX_LIVE_PLACE_ID = "9002",
		ROBLOX_LIVE_GAME_PLACE_ID = "9003",
		ROBLOX_LIVE_PLAY_PRODUCT_ID = "111111",
		ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "222222",
		ROBLOX_BETA_UNIVERSE_ID = "8001",
	}
end

local function loadManifest(): Experience.Manifest
	local m, err = Experience.parse(fs.readFile("experience.json"))
	assert(m, err)
	return m :: Experience.Manifest
end

local function expectRefusedNoSecret(
	env: { [string]: string? },
	manifest: Experience.Manifest,
	needle: string
)
	local ok, err = pcall(Live.plan, env, manifest, { Games = { "pickman" } })
	t.expect(ok).toBe(false)
	local msg = tostring(err)
	t.expect(string.find(msg, needle, 1, true) ~= nil).toBe(true)
	t.expect((string.find(msg, SECRET, 1, true))).toBe(nil)
end

return t.spec("f0870 AC1 live publish plan and attributes", function(it)
	it(
		"plans live attributes for Portal and Games, fails closed without leaking the API key, and skips when unconfigured",
		function()
			local manifest = loadManifest()
			local mounts = { Games = { "pickman", "snake", "invaders", "asteroids" } }

			-- Unconfigured skips cleanly with nil
			t.expect(Live.plan({}, manifest, mounts)).toBe(nil)
			local noKey = validEnv()
			noKey.ROBLOX_LIVE_API_KEY = ""
			t.expect(Live.plan(noKey, manifest, mounts)).toBe(nil)
			local noUni = validEnv()
			noUni.ROBLOX_LIVE_UNIVERSE_ID = nil
			t.expect(Live.plan(noUni, manifest, mounts)).toBe(nil)
			local noPlace = validEnv()
			noPlace.ROBLOX_LIVE_PLACE_ID = ""
			t.expect(Live.plan(noPlace, manifest, mounts)).toBe(nil)

			-- Valid live plan: Games first, Portal (start place) last
			local plan = Live.plan(validEnv(), manifest, mounts) :: Live.Plan
			t.expect(plan ~= nil).toBe(true)
			t.expect(#plan.targets).toBe(2)
			t.expect(plan.targets[1].name).toBe("Games")
			t.expect(plan.targets[2].name).toBe("Portal")
			t.expect(plan.config.universeId).toBe("9001")
			t.expect(plan.config.apiKey).toBe(SECRET)

			local gamesTarget = Live.target(plan, "Games") :: Live.Target
			local portalTarget = Live.target(plan, "Portal") :: Live.Target
			t.expect(gamesTarget.placeId).toBe("9003")
			t.expect(gamesTarget.output).toBe("version")
			t.expect(portalTarget.placeId).toBe("9002")
			t.expect(portalTarget.output).toBe("lobby_version")

			for _, target in { gamesTarget, portalTarget } do
				t.expect(target.attributes.PaidPlay).toBe("live")
				t.expect(target.attributes.PlayProductId).toBe(111111)
				t.expect(target.attributes.ContinueProductId).toBe(222222)
				t.expect(target.attributes.SnakePlayProductId).toBe(0)
				t.expect(target.attributes.SnakeReviveProductId).toBe(0)
				t.expect(target.attributes.InvadersPlayProductId).toBe(0)
				t.expect(target.attributes.InvadersReviveProductId).toBe(0)
				t.expect(target.attributes.AsteroidsPlayProductId).toBe(0)
				t.expect(target.attributes.AsteroidsReviveProductId).toBe(0)
				t.expect(target.attributes.PortalPlaceId).toBe(9002)
				t.expect(target.attributes.GamesPlaceId).toBe(9003)
			end
			t.expect(gamesTarget.attributes.LobbyPlaceId).toBe(9002)

			-- Live.project writes attributes onto ServerScriptService.$attributes and rewrites $path
			local raw = serde.encode("json" :: "json", {
				name = "portal",
				tree = {
					["$className"] = "DataModel",
					ServerScriptService = { Server = { ["$path"] = "src/server" } },
				},
			})
			local out =
				serde.decode("json" :: "json", Live.project(raw, "/repo/portal", portalTarget.attributes))
			local attrs = out.tree.ServerScriptService["$attributes"]
			t.expect(attrs ~= nil).toBe(true)
			t.expect(attrs.PaidPlay).toBe("live")
			t.expect(attrs.PlayProductId).toBe(111111)
			t.expect(attrs.ContinueProductId).toBe(222222)
			t.expect(attrs.SnakePlayProductId).toBe(0)
			t.expect(out.tree.ServerScriptService.Server["$path"]).toBe("/repo/portal/src/server")

			-- Fail-closed validation (never leaking SECRET)
			local missingGame = validEnv()
			missingGame.ROBLOX_LIVE_GAME_PLACE_ID = ""
			expectRefusedNoSecret(missingGame, manifest, "ROBLOX_LIVE_GAME_PLACE_ID")

			local missingPlay = validEnv()
			missingPlay.ROBLOX_LIVE_PLAY_PRODUCT_ID = ""
			expectRefusedNoSecret(missingPlay, manifest, "ROBLOX_LIVE_PLAY_PRODUCT_ID")

			local zeroCont = validEnv()
			zeroCont.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "0"
			expectRefusedNoSecret(zeroCont, manifest, "ROBLOX_LIVE_CONTINUE_PRODUCT_ID")

			local nonDigit = validEnv()
			nonDigit.ROBLOX_LIVE_PLAY_PRODUCT_ID = "12.5"
			expectRefusedNoSecret(nonDigit, manifest, "ROBLOX_LIVE_PLAY_PRODUCT_ID")

			local overMax = validEnv()
			overMax.ROBLOX_LIVE_PLAY_PRODUCT_ID = "9007199254740992"
			expectRefusedNoSecret(overMax, manifest, "ROBLOX_LIVE_PLAY_PRODUCT_ID")

			local sameProd = validEnv()
			sameProd.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "111111"
			expectRefusedNoSecret(sameProd, manifest, "distinct")

			local samePlace = validEnv()
			samePlace.ROBLOX_LIVE_GAME_PLACE_ID = "9002"
			expectRefusedNoSecret(samePlace, manifest, "must differ")

			local sameUni = validEnv()
			sameUni.ROBLOX_LIVE_UNIVERSE_ID = "8001"
			expectRefusedNoSecret(sameUni, manifest, "ROBLOX_BETA_UNIVERSE_ID")

			local badBase = validEnv()
			badBase.OPENCLOUD_BASE = "https://evil.example.com"
			expectRefusedNoSecret(badBase, manifest, "OPENCLOUD_BASE")
		end
	)
end)
