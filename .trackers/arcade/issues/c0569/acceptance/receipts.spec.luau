--!strict
-- c0569 AC1: Receipts.start keeps its one install (ProcessReceipt, ArcadePaidPlay/TestPurchase, remote/marketplace/
-- player connections, returning true first and false after), while each later call adds any non-nil granted and
-- closed handlers to the registered sets (deduped by function identity). Dispatch spawns each handler in
-- registration order, checks player presence before each spawn, snapshots the loop bound at entry, and isolates
-- yields and errors via task.spawn so every caller receives events and filters for its own titles and kinds.
local PaidPlay = require("@logic/PaidPlay")
local Prices = require("@shared/Prices")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local function source(service: string, name: string): string
	local node = (built :: any):GetService(service):FindFirstChild("Arcade"):FindFirstChild(name)
	assert(node, `no {service}.Arcade.{name}`)
	return node.Source
end
local CATALOG = source("ServerStorage", "Catalog")
local WALLET = source("ServerStorage", "Wallet")
local RECEIPTS = source("ServerStorage", "Receipts")

local NOW = 1792108800
local IDS: { [string]: number } = {
	PlayProductId = 101,
	ContinueProductId = 102,
	SnakePlayProductId = 201,
	SnakeReviveProductId = 202,
	InvadersPlayProductId = 301,
	InvadersReviveProductId = 302,
	AsteroidsPlayProductId = 401,
	AsteroidsReviveProductId = 402,
}

type Signal = { Connect: (any, (...any) -> ()) -> (), fire: (...any) -> (), connections: () -> number }
local function signal(): Signal
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
		end,
		fire = function(...: any)
			for _, fn in fns do
				fn(...)
			end
		end,
		connections = function(): number
			return #fns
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

local function world(mode: any?): any
	local w: any = {}
	local players: { any } = {}
	local removing = signal()
	local finished = signal()
	local guid = 0
	local remotes: { [string]: any } = {}
	local folders: { [string]: any } = {}
	w.stores = {} :: { [string]: { [string]: any } }
	w.passes = {} :: { [string]: any }
	w.spawnErrors = {} :: { string }
	w.prompts = {} :: { { player: any, id: number } }
	w.sent = {} :: { { player: any, args: { any } } }
	w.removing = removing
	w.finished = finished
	w.attributes = { PaidPlay = mode }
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

	local marketplace: any = {
		PromptProductPurchase = function(_: any, player: any, id: number)
			table.insert(w.prompts, { player = player, id = id })
		end,
		PromptProductPurchaseFinished = finished,
		ProcessReceipt = nil,
	}
	local function makeRemote(name: string): any
		local r: any = { Name = name, ClassName = "RemoteEvent", OnServerEvent = signal() }
		r.FireClient = function(_: any, player: any, ...: any)
			table.insert(w.sent, { player = player, args = { ... } })
		end
		remotes[name] = r
		return r
	end
	local replicated: any = {
		FindFirstChild = function(_: any, name: string): any
			return folders[name]
		end,
	}
	local services: { [string]: any } = {
		DataStoreService = {
			GetDataStore = function(_: any, name: string): any
				local held = storeOf(name)
				return {
					UpdateAsync = function(_: any, key: string, fn: (any) -> any): any
						local value = fn(held[key])
						if value ~= nil then
							held[key] = value
						end
						return value
					end,
					GetAsync = function(_: any, key: string): any
						return held[key]
					end,
				}
			end,
		},
		MemoryStoreService = {
			GetHashMap = function(_: any, _name: string): any
				return {
					SetAsync = function(_: any, key: string, value: any, _ttl: number)
						w.passes[key] = value
					end,
					GetAsync = function(_: any, key: string): any
						return w.passes[key]
					end,
					RemoveAsync = function(_: any, key: string)
						w.passes[key] = nil
					end,
				}
			end,
		},
		HttpService = {
			GenerateGUID = function(_: any, _braces: boolean): string
				guid += 1
				return `guid{guid}`
			end,
		},
		MarketplaceService = marketplace,
		Players = {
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
	env.Enum = enumProxy()
	env.require = function(spec: string): any
		if spec == "./Catalog" then
			return load("Catalog", CATALOG)
		elseif spec == "./Wallet" then
			return load("Wallet", WALLET)
		elseif spec == "@game/ReplicatedStorage/Arcade/Logic/PaidPlay" then
			return PaidPlay
		elseif spec == "@game/ReplicatedStorage/Arcade/Prices" then
			return Prices
		end
		error(`stub: no module for require("{spec}")`, 0)
	end
	env.Instance = {
		new = function(class: string): any
			local made: any = nil
			local props: { [string]: any } = {}
			return setmetatable({}, {
				__newindex = function(_: any, key: string, value: any)
					props[key] = value
					if key == "Parent" then
						if class == "Folder" then
							made = { Name = props.Name, ClassName = "Folder" }
							local children: { [string]: any } = {}
							made.FindFirstChild = function(_: any, n: string): any
								return children[n]
							end
							made.children = children
							folders[props.Name] = made
						elseif class == "RemoteEvent" then
							made = makeRemote(props.Name)
							value.children[props.Name] = made
						else
							error(`stub: Instance.new("{class}")`, 0)
						end
					end
				end,
				__index = function(_: any, key: string): any
					if made then
						return made[key]
					end
					return props[key]
				end,
			})
		end,
	}
	env.os = {
		time = function(): number
			return NOW
		end,
		clock = function(): number
			return 0
		end,
	}
	-- Mirrors Roblox task.spawn: runs immediately up to the first yield and isolates errors to the spawned thread.
	env.task = {
		spawn = function(fn: any, ...: any)
			local co = if type(fn) == "thread" then fn else coroutine.create(fn)
			local ok, err = coroutine.resume(co, ...)
			if not ok then
				table.insert(w.spawnErrors, tostring(err))
			end
		end,
		delay = function(_seconds: number, _fn: () -> ()) end,
		defer = function(fn: any, ...: any)
			env.task.spawn(fn, ...)
		end,
	}

	w.marketplace = marketplace
	w.player = function(userId: number): any
		local p: any = { UserId = userId, Parent = {}, Name = `P{userId}` }
		table.insert(players, p)
		return p
	end
	w.receipts = function(): any
		return load("Receipts", RECEIPTS)
	end
	w.receipt = function(userId: number, productId: number, purchaseId: string): any
		return marketplace.ProcessReceipt({
			PlayerId = userId,
			ProductId = productId,
			PurchaseId = purchaseId,
		})
	end
	w.answer = function(p: any, what: string)
		local r = remotes.TestPurchase
		assert(r, "no TestPurchase remote")
		r.OnServerEvent.fire(p, what)
	end
	w.remote = function(name: string): any
		return remotes[name]
	end
	w.folder = function(name: string): any
		return folders[name]
	end
	w.record = function(storeName: string, userId: number): PaidPlay.Record
		return PaidPlay.record(storeOf(storeName)[tostring(userId)])
	end
	return w
end

local GRANTED = "ProductPurchaseDecision.PurchaseGranted"

return t.spec("c0569 Receipts once per place", function(it)
	it(
		"first start installs once and returns true while later starts return false and add handlers without reinstalling",
		function()
			local w = world("live")
			local p = w.player(7)
			local r = w.receipts()
			local log: { string } = {}

			t.expect(r.start({
				granted = function(_pl: any, name: string, kind: string)
					table.insert(log, `g1:{name}:{kind}`)
				end,
				closed = function(_pl: any, name: string, kind: string, bought: boolean)
					table.insert(log, `c1:{name}:{kind}:{bought}`)
				end,
			})).toBe(true)

			local process = w.marketplace.ProcessReceipt
			local folder = w.folder("ArcadePaidPlay")
			local remote = w.remote("TestPurchase")
			local finishedCount = w.finished.connections()
			local removingCount = w.removing.connections()
			t.expect(type(process)).toBe("function")
			t.expect(folder ~= nil).toBe(true)
			t.expect(remote ~= nil).toBe(true)

			t.expect(r.start({
				granted = function(_pl: any, name: string, kind: string)
					table.insert(log, `g2:{name}:{kind}`)
				end,
				closed = function(_pl: any, name: string, kind: string, bought: boolean)
					table.insert(log, `c2:{name}:{kind}:{bought}`)
				end,
			})).toBe(false)

			t.expect(w.marketplace.ProcessReceipt).toBe(process)
			t.expect(w.folder("ArcadePaidPlay")).toBe(folder)
			t.expect(w.remote("TestPurchase")).toBe(remote)
			t.expect(remote.OnServerEvent.connections()).toBe(1)
			t.expect(w.finished.connections()).toBe(finishedCount)
			t.expect(w.removing.connections()).toBe(removingCount)

			t.expect(w.receipt(p.UserId, 102, "r-1")).toBe(GRANTED)
			w.finished.fire(p.UserId, 102, false)
			t.expect(log).toEqual({
				"g1:pickman:revive",
				"g2:pickman:revive",
				"c1:pickman:revive:false",
				"c2:pickman:revive:false",
			})
			t.expect(w.spawnErrors).toEqual({})
		end
	)

	it("each caller filters for its own title and kind across live receipts and prompt closes", function()
		local w = world("live")
		local p = w.player(7)
		local r = w.receipts()
		local snakeLog: { string } = {}
		local pickmanLog: { string } = {}

		-- Snake installs first; Pickman calls start second (previously dropped)
		t.expect(r.start({
			granted = function(_pl: any, name: string, kind: string)
				if name == "snake" and kind == "play" then
					table.insert(snakeLog, "granted")
				end
			end,
			closed = function(_pl: any, name: string, kind: string, bought: boolean)
				if name == "snake" and kind == "play" then
					table.insert(snakeLog, `closed:{bought}`)
				end
			end,
		})).toBe(true)
		t.expect(r.start({
			granted = function(_pl: any, name: string, kind: string)
				if name == "pickman" and kind == "revive" then
					table.insert(pickmanLog, "granted")
				end
			end,
			closed = function(_pl: any, name: string, kind: string, bought: boolean)
				if name == "pickman" and kind == "revive" then
					table.insert(pickmanLog, `closed:{bought}`)
				end
			end,
		})).toBe(false)

		t.expect(w.receipt(p.UserId, 102, "rv-1")).toBe(GRANTED)
		w.finished.fire(p.UserId, 102, true)
		t.expect(w.receipt(p.UserId, 201, "sp-1")).toBe(GRANTED)
		w.finished.fire(p.UserId, 201, false)
		t.expect(w.receipt(p.UserId, 301, "ip-1")).toBe(GRANTED)

		t.expect(pickmanLog).toEqual({ "granted", "closed:true" })
		t.expect(snakeLog).toEqual({ "granted", "closed:false" })
		t.expect(w.record("PaidPlay", 7).revives).toBe(1)
		t.expect(w.record("SnakePaidPlay", 7).plays).toBe(1)
		t.expect(w.record("InvadersPaidPlay", 7).plays).toBe(1)
	end)

	it("a test purchase confirm spawns all registered closed handlers before any granted handler", function()
		local w = world(nil)
		local p = w.player(7)
		local r = w.receipts()
		local order: { string } = {}

		t.expect(r.start({
			granted = function(_pl: any, name: string, kind: string)
				table.insert(order, `g1:{name}:{kind}`)
			end,
			closed = function(_pl: any, name: string, kind: string, bought: boolean)
				table.insert(order, `c1:{name}:{kind}:{bought}`)
			end,
		})).toBe(true)
		t.expect(r.start({
			granted = function(_pl: any, name: string, kind: string)
				table.insert(order, `g2:{name}:{kind}`)
			end,
			closed = function(_pl: any, name: string, kind: string, bought: boolean)
				table.insert(order, `c2:{name}:{kind}:{bought}`)
			end,
		})).toBe(false)

		t.expect(r.ask(p, "pickman", "revive")).toBe(true)
		w.answer(p, "confirm")
		t.expect(order).toEqual({
			"c1:pickman:revive:true",
			"c2:pickman:revive:true",
			"g1:pickman:revive",
			"g2:pickman:revive",
		})
		t.expect(w.record("PaidPlayTest", 7).revives).toBe(1)
	end)

	it(
		"a nil, empty, or partial start call keeps existing handlers and adds only the non-nil ones",
		function()
			local w = world("live")
			local p = w.player(7)
			local r = w.receipts()
			local log: { string } = {}

			t.expect(r.start({
				granted = function()
					table.insert(log, "g1")
				end,
			})).toBe(true)
			t.expect(r.start(nil)).toBe(false)
			t.expect(r.start({})).toBe(false)
			t.expect(r.start({
				closed = function()
					table.insert(log, "c2")
				end,
			})).toBe(false)
			t.expect(r.start({
				granted = function()
					table.insert(log, "g3")
				end,
				closed = function()
					table.insert(log, "c3")
				end,
			})).toBe(false)

			w.receipt(p.UserId, 102, "p-1")
			w.finished.fire(p.UserId, 102, true)
			t.expect(log).toEqual({ "g1", "g3", "c2", "c3" })
		end
	)

	it(
		"the same granted or closed function passed more than once is registered once and runs once",
		function()
			local w = world(nil)
			local p = w.player(7)
			local r = w.receipts()
			local log: { string } = {}

			local function g1()
				table.insert(log, "g1")
			end
			local function c1()
				table.insert(log, "c1")
			end
			local function g2()
				table.insert(log, "g2")
			end

			t.expect(r.start({ granted = g1, closed = c1 })).toBe(true)
			t.expect(r.start({ granted = g1, closed = c1 })).toBe(false)
			t.expect(r.start({ granted = g2 })).toBe(false)

			r.ask(p, "pickman", "revive")
			w.answer(p, "confirm")
			t.expect(log).toEqual({ "c1", "g1", "g2" })
		end
	)

	it("a handler that yields does not block later handlers from running", function()
		local w = world("live")
		local p = w.player(7)
		local r = w.receipts()
		local log: { string } = {}
		local held: thread? = nil

		t.expect(r.start({
			granted = function()
				table.insert(log, "g1-start")
				held = coroutine.running()
				coroutine.yield()
				table.insert(log, "g1-end")
			end,
			closed = function()
				table.insert(log, "c1-start")
				coroutine.yield()
				table.insert(log, "c1-end")
			end,
		})).toBe(true)
		t.expect(r.start({
			granted = function()
				table.insert(log, "g2")
			end,
			closed = function()
				table.insert(log, "c2")
			end,
		})).toBe(false)

		w.receipt(p.UserId, 102, "y-1")
		t.expect(log).toEqual({ "g1-start", "g2" })
		local co = assert(held, "g1 did not yield")
		local ok = coroutine.resume(co)
		t.expect(ok).toBe(true)
		t.expect(log).toEqual({ "g1-start", "g2", "g1-end" })

		w.finished.fire(p.UserId, 102, false)
		t.expect(log).toEqual({ "g1-start", "g2", "g1-end", "c1-start", "c2" })
	end)

	it("a handler that throws does not stop later handlers from running", function()
		local w = world("live")
		local p = w.player(7)
		local r = w.receipts()
		local log: { string } = {}

		t.expect(r.start({
			granted = function()
				table.insert(log, "g1")
				error("boom-grant", 0)
			end,
			closed = function()
				table.insert(log, "c1")
				error("boom-close", 0)
			end,
		})).toBe(true)
		t.expect(r.start({
			granted = function()
				table.insert(log, "g2")
			end,
			closed = function()
				table.insert(log, "c2")
			end,
		})).toBe(false)

		w.receipt(p.UserId, 102, "e-1")
		w.finished.fire(p.UserId, 102, false)
		t.expect(log).toEqual({ "g1", "g2", "c1", "c2" })
		t.expect(#w.spawnErrors).toBe(2)
	end)

	it(
		"a handler added during dispatch does not run for the event in progress, but runs for the next",
		function()
			local w = world("live")
			local p = w.player(7)
			local r = w.receipts()
			local log: { string } = {}
			local added = false

			local function lateGrant()
				table.insert(log, "g-late")
			end
			local function lateClose()
				table.insert(log, "c-late")
			end

			t.expect(r.start({
				granted = function()
					table.insert(log, "g1")
					if not added then
						added = true
						r.start({ granted = lateGrant, closed = lateClose })
					end
				end,
				closed = function()
					table.insert(log, "c1")
				end,
			})).toBe(true)

			w.receipt(p.UserId, 102, "s-1")
			t.expect(log).toEqual({ "g1" })
			w.receipt(p.UserId, 102, "s-2")
			t.expect(log).toEqual({ "g1", "g1", "g-late" })
			w.finished.fire(p.UserId, 102, true)
			t.expect(log).toEqual({ "g1", "g1", "g-late", "c1", "c-late" })
		end
	)

	it(
		"if a player leaves during dispatch before a later handler runs, the later handler is skipped",
		function()
			local w = world("live")
			local p = w.player(7)
			local r = w.receipts()
			local log: { string } = {}

			t.expect(r.start({
				granted = function(pl: any)
					table.insert(log, "g1")
					pl.Parent = nil
				end,
				closed = function(pl: any)
					table.insert(log, "c1")
					pl.Parent = nil
				end,
			})).toBe(true)
			t.expect(r.start({
				granted = function()
					table.insert(log, "g2")
				end,
				closed = function()
					table.insert(log, "c2")
				end,
			})).toBe(false)

			w.receipt(p.UserId, 102, "l-1")
			t.expect(log).toEqual({ "g1" })

			p.Parent = {}
			w.finished.fire(p.UserId, 102, false)
			t.expect(log).toEqual({ "g1", "c1" })
		end
	)

	it(
		"unchanged purchase guards: ask errors before start and on unknown title, and duplicate receipt grants and notifies once",
		function()
			local w = world("live")
			local p = w.player(7)
			local r = w.receipts()
			local grants = 0

			t.expect(function()
				r.ask(p, "pickman", "play")
			end).toThrow("start")

			t.expect(r.start({
				granted = function()
					grants += 1
				end,
			})).toBe(true)
			t.expect(r.start({
				granted = function()
					grants += 1
				end,
			})).toBe(false)

			t.expect(function()
				r.ask(p, "tetris", "play")
			end).toThrow("no title")

			t.expect(w.receipt(p.UserId, 102, "dup-1")).toBe(GRANTED)
			t.expect(w.receipt(p.UserId, 102, "dup-1")).toBe(GRANTED)
			t.expect(w.record("PaidPlay", 7).revives).toBe(1)
			t.expect(grants).toBe(2)
		end
	)
end)
