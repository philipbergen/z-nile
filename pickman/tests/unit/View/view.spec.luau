--!strict
-- View constants and small behaviours the acceptance specs don't pin.
local Maze = require("@logic/Maze")
local View: any = require("@logic/View")
local t = require("@tests/lib/t")

return t.spec("View extras", function(it)
	it("has the designed scale and deletes generic look helpers moved to Arcade", function()
		t.expect(View.SCALE).toEqual({ tileStuds = 8, wallHeight = 9, eyeHeight = 4, fieldOfView = 80 })
		for _, removed in
			{
				"TURN_SECONDS",
				"MAX_PITCH",
				"MOUSE_RADIANS_PER_PIXEL",
				"alpha",
				"approachYaw",
				"turnRate",
				"look",
				"snap",
				"press",
				"arrowQuarters",
				"steer",
			}
		do
			t.expect(View[removed]).toBe(nil)
		end
	end)

	it("walls on a vertical-only tunnel repeat rows, not columns", function()
		local shaft = Maze.parse({ "#.#", "#P#", "#.#" })
		local rects = View.walls(shaft, 1)
		local rows = {}
		for _, r in rects do
			rows[r.y0] = r
			t.expect(r.x0 >= 0 and r.x1 <= 2).toBe(true)
		end
		t.expect(rows[-1] ~= nil and rows[3] ~= nil).toBe(true)
	end)

	it("lookDir maps only look actions to arcade directions", function()
		t.expect(View.lookDir("LookUp")).toBe("up")
		t.expect(View.lookDir("LookDown")).toBe("down")
		t.expect(View.lookDir("LookLeft")).toBe("left")
		t.expect(View.lookDir("LookRight")).toBe("right")
		t.expect(View.lookDir("Forward")).toBe(nil)
		t.expect(View.lookDir(nil)).toBe(nil)
	end)

	it("pointStep steps yaw through approach and clamps pitch toward zero", function()
		local seenTarget, seenStep = 0, 0
		local next = View.pointStep(
			{ yaw = 0, pitch = 0.3 },
			1,
			0.1,
			function(_cur: number, target: number, maxStep: number): number
				seenTarget, seenStep = target, maxStep
				return target / 2
			end
		)
		t.expect(seenTarget).toBeNear(math.pi / 2, 1e-12)
		t.expect(seenStep).toBeNear(0.1, 1e-12)
		t.expect(next.yaw).toBeNear(math.pi / 4, 1e-12)
		t.expect(next.pitch).toBeNear(0.2, 1e-12)
	end)

	it("the key map is frozen", function()
		t.expect(function()
			(View.KEYS :: any).Q = "Back"
		end).toThrow()
	end)

	it("places a pellet at its tile's world centre at the pellet height", function()
		t.expect(View.pellet({ x = 2, y = 3, kind = "pellet" }))
			.toEqual({ x = 16, y = 3, z = 24, diameter = 1 })
		t.expect(View.pellet({ x = 2, y = 3, kind = "power" }).diameter).toBe(3)
	end)

	it("pulses only power pellets, from full size down to pulseMin and back", function()
		t.expect(View.pulse("pellet", 0.25)).toBe(1)
		t.expect(View.pulse("power", 0)).toBeNear(1, 1e-9)
		t.expect(View.pulse("power", 0.25)).toBeNear(0.7, 1e-9)
	end)

	it(
		"pointQuarters prefers arrows over point and ignores non-finite point; aim rounds ties to ahead or behind",
		function()
			t.expect(View.pointQuarters(nil, nil)).toBe(nil)
			t.expect(View.pointQuarters(nil, 0.75)).toBe(0.75)
			t.expect(View.pointQuarters(nil, 0 / 0)).toBe(nil)
			t.expect(View.pointQuarters(nil, math.huge)).toBe(nil)
			t.expect(View.pointQuarters(0, 1)).toBe(0)
			t.expect(View.aim("N", 0, 0)).toBe("N")
			t.expect(View.aim("N", 0, 0.5)).toBe("N")
			t.expect(View.aim("N", 0, 1.5)).toBe("S")
			t.expect(View.aim("N", 0, 1)).toBe("W")
			t.expect(View.aim("N", -math.pi / 2, nil)).toBe("E")
			t.expect(View.aim("N", 0, 0 / 0)).toBe("N")
			t.expect(View.aim("N", math.pi / 2, math.huge)).toBe("W")
			t.expect(View.aim("N", -math.pi / 2, -math.huge)).toBe("E")
		end
	)
end)
