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
end)
