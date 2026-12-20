--!strict
-- View: regular-pill glow regions and dimming rules (f0236).
local View = require("@logic/View")
local t = require("@tests/lib/t")

local V = View :: any
local TILE = View.SCALE.tileStuds

return t.spec("View regular pill glows", function(it)
	it("groups only regular pellets in row-major cell order and ignores power pellets", function()
		local slots = {
			{ x = 8, y = 8, kind = "pellet" },
			{ x = 1, y = 3, kind = "power" },
			{ x = 2, y = 1, kind = "pellet" },
			{ x = 0, y = 2, kind = "pellet" },
			{ x = 9, y = 1, kind = "pellet" },
		}
		local regions = V.pillGlowRegions(slots)
		t.expect(#regions).toBe(3)
		-- Cell (0,0): slots 3 and 4
		t.expect(regions[1].x0).toBe(0)
		t.expect(regions[1].x1).toBe(2)
		t.expect(regions[1].y0).toBe(1)
		t.expect(regions[1].y1).toBe(2)
		t.expect(regions[1].slots).toEqual({ 3, 4 })
		t.expect(regions[1].width).toBeNear(3 * TILE, 1e-9)
		t.expect(regions[1].depth).toBeNear(2 * TILE, 1e-9)
		t.expect(regions[1].x).toBeNear(1 * TILE, 1e-9)
		t.expect(regions[1].z).toBeNear(1.5 * TILE, 1e-9)
		t.expect(regions[1].height).toBeNear(V.PILL_GLOW.height, 1e-9)
		t.expect(regions[1].y).toBeNear(V.PILL_GLOW.bottom + V.PILL_GLOW.height / 2, 1e-9)
		-- Cell (1,0): slot 5
		t.expect(regions[2].slots).toEqual({ 5 })
		-- Cell (1,1): slot 1
		t.expect(regions[3].slots).toEqual({ 1 })
	end)

	it("returns empty when there are no regular pellets", function()
		t.expect(V.pillGlowRegions({})).toEqual({})
		t.expect(V.pillGlowRegions({ { x = 1, y = 3, kind = "power" } })).toEqual({})
	end)

	it("hides regions when not elevated, empty, or zero-slot", function()
		local G = V.PILL_GLOW
		local regions = {
			{
				x = 8,
				y = G.bottom + G.height / 2,
				z = 8,
				width = 16,
				depth = 16,
				height = G.height,
				x0 = 0,
				y0 = 0,
				x1 = 2,
				y1 = 2,
				slots = { 1, 2 },
			},
			{
				x = 0,
				y = G.bottom + G.height / 2,
				z = 0,
				width = 8,
				depth = 8,
				height = G.height,
				x0 = 0,
				y0 = 0,
				x1 = 0,
				y1 = 0,
				slots = {},
			},
		}
		t.expect(V.pillGlows(regions, { true, true }, false, nil)).toEqual({ 1, 1 })
		t.expect(V.pillGlows(regions, { false, false }, true, nil)).toEqual({ 1, 1 })
		t.expect(V.pillGlows(regions, {}, true, nil)).toEqual({ 1, 1 })
	end)

	it("dims linearly by remaining regular-pellet share and respects strict clearance bounds", function()
		local G = V.PILL_GLOW
		local pad = 0.5 + G.clear
		local regions = V.pillGlowRegions({
			{ x = 2, y = 2, kind = "pellet" },
			{ x = 4, y = 4, kind = "pellet" },
			{ x = 2, y = 3, kind = "power" },
		})
		t.expect(#regions).toBe(1)
		local r = regions[1]
		-- Full
		t.expect(V.pillGlows(regions, { true, true, false }, true, nil)[1]).toBeNear(G.minTransparency, 1e-9)
		-- Half
		local wantHalf = (G.minTransparency + G.maxTransparency) / 2
		t.expect(V.pillGlows(regions, { true, false, false }, true, nil)[1]).toBeNear(wantHalf, 1e-9)
		-- Strict edge stays visible; inside hides
		t.expect(V.pillGlows(regions, { true, true, true }, true, { x = r.x0 - pad, y = 3 })[1])
			.toBeNear(G.minTransparency, 1e-9)
		t.expect(V.pillGlows(regions, { true, true, true }, true, { x = r.x1 + pad, y = 3 })[1])
			.toBeNear(G.minTransparency, 1e-9)
		t.expect(V.pillGlows(regions, { true, true, true }, true, { x = 3, y = r.y0 - pad })[1])
			.toBeNear(G.minTransparency, 1e-9)
		t.expect(V.pillGlows(regions, { true, true, true }, true, { x = 3, y = r.y1 + pad })[1])
			.toBeNear(G.minTransparency, 1e-9)
		t.expect(V.pillGlows(regions, { true, true, true }, true, { x = 3, y = 3 })[1]).toBe(1)
		-- Non-finite pose is inside no region
		local nan = 0 / 0
		t.expect(V.pillGlows(regions, { true, true, true }, true, { x = nan, y = 3 })[1])
			.toBeNear(G.minTransparency, 1e-9)
		t.expect(V.pillGlows(regions, { true, true, true }, true, { x = math.huge, y = 3 })[1])
			.toBeNear(G.minTransparency, 1e-9)
	end)
end)
