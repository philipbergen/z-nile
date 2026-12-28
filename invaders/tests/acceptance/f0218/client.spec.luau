--!strict
-- f0218 AC7: Client modules (src/client/init.luau, Input.luau, View.luau) plus real Config.luau and
-- Remotes.luau executed from their built source on a stub Roblox engine. Verifies load silence, idempotence,
-- TestPurchase.start(), async remote waits in task.spawn, ContextActionService priority < 3000 (dispatched by
-- registered KeyCode), keyboard + gamepad (Thumbstick1 held, D-pad, A/R2, controller switch reset) + touch
-- via Touch.track over UserInputService (all 3 buttons by name), TestPurchase.isOpen() press drop & release
-- clear, RenderStepped Input send throttling, pooled zero-allocation rendering (aliens, bunkers, cannon,
-- flyers, FlyOff motion/fade), CurrentCamera, HUD (score/lives/wave), radar dots, touch overlay, and
-- MarchBeat PlaybackSpeed (viewer vs opponent). Open fallback uses #prefix for future f0219 siblings/Logic.
local BeatCue = require("@logic/BeatCue")
local CannonInput = require("@logic/CannonInput")
local CannonSnapshot = require("@logic/CannonSnapshot")
local Classic = require("@logic/Classic")
local FieldRadar = require("@logic/FieldRadar")
local Pad = require("@arcade/Logic/Pad")
local Touch = require("@arcade/Logic/Touch")
local TwoPlayer = require("@logic/TwoPlayer")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()

local function clientSrc(name: string): string
	local rs = (built :: any):GetService("ReplicatedStorage")
	local games = rs and rs:FindFirstChild("Games")
	local inv = games and games:FindFirstChild("invaders")
	local node = if name == "init" then inv else (inv and inv:FindFirstChild(name))
	assert(
		node ~= nil and node.ClassName == "ModuleScript",
		`missing ReplicatedStorage.Games.invaders.{name}`
	)
	return node.Source
end

local function sharedSrc(name: string): string
	local rs = (built :: any):GetService("ReplicatedStorage")
	local inv = rs and rs:FindFirstChild("Invaders")
	local node = inv and inv:FindFirstChild(name)
	assert(node ~= nil and node.ClassName == "ModuleScript", `missing ReplicatedStorage.Invaders.{name}`)
	return node.Source
end

type Signal = { Connect: (any, (...any) -> ()) -> (), fire: (any, ...any) -> () }
local function signal(): Signal
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
		end,
		fire = function(_: any, ...: any)
			for _, fn in table.clone(fns) do
				fn(...)
			end
		end,
	}
end

local function makeNoopModule(): any
	return setmetatable({}, {
		__index = function()
			return function()
				return false
			end
		end,
	})
end

local function descendants(root: any): { any }
	local out: { any } = {}
	local function walk(node: any)
		for _, c in node.children or {} do
			table.insert(out, c)
			walk(c)
		end
	end
	walk(root)
	return out
end

local function makeStubEnv(): any
	local bindings: { [string]: { priority: number, fn: (...any) -> any, inputs: { any } } } = {}
	local instanceCount = 0
	local testPurchaseOpen = false
	local testPurchaseStarts = 0
	local firedReady = 0
	local firedInputs: { any } = {}
	local spawned = 0
	local focusLost = signal()
	local inputBegan = signal()
	local inputChanged = signal()
	local inputEnded = signal()
	local renderStepped = signal()
	local snapEvent = signal()

	local function makeObj(class: string): any
		instanceCount += 1
		local obj: any = {
			ClassName = class,
			Name = class,
			children = {},
			Parent = nil,
			Size = nil,
			Position = nil,
			CFrame = nil,
			Color = nil,
			Transparency = 0,
			Visible = true,
			Enabled = true,
			Text = "",
			Anchored = true,
			CanCollide = false,
			FieldOfView = 70,
			PlaybackSpeed = 1,
			Volume = 0.5,
			Looped = false,
			SoundId = "",
			Activated = signal(),
			InputBegan = signal(),
			InputEnded = signal(),
			Play = function(self: any)
				self.played = (self.played or 0) + 1
			end,
			Stop = function() end,
			Destroy = function() end,
			FindFirstChild = function(self: any, n: string): any
				for _, c in self.children do
					if c.Name == n then
						return c
					end
				end
				return nil
			end,
			GetDescendants = function(self: any): { any }
				return descendants(self)
			end,
		}
		return setmetatable(obj, {
			__newindex = function(self: any, k: string, v: any)
				if k == "Parent" and v ~= nil and v.children ~= nil then
					table.insert(v.children, self)
				end
				rawset(self, k, v)
			end,
		})
	end

	local playerGui = makeObj("PlayerGui")
	local workspaceObj = makeObj("Workspace")
	workspaceObj.CurrentCamera = makeObj("Camera")
	workspaceObj.CurrentCamera.ViewportSize = { X = 844, Y = 390 }
	local soundService = makeObj("SoundService")

	local remotesMap: { [string]: any } = {
		Ready = {
			FireServer = function()
				firedReady += 1
			end,
		},
		Input = {
			FireServer = function(_: any, payload: any)
				table.insert(firedInputs, payload)
			end,
		},
		Snapshot = {
			OnClientEvent = snapEvent,
		},
	}
	local remotesFolder = {
		WaitForChild = function(_: any, n: string): any
			return remotesMap[n]
		end,
	}
	local invFolder = {
		WaitForChild = function(_: any, n: string): any
			assert(n == "Remotes", `unexpected Invaders child {n}`)
			return remotesFolder
		end,
	}

	local services: { [string]: any } = {
		Players = {
			LocalPlayer = {
				WaitForChild = function(_: any, n: string): any
					assert(n == "PlayerGui", `unexpected player child {n}`)
					return playerGui
				end,
			},
		},
		ReplicatedStorage = {
			WaitForChild = function(_: any, n: string): any
				assert(n == "Invaders", `unexpected RS child {n}`)
				return invFolder
			end,
		},
		ContextActionService = {
			BindActionAtPriority = function(
				_: any,
				name: string,
				fn: (...any) -> any,
				_touch: boolean,
				priority: number,
				...
			)
				bindings[name] = { priority = priority, fn = fn, inputs = { ... } }
			end,
		},
		UserInputService = {
			TouchEnabled = true,
			WindowFocusReleased = focusLost,
			InputChanged = inputChanged,
			InputBegan = inputBegan,
			InputEnded = inputEnded,
		},
		RunService = {
			RenderStepped = renderStepped,
		},
		GuiService = {
			GetGuiInset = function()
				return { X = 0, Y = 0 }, { X = 0, Y = 0 }
			end,
			GetInsetArea = function()
				return { Min = { X = 0, Y = 0 }, Max = { X = 844, Y = 390 } }
			end,
		},
		SoundService = soundService,
	}

	local keyCache: { [string]: any } = {}
	local keyCodes = setmetatable({}, {
		__index = function(_, k: string)
			if keyCache[k] == nil then
				keyCache[k] = { Name = k }
			end
			return keyCache[k]
		end,
	})
	local function enumGroup(preset: { [string]: any }?): any
		local g: { [string]: any } = preset or {}
		return setmetatable(g, {
			__index = function(_, k: string)
				if rawget(g, k) == nil then
					rawset(g, k, { Name = k })
				end
				return rawget(g, k)
			end,
		})
	end
	local fakeEnum = setmetatable({
		KeyCode = keyCodes,
		UserInputState = { Begin = "Begin", End = "End", Change = "Change" },
		UserInputType = {
			Keyboard = { Name = "Keyboard" },
			Gamepad1 = { Name = "Gamepad1" },
			Gamepad2 = { Name = "Gamepad2" },
			Touch = { Name = "Touch" },
		},
		ContextActionResult = { Sink = "Sink", Pass = "Pass" },
		Font = enumGroup({ GothamBold = "GothamBold" }),
		PartType = enumGroup({ Block = "Block", Ball = "Ball", Cylinder = "Cylinder" }),
		ScreenInsets = enumGroup({ None = "None" }),
		Material = enumGroup(),
		TextXAlignment = enumGroup(),
	}, {
		__index = function()
			return enumGroup()
		end,
	})

	local fakeGame = {
		GetService = function(_: any, n: string): any
			return services[n] or makeNoopModule()
		end,
	}

	local fakeCFrame = {
		new = function(x: number, y: number, z: number)
			return { Position = { X = x, Y = y, Z = z } }
		end,
		lookAt = function(pos: any, target: any)
			return { Position = pos, Target = target }
		end,
	}
	local fakeVector3 = {
		new = function(x: number, y: number, z: number)
			return { X = x, Y = y, Z = z }
		end,
	}
	local fakeUDim2 = {
		fromScale = function(x: number, y: number)
			return { xs = x, ys = y, X = { Scale = x, Offset = 0 }, Y = { Scale = y, Offset = 0 } }
		end,
		fromOffset = function(x: number, y: number)
			return { xo = x, yo = y, X = { Scale = 0, Offset = x }, Y = { Scale = 0, Offset = y } }
		end,
		new = function(xs: number, xo: number, ys: number, yo: number)
			return {
				xs = xs,
				xo = xo,
				ys = ys,
				yo = yo,
				X = { Scale = xs, Offset = xo },
				Y = { Scale = ys, Offset = yo },
			}
		end,
	}
	local fakeColor3 = {
		fromRGB = function(r: number, g: number, b: number)
			return { r = r, g = g, b = b }
		end,
	}

	local env: { [string]: any } = {
		game = fakeGame,
		workspace = workspaceObj,
		Enum = fakeEnum,
		Instance = { new = makeObj },
		CFrame = fakeCFrame,
		Vector3 = fakeVector3,
		UDim2 = fakeUDim2,
		UDim = {
			new = function(s: number, o: number)
				return { s = s, o = o }
			end,
		},
		Color3 = fakeColor3,
		task = {
			spawn = function(fn: () -> ())
				spawned += 1
				fn()
			end,
		},
		math = math,
		table = table,
		string = string,
		tostring = tostring,
		type = type,
		pcall = pcall,
		assert = assert,
		error = error,
		warn = function() end,
	}

	local mods: { [string]: any } = {
		["@game/ReplicatedStorage/Invaders/Logic/BeatCue"] = BeatCue,
		["@game/ReplicatedStorage/Invaders/Logic/CannonInput"] = CannonInput,
		["@game/ReplicatedStorage/Invaders/Logic/CannonSnapshot"] = CannonSnapshot,
		["@game/ReplicatedStorage/Invaders/Logic/FieldRadar"] = FieldRadar,
		["./Logic/FieldRadar"] = FieldRadar,
		["@game/ReplicatedStorage/Arcade/Logic/Pad"] = Pad,
		["@game/ReplicatedStorage/Arcade/Logic/Touch"] = Touch,
		["@game/ReplicatedStorage/Arcade/TestPurchase"] = {
			PRIORITY = 3000,
			start = function()
				testPurchaseStarts += 1
				return true
			end,
			isOpen = function()
				return testPurchaseOpen
			end,
		},
	}

	local SELF_PREFIX = "@self/"
	local LOGIC_PREFIX = "@game/ReplicatedStorage/Invaders/Logic/"
	env.require = function(spec: string): any
		local m = mods[spec]
		if m ~= nil then
			return m
		end
		if
			string.sub(spec, 1, #SELF_PREFIX) == SELF_PREFIX
			or string.sub(spec, 1, #LOGIC_PREFIX) == LOGIC_PREFIX
		then
			return makeNoopModule()
		end
		error(`unexpected require {spec}`)
	end

	mods["@game/ReplicatedStorage/Invaders/Config"] =
		luau.load(sharedSrc("Config"), { debugName = "Config", environment = env })()
	mods["@game/ReplicatedStorage/Invaders/RemoteNames"] =
		luau.load(sharedSrc("RemoteNames"), { debugName = "Remotes", environment = env })()

	local function fireAction(keyName: string, state: string, inputTypeName: string?): any
		local matched = 0
		local lastRes: any = nil
		local inputType = (fakeEnum.UserInputType :: any)[inputTypeName or "Keyboard"]
		for name, b in bindings do
			for _, inp in b.inputs do
				if inp.Name == keyName then
					matched += 1
					lastRes = b.fn(name, state, { KeyCode = keyCodes[keyName], UserInputType = inputType })
				end
			end
		end
		assert(matched > 0, `no ContextActionService binding registered for KeyCode.{keyName}`)
		return lastRes
	end

	return {
		env = env,
		mods = mods,
		bindings = bindings,
		playerGui = playerGui,
		soundService = soundService,
		workspaceObj = workspaceObj,
		snapEvent = snapEvent,
		renderStepped = renderStepped,
		focusLost = focusLost,
		inputBegan = inputBegan,
		inputChanged = inputChanged,
		inputEnded = inputEnded,
		fireAction = fireAction,
		setPurchaseOpen = function(v: boolean)
			testPurchaseOpen = v
		end,
		stats = function()
			return {
				instances = instanceCount,
				tpStarts = testPurchaseStarts,
				ready = firedReady,
				inputs = firedInputs,
				spawned = spawned,
			}
		end,
	}
end

return t.spec("f0218 client adapters", function(it)
	it(
		"loads real Config/Remotes, handles keyboard/gamepad/touch/TestPurchase/focus, and throttles Input sends",
		function()
			local h = makeStubEnv()
			local cfg = h.mods["@game/ReplicatedStorage/Invaders/Config"]
			local rem = h.mods["@game/ReplicatedStorage/Invaders/RemoteNames"]
			for _, k in { "FOLDER", "REMOTES", "READY", "INPUT", "SNAPSHOT" } do
				t.expect(type(rem[k])).toBe("string")
			end
			for _, k in
				{
					"SCALE",
					"CAMERA_FOV",
					"GROUND_COLOR",
					"CANNON_COLOR",
					"ALLY_COLOR",
					"BUNKER_COLOR",
					"SHOT_COLOR",
					"BOMB_COLOR",
					"MYSTERY_COLOR",
					"ROW_COLORS",
					"BEAT_SOUND_ID",
					"FIRE_SOUND_ID",
					"HIT_SOUND_ID",
					"MYSTERY_SOUND_ID",
					"BEAT_BASE_PITCH",
				}
			do
				t.expect(cfg[k] ~= nil).toBe(true)
			end
			t.expect(cfg.SCALE).toBe(FieldRadar.SCALE)
			t.expect(cfg.CAMERA_FOV).toBe(FieldRadar.CAMERA_FOV)
			t.expect(#cfg.ROW_COLORS).toBe(5)

			local inputMod = luau.load(clientSrc("Input"), { debugName = "Input", environment = h.env })()
			local viewMod = luau.load(clientSrc("View"), { debugName = "View", environment = h.env })()
			h.mods["@self/Input"] = inputMod
			h.mods["@self/View"] = viewMod
			local clientMod =
				luau.load(clientSrc("init"), { debugName = "ClientInit", environment = h.env })()

			t.expect(h.stats().tpStarts).toBe(0)
			t.expect(h.stats().ready).toBe(0)

			clientMod.start()
			clientMod.start()
			t.expect(h.stats().tpStarts).toBe(1)
			t.expect(h.stats().spawned > 0).toBe(true)
			t.expect(h.stats().ready).toBe(1)

			local countBindings = 0
			for _, b in h.bindings do
				countBindings += 1
				t.expect(b.priority < 3000).toBe(true)
			end
			t.expect(countBindings > 0).toBe(true)

			-- Keyboard: A move -> throttled -> Space fire -> TestPurchase blocks D press & allows A release
			t.expect(h.fireAction("A", "Begin", "Keyboard")).toBe("Sink")
			h.renderStepped:fire(1 / 60)
			t.expect(#h.stats().inputs).toBe(1)
			t.expect(h.stats().inputs[1]).toEqual({ move = -1, fire = false })
			h.renderStepped:fire(1 / 60)
			t.expect(#h.stats().inputs).toBe(1)

			h.fireAction("Space", "Begin", "Keyboard")
			h.renderStepped:fire(1 / 60)
			t.expect(#h.stats().inputs).toBe(2)
			t.expect(h.stats().inputs[2]).toEqual({ move = -1, fire = true })

			h.setPurchaseOpen(true)
			t.expect(h.fireAction("D", "Begin", "Keyboard")).toBe("Pass")
			t.expect(inputMod.step()).toEqual({ move = -1, fire = false })
			h.fireAction("A", "End", "Keyboard")
			t.expect(inputMod.step()).toEqual({ move = 0, fire = false })
			h.setPurchaseOpen(false)

			-- Gamepad: Thumbstick1 held via InputChanged, drift immunity (< 0.4), same-sign switch reset (0.5),
			-- D-pad left/right, A/R2 fire
			local stick1 = {
				UserInputType = h.env.Enum.UserInputType.Gamepad1,
				KeyCode = h.env.Enum.KeyCode.Thumbstick1,
				Position = { X = -0.9, Y = 0 },
			}
			h.inputChanged:fire(stick1)
			t.expect(inputMod.step()).toEqual({ move = -1, fire = false })
			h.inputChanged:fire(stick1)
			t.expect(inputMod.step()).toEqual({ move = -1, fire = false })

			-- Drifting Gamepad2 input (magnitude 0.2 < 0.4) must NOT steal active pad or clear held move
			local drift2 = {
				UserInputType = h.env.Enum.UserInputType.Gamepad2,
				KeyCode = h.env.Enum.KeyCode.Thumbstick1,
				Position = { X = 0.2, Y = 0 },
			}
			h.inputChanged:fire(drift2)
			t.expect(inputMod.step()).toEqual({ move = -1, fire = false })

			-- Active same-sign Gamepad2 tilt (magnitude 0.5 in [0.4, 0.6)) switches pad AND resets steer
			local switch2 = {
				UserInputType = h.env.Enum.UserInputType.Gamepad2,
				KeyCode = h.env.Enum.KeyCode.Thumbstick1,
				Position = { X = -0.5, Y = 0 },
			}
			h.inputChanged:fire(switch2)
			t.expect(inputMod.step()).toEqual({ move = 0, fire = false })

			h.fireAction("DPadLeft", "Begin", "Gamepad1")
			t.expect(inputMod.step()).toEqual({ move = -1, fire = false })
			h.fireAction("DPadLeft", "End", "Gamepad1")
			h.fireAction("DPadRight", "Begin", "Gamepad1")
			t.expect(inputMod.step()).toEqual({ move = 1, fire = false })
			h.fireAction("DPadRight", "End", "Gamepad1")
			h.fireAction("ButtonA", "Begin", "Gamepad1")
			t.expect(inputMod.step()).toEqual({ move = 0, fire = true })
			h.fireAction("ButtonR2", "Begin", "Gamepad1")
			t.expect(inputMod.step()).toEqual({ move = 0, fire = true })

			-- Focus release clears held state
			h.fireAction("D", "Begin", "Keyboard")
			h.focusLost:fire()
			t.expect(inputMod.step()).toEqual({ move = 0, fire = false })

			-- Touch: look up left, right, and fire by name (never by array index)
			local byName: { [string]: any } = {}
			for _, r in CannonInput.touchLayout(844, 390) do
				byName[r.name] = r
			end
			local function touchObj(name: string): any
				local r = byName[name]
				return {
					UserInputType = h.env.Enum.UserInputType.Touch,
					Position = { X = r.x + 2, Y = r.y + 2 },
				}
			end
			local tL, tR, tF = touchObj("left"), touchObj("right"), touchObj("fire")
			h.inputBegan:fire(tL, false)
			t.expect(inputMod.step()).toEqual({ move = -1, fire = false })
			h.inputEnded:fire(tL, false)
			h.inputBegan:fire(tR, false)
			t.expect(inputMod.step()).toEqual({ move = 1, fire = false })
			h.inputEnded:fire(tR, false)
			h.inputBegan:fire(tF, false)
			t.expect(inputMod.step()).toEqual({ move = 0, fire = true })
			h.inputEnded:fire(tF, false)
		end
	)

	it(
		"renders pooled 3-D parts, flyers, FlyOff motion/fade, radar dots, HUD, touch overlay, and MarchBeat",
		function()
			local h = makeStubEnv()
			local inputMod = luau.load(clientSrc("Input"), { debugName = "Input", environment = h.env })()
			local viewMod = luau.load(clientSrc("View"), { debugName = "View", environment = h.env })()
			h.mods["@self/Input"] = inputMod
			h.mods["@self/View"] = viewMod
			local clientMod =
				luau.load(clientSrc("init"), { debugName = "ClientInit", environment = h.env })()
			clientMod.start()

			local function countVisible(prefix: string): number
				local n = 0
				for _, d in descendants(h.workspaceObj) do
					if
						d.ClassName == "Part"
						and string.sub(d.Name, 1, #prefix) == prefix
						and d.Transparency < 1
					then
						n += 1
					end
				end
				return n
			end

			local run = Classic.new(1)
			run.cannon = 70
			run.score = 120
			local snap1 = CannonSnapshot.fromClassic(1, run, { { kind = "March", interval = 55 } })
			h.snapEvent:fire(snap1)
			h.renderStepped:fire(1 / 60)
			local afterFirst = h.stats().instances

			local radar = h.playerGui:FindFirstChild("InvadersRadar")
			local hud = h.playerGui:FindFirstChild("InvadersHUD")
			local touchGui = h.playerGui:FindFirstChild("InvadersTouch")
			t.expect(radar ~= nil and hud ~= nil and touchGui ~= nil).toBe(true)

			local statsText = hud:FindFirstChild("Stats").Text
			t.expect(string.find(statsText, "120", 1, true) ~= nil).toBe(true)
			t.expect(string.find(statsText, "3", 1, true) ~= nil).toBe(true)
			t.expect(string.find(statsText, "1", 1, true) ~= nil).toBe(true)

			-- Touch overlay shows visible left, right, and square pixel-sized fire control
			local function findDesc(root: any, target: string): any
				for _, d in descendants(root) do
					if d.Name == target then
						return d
					end
				end
				return nil
			end
			local tL = findDesc(touchGui, "left")
			local tR = findDesc(touchGui, "right")
			local tF = findDesc(touchGui, "fire")
			t.expect(tL ~= nil and tR ~= nil and tF ~= nil).toBe(true)
			t.expect(tL.Visible and tR.Visible and tF.Visible).toBe(true)
			t.expect(tF.Size.X.Offset >= CannonInput.MIN_TARGET).toBe(true)
			t.expect(tF.Size.X.Offset).toBe(tF.Size.Y.Offset)

			-- Radar has visible positioned dots (at least 55 living aliens + 1 cannon on wave 1)
			local visDots = 0
			for _, d in descendants(radar) do
				if d.ClassName == "Frame" and d.Name ~= "Field" and d.Visible then
					visDots += 1
				end
			end
			t.expect(visDots >= 56).toBe(true)

			-- 3-D pooled parts for aliens, bunkers, and cannon are visible
			t.expect(countVisible("Alien") > 0).toBe(true)
			t.expect(countVisible("Bunker") > 0).toBe(true)
			t.expect(countVisible("Cannon") > 0).toBe(true)

			t.expect(h.workspaceObj.CurrentCamera.FieldOfView).toBe(FieldRadar.CAMERA_FOV)
			t.expect(h.workspaceObj.CurrentCamera.CFrame.Position.X).toBe(FieldRadar.cameraFrame(70).px)

			local beat = h.soundService:FindFirstChild("MarchBeat")
			t.expect(beat ~= nil).toBe(true)
			local slowSpeed = beat.PlaybackSpeed

			-- Frame 2: pair fly-in snapshot has active flyers AND landed side-2 aliens, ignores opponent March
			local m = TwoPlayer.new(5)
			for _ = 1, 10 do
				TwoPlayer.step(m, { { move = 0, fire = false }, { move = 0, fire = false } })
			end
			m.sides[2].waiting[1] = false
			m.sides[2].waiting[2] = false
			local oppEvents: { CannonSnapshot.Event } = { { kind = "March", player = 2, interval = 5 } }
			local oppSnap = CannonSnapshot.fromTwoPlayer(2, m, 1, oppEvents)
			h.snapEvent:fire(oppSnap)
			h.renderStepped:fire(1 / 60)
			t.expect(beat.PlaybackSpeed).toBe(slowSpeed)
			t.expect(countVisible("Flyer") > 0).toBe(true)
			t.expect(countVisible("Alien") > 0).toBe(true)

			-- Frame 3: TwoPlayer.retire clears side 2's alive bits; FlyOff animates motion & fade, then hides
			t.expect(TwoPlayer.retire(m, 2)).toBe(true)
			local fastEvents: { CannonSnapshot.Event } = {
				{ kind = "March", player = 1, interval = 10 },
				{ kind = "FlyOff", player = 2 },
			}
			local fastSnap = CannonSnapshot.fromTwoPlayer(3, m, 1, fastEvents)
			h.snapEvent:fire(fastSnap)
			h.renderStepped:fire(1 / 60)
			t.expect(beat.PlaybackSpeed > slowSpeed).toBe(true)
			t.expect(h.stats().instances).toBe(afterFirst)

			local function visibleParts(prefixA: string, prefixB: string): { any }
				local list = {}
				for _, d in descendants(h.workspaceObj) do
					if
						d.ClassName == "Part"
						and d.Transparency < 1
						and (
							string.sub(d.Name, 1, #prefixA) == prefixA
							or string.sub(d.Name, 1, #prefixB) == prefixB
						)
					then
						table.insert(list, d)
					end
				end
				return list
			end
			local function posOf(part: any): { X: number, Y: number, Z: number }
				if part.CFrame ~= nil and part.CFrame.Position ~= nil then
					return part.CFrame.Position
				end
				return part.Position
			end

			local flyParts = visibleParts("FlyOff", "Alien")
			t.expect(#flyParts >= 2).toBe(true)
			local firstPart = flyParts[1]
			local initPos = posOf(firstPart)
			local initAlpha = firstPart.Transparency

			-- Advance with seq = 4 (empty events) so FlyOff moves and fades without re-triggering
			local settleSnap = CannonSnapshot.fromTwoPlayer(4, m, 1, {})
			h.snapEvent:fire(settleSnap)
			h.renderStepped:fire(0.25)
			local midPos = posOf(firstPart)
			t.expect(firstPart.Transparency > initAlpha and firstPart.Transparency < 1).toBe(true)
			t.expect(midPos.X ~= initPos.X or midPos.Y ~= initPos.Y or midPos.Z ~= initPos.Z).toBe(true)

			-- Advance past FLY_OFF_SECONDS (0.75 s total): retired parts finish hiding, zero new Instances
			h.renderStepped:fire(0.6)
			t.expect(countVisible("FlyOff") == 0 and countVisible("Alien") == 0).toBe(true)
			t.expect(h.stats().instances).toBe(afterFirst)
		end
	)
end)
