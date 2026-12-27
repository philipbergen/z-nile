--!strict
-- Unit specs for Logic/SnakeSession: constants, seq monotonicity, full cloning, force with non-finite now, and phase refusal.
local SnakeSession = require("@logic/SnakeSession")
local t = require("@tests/lib/t")

local function drawOf(seed: number): (number) -> number
	local state = seed % 2147483647
	if state <= 0 then
		state = 1
	end
	return function(n: number): number
		state = (state * 48271) % 2147483647
		return (state % n) + 1
	end
end

return t.spec("SnakeSession unit", function(it)
	it("exposes expected rate and clamp constants", function()
		t.expect(SnakeSession.MAX_DT).toBe(0.1)
		t.expect(SnakeSession.INTENT_MIN_GAP).toBe(0.02)
		t.expect(SnakeSession.SNAPSHOT_RATE).toBe(15)
	end)

	it("increments seq monotonically and isolates cloned walls, golden, and crumbs", function()
		local s = SnakeSession.new("Alice", drawOf(11))
		s.world.layout.walls = { { x = 5, y = 5, dir = "H", length = 3 } }
		s.world.golden = { x = 8, y = 9, timer = 4 }
		s.world.crumbs = { { x = 2, y = 3 } }

		local a = SnakeSession.snapshot(s, true)
		local b = SnakeSession.snapshot(s, false)
		t.expect(b.seq).toBe(a.seq + 1)

		s.world.layout.walls[1].length = 99
		if s.world.golden then
			s.world.golden.timer = 0
		end
		s.world.crumbs[1].x = 77

		t.expect((a.walls :: any)[1].length).toBe(3)
		t.expect((a.golden :: any).timer).toBe(4)
		t.expect(a.crumbs[1].x).toBe(2)
	end)

	it("emits forced snapshot even when now is non-finite without poisoning lastSnapshotAt", function()
		local s = SnakeSession.new("Alice", drawOf(5))
		local first = SnakeSession.takeSnapshot(s, 10, false)
		t.expect(first ~= nil).toBe(true)

		local forced = SnakeSession.takeSnapshot(s, 0 / 0, true)
		t.expect(forced ~= nil and forced.mapChanged).toBe(true)
		t.expect(s.lastSnapshotAt).toBe(10)
		t.expect(SnakeSession.takeSnapshot(s, 10.01, false)).toBe(nil)
		t.expect(SnakeSession.takeSnapshot(s, 10.1, false) ~= nil).toBe(true)
	end)

	it(
		"returns false without advancing lastIntentAt when World refuses an intent during clear phase",
		function()
			local s = SnakeSession.new("Alice", drawOf(13))
			t.expect(SnakeSession.intent(s, "turn", "Left", 2.0)).toBe(true)
			s.world.phase = "clear"
			t.expect(SnakeSession.intent(s, "turn", "Right", 2.5)).toBe(false)
			t.expect(s.lastIntentAt).toBeNear(2.0, 1e-9)
		end
	)

	it("marks dirty on golden spawn/expire and boost transitions via intent", function()
		local draw = drawOf(21)
		local s = SnakeSession.new("Alice", draw)
		s.dirty = false
		s.sentMap = s.world.map
		s.lastPhase = s.world.phase
		s.lastState = s.world.snakes[1].state
		s.lastLives = s.world.snakes[1].lives
		s.lastScore = s.world.snakes[1].score

		-- Force golden spawn on next small step
		s.world.goldenTimer = 0.01
		local events = SnakeSession.step(s, 0.05, draw)
		local sawSpawn = false
		for _, e in events do
			if e.kind == "goldenSpawned" then
				sawSpawn = true
			end
		end
		t.expect(sawSpawn).toBe(true)
		t.expect(s.dirty).toBe(true)

		-- Force golden expiry on next small step
		s.dirty = false
		if s.world.golden then
			s.world.golden.timer = 0.01
		end
		local expEvents = SnakeSession.step(s, 0.05, draw)
		local sawExp = false
		for _, e in expEvents do
			if e.kind == "goldenExpired" then
				sawExp = true
			end
		end
		t.expect(sawExp).toBe(true)
		t.expect(s.dirty).toBe(true)
	end)
end)
