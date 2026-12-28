--!strict
-- Regression specs for Revives (f0219 final-review-001 F1, F2, F3).
local HiscoreGames = require("@arcade/HiscoreGames")
local Hiscores = require("@arcade/Logic/Hiscores")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Places = require("@arcade/Places")
local Prices = require("@arcade/Prices")
local RunEnd = require("@logic/RunEnd")
local Travel = require("@arcade/Logic/Travel")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local revivesNode = built:GetService("ServerStorage").Games.invaders:FindFirstChild("Revives")
assert(revivesNode ~= nil, "missing ServerStorage.Games.invaders.Revives")
local revivesSrc: string = (revivesNode :: any).Source

type Signal = { Connect: (any, (...any) -> ()) -> (), fire: (...any) -> () }
local function signal(): Signal
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				if not ok then
					error(debug.traceback(co, tostring(err)), 0)
				end
			end
		end,
	}
end

local function makeInstance(class: string, name: string?): any
	local children: { any } = {}
	local self: any = {
		ClassName = class,
		Name = name or class,
		children = children,
		OnServerEvent = signal(),
		FindFirstChild = function(tbl: any, target: string): any
			for _, c in tbl.children do
				if c.Name == target then
					return c
				end
			end
			return nil
		end,
	}
	setmetatable(self, {
		__newindex = function(tbl: any, key: string, value: any)
			if key == "Parent" and value ~= nil and value.children ~= nil then
				table.insert(value.children, tbl)
			end
			rawset(tbl, key, value)
		end,
	})
	return self
end

local function makeWorld(opts: { [string]: any }?): any
	local o: { [string]: any } = opts or {}
	local w: any = {
		now = 1792108800,
		sent = {} :: { { player: any, remote: string, args: { any } } },
		kicks = {} :: { { player: any, msg: string } },
		prompts = 0,
		refunds = 0,
		heldUse = {} :: { thread },
		holdUse = o.holdUse == true,
		arriveVerdict = o.arriveVerdict or "play",
		arriveStart = o.arriveStart,
		walletRecord = o.walletRecord,
		walletMode = o.walletMode or "live",
	}
	local rs = makeInstance("ReplicatedStorage", "ReplicatedStorage")
	local initFailed = signal()
	local removing = signal()
	w.rs = rs
	w.initFailed = initFailed
	w.removing = removing
	local playersSvc = { PlayerRemoving = removing }

	local modules: { [string]: any } = {
		["@game/ReplicatedStorage/Arcade/Logic/PaidPlay"] = PaidPlay,
		["@game/ReplicatedStorage/Arcade/Places"] = Places,
		["@game/ReplicatedStorage/Arcade/Prices"] = Prices,
		["@game/ReplicatedStorage/Arcade/Logic/Hiscores"] = Hiscores,
		["@game/ReplicatedStorage/Arcade/Logic/Travel"] = Travel,
		["@game/ReplicatedStorage/Arcade/HiscoreGames"] = HiscoreGames,
		["@game/ReplicatedStorage/Invaders/Logic/RunEnd"] = RunEnd,
		["@game/ServerStorage/Arcade/Wallet"] = {
			USE_SECONDS = 6,
			mode = function(): string
				return w.walletMode
			end,
			read = function(): any
				return w.walletRecord
			end,
			arrive = function(): (string, any)
				return w.arriveVerdict, w.arriveStart
			end,
			useRevive = function(): boolean?
				if w.holdUse then
					table.insert(w.heldUse, coroutine.running())
					return coroutine.yield()
				end
				return false
			end,
			refund = function(): boolean
				w.refunds += 1
				return true
			end,
		},
		["@game/ServerStorage/Arcade/Receipts"] = {
			start = function(): boolean
				return true
			end,
			ask = function(): boolean
				w.prompts += 1
				return true
			end,
		},
	}

	local env: { [string]: any } = {
		assert = assert,
		coroutine = coroutine,
		error = error,
		game = {
			GetService = function(_: any, svc: string): any
				if svc == "Players" then
					return playersSvc
				elseif svc == "ReplicatedStorage" then
					return rs
				elseif svc == "RunService" then
					return {
						IsStudio = function(): boolean
							return false
						end,
					}
				elseif svc == "ServerScriptService" then
					return {
						GetAttribute = function(_: any, k: string): any
							return if k == "PortalPlaceId" then 555 else nil
						end,
					}
				elseif svc == "TeleportService" then
					return {
						TeleportInitFailed = initFailed,
						TeleportAsync = function() end,
					}
				end
				error(`unexpected service {svc}`, 0)
			end,
		},
		Instance = {
			new = function(class: string): any
				local obj = makeInstance(class)
				if class == "RemoteEvent" then
					obj.FireClient = function(_: any, p: any, ...: any)
						table.insert(w.sent, { player = p, remote = obj.Name, args = { ... } })
					end
				end
				return obj
			end,
		},
		math = math,
		os = setmetatable({
			time = function(): number
				return w.now
			end,
		}, { __index = os }),
		pcall = pcall,
		rawget = rawget,
		rawset = rawset,
		require = function(spec: string): any
			local m = modules[spec]
			assert(m ~= nil, `unexpected require {spec}`)
			return m
		end,
		setmetatable = setmetatable,
		table = table,
		task = {
			spawn = function(fn: any, ...: any)
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				if not ok then
					error(debug.traceback(co, tostring(err)), 0)
				end
			end,
			delay = function() end,
		},
		tostring = tostring,
		type = type,
	}

	w.Revives = luau.load(revivesSrc, { environment = env, debugName = "Revives" })()
	w.makePlayer = function(id: number): any
		return {
			UserId = id,
			Name = `p{id}`,
			Parent = playersSvc,
			Kick = function(self: any, msg: string)
				table.insert(w.kicks, { player = self, msg = msg })
			end,
		}
	end
	w.releaseUse = function(val: boolean?)
		local co = table.remove(w.heldUse, 1)
		assert(co ~= nil, "no held useRevive")
		local ok, err = coroutine.resume(co, val)
		if not ok then
			error(debug.traceback(co, tostring(err)), 0)
		end
	end
	return w
end

return t.spec("Revives final-review regressions", function(it)
	it(
		"F1: refunds used==true and skips Receipts.ask on used==false when offer expires during yield",
		function()
			local w1 = makeWorld({ holdUse = true })
			local p1 = w1.makePlayer(1)
			local s1 = RunEnd.new("solo", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(s1, { score = 100, wave = 1, revives = 0, reason = "lives" })
			local revived = 0
			w1.Revives.start({
				state = function()
					return s1
				end,
				admitted = function()
					return true
				end,
				revive = function()
					revived += 1
					return true
				end,
				retire = function() end,
				submit = function() end,
				release = function() end,
			})
			local rev1 = w1.rs:FindFirstChild("Invaders"):FindFirstChild("Remotes"):FindFirstChild("Revive")
			rev1.OnServerEvent.fire(p1, "ask")
			s1.phase = "over"
			w1.releaseUse(true)
			t.expect(revived).toBe(0)
			t.expect(w1.refunds).toBe(1)

			local w2 = makeWorld({ holdUse = true })
			local p2 = w2.makePlayer(2)
			local s2 = RunEnd.new("solo", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(s2, { score = 100, wave = 1, revives = 0, reason = "lives" })
			w2.Revives.start({
				state = function()
					return s2
				end,
				admitted = function()
					return true
				end,
				revive = function()
					return true
				end,
				retire = function() end,
				submit = function() end,
				release = function() end,
			})
			local rev2 = w2.rs:FindFirstChild("Invaders"):FindFirstChild("Remotes"):FindFirstChild("Revive")
			rev2.OnServerEvent.fire(p2, "ask")
			s2.phase = "over"
			w2.releaseUse(false)
			t.expect(w2.prompts).toBe(0)
		end
	)

	it("F2: kicks only sentBack players on TeleportInitFailed", function()
		local w = makeWorld({ arriveVerdict = "back", arriveStart = nil })
		local refused = w.makePlayer(10)
		local admitted = w.makePlayer(11)
		local sRef = RunEnd.new("solo")
		local sAdm = RunEnd.new("solo", RunEnd.OFFER_TICKS)
		local arrive = w.Revives.start({
			state = function(p: any)
				return if p == refused then sRef else sAdm
			end,
			admitted = function()
				return true
			end,
			revive = function()
				return true
			end,
			retire = function() end,
			submit = function() end,
			release = function() end,
		})
		arrive(refused)
		w.initFailed.fire(admitted)
		t.expect(#w.kicks).toBe(0)
		w.initFailed.fire(refused)
		t.expect(#w.kicks).toBe(1)
		t.expect(w.kicks[1].player).toBe(refused)
		t.expect(w.kicks[1].msg).toBe(w.Revives.BACK_MESSAGE)
	end)

	it(
		"F3: projects PaidPlay.status without receipts and falls back to tellMode when Wallet.read is nil",
		function()
			local w1 = makeWorld({
				arriveVerdict = "play",
				arriveStart = "free",
				walletRecord = { free = nil, plays = 1, revives = 2, receipts = { "secret-receipt-1" } },
			})
			local p1 = w1.makePlayer(20)
			local s1 = RunEnd.new("solo")
			local arrive1 = w1.Revives.start({
				state = function()
					return s1
				end,
				admitted = function()
					return true
				end,
				revive = function()
					return true
				end,
				retire = function() end,
				submit = function() end,
				release = function() end,
			})
			arrive1(p1)
			local pay1 = nil
			for _, m in w1.sent do
				if m.remote == "PayStatus" then
					pay1 = m
				end
			end
			t.expect(pay1 ~= nil).toBe(true)
			t.expect((pay1 :: any).args[2].revives).toBe(2)
			t.expect((pay1 :: any).args[2].receipts).toBe(nil)

			local w2 = makeWorld({ arriveVerdict = "play", arriveStart = "free", walletRecord = nil })
			local p2 = w2.makePlayer(21)
			local s2 = RunEnd.new("solo")
			local arrive2 = w2.Revives.start({
				state = function()
					return s2
				end,
				admitted = function()
					return true
				end,
				revive = function()
					return true
				end,
				retire = function() end,
				submit = function() end,
				release = function() end,
			})
			arrive2(p2)
			local pay2 = nil
			for _, m in w2.sent do
				if m.remote == "PayStatus" then
					pay2 = m
				end
			end
			t.expect(pay2 ~= nil).toBe(true)
			t.expect((pay2 :: any).args).toEqual({ "live", nil } :: { any })
		end
	)
end)
