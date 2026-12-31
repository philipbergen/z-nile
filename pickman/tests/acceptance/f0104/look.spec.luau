--!strict
-- f0104 AC2: the arrow look, pure (moved to Arcade/Logic/Look by c0204; View.lookDir maps actions to Look dirs).
local Look = require("@arcade/Logic/Look")
local View = require("@logic/View")
local t = require("@tests/lib/t")

local PI = math.pi
local DT = 1 / 60
local NONE: Look.Arrows = Look.arrows()

local function arrows(keys: string): Look.Arrows
	return {
		up = string.find(keys, "U", 1, true) ~= nil,
		down = string.find(keys, "D", 1, true) ~= nil,
		left = string.find(keys, "L", 1, true) ~= nil,
		right = string.find(keys, "R", 1, true) ~= nil,
	}
end

local function steer(yaw: number, pitch: number, spring: boolean?): Look.Spring
	return { look = { yaw = yaw, pitch = pitch }, spring = spring == true }
end

local function settle(s: Look.Spring, a: Look.Arrows): (number, Look.Spring)
	local frames = 0
	local cur = s
	while true do
		local nextSteer = Look.spring(cur, cur.look, a, DT)
		frames += 1
		assert(frames < 1000, "settles")
		if nextSteer.look.yaw == cur.look.yaw and nextSteer.look.pitch == cur.look.pitch then
			return frames - 1, nextSteer
		end
		cur = nextSteer
	end
end

return t.spec("f0104 arrow look", function(it)
	it("pressing and letting go of an arrow sets and clears just that arrow", function()
		local a = Look.press(NONE, View.lookDir("LookUp"), true)
		t.expect(a).toEqual({ up = true, down = false, left = false, right = false })
		a = Look.press(a, View.lookDir("LookLeft"), true)
		t.expect(a).toEqual({ up = true, down = false, left = true, right = false })
		a = Look.press(a, View.lookDir("LookUp"), false)
		t.expect(a).toEqual({ up = false, down = false, left = true, right = false })
		t.expect(Look.press(a, View.lookDir("LookDown"), true).down).toBe(true)
		t.expect(Look.press(a, View.lookDir("LookRight"), true).right).toBe(true)
		t.expect(Look.press(arrows("UL"), View.lookDir("LookLeft"), false))
			.toEqual({ up = true, down = false, left = false, right = false })
		t.expect(Look.press(arrows("DR"), View.lookDir("LookUp"), true))
			.toEqual({ up = true, down = true, left = false, right = true })
	end)

	it("other actions leave the arrows alone, and the result is a fresh table", function()
		local a = arrows("UL")
		local others: { View.Action } = { "Forward", "Jump", "Fire", "Left" }
		for _, action: View.Action in others do
			local b = Look.press(a, View.lookDir(action), false)
			t.expect(b).toEqual(a)
			t.expect(b ~= a).toBe(true)
		end
		t.expect(Look.press(a, View.lookDir(nil), true)).toEqual(a)
	end)

	it("where the arrows look, in quarter turns from the heading", function()
		local want: { [string]: number } = {
			U = 0,
			L = 1,
			R = -1,
			D = 2,
			UL = 0.5,
			UR = -0.5,
			DL = 1.5,
			DR = -1.5,
			UD = 0,
			LR = 0,
			UDL = 1,
			ULR = 0,
			DLR = 2,
			UDLR = 0,
		}
		for keys, q in want do
			t.expect(Look.quarters(arrows(keys))).toBe(q)
		end
		t.expect(Look.quarters(NONE)).toBe(nil)
	end)

	it(
		"a held arrow turns the look to it at the camera's turn rate: a quarter turn in turnSeconds",
		function()
			local frames, final = settle(steer(0, 0), arrows("L"))
			t.expect(final.look.yaw).toBeNear(PI / 2, 1e-12)
			t.expect(final.look.pitch).toBe(0)
			t.expect(math.abs(frames * DT - Look.DEFAULT.turnSeconds) <= DT + 1e-9).toBe(true)
			local first = Look.spring(steer(0, 0), { yaw = 0, pitch = 0 }, arrows("L"), DT)
			t.expect(first.look.yaw).toBeNear(Look.rate() * DT, 1e-12)
			t.expect(first.spring).toBe(true)
		end
	)

	it("behind is the shorter way round, and up-and-left is 45 degrees", function()
		local _, back = settle(steer(PI / 2, 0), arrows("D"))
		t.expect(back.look.yaw).toBeNear(PI, 1e-12)
		local one = Look.spring(steer(-PI / 2, 0), { yaw = -PI / 2, pitch = 0 }, arrows("D"), DT)
		t.expect(one.look.yaw < -PI / 2).toBe(true)
		local _, diag = settle(steer(0, 0), arrows("UL"))
		t.expect(diag.look.yaw).toBeNear(PI / 4, 1e-12)
	end)

	it("while an arrow is held, any other look input is ignored: it turns from last frame's look", function()
		local held = Look.spring(steer(0, 0), { yaw = 0.5, pitch = 0.3 }, arrows("U"), DT)
		t.expect(held.look).toEqual({ yaw = 0, pitch = 0 })
		local turning = Look.spring(steer(0.2, 0), { yaw = 1.5, pitch = -0.4 }, arrows("L"), DT)
		t.expect(turning.look.yaw).toBeNear(0.2 + Look.rate() * DT, 1e-12)
		t.expect(turning.look.pitch).toBe(0)
	end)

	it("pressing an arrow drops the mouse's look: the pitch levels at the same rate", function()
		local _, final = settle(steer(-1.2, 0.6), arrows("U"))
		t.expect(final.look.yaw).toBeNear(0, 1e-12)
		t.expect(final.look.pitch).toBeNear(0, 1e-12)
		local first = Look.spring(steer(-1.2, 0.6), { yaw = -1.2, pitch = 0.6 }, arrows("U"), DT)
		t.expect(first.look.pitch).toBeNear(0.6 - Look.rate() * DT, 1e-12)
	end)

	it("let go, the look springs back to the heading at the same rate, and stops springing there", function()
		local frames, final = settle(steer(PI / 2, 0, true), NONE)
		t.expect(final.look).toEqual({ yaw = 0, pitch = 0 })
		t.expect(final.spring).toBe(false)
		t.expect(math.abs(frames * DT - Look.DEFAULT.turnSeconds) <= DT + 1e-9).toBe(true)
	end)

	it(
		"any other look input takes over a spring (a mouse move or a touch drag), from wherever it put the look",
		function()
			local s = Look.spring(steer(PI / 2, 0, true), { yaw = PI / 2, pitch = 0 }, NONE, DT)
			t.expect(s.spring).toBe(true)
			local moved = Look.mouse(s.look, 10, 0)
			local taken = Look.spring(s, moved, NONE, DT)
			t.expect(taken.spring).toBe(false)
			t.expect(taken.look).toEqual(moved)
			local still = Look.spring(taken, taken.look, NONE, DT)
			t.expect(still.look).toEqual(moved)
			local tilted = Look.spring(s, { yaw = s.look.yaw, pitch = 0.1 }, NONE, DT)
			t.expect(tilted.spring).toBe(false)
		end
	)

	it("without arrows or a spring, the look is whatever the mouse made it", function()
		local s = steer(0.3, -0.2)
		local mouse = Look.mouse(s.look, 7, -4)
		t.expect(Look.spring(s, mouse, NONE, DT).look).toEqual(mouse)
		t.expect(Look.spring(s, s.look, NONE, DT).look).toEqual(s.look)
		t.expect(Look.spring(s, s.look, NONE, DT).spring).toBe(false)
	end)

	it("a frame time that is not a positive number moves nothing", function()
		for _, dt in { 0, -1, 0 / 0, math.huge } do
			t.expect(Look.spring(steer(0, 0), { yaw = 0, pitch = 0 }, arrows("L"), dt).look.yaw).toBe(0)
			t.expect(Look.spring(steer(1, 0, true), { yaw = 1, pitch = 0 }, NONE, dt).look.yaw).toBe(1)
		end
	end)

	it("the spring it returns is a fresh table, and what it was given is untouched", function()
		local s = steer(0.1, 0.2, true)
		local look = { yaw = 0.1, pitch = 0.2 }
		for _, a in { arrows("R"), NONE } do
			local out = Look.spring(s, look, a, DT)
			t.expect(out ~= s and out.look ~= s.look and out.look ~= look).toBe(true)
		end
		t.expect(s.look).toEqual({ yaw = 0.1, pitch = 0.2 })
		t.expect(s.spring).toBe(true)
		t.expect(look).toEqual({ yaw = 0.1, pitch = 0.2 })
	end)
end)
