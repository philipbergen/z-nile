--!strict
-- f0215 AC3: behavioral stub-engine specs for Submits, Revives, Returns, OfferView, and ReturnView.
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

local function sourceOf(root: string, parent: string, gameName: string, name: string): string
	local r: any = gamePlace:FindFirstChild(root)
	local p: any = r and r:FindFirstChild(parent)
	local g: any = p and p:FindFirstChild(gameName)
	local n: any = g and g:FindFirstChild(name)
	assert(n ~= nil and type(n.Source) == "string", `missing {root}.{parent}.{gameName}.{name}`)
	return n.Source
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
		Activated = signal(),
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
			local created = makeInstance("RemoteEvent")
			created.Name = name
			created.Parent = self
			return created
		end,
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

local function findByName(root: any, name: string): any
	for _, c in root.children do
		if c.Name == name then
			return c
		end
		local deeper = findByName(c, name)
		if deeper then
			return deeper
		end
	end
	return nil
end

local function makeRemotes(): (any, { [string]: any }, { { remote: string, player: any, args: { any } } })
	local sent: { { remote: string, player: any, args: { any } } } = {}
	local map: { [string]: any } = {}
	local folder: any = {
		Name = "Remotes",
		FindFirstChild = function(_: any, name: string): any
			return map[name]
		end,
		WaitForChild = function(_: any, name: string): any
			local found = map[name]
			if found then
				return found
			end
			local r = {
				Name = name,
				OnServerEvent = signal(),
				OnClientEvent = signal(),
				FireClient = function(_: any, player: any, ...: any)
					table.insert(sent, { remote = name, player = player, args = { ... } })
				end,
				FireServer = function(_: any, ...: any)
					table.insert(sent, { remote = name, player = nil, args = { ... } })
				end,
			}
			map[name] = r
			return r
		end,
	}
	return folder, map, sent
end

local function makeReplicatedStorage(remotesFolder: any): any
	local snakeFolder: any = {
		Name = "Snake",
		WaitForChild = function(_: any, name: string): any
			assert(name == "Remotes", "expected Remotes")
			return remotesFolder
		end,
	}
	return {
		WaitForChild = function(_: any, name: string): any
			assert(name == "Snake", "expected Snake")
			return snakeFolder
		end,
	}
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
	local chunk = luau.load(source, { debugName = name, environment = full })
	return chunk()
end

return t.spec("f0215 adapters", function(it)
	it("Submits opens Snake boards, submits score/map/revives once per run, and reports rank", function()
		local remotesFolder, _, sent = makeRemotes()
		local openedPrefix: string? = nil
		local submitted: { { any } } = {}
		local listener: any = nil
		local closeFn: any = nil
		local boardsHandle = {
			submit = function(
				userId: string,
				name: string,
				score: number,
				level: number,
				revives: number,
				run: number
			)
				table.insert(submitted, { userId, name, score, level, revives, run } :: { any })
			end,
			pending = function(): number
				return 0
			end,
			listen = function(fn: any)
				listener = fn
			end,
		}
		local fakeBoards = {
			open = function(prefix: string)
				openedPrefix = prefix
				return boardsHandle
			end,
		}
		local player: any = { UserId = 42, Name = "p42", DisplayName = "Snek", Parent = true }
		local players = {
			PlayerRemoving = signal(),
			GetPlayerByUserId = function(_: any, id: number): any
				return if id == 42 and player.Parent ~= nil then player else nil
			end,
		}
		local services: { [string]: any } = {
			Players = players,
			ReplicatedStorage = makeReplicatedStorage(remotesFolder),
		}
		local reqMap: { [string]: any } = {
			["@game/ReplicatedStorage/Arcade/HiscoreGames"] = HiscoreGames,
			["@game/ReplicatedStorage/Arcade/Logic/Hiscores"] = Hiscores,
			["@game/ReplicatedStorage/Snake/Logic/World"] = World,
			["@game/ServerStorage/Arcade/Boards"] = fakeBoards,
		}
		local env: { [string]: any } = {
			game = {
				GetService = function(_: any, name: string): any
					return services[name]
				end,
				BindToClose = function(_: any, fn: any)
					closeFn = fn
				end,
			},
			task = {
				wait = function(s: number): number
					return s
				end,
			},
			require = function(path: string): any
				local mod = reqMap[path]
				assert(mod ~= nil, `unexpected require {path}`)
				return mod
			end,
		}
		local Submits = loadChunk(sourceOf("ServerStorage", "Games", "snake", "Submits"), "Submits", env)
		Submits.start()
		t.expect(openedPrefix).toBe("Snake")
		t.assert(closeFn ~= nil, "BindToClose must be registered")

		local key = {}
		Submits.ready(key, player)
		t.expect(Submits.pending()).toBe(1)
		local keep = Submits.step(key, {
			{ kind = "GameOver", score = 310, level = 5, revives = 2 },
			{ kind = "GameOver", score = 999, level = 9, revives = 9 },
		}, true)
		t.expect(keep).toBe(true)
		t.expect(#submitted).toBe(1)
		t.expect(submitted[1]).toEqual({ "42", "Snek", 310, 5, 2, 1 } :: { any })

		listener("42", 1, 3, nil)
		t.expect(#sent).toBe(1)
		t.expect(sent[1].remote).toBe("RankStatus")
		t.expect(sent[1].args).toEqual({ 1, 3, nil } :: { any })

		local keepAfterLeave = Submits.step(key, {}, false)
		t.expect(keepAfterLeave).toBe(true)
		for _ = 1, World.Offer.LEAVE_WINDOW do
			keepAfterLeave = Submits.step(key, {}, false)
		end
		t.expect(keepAfterLeave).toBe(false)
		t.expect(Submits.pending()).toBe(0)
	end)

	it("Revives handles held revives, refunds, purchase prompts, close await, and leave submit", function()
		local remotesFolder, remoteMap, sent = makeRemotes()
		local receiptsHandlers: any = nil
		local asked: { { any } } = {}
		local refunds: { { any } } = {}
		local useResult: boolean? = true
		local walletMode = "live"
		local heldRevives = 1
		local delayed: { () -> () } = {}

		local fakeWallet = {
			USE_SECONDS = 6,
			mode = function(_: string): string
				return walletMode
			end,
			read = function(_: any, _: string): any
				return { free = nil, plays = 0, revives = heldRevives, receipts = {} }
			end,
			useRevive = function(_: any, _: string): boolean?
				if useResult == true then
					heldRevives = math.max(0, heldRevives - 1)
				end
				return useResult
			end,
			refund = function(_: any, name: string, kind: string): boolean
				table.insert(refunds, { name, kind })
				heldRevives += 1
				return true
			end,
		}
		local fakeReceipts = {
			start = function(handlers: any): boolean
				receiptsHandlers = handlers
				return true
			end,
			ask = function(player: any, name: string, kind: string): boolean
				table.insert(asked, { player, name, kind })
				return true
			end,
		}
		local player: any = { UserId = 7, Parent = true }
		local offer = World.Offer.new("arena")
		World.Offer.allow(offer)
		World.Offer.onOver(offer, 220, 4)
		local applyOk = true
		local appliedCount = 0
		local entry = {
			offer = offer,
			apply = function(): boolean
				if applyOk then
					appliedCount += 1
				end
				return applyOk
			end,
		}
		local forwarded: { any } = {}
		local services: { [string]: any } = {
			Players = { PlayerRemoving = signal() },
			ReplicatedStorage = makeReplicatedStorage(remotesFolder),
		}
		local reqMap: { [string]: any } = {
			["@game/ReplicatedStorage/Arcade/Logic/PaidPlay"] = PaidPlay,
			["@game/ReplicatedStorage/Snake/Logic/World"] = World,
			["@game/ServerStorage/Arcade/Wallet"] = fakeWallet,
			["@game/ServerStorage/Arcade/Receipts"] = fakeReceipts,
		}
		local env: { [string]: any } = {
			game = {
				GetService = function(_: any, name: string): any
					return services[name]
				end,
			},
			os = {
				time = function(): number
					return 1000
				end,
			},
			task = {
				delay = function(_: number, fn: () -> ())
					table.insert(delayed, fn)
				end,
				spawn = function(fn: () -> (), ...: any)
					fn(...)
				end,
			},
			require = function(path: string): any
				local mod = reqMap[path]
				assert(mod ~= nil, `unexpected require {path}`)
				return mod
			end,
		}
		local Revives = loadChunk(sourceOf("ServerStorage", "Games", "snake", "Revives"), "Revives", env)
		Revives.start(function(p: any): any
			return if p == player then entry else nil
		end, function(_: any, evs: { any })
			for _, e in evs do
				table.insert(forwarded, e)
			end
		end)
		t.assert(receiptsHandlers ~= nil, "Revives.start must install Receipts handlers")

		-- Invalid payload is ignored
		remoteMap.Continue.OnServerEvent.fire(player, "hack")
		t.expect(appliedCount).toBe(0)

		-- Failed apply refunds the used revive
		applyOk = false
		remoteMap.Continue.OnServerEvent.fire(player, "ask")
		t.expect(#refunds).toBe(1)
		t.expect(refunds[1]).toEqual({ "snake", "revive" })
		t.expect(offer.phase).toBe("offer")

		-- Held revive applies and continues
		applyOk = true
		remoteMap.Continue.OnServerEvent.fire(player, "ask")
		t.expect(appliedCount).toBe(1)
		t.expect(offer.phase).toBe("playing")
		t.expect(offer.revives).toBe(1)

		-- Next over with no held revive prompts Receipts.ask("snake", "revive")
		World.Offer.onOver(offer, 400, 6)
		useResult = false
		heldRevives = 0
		remoteMap.Continue.OnServerEvent.fire(player, "ask")
		t.expect(#asked).toBe(1)
		t.expect(asked[1]).toEqual({ player, "snake", "revive" })
		t.expect(offer.holding).toBe(true)

		-- Screen closed without purchase releases hold; closed with purchase awaits receipt
		receiptsHandlers.closed(player, "snake", "revive", false)
		t.expect(offer.holding).toBe(false)
		t.expect(offer.awaiting).toBe(false)
		receiptsHandlers.closed(player, "snake", "revive", true)
		t.expect(offer.holding).toBe(true)
		t.expect(offer.awaiting).toBe(true)

		-- Live granted with unknown (nil) schedules one retry after USE_SECONDS
		useResult = nil
		local beforeDelays = #delayed
		receiptsHandlers.granted(player, "snake", "revive")
		t.expect(#delayed).toBe(beforeDelays + 1)

		-- Leaving during open offer emits GameOver immediately
		Revives.left(player)
		t.expect(offer.phase).toBe("gameover")
		t.expect(#forwarded).toBe(1)
		t.expect(forwarded[1]).toEqual({ kind = "GameOver", score = 400, level = 6, revives = 1 })
		t.assert(#sent >= 1, "PayStatus or OfferState must be pushed")
	end)

	it("Returns reads PortalPlaceId via Places.read, ignores payload, and gates on isOver", function()
		local remotesFolder, remoteMap, sent = makeRemotes()
		local teleports: { { any } } = {}
		local heartbeat: any = nil
		local now = 10
		local isOverFlag = false
		local player: any = { UserId = 9, Parent = true }
		local services: { [string]: any } = {
			Players = {
				PlayerAdded = signal(),
				PlayerRemoving = signal(),
				GetPlayers = function(): { any }
					return { player }
				end,
			},
			ReplicatedStorage = makeReplicatedStorage(remotesFolder),
			RunService = {
				Heartbeat = {
					Connect = function(_: any, fn: any)
						heartbeat = fn
					end,
				},
			},
			ServerScriptService = {
				GetAttribute = function(_: any, attr: string): any
					if attr == "PortalPlaceId" then
						return 987654
					end
					return 0
				end,
			},
			TeleportService = {
				TeleportInitFailed = signal(),
				TeleportAsync = function(_: any, dest: number, ps: { any })
					table.insert(teleports, { dest, ps } :: { any })
				end,
			},
		}
		local reqMap: { [string]: any } = {
			["@game/ReplicatedStorage/Arcade/Places"] = Places,
			["@game/ReplicatedStorage/Arcade/Logic/Travel"] = Travel,
		}
		local env: { [string]: any } = {
			game = {
				GetService = function(_: any, name: string): any
					return services[name]
				end,
			},
			os = {
				clock = function(): number
					return now
				end,
			},
			require = function(path: string): any
				local mod = reqMap[path]
				assert(mod ~= nil, `unexpected require {path}`)
				return mod
			end,
		}
		local Returns = loadChunk(sourceOf("ServerStorage", "Games", "snake", "Returns"), "Returns", env)
		Returns.start(function(p: any): boolean
			return p == player and isOverFlag
		end)
		remoteMap.ToPortal.OnServerEvent.fire(player, 11111)
		t.expect(#teleports).toBe(0)

		isOverFlag = true
		remoteMap.ToPortal.OnServerEvent.fire(player, 11111, "fake")
		t.expect(#teleports).toBe(1)
		t.expect(teleports[1][1]).toBe(987654)
		t.expect(teleports[1][2][1]).toBe(player)
		t.expect(sent[#sent].remote).toBe("PortalStatus")
		t.expect(sent[#sent].args).toEqual({ "going", true } :: { any })

		services.TeleportService.TeleportInitFailed.fire(player)
		t.expect(sent[#sent].args).toEqual({ "cooling", true } :: { any })
		now += 10
		heartbeat()
		t.expect(sent[#sent].args).toEqual({ "idle", true } :: { any })
	end)

	it(
		"OfferView and ReturnView bind below TestPurchase (2600/2400), render overlays, and skip when open",
		function()
			local remotesFolder, remoteMap, sent = makeRemotes()
			local enum = makeEnum()
			local bindings: { [string]: { priority: number, fn: any } } = {}
			local playerGui = makeInstance("PlayerGui")
			local testOpen = false
			local focusedBox: any = nil

			local fakeTestPurchase = {
				PRIORITY = 3000,
				isOpen = function(): boolean
					return testOpen
				end,
			}
			local services: { [string]: any } = {
				ContextActionService = {
					BindActionAtPriority = function(
						_: any,
						name: string,
						fn: any,
						_: boolean,
						priority: number
					)
						bindings[name] = { priority = priority, fn = fn }
					end,
				},
				Players = {
					LocalPlayer = {
						WaitForChild = function(_: any, name: string): any
							assert(name == "PlayerGui", "expected PlayerGui")
							return playerGui
						end,
					},
				},
				ReplicatedStorage = makeReplicatedStorage(remotesFolder),
				UserInputService = {
					GetFocusedTextBox = function(): any
						return focusedBox
					end,
				},
			}
			local reqMap: { [string]: any } = {
				["@game/ReplicatedStorage/Arcade/Prices"] = Prices,
				["@game/ReplicatedStorage/Arcade/TestPurchase"] = fakeTestPurchase,
				["@game/ReplicatedStorage/Snake/Logic/World"] = World,
			}
			local env: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						return services[name]
					end,
				},
				Enum = enum,
				Instance = { new = makeInstance },
				UDim2 = {
					fromScale = function(x: number, y: number): any
						return { x = x, y = y }
					end,
				},
				Color3 = {
					fromRGB = function(r: number, g: number, b: number): any
						return { r = r, g = g, b = b }
					end,
				},
				task = {
					spawn = function(fn: () -> ())
						fn()
					end,
				},
				require = function(path: string): any
					local mod = reqMap[path]
					assert(mod ~= nil, `unexpected require {path}`)
					return mod
				end,
			}
			local rs: any = gamePlace:FindFirstChild("ReplicatedStorage")
			local games: any = rs and rs:FindFirstChild("Games")
			local snakeClient: any = games and games:FindFirstChild("snake")
			local ovNode: any = snakeClient and snakeClient:FindFirstChild("OfferView")
			local rvNode: any = snakeClient and snakeClient:FindFirstChild("ReturnView")
			assert(ovNode and rvNode, "missing ReplicatedStorage.Games.snake.OfferView or ReturnView")

			local OfferView = loadChunk(ovNode.Source, "OfferView", env)
			reqMap["./OfferView"] = OfferView
			local ReturnView = loadChunk(rvNode.Source, "ReturnView", env)
			OfferView.start()
			ReturnView.start()

			t.assert(
				bindings.SnakeOffer ~= nil and bindings.SnakeOffer.priority == 2600,
				"OfferView priority 2600"
			)
			t.assert(
				bindings.SnakeReturn ~= nil and bindings.SnakeReturn.priority == 2400,
				"ReturnView priority 2400"
			)

			remoteMap.PayStatus.OnClientEvent.fire("live", { revives = 0 })
			remoteMap.OfferState.OnClientEvent.fire({
				phase = "offer",
				timer = 8,
				score = 190,
				map = 3,
				revives = 0,
			})
			t.expect(findByName(playerGui, "Banner").Text).toBe("REVIVE?")
			t.expect(findByName(playerGui, "Price").Text).toBe("1 R$")

			testOpen = true
			bindings.SnakeOffer.fn("SnakeOffer", enum.UserInputState.Begin, { KeyCode = enum.KeyCode.Return })
			findByName(playerGui, "Revive").Activated.fire()
			findByName(playerGui, "EndGame").Activated.fire()
			t.expect(#sent).toBe(0)
			testOpen = false
			bindings.SnakeOffer.fn("SnakeOffer", enum.UserInputState.Begin, { KeyCode = enum.KeyCode.Return })
			t.expect(#sent).toBe(1)
			t.expect(sent[1].remote).toBe("Continue")
			t.expect(sent[1].args).toEqual({ "ask" })
			bindings.SnakeOffer.fn(
				"SnakeOffer",
				enum.UserInputState.Begin,
				{ KeyCode = enum.KeyCode.Backspace }
			)
			t.expect(#sent).toBe(2)
			t.expect(sent[2].remote).toBe("Continue")
			t.expect(sent[2].args).toEqual({ "decline" })
			-- ReturnView ignores Return during offer
			bindings.SnakeReturn.fn(
				"SnakeReturn",
				enum.UserInputState.Begin,
				{ KeyCode = enum.KeyCode.Return }
			)
			t.expect(#sent).toBe(2)

			remoteMap.RankStatus.OnClientEvent.fire(1, 2, nil)
			remoteMap.OfferState.OnClientEvent.fire({
				phase = "gameover",
				timer = 0,
				score = 190,
				map = 3,
				revives = 1,
			})
			t.expect(findByName(playerGui, "Banner").Text).toBe("GAME OVER")
			t.expect(findByName(playerGui, "Revives").Text).toBe("REVIVES 1")
			t.expect(findByName(playerGui, "Rank").Text).toBe("ALL-TIME #2")
			t.expect(findByName(playerGui, "Prompt").Text).toBe("TAP TO RETURN TO THE PORTAL")

			-- OfferView passes keys during gameover
			bindings.SnakeOffer.fn("SnakeOffer", enum.UserInputState.Begin, { KeyCode = enum.KeyCode.Return })
			t.expect(#sent).toBe(2)

			focusedBox = {}
			bindings.SnakeReturn.fn(
				"SnakeReturn",
				enum.UserInputState.Begin,
				{ KeyCode = enum.KeyCode.Return }
			)
			t.expect(#sent).toBe(2)
			focusedBox = nil
			testOpen = true
			bindings.SnakeReturn.fn(
				"SnakeReturn",
				enum.UserInputState.Begin,
				{ KeyCode = enum.KeyCode.Return }
			)
			t.expect(#sent).toBe(2)
			testOpen = false
			bindings.SnakeReturn.fn(
				"SnakeReturn",
				enum.UserInputState.Begin,
				{ KeyCode = enum.KeyCode.Return }
			)
			t.expect(#sent).toBe(3)
			t.expect(sent[3].remote).toBe("ToPortal")
		end
	)
end)
