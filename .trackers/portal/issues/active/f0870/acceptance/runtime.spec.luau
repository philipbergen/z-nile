--!strict
-- f0870 AC3: portal/tests/runtime/live/paid-play.luau returns "PASS" on a live-wired Portal server (including
-- Receipts.start() == false and Wallet.mode("pickman") == "live") and on a live-wired Games server, and fails
-- on any broken live paid-play condition.
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local t = require("@tests/lib/t")

local PATH = "tests/runtime/live/paid-play.luau"

type FakeOpts = {
	isGames: boolean?,
	paidPlay: any?,
	playId: any?,
	contId: any?,
	snakePlayId: any?,
	hasArcadePaid: boolean?,
	hasTestRemote: boolean?,
	hasRemotes: boolean?,
	hasPickmanRemotes: boolean?,
	hasServerPickman: boolean?,
	walletModes: { [string]: string }?,
	receiptsAlreadyStarted: boolean?,
}

local function runCheck(opts: FakeOpts): (boolean, any)
	local src = fs.readFile(PATH)
	local attrs: { [string]: any } = {
		PaidPlay = if opts.paidPlay ~= nil then opts.paidPlay else "live",
		PlayProductId = if opts.playId ~= nil then opts.playId else 111111,
		ContinueProductId = if opts.contId ~= nil then opts.contId else 222222,
		SnakePlayProductId = if opts.snakePlayId ~= nil then opts.snakePlayId else 0,
		SnakeReviveProductId = 0,
		InvadersPlayProductId = 0,
		InvadersReviveProductId = 0,
		AsteroidsPlayProductId = 0,
		AsteroidsReviveProductId = 0,
	}
	local modes: { [string]: string } = opts.walletModes
		or {
			pickman = "live",
			snake = "closed",
			invaders = "closed",
			asteroids = "closed",
		}
	local receiptsMod = { __mod = "Receipts" }
	local walletMod = { __mod = "Wallet" }
	local testRemote = { ClassName = "RemoteEvent" }
	local arcadePaid = {
		FindFirstChild = function(_: any, name: string): any
			if name == "TestPurchase" and opts.hasTestRemote ~= false then
				return testRemote
			end
			return nil
		end,
	}
	local pickmanFolder = {
		FindFirstChild = function(_: any, name: string): any
			if name == "Remotes" and opts.hasPickmanRemotes ~= false then
				return {}
			end
			return nil
		end,
	}
	local serverGamesFolder = {
		FindFirstChild = function(_: any, name: string): any
			if name == "pickman" and opts.hasServerPickman ~= false then
				return {}
			end
			return nil
		end,
	}
	local services: { [string]: any } = {
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				return attrs[name]
			end,
			FindFirstChild = function(_: any, name: string): any
				if name == "Host" and opts.isGames == true then
					return {}
				end
				return nil
			end,
		},
		ReplicatedStorage = {
			FindFirstChild = function(_: any, name: string): any
				if name == "ArcadePaidPlay" and opts.hasArcadePaid ~= false then
					return arcadePaid
				elseif name == "Remotes" and opts.hasRemotes ~= false then
					return {}
				elseif name == "Pickman" then
					return pickmanFolder
				end
				return nil
			end,
		},
		ServerStorage = {
			FindFirstChild = function(_: any, name: string): any
				if name == "Arcade" then
					return {
						FindFirstChild = function(_: any, child: string): any
							if child == "Receipts" then
								return receiptsMod
							elseif child == "Wallet" then
								return walletMod
							end
							return nil
						end,
					}
				elseif name == "Games" then
					return serverGamesFolder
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
						return opts.receiptsAlreadyStarted == false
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

return t.spec("f0870 AC3 live runtime check", function(it)
	it(
		"returns PASS on live-wired Portal and Games servers and fails on any broken live paid-play condition",
		function()
			t.expect(fs.isFile(PATH)).toBe(true)

			-- Portal happy path
			local okPortal, resPortal = runCheck({})
			t.expect(okPortal).toBe(true)
			t.expect(resPortal).toBe("PASS")

			-- Games happy path (Host present, no ReplicatedStorage.Remotes, Receipts not booted yet)
			local okGames, resGames = runCheck({
				isGames = true,
				hasRemotes = false,
				hasArcadePaid = false,
				receiptsAlreadyStarted = false,
			})
			t.expect(okGames).toBe(true)
			t.expect(resGames).toBe("PASS")

			-- Broken conditions must fail
			local broken: { { name: string, opts: FakeOpts } } = {
				{ name = "test mode", opts = { paidPlay = "test" } },
				{ name = "zero play id", opts = { playId = 0 } },
				{ name = "equal product ids", opts = { playId = 55, contId = 55 } },
				{ name = "non-zero snake product id", opts = { snakePlayId = 999 } },
				{ name = "missing ArcadePaidPlay on Portal", opts = { hasArcadePaid = false } },
				{ name = "missing TestPurchase remote on Portal", opts = { hasTestRemote = false } },
				{ name = "missing Remotes on Portal", opts = { hasRemotes = false } },
				{
					name = "pickman Wallet not live",
					opts = {
						walletModes = {
							pickman = "test",
							snake = "closed",
							invaders = "closed",
							asteroids = "closed",
						},
					},
				},
				{
					name = "snake Wallet not closed",
					opts = {
						walletModes = {
							pickman = "live",
							snake = "test",
							invaders = "closed",
							asteroids = "closed",
						},
					},
				},
				{ name = "Receipts not started on Portal", opts = { receiptsAlreadyStarted = false } },
				{
					name = "missing Pickman.Remotes on Games",
					opts = { isGames = true, hasPickmanRemotes = false },
				},
				{
					name = "missing ServerStorage.Games.pickman on Games",
					opts = { isGames = true, hasServerPickman = false },
				},
			}
			for _, tc in broken do
				local ok = runCheck(tc.opts)
				t.expect(`{tc.name}: {ok}`).toBe(`{tc.name}: false`)
			end
		end
	)
end)
