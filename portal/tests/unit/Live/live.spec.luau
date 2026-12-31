--!strict
-- Unit and edge tests for f0870 live paid-play publishing (portal/scripts/lib/live, runtime/live/paid-play, deploy-live.yml).
local Experience = require("@portal_scripts/lib/experience")
local Live = require("@portal_scripts/lib/live")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local SECRET = "super-secret-live-key-unit"
local MANIFEST_TEXT = fs.readFile("experience.json")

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
	local m, err = Experience.parse(MANIFEST_TEXT)
	assert(m, err)
	return m :: Experience.Manifest
end

local function expectErrorNoSecret(fn: () -> any, needle: string)
	local ok, err = pcall(fn)
	t.expect(ok).toBe(false)
	local msg = tostring(err)
	t.expect(string.find(msg, needle, 1, true) ~= nil).toBe(true)
	t.expect((string.find(msg, SECRET, 1, true))).toBe(nil)
end

local function runPaidPlay(opts: {
	paidPlay: any?,
	playId: any?,
	contId: any?,
	extraAttrs: { [string]: any }?,
	isGames: boolean?,
	testRemoteClass: string?,
	hasArcade: boolean?,
	hasReceipts: boolean?,
	hasWallet: boolean?,
	walletModes: { [string]: string }?,
	receiptsStartResult: boolean?,
}): (boolean, any)
	local src = fs.readFile("tests/runtime/live/paid-play.luau")
	local attrs: { [string]: any } = {
		PaidPlay = if opts.paidPlay ~= nil then opts.paidPlay else "live",
		PlayProductId = if opts.playId ~= nil then opts.playId else 111111,
		ContinueProductId = if opts.contId ~= nil then opts.contId else 222222,
		SnakePlayProductId = 0,
		SnakeReviveProductId = 0,
		InvadersPlayProductId = 0,
		InvadersReviveProductId = 0,
		AsteroidsPlayProductId = 0,
		AsteroidsReviveProductId = 0,
	}
	if opts.extraAttrs then
		for k, v in opts.extraAttrs do
			attrs[k] = v
		end
	end
	local modes = opts.walletModes
		or { pickman = "live", snake = "closed", invaders = "closed", asteroids = "closed" }
	local receiptsMod = { __mod = "Receipts" }
	local walletMod = { __mod = "Wallet" }
	local testRemote = { ClassName = opts.testRemoteClass or "RemoteEvent" }
	local services: { [string]: any } = {
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				return attrs[name]
			end,
			FindFirstChild = function(_: any, name: string): any
				return if name == "Host" and opts.isGames == true then {} else nil
			end,
		},
		ReplicatedStorage = {
			FindFirstChild = function(_: any, name: string): any
				if name == "ArcadePaidPlay" then
					return {
						FindFirstChild = function(_: any, child: string): any
							return if child == "TestPurchase" then testRemote else nil
						end,
					}
				elseif name == "Remotes" then
					return if opts.isGames then nil else {}
				elseif name == "Pickman" then
					return {
						FindFirstChild = function(_: any, child: string): any
							return if child == "Remotes" then {} else nil
						end,
					}
				end
				return nil
			end,
		},
		ServerStorage = {
			FindFirstChild = function(_: any, name: string): any
				if name == "Arcade" and opts.hasArcade ~= false then
					return {
						FindFirstChild = function(_: any, child: string): any
							if child == "Receipts" and opts.hasReceipts ~= false then
								return receiptsMod
							elseif child == "Wallet" and opts.hasWallet ~= false then
								return walletMod
							end
							return nil
						end,
					}
				elseif name == "Games" then
					return {
						FindFirstChild = function(_: any, child: string): any
							return if child == "pickman" then {} else nil
						end,
					}
				end
				return nil
			end,
		},
	}
	local fakeGame = {
		GetService = function(_: any, name: string): any
			return services[name]
		end,
	}
	local env: { [string]: any } = {
		game = fakeGame,
		assert = assert,
		type = type,
		tostring = tostring,
		math = math,
		ipairs = ipairs,
		pairs = pairs,
		require = function(mod: any): any
			if mod == receiptsMod then
				return {
					start = function(): boolean
						return opts.receiptsStartResult == true
					end,
				}
			elseif mod == walletMod then
				return {
					mode = function(title: string): string
						return modes[title] or "test"
					end,
				}
			end
			error("unexpected require")
		end,
	}
	env.getfenv = function(): any
		return env
	end
	local fn = luau.load(src, { environment = env, debugName = "paid-play.luau" })
	return pcall(fn)
end

return t.spec("Live paid-play publish", function(it)
	it("configFromEnv accepts bounds, loopback OPENCLOUD_BASE, and rejects bad values", function()
		t.expect(Live.configFromEnv({})).toBe(nil)
		local missingPlace = validEnv()
		missingPlace.ROBLOX_LIVE_PLACE_ID = ""
		t.expect(Live.configFromEnv(missingPlace)).toBe(nil)

		-- Exact MAX_ID and min ID 1 are accepted
		local bounds = validEnv()
		bounds.ROBLOX_LIVE_UNIVERSE_ID = "1"
		bounds.ROBLOX_LIVE_PLACE_ID = "9007199254740991"
		bounds.ROBLOX_BETA_UNIVERSE_ID = ""
		bounds.OPENCLOUD_BASE = "http://127.0.0.1:8080"
		local cfg = Live.configFromEnv(bounds) :: any
		t.expect(cfg ~= nil).toBe(true)
		t.expect(cfg.universeId).toBe("1")
		t.expect(cfg.placeId).toBe("9007199254740991")
		t.expect(cfg.base).toBe("http://127.0.0.1:8080")

		local lh = validEnv()
		lh.OPENCLOUD_BASE = "http://localhost:9001"
		local cfgLh = Live.configFromEnv(lh) :: any
		t.expect(cfgLh.base).toBe("http://localhost:9001")

		for _, badBase in
			{
				"https://apis.roblox.com",
				"http://127.0.0.1:8080/extra",
				"http://127.0.0.2:8080",
				"http://localhost",
			}
		do
			local env = validEnv()
			env.OPENCLOUD_BASE = badBase
			expectErrorNoSecret(function()
				return Live.configFromEnv(env)
			end, "OPENCLOUD_BASE")
		end

		for _, badId in { "0", "01", "-5", "abc", "12.5", "9007199254740992" } do
			local env = validEnv()
			env.ROBLOX_LIVE_UNIVERSE_ID = badId
			expectErrorNoSecret(function()
				return Live.configFromEnv(env)
			end, "ROBLOX_LIVE_UNIVERSE_ID")
		end

		local sameUni = validEnv()
		sameUni.ROBLOX_BETA_UNIVERSE_ID = "9001"
		expectErrorNoSecret(function()
			return Live.configFromEnv(sameUni)
		end, "ROBLOX_BETA_UNIVERSE_ID")
	end)

	it(
		"plan validates bounds and distinct IDs, preserves GamesHosted, and returns nil for unknown target",
		function()
			local manifest = loadManifest()
			local mounts = { Games = { "pickman", "snake" } }
			local plan = Live.plan(validEnv(), manifest, mounts) :: Live.Plan
			t.expect(Live.target(plan, "Unknown")).toBe(nil)
			local games = Live.target(plan, "Games") :: Live.Target
			t.expect(games.attributes.GamesHosted).toBe("pickman,snake")
			t.expect(games.attributes.LobbyPlaceId).toBe(9002)

			local maxEnv = validEnv()
			maxEnv.ROBLOX_LIVE_GAME_PLACE_ID = "9007199254740991"
			maxEnv.ROBLOX_LIVE_PLAY_PRODUCT_ID = "1"
			maxEnv.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "9007199254740991"
			local maxPlan = Live.plan(maxEnv, manifest, mounts) :: Live.Plan
			local maxGames = Live.target(maxPlan, "Games") :: Live.Target
			t.expect(maxGames.attributes.PlayProductId).toBe(1)
			t.expect(maxGames.attributes.ContinueProductId).toBe(9007199254740991)

			local leadingZero = validEnv()
			leadingZero.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "0222222"
			expectErrorNoSecret(function()
				return Live.plan(leadingZero, manifest, mounts)
			end, "ROBLOX_LIVE_CONTINUE_PRODUCT_ID")

			local missingProd = validEnv()
			missingProd.ROBLOX_LIVE_CONTINUE_PRODUCT_ID = nil
			expectErrorNoSecret(function()
				return Live.plan(missingProd, manifest, mounts)
			end, "ROBLOX_LIVE_CONTINUE_PRODUCT_ID")

			local negGame = validEnv()
			negGame.ROBLOX_LIVE_GAME_PLACE_ID = "-1"
			expectErrorNoSecret(function()
				return Live.plan(negGame, manifest, mounts)
			end, "ROBLOX_LIVE_GAME_PLACE_ID")
		end
	)

	it("deploy handles plan errors, missing files, publish errors, and appends GITHUB_OUTPUT", function()
		-- Plan error does not create tmp or leak secret
		local badLogs: { string } = {}
		local badEnv = validEnv()
		badEnv.ROBLOX_BETA_UNIVERSE_ID = "9001"
		local badCode = Live.deploy(badEnv, {
			root = "/repo/portal/",
			newTmp = function(): string
				error("must not create tmp on invalid config")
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
				table.insert(badLogs, msg)
			end,
		})
		t.expect(badCode).toBe(1)
		t.expect((string.find(table.concat(badLogs, "\n"), SECRET, 1, true))).toBe(nil)

		-- Publish failure on second target cleans tmp and does not write GITHUB_OUTPUT
		local files: { [string]: string } = {
			["/repo/portal/experience.json"] = MANIFEST_TEXT,
			["/repo/portal/games.project.json"] = '{"name":"games","tree":{"$className":"DataModel"}}',
			["/repo/portal/default.project.json"] = '{"name":"portal","tree":{"$className":"DataModel"}}',
			["/repo/gh-out"] = "prior=1\n",
		}
		local removed: { string } = {}
		local pubCalls = 0
		local pubLogs: { string } = {}
		local env = validEnv()
		env.GITHUB_OUTPUT = "/repo/gh-out"
		local pubFail = Live.deploy(env, {
			root = "/repo/portal/",
			newTmp = function(): string
				return "/repo/.cache/.tmp/live-pubfail"
			end,
			removeTmp = function(dir: string)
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
			rojoBuild = function(_: string, outPath: string): (boolean, string)
				files[outPath] = "RBXL"
				return true, ""
			end,
			publish = function(_: any, _: string): number
				pubCalls += 1
				if pubCalls == 2 then
					error("HTTP 500")
				end
				return 77
			end,
			log = function(msg: string)
				table.insert(pubLogs, msg)
			end,
		})
		t.expect(pubFail).toBe(1)
		t.expect(removed).toEqual({ "/repo/.cache/.tmp/live-pubfail" })
		t.expect(files["/repo/gh-out"]).toBe("prior=1\n")
		t.expect(string.find(table.concat(pubLogs, "\n"), "version=77", 1, true) ~= nil).toBe(true)

		-- Success appends to existing GITHUB_OUTPUT
		local okFiles: { [string]: string } = {
			["/repo/portal/experience.json"] = MANIFEST_TEXT,
			["/repo/portal/games.project.json"] = '{"name":"games","tree":{"$className":"DataModel"}}',
			["/repo/portal/default.project.json"] = '{"name":"portal","tree":{"$className":"DataModel"}}',
			["/repo/gh-out"] = "prior=1\n",
		}
		local okCode = Live.deploy(env, {
			root = "/repo/portal/",
			newTmp = function(): string
				return "/repo/.cache/.tmp/live-ok2"
			end,
			removeTmp = function(_: string) end,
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
				return true, ""
			end,
			publish = function(cfg: any, _: string): number
				return if cfg.placeId == "9003" then 11 else 12
			end,
			log = function(_: string) end,
		})
		t.expect(okCode).toBe(0)
		t.expect(okFiles["/repo/gh-out"]).toBe("prior=1\nversion=11\nlobby_version=12\n")
	end)

	it("runtime handles bad args, defaults to Games, sorts scripts, and propagates suite failures", function()
		local files: { [string]: string } = {
			["/repo/portal/experience.json"] = MANIFEST_TEXT,
			["/repo/portal/tests/runtime/live/b.luau"] = 'return "PASS"\n',
			["/repo/portal/tests/runtime/live/a.luau"] = 'return "PASS"\n',
			["/repo/portal/tests/runtime/live/notes.txt"] = "ignore",
			["/repo/portal/tests/runtime/games/structure.luau"] = "beta only",
		}
		local baseDeps = {
			root = "/repo/portal",
			isDir = function(d: string): boolean
				return d == "/repo/portal/tests/runtime/live"
			end,
			isFile = function(p: string): boolean
				return files[p] ~= nil
			end,
			readDir = function(d: string): { string }
				if d == "/repo/portal/tests/runtime/live" then
					return { "b.luau", "notes.txt", "a.luau" }
				end
				return {}
			end,
			readFile = function(p: string): string
				return files[p] or ""
			end,
			runSuite = function(_: any, _: number, _: any)
				return { passed = 0, failed = 0, lines = {} }
			end,
			log = function(_: string) end,
		}
		t.expect(Live.runtime(validEnv(), {}, baseDeps)).toBe(2)
		t.expect(Live.runtime(validEnv(), { "0" }, baseDeps)).toBe(2)
		t.expect(Live.runtime(validEnv(), { "--place" }, baseDeps)).toBe(2)
		t.expect(Live.runtime(validEnv(), { "--place", "Unknown", "5" }, baseDeps)).toBe(2)
		t.expect(Live.runtime(validEnv(), { "1e2" }, baseDeps)).toBe(2)

		local seenPlaceId = ""
		local seenNames: { string } = {}
		local failDeps = table.clone(baseDeps)
		failDeps.runSuite = function(cfg: any, ver: number, scripts: { { name: string, source: string } })
			seenPlaceId = cfg.placeId
			t.expect(ver).toBe(9)
			for _, s in scripts do
				table.insert(seenNames, s.name)
			end
			return { passed = 1, failed = 1, lines = { "PASS a", "FAIL b" } }
		end
		t.expect(Live.runtime(validEnv(), { "9" }, failDeps)).toBe(1)
		t.expect(seenPlaceId).toBe("9003")
		t.expect(seenNames).toEqual({
			"tests/runtime/live/a.luau",
			"tests/runtime/live/b.luau",
		})

		-- F1: missing or empty/non-.luau default live runtime dir fails closed when configured
		local missingDirLogs: { string } = {}
		local missingDirDeps = table.clone(baseDeps)
		missingDirDeps.isDir = function(_: string): boolean
			return false
		end
		missingDirDeps.runSuite = function(_: any, _: number, _: any)
			error("must not call runSuite when default dir is missing")
		end
		missingDirDeps.log = function(msg: string)
			table.insert(missingDirLogs, msg)
		end
		t.expect(Live.runtime(validEnv(), { "--place", "Portal", "9" }, missingDirDeps)).toBe(1)
		t.expect(string.find(table.concat(missingDirLogs, "\n"), "missing", 1, true) ~= nil).toBe(true)
		-- Unconfigured still skips cleanly even when tests/runtime/live is missing
		t.expect(Live.runtime({}, { "--place", "Portal", "9" }, missingDirDeps)).toBe(0)

		-- Explicit script path still works when tests/runtime/live is missing
		local explicitRan: { string } = {}
		local explicitDeps = table.clone(missingDirDeps)
		explicitDeps.runSuite = function(_: any, _: number, scripts: { { name: string, source: string } })
			for _, s in scripts do
				table.insert(explicitRan, s.name)
			end
			return { passed = 1, failed = 0, lines = { "PASS explicit" } }
		end
		t.expect(
			Live.runtime(validEnv(), { "--place", "Portal", "9", "tests/runtime/live/a.luau" }, explicitDeps)
		)
			.toBe(0)
		t.expect(explicitRan).toEqual({ "tests/runtime/live/a.luau" })

		-- Empty / non-.luau-only default live runtime dir fails closed when configured
		local emptyDirLogs: { string } = {}
		local emptyDirDeps = table.clone(baseDeps)
		emptyDirDeps.readDir = function(_: string): { string }
			return { "notes.txt" }
		end
		emptyDirDeps.runSuite = function(_: any, _: number, _: any)
			error("must not call runSuite when default dir has no .luau scripts")
		end
		emptyDirDeps.log = function(msg: string)
			table.insert(emptyDirLogs, msg)
		end
		t.expect(Live.runtime(validEnv(), { "--place", "Games", "9" }, emptyDirDeps)).toBe(1)
		t.expect(string.find(table.concat(emptyDirLogs, "\n"), "no live runtime scripts", 1, true) ~= nil)
			.toBe(true)
	end)

	it("paid-play.luau rejects additional broken states", function()
		local cases: { { name: string, opts: any } } = {
			{ name = "fractional play id", opts = { playId = 1.5 } },
			{ name = "over max id", opts = { contId = 9007199254740992 } },
			{ name = "snake revive non-zero", opts = { extraAttrs = { SnakeReviveProductId = 1 } } },
			{ name = "invaders play non-zero", opts = { extraAttrs = { InvadersPlayProductId = 1 } } },
			{ name = "asteroids revive non-zero", opts = { extraAttrs = { AsteroidsReviveProductId = 1 } } },
			{ name = "TestPurchase wrong class", opts = { testRemoteClass = "RemoteFunction" } },
			{ name = "missing Arcade folder", opts = { hasArcade = false } },
			{ name = "missing Receipts module", opts = { hasReceipts = false } },
			{ name = "missing Wallet module", opts = { hasWallet = false } },
			{
				name = "asteroids wallet not closed",
				opts = {
					walletModes = {
						pickman = "live",
						snake = "closed",
						invaders = "closed",
						asteroids = "live",
					},
				},
			},
		}
		for _, tc in cases do
			local ok = runPaidPlay(tc.opts)
			t.expect(`{tc.name}: {ok}`).toBe(`{tc.name}: false`)
		end
	end)

	it("deploy-live and runtime-test-live scripts exit 0 when unconfigured", function()
		local env = {
			ROBLOX_LIVE_API_KEY = "",
			ROBLOX_LIVE_UNIVERSE_ID = "",
			ROBLOX_LIVE_PLACE_ID = "",
			ROBLOX_LIVE_GAME_PLACE_ID = "",
			ROBLOX_LIVE_PLAY_PRODUCT_ID = "",
			ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "",
			ROBLOX_BETA_UNIVERSE_ID = "",
		}
		local d = process.exec("lune", { "run", "scripts/deploy-live" }, { env = env })
		t.expect(d.ok).toBe(true)
		t.expect(string.find(d.stdout, "not configured", 1, true) ~= nil).toBe(true)
		local r = process.exec(
			"lune",
			{ "run", "scripts/runtime-test-live", "--", "--place", "Portal", "1" },
			{
				env = env,
			}
		)
		t.expect(r.ok).toBe(true)
		t.expect(string.find(r.stdout, "not configured", 1, true) ~= nil).toBe(true)
		-- F2: pin deploy-live.yml permissions, concurrency, timeout, and both runtime-test-live steps' env/guards
		local wf: any = serde.decode("yaml" :: "yaml", fs.readFile("../.github/workflows/deploy-live.yml"))
		t.expect(wf.permissions).toEqual({ contents = "read" })
		t.expect(wf.jobs.deploy.concurrency).toEqual({
			group = "live-deploy",
			["cancel-in-progress"] = false,
		})
		t.expect(wf.jobs.deploy["timeout-minutes"]).toBe(20)

		local expectedEnv: { [string]: string } = {
			ROBLOX_LIVE_API_KEY = "${{ secrets.ROBLOX_LIVE_API_KEY }}",
			ROBLOX_LIVE_UNIVERSE_ID = "${{ vars.ROBLOX_LIVE_UNIVERSE_ID }}",
			ROBLOX_LIVE_PLACE_ID = "${{ vars.ROBLOX_LIVE_PLACE_ID }}",
			ROBLOX_LIVE_GAME_PLACE_ID = "${{ vars.ROBLOX_LIVE_GAME_PLACE_ID }}",
			ROBLOX_LIVE_PLAY_PRODUCT_ID = "${{ vars.ROBLOX_LIVE_PLAY_PRODUCT_ID }}",
			ROBLOX_LIVE_CONTINUE_PRODUCT_ID = "${{ vars.ROBLOX_LIVE_CONTINUE_PRODUCT_ID }}",
			ROBLOX_BETA_UNIVERSE_ID = "${{ vars.ROBLOX_BETA_UNIVERSE_ID }}",
		}
		local sawPortalRuntime = false
		local sawGamesRuntime = false
		for _, step in wf.jobs.deploy.steps do
			if type(step.run) == "string" and string.find(step.run, "scripts/runtime-test-live", 1, true) then
				t.expect(step["working-directory"]).toBe("portal")
				t.expect(step.env ~= nil).toBe(true)
				for k, want in expectedEnv do
					t.expect(`runtime env {k}: {step.env[k]}`).toBe(`runtime env {k}: {want}`)
				end
				if string.find(step.run, "--place Portal", 1, true) then
					sawPortalRuntime = true
					t.expect(step["if"]).toBe("steps.deploy.outputs.lobby_version != ''")
					t.expect(step.env.VERSION).toBe("${{ steps.deploy.outputs.lobby_version }}")
				elseif string.find(step.run, "--place Games", 1, true) then
					sawGamesRuntime = true
					t.expect(step["if"]).toBe("steps.deploy.outputs.version != ''")
					t.expect(step.env.VERSION).toBe("${{ steps.deploy.outputs.version }}")
				end
			end
		end
		t.expect(sawPortalRuntime).toBe(true)
		t.expect(sawGamesRuntime).toBe(true)
	end)
end)
