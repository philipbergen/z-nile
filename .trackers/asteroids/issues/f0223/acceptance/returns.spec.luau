--!strict
-- f0223 AC5: Returns reads PortalPlaceId through Places.read (never LobbyPlaceId), gates ToPortal on isOver,
-- ignores client payload, skips TeleportAsync when unset, manages Travel cool-downs and TeleportInitFailed,
-- and cleans up on PlayerRemoving.
local Places = require("@arcade/Places")
local Travel = require("@arcade/Logic/Travel")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()

local function sourceAt(path: { string }): string
	local node: any = gamePlace
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	assert(node ~= nil, `no {table.concat(path, ".")}`)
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
				fn(...)
			end
		end,
	}
end

local function loadReturns(attrs: { [string]: any }, teleportOk: boolean?)
	local now = 100
	local toPortalSig = signal()
	local addedSig = signal()
	local removingSig = signal()
	local heartbeatSig = signal()
	local initFailedSig = signal()
	local statusFires: { any } = {}
	local teleports: { any } = {}
	local remotesChildren: { [string]: any } = {}

	local function makeRemote(name: string): any
		return {
			Name = name,
			Parent = nil,
			OnServerEvent = toPortalSig,
			FireClient = function(_: any, player: any, phase: any, configured: any)
				table.insert(statusFires, { player = player, phase = phase, configured = configured })
			end,
		}
	end

	local remotes = {
		Name = "Remotes",
		FindFirstChild = function(_: any, name: string): any
			return remotesChildren[name]
		end,
		WaitForChild = function(_: any, name: string): any
			return remotesChildren[name]
		end,
	}

	local asteroidsFolder = {
		Name = "Asteroids",
		FindFirstChild = function(_: any, name: string): any
			return if name == "Remotes" then remotes else nil
		end,
		WaitForChild = function(_: any, name: string): any
			assert(name == "Remotes", `expected Remotes under Asteroids, got {name}`)
			return remotes
		end,
	}

	local ReplicatedStorage = {
		FindFirstChild = function(_: any, name: string): any
			return if name == "Asteroids" then asteroidsFolder else nil
		end,
		WaitForChild = function(_: any, name: string): any
			assert(name == "Asteroids", `expected Asteroids folder, got {name}`)
			return asteroidsFolder
		end,
	}

	local fakeInstance = {
		new = function(className: string): any
			if className == "Folder" then
				return remotes
			elseif className == "RemoteEvent" then
				local r = makeRemote("")
				return setmetatable(r, {
					__newindex = function(self: any, k: string, v: any)
						rawset(self, k, v)
						if k == "Parent" and v == remotes and self.Name ~= "" then
							remotesChildren[self.Name] = self
						end
					end,
				})
			end
			error(`unexpected Instance.new({className})`, 2)
		end,
	}

	local players: { any } = {}
	local function addPlayer(p: any)
		if table.find(players, p) == nil then
			table.insert(players, p)
		end
	end
	local function removePlayer(p: any)
		local i = table.find(players, p)
		if i ~= nil then
			table.remove(players, i)
		end
	end
	local Players = {
		PlayerAdded = {
			Connect = function(_: any, fn: (any) -> ())
				addedSig:Connect(function(p: any)
					addPlayer(p)
					fn(p)
				end)
			end,
		},
		PlayerRemoving = {
			Connect = function(_: any, fn: (any) -> ())
				removingSig:Connect(function(p: any)
					removePlayer(p)
					fn(p)
				end)
			end,
		},
		GetPlayers = function(_: any): { any }
			return table.clone(players)
		end,
	}

	local fakeGame = {
		GetService = function(_: any, name: string): any
			if name == "Players" then
				return Players
			elseif name == "ReplicatedStorage" then
				return ReplicatedStorage
			elseif name == "RunService" then
				return { Heartbeat = heartbeatSig }
			elseif name == "ServerScriptService" then
				return {
					GetAttribute = function(_: any, attr: string): any
						return attrs[attr]
					end,
				}
			elseif name == "TeleportService" then
				return {
					TeleportInitFailed = initFailedSig,
					TeleportAsync = function(_: any, dest: number, list: { any })
						table.insert(teleports, { dest = dest, list = list })
						if teleportOk == false then
							error("teleport failed", 0)
						end
					end,
				}
			end
			error(`unexpected service {name}`, 2)
		end,
	}

	local fakeOs = {
		clock = function(): number
			return now
		end,
	}

	local env = {
		game = fakeGame,
		Instance = fakeInstance,
		os = fakeOs,
		pcall = pcall,
		tostring = tostring,
		type = type,
		table = table,
		error = error,
		require = function(spec: string): any
			if spec == "@game/ReplicatedStorage/Arcade/Logic/Travel" then
				return Travel
			elseif spec == "@game/ReplicatedStorage/Arcade/Places" then
				return Places
			end
			error(`unexpected require {spec}`, 2)
		end,
	}

	local src = sourceAt({ "ServerStorage", "Games", "asteroids", "Returns" })
	local chunk = luau.load(src, { debugName = "Returns", environment = env :: any })
	local Returns = chunk()
	return {
		Returns = Returns,
		toPortal = toPortalSig,
		added = addedSig,
		removing = removingSig,
		heartbeat = heartbeatSig,
		initFailed = initFailedSig,
		statusFires = statusFires,
		teleports = teleports,
		advance = function(s: number)
			now += s
		end,
	}
end

return t.spec("f0223 returns", function(it)
	it("uses PortalPlaceId and ignores LobbyPlaceId when portal is unset", function()
		local h = loadReturns({ PortalPlaceId = 0, LobbyPlaceId = 999 })
		local p = { UserId = 1, Parent = {} }
		h.Returns.start(function()
			return true
		end)
		h.added.fire(p)
		t.expect(h.statusFires[#h.statusFires].phase).toBe("idle")
		t.expect(h.statusFires[#h.statusFires].configured).toBe(false)
		h.toPortal.fire(p, 999)
		t.expect(#h.teleports).toBe(0)
	end)

	it("refuses ToPortal while the run is not over", function()
		local h = loadReturns({ PortalPlaceId = 555 })
		local p = { UserId = 2, Parent = {} }
		h.Returns.start(function()
			return false
		end)
		h.toPortal.fire(p)
		t.expect(#h.teleports).toBe(0)
	end)

	it("teleports to PortalPlaceId and cools down on TeleportInitFailed", function()
		local h = loadReturns({ PortalPlaceId = 555 })
		local p = { UserId = 3, Parent = {} }
		h.Returns.start(function()
			return true
		end)
		h.added.fire(p)
		t.expect(h.statusFires[#h.statusFires].configured).toBe(true)

		h.toPortal.fire(p, 123456) -- client payload ignored
		t.expect(#h.teleports).toBe(1)
		t.expect(h.teleports[1].dest).toBe(555)
		t.expect(h.statusFires[#h.statusFires].phase).toBe("going")

		-- init failure puts Travel into cooling
		h.initFailed.fire(p)
		t.expect(h.statusFires[#h.statusFires].phase).toBe("cooling")
		h.toPortal.fire(p)
		t.expect(#h.teleports).toBe(1)

		-- after cool-down, heartbeat pushes idle and retry works
		h.advance(Travel.DEFAULT.coolSeconds + 1)
		h.heartbeat.fire()
		t.expect(h.statusFires[#h.statusFires].phase).toBe("idle")
		h.toPortal.fire(p)
		t.expect(#h.teleports).toBe(2)
	end)

	it("cools down when TeleportAsync throws and cleans up on leave", function()
		local h = loadReturns({ PortalPlaceId = 555 }, false)
		local p: any = { UserId = 4, Parent = {} }
		h.Returns.start(function()
			return true
		end)
		h.toPortal.fire(p)
		t.expect(#h.teleports).toBe(1)
		t.expect(h.statusFires[#h.statusFires].phase).toBe("cooling")
		h.removing.fire(p)
		p.Parent = nil
		h.advance(5)
		h.heartbeat.fire()
		t.expect(h.statusFires[#h.statusFires].phase).toBe("cooling")
	end)

	it("gates ToPortal, TeleportInitFailed, Heartbeat, and initial push on admitted/onAdmit (R5)", function()
		local h = loadReturns({ PortalPlaceId = 555 })
		local guest = { UserId = 10, Parent = {} }
		local outsider = { UserId = 11, Parent = {} }
		local admitFn: ((any) -> ())? = nil
		h.Returns.start(function()
			return true
		end, function(p: any): boolean
			return p == guest
		end, function(fn: (any) -> ())
			admitFn = fn
		end)
		-- PlayerAdded does not push when onAdmit is supplied
		h.added.fire(outsider)
		t.expect(#h.statusFires).toBe(0)
		h.toPortal.fire(outsider)
		h.initFailed.fire(outsider)
		h.heartbeat.fire()
		t.expect(#h.teleports).toBe(0)
		t.expect(#h.statusFires).toBe(0)
		-- onAdmit pushes initial status for admitted player
		assert(admitFn ~= nil, "onAdmit callback registered")
		local callAdmit = admitFn :: (any) -> ()
		callAdmit(guest)
		t.expect(#h.statusFires).toBe(1)
		t.expect(h.statusFires[1].player).toBe(guest)
		t.expect(h.statusFires[1].phase).toBe("idle")
		t.expect(h.statusFires[1].configured).toBe(true)
		h.toPortal.fire(guest)
		t.expect(#h.teleports).toBe(1)
	end)
end)
