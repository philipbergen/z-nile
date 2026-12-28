--!strict
local Arena = require("@logic/Arena")
local Maps = require("@logic/Maps")
local World = require("@logic/World")
local t = require("@tests/lib/t")

local function drawOf(seed: number): Maps.Draw
	local s = seed % 2147483646 + 1
	return function(n: number): number
		s = (s * 48271) % 2147483647
		return s % n + 1
	end
end

local function line(x: number, y: number, heading: Maps.Heading, n: number): { Maps.Tile }
	local v = Maps.step(heading)
	local out = {}
	for i = 0, n - 1 do
		table.insert(out, { x = x - v.x * i, y = y - v.y * i })
	end
	return out
end

local function advance(a: Arena.Arena, total: number, d: Maps.Draw): { Arena.Event }
	local out: { Arena.Event } = {}
	local left = total
	while left > 1e-9 do
		local slice = math.min(left, Arena.MAX_DT)
		left -= slice
		for _, e in Arena.step(a, slice, d) do
			table.insert(out, e)
		end
	end
	return out
end

return t.spec("Arena unit", function(it)
	it("starts idle and returns nil snapshot", function()
		local a = Arena.new()
		t.expect(Arena.count(a)).toBe(0)
		t.expect(Arena.snapshot(a, true)).toBe(nil)
		t.expect(#Arena.top3(a)).toBe(0)
		t.expect(Arena.hud(a).winnerBanner).toBe("")
	end)

	it("resizes map 1 when gathering before play begins", function()
		local d = drawOf(1)
		local a = Arena.new()
		local ok1 = Arena.join(a, "u1", "A", d)
		t.expect(ok1).toBe(true)
		t.expect((a.world :: World.World).layout.side).toBe(Maps.side(1))
		t.expect((a.world :: World.World).shared).toBe(true)
		local ok2 = Arena.join(a, "u2", "B", d)
		t.expect(ok2).toBe(true)
		t.expect((a.world :: World.World).layout.side).toBe(Maps.side(2))
		t.expect((a.world :: World.World).shared).toBe(true)
	end)

	it("keeps dynamic slot mapping across map-clear compaction", function()
		local d = drawOf(2)
		local a = Arena.new()
		Arena.join(a, "u1", "A", d)
		Arena.join(a, "u2", "B", d)
		Arena.join(a, "u3", "C", d)
		Arena.leave(a, "u1")
		local w = a.world :: World.World
		w.apples = {}
		local s2 = w.snakes[a.slots["u2"]]
		s2.state, s2.timer = "alive", 0
		s2.body = line(10, 10, "E", Maps.goal(1) - 1)
		s2.heading = "E"
		table.insert(w.apples, { x = 11, y = 10 })
		advance(a, 0.25, d)
		t.expect(w.phase).toBe("clear")
		advance(a, World.TUNING.clearSeconds + 0.05, d)
		t.expect(w.map).toBe(2)
		t.expect(#w.snakes).toBe(2)
		t.expect(a.slots["u1"]).toBe(nil)
		t.expect(a.slots["u2"]).toBe(1)
		t.expect(a.slots["u3"]).toBe(2)
	end)

	it("breaks simultaneous clear tie by lowest id when pre-bonus scores match", function()
		local d = drawOf(3)
		local a = Arena.new()
		Arena.join(a, "u1", "First", d)
		Arena.join(a, "u2", "Second", d)
		local w = a.world :: World.World
		w.apples = {}
		local goal = Maps.goal(1)
		local s1 = w.snakes[1]
		local s2 = w.snakes[2]
		s1.state, s1.timer, s1.score = "alive", 0, 50
		s2.state, s2.timer, s2.score = "alive", 0, 50
		s1.body = line(10, 8, "E", goal - 1)
		s2.body = line(10, 18, "E", goal - 1)
		s1.heading, s2.heading = "E", "E"
		table.insert(w.apples, { x = 11, y = 8 })
		table.insert(w.apples, { x = 11, y = 18 })
		advance(a, 0.25, d)
		t.expect((a.winner :: Arena.Winner).id).toBe(1)
		t.expect(s1.score).toBe(50 + World.TUNING.applePoints + Arena.WIN_BONUS)
		t.expect(s2.score).toBe(50 + World.TUNING.applePoints + World.TUNING.clearBonus)
	end)

	it("encodes stateCode, boostCode, and dirCode in compact snapshot", function()
		local d = drawOf(4)
		local a = Arena.new()
		Arena.join(a, "u1", "Alice", d)
		local w = a.world :: World.World
		w.layout.walls = { { x = 5, y = 5, dir = "H", length = 3 }, { x = 10, y = 6, dir = "V", length = 4 } }
		Arena.intent(a, "u1", "boost", true, 1.0)
		local full = Arena.snapshot(a, true) :: Arena.CompactSnapshot
		t.expect(full.wl).toEqual({ 5, 5, 0, 3, 10, 6, 1, 4 })
		t.expect(full.s[1][6]).toBe(0) -- ready
		t.expect(full.s[1][7]).toBe(1) -- boosting
		advance(a, 2.0, d)
		local alive = Arena.snapshot(a, false) :: Arena.CompactSnapshot
		t.expect(alive.s[1][6]).toBe(1) -- alive
		t.expect(alive.d).toBe(nil)
	end)
end)
