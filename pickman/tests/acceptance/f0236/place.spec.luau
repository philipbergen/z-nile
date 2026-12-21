--!strict
-- f0236 AC4: PelletView computes regular-pill glows through View.pillGlowRegions, View.pillGlows and View.PILL_GLOW,
-- keeps local COLOR = Color3.fromRGB(255, 184, 174) intact (f0109), keeps start(eye, pose), reads no camera, keeps
-- no hop and sends nothing.
-- Narrowed by c0726 (2026-12-21): resolve Pickman paths via moved.
local moved = require("@tests/lib/moved")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local game = place.load()

local function source(name: string): string
	local node = moved.find(game, { "StarterPlayer", "StarterPlayerScripts", "Client", name })
	t.expect(node ~= nil).toBe(true)
	return string.gsub(node.Source, "%-%-[^\n]*", "")
end

local function has(src: string, needle: string): boolean
	return string.find(src, needle, 1, true) ~= nil
end

return t.spec("f0236 pill glow wiring", function(it)
	it("PelletView uses View.pillGlowRegions, View.pillGlows and View.PILL_GLOW", function()
		local src = source("PelletView")
		for _, call in { "View.pillGlowRegions(", "View.pillGlows(", "View.PILL_GLOW" } do
			t.expect(has(src, call)).toBe(true)
		end
	end)

	it("PelletView keeps f0109's COLOR declaration and f0235's two-getter start contract", function()
		local src = source("PelletView")
		t.expect(has(src, "local COLOR = Color3.fromRGB(255, 184, 174)")).toBe(true)
		local a, b = string.match(src, "function PelletView%.start%(%s*([%w_]+)[^,]*,%s*([%w_]+)")
		t.expect(a ~= nil and b ~= nil).toBe(true)
		local start = string.find(src, "function PelletView.start(", 1, true) :: number
		for _, getter in { a :: string, b :: string } do
			t.expect(string.find(src, "%f[%w_]" .. getter .. "%(%s*%)", start) ~= nil).toBe(true)
		end
		t.expect(has(string.sub(src, start), "View.elevated(")).toBe(true)
	end)

	it("PelletView reads no camera, keeps no hop of its own and sends nothing", function()
		local src = source("PelletView")
		for _, word in { "CurrentCamera", "workspace", "Hop.", "hopped", "FireServer", "Remotes" } do
			t.expect(has(src, word)).toBe(false)
		end
	end)
end)
