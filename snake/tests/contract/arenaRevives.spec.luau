--!strict
-- Regression contract tests for R0567 final-review-001 fixes (F1-F6).
local HiscoreGames = require("@arcade/HiscoreGames")
local Hiscores = require("@arcade/Logic/Hiscores")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Places = require("@arcade/Places")
local Prices = require("@arcade/Prices")
local Travel = require("@arcade/Logic/Travel")
local World = require("@logic/World")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()

local function sourceOf(root: string, parent: string, gameName: string, name: string?): string
	local r: any = gamePlace:FindFirstChild(root)
	local p: any = r and r:FindFirstChild(parent)
	local g: any = p and p:FindFirstChild(gameName)
	local n: any = if name ~= nil then (g and g:FindFirstChild(name)) else g
	assert(n ~= nil and type(n.Source) == "string", `missing {root}.{parent}.{gameName}.{name or "init"}`)
	return n.Source
end

type Signal = { Connect: (any, (...any) -> ()) -> any, fire: (...any) -> () }
local function signal(): Signal
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ()): any
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				fn(...)
			end
		end,
	}
end

local function makeEnum(): any
	return setmetatable({}, {
		__index = function(self: any, group: string): any
			local g = setmetatable({}, {
				__index = function(gs: any, item: string): any
					local v = { Name = item, group = group }
					rawset(gs, item, v)
					return v
				end,
			})
			rawset(self, group, g)
			return g
		end,
	})
end

local function makeInstance(class: string): any
	local children: { any } = {}
	local inst: any = {
		ClassName = class,
		Name = class,
		Enabled = true,
		Visible = true,
		Text = "",
		Activated = signal(),
		OnServerEvent = signal(),
		OnClientEvent = signal(),
		children = children,
		FindFirstChild = function(self: any, name: string): any
			for _, c in self.children do
				if c.Name == name then
					return c
				end
			end
			return nil
		end,
		WaitForChild = function(self: any, name: string): any
			local found = self:FindFirstChild(name)
			if found then
				return found
			end
			error(`unexpected WaitForChild for missing {name}`)
		end,
		FireClient = function() end,
		FireServer = function() end,
		Destroy = function(self: any)
			rawset(self, "destroyed", true)
		end,
	}
	setmetatable(inst, {
		__newindex = function(tbl: any, key: string, value: any)
			if key == "Parent" and value ~= nil and type(value) == "table" and value.children then
				table.insert(value.children, tbl)
			end
			rawset(tbl, key, value)
		end,
	})
	return inst
end

local function loadChunk(source: string, name: string, env: { [string]: any }): any
	local full: { [string]: any } = {
		assert = assert,
		error = error,
		ipairs = ipairs,
		math = math,
		next = next,
		pairs = pairs,
		pcall = pcall,
		string = string,
		table = table,
		tonumber = tonumber,
		tostring = tostring,
		type = type,
		warn = function() end,
	}
	for k, v in env do
		full[k] = v
	end
	return luau.load(source, { debugName = name, environment = full })()
end

return t.spec("R0567 review fixes contract", function(it)
	it("F1: Submits, Revives, and Returns lazily create all 6 RemoteEvents when Instance exists", function()
		local remotes = makeInstance("Folder")
		remotes.Name = "Remotes"
		local snakeFolder = makeInstance("Folder")
		snakeFolder.Name = "Snake"
		remotes.Parent = snakeFolder
		local rs = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Snake", "expected Snake")
				return snakeFolder
			end,
		}
		local services: { [string]: any } = {
			Players = {
				PlayerRemoving = signal(),
				GetPlayerByUserId = function()
					return nil
				end,
				GetPlayers = function()
					return {}
				end,
			},
			ReplicatedStorage = rs,
			RunService = { Heartbeat = signal() },
			ServerScriptService = {
				GetAttribute = function()
					return 0
				end,
			},
			TeleportService = {
				TeleportInitFailed = signal(),
				TeleportAsync = function() end,
			},
		}
		local reqMap: { [string]: any } = {
			["@game/ReplicatedStorage/Arcade/HiscoreGames"] = HiscoreGames,
			["@game/ReplicatedStorage/Arcade/Logic/Hiscores"] = Hiscores,
			["@game/ReplicatedStorage/Arcade/Logic/PaidPlay"] = PaidPlay,
			["@game/ReplicatedStorage/Arcade/Places"] = Places,
			["@game/ReplicatedStorage/Arcade/Logic/Travel"] = Travel,
			["@game/ReplicatedStorage/Snake/Logic/World"] = World,
			["@game/ServerStorage/Arcade/Boards"] = {
				open = function()
					return {
						listen = function() end,
						submit = function() end,
						pending = function()
							return 0
						end,
					}
				end,
			},
			["@game/ServerStorage/Arcade/Wallet"] = {
				USE_SECONDS = 6,
				mode = function()
					return "test"
				end,
				read = function()
					return { revives = 0 }
				end,
				useRevive = function()
					return false
				end,
				refund = function()
					return true
				end,
			},
			["@game/ServerStorage/Arcade/Receipts"] = {
				start = function()
					return true
				end,
				ask = function()
					return false
				end,
			},
		}
		local env: { [string]: any } = {
			game = {
				GetService = function(_: any, name: string): any
					return services[name]
				end,
				BindToClose = function() end,
			},
			Instance = { new = makeInstance },
			os = {
				clock = function()
					return 0
				end,
			},
			require = function(path: string): any
				return assert(reqMap[path], `unexpected require {path}`)
			end,
		}
		loadChunk(sourceOf("ServerStorage", "Games", "snake", "Submits"), "Submits", env).start()
		loadChunk(sourceOf("ServerStorage", "Games", "snake", "Revives"), "Revives", env).start(function()
			return nil
		end, function() end)
		loadChunk(sourceOf("ServerStorage", "Games", "snake", "Returns"), "Returns", env).start(function()
			return false
		end)
		for _, name in { "RankStatus", "Continue", "PayStatus", "OfferState", "ToPortal", "PortalStatus" } do
			local child = remotes:FindFirstChild(name)
			t.expect(child ~= nil).toBe(true)
			t.expect(child.ClassName).toBe("RemoteEvent")
		end
	end)

	it("F3: Revives refunds and skips apply when player declines during yielding Wallet.useRevive", function()
		local remotes = makeInstance("Folder")
		remotes.Name = "Remotes"
		local snakeFolder = makeInstance("Folder")
		snakeFolder.Name = "Snake"
		remotes.Parent = snakeFolder
		local useCo: thread? = nil
		local refunds = 0
		local applies = 0
		local player: any = { UserId = 1, Parent = true }
		local offer = World.Offer.new("arena")
		World.Offer.allow(offer)
		World.Offer.onOver(offer, 100, 2)
		local entry = {
			offer = offer,
			apply = function(): boolean
				applies += 1
				return true
			end,
		}
		local env: { [string]: any } = {
			game = {
				GetService = function(_: any, name: string): any
					if name == "Players" then
						return { PlayerRemoving = signal() }
					end
					return {
						WaitForChild = function()
							return snakeFolder
						end,
					}
				end,
			},
			Instance = { new = makeInstance },
			require = function(path: string): any
				if path == "@game/ReplicatedStorage/Arcade/Logic/PaidPlay" then
					return PaidPlay
				elseif path == "@game/ReplicatedStorage/Snake/Logic/World" then
					return World
				elseif path == "@game/ServerStorage/Arcade/Wallet" then
					return {
						USE_SECONDS = 6,
						mode = function()
							return "live"
						end,
						read = function()
							return { revives = 1 }
						end,
						useRevive = function()
							useCo = coroutine.running()
							coroutine.yield()
							return true
						end,
						refund = function()
							refunds += 1
							return true
						end,
					}
				elseif path == "@game/ServerStorage/Arcade/Receipts" then
					return {
						start = function()
							return true
						end,
						ask = function()
							return false
						end,
					}
				end
				error(`unexpected require {path}`)
			end,
		}
		local Revives = loadChunk(sourceOf("ServerStorage", "Games", "snake", "Revives"), "Revives", env)
		Revives.start(function(p: any)
			return if p == player then entry else nil
		end, function() end)
		local cont = remotes:FindFirstChild("Continue")
		local co = coroutine.create(function()
			cont.OnServerEvent.fire(player, "ask")
		end)
		assert(coroutine.resume(co))
		-- Offer is held immediately before Wallet.useRevive yields
		t.expect(offer.holding).toBe(true)
		t.expect(useCo ~= nil).toBe(true)
		-- Player declines mid-yield
		cont.OnServerEvent.fire(player, "decline")
		t.expect(offer.phase).toBe("gameover")
		-- Resume yielding useRevive: must refund and NOT apply
		assert(coroutine.resume(useCo :: thread))
		t.expect(refunds).toBe(1)
		t.expect(applies).toBe(0)
	end)

	it("F5: ReturnView hides SnakeReturn during playing/offer and shows it on gameover", function()
		local remotes = makeInstance("Folder")
		remotes.Name = "Remotes"
		local snakeFolder = makeInstance("Folder")
		snakeFolder.Name = "Snake"
		remotes.Parent = snakeFolder
		local offerState = makeInstance("RemoteEvent")
		offerState.Name = "OfferState"
		offerState.Parent = remotes
		local payStatus = makeInstance("RemoteEvent")
		payStatus.Name = "PayStatus"
		payStatus.Parent = remotes
		local rankStatus = makeInstance("RemoteEvent")
		rankStatus.Name = "RankStatus"
		rankStatus.Parent = remotes
		local contEv = makeInstance("RemoteEvent")
		contEv.Name = "Continue"
		contEv.Parent = remotes
		local toPortal = makeInstance("RemoteEvent")
		toPortal.Name = "ToPortal"
		toPortal.Parent = remotes
		local portalStatus = makeInstance("RemoteEvent")
		portalStatus.Name = "PortalStatus"
		portalStatus.Parent = remotes

		local playerGui = makeInstance("PlayerGui")
		local enum = makeEnum()
		local reqMap: { [string]: any } = {
			["@game/ReplicatedStorage/Arcade/Prices"] = Prices,
			["@game/ReplicatedStorage/Arcade/TestPurchase"] = {
				PRIORITY = 3000,
				isOpen = function()
					return false
				end,
			},
			["@game/ReplicatedStorage/Snake/Logic/World"] = World,
		}
		local env: { [string]: any } = {
			game = {
				GetService = function(_: any, name: string): any
					if name == "ContextActionService" then
						return { BindActionAtPriority = function() end }
					elseif name == "Players" then
						return {
							LocalPlayer = {
								WaitForChild = function()
									return playerGui
								end,
							},
						}
					elseif name == "ReplicatedStorage" then
						return {
							WaitForChild = function()
								return snakeFolder
							end,
						}
					elseif name == "UserInputService" then
						return {
							GetFocusedTextBox = function()
								return nil
							end,
						}
					end
					error(`unexpected service {name}`)
				end,
			},
			Enum = enum,
			Instance = { new = makeInstance },
			UDim2 = {
				fromScale = function(x: number, y: number)
					return { x = x, y = y }
				end,
			},
			Color3 = {
				fromRGB = function(r: number, g: number, b: number)
					return { r = r, g = g, b = b }
				end,
			},
			require = function(path: string): any
				return assert(reqMap[path], `unexpected require {path}`)
			end,
		}
		local OfferView =
			loadChunk(sourceOf("ReplicatedStorage", "Games", "snake", "OfferView"), "OfferView", env)
		reqMap["./OfferView"] = OfferView
		local ReturnView =
			loadChunk(sourceOf("ReplicatedStorage", "Games", "snake", "ReturnView"), "ReturnView", env)
		OfferView.start()
		ReturnView.start()
		local retGui = playerGui:FindFirstChild("SnakeReturn")
		t.expect(retGui ~= nil).toBe(true)
		t.expect(retGui.Enabled).toBe(false)
		offerState.OnClientEvent.fire({ phase = "offer", timer = 9, score = 10, map = 1, revives = 0 })
		t.expect(retGui.Enabled).toBe(false)
		offerState.OnClientEvent.fire({ phase = "gameover", timer = 0, score = 10, map = 1, revives = 0 })
		t.expect(retGui.Enabled).toBe(true)
	end)

	it("F2: client/init unpacks compact arena snapshots for Board/Camera/Minimap/Hud safely", function()
		local snapEv = makeInstance("RemoteEvent")
		local calls = { arena = 0, camera = 0, board = 0, mini = 0, hud = 0 }
		local playerGui = makeInstance("PlayerGui")
		local reqMap: { [string]: any } = {
			["@self/BoardView"] = {
				mount = function()
					return {}
				end,
				update = function()
					calls.board += 1
				end,
			},
			["@self/Camera"] = {
				start = function() end,
				push = function()
					calls.camera += 1
				end,
			},
			["@self/Controls"] = { start = function() end },
			["@self/HudView"] = {
				mount = function()
					return {}
				end,
				update = function()
					calls.hud += 1
				end,
			},
			["@self/Minimap"] = {
				mount = function()
					return {}
				end,
				update = function()
					calls.mini += 1
				end,
			},
			["@self/ArenaHud"] = {
				mount = function()
					return {}
				end,
				update = function()
					calls.arena += 1
				end,
			},
			["@self/OfferView"] = { start = function() end },
			["@self/ReturnView"] = { start = function() end },
			["@game/ReplicatedStorage/Snake/RemoteNames"] = {
				get = function(name: string): any
					if name == "Snapshot" then
						return snapEv
					end
					return makeInstance("RemoteEvent")
				end,
			},
			["@game/ReplicatedStorage/Snake/Logic/SnakeView"] = {
				minimap = function()
					return {}
				end,
				hud = function()
					return {}
				end,
			},
			["@game/ReplicatedStorage/Arcade/TestPurchase"] = { start = function() end },
		}
		local env: { [string]: any } = {
			game = {
				GetService = function()
					return {
						LocalPlayer = {
							WaitForChild = function()
								return playerGui
							end,
						},
					}
				end,
			},
			Instance = { new = makeInstance },
			workspace = {},
			require = function(path: string): any
				return assert(reqMap[path], `unexpected require {path}`)
			end,
		}
		local Client = loadChunk(sourceOf("ReplicatedStorage", "Games", "snake"), "Client", env)
		Client.start()
		-- Full arena snapshot with selfId = nil (pending join): board & minimap render, camera/hud skipped
		snapEv.OnClientEvent.fire({
			q = 1,
			m = 1,
			p = "play",
			t = 0,
			a = { 5, 5 },
			c = {},
			s = { { 1 :: any, { 10, 10, 9, 10 } :: any, "E" :: any, 3 :: any, 0 :: any, 1 :: any, 0 :: any } },
			w = "",
			t3 = { { id = 1, name = "A", length = 2 } },
			d = 20,
			g = 12,
			wl = { 3, 3, 0, 4 },
			n = { [1] = "A" },
		}, nil)
		t.expect(calls.arena).toBe(1)
		t.expect(calls.board).toBe(1)
		t.expect(calls.mini).toBe(1)
		t.expect(calls.camera).toBe(0)
		t.expect(calls.hud).toBe(0)
		-- Steady arena snapshot with selfId = 1: all 5 renderers update
		snapEv.OnClientEvent.fire({
			q = 2,
			m = 1,
			p = "play",
			t = 0,
			a = { 5, 5 },
			c = {},
			s = {
				{ 1 :: any, { 11, 10, 10, 10 } :: any, "E" :: any, 3 :: any, 10 :: any, 1 :: any, 1 :: any },
			},
			w = "",
			t3 = { { id = 1, name = "A", length = 2 } },
		}, 1)
		t.expect(calls.arena).toBe(2)
		t.expect(calls.board).toBe(2)
		t.expect(calls.mini).toBe(2)
		t.expect(calls.camera).toBe(1)
		t.expect(calls.hud).toBe(1)
	end)

	it(
		"R2 F2: Revives does not prompt Receipts.ask if player declines during yielding useRevive returning false",
		function()
			local remotes = makeInstance("Folder")
			remotes.Name = "Remotes"
			local snakeFolder = makeInstance("Folder")
			snakeFolder.Name = "Snake"
			remotes.Parent = snakeFolder
			local useCo: thread? = nil
			local asked = 0
			local player: any = { UserId = 2, Parent = true }
			local offer = World.Offer.new("solo")
			World.Offer.allow(offer)
			World.Offer.onOver(offer, 80, 1)
			local entry = {
				offer = offer,
				apply = function(): boolean
					return true
				end,
			}
			local env: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						if name == "Players" then
							return { PlayerRemoving = signal() }
						end
						return {
							WaitForChild = function()
								return snakeFolder
							end,
						}
					end,
				},
				Instance = { new = makeInstance },
				require = function(path: string): any
					if path == "@game/ReplicatedStorage/Arcade/Logic/PaidPlay" then
						return PaidPlay
					elseif path == "@game/ReplicatedStorage/Snake/Logic/World" then
						return World
					elseif path == "@game/ServerStorage/Arcade/Wallet" then
						return {
							USE_SECONDS = 6,
							mode = function()
								return "live"
							end,
							read = function()
								return { revives = 0 }
							end,
							useRevive = function()
								useCo = coroutine.running()
								coroutine.yield()
								return false
							end,
							refund = function()
								return true
							end,
						}
					elseif path == "@game/ServerStorage/Arcade/Receipts" then
						return {
							start = function()
								return true
							end,
							ask = function()
								asked += 1
								return true
							end,
						}
					end
					error(`unexpected require {path}`)
				end,
			}
			local Revives = loadChunk(sourceOf("ServerStorage", "Games", "snake", "Revives"), "Revives", env)
			Revives.start(function(p: any)
				return if p == player then entry else nil
			end, function() end)
			local cont = remotes:FindFirstChild("Continue")
			local co = coroutine.create(function()
				cont.OnServerEvent.fire(player, "ask")
			end)
			assert(coroutine.resume(co))
			t.expect(offer.holding).toBe(true)
			t.expect(useCo ~= nil).toBe(true)
			cont.OnServerEvent.fire(player, "decline")
			t.expect(offer.phase).toBe("gameover")
			assert(coroutine.resume(useCo :: thread))
			t.expect(asked).toBe(0)
		end
	)

	it(
		"R2 F1: solo mode drains mid-play and offer-phase leavers in Submits even when sessions is empty",
		function()
			local heartbeat = signal()
			local playerRemoving = signal()
			local onAdmitFn: ((any) -> ())? = nil
			local remotes = makeInstance("Folder")
			remotes.Name = "Remotes"
			local snakeFolder = makeInstance("Folder")
			snakeFolder.Name = "Snake"
			remotes.Parent = snakeFolder
			local readyEv = makeInstance("RemoteEvent")
			readyEv.Name = "Ready"
			readyEv.Parent = remotes
			local intentEv = makeInstance("RemoteEvent")
			intentEv.Name = "Intent"
			intentEv.Parent = remotes
			local snapEv = makeInstance("RemoteEvent")
			snapEv.Name = "Snapshot"
			snapEv.Parent = remotes
			local services: { [string]: any } = {
				Players = {
					PlayerRemoving = playerRemoving,
					GetPlayerByUserId = function()
						return nil
					end,
				},
				ReplicatedStorage = {
					WaitForChild = function()
						return snakeFolder
					end,
				},
				RunService = { Heartbeat = heartbeat },
				ServerScriptService = {
					GetAttribute = function()
						return 0
					end,
				},
				TeleportService = { TeleportAsync = function() end },
			}
			local reqMap: { [string]: any } = {
				["@game/ReplicatedStorage/Arcade/HiscoreGames"] = HiscoreGames,
				["@game/ReplicatedStorage/Arcade/Logic/Hiscores"] = Hiscores,
				["@game/ReplicatedStorage/Arcade/Logic/PaidPlay"] = PaidPlay,
				["@game/ReplicatedStorage/Arcade/Places"] = Places,
				["@game/ReplicatedStorage/Arcade/Logic/Rng"] = require("@arcade/Logic/Rng"),
				["@game/ReplicatedStorage/Snake/Logic/SnakeSession"] = require("@logic/SnakeSession"),
				["@game/ReplicatedStorage/Snake/Logic/World"] = World,
				["@game/ReplicatedStorage/Snake/RemoteNames"] = {
					get = function(name: string): any
						return remotes:FindFirstChild(name)
					end,
				},
				["@game/ServerStorage/Arcade/Boards"] = {
					open = function()
						return {
							listen = function() end,
							submit = function() end,
							pending = function()
								return 0
							end,
						}
					end,
				},
				["@game/ServerStorage/Arcade/Wallet"] = {
					USE_SECONDS = 6,
					arrive = function()
						return "play", "free"
					end,
					mode = function()
						return "test"
					end,
					read = function()
						return { revives = 0 }
					end,
					useRevive = function()
						return false
					end,
					refund = function()
						return true
					end,
				},
				["@game/ServerStorage/Arcade/Receipts"] = {
					start = function()
						return true
					end,
					ask = function()
						return false
					end,
				},
			}
			local baseEnv: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						return services[name]
					end,
					BindToClose = function() end,
				},
				Instance = { new = makeInstance },
				os = {
					clock = function()
						return 1
					end,
					time = function()
						return 100
					end,
				},
				require = function(path: string): any
					return assert(reqMap[path], `unexpected require {path}`)
				end,
			}
			local Submits =
				loadChunk(sourceOf("ServerStorage", "Games", "snake", "Submits"), "Submits", baseEnv)
			local Revives =
				loadChunk(sourceOf("ServerStorage", "Games", "snake", "Revives"), "Revives", baseEnv)
			local Sessions =
				loadChunk(sourceOf("ServerStorage", "Games", "snake", "Sessions"), "Sessions", baseEnv)
			reqMap["@self/Submits"] = Submits
			reqMap["@self/Revives"] = Revives
			reqMap["@self/Returns"] = { start = function() end }
			reqMap["@self/Sessions"] = Sessions
			local Server = loadChunk(sourceOf("ServerStorage", "Games", "snake"), "Server", baseEnv)
			Server.start({
				game = "snake",
				mode = "solo",
				cap = 8,
				admitted = function()
					return true
				end,
				onAdmit = function(fn: (any) -> ())
					onAdmitFn = fn
				end,
			})
			-- (a) Sole solo player leaves mid-play: pending() drops to 0 after LEAVE_WINDOW Heartbeat ticks
			local p1: any = { UserId = 10, DisplayName = "Solo1", Parent = true }
			assert(onAdmitFn ~= nil, "expected onAdmit");
			(onAdmitFn :: (any) -> ())(p1)
			t.expect(Submits.pending()).toBe(1)
			playerRemoving.fire(p1)
			for _ = 1, World.Offer.LEAVE_WINDOW do
				heartbeat.fire(1 / 60)
			end
			t.expect(Submits.pending()).toBe(0)

			-- (b) Offer-phase leaver: Revives.left passes isLeaving=true so Submits.pending() drops to 0 immediately
			local offer2 = World.Offer.new("solo")
			World.Offer.allow(offer2)
			World.Offer.onOver(offer2, 50, 1)
			local p2: any = { UserId = 11, DisplayName = "Solo2", Parent = true }
			local sub2 =
				loadChunk(sourceOf("ServerStorage", "Games", "snake", "Submits"), "Submits2", baseEnv)
			sub2.start()
			sub2.ready(p2, p2)
			t.expect(sub2.pending()).toBe(1)
			local rev2 =
				loadChunk(sourceOf("ServerStorage", "Games", "snake", "Revives"), "Revives2", baseEnv)
			rev2.start(function(p: any)
				return if p == p2
					then {
						offer = offer2,
						apply = function()
							return true
						end,
					}
					else nil
			end, function(p: any, evs: { any }, isLeaving: boolean?)
				sub2.step(p, evs, not isLeaving and p.Parent ~= nil)
			end)
			rev2.left(p2)
			t.expect(sub2.pending()).toBe(0)
		end
	)
end)
