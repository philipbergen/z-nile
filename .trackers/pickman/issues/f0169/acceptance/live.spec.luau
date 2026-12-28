--!strict
-- f0169 AC1 & AC2: live publish plan, ServerScriptService attributes (PaidPlay = "live", PlayProductId,
-- ContinueProductId), fail-closed validation (including > 2^53-1, non-digits, API key redaction),
-- Live.deploy & Live.runtime drivers (build-all-first, tmp cleanup, GITHUB_OUTPUT, runtime dir selection),
-- and Beta staying in test mode.
local Beta = require("@pickman_scripts/lib/beta")
local Live = require("@pickman_scripts/lib/live")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local SECRET = "secret-live-key-999"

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

local function expectRefusedNoSecret(env: { [string]: string? }, pattern: string)
	local ok, err = pcall(Live.plan, env)
	t.expect(ok).toBe(false)
	local msg = tostring(err)
	t.expect(string.find(msg, pattern, 1, true) ~= nil).toBe(true)
	t.expect((string.find(msg, SECRET, 1, true))).toBe(nil)
end

return t.spec("f0169 live paid play publish plan and drivers", function(it)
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
			t.expect(attrs ~= nil).toBe(true)
			t.expect(attrs.PaidPlay).toBe("live")
			t.expect(attrs.PlayProductId).toBe(111111)
			t.expect(attrs.ContinueProductId).toBe(222222)
			t.expect(out.tree.ServerScriptService.Server["$path"]).toBe("/repo/pickman/src/server")
		end
	)

	it(
		"fails closed on missing/bad/>2^53-1/non-digit/duplicate ids or live == beta universe, never leaking API key",
		function()
			local missingPlay = validEnv()
			missingPlay.ROBLOX_LIVE_PLAY_PRODUCT_ID = ""
			expectRefusedNoSecret(missingPlay, "ROBLOX_LIVE_PLAY_PRODUCT_ID")

			local badCont = validEnv()
			badCont.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "0"
			expectRefusedNoSecret(badCont, "ROBLOX_LIVE_CONTINUE_PRODUCT_ID")

			local nonDigit = validEnv()
			nonDigit.ROBLOX_LIVE_PLAY_PRODUCT_ID = "12.5"
			expectRefusedNoSecret(nonDigit, "ROBLOX_LIVE_PLAY_PRODUCT_ID")

			local overMax = validEnv()
			overMax.ROBLOX_LIVE_PLAY_PRODUCT_ID = "9007199254740992"
			expectRefusedNoSecret(overMax, "ROBLOX_LIVE_PLAY_PRODUCT_ID")

			local sameProd = validEnv()
			sameProd.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "111111"
			expectRefusedNoSecret(sameProd, "distinct")

			local samePlace = validEnv()
			samePlace.ROBLOX_LIVE_GAME_PLACE_ID = "9002"
			expectRefusedNoSecret(samePlace, "must differ")

			local sameUni = validEnv()
			sameUni.ROBLOX_LIVE_UNIVERSE_ID = "8001"
			expectRefusedNoSecret(sameUni, "ROBLOX_BETA_UNIVERSE_ID")
		end
	)

	it(
		"Live.deploy builds all targets before publishing, writes GITHUB_OUTPUT, cleans up tmp on success/failure, and skips when unconfigured",
		function()
			-- unconfigured skips cleanly with exit 0
			local skipLogs: { string } = {}
			local skipCode = Live.deploy({}, {
				root = "/repo/pickman",
				mktemp = function(): string
					error("should not mktemp when unconfigured")
				end,
				removeDir = function(_: string) end,
				isFile = function(_: string): boolean
					return false
				end,
				readFile = function(_: string): string
					return ""
				end,
				writeFile = function(_: string, _: string) end,
				rojoBuild = function(_: string, _: string): (boolean, string)
					return true, ""
				end,
				publish = function(_: any, _: string): string
					return "1"
				end,
				log = function(msg: string)
					table.insert(skipLogs, msg)
				end,
			})
			t.expect(skipCode).toBe(0)
			t.expect(#skipLogs >= 1).toBe(true)

			-- build failure on second target: 0 publishes and tmp removed
			local events: { string } = {}
			local files: { [string]: string } = {
				["/repo/pickman/default.project.json"] = '{"name":"pickman","tree":{"$className":"DataModel"}}',
				["/repo/pickman/lobby.project.json"] = '{"name":"lobby","tree":{"$className":"DataModel"}}',
			}
			local buildCount = 0
			local removed: { string } = {}
			local failCode = Live.deploy(validEnv(), {
				root = "/repo/pickman",
				mktemp = function(): string
					return "/tmp/live-fail"
				end,
				removeDir = function(dir: string)
					table.insert(removed, dir)
				end,
				isFile = function(p: string): boolean
					return files[p] ~= nil
				end,
				readFile = function(p: string): string
					return files[p] or ""
				end,
				writeFile = function(p: string, body: string)
					files[p] = body
				end,
				rojoBuild = function(_: string, _: string): (boolean, string)
					buildCount += 1
					table.insert(events, `build:{buildCount}`)
					if buildCount == 2 then
						return false, "rojo error"
					end
					return true, ""
				end,
				publish = function(_: any, _: string): string
					table.insert(events, "publish")
					return "10"
				end,
				log = function(_: string) end,
			})
			t.expect(failCode).toBe(1)
			t.expect(events).toEqual({ "build:1", "build:2" })
			t.expect(removed).toEqual({ "/tmp/live-fail" })

			-- success: builds all before publishing, writes GITHUB_OUTPUT, removes tmp
			local okEvents: { string } = {}
			local okRemoved: { string } = {}
			local env = validEnv()
			env.GITHUB_OUTPUT = "/tmp/gh-out"
			local okFiles: { [string]: string } = {
				["/repo/pickman/default.project.json"] = '{"name":"pickman","tree":{"$className":"DataModel"}}',
				["/repo/pickman/lobby.project.json"] = '{"name":"lobby","tree":{"$className":"DataModel"}}',
			}
			local pubN = 0
			local okCode = Live.deploy(env, {
				root = "/repo/pickman",
				mktemp = function(): string
					return "/tmp/live-ok"
				end,
				removeDir = function(dir: string)
					table.insert(okRemoved, dir)
				end,
				isFile = function(p: string): boolean
					return okFiles[p] ~= nil
				end,
				readFile = function(p: string): string
					return okFiles[p] or ""
				end,
				writeFile = function(p: string, body: string)
					okFiles[p] = body
				end,
				rojoBuild = function(_: string, outPath: string): (boolean, string)
					okFiles[outPath] = "RBXL"
					table.insert(okEvents, `build:{outPath}`)
					return true, ""
				end,
				publish = function(cfg: any, _: string): string
					pubN += 1
					table.insert(okEvents, `publish:{cfg.placeId}`)
					return tostring(100 + pubN)
				end,
				log = function(_: string) end,
			})
			t.expect(okCode).toBe(0)
			t.expect(okEvents).toEqual({
				"build:/tmp/live-ok/game.rbxl",
				"build:/tmp/live-ok/lobby.rbxl",
				"publish:9003",
				"publish:9002",
			})
			t.expect(okRemoved).toEqual({ "/tmp/live-ok" })
			t.expect(okFiles["/tmp/gh-out"]).toBe("version=101\nlobby_version=102\n")
		end
	)

	it(
		"Live.runtime selects tests/runtime + tests/runtime/live for game and tests/runtime/lobby + tests/runtime/live for --lobby",
		function()
			local dirs: { [string]: { string } } = {
				["tests/runtime"] = { "structure.luau" },
				["tests/runtime/lobby"] = { "structure.luau" },
				["tests/runtime/live"] = { "paid-play.luau" },
			}
			local ranGame: { string } = {}
			local code1 = Live.runtime(validEnv(), { "42" }, {
				isDir = function(d: string): boolean
					return dirs[d] ~= nil
				end,
				readDir = function(d: string): { string }
					return dirs[d] or {}
				end,
				readFile = function(p: string): string
					return `-- {p}`
				end,
				runSuite = function(cfg: any, ver: string, scripts: { { name: string, source: string } })
					t.expect(cfg.placeId).toBe("9003")
					t.expect(ver).toBe("42")
					for _, s in scripts do
						table.insert(ranGame, s.name)
					end
					return { passed = #scripts, failed = 0, lines = {} }
				end,
				log = function(_: string) end,
			})
			t.expect(code1).toBe(0)
			t.expect(ranGame).toEqual({ "tests/runtime/structure.luau", "tests/runtime/live/paid-play.luau" })

			local ranLobby: { string } = {}
			local code2 = Live.runtime(validEnv(), { "--lobby", "43" }, {
				isDir = function(d: string): boolean
					return dirs[d] ~= nil
				end,
				readDir = function(d: string): { string }
					return dirs[d] or {}
				end,
				readFile = function(p: string): string
					return `-- {p}`
				end,
				runSuite = function(cfg: any, ver: string, scripts: { { name: string, source: string } })
					t.expect(cfg.placeId).toBe("9002")
					t.expect(ver).toBe("43")
					for _, s in scripts do
						table.insert(ranLobby, s.name)
					end
					return { passed = #scripts, failed = 0, lines = {} }
				end,
				log = function(_: string) end,
			})
			t.expect(code2).toBe(0)
			t.expect(ranLobby)
				.toEqual({ "tests/runtime/lobby/structure.luau", "tests/runtime/live/paid-play.luau" })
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
