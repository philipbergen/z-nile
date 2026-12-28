--!strict
-- Asteroids client view adapter (f0222, d0841): renders the first-person cockpit camera with smooth
-- predicted steering, pooled tiled 3-D wrap copies (self excluded, spherical rocks matching hitboxes),
-- velocity-extrapolated shots, rock tumble, hit bursts, center crosshair, dark starry space backdrop,
-- local canopy/ally respawn flicker, wrap-aware snapshot interpolation, radar, rear-danger edge glow,
-- inset-aware HUD labels, touch buttons, and non-alive overlays (hiding GAME OVER when snap.outcome ~= nil).
-- Zero load-time side effects; everything runs in start().
local CockpitInput = require("@game/ReplicatedStorage/Asteroids/Logic/CockpitInput")
local CockpitSnapshot = require("@game/ReplicatedStorage/Asteroids/Logic/CockpitSnapshot")
local Config = require("@game/ReplicatedStorage/Asteroids/Config")
local Field = require("@game/ReplicatedStorage/Asteroids/Logic/Field")
local Look = require("@game/ReplicatedStorage/Arcade/Logic/Look")
local Radar = require("@game/ReplicatedStorage/Asteroids/Logic/Radar")
local RearDanger = require("@game/ReplicatedStorage/Asteroids/Logic/RearDanger")
local Tiling = require("@game/ReplicatedStorage/Asteroids/Logic/Tiling")
local Touch = require("@game/ReplicatedStorage/Arcade/Logic/Touch")

export type Explosion = { x: number, y: number, radius: number, age: number, maxAge: number }

local View = {}
local started = false
local elapsed = 0

local pools: { [Tiling.BodyKind]: { BasePart } } = {
	rock = {},
	saucer = {},
	shot = {},
	saucerShot = {},
	ship = {},
}
local explosionPool: { BasePart } = {}
local explosions: { Explosion } = {}
local worldFolder: Folder? = nil
local gui: ScreenGui? = nil
local guiService: GuiService? = nil
local userInputService: UserInputService? = nil
local scoreLabel: TextLabel? = nil
local livesLabel: TextLabel? = nil
local waveLabel: TextLabel? = nil
local allyLabel: TextLabel? = nil
local crosshairFrame: Frame? = nil
local crosshairParts: { Frame } = {}
local shieldBorder: UIStroke? = nil
local canopyFrame: Frame? = nil
local overlayFrame: Frame? = nil
local overlayTitle: TextLabel? = nil
local overlayDetail: TextLabel? = nil
local glowLeft: Frame? = nil
local glowRight: Frame? = nil
local glowBottom: Frame? = nil
local radarFrame: Frame? = nil
local radarBlips: { Frame } = {}
local touchFrames: { [string]: Frame } = {}

local lastTouchW = -1
local lastTouchH = -1
local lastTouchVisible = false
local lastTopInset = -1

local prevSnap: CockpitSnapshot.Snapshot? = nil
local currSnap: CockpitSnapshot.Snapshot? = nil
local snapElapsed = 0
local predictedHeading: number? = nil
local renderedHeading: number? = nil
local hitFlashTimer = 0

local FALLBACK_W = 844
local FALLBACK_H = 390
local SAUCER_BLEND_MAX_DIST = 30
local EXPLOSION_POOL_SIZE = 8

local function findShip(snap: CockpitSnapshot.Snapshot?, slot: number): CockpitSnapshot.ShipSnap?
	if snap == nil then
		return nil
	end
	for _, s in snap.ships do
		if s.slot == slot then
			return s
		end
	end
	return nil
end

local function findRock(snap: CockpitSnapshot.Snapshot?, id: number): CockpitSnapshot.RockSnap?
	if snap == nil then
		return nil
	end
	for _, r in snap.rocks do
		if r.id == id then
			return r
		end
	end
	return nil
end

local function rgb(c: { number }): Color3
	return Color3.fromRGB(c[1], c[2], c[3])
end

local function makePart(kind: Tiling.BodyKind, parent: Instance): BasePart
	local p = Instance.new("Part")
	p.Anchored = true
	p.CanCollide = false
	p.CanTouch = false
	p.CanQuery = false
	p.CastShadow = false
	p.Material = Enum.Material.SmoothPlastic
	if kind == "rock" then
		p.Color = rgb(Config.COLORS.ROCK)
		p.Shape = Enum.PartType.Ball
		p.Material = Enum.Material.Slate
	elseif kind == "saucer" then
		p.Color = rgb(Config.COLORS.SAUCER)
		p.Shape = Enum.PartType.Cylinder
	elseif kind == "shot" then
		p.Color = rgb(Config.COLORS.SHOT)
		p.Shape = Enum.PartType.Ball
		p.Material = Enum.Material.Neon
	elseif kind == "saucerShot" then
		p.Color = rgb(Config.COLORS.SAUCER_SHOT)
		p.Shape = Enum.PartType.Ball
		p.Material = Enum.Material.Neon
	else
		p.Color = rgb(Config.COLORS.SHIP)
		p.Shape = Enum.PartType.Wedge
	end
	p.Transparency = 1
	p.Parent = parent
	return p
end

local function makeLabel(parent: Instance, name: string, pos: UDim2, size: UDim2, textSize: number): TextLabel
	local lbl = Instance.new("TextLabel")
	lbl.Name = name
	lbl.BackgroundTransparency = 1
	lbl.Position = pos
	lbl.Size = size
	lbl.Font = Enum.Font.Code
	lbl.TextSize = textSize
	lbl.TextColor3 = Color3.fromRGB(235, 240, 255)
	lbl.TextStrokeColor3 = Color3.fromRGB(0, 0, 0)
	lbl.TextStrokeTransparency = 0.45
	lbl.Text = ""
	lbl.Parent = parent
	return lbl
end

local function makeExplosionPart(parent: Instance): BasePart
	local p = Instance.new("Part")
	p.Anchored = true
	p.CanCollide = false
	p.CanTouch = false
	p.CanQuery = false
	p.CastShadow = false
	p.Shape = Enum.PartType.Ball
	p.Material = Enum.Material.Neon
	p.Color = rgb(Config.COLORS.EXPLOSION)
	p.Transparency = 1
	p.Parent = parent
	return p
end

local function makeCrosshairTick(parent: Instance, name: string, pos: UDim2, size: UDim2): Frame
	local f = Instance.new("Frame")
	f.Name = name
	f.AnchorPoint = Vector2.new(0.5, 0.5)
	f.Position = pos
	f.Size = size
	f.BackgroundColor3 = Color3.fromRGB(245, 250, 255)
	f.BorderSizePixel = 0
	local s = Instance.new("UIStroke")
	s.Color = Color3.fromRGB(0, 0, 0)
	s.Thickness = 1
	s.Transparency = 0.45
	s.Parent = f
	f.Parent = parent
	return f
end

local function setupSpaceBackdrop()
	pcall(function()
		local lighting: any = game:GetService("Lighting")
		lighting.ClockTime = 0
		lighting.Brightness = 1.4
		lighting.Ambient = Color3.fromRGB(85, 92, 115)
		lighting.OutdoorAmbient = Color3.fromRGB(70, 78, 100)
		lighting.FogColor = Color3.fromRGB(4, 6, 14)
		lighting.FogEnd = 450
		local existing = lighting:FindFirstChild("AsteroidsSpaceSky")
		local sky: any = existing
		if sky == nil then
			sky = Instance.new("Sky")
			sky.Name = "AsteroidsSpaceSky"
			sky.Parent = lighting
		end
		sky.CelestialBodiesShown = false
		sky.SunAngularSize = 0
		sky.MoonAngularSize = 0
		sky.StarCount = 3000
	end)
end

local function topInset(): number
	local ok, v = pcall(function(): number
		if guiService == nil then
			return Config.HUD_TOP_FALLBACK
		end
		local tl = guiService:GetGuiInset()
		if typeof(tl) == "Vector2" and tl.Y > 0 then
			return tl.Y
		end
		return Config.HUD_TOP_FALLBACK
	end)
	if ok and type(v) == "number" and v == v and v > 0 then
		return math.max(v + 8, Config.HUD_TOP_FALLBACK)
	end
	return Config.HUD_TOP_FALLBACK
end

local function applyHudInset()
	local top = topInset()
	if top == lastTopInset then
		return
	end
	lastTopInset = top
	if scoreLabel ~= nil then
		scoreLabel.Position = UDim2.fromOffset(16, top)
	end
	if livesLabel ~= nil then
		livesLabel.Position = UDim2.fromOffset(16, top + 28)
	end
	if waveLabel ~= nil then
		waveLabel.Position = UDim2.fromOffset(16, top + 54)
	end
	if allyLabel ~= nil then
		allyLabel.Position = UDim2.new(1, -236, 0, top)
	end
end

local function spawnExplosion(x: number, y: number, radius: number)
	if #explosions >= EXPLOSION_POOL_SIZE then
		table.remove(explosions, 1)
	end
	table.insert(explosions, {
		x = x,
		y = y,
		radius = radius,
		age = 0,
		maxAge = Config.EXPLOSION_SECONDS,
	})
end

local function wrapDiffHeading(from: number, to: number): number
	return (to - from + 128) % 256 - 128
end

local function makeGlow(parent: Instance, name: string, pos: UDim2, size: UDim2): Frame
	local f = Instance.new("Frame")
	f.Name = name
	f.BackgroundColor3 = rgb(Config.COLORS.GLOW)
	f.BackgroundTransparency = 1
	f.BorderSizePixel = 0
	f.Position = pos
	f.Size = size
	f.Parent = parent
	return f
end

local function enforceScriptable(cam: Camera)
	if cam.CameraType ~= Enum.CameraType.Scriptable then
		cam.CameraType = Enum.CameraType.Scriptable
	end
end

local function screenDimensions(cam: Camera?): (number, number)
	local ok, area = pcall(function(): any
		if guiService == nil then
			return nil
		end
		return guiService:GetInsetArea(Enum.ScreenInsets.None)
	end)
	local safeArea = if ok then area else nil
	local fbW = if cam ~= nil then cam.ViewportSize.X else 0
	local fbH = if cam ~= nil then cam.ViewportSize.Y else 0
	local w, h = Touch.screenSize(safeArea, fbW, fbH)
	if w <= 0 or h <= 0 then
		return FALLBACK_W, FALLBACK_H
	end
	return w, h
end

function View.start()
	if started then
		return
	end
	started = true

	local Players = game:GetService("Players")
	guiService = game:GetService("GuiService")
	userInputService = game:GetService("UserInputService")
	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")

	local initialCam = workspace.CurrentCamera
	if initialCam ~= nil then
		enforceScriptable(initialCam)
	end

	local folder = Instance.new("Folder")
	folder.Name = "AsteroidsWorld"
	folder.Parent = workspace
	worldFolder = folder

	local maxCopies = Tiling.DEFAULT.maxCopies
	local function initPool(k: Tiling.BodyKind, count: number)
		local list: { BasePart } = {}
		for _ = 1, count do
			table.insert(list, makePart(k, folder))
		end
		pools[k] = list
	end
	initPool("rock", maxCopies)
	initPool("saucer", 9)
	initPool("shot", 36)
	initPool("saucerShot", 16)
	initPool("ship", 9)

	explosionPool = {}
	for _ = 1, EXPLOSION_POOL_SIZE do
		table.insert(explosionPool, makeExplosionPart(folder))
	end
	explosions = {}
	setupSpaceBackdrop()

	local screen = Instance.new("ScreenGui")
	screen.Name = "AsteroidsHUD"
	screen.IgnoreGuiInset = true
	screen.ResetOnSpawn = false
	screen.DisplayOrder = 5
	screen.Parent = playerGui
	gui = screen

	local canopy = Instance.new("Frame")
	canopy.Name = "CanopyBorder"
	canopy.BackgroundTransparency = 1
	canopy.Size = UDim2.fromScale(1, 1)
	canopy.Parent = screen
	canopyFrame = canopy

	local stroke = Instance.new("UIStroke")
	stroke.Color = rgb(Config.COLORS.SHIELD)
	stroke.Thickness = 4
	stroke.Transparency = 1
	stroke.Parent = canopy
	shieldBorder = stroke

	scoreLabel = makeLabel(
		screen,
		"Score",
		UDim2.fromOffset(16, Config.HUD_TOP_FALLBACK),
		UDim2.fromOffset(220, 28),
		20
	)
	livesLabel = makeLabel(
		screen,
		"Lives",
		UDim2.fromOffset(16, Config.HUD_TOP_FALLBACK + 28),
		UDim2.fromOffset(220, 24),
		18
	)
	waveLabel = makeLabel(
		screen,
		"Wave",
		UDim2.fromOffset(16, Config.HUD_TOP_FALLBACK + 54),
		UDim2.fromOffset(220, 24),
		16
	)
	allyLabel = makeLabel(
		screen,
		"Ally",
		UDim2.new(1, -236, 0, Config.HUD_TOP_FALLBACK),
		UDim2.fromOffset(220, 28),
		16
	)
	applyHudInset()
	if scoreLabel ~= nil then
		scoreLabel.TextXAlignment = Enum.TextXAlignment.Left
	end
	if livesLabel ~= nil then
		livesLabel.TextXAlignment = Enum.TextXAlignment.Left
	end
	if waveLabel ~= nil then
		waveLabel.TextXAlignment = Enum.TextXAlignment.Left
	end
	if allyLabel ~= nil then
		allyLabel.TextXAlignment = Enum.TextXAlignment.Right
	end

	local crosshair = Instance.new("Frame")
	crosshair.Name = "Crosshair"
	crosshair.AnchorPoint = Vector2.new(0.5, 0.5)
	crosshair.Position = UDim2.fromScale(0.5, 0.5)
	crosshair.Size = UDim2.fromOffset(28, 28)
	crosshair.BackgroundTransparency = 1
	crosshair.BorderSizePixel = 0
	crosshair.Parent = screen
	crosshairFrame = crosshair
	crosshairParts = {
		makeCrosshairTick(crosshair, "Dot", UDim2.fromScale(0.5, 0.5), UDim2.fromOffset(3, 3)),
		makeCrosshairTick(crosshair, "Up", UDim2.new(0.5, 0, 0.5, -9), UDim2.fromOffset(2, 7)),
		makeCrosshairTick(crosshair, "Down", UDim2.new(0.5, 0, 0.5, 9), UDim2.fromOffset(2, 7)),
		makeCrosshairTick(crosshair, "Left", UDim2.new(0.5, -9, 0.5, 0), UDim2.fromOffset(7, 2)),
		makeCrosshairTick(crosshair, "Right", UDim2.new(0.5, 9, 0.5, 0), UDim2.fromOffset(7, 2)),
	}

	glowLeft = makeGlow(screen, "GlowLeft", UDim2.fromScale(0, 0), UDim2.new(0, 26, 1, 0))
	glowRight = makeGlow(screen, "GlowRight", UDim2.new(1, -26, 0, 0), UDim2.new(0, 26, 1, 0))
	glowBottom = makeGlow(screen, "GlowBottom", UDim2.new(0, 0, 1, -26), UDim2.new(1, 0, 0, 26))

	local rSize = Config.RADAR_SIZE
	local radar = Instance.new("Frame")
	radar.Name = "Radar"
	radar.BackgroundColor3 = Color3.fromRGB(10, 16, 26)
	radar.BackgroundTransparency = 0.35
	radar.AnchorPoint = Vector2.new(0.5, 0)
	radar.Position = UDim2.new(0.5, 0, 0, 14)
	radar.Size = UDim2.fromOffset(rSize, rSize)
	radar.Parent = screen
	local corner = Instance.new("UICorner")
	corner.CornerRadius = UDim.new(1, 0)
	corner.Parent = radar
	local rStroke = Instance.new("UIStroke")
	rStroke.Color = Color3.fromRGB(120, 180, 220)
	rStroke.Thickness = 2
	rStroke.Parent = radar
	radarFrame = radar

	for _ = 1, 96 do
		local dot = Instance.new("Frame")
		dot.AnchorPoint = Vector2.new(0.5, 0.5)
		dot.Size = UDim2.fromOffset(Config.RADAR_BLIP_SIZE, Config.RADAR_BLIP_SIZE)
		dot.BorderSizePixel = 0
		dot.Visible = false
		local dc = Instance.new("UICorner")
		dc.CornerRadius = UDim.new(1, 0)
		dc.Parent = dot
		dot.Parent = radar
		table.insert(radarBlips, dot)
	end

	local overlay = Instance.new("Frame")
	overlay.Name = "StatusOverlay"
	overlay.BackgroundColor3 = Color3.fromRGB(8, 12, 24)
	overlay.BackgroundTransparency = 0.45
	overlay.Size = UDim2.fromScale(1, 1)
	overlay.Visible = false
	overlay.Parent = screen
	overlayFrame = overlay

	overlayTitle = makeLabel(overlay, "Title", UDim2.fromScale(0, 0.36), UDim2.fromScale(1, 0.12), 40)
	overlayDetail = makeLabel(overlay, "Detail", UDim2.fromScale(0, 0.50), UDim2.fromScale(1, 0.08), 22)

	local buttonNames = { "rotateLeft", "rotateRight", "thrust", "fire", "hyper" }
	local labels: { [string]: string } = {
		rotateLeft = "LEFT",
		rotateRight = "RIGHT",
		thrust = "THRUST",
		fire = "FIRE",
		hyper = "HYPER",
	}
	for _, name in buttonNames do
		local f = Instance.new("Frame")
		f.Name = `Touch_{name}`
		f.BackgroundColor3 = Color3.fromRGB(30, 42, 60)
		f.BackgroundTransparency = 0.55
		f.BorderSizePixel = 0
		f.Visible = false
		local lbl = makeLabel(f, "Text", UDim2.fromScale(0, 0), UDim2.fromScale(1, 1), 13)
		lbl.Text = labels[name]
		f.Parent = screen
		touchFrames[name] = f
	end
end

local function rockRadius(size: string?): number
	if size == "large" then
		return Config.ROCK_RADIUS.large
	elseif size == "medium" then
		return Config.ROCK_RADIUS.medium
	end
	return Config.ROCK_RADIUS.small
end

local function saucerRadius(kind: string?): number
	if kind == "large" then
		return Config.SAUCER_RADIUS.large
	end
	return Config.SAUCER_RADIUS.small
end

local function updateTouchLayout(cam: Camera?)
	local showTouch = if userInputService ~= nil then userInputService.TouchEnabled else false
	local w, h = screenDimensions(cam)
	if w == lastTouchW and h == lastTouchH and showTouch == lastTouchVisible then
		return
	end
	lastTouchW = w
	lastTouchH = h
	lastTouchVisible = showTouch
	local layout = CockpitInput.touchLayout(w, h)
	for _, r in layout do
		local f: Frame? = touchFrames[r.name]
		if f ~= nil then
			f.Visible = showTouch
			f.Position = UDim2.fromOffset(r.x, r.y)
			f.Size = UDim2.fromOffset(r.w, r.h)
		end
	end
end

function View.render(
	snap: CockpitSnapshot.Snapshot,
	look: Look.Look,
	dt: number,
	localIntent: CockpitInput.Intent?
)
	if not started or worldFolder == nil or gui == nil then
		return
	end
	local safeDt = if type(dt) == "number" and dt == dt and dt > 0 then dt else 0
	elapsed += safeDt
	hitFlashTimer = math.max(0, hitFlashTimer - safeDt)

	local resetState = false
	if currSnap == nil or currSnap.mode ~= snap.mode then
		prevSnap = nil
		currSnap = snap
		snapElapsed = 0
		resetState = true
	elseif snap.seq ~= currSnap.seq then
		local prevMeSnap = findShip(currSnap, currSnap.you)
		local nextMeSnap = findShip(snap, snap.you)
		if prevMeSnap ~= nil and nextMeSnap ~= nil and prevMeSnap.state ~= nextMeSnap.state then
			prevSnap = nil
			resetState = true
		else
			prevSnap = currSnap
		end
		currSnap = snap
		snapElapsed = 0
		if prevSnap ~= nil and snap.events ~= nil then
			for _, ev in snap.events do
				if ev.kind == "RockHit" and ev.id ~= nil then
					local hitRock = findRock(prevSnap, ev.id)
					if hitRock ~= nil then
						spawnExplosion(hitRock.x, hitRock.y, rockRadius(ev.size or hitRock.size))
						if ev.by == "shot" then
							hitFlashTimer = Config.HIT_FLASH_SECONDS
						end
					end
				elseif ev.kind == "SaucerHit" and prevSnap.saucer ~= nil then
					spawnExplosion(
						prevSnap.saucer.x,
						prevSnap.saucer.y,
						saucerRadius(ev.saucer or prevSnap.saucer.kind)
					)
					if ev.by == "shot" then
						hitFlashTimer = Config.HIT_FLASH_SECONDS
					end
				end
			end
		end
	else
		snapElapsed += safeDt
	end

	if resetState then
		predictedHeading = nil
		renderedHeading = nil
		if currSnap == nil or (currSnap ~= nil and prevSnap == nil) then
			table.clear(explosions)
		end
	end

	local alpha = if prevSnap ~= nil then Look.alpha(snapElapsed, Config.SNAPSHOT_RATE) else 1
	local ticksAhead = math.min(snapElapsed * Config.SIM_TICK_RATE, Config.SHOT_EXTRAPOLATE_MAX_TICKS)
	local field: Field.Field = { width = snap.fieldW, height = snap.fieldH }
	local me = findShip(snap, snap.you)
	if me == nil then
		return
	end

	local meX, meY = me.x, me.y
	local prevMe = findShip(prevSnap, snap.you)
	if prevMe ~= nil and prevMe.state == "alive" and me.state == "alive" then
		meX, meY = CockpitSnapshot.blendPos(field, prevMe.x, prevMe.y, me.x, me.y, alpha)
	end

	local localTurn = if localIntent ~= nil then localIntent.turn else 0
	local meHeading = me.heading
	if resetState or me.state ~= "alive" or predictedHeading == nil or renderedHeading == nil then
		predictedHeading = me.heading
		renderedHeading = me.heading
		meHeading = me.heading
	else
		local pred = predictedHeading :: number
		if localTurn ~= 0 then
			pred = (pred + localTurn * Config.TURN_RATE_PER_SECOND * safeDt) % 256
			if math.abs(wrapDiffHeading(pred, me.heading)) > Config.HEADING_SNAP_THRESHOLD then
				pred = me.heading
			end
		else
			local err = wrapDiffHeading(pred, me.heading)
			if math.abs(err) > Config.HEADING_SNAP_THRESHOLD then
				pred = me.heading
			else
				local k = 1 - math.exp(-Config.HEADING_RECONCILE_RATE * safeDt)
				pred = (pred + err * k) % 256
			end
		end
		predictedHeading = pred
		local rend = renderedHeading :: number
		local rErr = wrapDiffHeading(rend, pred)
		if math.abs(rErr) > Config.HEADING_SNAP_THRESHOLD then
			rend = pred
		else
			local rk = 1 - math.exp(-Config.HEADING_SMOOTH_RATE * safeDt)
			rend = (rend + rErr * rk) % 256
		end
		renderedHeading = rend
		meHeading = rend
	end

	local cam = workspace.CurrentCamera
	if cam ~= nil then
		enforceScriptable(cam)
		cam.FieldOfView = Config.FOV
		local headingYaw = (meHeading - 64) * (2 * math.pi / 256)
		cam.CFrame = CFrame.new(0, Config.CAMERA_HEIGHT, 0)
			* CFrame.Angles(0, headingYaw + look.yaw, 0)
			* CFrame.Angles(look.pitch, 0, 0)
	end

	-- HUD text
	if scoreLabel ~= nil then
		scoreLabel.Text = `SCORE {me.score}`
	end
	if livesLabel ~= nil then
		livesLabel.Text = `LIVES {me.lives}`
	end
	if waveLabel ~= nil then
		waveLabel.Text = `WAVE {snap.wave}`
	end
	local ally: CockpitSnapshot.ShipSnap? = nil
	if snap.mode == "pair" then
		for _, s in snap.ships do
			if s.slot ~= snap.you then
				ally = s
				break
			end
		end
	end
	if allyLabel ~= nil then
		if ally ~= nil then
			allyLabel.Text = `ALLY {ally.score}  L:{ally.lives}`
			allyLabel.Visible = true
		else
			allyLabel.Visible = false
		end
	end

	local allyX, allyY, allyHeading = 0, 0, 0
	if ally ~= nil then
		allyX, allyY, allyHeading = ally.x, ally.y, ally.heading
		local prevAlly = findShip(prevSnap, ally.slot)
		if prevAlly ~= nil and prevAlly.state == "alive" and ally.state == "alive" then
			allyX, allyY = CockpitSnapshot.blendPos(field, prevAlly.x, prevAlly.y, ally.x, ally.y, alpha)
			allyHeading = CockpitSnapshot.blendHeading(prevAlly.heading, ally.heading, alpha)
		end
	end

	-- Local respawn flicker border
	local localVisible = CockpitSnapshot.flickerVisible(me.protect)
	if shieldBorder ~= nil then
		shieldBorder.Transparency = if me.protect > 0 and localVisible then 0.15 else 1
	end
	if canopyFrame ~= nil then
		canopyFrame.Visible = true
	end

	-- Bodies for Tiling (exclude viewer's own ship) and prioritized Radar blips (ally, saucer, saucerShot first)
	local bodies: { Tiling.Body } = {}
	local blips: { Radar.InputBlip } = {}
	local threats: { RearDanger.Threat } = {}

	if ally ~= nil and ally.state == "alive" then
		table.insert(bodies, {
			id = 990000 + ally.slot,
			kind = "ship",
			x = allyX,
			y = allyY,
			radius = Config.SHIP_RADIUS,
			slot = ally.slot,
		})
		table.insert(blips, { kind = "ally", x = allyX, y = allyY })
	end
	if snap.saucer ~= nil then
		local sa = snap.saucer
		local saX, saY = sa.x, sa.y
		local prevSa = if prevSnap ~= nil then prevSnap.saucer else nil
		if
			prevSa ~= nil
			and prevSa.kind == sa.kind
			and Field.distance(field, prevSa.x, prevSa.y, sa.x, sa.y) < SAUCER_BLEND_MAX_DIST
		then
			saX, saY = CockpitSnapshot.blendPos(field, prevSa.x, prevSa.y, sa.x, sa.y, alpha)
		end
		local rad = saucerRadius(sa.kind)
		table.insert(bodies, { id = 900001, kind = "saucer", x = saX, y = saY, radius = rad })
		table.insert(blips, { kind = "saucer", x = saX, y = saY })
		table.insert(threats, { kind = "saucer", x = saX, y = saY, vx = sa.vx, vy = sa.vy, radius = rad })
	end
	for i, ss in snap.saucerShots do
		local sx, sy = Field.wrap(field, ss.x + ss.vx * ticksAhead, ss.y + ss.vy * ticksAhead)
		table.insert(bodies, {
			id = 800000 + i,
			kind = "saucerShot",
			x = sx,
			y = sy,
			radius = Config.SAUCER_SHOT_RADIUS,
		})
		table.insert(blips, { kind = "saucerShot", x = sx, y = sy })
		table.insert(threats, {
			kind = "saucershot",
			x = sx,
			y = sy,
			vx = ss.vx,
			vy = ss.vy,
			radius = Config.SAUCER_SHOT_RADIUS,
		})
	end
	for _, r in snap.rocks do
		local rx, ry = r.x, r.y
		local prevR = findRock(prevSnap, r.id)
		if prevR ~= nil then
			rx, ry = CockpitSnapshot.blendPos(field, prevR.x, prevR.y, r.x, r.y, alpha)
		end
		local rad = rockRadius(r.size)
		table.insert(bodies, {
			id = r.id,
			kind = "rock",
			x = rx,
			y = ry,
			radius = rad,
			size = r.size,
		})
		table.insert(blips, { kind = "rock", x = rx, y = ry, size = r.size })
		table.insert(threats, { kind = "rock", x = rx, y = ry, vx = r.vx, vy = r.vy, radius = rad })
	end
	for i, sh in snap.shots do
		local sx, sy = Field.wrap(field, sh.x + sh.vx * ticksAhead, sh.y + sh.vy * ticksAhead)
		table.insert(bodies, { id = 700000 + i, kind = "shot", x = sx, y = sy, radius = Config.SHOT_RADIUS })
		table.insert(blips, { kind = "shot", x = sx, y = sy })
	end

	local copies = Tiling.copies(field, meX, meY, bodies)
	local used: { [Tiling.BodyKind]: number } = {
		rock = 0,
		saucer = 0,
		shot = 0,
		saucerShot = 0,
		ship = 0,
	}
	local scale = Config.SCALE
	for _, copy in copies do
		local idx = used[copy.kind] + 1
		local pool = pools[copy.kind]
		if idx <= #pool then
			used[copy.kind] = idx
			local part = pool[idx]
			local wx = copy.dx * scale
			local wz = -copy.dy * scale
			local wy = Config.BODY_Y[copy.kind] or 2.5
			local diam = math.max(0.8, copy.radius * 2 * scale)
			if copy.kind == "rock" then
				part.Size = Vector3.new(diam, diam, diam)
				local tum = Tiling.tumble(copy.id, elapsed)
				part.CFrame = CFrame.new(wx, wy, wz) * CFrame.Angles(tum.rx, tum.ry, tum.rz)
				part.Transparency = 0
			elseif copy.kind == "saucer" then
				part.Size = Vector3.new(diam * 0.45, diam, diam)
				part.CFrame = CFrame.new(wx, wy, wz) * CFrame.Angles(0, 0, math.pi / 2)
				part.Transparency = 0
			elseif copy.kind == "ship" then
				local allyShip = ally
				local allyVisible = if allyShip ~= nil
					then CockpitSnapshot.flickerVisible(allyShip.protect)
					else false
				part.Size = Vector3.new(diam * 0.7, diam * 0.45, diam * 1.1)
				local aYaw = (allyHeading - 64) * (2 * math.pi / 256)
				part.CFrame = CFrame.new(wx, wy, wz) * CFrame.Angles(0, aYaw, 0)
				part.Transparency = if allyVisible then 0 else 1
			else
				part.Size = Vector3.new(diam, diam, diam)
				part.CFrame = CFrame.new(wx, wy, wz)
				part.Transparency = 0
			end
		end
	end
	local function hideTail(k: Tiling.BodyKind)
		local pool = pools[k]
		for i = (used[k] or 0) + 1, #pool do
			pool[i].Transparency = 1
		end
	end
	hideTail("rock")
	hideTail("saucer")
	hideTail("shot")
	hideTail("saucerShot")
	hideTail("ship")

	-- Hit / explosion bursts
	local keptExplosions: { Explosion } = {}
	for _, ex in explosions do
		ex.age += safeDt
		if ex.age < ex.maxAge then
			table.insert(keptExplosions, ex)
		end
	end
	explosions = keptExplosions
	for i, part in explosionPool do
		local ex = explosions[i]
		if ex ~= nil then
			local t = math.clamp(ex.age / ex.maxAge, 0, 1)
			local dx, dy = Field.delta(field, meX, meY, ex.x, ex.y)
			local diam = math.max(1.5, ex.radius * 2 * scale * (0.5 + 1.3 * t))
			part.Size = Vector3.new(diam, diam, diam)
			part.CFrame = CFrame.new(dx * scale, Config.CAMERA_HEIGHT, -dy * scale)
			part.Transparency = 0.1 + 0.9 * t
		else
			part.Transparency = 1
		end
	end

	-- Crosshair visibility & hit flash
	if crosshairFrame ~= nil then
		local alive = me.state == "alive" and me.phase ~= "gameover"
		crosshairFrame.Visible = alive
		if alive then
			local lookingAway = math.abs(look.yaw) > 0.04 or math.abs(look.pitch) > 0.04
			local color = if hitFlashTimer > 0
				then rgb(Config.COLORS.EXPLOSION)
				else Color3.fromRGB(245, 250, 255)
			local trans = if lookingAway then 0.6 else 0.05
			for _, tick in crosshairParts do
				tick.BackgroundColor3 = color
				tick.BackgroundTransparency = trans
			end
		end
	end

	-- Safe-area HUD inset
	applyHudInset()

	-- Radar blips
	if radarFrame ~= nil then
		local projected = Radar.project(field, meX, meY, meHeading, blips)
		local half = Config.RADAR_SIZE / 2 - 6
		for i, dot in radarBlips do
			local b = projected[i]
			if b ~= nil then
				dot.Visible = true
				dot.Position = UDim2.new(0.5, math.floor(b.rx * half), 0.5, math.floor(-b.ry * half))
				if b.kind == "rock" then
					dot.BackgroundColor3 = rgb(Config.COLORS.ROCK)
				elseif b.kind == "saucer" then
					dot.BackgroundColor3 = rgb(Config.COLORS.SAUCER)
				elseif b.kind == "saucerShot" then
					dot.BackgroundColor3 = rgb(Config.COLORS.SAUCER_SHOT)
				elseif b.kind == "ally" then
					dot.BackgroundColor3 = rgb(Config.COLORS.SHIP)
				else
					dot.BackgroundColor3 = rgb(Config.COLORS.SHOT)
				end
			else
				dot.Visible = false
			end
		end
	end

	-- Rear danger glow
	local alert = RearDanger.compute(field, meX, meY, me.vx, me.vy, meHeading, threats)
	local glowAlpha = 1 - alert.intensity * 0.75
	if glowLeft ~= nil then
		glowLeft.BackgroundTransparency = if alert.side == "left" then glowAlpha else 1
	end
	if glowRight ~= nil then
		glowRight.BackgroundTransparency = if alert.side == "right" then glowAlpha else 1
	end
	if glowBottom ~= nil then
		glowBottom.BackgroundTransparency = if alert.side == "center" then glowAlpha else 1
	end

	-- Touch buttons layout (visible on touch-enabled devices, cached until size/visibility changes)
	updateTouchLayout(cam)

	-- Non-alive overlays (Rule CV4: hide View's GAME OVER when snap.outcome ~= nil)
	if overlayFrame ~= nil and overlayTitle ~= nil and overlayDetail ~= nil then
		if me.phase == "gameover" then
			if snap.outcome ~= nil then
				overlayFrame.Visible = false
			else
				overlayFrame.Visible = true
				overlayFrame.BackgroundColor3 = Color3.fromRGB(16, 8, 12)
				overlayFrame.BackgroundTransparency = 0.35
				overlayTitle.Text = "GAME OVER"
				local allyPart = if ally ~= nil then `  ALLY {ally.score}` else ""
				overlayDetail.Text = `SCORE {me.score}  WAVE {snap.wave}{allyPart}`
			end
		elseif me.state == "hyperspace" then
			overlayFrame.Visible = true
			overlayFrame.BackgroundColor3 = rgb(Config.COLORS.HYPERSPACE)
			overlayFrame.BackgroundTransparency = 0.45
			overlayTitle.Text = "HYPERSPACE"
			overlayDetail.Text = ""
		elseif me.state == "dead" then
			overlayFrame.Visible = true
			overlayFrame.BackgroundColor3 = Color3.fromRGB(8, 12, 24)
			overlayFrame.BackgroundTransparency = 0.45
			overlayTitle.Text = "RESPAWNING"
			overlayDetail.Text = `LIVES {me.lives}`
		else
			overlayFrame.Visible = false
		end
	end
end

return View
