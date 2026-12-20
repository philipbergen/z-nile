--!strict
-- f0213 AC1: SnakeView pure projections (scale, world coords, yaw, interpolation, colours, head visibility,
-- minimap normalization, HUD text & banners, boost FOV, and missing-selfId / side <= 0 safety).
local Maps = require("@logic/Maps")
local SnakeView = require("@logic/SnakeView")
local World = require("@logic/World")
local t = require("@tests/lib/t")

local function sampleSnap(over: { [string]: any }?): any
	local base: { [string]: any } = {
		seq = 1,
		map = 1,
		side = 20,
		goal = 12,
		phase = "play",
		timer = 0,
		walls = {},
		apples = { { x = 10, y = 10 } },
		golden = nil,
		crumbs = { { x = 3, y = 4 } },
		snakes = {
			{
				id = 1,
				name = "Alice",
				body = { { x = 5, y = 5 }, { x = 4, y = 5 }, { x = 3, y = 5 }, { x = 2, y = 5 } },
				heading = "E",
				lives = 3,
				score = 40,
				state = "alive",
				timer = 0,
				boosting = false,
			},
		},
		selfId = 1,
		mapChanged = true,
	}
	if over then
		for k, v in over do
			base[k] = v
		end
	end
	return base
end

return t.spec("f0213 SnakeView", function(it)
	it("sets camera eye height to 0.6 tile and walls/bodies to 1.0 tile", function()
		t.expect(SnakeView.SCALE.eyeRatio).toBeNear(0.6, 1e-9)
		t.expect(SnakeView.SCALE.wallRatio).toBeNear(1.0, 1e-9)
		t.expect(SnakeView.SCALE.eyeHeight).toBeNear(SnakeView.SCALE.tileSize * 0.6, 1e-9)
		t.expect(SnakeView.SCALE.wallHeight).toBeNear(SnakeView.SCALE.tileSize * 1.0, 1e-9)
		t.expect(SnakeView.SCALE.eyeHeight < SnakeView.SCALE.wallHeight).toBe(true)
		t.expect(SnakeView.SCALE.turnSeconds).toBeNear(0.12, 1e-9)
		t.expect(SnakeView.SCALE.boostFov).toBe(8)
	end)

	it("maps tile coords with +x east and +z south and yaw matching Maps.turn and Look", function()
		local s = SnakeView.SCALE.tileSize
		local x1, z1 = SnakeView.world(1, 1)
		local x2, z2 = SnakeView.world(3, 4)
		t.expect(x1).toBeNear(0.5 * s, 1e-9)
		t.expect(z1).toBeNear(0.5 * s, 1e-9)
		t.expect(x2 - x1).toBeNear(2 * s, 1e-9)
		t.expect(z2 - z1).toBeNear(3 * s, 1e-9)

		-- N=0 (-Z), Left of N is W (+pi/2), Right of N is E (-pi/2), S=pi
		t.expect(SnakeView.headingYaw("N")).toBeNear(0, 1e-9)
		t.expect(SnakeView.headingYaw(Maps.turn("N", "Left"))).toBeNear(math.pi / 2, 1e-9)
		t.expect(SnakeView.headingYaw(Maps.turn("N", "Right"))).toBeNear(-math.pi / 2, 1e-9)
		t.expect(math.abs(SnakeView.headingYaw("S"))).toBeNear(math.pi, 1e-9)
	end)

	it("interpolates small head steps, clamps alpha, and snaps on respawn or map jumps", function()
		local x0, y0 = SnakeView.interpolate(nil, { x = 8, y = 9 }, 0.5)
		t.expect(x0).toBeNear(8, 1e-9)
		t.expect(y0).toBeNear(9, 1e-9)

		local xm, ym = SnakeView.interpolate({ x = 5, y = 5 }, { x = 6, y = 5 }, 0.25)
		t.expect(xm).toBeNear(5.25, 1e-9)
		t.expect(ym).toBeNear(5, 1e-9)

		local xl, yl = SnakeView.interpolate({ x = 5, y = 5 }, { x = 6, y = 5 }, -2)
		t.expect(xl).toBeNear(5, 1e-9)
		t.expect(yl).toBeNear(5, 1e-9)

		local xh, yh = SnakeView.interpolate({ x = 5, y = 5 }, { x = 6, y = 5 }, 9)
		t.expect(xh).toBeNear(6, 1e-9)
		t.expect(yh).toBeNear(5, 1e-9)

		local xn, yn = SnakeView.interpolate({ x = 5, y = 5 }, { x = 6, y = 5 }, 0 / 0)
		t.expect(xn).toBeNear(6, 1e-9)
		t.expect(yn).toBeNear(5, 1e-9)

		-- Manhattan distance > 2 snaps directly to currHead
		local xj, yj = SnakeView.interpolate({ x = 2, y = 2 }, { x = 15, y = 12 }, 0.1)
		t.expect(xj).toBeNear(15, 1e-9)
		t.expect(yj).toBeNear(12, 1e-9)
	end)

	it("assigns deterministic colours and hides only the viewer's own head cube in 3D view", function()
		local c1 = SnakeView.color(1)
		local c1b = SnakeView.color(1)
		local c2 = SnakeView.color(2)
		t.expect(c1).toEqual(c1b)
		t.expect(c1.r == c2.r and c1.g == c2.g and c1.b == c2.b).toBe(false)
		t.expect(SnakeView.color(1 + #SnakeView.COLORS)).toEqual(c1)

		local parts = SnakeView.bodyParts({
			{
				id = 1,
				name = "Alice",
				body = { { x = 5, y = 5 }, { x = 4, y = 5 } },
				heading = "E",
				lives = 3,
				score = 0,
				state = "alive",
				timer = 0,
				boosting = false,
			},
			{
				id = 2,
				name = "Bob",
				body = { { x = 12, y = 12 }, { x = 11, y = 12 } },
				heading = "N",
				lives = 3,
				score = 10,
				state = "alive",
				timer = 0,
				boosting = true,
			},
		}, 1)
		t.expect(#parts).toBe(2)
		t.expect(parts[1].headVisible).toBe(false)
		t.expect(parts[1].name).toBe("Alice")
		t.expect(parts[1].color).toEqual(c1)
		t.expect(parts[2].headVisible).toBe(true)
		t.expect(parts[2].name).toBe("Bob")
		t.expect(parts[2].color).toEqual(c2)
		t.expect(parts[2].boosting).toBe(true)
	end)

	it(
		"projects walls, apples, golden apple, crumbs, and snakes onto normalized minimap coordinates",
		function()
			local walls: { Maps.Wall } = {
				{ x = 5, y = 6, dir = "H", length = 4 },
				{ x = 11, y = 3, dir = "V", length = 5 },
			}
			local snap = sampleSnap({
				side = 20,
				walls = walls,
				apples = { { x = 1, y = 1 }, { x = 20, y = 20 } },
				golden = { x = 10, y = 15, timer = 3 },
				crumbs = { { x = 8, y = 4 } },
				snakes = {
					{
						id = 1,
						name = "Alice",
						body = { { x = 5, y = 5 }, { x = 4, y = 5 } },
						heading = "E",
						lives = 3,
						score = 20,
						state = "alive",
						timer = 0,
						boosting = false,
					},
					{
						id = 2,
						name = "Bob",
						body = { { x = 15, y = 15 } },
						heading = "N",
						lives = 2,
						score = 50,
						state = "ready",
						timer = 1,
						boosting = false,
					},
				},
			})
			local mm = SnakeView.minimap(snap, {})
			t.expect(#mm.walls).toBe(2)
			t.expect(mm.walls[1].x).toBeNear(4 / 20, 1e-9)
			t.expect(mm.walls[1].y).toBeNear(5 / 20, 1e-9)
			t.expect(mm.walls[1].w).toBeNear(4 / 20, 1e-9)
			t.expect(mm.walls[1].h).toBeNear(1 / 20, 1e-9)
			t.expect(mm.walls[2].w).toBeNear(1 / 20, 1e-9)
			t.expect(mm.walls[2].h).toBeNear(5 / 20, 1e-9)

			t.expect(#mm.apples).toBe(2)
			t.expect(mm.apples[1].x).toBeNear(0.5 / 20, 1e-9)
			t.expect(mm.apples[1].y).toBeNear(0.5 / 20, 1e-9)
			t.expect(mm.apples[2].x).toBeNear(19.5 / 20, 1e-9)
			t.expect(mm.apples[2].y).toBeNear(19.5 / 20, 1e-9)

			t.expect(mm.golden ~= nil).toBe(true)
			t.expect((mm.golden :: any).x).toBeNear(9.5 / 20, 1e-9)
			t.expect((mm.golden :: any).y).toBeNear(14.5 / 20, 1e-9)
			t.expect((mm.golden :: any).fraction).toBeNear(3 / World.TUNING.goldenLifeSeconds, 1e-9)

			t.expect(#mm.crumbs).toBe(1)
			t.expect(mm.crumbs[1].x).toBeNear(7.5 / 20, 1e-9)
			t.expect(mm.crumbs[1].y).toBeNear(3.5 / 20, 1e-9)

			t.expect(#mm.snakes).toBe(2)
			t.expect(mm.snakes[1].isSelf).toBe(true)
			t.expect(mm.snakes[1].heading).toBe("E")
			t.expect(mm.snakes[2].isSelf).toBe(false)
			t.expect(mm.snakes[2].heading).toBe("N")

			-- cachedWalls fallback when steady snapshot omits walls
			local steady = sampleSnap({ mapChanged = false })
			steady.walls = nil
			local mmCached = SnakeView.minimap(steady, walls)
			t.expect(#mmCached.walls).toBe(2)

			-- side <= 0 returns empty minimap safely (no divide by zero / NaN)
			local empty = SnakeView.minimap(sampleSnap({ side = 0 }), walls)
			t.expect(empty.walls).toEqual({})
			t.expect(empty.apples).toEqual({})
			t.expect(empty.golden).toBe(nil)
			t.expect(empty.crumbs).toEqual({})
			t.expect(empty.snakes).toEqual({})
		end
	)

	it(
		"formats HUD fields, MAP CLEAR and Ready banners, boost indicator, golden timer, and missing selfId safely",
		function()
			local play = SnakeView.hud(sampleSnap({
				map = 2,
				goal = 14,
				golden = { x = 8, y = 8, timer = 2.1 },
				snakes = {
					{
						id = 1,
						name = "Alice",
						body = {
							{ x = 5, y = 5 },
							{ x = 4, y = 5 },
							{ x = 3, y = 5 },
							{ x = 2, y = 5 },
							{ x = 1, y = 5 },
						},
						heading = "E",
						lives = 2,
						score = 130,
						state = "alive",
						timer = 0,
						boosting = true,
					},
				},
			}))
			t.expect(play.length).toBe(5)
			t.expect(play.goal).toBe(14)
			t.expect(play.lengthText).toBe("5 / 14")
			t.expect(play.map).toBe(2)
			t.expect(play.lives).toBe(2)
			t.expect(play.score).toBe(130)
			t.expect(play.banner).toBe("")
			t.expect(play.showBoost).toBe(true)
			t.expect(play.goldenSeconds).toBe(3)
			t.expect((play :: any).top3).toBe(nil)

			local readyHud = SnakeView.hud(sampleSnap({
				snakes = {
					{
						id = 1,
						name = "Alice",
						body = {
							{ x = 5, y = 5 },
							{ x = 4, y = 5 },
							{ x = 3, y = 5 },
							{ x = 2, y = 5 },
						},
						heading = "E",
						lives = 3,
						score = 0,
						state = "ready",
						timer = 2,
						boosting = true,
					},
				},
			}))
			t.expect(readyHud.banner).toBe("Ready")
			t.expect(readyHud.showBoost).toBe(false)
			t.expect(readyHud.goldenSeconds).toBe(nil)

			local clearHud = SnakeView.hud(sampleSnap({ phase = "clear", timer = 2 }))
			t.expect(clearHud.banner).toBe("MAP CLEAR")

			-- Missing selfId yields safe zeroes and clear banner only
			local missing = SnakeView.hud(sampleSnap({ selfId = 99 }))
			t.expect(missing.length).toBe(0)
			t.expect(missing.lives).toBe(0)
			t.expect(missing.score).toBe(0)
			t.expect(missing.showBoost).toBe(false)
			t.expect(missing.banner).toBe("")

			local missingClear = SnakeView.hud(sampleSnap({ selfId = 99, phase = "clear" }))
			t.expect(missingClear.banner).toBe("MAP CLEAR")
		end
	)

	it("widens FOV only when boosting and alive", function()
		t.expect(SnakeView.boostFov(true, true)).toBe(8)
		t.expect(SnakeView.boostFov(true, false)).toBe(0)
		t.expect(SnakeView.boostFov(false, true)).toBe(0)
		t.expect(SnakeView.boostFov(false, false)).toBe(0)
	end)
end)
