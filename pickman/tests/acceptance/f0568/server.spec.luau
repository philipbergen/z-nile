--!strict
-- f0568 AC2: Pickman's server entry module (pickman/src/server/init.luau) runs nothing at load, boots all server
-- adapters once in Pickman's order when start(context) is called, returns promptly without yielding, and enforces
-- context.admitted and context.onAdmit across Bests, Sessions, Continues, and Returns so unadmitted (waiting or
-- refused) players never consume a stored start level, start a session, trigger Wallet.arrive, send intents/continues,
-- or receive snapshots/LobbyStatus. Individual adapters remain callable without optional admission hooks.
local Best = require("@logic/Best")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Session = require("@logic/Session")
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
		fire = function(_: any, ...: any)
			for _, fn in table.clone(fns) do
				local ok, err = coroutine.resume(coroutine.create(fn), ...)
				if not ok then
					error(err, 0)
				end
			end
		end,
	}
end

local function node(className: string, name: string?): any
	local children: { [string]: any } = {}
	local n: any = { ClassName = className, Name = name or className, children = children }
	n.FindFirstChild = function(_: any, childName: string): any
		return children[childName]
	end
	n.WaitForChild = function(_: any, childName: string): any
		return assert(children[childName], `{n.Name}:WaitForChild("{childName}") missing`)
	end
	if className == "RemoteEvent" then
		n.OnServerEvent = signal()
		n.sent = {} :: { { player: any, args: { any } } }
		n.FireClient = function(self: any, player: any, ...: any)
			table.insert(self.sent, { player = player, args = { ... } })
		end
	end
	return setmetatable({}, {
		__index = function(_: any, key: any): any
			local v = n[key]
			if v ~= nil then
				return v
			end
			return children[key]
		end,
		__newindex = function(self: any, key: string, value: any)
			if key == "Parent" and value ~= nil and value.children ~= nil then
				value.children[n.Name] = self
			end
			n[key] = value
		end,
	})
end

local function makeServerWorld()
	local gamePlace = place.load()
	local sss = gamePlace:GetService("ServerScriptService")
	local hasPortalAttr = sss:GetAttribute("PortalPlaceId") ~= nil
	local hasLobbyAttr = sss:GetAttribute("LobbyPlaceId") ~= nil
	assert(hasPortalAttr ~= hasLobbyAttr, "expected exactly one of LobbyPlaceId or PortalPlaceId")
	local backAttr = if hasPortalAttr then "PortalPlaceId" else "LobbyPlaceId"
	local builtPickman = gamePlace:GetService("ReplicatedStorage"):FindFirstChild("Pickman")
	local builtRemotes = builtPickman and builtPickman:FindFirstChild("Remotes")
	assert(builtRemotes, "no Pickman.Remotes in built game place")
	local hasPortalRem = builtRemotes:FindFirstChild("ToPortal") ~= nil
		or builtRemotes:FindFirstChild("PortalStatus") ~= nil
	local hasLobbyRem = builtRemotes:FindFirstChild("ToLobby") ~= nil
		or builtRemotes:FindFirstChild("LobbyStatus") ~= nil
	assert(hasPortalRem ~= hasLobbyRem, "expected exactly one return-remote pair")
	local toRemote = if hasPortalRem then "ToPortal" else "ToLobby"
	local statusRemote = if hasPortalRem then "PortalStatus" else "LobbyStatus"
	local entryNode = gamePlace:GetService("ServerStorage"):FindFirstChild("Games")
	entryNode = entryNode and entryNode:FindFirstChild("pickman")
	t.expect(entryNode ~= nil and entryNode.ClassName).toBe("ModuleScript")

	local rs = node("ReplicatedStorage")
	local pickmanFolder = node("Folder", "Pickman")
	pickmanFolder.Parent = rs
	local remotes = node("Folder", "Remotes")
	remotes.Parent = pickmanFolder
	for _, rname in { "Ready", "Intent", "Snapshot", toRemote, statusRemote } do
		local r = node("RemoteEvent", rname)
		r.Parent = remotes
	end

	local playersList: { any } = {}
	local playerAdded = signal()
	local playerRemoving = signal()
	local heartbeat = signal()
	local initFailed = signal()
	local bindToCloseCalls = 0
	local getServiceCalls = 0
	local printed: { string } = {}
	local walletArrives: { any } = {}
	local walletReads = 0
	local walletRevives: { any } = {}
	local receiptsStarts = 0
	local receiptsHooks: any = nil
	local receiptsAsks = 0
	local teleports: { { destination: number, player: any } } = {}
	local bestStore: { [string]: any } = {}
	local bestUpdates = 0
	local holdBestClaim = false
	local heldClaims: { thread } = {}
	local heldWaits: { thread } = {}
	local clock = 0

	local playersService: any = {
		PlayerAdded = playerAdded,
		PlayerRemoving = playerRemoving,
		GetPlayers = function(): { any }
			return table.clone(playersList)
		end,
		GetPlayerByUserId = function(_: any, id: number): any
			for _, p in playersList do
				if p.UserId == id then
					return p
				end
			end
			return nil
		end,
	}

	local services: { [string]: any } = {
		Players = playersService,
		ReplicatedStorage = rs,
		RunService = {
			Heartbeat = heartbeat,
			IsStudio = function(): boolean
				return false
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				if name == backAttr then
					return 555
				end
				return nil
			end,
		},
		TeleportService = {
			TeleportAsync = function(_: any, destination: number, list: { any })
				table.insert(teleports, { destination = destination, player = list[1] })
			end,
			TeleportInitFailed = initFailed,
		},
		DataStoreService = {
			GetDataStore = function(_: any, storeName: string): any
				if storeName == Best.STORE then
					return {
						UpdateAsync = function(_: any, key: string, fn: (any) -> any): any
							bestUpdates += 1
							if holdBestClaim then
								holdBestClaim = false
								table.insert(heldClaims, coroutine.running())
								coroutine.yield()
							end
							local nextVal = fn(bestStore[key])
							if nextVal ~= nil then
								bestStore[key] = nextVal
							end
							return nextVal
						end,
					}
				end
				return {
					GetAsync = function()
						return nil
					end,
					UpdateAsync = function(_: any, _k: string, fn: (any) -> any)
						return fn(nil)
					end,
				}
			end,
			GetOrderedDataStore = function(): any
				return {
					UpdateAsync = function(_: any, _k: string, fn: (any) -> any)
						return fn(nil)
					end,
					GetSortedAsync = function(): any
						return {
							GetCurrentPage = function()
								return {}
							end,
						}
					end,
				}
			end,
			GetRequestBudgetForRequestType = function(): number
				return 100
			end,
		},
	}

	local walletStub = {
		arrive = function(player: any, title: string): (string, string?)
			table.insert(walletArrives, { player = player, title = title })
			return "play", "free"
		end,
		mode = function(): string
			return "test"
		end,
		read = function(): any
			walletReads += 1
			return PaidPlay.record(nil)
		end,
		useRevive = function(player: any, title: string): boolean
			table.insert(walletRevives, { player = player, title = title })
			return false
		end,
		refund = function() end,
		USE_SECONDS = 5,
	}

	local receiptsStub = {
		start = function(hooks: any)
			receiptsStarts += 1
			receiptsHooks = hooks
		end,
		ask = function(): boolean
			receiptsAsks += 1
			return false
		end,
	}

	local function standInModule(): any
		local mod: any
		mod = setmetatable({}, {
			__index = function(): any
				return function(): any
					return mod
				end
			end,
		})
		return mod
	end

	local loaded: { [string]: any } = {}
	local env: { [string]: any } = {}
	local function resolveModule(fromNode: any, spec: string): any
		if spec == "@game/ServerStorage/Arcade/Wallet" then
			return walletStub
		elseif spec == "@game/ServerStorage/Arcade/Receipts" then
			return receiptsStub
		end
		local target = place.resolveRequire(fromNode, spec)
		if target then
			local key = target:GetFullName()
			if loaded[key] == nil then
				local modEnv = table.clone(env)
				modEnv.require = function(childSpec: string): any
					return resolveModule(target, childSpec)
				end
				loaded[key] = luau.load(target.Source, { debugName = key, environment = modEnv })()
			end
			return loaded[key]
		end
		if string.match(spec, "^@game/ServerStorage/Arcade/") then
			return standInModule()
		end
		error(`unexpected require in server entry: {spec}`, 0)
	end
	local function loadModule(modNode: any): any
		local key = modNode:GetFullName()
		if loaded[key] == nil then
			local modEnv = table.clone(env)
			modEnv.require = function(childSpec: string): any
				return resolveModule(modNode, childSpec)
			end
			loaded[key] = luau.load(modNode.Source, { debugName = key, environment = modEnv })()
		end
		return loaded[key]
	end

	env.game = {
		JobId = "job-1",
		GetService = function(_: any, name: string): any
			getServiceCalls += 1
			return services[name] or node(name)
		end,
		BindToClose = function(_: any, _fn: () -> ())
			bindToCloseCalls += 1
		end,
	}
	env.Enum = setmetatable({}, {
		__index = function(_: any, g: string): any
			return setmetatable({}, {
				__index = function(_: any, i: string): string
					return `{g}.{i}`
				end,
			})
		end,
	})
	env.Instance = {
		new = function(className: string): any
			return node(className)
		end,
	}
	env.os = {
		clock = function(): number
			return clock
		end,
		time = function(): number
			return 1792108800
		end,
	}
	env.print = function(...: any)
		local parts = {}
		for i = 1, select("#", ...) do
			table.insert(parts, tostring(select(i, ...)))
		end
		table.insert(printed, table.concat(parts, " "))
	end
	env.warn = function() end
	env.task = {
		spawn = function(fn: (...any) -> (), ...: any)
			local ok, err = coroutine.resume(coroutine.create(fn), ...)
			if not ok then
				error(err, 0)
			end
		end,
		delay = function() end,
		wait = function(s: number?): number
			local dt = s or 0.1
			clock += dt
			if #heldClaims > 0 then
				table.insert(heldWaits, coroutine.running())
				coroutine.yield()
			end
			return dt
		end,
	}
	env.require = function(spec: string): any
		return resolveModule(entryNode, spec)
	end

	local admittedSet: { [any]: boolean } = {}
	local admitListeners: { (any) -> () } = {}
	local context = {
		game = "pickman",
		mode = "solo",
		cap = 8,
		admitted = function(p: any): boolean
			return admittedSet[p] == true
		end,
		onAdmit = function(fn: (any) -> ())
			table.insert(admitListeners, fn)
			for p in admittedSet do
				fn(p)
			end
		end,
	}

	local function makePlayer(id: number): any
		local p: any = {
			UserId = id,
			Name = `P{id}`,
			DisplayName = `Player {id}`,
			Parent = playersService,
			kicks = {} :: { string },
		}
		p.Kick = function(_: any, msg: string)
			table.insert(p.kicks, msg)
			p.Parent = nil
		end
		table.insert(playersList, p)
		playerAdded:fire(p)
		return p
	end

	local function admitPlayer(p: any)
		admittedSet[p] = true
		for _, fn in table.clone(admitListeners) do
			fn(p)
		end
	end

	return {
		entryNode = entryNode,
		loadEntry = function()
			return loadModule(entryNode)
		end,
		loadChild = function(name: string)
			local child = assert(entryNode:FindFirstChild(name), `no {name}`)
			return loadModule(child)
		end,
		loadLogic = function(name: string)
			return resolveModule(entryNode, `@game/ReplicatedStorage/Pickman/Logic/{name}`)
		end,
		context = context,
		admittedSet = admittedSet,
		remotes = remotes,
		toRemote = toRemote,
		statusRemote = statusRemote,
		rs = rs,
		heartbeat = heartbeat,
		initFailed = initFailed,
		makePlayer = makePlayer,
		admitPlayer = admitPlayer,
		bestStore = bestStore,
		setHoldBestClaim = function(v: boolean)
			holdBestClaim = v
		end,
		releaseClaim = function()
			local co = table.remove(heldClaims, 1)
			assert(co, "no held claim")
			local ok, err = coroutine.resume(co)
			if not ok then
				error(err, 0)
			end
			while #heldWaits > 0 do
				local wco = table.remove(heldWaits, 1) :: thread
				local wok, werr = coroutine.resume(wco)
				if not wok then
					error(werr, 0)
				end
			end
		end,
		receiptsHooks = function(): any
			return receiptsHooks
		end,
		stats = function()
			return {
				getService = getServiceCalls,
				bindToClose = bindToCloseCalls,
				receiptsStarts = receiptsStarts,
				receiptsAsks = receiptsAsks,
				walletArrives = #walletArrives,
				walletReads = walletReads,
				walletRevives = #walletRevives,
				bestUpdates = bestUpdates,
				teleports = #teleports,
				printed = table.clone(printed),
			}
		end,
	}
end

return t.spec("f0568 server entry module and admission", function(it)
	it("requiring pickman/src/server/init.luau runs nothing at load", function()
		t.expect(fs.isFile("src/server/init.luau")).toBe(true)
		local w = makeServerWorld()
		local mod = w.loadEntry()
		t.expect(type(mod) == "table" and type(mod.start) == "function").toBe(true)
		local st = w.stats()
		t.expect(st.getService).toBe(0)
		t.expect(st.bindToClose).toBe(0)
		t.expect(st.receiptsStarts).toBe(0)
		t.expect(#st.printed).toBe(0)
		t.expect(w.remotes:FindFirstChild("Rank")).toBe(nil)
		t.expect(w.remotes:FindFirstChild("Continue")).toBe(nil)
		t.expect(w.remotes:FindFirstChild("PayStatus")).toBe(nil)
	end)

	it(
		"start(context) returns promptly without yielding, creates runtime remotes under Pickman.Remotes, and is idempotent",
		function()
			local w = makeServerWorld()
			local mod = w.loadEntry()
			local co = coroutine.create(function()
				mod.start(w.context)
			end)
			local ok, err = coroutine.resume(co)
			t.expect(ok).toBe(true)
			if not ok then
				error(tostring(err), 0)
			end
			t.expect(coroutine.status(co)).toBe("dead") -- returned promptly without yielding

			t.expect(w.remotes:FindFirstChild("Rank") ~= nil).toBe(true)
			t.expect(w.remotes:FindFirstChild("Continue") ~= nil).toBe(true)
			t.expect(w.remotes:FindFirstChild("PayStatus") ~= nil).toBe(true)
			t.expect(w.rs:FindFirstChild("Remotes")).toBe(nil)
			local first = w.stats()
			t.expect(first.bindToClose).toBe(1)
			t.expect(first.receiptsStarts).toBe(1)
			t.expect(first.printed).toEqual({ "[pickman] server started" })

			-- Second call is a no-op
			mod.start(w.context)
			local second = w.stats()
			t.expect(second.bindToClose).toBe(1)
			t.expect(second.receiptsStarts).toBe(1)
			t.expect(#second.printed).toBe(1)
		end
	)

	it(
		"unadmitted players have no start level claimed, no session started, no Wallet.arrive, and no remotes answered",
		function()
			local w = makeServerWorld()
			w.bestStore["10"] = { best = 4, next = 3 }
			w.bestStore["20"] = { best = 5, next = 4 }
			local mod = w.loadEntry()
			mod.start(w.context)

			-- Both players join the server, but only p1 is admitted by the host
			local p1 = w.makePlayer(10)
			local p2 = w.makePlayer(20)
			t.expect(w.bestStore["10"].next).toBe(3) -- not claimed before admission
			t.expect(w.bestStore["20"].next).toBe(4)

			w.admitPlayer(p1)
			t.expect(w.bestStore["10"]).toEqual({ best = 4 }) -- claimed on admission
			t.expect(w.bestStore["20"]).toEqual({ best = 5, next = 4 }) -- untouched for unadmitted p2

			-- Unadmitted p2 fires Ready, Intent, Continue, ToLobby, hits TeleportInitFailed + Heartbeat,
			-- and receives prior-server Receipts granted/closed callbacks
			w.remotes.Ready.OnServerEvent:fire(p2)
			w.remotes.Intent.OnServerEvent:fire(p2, "Left")
			w.remotes.Continue.OnServerEvent:fire(p2, "ask")
			w.remotes[w.toRemote].OnServerEvent:fire(p2)
			w.initFailed:fire(p2, "Failure", "host send-back")
			local hooks = w.receiptsHooks()
			t.expect(hooks ~= nil and type(hooks.granted) == "function" and type(hooks.closed) == "function")
				.toBe(true)
			hooks.granted(p2, "pickman", "revive")
			hooks.closed(p2, "pickman", "revive", false)
			w.heartbeat:fire(1 / Session.STEP_RATE)
			w.heartbeat:fire(1)

			t.expect(w.stats().walletArrives).toBe(0)
			t.expect(w.stats().walletReads).toBe(0)
			t.expect(w.stats().walletRevives).toBe(0)
			t.expect(w.stats().teleports).toBe(0)
			local p2Snaps, p2Lobby, p2Pay = 0, 0, 0
			for _, f in w.remotes.Snapshot.sent do
				if f.player == p2 then
					p2Snaps += 1
				end
			end
			for _, f in w.remotes[w.statusRemote].sent do
				if f.player == p2 then
					p2Lobby += 1
				end
			end
			for _, f in w.remotes.PayStatus.sent do
				if f.player == p2 then
					p2Pay += 1
				end
			end
			t.expect(p2Snaps).toBe(0)
			t.expect(p2Lobby).toBe(0)
			t.expect(p2Pay).toBe(0)

			-- Admitted p1 fires Ready and plays normally on the claimed start level 3
			w.remotes.Ready.OnServerEvent:fire(p1)
			w.heartbeat:fire(1 / Session.STEP_RATE)
			t.expect(w.stats().walletArrives).toBe(1)

			-- Positive Receipts.start granted check: capture deltas immediately around hooks.granted(p1, ...)
			local function countPay(player: any): number
				local n = 0
				for _, f in w.remotes.PayStatus.sent do
					if f.player == player then
						n += 1
					end
				end
				return n
			end
			local readsBefore = w.stats().walletReads
			local payBefore = countPay(p1)
			hooks.granted(p1, "pickman", "revive")
			t.expect(w.stats().walletReads).toBe(readsBefore + 1)
			t.expect(countPay(p1)).toBe(payBefore + 1)

			-- Exercise Receipts.start closed on a live offering/held session (unadmitted ignored, admitted releases)
			local LiveSession = w.loadLogic("Session")
			local s1 = w.loadChild("Sessions").session(p1)
			t.expect(s1 ~= nil).toBe(true)
			LiveSession.allowOffer(s1, "10")
			for _ = 1, 3 do
				for _ = 1, 400 do
					if LiveSession.frame(s1, "10").play.phase == "playing" then
						break
					end
					w.heartbeat:fire(1 / Session.STEP_RATE)
				end
				LiveSession.kill(s1, "10")
				if LiveSession.frame(s1, "10").play.lives > 0 then
					w.heartbeat:fire(1 / Session.STEP_RATE)
				end
			end
			for _ = 1, 200 do
				if LiveSession.offering(s1, "10") then
					break
				end
				w.heartbeat:fire(1 / Session.STEP_RATE)
			end
			t.expect(LiveSession.offering(s1, "10")).toBe(true)
			LiveSession.hold(s1, "10", true)
			t.expect(LiveSession.holding(s1, "10")).toBe(true)
			w.admittedSet[p1] = nil
			hooks.closed(p1, "pickman", "revive", false)
			t.expect(LiveSession.holding(s1, "10")).toBe(true)
			w.admittedSet[p1] = true
			hooks.closed(p1, "pickman", "revive", false)
			t.expect(LiveSession.holding(s1, "10")).toBe(false)
			local p1Snaps = {}
			for _, f in w.remotes.Snapshot.sent do
				if f.player == p1 then
					table.insert(p1Snaps, f.args[1])
				end
			end
			t.expect(#p1Snaps >= 1).toBe(true)
			t.expect(p1Snaps[1].play.level).toBe(3)
			local p1Lobby = 0
			for _, f in w.remotes[w.statusRemote].sent do
				if f.player == p1 then
					p1Lobby += 1
				end
			end
			t.expect(p1Lobby >= 1).toBe(true)
		end
	)

	it(
		"a player who loses admission while Ready waits on Bests.startOf gets no session when the claim answers",
		function()
			local w = makeServerWorld()
			w.bestStore["30"] = { best = 3, next = 2 }
			w.setHoldBestClaim(true)
			local mod = w.loadEntry()
			mod.start(w.context)

			local p = w.makePlayer(30)
			w.admitPlayer(p)
			-- Ready waits inside Bests.startOf because the claim is held; revoke admission before releasing
			local sessions = w.loadChild("Sessions")
			local resumed = false
			local readyCo = coroutine.create(function()
				w.remotes.Ready.OnServerEvent:fire(p)
				resumed = true
			end)
			local ok, err = coroutine.resume(readyCo)
			if not ok then
				error(tostring(err), 0)
			end
			w.admittedSet[p] = nil
			w.releaseClaim()
			t.expect(resumed).toBe(true)
			t.expect(sessions.session(p)).toBe(nil)
			t.expect(w.stats().walletArrives).toBe(0)
		end
	)

	it("individual adapters still accept zero-context calls for direct adapter specs", function()
		local w = makeServerWorld()
		w.bestStore["40"] = { best = 3, next = 2 }
		local Bests = w.loadChild("Bests")
		local Sessions = w.loadChild("Sessions")
		local Returns = w.loadChild("Returns")
		Bests.start()
		Sessions.starts(Bests.startOf)
		Sessions.start(nil)
		Returns.start(Sessions.isOver)
		local p = w.makePlayer(40)
		t.expect(w.bestStore["40"]).toEqual({ best = 3 })
		w.remotes.Ready.OnServerEvent:fire(p)
		t.expect(Sessions.session(p) ~= nil).toBe(true)
	end)
end)
