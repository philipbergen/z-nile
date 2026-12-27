--!strict
-- f0223 AC4: Revives server adapter under title "asteroids" with Wallet/Receipts stubs. Covers ask & hold (V1),
-- applyRevive or refund (V2), decline during write with no purchase screen (V3), Receipts.ask fallback (V4),
-- close-before-receipt & granted in test and live modes (V5), and tellMode / leaving (V6).
local Outcome = require("@logic/Outcome")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()

local function sourceAt(path: { string }): string
	local node: any = gamePlace
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	assert(node ~= nil, `no {table.concat(path, ".")}`)
	return node.Source
end

type Signal = { Connect: (any, (...any) -> ()) -> (), fire: (...any) -> () }
local function signal(): Signal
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
	local reviveSig = signal()
	local statusFires: { any } = {}
	local remotesChildren: { [string]: any } = {}
	local handlers: any = nil
	local reads = 0
	local refunds = 0
	local asks = 0
	local useCalls = 0
	local askReturns = true
	local readRecord: PaidPlay.Record? = { free = nil, plays = 0, revives = 0, receipts = {} }
	local useFn: (any, string) -> boolean? = function(_: any, _: string): boolean?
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
		WaitForChild = function(_: any, name: string): any
			assert(name == "Remotes", `expected Remotes under Asteroids, got {name}`)
			return remotes
		end,
	}

	local ReplicatedStorage = {
		FindFirstChild = function(_: any, name: string): any
			return if name == "Asteroids" then asteroidsFolder else nil
		end,
		WaitForChild = function(_: any, name: string): any
			assert(name == "Asteroids", `expected Asteroids folder, got {name}`)
			return asteroidsFolder
		end,
	}

	local fakeInstance = {
		new = function(className: string): any
			if className == "Folder" then
				return remotes
			elseif className == "RemoteEvent" then
				local r = makeRemote("")
				return setmetatable(r, {
					__newindex = function(self: any, k: string, v: any)
						rawset(self, k, v)
						if k == "Parent" and v == remotes and self.Name ~= "" then
							remotesChildren[self.Name] = self
						end
					end,
				})
			end
			error(`unexpected Instance.new({className})`, 2)
		end,
	}

	local fakeWallet = {
		USE_SECONDS = 6,
		mode = function(name: string): string
			assert(name == "asteroids", `expected title asteroids, got {name}`)
			return modeName
		end,
		read = function(_: any, name: string): PaidPlay.Record?
			assert(name == "asteroids", `expected title asteroids, got {name}`)
			reads += 1
			return readRecord
		end,
		useRevive = function(player: any, name: string): boolean?
			assert(name == "asteroids", `expected title asteroids, got {name}`)
			useCalls += 1
			return useFn(player, name)
		end,
		refund = function(_: any, name: string, kind: string): boolean
			assert(name == "asteroids" and kind == "revive", `bad refund {name}/{kind}`)
			refunds += 1
			return true
		end,
	}

	local fakeReceipts = {
		start = function(h: any): boolean
			handlers = h
			return true
		end,
		ask = function(_: any, name: string, kind: string): boolean
			assert(name == "asteroids" and kind == "revive", `bad ask {name}/{kind}`)
			asks += 1
			return askReturns
		end,
	}

	local fakeGame = {
		GetService = function(_: any, name: string): any
			if name == "ReplicatedStorage" then
				return ReplicatedStorage
			end
			error(`unexpected service {name}`, 2)
		end,
	}

	local fakeTask = {
		delay = function(seconds: number, fn: () -> ())
			table.insert(delayed, { seconds = seconds, fn = fn })
		end,
	}

	local env = {
		game = fakeGame,
		Instance = fakeInstance,
		task = fakeTask,
		os = os,
		type = type,
		tostring = tostring,
		table = table,
		error = error,
		require = function(spec: string): any
			if spec == "@game/ReplicatedStorage/Arcade/Logic/PaidPlay" then
				return PaidPlay
			elseif spec == "@game/ServerStorage/Arcade/Receipts" then
				return fakeReceipts
			elseif spec == "@game/ServerStorage/Arcade/Wallet" then
				return fakeWallet
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Outcome" then
				return Outcome
			end
			error(`unexpected require {spec}`, 2)
		end,
	}

	local src = sourceAt({ "ServerStorage", "Games", "asteroids", "Revives" })
	local chunk = luau.load(src, { debugName = "Revives", environment = env :: any })
	local Revives = chunk()
	assert(handlers == nil, "Revives must not call Receipts.start at load time")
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
		refunds = function()
			return refunds
		end,
		asks = function()
			return asks
		end,
		useCalls = function()
			return useCalls
		end,
		setUseFn = function(fn: (any, string) -> boolean?)
			useFn = fn
		end,
		setAskReturns = function(v: boolean)
			askReturns = v
		end,
		setReadRecord = function(r: PaidPlay.Record?)
			readRecord = r
		end,
		delayed = delayed,
	}
end

return t.spec("f0223 revives", function(it)
	it("uses a held revive, calls applyRevive and onRevived, and tells PayStatus (V1, V2)", function()
		local h = loadRevives("live")
		local o = Outcome.new()
		local p = { UserId = 1, Parent = {} }
		local applied, notified = 0, 0
		local ctrl = h.Revives.start({
			outcome = function()
				return o
			end,
			applyRevive = function()
				applied += 1
				return true
			end,
			onRevived = function()
				notified += 1
			end,
		})
		ctrl.allowOffer(p)
		t.expect(o.offerTicks).toBe(Outcome.OFFER_TICKS)
		Outcome.onRunOver(o, 500, 2, 0)
		h.setUseFn(function()
			return true
		end)
		h.reviveSig.fire(p, "ask")
		t.expect(applied).toBe(1)
		t.expect(notified).toBe(1)
		t.expect(o.phase).toBe("playing")
		t.expect(o.revives).toBe(1)
		t.expect(h.refunds()).toBe(0)
		t.expect(h.asks()).toBe(0)
		t.expect(#h.statusFires).toBe(1)
	end)

	it("refunds when applyRevive returns false or player declined during write (V2, V3)", function()
		local h = loadRevives("live")
		local o = Outcome.new(600)
		local p = { UserId = 2, Parent = {} }
		Outcome.onRunOver(o, 500, 2, 0)
		h.Revives.start({
			outcome = function()
				return o
			end,
			applyRevive = function()
				return false
			end,
		})
		h.setUseFn(function()
			return true
		end)
		h.reviveSig.fire(p, "ask")
		t.expect(h.refunds()).toBe(1)
		t.expect(o.phase).toBe("offer")
		t.expect(o.held).toBe(false)

		-- Decline arriving while Wallet.useRevive runs: refund, decline, and no purchase screen
		local h2 = loadRevives("live")
		local o2 = Outcome.new(600)
		local p2 = { UserId = 3, Parent = {} }
		Outcome.onRunOver(o2, 500, 2, 0)
		local applied2 = 0
		h2.Revives.start({
			outcome = function()
				return o2
			end,
			applyRevive = function()
				applied2 += 1
				return true
			end,
		})
		h2.setUseFn(function()
			h2.reviveSig.fire(p2, "decline")
			return true
		end)
		h2.reviveSig.fire(p2, "ask")
		t.expect(applied2).toBe(0)
		t.expect(h2.refunds()).toBe(1)
		t.expect(h2.asks()).toBe(0)
		t.expect(o2.timer).toBe(1)
		t.expect(o2.held).toBe(false)
	end)

	it("opens Receipts.ask when no revive is held and holds the countdown (V4)", function()
		local h = loadRevives("live")
		local o = Outcome.new(600)
		local p = { UserId = 4, Parent = {} }
		Outcome.onRunOver(o, 100, 1, 0)
		h.Revives.start({
			outcome = function()
				return o
			end,
			applyRevive = function()
				return true
			end,
		})
		h.setUseFn(function()
			return false
		end)
		h.reviveSig.fire(p, "ask")
		t.expect(h.asks()).toBe(1)
		t.expect(o.held).toBe(true)
		t.expect(h.reads()).toBe(1)

		-- Closed title opens nothing and holds nothing
		local h2 = loadRevives("closed")
		local o2 = Outcome.new(600)
		local p2 = { UserId = 5, Parent = {} }
		Outcome.onRunOver(o2, 100, 1, 0)
		h2.Revives.start({
			outcome = function()
				return o2
			end,
			applyRevive = function()
				return true
			end,
		})
		h2.setAskReturns(false)
		h2.reviveSig.fire(p2, "ask")
		t.expect(h2.asks()).toBe(1)
		t.expect(o2.held).toBe(false)
	end)

	it("handles close-before-receipt, late grants, test release, and live retry (V5)", function()
		local h = loadRevives("live")
		local o = Outcome.new(600)
		local p = { UserId = 6, Parent = {} }
		Outcome.onRunOver(o, 900, 3, 0)
		h.Revives.start({
			outcome = function()
				return o
			end,
			applyRevive = function()
				return true
			end,
		})
		local cb = h.handlers()
		-- Unrelated title/kind ignored
		cb.closed(p, "pickman", "revive", true)
		t.expect(o.waiting).toBe(0)
		-- Asteroids close bought=true starts receipt wait
		cb.closed(p, "asteroids", "revive", true)
		t.expect(o.waiting).toBe(Outcome.RECEIPT_WAIT_TICKS)
		t.expect(o.held).toBe(true)
		-- Close bought=false releases hold
		cb.closed(p, "asteroids", "revive", false)
		t.expect(o.waiting).toBe(0)
		t.expect(o.held).toBe(false)

		-- Live grant returning unknown schedules one retry after USE_SECONDS
		h.setUseFn(function()
			return nil
		end)
		cb.granted(p, "asteroids", "revive")
		t.expect(#h.delayed).toBe(1)
		t.expect(h.delayed[1].seconds).toBe(6)
		h.setUseFn(function()
			return true
		end)
		h.delayed[1].fn()
		t.expect(o.phase).toBe("playing")

		-- Grant outside offer leaves credit in wallet (no useRevive call)
		local callsBefore = h.useCalls()
		cb.granted(p, "asteroids", "revive")
		t.expect(h.useCalls()).toBe(callsBefore)

		-- Test mode releases hold at once when grant does not revive
		local ht = loadRevives("test")
		local ot = Outcome.new(600)
		local pt = { UserId = 7, Parent = {} }
		Outcome.onRunOver(ot, 900, 3, 0)
		Outcome.awaitReceipt(ot)
		ht.Revives.start({
			outcome = function()
				return ot
			end,
			applyRevive = function()
				return true
			end,
		})
		ht.setUseFn(function()
			return false
		end)
		ht.handlers().granted(pt, "asteroids", "revive")
		t.expect(ot.held).toBe(false)
		t.expect(ot.waiting).toBe(0)
	end)

	it("tellMode sends mode and nil without reading the store (V6)", function()
		local h = loadRevives("live")
		local p = { UserId = 8, Parent = {} }
		local ctrl = h.Revives.start({
			outcome = function()
				return nil
			end,
			applyRevive = function()
				return false
			end,
		})
		ctrl.tellMode(p)
		t.expect(h.reads()).toBe(0)
		t.expect(#h.statusFires).toBe(1)
		t.expect(h.statusFires[1].mode).toBe("live")
		t.expect(h.statusFires[1].status).toBe(nil)

		-- tell skips firing when read returns nil
		h.setReadRecord(nil)
		ctrl.tell(p)
		t.expect(h.reads()).toBe(1)
		t.expect(#h.statusFires).toBe(1)
		ctrl.leaving(p)
	end)

	it("gates Revive remote, Receipts callbacks, and tells on admitted (V7)", function()
		local h = loadRevives("live")
		local o = Outcome.new(600)
		local outsider = { UserId = 99, Parent = {} }
		local applied = 0
		Outcome.onRunOver(o, 400, 2, 0)
		local ctrl = h.Revives.start({
			outcome = function()
				return o
			end,
			applyRevive = function()
				applied += 1
				return true
			end,
			admitted = function()
				return false
			end,
		})
		h.setUseFn(function()
			return true
		end)
		h.reviveSig.fire(outsider, "ask")
		h.reviveSig.fire(outsider, "decline")
		h.handlers().closed(outsider, "asteroids", "revive", true)
		h.handlers().granted(outsider, "asteroids", "revive")
		ctrl.tell(outsider)
		ctrl.tellMode(outsider)
		t.expect(applied).toBe(0)
		t.expect(h.useCalls()).toBe(0)
		t.expect(h.reads()).toBe(0)
		t.expect(h.asks()).toBe(0)
		t.expect(#h.statusFires).toBe(0)
		t.expect(o.phase).toBe("offer")
		t.expect(o.waiting).toBe(0)
		t.expect(o.held).toBe(false)
	end)
end)
