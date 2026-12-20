--!strict
-- f0236 AC3: PelletView's real source in the built place, run on a stub engine, builds a sibling "PillGlows" model
-- beside "Pellets" (leaving "Pellets" and its "Beacon" children untouched) with one hidden, neon, non-colliding,
-- non-pulsing "PillGlow" block per region from View.pillGlowRegions in View.PILL_GLOW.color. Each render step it
-- applies View.pillGlows for the getters' eye and place: hidden standing and before an eye; shown and dimming as
-- regular pills are eaten (power pills ignored); hidden when a region is cleared; restored on pellets back; hidden
-- while the eye is inside the region's padded footprint (strict boundary); writing only parts whose transparency
-- changed; leaving pellets and beacons untouched; and lighting a rebuilt maze's own glows.
local Maze = require("@logic/Maze")
local Pellets = require("@logic/Pellets")
local View = require("@logic/View")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local V = View :: any
local game = place.load()
local classic = Maze.layout("classic")
local slots = Pellets.slots(classic)
local STAND = View.SCALE.eyeHeight
local TOP = View.SCALE.eyeHeight + 14

local LOGIC: { [string]: any } = { Maze = Maze, Pellets = Pellets, View = View }

local function source(name: string): string
	local node = game:FindFirstChild("StarterPlayer")
	for _, child in { "StarterPlayerScripts", "Client", name } do
		node = node and node:FindFirstChild(child)
	end
	t.expect(node ~= nil).toBe(true)
	return node.Source
end

type Inst = { [string]: any }

local writes: { [Inst]: { [string]: number } } = {}

local function instance(class: string): Inst
	local children: { Inst } = {}
	local props: { [string]: any } = { ClassName = class, Transparency = 0 }
	local self: Inst
	self = setmetatable({}, {
		__index = function(_: any, key: string): any
			if key == "children" then
				return children
			elseif key == "Destroy" then
				return function()
					local parent = props.Parent
					if parent then
						local i = table.find(parent.children, self)
						if i then
							table.remove(parent.children, i)
						end
					end
					props.Parent = nil
				end
			end
			return props[key]
		end,
		__newindex = function(_: any, key: string, value: any)
			if key == "Parent" and value ~= props.Parent then
				local old = props.Parent
				if old then
					local i = table.find(old.children, self)
					if i then
						table.remove(old.children, i)
					end
				end
				if value ~= nil then
					table.insert(value.children, self)
				end
			end
			local w = writes[self] or {}
			writes[self] = w
			w[key] = (w[key] or 0) + 1
			props[key] = value
		end,
	}) :: any
	return self
end

local function transparencyWrites(i: Inst): number
	local w = writes[i]
	return if w then w.Transparency or 0 else 0
end

local function enumProxy(): any
	return setmetatable({}, {
		__index = function(self: any, group: string): any
			local g = setmetatable({}, {
				__index = function(gs: any, item: string): any
					local v = { Name = item, EnumType = group }
					rawset(gs, item, v)
					return v
				end,
			})
			rawset(self, group, g)
			return g
		end,
	})
end

local vmeta = {}
local function vec(x: number, y: number, z: number): any
	return setmetatable({ X = x, Y = y, Z = z }, vmeta)
end
vmeta.__mul = function(a: any, k: any): any
	if type(a) == "number" then
		a, k = k, a
	end
	return vec(a.X * k, a.Y * k, a.Z * k)
end

type World = {
	view: any,
	render: () -> (),
	setEye: (number?) -> (),
	setPose: (View.Pose?) -> (),
	clock: (number) -> (),
}

local function world(): World
	local stepped: { () -> () } = {}
	local eye: number? = nil
	local pose: View.Pose? = nil
	local now = 0
	local env: { [string]: any } = {
		Enum = enumProxy(),
		Instance = {
			new = function(class: string): Inst
				return instance(class)
			end,
		},
		Vector3 = { new = vec, one = vec(1, 1, 1), zero = vec(0, 0, 0) },
		Color3 = {
			fromRGB = function(r: number, g: number, b: number): any
				return { R = r, G = g, B = b }
			end,
		},
		os = setmetatable({
			clock = function(): number
				return now
			end,
		}, { __index = os }),
		game = {
			GetService = function(_: any, name: string): any
				t.expect(name).toBe("RunService")
				local function connect(_: any, fn: () -> ())
					table.insert(stepped, fn)
				end
				return {
					RenderStepped = { Connect = connect },
					BindToRenderStep = function(_: any, _n: string, _p: number, fn: () -> ())
						table.insert(stepped, fn)
					end,
				}
			end,
		},
	}
	env.require = function(spec: string): any
		local name = string.match(spec, "^@game/ReplicatedStorage/Shared/Logic/([%w_]+)$")
		if name then
			return LOGIC[name] or (require :: any)("@logic/" .. name)
		end
		error(`unexpected require {spec}`)
	end
	local view = luau.load(source("PelletView"), { environment = env, debugName = "PelletView" })()
	view.start(function(): number?
		return eye
	end, function(): View.Pose?
		return pose
	end)
	t.expect(#stepped >= 1).toBe(true)
	return {
		view = view,
		render = function()
			for _, fn in stepped do
				fn()
			end
		end,
		setEye = function(e: number?)
			eye = e
		end,
		setPose = function(p: View.Pose?)
			pose = p
		end,
		clock = function(s: number)
			now = s
		end,
	}
end

local function named(parent: Inst, name: string): { Inst }
	local out: { Inst } = {}
	for _, c in parent.children do
		if c.Name == name then
			table.insert(out, c)
		end
	end
	return out
end

local function glowParts(parent: Inst): { Inst }
	local models = named(parent, "PillGlows")
	t.expect(#models).toBe(1)
	return named(models[1], "PillGlow")
end

local function pelletsModel(parent: Inst): Inst
	local models = named(parent, "Pellets")
	t.expect(#models).toBe(1)
	return models[1]
end

local function codeWithout(eaten: { Maze.Tile }): string
	local p = Pellets.new(classic)
	for _, tile in eaten do
		Pellets.eat(p, tile)
	end
	return Pellets.encode(p)
end

local FULL = codeWithout({})

local function built(): (World, Inst, any)
	local w = world()
	local parent = instance("Model")
	local h = w.view.build(classic, parent)
	return w, parent, h
end

local function glowFor(parent: Inst, region: any): Inst
	local found: Inst? = nil
	for _, g in glowParts(parent) do
		local p = g.Position
		if p and math.abs(p.X - region.x) < 1e-6 and math.abs(p.Z - region.z) < 1e-6 then
			t.expect(found).toBe(nil)
			found = g
		end
	end
	t.expect(found ~= nil).toBe(true)
	return found :: Inst
end

return t.spec("f0236 PelletView's regular pill glows", function(it)
	it("builds a sibling PillGlows model with one hidden neon non-colliding PillGlow per region", function()
		local G = V.PILL_GLOW
		local _, parent = built()
		local regions = V.pillGlowRegions(slots)
		local glows = glowParts(parent)
		t.expect(#glows).toBe(#regions)
		-- Pellets model holds only pellet slots and Beacon parts (f0235 invariant)
		for _, c in pelletsModel(parent).children do
			t.expect(c.Name ~= "PillGlow").toBe(true)
		end
		for _, r in regions do
			local g = glowFor(parent, r)
			t.expect(g.ClassName).toBe("Part")
			t.expect(g.Anchored).toBe(true)
			t.expect(g.CanCollide).toBe(false)
			t.expect(g.CanQuery).toBe(false)
			t.expect(g.CanTouch).toBe(false)
			t.expect(g.CastShadow).toBe(false)
			t.expect(g.Material and g.Material.Name).toBe("Neon")
			t.expect(g.Shape == nil or g.Shape.Name == "Block").toBe(true)
			t.expect(g.Color).toEqual({ R = G.color.r, G = G.color.g, B = G.color.b })
			t.expect(g.Position.Y).toBeNear(r.y, 1e-9)
			t.expect(g.Size.X).toBeNear(r.width, 1e-9)
			t.expect(g.Size.Y).toBeNear(r.height, 1e-9)
			t.expect(g.Size.Z).toBeNear(r.depth, 1e-9)
			t.expect(g.Transparency).toBe(1)
		end
	end)

	it("stays hidden before an eye and while standing, and shows at a jump's top", function()
		local G = V.PILL_GLOW
		local w, parent, h = built()
		w.view.show(h, FULL)
		w.setEye(nil)
		w.render()
		for _, g in glowParts(parent) do
			t.expect(g.Transparency).toBe(1)
		end
		w.setEye(STAND)
		w.render()
		for _, g in glowParts(parent) do
			t.expect(g.Transparency).toBe(1)
		end
		w.setEye(View.SCALE.wallHeight)
		w.render()
		for _, g in glowParts(parent) do
			t.expect(g.Transparency).toBe(1)
		end
		w.setEye(TOP)
		w.render()
		for _, g in glowParts(parent) do
			t.expect(g.Transparency).toBeNear(G.minTransparency, 1e-9)
		end
		w.setEye(STAND + 1)
		w.render()
		for _, g in glowParts(parent) do
			t.expect(g.Transparency).toBe(1)
		end
	end)

	it(
		"dims a region as its regular pills are eaten, hides when cleared, and restores on pellets back",
		function()
			local G = V.PILL_GLOW
			local w, parent, h = built()
			local regions = V.pillGlowRegions(slots)
			local target = regions[1]
			local part = glowFor(parent, target)
			w.setEye(TOP)
			w.view.show(h, FULL)
			w.render()
			local fullTr = part.Transparency
			t.expect(fullTr).toBeNear(G.minTransparency, 1e-9)

			-- Eat half of the region's pills
			local half = #target.slots // 2
			local eaten: { Maze.Tile } = {}
			for k = 1, half do
				local s = slots[target.slots[k]]
				table.insert(eaten, { x = s.x, y = s.y })
			end
			w.view.show(h, codeWithout(eaten))
			w.render()
			local left = #target.slots - half
			local wantHalf = G.maxTransparency
				- (G.maxTransparency - G.minTransparency) * (left / #target.slots)
			t.expect(part.Transparency).toBeNear(wantHalf, 1e-9)
			t.expect(part.Transparency > fullTr).toBe(true)
			t.expect(glowFor(parent, regions[2]).Transparency).toBeNear(G.minTransparency, 1e-9)

			-- Eat all of the region's pills
			local allTiles: { Maze.Tile } = {}
			for _, idx in target.slots do
				local s = slots[idx]
				table.insert(allTiles, { x = s.x, y = s.y })
			end
			w.view.show(h, codeWithout(allTiles))
			w.render()
			t.expect(part.Transparency).toBe(1)

			-- Pellets back boon restores full glow
			w.view.show(h, FULL)
			w.render()
			t.expect(part.Transparency).toBeNear(G.minTransparency, 1e-9)
		end
	)

	it("ignores eaten power pills", function()
		local G = V.PILL_GLOW
		local w, parent, h = built()
		local power = Pellets.tiles(Pellets.new(classic), "power")
		w.view.show(h, codeWithout(power))
		w.setEye(TOP)
		w.render()
		for _, g in glowParts(parent) do
			t.expect(g.Transparency).toBeNear(G.minTransparency, 1e-9)
		end
	end)

	it(
		"hides a region while the eye is strictly inside its padded footprint and relights it outside",
		function()
			local G = V.PILL_GLOW
			local pad = 0.5 + G.clear
			local w, parent, h = built()
			local regions = V.pillGlowRegions(slots)
			local target = regions[1]
			local part = glowFor(parent, target)
			local other = glowFor(parent, regions[#regions])
			local cy = (target.y0 + target.y1) / 2
			w.view.show(h, FULL)
			w.setEye(TOP)
			w.setPose({ x = target.x1 + pad, y = cy })
			w.render()
			t.expect(part.Transparency).toBeNear(G.minTransparency, 1e-9)
			w.setPose({ x = target.x1 + pad - 0.01, y = cy })
			w.render()
			t.expect(part.Transparency).toBe(1)
			t.expect(other.Transparency).toBeNear(G.minTransparency, 1e-9)
			w.setPose({ x = classic.spawn.x, y = classic.spawn.y })
			w.render()
			t.expect(part.Transparency).toBeNear(G.minTransparency, 1e-9)
		end
	)

	it("writes no PillGlow on frames where no glow changes, and never pulses glows", function()
		local w, parent, h = built()
		local regions = V.pillGlowRegions(slots)
		w.view.show(h, FULL)
		w.setEye(TOP)
		w.render()
		local before: { [Inst]: number } = {}
		for _, g in glowParts(parent) do
			before[g] = transparencyWrites(g)
		end
		for _, at in { 0.1, V.PELLET.pulseSeconds / 2, V.PELLET.pulseSeconds * 0.9 } do
			w.clock(at)
			w.setPose({ x = classic.spawn.x, y = classic.spawn.y })
			w.render()
		end
		for i, g in glowParts(parent) do
			t.expect(transparencyWrites(g)).toBe(before[g])
			local r = regions[i]
			t.expect(g.Size.X).toBeNear(r.width, 1e-9)
			t.expect(g.Size.Y).toBeNear(r.height, 1e-9)
			t.expect(g.Size.Z).toBeNear(r.depth, 1e-9)
			t.expect(g.Position.Y).toBeNear(r.y, 1e-9)
		end
	end)

	it("leaves pellets and beacons untouched and lights a rebuilt maze's own glows", function()
		local G = V.PILL_GLOW
		local w, parent1, h1 = built()
		w.view.show(h1, FULL)
		w.setEye(TOP)
		w.render()
		local parent2 = instance("Model")
		local h2 = w.view.build(classic, parent2)
		local target = V.pillGlowRegions(slots)[1]
		local allTiles: { Maze.Tile } = {}
		for _, idx in target.slots do
			local s = slots[idx]
			table.insert(allTiles, { x = s.x, y = s.y })
		end
		w.view.show(h2, codeWithout(allTiles))
		w.render()
		t.expect(glowFor(parent2, target).Transparency).toBe(1)
		t.expect(glowFor(parent2, V.pillGlowRegions(slots)[2]).Transparency).toBeNear(G.minTransparency, 1e-9)
		-- Every beacon in parent2 still lights up independently of PillGlows
		for _, b in named(pelletsModel(parent2), "Beacon") do
			t.expect(b.Transparency).toBe(V.BEACON.transparency)
		end
		-- Pellet count unchanged in parent1
		local pelletCount = 0
		for _, c in pelletsModel(parent1).children do
			if c.Name == "pellet" or c.Name == "power" then
				pelletCount += 1
			end
		end
		t.expect(pelletCount).toBe(#slots)
	end)
end)
