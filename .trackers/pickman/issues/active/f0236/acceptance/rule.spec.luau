--!strict
-- f0236 AC2: View.pillGlows pure visibility and dimming rules.
-- Returns one transparency per region: 1 (hidden) when not elevated, when no regular pellet remains, when a region
-- has no slots, or when the pose is strictly inside the region's tile footprint expanded by 0.5 + PILL_GLOW.clear
-- tiles. A nil or non-finite pose is inside no region. Otherwise dims linearly from minTransparency (full) to
-- maxTransparency (approaching empty) by remaining regular-pellet share.
local Maze = require("@logic/Maze")
local Pellets = require("@logic/Pellets")
local View = require("@logic/View")
local t = require("@tests/lib/t")

local V = View :: any
local m = Maze.layout("classic")
local slots = Pellets.slots(m)

local function allPresent(v: boolean): { boolean }
	local out: { boolean } = {}
	for i = 1, #slots do
		out[i] = v
	end
	return out
end

local function fullRegions(): { any }
	return V.pillGlowRegions(slots)
end

return t.spec("f0236 View.pillGlows rule", function(it)
	it("hides every region when not elevated", function()
		local regions = fullRegions()
		local got = V.pillGlows(regions, allPresent(true), false, nil)
		t.expect(#got).toBe(#regions)
		for _, tr in got do
			t.expect(tr).toBe(1)
		end
	end)

	it("shows every full region at minTransparency when elevated and far away", function()
		local G = V.PILL_GLOW
		local regions = fullRegions()
		local got = V.pillGlows(regions, allPresent(true), true, { x = m.spawn.x, y = m.spawn.y })
		t.expect(#got).toBe(#regions)
		for _, tr in got do
			t.expect(tr).toBeNear(G.minTransparency, 1e-9)
		end
	end)

	it("dims linearly as regular pills are eaten and hides completely at zero remaining", function()
		local G = V.PILL_GLOW
		local regions = fullRegions()
		local target = regions[1]
		local total = #target.slots
		t.expect(total >= 4).toBe(true)
		local present = allPresent(true)
		local prev = V.pillGlows(regions, present, true, nil)[1]
		t.expect(prev).toBeNear(G.minTransparency, 1e-9)
		for eaten = 1, total - 1 do
			present[target.slots[eaten]] = false
			local left = total - eaten
			local want = G.maxTransparency - (G.maxTransparency - G.minTransparency) * (left / total)
			local got = V.pillGlows(regions, present, true, nil)
			t.expect(got[1]).toBeNear(want, 1e-9)
			t.expect(got[1] > prev).toBe(true)
			t.expect(got[1] < G.maxTransparency).toBe(true)
			t.expect(got[2]).toBeNear(G.minTransparency, 1e-9)
			prev = got[1]
		end
		present[target.slots[total]] = false
		t.expect(V.pillGlows(regions, present, true, nil)[1]).toBe(1)
	end)

	it("ignores power pellets completely", function()
		local G = V.PILL_GLOW
		local regions = fullRegions()
		local present = allPresent(true)
		for i, slot in slots do
			if slot.kind == "power" then
				present[i] = false
			end
		end
		local got = V.pillGlows(regions, present, true, nil)
		for _, tr in got do
			t.expect(tr).toBeNear(G.minTransparency, 1e-9)
		end
	end)

	it("treats missing presence entries as absent and handles an empty synthetic region safely", function()
		local regions = fullRegions()
		local got = V.pillGlows(regions, {}, true, nil)
		for _, tr in got do
			t.expect(tr).toBe(1)
		end
		local emptyRegion = {
			x = 0,
			y = 9.45,
			z = 0,
			width = 8,
			depth = 8,
			height = 0.5,
			x0 = 0,
			y0 = 0,
			x1 = 0,
			y1 = 0,
			slots = {},
		}
		t.expect(V.pillGlows({ emptyRegion }, allPresent(true), true, nil)).toEqual({ 1 })
	end)

	it("hides only the region whose footprint expanded by 0.5 + clear strictly contains the pose", function()
		local G = V.PILL_GLOW
		local regions = fullRegions()
		local pad = 0.5 + G.clear
		local target = regions[1]
		local present = allPresent(true)
		local cx = (target.x0 + target.x1) / 2
		local cy = (target.y0 + target.y1) / 2
		-- Inside centre: target hidden, every other region shown
		local inside = V.pillGlows(regions, present, true, { x = cx, y = cy })
		t.expect(inside[1]).toBe(1)
		for i = 2, #regions do
			t.expect(inside[i]).toBeNear(G.minTransparency, 1e-9)
		end
		-- Strict boundaries on all four sides: on edge shows, a hair inside hides
		for _, pt in
			{
				{ x = target.x0 - pad, y = cy, hidden = false },
				{ x = target.x0 - pad + 0.01, y = cy, hidden = true },
				{ x = target.x1 + pad, y = cy, hidden = false },
				{ x = target.x1 + pad - 0.01, y = cy, hidden = true },
				{ x = cx, y = target.y0 - pad, hidden = false },
				{ x = cx, y = target.y0 - pad + 0.01, hidden = true },
				{ x = cx, y = target.y1 + pad, hidden = false },
				{ x = cx, y = target.y1 + pad - 0.01, hidden = true },
			}
		do
			local got = V.pillGlows(regions, present, true, { x = pt.x, y = pt.y })
			if pt.hidden then
				t.expect(got[1]).toBe(1)
			else
				t.expect(got[1]).toBeNear(G.minTransparency, 1e-9)
			end
		end
	end)

	it("treats a nil or non-finite pose as inside no region, and never shows when not elevated", function()
		local G = V.PILL_GLOW
		local regions = fullRegions()
		local present = allPresent(true)
		local nan = 0 / 0
		for _, pose in { nil :: any, { x = nan, y = 1 }, { x = math.huge, y = 1 }, { x = 1, y = -math.huge } } do
			local got = V.pillGlows(regions, present, true, pose)
			for _, tr in got do
				t.expect(tr).toBeNear(G.minTransparency, 1e-9)
			end
		end
		local down = V.pillGlows(regions, present, false, nil)
		for _, tr in down do
			t.expect(tr).toBe(1)
		end
	end)
end)
