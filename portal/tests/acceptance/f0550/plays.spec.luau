--!strict
-- f0550 AC5: the portal sends every play into a reserved server of the one shared game place. Plays
-- (ServerScriptService.Server.Plays), run from its real source in the built portal place on a stub server (a Wallet
-- whose read finds a free start due, an in-memory MemoryStore, a recording TeleportService, players and a clock the
-- case moves). Every destination is the Games place's id (GamesPlaceId, through the arcade's Places and the game
-- table), never a per-game id; a game the publisher's GamesHosted list does not name (the shared place does not
-- contain it), or a mode with no seat in the table, plays nothing. Each start picks its server first:
-- PLAY joins the game's solo pool (the PortalArenas record "<title>:solo", the table's solo cap), ARENA the game's
-- arena (the record "<title>", the table's arena cap), 2 PLAYERS a fresh id; then writes the server-only record
-- { title, mode, cap } under that server's id in ArcadeServers for RECORD_SECONDS, every start (a joiner too), within
-- WRITE_SECONDS and counted in the player's write budget (a pair's to the player whose press made the pair, checked
-- before the pair forms; both pair players are held going while it is written); then, when the players are still
-- here on their flights, teleports with that id as ReservedServerId and nothing else. A record that cannot be written
-- fails the start and sends nobody. Caps are read from the table, never written out (decided 2026-12-08); the case of a
-- mode with no seat loads Plays with a stand-in table that lacks one seat (Guess G8: every button has its seat now).
-- Invites is a stand-in that records each offer and withdrawal.
local GameTable = require("@arcade/GameTable")
local Host = require("@arcade/Logic/Host")
local Modes = require("@shared/Modes")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Play = require("@logic/Play")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local SOURCE = (built :: any)
	:GetService("ServerScriptService")
	:FindFirstChild("Server")
	:FindFirstChild("Plays").Source
local NOW = 1000000
local IDS = { PortalPlaceId = 100, GamesPlaceId = 200, GamesHosted = "pickman,snake,invaders,asteroids" }
local FREE = PaidPlay.record(nil)

-- a stand-in for the game table: the real rows with one seat taken out (without)
local function standTable(without: { name: string, mode: string }): any
	local list = {}
	for _, e in GameTable.LIST do
		local c = table.clone(e) :: any
		local seats = {}
		for _, seat in e.seats do
			if not (without.name == e.name and without.mode == seat.mode) then
				table.insert(seats, seat)
			end
		end
		c.seats = table.freeze(seats)
		table.insert(list, table.freeze(c))
	end
	local tbl: any = { LIST = table.freeze(list), MODES = GameTable.MODES }
	function tbl.entry(name: any): any
		for _, e in list do
			if e.name == name then
				return e
			end
		end
		return nil
	end
	function tbl.cap(name: any, mode: any): number?
		local e = tbl.entry(name)
		for _, s in if e then e.seats else {} do
			if s.mode == mode then
				return s.cap
			end
		end
		return nil
	end
	return table.freeze(tbl)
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

type Opts = { attrs: { [string]: any }?, without: { name: string, mode: string }? }

local function world(opts: Opts?): any
	local o: Opts = opts or {}
	local attrs = o.attrs or IDS
	local w: any = {
		clock = 0,
		timers = {},
		errors = {},
		sent = {},
		teleports = {},
		writes = {}, -- every MemoryStore write begun, in order: { map, key, value, expiration, kind, teleportsBefore }
		maps = {},
		guid = 0,
		players = {},
		setFails = false,
		setHolds = false,
		held = {},
		teleportFails = false,
		invites = {}, -- "offer <name>" and "withdraw <name>", in order
	}
	local function spawn(fn: any, ...: any)
		local co = if type(fn) == "thread" then fn else coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end
	local function signal(): any
		local fns = {}
		return {
			Connect = function(_: any, fn: any): any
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
	local function later(seconds: number?, fn: any, ...: any)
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
	local remote: any = { OnServerEvent = signal(), Name = "Play", ClassName = "RemoteEvent" }
	remote.FireClient = function(_: any, player: any, ...: any)
		table.insert(w.sent, { player = player, args = table.pack(...) })
	end
	remote.FireAllClients = function() end
	local remotes: any = {
		WaitForChild = function(_: any, name: string): any
			assert(name == "Play", name)
			return remote
		end,
		FindFirstChild = function(_: any, name: string): any
			return if name == "Play" then remote else nil
		end,
	}
	local playersService: any = { PlayerRemoving = signal(), PlayerAdded = signal() }
	playersService.GetPlayers = function(): { any }
		return w.players
	end
	playersService.GetPlayerByUserId = function(_: any, id: any): any
		for _, p in w.players do
			if p.Parent ~= nil and p.UserId == id then
				return p
			end
		end
		return nil
	end
	local teleport: any = { TeleportInitFailed = signal() }
	teleport.TeleportAsync = function(_: any, placeId: any, players: any, options: any, ...: any)
		table.insert(
			w.teleports,
			{ place = placeId, players = table.clone(players), options = options, extra = select("#", ...) }
		)
		if w.teleportFails then
			error("teleport failed")
		end
		return standin()
	end
	local memory: any = {}
	memory.GetHashMap = function(_: any, name: string): any
		local map = w.maps[name]
		if map == nil then
			map = { data = {} }
			map.UpdateAsync = function(_: any, key: string, fn: (any) -> any, expiration: number): any
				local value = fn(map.data[key])
				table.insert(w.writes, {
					map = name,
					key = key,
					value = value,
					expiration = expiration,
					kind = "update",
					before = #w.teleports,
				})
				map.data[key] = value
				return value
			end
			map.SetAsync = function(_: any, key: string, value: any, expiration: number): any
				table.insert(w.writes, {
					map = name,
					key = key,
					value = value,
					expiration = expiration,
					kind = "set",
					before = #w.teleports,
				})
				if w.setHolds then
					table.insert(w.held, coroutine.running())
					coroutine.yield()
				end
				if w.setFails then
					error("memory store down")
				end
				map.data[key] = value
				return true
			end
			map.GetAsync = function(_: any, key: string): any
				return map.data[key]
			end
			w.maps[name] = map
		end
		return map
	end
	local services: { [string]: any } = {
		Players = playersService,
		ReplicatedStorage = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Remotes", name)
				return remotes
			end,
			FindFirstChild = function(_: any, name: string): any
				return if name == "Remotes" then remotes else nil
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				return attrs[name]
			end,
		},
		TeleportService = teleport,
		MemoryStoreService = memory,
		HttpService = {
			GenerateGUID = function(): string
				w.guid += 1
				return `guid-{w.guid}`
			end,
		},
		RunService = { Heartbeat = signal() },
	}
	w.services = services
	local wallet: any = standin()
	wallet.read = function(): (any, any)
		return FREE, nil
	end
	wallet.mode = function(): string
		return "test"
	end
	wallet.pass = function(): boolean
		return true
	end
	local receipts: any = standin()
	receipts.start = function(): boolean
		return true
	end
	local tableModule = if o.without then standTable(o.without) else GameTable
	local invites: any = {
		start = function() end,
		offer = function(p: any)
			table.insert(w.invites, `offer {p.Name}`)
		end,
		withdraw = function(p: any)
			table.insert(w.invites, `withdraw {p.Name}`)
		end,
	}
	local env: { [string]: any } = {}
	env.game = {
		GetService = function(_: any, name: string): any
			return services[name] or standin()
		end,
		JobId = "job-here",
		PlaceId = 100,
	}
	env.Instance = {
		new = function(class: string): any
			return { ClassName = class }
		end,
	}
	env.task = {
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
	}
	env.os = {
		time = function(): number
			return NOW + math.floor(w.clock)
		end,
		clock = function(): number
			return w.clock
		end,
	}
	env.require = function(spec: string): any
		if spec == "@game/ReplicatedStorage/Arcade/GameTable" then
			return tableModule
		end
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
		if spec == "./Invites" then
			return invites
		elseif spec == "@game/ServerStorage/Arcade/Wallet" then
			return wallet
		elseif spec == "@game/ServerStorage/Arcade/Receipts" then
			return receipts
		end
		return standin() -- a sibling adapter another issue adds (PickmanBests)
	end
	local Plays = luau.load(SOURCE, { debugName = "Plays", environment = env })()
	spawn(function()
		Plays.start()
	end)
	function w.join(name: string, id: number): any
		local p: any = { Name = name, UserId = id, Parent = playersService }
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
	function w.heartbeat(dt: number)
		w.advance(dt)
		services.RunService.Heartbeat.fire(dt)
	end
	function w.phase(p: any): string?
		for i = #w.sent, 1, -1 do
			local m = w.sent[i]
			if m.player == p and m.args[1] == "status" then
				return m.args[2].phase
			end
		end
		return nil
	end
	function w.call(i: number): any
		t.expect(#w.teleports >= i).toBe(true)
		return w.teleports[i]
	end
	-- the record writes (ArcadeServers) in order
	function w.records(): { any }
		local out = {}
		for _, x in w.writes do
			if x.map == Host.MAP then
				table.insert(out, x)
			end
		end
		return out
	end
	function w.pools(): { any }
		local out = {}
		for _, x in w.writes do
			if x.map == "PortalArenas" then
				table.insert(out, x)
			end
		end
		return out
	end
	function w.release()
		local list = w.held
		w.held = {}
		for _, co in list do
			spawn(co)
		end
	end
	return w
end

local function clean(w: any)
	t.expect(table.concat(w.errors, "\n")).toBe("")
end

return t.spec("f0550 the portal's plays go to the shared game place", function(it)
	it(
		"PLAY joins the solo pool, writes the record, then teleports into that reserved server of Games",
		function()
			local w = world()
			local p = w.join("ann", 1)
			w.press(p, "play", "pickman", "solo")
			t.expect(#w.teleports).toBe(1)
			local call = w.call(1)
			t.expect(call.place).toBe(200)
			t.expect(call.players).toEqual({ p })
			local id = call.options.ReservedServerId
			t.expect(type(id)).toBe("string")
			local pools = w.pools()
			t.expect(#pools).toBe(1)
			t.expect(pools[1].key).toBe("pickman:solo")
			t.expect(pools[1].value.id).toBe(id)
			t.expect(pools[1].value.count).toBe(1)
			local records = w.records()
			t.expect(#records).toBe(1)
			t.expect(records[1].key).toBe(id)
			t.expect(records[1].value)
				.toEqual({ title = "pickman", mode = "solo", cap = GameTable.cap("pickman", "solo") })
			t.expect(records[1].expiration).toBe(Host.RECORD_SECONDS)
			t.expect(records[1].before).toBe(0)
			t.expect(w.phase(p)).toBe("going")
			clean(w)
		end
	)

	it("the next solo players join the same server, and each start writes its record again", function()
		local w = world()
		local ids = {}
		for i = 1, 3 do
			local p = w.join(`p{i}`, i)
			w.press(p, "play", "pickman", "solo")
			table.insert(ids, w.call(i).options.ReservedServerId)
		end
		t.expect(ids[2]).toBe(ids[1])
		t.expect(ids[3]).toBe(ids[1])
		local records = w.records()
		t.expect(#records).toBe(3)
		for i, r in records do
			t.expect(r.key).toBe(ids[1])
			t.expect(r.before).toBe(i - 1)
		end
		clean(w)
	end)

	it("a solo server takes the table's solo cap: the next player after it opens a new one", function()
		local w = world()
		local cap = GameTable.cap("pickman", "solo") :: number
		for i = 1, cap + 1 do
			local p = w.join(`p{i}`, i)
			w.press(p, "play", "pickman", "solo")
		end
		t.expect(#w.teleports).toBe(cap + 1)
		local first = w.call(1).options.ReservedServerId
		t.expect(w.call(cap).options.ReservedServerId).toBe(first)
		t.expect(w.call(cap + 1).options.ReservedServerId ~= first).toBe(true)
		local last = w.records()[cap + 1]
		t.expect(last.key).toBe(w.call(cap + 1).options.ReservedServerId)
		t.expect(last.value.cap).toBe(cap)
		clean(w)
	end)

	it("ARENA joins the game's arena (its record keyed by the title) at the table's arena cap", function()
		local w = world()
		local p = w.join("ann", 1)
		w.press(p, "play", "snake", "arena")
		local id = w.call(1).options.ReservedServerId
		t.expect(w.call(1).place).toBe(200)
		local pools = w.pools()
		t.expect(pools[#pools].key).toBe("snake")
		t.expect(pools[#pools].value.id).toBe(id)
		local records = w.records()
		t.expect(records[1].key).toBe(id)
		t.expect(records[1].value)
			.toEqual({ title = "snake", mode = "arena", cap = GameTable.cap("snake", "arena") })
		t.expect(records[1].before).toBe(0)
		clean(w)
	end)

	it("2 PLAYERS: one record { game, pair, 2 } under a fresh id, then one teleport of both", function()
		local w = world()
		local a = w.join("ann", 1)
		local b = w.join("bob", 2)
		w.press(a, "play", "invaders", "pair")
		t.expect(#w.records()).toBe(0)
		w.press(b, "play", "invaders", "pair")
		t.expect(#w.teleports).toBe(1)
		local call = w.call(1)
		t.expect(call.place).toBe(200)
		t.expect(call.players).toEqual({ a, b })
		local records = w.records()
		t.expect(#records).toBe(1)
		t.expect(records[1].key).toBe(call.options.ReservedServerId)
		t.expect(records[1].value).toEqual({ title = "invaders", mode = "pair", cap = 2 })
		t.expect(records[1].before).toBe(0)
		t.expect(#w.pools()).toBe(0)
		clean(w)
	end)

	it("a record that cannot be written fails the start and sends nobody", function()
		local w = world()
		w.setFails = true
		local p = w.join("ann", 1)
		w.press(p, "play", "pickman", "solo")
		t.expect(#w.teleports).toBe(0)
		t.expect(w.phase(p)).toBe("failed")
		local a, b = w.join("cat", 3), w.join("dan", 4)
		w.press(a, "play", "invaders", "pair")
		w.press(b, "play", "invaders", "pair")
		t.expect(#w.teleports).toBe(0)
		t.expect(w.phase(a)).toBe("failed")
		t.expect(w.phase(b)).toBe("failed")
		clean(w)
	end)

	it(
		"a record write not back within WRITE_SECONDS fails the start, its late answer sends nobody",
		function()
			local w = world()
			w.setHolds = true
			local p = w.join("ann", 1)
			w.press(p, "play", "pickman", "solo")
			t.expect(w.phase(p)).toBe("going")
			w.heartbeat(Play.WRITE_SECONDS - 0.1)
			t.expect(#w.teleports).toBe(0)
			w.heartbeat(0.2)
			t.expect(w.phase(p)).toBe("failed")
			w.release()
			t.expect(#w.teleports).toBe(0)
			clean(w)
		end
	)

	it("a player who leaves during the record write is sent nothing", function()
		local w = world()
		w.setHolds = true
		local p = w.join("ann", 1)
		w.press(p, "play", "pickman", "solo")
		t.expect(#w.records()).toBe(1)
		w.leave(p)
		w.release()
		t.expect(#w.teleports).toBe(0)
		clean(w)
	end)

	it(
		"while a pair's record is written, the first player's cancel and other presses do nothing, and both go once",
		function()
			local w = world()
			local a = w.join("ann", 1)
			local b = w.join("bob", 2)
			w.press(a, "play", "invaders", "pair")
			t.expect(w.phase(a)).toBe("waiting")
			w.setHolds = true
			w.press(b, "play", "invaders", "pair")
			t.expect(#w.records()).toBe(1)
			t.expect(w.phase(a)).toBe("going")
			t.expect(w.phase(b)).toBe("going")
			local writes = #w.writes
			w.press(a, "cancel")
			w.press(a, "play", "pickman", "solo")
			w.press(b, "play", "asteroids", "pair")
			t.expect(#w.writes).toBe(writes)
			t.expect(w.phase(a)).toBe("going")
			w.release()
			t.expect(#w.teleports).toBe(1)
			t.expect(w.call(1).players).toEqual({ a, b })
			t.expect(w.call(1).options.ReservedServerId).toBe(w.records()[1].key)
			w.heartbeat(Play.WRITE_SECONDS + 1)
			t.expect(#w.teleports).toBe(1)
			clean(w)
		end
	)

	it(
		"a pair's first player who leaves during the record write: nobody is sent and the second fails",
		function()
			local w = world()
			local a = w.join("ann", 1)
			local b = w.join("bob", 2)
			w.press(a, "play", "invaders", "pair")
			w.setHolds = true
			w.press(b, "play", "invaders", "pair")
			w.leave(a)
			w.release()
			t.expect(#w.teleports).toBe(0)
			t.expect(w.phase(b)).toBe("failed")
			clean(w)
		end
	)

	it(
		"a pair's pressing player who leaves during the record write: nobody is sent and the first fails",
		function()
			local w = world()
			local a = w.join("ann", 1)
			local b = w.join("bob", 2)
			w.press(a, "play", "invaders", "pair")
			w.setHolds = true
			w.press(b, "play", "invaders", "pair")
			t.expect(#w.records()).toBe(1)
			w.leave(b)
			w.release()
			t.expect(#w.teleports).toBe(0)
			t.expect(w.phase(a)).toBe("failed")
			clean(w)
		end
	)

	it("a pair's record write not back in time fails both, and its late answer sends nobody", function()
		local w = world()
		local a = w.join("ann", 1)
		local b = w.join("bob", 2)
		w.press(a, "play", "invaders", "pair")
		w.setHolds = true
		w.press(b, "play", "invaders", "pair")
		w.heartbeat(Play.WRITE_SECONDS + 0.1)
		t.expect(w.phase(a)).toBe("failed")
		t.expect(w.phase(b)).toBe("failed")
		w.release()
		t.expect(#w.teleports).toBe(0)
		clean(w)
	end)

	it("a game the shared place does not contain plays nothing, even with every place published", function()
		local w = world({ attrs = { PortalPlaceId = 100, GamesPlaceId = 200, GamesHosted = "pickman" } })
		local p = w.join("ann", 1)
		for name, modes in Modes :: any do
			if name ~= "pickman" then
				for _, mode in modes do
					w.press(p, "play", name, mode)
				end
			end
		end
		t.expect(#w.teleports).toBe(0)
		t.expect(#w.writes).toBe(0)
		t.expect(w.phase(p)).toBe(nil)
		w.press(p, "play", "pickman", "solo")
		t.expect(#w.teleports).toBe(1)
		clean(w)
	end)

	it("a mode with no seat in the table plays nothing", function()
		local w = world({ without = { name = "invaders", mode = "pair" } })
		local a = w.join("ann", 1)
		local b = w.join("bob", 2)
		w.press(a, "play", "invaders", "pair")
		w.press(b, "play", "invaders", "pair")
		t.expect(#w.teleports).toBe(0)
		t.expect(#w.writes).toBe(0)
		t.expect(w.phase(a)).toBe(nil)
		t.expect(w.phase(b)).toBe(nil)
		w.press(a, "play", "invaders", "solo")
		t.expect(#w.teleports).toBe(1)
		clean(w)
	end)

	it(
		"the destination is GamesPlaceId alone: per-game ids lead nowhere, and no Games id plays nothing",
		function()
			local w =
				world({ attrs = { PortalPlaceId = 100, PickmanPlaceId = 101, GamesHosted = "pickman" } })
			local p = w.join("ann", 1)
			w.press(p, "play", "pickman", "solo")
			t.expect(#w.teleports).toBe(0)
			t.expect(#w.writes).toBe(0)
			local w2 = world({ attrs = { GamesPlaceId = "4242", GamesHosted = "pickman" } })
			local q = w2.join("bob", 2)
			w2.press(q, "play", "pickman", "solo")
			t.expect(w2.call(1).place).toBe(4242)
			clean(w)
			clean(w2)
		end
	)

	it(
		"nothing rides in TeleportData: the call takes the place, the players and options with only the id",
		function()
			local w = world()
			local p = w.join("ann", 1)
			w.press(p, "play", "pickman", "solo")
			local call = w.call(1)
			t.expect(call.extra).toBe(0)
			for key in call.options do
				t.expect(key == "ClassName" or key == "ReservedServerId").toBe(true)
			end
			clean(w)
		end
	)

	it(
		"a solo start costs two of the player's writes: the fourth failing start in a minute writes nothing",
		function()
			local w = world()
			w.teleportFails = true
			local p = w.join("ann", 1)
			local tries = 0
			for _ = 1, 3 do
				w.press(p, "play", "pickman", "solo")
				tries += 1
				w.heartbeat(Play.RETRY_SECONDS)
				w.heartbeat(Play.COOL_SECONDS + 1)
			end
			t.expect(tries).toBe(3)
			t.expect(#w.writes).toBe(Play.WRITES)
			local sent = #w.teleports
			w.press(p, "play", "pickman", "solo")
			t.expect(#w.writes).toBe(Play.WRITES)
			t.expect(#w.teleports).toBe(sent)
			t.expect(w.phase(p)).toBe("failed")
			clean(w)
		end
	)

	it(
		"a pressing player with no writes left fails alone: the waiting player keeps their place and pairs with the next",
		function()
			local w = world()
			w.teleportFails = true
			local b = w.join("bob", 2)
			for _ = 1, 3 do
				w.press(b, "play", "pickman", "solo")
				w.heartbeat(Play.RETRY_SECONDS)
				w.heartbeat(Play.COOL_SECONDS + 1)
			end
			w.teleportFails = false
			local before = #w.writes
			local sent = #w.teleports
			local a = w.join("ann", 1)
			w.press(a, "play", "invaders", "pair")
			w.press(a, "invite")
			t.expect(table.concat(w.invites, ", ")).toBe("offer ann")
			w.press(b, "play", "invaders", "pair")
			t.expect(#w.writes).toBe(before)
			t.expect(#w.teleports).toBe(sent)
			t.expect(w.phase(b)).toBe("failed")
			t.expect(w.phase(a)).toBe("waiting")
			t.expect(table.concat(w.invites, ", ")).toBe("offer ann")
			local c = w.join("cat", 3)
			w.press(c, "play", "invaders", "pair")
			t.expect(#w.teleports).toBe(sent + 1)
			t.expect(w.teleports[#w.teleports].players).toEqual({ a, c })
			t.expect(table.concat(w.invites, ", ")).toBe("offer ann, withdraw ann")
			local records = w.records()
			t.expect(records[#records].value).toEqual({ title = "invaders", mode = "pair", cap = 2 })
			clean(w)
		end
	)
end)
