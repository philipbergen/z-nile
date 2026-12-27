--!strict
-- f0212 AC2: shared arena winner bonus (250 x k total), deterministic simultaneous tie-break,
-- winner banner text, top-3 length HUD ranking, and banner reset on next map.
local Arena = require("@logic/Arena")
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

return t.spec("f0212 winner and top 3", function(it)
	it("awards 250 x k total bonus to the winner and sets the banner naming the winner", function()
		local d = drawOf(201)
		local a = Arena.new()
		Arena.join(a, "u1", "Alice", d)
		Arena.join(a, "u2", "Bob", d)
		local w = a.world :: World.World
		w.apples = {}
		local s1 = w.snakes[a.slots["u1"]]
		s1.state, s1.timer, s1.score = "alive", 0, 50
		s1.body = line(10, 10, "E", Maps.goal(1) - 1)
		s1.heading = "E"
		local s2 = w.snakes[a.slots["u2"]]
		s2.state, s2.timer, s2.score = "alive", 0, 20
		s2.body = line(10, 20, "E", 4)
		s2.heading = "E"
		table.insert(w.apples, { x = 11, y = 10 })

		advance(a, 0.25, d)
		t.expect(w.phase).toBe("clear")
		-- 50 initial + 10 apple + 250 win bonus = 310 (not 160 and not 410)
		t.expect(s1.score).toBe(50 + World.TUNING.applePoints * 1 + Arena.WIN_BONUS * 1)
		t.expect(s2.score).toBe(20)
		t.expect(a.winner ~= nil).toBe(true)
		t.expect((a.winner :: Arena.Winner).name).toBe("Alice")
		t.expect((a.winner :: Arena.Winner).map).toBe(1)
		local hud = Arena.hud(a)
		t.expect(hud.winnerBanner).toBe("Alice WINS MAP 1!")

		-- Banner clears when the next map starts
		advance(a, World.TUNING.clearSeconds + 0.05, d)
		t.expect(w.map).toBe(2)
		t.expect(a.winner).toBe(nil)
		t.expect(Arena.hud(a).winnerBanner).toBe("")
	end)

	it("breaks simultaneous map-clear ties by highest pre-bonus score then lowest snake id", function()
		local d = drawOf(202)
		local a = Arena.new()
		Arena.join(a, "u1", "First", d)
		Arena.join(a, "u2", "Second", d)
		local w = a.world :: World.World
		w.apples = {}
		local goal = Maps.goal(1)
		local s1 = w.snakes[a.slots["u1"]]
		local s2 = w.snakes[a.slots["u2"]]
		s1.state, s1.timer, s1.score = "alive", 0, 100
		s2.state, s2.timer, s2.score = "alive", 0, 200
		s1.body = line(10, 8, "E", goal - 1)
		s2.body = line(10, 18, "E", goal - 1)
		s1.heading, s2.heading = "E", "E"
		table.insert(w.apples, { x = 11, y = 8 })
		table.insert(w.apples, { x = 11, y = 18 })

		advance(a, 0.25, d)
		t.expect((a.winner :: Arena.Winner).name).toBe("Second")
		-- Second gets 250 win bonus; First keeps World's 100 clear bonus
		t.expect(s2.score).toBe(200 + 10 + 250)
		t.expect(s1.score).toBe(100 + 10 + 100)
		t.expect(Arena.hud(a).winnerBanner).toBe("Second WINS MAP 1!")
	end)

	it("computes the top 3 of lengths sorted descending with score and id tie-breaks", function()
		local d = drawOf(203)
		local a = Arena.new()
		for i, name in { "Ann", "Ben", "Cid", "Dot" } do
			Arena.join(a, `u{i}`, name, d)
		end
		local w = a.world :: World.World
		w.snakes[1].body, w.snakes[1].score = line(10, 5, "E", 6), 100
		w.snakes[2].body, w.snakes[2].score = line(10, 10, "E", 9), 50
		w.snakes[3].body, w.snakes[3].score = line(10, 15, "E", 6), 200
		w.snakes[4].body, w.snakes[4].score = line(10, 20, "E", 4), 500

		local top = Arena.top3(a)
		t.expect(#top).toBe(3)
		t.expect(top[1]).toEqual({ id = 2, name = "Ben", length = 9 })
		t.expect(top[2]).toEqual({ id = 3, name = "Cid", length = 6 })
		t.expect(top[3]).toEqual({ id = 1, name = "Ann", length = 6 })

		-- Departed snakes are excluded from top 3
		Arena.leave(a, "u2")
		local topAfter = Arena.top3(a)
		t.expect(#topAfter).toBe(3)
		t.expect(topAfter[1].name).toBe("Cid")
		t.expect(topAfter[2].name).toBe("Ann")
		t.expect(topAfter[3].name).toBe("Dot")
	end)

	it("preserves the winner banner during MAP CLEAR even if the winner disconnects", function()
		local d = drawOf(204)
		local a = Arena.new()
		Arena.join(a, "u1", "Champ", d)
		Arena.join(a, "u2", "Runner", d)
		local w = a.world :: World.World
		w.apples = {}
		local s1 = w.snakes[a.slots["u1"]]
		s1.state, s1.timer = "alive", 0
		s1.body = line(10, 10, "E", Maps.goal(1) - 1)
		s1.heading = "E"
		table.insert(w.apples, { x = 11, y = 10 })

		advance(a, 0.25, d)
		t.expect(Arena.hud(a).winnerBanner).toBe("Champ WINS MAP 1!")
		Arena.leave(a, "u1")
		t.expect(Arena.hud(a).winnerBanner).toBe("Champ WINS MAP 1!")
	end)
end)
