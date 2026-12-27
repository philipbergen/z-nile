--!strict
-- f0223 AC6: OfferView and ReturnView client adapters loaded from the built place. Verifies controls,
-- DisplayOrder, live price "1 R$" (nothing struck), revives/rank/miss lines, portal prompt,
-- ContextActionService priority below 3000, and TestPurchase.isOpen() gating.
local Outcome = require("@logic/Outcome")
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

local function enumProxy(): any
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

local function makeClientHarness()
	local guis: { [string]: any } = {}
	local actions: { [string]: { fn: any, priority: number?, codes: { any } } } = {}
	local sent: { { remote: string, args: any } } = {}
	local testOpen = false
	local testStarts = 0
	local remoteSignals: { [string]: Signal } = {
		Revive = signal(),
		PayStatus = signal(),
		Rank = signal(),
		ToPortal = signal(),
		PortalStatus = signal(),
	}

	local function makeInst(className: string): any
		local children: { [string]: any } = {}
		local obj: any = {
			ClassName = className,
			Name = "",
			Text = "",
			Visible = true,
			DisplayOrder = 0,
			BackgroundTransparency = 0,
			Activated = signal(),
			FindFirstChild = function(_: any, name: string): any
				return children[name]
			end,
			WaitForChild = function(_: any, name: string): any
				return children[name]
			end,
		}
		return setmetatable(obj, {
			__newindex = function(self: any, k: string, v: any)
				rawset(self, k, v)
				if k == "Parent" and v ~= nil then
					if v.children then
						v.children[self.Name] = self
					elseif className == "ScreenGui" then
						guis[self.Name] = self
					end
				end
			end,
			__index = function(self: any, k: string): any
				if k == "children" then
					return children
				end
				return rawget(self, k)
			end,
		})
	end

	local function makeRemote(name: string): any
		return {
			OnClientEvent = remoteSignals[name],
			FireServer = function(_: any, ...: any)
				table.insert(sent, { remote = name, args = table.pack(...) })
			end,
		}
	end

	local remotesFolder = {
		WaitForChild = function(_: any, name: string): any
			return makeRemote(name)
		end,
	}

	local asteroidsFolder = {
		WaitForChild = function(_: any, name: string): any
			assert(name == "Remotes", `expected WaitForChild Remotes under Asteroids, got {name}`)
			return remotesFolder
		end,
	}

	local ReplicatedStorage = {
		WaitForChild = function(_: any, name: string): any
			assert(name == "Asteroids", `unexpected WaitForChild {name}`)
			return asteroidsFolder
		end,
	}

	local Players = {
		LocalPlayer = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "PlayerGui", `unexpected {name}`)
				return {}
			end,
		},
	}

	local ContextActionService = {
		BindAction = function(_: any, name: string, fn: any, _touch: boolean, ...: any)
			actions[name] = { fn = fn, priority = 2000, codes = { ... } }
		end,
		BindActionAtPriority = function(
			_: any,
			name: string,
			fn: any,
			_touch: boolean,
			priority: number,
			...: any
		)
			actions[name] = { fn = fn, priority = priority, codes = { ... } }
		end,
	}

	local fakeTestPurchase = {
		start = function()
			testStarts += 1
		end,
		isOpen = function(): boolean
			return testOpen
		end,
	}

	local fakeUDim2 = {
		fromScale = function(x: number, y: number)
			return { x = x, y = y }
		end,
	}
	local fakeColor3 = {
		fromRGB = function(r: number, g: number, b: number)
			return { r = r, g = g, b = b }
		end,
	}
	local fakeEnum = enumProxy()
	local spawnCount = 0
	local fakeTask = {
		spawn = function(fn: () -> ())
			spawnCount += 1
			fn()
		end,
	}

	local function loadModule(path: { string }): any
		local env = {
			game = {
				GetService = function(_: any, name: string): any
					if name == "ContextActionService" then
						return ContextActionService
					elseif name == "Players" then
						return Players
					elseif name == "ReplicatedStorage" then
						return ReplicatedStorage
					end
					error(`unexpected service {name}`, 2)
				end,
			},
			Instance = { new = makeInst },
			UDim2 = fakeUDim2,
			Color3 = fakeColor3,
			Enum = fakeEnum,
			task = fakeTask,
			type = type,
			table = table,
			error = error,
			require = function(spec: string): any
				if spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
					return fakeTestPurchase
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Outcome" then
					return Outcome
				end
				error(`unexpected require {spec}`, 2)
			end,
		}
		local src = sourceAt(path)
		return luau.load(src, { debugName = path[#path], environment = env :: any })()
	end

	return {
		loadModule = loadModule,
		guis = guis,
		actions = actions,
		sent = sent,
		remoteSignals = remoteSignals,
		Enum = fakeEnum,
		setTestOpen = function(v: boolean)
			testOpen = v
		end,
		testStarts = function()
			return testStarts
		end,
		spawnCount = function()
			return spawnCount
		end,
	}
end

return t.spec("f0223 client views", function(it)
	it("OfferView draws controls, updates price, boots TestPurchase, and gates input", function()
		local h = makeClientHarness()
		local OfferView = h.loadModule({ "ReplicatedStorage", "Games", "asteroids", "OfferView" })
		OfferView.start()
		t.expect(h.testStarts()).toBe(1)
		t.expect(h.spawnCount() >= 1).toBe(true)

		local gui = h.guis.Offer
		assert(gui ~= nil, "Offer gui created")
		t.expect(gui.DisplayOrder).toBe(50)
		local row = gui:FindFirstChild("Buttons")
		local yes = row:FindFirstChild("Continue")
		local no = row:FindFirstChild("Decline")
		local price = row:FindFirstChild("Price")
		t.expect(yes.Text).toBe("REVIVE")
		t.expect(no.Text).toBe("END GAME")
		t.expect(price.Text).toBe("1 R$ (TEST: NOTHING IS CHARGED)")

		-- Live mode with 0 revives prints "1 R$"
		h.remoteSignals.PayStatus.fire("live", { revives = 0 })
		t.expect(price.Text).toBe("1 R$")
		-- Held revive overrides price
		h.remoteSignals.PayStatus.fire("live", { revives = 2 })
		t.expect(price.Text).toBe("YOU HOLD A REVIVE")

		-- CAS binding strictly above CockpitInput (2000) and below TestPurchase (3000)
		local bind = h.actions.AsteroidsOffer
		assert(bind ~= nil, "AsteroidsOffer bound")
		t.expect(bind.priority).toBe(2600)

		local s = Outcome.new(600)
		Outcome.onRunOver(s, 100, 1, 0)
		OfferView.show(Outcome.overlay(s))
		t.expect(row.Visible).toBe(true)

		-- While TestPurchase is open, button and key do nothing / pass
		h.setTestOpen(true)
		yes.Activated.fire()
		local rOpen =
			bind.fn("AsteroidsOffer", h.Enum.UserInputState.Begin, { KeyCode = h.Enum.KeyCode.Return })
		t.expect(rOpen).toBe(h.Enum.ContextActionResult.Pass)
		t.expect(#h.sent).toBe(0)

		-- Once closed, button and key send ask/decline
		h.setTestOpen(false)
		yes.Activated.fire()
		no.Activated.fire()
		local rAsk =
			bind.fn("AsteroidsOffer", h.Enum.UserInputState.Begin, { KeyCode = h.Enum.KeyCode.ButtonA })
		t.expect(rAsk).toBe(h.Enum.ContextActionResult.Sink)
		t.expect(#h.sent).toBe(3)
		t.expect(h.sent[1].remote).toBe("Revive")
		t.expect(h.sent[1].args[1]).toBe("ask")
		t.expect(h.sent[2].args[1]).toBe("decline")
		t.expect(h.sent[3].args[1]).toBe("ask")
	end)

	it("ReturnView draws game over, revives, rank, portal prompt, and gates input", function()
		local h = makeClientHarness()
		local ReturnView = h.loadModule({ "ReplicatedStorage", "Games", "asteroids", "ReturnView" })
		ReturnView.start()
		t.expect(h.spawnCount() >= 1).toBe(true)

		local gui = h.guis.EndOverlay
		assert(gui ~= nil, "EndOverlay gui created")
		t.expect(gui.DisplayOrder).toBe(10)
		local bind = h.actions.AsteroidsReturn
		assert(bind ~= nil, "AsteroidsReturn bound")
		t.expect(bind.priority).toBe(2400)

		h.remoteSignals.PortalStatus.fire("idle", true)
		h.remoteSignals.Rank.fire(1, 4, nil)

		local s = Outcome.new(0)
		Outcome.onRunOver(s, 2400, 5, 1)
		ReturnView.show(Outcome.overlay(s, ReturnView.trip()))
		t.expect(gui:FindFirstChild("Banner").Text).toBe("GAME OVER")
		t.expect(gui:FindFirstChild("Detail").Text).toBe("SCORE 2400   WAVE 5")
		t.expect(gui:FindFirstChild("Revives").Text).toBe("REVIVES 1")
		t.expect(gui:FindFirstChild("Rank").Text).toBe("ALL-TIME #4")
		t.expect(gui:FindFirstChild("Prompt").Text).toBe("TAP TO RETURN TO THE PORTAL")

		-- TestPurchase open blocks return tap/key
		h.setTestOpen(true)
		gui:FindFirstChild("Tap").Activated.fire()
		local rOpen =
			bind.fn("AsteroidsReturn", h.Enum.UserInputState.Begin, { KeyCode = h.Enum.KeyCode.Return })
		t.expect(rOpen).toBe(h.Enum.ContextActionResult.Pass)
		t.expect(#h.sent).toBe(0)

		-- Closed allows tap and Return key to fire ToPortal
		h.setTestOpen(false)
		gui:FindFirstChild("Tap").Activated.fire()
		local rGo =
			bind.fn("AsteroidsReturn", h.Enum.UserInputState.Begin, { KeyCode = h.Enum.KeyCode.ButtonA })
		t.expect(rGo).toBe(h.Enum.ContextActionResult.Sink)
		t.expect(#h.sent).toBe(2)
		t.expect(h.sent[1].remote).toBe("ToPortal")
		t.expect(h.sent[2].remote).toBe("ToPortal")
	end)
end)
