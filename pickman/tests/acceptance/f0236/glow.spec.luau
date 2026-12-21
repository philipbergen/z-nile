--!strict
-- f0236 AC1: View.PILL_GLOW and View.pillGlowRegions.
-- Regular pellets only (never power pellets) are grouped into cellTiles x cellTiles cells in deterministic row-major
-- cell order. Each region is a wide flat horizontal slab hugging its regular pellets' tile bounding box, floating
-- strictly above the wall tops and strictly below the ghosts' heads. Colour, shape and height are clearly distinct
-- from f0235's power-pill beacon (and every wall, ghost, danger-ring and blaster-shot colour).
local Hop = require("@logic/Hop")
local Maze = require("@logic/Maze")
local Pellets = require("@logic/Pellets")
local View = require("@logic/View")
-- Narrowed by c0726 (2026-12-21): resolve Pickman paths via moved.
local moved = require("@tests/lib/moved")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local V = View :: any
local m = Maze.layout("classic")
local TILE = View.SCALE.tileStuds
local SHORT_SCREEN = 320 -- px: shortest screen pickman lays out for (R0012, f0110)

local function pelletColor(): View.Rgb
	local node = moved.find(place.load(), { "StarterPlayer", "StarterPlayerScripts", "Client", "PelletView" })
	t.expect(node ~= nil).toBe(true)
	local src = string.gsub(node.Source, "%-%-[^\n]*", "")
	local r, g, b = string.match(src, "local COLOR = Color3%.fromRGB%((%d+),%s*(%d+),%s*(%d+)%)")
	t.expect(r ~= nil).toBe(true)
	return { r = tonumber(r) :: number, g = tonumber(g) :: number, b = tonumber(b) :: number }
end

local function lin(v: number): number
	local c = v / 255
	return if c <= 0.03928 then c / 12.92 else ((c + 0.055) / 1.055) ^ 2.4
end

local function lab(c: View.Rgb): (number, number, number)
	local r, g, b = lin(c.r), lin(c.g), lin(c.b)
	local x = (0.4124 * r + 0.3576 * g + 0.1805 * b) / 0.95047
	local y = 0.2126 * r + 0.7152 * g + 0.0722 * b
	local z = (0.0193 * r + 0.1192 * g + 0.9505 * b) / 1.08883
	local function f(v: number): number
		return if v > 0.008856 then v ^ (1 / 3) else 7.787 * v + 16 / 116
	end
	return 116 * f(y) - 16, 500 * (f(x) - f(y)), 200 * (f(y) - f(z))
end

local function deltaE(a: View.Rgb, b: View.Rgb): number
	local l1, a1, b1 = lab(a)
	local l2, a2, b2 = lab(b)
	return math.sqrt((l1 - l2) ^ 2 + (a1 - a2) ^ 2 + (b1 - b2) ^ 2)
end

local function regularCount(slots: { Pellets.Slot }): number
	local n = 0
	for _, s in slots do
		if s.kind == "pellet" then
			n += 1
		end
	end
	return n
end

return t.spec("f0236 regular pill glow regions", function(it)
	it("groups every regular pellet of the classic maze once, and excludes every power pellet", function()
		local slots = Pellets.slots(m)
		local regions = V.pillGlowRegions(slots)
		t.expect(#regions).toBe(20)
		local seen: { [number]: boolean } = {}
		local total = 0
		for _, r in regions do
			t.expect(#r.slots > 0).toBe(true)
			for _, idx in r.slots do
				t.expect(slots[idx].kind).toBe("pellet")
				t.expect(seen[idx]).toBe(nil)
				seen[idx] = true
				total += 1
				t.expect(slots[idx].x >= r.x0 and slots[idx].x <= r.x1).toBe(true)
				t.expect(slots[idx].y >= r.y0 and slots[idx].y <= r.y1).toBe(true)
			end
		end
		t.expect(total).toBe(regularCount(slots))
		t.expect(total).toBe(240)
	end)

	it(
		"orders regions deterministically in row-major cell order and returns empty for no regular pellets",
		function()
			local G = V.PILL_GLOW
			local slots = Pellets.slots(m)
			local a = V.pillGlowRegions(slots)
			local b = V.pillGlowRegions(slots)
			t.expect(a).toEqual(b)
			for i = 2, #a do
				local pcy = math.floor(a[i - 1].y0 / G.cellTiles)
				local pcx = math.floor(a[i - 1].x0 / G.cellTiles)
				local cy = math.floor(a[i].y0 / G.cellTiles)
				local cx = math.floor(a[i].x0 / G.cellTiles)
				t.expect(cy > pcy or (cy == pcy and cx > pcx)).toBe(true)
			end
			local onlyPower: { Pellets.Slot } =
				{ { x = 1, y = 3, kind = "power" }, { x = 26, y = 3, kind = "power" } }
			t.expect(V.pillGlowRegions(onlyPower)).toEqual({})
			t.expect(V.pillGlowRegions({})).toEqual({})
		end
	)

	it("hugs each cell's regular pellets in world coordinates, symmetric across the classic maze", function()
		local G = V.PILL_GLOW
		local slots = Pellets.slots(m)
		local regions = V.pillGlowRegions(slots)
		for _, r in regions do
			local minX, maxX, minY, maxY = math.huge, -math.huge, math.huge, -math.huge
			for _, idx in r.slots do
				local s = slots[idx]
				minX = math.min(minX, s.x)
				maxX = math.max(maxX, s.x)
				minY = math.min(minY, s.y)
				maxY = math.max(maxY, s.y)
			end
			t.expect(r.x0).toBe(minX)
			t.expect(r.x1).toBe(maxX)
			t.expect(r.y0).toBe(minY)
			t.expect(r.y1).toBe(maxY)
			t.expect(r.width).toBeNear((maxX - minX + 1) * TILE, 1e-9)
			t.expect(r.depth).toBeNear((maxY - minY + 1) * TILE, 1e-9)
			t.expect(r.x).toBeNear(((minX + maxX) / 2) * TILE, 1e-9)
			t.expect(r.z).toBeNear(((minY + maxY) / 2) * TILE, 1e-9)
			t.expect(r.height).toBeNear(G.height, 1e-9)
			t.expect(r.y - r.height / 2).toBeNear(G.bottom, 1e-9)
			t.expect(r.y + r.height / 2).toBeNear(G.bottom + G.height, 1e-9)
		end
		-- Mirror symmetry: every region has a mirror across x = m.width - 1 with the same pellet count
		local countsByKey: { [string]: number } = {}
		for _, r in regions do
			countsByKey[`{r.x0},{r.x1},{r.y0},{r.y1}`] = #r.slots
		end
		for _, r in regions do
			local mx0 = (m.width - 1) - r.x1
			local mx1 = (m.width - 1) - r.x0
			t.expect(countsByKey[`{mx0},{mx1},{r.y0},{r.y1}`]).toBe(#r.slots)
		end
	end)

	it("floats strictly above the wall tops and strictly below the ghosts' heads and beacon top", function()
		local G = V.PILL_GLOW
		local B = V.BEACON
		t.expect(G.bottom > View.SCALE.wallHeight).toBe(true)
		t.expect(G.bottom + G.height < View.GHOST.height).toBe(true)
		t.expect(G.bottom + G.height <= B.top - 10).toBe(true)
		t.expect(G.minTransparency > 0 and G.minTransparency < G.maxTransparency and G.maxTransparency < 1)
			.toBe(true)
		t.expect(G.clear > 0 and G.clear <= 1).toBe(true)
	end)

	it("is a wide flat horizontal slab, the opposite shape of f0235's tall narrow pillar", function()
		local B = V.BEACON
		local slots = Pellets.slots(m)
		for _, r in V.pillGlowRegions(slots) do
			t.expect(r.width >= TILE and r.depth >= TILE).toBe(true)
			t.expect(r.height <= 1).toBe(true)
			t.expect(math.min(r.width, r.depth) / r.height >= 10).toBe(true)
		end
		t.expect((B.top - View.PELLET.height) / B.width >= 4).toBe(true)
	end)

	it(
		"colour is clearly distinct from the power-pill beacon and every wall, ghost, danger and shot colour",
		function()
			local c: View.Rgb = V.PILL_GLOW.color
			t.expect(deltaE(c, pelletColor()) >= 60).toBe(true)
			for _, other in
				{
					View.WALL_COLOR,
					View.WALL_EDIBLE_COLOR,
					View.WALL_MARKED_COLOR,
					View.WHITE,
					View.GHOST_COLORS.blinky,
					View.GHOST_COLORS.pinky,
					View.GHOST_COLORS.inky,
					View.GHOST_COLORS.clyde,
					View.FRIGHTENED_COLOR,
					View.DANGER_COLOR,
					{ r = 0, g = 255, b = 255 }, -- blaster shot cyan (game-design.md: user sees it as white)
				}
			do
				t.expect(deltaE(c, other) >= 50).toBe(true)
			end
		end
	)

	it(
		"leaves spawn outside every region and is wide enough to see across the classic maze from a jump's top",
		function()
			local G = V.PILL_GLOW
			local pad = 0.5 + G.clear
			local spawn = m.spawn
			local slots = Pellets.slots(m)
			local regions = V.pillGlowRegions(slots)
			local eye = View.SCALE.eyeHeight + Hop.RISE
			local perUnit = (SHORT_SCREEN / 2) / math.tan(math.rad(View.SCALE.fieldOfView / 2))
			for _, r in regions do
				local inside = spawn.x > r.x0 - pad
					and spawn.x < r.x1 + pad
					and spawn.y > r.y0 - pad
					and spawn.y < r.y1 + pad
				t.expect(inside).toBe(false)
				local far = 0
				for y = 0, m.height - 1 do
					for x = 0, m.width - 1 do
						if Maze.passable(m, { x = x, y = y }, "player") then
							local d = math.sqrt((x * TILE - r.x) ^ 2 + (y * TILE - r.z) ^ 2)
							far = math.max(far, d)
						end
					end
				end
				t.expect(far > 150).toBe(true)
				local widePx = perUnit * math.min(r.width, r.depth) / far
				t.expect(widePx >= 6).toBe(true)
				t.expect(eye > r.y + r.height / 2).toBe(true)
			end
		end
	)
end)
