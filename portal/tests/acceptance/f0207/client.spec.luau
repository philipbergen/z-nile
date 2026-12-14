--!strict
-- f0207 AC3: portal client adapter (StarterPlayerScripts.Client.CarouselView) free-game countdown on a stub client.
-- Splits Badge vertically when a countdown is active and restores full height when hidden; renders
-- "Next free game in mm:ss" using Card.WORDS.nextFree; ticks independently per card on RenderStepped using monotonic
-- os.clock() with zero per-second server asks; flips straight from 00:01 to FREE GAME READY at zero; re-asks
-- Remotes.Cards once (coalesced) per expiry; and resets the anchor and re-ask guard on a fresh server answer.
local Card = require("@logic/Card")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local SOURCE = (built :: any)
	:GetService("StarterPlayer")
	:FindFirstChild("StarterPlayerScripts")
	:FindFirstChild("Client")
	:FindFirstChild("CarouselView").Source

local PRICES = table.freeze({ struck = "9 X", price = "2 X", sale = "DEAL" })
local WORDS = table.freeze({ free = "GO!", soon = "LATER", nextFree = "Free in" })
local CARD = setmetatable({ WORDS = WORDS }, { __index = Card })

type Signal = { Connect: (any, (...any) -> ()) -> any, fire: (...any) -> () }

local function standin(): any
	local s: any
	s = setmetatable({}, {
		__index = function(): any
			return s
		end,
		__call = function(): any
			return nil
		end,
	})
	return s
end

local function value(kind: string, ...: any): any
	return table.freeze({ kind = kind, args = table.freeze(table.pack(...)) })
end

local function enumProxy(): any
	return setmetatable({}, {
		__index = function(self: any, group: string): any
			local g = setmetatable({}, {
				__index = function(gs: any, item: string): any
					local v = table.freeze({ Name = item, EnumType = group })
					rawset(gs, item, v)
					return v
				end,
			})
			rawset(self, group, g)
			return g
		end,
	})
end

local function world(): any
	local w: any = { errors = {}, sent = {}, clock = 100 }

	local function spawn(fn: (...any) -> (), ...: any)
		local co = coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end

	local function signal(): Signal
		local fns: { (...any) -> () } = {}
		return {
			Connect = function(_: any, fn: (...any) -> ()): any
				table.insert(fns, fn)
				return { Disconnect = function() end }
			end,
			fire = function(...: any)
				for _, fn in table.clone(fns) do
					spawn(fn, ...)
				end
			end,
		}
	end

	local function node(className: string): any
		local props: any = { ClassName = className, Name = className, Visible = true }
		local children: { any } = {}
		local changed: { [string]: Signal } = {}
		local n: any
		local methods: { [string]: any } = {
			FindFirstChild = function(_: any, name: string): any
				for _, c in children do
					if c.Name == name then
						return c
					end
				end
				return nil
			end,
			GetChildren = function(): { any }
				return table.clone(children)
			end,
			IsA = function(_: any, class: string): boolean
				return className == class
			end,
			GetPropertyChangedSignal = function(_: any, prop: string): Signal
				changed[prop] = changed[prop] or signal()
				return changed[prop]
			end,
			PivotTo = function() end,
			Destroy = function(me: any)
				me.Parent = nil
			end,
		}
		methods.WaitForChild = methods.FindFirstChild
		n = setmetatable({ children = children, changed = changed }, {
			__index = function(_: any, key: string): any
				if methods[key] then
					return methods[key]
				end
				return props[key]
			end,
			__newindex = function(_: any, key: string, v: any)
				if key == "Parent" then
					local old = props.Parent
					if old == v then
						return
					end
					if old then
						local i = table.find(old.children, n)
						if i then
							table.remove(old.children, i)
						end
					end
					props.Parent = v
					if v then
						table.insert(v.children, n)
					end
				else
					props[key] = v
				end
			end,
		})
		return n
	end

	local localPlayer = node("Player")
	localPlayer.Name = "me"
	localPlayer.UserId = 1
	local playerGui = node("PlayerGui")
	playerGui.Name = "PlayerGui"
	playerGui.Parent = localPlayer
	w.playerGui = playerGui

	local remote: any = node("RemoteEvent")
	remote.Name = "Cards"
	remote.OnClientEvent = signal()
	remote.FireServer = function(_: any, ...: any)
		table.insert(w.sent, table.pack(...))
	end
	local remotes = node("Folder")
	remotes.Name = "Remotes"
	remote.Parent = remotes

	local rendered = signal()
	w.rendered = rendered
	local swiped = signal()
	local services: { [string]: any } = {
		ContextActionService = { BindActionAtPriority = function() end },
		GuiService = { TouchControlsEnabled = true },
		Players = { LocalPlayer = localPlayer },
		ReplicatedStorage = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Remotes", name)
				return remotes
			end,
		},
		RunService = { RenderStepped = rendered, Heartbeat = signal() },
		UserInputService = {
			TouchSwipe = swiped,
			GetFocusedTextBox = function()
				return nil
			end,
		},
	}

	local function udim2(xs: number?, xo: number?, ys: number?, yo: number?): any
		return table.freeze({
			X = table.freeze({ Scale = xs or 0, Offset = xo or 0 }),
			Y = table.freeze({ Scale = ys or 0, Offset = yo or 0 }),
		})
	end

	local env: { [string]: any } = {
		game = {
			GetService = function(_: any, name: string): any
				return services[name] or standin()
			end,
		},
		Enum = enumProxy(),
		Instance = {
			new = function(class: string): any
				local made = node(class)
				if class == "ScreenGui" then
					made.AbsoluteSize = { X = 1280, Y = 720 }
				end
				return made
			end,
		},
		UDim2 = {
			new = function(xs: number?, xo: number?, ys: number?, yo: number?): any
				return udim2(xs, xo, ys, yo)
			end,
			fromScale = function(xs: number?, ys: number?): any
				return udim2(xs, 0, ys, 0)
			end,
			fromOffset = function(xo: number?, yo: number?): any
				return udim2(0, xo, 0, yo)
			end,
		},
		Vector3 = {
			new = function(x: number?, y: number?, z: number?): any
				return table.freeze({ X = x or 0, Y = y or 0, Z = z or 0 })
			end,
		},
		Color3 = {
			new = function(r: number?, g: number?, b: number?): any
				return table.freeze({ R = r or 0, G = g or 0, B = b or 0 })
			end,
			fromRGB = function(r: number?, g: number?, b: number?): any
				return table.freeze({ R = (r or 0) / 255, G = (g or 0) / 255, B = (b or 0) / 255 })
			end,
		},
		CFrame = {
			lookAt = function(eye: any, target: any): any
				return table.freeze({ eye = eye, target = target })
			end,
			Angles = function(...: any): any
				return value("angles", ...)
			end,
		},
		task = {
			spawn = spawn,
			defer = spawn,
			delay = function() end,
		},
		os = {
			clock = function(): number
				return w.clock
			end,
			time = function(): number
				-- deliberately skewed wall clock: client must never depend on os.time()
				return 9999999
			end,
		},
		require = function(spec: string): any
			local logic = string.match(spec, "^@game/ReplicatedStorage/Shared/Logic/(%w+)$")
			if logic == "Card" then
				return CARD
			end
			if logic then
				return (require :: any)("@logic/" .. logic)
			end
			local shared = string.match(spec, "^@game/ReplicatedStorage/Shared/(%w+)$")
			if shared then
				return (require :: any)("@shared/" .. shared)
			end
			if spec == "@game/ReplicatedStorage/Arcade/Prices" then
				return PRICES
			end
			return standin()
		end,
	}

	w.View = luau.load(SOURCE, { debugName = "CarouselView", environment = env })()
	w.View.start()

	function w.answer(states: any)
		remote.OnClientEvent.fire(states)
	end
	function w.tick(at: number)
		w.clock = at
		rendered.fire(1 / 60)
	end
	function w.swipe(dir: string)
		swiped.fire({ Name = dir })
	end
	function w.resize(x: number, y: number)
		local gui = playerGui:FindFirstChild("Portal")
		gui.AbsoluteSize = { X = x, Y = y }
		if gui.changed.AbsoluteSize then
			gui.changed.AbsoluteSize.fire()
		end
	end
	function w.badge(name: string): (any, any, any)
		local gui = playerGui:FindFirstChild("Portal")
		local card = gui:FindFirstChild("Cards"):FindFirstChild(name)
		local b = card:FindFirstChild("Badge")
		local struck = b:FindFirstChild("Struck")
		local offer = b:FindFirstChild("Offer")
		local timer = b:FindFirstChild("Timer")
		t.expect(struck ~= nil and offer ~= nil and timer ~= nil).toBe(true)
		return struck, offer, timer
	end
	return w
end

return t.spec("f0207 client", function(it)
	it("splits Badge vertically for sale plus timer and restores full height when timer hides", function()
		local w = world()
		-- before server answer: timer hidden, struck/offer full height
		local s0, o0, tm0 = w.badge("pickman")
		t.expect(tm0.Visible).toBe(false)
		t.expect(s0.Size.Y.Scale).toBeNear(1, 1e-9)
		t.expect(o0.Size.Y.Scale).toBeNear(1, 1e-9)

		w.answer({
			pickman = { published = true, free = false, wait = 125 },
			snake = { published = true, free = true },
			invaders = { published = true, free = false },
			asteroids = { published = false },
		})
		local s1, o1, tm1 = w.badge("pickman")
		t.expect(s1.Text).toBe("<s>9 X</s>")
		t.expect(o1.Text).toBe("2 X DEAL")
		t.expect(tm1.Text).toBe("Free in 02:05")
		t.expect(tm1.Visible).toBe(true)
		t.expect(s1.Size.Y.Scale).toBeNear(Card.BADGE_SPLIT, 1e-9)
		t.expect(o1.Size.Y.Scale).toBeNear(Card.BADGE_SPLIT, 1e-9)
		t.expect(tm1.Position.Y.Scale).toBeNear(Card.BADGE_SPLIT, 1e-9)
		t.expect(tm1.Size.Y.Scale).toBeNear(1 - Card.BADGE_SPLIT, 1e-9)
		t.expect(tm1.Size.X.Scale).toBeNear(1, 1e-9)

		-- free, sale without wait, and coming soon all keep timer hidden and full height
		for _, name in { "snake", "invaders", "asteroids" } do
			local s, o, tm = w.badge(name)
			t.expect(tm.Visible).toBe(false)
			t.expect(tm.Text).toBe("")
			t.expect(s.Size.Y.Scale).toBeNear(1, 1e-9)
			t.expect(o.Size.Y.Scale).toBeNear(1, 1e-9)
		end
		t.expect(#w.errors).toBe(0)
	end)

	it("counts down each second on RenderStepped and flips to FREE GAME READY at zero", function()
		local w = world()
		w.clock = 50
		w.answer({
			pickman = { published = true, free = false, wait = 3 },
			snake = { published = true, free = false, wait = 65 },
			invaders = { published = true, free = true },
			asteroids = { published = false },
		})
		local s, o, tm = w.badge("pickman")
		local _, _, stm = w.badge("snake")
		t.expect(tm.Text).toBe("Free in 00:03")
		t.expect(stm.Text).toBe("Free in 01:05")
		-- 0.5s later: still 00:03 (rounded up)
		w.tick(50.5)
		t.expect(tm.Text).toBe("Free in 00:03")
		-- 1s later: 00:02, snake 01:04
		w.tick(51)
		t.expect(tm.Text).toBe("Free in 00:02")
		t.expect(stm.Text).toBe("Free in 01:04")
		-- 2.4s later: 00:01 (never 00:00)
		w.tick(52.4)
		t.expect(tm.Text).toBe("Free in 00:01")
		t.expect(o.Text).toBe("2 X DEAL")
		-- 3.0s later: flips straight to FREE GAME READY, timer hidden, full height restored
		w.tick(53)
		t.expect(s.Text).toBe("")
		t.expect(o.Text).toBe(WORDS.free)
		t.expect(tm.Visible).toBe(false)
		t.expect(tm.Text).toBe("")
		t.expect(s.Size.Y.Scale).toBeNear(1, 1e-9)
		t.expect(o.Size.Y.Scale).toBeNear(1, 1e-9)
		-- snake is still ticking independently
		t.expect(stm.Text).toBe("Free in 01:02")
		t.expect(#w.errors).toBe(0)
	end)

	it("re-asks the server once per expiry and resets anchor on a fresh server answer", function()
		local w = world()
		t.expect(#w.sent).toBe(1) -- initial ask
		w.clock = 10
		w.answer({
			pickman = { published = true, free = false, wait = 2 },
			snake = { published = true, free = false, wait = 2 },
			invaders = { published = true, free = true },
			asteroids = { published = true, free = true },
		})
		-- ticking before expiry never asks the server
		w.tick(11)
		t.expect(#w.sent).toBe(1)
		-- both expire on the same frame: coalesced into one re-ask
		w.tick(12)
		t.expect(#w.sent).toBe(2)
		-- subsequent frames do not spam FireServer
		w.tick(13)
		w.tick(14)
		t.expect(#w.sent).toBe(2)
		-- server replies pickman is still 1s short: anchor resets to clock=14 and re-asks once more at 15
		w.answer({
			pickman = { published = true, free = false, wait = 1 },
			snake = { published = true, free = true },
			invaders = { published = true, free = true },
			asteroids = { published = true, free = true },
		})
		local _, _, tm = w.badge("pickman")
		t.expect(tm.Text).toBe("Free in 00:01")
		w.tick(14.5)
		t.expect(#w.sent).toBe(2)
		w.tick(15)
		t.expect(#w.sent).toBe(3)
		t.expect(#w.errors).toBe(0)
	end)

	it("preserves the ticking countdown and local expiry badge across carousel scroll and resize", function()
		local w = world()
		w.clock = 50
		w.answer({
			pickman = { published = true, free = false, wait = 5 },
			snake = { published = true, free = true },
			invaders = { published = true, free = true },
			asteroids = { published = false },
		})
		local s, o, tm = w.badge("pickman")
		t.expect(tm.Text).toBe("Free in 00:05")
		-- mid-countdown: tick to 52 (00:03 left), then scroll and resize; must stay at 00:03 (not revert to 00:05)
		w.tick(52)
		t.expect(tm.Text).toBe("Free in 00:03")
		w.swipe("Left")
		t.expect(tm.Text).toBe("Free in 00:03")
		t.expect(tm.Visible).toBe(true)
		t.expect(s.Size.Y.Scale).toBeNear(Card.BADGE_SPLIT, 1e-9)
		w.resize(800, 600)
		t.expect(tm.Text).toBe("Free in 00:03")
		-- local expiry: tick to 55 (FREE GAME READY), then scroll and resize before server answer; must stay free
		w.tick(55)
		t.expect(o.Text).toBe(WORDS.free)
		t.expect(tm.Visible).toBe(false)
		w.swipe("Right")
		w.resize(1280, 720)
		t.expect(s.Text).toBe("")
		t.expect(o.Text).toBe(WORDS.free)
		t.expect(tm.Visible).toBe(false)
		t.expect(s.Size.Y.Scale).toBeNear(1, 1e-9)
		t.expect(o.Size.Y.Scale).toBeNear(1, 1e-9)
		t.expect(#w.errors).toBe(0)
	end)
end)
