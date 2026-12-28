--!strict
-- Contract spec for src/client/View.luau (f0222 review-001 F1–F4).
local CockpitInput = require("@logic/CockpitInput")
local CockpitSnapshot = require("@logic/CockpitSnapshot")
local Config = require("@shared/Config")
local Field = require("@logic/Field")
local Look = require("@arcade/Logic/Look")
local Radar = require("@logic/Radar")
local RearDanger = require("@logic/RearDanger")
local Tiling = require("@logic/Tiling")
local Touch = require("@arcade/Logic/Touch")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local t = require("@tests/lib/t")

local function makeEnum(): any
	return setmetatable({}, {
		__index = function(self: any, group: string): any
			local tbl = setmetatable({}, {
				__index = function(gs: any, name: string): any
					local v = { Name = name, Group = group }
					rawset(gs, name, v)
					return v
				end,
			})
			rawset(self, group, tbl)
			return tbl
		end,
	})
end

local function makeVec3(x: number, y: number, z: number): any
	return { X = x, Y = y, Z = z }
end

local function makeCFrame(x: number, y: number, z: number, ry: number?): any
	local cf: any = {
		X = x,
		Y = y,
		Z = z,
		ry = ry or 0,
	}
	return setmetatable(cf, {
		__mul = function(a: any, b: any): any
			return makeCFrame(a.X + b.X, a.Y + b.Y, a.Z + b.Z, (a.ry or 0) + (b.ry or 0))
		end,
	})
end

type ViewOpts = {
	viewportW: number?,
	viewportH: number?,
	insetW: number?,
	insetH: number?,
	touchEnabled: boolean?,
}

local function loadView(opts: ViewOpts?)
	local o: ViewOpts = opts or {}
	local Enum = makeEnum()
	local created: { any } = {}
	local guis: { [string]: any } = {}
	local transparencyLog: { [any]: { number } } = {}

	local function makeInst(className: string): any
		local children: { any } = {}
		local byName: { [string]: any } = {}
		local obj: any = {
			ClassName = className,
			Name = "",
			Visible = true,
			Transparency = 0,
			BackgroundTransparency = 0,
			Size = nil,
			Position = nil,
			CFrame = nil,
			Text = "",
			FindFirstChild = function(_: any, name: string): any
				return byName[name]
			end,
			GetChildren = function(): { any }
				return children
			end,
		}
		local proxy = setmetatable({}, {
			__index = function(_: any, k: string): any
				return rawget(obj, k)
			end,
			__newindex = function(self: any, k: string, v: any)
				if k == "Transparency" then
					table.insert(transparencyLog[self], v)
				end
				rawset(obj, k, v)
				if k == "Parent" and v ~= nil then
					if rawget(v, "__isPlayerGui") then
						guis[rawget(obj, "Name") :: string] = self
					elseif v.GetChildren then
						table.insert(v.GetChildren(), self)
						local n: any = rawget(obj, "Name")
						if type(n) == "string" and n ~= "" then
							rawset(v, n, self)
						end
					end
				elseif k == "Name" and rawget(obj, "Parent") ~= nil then
					local parent: any = rawget(obj, "Parent")
					if type(parent) == "table" then
						if rawget(parent, "__isPlayerGui") then
							guis[v] = self
						else
							rawset(parent, v, self)
						end
					end
				end
			end,
		})
		transparencyLog[proxy] = {}
		table.insert(created, proxy)
		return proxy
	end

	local cam: any = {
		CameraType = Enum.CameraType.Custom,
		FieldOfView = 70,
		ViewportSize = { X = o.viewportW or 800, Y = o.viewportH or 400 },
		CFrame = makeCFrame(0, 0, 0, 0),
	}
	local ws: any = { CurrentCamera = cam }
	local playerGui: any = { __isPlayerGui = true }
	local insetState = { w = o.insetW or 920, h = o.insetH or 420 }
	local uis = { TouchEnabled = if o.touchEnabled == nil then true else o.touchEnabled }

	local env: { [string]: any } = {
		Enum = Enum,
		workspace = ws,
		Instance = { new = makeInst },
		Vector3 = { new = makeVec3 },
		Vector2 = {
			new = function(x: number, y: number)
				return { X = x, Y = y }
			end,
		},
		CFrame = {
			new = function(x: number, y: number, z: number)
				return makeCFrame(x, y, z, 0)
			end,
			Angles = function(_rx: number, ry: number, _rz: number)
				return makeCFrame(0, 0, 0, ry)
			end,
		},
		UDim = {
			new = function(s: number, ox: number)
				return { s = s, ox = ox }
			end,
		},
		UDim2 = {
			fromScale = function(sx: number, sy: number)
				return { sx = sx, sy = sy, ox = 0, oy = 0 }
			end,
			fromOffset = function(ox: number, oy: number)
				return { sx = 0, sy = 0, ox = ox, oy = oy }
			end,
			new = function(sx: number, ox: number, sy: number, oy: number)
				return { sx = sx, ox = ox, sy = sy, oy = oy }
			end,
		},
		Color3 = {
			fromRGB = function(r: number, g: number, b: number)
				return { r = r, g = g, b = b }
			end,
		},
		game = {
			GetService = function(_: any, name: string): any
				if name == "Players" then
					return {
						LocalPlayer = {
							WaitForChild = function(): any
								return playerGui
							end,
						},
					}
				elseif name == "GuiService" then
					return {
						GetInsetArea = function(): any
							return { Min = { X = 0, Y = 0 }, Max = { X = insetState.w, Y = insetState.h } }
						end,
					}
				elseif name == "UserInputService" then
					return uis
				end
				error(`unexpected service {name}`)
			end,
		},
		math = math,
		table = table,
		string = string,
		type = type,
		pcall = pcall,
		error = error,
		assert = assert,
		pairs = pairs,
		ipairs = ipairs,
		require = function(spec: string): any
			if string.match(spec, "Logic/CockpitInput$") then
				return CockpitInput
			elseif string.match(spec, "Logic/CockpitSnapshot$") then
				return CockpitSnapshot
			elseif string.match(spec, "Asteroids/Config$") then
				return Config
			elseif string.match(spec, "Logic/Field$") then
				return Field
			elseif string.match(spec, "Logic/Look$") then
				return Look
			elseif string.match(spec, "Logic/Radar$") then
				return Radar
			elseif string.match(spec, "Logic/RearDanger$") then
				return RearDanger
			elseif string.match(spec, "Logic/Tiling$") then
				return Tiling
			elseif string.match(spec, "Logic/Touch$") then
				return Touch
			end
			error(`unexpected require {spec}`)
		end,
	}

	local src = fs.readFile("src/client/View.luau")
	local View = luau.load(src, { debugName = "View.luau", environment = env })()
	return {
		View = View,
		Enum = Enum,
		ws = ws,
		cam = cam,
		guis = guis,
		insetState = insetState,
		created = created,
		transparencyLog = transparencyLog,
		clearLogs = function()
			for _, log in transparencyLog do
				table.clear(log)
			end
		end,
		partsByColor = function(rgb: { number }): { any }
			local out = {}
			for _, obj in created do
				if obj.ClassName == "Part" and obj.Color ~= nil then
					if obj.Color.r == rgb[1] and obj.Color.g == rgb[2] and obj.Color.b == rgb[3] then
						table.insert(out, obj)
					end
				end
			end
			return out
		end,
		radarDots = function(): { any }
			local hud = guis.AsteroidsHUD
			local radar = hud and hud.Radar
			local dots = {}
			if radar then
				for _, ch in radar:GetChildren() do
					if ch.ClassName == "Frame" then
						table.insert(dots, ch)
					end
				end
			end
			return dots
		end,
	}
end

local function makeSnap(overrides: { [string]: any }?): CockpitSnapshot.Snapshot
	local s: CockpitSnapshot.Snapshot = {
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
		rocks = {},
		saucer = nil,
		shots = {},
		saucerShots = {},
		events = {},
		outcome = nil,
	}
	if overrides ~= nil then
		for k, v in overrides do
			(s :: any)[k] = v
		end
	end
	return s
end

return t.spec("View adapter contract", function(it)
	it("sets CameraType to Scriptable at start and re-enforces after camera replacement (F1)", function()
		local h = loadView()
		h.View.start()
		t.expect(h.cam.CameraType).toBe(h.Enum.CameraType.Scriptable)
		local newCam = {
			CameraType = h.Enum.CameraType.Custom,
			FieldOfView = 70,
			ViewportSize = { X = 800, Y = 400 },
			CFrame = makeCFrame(0, 0, 0, 0),
		}
		h.ws.CurrentCamera = newCam
		h.View.render(makeSnap(), Look.snap(), 1 / 60)
		t.expect(newCam.CameraType).toBe(h.Enum.CameraType.Scriptable)
	end)

	it(
		"lays out touch buttons in ScreenInsets.None space, updates on rotation, and guards zero size (F2)",
		function()
			local h = loadView({ viewportW = 720, viewportH = 380, insetW = 844, insetH = 390 })
			h.View.start()
			h.View.render(makeSnap(), Look.snap(), 1 / 60)
			local expected = CockpitInput.touchLayout(844, 390)
			local hud = h.guis.AsteroidsHUD
			for _, r in expected do
				local frame = hud[`Touch_{r.name}`]
				t.expect(frame.Position.ox).toBe(r.x)
				t.expect(frame.Position.oy).toBe(r.y)
				t.expect(frame.Size.ox).toBe(r.w)
				t.expect(frame.Size.oy).toBe(r.h)
			end
			-- Simulate rotation to portrait
			h.insetState.w = 390
			h.insetState.h = 844
			h.View.render(makeSnap(), Look.snap(), 1 / 60)
			for _, r in CockpitInput.touchLayout(390, 844) do
				local frame = hud[`Touch_{r.name}`]
				t.expect(frame.Position.ox).toBe(r.x)
				t.expect(frame.Position.oy).toBe(r.y)
			end
			-- Zero inset + zero viewport falls back to 844x390 (no negative coordinates)
			h.insetState.w = 0
			h.insetState.h = 0
			h.cam.ViewportSize = { X = 0, Y = 0 }
			h.View.render(makeSnap(), Look.snap(), 1 / 60)
			for _, r in CockpitInput.touchLayout(844, 390) do
				local frame = hud[`Touch_{r.name}`]
				t.expect(frame.Position.ox >= 0).toBe(true)
				t.expect(frame.Position.oy >= 0).toBe(true)
			end
		end
	)

	it(
		"renders all 4 ally wrap copies, prioritizes ally/saucer/saucerShot on radar, and hides tails only (F3)",
		function()
			local h = loadView()
			h.View.start()
			local wrapSnap = makeSnap({
				mode = "pair",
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
					{
						slot = 2,
						x = 112,
						y = 84,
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
				rocks = {},
				saucer = { kind = "large", x = 300, y = 300, vx = 2, vy = 0 },
				saucerShots = { { x = 400, y = 400, vx = 0, vy = 2 } },
			})
			h.View.render(wrapSnap, Look.snap(), 1 / 60)
			local shipParts = h.partsByColor(Config.COLORS.SHIP)
			local visibleShips = 0
			for _, p in shipParts do
				if p.Transparency == 0 then
					visibleShips += 1
				end
			end
			t.expect(visibleShips).toBe(4)

			-- Re-rendering the same frame must not toggle active ship parts to Transparency = 1
			h.clearLogs()
			h.View.render(wrapSnap, Look.snap(), 1 / 60)
			local activeLogCount = 0
			for _, p in shipParts do
				if p.Transparency == 0 then
					activeLogCount += 1
					for _, val in h.transparencyLog[p] do
						t.expect(val).toBe(0)
					end
				end
			end
			t.expect(activeLogCount).toBe(4)

			-- With 64 rocks saturating the field, ally/saucer/saucerShot must still appear on radar
			local rocks: { CockpitSnapshot.RockSnap } = {}
			for i = 1, 64 do
				table.insert(rocks, { id = i, size = "small", x = (i * 15) % 1024, y = 200, vx = 0, vy = 0 })
			end
			local crowdedSnap = makeSnap({
				seq = 2,
				mode = "pair",
				ships = wrapSnap.ships,
				rocks = rocks,
				saucer = wrapSnap.saucer,
				saucerShots = wrapSnap.saucerShots,
			})
			h.View.render(crowdedSnap, Look.snap(), 1 / 60)

			local dots = h.radarDots()
			t.expect(#dots).toBe(96)
			local allyDots, saucerDots, saucerShotDots = 0, 0, 0
			for _, d in dots do
				if d.Visible and d.BackgroundColor3 ~= nil then
					if
						d.BackgroundColor3.r == Config.COLORS.SHIP[1]
						and d.BackgroundColor3.g == Config.COLORS.SHIP[2]
						and d.BackgroundColor3.b == Config.COLORS.SHIP[3]
					then
						allyDots += 1
					elseif
						d.BackgroundColor3.r == Config.COLORS.SAUCER[1]
						and d.BackgroundColor3.g == Config.COLORS.SAUCER[2]
						and d.BackgroundColor3.b == Config.COLORS.SAUCER[3]
					then
						saucerDots += 1
					elseif
						d.BackgroundColor3.r == Config.COLORS.SAUCER_SHOT[1]
						and d.BackgroundColor3.g == Config.COLORS.SAUCER_SHOT[2]
						and d.BackgroundColor3.b == Config.COLORS.SAUCER_SHOT[3]
					then
						saucerShotDots += 1
					end
				end
			end
			t.expect(allyDots).toBe(1)
			t.expect(saucerDots).toBe(1)
			t.expect(saucerShotDots).toBe(1)
		end
	)

	it("interpolates wrap-crossing snapshots and snaps without sliding on hyperspace (F4)", function()
		local h = loadView()
		h.View.start()
		local s1 = makeSnap({
			seq = 1,
			ships = {
				{
					slot = 1,
					x = 1014,
					y = 384,
					vx = 0,
					vy = 0,
					heading = 250,
					state = "alive",
					protect = 0,
					lives = 3,
					score = 0,
					phase = "playing",
				},
			},
			rocks = { { id = 1, size = "large", x = 10, y = 384, vx = 0, vy = 0 } },
		})
		local s2 = makeSnap({
			seq = 2,
			ships = {
				{
					slot = 1,
					x = 10,
					y = 384,
					vx = 0,
					vy = 0,
					heading = 6,
					state = "alive",
					protect = 0,
					lives = 3,
					score = 0,
					phase = "playing",
				},
			},
			rocks = { { id = 1, size = "large", x = 10, y = 384, vx = 0, vy = 0 } },
		})
		h.View.render(s1, Look.snap(), 1 / 60)
		h.View.render(s2, Look.snap(), 0)
		-- Halfway through one 30 Hz snapshot interval (1/60 s): blended me.x is 0, so rock at x=10 sits at dx=+10 -> wx=+2.5
		h.View.render(s2, Look.snap(), 1 / 60)
		local rockParts = h.partsByColor(Config.COLORS.ROCK)
		local minAbsX = math.huge
		for _, p in rockParts do
			if p.Transparency == 0 then
				minAbsX = math.min(minAbsX, math.abs(p.CFrame.X - 2.5))
			end
		end
		t.expect(minAbsX < 1e-4).toBe(true)

		-- Hyperspace jump snaps cleanly without sliding
		local s3 = makeSnap({
			seq = 3,
			ships = {
				{
					slot = 1,
					x = 500,
					y = 384,
					vx = 0,
					vy = 0,
					heading = 64,
					state = "hyperspace",
					protect = 0,
					lives = 3,
					score = 0,
					phase = "playing",
				},
			},
			rocks = { { id = 1, size = "large", x = 510, y = 384, vx = 0, vy = 0 } },
		})
		h.View.render(s3, Look.snap(), 1 / 60)
		local snapMinAbsX = math.huge
		for _, p in rockParts do
			if p.Transparency == 0 then
				snapMinAbsX = math.min(snapMinAbsX, math.abs(p.CFrame.X - 2.5))
			end
		end
		t.expect(snapMinAbsX < 1e-4).toBe(true)
	end)
end)
