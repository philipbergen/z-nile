--!strict
-- f0568 AC4: End-to-end integration of Pickman with f0550's shared-place Host (server) and Dispatch (client),
-- plus Pickman's standalone server and client bootstraps (pickman/src/bootstrap/{server,client}/Main.*.luau).
local Best = require("@logic/Best")
local GameTable = require("@arcade/GameTable")
local HostRules = require("@arcade/Logic/Host")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Session = require("@logic/Session")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local SHARED_PROJECT = "../portal/games.project.json"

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
	local attrs: { [string]: any } = {}
	local attrSignals: { [string]: any } = {}
	local n: any = { ClassName = className, Name = name or className, children = children }
	n.FindFirstChild = function(_: any, childName: string): any
		return children[childName]
	end
	n.WaitForChild = function(_: any, childName: string): any
		return assert(children[childName], `{n.Name}:WaitForChild("{childName}") missing`)
	end
	n.GetAttribute = function(_: any, k: string): any
		return attrs[k]
	end
	n.SetAttribute = function(_: any, k: string, v: any)
		attrs[k] = v
		local sig = attrSignals[k]
		if sig then
			sig:fire()
		end
	end
	n.GetAttributeChangedSignal = function(_: any, k: string): any
		if attrSignals[k] == nil then
			attrSignals[k] = signal()
		end
		return attrSignals[k]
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

return t.spec("f0568 hosted E2E and standalone bootstrap", function(it)
	it(
		"Host starts Pickman from portal/games.project.json, admits up to cap, and refuses over-cap players without touching Pickman",
		function()
			t.expect(`{SHARED_PROJECT} exists: {tostring(fs.isFile(SHARED_PROJECT))}`)
				.toBe(`{SHARED_PROJECT} exists: true`)
			local shared = place.load(SHARED_PROJECT)
			local hostNode =
				shared:GetService("ServerStorage"):FindFirstChild("Arcade"):FindFirstChild("Host")
			local pickmanNode =
				shared:GetService("ServerStorage"):FindFirstChild("Games"):FindFirstChild("pickman")
			t.expect(hostNode ~= nil and pickmanNode ~= nil).toBe(true)

			local rs = node("ReplicatedStorage")
			local pickmanFolder = node("Folder", "Pickman")
			pickmanFolder.Parent = rs
			local remotes = node("Folder", "Remotes")
			remotes.Parent = pickmanFolder
			for _, rname in
				{ "Ready", "Intent", "Snapshot", "ToLobby", "LobbyStatus", "ToPortal", "PortalStatus" }
			do
				local r = node("RemoteEvent", rname)
				r.Parent = remotes
			end

			local playersList: { any } = {}
			local playerAdded, playerRemoving = signal(), signal()
			local heartbeat, initFailed = signal(), signal()
			local bestStore: { [string]: any } = {
				["101"] = { best = 4, next = 2 },
				["102"] = { best = 6, next = 5 },
			}
			local walletArrives: { any } = {}
			local hostTeleports: { { destination: number, player: any } } = {}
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
						if name == "PortalPlaceId" then
							return 900
						elseif name == "GamesPlaceId" then
							return 901
						end
						return nil
					end,
				},
				MemoryStoreService = {
					GetHashMap = function(_: any, mapName: string): any
						assert(mapName == HostRules.MAP, mapName)
						return {
							GetAsync = function(_: any, key: string): any
								if key == "srv-pickman-1" then
									return HostRules.record("pickman", "solo", 1)
								end
								return nil
							end,
						}
					end,
				},
				TeleportService = {
					TeleportAsync = function(_: any, dest: number, list: { any })
						table.insert(hostTeleports, { destination = dest, player = list[1] })
					end,
					TeleportInitFailed = initFailed,
				},
				DataStoreService = {
					GetDataStore = function(_: any, storeName: string): any
						if storeName == Best.STORE then
							return {
								UpdateAsync = function(_: any, key: string, fn: (any) -> any): any
									local v = fn(bestStore[key])
									if v ~= nil then
										bestStore[key] = v
									end
									return v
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
			local walletStub = {
				arrive = function(p: any, title: string): (string, string?)
					table.insert(walletArrives, { player = p, title = title })
					return "play", "free"
				end,
				mode = function(): string
					return "test"
				end,
				read = function(): any
					return PaidPlay.record(nil)
				end,
				useRevive = function(): boolean
					return false
				end,
				refund = function() end,
				USE_SECONDS = 5,
			}
			local receiptsStub = {
				start = function() end,
				ask = function(): boolean
					return false
				end,
			}
			local loaded: { [string]: any } = {}
			local env: { [string]: any } = {}
			local function resolveMod(fromNode: any, spec: string): any
				if spec == "@game/ServerStorage/Arcade/Wallet" then
					return walletStub
				elseif spec == "@game/ServerStorage/Arcade/Receipts" then
					return receiptsStub
				end
				local target = place.resolveRequire(fromNode, spec)
				if target then
					local k = target:GetFullName()
					if loaded[k] == nil then
						local modEnv = table.clone(env)
						modEnv.require = function(childSpec: string): any
							return resolveMod(target, childSpec)
						end
						loaded[k] = luau.load(target.Source, { debugName = k, environment = modEnv })()
					end
					return loaded[k]
				end
				if string.match(spec, "^@game/ServerStorage/Arcade/") then
					return standInModule()
				end
				error(`unexpected require in Host+Pickman E2E: {spec}`, 0)
			end
			local function loadMod(m: any): any
				local k = m:GetFullName()
				if loaded[k] == nil then
					local modEnv = table.clone(env)
					modEnv.require = function(childSpec: string): any
						return resolveMod(m, childSpec)
					end
					loaded[k] = luau.load(m.Source, { debugName = k, environment = modEnv })()
				end
				return loaded[k]
			end

			env.game = {
				PrivateServerId = "srv-pickman-1",
				PrivateServerOwnerId = 0,
				JobId = "job-host",
				GetService = function(_: any, name: string): any
					return services[name] or node(name)
				end,
				BindToClose = function() end,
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
				new = function(c: string): any
					return node(c)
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
			env.print = function() end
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
					return dt
				end,
			}
			env.require = function(spec: string): any
				return resolveMod(pickmanNode, spec)
			end

			local Host = loadMod(hostNode)
			local pickmanLoads = 0
			Host.start({
				pickman = function()
					pickmanLoads += 1
					return loadMod(pickmanNode)
				end,
			})
			t.expect(pickmanLoads).toBe(1)
			t.expect(rs:GetAttribute(HostRules.ATTRIBUTE)).toBe("pickman")

			-- Player 1 joins and is admitted; Player 2 joins over cap (1) and is refused "full"
			local function joinPlayer(id: number): any
				local p = node("Player", `P{id}`)
				p.UserId = id
				p.DisplayName = `Player {id}`
				p.Parent = playersService
				p.Kick = function() end
				table.insert(playersList, p)
				playerAdded:fire(p)
				return p
			end
			local p1 = joinPlayer(101)
			local p2 = joinPlayer(102)
			t.expect(p1:GetAttribute(HostRules.ADMITTED)).toBe(true)
			t.expect(p2:GetAttribute(HostRules.ADMITTED)).toBe(nil)
			t.expect(p2:GetAttribute(HostRules.REFUSED)).toBe("full")
			t.expect(#hostTeleports).toBe(1)
			t.expect(hostTeleports[1].player).toBe(p2)
			t.expect(hostTeleports[1].destination).toBe(900)

			-- Bests claimed p1's next (2) and left p2's next (5) untouched
			t.expect(bestStore["101"]).toEqual({ best = 4 })
			t.expect(bestStore["102"]).toEqual({ best = 6, next = 5 })

			-- Both fire Ready; only p1 starts a Pickman session and triggers Wallet.arrive
			remotes.Ready.OnServerEvent:fire(p1)
			remotes.Ready.OnServerEvent:fire(p2)
			heartbeat:fire(1 / Session.STEP_RATE)
			t.expect(#walletArrives).toBe(1)
			t.expect(walletArrives[1].player).toBe(p1)

			local p1Snaps, p2Snaps = 0, 0
			for _, f in remotes.Snapshot.sent do
				if f.player == p1 then
					p1Snaps += 1
				elseif f.player == p2 then
					p2Snaps += 1
				end
			end
			t.expect(p1Snaps).toBe(1)
			t.expect(p2Snaps).toBe(0)
		end
	)

	it(
		"Dispatch starts Pickman's client once when ArcadeGame=pickman and ArcadeAdmitted=true, and never when refused",
		function()
			t.expect(`{SHARED_PROJECT} exists: {tostring(fs.isFile(SHARED_PROJECT))}`)
				.toBe(`{SHARED_PROJECT} exists: true`)
			local shared = place.load(SHARED_PROJECT)
			local dispatchNode = shared:GetService("StarterPlayer"):FindFirstChild("StarterPlayerScripts")
			dispatchNode = dispatchNode and dispatchNode:FindFirstChild("Dispatch")
			dispatchNode = dispatchNode and dispatchNode:FindFirstChild("Dispatch")
			t.expect(dispatchNode ~= nil).toBe(true)

			local function runDispatch(admitted: boolean?, refused: string?)
				local rs = node("ReplicatedStorage")
				local lp = node("Player", "LocalPlayer")
				local pg = node("PlayerGui", "PlayerGui")
				pg.Parent = lp
				local pickmanStarts = 0
				local env = {
					game = {
						GetService = function(_: any, name: string): any
							if name == "ReplicatedStorage" then
								return rs
							elseif name == "Players" then
								return { LocalPlayer = lp }
							end
							return node(name)
						end,
					},
					Instance = {
						new = function(c: string): any
							return node(c)
						end,
					},
					Color3 = {
						fromRGB = function(r: number, g: number, b: number): any
							return { R = r, G = g, B = b }
						end,
					},
					Enum = setmetatable({}, {
						__index = function(_: any, g: string): any
							return setmetatable({}, {
								__index = function(_: any, i: string): string
									return `{g}.{i}`
								end,
							})
						end,
					}),
					UDim2 = {
						fromScale = function(x: number, y: number): any
							return { X = x, Y = y }
						end,
					},
					task = {
						spawn = function(fn: (...any) -> (), ...: any)
							local ok, err = coroutine.resume(coroutine.create(fn), ...)
							if not ok then
								error(err, 0)
							end
						end,
						delay = function() end,
					},
					warn = function() end,
					require = function(spec: string): any
						local arcadeShared = string.match(spec, "^@game/ReplicatedStorage/Arcade/(.+)$")
						if arcadeShared then
							return (require :: any)(`@arcade/{arcadeShared}`)
						end
						error(`unexpected require {spec}`, 0)
					end,
				}
				local Dispatch =
					luau.load(dispatchNode.Source, { debugName = "Dispatch", environment = env })()
				rs:SetAttribute(HostRules.ATTRIBUTE, "pickman")
				if admitted ~= nil then
					lp:SetAttribute(HostRules.ADMITTED, admitted)
				end
				if refused ~= nil then
					lp:SetAttribute(HostRules.REFUSED, refused)
				end
				Dispatch.start({
					pickman = function()
						return {
							start = function()
								pickmanStarts += 1
							end,
						}
					end,
				})
				return pickmanStarts
			end

			t.expect(runDispatch(true, nil)).toBe(1)
			t.expect(runDispatch(nil, nil)).toBe(0)
			t.expect(runDispatch(true, "full")).toBe(0)
		end
	)

	it(
		"standalone server and client bootstraps start Pickman once with a solo context that tracks Players",
		function()
			local gamePlace = place.load()
			local bootServer =
				gamePlace:GetService("ServerScriptService"):FindFirstChild("Bootstrap"):FindFirstChild("Main")
			local bootClient = gamePlace
				:GetService("StarterPlayer")
				:FindFirstChild("StarterPlayerScripts")
				:FindFirstChild("Bootstrap")
				:FindFirstChild("Main")
			t.expect(bootServer ~= nil and bootClient ~= nil).toBe(true)

			-- Run server bootstrap
			local existing = { UserId = 1 }
			local playersList: { any } = { existing }
			local playerAdded, playerRemoving = signal(), signal()
			local receivedCtx: any = nil
			local serverStarts = 0
			local serverEnv = {
				game = {
					GetService = function(_: any, name: string): any
						assert(name == "Players", name)
						return {
							PlayerAdded = playerAdded,
							PlayerRemoving = playerRemoving,
							GetPlayers = function(): { any }
								return table.clone(playersList)
							end,
						}
					end,
				},
				task = {
					spawn = function(fn: (...any) -> (), ...: any)
						fn(...)
					end,
				},
				require = function(spec: string): any
					if spec == "@game/ReplicatedStorage/Arcade/GameTable" then
						return GameTable
					elseif spec == "@game/ServerStorage/Games/pickman" then
						return {
							start = function(ctx: any)
								serverStarts += 1
								receivedCtx = ctx
							end,
						}
					end
					error(`unexpected bootstrap server require {spec}`, 0)
				end,
			}
			luau.load(bootServer.Source, { debugName = "Bootstrap.Server", environment = serverEnv })()
			t.expect(serverStarts).toBe(1)
			t.expect(receivedCtx.game).toBe("pickman")
			t.expect(receivedCtx.mode).toBe("solo")
			t.expect(receivedCtx.cap).toBe(GameTable.cap("pickman", "solo"))
			t.expect(receivedCtx.admitted(existing)).toBe(true)

			local heard: { any } = {}
			receivedCtx.onAdmit(function(p: any)
				table.insert(heard, p)
			end)
			t.expect(heard).toEqual({ existing })

			local newcomer = { UserId = 2 }
			table.insert(playersList, newcomer)
			playerAdded:fire(newcomer)
			t.expect(receivedCtx.admitted(newcomer)).toBe(true)
			t.expect(heard).toEqual({ existing, newcomer })

			playerRemoving:fire(existing)
			t.expect(receivedCtx.admitted(existing)).toBe(false)

			-- Run client bootstrap
			local clientStarts = 0
			local clientEnv = {
				require = function(spec: string): any
					assert(spec == "@game/ReplicatedStorage/Games/pickman", spec)
					return {
						start = function()
							clientStarts += 1
						end,
					}
				end,
			}
			luau.load(bootClient.Source, { debugName = "Bootstrap.Client", environment = clientEnv })()
			t.expect(clientStarts).toBe(1)
		end
	)
end)
