--!strict
-- Solo HUD adapter (f0213): renders length / goal, map, lives, score, banner, boost, and golden timer labels.
local SnakeView = require("@game/ReplicatedStorage/Snake/Logic/SnakeView")

export type Handle = {
	gui: ScreenGui,
	length: TextLabel,
	map: TextLabel,
	lives: TextLabel,
	score: TextLabel,
	banner: TextLabel,
	boost: TextLabel,
	golden: TextLabel,
}

local HudView = {}

local function makeLabel(
	parent: Instance,
	name: string,
	pos: UDim2,
	size: UDim2,
	textColor: Color3
): TextLabel
	local lbl = Instance.new("TextLabel")
	lbl.Name = name
	lbl.Position = pos
	lbl.Size = size
	lbl.BackgroundTransparency = 1
	lbl.TextScaled = true
	lbl.Text = ""
	lbl.TextColor3 = textColor
	lbl.Parent = parent
	return lbl
end

function HudView.mount(parent: Instance): Handle
	local gui = Instance.new("ScreenGui")
	gui.Name = "SnakeHud"
	gui.ResetOnSpawn = false
	gui.Parent = parent

	local white = Color3.fromRGB(245, 248, 252)
	local gold = Color3.fromRGB(255, 215, 70)
	local cyan = Color3.fromRGB(90, 230, 255)

	local length = makeLabel(gui, "Length", UDim2.fromOffset(16, 16), UDim2.fromOffset(180, 28), white)
	local map = makeLabel(gui, "Map", UDim2.fromOffset(16, 48), UDim2.fromOffset(180, 24), white)
	local lives = makeLabel(gui, "Lives", UDim2.fromOffset(16, 76), UDim2.fromOffset(180, 24), white)
	local score = makeLabel(gui, "Score", UDim2.fromOffset(16, 104), UDim2.fromOffset(180, 24), white)
	local golden = makeLabel(gui, "Golden", UDim2.fromOffset(16, 134), UDim2.fromOffset(180, 24), gold)
	local boost = makeLabel(gui, "Boost", UDim2.fromOffset(16, 162), UDim2.fromOffset(140, 28), cyan)
	boost.Text = "BOOST"
	boost.Visible = false

	local banner = makeLabel(gui, "Banner", UDim2.fromScale(0.25, 0.35), UDim2.fromScale(0.5, 0.14), gold)
	banner.Visible = false

	return {
		gui = gui,
		length = length,
		map = map,
		lives = lives,
		score = score,
		banner = banner,
		boost = boost,
		golden = golden,
	}
end

function HudView.update(handle: Handle, data: SnakeView.HudData)
	handle.length.Text = `Length: {data.lengthText}`
	handle.map.Text = `Map: {data.map}`
	handle.lives.Text = `Lives: {data.lives}`
	handle.score.Text = `Score: {data.score}`

	if data.banner ~= "" then
		handle.banner.Text = data.banner
		handle.banner.Visible = true
	else
		handle.banner.Text = ""
		handle.banner.Visible = false
	end

	handle.boost.Visible = data.showBoost

	if data.goldenSeconds ~= nil then
		handle.golden.Text = `Golden: {data.goldenSeconds}s`
		handle.golden.Visible = true
	else
		handle.golden.Text = ""
		handle.golden.Visible = false
	end
end

return HudView
