--!strict
-- f0550 AC8: the shared game place's client dispatcher (StarterPlayerScripts.Dispatch.Dispatch, portal/src/games/client),
-- run from its real source in the built place on a stub client. Dispatch.start(games) is given the client entries of
-- the games this place holds, each a function that answers the entry ({ start = function() }). It starts the game
-- the server names in ReplicatedStorage's ArcadeGame attribute, once, when that is a game it holds and the host has
-- admitted the local player (their ArcadeAdmitted attribute), whichever comes last, at start or later; never for a
-- player the host refused. When the server sets the local player's ArcadeRefused attribute, it shows the reason's
-- message (the arcade's Hosted.MESSAGE, "unknown" for anything else) on a ScreenGui named ArcadeRefused in the player's
-- PlayerGui. What a client shows decides nothing: the server already refused.
local Hosted = require("@arcade/Hosted")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local fs = require("@lune/fs")

-- the dispatcher's source in the built shared place; a missing project file or module fails as an assertion
local function source(): string
	t.expect(`games.project.json exists: {tostring(fs.isFile("games.project.json"))}`)
		.toBe("games.project.json exists: true")
	local built = place.load("games.project.json")
	local sps = (built :: any):GetService("StarterPlayer"):FindFirstChild("StarterPlayerScripts")
	local folder = sps and sps:FindFirstChild("Dispatch")
	local node = folder and folder:FindFirstChild("Dispatch")
	t.expect(node ~= nil).toBe(true)
	return node.Source
end

local function signal(): any
	local fns = {}
	return {
		Connect = function(_: any, fn: any): any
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

-- an object with attributes and a changed signal per attribute
local function attributed(name: string): any
	local o: any = { Name = name, attrs = {}, changed = {} }
	o.GetAttribute = function(self: any, k: string): any
		return self.attrs[k]
	end
	o.GetAttributeChangedSignal = function(self: any, k: string): any
		self.changed[k] = self.changed[k] or signal()
		return self.changed[k]
	end
	o.set = function(self: any, k: string, v: any)
		self.attrs[k] = v
		if self.changed[k] then
			self.changed[k].fire()
		end
	end
	return o
end

local function newInstance(class: string): any
	local i: any = { ClassName = class, Name = class, Visible = true, Enabled = true, children = {} }
	return setmetatable(i, {
		__newindex = function(self: any, k: string, v: any)
			if k == "Parent" then
				local old = rawget(self, "_parent")
				if old ~= nil then
					local list = old.children
					local at = table.find(list, self)
					if at then
						table.remove(list, at)
					end
				end
				rawset(self, "_parent", v)
				if v ~= nil then
					table.insert(v.children, self)
				end
			else
				rawset(self, k, v)
			end
		end,
		__index = function(self: any, k: string): any
			if k == "Parent" then
				return rawget(self, "_parent")
			end
			return nil
		end,
	})
end

local function world(
	games: { [string]: any },
	at: { [string]: any }?,
	refused: string?,
	admitted: boolean?
): any
	local SOURCE = source()
	local w: any = { errors = {} }
	local rs = attributed("ReplicatedStorage")
	local given: { [string]: any } = at or {}
	for k, v in given do
		rs.attrs[k] = v
	end
	local gui = newInstance("PlayerGui")
	local player = attributed("ann")
	player.PlayerGui = gui
	player.attrs.ArcadeRefused = refused
	player.attrs.ArcadeAdmitted = admitted
	player.FindFirstChildOfClass = function(_: any, class: string): any
		return if class == "PlayerGui" then gui else nil
	end
	player.WaitForChild = function(_: any, name: string): any
		assert(name == "PlayerGui", name)
		return gui
	end
	w.rs, w.player, w.gui = rs, player, gui
	local services: { [string]: any } = { ReplicatedStorage = rs, Players = { LocalPlayer = player } }
	local function spawn(fn: any, ...: any)
		local co = if type(fn) == "thread" then fn else coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end
	local env: { [string]: any } = {}
	env.game = {
		GetService = function(_: any, name: string): any
			local s = services[name]
			assert(s ~= nil, `the dispatcher asked for the service {name}`)
			return s
		end,
	}
	env.Instance = { new = newInstance }
	env.UDim2 = {
		fromScale = function(x: number, y: number): any
			return { x = x, y = y }
		end,
		new = function(...: any): any
			return table.pack(...)
		end,
	}
	env.Color3 = {
		fromRGB = function(...: any): any
			return table.pack(...)
		end,
		new = function(...: any): any
			return table.pack(...)
		end,
	}
	env.Enum = setmetatable({}, {
		__index = function(_: any, k: string): any
			return setmetatable({}, {
				__index = function(_: any, v: string): any
					return `{k}.{v}`
				end,
			})
		end,
	})
	env.task = { spawn = spawn, defer = spawn, delay = function() end, wait = function() end }
	env.require = function(spec: string): any
		local logic = string.match(spec, "^@game/ReplicatedStorage/Arcade/Logic/(%w+)$")
		if logic then
			return (require :: any)("@arcade/Logic/" .. logic)
		end
		local shared = string.match(spec, "^@game/ReplicatedStorage/Arcade/(%w+)$")
		if shared then
			return (require :: any)("@arcade/" .. shared)
		end
		error(`the dispatcher requires {spec}`)
	end
	local Dispatch = luau.load(SOURCE, { debugName = "Dispatch", environment = env })()
	w.Dispatch = Dispatch
	spawn(function()
		Dispatch.start(games)
	end)
	return w
end

local function counter(): (any, () -> number)
	local n = 0
	return function(): any
		return {
			start = function()
				n += 1
			end,
		}
	end, function(): number
		return n
	end
end

-- every TextLabel reached from a ScreenGui parented to PlayerGui that is shown
local function shown(gui: any): { string }
	local out = {}
	local function walk(n: any, visible: boolean)
		for _, c in n.children do
			local on = visible and c.Visible ~= false and c.Enabled ~= false
			if c.ClassName == "TextLabel" and on then
				table.insert(out, c.Text)
			end
			walk(c, on)
		end
	end
	for _, c in gui.children do
		if c.ClassName == "ScreenGui" then
			walk(c, c.Enabled ~= false)
		end
	end
	return out
end

-- the ScreenGuis in PlayerGui, by name
local function screens(gui: any): { string }
	local out = {}
	for _, c in gui.children do
		if c.ClassName == "ScreenGui" then
			table.insert(out, c.Name)
		end
	end
	return out
end

return t.spec("f0550 the client dispatcher", function(it)
	it(
		"starts the game the server names, once, when the name is there at start and the player is admitted",
		function()
			local entry, starts = counter()
			local w = world({ pickman = entry }, { ArcadeGame = "pickman" }, nil, true)
			t.expect(starts()).toBe(1)
			w.rs:set("ArcadeGame", "pickman")
			w.player:set("ArcadeAdmitted", true)
			t.expect(starts()).toBe(1)
			t.expect(table.concat(w.errors, "\n")).toBe("")
		end
	)

	it(
		"the game is named but the player is not admitted: nothing starts, and once admitted after the name it starts once",
		function()
			local entry, starts = counter()
			local w = world({ pickman = entry }, { ArcadeGame = "pickman" })
			t.expect(starts()).toBe(0)
			w.player:set("ArcadeAdmitted", true)
			t.expect(starts()).toBe(1)
			w.player:set("ArcadeAdmitted", true)
			w.rs:set("ArcadeGame", "pickman")
			t.expect(starts()).toBe(1)
			t.expect(table.concat(w.errors, "\n")).toBe("")
		end
	)

	it("starts the game when its name arrives later, and only that game", function()
		local p, ps = counter()
		local s, ss = counter()
		local w = world({ pickman = p, snake = s }, nil, nil, true)
		t.expect(ps() + ss()).toBe(0)
		w.rs:set("ArcadeGame", "snake")
		t.expect(ss()).toBe(1)
		t.expect(ps()).toBe(0)
		t.expect(table.concat(w.errors, "\n")).toBe("")
	end)

	it("a game it does not hold starts nothing and raises nothing", function()
		local p, ps = counter()
		local w = world({ pickman = p }, { ArcadeGame = "tetris" }, nil, true)
		t.expect(ps()).toBe(0)
		t.expect(table.concat(w.errors, "\n")).toBe("")
	end)

	it("a refused player never starts the game, whichever came first", function()
		local p, ps = counter()
		world({ pickman = p }, { ArcadeGame = "pickman" }, "full")
		t.expect(ps()).toBe(0)
		local w2 = world({ pickman = p })
		w2.player:set("ArcadeRefused", "unknown")
		w2.rs:set("ArcadeGame", "pickman")
		w2.player:set("ArcadeAdmitted", true)
		t.expect(ps()).toBe(0)
		local w3 = world({ pickman = p }, { ArcadeGame = "pickman" }, "full", true)
		t.expect(ps()).toBe(0)
		t.expect(table.concat(w3.errors, "\n")).toBe("")
	end)

	it(
		"a refusal shows the reason's message on a ScreenGui named ArcadeRefused in the player's PlayerGui",
		function()
			local w = world({})
			t.expect(#shown(w.gui)).toBe(0)
			w.player:set("ArcadeRefused", "full")
			t.expect(shown(w.gui)).toEqual({ Hosted.MESSAGE.full })
			t.expect(screens(w.gui)).toEqual({ "ArcadeRefused" })
			local w2 = world({})
			w2.player:set("ArcadeRefused", "unknown")
			t.expect(shown(w2.gui)).toEqual({ Hosted.MESSAGE.unknown })
		end
	)

	it("a refusal already set at start is shown, and a reason it does not know reads as unknown", function()
		local p, ps = counter()
		local w = world({ pickman = p }, nil, "full")
		t.expect(shown(w.gui)).toEqual({ Hosted.MESSAGE.full })
		t.expect(ps()).toBe(0)
		local w2 = world({}, nil, "weird")
		t.expect(shown(w2.gui)).toEqual({ Hosted.MESSAGE.unknown })
	end)

	it("one message at a time: a second refusal replaces the first", function()
		local w = world({})
		w.player:set("ArcadeRefused", "full")
		w.player:set("ArcadeRefused", "unknown")
		t.expect(shown(w.gui)).toEqual({ Hosted.MESSAGE.unknown })
		t.expect(screens(w.gui)).toEqual({ "ArcadeRefused" })
	end)
end)
