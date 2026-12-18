--!strict
-- f0169 AC3: the live runtime check (tests/runtime/live/paid-play.luau) returns "PASS" on a properly wired live
-- server and fails when PaidPlay is not "live", product ids are missing/equal, remotes are missing, or
-- ProcessReceipt (Receipts.start) was not installed.
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local t = require("@tests/lib/t")

local PATH = "tests/runtime/live/paid-play.luau"

type FakeOpts = {
	paidPlay: any?,
	playId: any?,
	contId: any?,
	hasArcadePaid: boolean?,
	hasTestRemote: boolean?,
	hasRemotes: boolean?,
	walletMode: string?,
	receiptsAlreadyStarted: boolean?,
}

local function runCheck(opts: FakeOpts): (boolean, any)
	local src = fs.readFile(PATH)
	local attrs: { [string]: any } = {
		PaidPlay = if opts.paidPlay ~= nil then opts.paidPlay else "live",
		PlayProductId = if opts.playId ~= nil then opts.playId else 111111,
		ContinueProductId = if opts.contId ~= nil then opts.contId else 222222,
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
	local services: { [string]: any } = {
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				return attrs[name]
			end,
		},
		ReplicatedStorage = {
			FindFirstChild = function(_: any, name: string): any
				if name == "ArcadePaidPlay" and opts.hasArcadePaid ~= false then
					return arcadePaid
				elseif name == "Remotes" and opts.hasRemotes ~= false then
					return {}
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
		require = function(mod: any): any
			if mod == receiptsMod then
				return {
					start = function(): boolean
						return opts.receiptsAlreadyStarted == false
					end,
				}
			elseif mod == walletMod then
				return {
					mode = function(_title: string): string
						return opts.walletMode or "live"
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

return t.spec("f0169 live runtime check", function(it)
	it(
		"returns PASS when PaidPlay is live, product ids are valid and distinct, remotes exist, and Receipts is installed",
		function()
			t.expect(fs.isFile(PATH)).toBe(true)
			local ok, res = runCheck({})
			t.expect(ok).toBe(true)
			t.expect(res).toBe("PASS")
		end
	)

	it(
		"fails when PaidPlay is test, product ids are bad/equal, remotes are missing, or Receipts was not installed",
		function()
			local cases: { { name: string, opts: FakeOpts } } = {
				{ name = "test mode", opts = { paidPlay = "test" } },
				{ name = "zero play id", opts = { playId = 0 } },
				{ name = "equal product ids", opts = { playId = 55, contId = 55 } },
				{ name = "missing ArcadePaidPlay", opts = { hasArcadePaid = false } },
				{ name = "missing TestPurchase remote", opts = { hasTestRemote = false } },
				{ name = "missing Remotes", opts = { hasRemotes = false } },
				{ name = "Wallet not live", opts = { walletMode = "test" } },
				{ name = "Receipts not started", opts = { receiptsAlreadyStarted = false } },
			}
			for _, c in cases do
				local ok = runCheck(c.opts)
				t.expect(ok).toBe(false)
			end
		end
	)
end)
