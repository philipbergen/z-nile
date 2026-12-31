--!strict
-- How the touch adapters call the Touch fold and act on what it returns (updated for d0149's touch circles).
-- Controls' real source runs here on its own small stub engine (touch signals, one inset area, a fake task.delay,
-- a recording Intent remote) with the real Touch and View, so its wiring is pinned by what it does. Camera and
-- HudView keep source pins for their touch wiring.
-- Narrowed by c0649 (2026-12-17): each Pickman path is today's or f0568's namespaced one, through @tests/lib/moved;
-- every check is unchanged.
local ArcadeLook = require("@arcade/Logic/Look")
local ArcadePad = require("@arcade/Logic/Pad")
local ArcadeTouch = require("@arcade/Logic/Touch")
local Blaster = require("@logic/Blaster")
local Boost = require("@logic/Boost")
local Hop = require("@logic/Hop")
local Hud = require("@logic/Hud")
local Maze = require("@logic/Maze")
local Movement = require("@logic/Movement")
local Pad = require("@logic/Pad")
local Touch = require("@logic/Touch")
local View = require("@logic/View")
local luau = require("@lune/luau")
local moved = require("@tests/lib/moved")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local game = place.load()

local function script(name: string): any
	local node: any = moved.find(game, { "StarterPlayer", "StarterPlayerScripts", "Client", name })
	t.expect(node ~= nil).toBe(true)
	return node
end

local function source(name: string): string
	return (string.gsub(script(name).Source, "%-%-[^\n]*", ""))
end

-- The text of `function <name>(` up to the first line that is exactly `end`.
local function body(src: string, name: string): string
	local s = string.find(src, "function " .. name .. "(", 1, true)
	t.expect(s ~= nil).toBe(true)
	local e = string.find(src, "\nend", s :: number, true)
	t.expect(e ~= nil).toBe(true)
	return string.sub(src, s :: number, e :: number)
end

type Signal = { Connect: (any, (...any) -> ()) -> (), fire: (...any) -> () }

local function signal(): Signal
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
		end,
		fire = function(...: any)
			for _, fn in fns do
				fn(...)
			end
		end,
	}
end

-- Enum.<Group>.<Item> is a stable table per item, with a numeric Value, so identity compares work.
local function enumGroup(group: string): any
	return setmetatable({}, {
		__index = function(self: any, item: string): any
			local v = { Name = item, Value = 0, group = group }
			rawset(self, item, v)
			return v
		end,
	})
end

type World = {
	fired: { any },
	snaps: number,
	points: { any },
	knobs: { Touch.Knobs },
	holds: { boolean },
	began: Signal,
	changed: Signal,
	ended: Signal,
	unfocused: Signal,
	touch: () -> any,
	enum: any,
	bound: { handler: any, codes: { any } },
	arrows: { ArcadeLook.Arrows },
	timers: { () -> () },
}

type Keys = { aim: () -> Maze.Heading? }

local PLACED = Touch.buttons(Hud.layout(844, 390))

-- Starts Controls on an 844 x 390 screen with the controls `buttons` (nil: none passed). With `keys`,
-- Controls.keys is called first with that aim and recording arrows and point hooks.
local function start(buttons: Touch.Buttons?, keys: Keys?): World
	local enum = setmetatable({}, {
		__index = function(self: any, group: string): any
			local g = enumGroup(group)
			rawset(self, group, g)
			return g
		end,
	})
	local fired: { any } = {}
	local remote = {
		FireServer = function(_: any, intent: any)
			table.insert(fired, intent)
		end,
	}
	local remotes = {
		WaitForChild = function(_: any, name: string): any
			assert(name == "Intent", name)
			return remote
		end,
	}
	local world: World = {
		fired = fired,
		snaps = 0,
		points = {},
		knobs = {},
		holds = {},
		began = signal(),
		changed = signal(),
		ended = signal(),
		unfocused = signal(),
		touch = function(): any
			return { UserInputType = enum.UserInputType.Touch, Position = { X = 0, Y = 0 } }
		end,
		enum = enum,
		bound = { handler = nil, codes = {} },
		arrows = {},
		timers = {},
	}
	local services: { [string]: any } = {
		ContextActionService = {
			BindActionAtPriority = function(
				_: any,
				_name: string,
				handler: any,
				_button: boolean,
				_p: number,
				...: any
			)
				world.bound.handler = handler
				world.bound.codes = { ... }
			end,
		},
		GuiService = {
			GetInsetArea = function(_: any, _which: any): any
				return { Min = { X = 0, Y = 0 }, Max = { X = 844, Y = 390 } }
			end,
		},
		ReplicatedStorage = {
			WaitForChild = moved.waitForRemotes(game, remotes),
		},
		UserInputService = {
			InputBegan = world.began,
			InputChanged = world.changed,
			InputEnded = world.ended,
			WindowFocusReleased = world.unfocused,
		},
	}
	local modules: { [string]: any } = moved.modules({
		Blaster = Blaster,
		Boost = Boost,
		Pad = Pad,
		Hop = Hop,
		Maze = Maze,
		Movement = Movement,
		Touch = Touch,
		View = View,
	})
	modules["@game/ReplicatedStorage/Arcade/Logic/Look"] = ArcadeLook
	modules["@game/ReplicatedStorage/Arcade/Logic/Pad"] = ArcadePad
	modules["@game/ReplicatedStorage/Arcade/Logic/Touch"] = ArcadeTouch
	local env = {
		game = {
			GetService = function(_: any, name: string): any
				return assert(services[name], name)
			end,
		},
		workspace = { CurrentCamera = { ViewportSize = { X = 844, Y = 390 } } },
		Enum = enum,
		require = function(spec: string): any
			return assert(modules[spec], spec)
		end,
		os = {
			clock = function(): number
				return 0 -- Controls reads the client's clock on a forward press (f0143)
			end,
		},
		task = {
			delay = function(_seconds: number, fn: () -> ())
				table.insert(world.timers, fn)
			end,
		},
	}
	local Controls = luau.load(script("Controls").Source, { environment = env, debugName = "Controls" })()
	if keys then
		Controls.keys({
			arrows = function(a: ArcadeLook.Arrows)
				table.insert(world.arrows, table.clone(a))
			end,
			aim = keys.aim,
			point = function(q: number?)
				table.insert(world.points, if q == nil then "nil" else q)
			end,
		})
	end
	Controls.start(
		function()
			world.snaps += 1
		end,
		function(held: boolean)
			table.insert(world.holds, held)
		end,
		if buttons
			then function(): Touch.Buttons?
				return buttons
			end
			else nil,
		function(k: Touch.Knobs)
			table.insert(world.knobs, k)
		end
	)
	return world
end

local function at(input: any, x: number, y: number): any
	input.Position = { X = x, Y = y }
	return input
end

return t.spec("touch adapters", function(it)
	it("Controls sends a steer pull's intent and a look pull's point", function()
		local w = start(PLACED, {
			aim = function(): Maze.Heading?
				return "N"
			end,
		})
		local steer, look = w.touch(), w.touch()
		local sc, lc = PLACED.steer, PLACED.look
		w.began.fire(at(steer, sc.x, sc.y), false)
		w.changed.fire(at(steer, sc.x - sc.r * 0.8, sc.y), false)
		w.ended.fire(at(steer, sc.x - sc.r * 0.8, sc.y), false)
		t.expect(w.fired).toEqual({ "Left" })
		w.began.fire(at(look, lc.x, lc.y), false)
		w.changed.fire(at(look, lc.x - lc.r * 0.8, lc.y), false)
		w.ended.fire(at(look, lc.x - lc.r * 0.8, lc.y), false)
		t.expect(w.points).toEqual({ 1 :: any, "nil" })
		t.expect(w.snaps).toBe(0)
	end)

	it("Controls reports held only on a change, while any physical touch is down", function()
		local w = start(PLACED)
		local a, b = w.touch(), w.touch()
		local sc = PLACED.steer
		w.began.fire(at(a, sc.x, sc.y), false)
		w.began.fire(at(b, sc.x + 5, sc.y), false) -- ignored by the fold: the steer circle is taken
		w.changed.fire(at(b, sc.x - sc.r * 0.8, sc.y), false)
		w.ended.fire(at(a, sc.x, sc.y), false)
		t.expect(w.holds).toEqual({ true })
		w.ended.fire(at(b, sc.x - sc.r * 0.8, sc.y), false)
		t.expect(w.holds).toEqual({ true, false })
	end)

	it("Controls drops every finger when the window loses focus, so the circle is free again", function()
		local w = start(PLACED, {
			aim = function(): Maze.Heading?
				return "N"
			end,
		})
		local lost, fresh = w.touch(), w.touch()
		local sc = PLACED.steer
		w.began.fire(at(lost, sc.x, sc.y), false)
		w.unfocused.fire()
		t.expect(w.holds).toEqual({ true, false })
		t.expect(w.points).toEqual({ "nil" })
		w.changed.fire(at(lost, sc.x - sc.r * 0.8, sc.y), false)
		w.ended.fire(at(lost, sc.x - sc.r * 0.8, sc.y), false)
		t.expect(w.fired).toEqual({})
		w.began.fire(at(fresh, sc.x, sc.y), false)
		w.changed.fire(at(fresh, sc.x + sc.r * 0.8, sc.y), false)
		w.ended.fire(at(fresh, sc.x + sc.r * 0.8, sc.y), false)
		t.expect(w.fired).toEqual({ "Right" })
		t.expect(w.holds).toEqual({ true, false, true, false })
	end)

	it(
		"Camera.holdMouse also skips the mouse delta of the frame in which a finger went down or up",
		function()
			local hold = body(source("Camera"), "Camera.holdMouse")
			t.expect(string.find(hold, "mouseHeld = held", 1, true) ~= nil).toBe(true)
			t.expect(string.find(hold, "lookedThisFrame = true", 1, true) ~= nil).toBe(true)
		end
	)

	it("HudView shows the touch circles only on a touch screen", function()
		local src = source("HudView")
		t.expect(string.find(src, "f.Visible = UserInputService.TouchEnabled", 1, true) ~= nil).toBe(true)
	end)

	-- R0035 code review 001 F1: Controls' key handler runs here, so its branches are pinned by what it does.
	local function press(w: World, key: string, state: string): any
		return w.bound.handler("PickmanControls", w.enum.UserInputState[state], { KeyCode = { Name = key } })
	end

	local function arrowsOf(up: boolean, down: boolean, left: boolean, right: boolean): ArcadeLook.Arrows
		return { up = up, down = down, left = left, right = right }
	end

	it(
		"Controls binds exactly the keys of View.KEYS and Pad.BUTTONS, and sinks every one but the pad's continue",
		function()
			local w = start(nil)
			local names = {}
			for _, code in w.bound.codes do
				table.insert(names, code.Name)
			end
			table.sort(names)
			local wantNames = {}
			for name in View.KEYS do
				table.insert(wantNames, name)
			end
			for name in Pad.BUTTONS do
				table.insert(wantNames, name)
			end
			table.sort(wantNames)
			t.expect(names).toEqual(wantNames)
			for name in View.KEYS do
				t.expect(press(w, name, "Begin")).toBe(w.enum.ContextActionResult.Sink)
				t.expect(press(w, name, "End")).toBe(w.enum.ContextActionResult.Sink)
			end
			-- the pad's buttons too (R0058 review 001 F5): sunk, but the continue passed on, going down and up
			for name in Pad.BUTTONS do
				local want = if name == Pad.CONTINUE
					then w.enum.ContextActionResult.Pass
					else w.enum.ContextActionResult.Sink
				t.expect(press(w, name, "Begin")).toBe(want)
				t.expect(press(w, name, "End")).toBe(want)
			end
		end
	)

	it("Controls sends W A S D as movement intents on the key going down only", function()
		local w = start(nil)
		for _, key in { "W", "A", "S", "D" } do
			press(w, key, "Begin")
			press(w, key, "End")
		end
		t.expect(w.fired).toEqual({ "Forward", "Left", "Back", "Right" })
	end)

	it("Controls holds an arrow from down to up, and a cancelled input lets it go", function()
		local w = start(nil, {
			aim = function(): Maze.Heading?
				return "N"
			end,
		})
		press(w, "Up", "Begin")
		press(w, "Left", "Begin")
		press(w, "Up", "Begin") -- no change: no second report
		press(w, "Up", "End")
		press(w, "Left", "Cancel")
		press(w, "Right", "Change") -- neither down nor up: nothing
		t.expect(w.arrows).toEqual({
			arrowsOf(true, false, false, false),
			arrowsOf(true, false, true, false),
			arrowsOf(false, false, true, false),
			arrowsOf(false, false, false, false),
		})
		press(w, "Down", "Begin")
		press(w, "Down", "End")
		t.expect(w.arrows[5]).toEqual(arrowsOf(false, true, false, false))
		t.expect(w.arrows[6]).toEqual(arrowsOf(false, false, false, false))
		t.expect(w.fired).toEqual({}) -- looking sends nothing to the server
	end)

	it("Controls fires the aimed shot on E, and nothing with no aim or no camera", function()
		local aim: Maze.Heading? = "E"
		local w = start(nil, {
			aim = function(): Maze.Heading?
				return aim
			end,
		})
		press(w, "E", "Begin")
		press(w, "E", "End")
		aim = "S"
		press(w, "E", "Begin")
		aim = nil -- before the first snapshot
		press(w, "E", "Begin")
		t.expect(w.fired).toEqual({ Blaster.intent("E"), Blaster.intent("S") })
		local bare = start(nil) -- Controls.keys never called
		press(bare, "E", "Begin")
		t.expect(bare.fired).toEqual({})
	end)

	it("Controls sends the hop intent on Space going down, and Space no longer snaps", function()
		local w = start(nil)
		press(w, "Space", "Begin")
		press(w, "Space", "End")
		t.expect(w.fired).toEqual({ Hop.INTENT })
		t.expect(w.snaps).toBe(0)
	end)
end)
