--!strict
-- f0396's adapters as the place builds them, on a stub engine: PickmanBests' join read and bounded write, and
-- LevelPicker's arrows (text, position and size in Pickman's Buttons slot). The acceptance specs cover the rest.
local StartLevel = require("@logic/StartLevel")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local server = (built :: any):GetService("ServerScriptService"):FindFirstChild("Server")
local client = (built :: any)
	:GetService("StarterPlayer")
	:FindFirstChild("StarterPlayerScripts")
	:FindFirstChild("Client")
local BESTS_SOURCE = server:FindFirstChild("PickmanBests").Source
local PICKER_SOURCE = client:FindFirstChild("LevelPicker").Source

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

local function logic(spec: string): any
	local name = string.match(spec, "^@game/ReplicatedStorage/Shared/Logic/(%w+)$")
	return if name then (require :: any)("@logic/" .. name) else nil
end

local function bestsWorld(): any
	local w: any = {
		clock = 0,
		errors = {},
		timers = {},
		players = {},
		data = {},
		getFails = false,
		updateFails = false,
		holdGet = false,
		holdUpdate = false,
		held = {},
	}
	local function spawn(fn: any, ...: any)
		local co = if type(fn) == "thread" then fn else coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end
	local function later(seconds: number, fn: (...any) -> (), ...: any)
		table.insert(w.timers, { at = w.clock + (seconds or 0), fn = fn, args = table.pack(...) })
	end
	function w.advance(dt: number)
		local target = w.clock + dt
		while true do
			local next, at = nil, math.huge
			for i, timer in w.timers do
				if timer.at <= target and timer.at < at then
					next, at = i, timer.at
				end
			end
			if next == nil then
				break
			end
			local timer = table.remove(w.timers, next)
			w.clock = timer.at
			spawn(timer.fn, table.unpack(timer.args, 1, timer.args.n))
		end
		w.clock = target
	end
	function w.release()
		w.holdGet, w.holdUpdate = false, false
		local cos = w.held
		w.held = {}
		for _, co in cos do
			spawn(co)
		end
	end

	local store: any = {
		GetAsync = function(_: any, key: string): any
			if w.holdGet then
				table.insert(w.held, coroutine.running())
				coroutine.yield()
			end
			if w.getFails then
				error("datastore get failed")
			end
			return w.data[key]
		end,
		UpdateAsync = function(_: any, key: string, fn: (any) -> any): any
			if w.holdUpdate then
				table.insert(w.held, coroutine.running())
				coroutine.yield()
			end
			if w.updateFails then
				error("datastore update failed")
			end
			local value = fn(w.data[key])
			if value ~= nil then
				w.data[key] = value
			end
			return value
		end,
	}
	local added: { (any) -> () } = {}
	local playersService: any = {
		PlayerAdded = {
			Connect = function(_: any, fn: (any) -> ()): any
				table.insert(added, fn)
				return { Disconnect = function() end }
			end,
		},
		GetPlayers = function(): { any }
			local out = {}
			for _, p in w.players do
				if p.Parent ~= nil then
					table.insert(out, p)
				end
			end
			return out
		end,
	}
	local services: { [string]: any } = {
		DataStoreService = {
			GetDataStore = function(_: any, name: string): any
				assert(name == StartLevel.STORE, name)
				return store
			end,
		},
		Players = playersService,
	}
	local env: { [string]: any } = {
		game = {
			GetService = function(_: any, name: string): any
				return services[name] or standin()
			end,
		},
		task = { spawn = spawn, defer = spawn, delay = later },
		require = function(spec: string): any
			return logic(spec) or standin()
		end,
	}
	w.PickmanBests = luau.load(BESTS_SOURCE, { debugName = "PickmanBests", environment = env })()

	function w.player(id: number): any
		local attrs: { [string]: any } = {}
		local p: any = {
			UserId = id,
			Parent = playersService,
			attrs = attrs,
			SetAttribute = function(_: any, k: string, v: any)
				attrs[k] = v
			end,
		}
		table.insert(w.players, p)
		return p
	end
	function w.join(id: number): any
		local p = w.player(id)
		for _, fn in table.clone(added) do
			spawn(fn, p)
		end
		return p
	end
	-- Starts choose(player, level) in its own thread; the returned table's `at` is the clock when it returned.
	function w.choose(p: any, level: any): any
		local result: any = { at = nil }
		spawn(function()
			w.PickmanBests.choose(p, level)
			result.at = w.clock
		end)
		return result
	end
	return w
end

local function pickerWorld(): any
	local w: any = { errors = {}, attrs = {} }
	local function spawn(fn: (...any) -> (), ...: any)
		local ok, err = coroutine.resume(coroutine.create(fn), ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end
	local function inst(class: string): any
		local data: any = { ClassName = class, Name = class, _kids = {} }
		if class == "TextButton" then
			data.Activated = { Connect = function() end }
		end
		local o: any = {}
		function data.FindFirstChild(_: any, name: string): any
			for _, k in data._kids do
				if k.Name == name then
					return k
				end
			end
			return nil
		end
		setmetatable(o, {
			__index = data,
			__newindex = function(_: any, key: string, value: any)
				if key == "Parent" and value ~= nil then
					table.insert(value._kids, o)
				end
				data[key] = value
			end,
		})
		return o
	end
	local card = inst("Frame")
	card.Name = StartLevel.TITLE
	local slot = inst("Frame")
	slot.Name = "Buttons"
	slot.Parent = card
	w.slot = slot
	local changed: { () -> () } = {}
	local me: any = {
		GetAttribute = function(_: any, k: string): any
			return w.attrs[k]
		end,
		GetAttributeChangedSignal = function(): any
			return {
				Connect = function(_: any, fn: () -> ()): any
					table.insert(changed, fn)
					return { Disconnect = function() end }
				end,
			}
		end,
	}
	local services: { [string]: any } = {
		ContextActionService = { BindActionAtPriority = function() end },
		Players = { LocalPlayer = me },
		UserInputService = {
			GetFocusedTextBox = function(): any
				return nil
			end,
		},
	}
	local env: { [string]: any } = {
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
			new = function(): any
				return {}
			end,
			fromRGB = function(): any
				return {}
			end,
		},
		Enum = {
			KeyCode = setmetatable({}, {
				__index = function(_: any, name: string): any
					return { Name = name }
				end,
			}),
			Font = standin(),
		},
		task = { spawn = spawn, defer = spawn, delay = function() end },
		require = function(spec: string): any
			if spec == "./CarouselView" then
				return {
					card = function(name: string): any
						return if name == StartLevel.TITLE then card else nil
					end,
					focused = function(): string
						return StartLevel.TITLE
					end,
				}
			elseif spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
				return {
					isOpen = function(): boolean
						return false
					end,
				}
			end
			return logic(spec) or standin()
		end,
	}
	w.LevelPicker = luau.load(PICKER_SOURCE, { debugName = "LevelPicker", environment = env })()
	function w.setBest(n: any)
		w.attrs[StartLevel.ATTRIBUTE] = n
		for _, fn in changed do
			spawn(fn)
		end
	end
	return w
end

return t.spec("f0396 start level adapters", function(it)
	it("a player already in the server when PickmanBests starts gets the PickmanBest attribute", function()
		local w = bestsWorld()
		w.data["7"] = { best = 6 }
		local early = w.player(7)
		w.PickmanBests.start()
		t.expect(early.attrs.PickmanBest).toBe(6)
		t.expect(w.errors).toEqual({})
	end)

	it("a GetAsync that raises leaves the attribute unset and raises nothing", function()
		local w = bestsWorld()
		w.getFails = true
		w.PickmanBests.start()
		local p = w.join(8)
		t.expect(p.attrs.PickmanBest).toBe(nil)
		t.expect(w.errors).toEqual({})
	end)

	it("a player who leaves while GetAsync is held gets no attribute", function()
		local w = bestsWorld()
		w.data["9"] = { best = 5 }
		w.holdGet = true
		w.PickmanBests.start()
		local p = w.join(9)
		t.expect(#w.held).toBe(1)
		p.Parent = nil
		w.release()
		t.expect(p.attrs.PickmanBest).toBe(nil)
		t.expect(w.errors).toEqual({})
	end)

	it("an UpdateAsync that raises lets choose return at once", function()
		local w = bestsWorld()
		w.data["10"] = { best = 5 }
		w.updateFails = true
		local result = w.choose(w.player(10), 3)
		t.expect(result.at).toBe(0)
		t.expect(w.errors).toEqual({})
	end)

	it("an UpdateAsync released at 1 second lets choose return at 1 second, not at the bound", function()
		local w = bestsWorld()
		w.data["11"] = { best = 5 }
		w.holdUpdate = true
		local result = w.choose(w.player(11), 3)
		t.expect(result.at).toBe(nil)
		w.advance(1)
		t.expect(result.at).toBe(nil)
		w.release()
		t.expect(result.at).toBe(1)
		t.expect(w.data["11"]).toEqual({ best = 5, next = 3 })
		w.advance(StartLevel.CHOOSE_WAIT)
		t.expect(result.at).toBe(1)
		t.expect(w.errors).toEqual({})
	end)

	it(
		"with best 4 the arrows read ◀ and ▶ and fill the slots' down and up, with and without a note",
		function()
			local w = pickerWorld()
			w.LevelPicker.start()
			w.setBest(4)
			local down = w.slot:FindFirstChild("LevelDown")
			local up = w.slot:FindFirstChild("LevelUp")
			t.expect(down.Text).toBe("◀")
			t.expect(up.Text).toBe("▶")
			for _, noted in { false, true } do
				w.LevelPicker.sync(true, noted)
				local slots = StartLevel.slots(noted)
				t.expect(down.Visible).toBe(true)
				t.expect(up.Visible).toBe(true)
				t.expect(down.Position).toEqual({ X = slots.down.x, Y = slots.down.y })
				t.expect(down.Size).toEqual({ X = slots.down.width, Y = slots.down.height })
				t.expect(up.Position).toEqual({ X = slots.up.x, Y = slots.up.y })
				t.expect(up.Size).toEqual({ X = slots.up.width, Y = slots.up.height })
			end
			t.expect(w.errors).toEqual({})
		end
	)
end)
