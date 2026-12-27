--!strict
-- f0222 AC11: behavioral stub-engine spec for src/client/init.luau and standalone client bootstrap.
-- Verifies: zero load-time side effects, idempotent start(), TestPurchase.start(), Ready:FireServer(),
-- Input remote send-on-change-or-edge (turn, thrust, fire, hyperspace), Snapshot handling with a
-- CockpitSnapshot.isSafe-valid payload, and standalone bootstrap wiring.
local CockpitSnapshot = require("@logic/CockpitSnapshot")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local function signal(): any
	local fns: { (...any) -> () } = {}
	return {
		fns = fns,
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				local ok, err = coroutine.resume(coroutine.create(fn), ...)
				if not ok then
					error(err, 0)
				end
			end
		end,
	}
end

local function makeFolder(name: string, children: { [string]: any }): any
	local f: any = {
		Name = name,
		ClassName = "Folder",
		FindFirstChild = function(_: any, n: string): any
			return children[n]
		end,
		WaitForChild = function(_: any, n: string): any
			return assert(children[n], `{name}:WaitForChild("{n}") missing`)
		end,
	}
	return setmetatable(f, {
		__index = function(_: any, k: string): any
			return children[k]
		end,
	})
end

local function makeClientWorld()
	local dm = place.load()
	local entryNode = dm:GetService("ReplicatedStorage"):FindFirstChild("Games")
	entryNode = entryNode and entryNode:FindFirstChild("asteroids")
	t.expect(entryNode ~= nil and entryNode.ClassName).toBe("ModuleScript")

	local readyFires = 0
	local sentInputs: { any } = {}
	local snapshotSig = signal()
	local renderStepped = signal()
	local testPurchaseStarts = 0
	local inputStarts = 0
	local viewStarts = 0
	local renderedSnapshots: { any } = {}
	local nextIntent = { turn = 0, thrust = false, fire = false, hyperspace = false }
	local currentLook = { yaw = 0, pitch = 0 }

	local remotes = makeFolder("Remotes", {
		Ready = {
			FireServer = function()
				readyFires += 1
			end,
		},
		Input = {
			FireServer = function(_: any, intent: any)
				table.insert(sentInputs, intent)
			end,
		},
		Snapshot = { OnClientEvent = snapshotSig },
	})
	local asteroidsFolder = makeFolder("Asteroids", { Remotes = remotes })
	local rs = makeFolder("ReplicatedStorage", { Asteroids = asteroidsFolder })

	local services: { [string]: any } = {
		ReplicatedStorage = rs,
		RunService = { RenderStepped = renderStepped },
	}

	local function makeNoopHandle(): any
		return setmetatable({}, {
			__index = function()
				return function()
					return nil
				end
			end,
		})
	end

	local function makeNoopModule(): any
		return setmetatable({
			start = function()
				return makeNoopHandle()
			end,
		}, {
			__index = function()
				return function()
					return nil
				end
			end,
		})
	end

	local SELF_PREFIX = "@self/"
	local CLIENT_GAMES_PREFIX = "@game/ReplicatedStorage/Games/asteroids/"
	local LOGIC_PREFIX = "@game/ReplicatedStorage/Asteroids/Logic/"
	local loadedCache: { [any]: any } = {}
	local env: { [string]: any } = {}
	env = {
		game = {
			GetService = function(_: any, name: string): any
				local svc = services[name]
				if svc ~= nil then
					return svc
				end
				return makeNoopModule()
			end,
		},
		os = os,
		math = math,
		table = table,
		string = string,
		type = type,
		tostring = tostring,
		tonumber = tonumber,
		pairs = pairs,
		ipairs = ipairs,
		next = next,
		pcall = pcall,
		error = error,
		assert = assert,
		warn = function() end,
		coroutine = coroutine,
		task = {
			spawn = function(fn: (...any) -> (), ...: any)
				local ok, err = coroutine.resume(coroutine.create(fn), ...)
				if not ok then
					error(err, 0)
				end
			end,
		},
	}

	local function resolve(fromNode: any, spec: string): any
		if
			spec == "@game/ReplicatedStorage/Arcade/TestPurchase"
			or string.match(spec, "/TestPurchase$") ~= nil
		then
			return {
				start = function()
					testPurchaseStarts += 1
				end,
				isOpen = function()
					return false
				end,
			}
		elseif string.match(spec, "/Logic/CockpitSnapshot$") ~= nil then
			return CockpitSnapshot
		end
		if fromNode == entryNode then
			if spec == "@self/Input" or spec == "./Input" or spec == CLIENT_GAMES_PREFIX .. "Input" then
				return {
					start = function()
						inputStarts += 1
					end,
					step = function(_: number)
						return table.clone(nextIntent), currentLook
					end,
				}
			elseif spec == "@self/View" or spec == "./View" or spec == CLIENT_GAMES_PREFIX .. "View" then
				return {
					start = function()
						viewStarts += 1
					end,
					render = function(snap: any, _look: any, _dt: number)
						table.insert(renderedSnapshots, snap)
					end,
				}
			end
			-- Open fallback for future downstream sibling adapters (e.g. f0223 @self/OfferView, ReturnView,
			-- ./OfferView, or @game/ReplicatedStorage/Games/asteroids/OfferView) checked BEFORE loading
			-- so real engine-bound sibling modules are never executed unmocked.
			if
				string.sub(spec, 1, #SELF_PREFIX) == SELF_PREFIX
				or string.sub(spec, 1, 2) == "./"
				or string.sub(spec, 1, #CLIENT_GAMES_PREFIX) == CLIENT_GAMES_PREFIX
			then
				return makeNoopModule()
			end
		end
		-- resolve non-stubbed internal modules (e.g. Remotes, Config, Logic/Outcome, Logic/* with ./Sibling)
		-- using a per-module cloned env so nested relative requires resolve against target, not entryNode.
		local target = place.resolveRequire(fromNode, spec)
		if target ~= nil and target.ClassName == "ModuleScript" then
			if fromNode == entryNode and target.Parent == entryNode then
				return makeNoopModule()
			end
			if loadedCache[target] == nil then
				local modEnv = table.clone(env)
				modEnv.require = function(childSpec: string): any
					return resolve(target, childSpec)
				end
				loadedCache[target] =
					luau.load(target.Source, { debugName = target.Name, environment = modEnv })()
			end
			return loadedCache[target]
		end
		if fromNode == entryNode and string.sub(spec, 1, #LOGIC_PREFIX) == LOGIC_PREFIX then
			return makeNoopModule()
		end
		error(`unexpected require {spec}`)
	end
	env.require = function(spec: string): any
		return resolve(entryNode, spec)
	end

	local src = fs.readFile("src/client/init.luau")
	local entry = luau.load(src, { debugName = "client/init.luau", environment = env })()
	t.expect(readyFires).toBe(0)
	t.expect(testPurchaseStarts).toBe(0)
	t.expect(inputStarts).toBe(0)
	t.expect(viewStarts).toBe(0)
	t.expect(#renderStepped.fns).toBe(0)
	t.expect(#snapshotSig.fns).toBe(0)

	return {
		entry = entry,
		readyFires = function(): number
			return readyFires
		end,
		testPurchaseStarts = function(): number
			return testPurchaseStarts
		end,
		inputStarts = function(): number
			return inputStarts
		end,
		viewStarts = function(): number
			return viewStarts
		end,
		sentInputs = sentInputs,
		snapshotSig = snapshotSig,
		renderStepped = renderStepped,
		renderedSnapshots = renderedSnapshots,
		setIntent = function(intent: { turn: number, thrust: boolean, fire: boolean, hyperspace: boolean })
			nextIntent = intent
		end,
	}
end

return t.spec("f0222 client entry adapter", function(it)
	it("runs nothing at load, starts TestPurchase/Input/View once, and fires Ready once", function()
		local w = makeClientWorld()
		w.entry.start()
		t.expect(w.testPurchaseStarts()).toBe(1)
		t.expect(w.inputStarts()).toBe(1)
		t.expect(w.viewStarts()).toBe(1)
		t.expect(w.readyFires()).toBe(1)
		w.entry.start()
		t.expect(w.testPurchaseStarts()).toBe(1)
		t.expect(w.inputStarts()).toBe(1)
		t.expect(w.viewStarts()).toBe(1)
		t.expect(w.readyFires()).toBe(1)
	end)

	it("sends Input remote only on turn/thrust change or fire/hyperspace edge", function()
		local w = makeClientWorld()
		w.entry.start()
		w.renderStepped.fire(1 / 60)
		w.renderStepped.fire(1 / 60)
		t.expect(#w.sentInputs).toBe(0)

		-- turn change sends once
		w.setIntent({ turn = 1, thrust = false, fire = false, hyperspace = false })
		w.renderStepped.fire(1 / 60)
		w.renderStepped.fire(1 / 60)
		t.expect(#w.sentInputs).toBe(1)
		t.expect(w.sentInputs[1].turn).toBe(1)

		-- thrust change sends once
		w.setIntent({ turn = 1, thrust = true, fire = false, hyperspace = false })
		w.renderStepped.fire(1 / 60)
		w.renderStepped.fire(1 / 60)
		t.expect(#w.sentInputs).toBe(2)
		t.expect(w.sentInputs[2].thrust).toBe(true)

		-- fire edge sends even though turn/thrust unchanged
		w.setIntent({ turn = 1, thrust = true, fire = true, hyperspace = false })
		w.renderStepped.fire(1 / 60)
		t.expect(#w.sentInputs).toBe(3)
		t.expect(w.sentInputs[3].fire).toBe(true)

		-- hyperspace edge sends even though turn/thrust unchanged
		w.setIntent({ turn = 1, thrust = true, fire = false, hyperspace = true })
		w.renderStepped.fire(1 / 60)
		t.expect(#w.sentInputs).toBe(4)
		t.expect(w.sentInputs[4].hyperspace).toBe(true)
	end)

	it("forwards a CockpitSnapshot.isSafe-valid Snapshot to View.render", function()
		local w = makeClientWorld()
		w.entry.start()
		local snap: CockpitSnapshot.Snapshot = {
			seq = 1,
			mode = "solo",
			you = 1,
			phase = "playing",
			wave = 1,
			fieldW = 1024,
			fieldH = 768,
			ships = {
				{
					slot = 1,
					x = 512,
					y = 384,
					vx = 0,
					vy = 0,
					heading = 64,
					state = "alive",
					protect = 0,
					lives = 3,
					score = 0,
					phase = "playing",
				},
			},
			rocks = {
				{ id = 1, size = "large", x = 100, y = 100, vx = 1, vy = 0 },
			},
			saucer = nil,
			shots = {},
			saucerShots = {},
			events = {},
		}
		t.expect(CockpitSnapshot.isSafe(snap)).toBe(true)
		w.snapshotSig.fire(snap)
		w.renderStepped.fire(1 / 60)
		t.expect(#w.renderedSnapshots >= 1).toBe(true)
		t.expect(w.renderedSnapshots[#w.renderedSnapshots].seq).toBe(1)
	end)

	it("standalone client bootstrap boots start()", function()
		t.expect(fs.isFile("src/bootstrap/client/Main.client.luau")).toBe(true)
		local started = 0
		local env: { [string]: any } = {
			os = os,
			math = math,
			table = table,
			string = string,
			type = type,
			pcall = pcall,
			error = error,
			assert = assert,
			require = function(_: string): any
				return {
					start = function()
						started += 1
					end,
				}
			end,
		}
		local src = fs.readFile("src/bootstrap/client/Main.client.luau")
		luau.load(src, { debugName = "bootstrap/client/Main.client.luau", environment = env })()
		t.expect(started).toBe(1)
	end)
end)
