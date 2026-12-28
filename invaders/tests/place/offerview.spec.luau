--!strict
-- c0824 AC1: OfferView hides REVIVE and DECLINE buttons outside phase == "offer".
local RunEnd = require("@logic/RunEnd")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()

local function findPath(root: any, path: { string }): any
	local node: any = root
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	return node
end

local function clientSrc(name: string): string
	local node = findPath((built :: any):GetService("ReplicatedStorage"), { "Games", "invaders", name })
		or findPath((built :: any):GetService("StarterPlayer"), { "StarterPlayerScripts", "Client", name })
	assert(
		node ~= nil,
		`no client module {name} under ReplicatedStorage.Games.invaders or StarterPlayerScripts.Client`
	)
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

local function makeInstance(class: string, name: string?): any
	local children: { any } = {}
	local self: any = {
		ClassName = class,
		Name = name or class,
		Activated = signal(),
		Enabled = true,
		Visible = true,
		Active = true,
		Text = "",
		children = children,
		FindFirstChild = function(tbl: any, target: string): any
			for _, c in tbl.children do
				if c.Name == target then
					return c
				end
			end
			return nil
		end,
		WaitForChild = function(tbl: any, target: string): any
			local found = tbl:FindFirstChild(target)
			assert(found ~= nil, `WaitForChild missing {target}`)
			return found
		end,
		Destroy = function() end,
	}
	setmetatable(self, {
		__newindex = function(tbl: any, key: string, value: any)
			if key == "Parent" and value ~= nil and value.children ~= nil then
				table.insert(value.children, tbl)
			end
			rawset(tbl, key, value)
		end,
	})
	return self
end

local function findByName(root: any, target: string): any
	if root.Name == target then
		return root
	end
	if root.children then
		for _, c in root.children do
			local got = findByName(c, target)
			if got ~= nil then
				return got
			end
		end
	end
	return nil
end

local function makeClient(): any
	local enum = enumProxy()
	local w: any = {
		enum = enum,
	}
	local rs = makeInstance("ReplicatedStorage", "ReplicatedStorage")
	local inv = makeInstance("Folder", "Invaders")
	inv.Parent = rs
	local rem = makeInstance("Folder", "Remotes")
	rem.Parent = inv
	local remotes: { [string]: any } = {}
	for _, name in { "Revive", "ReviveState", "PayStatus", "Rank" } do
		local r = makeInstance("RemoteEvent", name)
		r.OnClientEvent = signal()
		r.FireServer = function() end
		r.Parent = rem
		remotes[name] = r
	end
	w.remotes = remotes
	w.remotesFolder = rem

	local playerGui = makeInstance("PlayerGui", "PlayerGui")
	w.gui = playerGui

	local localPlayer = {
		WaitForChild = function(_: any, name: string): any
			if name == "PlayerGui" then
				return playerGui
			end
			error(`unexpected player WaitForChild {name}`, 0)
		end,
	}

	local cas = {
		BindActionAtPriority = function() end,
		UnbindAction = function() end,
	}

	local testPurchase = {
		PRIORITY = 3000,
		start = function() end,
		isOpen = function(): boolean
			return false
		end,
	}

	local modules: { [string]: any } = {
		["@game/ReplicatedStorage/Shared/Logic/RunEnd"] = RunEnd,
		["@game/ReplicatedStorage/Invaders/Logic/RunEnd"] = RunEnd,
		["@game/ReplicatedStorage/Arcade/TestPurchase"] = testPurchase,
	}

	local env: { [string]: any } = {
		assert = assert,
		Color3 = {
			fromRGB = function(r: number, g: number, b: number)
				return { r = r, g = g, b = b }
			end,
		},
		Enum = enum,
		error = error,
		game = {
			GetService = function(_: any, svc: string): any
				if svc == "ContextActionService" then
					return cas
				elseif svc == "Players" then
					return { LocalPlayer = localPlayer }
				elseif svc == "ReplicatedStorage" then
					return rs
				end
				error(`unexpected service {svc}`, 0)
			end,
		},
		Instance = {
			new = function(class: string): any
				return makeInstance(class)
			end,
		},
		ipairs = ipairs,
		math = math,
		next = next,
		pairs = pairs,
		pcall = pcall,
		rawget = rawget,
		rawset = rawset,
		require = function(spec: string): any
			local m = modules[spec]
			assert(m ~= nil, `unexpected require {spec}`)
			return m
		end,
		select = select,
		setmetatable = setmetatable,
		string = string,
		table = table,
		task = {
			spawn = function(fn: any, ...: any)
				fn(...)
			end,
		},
		tonumber = tonumber,
		tostring = tostring,
		type = type,
		UDim2 = {
			fromScale = function(x: number, y: number)
				return { x = x, y = y }
			end,
		},
		xpcall = xpcall,
	}

	w.loadOfferView = function(): any
		return luau.load(clientSrc("OfferView"), { environment = env, debugName = "OfferView" })()
	end

	return w
end

return t.spec("c0824 OfferView button visibility", function(it)
	it(
		"hides REVIVE and DECLINE buttons at creation, on nil view, in over, and in playing, and shows them only in offer",
		function()
			local w = makeClient()
			local OfferView = w.loadOfferView()
			t.expect(OfferView.start(w.remotesFolder)).toBe(true)

			local reviveBtn = findByName(w.gui, "Revive")
			local declineBtn = findByName(w.gui, "Decline")
			t.expect(reviveBtn ~= nil and declineBtn ~= nil).toBe(true)

			-- At creation (before any ReviveState)
			t.expect(reviveBtn.Visible).toBe(false)
			t.expect(declineBtn.Visible).toBe(false)

			-- Re-render with v == nil via PayStatus and Rank
			w.remotes.PayStatus.OnClientEvent.fire("live", { revives = 1 })
			t.expect(reviveBtn.Visible).toBe(false)
			t.expect(declineBtn.Visible).toBe(false)
			w.remotes.Rank.OnClientEvent.fire(1, 3, nil)
			t.expect(reviveBtn.Visible).toBe(false)
			t.expect(declineBtn.Visible).toBe(false)

			-- phase == "offer" (not held)
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "offer",
				reason = "lives",
				score = 100,
				wave = 2,
				revives = 0,
				secondsLeft = 8,
				held = false,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = false,
			})
			t.expect(reviveBtn.Visible).toBe(true)
			t.expect(declineBtn.Visible).toBe(true)
			t.expect(reviveBtn.Active).toBe(true)
			t.expect(declineBtn.Active).toBe(true)

			-- phase == "offer" (held): both visible, reviveBtn not Active
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "offer",
				reason = "lives",
				score = 100,
				wave = 2,
				revives = 0,
				secondsLeft = 8,
				held = true,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = false,
			})
			t.expect(reviveBtn.Visible).toBe(true)
			t.expect(declineBtn.Visible).toBe(true)
			t.expect(reviveBtn.Active).toBe(false)
			t.expect(declineBtn.Active).toBe(true)

			-- phase == "over": both hidden
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "over",
				reason = "lives",
				score = 100,
				wave = 2,
				revives = 0,
				secondsLeft = 0,
				held = false,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = true,
			})
			t.expect(reviveBtn.Visible).toBe(false)
			t.expect(declineBtn.Visible).toBe(false)

			-- phase == "playing": both hidden
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "playing",
				reason = nil,
				score = 0,
				wave = 1,
				revives = 0,
				secondsLeft = 0,
				held = false,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = false,
			})
			t.expect(reviveBtn.Visible).toBe(false)
			t.expect(declineBtn.Visible).toBe(false)
		end
	)
end)
