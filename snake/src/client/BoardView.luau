--!strict
-- 3D board renderer (f0213): floor, border ring, map walls (rebuilt on mapChanged), food, and snakes.
local Maps = require("@game/ReplicatedStorage/Snake/Logic/Maps")
local SnakeView = require("@game/ReplicatedStorage/Snake/Logic/SnakeView")

export type Handle = {
	root: Folder,
	static: Folder,
	food: Folder,
	snakes: Folder,
	builtMap: number?,
}

local BoardView = {}

local function rgb(c: SnakeView.RGB): Color3
	return Color3.fromRGB(c.r, c.g, c.b)
end

local function makePart(name: string, size: Vector3, pos: Vector3, color: Color3, parent: Instance): Part
	local p = Instance.new("Part")
	p.Name = name
	p.Anchored = true
	p.CanCollide = false
	p.Size = size
	p.Position = pos
	p.Color = color
	p.Parent = parent
	return p
end

local function rebuildStatic(handle: Handle, side: number, walls: { Maps.Wall })
	handle.static:ClearAllChildren()
	local s = SnakeView.SCALE.tileSize
	local h = SnakeView.SCALE.wallHeight
	local span = side * s
	local center = span / 2

	makePart(
		"Floor",
		Vector3.new(span, 1, span),
		Vector3.new(center, -0.5, center),
		Color3.fromRGB(36, 42, 48),
		handle.static
	)

	local borderColor = Color3.fromRGB(90, 100, 118)
	makePart(
		"BorderN",
		Vector3.new(span + 2 * s, h, s),
		Vector3.new(center, h / 2, -s / 2),
		borderColor,
		handle.static
	)
	makePart(
		"BorderS",
		Vector3.new(span + 2 * s, h, s),
		Vector3.new(center, h / 2, span + s / 2),
		borderColor,
		handle.static
	)
	makePart(
		"BorderW",
		Vector3.new(s, h, span),
		Vector3.new(-s / 2, h / 2, center),
		borderColor,
		handle.static
	)
	makePart(
		"BorderE",
		Vector3.new(s, h, span),
		Vector3.new(span + s / 2, h / 2, center),
		borderColor,
		handle.static
	)

	local wallColor = Color3.fromRGB(115, 128, 148)
	for i, w in walls do
		local x0, z0 = SnakeView.world(w.x, w.y)
		if w.dir == "H" then
			local len = w.length * s
			local cx = x0 + (w.length - 1) * s / 2
			makePart(`Wall_{i}`, Vector3.new(len, h, s), Vector3.new(cx, h / 2, z0), wallColor, handle.static)
		else
			local len = w.length * s
			local cz = z0 + (w.length - 1) * s / 2
			makePart(`Wall_{i}`, Vector3.new(s, h, len), Vector3.new(x0, h / 2, cz), wallColor, handle.static)
		end
	end
end

local function attachNameTag(head: Part, name: string)
	local gui = Instance.new("BillboardGui")
	gui.Name = "NameTag"
	gui.Size = UDim2.fromOffset(120, 28)
	gui.StudsOffset = Vector3.new(0, 3.2, 0)
	gui.AlwaysOnTop = true
	gui.Parent = head

	local label = Instance.new("TextLabel")
	label.Name = "Name"
	label.Size = UDim2.fromScale(1, 1)
	label.BackgroundTransparency = 1
	label.TextScaled = true
	label.Text = name
	label.TextColor3 = Color3.fromRGB(255, 255, 255)
	label.Parent = gui
end

function BoardView.mount(parent: Instance): Handle
	local root = Instance.new("Folder")
	root.Name = "SnakeBoard"
	root.Parent = parent

	local static = Instance.new("Folder")
	static.Name = "Static"
	static.Parent = root

	local food = Instance.new("Folder")
	food.Name = "Food"
	food.Parent = root

	local snakes = Instance.new("Folder")
	snakes.Name = "Snakes"
	snakes.Parent = root

	return {
		root = root,
		static = static,
		food = food,
		snakes = snakes,
		builtMap = nil,
	}
end

function BoardView.update(handle: Handle, snap: SnakeView.Snapshot, cachedWalls: { Maps.Wall })
	if snap.mapChanged or handle.builtMap ~= snap.map then
		local walls = if snap.walls ~= nil then snap.walls else cachedWalls
		rebuildStatic(handle, snap.side, walls)
		handle.builtMap = snap.map
	end

	local s = SnakeView.SCALE.tileSize
	local h = SnakeView.SCALE.wallHeight

	handle.food:ClearAllChildren()
	local appleColor = rgb(SnakeView.FOOD_COLORS.apple)
	for _, a in snap.apples do
		local x, z = SnakeView.world(a.x, a.y)
		local p = makePart(
			"Apple",
			Vector3.new(s * 0.55, s * 0.55, s * 0.55),
			Vector3.new(x, s * 0.35, z),
			appleColor,
			handle.food
		)
		p.Shape = Enum.PartType.Ball
	end
	if snap.golden ~= nil then
		local x, z = SnakeView.world(snap.golden.x, snap.golden.y)
		local p = makePart(
			"GoldenApple",
			Vector3.new(s * 0.72, s * 0.72, s * 0.72),
			Vector3.new(x, s * 0.45, z),
			rgb(SnakeView.FOOD_COLORS.golden),
			handle.food
		)
		p.Shape = Enum.PartType.Ball
		p.Material = Enum.Material.Neon
	end
	local crumbColor = rgb(SnakeView.FOOD_COLORS.crumb)
	for _, c in snap.crumbs do
		local x, z = SnakeView.world(c.x, c.y)
		makePart(
			"Crumb",
			Vector3.new(s * 0.38, s * 0.38, s * 0.38),
			Vector3.new(x, s * 0.2, z),
			crumbColor,
			handle.food
		)
	end

	handle.snakes:ClearAllChildren()
	local parts = SnakeView.bodyParts(snap.snakes, snap.selfId)
	for _, r in parts do
		if r.state ~= "over" then
			local col = rgb(r.color)
			local alpha = if r.state == "dying" then 0.5 else 0
			for idx, tile in r.body do
				local isHead = idx == 1
				if not (isHead and not r.headVisible) then
					local x, z = SnakeView.world(tile.x, tile.y)
					local partName = if isHead then `Head_{r.id}` else `Seg_{r.id}_{idx}`
					local seg = makePart(
						partName,
						Vector3.new(s * 0.9, h, s * 0.9),
						Vector3.new(x, h / 2, z),
						col,
						handle.snakes
					)
					seg.Transparency = alpha
					if isHead and r.headVisible then
						attachNameTag(seg, r.name)
					end
				end
			end
		end
	end
end

return BoardView
