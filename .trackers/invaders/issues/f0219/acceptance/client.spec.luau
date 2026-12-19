--!strict
-- f0219 AC3 (client): OfferView and ReturnView executed from their real source on a stub client engine.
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

-- Supports both post-f0550 shared-place layout (ReplicatedStorage.Games.invaders) and standalone scaffold
-- (StarterPlayer.StarterPlayerScripts.Client).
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

local function makeInstance(w: any, class: string, name: string?): any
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
			if tbl.isRemoteRoot and w.inSpawn == 0 then
				error(`remote WaitForChild({target}) called outside task.spawn`, 0)
			end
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

local function collectText(root: any): string
	local parts = {}
	local function walk(node: any)
		if type(node.Text) == "string" and node.Text ~= "" then
			table.insert(parts, node.Text)
		end
		if node.children then
			for _, c in node.children do
				walk(c)
			end
		end
	end
	walk(root)
	return table.concat(parts, "\n")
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
		open = false,
		testStarts = 0,
		spawned = 0,
		inSpawn = 0,
		bound = {} :: { any },
		sent = {} :: { { remote: string, args: { any } } },
		enum = enum,
	}
	local rs = makeInstance(w, "ReplicatedStorage", "ReplicatedStorage")
	rs.isRemoteRoot = true
	local inv = makeInstance(w, "Folder", "Invaders")
	inv.isRemoteRoot = true
	inv.Parent = rs
	local rem = makeInstance(w, "Folder", "Remotes")
	rem.isRemoteRoot = true
	rem.Parent = inv
	local remotes: { [string]: any } = {}
	for _, name in { "Revive", "ReviveState", "PayStatus", "Rank", "ToPortal", "PortalStatus" } do
		local r = makeInstance(w, "RemoteEvent", name)
		r.OnClientEvent = signal()
		r.FireServer = function(_: any, ...: any)
			table.insert(w.sent, { remote = name, args = { ... } })
		end
		r.Parent = rem
		remotes[name] = r
	end
	w.remotes = remotes
	w.remotesFolder = rem

	local playerGui = makeInstance(w, "PlayerGui", "PlayerGui")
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
		BindActionAtPriority = function(
			_: any,
			action: string,
			fn: any,
			_: boolean,
			priority: number,
			...: any
		)
			local codes = {}
			for _, c in { ... } do
				table.insert(codes, c.Name)
			end
			table.insert(w.bound, { action = action, fn = fn, priority = priority, codes = codes })
		end,
		UnbindAction = function(_: any, action: string)
			for i = #w.bound, 1, -1 do
				if w.bound[i].action == action then
					table.remove(w.bound, i)
				end
			end
		end,
	}

	local testPurchase = {
		PRIORITY = 3000,
		start = function()
			w.testStarts += 1
		end,
		isOpen = function(): boolean
			return w.open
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
				return makeInstance(w, class)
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
				w.spawned += 1
				w.inSpawn += 1
				local ok, err = pcall(fn, ...)
				w.inSpawn -= 1
				if not ok then
					error(err, 0)
				end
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

	w.loadClient = function(name: string): any
		return luau.load(clientSrc(name), { environment = env, debugName = name })()
	end

	w.findBind = function(keyName: string, priority: number): any
		for _, b in w.bound do
			if b.priority == priority and table.find(b.codes, keyName) then
				return b
			end
		end
		return nil
	end

	w.fireKey = function(keyName: string, priority: number, state: string): any
		local b = w.findBind(keyName, priority)
		assert(b ~= nil, `no binding for {keyName} at priority {priority}`)
		return b.fn(b.action, enum.UserInputState[state], { KeyCode = enum.KeyCode[keyName] })
	end

	return w
end

return t.spec("f0219 client adapters", function(it)
	it(
		"OfferView and ReturnView boot idempotently, wait inside task.spawn, toggle Enabled, and render exact labels",
		function()
			local w = makeClient()
			local OfferView = w.loadClient("OfferView")
			local ReturnView = w.loadClient("ReturnView")
			-- default ReplicatedStorage.Invaders.Remotes resolution and idempotency
			t.expect(OfferView.start()).toBe(true)
			t.expect(OfferView.start()).toBe(false)
			t.expect(ReturnView.start()).toBe(true)
			t.expect(ReturnView.start()).toBe(false)
			t.expect(w.testStarts).toBe(1)
			t.expect(w.spawned >= 2).toBe(true)

			local offerGui = findByName(w.gui, "InvadersOffer")
			local returnGui = findByName(w.gui, "InvadersReturn")
			t.expect(offerGui ~= nil and returnGui ~= nil).toBe(true)

			-- playing: both overlays hidden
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
			t.expect(offerGui.Enabled).toBe(false)
			t.expect(returnGui.Enabled).toBe(false)

			-- offer: offer visible, return hidden, dynamic price/status
			w.remotes.PayStatus.OnClientEvent.fire("live", { revives = 2 })
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "offer",
				reason = "invasion",
				score = 1230,
				wave = 4,
				revives = 1,
				secondsLeft = 8,
				held = false,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = false,
			})
			t.expect(offerGui.Enabled).toBe(true)
			t.expect(returnGui.Enabled).toBe(false)
			local offerText = collectText(offerGui)
			t.expect(string.find(offerText, "USE 1 HELD REVIVE %(2 HELD%)", 1, false) ~= nil).toBe(true)
			t.expect(string.find(offerText, "8", 1, true) ~= nil).toBe(true)

			-- clearing held revives shows injected "9 R$" (never hardcoded "1 R$")
			w.remotes.PayStatus.OnClientEvent.fire("live", { revives = 0 })
			local liveText = collectText(offerGui)
			t.expect(string.find(liveText, "9 R$", 1, true) ~= nil).toBe(true)
			t.expect(string.find(liveText, "1 R$", 1, true) == nil).toBe(true)

			-- over: both overlays visible, exact summary labels, stale rank ignored
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "over",
				reason = "lives",
				score = 1230,
				wave = 4,
				revives = 1,
				secondsLeft = 0,
				held = false,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = true,
			})
			t.expect(offerGui.Enabled).toBe(true)
			t.expect(returnGui.Enabled).toBe(true)
			w.remotes.Rank.OnClientEvent.fire(99, 1, nil)
			t.expect(string.find(collectText(offerGui), "RANKING...", 1, true) ~= nil).toBe(true)
			w.remotes.Rank.OnClientEvent.fire(1, 5, nil)
			local overText = collectText(offerGui)
			t.expect(string.find(overText, "SCORE 1230", 1, true) ~= nil).toBe(true)
			t.expect(string.find(overText, "WAVE 4", 1, true) ~= nil).toBe(true)
			t.expect(string.find(overText, "REVIVES 1", 1, true) ~= nil).toBe(true)
			t.expect(string.find(overText, "RANK #5", 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"OfferView and ReturnView handle touch buttons, key priorities, Begin-only, and TestPurchase gating",
		function()
			local w = makeClient()
			local OfferView = w.loadClient("OfferView")
			local ReturnView = w.loadClient("ReturnView")
			OfferView.start(w.remotesFolder)
			ReturnView.start(w.remotesFolder)

			-- supports both single-action and split-action OfferView bindings
			t.expect(RunEnd.RETURN_PRIORITY < RunEnd.OFFER_PRIORITY).toBe(true)
			t.expect(RunEnd.OFFER_PRIORITY < 3000).toBe(true)
			for _, k in { "Return", "KeypadEnter", "ButtonA" } do
				t.expect(w.findBind(k, RunEnd.RETURN_PRIORITY) ~= nil).toBe(true)
				t.expect(w.findBind(k, RunEnd.OFFER_PRIORITY) ~= nil).toBe(true)
			end
			for _, k in { "Backspace", "ButtonB" } do
				t.expect(w.findBind(k, RunEnd.OFFER_PRIORITY) ~= nil).toBe(true)
			end

			local reviveBtn = findByName(w.gui, "Revive")
			local declineBtn = findByName(w.gui, "Decline")
			local returnBtn = findByName(w.gui, "ReturnToPortal")
			t.expect(reviveBtn ~= nil and declineBtn ~= nil and returnBtn ~= nil).toBe(true)

			-- Offer active: keys and touch buttons gated on Begin and not TestPurchase.isOpen()
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "offer",
				reason = "lives",
				score = 10,
				wave = 1,
				revives = 0,
				secondsLeft = 10,
				held = false,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = false,
			})
			t.expect(w.fireKey("Return", RunEnd.OFFER_PRIORITY, "End")).toBe(w.enum.ContextActionResult.Pass)
			w.open = true
			t.expect(w.fireKey("Return", RunEnd.OFFER_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Pass)
			reviveBtn.Activated.fire()
			declineBtn.Activated.fire()
			t.expect(#w.sent).toBe(0)
			w.open = false
			t.expect(w.fireKey("Return", RunEnd.OFFER_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Sink)
			t.expect(w.sent[1].remote).toBe("Revive")
			t.expect(w.sent[1].args).toEqual({ "ask" })
			t.expect(w.fireKey("ButtonB", RunEnd.OFFER_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Sink)
			t.expect(w.sent[2].args).toEqual({ "decline" })
			reviveBtn.Activated.fire()
			t.expect(w.sent[3].remote).toBe("Revive")
			t.expect(w.sent[3].args).toEqual({ "ask" })
			declineBtn.Activated.fire()
			t.expect(w.sent[4].remote).toBe("Revive")
			t.expect(w.sent[4].args).toEqual({ "decline" })

			-- ReturnView: Active/keys gated on ready() and not TestPurchase.isOpen()
			w.remotes.PortalStatus.OnClientEvent.fire("idle", true)
			w.remotes.ReviveState.OnClientEvent.fire({
				phase = "over",
				reason = "lives",
				score = 10,
				wave = 1,
				revives = 0,
				secondsLeft = 0,
				held = false,
				waitingReceipt = false,
				price = "9 R$",
				canReturn = true,
			})
			t.expect(returnBtn.Active).toBe(true)
			w.open = true
			t.expect(w.fireKey("ButtonA", RunEnd.RETURN_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Pass)
			returnBtn.Activated.fire()
			t.expect(#w.sent).toBe(4)
			w.open = false
			t.expect(w.fireKey("ButtonA", RunEnd.RETURN_PRIORITY, "End"))
				.toBe(w.enum.ContextActionResult.Pass)
			w.remotes.PortalStatus.OnClientEvent.fire("going", true)
			t.expect(returnBtn.Active).toBe(false)
			t.expect(w.fireKey("Return", RunEnd.RETURN_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Pass)
			returnBtn.Activated.fire()
			w.remotes.PortalStatus.OnClientEvent.fire("cooling", true)
			t.expect(returnBtn.Active).toBe(false)
			t.expect(w.fireKey("Return", RunEnd.RETURN_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Pass)
			w.remotes.PortalStatus.OnClientEvent.fire("idle", false)
			t.expect(returnBtn.Active).toBe(false)
			t.expect(w.fireKey("Return", RunEnd.RETURN_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Pass)
			t.expect(#w.sent).toBe(4)
			w.remotes.PortalStatus.OnClientEvent.fire("idle", true)
			t.expect(returnBtn.Active).toBe(true)
			t.expect(w.fireKey("Return", RunEnd.RETURN_PRIORITY, "Begin"))
				.toBe(w.enum.ContextActionResult.Sink)
			t.expect(w.sent[5].remote).toBe("ToPortal")
			returnBtn.Activated.fire()
			t.expect(w.sent[6].remote).toBe("ToPortal")
		end
	)
end)
