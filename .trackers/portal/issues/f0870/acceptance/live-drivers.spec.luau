--!strict
-- f0870 AC2: Live.deploy builds all targets before publishing any, removes tmp on error and success, writes
-- GITHUB_OUTPUT, and skips when unconfigured; Live.runtime runs tests/runtime/live/*.luau for the requested
-- --place (Portal or Games) and skips when unconfigured.
local Live = require("@portal_scripts/lib/live")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local MANIFEST_TEXT = fs.readFile("experience.json")

local function validEnv(): { [string]: string? }
	return {
		ROBLOX_LIVE_API_KEY = "secret-live-key-drivers",
		ROBLOX_LIVE_UNIVERSE_ID = "9001",
		ROBLOX_LIVE_PLACE_ID = "9002",
		ROBLOX_LIVE_GAME_PLACE_ID = "9003",
		ROBLOX_LIVE_PLAY_PRODUCT_ID = "111111",
		ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "222222",
		ROBLOX_BETA_UNIVERSE_ID = "8001",
	}
end

return t.spec("f0870 AC2 live deploy and runtime drivers", function(it)
	it(
		"builds all targets before publishing, cleans tmp on error and success, writes GITHUB_OUTPUT, and runs live runtime scripts",
		function()
			-- 1. Live.deploy skips cleanly when unconfigured
			local skipLogs: { string } = {}
			local skipCode = Live.deploy({}, {
				root = "/repo/portal",
				newTmp = function(): string
					error("must not create tmp when unconfigured")
				end,
				removeTmp = function(_: string) end,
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
				publish = function(_: any, _: string): number
					return 1
				end,
				log = function(msg: string)
					table.insert(skipLogs, msg)
				end,
			})
			t.expect(skipCode).toBe(0)
			t.expect(#skipLogs >= 1).toBe(true)

			-- 2. Live.deploy aborts before any publish when second build fails and cleans tmp
			local failEvents: { string } = {}
			local failRemoved: { string } = {}
			local failFiles: { [string]: string } = {
				["/repo/portal/experience.json"] = MANIFEST_TEXT,
				["/repo/portal/games.project.json"] = '{"name":"games","tree":{"$className":"DataModel"}}',
				["/repo/portal/default.project.json"] = '{"name":"portal","tree":{"$className":"DataModel"}}',
			}
			local buildCount = 0
			local failCode = Live.deploy(validEnv(), {
				root = "/repo/portal",
				newTmp = function(): string
					return "/repo/.cache/.tmp/live-fail"
				end,
				removeTmp = function(dir: string)
					table.insert(failRemoved, dir)
				end,
				isFile = function(p: string): boolean
					return failFiles[p] ~= nil
				end,
				readFile = function(p: string): string
					return failFiles[p] or ""
				end,
				writeFile = function(p: string, body: string)
					failFiles[p] = body
				end,
				rojoBuild = function(_: string, _: string): (boolean, string)
					buildCount += 1
					table.insert(failEvents, `build:{buildCount}`)
					if buildCount == 2 then
						return false, "rojo build failed"
					end
					return true, ""
				end,
				publish = function(_: any, _: string): number
					table.insert(failEvents, "publish")
					return 10
				end,
				log = function(_: string) end,
			})
			t.expect(failCode).toBe(1)
			t.expect(failEvents).toEqual({ "build:1", "build:2" })
			t.expect(failRemoved).toEqual({ "/repo/.cache/.tmp/live-fail" })

			-- 3. Live.deploy builds all before publishing Games then Portal, writes GITHUB_OUTPUT, removes tmp
			local okEvents: { string } = {}
			local okRemoved: { string } = {}
			local env = validEnv()
			env.GITHUB_OUTPUT = "/repo/.cache/.tmp/gh-out"
			local okFiles: { [string]: string } = {
				["/repo/portal/experience.json"] = MANIFEST_TEXT,
				["/repo/portal/games.project.json"] = '{"name":"games","tree":{"$className":"DataModel"}}',
				["/repo/portal/default.project.json"] = '{"name":"portal","tree":{"$className":"DataModel"}}',
			}
			local pubN = 0
			local okCode = Live.deploy(env, {
				root = "/repo/portal",
				newTmp = function(): string
					return "/repo/.cache/.tmp/live-ok"
				end,
				removeTmp = function(dir: string)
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
				publish = function(cfg: any, _: string): number
					pubN += 1
					table.insert(okEvents, `publish:{cfg.placeId}`)
					return 100 + pubN
				end,
				log = function(_: string) end,
			})
			t.expect(okCode).toBe(0)
			t.expect(okEvents).toEqual({
				"build:/repo/.cache/.tmp/live-ok/games.rbxl",
				"build:/repo/.cache/.tmp/live-ok/portal.rbxl",
				"publish:9003",
				"publish:9002",
			})
			t.expect(okRemoved).toEqual({ "/repo/.cache/.tmp/live-ok" })
			t.expect(okFiles["/repo/.cache/.tmp/gh-out"]).toBe("version=101\nlobby_version=102\n")

			-- 4. Live.runtime runs tests/runtime/live/*.luau for --place Portal and --place Games, and skips unconfigured
			local runtimeFiles: { [string]: string } = {
				["/repo/portal/experience.json"] = MANIFEST_TEXT,
				["/repo/portal/tests/runtime/live/paid-play.luau"] = 'return "PASS"\n',
			}
			local ranPortal: { string } = {}
			local rtCode1 = Live.runtime(validEnv(), { "--place", "Portal", "102" }, {
				root = "/repo/portal",
				isDir = function(d: string): boolean
					return d == "/repo/portal/tests/runtime/live"
				end,
				isFile = function(p: string): boolean
					return runtimeFiles[p] ~= nil
				end,
				readDir = function(d: string): { string }
					if d == "/repo/portal/tests/runtime/live" then
						return { "paid-play.luau" }
					end
					return {}
				end,
				readFile = function(p: string): string
					return runtimeFiles[p] or ""
				end,
				runSuite = function(cfg: any, ver: number, scripts: { { name: string, source: string } })
					t.expect(cfg.placeId).toBe("9002")
					t.expect(ver).toBe(102)
					for _, s in scripts do
						table.insert(ranPortal, s.name)
					end
					return {
						passed = #scripts,
						failed = 0,
						lines = { "PASS tests/runtime/live/paid-play.luau" },
					}
				end,
				log = function(_: string) end,
			})
			t.expect(rtCode1).toBe(0)
			t.expect(ranPortal).toEqual({ "tests/runtime/live/paid-play.luau" })

			local ranGames: { string } = {}
			local rtCode2 = Live.runtime(validEnv(), { "--place", "Games", "101" }, {
				root = "/repo/portal",
				isDir = function(d: string): boolean
					return d == "/repo/portal/tests/runtime/live"
				end,
				isFile = function(p: string): boolean
					return runtimeFiles[p] ~= nil
				end,
				readDir = function(d: string): { string }
					if d == "/repo/portal/tests/runtime/live" then
						return { "paid-play.luau" }
					end
					return {}
				end,
				readFile = function(p: string): string
					return runtimeFiles[p] or ""
				end,
				runSuite = function(cfg: any, ver: number, scripts: { { name: string, source: string } })
					t.expect(cfg.placeId).toBe("9003")
					t.expect(ver).toBe(101)
					for _, s in scripts do
						table.insert(ranGames, s.name)
					end
					return {
						passed = #scripts,
						failed = 0,
						lines = { "PASS tests/runtime/live/paid-play.luau" },
					}
				end,
				log = function(_: string) end,
			})
			t.expect(rtCode2).toBe(0)
			t.expect(ranGames).toEqual({ "tests/runtime/live/paid-play.luau" })

			local rtSkip = Live.runtime({}, { "--place", "Portal", "102" }, {
				root = "/repo/portal",
				isDir = function(_: string): boolean
					return false
				end,
				isFile = function(_: string): boolean
					return false
				end,
				readDir = function(_: string): { string }
					return {}
				end,
				readFile = function(_: string): string
					return ""
				end,
				runSuite = function(_: any, _: number, _: any)
					error("must not call runSuite when unconfigured")
				end,
				log = function(_: string) end,
			})
			t.expect(rtSkip).toBe(0)
		end
	)
end)
