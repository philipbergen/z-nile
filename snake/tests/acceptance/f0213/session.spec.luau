--!strict
-- f0213 AC3: SnakeSession pure solo session (World.new(1), initial timestamps, intent validation, rate limiting
-- with unthrottled boost release & refused-intent handling, dt clamping, immediate transition snapshots, map
-- transition mapChanged, 15 Hz steady cap, non-finite now safety, and snapshot isolation).
local Rng = require("@arcade/Logic/Rng")
local SnakeSession = require("@logic/SnakeSession")
local World = require("@logic/World")
local t = require("@tests/lib/t")

local function drawOf(seed: number): (number) -> number
	return Rng.draw(Rng.new(seed))
end

return t.spec("f0213 SnakeSession", function(it)
	it(
		"creates a solo 20x20 world on map 1 with Ready snake, -inf timestamps, and initial dirty snapshot",
		function()
			local s = SnakeSession.new("Alice", drawOf(42))
			t.expect(s.world.map).toBe(1)
			t.expect(s.world.layout.side).toBe(20)
			t.expect(#s.world.snakes).toBe(1)
			t.expect(s.world.snakes[1].state).toBe("ready")
			t.expect(s.dirty).toBe(true)
			t.expect(s.lastIntentAt).toBe(-math.huge)
			t.expect(s.lastSnapshotAt).toBe(-math.huge)

			-- Valid first intent at now = 0 is accepted (not blocked by initial timestamp)
			t.expect(SnakeSession.intent(s, "turn", "Left", 0)).toBe(true)
			t.expect(#s.world.snakes[1].turns).toBe(1)

			local snap = SnakeSession.takeSnapshot(s, 0, false)
			t.expect(snap ~= nil).toBe(true)
			local first = snap :: any
			t.expect(first.selfId).toBe(1)
			t.expect(first.map).toBe(1)
			t.expect(first.side).toBe(20)
			t.expect(first.goal).toBe(World.goal(s.world))
			t.expect(first.mapChanged).toBe(true)
			t.expect(type(first.walls)).toBe("table")
			t.expect(first.snakes[1].name).toBe("Alice")
			t.expect(first.snakes[1].state).toBe("ready")
			t.expect(first.snakes[1].lives).toBe(3)
			t.expect(first.snakes[1].boosting).toBe(false)
		end
	)

	it("validates intents strictly and rejects Back, unknown kinds, and bad types", function()
		local okL, kL, vL = SnakeSession.validateIntent("turn", "Left")
		t.expect(okL).toBe(true)
		t.expect(kL).toBe("turn")
		t.expect(vL).toBe("Left")

		local okR, kR, vR = SnakeSession.validateIntent("turn", "Right")
		t.expect(okR).toBe(true)
		t.expect(kR).toBe("turn")
		t.expect(vR).toBe("Right")

		local okB1, kB1, vB1 = SnakeSession.validateIntent("boost", true)
		t.expect(okB1).toBe(true)
		t.expect(kB1).toBe("boost")
		t.expect(vB1).toBe(true)

		local okB2, kB2, vB2 = SnakeSession.validateIntent("boost", false)
		t.expect(okB2).toBe(true)
		t.expect(kB2).toBe("boost")
		t.expect(vB2).toBe(false)

		t.expect((SnakeSession.validateIntent("turn", "Back"))).toBe(false)
		t.expect((SnakeSession.validateIntent("turn", "Up"))).toBe(false)
		t.expect((SnakeSession.validateIntent("boost", "true"))).toBe(false)
		t.expect((SnakeSession.validateIntent("boost", 1))).toBe(false)
		t.expect((SnakeSession.validateIntent("teleport", { x = 1, y = 1 }))).toBe(false)
		t.expect((SnakeSession.validateIntent(nil, nil))).toBe(false)
	end)

	it(
		"rate-limits intents by INTENT_MIN_GAP, returns World refusal without updating lastIntentAt, marks dirty on boost change, and never drops boost release",
		function()
			local s = SnakeSession.new("Alice", drawOf(7))
			t.expect(SnakeSession.intent(s, "turn", "Left", 1.0)).toBe(true)
			-- Within 0.02 s gap: second turn rejected
			t.expect(SnakeSession.intent(s, "turn", "Right", 1.005)).toBe(false)
			t.expect(#s.world.snakes[1].turns).toBe(1)

			-- Second turn accepted after gap; third refused by World buffer limit without advancing lastIntentAt
			t.expect(SnakeSession.intent(s, "turn", "Right", 1.03)).toBe(true)
			t.expect(SnakeSession.intent(s, "turn", "Left", 1.06)).toBe(false)
			t.expect(s.lastIntentAt).toBeNear(1.03, 1e-9)

			-- Boost on accepted after gap and sets dirty = true; repeating true does not dirty again
			s.dirty = false
			t.expect(SnakeSession.intent(s, "boost", true, 1.09)).toBe(true)
			t.expect(s.world.snakes[1].boosting).toBe(true)
			t.expect(s.dirty).toBe(true)

			s.dirty = false
			t.expect(SnakeSession.intent(s, "boost", true, 1.12)).toBe(true)
			t.expect(s.dirty).toBe(false)

			-- Boost release immediately accepted even 0.001 s later and dirties state
			t.expect(SnakeSession.intent(s, "boost", false, 1.121)).toBe(true)
			t.expect(s.world.snakes[1].boosting).toBe(false)
			t.expect(s.dirty).toBe(true)

			-- Non-finite timestamp rejected
			t.expect(SnakeSession.intent(s, "turn", "Right", 0 / 0)).toBe(false)
		end
	)

	it("ignores non-positive or non-finite dt and clamps lag spikes to MAX_DT", function()
		local s = SnakeSession.new("Alice", drawOf(3))
		t.expect(SnakeSession.step(s, 0, drawOf(3))).toEqual({})
		t.expect(SnakeSession.step(s, -1, drawOf(3))).toEqual({})
		t.expect(SnakeSession.step(s, 0 / 0, drawOf(3))).toEqual({})
		t.expect(SnakeSession.step(s, math.huge, drawOf(3))).toEqual({})
		t.expect(s.world.snakes[1].timer).toBeNear(World.TUNING.readySeconds, 1e-9)

		-- A 5 s spike advances at most MAX_DT (0.1 s), so snake stays Ready at ~1.9 s
		SnakeSession.step(s, 5.0, drawOf(3))
		t.expect(s.world.snakes[1].state).toBe("ready")
		t.expect(s.world.snakes[1].timer).toBeNear(World.TUNING.readySeconds - SnakeSession.MAX_DT, 1e-6)
	end)

	it(
		"throttles steady snapshots, omits walls on steady ticks, emits mapChanged on map 2, handles non-finite now, and clones snapshot tables",
		function()
			local draw = drawOf(9)
			local s = SnakeSession.new("Alice", draw)
			local first = SnakeSession.takeSnapshot(s, 10.0, false)
			t.expect(first ~= nil and first.mapChanged).toBe(true)

			-- Immediate second call within 1/15 s returns nil
			t.expect(SnakeSession.takeSnapshot(s, 10.02, false)).toBe(nil)
			-- Non-finite now returns nil when not forced/dirty/mapChanged
			t.expect(SnakeSession.takeSnapshot(s, 0 / 0, false)).toBe(nil)

			-- After 1/15 s returns steady snapshot with mapChanged = false and walls = nil
			local steady = SnakeSession.takeSnapshot(s, 10.0 + 1 / SnakeSession.SNAPSHOT_RATE + 0.001, false)
			t.expect(steady ~= nil).toBe(true)
			t.expect((steady :: any).mapChanged).toBe(false)
			t.expect((steady :: any).walls).toBe(nil)

			-- Transition (Ready -> alive at 2.0 s) pushes immediately even within throttle window
			local now = 10.1
			for _ = 1, 25 do
				SnakeSession.step(s, 0.08, draw)
			end
			t.expect(s.world.snakes[1].state).toBe("alive")
			t.expect(s.dirty).toBe(true)
			local trans = SnakeSession.takeSnapshot(s, now, false)
			t.expect(trans ~= nil).toBe(true)
			t.expect((trans :: any).snakes[1].state).toBe("alive")

			-- Mutating world after snapshot() does not mutate previously returned snapshot tables
			local headBefore =
				{ x = (trans :: any).snakes[1].body[1].x, y = (trans :: any).snakes[1].body[1].y }
			local applesBefore = #(trans :: any).apples
			s.world.snakes[1].body[1].x = 999
			table.insert(s.world.apples, { x = 1, y = 1 })
			t.expect((trans :: any).snakes[1].body[1].x).toBe(headBefore.x)
			t.expect((trans :: any).snakes[1].body[1].y).toBe(headBefore.y)
			t.expect(#(trans :: any).apples).toBe(applesBefore)

			-- Force flag sends static walls again
			local forced = SnakeSession.takeSnapshot(s, now + 0.001, true)
			t.expect(forced ~= nil and forced.mapChanged).toBe(true)
			t.expect(type((forced :: any).walls)).toBe("table")

			-- Map transition 1 -> 2 sets mapChanged = true and sends map 2's wall
			s.world.phase = "clear"
			s.world.timer = 0.01
			s.dirty = false
			SnakeSession.step(s, 0.05, draw)
			t.expect(s.world.map).toBe(2)
			local map2Snap = SnakeSession.takeSnapshot(s, now + 0.002, false)
			t.expect(map2Snap ~= nil).toBe(true)
			t.expect((map2Snap :: any).map).toBe(2)
			t.expect((map2Snap :: any).mapChanged).toBe(true)
			t.expect(#(map2Snap :: any).walls).toBe(1)

			-- Snapshot includes golden apple and crumbs fields when present
			s.world.golden = { x = 7, y = 8, timer = 4.5 }
			s.world.crumbs = { { x = 9, y = 10 } }
			local rich = SnakeSession.snapshot(s, false)
			t.expect(rich.golden).toEqual({ x = 7, y = 8, timer = 4.5 })
			t.expect(rich.crumbs).toEqual({ { x = 9, y = 10 } })
		end
	)
end)
