--!strict
-- Client adapter: the HUD as a ScreenGui over the whole screen. Hud.model of each frame's play record gives the
-- content, Hud.layout of the screen and its safe inset the sizes, and Touch.blocks the places: score top-left,
-- level top-right, a disc per life bottom-left, and the power bar bottom-right, hidden when no power is
-- running. The blaster's shots (f0100) are bars after the lives, placed by Hud.shotIcons. On a touch screen the
-- controls (d0149) are drawn where Touch.buttons puts them, and Controls hit-tests the same shapes: the steer circle
-- lower left, the look circle lower right, each with a knob where its finger pulls, and the FIRE and PICK discs left
-- of the look circle.
local GuiService = game:GetService("GuiService") :: any -- the type library lacks GetInsetArea
local Players = game:GetService("Players")
local RunService = game:GetService("RunService")
local UserInputService = game:GetService("UserInputService")

local ArcadeTouch = require("@game/ReplicatedStorage/Arcade/Logic/Touch")
local Boost = require("@game/ReplicatedStorage/Pickman/Logic/Boost")
local Hud = require("@game/ReplicatedStorage/Pickman/Logic/Hud")
local Session = require("@game/ReplicatedStorage/Pickman/Logic/Session")
local Touch = require("@game/ReplicatedStorage/Pickman/Logic/Touch")

local WHITE = Color3.fromRGB(255, 255, 255)
local YELLOW = Color3.fromRGB(255, 255, 0)
local BLUE = Color3.fromRGB(33, 33, 222)
local CYAN = Color3.fromRGB(0, 255, 255)
local GOLD = Color3.fromRGB(255, 215, 0) -- the marked walls' gold (f0126)
local BLACK = Color3.fromRGB(0, 0, 0)

local HudView = {}

local score: TextLabel? = nil
local level: TextLabel? = nil
local picks: TextLabel? = nil -- the level's finished wall picks, under the score (f0147)
local lives: Frame? = nil
local bar: Frame? = nil
local fill: Frame? = nil
local shownLives = -1
type Button = { frame: Frame, caption: TextLabel }
local fireButton: Button? = nil
local steerCircle: Frame? = nil
local lookCircle: Frame? = nil
local steerKnob: Frame? = nil
local lookKnob: Frame? = nil
local pickButton: Button? = nil
local buttonsAt: Touch.Buttons? = nil
local knobsAt: Touch.Knobs = {} -- the knobs last drawn
-- the screen size and inset of the last layout, so a change of any of them re-lays
type Key = { sw: number, sh: number, inset: Hud.Inset }
local laidFor: Key? = nil
local shots: Frame? = nil
-- f0126: the pick bar, its fill and the boon banner, made on the first frame that needs them
local pickBar: Frame? = nil
local pickFill: Frame? = nil
local banner: TextLabel? = nil
local shownShots = 0
local chevron: TextLabel? = nil -- f0143: the boost's ">>" after the shot bars, hidden until the first status
local GREY = Color3.fromRGB(90, 90, 90)

local function label(name: string, align: Enum.TextXAlignment, parent: Instance): TextLabel
	local l = Instance.new("TextLabel")
	l.Name = name
	l.BackgroundTransparency = 1
	l.Font = Enum.Font.Arcade
	l.TextColor3 = WHITE
	l.TextXAlignment = align
	l.Text = ""
	l.Parent = parent
	return l
end

-- A touch button's frame on its rectangle, its caption at the HUD's text size.
local function place(b: Button?, r: Touch.Rect, textSize: number)
	if b then
		b.frame.Size = UDim2.fromOffset(r.w, r.h)
		b.frame.Position = UDim2.fromOffset(r.x, r.y)
		b.caption.TextSize = textSize
	end
end

-- A circle's frame on its bounding square.
local function placeCircle(f: Frame?, c: Touch.Circle)
	if f then
		f.Size = UDim2.fromOffset(2 * c.r, 2 * c.r)
		f.Position = UDim2.fromOffset(c.x - c.r, c.y - c.r)
	end
end

-- Places everything for a screen of sw x sh pixels with `inset` kept free, in screen pixels.
local function lay(sw: number, sh: number, inset: Hud.Inset)
	local l = Hud.layout(sw, sh, inset)
	local blocks = Touch.blocks(l)
	if score and level then
		for _, lab in { score, level } do
			lab.TextSize = l.textSize
		end
		score.Size = UDim2.fromOffset(blocks.score.w, blocks.score.h)
		score.Position = UDim2.fromOffset(blocks.score.x, blocks.score.y)
		level.Size = UDim2.fromOffset(blocks.level.w, blocks.level.h)
		level.Position = UDim2.fromOffset(blocks.level.x, blocks.level.y)
	end
	if picks then
		local box = Hud.picksBox(blocks.score)
		picks.TextSize = l.textSize
		picks.Size = UDim2.fromOffset(box.w, box.h)
		picks.Position = UDim2.fromOffset(box.x, box.y)
	end
	if lives then
		lives.Position = UDim2.fromOffset(blocks.lives.x, blocks.lives.y)
		lives.Size = UDim2.fromOffset(blocks.lives.w, blocks.lives.h)
		local i = 0
		for _, icon in lives:GetChildren() do
			if icon:IsA("Frame") then
				icon.Size = UDim2.fromOffset(l.iconSize, l.iconSize)
				icon.Position = UDim2.fromOffset(i * (l.iconSize + l.margin), 0)
				i += 1
			end
		end
	end
	if shots and lives then
		shots.Position = lives.Position
		shots.Size = lives.Size
		local boxes = Hud.shotIcons(l, math.max(shownLives, 0), shownShots)
		for i, icon in shots:GetChildren() do
			local box = boxes[i]
			if icon:IsA("Frame") and box then
				icon.Position = UDim2.fromOffset(box.x, box.y)
				icon.Size = UDim2.fromOffset(box.w, box.h)
			end
		end
	end
	if chevron then
		local box = Hud.boostIcon(l, math.max(shownLives, 0), shownShots)
		chevron.Position = UDim2.fromOffset(blocks.lives.x + box.x, blocks.lives.y + box.y)
		chevron.Size = UDim2.fromOffset(box.w, box.h)
		chevron.TextSize = l.textSize
	end
	if bar then
		bar.Size = UDim2.fromOffset(blocks.power.w, blocks.power.h)
		bar.Position = UDim2.fromOffset(blocks.power.x, blocks.power.y)
	end
	if pickBar and banner then
		local barBox, boonBox = Hud.pickBox(l), Hud.boonBox(l)
		pickBar.Position = UDim2.fromOffset(barBox.x, barBox.y)
		pickBar.Size = UDim2.fromOffset(barBox.w, barBox.h)
		banner.Position = UDim2.fromOffset(boonBox.x, boonBox.y)
		banner.Size = UDim2.fromOffset(boonBox.w, boonBox.h)
	end
	local placed = Touch.buttons(l)
	local moved = not Touch.same(placed, buttonsAt)
	buttonsAt = placed
	placeCircle(steerCircle, placed.steer)
	placeCircle(lookCircle, placed.look)
	place(fireButton, placed.fire, l.textSize)
	place(pickButton, placed.pick, l.textSize)
	-- a refresh (a shot, a life) leaves the controls where they are, and a held knob where its thumb is; controls
	-- that moved start with their knobs at the centre (Controls lets every finger go then too)
	HudView.knobs(if moved then {} else knobsAt)
end

-- A touch button (f0110): a drawn disc with a caption. It takes no input itself: Controls hit-tests it.
local function button(name: string, caption: string, colour: Color3, parent: Instance): Button
	local f = Instance.new("Frame")
	f.Name = name
	f.Active = false
	f.Visible = UserInputService.TouchEnabled
	f.BackgroundColor3 = colour
	f.BackgroundTransparency = 0.6
	f.BorderSizePixel = 0
	local corner = Instance.new("UICorner")
	corner.CornerRadius = UDim.new(0.5, 0)
	corner.Parent = f
	local l = label("Caption", Enum.TextXAlignment.Center, f)
	l.Active = false
	l.Size = UDim2.fromScale(1, 1)
	l.Text = caption
	-- a full outline: the caption, not the colour alone, tells FIRE from PICK
	l.TextStrokeColor3 = BLACK
	l.TextStrokeTransparency = 0
	f.Parent = parent
	return { frame = f, caption = l }
end

-- A drawn circle (d0149): a translucent white disc with a white outline, taking no input. `KNOB` is a knob's share
-- of its circle's diameter.
local KNOB = 0.4
local function circle(name: string, transparency: number, parent: Instance): Frame
	local f = Instance.new("Frame")
	f.Name = name
	f.Active = false
	f.Visible = UserInputService.TouchEnabled
	f.BackgroundColor3 = WHITE
	f.BackgroundTransparency = transparency
	f.BorderSizePixel = 0
	local corner = Instance.new("UICorner")
	corner.CornerRadius = UDim.new(0.5, 0)
	corner.Parent = f
	local stroke = Instance.new("UIStroke")
	stroke.Color = WHITE
	stroke.Transparency = 0.3
	stroke.Thickness = 2
	stroke.Parent = f
	f.Parent = parent
	return f
end

-- The touch controls in screen pixels (d0149), or nil before the first layout.
function HudView.buttons(): Touch.Buttons?
	return buttonsAt
end

-- Where each circle's knob is drawn (Touch.knobs, from Controls): at the finger's pull, or back at the centre.
function HudView.knobs(k: Touch.Knobs)
	knobsAt = k
	local placed = buttonsAt
	if placed == nil then
		return
	end
	local function put(knob: Frame?, c: Touch.Circle, at: Touch.Point?)
		if knob then
			local p = at or { x = c.x, y = c.y }
			local side = 2 * c.r * KNOB
			knob.Size = UDim2.fromOffset(side, side)
			knob.Position = UDim2.fromOffset(p.x - side / 2, p.y - side / 2)
		end
	end
	put(steerKnob, placed.steer, k.steer)
	put(lookKnob, placed.look, k.look)
end

function HudView.start()
	local gui = Instance.new("ScreenGui")
	gui.Name = "Hud"
	gui.ResetOnSpawn = false
	gui.DisplayOrder = 1 -- above Flow's fade: the score and lives stay readable through a death
	-- the whole screen, origin its top-left: setting IgnoreGuiInset also sets ScreenInsets, so it goes first
	gui.IgnoreGuiInset = true
	gui.ScreenInsets = Enum.ScreenInsets.None
	gui.SafeAreaCompatibility = Enum.SafeAreaCompatibility.None
	score = label("Score", Enum.TextXAlignment.Left, gui)
	level = label("Level", Enum.TextXAlignment.Right, gui)
	local pl = label("Picks", Enum.TextXAlignment.Left, gui)
	pl.Visible = false
	picks = pl
	local lf = Instance.new("Frame")
	lf.Name = "Lives"
	lf.BackgroundTransparency = 1
	lf.Parent = gui
	lives = lf
	local sf = Instance.new("Frame")
	sf.Name = "Shots"
	sf.BackgroundTransparency = 1
	sf.Parent = gui
	shots = sf
	local ch = label("Boost", Enum.TextXAlignment.Left, gui)
	ch.Text = ">>"
	ch.Visible = false
	chevron = ch
	local b = Instance.new("Frame")
	b.Name = "Power"
	b.BackgroundColor3 = BLUE
	b.BorderSizePixel = 0
	b.Visible = false
	b.Parent = gui
	bar = b
	local f = Instance.new("Frame")
	f.Name = "Fill"
	f.BackgroundColor3 = WHITE
	f.BorderSizePixel = 0
	f.Size = UDim2.fromScale(0, 1)
	f.Parent = b
	fill = f
	-- d0149: the two circles and their knobs, drawn only (Controls hit-tests them), on touch screens only
	steerCircle = circle("Steer", 0.8, gui)
	lookCircle = circle("Look", 0.8, gui)
	steerKnob = circle("SteerKnob", 0.5, gui)
	lookKnob = circle("LookKnob", 0.5, gui)
	fireButton = button("Fire", "FIRE", CYAN, gui)
	pickButton = button("Pick", "PICK", GOLD, gui) -- f0126: a wall pick, gold as the walls it picks
	gui.Parent = (Players.LocalPlayer :: Player):WaitForChild("PlayerGui")
	local camera = workspace.CurrentCamera :: Camera
	-- polled: the first frames can report an empty area, and a half turn swaps the side insets without
	-- changing ViewportSize
	RunService:BindToRenderStep("PickmanHud", Enum.RenderPriority.Last.Value, function()
		local none = GuiService:GetInsetArea(Enum.ScreenInsets.None)
		local core = GuiService:GetInsetArea(Enum.ScreenInsets.CoreUISafeInsets)
		local sw, sh = ArcadeTouch.screenSize(none, camera.ViewportSize.X, camera.ViewportSize.Y)
		local inset = Hud.safeInset(none, core)
		local last = laidFor
		if
			last == nil
			or last.sw ~= sw
			or last.sh ~= sh
			or last.inset.top ~= inset.top
			or last.inset.bottom ~= inset.bottom
			or last.inset.left ~= inset.left
			or last.inset.right ~= inset.right
		then
			laidFor = { sw = sw, sh = sh, inset = inset }
			lay(sw, sh, inset)
		end
	end)
end

function HudView.show(play: Session.PlayFrame)
	local m = Hud.model(play)
	if score and level then
		score.Text = m.score
		level.Text = m.level
	end
	if picks then
		picks.Visible = m.picks ~= nil
		picks.Text = m.picks or ""
	end
	if lives and m.lives ~= shownLives then
		shownLives = m.lives
		lives:ClearAllChildren()
		for _ = 1, m.lives do
			local disc = Instance.new("Frame")
			disc.BackgroundColor3 = YELLOW
			disc.BorderSizePixel = 0
			local corner = Instance.new("UICorner")
			corner.CornerRadius = UDim.new(0.5, 0)
			corner.Parent = disc
			disc.Parent = lives
		end
		local last = laidFor
		if last then
			lay(last.sw, last.sh, last.inset)
		end
	end
	if bar and fill then
		bar.Visible = m.power > 0
		fill.Size = UDim2.fromScale(m.power, 1)
	end
end

-- f0143: the boost's chevron after the shot bars: yellow when a boost is ready, white while boosting, grey while it
-- cools down. It stays hidden until the first status.
function HudView.boost(status: Boost.Status)
	local c = chevron
	if c == nil then
		return
	end
	c.Visible = true
	c.TextColor3 = if status == "ready" then YELLOW elseif status == "boosting" then WHITE else GREY
end

-- f0126: the pick under way as a gold bar filling up, and the boon a finished pick granted as a banner.
function HudView.pick(pick: Session.Pick?, boon: Session.BoonGrant?, tick: number)
	local gui = if lives then lives.Parent else nil
	if gui == nil then
		return
	end
	if pickBar == nil then
		local b = Instance.new("Frame")
		b.Name = "PickBar"
		b.BackgroundColor3 = Color3.fromRGB(60, 45, 0)
		b.BorderSizePixel = 0
		local f = Instance.new("Frame")
		f.Name = "Fill"
		f.BackgroundColor3 = GOLD
		f.BorderSizePixel = 0
		f.Parent = b
		b.Parent = gui
		pickBar, pickFill = b, f
		local l = Instance.new("TextLabel")
		l.Name = "Boon"
		l.BackgroundTransparency = 1
		l.TextScaled = true
		l.Font = Enum.Font.Arcade
		l.TextColor3 = GOLD
		l.Parent = gui
		banner = l
		local last = laidFor
		if last then
			lay(last.sw, last.sh, last.inset)
		end
	end
	local share = Hud.pickProgress(pick, tick)
	local b, f, l = pickBar :: Frame, pickFill :: Frame, banner :: TextLabel
	b.Visible = share ~= nil
	f.Size = UDim2.fromScale(share or 0, 1)
	local text = Hud.boonBanner(boon, tick)
	l.Visible = text ~= nil
	l.Text = text or ""
end

-- The shots held, from the frame (nil before a server that sends them: none).
function HudView.shots(n: number?)
	local count = n or 0
	if shots == nil or count == shownShots then
		return
	end
	shownShots = count
	shots:ClearAllChildren()
	for _ = 1, count do
		local icon = Instance.new("Frame")
		icon.BackgroundColor3 = CYAN
		icon.BorderSizePixel = 0
		icon.Parent = shots
	end
	local last = laidFor
	if last then
		lay(last.sw, last.sh, last.inset)
	end
end

return HudView
