--!strict
-- Behavioral stub-engine spec for d0841: Asteroids cockpit steering, arrow keys, crosshair,
-- shot height/extrapolation, spherical rocks, hit burst feedback, dark space sky, and HUD inset.
local CockpitInput = require("@logic/CockpitInput")
local CockpitSnapshot = require("@logic/CockpitSnapshot")
local Config = require("@shared/Config")
local Field = require("@logic/Field")
local Look = require("@arcade/Logic/Look")
local Pad = require("@arcade/Logic/Pad")
local Radar = require("@logic/Radar")
local RearDanger = require("@logic/RearDanger")
local Tiling = require("@logic/Tiling")
local Touch = require("@arcade/Logic/Touch")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local t = require("@tests/lib/t")

local function makeEnumProxy(): any
	local enums: { [string]: any } = {}
	return setmetatable({}, {
		__index = function(_: any, enumName: string): any
			local group = enums[enumName]
			if group == nil then
				local items: { [string]: any } = {}
				group = setmetatable({}, {
					__index = function(_: any, itemName: string): any
						local item = items[itemName]
						if item == nil then
							item = { Name = itemName, EnumType = enumName }
							items[itemName] = item
						end
						return item
					end,
				})
				enums[enumName] = group
			end
			return group
		end,
	})
end

local function makeVec2(x: number, y: number): any
	return { X = x, Y = y, _type = "Vector2" }
end

local function makeVec3(x: number, y: number, z: number): any
	return { X = x, Y = y, Z = z, _type = "Vector3" }
end

local function makeCFrame(x: number, y: number, z: number): any
	local cf: any = {
		X = x,
		Y = y,
		Z = z,
		Position = makeVec3(x, y, z),
		yaw = 0,
		pitch = 0,
		roll = 0,
	}
	return setmetatable(cf, {
		__mul = function(a: any, b: any): any
			return setmetatable({
				X = a.X + b.X,
				Y = a.Y + b.Y,
				Z = a.Z + b.Z,
				Position = makeVec3(a.X + b.X, a.Y + b.Y, a.Z + b.Z),
				yaw = a.yaw + b.yaw,
				pitch = a.pitch + b.pitch,
				roll = a.roll + b.roll,
			}, getmetatable(cf))
		end,
	})
end

local function makeInstance(className: string): any
	local children: { any } = {}
	local inst: any = {
		ClassName = className,
		Name = className,
		Children = children,
		Transparency = 0,
		BackgroundTransparency = 0,
		TextStrokeTransparency = 1,
		Visible = true,
		Position = { X = { Scale = 0, Offset = 0 }, Y = { Scale = 0, Offset = 0 } },
		Size = makeVec3(1, 1, 1),
		CFrame = makeCFrame(0, 0, 0),
		FindFirstChild = function(_: any, name: string): any
			for _, c in children do
				if c.Name == name then
					return c
				end
			end
			return nil
		end,
		WaitForChild = function(self: any, name: string): any
			return self:FindFirstChild(name)
		end,
	}
	return setmetatable(inst, {
		__newindex = function(tbl: any, k: any, v: any)
			if k == "Parent" and v ~= nil then
				table.insert(v.Children, tbl)
			end
			rawset(tbl, k, v)
		end,
	})
end

local function makeEnv(guiInsetY: number?)
	local EnumProxy = makeEnumProxy()
	local boundAction: any = nil
	local playerGui = makeInstance("PlayerGui")
	local workspaceInst = makeInstance("Workspace")
	local cam: any = {
		CameraType = EnumProxy.CameraType.Custom,
		FieldOfView = 70,
		ViewportSize = makeVec2(1280, 720),
		CFrame = makeCFrame(0, 0, 0),
	}
	workspaceInst.CurrentCamera = cam
	local lightingInst = makeInstance("Lighting")
	local guiServiceInst = {
		GetInsetArea = function()
			return nil
		end,
		GetGuiInset = function()
			return makeVec2(0, guiInsetY or 0)
		end,
	}
	local services: { [string]: any } = {
		Players = { LocalPlayer = {
			WaitForChild = function()
				return playerGui
			end,
		} },
		GuiService = guiServiceInst,
		UserInputService = {
			TouchEnabled = false,
			InputChanged = { Connect = function() end },
			InputBegan = { Connect = function() end },
			InputEnded = { Connect = function() end },
			WindowFocusReleased = { Connect = function() end },
		},
		ContextActionService = {
			BindActionAtPriority = function(_: any, _name: string, fn: any)
				boundAction = fn
			end,
		},
		Lighting = lightingInst,
	}
	local env: { [string]: any } = {
		game = {
			GetService = function(_: any, name: string): any
				return assert(services[name], `unexpected service {name}`)
			end,
		},
		workspace = workspaceInst,
		Enum = EnumProxy,
		Instance = { new = makeInstance },
		Vector2 = { new = makeVec2 },
		Vector3 = { new = makeVec3 },
		Color3 = {
			fromRGB = function(r: number, g: number, b: number)
				return { R = r, G = g, B = b }
			end,
		},
		UDim = {
			new = function(s: number, o: number)
				return { Scale = s, Offset = o }
			end,
		},
		UDim2 = {
			new = function(xs: number, xo: number, ys: number, yo: number)
				return { X = { Scale = xs, Offset = xo }, Y = { Scale = ys, Offset = yo } }
			end,
			fromOffset = function(xo: number, yo: number)
				return { X = { Scale = 0, Offset = xo }, Y = { Scale = 0, Offset = yo } }
			end,
			fromScale = function(xs: number, ys: number)
				return { X = { Scale = xs, Offset = 0 }, Y = { Scale = ys, Offset = 0 } }
			end,
		},
		CFrame = {
			new = makeCFrame,
			Angles = function(rx: number, ry: number, rz: number)
				local cf = makeCFrame(0, 0, 0)
				cf.pitch = rx
				cf.yaw = ry
				cf.roll = rz
				return cf
			end,
		},
		typeof = function(v: any): string
			if type(v) == "table" and v._type ~= nil then
				return v._type
			end
			return type(v)
		end,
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
		require = function(spec: string): any
			if spec == "@game/ReplicatedStorage/Asteroids/Logic/CockpitInput" then
				return CockpitInput
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/CockpitSnapshot" then
				return CockpitSnapshot
			elseif spec == "@game/ReplicatedStorage/Asteroids/Config" then
				return Config
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Field" then
				return Field
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Look" then
				return Look
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Pad" then
				return Pad
			elseif spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
				return {
					isOpen = function()
						return false
					end,
				}
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Radar" then
				return Radar
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/RearDanger" then
				return RearDanger
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Tiling" then
				return Tiling
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Touch" then
				return Touch
			end
			error(`unexpected require {spec}`)
		end,
	}
	return env, EnumProxy, workspaceInst, playerGui, lightingInst, function()
		return boundAction
	end
end

type SnapOpts = {
	heading: number?,
	state: string?,
	phase: string?,
	rocks: { CockpitSnapshot.RockSnap }?,
	shots: { CockpitSnapshot.ShotSnap }?,
	events: { any }?,
}

local function makeSnap(seq: number, opts: SnapOpts?): CockpitSnapshot.Snapshot
	local o: SnapOpts = opts or {}
	return {
		seq = seq,
		mode = "solo",
		you = 1,
		phase = o.phase or "playing",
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
				heading = o.heading or 64,
				state = o.state or "alive",
				protect = 0,
				lives = 3,
				score = 0,
				phase = o.phase or "playing",
			},
		},
		rocks = o.rocks or { { id = 1, size = "large", x = 512, y = 500, vx = 0, vy = 0 } },
		saucer = nil,
		shots = o.shots or {},
		saucerShots = {},
		events = o.events or {},
		outcome = nil,
	}
end

return t.spec("CockpitView and Input steering/aim fixes (d0841)", function(it)
	it("routes Left/Right/Up arrows in Input.luau to steering/thrust with zero look spring-back", function()
		local env, EnumProxy, _, _, _, getAction = makeEnv()
		local Input =
			luau.load(fs.readFile("src/client/Input.luau"), { debugName = "Input", environment = env })()
		Input.start()
		local handle = getAction()
		t.expect(handle ~= nil).toBe(true)

		handle("AsteroidsCockpitControls", EnumProxy.UserInputState.Begin, {
			KeyCode = EnumProxy.KeyCode.Left,
			UserInputType = EnumProxy.UserInputType.Keyboard,
		})
		local intent1, look1 = Input.step(1 / 60)
		t.expect(intent1.turn).toBe(1)
		t.expect(look1.yaw).toBe(0)
		t.expect(look1.pitch).toBe(0)

		handle("AsteroidsCockpitControls", EnumProxy.UserInputState.Begin, {
			KeyCode = EnumProxy.KeyCode.Up,
			UserInputType = EnumProxy.UserInputType.Keyboard,
		})
		local intent2, look2 = Input.step(1 / 60)
		t.expect(intent2.turn).toBe(1)
		t.expect(intent2.thrust).toBe(true)
		t.expect(look2.yaw).toBe(0)

		handle("AsteroidsCockpitControls", EnumProxy.UserInputState.End, {
			KeyCode = EnumProxy.KeyCode.Left,
			UserInputType = EnumProxy.UserInputType.Keyboard,
		})
		handle("AsteroidsCockpitControls", EnumProxy.UserInputState.End, {
			KeyCode = EnumProxy.KeyCode.Up,
			UserInputType = EnumProxy.UserInputType.Keyboard,
		})
		local intent3, look3 = Input.step(1 / 60)
		t.expect(intent3.turn).toBe(0)
		t.expect(intent3.thrust).toBe(false)
		t.expect(look3.yaw).toBe(0)
	end)

	it("aligns combat plane Y, renders spherical rocks, crosshair, HUD inset, and dark starry sky", function()
		t.expect(Config.BODY_Y.shot).toBe(Config.CAMERA_HEIGHT)
		t.expect(Config.BODY_Y.rock).toBe(Config.CAMERA_HEIGHT)

		local env, EnumProxy, workspaceInst, playerGui, lightingInst = makeEnv(58)
		local View =
			luau.load(fs.readFile("src/client/View.luau"), { debugName = "View", environment = env })()
		View.start()

		local sky = lightingInst:FindFirstChild("AsteroidsSpaceSky")
		t.expect(sky ~= nil and sky.ClassName).toBe("Sky")
		t.expect(lightingInst.ClockTime).toBe(0)
		t.expect(sky.CelestialBodiesShown).toBe(false)

		local world = workspaceInst:FindFirstChild("AsteroidsWorld")
		t.expect(world ~= nil).toBe(true)
		local firstRock = world.Children[1]
		t.expect(firstRock.Shape).toBe(EnumProxy.PartType.Ball)
		t.expect(firstRock.Material).toBe(EnumProxy.Material.Slate)

		local hud = playerGui:FindFirstChild("AsteroidsHUD")
		t.expect(hud ~= nil).toBe(true)
		local score = hud:FindFirstChild("Score")
		local lives = hud:FindFirstChild("Lives")
		local wave = hud:FindFirstChild("Wave")
		t.expect(score.Position.Y.Offset >= 58).toBe(true)
		t.expect(lives.Position.Y.Offset > score.Position.Y.Offset).toBe(true)
		t.expect(wave.Position.Y.Offset > lives.Position.Y.Offset).toBe(true)
		t.expect(score.TextStrokeTransparency < 1).toBe(true)

		local crosshair = hud:FindFirstChild("Crosshair")
		t.expect(crosshair ~= nil).toBe(true)
		View.render(makeSnap(1), Look.snap(), 1 / 60)
		t.expect(crosshair.Visible).toBe(true)

		-- dim while free-looking away from heading
		View.render(makeSnap(1), { yaw = 0.25, pitch = 0 }, 1 / 60)
		t.expect(crosshair.Children[1].BackgroundTransparency).toBeNear(0.6, 1e-6)

		-- hide when dead or gameover
		View.render(makeSnap(2, { state = "dead" }), Look.snap(), 1 / 60)
		t.expect(crosshair.Visible).toBe(false)
	end)

	it("predicts local steering smoothly, extrapolates shots, and spawns RockHit burst + flash", function()
		local env, _, workspaceInst, playerGui = makeEnv(58)
		local View =
			luau.load(fs.readFile("src/client/View.luau"), { debugName = "View", environment = env })()
		View.start()
		local cam = workspaceInst.CurrentCamera
		local world = workspaceInst:FindFirstChild("AsteroidsWorld")
		local hud = playerGui:FindFirstChild("AsteroidsHUD")
		local crosshair = hud:FindFirstChild("Crosshair")

		-- Frame 1: initial snapshot heading = 64, shot traveling straight up (+y) at 8 units/tick
		local snap1 = makeSnap(1, {
			heading = 64,
			rocks = { { id = 42, size = "large", x = 512, y = 520, vx = 0, vy = 0 } },
			shots = { { slot = 1, x = 512, y = 400, vx = 0, vy = 8 } },
		})
		View.render(snap1, Look.snap(), 1 / 60)
		local initialYaw = cam.CFrame.yaw
		t.expect(initialYaw).toBeNear(0, 1e-6)

		-- Frame 2: same server snapshot, local turn=1 held -> camera rotates immediately without waiting for RTT
		View.render(
			snap1,
			Look.snap(),
			1 / 30,
			{ turn = 1, thrust = false, fire = false, hyperspace = false }
		)
		t.expect(cam.CFrame.yaw > initialYaw).toBe(true)

		-- Shot extrapolated along vy=8: after 1/30s (2 ticks), dy = (400 + 16) - 384 = 32 -> wz = -32 * 0.25 = -8
		local foundShot = nil
		for _, p in world.Children do
			if p.Transparency == 0 and p.Color.R == Config.COLORS.SHOT[1] then
				foundShot = p
				break
			end
		end
		t.expect(foundShot ~= nil).toBe(true)
		t.expect(foundShot.CFrame.Y).toBeNear(Config.CAMERA_HEIGHT, 1e-6)
		t.expect(foundShot.CFrame.Z).toBeNear(-8, 1e-4)

		-- Frame 3: RockHit event spawns neon explosion burst and flashes crosshair gold
		local snap2 = makeSnap(2, {
			heading = 64,
			rocks = {},
			events = { { kind = "RockHit", id = 42, size = "large", points = 20, by = "shot" } },
		})
		View.render(snap2, Look.snap(), 1 / 60)
		t.expect(crosshair.Children[1].BackgroundColor3.R).toBe(Config.COLORS.EXPLOSION[1])
		local foundExplosion = nil
		for _, p in world.Children do
			if p.Transparency < 1 and p.Color.R == Config.COLORS.EXPLOSION[1] then
				foundExplosion = p
				break
			end
		end
		t.expect(foundExplosion ~= nil).toBe(true)

		-- After EXPLOSION_SECONDS, burst fades away and hides
		View.render(snap2, Look.snap(), Config.EXPLOSION_SECONDS + 0.05)
		local stillVisible = false
		for _, p in world.Children do
			if p.Transparency < 1 and p.Color.R == Config.COLORS.EXPLOSION[1] then
				stillVisible = true
				break
			end
		end
		t.expect(stillVisible).toBe(false)
	end)
end)
