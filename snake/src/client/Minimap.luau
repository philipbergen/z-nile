--!strict
-- Top-right minimap adapter (f0213): renders normalized SnakeView.MinimapData.
local SnakeView = require("@game/ReplicatedStorage/Snake/Logic/SnakeView")

export type Handle = {
	gui: ScreenGui,
	content: Frame,
}

local Minimap = {}

local function rgb(c: SnakeView.RGB): Color3
	return Color3.fromRGB(c.r, c.g, c.b)
end

local function makeBox(
	parent: Instance,
	name: string,
	x: number,
	y: number,
	w: number,
	h: number,
	color: Color3
): Frame
	local f = Instance.new("Frame")
	f.Name = name
	f.BorderSizePixel = 0
	f.Position = UDim2.fromScale(x, y)
	f.Size = UDim2.fromScale(w, h)
	f.BackgroundColor3 = color
	f.Parent = parent
	return f
end

function Minimap.mount(parent: Instance): Handle
	local gui = Instance.new("ScreenGui")
	gui.Name = "SnakeMinimap"
	gui.ResetOnSpawn = false
	gui.Parent = parent

	local frame = Instance.new("Frame")
	frame.Name = "Map"
	frame.Position = UDim2.new(1, -196, 0, 16)
	frame.Size = UDim2.fromOffset(180, 180)
	frame.BackgroundColor3 = Color3.fromRGB(18, 22, 28)
	frame.BackgroundTransparency = 0.25
	frame.BorderSizePixel = 1
	frame.Parent = gui

	local content = Instance.new("Frame")
	content.Name = "Content"
	content.Size = UDim2.fromScale(1, 1)
	content.BackgroundTransparency = 1
	content.Parent = frame

	return {
		gui = gui,
		content = content,
	}
end

function Minimap.update(handle: Handle, data: SnakeView.MinimapData)
	local content = handle.content
	content:ClearAllChildren()

	local wallColor = Color3.fromRGB(140, 152, 170)
	for i, w in data.walls do
		makeBox(content, `Wall_{i}`, w.x, w.y, w.w, w.h, wallColor)
	end

	local appleColor = rgb(SnakeView.FOOD_COLORS.apple)
	for i, a in data.apples do
		makeBox(content, `Apple_{i}`, a.x - 0.02, a.y - 0.02, 0.04, 0.04, appleColor)
	end

	if data.golden ~= nil then
		local sz = 0.03 + 0.03 * data.golden.fraction
		makeBox(
			content,
			"Golden",
			data.golden.x - sz / 2,
			data.golden.y - sz / 2,
			sz,
			sz,
			rgb(SnakeView.FOOD_COLORS.golden)
		)
	end

	local crumbColor = rgb(SnakeView.FOOD_COLORS.crumb)
	for i, c in data.crumbs do
		makeBox(content, `Crumb_{i}`, c.x - 0.015, c.y - 0.015, 0.03, 0.03, crumbColor)
	end

	local HEADING_OFFSET: { [string]: { dx: number, dy: number } } = {
		N = { dx = 0, dy = -0.03 },
		S = { dx = 0, dy = 0.03 },
		E = { dx = 0.03, dy = 0 },
		W = { dx = -0.03, dy = 0 },
	}
	local headingColor = Color3.fromRGB(255, 255, 255)

	for _, s in data.snakes do
		if s.state ~= "over" then
			local col = rgb(s.color)
			for idx, pt in s.body do
				local sz = if idx == 1 and s.isSelf then 0.055 else 0.04
				local f = makeBox(content, `Snake_{s.id}_{idx}`, pt.x - sz / 2, pt.y - sz / 2, sz, sz, col)
				if s.state == "dying" then
					f.BackgroundTransparency = 0.5
				end
			end
			if s.isSelf and #s.body > 0 then
				local off = HEADING_OFFSET[s.heading]
				if off ~= nil then
					local head = s.body[1]
					local sz = 0.025
					local pip = makeBox(
						content,
						"SelfHeading",
						head.x + off.dx - sz / 2,
						head.y + off.dy - sz / 2,
						sz,
						sz,
						headingColor
					)
					if s.state == "dying" then
						pip.BackgroundTransparency = 0.5
					end
				end
			end
		end
	end
end

return Minimap
