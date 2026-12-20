--!strict
-- f0219 AC4: architecture.md lists Logic/RunEnd inside ## Features, and the concrete Endings coordinator
-- wires RunEnd + Submits + Ranks + Returns + Revives end-to-end for solo and two-player runs on a stub engine.
local HiscoreGames = require("@arcade/HiscoreGames")
local Hiscores = require("@arcade/Logic/Hiscores")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Places = require("@arcade/Places")
local Prices = require("@arcade/Prices")
local RunEnd = require("@logic/RunEnd")
local Travel = require("@arcade/Logic/Travel")
local fs = require("@lune/fs")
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

local function makeCoordWorld(): any
	local w: any = {
		clock = 0,
		now = 1792108800,
		players = {} :: { any },
		submits = {} :: { any },
		teleports = {} :: { { placeId: number, players: { any } } },
		boardOpens = {} :: { string },
		closeFns = {} :: { () -> () },
		sent = {} :: { { player: any, remote: string, args: { any } } },
		useResult = true :: boolean?,
	}
	local added = signal()
	local removing = signal()
	local heartbeat = signal()
	local initFailed = signal()
	w.removing = removing

	local rs = instance("ReplicatedStorage", "ReplicatedStorage")
	w.replicatedStorage = rs
	local function wrapRemote(r: any)
		r.FireClient = function(_: any, p: any, ...: any)
			table.insert(w.sent, { player = p, remote = r.Name, args = { ... } })
		end
		return r
	end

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
			return 0
		end,
		listen = function() end,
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

	local loaded: { [string]: any } = {}
	local modules: { [string]: any } = {
		["@game/ReplicatedStorage/Shared/Logic/RunEnd"] = RunEnd,
		["@game/ReplicatedStorage/Invaders/Logic/RunEnd"] = RunEnd,
		["@game/ReplicatedStorage/Arcade/Logic/Hiscores"] = Hiscores,
		["@game/ReplicatedStorage/Arcade/Logic/PaidPlay"] = PaidPlay,
		["@game/ReplicatedStorage/Arcade/Logic/Travel"] = Travel,
		["@game/ReplicatedStorage/Arcade/HiscoreGames"] = HiscoreGames,
		["@game/ReplicatedStorage/Arcade/Places"] = Places,
		["@game/ReplicatedStorage/Arcade/Prices"] = Prices,
		["@game/ServerStorage/Arcade/Boards"] = {
			open = function(prefix: string): any
				table.insert(w.boardOpens, prefix)
				return boardsHandle
			end,
		},
		["@game/ServerStorage/Arcade/Wallet"] = {
			USE_SECONDS = 6,
			mode = function(): string
				return "live"
			end,
			read = function(): any
				return { free = nil, plays = 0, revives = 1, receipts = {} }
			end,
			arrive = function(): (string, any)
				return "play", "free"
			end,
			useRevive = function(): boolean?
				return w.useResult
			end,
			refund = function(): boolean
				return true
			end,
		},
		["@game/ServerStorage/Arcade/Receipts"] = {
			start = function(): boolean
				return true
			end,
			ask = function(): boolean
				return false
			end,
		},
	}

	local env: { [string]: any } = nil :: any
	local function loadMod(name: string): any
		if loaded[name] == nil then
			loaded[name] = luau.load(serverSrc(name), { environment = env, debugName = name })()
		end
		return loaded[name]
	end

	env = {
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
						Heartbeat = heartbeat,
						IsStudio = function(): boolean
							return false
						end,
					}
				elseif svc == "ServerScriptService" then
					return {
						GetAttribute = function(_: any, k: string): any
							return if k == "PortalPlaceId" then 901 else nil
						end,
					}
				elseif svc == "TeleportService" then
					return {
						TeleportInitFailed = initFailed,
						TeleportAsync = function(_: any, placeId: number, list: { any })
							table.insert(w.teleports, { placeId = placeId, players = list })
						end,
					}
				end
				error(`unexpected service {svc}`, 0)
			end,
			BindToClose = function(_: any, fn: () -> ())
				table.insert(w.closeFns, fn)
			end,
		},
		Instance = {
			new = function(class: string): any
				local obj = instance(class)
				if class == "RemoteEvent" then
					wrapRemote(obj)
				end
				return obj
			end,
		},
		ipairs = ipairs,
		math = math,
		next = next,
		os = setmetatable({
			clock = function(): number
				return w.clock
			end,
			time = function(): number
				return w.now
			end,
		}, { __index = os }),
		pairs = pairs,
		pcall = pcall,
		rawget = rawget,
		rawset = rawset,
		require = function(spec: string): any
			local sibling = string.match(spec, "^%./(%w+)$")
			if sibling ~= nil then
				return loadMod(sibling)
			end
			local m = modules[spec]
			assert(m ~= nil, `unexpected require {spec}`)
			return m
		end,
		select = select,
		setmetatable = setmetatable,
		string = string,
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
			wait = function(dt: number): number
				w.clock += dt or 0.25
				return dt or 0.25
			end,
		},
		tonumber = tonumber,
		tostring = tostring,
		type = type,
		warn = function() end,
		xpcall = xpcall,
	}

	w.loadMod = loadMod
	w.makePlayer = function(userId: number, name: string): any
		local p: any = {
			UserId = userId,
			Name = name,
			DisplayName = name,
			Parent = playersSvc,
			Kick = function() end,
		}
		table.insert(w.players, p)
		return p
	end

	return w
end

return t.spec("f0219 wiring and docs", function(it)
	it("invaders/architecture.md documents Logic/RunEnd inside Features", function()
		local md = fs.readFile("architecture.md")
		local features = string.match(md, "## Features\n(.-)\n## ")
			or string.match(md, "## Features\n(.*)$")
			or ""
		t.expect(string.find(features, "Logic/RunEnd", 1, true) ~= nil).toBe(true)
	end)

	it("Endings has zero load-time side effects and drives solo revive, submit, and portal return", function()
		local w = makeCoordWorld()
		local Endings = w.loadMod("Endings")
		t.expect(#w.boardOpens).toBe(0)
		t.expect(#w.closeFns).toBe(0)

		local p = w.makePlayer(1, "solo")
		local revives = 0
		local retires = 0
		local admitCbs: { (any) -> () } = {}
		t.expect(Endings.start({
			mode = "solo",
			admitted = function()
				return true
			end,
			onAdmit = function(fn: any)
				table.insert(admitCbs, fn)
			end,
			revive = function()
				revives += 1
				return true
			end,
			retire = function()
				retires += 1
			end,
		})).toBe(true)
		t.expect(Endings.start({} :: any)).toBe(false)
		t.expect(#w.boardOpens >= 1).toBe(true)
		for _, prefix in w.boardOpens do
			t.expect(prefix).toBe(HiscoreGames.invaders.prefix)
		end
		t.expect(#w.closeFns).toBe(1)
		t.expect(#admitCbs >= 1).toBe(true)
		for _, fn in admitCbs do
			fn(p)
		end

		-- invasion game over -> revive -> lives game over -> decline -> submit -> ToPortal
		t.expect(Endings.enterGameOver(p, { score = 400, wave = 2, revives = 0, reason = "invasion" }))
			.toBe(true)
		local rem = w.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes")
		rem:WaitForChild("Revive").OnServerEvent.fire(p, "ask")
		t.expect(revives).toBe(1)
		t.expect(Endings.canReturn(p)).toBe(false)

		t.expect(Endings.enterGameOver(p, { score = 950, wave = 4, revives = 1, reason = "lives" }))
			.toBe(true)
		rem:WaitForChild("Revive").OnServerEvent.fire(p, "decline")
		Endings.step(p)
		t.expect(retires).toBe(0)
		t.expect(#w.submits).toBe(1)
		t.expect(w.submits[1].score).toBe(950)
		t.expect(w.submits[1].level).toBe(4)
		t.expect(w.submits[1].revives).toBe(1)
		t.expect(Endings.canReturn(p)).toBe(true)

		rem:WaitForChild("ToPortal").OnServerEvent.fire(p)
		t.expect(#w.teleports).toBe(1)
		t.expect(w.teleports[1].placeId).toBe(901)
	end)

	it("Endings retires two-player side on timeout, decline, and leave", function()
		local w = makeCoordWorld()
		local Endings = w.loadMod("Endings")
		local p1 = w.makePlayer(1, "p1")
		local p2 = w.makePlayer(2, "p2")
		local p3 = w.makePlayer(3, "p3")
		local retired: { any } = {}
		local admitCbs: { (any) -> () } = {}
		Endings.start({
			mode = "pair",
			admitted = function()
				return true
			end,
			onAdmit = function(fn: any)
				table.insert(admitCbs, fn)
			end,
			revive = function()
				return true
			end,
			retire = function(pl: any)
				table.insert(retired, pl)
			end,
		})
		for _, fn in admitCbs do
			fn(p1)
			fn(p2)
			fn(p3)
		end

		-- p1 expires
		Endings.enterGameOver(p1, { score = 100, wave = 1, revives = 0, reason = "lives" })
		for _ = 1, RunEnd.OFFER_TICKS do
			Endings.step(p1)
		end
		-- p2 declines
		Endings.enterGameOver(p2, { score = 200, wave = 2, revives = 0, reason = "invasion" })
		local rem = w.replicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes")
		rem:WaitForChild("Revive").OnServerEvent.fire(p2, "decline")
		Endings.step(p2)
		-- p3 leaves mid-wave
		w.removing.fire(p3)

		t.expect(retired).toEqual({ p1, p2, p3 })
		t.expect(#w.submits).toBe(2)
	end)
end)
