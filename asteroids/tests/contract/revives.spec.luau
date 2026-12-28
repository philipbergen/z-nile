--!strict
-- Contract spec for asteroids/src/server/Revives.luau (R0562 final-review-001 F1).
-- Verifies hold release on failed live onGranted/retry and distinct "busy" handling mid-write.
local Outcome = require("@logic/Outcome")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local t = require("@tests/lib/t")

local function makeSignal(): any
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				fn(...)
			end
		end,
	}
end

local function loadRevives(modeName: string)
	local reviveSig = makeSignal()
	local statusFires: { any } = {}
	local remotesChildren: { [string]: any } = {}
	local handlers: any = nil
	local reads = 0
	local asks = 0
	local useFn: (any, string) -> boolean? = function(_: any, _: string)
		return false
	end
	local delayed: { { seconds: number, fn: () -> () } } = {}

	local function makeRemote(name: string): any
		return {
			Name = name,
			Parent = nil,
			OnServerEvent = reviveSig,
			FireClient = function(_: any, player: any, mode: any, status: any)
				table.insert(statusFires, { player = player, mode = mode, status = status })
			end,
		}
	end

	local remotes = {
		Name = "Remotes",
		FindFirstChild = function(_: any, name: string): any
			return remotesChildren[name]
		end,
		WaitForChild = function(_: any, name: string): any
			return remotesChildren[name]
		end,
	}
	local asteroidsFolder = {
		Name = "Asteroids",
		FindFirstChild = function(_: any, name: string): any
			return if name == "Remotes" then remotes else nil
		end,
		WaitForChild = function(_: any, _name: string): any
			return remotes
		end,
	}
	local rs = {
		FindFirstChild = function(_: any, name: string): any
			return if name == "Asteroids" then asteroidsFolder else nil
		end,
		WaitForChild = function(_: any, _name: string): any
			return asteroidsFolder
		end,
	}

	local env = {
		game = {
			GetService = function(_: any, name: string): any
				assert(name == "ReplicatedStorage", name)
				return rs
			end,
		},
		Instance = {
			new = function(cls: string): any
				assert(cls == "RemoteEvent", cls)
				local r = makeRemote("")
				return setmetatable(r, {
					__newindex = function(self: any, k: string, v: any)
						rawset(self, k, v)
						if k == "Parent" and v == remotes and self.Name ~= "" then
							remotesChildren[self.Name] = self
						end
					end,
				})
			end,
		},
		task = {
			delay = function(seconds: number, fn: () -> ())
				table.insert(delayed, { seconds = seconds, fn = fn })
			end,
		},
		os = os,
		type = type,
		tostring = tostring,
		table = table,
		error = error,
		require = function(spec: string): any
			if spec == "@game/ReplicatedStorage/Arcade/Logic/PaidPlay" then
				return PaidPlay
			elseif spec == "@game/ServerStorage/Arcade/Receipts" then
				return {
					start = function(h: any)
						handlers = h
						return true
					end,
					ask = function()
						asks += 1
						return true
					end,
				}
			elseif spec == "@game/ServerStorage/Arcade/Wallet" then
				return {
					USE_SECONDS = 6,
					mode = function()
						return modeName
					end,
					read = function()
						reads += 1
						return { free = nil, plays = 0, revives = 0, receipts = {} }
					end,
					useRevive = function(p: any, name: string)
						return useFn(p, name)
					end,
					refund = function()
						return true
					end,
				}
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Outcome" then
				return Outcome
			end
			error(`unexpected require {spec}`)
		end,
	}

	local Revives = luau.load(fs.readFile("src/server/Revives.luau"), {
		debugName = "Revives.luau",
		environment = env :: any,
	})()
	return {
		Revives = Revives,
		reviveSig = reviveSig,
		statusFires = statusFires,
		handlers = function()
			return handlers
		end,
		reads = function()
			return reads
		end,
		asks = function()
			return asks
		end,
		setUseFn = function(fn: (any, string) -> boolean?)
			useFn = fn
		end,
		delayed = delayed,
	}
end

return t.spec("Revives contract (F1)", function(it)
	it("releases hold on failed live onGranted (empty and unknown retry) without stranding offer", function()
		local h = loadRevives("live")
		local o = Outcome.new(600)
		local p = { UserId = 1, Parent = {} }
		Outcome.onRunOver(o, 100, 1, 0)
		h.Revives.start({
			outcome = function()
				return o
			end,
			applyRevive = function()
				return true
			end,
		})

		-- live onGranted with useRevive returning false ("empty"): hold released and tell called
		h.setUseFn(function()
			return false
		end)
		local readsBefore = h.reads()
		h.handlers().granted(p, "asteroids", "revive")
		t.expect(o.held).toBe(false)
		t.expect(h.reads() > readsBefore).toBe(true)

		-- live onGranted with useRevive returning nil ("unknown"): hold released, retry scheduled;
		-- retry returning false ("empty") also releases hold and calls tell
		h.setUseFn(function()
			return nil
		end)
		h.handlers().granted(p, "asteroids", "revive")
		t.expect(o.held).toBe(false)
		t.expect(#h.delayed).toBe(1)
		local readsBeforeRetry = h.reads()
		h.setUseFn(function()
			return false
		end)
		h.delayed[1].fn()
		t.expect(o.held).toBe(false)
		t.expect(h.reads() > readsBeforeRetry).toBe(true)
	end)

	it(
		"returns busy on concurrent test onGranted and ask mid-write without dropping hold or opening ask",
		function()
			local h = loadRevives("test")
			local o = Outcome.new(600)
			local p = { UserId = 2, Parent = {} }
			Outcome.onRunOver(o, 200, 2, 0)
			h.Revives.start({
				outcome = function()
					return o
				end,
				applyRevive = function()
					return true
				end,
			})

			local reentered = false
			h.setUseFn(function()
				if not reentered then
					reentered = true
					-- concurrent granted while Wallet.useRevive is still in flight
					h.handlers().granted(p, "asteroids", "revive")
					-- hold MUST remain true during the in-flight write
					t.expect(o.held).toBe(true)
					-- concurrent ask must not open Receipts.ask
					h.reviveSig.fire(p, "ask")
					t.expect(h.asks()).toBe(0)
				end
				return true
			end)
			h.reviveSig.fire(p, "ask")
			t.expect(reentered).toBe(true)
			t.expect(h.asks()).toBe(0)
			t.expect(o.phase).toBe("playing")
		end
	)
end)
