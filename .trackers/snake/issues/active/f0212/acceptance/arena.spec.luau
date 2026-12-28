--!strict
-- f0212 AC1: shared N-player arena lifecycle (cap 24, mid-map join at safest tile, leave freeing seat,
-- slot reuse, w.shared = true even with 1 player, resizing strictly on next map, spread-out spawns).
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

local function countEvents(events: { Arena.Event }, kind: string): number
	local n = 0
	for _, e in events do
		if e.kind == kind then
			n += 1
		end
	end
	return n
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

return t.spec("f0212 arena lifecycle", function(it)
	it("enforces Arena.CAP = 24 and rejects duplicates or overflow", function()
		local d = drawOf(101)
		local a = Arena.new()
		t.expect(Arena.CAP).toBe(24)
		for i = 1, 24 do
			local ok, reason = Arena.join(a, `u{i}`, `P{i}`, d)
			t.expect(ok).toBe(true)
			t.expect(reason).toBe(nil)
		end
		t.expect(Arena.count(a)).toBe(24)
		-- Duplicate rejected
		local dupOk, dupReason = Arena.join(a, "u1", "P1", d)
		t.expect(dupOk).toBe(false)
		t.expect(dupReason).toBe("already joined")
		-- 25th player rejected
		local fullOk, fullReason = Arena.join(a, "u25", "P25", d)
		t.expect(fullOk).toBe(false)
		t.expect(fullReason).toBe("full")
		t.expect(Arena.count(a)).toBe(24)
	end)

	it("sets w.shared = true even with a single player in the shared arena", function()
		local d = drawOf(102)
		local a = Arena.new()
		local ok = Arena.join(a, "u1", "SoloInArena", d)
		t.expect(ok).toBe(true)
		t.expect(a.world ~= nil).toBe(true)
		t.expect((a.world :: World.World).shared).toBe(true)
		t.expect((a.world :: World.World).map).toBe(1)
		t.expect((a.world :: World.World).layout.side).toBe(Maps.side(1))
	end)

	it("mid-map join spawns at World.safest with 2 s Ready without resizing the active map", function()
		local d = drawOf(103)
		local a = Arena.new()
		Arena.join(a, "u1", "Alice", d)
		Arena.join(a, "u2", "Bob", d)
		local w = a.world :: World.World
		local initialSide = w.layout.side
		t.expect(initialSide).toBe(Maps.side(2))

		-- Advance past Ready (sliced to respect Arena.MAX_DT)
		advance(a, 2.0, d)
		-- Compute expected safest tile before joining Bob's rival Charlie
		local expected = World.safest(w, 3)
		t.expect(expected ~= nil).toBe(true)
		local ok = Arena.join(a, "u3", "Charlie", d)
		t.expect(ok).toBe(true)
		-- Arena size stays fixed until the next map
		t.expect(w.layout.side).toBe(initialSide)
		local sid = a.slots["u3"]
		t.expect(sid ~= nil).toBe(true)
		local s3 = w.snakes[sid :: number]
		t.expect(s3.state).toBe("ready")
		t.expect(s3.timer).toBeNear(World.TUNING.readySeconds, 1e-6)
		t.expect(#s3.body).toBe(Maps.TUNING.startLength)
		t.expect(s3.body[1]).toEqual({ x = (expected :: Maps.Spawn).x, y = (expected :: Maps.Spawn).y })
	end)

	it("leaving mid-map marks the snake out without shifting indices and frees the seat for reuse", function()
		local d = drawOf(104)
		local a = Arena.new()
		for i = 1, 24 do
			Arena.join(a, `u{i}`, `P{i}`, d)
		end
		local w = a.world :: World.World
		local sid2 = a.slots["u2"]
		local sid3 = a.slots["u3"]
		t.expect(Arena.leave(a, "u2")).toBe(true)
		t.expect(Arena.leave(a, "u2")).toBe(false)
		t.expect(Arena.count(a)).toBe(23)
		-- Existing snake indices do not shift
		t.expect(a.slots["u3"]).toBe(sid3)
		t.expect(w.snakes[sid2].state).toBe("over")
		-- Re-joining reuses the departed slot without growing #w.snakes
		local lenBefore = #w.snakes
		local ok = Arena.join(a, "u25", "Newcomer", d)
		t.expect(ok).toBe(true)
		t.expect(#w.snakes).toBe(lenBefore)
		t.expect(a.slots["u25"]).toBe(sid2)
		t.expect(w.snakes[sid2].state).toBe("ready")
		t.expect(a.names[sid2]).toBe("Newcomer")
	end)

	it(
		"next map compacts departed slots, absorbs pending joins, and resizes strictly to Maps.side(active)",
		function()
			local d = drawOf(105)
			local a = Arena.new()
			for i = 1, 6 do
				Arena.join(a, `u{i}`, `P{i}`, d)
			end
			local w = a.world :: World.World
			t.expect(w.layout.side).toBe(Maps.side(6))
			-- Leave 4 players mid-map (2 remain)
			Arena.leave(a, "u3")
			Arena.leave(a, "u4")
			Arena.leave(a, "u5")
			Arena.leave(a, "u6")
			-- Force player 1 to clear map 1
			w.apples = {}
			local s1 = w.snakes[a.slots["u1"]]
			s1.state, s1.timer = "alive", 0
			s1.body = line(10, 10, "E", Maps.goal(1) - 1)
			s1.heading = "E"
			table.insert(w.apples, { x = 11, y = 10 })
			local evClear = advance(a, 0.25, d)
			t.expect(countEvents(evClear, "cleared")).toBe(1)
			t.expect(w.phase).toBe("clear")
			-- Joining during MAP CLEAR queues into pendingJoins (3 active total for map 2)
			t.expect((Arena.join(a, "u7", "Latecomer", d))).toBe(true)
			t.expect(Arena.count(a)).toBe(3)
			-- Advance past MAP CLEAR (sliced to respect Arena.MAX_DT)
			advance(a, World.TUNING.clearSeconds + 0.05, d)
			t.expect(w.map).toBe(2)
			t.expect(#w.snakes).toBe(3)
			t.expect(w.layout.side).toBe(Maps.side(3))
			t.expect(a.slots["u1"] ~= nil and a.slots["u2"] ~= nil and a.slots["u7"] ~= nil).toBe(true)
			for _, id in { a.slots["u1"], a.slots["u2"], a.slots["u7"] } do
				t.expect(#w.snakes[id].body).toBe(Maps.TUNING.startLength)
				t.expect(w.snakes[id].state).toBe("ready")
			end
			-- Spread-out spawns stay pairwise separated (>= 12 tiles apart on 3-player map 2)
			for i = 1, 3 do
				for j = i + 1, 3 do
					local b1, b2 = w.snakes[i].body[1], w.snakes[j].body[1]
					local dist = math.abs(b1.x - b2.x) + math.abs(b1.y - b2.y)
					t.expect(dist >= 12).toBe(true)
				end
			end
		end
	)

	it("resets to idle when the last player leaves and resumes cleanly when a new player joins", function()
		local d = drawOf(106)
		local a = Arena.new()
		Arena.join(a, "u1", "Only", d)
		Arena.leave(a, "u1")
		t.expect(Arena.count(a)).toBe(0)
		t.expect(a.world).toBe(nil)
		t.expect(a.winner).toBe(nil)
		-- Stepping an empty arena produces no events and does not error
		t.expect(#Arena.step(a, 1.0, d)).toBe(0)
		-- New player starts fresh on map 1
		Arena.join(a, "u2", "Fresh", d)
		t.expect(a.world ~= nil).toBe(true)
		t.expect((a.world :: World.World).map).toBe(1)
		t.expect((a.world :: World.World).shared).toBe(true)
	end)
end)
