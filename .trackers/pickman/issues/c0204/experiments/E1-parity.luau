--!strict
-- E1: parity check between Pickman's existing Rng/Pad/Touch/View helpers and Arcade's Rng/Pad/Touch/Look cores.
local ArcadeLook = require("@arcade/Logic/Look")
local ArcadePad = require("@arcade/Logic/Pad")
local ArcadeRng = require("@arcade/Logic/Rng")
local ArcadeTouch = require("@arcade/Logic/Touch")

local Blaster = require("@logic/Blaster")
local GhostsRng = require("@logic/Ghosts/Rng")
local Pad = require("@logic/Pad")
local Picks = require("@logic/Picks")
local Touch = require("@logic/Touch")
local View = require("@logic/View")

local GHOSTS_STREAM = { multiplier = 16807, mix = 1, offset = 0 }
local BLASTER_STREAM = { multiplier = 16807, mix = 48271, offset = 11 }
local PICKS_STREAM = { multiplier = 48271, mix = 69621, offset = 7 }

-- 1. Ghosts Rng parity
for _, seed in { 0, 1, 2, 7, 42, 123456789, 2147483645, 2147483646, -5 } do
	local st = GhostsRng.seed(seed)
	local draw = ArcadeRng.draw(ArcadeRng.new(seed, GHOSTS_STREAM))
	for n = 1, 50 do
		local ns, v1 = GhostsRng.next(st, (n % 4) + 1)
		st = ns
		local v2 = draw((n % 4) + 1)
		assert(v1 == v2, `Ghosts Rng mismatch seed={seed} step={n}: {v1} ~= {v2}`)
	end
end

-- 2. Blaster drop parity
for _, seed in { 0, 1, 5, 7, 11, 42, 1234567, 987654321, -5 } do
	local b = Blaster.new(seed)
	local draw = ArcadeRng.draw(ArcadeRng.new(seed, BLASTER_STREAM))
	for i = 1, 100 do
		local d1 = Blaster.drop(b)
		b.shots = 0
		local d2 = draw(100) <= Blaster.DROP_PERCENT
		assert(d1 == d2, `Blaster drop mismatch seed={seed} step={i}: {d1} ~= {d2}`)
	end
end

-- 3. Picks roll parity
for _, seed in { 0, 1, 3, 7, 42, 1234567, -5 } do
	local p = Picks.new(seed)
	local draw = ArcadeRng.draw(ArcadeRng.new(seed, PICKS_STREAM))
	for i = 1, 100 do
		local b1 = Picks.roll(p)
		local b2 = Picks.BOONS[draw(#Picks.BOONS)]
		assert(b1 == b2, `Picks roll mismatch seed={seed} step={i}: {b1} ~= {b2}`)
	end
end

-- 4. Pad.steer + Pad.look + Pad.track parity
local DIR_TO_INTENT: { [string]: string } = { up = "Forward", down = "Back", left = "Left", right = "Right" }
local s1 = Pad.steerStart()
local s2 = ArcadePad.steerStart()
for _, pt in
	{
		{ 0, 0 },
		{ 0, 0.59 },
		{ 0, 0.6 },
		{ 0, 0.9 },
		{ 0.5, 0 },
		{ 0.9, 0 },
		{ 0.2, 0 },
		{ -0.8, 0 },
		{ 0, -0.8 },
		{ 0.5, 0.5 },
		{ 0 / 0, 0 },
	}
do
	local e1, e2
	s1, e1 = Pad.steer(s1, pt[1], pt[2])
	s2, e2 = ArcadePad.steer(s2, pt[1], pt[2])
	local mapped = if e2 then DIR_TO_INTENT[e2] else nil
	assert(e1 == mapped, `Pad.steer mismatch: {tostring(e1)} ~= {tostring(mapped)}`)
end
for _, pt in
	{ { 0, 0 }, { 0.1, 0.1 }, { 0.15, 0 }, { 0.5, 0 }, { 1, 0 }, { 0, 1 }, { -0.7, 0.4 }, { 0 / 0, 1 } }
do
	local l1 = View.look({ yaw = 0.2, pitch = -0.1 }, Pad.look(pt[1], pt[2], 0.1))
	local dyaw, dpitch = ArcadePad.look(pt[1], pt[2], 0.1)
	local l2 = ArcadeLook.turn({ yaw = 0.2, pitch = -0.1 }, dyaw, dpitch)
	assert(math.abs(l1.yaw - l2.yaw) < 1e-12, `Pad.look yaw mismatch: {l1.yaw} ~= {l2.yaw}`)
	assert(math.abs(l1.pitch - l2.pitch) < 1e-12, `Pad.look pitch mismatch: {l1.pitch} ~= {l2.pitch}`)
end

-- 5. Touch.toScreen + Touch.screenSize parity
local area = { Min = { X = 10, Y = 44 }, Max = { X = 844, Y = 390 } }
local x1, y1 = Touch.toScreen(area, 100, 200)
local x2, y2 = ArcadeTouch.toScreen(area, 100, 200)
assert(x1 == x2 and y1 == y2, "Touch.toScreen mismatch")
local w1, h1 = Touch.screenSize(area, 800, 600)
local w2, h2 = ArcadeTouch.screenSize(area, 800, 600)
assert(w1 == w2 and h1 == h2, "Touch.screenSize mismatch")

-- 6. Look.mouse + Look.ease parity
local m1 = View.look({ yaw = 0.3, pitch = 0.2 }, 15, -20)
local m2 = ArcadeLook.mouse({ yaw = 0.3, pitch = 0.2 }, 15, -20)
assert(math.abs(m1.yaw - m2.yaw) < 1e-12 and math.abs(m1.pitch - m2.pitch) < 1e-12, "Look.mouse mismatch")
local e1 = View.approachYaw(0.1, math.pi / 2, View.turnRate() * 0.05)
local e2 = ArcadeLook.ease(0.1, math.pi / 2, 0.05)
assert(math.abs(e1 - e2) < 1e-12, "Look.ease mismatch")

print("ALL PARITY CHECKS PASSED")
