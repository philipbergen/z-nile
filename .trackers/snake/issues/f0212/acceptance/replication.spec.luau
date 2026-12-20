--!strict
-- f0212 AC3: intent validation & per-player rate limiting (unthrottled boost release),
-- dt clamping, and compact flat-packed snapshots within E6's bandwidth budget.
local Arena = require("@logic/Arena")
local Maps = require("@logic/Maps")
local serde = require("@lune/serde")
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

return t.spec("f0212 intents and replication", function(it)
	it(
		"validates intents and rate-limits per player without blocking other players or boost release",
		function()
			local d = drawOf(301)
			local a = Arena.new()
			Arena.join(a, "u1", "Alice", d)
			Arena.join(a, "u2", "Bob", d)
			t.expect(Arena.INTENT_MIN_GAP).toBeNear(0.02, 1e-9)

			-- Invalid intents rejected
			t.expect(Arena.intent(a, "u1", "turn", "Back", 1.0)).toBe(false)
			t.expect(Arena.intent(a, "u1", "boost", "yes", 1.0)).toBe(false)
			t.expect(Arena.intent(a, "unknown", "turn", "Left", 1.0)).toBe(false)
			t.expect(Arena.intent(a, "u1", "teleport", { x = 1, y = 1 }, 1.0)).toBe(false)

			-- Rapid repeat for u1 dropped, while u2 is independent
			t.expect(Arena.intent(a, "u1", "boost", true, 1.000)).toBe(true)
			t.expect(Arena.intent(a, "u1", "turn", "Left", 1.005)).toBe(false)
			t.expect(Arena.intent(a, "u2", "turn", "Right", 1.005)).toBe(true)
			-- Boost release (false) is NEVER rate-limited so boost cannot stick
			t.expect(Arena.intent(a, "u1", "boost", false, 1.006)).toBe(true)
			-- After gap passes, u1 turn accepted
			t.expect(Arena.intent(a, "u1", "turn", "Left", 1.030)).toBe(true)
		end
	)

	it("clamps dt to MAX_DT and ignores non-finite or non-positive dt", function()
		local d = drawOf(302)
		local a = Arena.new()
		Arena.join(a, "u1", "Alice", d)
		t.expect(Arena.MAX_DT).toBeNear(0.1, 1e-9)
		t.expect(#Arena.step(a, 0, d)).toBe(0)
		t.expect(#Arena.step(a, -1, d)).toBe(0)
		t.expect(#Arena.step(a, 0 / 0, d)).toBe(0)
		t.expect(#Arena.step(a, math.huge, d)).toBe(0)

		-- Huge lag spike clamps to 0.1 s (does not finish 2.0 s Ready)
		Arena.step(a, 10.0, d)
		local w = a.world :: any
		t.expect(w.snakes[1].state).toBe("ready")
		t.expect(w.snakes[1].timer).toBeNear(1.9, 1e-6)
	end)

	it("encodes compact flat-packed snapshots omitting static fields on steady ticks", function()
		local d = drawOf(303)
		local a = Arena.new()
		t.expect(Arena.SNAPSHOT_RATE).toBe(10)
		for i = 1, 24 do
			Arena.join(a, `u{i}`, `Player{i}`, d)
		end

		local full = Arena.snapshot(a, true)
		t.expect(full ~= nil).toBe(true)
		local f = full :: any
		t.expect(f.d).toBe(Maps.side(24))
		t.expect(f.g).toBe(Maps.goal(1))
		t.expect(type(f.wl)).toBe("table")
		t.expect(type(f.n)).toBe("table")
		t.expect(#f.s).toBe(24)
		-- Bodies are flat-packed [x1, y1, x2, y2, ...]
		t.expect(#f.s[1][2]).toBe(Maps.TUNING.startLength * 2)

		local steady = Arena.snapshot(a, false)
		local st = steady :: any
		t.expect(st.d).toBe(nil)
		t.expect(st.g).toBe(nil)
		t.expect(st.wl).toBe(nil)
		t.expect(st.n).toBe(nil)
		t.expect(#st.s).toBe(24)

		-- E6 budget guard: 24-player steady compact JSON stays well below 2048 B (~20 KB/s @ 10 Hz)
		local bytes = #serde.encode("json", steady)
		t.expect(bytes <= 2048).toBe(true)
	end)
end)
