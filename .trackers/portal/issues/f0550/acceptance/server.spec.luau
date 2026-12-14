--!strict
-- f0550 AC4: the host's server adapter (ServerStorage.Arcade.Host, arcade/src/server/Host.luau), run from its real
-- source in the built place on a stub server: a MemoryStore whose reads the case answers, players, a recording
-- TeleportService and a clock the case moves. Host.start(games) is given the games this place holds, each a
-- function that answers the game's server entry ({ start = function(context) }). It reads the server-only record by
-- game.PrivateServerId from Host.MAP (never TeleportData, never join data); arrivals wait until the record decides;
-- a record of a held game sets ReplicatedStorage's ArcadeGame attribute and starts that one game once with its game,
-- mode and cap, in a thread of its own; only when that start returned are the waiting admitted up to the cap, each
-- marked ArcadeAdmitted before the game's listeners hear them (a start that raises, or is not back within
-- START_SECONDS, admits nobody and refuses everyone "unknown"). Everyone else is refused: the player's ArcadeRefused
-- attribute names the reason, they are teleported alone to the portal (tried once more 1 s later when the call
-- raises and they are still here) and kicked with the reason's kick text when still here REFUSE_SECONDS later, or at
-- once with no portal id. No record within READ_SECONDS, a record the place cannot use, a public server (no reserved
-- server id) or a private server a player owns refuses everyone. In Studio only, a server with no reserved server id
-- hosts the StudioGame attribute's game solo at the table's solo cap (decided with the user, 2026-12-08).
local GameTable = require("@arcade/GameTable")
local Host = require("@arcade/Logic/Host")
local Hosted = require("@arcade/Hosted")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local node = (built :: any):GetService("ServerStorage"):FindFirstChild("Arcade"):FindFirstChild("Host")
local SOURCE = if node ~= nil then node.Source else nil
-- the world being built: a game the host starts during Host.start (Studio, a refused server) runs before world returns
local current: any = nil
-- Pickman's solo cap, from the table: the specs pin the rules, not the numbers (decided 2026-12-08)
local SOLO = GameTable.cap("pickman", "solo") :: number

type Opts = {
	id: string?, -- game.PrivateServerId
	owner: number?, -- game.PrivateServerOwnerId
	studio: boolean?,
	attrs: { [string]: any }?, -- ServerScriptService attributes
	present: { string }?, -- players already here when the host starts
}

local function world(games: { [string]: any }, opts: Opts?): any
	t.expect(`ServerStorage.Arcade.Host built: {tostring(SOURCE ~= nil)}`)
		.toBe("ServerStorage.Arcade.Host built: true")
	local o: Opts = opts or {}
	local attrs = o.attrs or { PortalPlaceId = 100, GamesPlaceId = 200 }
	local w: any = {
		clock = 0,
		timers = {},
		errors = {},
		gets = {}, -- every GetAsync: { map, key, co, done }
		teleports = {},
		kicks = {},
		starts = {},
		heard = {},
		players = {},
		rsAttrs = {},
		joinReads = 0,
		raise = false, -- the next teleport raises
		autoGet = nil, -- when set, every GetAsync answers this at once
		getRaises = false,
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
			count = function(): number
				return #fns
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
	local function newPlayer(name: string, id: number): any
		local p: any = { Name = name, UserId = id, Parent = playersService, attrs = {} }
		p.SetAttribute = function(self: any, k: string, v: any)
			self.attrs[k] = v
		end
		p.GetAttribute = function(self: any, k: string): any
			return self.attrs[k]
		end
		p.Kick = function(self: any, message: string?)
			table.insert(w.kicks, { player = self, message = message })
		end
		p.GetJoinData = function(): any
			w.joinReads += 1
			return { TeleportData = { title = "snake", mode = "arena", cap = 24 } }
		end
		table.insert(w.players, p)
		return p
	end
	local map: any = {}
	map.GetAsync = function(_: any, key: string): any
		local g = { key = key, done = false, co = coroutine.running() }
		table.insert(w.gets, g)
		if w.getRaises then
			g.done = true
			error("memory store down")
		end
		if w.autoGet ~= nil then
			g.done = true
			return w.autoGet
		end
		local raw, raise = coroutine.yield()
		if raise then
			error("memory store down")
		end
		return raw
	end
	local memory: any = {
		GetHashMap = function(_: any, name: string): any
			w.mapName = name
			return map
		end,
	}
	local teleport: any = { TeleportInitFailed = signal() }
	teleport.TeleportAsync = function(_: any, placeId: any, players: any, ...: any)
		table.insert(
			w.teleports,
			{ place = placeId, players = table.clone(players), extra = select("#", ...) }
		)
		if w.raise then
			w.raise = false
			error("teleport failed")
		end
		return {}
	end
	local heartbeat = signal()
	local services: { [string]: any } = {
		Players = playersService,
		MemoryStoreService = memory,
		TeleportService = teleport,
		RunService = {
			Heartbeat = heartbeat,
			IsStudio = function(): boolean
				return o.studio == true
			end,
		},
		ReplicatedStorage = {
			SetAttribute = function(_: any, k: string, v: any)
				w.rsAttrs[k] = v
			end,
			GetAttribute = function(_: any, k: string): any
				return w.rsAttrs[k]
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, k: string): any
				return attrs[k]
			end,
		},
	}
	local env: { [string]: any } = {}
	env.game = {
		GetService = function(_: any, name: string): any
			local s = services[name]
			assert(s ~= nil, `the host asked for the service {name}`)
			return s
		end,
		PrivateServerId = o.id or "",
		PrivateServerOwnerId = o.owner or 0,
		JobId = "job-1",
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
		clock = function(): number
			return w.clock
		end,
		time = function(): number
			return 1000000 + math.floor(w.clock)
		end,
	}
	w.warned = 0
	env.warn = function(...: any)
		w.warned += 1
		local parts = {}
		for i = 1, select("#", ...) do
			table.insert(parts, tostring((select(i, ...))))
		end
		w.warning = table.concat(parts, " ")
	end
	env.print = function() end
	env.require = function(spec: string): any
		local logic = string.match(spec, "^@game/ReplicatedStorage/Arcade/Logic/(%w+)$")
		if logic then
			return (require :: any)("@arcade/Logic/" .. logic)
		end
		local shared = string.match(spec, "^@game/ReplicatedStorage/Arcade/(%w+)$")
		if shared then
			return (require :: any)("@arcade/" .. shared)
		end
		error(`the host requires {spec}`)
	end
	w.env = env
	local present: { string } = o.present or {}
	for i, name in present do
		newPlayer(name, i)
	end
	local loaded = luau.load(SOURCE :: string, { debugName = "Host", environment = env })()
	w.Host = loaded
	current = w
	spawn(function()
		loaded.start(games)
	end)
	function w.join(name: string, id: number): any
		local p = newPlayer(name, id)
		playersService.PlayerAdded.fire(p)
		return p
	end
	function w.leave(p: any)
		p.Parent = nil
		playersService.PlayerRemoving.fire(p)
	end
	function w.heartbeat(dt: number)
		w.advance(dt)
		heartbeat.fire(dt)
	end
	-- answers the oldest read still waiting
	function w.answer(raw: any, raise: boolean?)
		for _, g in w.gets do
			if not g.done then
				g.done = true
				spawn(g.co, raw, raise)
				return
			end
		end
		error("no read waiting")
	end
	function w.byName(name: string): any
		for _, p in w.players do
			if p.Name == name then
				return p
			end
		end
		return nil
	end
	return w
end

-- a game's server entry that records its starts and every player its context admits
local function entry(w: () -> any, name: string): () -> any
	return function(): any
		return {
			start = function(context: any)
				local me = w()
				table.insert(
					me.starts,
					{ game = context.game, mode = context.mode, cap = context.cap, ctx = context }
				)
				context.onAdmit(function(player: any)
					table.insert(me.heard, `{name}:{player.Name}`)
				end)
			end,
		}
	end
end

local function games(get: () -> any, names: { string }): { [string]: any }
	local out = {}
	for _, n in names do
		out[n] = entry(get, n)
	end
	return out
end

local function clean(w: any)
	t.expect(table.concat(w.errors, "\n")).toBe("")
end

-- the source with comments removed and every string's text blanked
local function code(src: string): string
	local s = string.gsub(src, "%-%-%[(=*)%[.-%]%1%]", "")
	s = string.gsub(s, "%-%-[^\n]*", "")
	s = string.gsub(s, '"[^"\n]*"', '""')
	return s
end

local function make(names: { string }, opts: Opts?): any
	local w: any
	w = world(
		games(function()
			return w or current
		end, names),
		opts
	)
	return w
end

return t.spec("f0550 the host on a stub server", function(it)
	it(
		"reads its record once by its reserved server id from ArcadeServers, and starts that game once",
		function()
			local w = make({ "pickman", "snake" }, { id = "srv-1" })
			t.expect(#w.gets).toBe(1)
			t.expect(w.mapName).toBe("ArcadeServers")
			t.expect(w.gets[1].key).toBe("srv-1")
			t.expect(#w.starts).toBe(0)
			w.answer({ title = "snake", mode = "arena", cap = 24 })
			t.expect(#w.starts).toBe(1)
			t.expect(`{w.starts[1].game} {w.starts[1].mode} {w.starts[1].cap}`).toBe("snake arena 24")
			t.expect(w.rsAttrs.ArcadeGame).toBe("snake")
			w.heartbeat(30)
			t.expect(#w.gets).toBe(1)
			t.expect(#w.starts).toBe(1)
			clean(w)
		end
	)

	it(
		"arrivals before the record answers wait, then they are admitted in order and the game hears them",
		function()
			local w = make({ "pickman" }, { id = "srv-1", present = { "ann" } })
			local bob = w.join("bob", 2)
			t.expect(#w.heard).toBe(0)
			t.expect(bob:GetAttribute("ArcadeRefused")).toBe(nil)
			t.expect(#w.teleports).toBe(0)
			w.answer({ title = "pickman", mode = "solo", cap = SOLO })
			t.expect(table.concat(w.heard, " ")).toBe("pickman:ann pickman:bob")
			local ctx = w.starts[1].ctx
			t.expect(ctx.admitted(bob)).toBe(true)
			local cat = w.join("cat", 3)
			t.expect(table.concat(w.heard, " ")).toBe("pickman:ann pickman:bob pickman:cat")
			t.expect(ctx.admitted(cat)).toBe(true)
			clean(w)
		end
	)

	it("the game attribute is set, then the game started, and only then is anyone admitted", function()
		local order = {}
		local w: any
		local g = {
			pickman = function(): any
				return {
					start = function(context: any)
						table.insert(order, `start attr={tostring(w.rsAttrs.ArcadeGame)}`)
						context.onAdmit(function(p: any)
							table.insert(order, `admit {p.Name} {tostring(p:GetAttribute("ArcadeAdmitted"))}`)
						end)
					end,
				}
			end,
		}
		w = world(g, { id = "srv-1", present = { "ann" } })
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		t.expect(table.concat(order, ", ")).toBe("start attr=pickman, admit ann true")
		clean(w)
	end)

	it("an admitted player carries ArcadeAdmitted, a refused or waiting one does not", function()
		local w = make({ "invaders" }, { id = "srv-2", present = { "ann" } })
		local ann = w.byName("ann")
		t.expect(ann:GetAttribute("ArcadeAdmitted")).toBe(nil)
		w.answer({ title = "invaders", mode = "pair", cap = 2 })
		t.expect(ann:GetAttribute("ArcadeAdmitted")).toBe(true)
		local bob, cat = w.join("bob", 2), w.join("cat", 3)
		t.expect(bob:GetAttribute("ArcadeAdmitted")).toBe(true)
		t.expect(cat:GetAttribute("ArcadeAdmitted")).toBe(nil)
		t.expect(cat:GetAttribute("ArcadeRefused")).toBe("full")
		clean(w)
	end)

	it("a game whose start yields admits nobody until it returns", function()
		local w: any
		local held: thread? = nil
		w = world({
			pickman = function(): any
				return {
					start = function(context: any)
						held = coroutine.running()
						coroutine.yield()
						context.onAdmit(function(p: any)
							table.insert(w.heard, p.Name)
						end)
					end,
				}
			end,
		}, { id = "srv-9", present = { "ann" } })
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		local bob = w.join("bob", 2)
		w.heartbeat(Host.START_SECONDS - 1)
		t.expect(#w.heard).toBe(0)
		t.expect(bob:GetAttribute("ArcadeAdmitted")).toBe(nil)
		t.expect(bob:GetAttribute("ArcadeRefused")).toBe(nil)
		t.expect(#w.teleports).toBe(0)
		t.expect(held ~= nil).toBe(true)
		local resumed, err = coroutine.resume(held :: thread)
		t.expect(`{tostring(resumed)} {tostring(err)}`).toBe("true nil")
		t.expect(table.concat(w.heard, " ")).toBe("ann bob")
		t.expect(bob:GetAttribute("ArcadeAdmitted")).toBe(true)
		clean(w)
	end)

	it(
		"a game whose start raises: one warning, everyone refused unknown and sent back, no one admitted",
		function()
			local w = world({
				pickman = function(): any
					return {
						start = function()
							error("broken game")
						end,
					}
				end,
			}, { id = "srv-8", present = { "ann" } })
			w.answer({ title = "pickman", mode = "solo", cap = 1 })
			local bob = w.join("bob", 2)
			t.expect(w.warned).toBe(1)
			t.expect((string.find(tostring(w.warning), "pickman", 1, true)) ~= nil).toBe(true)
			t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
			t.expect(bob:GetAttribute("ArcadeRefused")).toBe("unknown")
			t.expect(w.byName("ann"):GetAttribute("ArcadeAdmitted")).toBe(nil)
			t.expect(#w.teleports).toBe(2)
			t.expect(w.teleports[1].place).toBe(100)
			clean(w)
		end
	)

	it("a start that never returns ends at START_SECONDS: everyone refused unknown", function()
		local w = world({
			pickman = function(): any
				return {
					start = function()
						coroutine.yield()
					end,
				}
			end,
		}, { id = "srv-10", present = { "ann" } })
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		w.heartbeat(Host.START_SECONDS - 0.5)
		t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe(nil)
		w.heartbeat(0.5)
		t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
		t.expect(w.byName("ann"):GetAttribute("ArcadeAdmitted")).toBe(nil)
		t.expect(#w.teleports).toBe(1)
		clean(w)
	end)

	it("a listener registered after admissions hears those players first, in order", function()
		local w = make({ "pickman" }, { id = "srv-1", present = { "ann" } })
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		local bob = w.join("bob", 2)
		w.join("cal", 3)
		w.leave(bob)
		local late = {}
		w.starts[1].ctx.onAdmit(function(p: any)
			table.insert(late, p.Name)
		end)
		t.expect(table.concat(late, " ")).toBe("ann cal")
		w.join("dee", 4)
		t.expect(table.concat(late, " ")).toBe("ann cal dee")
		clean(w)
	end)

	it("a listener that raises does not stop the others", function()
		local heard = {}
		local w = world({
			pickman = function(): any
				return {
					start = function(context: any)
						context.onAdmit(function()
							error("listener broke")
						end)
						context.onAdmit(function(p: any)
							table.insert(heard, p.Name)
						end)
					end,
				}
			end,
		}, { id = "srv-1", present = { "ann" } })
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		w.join("bob", 2)
		t.expect(table.concat(heard, " ")).toBe("ann bob")
		t.expect(#w.errors).toBe(2)
		for _, e in w.errors do
			t.expect((string.find(e, "listener broke", 1, true)) ~= nil).toBe(true)
		end
	end)

	it("an arrival over the cap is refused full: told, sent alone to the portal, never admitted", function()
		local w = make({ "invaders" }, { id = "srv-2" })
		w.answer({ title = "invaders", mode = "pair", cap = 2 })
		local a, b, c = w.join("a", 1), w.join("b", 2), w.join("c", 3)
		t.expect(table.concat(w.heard, " ")).toBe("invaders:a invaders:b")
		t.expect(c:GetAttribute("ArcadeRefused")).toBe("full")
		t.expect(a:GetAttribute("ArcadeRefused")).toBe(nil)
		t.expect(#w.teleports).toBe(1)
		t.expect(w.teleports[1].place).toBe(100)
		t.expect(w.teleports[1].players).toEqual({ c })
		t.expect(w.teleports[1].extra).toBe(0)
		t.expect(w.starts[1].ctx.admitted(c)).toBe(false)
		t.expect(w.starts[1].ctx.admitted(b)).toBe(true)
		clean(w)
	end)

	it("a leave frees its seat: the next arrival is admitted, the one after is refused", function()
		local w = make({ "invaders" }, { id = "srv-2" })
		w.answer({ title = "invaders", mode = "pair", cap = 2 })
		local a = w.join("a", 1)
		w.join("b", 2)
		w.leave(a)
		local d = w.join("d", 4)
		local e = w.join("e", 5)
		t.expect(d:GetAttribute("ArcadeRefused")).toBe(nil)
		t.expect(e:GetAttribute("ArcadeRefused")).toBe("full")
		t.expect(w.starts[1].ctx.admitted(a)).toBe(false)
		clean(w)
	end)

	it("the cap is the record's: a solo server with cap 1 admits one player", function()
		local w = make({ "pickman" }, { id = "srv-3" })
		w.answer({ title = "pickman", mode = "solo", cap = 1 })
		w.join("a", 1)
		local b = w.join("b", 2)
		t.expect(b:GetAttribute("ArcadeRefused")).toBe("full")
		t.expect(table.concat(w.heard, " ")).toBe("pickman:a")
		clean(w)
	end)

	it(
		"no record is read again each second, at 15 s everyone is refused unknown and no game starts",
		function()
			local w = make({ "pickman" }, { id = "srv-4", present = { "ann" } })
			w.answer(nil)
			for _ = 1, 13 do
				w.heartbeat(1)
				w.answer(nil)
			end
			local ann = w.byName("ann")
			t.expect(ann:GetAttribute("ArcadeRefused")).toBe(nil)
			t.expect(#w.gets).toBe(14)
			w.heartbeat(1)
			w.heartbeat(1)
			t.expect(ann:GetAttribute("ArcadeRefused")).toBe("unknown")
			t.expect(#w.starts).toBe(0)
			t.expect(w.rsAttrs.ArcadeGame).toBe(nil)
			t.expect(#w.gets <= 16).toBe(true)
			local late = w.join("late", 9)
			t.expect(late:GetAttribute("ArcadeRefused")).toBe("unknown")
			clean(w)
		end
	)

	it("a read that raises is read again like a missing one, and a later record still decides", function()
		local w = make({ "pickman" }, { id = "srv-5", present = { "ann" } })
		w.answer(nil, true)
		w.heartbeat(1)
		t.expect(#w.gets).toBe(2)
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		t.expect(table.concat(w.heard, " ")).toBe("pickman:ann")
		clean(w)
	end)

	it("a read that never answers ends at 15 s: everyone refused, its late answer changes nothing", function()
		local w = make({ "pickman" }, { id = "srv-6", present = { "ann" } })
		w.heartbeat(14.5)
		t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe(nil)
		w.heartbeat(0.5)
		t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		t.expect(#w.starts).toBe(0)
		t.expect(#w.heard).toBe(0)
		clean(w)
	end)

	it(
		"a record this place cannot use refuses at once with one read: a game it does not hold, a bad cap",
		function()
			for _, raw in
				{
					{ title = "snake", mode = "arena", cap = 24 },
					{ title = "pickman", mode = "solo", cap = SOLO + 1 },
					"x",
				} :: { any }
			do
				local w = make({ "pickman" }, { id = "srv-7", present = { "ann" } })
				w.answer(raw)
				t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
				w.heartbeat(5)
				t.expect(#w.gets).toBe(1)
				t.expect(#w.starts).toBe(0)
				clean(w)
			end
		end
	)

	it("a private server a player owns reads nothing and refuses everyone, in Studio too", function()
		local w = make({ "pickman" }, { id = "srv-owned", owner = 77, present = { "ann" } })
		t.expect(#w.gets).toBe(0)
		t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
		t.expect(#w.starts).toBe(0)
		clean(w)
		local s = make({ "pickman" }, {
			id = "srv-owned",
			owner = 77,
			studio = true,
			attrs = { StudioGame = "pickman", PortalPlaceId = 100 },
			present = { "ann" },
		})
		t.expect(#s.gets).toBe(0)
		t.expect(#s.starts).toBe(0)
		t.expect(s.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
		clean(s)
	end)

	it("a public server (no reserved server id) reads nothing and refuses everyone", function()
		local w = make({ "pickman" }, { id = "", present = { "ann" } })
		t.expect(#w.gets).toBe(0)
		t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
		local bob = w.join("bob", 2)
		t.expect(bob:GetAttribute("ArcadeRefused")).toBe("unknown")
		t.expect(#w.starts).toBe(0)
		clean(w)
	end)

	it("a refused player still here REFUSE_SECONDS later is kicked with the reason's kick text", function()
		local w = make({ "invaders" }, { id = "srv-2" })
		w.answer({ title = "invaders", mode = "pair", cap = 2 })
		w.join("a", 1)
		w.join("b", 2)
		local c = w.join("c", 3)
		local d = w.join("d", 4)
		w.heartbeat(Host.REFUSE_SECONDS - 0.1)
		t.expect(#w.kicks).toBe(0)
		w.leave(d)
		w.heartbeat(0.2)
		t.expect(#w.kicks).toBe(1)
		t.expect(w.kicks[1].player).toBe(c)
		t.expect(w.kicks[1].message).toBe(Hosted.KICK.full)
		clean(w)
	end)

	it("a send-back that raises is tried once more a second later", function()
		local w = make({ "invaders" }, { id = "srv-2" })
		w.answer({ title = "invaders", mode = "pair", cap = 2 })
		w.join("a", 1)
		w.join("b", 2)
		w.raise = true
		local c = w.join("c", 3)
		t.expect(#w.teleports).toBe(1)
		w.heartbeat(0.5)
		t.expect(#w.teleports).toBe(1)
		w.heartbeat(0.5)
		t.expect(#w.teleports).toBe(2)
		t.expect(w.teleports[2].players).toEqual({ c })
		w.heartbeat(5)
		t.expect(#w.teleports).toBe(2)
		clean(w)
	end)

	it("a refused player who leaves before the retry is not sent again", function()
		local w = make({ "invaders" }, { id = "srv-2" })
		w.answer({ title = "invaders", mode = "pair", cap = 2 })
		w.join("a", 1)
		w.join("b", 2)
		w.raise = true
		local c = w.join("c", 3)
		t.expect(#w.teleports).toBe(1)
		w.leave(c)
		w.heartbeat(5)
		t.expect(#w.teleports).toBe(1)
		t.expect(#w.kicks).toBe(0)
		clean(w)
	end)

	it("with no portal id a refused player is kicked at once, and nothing is teleported", function()
		local w = make({ "pickman" }, { id = "", attrs = { GamesPlaceId = 200 }, present = { "ann" } })
		t.expect(#w.teleports).toBe(0)
		t.expect(#w.kicks).toBe(1)
		t.expect(w.kicks[1].message).toBe(Hosted.KICK.unknown)
		clean(w)
	end)

	it(
		"in Studio with no reserved server id it hosts the StudioGame attribute's game solo at the table's solo cap",
		function()
			local w = make(
				{ "pickman" },
				{ id = "", studio = true, attrs = { StudioGame = "pickman" }, present = { "ann" } }
			)
			t.expect(#w.gets).toBe(0)
			t.expect(`{w.starts[1].game} {w.starts[1].mode} {w.starts[1].cap}`)
				.toBe(`pickman solo {GameTable.cap("pickman", "solo")}`)
			t.expect(table.concat(w.heard, " ")).toBe("pickman:ann")
			clean(w)
		end
	)

	it("in Studio with no StudioGame, or one this place does not hold, everyone is refused", function()
		for _, attrs in { {}, { StudioGame = "snake" }, { StudioGame = "tetris" } } :: { any } do
			local w = make({ "pickman" }, { id = "", studio = true, attrs = attrs, present = { "ann" } })
			t.expect(#w.starts).toBe(0)
			t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
			clean(w)
		end
	end)

	it("outside Studio the StudioGame attribute is ignored", function()
		local w = make(
			{ "pickman" },
			{ id = "", attrs = { StudioGame = "pickman", PortalPlaceId = 100 }, present = { "ann" } }
		)
		t.expect(#w.starts).toBe(0)
		t.expect(w.byName("ann"):GetAttribute("ArcadeRefused")).toBe("unknown")
		clean(w)
	end)

	it("start twice listens once: one arrival is one decision", function()
		local w = make({ "invaders" }, { id = "srv-2" })
		w.Host.start({})
		w.answer({ title = "invaders", mode = "pair", cap = 2 })
		w.join("a", 1)
		w.join("b", 2)
		t.expect(table.concat(w.heard, " ")).toBe("invaders:a invaders:b")
		t.expect(#w.gets).toBe(1)
		clean(w)
	end)

	it("nothing a client sends decides: no join data is read and the code names no TeleportData", function()
		local w = make({ "pickman" }, { id = "srv-1", present = { "ann" } })
		w.join("bob", 2)
		w.answer({ title = "pickman", mode = "solo", cap = SOLO })
		t.expect(w.joinReads).toBe(0)
		local src = code(SOURCE :: string)
		t.expect((string.find(src, "TeleportData", 1, true))).toBe(nil)
		t.expect((string.find(src, "GetJoinData", 1, true))).toBe(nil)
		t.expect((string.find(src, "OnServerEvent", 1, true))).toBe(nil)
		clean(w)
	end)
end)
