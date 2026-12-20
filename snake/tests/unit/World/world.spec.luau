--!strict
-- Unit specs for Logic/World: helpers, TUNING and event fields not covered directly by acceptance specs.
local Maps = require("@logic/Maps")
local World = require("@logic/World")
local t = require("@tests/lib/t")

local function drawOf(seed: number): Maps.Draw
	local s = seed % 2147483646 + 1
	return function(n: number): number
		if type(n) ~= "number" or n < 1 or n ~= math.floor(n) then
			error(`draw: n must be a whole number of at least 1, got {n}`, 2)
		end
		s = (s * 48271) % 2147483647
		return s % n + 1
	end
end

return t.spec("World unit", function(it)
	it("TUNING is frozen with the design's values", function()
		t.expect(table.isfrozen(World.TUNING)).toBe(true)
		t.expect(World.TUNING.lives).toBe(3)
		t.expect(World.TUNING.turnBuffer).toBe(2)
		t.expect(World.TUNING.deathSeconds).toBe(1.5)
		t.expect(World.TUNING.readySeconds).toBe(2)
		t.expect(World.TUNING.clearSeconds).toBe(2)
		t.expect(World.TUNING.appleGrow).toBe(1)
		t.expect(World.TUNING.applePoints).toBe(10)
		t.expect(World.TUNING.clearBonus).toBe(100)
		t.expect(World.TUNING.boostMinLength).toBe(4)
		t.expect(World.TUNING.boostShedSeconds).toBe(0.5)
		t.expect(World.TUNING.goldenIntervalSeconds).toBe(20)
		t.expect(World.TUNING.goldenLifeSeconds).toBe(6)
		t.expect(World.TUNING.goldenGrow).toBe(3)
		t.expect(World.TUNING.goldenPoints).toBe(50)
		t.expect(World.TUNING.crumbGrow).toBe(1)
		t.expect(World.TUNING.crumbPoints).toBe(5)
	end)

	it("World.new returns initial map and placed events", function()
		local w, events = World.new(2, drawOf(1))
		t.expect(w.map).toBe(1)
		t.expect(#events).toBe(3)
		t.expect(events[1]).toEqual({ kind = "map", map = 1 })
		for id = 1, 2 do
			local sp = w.layout.spawns[id]
			t.expect(events[id + 1]).toEqual({
				kind = "placed",
				id = id,
				x = sp.x,
				y = sp.y,
				heading = sp.heading,
			})
		end
	end)

	it("World.goal and World.speed delegate to Maps for the current map", function()
		local d = drawOf(2)
		local w = World.new(1, d)
		t.expect(World.goal(w)).toBe(Maps.goal(1))
		t.expect(World.speed(w)).toBe(Maps.speed(1))
		World.start(w, Maps.roll(5, 1, d), d)
		t.expect(World.goal(w)).toBe(Maps.goal(5))
		t.expect(World.speed(w)).toBe(Maps.speed(5))
	end)

	it("ate event carries the eaten apple coordinates", function()
		local d = drawOf(3)
		local w = World.new(1, d)
		local s = w.snakes[1]
		s.body = { { x = 5, y = 10 }, { x = 4, y = 10 }, { x = 3, y = 10 }, { x = 2, y = 10 } }
		s.heading, s.state, s.timer, s.turns = "E", "alive", 0, {}
		w.apples = { { x = 6, y = 10 }, { x = 15, y = 15 } }
		local events = World.advance(w, 1 / World.speed(w), d)
		t.expect(events).toEqual({ { kind = "ate", id = 1, x = 6, y = 10 } })
	end)

	it("World.safest returns nil when no placement fits", function()
		local d = drawOf(4)
		local w = World.new(1, d)
		w.layout = { map = 1, side = 5, walls = {}, spawns = {} }
		w.snakes[1].state = "dying"
		t.expect(World.safest(w, 1)).toBe(nil)
	end)

	it("World.turn rejects unknown snake ids and non-Left/Right turns", function()
		local d = drawOf(5)
		local w = World.new(1, d)
		t.expect(World.turn(w, 0, "Left")).toBe(false)
		t.expect(World.turn(w, 2, "Right")).toBe(false)
		t.expect(World.turn(w, 1, "Back" :: any)).toBe(false)
	end)

	it("World.new initializes boost, golden, crumb, and shared fields", function()
		local solo = World.new(1, drawOf(6))
		t.expect(solo.shared).toBe(false)
		t.expect(solo.golden).toBe(nil)
		t.expect(solo.goldenTimer).toBe(20)
		t.expect(solo.crumbs).toEqual({})
		t.expect(solo.halfStep).toBe(true)
		t.expect(solo.untilStep).toBe(1 / (2 * World.speed(solo)))
		t.expect(solo.snakes[1].boosting).toBe(false)
		t.expect(solo.snakes[1].shedTimer).toBe(0.5)

		local multi = World.new(2, drawOf(7))
		t.expect(multi.shared).toBe(true)
		t.expect(multi.snakes[1].boosting).toBe(false)
		t.expect(multi.snakes[2].boosting).toBe(false)
	end)

	it("World.boost validates inputs and preserves shedTimer", function()
		local d = drawOf(8)
		local w = World.new(1, d)
		local s = w.snakes[1]
		t.expect(World.boost(w, 0, true)).toBe(false)
		t.expect(World.boost(w, 2, true)).toBe(false)
		t.expect(World.boost(w, 1, "yes" :: any)).toBe(false)
		t.expect(World.boost(w, 1, true)).toBe(true)
		t.expect(s.boosting).toBe(true)
		s.shedTimer = 0.2
		t.expect(World.boost(w, 1, false)).toBe(true)
		t.expect(s.boosting).toBe(false)
		t.expect(s.shedTimer).toBe(0.2)
		s.state = "dying"
		t.expect(World.boost(w, 1, true)).toBe(false)
		s.state = "over"
		t.expect(World.boost(w, 1, true)).toBe(false)
		s.state = "alive"
		w.phase = "clear"
		t.expect(World.boost(w, 1, true)).toBe(false)
		w.phase = "over"
		t.expect(World.boost(w, 1, true)).toBe(false)
	end)

	it("boost, golden, and crumb event payloads match the design", function()
		local d = drawOf(9)
		local w = World.new(2, d)
		w.map = 2
		local s = w.snakes[1]
		s.body = {
			{ x = 5, y = 10 },
			{ x = 4, y = 10 },
			{ x = 3, y = 10 },
			{ x = 2, y = 10 },
			{ x = 1, y = 10 },
		}
		s.heading, s.state, s.timer, s.turns = "E", "alive", 0, {}
		s.boosting, s.shedTimer = true, 0.05
		w.snakes[2].body = { { x = 15, y = 15 }, { x = 14, y = 15 }, { x = 13, y = 15 }, { x = 12, y = 15 } }
		w.snakes[2].state, w.snakes[2].timer = "alive", 0
		w.untilStep = 10
		w.goldenTimer = 10
		local shedEvents = World.advance(w, 0.05, d)
		t.expect(shedEvents).toEqual({ { kind = "shed", id = 1, x = 1, y = 10 } })

		w.golden = { x = 6, y = 10, timer = 5 }
		w.halfStep = true
		w.untilStep = 0.05
		w.apples = { { x = 18, y = 18 }, { x = 18, y = 19 }, { x = 18, y = 20 } }
		s.boosting = true
		s.shedTimer = 10
		local ateGoldenEvents = World.advance(w, 0.05, d)
		t.expect(ateGoldenEvents).toEqual({ { kind = "ateGolden", id = 1, x = 6, y = 10 } })

		w.crumbs = { { x = 7, y = 10 } }
		w.halfStep = true
		w.untilStep = 0.05
		local ateCrumbEvents = World.advance(w, 0.05, d)
		t.expect(ateCrumbEvents).toEqual({ { kind = "ateCrumb", id = 1, x = 7, y = 10 } })

		w.golden = { x = 10, y = 10, timer = 0.05 }
		w.untilStep = 10
		w.goldenTimer = 10
		local expireEvents = World.advance(w, 0.05, d)
		t.expect(expireEvents).toEqual({ { kind = "goldenExpired", x = 10, y = 10 } })

		w.goldenTimer = 0.05
		local spawnEvents = World.advance(w, 0.05, d)
		t.expect(#spawnEvents).toBe(1)
		local spawned = spawnEvents[1]
		local golden = w.golden
		t.expect(golden ~= nil).toBe(true)
		if golden ~= nil then
			t.expect(spawned).toEqual({ kind = "goldenSpawned", x = golden.x, y = golden.y })
		end

		-- shared-arena death emits crumbs event with odd indices
		local s2 = w.snakes[2]
		s2.body = {
			{ x = 1, y = 2 },
			{ x = 2, y = 2 },
			{ x = 3, y = 2 },
			{ x = 4, y = 2 },
		}
		s2.heading, s2.state, s2.turns = "W", "alive", {}
		s.boosting = false
		w.halfStep = false
		w.untilStep = 0.05
		w.goldenTimer = 10
		w.golden = nil
		w.crumbs = {}
		local deathEvents = World.advance(w, 0.05, d)
		t.expect(deathEvents).toEqual({
			{ kind = "died", id = 2, x = 0, y = 2 } :: any,
			{ kind = "crumbs", id = 2, tiles = { { x = 1, y = 2 }, { x = 3, y = 2 } } } :: any,
		})
	end)
end)
