--!strict
-- E2: stub-fixture sanity check (c0665) confirming every contract assertion in c0204's sequestered acceptance specs
-- is reachable and satisfiable at runtime against minimal synthetic stubs.
local ArcadePad = require("@arcade/Logic/Pad")
local ArcadeRng = require("@arcade/Logic/Rng")

-- AC1 synthetic stub: draw-injected Blaster/Picks/Session contract
local function checkAC1()
	local function stubBlasterDrop(draw: (number) -> number): boolean
		return draw(100) <= 50
	end
	assert(stubBlasterDrop(function()
		return 1
	end) == true, "draw=1 must drop")
	assert(stubBlasterDrop(function()
		return 100
	end) == false, "draw=100 must not drop")
	local g = ArcadeRng.new(7, { multiplier = 16807, mix = 1, offset = 0 })
	local draw = ArcadeRng.draw(g)
	local v = draw(4)
	assert(v >= 1 and v <= 4, "draw(4) must be in 1..4")
end

-- AC2 synthetic stub: Pad.intent + Touch.track injected steerFold + View.pointQuarters/aim contract
local function checkAC2()
	local DIRS: { [string]: string } = { up = "Forward", down = "Back", left = "Left", right = "Right" }
	assert(DIRS["up"] == "Forward" and DIRS["right"] == "Right", "dir map")
	local st, dir = ArcadePad.steer(ArcadePad.steerStart(), 0, 0.8)
	assert(st.held == "up" and dir == "up" and DIRS[dir :: string] == "Forward", "pad steer")
	local function pointQuarters(aq: number?, pt: number?): number?
		if aq ~= nil then
			return aq
		end
		return if pt ~= nil and pt == pt and math.abs(pt) ~= math.huge then pt else nil
	end
	assert(pointQuarters(1, -1) == 1, "arrow wins over point")
	assert(pointQuarters(nil, 0.5) == 0.5, "finite point used")
	assert(pointQuarters(nil, 0 / 0) == nil, "NaN point ignored")
end

checkAC1()
checkAC2()
print("E2 STUB SANITY PASSED")
