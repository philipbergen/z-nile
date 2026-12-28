--!strict
-- f0218 AC6: Server entry module (src/server/init.luau) executed from its real source on a yielding stub engine.
-- Verifies zero load-time side effects, idempotence, mode validation, Receipts.start(), Wallet.arrive even in
-- closed mode, early-Ready buffering, post-yield disconnect/unadmit slot safety, Studio pcall guard,
-- PortalPlaceId send-back and immediate teleport-failure kick, admission gating, pre-f0219 pair gameover
-- retire, and TwoPlayer.retire on PlayerRemoving. Open fallback stub loader tolerates future f0219 siblings.
local CannonSession = require("@logic/CannonSession")
local CannonSnapshot = require("@logic/CannonSnapshot")
local Classic = require("@logic/Classic")
local Places = require("@arcade/Places")
local TwoPlayer = require("@logic/TwoPlayer")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()

local function serverEntrySrc(): string
	local ss = (built :: any):GetService("ServerStorage")
	local games = ss and ss:FindFirstChild("Games")
	local node = games and games:FindFirstChild("invaders")
	assert(node ~= nil and node.ClassName == "ModuleScript", "missing ServerStorage.Games.invaders")
	return node.Source
end

type Signal = { Connect: (any, (...any) -> ()) -> (), fire: (any, ...any) -> () }
local function signal(onConnect: (() -> ())?): Signal
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ())
			if onConnect ~= nil then
				onConnect()
			end
			table.insert(fns, fn)
		end,
		fire = function(_: any, ...: any)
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

local function makeNoopModule(): any
	return setmetatable({}, {
		__index = function()
			return function()
				return false
			end
		end,
	})
end

type Harness = {
	entry: any,
	log: { string },
	remotes: { [string]: any },
	heartbeat: Signal,
	removing: Signal,
	teleports: { { dest: number, players: { any } } },
	kicks: { string },
	sent: { { player: any, snap: any } },
	admit: (any) -> (),
	unadmit: (any) -> (),
	setArrive: (fn: (any, string) -> (string, any)) -> (),
	setPortalId: (id: number?) -> (),
	setStudio: (val: boolean | string) -> (),
	setTeleportOk: (ok: boolean) -> (),
	loadCount: () -> number,
	flushTasks: () -> (),
	flushDelayed: () -> (),
	receiptStarts: () -> number,
}

local function makeHarness(): Harness
	local log: { string } = {}
	local teleports: { { dest: number, players: { any } } } = {}
	local kicks: { string } = {}
	local sent: { { player: any, snap: any } } = {}
	local admittedSet: { [any]: boolean } = {}
	local scheduled: { { fn: (...any) -> (), args: { any } } } = {}
	local delayed: { () -> () } = {}
	local receiptStarts = 0
	local portalId: number? = 999
	local studioMode: boolean | string = false
	local teleportOk = true
	local arriveFn: (any, string) -> (string, any) = function(_: any, _: string): (string, any)
		return "play", nil
	end

	local loadSignals = 0
	local function countConnect()
		loadSignals += 1
	end
	local heartbeat = signal(countConnect)
	local removing = signal(countConnect)
	local remotesMap: { [string]: any } = {}
	local function makeRemote(name: string): any
		local ev = signal(countConnect)
		local r = {
			Name = name,
			ClassName = "RemoteEvent",
			OnServerEvent = ev,
			FireClient = function(_: any, player: any, payload: any)
				table.insert(sent, { player = player, snap = payload })
			end,
			fireFrom = function(_: any, player: any, ...: any)
				ev:fire(player, ...)
			end,
		}
		remotesMap[name] = r
		return r
	end

	local remotesFolder = {
		Name = "Remotes",
		ClassName = "Folder",
		FindFirstChild = function(_: any, name: string): any
			return remotesMap[name]
		end,
		WaitForChild = function(_: any, name: string): any
			return remotesMap[name] or makeRemote(name)
		end,
	}
	makeRemote("Ready")
	makeRemote("Input")
	makeRemote("Snapshot")

	local invadersFolder = {
		Name = "Invaders",
		FindFirstChild = function(_: any, name: string): any
			return if name == "Remotes" then remotesFolder else nil
		end,
		WaitForChild = function(_: any, name: string): any
			assert(name == "Remotes", `unexpected WaitForChild {name}`)
			return remotesFolder
		end,
	}

	local services: { [string]: any } = {
		Players = {
			PlayerRemoving = removing,
		},
		ReplicatedStorage = {
			FindFirstChild = function(_: any, name: string): any
				return if name == "Invaders" then invadersFolder else nil
			end,
			WaitForChild = function(_: any, name: string): any
				assert(name == "Invaders", `unexpected RS WaitForChild {name}`)
				return invadersFolder
			end,
		},
		RunService = {
			Heartbeat = heartbeat,
			IsStudio = function(_: any): boolean
				if studioMode == "error" then
					error("studio check boom")
				end
				return studioMode == true
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, attr: string): any
				if attr == "PortalPlaceId" then
					return portalId
				end
				return nil
			end,
		},
		TeleportService = {
			TeleportAsync = function(_: any, dest: number, players: { any })
				table.insert(teleports, { dest = dest, players = players })
				if not teleportOk then
					error("teleport failed")
				end
			end,
		},
	}

	local fakeGame = {
		GetService = function(_: any, name: string): any
			local s = services[name]
			if s ~= nil then
				return s
			end
			return makeNoopModule()
		end,
	}

	local mods: { [string]: any } = {
		["@game/ReplicatedStorage/Invaders/Logic/CannonSession"] = CannonSession,
		["@game/ReplicatedStorage/Invaders/Logic/CannonSnapshot"] = CannonSnapshot,
		["@game/ReplicatedStorage/Invaders/Logic/Classic"] = Classic,
		["@game/ReplicatedStorage/Invaders/Logic/TwoPlayer"] = TwoPlayer,
		["@game/ReplicatedStorage/Invaders/RemoteNames"] = {
			FOLDER = "Invaders",
			REMOTES = "Remotes",
			READY = "Ready",
			INPUT = "Input",
			SNAPSHOT = "Snapshot",
		},
		["@game/ReplicatedStorage/Arcade/Places"] = Places,
		["@game/ServerStorage/Arcade/Receipts"] = {
			start = function()
				receiptStarts += 1
				table.insert(log, "receipts.start")
				return true
			end,
		},
		["@game/ServerStorage/Arcade/Wallet"] = {
			arrive = function(player: any, name: string)
				table.insert(log, `wallet.arrive:{name}`)
				return arriveFn(player, name)
			end,
		},
	}

	local SELF_PREFIX = "@self/"
	local LOGIC_PREFIX = "@game/ReplicatedStorage/Invaders/Logic/"
	local env: { [string]: any } = {
		game = fakeGame,
		require = function(spec: string): any
			local m = mods[spec]
			if m ~= nil then
				return m
			end
			-- Open fallback for future downstream siblings (e.g. f0219 @self/Endings or new Logic modules)
			if
				string.sub(spec, 1, #SELF_PREFIX) == SELF_PREFIX
				or string.sub(spec, 1, #LOGIC_PREFIX) == LOGIC_PREFIX
			then
				return makeNoopModule()
			end
			error(`unexpected require {spec}`)
		end,
		task = {
			spawn = function(fn: (...any) -> (), ...: any)
				local args = { ... }
				table.insert(scheduled, { fn = fn, args = args })
			end,
			delay = function(_: number, fn: () -> ())
				table.insert(delayed, fn)
			end,
		},
		os = os,
		table = table,
		math = math,
		string = string,
		tostring = tostring,
		type = type,
		pcall = pcall,
		error = error,
		assert = assert,
		warn = function() end,
	}

	local beforeLoad = loadSignals
	local entry = luau.load(serverEntrySrc(), { debugName = "InvadersServer", environment = env })()
	local loadedSignals = loadSignals - beforeLoad

	local function flushTasks()
		while #scheduled > 0 do
			local item = table.remove(scheduled, 1) :: any
			item.fn(table.unpack(item.args))
		end
	end

	local function flushDelayed()
		while #delayed > 0 do
			local fn = table.remove(delayed, 1) :: () -> ()
			fn()
		end
	end

	return {
		entry = entry,
		log = log,
		remotes = remotesMap,
		heartbeat = heartbeat,
		removing = removing,
		teleports = teleports,
		kicks = kicks,
		sent = sent,
		admit = function(p: any)
			admittedSet[p] = true
		end,
		unadmit = function(p: any)
			admittedSet[p] = nil
		end,
		setArrive = function(fn)
			arriveFn = fn
		end,
		setPortalId = function(id)
			portalId = id
		end,
		setStudio = function(v)
			studioMode = v
		end,
		setTeleportOk = function(ok)
			teleportOk = ok
		end,
		loadCount = function()
			return loadedSignals
		end,
		flushTasks = flushTasks,
		flushDelayed = flushDelayed,
		receiptStarts = function()
			return receiptStarts
		end,
	}
end

local function makePlayer(id: number, kicks: { string }): any
	return {
		UserId = id,
		Name = `P{id}`,
		Parent = {} :: any,
		Kick = function(_: any, msg: string)
			table.insert(kicks, msg)
		end,
	}
end

local function makeContext(h: Harness, mode: string, cap: number?, admittedRef: { [any]: boolean }): any
	local listeners: { (any) -> () } = {}
	local origAdmit = h.admit
	h.admit = function(p: any)
		admittedRef[p] = true
		origAdmit(p)
		for _, fn in table.clone(listeners) do
			fn(p)
		end
	end
	local origUnadmit = h.unadmit
	h.unadmit = function(p: any)
		admittedRef[p] = nil
		origUnadmit(p)
	end
	return {
		game = "invaders",
		mode = mode,
		cap = cap or (if mode == "pair" then 2 else 8),
		admitted = function(p: any): boolean
			return admittedRef[p] == true and p.Parent ~= nil
		end,
		onAdmit = function(fn: (any) -> ())
			table.insert(listeners, fn)
		end,
	}
end

return t.spec("f0218 server entry", function(it)
	it("does nothing at load, rejects invalid mode, and starts idempotently", function()
		local h = makeHarness()
		t.expect(h.loadCount()).toBe(0)
		t.expect(h.receiptStarts()).toBe(0)

		local okBad = pcall(function()
			h.entry.start(makeContext(h, "arena", nil, {}))
		end)
		t.expect(okBad).toBe(false)

		local h2 = makeHarness()
		local ctx = makeContext(h2, "solo", nil, {})
		h2.entry.start(ctx)
		h2.entry.start(ctx)
		t.expect(h2.receiptStarts()).toBe(1)
	end)

	it("calls Wallet.arrive, buffers early Ready, and gates remotes and Heartbeat on admitted", function()
		local h = makeHarness()
		local admitted: { [any]: boolean } = {}
		h.entry.start(makeContext(h, "solo", nil, admitted))

		local outsider = makePlayer(1, h.kicks)
		h.remotes.Ready:fireFrom(outsider)
		h.remotes.Input:fireFrom(outsider, { move = 1, fire = true })
		h.heartbeat:fire(0.05)
		t.expect(#h.sent).toBe(0)

		local p1 = makePlayer(2, h.kicks)
		h.admit(p1)
		h.remotes.Ready:fireFrom(p1)
		h.flushTasks()
		t.expect(table.find(h.log, "wallet.arrive:invaders") ~= nil).toBe(true)

		h.heartbeat:fire(0.05)
		t.expect(#h.sent > 0).toBe(true)
		t.expect(h.sent[1].player).toBe(p1)
		t.expect(CannonSnapshot.isSafe(h.sent[1].snap)).toBe(true)

		local countBefore = #h.sent
		h.unadmit(p1)
		h.heartbeat:fire(0.05)
		t.expect(#h.sent).toBe(countBefore)
	end)

	it("leaks no cap-1 solo slot on post-yield disconnect or unadmit with early Ready", function()
		local h = makeHarness()
		local admitted: { [any]: boolean } = {}
		h.entry.start(makeContext(h, "solo", 1, admitted))

		-- p1 disconnects before Wallet.arrive resolves
		local p1 = makePlayer(31, h.kicks)
		h.admit(p1)
		h.remotes.Ready:fireFrom(p1)
		p1.Parent = nil
		h.removing:fire(p1)
		h.flushTasks()
		h.heartbeat:fire(0.05)
		t.expect(#h.sent).toBe(0)

		-- p2 is unadmitted before Wallet.arrive resolves
		local p2 = makePlayer(32, h.kicks)
		h.admit(p2)
		h.remotes.Ready:fireFrom(p2)
		h.unadmit(p2)
		h.flushTasks()
		h.heartbeat:fire(0.05)
		t.expect(#h.sent).toBe(0)

		-- The cap-1 slot must still be free for p3
		local p3 = makePlayer(33, h.kicks)
		h.admit(p3)
		h.remotes.Ready:fireFrom(p3)
		h.flushTasks()
		h.heartbeat:fire(0.05)
		t.expect(#h.sent > 0).toBe(true)
		t.expect(h.sent[1].player).toBe(p3)
	end)

	it(
		"handles back verdict outside Studio (teleport, error kick, nil kick), pcall-guards IsStudio, and allows Studio",
		function()
			-- Teleport succeeds -> delayed kick exists
			local h = makeHarness()
			h.setArrive(function()
				return "back", nil
			end)
			h.setPortalId(12345)
			h.setStudio(false)
			h.entry.start(makeContext(h, "solo", nil, {}))
			local p = makePlayer(10, h.kicks)
			h.admit(p)
			h.flushTasks()
			t.expect(#h.teleports).toBe(1)
			t.expect(h.teleports[1].dest).toBe(12345)
			t.expect(#h.kicks).toBe(0)
			h.flushDelayed()
			t.expect(#h.kicks).toBe(1)
			h.heartbeat:fire(0.05)
			t.expect(#h.sent).toBe(0)

			-- TeleportAsync throws -> kicks immediately before flushDelayed()
			local hErr = makeHarness()
			hErr.setArrive(function()
				return "back", nil
			end)
			hErr.setPortalId(12345)
			hErr.setTeleportOk(false)
			hErr.setStudio(false)
			hErr.entry.start(makeContext(hErr, "solo", nil, {}))
			local pErr = makePlayer(13, hErr.kicks)
			hErr.admit(pErr)
			hErr.flushTasks()
			t.expect(#hErr.kicks).toBe(1)

			-- Missing PortalPlaceId + erroring IsStudio -> kicks immediately
			local hNil = makeHarness()
			hNil.setArrive(function()
				return "back", nil
			end)
			hNil.setPortalId(nil)
			hNil.setStudio("error")
			hNil.entry.start(makeContext(hNil, "solo", nil, {}))
			local pNil = makePlayer(11, hNil.kicks)
			hNil.admit(pNil)
			hNil.flushTasks()
			t.expect(#hNil.kicks).toBe(1)

			-- Studio allows playtest even on "back"
			local hStudio = makeHarness()
			hStudio.setArrive(function()
				return "back", nil
			end)
			hStudio.setStudio(true)
			hStudio.entry.start(makeContext(hStudio, "solo", nil, {}))
			local pSt = makePlayer(12, hStudio.kicks)
			hStudio.admit(pSt)
			hStudio.remotes.Ready:fireFrom(pSt)
			hStudio.flushTasks()
			hStudio.heartbeat:fire(0.05)
			t.expect(#hStudio.teleports).toBe(0)
			t.expect(#hStudio.kicks).toBe(0)
			t.expect(#hStudio.sent > 0).toBe(true)
		end
	)

	it("retires a leaving player in pair mode and notifies the survivor with FlyOff", function()
		local h = makeHarness()
		h.entry.start(makeContext(h, "pair", 2, {}))
		local p1 = makePlayer(21, h.kicks)
		local p2 = makePlayer(22, h.kicks)
		h.admit(p1)
		h.admit(p2)
		h.flushTasks()
		h.remotes.Ready:fireFrom(p1)
		h.remotes.Ready:fireFrom(p2)
		h.heartbeat:fire(1 / 60)
		t.expect(#h.sent).toBe(2)

		h.removing:fire(p2)
		h.unadmit(p2)
		table.clear(h.sent)
		h.heartbeat:fire(1 / 60)
		t.expect(#h.sent).toBe(1)
		t.expect(h.sent[1].player).toBe(p1)
		local sawFlyOff = false
		for _, ev in h.sent[1].snap.events do
			if ev.kind == "FlyOff" and ev.player == 2 then
				sawFlyOff = true
			end
		end
		t.expect(sawFlyOff).toBe(true)
	end)
end)
