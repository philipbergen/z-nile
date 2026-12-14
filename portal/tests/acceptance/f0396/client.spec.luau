--!strict
-- f0396 AC3: Client adapters LevelPicker and PlayButtons run from real source on a stub client.
-- Pickman's card shows ◀ | PLAY LEVEL n | ▶ only when PickmanBest >= 2, starts on best, steps within 1..best by
-- tap, keyboard and gamepad, sends the chosen level on PLAY, and leaves Snake, Invaders and Asteroids unchanged.
local Games = require("@shared/Games")
local StartLevel = require("@logic/StartLevel")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local client = (built :: any)
	:GetService("StarterPlayer")
	:FindFirstChild("StarterPlayerScripts")
	:FindFirstChild("Client")
local PICKER_SOURCE = client:FindFirstChild("LevelPicker").Source
local BUTTONS_SOURCE = client:FindFirstChild("PlayButtons").Source

local STATES = {
	pickman = { published = true, free = true },
	snake = { published = true, free = false },
	invaders = { published = true, free = true },
	asteroids = { published = true, free = false },
}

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

local function world(): any
	local w: any = {
		errors = {},
		plays = {},
		binds = {},
		listeners = {},
		front = "pickman",
		open = false,
		typing = nil,
		attrs = {},
	}
	local function spawn(fn: (...any) -> (), ...: any)
		local co = coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end
	local function signal(): any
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
	local function inst(class: string): any
		local data: any = { ClassName = class, Name = class }
		local kids: { any } = {}
		if class == "TextButton" then
			data.Activated = signal()
		end
		local o: any = {}
		function data.FindFirstChild(_: any, name: string): any
			for _, k in kids do
				if k.Name == name then
					return k
				end
			end
			return nil
		end
		function data.GetChildren(): { any }
			return table.clone(kids)
		end
		data._kids = kids
		setmetatable(o, {
			__index = data,
			__newindex = function(_: any, key: string, value: any)
				if key == "Parent" then
					local old = data.Parent
					if old ~= nil then
						local i = table.find(old._kids, o)
						if i then
							table.remove(old._kids, i)
						end
					end
					if value ~= nil then
						table.insert(value._kids, o)
					end
				end
				data[key] = value
			end,
		})
		return o
	end

	local frames: { [string]: any } = {}
	for _, entry in Games.LIST do
		local card = inst("Frame")
		card.Name = entry.name
		local slot = inst("Frame")
		slot.Name = "Buttons"
		slot.Parent = card
		frames[entry.name] = card
	end
	local carousel: any = {
		card = function(name: string): any
			return frames[name]
		end,
		onPlay = function(fn: (string) -> ())
			table.insert(w.listeners, fn)
		end,
		focused = function(): string
			return w.front
		end,
	}
	local playRemote: any = { Name = "Play", OnClientEvent = signal() }
	playRemote.FireServer = function(_: any, ...: any)
		table.insert(w.plays, table.pack(...))
	end
	local cardsRemote: any = { Name = "Cards", OnClientEvent = signal(), FireServer = function() end }
	local remotes: any = {
		WaitForChild = function(_: any, name: string): any
			return if name == "Play" then playRemote elseif name == "Cards" then cardsRemote else nil
		end,
	}
	local attrSignals: { [string]: any } = {}
	local me: any = {
		Name = "me",
		UserId = 42,
		GetAttribute = function(_: any, k: string): any
			return w.attrs[k]
		end,
		GetAttributeChangedSignal = function(_: any, k: string): any
			attrSignals[k] = attrSignals[k] or signal()
			return attrSignals[k]
		end,
	}
	local services: { [string]: any } = {
		ContextActionService = {
			BindActionAtPriority = function(
				_: any,
				name: string,
				fn: any,
				touch: any,
				priority: number,
				...: any
			)
				local keys = {}
				for _, k in { ... } do
					table.insert(keys, k.Name)
				end
				table.sort(keys)
				w.binds[name] = { name = name, fn = fn, touch = touch, priority = priority, keys = keys }
			end,
		},
		Players = { LocalPlayer = me },
		ReplicatedStorage = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Remotes", name)
				return remotes
			end,
		},
		UserInputService = {
			GetFocusedTextBox = function(): any
				return w.typing
			end,
		},
		SocialService = standin(),
	}
	local testPurchase: any = {
		isOpen = function(): boolean
			return w.open
		end,
		start = function() end,
	}
	local keyCodes = setmetatable({}, {
		__index = function(_: any, name: string): any
			return { Name = name }
		end,
	})
	local loadedPicker: any = nil
	local function makeEnv(): { [string]: any }
		return {
			game = {
				GetService = function(_: any, name: string): any
					return services[name] or standin()
				end,
			},
			Instance = { new = inst },
			UDim2 = {
				fromScale = function(x: number, y: number): any
					return { X = x, Y = y }
				end,
			},
			Color3 = {
				new = function(r: number?, g: number?, b: number?): any
					return { R = r or 0, G = g or 0, B = b or 0 }
				end,
				fromRGB = function(r: number?, g: number?, b: number?): any
					return { R = (r or 0) / 255, G = (g or 0) / 255, B = (b or 0) / 255 }
				end,
			},
			Enum = {
				KeyCode = keyCodes,
				UserInputState = { Begin = "Begin", End = "End" },
				ContextActionResult = { Sink = "Sink", Pass = "Pass" },
				Font = standin(),
			},
			task = {
				spawn = spawn,
				defer = spawn,
				delay = function() end,
				wait = function()
					return 0
				end,
			},
			require = function(spec: string): any
				local logic = string.match(spec, "^@game/ReplicatedStorage/Shared/Logic/(%w+)$")
				if logic then
					return (require :: any)("@logic/" .. logic)
				end
				local shared = string.match(spec, "^@game/ReplicatedStorage/Shared/(%w+)$")
				if shared then
					return (require :: any)("@shared/" .. shared)
				end
				if spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
					return testPurchase
				end
				local arcade = string.match(spec, "^@game/ReplicatedStorage/Arcade/(%w+)$")
				if arcade then
					return (require :: any)("@arcade/" .. arcade)
				end
				if spec == "./CarouselView" then
					return carousel
				elseif spec == "./LevelPicker" then
					return loadedPicker
				end
				return standin()
			end,
		}
	end
	loadedPicker = luau.load(PICKER_SOURCE, { debugName = "LevelPicker", environment = makeEnv() })()
	local PlayButtons = luau.load(BUTTONS_SOURCE, { debugName = "PlayButtons", environment = makeEnv() })()
	w.LevelPicker, w.PlayButtons = loadedPicker, PlayButtons
	PlayButtons.start()
	loadedPicker.start()

	function w.setBest(n: any)
		w.attrs[StartLevel.ATTRIBUTE] = n
		if attrSignals[StartLevel.ATTRIBUTE] then
			attrSignals[StartLevel.ATTRIBUTE].fire()
		end
	end
	function w.cards(raw: any)
		cardsRemote.OnClientEvent.fire(raw)
	end
	function w.say(...: any)
		playRemote.OnClientEvent.fire(...)
	end
	function w.slot(name: string): any
		return frames[name]:FindFirstChild("Buttons")
	end
	function w.key(keyName: string, state: string?): string?
		local b = w.binds[StartLevel.ACTION]
		assert(b ~= nil, "PortalStartLevel not bound")
		return b.fn(b.name, state or "Begin", { KeyCode = { Name = keyName } })
	end
	function w.play(name: string)
		for _, fn in w.listeners do
			spawn(fn, name)
		end
	end
	function w.sent(): { string }
		local out = {}
		for _, m in w.plays do
			local parts = {}
			for i = 1, m.n do
				table.insert(parts, tostring(m[i]))
			end
			table.insert(out, table.concat(parts, " "))
		end
		return out
	end
	return w
end

return t.spec("f0396 client", function(it)
	it("steps level by tap, keyboard and gamepad only on Pickman when best >= 2", function()
		local w = world()
		w.cards(STATES)
		local down = w.slot("pickman"):FindFirstChild("LevelDown")
		local up = w.slot("pickman"):FindFirstChild("LevelUp")
		t.expect(down ~= nil and up ~= nil).toBe(true)
		t.expect(down.Selectable).toBe(false)
		t.expect(up.Selectable).toBe(false)
		-- hidden before best >= 2
		t.expect(down.Visible).toBe(false)
		t.expect(up.Visible).toBe(false)
		t.expect(w.LevelPicker.level("pickman")).toBe(nil)
		t.expect(w.key("Q")).toBe("Pass")

		-- best = 1 stays hidden
		w.setBest(1)
		t.expect(down.Visible).toBe(false)
		t.expect(w.LevelPicker.level("pickman")).toBe(nil)

		-- best = 4 shows picker starting at 4
		w.setBest(4)
		t.expect(down.Visible).toBe(true)
		t.expect(up.Visible).toBe(true)
		t.expect(down.Active).toBe(true)
		t.expect(up.Active).toBe(false)
		t.expect(w.LevelPicker.level("pickman")).toBe(4)

		-- tap down, keyboard Q/Minus, gamepad DPadLeft/DPadRight
		down.Activated.fire()
		t.expect(w.LevelPicker.level("pickman")).toBe(3)
		t.expect(w.key("Q")).toBe("Sink")
		t.expect(w.LevelPicker.level("pickman")).toBe(2)
		t.expect(w.key("DPadLeft")).toBe("Sink")
		t.expect(w.LevelPicker.level("pickman")).toBe(1)
		t.expect(down.Active).toBe(false)
		t.expect(up.Active).toBe(true)
		t.expect(w.key("Minus")).toBe("Sink")
		t.expect(w.LevelPicker.level("pickman")).toBe(1)
		t.expect(w.key("DPadRight")).toBe("Sink")
		t.expect(w.LevelPicker.level("pickman")).toBe(2)
		t.expect(w.key("E")).toBe("Sink")
		t.expect(w.LevelPicker.level("pickman")).toBe(3)
		up.Activated.fire()
		t.expect(w.LevelPicker.level("pickman")).toBe(4)

		-- ignored when another card is focused, typing, TestPurchase open, or key End
		w.front = "snake"
		t.expect(w.key("Q")).toBe("Pass")
		t.expect(w.LevelPicker.level("pickman")).toBe(4)
		w.front = "pickman"
		w.typing = {}
		t.expect(w.key("Q")).toBe("Pass")
		w.typing = nil
		w.open = true
		t.expect(w.key("Q")).toBe("Pass")
		down.Activated.fire()
		t.expect(w.LevelPicker.level("pickman")).toBe(4)
		w.open = false
		t.expect(w.key("Q", "End")).toBe("Pass")
		t.expect(w.LevelPicker.level("pickman")).toBe(4)
		t.expect(#w.errors).toBe(0)
	end)

	it("PlayButtons labels Pickman button and sends chosen level; other games unchanged", function()
		local w = world()
		w.cards(STATES)
		local solo = w.slot("pickman"):FindFirstChild("solo")
		t.expect(solo.Text).toBe("PLAY\nFREE")
		solo.Activated.fire()
		t.expect(w.sent()).toEqual({ "play pickman solo" })

		-- once best >= 2, label shows PLAY LEVEL n, button narrows to play slot, and PLAY sends 4th arg
		w.setBest(5)
		t.expect(solo.Text).toBe("PLAY LEVEL 5\nFREE")
		local slots = StartLevel.slots(false)
		t.expect(solo.Position.X).toBeNear(slots.play.x, 1e-9)
		t.expect(solo.Size.X).toBeNear(slots.play.width, 1e-9)
		w.key("Q")
		t.expect(solo.Text).toBe("PLAY LEVEL 4\nFREE")
		solo.Activated.fire()
		w.play("pickman")
		t.expect(w.sent()).toEqual({
			"play pickman solo",
			"play pickman solo 4",
			"play pickman solo 4",
		})

		-- arrows hide while checking/going and reposition under a note when failed
		w.say("status", { phase = "checking", name = "pickman", mode = "solo" })
		t.expect(w.slot("pickman"):FindFirstChild("LevelDown").Visible).toBe(false)
		t.expect(w.key("Q")).toBe("Pass")
		w.say("status", { phase = "failed", name = "pickman", mode = "solo" })
		t.expect(w.slot("pickman"):FindFirstChild("LevelDown").Visible).toBe(true)
		t.expect(w.slot("pickman"):FindFirstChild("LevelDown").Position.Y).toBeNear(0.5, 1e-9)
		t.expect(solo.Text).toBe("PLAY LEVEL 4")

		-- other games have no picker buttons and send 3 args
		for _, name in { "snake", "invaders", "asteroids" } do
			t.expect(w.slot(name):FindFirstChild("LevelDown")).toBe(nil)
			t.expect(w.slot(name):FindFirstChild("LevelUp")).toBe(nil)
			t.expect(w.LevelPicker.level(name)).toBe(nil)
		end
		w.slot("snake"):FindFirstChild("solo").Activated.fire()
		t.expect(w.sent()[#w.sent()]).toBe("play snake solo")
		t.expect(#w.errors).toBe(0)
	end)
end)
