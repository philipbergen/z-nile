--!strict
-- f0215 AC1: World.revive restores an out snake with 3 lives, keeping score and map,
-- clears turns/grow/boost, and places it via World.safest (or defers cleanly on crowded boards / MAP CLEAR).
local Maps = require("@logic/Maps")
local World = require("@logic/World")
local t = require("@tests/lib/t")

local function seeded(seed: number): Maps.Draw
	local s = seed
	return function(n: number): number
		assert(n >= 1 and n == math.floor(n), `bad draw({n})`)
		s = (s * 48271) % 2147483647
		return (s % n) + 1
	end
end

local function makeOverSolo(seed: number): (any, Maps.Draw)
	local d = seeded(seed)
	local w: any = World.new(1, d)
	local s = w.snakes[1]
	s.score = 170
	w.map = 3
	w.layout = Maps.roll(3, 1, d)
	s.lives = 0
	s.state = "over"
	s.timer = 0
	s.turns = { "Left", "Right" }
	s.grow = 2
	s.boosting = true
	s.shedTimer = 0.1
	w.phase = "over"
	return w, d
end

return t.spec("f0215 World.revive", function(it)
	it(
		"revives an out solo snake with 3 lives keeping score and map, placed Ready with 4 segments",
		function()
			local w, d = makeOverSolo(11)
			local expected = World.safest(w, 1)
			t.assert(expected ~= nil, "expected a safe spawn on map 3")
			local ok, events = World.revive(w, 1, d)
			t.expect(ok).toBe(true)
			local s = w.snakes[1]
			t.expect(w.phase).toBe("play")
			t.expect(w.map).toBe(3)
			t.expect(s.score).toBe(170)
			t.expect(s.lives).toBe(World.TUNING.lives)
			t.expect(s.state).toBe("ready")
			t.expect(s.timer).toBe(World.TUNING.readySeconds)
			t.expect(#s.body).toBe(Maps.TUNING.startLength)
			t.expect(s.turns).toEqual({})
			t.expect(s.grow).toBe(0)
			t.expect(s.boosting).toBe(false)
			t.expect(s.shedTimer).toBe(World.TUNING.boostShedSeconds)
			if expected then
				t.expect(s.body[1]).toEqual({ x = expected.x, y = expected.y })
				t.expect(s.heading).toBe(expected.heading)
			end
			local sawRevived, sawPlaced = false, false
			for _, e in events do
				if e.kind == "revived" and e.id == 1 then
					sawRevived = true
				elseif e.kind == "placed" and e.id == 1 then
					sawPlaced = true
				end
			end
			t.expect(sawRevived).toBe(true)
			t.expect(sawPlaced).toBe(true)
		end
	)

	it("revives one out snake in a shared arena without disturbing other snakes", function()
		local d = seeded(29)
		local w: any = World.new(3, d)
		w.snakes[1].lives = 0
		w.snakes[1].state = "over"
		w.snakes[1].score = 95
		local s2Before = {
			x = w.snakes[2].body[1].x,
			y = w.snakes[2].body[1].y,
			score = w.snakes[2].score,
			lives = w.snakes[2].lives,
			state = w.snakes[2].state,
		}
		w.snakes[2].score = 40
		s2Before.score = 40
		w.snakes[3].state = "alive"
		local ok, events = World.revive(w, 1, d)
		t.expect(ok).toBe(true)
		t.expect(w.phase).toBe("play")
		t.expect(w.snakes[1].lives).toBe(3)
		t.expect(w.snakes[1].score).toBe(95)
		t.expect(w.snakes[1].state).toBe("ready")
		t.expect(w.snakes[2].body[1]).toEqual({ x = s2Before.x, y = s2Before.y })
		t.expect(w.snakes[2].score).toBe(40)
		t.expect(w.snakes[2].lives).toBe(s2Before.lives)
		t.expect(w.snakes[2].state).toBe(s2Before.state)
		t.expect(w.snakes[3].state).toBe("alive")
		t.expect(#events >= 2).toBe(true)
	end)

	it("clears crumbs and golden apple under the revived body without scoring or growing", function()
		local w, d = makeOverSolo(7)
		local sp = World.safest(w, 1)
		t.assert(sp ~= nil, "expected a safe spawn")
		if sp then
			local step = Maps.step(sp.heading)
			local head = { x = sp.x, y = sp.y }
			local tail = { x = sp.x - step.x * 3, y = sp.y - step.y * 3 }
			w.crumbs = { head, { x = 1, y = 1 } }
			w.golden = { x = tail.x, y = tail.y, timer = 5 }
		end
		local ok = World.revive(w, 1, d)
		t.expect(ok).toBe(true)
		t.expect(w.snakes[1].score).toBe(170)
		t.expect(w.snakes[1].grow).toBe(0)
		t.expect(w.golden).toBe(nil)
		t.expect(#w.crumbs).toBe(1)
		t.expect(w.crumbs[1]).toEqual({ x = 1, y = 1 })
	end)

	it("defers placement via dying/timer=0 when World.safest returns nil on a full board", function()
		local d = seeded(5)
		local w: any = World.new(1, d)
		local side = 5
		w.layout = { map = 1, side = side, walls = {}, spawns = { { x = 4, y = 3, heading = "E" } } }
		w.apples = {}
		for y = 1, side do
			for x = 1, side do
				table.insert(w.apples, { x = x, y = y })
			end
		end
		w.snakes[1].lives = 0
		w.snakes[1].state = "over"
		w.snakes[1].score = 50
		w.phase = "over"
		local ok, events = World.revive(w, 1, d)
		t.expect(ok).toBe(true)
		t.expect(w.phase).toBe("play")
		t.expect(w.snakes[1].lives).toBe(3)
		t.expect(w.snakes[1].score).toBe(50)
		t.expect(w.snakes[1].state).toBe("dying")
		t.expect(w.snakes[1].timer).toBe(0)
		t.expect(#events).toBe(1)
		t.expect(events[1].kind).toBe("revived")
	end)

	it("defers placement until the next map when revived during MAP CLEAR", function()
		local d = seeded(19)
		local w: any = World.new(2, d)
		w.phase = "clear"
		w.timer = 1.5
		w.map = 2
		w.snakes[1].lives = 0
		w.snakes[1].state = "over"
		w.snakes[1].score = 120
		local ok, events = World.revive(w, 1, d)
		t.expect(ok).toBe(true)
		t.expect(w.phase).toBe("clear")
		t.expect(w.timer).toBe(1.5)
		t.expect(w.snakes[1].lives).toBe(3)
		t.expect(w.snakes[1].score).toBe(120)
		t.expect(w.snakes[1].state).toBe("dying")
		t.expect(w.snakes[1].timer).toBe(0)
		t.expect(#events).toBe(1)
		t.expect(events[1].kind).toBe("revived")
		World.advance(w, 1.5, d)
		t.expect(w.map).toBe(3)
		t.expect(w.snakes[1].state).toBe("ready")
		t.expect(w.snakes[1].lives).toBe(3)
		t.expect(w.snakes[1].score).toBe(120)
	end)

	it("refuses unknown snakes or snakes that are not out", function()
		local d = seeded(3)
		local w: any = World.new(1, d)
		local okAlive, evAlive = World.revive(w, 1, d)
		t.expect(okAlive).toBe(false)
		t.expect(#evAlive).toBe(0)
		w.snakes[1].state = "dying"
		w.snakes[1].lives = 1
		local okDying = World.revive(w, 1, d)
		t.expect(okDying).toBe(false)
		local okMissing, evMissing = World.revive(w, 99, d)
		t.expect(okMissing).toBe(false)
		t.expect(#evMissing).toBe(0)
	end)
end)
