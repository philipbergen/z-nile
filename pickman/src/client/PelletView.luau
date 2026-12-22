--!strict
-- Client adapter: one ball per pellet slot, shown or hidden from each frame's pellets code, with the
-- power pellets pulsing. Where and how big is View's; what is eaten is the server's.
local RunService = game:GetService("RunService")

local Maze = require("@game/ReplicatedStorage/Pickman/Logic/Maze")
local Pellets = require("@game/ReplicatedStorage/Pickman/Logic/Pellets")
local View = require("@game/ReplicatedStorage/Pickman/Logic/View")

local COLOR = Color3.fromRGB(255, 184, 174)
local GLOW_COLOR = Color3.fromRGB(View.PILL_GLOW.color.r, View.PILL_GLOW.color.g, View.PILL_GLOW.color.b)

export type Handle = {
	maze: Maze.Maze,
	slots: { Pellets.Slot },
	parts: { BasePart },
	power: { BasePart },
	beacons: { [number]: BasePart },
	glowRegions: { View.PillGlowRegion }, -- f0236: regular-pill regions in deterministic order
	glows: { BasePart }, -- parallel to glowRegions, parented in sibling PillGlows model
	shown: { [number]: boolean },
	glowShown: { number }, -- parallel to glowRegions: last written transparency (1 = hidden)
	present: { boolean },
	code: string?,
}

local PelletView = {}

local current: Handle? = nil -- the pellets being pulsed: the latest built

function PelletView.build(m: Maze.Maze, parent: Instance): Handle
	local model = Instance.new("Model")
	model.Name = "Pellets"
	local slots = Pellets.slots(m)
	local glowRegions = View.pillGlowRegions(slots)
	local h: Handle = {
		maze = m,
		slots = slots,
		parts = {},
		power = {},
		beacons = {},
		glowRegions = glowRegions,
		glows = {},
		shown = {},
		glowShown = {},
		present = {},
		code = nil,
	}
	for i, slot in slots do
		local spot = View.pellet(slot)
		local p = Instance.new("Part")
		p.Name = slot.kind
		p.Shape = Enum.PartType.Ball
		p.Anchored = true
		p.CanCollide = false
		p.CanQuery = false
		p.CanTouch = false
		p.CastShadow = false
		p.Material = Enum.Material.Neon
		p.Color = COLOR
		p.Size = Vector3.one * spot.diameter
		p.Position = Vector3.new(spot.x, spot.y, spot.z)
		p.Parent = model
		h.parts[i] = p
		if slot.kind == "power" then
			table.insert(h.power, p)
			local spec = View.beacon(slot)
			local b = Instance.new("Part")
			b.Name = "Beacon"
			b.Anchored = true
			b.CanCollide = false
			b.CanQuery = false
			b.CanTouch = false
			b.CastShadow = false
			b.Material = Enum.Material.Neon
			b.Color = COLOR
			b.Size = Vector3.new(spec.width, spec.height, spec.width)
			b.Position = Vector3.new(spec.x, spec.y, spec.z)
			b.Transparency = 1
			b.Parent = model
			h.beacons[i] = b
			h.shown[i] = false
		end
	end
	model.Parent = parent
	local glowModel = Instance.new("Model")
	glowModel.Name = "PillGlows"
	for i, region in glowRegions do
		local glow = Instance.new("Part")
		glow.Name = "PillGlow"
		glow.Anchored = true
		glow.CanCollide = false
		glow.CanQuery = false
		glow.CanTouch = false
		glow.CastShadow = false
		glow.Material = Enum.Material.Neon
		glow.Color = GLOW_COLOR
		glow.Size = Vector3.new(region.width, region.height, region.depth)
		glow.Position = Vector3.new(region.x, region.y, region.z)
		glow.Transparency = 1
		glow.Parent = glowModel
		h.glows[i] = glow
		h.glowShown[i] = 1
	end
	glowModel.Parent = parent
	current = h
	return h
end

-- Shows exactly the pellets the code says are left; a repeat of the last code costs nothing.
function PelletView.show(h: Handle, code: string)
	if code == h.code then
		return
	end
	local present = Pellets.decode(h.maze, code)
	for i, on in present do
		h.parts[i].Transparency = if on then 0 else 1
	end
	h.present = present
	h.code = code
end

function PelletView.start(eye: () -> number?, pose: () -> View.Pose?)
	local started = os.clock()
	RunService.RenderStepped:Connect(function()
		local h = current
		if h == nil then
			return
		end
		local size = Vector3.one * (View.PELLET.power * View.pulse("power", os.clock() - started))
		for _, p in h.power do
			p.Size = size
		end
		local elevated = View.elevated(eye())
		local at = pose()
		local lit = View.beacons(h.slots, h.present, elevated, at)
		for i, on in lit do
			if h.shown[i] ~= on then
				h.shown[i] = on
				h.beacons[i].Transparency = if on then View.BEACON.transparency else 1
			end
		end
		for i, tr in View.pillGlows(h.glowRegions, h.present, elevated, at) do
			if h.glowShown[i] ~= tr then
				h.glowShown[i] = tr
				h.glows[i].Transparency = tr
			end
		end
	end)
end

return PelletView
