--!strict
-- f0219 AC3 (server): Revives, Submits, Ranks, and Returns executed from their real source on a yielding stub engine.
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

local function findPath(root: any, path: { string }): any
	local node: any = root
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	return node
end

-- Supports both post-f0550 shared-place layout (ServerStorage.Games.invaders) and standalone scaffold
-- (ServerScriptService.Server), matching whatever f0218 mounts in default.project.json.
local function serverSrc(name: string): string
	local node = findPath((built :: any):GetService("ServerStorage"), { "Games", "invaders", name })
		or findPath((built :: any):GetService("ServerScriptService"), { "Server", name })
	assert(
		node ~= nil,
		`no server module {name} under ServerStorage.Games.invaders or ServerScriptService.Server`
	)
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
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				if not ok then
					error(debug.traceback(co, tostring(err)), 0)
				end
			end
		end,
	}
end

local function instance(class: string, name: string?): any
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
		WaitForChild = function(tbl: any, target: string): any
			local found = tbl:FindFirstChild(target)
			assert(found ~= nil, `WaitForChild missing {target}`)
			return found
		end,
	}
	setmetatable(self, {
		__newindex = function(tbl: any, key: string, value: any)
			if key == "Parent" then
				local prev = rawget(tbl, "Parent")
				if prev ~= nil and prev.children ~= nil then
					local idx = table.find(prev.children, tbl)
					if idx ~= nil then
						table.remove(prev.children, idx)
					end
				end
				if value ~= nil and value.children ~= nil then
					table.insert(value.children, tbl)
				end
			end
			rawset(tbl, key, value)
		end,
	})
	return self
end

local function resume(co: thread, ...: any)
	local ok, err = coroutine.resume(co, ...)
	if not ok then
		error(debug.traceback(co, tostring(err)), 0)
	end
end

local function makeWorld(opts: { [string]: any }?): any
	local o: { [string]: any } = opts or {}
	local w: any = {
		clock = 0,
		now = 1792108800,
		attrs = if o.attrs ~= nil then table.clone(o.attrs) else { PortalPlaceId = 555 },
		players = {} :: { any },
		sent = {} :: { { player: any, remote: string, args: { any } } },
		teleports = {} :: { { placeId: number, players: { any } } },
		kicks = {} :: { { player: any, msg: string } },
		prompts = {} :: { { player: any, name: string, kind: string } },
		refunds = {} :: { { player: any, name: string, kind: string } },
		submits = {} :: { any },
		boardOpens = {} :: { string },
		boardPending = 0,
		boardListener = nil :: any,
		closeFns = {} :: { () -> () },
		delayed = {} :: { { due: number, fn: () -> () } },
		joinDataReads = 0,
		walletReads = 0,
		useCalls = 0,
		receiptHandlers = {} :: { any },
		walletMode = o.walletMode or "live",
		walletStatus = o.walletStatus,
		arriveVerdict = o.arriveVerdict or "play",
		arriveStart = o.arriveStart,
		useResult = o.useResult,
		askResult = if o.askResult ~= nil then o.askResult else true,
		teleportFail = o.teleportFail == true,
		holdArrive = o.holdArrive == true,
		holdUse = o.holdUse == true,
		heldArrive = {} :: { thread },
		heldUse = {} :: { thread },
		isStudio = o.isStudio,
		hasIsStudio = o.hasIsStudio ~= false,
	}

	local added = signal()
	local removing = signal()
	local heartbeat = signal()
	local initFailed = signal()
	w.added, w.removing, w.heartbeat, w.initFailed = added, removing, heartbeat, initFailed

	local rs = instance("ReplicatedStorage", "ReplicatedStorage")
	w.replicatedStorage = rs

	local function wrapRemote(r: any)
		r.FireClient = function(_: any, p: any, ...: any)
			table.insert(w.sent, { player = p, remote = r.Name, args = { ... } })
		end
		return r
	end

	local origNew = instance
	local envInstance = {
		new = function(class: string): any
			local obj = origNew(class)
			if class == "RemoteEvent" then
				wrapRemote(obj)
			end
			return obj
		end,
	}

	local function getRemote(folder: any, name: string): any
		local r = folder:FindFirstChild(name)
		if r == nil then
			r = wrapRemote(origNew("RemoteEvent", name))
			r.Parent = folder
		end
		return r
	end
	w.getRemote = getRemote

	local boardsHandle = {
		submit = function(
			userId: string,
			name: string,
			score: number,
			level: number,
			revives: number,
			run: number
		)
			table.insert(w.submits, {
				userId = userId,
				name = name,
				score = score,
				level = level,
				revives = revives,
				run = run,
			})
		end,
		pending = function(): number
			return w.boardPending
		end,
		listen = function(fn: any)
			w.boardListener = fn
		end,
	}

	local walletMod = {
		USE_SECONDS = 6,
		mode = function(_: string): string
			return w.walletMode
		end,
		read = function(_: any, _: string): any
			w.walletReads += 1
			return w.walletStatus
		end,
		arrive = function(_: any, _: string): (string, any)
			if w.holdArrive then
				table.insert(w.heldArrive, coroutine.running())
				return coroutine.yield()
			end
			return w.arriveVerdict, w.arriveStart
		end,
		useRevive = function(_: any, _: string): boolean?
			w.useCalls += 1
			if w.holdUse then
				table.insert(w.heldUse, coroutine.running())
				return coroutine.yield()
			end
			return w.useResult
		end,
		refund = function(player: any, name: string, kind: string): boolean
			table.insert(w.refunds, { player = player, name = name, kind = kind })
			return true
		end,
	}

	local receiptsMod = {
		start = function(h: any): boolean
			table.insert(w.receiptHandlers, h)
			return #w.receiptHandlers == 1
		end,
		ask = function(player: any, name: string, kind: string): boolean
			table.insert(w.prompts, { player = player, name = name, kind = kind })
			return w.askResult
		end,
	}

	local boardsMod = {
		open = function(prefix: string): any
			table.insert(w.boardOpens, prefix)
			return boardsHandle
		end,
	}

	local playersSvc = {
		PlayerAdded = added,
		PlayerRemoving = removing,
		GetPlayers = function(): { any }
			return table.clone(w.players)
		end,
		GetPlayerByUserId = function(_: any, uid: number): any
			for _, p in w.players do
				if p.UserId == uid then
					return p
				end
			end
			return nil
		end,
	}

	local runSvc: any = { Heartbeat = heartbeat }
	if w.hasIsStudio then
		runSvc.IsStudio = function(): boolean
			if w.isStudio == "error" then
				error("IsStudio boom", 0)
			end
			return w.isStudio == true
		end
	end

	local sss = {
		GetAttribute = function(_: any, k: string): any
			return w.attrs[k]
		end,
	}

	local teleportSvc = {
		TeleportInitFailed = initFailed,
		TeleportAsync = function(_: any, placeId: number, list: { any })
			table.insert(w.teleports, { placeId = placeId, players = list })
			if w.teleportFail then
				error("teleport failed", 0)
			end
		end,
	}

	local gameObj = {
		GetService = function(_: any, svc: string): any
			if svc == "Players" then
				return playersSvc
			elseif svc == "ReplicatedStorage" then
				return rs
			elseif svc == "RunService" then
				return runSvc
			elseif svc == "ServerScriptService" then
				return sss
			elseif svc == "TeleportService" then
				return teleportSvc
			end
			error(`unexpected service {svc}`, 0)
		end,
		BindToClose = function(_: any, fn: () -> ())
			table.insert(w.closeFns, fn)
		end,
	}

	local taskLib = {
		spawn = function(fn: any, ...: any)
			local co = coroutine.create(fn)
			resume(co, ...)
		end,
		delay = function(sec: number, fn: any, ...: any)
			local args = table.pack(...)
			table.insert(w.delayed, {
				due = w.clock + sec,
				fn = function()
					fn(table.unpack(args, 1, args.n))
				end,
			})
		end,
		wait = function(sec: number): number
			local dt = sec or 0.25
			w.clock += dt
			return dt
		end,
	}

	local osLib = setmetatable({
		clock = function(): number
			return w.clock
		end,
		time = function(): number
			return w.now
		end,
	}, { __index = os })

	local modules: { [string]: any } = {
		["@game/ReplicatedStorage/Shared/Logic/RunEnd"] = RunEnd,
		["@game/ReplicatedStorage/Arcade/Logic/Hiscores"] = Hiscores,
		["@game/ReplicatedStorage/Arcade/Logic/PaidPlay"] = PaidPlay,
		["@game/ReplicatedStorage/Arcade/Logic/Travel"] = Travel,
		["@game/ReplicatedStorage/Arcade/HiscoreGames"] = HiscoreGames,
		["@game/ReplicatedStorage/Arcade/Places"] = Places,
		["@game/ReplicatedStorage/Arcade/Prices"] = Prices,
		["@game/ServerStorage/Arcade/Boards"] = boardsMod,
		["@game/ServerStorage/Arcade/Wallet"] = walletMod,
		["@game/ServerStorage/Arcade/Receipts"] = receiptsMod,
	}
	-- post-f0550 shared-place Logic path
	modules["@game/ReplicatedStorage/Invaders/Logic/RunEnd"] = RunEnd

	local env: { [string]: any } = {
		assert = assert,
		coroutine = coroutine,
		error = error,
		game = gameObj,
		Instance = envInstance,
		ipairs = ipairs,
		math = math,
		next = next,
		os = osLib,
		pairs = pairs,
		pcall = pcall,
		rawget = rawget,
		rawset = rawset,
		require = function(spec: string): any
			local m = modules[spec]
			assert(m ~= nil, `unexpected require {spec}`)
			return m
		end,
		select = select,
		setmetatable = setmetatable,
		string = string,
		table = table,
		task = taskLib,
		tonumber = tonumber,
		tostring = tostring,
		type = type,
		warn = function() end,
		xpcall = xpcall,
	}

	w.loadServer = function(name: string): any
		local code = serverSrc(name)
		return luau.load(code, { environment = env, debugName = name })()
	end

	w.makePlayer = function(userId: number, name: string, display: string?): any
		local p: any = {
			UserId = userId,
			Name = name,
			DisplayName = display or name,
			Parent = playersSvc,
			GetJoinData = function(): any
				w.joinDataReads += 1
				return { TeleportData = { fake = true } }
			end,
			Kick = function(self: any, msg: string)
				table.insert(w.kicks, { player = self, msg = msg })
			end,
		}
		table.insert(w.players, p)
		return p
	end

	w.advance = function(sec: number)
		w.clock += sec
		local run = {}
		local keep = {}
		for _, d in w.delayed do
			if d.due <= w.clock then
				table.insert(run, d)
			else
				table.insert(keep, d)
			end
		end
		w.delayed = keep
		for _, d in run do
			d.fn()
		end
	end

	w.releaseArrive = function(verdict: string, start: any)
		local co = table.remove(w.heldArrive, 1)
		assert(co ~= nil, "no held arrive")
		resume(co, verdict, start)
	end

	w.releaseUse = function(result: boolean?)
		local co = table.remove(w.heldUse, 1)
		assert(co ~= nil, "no held useRevive")
		resume(co, result)
	end

	w.messages = function(remoteName: string): { any }
		local out = {}
		for _, m in w.sent do
			if m.remote == remoteName then
				table.insert(out, m)
			end
		end
		return out
	end

	return w
end

return t.spec("f0219 server adapters", function(it)
	it(
		"Submits and Ranks have zero load-time side effects, exact argument order, and fast/held BindToClose",
		function()
			local w = makeWorld()
			local Submits = w.loadServer("Submits")
			local Ranks = w.loadServer("Ranks")
			t.expect(#w.boardOpens).toBe(0)
			t.expect(#w.closeFns).toBe(0)

			t.expect(Submits.start()).toBe(true)
			t.expect(Submits.start()).toBe(false)
			t.expect(w.boardOpens).toEqual({ HiscoreGames.invaders.prefix })
			t.expect(#w.closeFns).toBe(1)

			-- fast exit when nothing is pending
			local tFast = w.clock
			w.closeFns[1]()
			t.expect(w.clock).toBe(tFast)

			local p = w.makePlayer(42, "pilot_42", "  Ace*Pilot  ")
			Submits.ready(p)
			t.expect(Submits.pending()).toBe(1)
			-- waits when Submits.pending() > 0 even with boardPending == 0
			local tRun = w.clock
			w.closeFns[1]()
			t.expect(w.clock - tRun >= Hiscores.CLOSE_WAIT).toBe(true)

			Submits.dispatch(p, {
				{ kind = "Submit", run = 1, score = 1200, wave = 4, revives = 2, reason = "invasion" },
			})
			t.expect(Submits.pending()).toBe(0)
			t.expect(#w.submits).toBe(1)
			t.expect(w.submits[1].userId).toBe("42")
			t.expect(w.submits[1].name).toBe(Hiscores.cleanName("  Ace*Pilot  "))
			t.expect(w.submits[1].score).toBe(1200)
			t.expect(w.submits[1].level).toBe(4)
			t.expect(w.submits[1].revives).toBe(2)
			t.expect(w.submits[1].run).toBe(1)

			-- mid-wave leave releases cleanly
			local p2 = w.makePlayer(99, "leaver", "Leaver")
			Submits.ready(p2)
			t.expect(Submits.pending()).toBe(1)
			Submits.release(p2)
			Submits.release(p2)
			t.expect(Submits.pending()).toBe(0)

			-- waits when boardPending > 0
			w.boardPending = 1
			local tBoard = w.clock
			w.closeFns[1]()
			t.expect(w.clock - tBoard >= Hiscores.CLOSE_WAIT).toBe(true)

			-- Ranks fires only for present players
			t.expect(Ranks.start()).toBe(true)
			t.expect(Ranks.start()).toBe(false)
			w.boardListener("42", 1, 3, nil)
			local gone = w.makePlayer(77, "gone", "Gone")
			gone.Parent = nil
			w.boardListener("77", 1, 1, nil)
			local rankMsgs = w.messages("Rank")
			t.expect(#rankMsgs).toBe(1)
			t.expect(rankMsgs[1].player).toBe(p)
			t.expect(rankMsgs[1].args).toEqual({ 1, 3, nil } :: { any })
			local inv = w.replicatedStorage:FindFirstChild("Invaders")
			t.expect(inv ~= nil and inv:FindFirstChild("Remotes") ~= nil).toBe(true)
		end
	)

	it(
		"Revives handles arrival, start==nil without Wallet.read, Studio pcall, and pre-arrival deaths",
		function()
			-- 1. Authorized arrival with start ~= nil sends mode + status
			local w = makeWorld({
				walletMode = "live",
				walletStatus = { free = nil, plays = 1, revives = 2, receipts = {} },
				arriveVerdict = "play",
				arriveStart = "free",
			})
			local Revives = w.loadServer("Revives")
			local p = w.makePlayer(1, "p1", "P1")
			local s = RunEnd.new("solo")
			Revives.start({
				state = function()
					return s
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
			})(p)
			t.expect(s.offerTicks).toBe(RunEnd.OFFER_TICKS)
			t.expect(s.arrival).toBe("allowed")
			t.expect(w.joinDataReads).toBe(0)
			local pay = w.messages("PayStatus")
			t.expect(#pay).toBe(1)
			t.expect(pay[1].args[1]).toBe("live")
			t.expect(pay[1].args[2] ~= nil).toBe(true)

			-- 2. Authorized arrival with start == nil fires PayStatus(mode, nil) with zero Wallet.read calls
			local wn = makeWorld({ walletMode = "live", arriveVerdict = "play", arriveStart = nil })
			local RN = wn.loadServer("Revives")
			local pn = wn.makePlayer(5, "p5", "P5")
			local sn = RunEnd.new("solo")
			RN.start({
				state = function()
					return sn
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
			})(pn)
			t.expect(wn.walletReads).toBe(0)
			local payN = wn.messages("PayStatus")
			t.expect(#payN).toBe(1)
			t.expect(payN[1].args).toEqual({ "live", nil } :: { any })

			-- 3. Yielding arrive with pre-arrival death -> play opens offer and syncs View
			local wp = makeWorld({ holdArrive = true, walletMode = "live", arriveStart = "free" })
			local RP = wp.loadServer("Revives")
			local pp = wp.makePlayer(6, "p6", "P6")
			local sp = RunEnd.new("pair")
			RP.start({
				state = function()
					return sp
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
			})(pp)
			RunEnd.enterGameOver(sp, { score = 150, wave = 2, revives = 0, reason = "lives" })
			t.expect(sp.waitingArrival).toBe(true)
			wp.releaseArrive("play", "free")
			t.expect(sp.waitingArrival).toBe(false)
			t.expect(sp.phase).toBe("offer")
			t.expect(sp.timer).toBe(RunEnd.OFFER_TICKS)
			t.expect(#wp.messages("ReviveState") >= 1).toBe(true)

			-- 4. Yielding arrive with pre-arrival death -> back refuses without Submit, retires, releases, teleports
			local wb = makeWorld({ holdArrive = true, attrs = { PortalPlaceId = 777 } })
			local RB = wb.loadServer("Revives")
			local pb = wb.makePlayer(7, "p7", "P7")
			local sb = RunEnd.new("pair")
			local bSub, bRet, bRel = 0, 0, 0
			RB.start({
				state = function()
					return sb
				end,
				admitted = function()
					return true
				end,
				revive = function()
					return false
				end,
				retire = function()
					bRet += 1
				end,
				submit = function(_, ev)
					for _, e in ev do
						if e.kind == "Submit" then
							bSub += 1
						end
					end
				end,
				release = function()
					bRel += 1
				end,
			})(pb)
			RunEnd.enterGameOver(sb, { score = 90, wave = 1, revives = 0, reason = "lives" })
			wb.releaseArrive("back", nil)
			t.expect(sb.refused).toBe(true)
			t.expect(bSub).toBe(0)
			t.expect(bRet).toBe(1)
			t.expect(bRel).toBe(1)
			t.expect(#wb.teleports).toBe(1)
			t.expect(wb.teleports[1].placeId).toBe(777)
			wb.advance(RB.BACK_SECONDS)
			t.expect(#wb.kicks).toBe(1)

			-- 5. Player leaving during yielding arrive -> late "back" triggers no duplicate release, teleport, or kick
			local wl = makeWorld({ holdArrive = true, attrs = { PortalPlaceId = 777 } })
			local RL = wl.loadServer("Revives")
			local pl = wl.makePlayer(8, "p8", "P8")
			local sl = RunEnd.new("pair")
			local lRel = 0
			RL.start({
				state = function()
					return sl
				end,
				admitted = function()
					return true
				end,
				revive = function()
					return false
				end,
				retire = function() end,
				submit = function() end,
				release = function()
					lRel += 1
				end,
			})(pl)
			pl.Parent = nil
			wl.removing.fire(pl)
			t.expect(lRel).toBe(1)
			wl.releaseArrive("back", nil)
			t.expect(lRel).toBe(1)
			t.expect(#wl.teleports).toBe(0)
			t.expect(#wl.kicks).toBe(0)

			-- 6. Studio playtest (twice within the hour) stays in place with failing teleport; erroring IsStudio kicks
			for _ = 1, 2 do
				local ws = makeWorld({ arriveVerdict = "back", isStudio = true, teleportFail = true })
				local RS = ws.loadServer("Revives")
				local ps = ws.makePlayer(3, "dev", "Dev")
				local ss = RunEnd.new("solo")
				RS.start({
					state = function()
						return ss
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
				})(ps)
				t.expect(ss.refused).toBe(false)
				t.expect(ss.offerTicks).toBe(RunEnd.OFFER_TICKS)
				t.expect(#ws.kicks).toBe(0)
			end

			local we = makeWorld({ arriveVerdict = "back", isStudio = "error", attrs = {} })
			local RE = we.loadServer("Revives")
			local pe = we.makePlayer(4, "p4", "P4")
			local se = RunEnd.new("solo")
			RE.start({
				state = function()
					return se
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
			})(pe)
			t.expect(se.refused).toBe(true)
			t.expect(#we.kicks).toBe(1)
		end
	)

	it(
		"Revives guards closed mode, busy flight, d0412 on false/nil, leave refund, and Receipts callbacks",
		function()
			-- 1. Closed mode: Receipts.ask returns false -> must NOT leave s.held == true
			local wc = makeWorld({ walletMode = "closed", useResult = false, askResult = false })
			local RC = wc.loadServer("Revives")
			local pc = wc.makePlayer(10, "c", "C")
			local sc = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(sc, { score = 100, wave = 1, revives = 0, reason = "lives" })
			RC.start({
				state = function()
					return sc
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
			wc.getRemote(wc.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes"), "Revive").OnServerEvent
				.fire(pc, "ask")
			t.expect(#wc.prompts).toBe(1)
			t.expect(sc.held).toBe(false)

			-- 2. Busy flight + d0412 on false
			local wd = makeWorld({ holdUse = true })
			local RD = wd.loadServer("Revives")
			local pd = wd.makePlayer(11, "d", "D")
			local sd = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(sd, { score = 200, wave = 2, revives = 0, reason = "invasion" })
			RD.start({
				state = function()
					return sd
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
			local revRemote =
				wd.getRemote(wd.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes"), "Revive")
			revRemote.OnServerEvent.fire(pd, "ask")
			-- second ask and concurrent granted are rejected while in flight
			revRemote.OnServerEvent.fire(pd, "ask")
			wd.receiptHandlers[1].granted(pd, "invaders", "revive")
			t.expect(wd.useCalls).toBe(1)
			revRemote.OnServerEvent.fire(pd, "decline")
			wd.releaseUse(false)
			t.expect(#wd.prompts).toBe(0)
			t.expect(sd.timer).toBe(1)
			t.expect(sd.held).toBe(false)

			-- 3. d0412 on nil
			local wn = makeWorld({ holdUse = true })
			local RN = wn.loadServer("Revives")
			local pn = wn.makePlayer(14, "n", "N")
			local sn = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(sn, { score = 210, wave = 2, revives = 0, reason = "lives" })
			RN.start({
				state = function()
					return sn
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
			local revN =
				wn.getRemote(wn.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes"), "Revive")
			revN.OnServerEvent.fire(pn, "ask")
			revN.OnServerEvent.fire(pn, "decline")
			wn.releaseUse(nil)
			t.expect(#wn.prompts).toBe(0)
			t.expect(sn.timer).toBe(1)

			-- 4. Refund on concurrent decline and on concurrent PlayerRemoving when useRevive returned true
			local wr = makeWorld({ holdUse = true })
			local RR = wr.loadServer("Revives")
			local pr = wr.makePlayer(12, "r", "R")
			local sr = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(sr, { score = 300, wave = 2, revives = 0, reason = "lives" })
			RR.start({
				state = function()
					return sr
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
			local revR =
				wr.getRemote(wr.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes"), "Revive")
			revR.OnServerEvent.fire(pr, "ask")
			revR.OnServerEvent.fire(pr, "decline")
			wr.releaseUse(true)
			t.expect(#wr.refunds).toBe(1)
			t.expect(sr.timer).toBe(1)

			local wl = makeWorld({ holdUse = true })
			local RL = wl.loadServer("Revives")
			local pl = wl.makePlayer(15, "l", "L")
			local sl = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(sl, { score = 310, wave = 2, revives = 0, reason = "lives" })
			local revivedOnLeave = 0
			RL.start({
				state = function()
					return sl
				end,
				admitted = function()
					return true
				end,
				revive = function()
					revivedOnLeave += 1
					return true
				end,
				retire = function() end,
				submit = function() end,
				release = function() end,
			})
			wl.getRemote(wl.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes"), "Revive").OnServerEvent
				.fire(pl, "ask")
			pl.Parent = nil
			wl.removing.fire(pl)
			wl.releaseUse(true)
			t.expect(#wl.refunds).toBe(1)
			t.expect(revivedOnLeave).toBe(0)

			-- 5. Live granted returning "unknown" preserves waiting + retries once; closed(false) and test granted release hold
			local wg = makeWorld({ walletMode = "live", useResult = nil })
			local RG = wg.loadServer("Revives")
			local pg = wg.makePlayer(13, "g", "G")
			local sg = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(sg, { score = 400, wave = 3, revives = 0, reason = "lives" })
			RG.start({
				state = function()
					return sg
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
			local rh = wg.receiptHandlers[1]
			rh.closed(pg, "invaders", "revive", true)
			t.expect(sg.held).toBe(true)
			t.expect(sg.waiting).toBe(RunEnd.RECEIPT_WAIT_TICKS)
			rh.granted(pg, "invaders", "revive")
			t.expect(sg.held).toBe(true)
			t.expect(sg.waiting).toBe(RunEnd.RECEIPT_WAIT_TICKS)
			rh.closed(pg, "invaders", "revive", false)
			t.expect(sg.held).toBe(false)
			t.expect(sg.waiting).toBe(0)
			wg.useResult = true
			wg.advance(6)
			t.expect(sg.phase).toBe("playing")

			local wt = makeWorld({ walletMode = "test", useResult = false })
			local RT = wt.loadServer("Revives")
			local pt = wt.makePlayer(16, "t", "T")
			local st = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(st, { score = 410, wave = 3, revives = 0, reason = "lives" })
			RunEnd.hold(st, true)
			RT.start({
				state = function()
					return st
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
			wt.receiptHandlers[1].granted(pt, "invaders", "revive")
			t.expect(st.held).toBe(false)
		end
	)

	it(
		"Revives guards unadmitted players, no-ops leave without state, orders leave submit->retire->release, and caches sync",
		function()
			local w = makeWorld({ walletMode = "test", useResult = true })
			local R = w.loadServer("Revives")
			local p = w.makePlayer(20, "u", "U")
			local noState = w.makePlayer(21, "ns", "NS")
			local s = RunEnd.new("pair", RunEnd.OFFER_TICKS)
			RunEnd.enterGameOver(s, { score = 500, wave = 3, revives = 1, reason = "invasion" })
			local isAdmitted = false
			local order: { string } = {}
			R.start({
				state = function(pl)
					return if pl == p then s else nil
				end,
				admitted = function()
					return isAdmitted
				end,
				revive = function()
					return true
				end,
				retire = function()
					table.insert(order, "retire")
				end,
				submit = function(_, events)
					if #events > 0 then
						table.insert(order, "submit")
					end
				end,
				release = function()
					table.insert(order, "release")
				end,
			})
			-- unadmitted ignored on Revive remote and Receipts callbacks
			local wRem = w.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes")
			w.getRemote(wRem, "Revive").OnServerEvent.fire(p, "ask")
			w.receiptHandlers[1].closed(p, "invaders", "revive", true)
			w.receiptHandlers[1].granted(p, "invaders", "revive")
			t.expect(s.phase).toBe("offer")
			t.expect(s.held).toBe(false)
			t.expect(s.waiting).toBe(0)

			-- leaving with nil state does nothing
			w.removing.fire(noState)
			t.expect(#order).toBe(0)

			-- sync caches unchanged view
			isAdmitted = true
			R.sync(p)
			R.sync(p)
			t.expect(#w.messages("ReviveState")).toBe(1)

			-- leave dispatches submit -> retire -> release
			w.removing.fire(p)
			t.expect(order).toEqual({ "submit", "retire", "release" })
		end
	)

	it("Returns enforces isOver, admitted, PortalPlaceId==nil, cool-down recovery, and onAdmit", function()
		-- 1. Published PortalPlaceId
		local w = makeWorld({ attrs = { PortalPlaceId = 888 } })
		local Returns = w.loadServer("Returns")
		local p = w.makePlayer(30, "ret", "Ret")
		local guest = w.makePlayer(31, "guest", "Guest")
		local over = false
		local admitFn: ((any) -> ())? = nil
		Returns.start(function(pl: any)
			return (pl == p or pl == guest) and over
		end, function(pl: any): boolean
			return pl == p
		end, function(fn: any)
			admitFn = fn
		end)
		t.expect(admitFn ~= nil).toBe(true)
		local runAdmit = admitFn :: any
		runAdmit(p)
		local st = w.messages("PortalStatus")
		t.expect(#st).toBe(1)
		t.expect(st[1].player).toBe(p)
		t.expect(st[1].args).toEqual({ "idle", true } :: { any })

		-- unadmitted guest gets nothing on heartbeat, TeleportInitFailed, or ToPortal even if over
		over = true
		local pRem = w.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes")
		local toPortal = w.getRemote(pRem, "ToPortal")
		toPortal.OnServerEvent.fire(guest, 999999)
		w.clock += 2
		w.heartbeat.fire()
		w.initFailed.fire(guest)
		t.expect(#w.teleports).toBe(0)
		t.expect(#w.messages("PortalStatus")).toBe(1)

		-- ToPortal ignored while not over
		over = false
		toPortal.OnServerEvent.fire(p, 999999)
		t.expect(#w.teleports).toBe(0)

		-- ToPortal teleports strictly to PortalPlaceId once over
		over = true
		toPortal.OnServerEvent.fire(p, 999999)
		t.expect(#w.teleports).toBe(1)
		t.expect(w.teleports[1].placeId).toBe(888)
		local last = w.messages("PortalStatus")
		t.expect(last[#last].args).toEqual({ "going", true } :: { any })

		-- TeleportInitFailed -> cooling -> Heartbeat after coolSeconds -> idle
		w.initFailed.fire(p)
		last = w.messages("PortalStatus")
		t.expect(last[#last].args).toEqual({ "cooling", true } :: { any })
		w.clock += Travel.DEFAULT.coolSeconds + 1
		w.heartbeat.fire()
		last = w.messages("PortalStatus")
		t.expect(last[#last].args).toEqual({ "idle", true } :: { any })
		t.expect(w.joinDataReads).toBe(0)

		-- 2. Missing PortalPlaceId sends ("idle", false) and never calls TeleportAsync
		local w0 = makeWorld({ attrs = {} })
		local R0 = w0.loadServer("Returns")
		local p0 = w0.makePlayer(32, "nop", "NoP")
		R0.start(function()
			return true
		end)
		local st0 = w0.messages("PortalStatus")
		t.expect(#st0).toBe(1)
		t.expect(st0[1].args).toEqual({ "idle", false } :: { any })
		local rem0 = w0.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes")
		w0.getRemote(rem0, "ToPortal").OnServerEvent.fire(p0)
		t.expect(#w0.teleports).toBe(0)
	end)
end)
