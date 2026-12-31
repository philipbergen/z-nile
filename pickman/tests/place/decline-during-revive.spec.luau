--!strict
-- d0412 (R0125 code review 001 F1): a decline made while a revive's write is under way is applied after it, also
-- when that write finds no revive held or cannot tell: the run ends at the next step, and no purchase screen opens
-- (no Roblox prompt live, no test screen in test mode) and nothing holds the countdown. The game place's real
-- Continues source, from the built place, on c0202's stub engine (copied from its offer.spec).
-- Narrowed by c0649 (2026-12-17): each Pickman path is today's or f0568's namespaced one, through @tests/lib/moved;
-- every check is unchanged.
local Maze = require("@logic/Maze")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Prices = require("@arcade/Prices")
local Session = require("@logic/Session")
local Travel = require("@arcade/Logic/Travel")
local luau = require("@lune/luau")
local moved = require("@tests/lib/moved")
local place = require("@tests/lib/place")
local rng = require("@tests/lib/rng")
local t = require("@tests/lib/t")

local gamePlace = place.load()

local function sourceAt(root: any, path: { string }): string
	local node: any = moved.find(root, path)
	assert(node, `no {table.concat(path, ".")}`)
	return node.Source
end

-- the library as each place builds it (ServerStorage.Arcade), and pickman's adapters from their places
local CATALOG = sourceAt(gamePlace, { "ServerStorage", "Arcade", "Catalog" })
local WALLET = sourceAt(gamePlace, { "ServerStorage", "Arcade", "Wallet" })
local RECEIPTS = sourceAt(gamePlace, { "ServerStorage", "Arcade", "Receipts" })
local CONTINUES = sourceAt(gamePlace, { "ServerScriptService", "Server", "Continues" })

local NOW = 1792108800
local STORE, TEST_STORE = "PaidPlay", "PaidPlayTest" -- Pickman's records (f0145's names, f0201's catalog)
local PLAY_ID, REVIVE_ID = 101, 102 -- Pickman's two products (PlayProductId, ContinueProductId)
local GAME_PLACE, LOBBY_PLACE = 777, 555
local IDS: { [string]: number } = {
	PlayProductId = PLAY_ID,
	ContinueProductId = REVIVE_ID,
	SnakePlayProductId = 201,
	SnakeReviveProductId = 202,
	InvadersPlayProductId = 301,
	InvadersReviveProductId = 302,
	AsteroidsPlayProductId = 401,
	AsteroidsReviveProductId = 402,
}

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

local function enumProxy(): any
	return setmetatable({}, {
		__index = function(self: any, group: string): any
			local g = setmetatable({}, {
				__index = function(gs: any, item: string): any
					local v = `{group}.{item}`
					rawset(gs, item, v)
					return v
				end,
			})
			rawset(self, group, g)
			return g
		end,
	})
end

local function resume(co: thread, ...: any)
	local ok, err = coroutine.resume(co, ...)
	if not ok then
		error(debug.traceback(co, tostring(err)), 0)
	end
end

-- A server on a stub engine. `shared` (another world) shares its DataStores and its MemoryStore pass map, as two
-- servers of one experience do: the portal and Pickman's game place, say. In-memory DataStores whose calls can be
-- held (they yield until w.release()), a MemoryStore pass map, players, Marketplace prompts and ProcessReceipt, a
-- Remotes folder whose remotes the adapters make at run time, a TeleportService that records teleports, and a task
-- library whose spawned threads run at once and whose delays run on w.advance(seconds) (those due) or w.elapse() (all).
local function world(mode: any?, shared: any?): any
	local w: any = {}
	local enum = enumProxy()
	local players: { any } = {}
	local added, removing = signal(), signal()
	local finished = signal()
	local initFailed = signal()
	local guid = 0
	w.stores = if shared then shared.stores else {} :: { [string]: { [string]: any } }
	w.passes = if shared then shared.passes else {} :: { [string]: any }
	w.held = {} :: { thread }
	w.hold = { update = false, get = false }
	w.fail = { update = false, get = false, passGet = false, teleport = false }
	w.writes, w.reads = 0, 0
	w.onUpdate = nil :: (() -> ())?
	w.clock = 0
	w.now = NOW
	w.prompts = {} :: { { player: any, id: number } }
	w.sent = {} :: { { remote: string, player: any, args: { any } } }
	w.teleports = {} :: { { destination: number, player: any } }
	w.kicks = {} :: { { player: any, message: string } }
	w.delayed = {} :: { { due: number, fn: (...any) -> (), args: { any } } }
	w.receiptSetters = 0 -- how many times ProcessReceipt was assigned
	w.attributes = { PaidPlay = mode, GamePlaceId = GAME_PLACE, LobbyPlaceId = LOBBY_PLACE }
	for k, v in IDS do
		w.attributes[k] = v
	end

	local function storeOf(name: string): { [string]: any }
		local s = w.stores[name]
		if s == nil then
			s = {}
			w.stores[name] = s
		end
		return s
	end
	local function hold(which: string)
		if w.hold[which] then
			w.hold[which] = false
			table.insert(w.held, coroutine.running())
			coroutine.yield()
		end
	end

	-- instances: a Name, children by name, a Parent that files them under it
	local function node(class: string): any
		local children: { [string]: any } = {}
		local n: any = { ClassName = class, children = children }
		n.FindFirstChild = function(_: any, name: string): any
			return children[name]
		end
		n.WaitForChild = function(_: any, name: string): any
			return assert(children[name], `no child {name}`)
		end
		if class == "RemoteEvent" then
			n.OnServerEvent = signal()
			n.FireClient = function(self: any, player: any, ...: any)
				table.insert(w.sent, { remote = self.Name, player = player, args = { ... } })
			end
			n.FireAllClients = function() end
		end
		return setmetatable({}, {
			__index = n,
			__newindex = function(self: any, key: string, value: any)
				if key == "Parent" then
					value.children[n.Name] = self
				end
				n[key] = value
			end,
		})
	end
	local replicated = node("ReplicatedStorage")
	local remotes = node("Folder")
	remotes.Name = "Remotes"
	-- c0649: the remotes folder sits where the built game place has it, in ReplicatedStorage or in f0568's
	-- ReplicatedStorage.Pickman
	local _, remotesAt = moved.resolve(gamePlace, { "ReplicatedStorage", "Remotes" })
	if remotesAt ~= nil and remotesAt[2] == "Pickman" then
		local pickman = node("Folder")
		pickman.Name = "Pickman"
		pickman.Parent = replicated
		remotes.Parent = pickman
	else
		remotes.Parent = replicated
	end
	for _, name in { "StartGame", "Status", "Ready", "Intent", "Snapshot", "ToLobby", "LobbyStatus" } do
		local r = node("RemoteEvent")
		r.Name = name
		r.Parent = remotes
	end

	local marketplace: any = setmetatable({
		PromptProductPurchase = function(_: any, player: any, id: number)
			table.insert(w.prompts, { player = player, id = id })
		end,
		PromptProductPurchaseFinished = finished,
	}, {
		__newindex = function(self: any, key: string, value: any)
			if key == "ProcessReceipt" then
				w.receiptSetters += 1
			end
			rawset(self, key, value)
		end,
	})
	local services: { [string]: any } = {
		DataStoreService = {
			GetDataStore = function(_: any, name: string): any
				local held = storeOf(name)
				return {
					UpdateAsync = function(_: any, key: string, fn: (any) -> any): any
						w.writes += 1
						local during = w.onUpdate -- runs once, at the start of the next write (before it is held)
						if during then
							w.onUpdate = nil
							during()
						end
						hold("update")
						if w.fail.update then
							error("store down", 0)
						end
						local value = fn(held[key])
						if value ~= nil then
							held[key] = value
						end
						return value
					end,
					GetAsync = function(_: any, key: string): any
						w.reads += 1
						local value = held[key] -- what the store held when the read began: a held read returns it
						hold("get")
						if w.fail.get then
							error("store down", 0)
						end
						return value
					end,
				}
			end,
		},
		MemoryStoreService = {
			GetHashMap = function(_: any, name: string): any
				assert(name == "PaidPlayPass", name)
				return {
					SetAsync = function(_: any, key: string, value: any, _ttl: number)
						w.passes[key] = value
					end,
					GetAsync = function(_: any, key: string): any
						if w.fail.passGet then
							error("memory store down", 0)
						end
						return w.passes[key]
					end,
					RemoveAsync = function(_: any, key: string)
						w.passes[key] = nil
					end,
				}
			end,
		},
		HttpService = {
			GenerateGUID = function(_: any, _braces: boolean?): string
				guid += 1
				return `guid{guid}`
			end,
		},
		MarketplaceService = marketplace,
		Players = {
			PlayerAdded = added,
			PlayerRemoving = removing,
			GetPlayers = function(): { any }
				return table.clone(players)
			end,
			GetPlayerByUserId = function(_: any, id: number): any
				for _, p in players do
					if p.UserId == id then
						return p
					end
				end
				return nil
			end,
		},
		ReplicatedStorage = replicated,
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				return w.attributes[name]
			end,
		},
		TeleportService = {
			TeleportAsync = function(_: any, destination: number, list: { any })
				table.insert(w.teleports, { destination = destination, player = list[1] })
				if w.fail.teleport then
					error("teleport failed", 0)
				end
			end,
			TeleportInitFailed = initFailed,
		},
		RunService = { Heartbeat = signal() } :: any, -- no IsStudio: not Studio (status.spec's cases set one)
	}
	local loaded: { [string]: any } = {}
	local env: { [string]: any } = {}
	local function load(name: string, src: string): any
		if loaded[name] == nil then
			loaded[name] = luau.load(src, { environment = env, debugName = name })()
		end
		return loaded[name]
	end
	env.game = {
		GetService = function(_: any, name: string): any
			return assert(services[name], `service {name}`)
		end,
	}
	env.Enum = enum
	env.require = function(spec: string): any
		if spec == "./Catalog" then
			return load("Catalog", CATALOG)
		elseif spec == "./Wallet" or spec == "@game/ServerStorage/Arcade/Wallet" then
			return load("Wallet", WALLET)
		elseif spec == "@game/ServerStorage/Arcade/Receipts" then
			return load("Receipts", RECEIPTS)
		elseif spec == "@game/ReplicatedStorage/Arcade/Logic/PaidPlay" then
			return PaidPlay
		elseif spec == "@game/ReplicatedStorage/Arcade/Prices" then
			return Prices
		elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Travel" then
			return Travel
		end
		local name = moved.logic(spec)
		if name then
			return (require :: any)("@logic/" .. name)
		end
		error(`stub: no module for require("{spec}")`, 0)
	end
	env.Instance = {
		new = function(class: string): any
			assert(class == "Folder" or class == "RemoteEvent", class)
			return node(class)
		end,
	}
	env.os = {
		time = function(): number
			return w.now
		end,
		clock = function(): number
			return w.clock
		end,
	}
	env.task = {
		spawn = function(fn: any, ...: any)
			if type(fn) == "thread" then
				resume(fn, ...)
			else
				resume(coroutine.create(fn), ...)
			end
		end,
		delay = function(seconds: number, fn: (...any) -> (), ...: any)
			table.insert(w.delayed, { due = w.clock + seconds, fn = fn, args = { ... } })
		end,
		defer = function(fn: any, ...: any)
			env.task.spawn(fn, ...)
		end,
		wait = function(seconds: number?): number
			local co = coroutine.running()
			table.insert(w.delayed, {
				due = w.clock + (seconds or 0),
				fn = function()
					resume(co, seconds or 0)
				end,
				args = {},
			})
			return coroutine.yield()
		end,
	}
	-- resumes the oldest held store call
	w.release = function()
		local co = table.remove(w.held, 1)
		assert(co, "nothing held")
		resume(co)
	end
	-- moves the clock and runs the delays due by then
	w.advance = function(seconds: number)
		w.clock += seconds
		local due: { any }, later: { any } = {}, {}
		for _, d in w.delayed do
			table.insert(if d.due <= w.clock then due else later, d)
		end
		w.delayed = later
		for _, d in due do
			resume(coroutine.create(d.fn), table.unpack(d.args))
		end
	end
	w.player = function(userId: number): any
		local p: any = { UserId = userId, Parent = {}, Name = `P{userId}` }
		p.Kick = function(_: any, message: string)
			table.insert(w.kicks, { player = p, message = message })
			w.leave(p)
		end
		table.insert(players, p)
		resume(coroutine.create(function()
			added.fire(p)
		end))
		return p
	end
	w.leave = function(p: any)
		p.Parent = nil
		local i = table.find(players, p)
		if i then
			table.remove(players, i)
		end
		removing.fire(p)
	end
	w.removing = removing
	w.service = function(name: string): any -- a stub service, which a case may change
		return assert(services[name], `service {name}`)
	end
	w.wallet = function(): any
		return load("Wallet", WALLET)
	end
	w.receipts = function(): any
		return load("Receipts", RECEIPTS)
	end
	w.load = function(name: string, src: string): any
		return load(name, src)
	end
	w.receipt = function(userId: number, productId: number, purchaseId: string): any
		return marketplace.ProcessReceipt({
			PlayerId = userId,
			ProductId = productId,
			PurchaseId = purchaseId,
		})
	end
	w.finished = function(userId: number, productId: number, bought: boolean)
		finished.fire(userId, productId, bought)
	end
	w.initFailed = function(p: any)
		initFailed.fire(p)
	end
	w.remote = function(name: string): any
		local r = remotes:FindFirstChild(name)
		if r == nil then
			local folder = replicated:FindFirstChild("ArcadePaidPlay")
			r = folder and folder:FindFirstChild(name)
		end
		return assert(r, `no remote {name}`)
	end
	-- the library's test screen's answer, as the client sends it
	w.answer = function(p: any, what: any)
		w.remote("TestPurchase").OnServerEvent.fire(p, what)
	end
	w.sentOn = function(remote: string, p: any): { { any } }
		local out = {}
		for _, s in w.sent do
			if s.remote == remote and s.player == p then
				table.insert(out, s.args)
			end
		end
		return out
	end
	w.record = function(storeName: string, userId: number): any
		return storeOf(storeName)[tostring(userId)]
	end
	w.seed = function(storeName: string, userId: number, value: any)
		storeOf(storeName)[tostring(userId)] = value
	end
	return w
end

-- the game place with one player (user 7) whose session exists; `setup` runs before the place boots
local function arrive(mode: any?, setup: ((any) -> ())?, shared: any?): any
	local w = world(mode, shared)
	local p = w.player(7)
	local s = Session.new(
		Maze.parse({ "#######", "#..P..#", "#######" }, "corridor"),
		rng.session(1),
		Session.GAME_CONFIG
	)
	Session.join(s, "7")
	if setup then
		setup(w) -- before the place boots: the attributes are read once, at Receipts.start
	end
	local continues = w.load("Continues", CONTINUES)
	local arrived = continues.start(function(player: any): Session.Session?
		return if player == p and p.Parent ~= nil then s else nil
	end)
	-- as Sessions does: a departing player's run ends its offer (f0145's Session.depart)
	w.removing:Connect(function(player: any)
		if player == p then
			Session.depart(s, "7")
		end
	end)
	arrived(p, s)
	return { w = w, s = s, p = p, arrived = arrived, continues = continues }
end

-- runs a session's member to its last life's end: the offer when it is on, else the game over
local function lose(s: Session.Session)
	for _ = 1, 3 do
		for _ = 1, 400 do
			if Session.frame(s, "7").play.phase == "playing" then
				break
			end
			Session.step(s)
		end
		Session.kill(s, "7")
		Session.step(s)
	end
	for _ = 1, 400 do
		if Session.offering(s, "7") or Session.isOver(s, "7") then
			break
		end
		Session.step(s)
	end
end

-- the game place with user 7 in the continue offer
local function offer(mode: any?, setup: ((any) -> ())?): any
	local a = arrive(mode, setup)
	lose(a.s)
	return a
end

local function sendContinue(a: any, what: string)
	resume(coroutine.create(function()
		a.w.remote("Continue").OnServerEvent.fire(a.p, what)
	end))
end

local function holding(a: any): boolean
	return Session.holding(a.s, "7")
end

-- user 7 in the offer, the record seen holding one revive; ask, then decline while the write is held; the write
-- then finds none (`how` "none": the store holds none by then) or fails (`how` "fails": the library cannot tell)
local function declinedDuringWrite(mode: string, how: string): any
	local storeName = if mode == "test" then TEST_STORE else STORE
	local a = offer(mode, function(w: any)
		w.seed(storeName, 7, { free = NOW - 60, plays = 1, continues = 1, receipts = {} })
	end)
	if how == "none" then
		a.w.seed(storeName, 7, { free = NOW - 60, plays = 0, continues = 0, receipts = {} })
	end
	a.w.hold.update = true
	sendContinue(a, "ask")
	t.expect(holding(a)).toBe(true) -- the write holds the countdown
	sendContinue(a, "decline")
	if how == "fails" then
		a.w.fail.update = true
	end
	a.w.release()
	return a
end

local function expectDeclined(a: any)
	t.expect(#a.w.prompts).toBe(0)
	t.expect(#a.w.sentOn("TestPurchase", a.p)).toBe(0)
	t.expect(holding(a)).toBe(false)
	Session.step(a.s)
	t.expect(Session.isOver(a.s, "7")).toBe(true)
end

return t.spec("d0412 a decline during a revive's write is applied whatever the write found", function(it)
	it("live: a decline during a write that finds none held opens no prompt, and the run ends", function()
		expectDeclined(declinedDuringWrite("live", "none"))
	end)

	it("live: a decline during a write that fails opens no prompt, and the run ends", function()
		expectDeclined(declinedDuringWrite("live", "fails"))
	end)

	it(
		"test: a decline during a write that finds none held opens no test screen, and the run ends",
		function()
			expectDeclined(declinedDuringWrite("test", "none"))
		end
	)

	it("test: a decline during a write that fails opens no test screen, and the run ends", function()
		expectDeclined(declinedDuringWrite("test", "fails"))
	end)
end)
