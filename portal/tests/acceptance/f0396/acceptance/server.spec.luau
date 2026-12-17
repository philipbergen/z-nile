--!strict
-- Narrowed by c0561: MemoryStore hash-map stand-in, GamesPlaceId/GamesHosted in IDS, destination helper via Games.LIST.
-- f0396 AC2: Server adapters PickmanBests and Plays run from real source on stub servers.
-- PickmanBests reads stored best on join into PickmanBest attribute, writes validated choices via UpdateAsync with a
-- bounded wait, and degrades gracefully when DataStores fail. Plays forwards the client's level to PickmanBests.choose
-- before Pickman teleports (immediate and post-purchase), never for other games, and puts nothing in TeleportData.
local Games = require("@shared/Games")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local StartLevel = require("@logic/StartLevel")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local server = (built :: any):GetService("ServerScriptService"):FindFirstChild("Server")
local BESTS_SOURCE = server:FindFirstChild("PickmanBests").Source
local PLAYS_SOURCE = server:FindFirstChild("Plays").Source

local NOW = 1000000
local IDS = {
	PortalPlaceId = 100,
	PickmanPlaceId = 101,
	SnakePlaceId = 102,
	InvadersPlaceId = 103,
	AsteroidsPlaceId = 104,
	GamesPlaceId = 200,
	GamesHosted = "pickman,snake,invaders,asteroids",
}

-- c0561: the place a title's play goes to is the entry's own place when Games.LIST names one (before f0550), and
-- the shared game place GamesPlaceId when it names none (f0550); never the one where the other is due
local function destination(name: string): number
	for _, e in Games.LIST do
		if e.name == name then
			local own = (e :: any).place
			local id = if own ~= nil then (IDS :: any)[own .. "PlaceId"] else IDS.GamesPlaceId
			assert(type(id) == "number", `no expected place id for {name}`)
			return id
		end
	end
	error(`no Games entry {name}`)
end

local function standin(): any
	local s: any
	s = setmetatable({}, {
		__index = function(): any
			return s
		end,
		__call = function(): any
			return nil
		end,
	})
	return s
end

local function bestsWorld(opts: { storeFails: boolean?, getFails: boolean?, updateFails: boolean? }?): any
	local cfg: { storeFails: boolean?, getFails: boolean?, updateFails: boolean? } = opts or {}
	local w: any = {
		clock = 0,
		errors = {},
		timers = {},
		players = {},
		data = {},
		storeNames = {},
		gets = {},
		updates = {},
		holdUpdate = false,
		heldCos = {},
	}
	local function spawn(fn: any, ...: any)
		local co = if type(fn) == "thread" then fn else coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end
	local function signal(): any
		local fns: { (...any) -> () } = {}
		return {
			Connect = function(_: any, fn: (...any) -> ()): any
				table.insert(fns, fn)
				return { Disconnect = function() end }
			end,
			fire = function(...: any)
				for _, fn in table.clone(fns) do
					spawn(fn, ...)
				end
			end,
			count = function(): number
				return #fns
			end,
		}
	end
	local function later(seconds: number, fn: (...any) -> (), ...: any)
		table.insert(w.timers, { at = w.clock + (seconds or 0), fn = fn, args = table.pack(...) })
	end
	function w.advance(dt: number)
		local target = w.clock + dt
		while true do
			local best, at = nil, math.huge
			for i, timer in w.timers do
				if timer.at <= target and timer.at < at then
					best, at = i, timer.at
				end
			end
			if best == nil then
				break
			end
			local timer = table.remove(w.timers, best)
			w.clock = timer.at
			spawn(timer.fn, table.unpack(timer.args, 1, timer.args.n))
		end
		w.clock = target
	end

	local store: any = {
		GetAsync = function(_: any, key: string): any
			table.insert(w.gets, key)
			if cfg.getFails then
				error("datastore get failed")
			end
			return w.data[key]
		end,
		UpdateAsync = function(_: any, key: string, fn: (any) -> any): any
			table.insert(w.updates, key)
			if w.holdUpdate then
				table.insert(w.heldCos, coroutine.running())
				coroutine.yield()
			end
			if cfg.updateFails then
				error("datastore update failed")
			end
			local value = fn(w.data[key])
			if value ~= nil then
				w.data[key] = value
			end
			return value
		end,
	}
	local playersService: any = { PlayerAdded = signal(), PlayerRemoving = signal() }
	playersService.GetPlayers = function(): { any }
		local out = {}
		for _, p in w.players do
			if p.Parent ~= nil then
				table.insert(out, p)
			end
		end
		return out
	end
	local services: { [string]: any } = {
		DataStoreService = {
			GetDataStore = function(_: any, name: string): any
				table.insert(w.storeNames, name)
				if cfg.storeFails then
					error("datastore unavailable")
				end
				return store
			end,
		},
		Players = playersService,
	}
	local env: { [string]: any } = {
		game = {
			GetService = function(_: any, name: string): any
				return services[name] or standin()
			end,
		},
		task = {
			spawn = spawn,
			defer = spawn,
			delay = later,
			wait = function(seconds: number?): number
				local co = coroutine.running()
				later(seconds or 0, function()
					spawn(co, seconds or 0)
				end)
				return coroutine.yield()
			end,
		},
		require = function(spec: string): any
			local logic = string.match(spec, "^@game/ReplicatedStorage/Shared/Logic/(%w+)$")
			if logic then
				return (require :: any)("@logic/" .. logic)
			end
			return standin()
		end,
	}
	w.PickmanBests = luau.load(BESTS_SOURCE, { debugName = "PickmanBests", environment = env })()
	w.playersService = playersService

	function w.player(id: number): any
		local attrs: { [string]: any } = {}
		local p: any = {
			UserId = id,
			Parent = playersService,
			attrs = attrs,
			SetAttribute = function(_: any, k: string, v: any)
				attrs[k] = v
			end,
			GetAttribute = function(_: any, k: string): any
				return attrs[k]
			end,
		}
		table.insert(w.players, p)
		return p
	end
	function w.join(id: number): any
		local p = w.player(id)
		playersService.PlayerAdded.fire(p)
		return p
	end
	function w.releaseUpdates()
		w.holdUpdate = false
		local cos = w.heldCos
		w.heldCos = {}
		for _, co in cos do
			spawn(co)
		end
	end
	return w
end

local function playsWorld(): any
	local w: any = {
		clock = 0,
		errors = {},
		timers = {},
		players = {},
		reads = {},
		teleports = {},
		choices = {},
		holdChoose = false,
		heldChoose = {},
		order = {},
	}
	local function spawn(fn: any, ...: any)
		local co = if type(fn) == "thread" then fn else coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end
	local function signal(): any
		local fns: { (...any) -> () } = {}
		return {
			Connect = function(_: any, fn: (...any) -> ()): any
				table.insert(fns, fn)
				return { Disconnect = function() end }
			end,
			fire = function(...: any)
				for _, fn in table.clone(fns) do
					spawn(fn, ...)
				end
			end,
		}
	end
	local function later(seconds: number, fn: (...any) -> (), ...: any)
		table.insert(w.timers, { at = w.clock + (seconds or 0), fn = fn, args = table.pack(...) })
	end
	local remote: any =
		{ OnServerEvent = signal(), FireClient = function() end, FireAllClients = function() end }
	local remotes: any = {
		WaitForChild = function(_: any, name: string): any
			assert(name == "Play", name)
			return remote
		end,
	}
	local playersService: any = { PlayerAdded = signal(), PlayerRemoving = signal() }
	playersService.GetPlayerByUserId = function(_: any, id: number): any
		for _, p in w.players do
			if p.Parent ~= nil and p.UserId == id then
				return p
			end
		end
		return nil
	end
	local teleport: any = { TeleportInitFailed = signal() }
	teleport.TeleportAsync = function(_: any, placeId: number, players: { any }, options: any)
		table.insert(w.order, "teleport")
		table.insert(w.teleports, { place = placeId, players = table.clone(players), options = options })
		return standin()
	end
	local services: { [string]: any } = {
		Players = playersService,
		ReplicatedStorage = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Remotes", name)
				return remotes
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				return (IDS :: any)[name]
			end,
		},
		TeleportService = teleport,
		MemoryStoreService = {
			GetHashMap = function(): any
				local data = {}
				return {
					UpdateAsync = function(_: any, key: string, fn: (any) -> any): any
						data[key] = fn(data[key])
						return data[key]
					end,
					SetAsync = function(_: any, key: string, value: any)
						data[key] = value
					end,
					GetAsync = function(_: any, key: string): any
						return data[key]
					end,
				}
			end,
		},
		HttpService = {
			GenerateGUID = function(): string
				return "g-1"
			end,
		},
		RunService = { Heartbeat = signal() },
	}
	local wallet: any = standin()
	wallet.read = function(player: any, name: string): (any, any)
		table.insert(w.reads, { player = player, name = name, co = coroutine.running(), done = false })
		return coroutine.yield()
	end
	wallet.mode = function(): string
		return "live"
	end
	local receipts: any = standin()
	receipts.start = function(handlers: any): boolean
		w.handlers = handlers
		return true
	end
	receipts.ask = function(): boolean
		return true
	end
	local pickmanBests: any = {
		choose = function(player: any, requested: any)
			table.insert(w.order, "choose")
			table.insert(w.choices, { player = player, requested = requested })
			if w.holdChoose then
				table.insert(w.heldChoose, coroutine.running())
				coroutine.yield()
			end
		end,
	}
	local env: { [string]: any } = {
		game = {
			GetService = function(_: any, name: string): any
				return services[name] or standin()
			end,
		},
		Instance = {
			new = function(class: string): any
				local obj: any = { ClassName = class, teleportDataSet = false }
				obj.SetTeleportData = function(_: any, data: any)
					obj.teleportDataSet = true
					obj._data = data
				end
				return obj
			end,
		},
		task = {
			spawn = spawn,
			defer = spawn,
			delay = later,
			wait = function(seconds: number?): number
				local co = coroutine.running()
				later(seconds or 0, function()
					spawn(co, seconds or 0)
				end)
				return coroutine.yield()
			end,
		},
		os = {
			time = function(): number
				return NOW
			end,
			clock = function(): number
				return w.clock
			end,
		},
		require = function(spec: string): any
			local logic = string.match(spec, "^@game/ReplicatedStorage/Shared/Logic/(%w+)$")
			if logic then
				return (require :: any)("@logic/" .. logic)
			end
			local shared = string.match(spec, "^@game/ReplicatedStorage/Shared/(%w+)$")
			if shared then
				return (require :: any)("@shared/" .. shared)
			end
			local arcadeLogic = string.match(spec, "^@game/ReplicatedStorage/Arcade/Logic/(%w+)$")
			if arcadeLogic then
				return (require :: any)("@arcade/Logic/" .. arcadeLogic)
			end
			local arcade = string.match(spec, "^@game/ReplicatedStorage/Arcade/(%w+)$")
			if arcade then
				return (require :: any)("@arcade/" .. arcade)
			end
			if spec == "@game/ServerStorage/Arcade/Wallet" then
				return wallet
			elseif spec == "@game/ServerStorage/Arcade/Receipts" then
				return receipts
			elseif spec == "./PickmanBests" then
				return pickmanBests
			end
			return standin()
		end,
	}
	local Plays = luau.load(PLAYS_SOURCE, { debugName = "Plays", environment = env })()
	spawn(function()
		Plays.start()
	end)
	function w.join(id: number): any
		local p: any = { Name = `p{id}`, UserId = id, Parent = playersService }
		table.insert(w.players, p)
		playersService.PlayerAdded.fire(p)
		return p
	end
	function w.leave(p: any)
		p.Parent = nil
		playersService.PlayerRemoving.fire(p)
	end
	function w.press(p: any, ...: any)
		remote.OnServerEvent.fire(p, ...)
	end
	function w.answer(p: any, name: string, record: any)
		for _, r in w.reads do
			if r.player == p and r.name == name and not r.done then
				r.done = true
				spawn(r.co, record, nil)
				return
			end
		end
		error(`no read waiting for {name}`)
	end
	function w.grant(p: any, name: string)
		spawn(w.handlers.granted, p, name, "play")
	end
	function w.releaseChoose()
		w.holdChoose = false
		local cos = w.heldChoose
		w.heldChoose = {}
		for _, co in cos do
			spawn(co)
		end
	end
	return w
end

local FREE = PaidPlay.record(nil)
local NONE = PaidPlay.record({ free = NOW - 60, plays = 0, continues = 0, receipts = {} })

return t.spec("f0396 server", function(it)
	it("reads stored best on join and sets PickmanBest attribute", function()
		local w = bestsWorld()
		w.data["7"] = { best = 6 }
		w.PickmanBests.start()
		local p = w.join(7)
		t.expect(w.storeNames).toEqual({ "PickmanBest" })
		t.expect(p.attrs.PickmanBest).toBe(6)
		local fresh = w.join(8)
		t.expect(fresh.attrs.PickmanBest).toBe(1)
		t.expect(#w.errors).toBe(0)
	end)

	it("start is idempotent and degrades gracefully when DataStore is unavailable", function()
		local w = bestsWorld({ storeFails = true })
		w.PickmanBests.start()
		w.PickmanBests.start()
		t.expect(w.playersService.PlayerAdded.count()).toBe(1)
		local p = w.join(9)
		t.expect(p.attrs.PickmanBest).toBe(nil)
		w.PickmanBests.choose(p, 3)
		t.expect(#w.errors).toBe(0)
	end)

	it("choose validates against stored best and bounds wait to CHOOSE_WAIT", function()
		local w = bestsWorld()
		w.data["10"] = { best = 5 }
		local p = w.player(10)
		w.PickmanBests.choose(p, 4)
		t.expect(w.data["10"]).toEqual({ best = 5, next = 4 })
		w.PickmanBests.choose(p, 99)
		t.expect(w.data["10"]).toEqual({ best = 5, next = 1 })
		w.PickmanBests.choose(p, nil)
		t.expect(w.data["10"]).toEqual({ best = 5, next = 1 })
		w.PickmanBests.choose(p, "3")
		t.expect(w.data["10"]).toEqual({ best = 5, next = 1 })
		-- bounded wait when UpdateAsync stalls
		w.holdUpdate = true
		local done = false
		local co = coroutine.create(function()
			w.PickmanBests.choose(p, 3)
			done = true
		end)
		coroutine.resume(co)
		t.expect(done).toBe(false)
		w.advance(StartLevel.CHOOSE_WAIT - 0.5)
		t.expect(done).toBe(false)
		w.advance(0.5)
		t.expect(done).toBe(true)
		w.releaseUpdates()
		t.expect(#w.errors).toBe(0)
	end)

	it(
		"Plays writes Pickman start level before teleport, across purchase too, and never for other games",
		function()
			local w = playsWorld()
			local p = w.join(1)
			w.press(p, "play", "pickman", "solo", 4)
			w.answer(p, "pickman", FREE)
			t.expect(w.order).toEqual({ "choose", "teleport" })
			t.expect(#w.choices).toBe(1)
			t.expect(w.choices[1].player).toBe(p)
			t.expect(w.choices[1].requested).toBe(4)
			t.expect(#w.teleports).toBe(1)
			t.expect(w.teleports[1].place).toBe(destination("pickman"))
			t.expect(w.teleports[1].options.teleportDataSet).toBe(false)

			-- across a purchase grant: slot.level is preserved
			local q = w.join(2)
			w.press(q, "play", "pickman", "solo", 7)
			w.answer(q, "pickman", NONE)
			t.expect(#w.choices).toBe(1)
			w.grant(q, "pickman")
			t.expect(#w.choices).toBe(2)
			t.expect(w.choices[2].player).toBe(q)
			t.expect(w.choices[2].requested).toBe(7)
			t.expect(#w.teleports).toBe(2)
			t.expect(w.teleports[2].options.teleportDataSet).toBe(false)

			-- other games never call PickmanBests.choose
			local r = w.join(3)
			w.press(r, "play", "snake", "solo", 5)
			w.answer(r, "snake", FREE)
			t.expect(#w.choices).toBe(2)
			t.expect(#w.teleports).toBe(3)
			t.expect(w.teleports[3].place).toBe(destination("snake"))
			t.expect(#w.errors).toBe(0)
		end
	)

	it("Plays aborts Pickman teleport if player leaves while PickmanBests.choose yields", function()
		local w = playsWorld()
		w.holdChoose = true
		local p = w.join(1)
		w.press(p, "play", "pickman", "solo", 3)
		w.answer(p, "pickman", FREE)
		t.expect(#w.choices).toBe(1)
		t.expect(#w.teleports).toBe(0)
		w.leave(p)
		w.releaseChoose()
		t.expect(#w.teleports).toBe(0)
		t.expect(#w.errors).toBe(0)
	end)
end)
