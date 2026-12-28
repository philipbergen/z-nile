--!strict
-- f0222 AC10: behavioral stub-engine spec for src/server/init.luau and standalone bootstrap.
-- Verifies: zero load-time side effects, idempotent prompt start(context), invalid mode error,
-- unadmitted Ready/Input dropped, Heartbeat context.admitted gating after admission,
-- Wallet.arrive called even in closed mode, verdict=="back" with portalId>0 (delayed kick) and
-- portalId==0 (immediate kick) outside Studio and allowed in Studio, post-yield disconnect leak guard,
-- early-Ready buffering before Wallet.arrive completes, active PlayerRemoving -> CockpitSession.leave
-- freeing the solo slot at cap=1, and standalone bootstrap wiring (with task.spawn & GameTable).
local Classic = require("@logic/Classic")
local CockpitSession = require("@logic/CockpitSession")
local CockpitSnapshot = require("@logic/CockpitSnapshot")
local Field = require("@logic/Field")
local GameTable = require("@arcade/GameTable")
local HostLogic = require("@arcade/Logic/Host")
local Hosted = require("@arcade/Hosted")
local Pilot = require("@logic/Pilot")
local TwoPlayer = require("@logic/TwoPlayer")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local function signal(): any
	local fns: { (...any) -> () } = {}
	return {
		fns = fns,
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				local ok, err = coroutine.resume(coroutine.create(fn), ...)
				if not ok then
					error(err, 0)
				end
			end
		end,
	}
end

local function makeRemote(name: string): any
	return {
		Name = name,
		ClassName = "RemoteEvent",
		OnServerEvent = signal(),
		sent = {} :: { { player: any, args: { any } } },
		FireClient = function(self: any, player: any, ...: any)
			table.insert(self.sent, { player = player, args = { ... } })
		end,
	}
end

local function makeFolder(name: string, children: { [string]: any }): any
	local f: any = {
		Name = name,
		ClassName = "Folder",
		FindFirstChild = function(_: any, n: string): any
			return children[n]
		end,
		WaitForChild = function(_: any, n: string): any
			return assert(children[n], `{name}:WaitForChild("{n}") missing`)
		end,
	}
	return setmetatable(f, {
		__index = function(_: any, k: string): any
			return children[k]
		end,
	})
end

type WorldOpts = {
	mode: string?,
	cap: number?,
	isStudio: boolean?,
	walletMode: string?,
	portalId: number?,
	walletArrive: ((player: any, title: string) -> (string, any))?,
	holdArrive: boolean?,
}

local function makeServerWorld(opts: WorldOpts?)
	local o: WorldOpts = opts or {}
	local dm = place.load()
	local entryNode = dm:GetService("ServerStorage"):FindFirstChild("Games")
	entryNode = entryNode and entryNode:FindFirstChild("asteroids")
	t.expect(entryNode ~= nil and entryNode.ClassName).toBe("ModuleScript")

	local readyRemote = makeRemote("Ready")
	local inputRemote = makeRemote("Input")
	local snapshotRemote = makeRemote("Snapshot")
	local remotes = makeFolder("Remotes", {
		Ready = readyRemote,
		Input = inputRemote,
		Snapshot = snapshotRemote,
	})
	local asteroidsFolder = makeFolder("Asteroids", { Remotes = remotes })
	local rs = makeFolder("ReplicatedStorage", { Asteroids = asteroidsFolder })
	local sss = {
		GetAttribute = function(_: any, k: string): any
			if k == "PortalPlaceId" then
				return o.portalId or 0
			end
			return nil
		end,
	}
	local playerRemoving = signal()
	local heartbeat = signal()
	local walletArrives: { { player: any, title: string } } = {}
	local receiptsStarts = 0
	local teleports: { { dest: number, players: { any } } } = {}
	local pendingArrive: { [any]: () -> () } = {}
	local delayed: { () -> () } = {}
	local admittedSet: { [any]: boolean } = {}
	local admitListeners: { (any) -> () } = {}
	local context = {
		game = "asteroids",
		mode = o.mode or "solo",
		cap = o.cap or (if (o.mode or "solo") == "pair" then 2 else 8),
		admitted = function(p: any): boolean
			return admittedSet[p] == true and p.Parent ~= nil
		end,
		onAdmit = function(fn: (any) -> ())
			table.insert(admitListeners, fn)
		end,
	}

	local walletStub = {
		mode = function(_: string): string
			return o.walletMode or "test"
		end,
		arrive = function(player: any, title: string): (string, any)
			table.insert(walletArrives, { player = player, title = title })
			if o.holdArrive then
				local co = coroutine.running()
				pendingArrive[player] = function()
					coroutine.resume(co)
				end
				coroutine.yield()
			end
			if o.walletArrive then
				return o.walletArrive(player, title)
			end
			return "play", {}
		end,
	}

	local receiptsStub = {
		start = function(_: any?): boolean
			receiptsStarts += 1
			return true
		end,
	}

	local placesStub = {
		read = function(readFn: (string) -> any): any
			local portal = readFn("PortalPlaceId")
			if type(portal) == "number" and portal > 0 then
				return { Portal = portal }
			end
			return {}
		end,
	}

	local services: { [string]: any } = {
		ReplicatedStorage = rs,
		ServerScriptService = sss,
		Players = {
			PlayerRemoving = playerRemoving,
			GetPlayers = function()
				return {}
			end,
		},
		RunService = {
			Heartbeat = heartbeat,
			IsStudio = function(): boolean
				return o.isStudio == true
			end,
		},
		TeleportService = {
			TeleportAsync = function(_: any, dest: number, players: { any })
				table.insert(teleports, { dest = dest, players = players })
			end,
		},
	}

	local function makeNoopHandle(): any
		return setmetatable({}, {
			__index = function()
				return function()
					return nil
				end
			end,
		})
	end

	local function makeNoopModule(): any
		return setmetatable({
			start = function()
				return makeNoopHandle()
			end,
		}, {
			__index = function()
				return function()
					return nil
				end
			end,
		})
	end

	local SELF_PREFIX = "@self/"
	local SERVER_GAMES_PREFIX = "@game/ServerStorage/Games/asteroids/"
	local LOGIC_PREFIX = "@game/ReplicatedStorage/Asteroids/Logic/"
	local loadedCache: { [any]: any } = {}
	local env: { [string]: any } = {}
	env = {
		game = {
			GetService = function(_: any, name: string): any
				local svc = services[name]
				if svc ~= nil then
					return svc
				end
				return makeNoopModule()
			end,
		},
		os = os,
		math = math,
		table = table,
		string = string,
		type = type,
		tostring = tostring,
		tonumber = tonumber,
		pairs = pairs,
		ipairs = ipairs,
		next = next,
		pcall = pcall,
		error = error,
		assert = assert,
		warn = function() end,
		coroutine = coroutine,
		task = {
			spawn = function(fn: (...any) -> (), ...: any)
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				if not ok then
					error(err, 0)
				end
			end,
			delay = function(_: number, fn: () -> ())
				table.insert(delayed, fn)
			end,
		},
	}

	local function resolve(fromNode: any, spec: string): any
		if string.match(spec, "Arcade/Wallet$") ~= nil then
			return walletStub
		elseif string.match(spec, "Arcade/Receipts$") ~= nil then
			return receiptsStub
		elseif string.match(spec, "Arcade/Places$") ~= nil then
			return placesStub
		elseif string.match(spec, "Arcade/GameTable$") ~= nil then
			return GameTable
		elseif string.match(spec, "Arcade/Hosted$") ~= nil then
			return Hosted
		elseif string.match(spec, "Arcade/Logic/Host$") ~= nil then
			return HostLogic
		elseif string.match(spec, "Logic/Classic$") ~= nil then
			return Classic
		elseif string.match(spec, "Logic/TwoPlayer$") ~= nil then
			return TwoPlayer
		elseif string.match(spec, "Logic/Pilot$") ~= nil then
			return Pilot
		elseif string.match(spec, "Logic/Field$") ~= nil then
			return Field
		elseif string.match(spec, "Logic/CockpitSnapshot$") ~= nil then
			return CockpitSnapshot
		elseif string.match(spec, "Logic/CockpitSession$") ~= nil then
			return CockpitSession
		end
		if fromNode == entryNode then
			-- Open fallback for future downstream sibling adapters (e.g. f0223 @self/Submits, Revives, Returns,
			-- ./Submits, or @game/ServerStorage/Games/asteroids/Submits) checked BEFORE loading
			-- so real engine-bound sibling modules are never executed unmocked.
			if
				string.sub(spec, 1, #SELF_PREFIX) == SELF_PREFIX
				or string.sub(spec, 1, 2) == "./"
				or string.sub(spec, 1, #SERVER_GAMES_PREFIX) == SERVER_GAMES_PREFIX
			then
				return makeNoopModule()
			end
		end
		-- resolve non-stubbed internal modules using a per-module cloned env so nested relative requires
		-- resolve against target, not entryNode.
		local target = place.resolveRequire(fromNode, spec)
		if target ~= nil and target.ClassName == "ModuleScript" then
			if fromNode == entryNode and target.Parent == entryNode then
				return makeNoopModule()
			end
			if loadedCache[target] == nil then
				local modEnv = table.clone(env)
				modEnv.require = function(childSpec: string): any
					return resolve(target, childSpec)
				end
				loadedCache[target] =
					luau.load(target.Source, { debugName = target.Name, environment = modEnv })()
			end
			return loadedCache[target]
		end
		if fromNode == entryNode and string.sub(spec, 1, #LOGIC_PREFIX) == LOGIC_PREFIX then
			return makeNoopModule()
		end
		error(`unexpected require {spec}`)
	end
	env.require = function(spec: string): any
		return resolve(entryNode, spec)
	end

	local src = fs.readFile("src/server/init.luau")
	local entry = luau.load(src, { debugName = "server/init.luau", environment = env })()
	t.expect(receiptsStarts).toBe(0)
	t.expect(#heartbeat.fns).toBe(0)
	t.expect(#playerRemoving.fns).toBe(0)
	t.expect(#admitListeners).toBe(0)

	local function makePlayer(id: number): any
		return {
			UserId = id,
			Parent = {},
			kicked = nil :: string?,
			Kick = function(self: any, msg: string)
				self.kicked = msg
			end,
		}
	end

	local function admit(p: any)
		admittedSet[p] = true
		for _, fn in table.clone(admitListeners) do
			local ok, err = coroutine.resume(coroutine.create(fn), p)
			if not ok then
				error(err, 0)
			end
		end
	end

	local function sentCount(p: any): number
		local n = 0
		for _, m in snapshotRemote.sent do
			if m.player == p then
				n += 1
			end
		end
		return n
	end

	local function flushDelayed()
		local batch = table.clone(delayed)
		table.clear(delayed)
		for _, fn in batch do
			fn()
		end
	end

	return {
		entry = entry,
		context = context,
		admittedSet = admittedSet,
		walletArrives = walletArrives,
		pendingArrive = pendingArrive,
		receiptsStarts = function(): number
			return receiptsStarts
		end,
		teleports = teleports,
		readyRemote = readyRemote,
		inputRemote = inputRemote,
		snapshotRemote = snapshotRemote,
		playerRemoving = playerRemoving,
		heartbeat = heartbeat,
		makePlayer = makePlayer,
		admit = admit,
		sentCount = sentCount,
		flushDelayed = flushDelayed,
	}
end

return t.spec("f0222 server entry adapter", function(it)
	it("runs nothing at load, starts idempotently once, and rejects unknown modes", function()
		local w = makeServerWorld()
		w.entry.start(w.context)
		t.expect(w.receiptsStarts()).toBe(1)
		local hbCount = #w.heartbeat.fns
		t.expect(hbCount).toBe(1)
		w.entry.start(w.context)
		t.expect(w.receiptsStarts()).toBe(1)
		t.expect(#w.heartbeat.fns).toBe(hbCount)

		local bad = makeServerWorld({ mode = "arena" })
		local ok = pcall(function()
			bad.entry.start(bad.context)
		end)
		t.expect(ok).toBe(false)
	end)

	it("ignores unadmitted remotes and revokes Heartbeat Snapshots when admission is revoked", function()
		local w = makeServerWorld()
		w.entry.start(w.context)
		local stranger = w.makePlayer(999)
		w.readyRemote.OnServerEvent.fire(stranger)
		w.inputRemote.OnServerEvent.fire(stranger, { fire = true })
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		t.expect(w.sentCount(stranger)).toBe(0)

		-- active admitted player receives snapshots, then loses admission -> zero further sends
		local p = w.makePlayer(100)
		w.admit(p)
		w.readyRemote.OnServerEvent.fire(p)
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		local before = w.sentCount(p)
		t.expect(before >= 1).toBe(true)
		w.admittedSet[p] = false
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		t.expect(w.sentCount(p)).toBe(before)
	end)

	it(
		"calls Wallet.arrive in closed mode, handles 'back' with delayed/immediate Kick, and allows Studio",
		function()
			-- portalId set: teleports first, kicks only after fallback delay
			local live = makeServerWorld({
				walletMode = "closed",
				isStudio = false,
				portalId = 555,
				walletArrive = function()
					return "back", nil
				end,
			})
			live.entry.start(live.context)
			local p = live.makePlayer(10)
			live.admit(p)
			t.expect(#live.walletArrives).toBe(1)
			t.expect(live.walletArrives[1].title).toBe("asteroids")
			t.expect(#live.teleports).toBe(1)
			t.expect(live.teleports[1].dest).toBe(555)
			t.expect(p.kicked).toBe(nil)
			live.flushDelayed()
			t.expect(p.kicked ~= nil).toBe(true)
			live.readyRemote.OnServerEvent.fire(p)
			live.heartbeat.fire(1 / 60)
			live.heartbeat.fire(1 / 60)
			t.expect(live.sentCount(p)).toBe(0)

			-- portalId unset (0): zero teleports, immediate Kick
			local noPortal = makeServerWorld({
				walletMode = "closed",
				isStudio = false,
				portalId = 0,
				walletArrive = function()
					return "back", nil
				end,
			})
			noPortal.entry.start(noPortal.context)
			local np = noPortal.makePlayer(12)
			noPortal.admit(np)
			t.expect(#noPortal.teleports).toBe(0)
			t.expect(np.kicked ~= nil).toBe(true)

			-- Studio allows playtest even when verdict is "back"
			local studio = makeServerWorld({
				walletMode = "closed",
				isStudio = true,
				walletArrive = function()
					return "back", nil
				end,
			})
			studio.entry.start(studio.context)
			local sp = studio.makePlayer(11)
			studio.admit(sp)
			t.expect(#studio.teleports).toBe(0)
			t.expect(sp.kicked).toBe(nil)
			studio.readyRemote.OnServerEvent.fire(sp)
			studio.heartbeat.fire(1 / 60)
			studio.heartbeat.fire(1 / 60)
			t.expect(studio.sentCount(sp) >= 1).toBe(true)
		end
	)

	it("buffers early Ready during Wallet.arrive yield and drops seat on disconnect mid-yield", function()
		local w = makeServerWorld({ holdArrive = true })
		w.entry.start(w.context)
		local p = w.makePlayer(20)
		w.admit(p)
		w.readyRemote.OnServerEvent.fire(p)
		local resume = w.pendingArrive[p]
		t.expect(resume ~= nil).toBe(true)
		resume()
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		t.expect(w.sentCount(p) >= 1).toBe(true)

		local p2 = w.makePlayer(21)
		w.admit(p2)
		w.readyRemote.OnServerEvent.fire(p2)
		p2.Parent = nil
		w.playerRemoving.fire(p2)
		w.pendingArrive[p2]()
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		t.expect(w.sentCount(p2)).toBe(0)
	end)

	it("frees active solo seats on PlayerRemoving so cap=1 admits the next player", function()
		local w = makeServerWorld({ mode = "solo", cap = 1 })
		w.entry.start(w.context)
		local p1 = w.makePlayer(30)
		w.admit(p1)
		w.readyRemote.OnServerEvent.fire(p1)
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		local before = w.sentCount(p1)
		t.expect(before >= 1).toBe(true)

		-- p1 disconnects -> snapshots stop and slot is freed for p2
		p1.Parent = nil
		w.playerRemoving.fire(p1)
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		t.expect(w.sentCount(p1)).toBe(before)

		local p2 = w.makePlayer(31)
		w.admit(p2)
		w.readyRemote.OnServerEvent.fire(p2)
		w.heartbeat.fire(1 / 60)
		w.heartbeat.fire(1 / 60)
		t.expect(w.sentCount(p2) >= 1).toBe(true)
	end)

	it("standalone server bootstrap boots start() with solo context and supports task & GameTable", function()
		t.expect(fs.isFile("src/bootstrap/server/Main.server.luau")).toBe(true)
		local gotContext: any = nil
		local env: { [string]: any } = {
			os = os,
			math = math,
			table = table,
			string = string,
			type = type,
			tostring = tostring,
			tonumber = tonumber,
			pairs = pairs,
			ipairs = ipairs,
			next = next,
			pcall = pcall,
			error = error,
			assert = assert,
			warn = function() end,
			coroutine = coroutine,
			game = {
				GetService = function(): any
					return {
						GetPlayers = function()
							return {}
						end,
						PlayerAdded = signal(),
						PlayerRemoving = signal(),
					}
				end,
			},
			task = {
				spawn = function(fn: (...any) -> (), ...: any)
					local ok, err = coroutine.resume(coroutine.create(fn), ...)
					if not ok then
						error(err, 0)
					end
				end,
				delay = function(_: number, fn: () -> ())
					fn()
				end,
			},
			require = function(spec: string): any
				if string.find(spec, "Arcade/GameTable") then
					return GameTable
				end
				return {
					start = function(ctx: any)
						gotContext = ctx
					end,
				}
			end,
		}
		local src = fs.readFile("src/bootstrap/server/Main.server.luau")
		luau.load(src, { debugName = "bootstrap/server/Main.server.luau", environment = env })()
		t.expect(gotContext ~= nil).toBe(true)
		t.expect(gotContext.mode).toBe("solo")
		t.expect(gotContext.game).toBe("asteroids")
	end)
end)
