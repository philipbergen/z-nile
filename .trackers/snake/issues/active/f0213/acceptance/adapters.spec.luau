--!strict
-- f0213 AC4: namespaced Rojo layout, shared-game-place mounting (f0550/f0568/c0648), no running scripts inside
-- src/{server,client}, Sessions never calls Receipts.start, open stub-engine tests for server/init + Sessions
-- (load silence incl. Remotes, error on unsupported mode before started=true, idempotence, yielding Wallet.arrive +
-- readyPending + post-yield disconnect + non-Studio/Studio "back" refusal + TeleportAsync kick fallback + active
-- Intent + active Heartbeat), Remotes, standalone bootstraps, client/init (load silence, idempotence, snapshot
-- dispatch & wall caching), Controls (memoized Enum, priority 2500, hooks {lookBy, arrows, padLook},
-- TestPurchase/TextBox release-through, Pad.track switch reset, focus-loss reset, Thumbstick1/2, touch insets &
-- viewport resize reset), Camera (eyeHeight, step-change prevHead, boost FOV), BoardView (own head/tag hidden,
-- remote names, food, dying/over), Minimap (rendered children), and HudView (all 7 labels).
local Hosted = require("@arcade/Hosted")
local Look = require("@arcade/Logic/Look")
local Maps = require("@logic/Maps")
local Pad = require("@arcade/Logic/Pad")
local Places = require("@arcade/Places")
local Rng = require("@arcade/Logic/Rng")
local SnakeView = require("@logic/SnakeView")
local Touch = require("@arcade/Logic/Touch")
local Travel = require("@arcade/Logic/Travel")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function signal(): any
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ()): any
			table.insert(fns, fn)
			return {
				Disconnect = function()
					local i = table.find(fns, fn)
					if i then
						table.remove(fns, i)
					end
				end,
			}
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				assert(ok, tostring(err))
			end
		end,
	}
end

local function makeInstance(className: string): any
	local inst: any = {
		ClassName = className,
		Name = "",
		Text = "",
		Visible = true,
		Enabled = true,
		Transparency = 0,
		BackgroundTransparency = 0,
		Children = {},
	}
	function inst:FindFirstChild(name: string): any
		for _, ch in self.Children do
			if ch.Name == name then
				return ch
			end
		end
		return nil
	end
	function inst:GetChildren(): { any }
		return self.Children
	end
	function inst:GetDescendants(): { any }
		local out: { any } = {}
		local function walk(node: any)
			for _, ch in node.Children do
				table.insert(out, ch)
				walk(ch)
			end
		end
		walk(self)
		return out
	end
	function inst:ClearAllChildren()
		for _, ch in table.clone(self.Children) do
			rawset(ch :: any, "_parent", nil)
		end
		table.clear(self.Children)
	end
	function inst:Destroy()
		local old = rawget(self, "_parent")
		if old and type(old.Children) == "table" then
			local i = table.find(old.Children, self)
			if i then
				table.remove(old.Children, i)
			end
		end
		rawset(self, "_parent", nil)
		rawset(self, "destroyed", true)
	end
	return setmetatable(inst, {
		__index = function(self: any, k: string): any
			if k == "Parent" then
				return rawget(self, "_parent")
			end
			return nil
		end,
		__newindex = function(self: any, k: string, v: any)
			if k == "Parent" then
				local old = rawget(self, "_parent")
				if old == v then
					return
				end
				if old and type(old.Children) == "table" then
					local i = table.find(old.Children, self)
					if i then
						table.remove(old.Children, i)
					end
				end
				rawset(self, "_parent", v)
				if v and type(v.Children) == "table" then
					table.insert(v.Children, self)
				end
			else
				rawset(self, k, v)
			end
		end,
	})
end

local function findByName(root: any, name: string): any
	for _, ch in root.Children do
		if ch.Name == name then
			return ch
		end
		local deeper = findByName(ch, name)
		if deeper then
			return deeper
		end
	end
	return nil
end

local function walkLuau(dir: string, out: { string })
	if not fs.isDir(dir) then
		return
	end
	for _, name in fs.readDir(dir) do
		local full = `{dir}/{name}`
		if fs.isDir(full) then
			walkLuau(full, out)
		elseif string.match(name, "%.luau$") then
			table.insert(out, full)
		end
	end
end

-- Memoized Enum: Enum.UserInputState.Begin == Enum.UserInputState.Begin is true, retaining .Name and .Value.
local function makeEnum(): any
	return setmetatable({}, {
		__index = function(self: any, group: string): any
			local g = setmetatable({}, {
				__index = function(gs: any, key: string): any
					local v = { Name = key, Value = 100, group = group }
					rawset(gs, key, v)
					return v
				end,
			})
			rawset(self, group, g)
			return g
		end,
	})
end

local function makeMathTypes(): { [string]: any }
	return {
		UDim = {
			new = function(s: number, o: number): any
				return { s = s, o = o }
			end,
		},
		UDim2 = {
			fromScale = function(x: number, y: number): any
				return { xs = x, ys = y, xo = 0, yo = 0 }
			end,
			fromOffset = function(x: number, y: number): any
				return { xs = 0, ys = 0, xo = x, yo = y }
			end,
			new = function(xs: number, xo: number, ys: number, yo: number): any
				return { xs = xs, xo = xo, ys = ys, yo = yo }
			end,
		},
		Color3 = {
			fromRGB = function(r: number, g: number, b: number): any
				return { r = r / 255, g = g / 255, b = b / 255 }
			end,
			new = function(r: number, g: number, b: number): any
				return { r = r, g = g, b = b }
			end,
		},
		Vector2 = {
			new = function(x: number, y: number): any
				return { X = x, Y = y }
			end,
		},
		Vector3 = {
			new = function(x: number, y: number, z: number): any
				return { X = x, Y = y, Z = z }
			end,
		},
		CFrame = {
			new = function(x: number, y: number, z: number): any
				return setmetatable({ x = x, y = y, z = z, yaw = 0, pitch = 0 }, {
					__mul = function(a: any, b: any): any
						return {
							x = a.x + (b.x or 0),
							y = a.y + (b.y or 0),
							z = a.z + (b.z or 0),
							yaw = a.yaw + (b.yaw or 0),
							pitch = a.pitch + (b.pitch or 0),
						}
					end,
				})
			end,
			Angles = function(rx: number, ry: number, _rz: number): any
				return setmetatable({ x = 0, y = 0, z = 0, yaw = ry, pitch = rx }, {
					__mul = function(a: any, b: any): any
						return {
							x = a.x + (b.x or 0),
							y = a.y + (b.y or 0),
							z = a.z + (b.z or 0),
							yaw = a.yaw + (b.yaw or 0),
							pitch = a.pitch + (b.pitch or 0),
						}
					end,
				})
			end,
		},
	}
end

local function openLogic(spec: string): (boolean, any)
	local name = string.match(spec, "^@game/ReplicatedStorage/Snake/Logic/(.+)$")
	if name == nil then
		return false, nil
	end
	local ok, mod = pcall(function()
		return (require :: any)("@logic/" .. name)
	end)
	if ok then
		return true, mod
	end
	return false, nil
end

local function makeOpenService(name: string): any
	return setmetatable({ Name = name }, {
		__index = function()
			return function()
				return {
					Connect = function()
						return { Disconnect = function() end }
					end,
				}
			end
		end,
	})
end

local function buildServerHarness(opts: {
	studio: boolean?,
	portalId: number?,
	teleportThrows: boolean?,
	arriveFn: ((player: any, title: string) -> (string, any))?,
}): any
	local built = place.load()
	local gamesSS = (built :: any):GetService("ServerStorage"):FindFirstChild("Games")
	local snakeServer = gamesSS and gamesSS:FindFirstChild("snake")
	t.expect(snakeServer ~= nil).toBe(true)
	local sessionsMod = snakeServer and snakeServer:FindFirstChild("Sessions")
	t.expect(sessionsMod ~= nil).toBe(true)

	local h: any = {
		playerRemoving = signal(),
		heartbeat = signal(),
		readyEv = { OnServerEvent = signal() },
		intentEv = { OnServerEvent = signal() },
		sent = {},
		teleports = {},
		kicks = {},
		arrived = {},
		clock = 0,
		sideEffects = 0,
	}
	h.snapEv = {
		FireClient = function(_: any, p: any, snap: any)
			table.insert(h.sent, { player = p, snap = snap })
		end,
	}
	local remotes: { [string]: any } = {
		Ready = h.readyEv,
		Intent = h.intentEv,
		Snapshot = h.snapEv,
	}
	local env: { [string]: any }
	env = {
		os = {
			clock = function()
				return h.clock
			end,
			time = function()
				return 1000
			end,
		},
		task = {
			spawn = function(fn: any, ...: any)
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				assert(ok, tostring(err))
			end,
			defer = function(fn: any, ...: any)
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				assert(ok, tostring(err))
			end,
			delay = function(_d: number, fn: any)
				h.lastDelay = fn
			end,
		},
		warn = function() end,
		game = {
			GetService = function(_: any, name: string): any
				if h.loading then
					h.sideEffects += 1
				end
				if name == "Players" then
					return { PlayerRemoving = h.playerRemoving }
				elseif name == "RunService" then
					return {
						Heartbeat = h.heartbeat,
						IsStudio = function()
							return opts.studio == true
						end,
					}
				elseif name == "ServerScriptService" then
					return {
						GetAttribute = function(_: any, attr: string): any
							if attr == "PortalPlaceId" then
								return opts.portalId or 0
							end
							return nil
						end,
					}
				elseif name == "TeleportService" then
					return {
						TeleportAsync = function(_: any, dest: number, players: { any })
							if opts.teleportThrows then
								error("teleport unavailable")
							end
							table.insert(h.teleports, { dest = dest, players = players })
						end,
					}
				elseif name == "ReplicatedStorage" then
					return {
						WaitForChild = function(_: any, child: string): any
							if h.loading then
								h.sideEffects += 1
							end
							if child == "Snake" then
								return {
									WaitForChild = function(_: any, sub: string): any
										if sub == "Remotes" then
											return {
												WaitForChild = function(_: any, r: string): any
													return remotes[r]
												end,
											}
										end
										return makeInstance("Folder")
									end,
								}
							end
							return makeInstance("Folder")
						end,
					}
				end
				return makeOpenService(name)
			end,
		},
		require = function(spec: string): any
			local foundLogic, logicMod = openLogic(spec)
			if foundLogic then
				return logicMod
			end
			if spec == "@game/ReplicatedStorage/Snake/Remotes" then
				return {
					get = function(name: string): any
						if h.loading then
							h.sideEffects += 1
						end
						return remotes[name]
					end,
					folder = function(): any
						if h.loading then
							h.sideEffects += 1
						end
						return remotes
					end,
				}
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Rng" then
				return Rng
			elseif spec == "@game/ReplicatedStorage/Arcade/Places" then
				return Places
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Travel" then
				return Travel
			elseif spec == "@game/ServerStorage/Arcade/Wallet" then
				return {
					arrive = function(p: any, title: string): (string, any)
						table.insert(h.arrived, { player = p, title = title })
						if opts.arriveFn then
							return opts.arriveFn(p, title)
						end
						return "play", "free"
					end,
				}
			elseif spec == "@self/Sessions" then
				return luau.load((sessionsMod :: any).Source, { debugName = "Sessions", environment = env })()
			elseif string.sub(spec, 1, 6) == "@self/" then
				return { start = function() end }
			end
			return {}
		end,
	}
	h.loading = true
	h.Server = luau.load((snakeServer :: any).Source, { debugName = "SnakeServer", environment = env })()
	h.loading = false
	return h
end

local function makePlayer(id: number, name: string, kicks: { any }): any
	return {
		UserId = id,
		DisplayName = name,
		Parent = {},
		Kick = function(_: any, msg: string)
			table.insert(kicks, { id = id, msg = msg })
		end,
	}
end

return t.spec("f0213 adapters and hosting", function(it)
	it(
		"namespaces snake/default.project.json and mounts snake in portal/games.project.json with lazy loaders",
		function()
			local snakeProj = serde.decode("json", fs.readFile("default.project.json"))
			local sTree = snakeProj.tree
			t.expect(sTree.Players["$properties"].CharacterAutoLoads).toBe(false)
			t.expect(sTree.ServerScriptService["$attributes"].PortalPlaceId).toBe(0)
			t.expect(sTree.ServerScriptService["$attributes"].PaidPlay).toBe("test")
			t.expect(sTree.ReplicatedStorage.Snake ~= nil).toBe(true)
			t.expect(sTree.ReplicatedStorage.Snake["$path"]).toBe("src/shared")
			local sRemotes = sTree.ReplicatedStorage.Snake.Remotes
			t.expect(sRemotes ~= nil and sRemotes["$className"]).toBe("Folder")
			t.expect(sRemotes.Ready["$className"]).toBe("RemoteEvent")
			t.expect(sRemotes.Intent["$className"]).toBe("RemoteEvent")
			t.expect(sRemotes.Snapshot["$className"]).toBe("RemoteEvent")
			t.expect(sTree.ReplicatedStorage.Games.snake["$path"]).toBe("src/client")
			t.expect(sTree.ServerStorage.Games.snake["$path"]).toBe("src/server")
			t.expect(sTree.ServerScriptService.Bootstrap["$path"]).toBe("src/bootstrap/server")
			t.expect(sTree.StarterPlayer.StarterPlayerScripts.Bootstrap["$path"]).toBe("src/bootstrap/client")
			t.expect(sTree.ReplicatedStorage.Shared).toBe(nil)
			t.expect(sTree.ServerScriptService.Server).toBe(nil)
			t.expect(sTree.StarterPlayer.StarterPlayerScripts.Client).toBe(nil)

			local gamesProj = serde.decode("json", fs.readFile("../portal/games.project.json"))
			local gTree = gamesProj.tree
			t.expect(gTree.ReplicatedStorage.Snake["$path"]).toBe("../snake/src/shared")
			t.expect(gTree.ReplicatedStorage.Snake.Remotes.Ready["$className"]).toBe("RemoteEvent")
			t.expect(gTree.ReplicatedStorage.Snake.Remotes.Intent["$className"]).toBe("RemoteEvent")
			t.expect(gTree.ReplicatedStorage.Snake.Remotes.Snapshot["$className"]).toBe("RemoteEvent")
			t.expect(gTree.ReplicatedStorage.Games.snake["$path"]).toBe("../snake/src/client")
			t.expect(gTree.ServerStorage.Games.snake["$path"]).toBe("../snake/src/server")
			t.expect(table.find(Hosted.mounted(gamesProj), "snake") ~= nil).toBe(true)

			local gServer = fs.readFile("../portal/src/games/server/Main.server.luau")
			local gClient = fs.readFile("../portal/src/games/client/Main.client.luau")
			t.expect(string.find(gServer, "snake%s*=%s*function%(") ~= nil).toBe(true)
			t.expect(string.find(gServer, "@game/ServerStorage/Games/snake", 1, true) ~= nil).toBe(true)
			t.expect(string.find(gClient, "snake%s*=%s*function%(") ~= nil).toBe(true)
			t.expect(string.find(gClient, "@game/ReplicatedStorage/Games/snake", 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"keeps zero running scripts in src/server and src/client, starts files strict, and loads Remotes and standalone bootstraps cleanly",
		function()
			local entryFiles: { string } = {}
			walkLuau("src/server", entryFiles)
			walkLuau("src/client", entryFiles)
			t.expect(#entryFiles >= 8).toBe(true)
			for _, path in entryFiles do
				t.expect(string.match(path, "%.server%.luau$") == nil).toBe(true)
				t.expect(string.match(path, "%.client%.luau$") == nil).toBe(true)
				local src = fs.readFile(path)
				t.expect(string.sub(src, 1, 9)).toBe("--!strict")
				t.expect(string.find(src, "@game/ReplicatedStorage/Shared/", 1, true) == nil).toBe(true)
			end
			-- Scope Receipts.start non-call check strictly to Sessions.luau so f0215 Revives.luau stays free
			t.expect(string.find(fs.readFile("src/server/Sessions.luau"), "Receipts%.start") == nil)
				.toBe(true)

			-- Remotes.luau resolves ReplicatedStorage.Snake.Remotes.<name>
			local readyStub, intentStub, snapStub = {}, {}, {}
			local remotesFolder = {
				WaitForChild = function(_: any, name: string): any
					if name == "Ready" then
						return readyStub
					elseif name == "Intent" then
						return intentStub
					elseif name == "Snapshot" then
						return snapStub
					end
					return nil
				end,
			}
			local remotesEnv: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						t.expect(name).toBe("ReplicatedStorage")
						return {
							WaitForChild = function(_: any, child: string): any
								t.expect(child).toBe("Snake")
								return {
									WaitForChild = function(_: any, sub: string): any
										t.expect(sub).toBe("Remotes")
										return remotesFolder
									end,
								}
							end,
						}
					end,
				},
			}
			local Remotes = luau.load(
				fs.readFile("src/shared/Remotes.luau"),
				{ debugName = "Remotes", environment = remotesEnv }
			)()
			t.expect(Remotes.folder()).toBe(remotesFolder)
			t.expect(Remotes.get("Ready")).toBe(readyStub)
			t.expect(Remotes.get("Intent")).toBe(intentStub)
			t.expect(Remotes.get("Snapshot")).toBe(snapStub)

			-- bootstrap/server/Main.server.luau passes a solo context tracking Players
			local bsCtx: any = nil
			local playerAdded = signal()
			local existing = { UserId = 1, DisplayName = "P1", Parent = {} }
			local bsEnv: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						if name == "Players" then
							return {
								PlayerAdded = playerAdded,
								PlayerRemoving = signal(),
								GetPlayers = function()
									return { existing }
								end,
							}
						end
						return makeOpenService(name)
					end,
				},
				task = {
					spawn = function(fn: any, ...: any)
						fn(...)
					end,
				},
				require = function(spec: string): any
					if spec == "@game/ServerStorage/Games/snake" then
						return {
							start = function(ctx: any)
								bsCtx = ctx
							end,
						}
					end
					return {}
				end,
			}
			luau.load(
				fs.readFile("src/bootstrap/server/Main.server.luau"),
				{ debugName = "ServerBootstrap", environment = bsEnv }
			)()
			t.expect(bsCtx ~= nil).toBe(true)
			t.expect(bsCtx.mode).toBe("solo")
			local admittedSeen: { any } = {}
			bsCtx.onAdmit(function(p: any)
				table.insert(admittedSeen, p)
			end)
			t.expect(bsCtx.admitted(existing)).toBe(true)
			t.expect(#admittedSeen).toBe(1)

			-- bootstrap/client/Main.client.luau calls Games/snake.start()
			local clientStarted = 0
			local bcEnv: { [string]: any } = {
				require = function(spec: string): any
					if spec == "@game/ReplicatedStorage/Games/snake" then
						return {
							start = function()
								clientStarted += 1
							end,
						}
					end
					return {}
				end,
			}
			luau.load(
				fs.readFile("src/bootstrap/client/Main.client.luau"),
				{ debugName = "ClientBootstrap", environment = bcEnv }
			)()
			t.expect(clientStarted).toBe(1)
		end
	)

	it(
		"server entry is silent at load, errors synchronously on bogus/arena modes before started=true, is idempotent, forwards intents, steps Heartbeat, and cleans up on leave",
		function()
			local h = buildServerHarness({ studio = true })
			t.expect(h.sideEffects).toBe(0)

			local admitFns: { (any) -> () } = {}
			local admittedMap: { [any]: boolean } = {}
			t.expect(function()
				h.Server.start({
					game = "snake",
					mode = "bogus",
					cap = 1,
					admitted = function()
						return false
					end,
					onAdmit = function(fn: (any) -> ())
						table.insert(admitFns, fn)
					end,
				})
			end).toThrow()
			t.expect(#admitFns).toBe(0)

			t.expect(function()
				h.Server.start({
					game = "snake",
					mode = "arena",
					cap = 24,
					admitted = function()
						return false
					end,
					onAdmit = function(fn: (any) -> ())
						table.insert(admitFns, fn)
					end,
				})
			end).toThrow()
			t.expect(#admitFns).toBe(0)

			local ctx = {
				game = "snake",
				mode = "solo",
				cap = 8,
				admitted = function(p: any): boolean
					return admittedMap[p] == true
				end,
				onAdmit = function(fn: (any) -> ())
					table.insert(admitFns, fn)
				end,
			}
			h.Server.start(ctx)
			h.Server.start(ctx)
			t.expect(#admitFns).toBe(1)

			local alice = makePlayer(1, "Alice", h.kicks)
			local intruder = makePlayer(2, "Mallory", h.kicks)

			h.readyEv.OnServerEvent.fire(intruder)
			h.intentEv.OnServerEvent.fire(intruder, "boost", true)
			t.expect(#h.sent).toBe(0)

			admittedMap[alice] = true
			admitFns[1](alice)
			t.expect(#h.arrived).toBe(1)
			t.expect(h.arrived[1].title).toBe("snake")

			h.readyEv.OnServerEvent.fire(alice)
			t.expect(#h.sent).toBe(1)
			t.expect(h.sent[1].snap.snakes[1].name).toBe("Alice")

			h.clock = 0.1
			h.intentEv.OnServerEvent.fire(alice, "boost", true)
			h.clock = 0.2
			h.heartbeat.fire(0.05)
			t.expect(#h.sent >= 2).toBe(true)
			t.expect(h.sent[#h.sent].snap.snakes[1].boosting).toBe(true)

			h.playerRemoving.fire(alice)
			local before = #h.sent
			h.clock = 1.0
			h.heartbeat.fire(0.05)
			t.expect(#h.sent).toBe(before)
		end
	)

	it(
		"server handles yielding Wallet.arrive (early Ready buffer, disconnect cleanup), non-Studio back refusal + TeleportAsync kick fallback, and Studio back allowed",
		function()
			local pending: { [any]: thread } = {}
			local verdicts: { [any]: string } = {}
			local h = buildServerHarness({
				studio = false,
				portalId = 999999,
				arriveFn = function(p: any, _title: string): (string, any)
					pending[p] = coroutine.running()
					coroutine.yield()
					return verdicts[p] or "play", "free"
				end,
			})
			local admitFn: ((any) -> ())? = nil
			local admittedMap: { [any]: boolean } = {}
			h.Server.start({
				game = "snake",
				mode = "solo",
				cap = 8,
				admitted = function(p: any): boolean
					return admittedMap[p] == true
				end,
				onAdmit = function(fn: (any) -> ())
					admitFn = fn
				end,
			})
			local function fireAdmit(p: any)
				local co = coroutine.create(admitFn :: (any) -> ())
				local ok, err = coroutine.resume(co, p)
				assert(ok, tostring(err))
			end

			-- 1. Early Ready while Wallet.arrive yields is buffered and flushed after "play"
			local alice = makePlayer(11, "Alice", h.kicks)
			admittedMap[alice] = true
			fireAdmit(alice)
			h.readyEv.OnServerEvent.fire(alice)
			t.expect(#h.sent).toBe(0)
			verdicts[alice] = "play"
			assert(coroutine.resume(pending[alice]))
			t.expect(#h.sent).toBe(1)
			t.expect(h.sent[1].player).toBe(alice)

			-- 2. Disconnect during yield creates no leaked session
			local bob = makePlayer(12, "Bob", h.kicks)
			admittedMap[bob] = true
			fireAdmit(bob)
			h.readyEv.OnServerEvent.fire(bob)
			bob.Parent = nil
			h.playerRemoving.fire(bob)
			verdicts[bob] = "play"
			local sentBefore = #h.sent
			assert(coroutine.resume(pending[bob]))
			h.clock = 5.0
			h.heartbeat.fire(0.05)
			for i = sentBefore + 1, #h.sent do
				t.expect(h.sent[i].player ~= bob).toBe(true)
			end

			-- 3. Non-Studio "back" with PortalPlaceId teleports and creates no session even on later Ready/Intent/Heartbeat
			local carol = makePlayer(13, "Carol", h.kicks)
			admittedMap[carol] = true
			fireAdmit(carol)
			h.readyEv.OnServerEvent.fire(carol)
			verdicts[carol] = "back"
			assert(coroutine.resume(pending[carol]))
			t.expect(#h.teleports).toBe(1)
			t.expect(h.teleports[1].dest).toBe(999999)
			t.expect(h.teleports[1].players[1]).toBe(carol)
			t.expect(#h.kicks).toBe(0)
			local carolCheckStart = #h.sent
			h.readyEv.OnServerEvent.fire(carol)
			h.intentEv.OnServerEvent.fire(carol, "boost", true)
			h.clock = 6.0
			h.heartbeat.fire(0.05)
			for i = carolCheckStart + 1, #h.sent do
				t.expect(h.sent[i].player ~= carol).toBe(true)
			end

			-- 4. TeleportAsync failure falls back to Kick with zero snapshots sent
			local hFail = buildServerHarness({
				studio = false,
				portalId = 999999,
				teleportThrows = true,
				arriveFn = function(): (string, any)
					return "back", nil
				end,
			})
			local admitFail: ((any) -> ())? = nil
			hFail.Server.start({
				game = "snake",
				mode = "solo",
				cap = 8,
				admitted = function()
					return true
				end,
				onAdmit = function(fn: (any) -> ())
					admitFail = fn
				end,
			})
			local frank = makePlayer(16, "Frank", hFail.kicks)
			local coFail = coroutine.create(admitFail :: (any) -> ())
			local okFail, errFail = coroutine.resume(coFail, frank)
			assert(okFail, tostring(errFail))
			t.expect(#hFail.kicks).toBe(1)
			t.expect(#hFail.sent).toBe(0)

			-- 5. Non-Studio "back" without PortalPlaceId kicks immediately and creates no session
			local hNoPortal = buildServerHarness({
				studio = false,
				portalId = 0,
				arriveFn = function(): (string, any)
					return "back", nil
				end,
			})
			local admitNoPortal: ((any) -> ())? = nil
			hNoPortal.Server.start({
				game = "snake",
				mode = "solo",
				cap = 8,
				admitted = function()
					return true
				end,
				onAdmit = function(fn: (any) -> ())
					admitNoPortal = fn
				end,
			})
			local dave = makePlayer(14, "Dave", hNoPortal.kicks)
			local coNoPortal = coroutine.create(admitNoPortal :: (any) -> ())
			local okNP, errNP = coroutine.resume(coNoPortal, dave)
			assert(okNP, tostring(errNP))
			t.expect(#hNoPortal.kicks).toBe(1)
			t.expect(#hNoPortal.sent).toBe(0)

			-- 6. Studio "back" is allowed to play
			local hStudio = buildServerHarness({
				studio = true,
				portalId = 0,
				arriveFn = function(): (string, any)
					return "back", nil
				end,
			})
			local admitStudio: ((any) -> ())? = nil
			hStudio.Server.start({
				game = "snake",
				mode = "solo",
				cap = 8,
				admitted = function()
					return true
				end,
				onAdmit = function(fn: (any) -> ())
					admitStudio = fn
				end,
			})
			local eve = makePlayer(15, "Eve", hStudio.kicks)
			local coSt = coroutine.create(admitStudio :: (any) -> ())
			local okSt, errSt = coroutine.resume(coSt, eve)
			assert(okSt, tostring(errSt))
			hStudio.readyEv.OnServerEvent.fire(eve)
			t.expect(#hStudio.kicks).toBe(0)
			t.expect(#hStudio.sent).toBe(1)
		end
	)

	it(
		"client Controls uses memoized Enum, binds priority 2500, wires {lookBy, arrows, padLook} hooks, passes releases under TestPurchase/TextBox, resets on controller switch/focus loss/viewport resize, and translates touch insets",
		function()
			local built = place.load()
			local gamesRS = (built :: any):GetService("ReplicatedStorage"):FindFirstChild("Games")
			local snakeClient = gamesRS and gamesRS:FindFirstChild("snake")
			local controlsMod = snakeClient and snakeClient:FindFirstChild("Controls")
			t.expect(controlsMod ~= nil).toBe(true)

			local enum = makeEnum()
			local boundPriority: number? = nil
			local boundFn: ((string, any, any) -> any)? = nil
			local fired: { { kind: any, value: any } } = {}
			local lookCalls: { { dx: number, dy: number } } = {}
			local arrowCalls: { any } = {}
			local padLookCalls: { { x: number, y: number } } = {}
			local focusLost = signal()
			local inputBegan, inputChanged, inputEnded = signal(), signal(), signal()
			local viewportChanged = signal()
			local testOpen = false
			local textBox: any = nil
			local cameraObj = {
				ViewportSize = { X = 800, Y = 400 },
				GetPropertyChangedSignal = function(_: any, prop: string): any
					if prop == "ViewportSize" then
						return viewportChanged
					end
					return signal()
				end,
			}
			local mathTypes = makeMathTypes()
			local env: { [string]: any }
			env = {
				Instance = { new = makeInstance },
				UDim = mathTypes.UDim,
				UDim2 = mathTypes.UDim2,
				Color3 = mathTypes.Color3,
				Vector2 = mathTypes.Vector2,
				Enum = enum,
				task = {
					spawn = function(fn: any, ...: any)
						fn(...)
					end,
				},
				workspace = { CurrentCamera = cameraObj },
				game = {
					GetService = function(_: any, name: string): any
						if name == "ContextActionService" then
							return {
								BindActionAtPriority = function(
									_: any,
									_n: string,
									fn: any,
									_t: boolean,
									prio: number
								)
									boundFn = fn
									boundPriority = prio
								end,
							}
						elseif name == "GuiService" then
							return {
								TouchControlsEnabled = true,
								GetInsetArea = function()
									return { Min = { X = 0, Y = 40 }, Max = { X = 800, Y = 440 } }
								end,
							}
						elseif name == "UserInputService" then
							return {
								InputBegan = inputBegan,
								InputChanged = inputChanged,
								InputEnded = inputEnded,
								WindowFocusReleased = focusLost,
								GetFocusedTextBox = function()
									return textBox
								end,
							}
						elseif name == "Players" then
							return {
								LocalPlayer = {
									WaitForChild = function()
										return makeInstance("PlayerGui")
									end,
								},
							}
						end
						return makeOpenService(name)
					end,
				},
				require = function(spec: string): any
					if spec == "@game/ReplicatedStorage/Snake/Logic/SnakeView" then
						return SnakeView
					elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Pad" then
						return Pad
					elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Touch" then
						return Touch
					elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Look" then
						return Look
					elseif spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
						return {
							isOpen = function()
								return testOpen
							end,
						}
					elseif spec == "@game/ReplicatedStorage/Snake/Remotes" then
						return {
							get = function(n: string): any
								if n == "Intent" then
									return {
										FireServer = function(_: any, k: any, v: any)
											table.insert(fired, { kind = k, value = v })
										end,
									}
								end
								return {}
							end,
						}
					end
					return {}
				end,
			}

			local Controls =
				luau.load((controlsMod :: any).Source, { debugName = "Controls", environment = env })()
			Controls.start({
				lookBy = function(dx: number, dy: number)
					table.insert(lookCalls, { dx = dx, dy = dy })
				end,
				arrows = function(a: any)
					table.insert(arrowCalls, a)
				end,
				padLook = function(x: number, y: number)
					table.insert(padLookCalls, { x = x, y = y })
				end,
			})
			t.expect(boundPriority).toBe(SnakeView.CONTROLS_PRIORITY)
			local cb = boundFn :: (string, any, any) -> any

			-- Keyboard press/release with real memoized Enum objects
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.A,
				UserInputType = enum.UserInputType.Keyboard,
			})
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.Space,
				UserInputType = enum.UserInputType.Keyboard,
			})
			t.expect(fired[1]).toEqual({ kind = "turn", value = "Left" })
			t.expect(fired[2]).toEqual({ kind = "boost", value = true })

			-- Arrow press & release-through under TestPurchase.isOpen()
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.Left,
				UserInputType = enum.UserInputType.Keyboard,
			})
			t.expect(#arrowCalls >= 1 and arrowCalls[#arrowCalls].left).toBe(true)

			testOpen = true
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.D,
				UserInputType = enum.UserInputType.Keyboard,
			})
			t.expect(#fired).toBe(2)
			cb("SnakeControls", enum.UserInputState.End, {
				KeyCode = enum.KeyCode.Space,
				UserInputType = enum.UserInputType.Keyboard,
			})
			cb("SnakeControls", enum.UserInputState.End, {
				KeyCode = enum.KeyCode.Left,
				UserInputType = enum.UserInputType.Keyboard,
			})
			t.expect(fired[#fired]).toEqual({ kind = "boost", value = false })
			t.expect(arrowCalls[#arrowCalls].left).toBe(false)
			testOpen = false

			-- Focused TextBox blocks presses while passing releases
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.Space,
				UserInputType = enum.UserInputType.Keyboard,
			})
			local afterHold = #fired
			textBox = {}
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.D,
				UserInputType = enum.UserInputType.Keyboard,
			})
			t.expect(#fired).toBe(afterHold)
			cb("SnakeControls", enum.UserInputState.End, {
				KeyCode = enum.KeyCode.Space,
				UserInputType = enum.UserInputType.Keyboard,
			})
			t.expect(fired[#fired]).toEqual({ kind = "boost", value = false })
			textBox = nil

			-- Focus loss clears held boost, held arrows, and padLook(0, 0)
			cb("SnakeControls", enum.UserInputState.Change, {
				KeyCode = enum.KeyCode.Thumbstick2,
				UserInputType = enum.UserInputType.Gamepad1,
				Position = { X = 0.7, Y = 0 },
			})
			t.expect(padLookCalls[#padLookCalls].x > 0).toBe(true)
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.ButtonR2,
				UserInputType = enum.UserInputType.Gamepad1,
			})
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.Right,
				UserInputType = enum.UserInputType.Keyboard,
			})
			t.expect(arrowCalls[#arrowCalls].right).toBe(true)
			local preFocus = #fired
			focusLost.fire()
			t.expect(#fired > preFocus).toBe(true)
			t.expect(fired[#fired]).toEqual({ kind = "boost", value = false })
			local resetArrows = arrowCalls[#arrowCalls]
			t.expect(resetArrows.up).toBe(false)
			t.expect(resetArrows.down).toBe(false)
			t.expect(resetArrows.left).toBe(false)
			t.expect(resetArrows.right).toBe(false)
			t.expect(padLookCalls[#padLookCalls].x).toBe(0)
			t.expect(padLookCalls[#padLookCalls].y).toBe(0)

			-- Gamepad Thumbstick1 turns, Thumbstick2 calls padLook, controller switch resets boost & padLook(0,0)
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.ButtonR2,
				UserInputType = enum.UserInputType.Gamepad1,
			})
			local preStick = #fired
			cb("SnakeControls", enum.UserInputState.Change, {
				KeyCode = enum.KeyCode.Thumbstick1,
				UserInputType = enum.UserInputType.Gamepad1,
				Position = { X = -0.9, Y = 0 },
			})
			local sawStickTurn = false
			for i = preStick + 1, #fired do
				if fired[i].kind == "turn" and fired[i].value == "Left" then
					sawStickTurn = true
				end
			end
			t.expect(sawStickTurn).toBe(true)

			cb("SnakeControls", enum.UserInputState.Change, {
				KeyCode = enum.KeyCode.Thumbstick2,
				UserInputType = enum.UserInputType.Gamepad1,
				Position = { X = 0.8, Y = 0 },
			})
			t.expect(#padLookCalls >= 1 and padLookCalls[#padLookCalls].x > 0).toBe(true)

			local preSwitch = #fired
			cb("SnakeControls", enum.UserInputState.Begin, {
				KeyCode = enum.KeyCode.DPadRight,
				UserInputType = enum.UserInputType.Gamepad2,
			})
			local sawSwitchRelease = false
			for i = preSwitch + 1, #fired do
				if fired[i].kind == "boost" and fired[i].value == false then
					sawSwitchRelease = true
				end
			end
			t.expect(sawSwitchRelease).toBe(true)
			t.expect(padLookCalls[#padLookCalls].x == 0 and padLookCalls[#padLookCalls].y == 0).toBe(true)

			-- Touch with non-zero CoreUISafeInsets (Min.Y = 40): hit BOOST in raw coords, drag look, resize resets BOOST
			local layout = SnakeView.touchLayout(800, 400)
			local boostRect: SnakeView.Rect? = nil
			for _, btn in layout.buttons do
				if btn.name == "BOOST" then
					boostRect = btn.rect
				end
			end
			local br = boostRect :: SnakeView.Rect
			local touchBoost = {
				UserInputType = enum.UserInputType.Touch,
				Position = { X = br.x + br.w / 2, Y = br.y + br.h / 2 + 40 },
			}
			local preTouch = #fired
			inputBegan.fire(touchBoost, false)
			t.expect(#fired > preTouch and fired[#fired].kind == "boost" and fired[#fired].value).toBe(true)

			local touchLook = {
				UserInputType = enum.UserInputType.Touch,
				Position = { X = 200, Y = 160 },
			}
			inputBegan.fire(touchLook, false)
			touchLook.Position = { X = 250, Y = 160 }
			inputChanged.fire(touchLook, false)
			t.expect(#lookCalls >= 1 and lookCalls[#lookCalls].dx > 0).toBe(true)

			-- Viewport resize resets held touch BOOST cleanly
			local preResize = #fired
			cameraObj.ViewportSize = { X = 400, Y = 800 }
			viewportChanged.fire()
			local sawResizeRelease = false
			for i = preResize + 1, #fired do
				if fired[i].kind == "boost" and fired[i].value == false then
					sawResizeRelease = true
				end
			end
			t.expect(sawResizeRelease).toBe(true)
		end
	)

	it(
		"client Camera tracks head tile changes at eyeHeight and widens FOV when boosting; BoardView, Minimap, HudView, and client/init wire snapshots cleanly",
		function()
			local built = place.load()
			local gamesRS = (built :: any):GetService("ReplicatedStorage"):FindFirstChild("Games")
			local snakeClient = gamesRS and gamesRS:FindFirstChild("snake")
			local camMod = snakeClient and snakeClient:FindFirstChild("Camera")
			local hudMod = snakeClient and snakeClient:FindFirstChild("HudView")
			local boardMod = snakeClient and snakeClient:FindFirstChild("BoardView")
			local miniMod = snakeClient and snakeClient:FindFirstChild("Minimap")
			t.expect(camMod ~= nil and hudMod ~= nil and boardMod ~= nil and miniMod ~= nil).toBe(true)

			local mathTypes = makeMathTypes()
			local enum = makeEnum()

			-- Camera: eyeHeight = 2.4, prevHead stays across identical-head snapshots, boost FOV widens +8
			local renderFn: ((number) -> ())? = nil
			local clock = 0
			local cameraInst: any = { FieldOfView = 70, CFrame = nil, CameraType = nil }
			local camEnv: { [string]: any } = {
				CFrame = mathTypes.CFrame,
				Enum = enum,
				os = {
					clock = function()
						return clock
					end,
				},
				workspace = { CurrentCamera = cameraInst },
				game = {
					GetService = function(_: any, name: string): any
						if name == "RunService" then
							return {
								BindToRenderStep = function(_: any, _n: string, _p: number, fn: any)
									renderFn = fn
								end,
							}
						end
						return makeOpenService(name)
					end,
				},
				require = function(spec: string): any
					if spec == "@game/ReplicatedStorage/Snake/Logic/SnakeView" then
						return SnakeView
					elseif spec == "@game/ReplicatedStorage/Snake/Logic/Maps" then
						return Maps
					elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Look" then
						return Look
					elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Pad" then
						return Pad
					end
					return {}
				end,
			}
			local Camera = luau.load((camMod :: any).Source, { debugName = "Camera", environment = camEnv })()
			Camera.start()
			t.expect(renderFn ~= nil).toBe(true)
			local step = renderFn :: (number) -> ()
			local function camSnap(hx: number, boost: boolean): any
				return {
					seq = 1,
					map = 1,
					side = 20,
					goal = 12,
					phase = "play",
					timer = 0,
					walls = {},
					apples = {},
					golden = nil,
					crumbs = {},
					snakes = {
						{
							id = 1,
							name = "Alice",
							body = { { x = hx, y = 5 }, { x = hx - 1, y = 5 } },
							heading = "E",
							lives = 3,
							score = 0,
							state = "alive",
							timer = 0,
							boosting = boost,
						},
					},
					selfId = 1,
					mapChanged = true,
				}
			end
			Camera.push(camSnap(5, false))
			clock = 0.05
			Camera.push(camSnap(6, true))
			clock = 0.10 -- 0.05 s into 0.125 s boosted step -> interpolated
			Camera.push(camSnap(6, true)) -- identical head must NOT reset prevHead
			step(0.016)
			t.expect(cameraInst.CFrame ~= nil).toBe(true)
			t.expect(cameraInst.CFrame.y).toBeNear(SnakeView.SCALE.eyeHeight, 1e-6)
			local x5 = SnakeView.world(5, 5)
			local x6 = SnakeView.world(6, 5)
			t.expect(cameraInst.CFrame.x > x5 and cameraInst.CFrame.x < x6).toBe(true)
			t.expect(cameraInst.FieldOfView)
				.toBeNear(SnakeView.SCALE.fieldOfView + SnakeView.SCALE.boostFov, 1e-6)

			-- HudView: all 7 labels
			local playerGui = makeInstance("PlayerGui")
			local hudEnv: { [string]: any } = {
				Instance = { new = makeInstance },
				UDim = mathTypes.UDim,
				UDim2 = mathTypes.UDim2,
				Color3 = mathTypes.Color3,
				Enum = enum,
				require = function(spec: string): any
					if spec == "@game/ReplicatedStorage/Snake/Logic/SnakeView" then
						return SnakeView
					end
					return {}
				end,
			}
			local HudView =
				luau.load((hudMod :: any).Source, { debugName = "HudView", environment = hudEnv })()
			local handle = HudView.mount(playerGui)
			HudView.update(handle, {
				lengthText = "6 / 12",
				length = 6,
				goal = 12,
				map = 3,
				lives = 2,
				score = 160,
				banner = "Ready",
				showBoost = true,
				goldenSeconds = 4,
			})
			local banner = findByName(playerGui, "Banner")
			t.expect(banner ~= nil and banner.Visible and banner.Text).toBe("Ready")
			t.expect(string.find(findByName(playerGui, "Length").Text, "6 / 12", 1, true) ~= nil).toBe(true)
			t.expect(string.find(findByName(playerGui, "Map").Text, "3", 1, true) ~= nil).toBe(true)
			t.expect(string.find(findByName(playerGui, "Lives").Text, "2", 1, true) ~= nil).toBe(true)
			t.expect(string.find(findByName(playerGui, "Score").Text, "160", 1, true) ~= nil).toBe(true)
			t.expect(findByName(playerGui, "Boost").Visible).toBe(true)
			t.expect(string.find(findByName(playerGui, "Golden").Text, "4", 1, true) ~= nil).toBe(true)

			-- BoardView: own head & name tag omitted, remote head/tag kept, dying translucent, over hidden, food present
			local wsFolder = makeInstance("Workspace")
			local boardEnv: { [string]: any } = {
				Instance = { new = makeInstance },
				Vector3 = mathTypes.Vector3,
				CFrame = mathTypes.CFrame,
				Color3 = mathTypes.Color3,
				UDim = mathTypes.UDim,
				UDim2 = mathTypes.UDim2,
				Enum = enum,
				workspace = wsFolder,
				require = function(spec: string): any
					if spec == "@game/ReplicatedStorage/Snake/Logic/SnakeView" then
						return SnakeView
					elseif spec == "@game/ReplicatedStorage/Snake/Logic/Maps" then
						return Maps
					end
					return {}
				end,
			}
			local BoardView =
				luau.load((boardMod :: any).Source, { debugName = "BoardView", environment = boardEnv })()
			local bHandle = BoardView.mount(wsFolder)
			BoardView.update(bHandle, {
				seq = 1,
				map = 1,
				side = 20,
				goal = 12,
				phase = "play",
				timer = 0,
				walls = {},
				apples = { { x = 10, y = 10 } },
				golden = { x = 8, y = 8, timer = 5 },
				crumbs = { { x = 6, y = 6 } },
				snakes = {
					{
						id = 1,
						name = "Alice",
						body = { { x = 5, y = 5 }, { x = 4, y = 5 } },
						heading = "E",
						lives = 3,
						score = 0,
						state = "alive",
						timer = 0,
						boosting = false,
					},
					{
						id = 2,
						name = "Bob",
						body = { { x = 12, y = 12 }, { x = 11, y = 12 } },
						heading = "N",
						lives = 3,
						score = 0,
						state = "dying",
						timer = 1,
						boosting = false,
					},
					{
						id = 3,
						name = "Carol",
						body = { { x = 16, y = 16 } },
						heading = "S",
						lives = 0,
						score = 0,
						state = "over",
						timer = 0,
						boosting = false,
					},
				},
				selfId = 1,
				mapChanged = true,
			}, {})
			local nameTexts: { string } = {}
			local foundAliceHead = false
			local foundBobHead = false
			local foundCarolHead = false
			local foundDyingHalf = false
			local foundApple = false
			local foundGolden = false
			local foundCrumb = false
			for _, d in wsFolder:GetDescendants() do
				if d.ClassName == "TextLabel" and d.Text ~= "" then
					table.insert(nameTexts, d.Text)
				end
				if d.ClassName == "Part" then
					if d.Name == "Head_1" then
						foundAliceHead = true
					elseif d.Name == "Head_2" then
						foundBobHead = true
					elseif d.Name == "Head_3" then
						foundCarolHead = true
					elseif d.Name == "Apple" then
						foundApple = true
					elseif d.Name == "GoldenApple" then
						foundGolden = true
					elseif d.Name == "Crumb" then
						foundCrumb = true
					end
					if d.Transparency == 0.5 then
						foundDyingHalf = true
					end
				end
			end
			t.expect(foundAliceHead).toBe(false)
			t.expect(foundBobHead).toBe(true)
			t.expect(foundCarolHead).toBe(false)
			t.expect(table.find(nameTexts, "Alice")).toBe(nil)
			t.expect(table.find(nameTexts, "Bob") ~= nil).toBe(true)
			t.expect(table.find(nameTexts, "Carol")).toBe(nil)
			t.expect(foundDyingHalf).toBe(true)
			t.expect(foundApple).toBe(true)
			t.expect(foundGolden).toBe(true)
			t.expect(foundCrumb).toBe(true)

			-- Minimap: mounts SnakeMinimap and populates rendered children on update
			local miniEnv: { [string]: any } = {
				Instance = { new = makeInstance },
				UDim = mathTypes.UDim,
				UDim2 = mathTypes.UDim2,
				Color3 = mathTypes.Color3,
				Enum = enum,
				require = function(spec: string): any
					if spec == "@game/ReplicatedStorage/Snake/Logic/SnakeView" then
						return SnakeView
					end
					return {}
				end,
			}
			local Minimap =
				luau.load((miniMod :: any).Source, { debugName = "Minimap", environment = miniEnv })()
			local mHandle = Minimap.mount(playerGui)
			Minimap.update(
				mHandle,
				SnakeView.minimap({
					seq = 1,
					map = 1,
					side = 20,
					goal = 12,
					phase = "play",
					timer = 0,
					walls = { { x = 5, y = 5, dir = "H" :: "H", length = 3 } },
					apples = { { x = 10, y = 10 } },
					golden = { x = 8, y = 8, timer = 4 },
					crumbs = { { x = 6, y = 6 } },
					snakes = {
						{
							id = 1,
							name = "Alice",
							body = { { x = 5, y = 5 } },
							heading = "E",
							lives = 3,
							score = 0,
							state = "alive",
							timer = 0,
							boosting = false,
						},
					},
					selfId = 1,
					mapChanged = true,
				}, {})
			)
			local miniGui = findByName(playerGui, "SnakeMinimap")
			t.expect(miniGui ~= nil).toBe(true)
			t.expect(#miniGui:GetDescendants() >= 4).toBe(true)

			-- client/init: silent at load (incl. Remotes), idempotent, passes Camera hooks to Controls, caches walls
			local readyCount, testPurchaseCount, sideEffects = 0, 0, 0
			local loading = true
			local snapEv = { OnClientEvent = signal() }
			local camPushed = 0
			local boardWallsSeen: { any } = {}
			local miniUpdated = 0
			local hudUpdated = 0
			local controlsHooks: any = nil
			local camStub = {
				push = function()
					camPushed += 1
				end,
				lookBy = function() end,
				arrows = function() end,
				padLook = function() end,
				start = function() end,
			}
			local cEnv: { [string]: any } = {
				task = {
					spawn = function(fn: any, ...: any)
						fn(...)
					end,
				},
				game = {
					GetService = function(_: any, name: string): any
						if loading then
							sideEffects += 1
						end
						if name == "Players" then
							return {
								LocalPlayer = {
									WaitForChild = function()
										return playerGui
									end,
								},
							}
						end
						return makeOpenService(name)
					end,
				},
				workspace = wsFolder,
				require = function(spec: string): any
					local okLogic, mod = openLogic(spec)
					if okLogic then
						return mod
					end
					if spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
						return {
							start = function()
								testPurchaseCount += 1
							end,
						}
					elseif spec == "@game/ReplicatedStorage/Snake/Remotes" then
						return {
							get = function(n: string): any
								if loading then
									sideEffects += 1
								end
								if n == "Ready" then
									return {
										FireServer = function()
											readyCount += 1
										end,
									}
								elseif n == "Snapshot" then
									return snapEv
								end
								return {}
							end,
							folder = function(): any
								if loading then
									sideEffects += 1
								end
								return {}
							end,
						}
					elseif spec == "@self/Camera" then
						return camStub
					elseif spec == "@self/Controls" then
						return {
							start = function(hooks: any)
								controlsHooks = hooks
							end,
						}
					elseif spec == "@self/BoardView" then
						return {
							mount = function()
								return {}
							end,
							update = function(_h: any, _s: any, cw: any)
								table.insert(boardWallsSeen, cw)
							end,
						}
					elseif spec == "@self/Minimap" then
						return {
							mount = function()
								return {}
							end,
							update = function()
								miniUpdated += 1
							end,
						}
					elseif spec == "@self/HudView" then
						return {
							mount = function()
								return {}
							end,
							update = function()
								hudUpdated += 1
							end,
						}
					elseif string.sub(spec, 1, 6) == "@self/" then
						return { start = function() end }
					end
					return {}
				end,
			}
			local Client =
				luau.load((snakeClient :: any).Source, { debugName = "SnakeClient", environment = cEnv })()
			loading = false
			t.expect(sideEffects).toBe(0)
			Client.start()
			Client.start()
			t.expect(testPurchaseCount).toBe(1)
			t.expect(readyCount).toBe(1)
			t.expect(controlsHooks).toBe(camStub)

			-- Fire mapChanged=true with walls, then mapChanged=false with walls=nil; cachedWalls stays intact
			local wall1 = { x = 5, y = 5, dir = "H", length = 3 }
			snapEv.OnClientEvent.fire({
				seq = 1,
				map = 2,
				side = 20,
				goal = 14,
				phase = "play",
				timer = 0,
				walls = { wall1 },
				apples = {},
				golden = nil,
				crumbs = {},
				snakes = {
					{
						id = 1,
						name = "Alice",
						body = { { x = 5, y = 5 } },
						heading = "E",
						lives = 3,
						score = 0,
						state = "alive",
						timer = 0,
						boosting = false,
					},
				},
				selfId = 1,
				mapChanged = true,
			})
			snapEv.OnClientEvent.fire({
				seq = 2,
				map = 2,
				side = 20,
				goal = 14,
				phase = "play",
				timer = 0,
				walls = nil,
				apples = {},
				golden = nil,
				crumbs = {},
				snakes = {
					{
						id = 1,
						name = "Alice",
						body = { { x = 6, y = 5 } },
						heading = "E",
						lives = 3,
						score = 0,
						state = "alive",
						timer = 0,
						boosting = false,
					},
				},
				selfId = 1,
				mapChanged = false,
			})
			t.expect(camPushed).toBe(2)
			t.expect(miniUpdated).toBe(2)
			t.expect(hudUpdated).toBe(2)
			t.expect(#boardWallsSeen).toBe(2)
			t.expect(boardWallsSeen[2]).toEqual({ wall1 })
		end
	)
end)
