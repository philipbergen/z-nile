--!strict
-- f0568 AC3: Pickman's client entry module (pickman/src/client/init.luau) runs nothing at load, boots all 11 client
-- adapters once in Pickman's exact order when start() is called, connects Snapshot and fires Ready on
-- ReplicatedStorage.Pickman.Remotes, and is idempotent on a second start() call. Client adapters that touch remotes
-- (Controls, FlowView, OfferView, Sticks) also read ReplicatedStorage.Pickman.Remotes.
local Maze = require("@logic/Maze")
local Session = require("@logic/Session")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local rng = require("@tests/lib/rng")
local t = require("@tests/lib/t")

local function signal(): any
	local fns: { (...any) -> () } = {}
	return {
		fns = fns,
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(_: any, ...: any)
			for _, fn in table.clone(fns) do
				fn(...)
			end
		end,
	}
end

local function makeClientWorld()
	local gamePlace = place.load()
	local entryNode = gamePlace:GetService("ReplicatedStorage"):FindFirstChild("Games")
	entryNode = entryNode and entryNode:FindFirstChild("pickman")
	t.expect(entryNode ~= nil and entryNode.ClassName).toBe("ModuleScript")

	local waitCalls: { string } = {}
	local readyFires = 0
	local snapshotSig = signal()
	local remotesFolder = {
		WaitForChild = function(_: any, name: string): any
			table.insert(waitCalls, `Remotes.{name}`)
			if name == "Snapshot" then
				return { OnClientEvent = snapshotSig }
			elseif name == "Ready" then
				return {
					FireServer = function()
						readyFires += 1
					end,
				}
			end
			return { OnClientEvent = signal(), FireServer = function() end }
		end,
	}
	local pickmanFolder = {
		WaitForChild = function(_: any, name: string): any
			table.insert(waitCalls, `Pickman.{name}`)
			if name == "Remotes" then
				return remotesFolder
			end
			return {
				WaitForChild = function()
					return {}
				end,
			}
		end,
	}
	local rs = {
		WaitForChild = function(_: any, name: string): any
			table.insert(waitCalls, `RS.{name}`)
			if name == "Pickman" then
				return pickmanFolder
			end
			return {
				WaitForChild = function()
					return {}
				end,
			}
		end,
	}

	local order: { string } = {}
	local calls: { [string]: number } = {}
	local function record(name: string)
		calls[name] = (calls[name] or 0) + 1
		table.insert(order, name)
	end

	local builtWalls = {
		Destroy = function() end,
	}
	local stubs: { [string]: any } = {
		Pads = {
			start = function()
				record("Pads.start")
			end,
			stick = function()
				return nil, nil, nil
			end,
		},
		Camera = {
			pad = function()
				record("Camera.pad")
			end,
			start = function()
				record("Camera.start")
			end,
			pose = function()
				return nil
			end,
			eye = function(): number?
				return nil
			end,
			arrows = function() end,
			aim = function()
				return "E"
			end,
			snap = function() end,
			lookBy = function() end,
			holdMouse = function() end,
			push = function()
				record("Camera.push")
			end,
			hopped = function() end,
			hopTicks = function() end,
			ready = function() end,
			boosted = function() end,
			setCursor = function()
				record("Camera.setCursor")
			end,
		},
		GhostView = {
			start = function()
				record("GhostView.start")
			end,
			push = function()
				record("GhostView.push")
			end,
		},
		DangerHud = {
			start = function()
				record("DangerHud.start")
			end,
			push = function()
				record("DangerHud.push")
			end,
			wallState = function()
				record("DangerHud.wallState")
			end,
		},
		Controls = {
			keys = function()
				record("Controls.keys")
			end,
			start = function()
				record("Controls.start")
			end,
		},
		PelletView = {
			start = function()
				record("PelletView.start")
			end,
			build = function()
				record("PelletView.build")
				return {}
			end,
			show = function()
				record("PelletView.show")
			end,
		},
		Sticks = {
			start = function()
				record("Sticks.start")
			end,
		},
		HudView = {
			start = function()
				record("HudView.start")
			end,
			snapRect = function()
				return nil
			end,
			buttons = function()
				return nil
			end,
			show = function()
				record("HudView.show")
			end,
			shots = function() end,
			boost = function() end,
			pick = function() end,
		},
		FlowView = {
			start = function()
				record("FlowView.start")
			end,
			trip = function()
				return "idle"
			end,
			show = function()
				record("FlowView.show")
			end,
		},
		OfferView = {
			start = function()
				record("OfferView.start")
			end,
			show = function()
				record("OfferView.show")
			end,
		},
		RevivesView = {
			start = function()
				record("RevivesView.start")
			end,
			show = function()
				record("RevivesView.show")
			end,
		},
		BlastView = {
			push = function()
				record("BlastView.push")
			end,
		},
		MazeView = {
			build = function()
				record("MazeView.build")
				return builtWalls
			end,
			rewall = function()
				record("MazeView.rewall")
			end,
			flash = function()
				record("MazeView.flash")
			end,
			edible = function()
				record("MazeView.edible")
			end,
		},
	}

	local function standInAdapter(name: string): any
		return setmetatable({}, {
			__index = function(_: any, key: string): any
				return function()
					record(`{name}.{key}`)
				end
			end,
		})
	end

	local function standInService(): any
		return setmetatable({}, {
			__index = function(): any
				return function() end
			end,
		})
	end

	local getServiceCalls = 0
	local printed: { string } = {}
	local loadedMods: { [string]: any } = {}
	local env: { [string]: any } = {}
	local function resolveClient(fromNode: any, spec: string): any
		if fromNode == entryNode then
			local selfName = string.match(spec, "^@self/([%w_]+)$") or string.match(spec, "^%./([%w_]+)$")
			if selfName then
				return stubs[selfName] or standInAdapter(selfName)
			end
		end
		local logicName = string.match(spec, "^@game/ReplicatedStorage/Pickman/Logic/([%w_]+)$")
		if logicName then
			return (require :: any)(`@logic/{logicName}`)
		end
		local arcadeShared = string.match(spec, "^@game/ReplicatedStorage/Arcade/(.+)$")
		if arcadeShared then
			local ok, mod = pcall(require :: any, `@arcade/{arcadeShared}`)
			if ok then
				return mod
			end
		end
		local target = place.resolveRequire(fromNode, spec)
		if target then
			local k = target:GetFullName()
			if loadedMods[k] == nil then
				local modEnv = table.clone(env)
				modEnv.require = function(childSpec: string): any
					return resolveClient(target, childSpec)
				end
				loadedMods[k] = luau.load(target.Source, { debugName = k, environment = modEnv })()
			end
			return loadedMods[k]
		end
		error(`unexpected require in client entry: {spec}`, 0)
	end
	env.game = {
		GetService = function(_: any, name: string): any
			getServiceCalls += 1
			if name == "ReplicatedStorage" then
				return rs
			end
			return standInService()
		end,
	}
	env.print = function(...: any)
		local parts = {}
		for i = 1, select("#", ...) do
			table.insert(parts, tostring(select(i, ...)))
		end
		table.insert(printed, table.concat(parts, " "))
	end
	env.require = function(spec: string): any
		return resolveClient(entryNode, spec)
	end

	return {
		load = function()
			return luau.load(entryNode.Source, { debugName = "client.init", environment = env })()
		end,
		snapshotSig = snapshotSig,
		order = order,
		calls = calls,
		waitCalls = waitCalls,
		printed = printed,
		readyFires = function(): number
			return readyFires
		end,
		getServiceCalls = function(): number
			return getServiceCalls
		end,
	}
end

return t.spec("f0568 client entry module", function(it)
	it("requiring pickman/src/client/init.luau runs nothing at load", function()
		t.expect(fs.isFile("src/client/init.luau")).toBe(true)
		local w = makeClientWorld()
		local mod = w.load()
		t.expect(type(mod) == "table" and type(mod.start) == "function").toBe(true)
		t.expect(w.getServiceCalls()).toBe(0)
		t.expect(#w.waitCalls).toBe(0)
		t.expect(#w.snapshotSig.fns).toBe(0)
		t.expect(#w.order).toBe(0)
		t.expect(w.readyFires()).toBe(0)
		t.expect(#w.printed).toBe(0)
	end)

	it(
		"start() connects Pickman.Remotes.Snapshot, boots all 11 adapters in order (OfferView after FlowView), fires Ready once, and handles frames",
		function()
			local w = makeClientWorld()
			local mod = w.load()
			mod.start()
			local idxPickman = table.find(w.waitCalls, "RS.Pickman")
			local idxRemotes = table.find(w.waitCalls, "Pickman.Remotes")
			local idxSnapshot = table.find(w.waitCalls, "Remotes.Snapshot")
			local idxReady = table.find(w.waitCalls, "Remotes.Ready")
			t.expect(idxPickman ~= nil and idxRemotes ~= nil and idxSnapshot ~= nil and idxReady ~= nil)
				.toBe(true)
			t.expect((idxPickman :: number) < (idxRemotes :: number)).toBe(true)
			t.expect((idxRemotes :: number) < (idxSnapshot :: number)).toBe(true)
			t.expect((idxRemotes :: number) < (idxReady :: number)).toBe(true)
			t.expect(table.find(w.waitCalls, "RS.Remotes")).toBe(nil)
			t.expect(table.find(w.waitCalls, "RS.Shared")).toBe(nil)
			t.expect(#w.snapshotSig.fns).toBe(1)
			t.expect(w.readyFires()).toBe(1)
			t.expect(w.printed).toEqual({ "[pickman] client started" })

			-- Boot order of the 11 Pickman adapters (every one started once, in order, OfferView after FlowView)
			local expectedStarts = {
				"Pads.start",
				"Camera.start",
				"GhostView.start",
				"DangerHud.start",
				"Controls.start",
				"PelletView.start",
				"Sticks.start",
				"HudView.start",
				"FlowView.start",
				"OfferView.start",
				"RevivesView.start",
			}
			local lastIdx = 0
			for _, name in expectedStarts do
				t.expect(w.calls[name]).toBe(1)
				local idx = table.find(w.order, name)
				t.expect(idx ~= nil and (idx :: number) > lastIdx).toBe(true)
				lastIdx = idx :: number
			end

			-- Snapshot frame drives views
			local s = Session.new(Maze.layout(Maze.DEFAULT), rng.session(1), Session.GAME_CONFIG)
			Session.join(s, "1")
			local frame = Session.frame(s, "1")
			w.snapshotSig:fire(frame)
			t.expect(w.calls["MazeView.build"]).toBe(1)
			t.expect(w.calls["PelletView.build"]).toBe(1)
			t.expect(w.calls["Camera.push"]).toBe(1)
			t.expect(w.calls["FlowView.show"]).toBe(1)
			t.expect(w.calls["OfferView.show"]).toBe(1)
			t.expect(w.calls["RevivesView.show"]).toBe(1)
			t.expect(w.calls["PelletView.show"]).toBe(1)

			-- Second start() call is a no-op
			mod.start()
			t.expect(#w.snapshotSig.fns).toBe(1)
			t.expect(w.readyFires()).toBe(1)
			t.expect(w.calls["Pads.start"]).toBe(1)
			t.expect(#w.printed).toBe(1)
		end
	)
end)
