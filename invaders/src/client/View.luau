--!strict
-- Invaders client view adapter (f0218): pooled 3-D rendering (zero Instance.new per frame),
-- cannon-seat camera, HUD, top-down radar, visual-only touch overlay, FlyOff animation, and
-- 4-note march beat. Zero load-time side effects; everything runs in start().
local BeatCue = require("@game/ReplicatedStorage/Invaders/Logic/BeatCue")
local CannonInput = require("@game/ReplicatedStorage/Invaders/Logic/CannonInput")
local CannonSnapshot = require("@game/ReplicatedStorage/Invaders/Logic/CannonSnapshot")
local Config = require("@game/ReplicatedStorage/Invaders/Config")
local FieldRadar = require("@game/ReplicatedStorage/Invaders/Logic/FieldRadar")
local Touch = require("@game/ReplicatedStorage/Arcade/Logic/Touch")

local ALIEN_POOL = 110
local BUNKER_POOL = 384
local FLYER_POOL = 80
local FLY_OFF_POOL = 80
local SHOT_POOL = 16
local RADAR_DOT_POOL = 140
local FLY_OFF_SECONDS = 0.75
local NOTE_PITCH = { 0.85, 0.95, 1.05, 1.15 }

type SavedAlien = { x: number, y: number, z: number, sx: number, sy: number, sz: number, color: Color3 }
type FlyOffAnim = {
	player: number,
	elapsed: number,
	aliens: { SavedAlien },
}

local View = {}
local started = false

local alienParts: { BasePart } = {}
local bunkerParts: { BasePart } = {}
local flyerParts: { BasePart } = {}
local flyOffParts: { BasePart } = {}
local shotParts: { BasePart } = {}
local cannonParts: { BasePart } = {}
local mysteryPart: BasePart? = nil
local radarDots: { Frame } = {}
local statsLabel: TextLabel? = nil
local beatSound: Sound? = nil
local touchFrames: { [string]: Frame } = {}
local lastTouchW = -1
local lastTouchH = -1
local guiService: GuiService? = nil

local beatState = BeatCue.new(1)
local lastSeq = -1
local lastAliens: { [number]: { SavedAlien } } = {}
local flyOffAnims: { FlyOffAnim } = {}

local function makePart(name: string, parent: Instance, color: Color3): Part
	local p = Instance.new("Part")
	p.Name = name
	p.Anchored = true
	p.CanCollide = false
	p.Transparency = 1
	p.Color = color
	p.Size = Vector3.new(1, 1, 1)
	p.Position = Vector3.new(0, 0, 0)
	p.Parent = parent
	return p
end

local function makeDot(index: number, parent: Instance): Frame
	local f = Instance.new("Frame")
	f.Name = `Dot{index}`
	f.Size = UDim2.fromOffset(4, 4)
	f.Position = UDim2.fromScale(0, 0)
	f.Visible = false
	f.BorderSizePixel = 0
	f.Parent = parent
	return f
end

local function hideParts(list: { BasePart }, fromIndex: number)
	for i = fromIndex, #list do
		list[i].Transparency = 1
	end
end

local function boxToTransform(
	x0: number,
	d0: number,
	x1: number,
	d1: number,
	y: number,
	h: number
): (CFrame, Vector3)
	local cx = (x0 + x1) * 0.5
	local cd = (d0 + d1) * 0.5
	local wx, wy, wz = FieldRadar.toWorld(cx, cd, y)
	local sx = math.max(0.25, math.abs(x1 - x0) * FieldRadar.SCALE)
	local sz = math.max(0.25, math.abs(d1 - d0) * FieldRadar.SCALE)
	return CFrame.new(wx, wy, wz), Vector3.new(sx, h, sz)
end

local function currentTouchSize(): (number, number)
	local svc = guiService
	local safeArea: any = nil
	if svc ~= nil then
		local ok, area = pcall(function(): any
			return svc:GetInsetArea(Enum.ScreenInsets.None)
		end)
		if ok then
			safeArea = area
		end
	end
	local cam = workspace.CurrentCamera
	local fbW = if cam ~= nil then cam.ViewportSize.X else 844
	local fbH = if cam ~= nil then cam.ViewportSize.Y else 390
	local w, h = Touch.screenSize(safeArea, fbW, fbH)
	if w <= 0 or h <= 0 then
		return 844, 390
	end
	return w, h
end

local function syncTouchLayout()
	if next(touchFrames) == nil then
		return
	end
	local w, h = currentTouchSize()
	if w == lastTouchW and h == lastTouchH then
		return
	end
	lastTouchW = w
	lastTouchH = h
	for _, r in CannonInput.touchLayout(w, h) do
		local frame: Frame? = touchFrames[r.name]
		if frame ~= nil then
			frame.Position = UDim2.fromOffset(r.x, r.y)
			frame.Size = UDim2.fromOffset(r.w, r.h)
		end
	end
end

local function buildTouchOverlay(playerGui: Instance)
	local gui = Instance.new("ScreenGui")
	gui.Name = "InvadersTouch"
	gui.ResetOnSpawn = false
	gui.IgnoreGuiInset = true
	local w, h = currentTouchSize()
	lastTouchW = w
	lastTouchH = h
	for _, r in CannonInput.touchLayout(w, h) do
		local frame = Instance.new("Frame")
		frame.Name = r.name
		frame.Position = UDim2.fromOffset(r.x, r.y)
		frame.Size = UDim2.fromOffset(r.w, r.h)
		frame.BackgroundTransparency = 0.45
		frame.Visible = true
		if r.name == "fire" then
			local corner = Instance.new("UICorner")
			corner.CornerRadius = UDim.new(0.5, 0)
			corner.Parent = frame
		end
		local label = Instance.new("TextLabel")
		label.Name = "Label"
		label.Size = UDim2.fromScale(1, 1)
		label.BackgroundTransparency = 1
		label.Text = string.upper(r.name)
		label.Font = Enum.Font.GothamBold
		label.TextScaled = true
		label.Parent = frame
		frame.Parent = gui
		touchFrames[r.name] = frame
	end
	gui.Parent = playerGui
end

function View.start()
	if started then
		return
	end
	started = true

	local GuiService = game:GetService("GuiService")
	local Players = game:GetService("Players")
	local SoundService = game:GetService("SoundService")
	guiService = GuiService
	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")

	local folder = Instance.new("Folder")
	folder.Name = "InvadersWorld"
	folder.Parent = workspace

	local ground = makePart("Ground", folder, Config.GROUND_COLOR)
	ground.Transparency = 0
	ground.Size = Vector3.new(
		FieldRadar.FIELD_WIDTH * FieldRadar.SCALE + 16,
		1,
		FieldRadar.PAIR_DEPTH * FieldRadar.SCALE + 24
	)
	ground.CFrame = CFrame.new(0, -0.5, -FieldRadar.PAIR_DEPTH * FieldRadar.SCALE * 0.5)

	for i = 1, ALIEN_POOL do
		table.insert(alienParts, makePart(`Alien{i}`, folder, Config.ROW_COLORS[1]))
	end
	for i = 1, BUNKER_POOL do
		table.insert(bunkerParts, makePart(`Bunker{i}`, folder, Config.BUNKER_COLOR))
	end
	for i = 1, FLYER_POOL do
		table.insert(flyerParts, makePart(`Flyer{i}`, folder, Config.ROW_COLORS[5]))
	end
	for i = 1, FLY_OFF_POOL do
		table.insert(flyOffParts, makePart(`FlyOff{i}`, folder, Config.ROW_COLORS[5]))
	end
	for i = 1, SHOT_POOL do
		table.insert(shotParts, makePart(`Shot{i}`, folder, Config.SHOT_COLOR))
	end
	for i = 1, 2 do
		local color = if i == 1 then Config.CANNON_COLOR else Config.ALLY_COLOR
		table.insert(cannonParts, makePart(`Cannon{i}`, folder, color))
	end
	mysteryPart = makePart("Mystery", folder, Config.MYSTERY_COLOR)

	local hud = Instance.new("ScreenGui")
	hud.Name = "InvadersHUD"
	hud.ResetOnSpawn = false
	local stats = Instance.new("TextLabel")
	stats.Name = "Stats"
	stats.Size = UDim2.fromOffset(320, 36)
	stats.Position = UDim2.fromOffset(12, 12)
	stats.BackgroundTransparency = 0.4
	stats.Font = Enum.Font.GothamBold
	stats.TextScaled = true
	stats.TextXAlignment = Enum.TextXAlignment.Left
	stats.Text = "SCORE 0  LIVES 3  WAVE 1"
	stats.Parent = hud
	hud.Parent = playerGui
	statsLabel = stats

	local radar = Instance.new("ScreenGui")
	radar.Name = "InvadersRadar"
	radar.ResetOnSpawn = false
	local field = Instance.new("Frame")
	field.Name = "Field"
	field.Size = UDim2.fromOffset(120, 140)
	field.Position = UDim2.new(1, -132, 0, 12)
	field.BackgroundTransparency = 0.35
	field.Parent = radar
	for i = 1, RADAR_DOT_POOL do
		table.insert(radarDots, makeDot(i, field))
	end
	radar.Parent = playerGui

	buildTouchOverlay(playerGui)

	local sound = Instance.new("Sound")
	sound.Name = "MarchBeat"
	sound.SoundId = Config.BEAT_SOUND_ID
	sound.Volume = 0.5
	sound.Parent = SoundService
	beatSound = sound
end

local function placeRadarDot(
	dotIndex: number,
	x: number,
	d: number,
	fieldWidth: number,
	fieldDepth: number,
	color: Color3,
	sizePx: number
): number
	if dotIndex > #radarDots then
		return dotIndex
	end
	local u, v = FieldRadar.radarNorm(x, d, fieldWidth, fieldDepth)
	local dot = radarDots[dotIndex]
	dot.Position = UDim2.fromScale(u, v)
	dot.Size = UDim2.fromOffset(sizePx, sizePx)
	dot.BackgroundColor3 = color
	dot.Visible = true
	return dotIndex + 1
end

local function triggerFlyOff(player: number)
	local saved = lastAliens[player]
	if saved == nil or #saved == 0 then
		return
	end
	table.insert(flyOffAnims, {
		player = player,
		elapsed = 0,
		aliens = saved,
	})
	lastAliens[player] = nil
end

local function updateFlyOffs(dt: number)
	local partIdx = 1
	local kept: { FlyOffAnim } = {}
	for _, anim in flyOffAnims do
		anim.elapsed += if dt > 0 then dt else 0
		if anim.elapsed < FLY_OFF_SECONDS then
			local progress = math.clamp(anim.elapsed / FLY_OFF_SECONDS, 0, 1)
			local dirX = if anim.player == 2 then 1 else -1
			local dirZ = if anim.player == 2 then -1 else 1
			for _, a in anim.aliens do
				if partIdx <= #flyOffParts then
					local part = flyOffParts[partIdx]
					part.CFrame = CFrame.new(
						a.x + dirX * progress * 18,
						a.y + progress * 24,
						a.z + dirZ * progress * 18
					)
					part.Size = Vector3.new(a.sx, a.sy, a.sz)
					part.Color = a.color
					part.Transparency = progress
					partIdx += 1
				end
			end
			table.insert(kept, anim)
		end
	end
	flyOffAnims = kept
	hideParts(flyOffParts, partIdx)
end

function View.render(snap: CannonSnapshot.Snapshot, dt: number)
	if not started then
		return
	end
	syncTouchLayout()
	local safeDt = if type(dt) == "number" and dt == dt and dt > 0 then dt else 0

	if beatState.viewer ~= snap.you then
		beatState = BeatCue.new(snap.you)
	end
	BeatCue.tick(beatState, safeDt)

	if snap.seq ~= lastSeq then
		lastSeq = snap.seq
		local cues = BeatCue.apply(beatState, snap.events :: any)
		for _, cue in cues do
			if cue.kind == "beat" and beatSound ~= nil then
				local noteIdx = cue.note or 1
				local pitch = NOTE_PITCH[noteIdx] or 1
				local rate = cue.rate or 1
				beatSound.PlaybackSpeed = Config.BEAT_BASE_PITCH * pitch * rate
				beatSound:Play()
			elseif cue.kind == "flyOff" and cue.player ~= nil then
				triggerFlyOff(cue.player)
			end
		end
	end

	local w = snap.fieldWidth
	local d = snap.fieldDepth
	local viewerSide = snap.sides[1]
	for _, side in snap.sides do
		if side.player == snap.you then
			viewerSide = side
			break
		end
	end

	-- Camera follows the viewer's cannon
	local cam = workspace.CurrentCamera
	if cam ~= nil and viewerSide ~= nil then
		local frame = FieldRadar.cameraFrame(viewerSide.cannon, w)
		cam.FieldOfView = Config.CAMERA_FOV
		cam.CFrame = CFrame.lookAt(
			Vector3.new(frame.px, frame.py, frame.pz),
			Vector3.new(frame.tx, frame.ty, frame.tz)
		)
	end

	-- HUD stats
	if statsLabel ~= nil and viewerSide ~= nil then
		statsLabel.Text = `SCORE {viewerSide.score}  LIVES {viewerSide.lives}  WAVE {snap.wave}`
	end

	local alienIdx = 1
	local bunkerIdx = 1
	local shotIdx = 1
	local dotIdx = 1

	for sIdx, side in snap.sides do
		local cPart: BasePart? = cannonParts[sIdx]
		if cPart ~= nil then
			if side.out then
				cPart.Transparency = 1
			else
				local cd = if side.mirrored then d - 4 else 4
				local cx, cy, cz = FieldRadar.toWorld(side.cannon, cd, 1)
				cPart.CFrame = CFrame.new(cx, cy, cz)
				cPart.Size = Vector3.new(12 * FieldRadar.SCALE, 2, 8 * FieldRadar.SCALE)
				cPart.Color = if side.player == snap.you then Config.CANNON_COLOR else Config.ALLY_COLOR
				cPart.Transparency = 0
				dotIdx = placeRadarDot(
					dotIdx,
					side.cannon,
					cd,
					w,
					d,
					if side.player == snap.you then Config.CANNON_COLOR else Config.ALLY_COLOR,
					5
				)
			end
		end

		-- Aliens (capture latest visible positions for FlyOff animation before side.out)
		local f = side.formation
		local captured: { SavedAlien } = {}
		local k = 1
		for row = 1, f.rows do
			local rowColor = Config.ROW_COLORS[math.clamp(row, 1, #Config.ROW_COLORS)]
			for col = 1, f.cols do
				local isLive = string.byte(side.alive, k) == 49
				k += 1
				if isLive then
					local ax0, ad0, ax1, ad1 = CannonSnapshot.alienBox(side, row, col, w, d)
					local cf, sz = boxToTransform(ax0, ad0, ax1, ad1, 2.2, 2.0)
					if alienIdx <= #alienParts then
						local part = alienParts[alienIdx]
						part.CFrame = cf
						part.Size = sz
						part.Color = rowColor
						part.Transparency = 0
						alienIdx += 1
					end
					if not side.out then
						table.insert(captured, {
							x = cf.Position.X,
							y = cf.Position.Y,
							z = cf.Position.Z,
							sx = sz.X,
							sy = sz.Y,
							sz = sz.Z,
							color = rowColor,
						})
					end
					dotIdx = placeRadarDot(dotIdx, (ax0 + ax1) * 0.5, (ad0 + ad1) * 0.5, w, d, rowColor, 3)
				end
			end
		end
		if not side.out and #captured > 0 then
			lastAliens[side.player] = captured
		end

		-- Bunkers
		local bk = 1
		for bunker = 1, #side.bunkerLefts do
			local hasBlocks = false
			for row = 1, side.bunkerRows do
				for col = 1, side.bunkerCols do
					local present = string.byte(side.blocks, bk) == 49
					bk += 1
					if present then
						hasBlocks = true
						if bunkerIdx <= #bunkerParts then
							local bx0, bd0, bx1, bd1 =
								CannonSnapshot.bunkerBlockBox(side, bunker, row, col, w, d)
							local cf, sz = boxToTransform(bx0, bd0, bx1, bd1, 1.0, 2.0)
							local part = bunkerParts[bunkerIdx]
							part.CFrame = cf
							part.Size = sz
							part.Color = Config.BUNKER_COLOR
							part.Transparency = 0
							bunkerIdx += 1
						end
					end
				end
			end
			-- One summary radar dot per bunker that still has blocks
			local left = side.bunkerLefts[bunker]
			if left ~= nil and hasBlocks then
				local rx = if side.mirrored
					then w - (left + side.bunkerCols * side.bunkerBlock * 0.5)
					else left + side.bunkerCols * side.bunkerBlock * 0.5
				local rd = if side.mirrored
					then d - (side.bunkerNear + side.bunkerRows * side.bunkerBlock * 0.5)
					else side.bunkerNear + side.bunkerRows * side.bunkerBlock * 0.5
				dotIdx = placeRadarDot(dotIdx, rx, rd, w, d, Config.BUNKER_COLOR, 4)
			end
		end

		-- Player shot
		if side.shot ~= nil and shotIdx <= #shotParts then
			local sx, sy, sz = FieldRadar.toWorld(side.shot.x, side.shot.d, 1.2)
			local part = shotParts[shotIdx]
			part.CFrame = CFrame.new(sx, sy, sz)
			part.Size = Vector3.new(0.4, 0.4, 1.8)
			part.Color = Config.SHOT_COLOR
			part.Transparency = 0
			shotIdx += 1
			dotIdx = placeRadarDot(dotIdx, side.shot.x, side.shot.d, w, d, Config.SHOT_COLOR, 3)
		end

		-- Alien bombs
		for _, bomb in side.bombs do
			if shotIdx <= #shotParts then
				local bx, by, bz = FieldRadar.toWorld(bomb.x, bomb.d, 1.2)
				local part = shotParts[shotIdx]
				part.CFrame = CFrame.new(bx, by, bz)
				part.Size = Vector3.new(0.5, 0.5, 1.2)
				part.Color = Config.BOMB_COLOR
				part.Transparency = 0
				shotIdx += 1
			end
			dotIdx = placeRadarDot(dotIdx, bomb.x, bomb.d, w, d, Config.BOMB_COLOR, 3)
		end
	end

	-- Flyers (already in viewer frame)
	local flyerIdx = 1
	for _, fl in snap.flyers do
		local rowColor = Config.ROW_COLORS[math.clamp(fl.row, 1, #Config.ROW_COLORS)]
		if flyerIdx <= #flyerParts then
			local cf, sz = boxToTransform(fl.x0, fl.d0, fl.x1, fl.d1, 2.8, 2.0)
			local part = flyerParts[flyerIdx]
			part.CFrame = cf
			part.Size = sz
			part.Color = rowColor
			part.Transparency = 0
			flyerIdx += 1
		end
		dotIdx = placeRadarDot(dotIdx, (fl.x0 + fl.x1) * 0.5, (fl.d0 + fl.d1) * 0.5, w, d, rowColor, 3)
	end

	-- Mystery ship
	if mysteryPart ~= nil then
		if snap.mystery ~= nil then
			local ms = snap.mystery
			local cf, sz = boxToTransform(ms.x, ms.d, ms.x + ms.width, ms.d + ms.depth, 3.0, 2.0)
			mysteryPart.CFrame = cf
			mysteryPart.Size = sz
			mysteryPart.Color = Config.MYSTERY_COLOR
			mysteryPart.Transparency = 0
			dotIdx = placeRadarDot(
				dotIdx,
				ms.x + ms.width * 0.5,
				ms.d + ms.depth * 0.5,
				w,
				d,
				Config.MYSTERY_COLOR,
				4
			)
		else
			mysteryPart.Transparency = 1
		end
	end

	hideParts(alienParts, alienIdx)
	hideParts(bunkerParts, bunkerIdx)
	hideParts(flyerParts, flyerIdx)
	hideParts(shotParts, shotIdx)
	for i = dotIdx, #radarDots do
		radarDots[i].Visible = false
	end

	updateFlyOffs(safeDt)
end

return View
