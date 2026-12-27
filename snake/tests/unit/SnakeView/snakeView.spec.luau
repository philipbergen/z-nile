--!strict
-- Unit specs for Logic/SnakeView: frozen tables, palette distinctness, boundary clamping, and edge cases.
local SnakeView = require("@logic/SnakeView")
local World = require("@logic/World")
local t = require("@tests/lib/t")

local function baseSnap(over: { [string]: any }?): any
	local s: { [string]: any } = {
		seq = 1,
		map = 1,
		side = 20,
		goal = 12,
		phase = "play",
		timer = 0,
		walls = {},
		apples = {},
		golden = nil,
		crumbs = {},
		snakes = {
			{
				id = 1,
				name = "Alice",
				body = { { x = 5, y = 5 }, { x = 4, y = 5 }, { x = 3, y = 5 }, { x = 2, y = 5 } },
				heading = "E",
				lives = 3,
				score = 0,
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
			s[k] = v
		end
	end
	return s
end

return t.spec("SnakeView unit", function(it)
	it("freezes all constant tables and exposes 8 distinct palette colors", function()
		t.expect(table.isfrozen(SnakeView.SCALE)).toBe(true)
		t.expect(table.isfrozen(SnakeView.COLORS)).toBe(true)
		t.expect(table.isfrozen(SnakeView.FOOD_COLORS)).toBe(true)
		t.expect(table.isfrozen(SnakeView.KEYS)).toBe(true)
		t.expect(table.isfrozen(SnakeView.PAD_KEYS)).toBe(true)
		t.expect(#SnakeView.COLORS).toBe(8)
		local seen: { [string]: boolean } = {}
		for _, c in SnakeView.COLORS do
			t.expect(table.isfrozen(c)).toBe(true)
			local key = `{c.r},{c.g},{c.b}`
			t.expect(seen[key]).toBe(nil)
			seen[key] = true
		end
	end)

	it("clamps id in color() for zero, negative, and fractional ids", function()
		local c1 = SnakeView.color(1)
		t.expect(SnakeView.color(0)).toEqual(c1)
		t.expect(SnakeView.color(-5)).toEqual(c1)
		t.expect(SnakeView.color(1.9)).toEqual(c1)
		t.expect(SnakeView.color(9)).toEqual(c1)
	end)

	it("interpolates at Manhattan distance 2 and snaps at distance 3", function()
		local x2, y2 = SnakeView.interpolate({ x = 5, y = 5 }, { x = 6, y = 6 }, 0.5)
		t.expect(x2).toBeNear(5.5, 1e-9)
		t.expect(y2).toBeNear(5.5, 1e-9)
		local x3, y3 = SnakeView.interpolate({ x = 5, y = 5 }, { x = 7, y = 6 }, 0.5)
		t.expect(x3).toBeNear(7, 1e-9)
		t.expect(y3).toBeNear(6, 1e-9)
	end)

	it("clamps golden fraction in minimap and goldenSeconds ceil boundary in hud", function()
		local mmHigh = SnakeView.minimap(
			baseSnap({ golden = { x = 4, y = 4, timer = World.TUNING.goldenLifeSeconds + 10 } }),
			{}
		)
		t.expect((mmHigh.golden :: any).fraction).toBeNear(1, 1e-9)
		local mmLow = SnakeView.minimap(baseSnap({ golden = { x = 4, y = 4, timer = -2 } }), {})
		t.expect((mmLow.golden :: any).fraction).toBeNear(0, 1e-9)

		local hudTiny = SnakeView.hud(baseSnap({ golden = { x = 4, y = 4, timer = 0.01 } }))
		t.expect(hudTiny.goldenSeconds).toBe(1)
		local hudZero = SnakeView.hud(baseSnap({ golden = { x = 4, y = 4, timer = 0 } }))
		t.expect(hudZero.goldenSeconds).toBe(1)
		local hudFull = SnakeView.hud(baseSnap({ golden = { x = 4, y = 4, timer = 6 } }))
		t.expect(hudFull.goldenSeconds).toBe(6)
	end)

	it(
		"orders touch buttons LEFT, RIGHT, BOOST and enforces minimum target size on tiny viewports",
		function()
			local layout = SnakeView.touchLayout(320, 100)
			t.expect(layout.buttons[1].name).toBe("LEFT")
			t.expect(layout.buttons[2].name).toBe("RIGHT")
			t.expect(layout.buttons[3].name).toBe("BOOST")
			for _, btn in layout.buttons do
				t.expect(btn.rect.w).toBe(SnakeView.MIN_TOUCH_TARGET)
				t.expect(btn.rect.h).toBe(SnakeView.MIN_TOUCH_TARGET)
				t.expect(btn.rect.y >= 0).toBe(true)
			end
		end
	)

	it("handles dying and over states cleanly in hud", function()
		local dying = SnakeView.hud(baseSnap({
			snakes = {
				{
					id = 1,
					name = "Alice",
					body = { { x = 5, y = 5 } },
					heading = "E",
					lives = 2,
					score = 10,
					state = "dying",
					timer = 1,
					boosting = true,
				},
			},
		}))
		t.expect(dying.banner).toBe("")
		t.expect(dying.showBoost).toBe(false)
		t.expect(dying.lives).toBe(2)

		local over = SnakeView.hud(baseSnap({
			phase = "over",
			snakes = {
				{
					id = 1,
					name = "Alice",
					body = { { x = 5, y = 5 } },
					heading = "E",
					lives = 0,
					score = 50,
					state = "over",
					timer = 0,
					boosting = false,
				},
			},
		}))
		t.expect(over.banner).toBe("")
		t.expect(over.showBoost).toBe(false)
		t.expect(over.score).toBe(50)
	end)
end)
