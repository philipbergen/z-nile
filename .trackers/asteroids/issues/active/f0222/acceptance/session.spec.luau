--!strict
-- f0222 AC6: CockpitSession runs independent solo runs (per-seat throttling & ready gating), shared 2-player matches
-- (ghost-free timeout, either-slot wait, leave), rejects unadmitted input, and coalesces snapshots per step.
local Classic = require("@logic/Classic")
local CockpitSession = require("@logic/CockpitSession")
local TwoPlayer = require("@logic/TwoPlayer")
local t = require("@tests/lib/t")

local TICK = 1 / Classic.TICK_RATE

local function mapByPlayer(out: { { playerId: string, snapshot: any } }): { [string]: any }
	local m: { [string]: any } = {}
	for _, item in out do
		m[item.playerId] = item.snapshot
	end
	return m
end

return t.spec("f0222 cockpit session", function(it)
	it("runs independent solo Classic runs with independent per-seat throttling up to cap", function()
		local s = CockpitSession.new("solo", 2, 100)
		t.expect(CockpitSession.admit(s, "p1")).toBe(1)
		t.expect(CockpitSession.admit(s, "p2")).toBe(1)
		t.expect(CockpitSession.admit(s, "p3")).toBe(nil)
		-- duplicate admit keeps existing slot
		t.expect(CockpitSession.admit(s, "p1")).toBe(1)
		t.expect(CockpitSession.ready(s, "stranger")).toBe(false)
		t.expect(CockpitSession.ready(s, "p1")).toBe(true)
		t.expect(CockpitSession.ready(s, "p2")).toBe(true)
		t.expect(CockpitSession.finished(s)).toBe(false)
		-- p1 fires (event tick -> emits tick 1); p2 has no event (throttled until tick 2)
		t.expect(CockpitSession.input(s, "p1", { fire = true })).toBe(true)
		t.expect(CockpitSession.input(s, "stranger", { fire = true })).toBe(false)
		local o1 = mapByPlayer(CockpitSession.step(s, TICK))
		t.expect(o1.p1 ~= nil).toBe(true)
		t.expect(o1.p2).toBe(nil)
		t.expect(#o1.p1.shots).toBe(1)
		-- tick 2: p2 hits SNAPSHOT_EVERY = 2 and emits independently with 0 shots
		local o2 = mapByPlayer(CockpitSession.step(s, TICK))
		t.expect(o2.p2 ~= nil).toBe(true)
		t.expect(#o2.p2.shots).toBe(0)
	end)

	it("gates solo seats on ready so unready seats do not advance", function()
		local s = CockpitSession.new("solo", 2, 150)
		CockpitSession.admit(s, "p1")
		-- p1 not ready yet: stepping produces no snapshots and does not tick p1's run
		t.expect(#CockpitSession.step(s, TICK * 4)).toBe(0)
		local seat = s.solo.p1
		t.expect(seat ~= nil).toBe(true)
		local startX = seat.run.rocks[1].x
		t.expect(CockpitSession.ready(s, "p1")).toBe(true)
		local out = CockpitSession.step(s, TICK * 2)
		t.expect(#out).toBe(1)
		t.expect(seat.run.rocks[1].x ~= startX or seat.run.rocks[1].vy ~= 0).toBe(true)
	end)

	it("latches fire and hyperspace edges between ticks and sanitizes malformed input", function()
		local s = CockpitSession.new("solo", 2, 200)
		CockpitSession.admit(s, "p1")
		CockpitSession.ready(s, "p1")
		-- malformed raw inputs are accepted/sanitized without crashing or turning
		CockpitSession.input(s, "p1", nil)
		CockpitSession.input(s, "p1", "junk")
		CockpitSession.input(s, "p1", { turn = 5, thrust = "yes" })
		-- rapid sub-tick inputs: held turn updates, fire AND hyperspace stay latched
		t.expect(CockpitSession.input(s, "p1", { turn = 1, thrust = true, fire = true })).toBe(true)
		t.expect(CockpitSession.input(s, "p1", { turn = -1, thrust = true, hyperspace = true })).toBe(true)
		local out1 = CockpitSession.step(s, TICK)
		t.expect(#out1).toBe(1)
		-- hyperspace jumped on tick 1 and won over fire (f0220 rule)
		t.expect(out1[1].snapshot.ships[1].state).toBe("hyperspace")
		-- next tick consumes no repeated fire or hyperspace
		local s2 = CockpitSession.new("solo", 1, 201)
		CockpitSession.admit(s2, "p1")
		CockpitSession.ready(s2, "p1")
		CockpitSession.input(s2, "p1", { fire = true })
		CockpitSession.input(s2, "p1", { fire = false })
		local f1 = CockpitSession.step(s2, TICK)
		t.expect(#f1).toBe(1)
		t.expect(#f1[1].snapshot.shots).toBe(1)
		local f2 = CockpitSession.step(s2, TICK * 2)
		t.expect(#f2).toBe(1)
		t.expect(#f2[1].snapshot.shots).toBe(1)
	end)

	it(
		"throttles steady-state snapshots to every SNAPSHOT_EVERY ticks and emits immediately on event ticks",
		function()
			local s = CockpitSession.new("solo", 1, 300)
			CockpitSession.admit(s, "p1")
			CockpitSession.ready(s, "p1")
			local o1 = CockpitSession.step(s, TICK)
			t.expect(#o1).toBe(0)
			local o2 = CockpitSession.step(s, TICK)
			t.expect(#o2).toBe(1)
			CockpitSession.input(s, "p1", { fire = true })
			local o3 = CockpitSession.step(s, TICK)
			t.expect(#o3).toBe(1)
			t.expect(#o3[1].snapshot.events >= 1).toBe(true)
		end
	)

	it(
		"clamps oversized dt, advances at most MAX_TICKS_PER_STEP ticks, and coalesces to 1 snapshot",
		function()
			local s = CockpitSession.new("solo", 1, 400)
			CockpitSession.admit(s, "p1")
			CockpitSession.ready(s, "p1")
			local rock0 = s.solo.p1.run.rocks[1]
			local x0, y0 = rock0.x, rock0.y
			local vx, vy = rock0.vx, rock0.vy
			-- thrust + fire on tick 1; dt=5.0 clamps to MAX_DT=0.1 -> 6 ticks
			CockpitSession.input(s, "p1", { fire = true })
			local out = CockpitSession.step(s, 5.0)
			t.expect(#out).toBe(1)
			t.expect(s.accumulator < TICK).toBe(true)
			-- event from tick 1 must survive coalescing
			t.expect(#out[1].snapshot.events >= 1).toBe(true)
			-- rock moved at most MAX_TICKS_PER_STEP (6) ticks (not 0 and not 300)
			local r1 = s.solo.p1.run.rocks[1]
			local dx = (r1.x - x0 + 512) % 1024 - 512
			local dy = (r1.y - y0 + 384) % 768 - 384
			local moved = math.sqrt(dx * dx + dy * dy)
			local speed = math.sqrt(vx * vx + vy * vy)
			t.expect(moved > 0).toBe(true)
			t.expect(moved <= speed * CockpitSession.MAX_TICKS_PER_STEP + 1e-4).toBe(true)
		end
	)

	it("runs one shared TwoPlayer match in pair mode with per-viewer you slot and handles leave", function()
		local s = CockpitSession.new("pair", 2, 500)
		t.expect(CockpitSession.admit(s, "a")).toBe(1)
		t.expect(CockpitSession.admit(s, "b")).toBe(2)
		t.expect(CockpitSession.admit(s, "c")).toBe(nil)
		t.expect(CockpitSession.ready(s, "a")).toBe(true)
		-- only one ready: does not step before PAIR_WAIT_SECONDS
		t.expect(#CockpitSession.step(s, TICK)).toBe(0)
		t.expect(CockpitSession.ready(s, "b")).toBe(true)
		CockpitSession.input(s, "a", { fire = true })
		local out = mapByPlayer(CockpitSession.step(s, TICK))
		t.expect(out.a ~= nil and out.a.you).toBe(1)
		t.expect(out.b ~= nil and out.b.you).toBe(2)
		t.expect(out.a.mode).toBe("pair")
		t.expect(#out.a.ships).toBe(2)
		t.expect(#out.a.shots).toBe(1)
		t.expect(CockpitSession.leave(s, "a")).toBe(true)
		t.expect(CockpitSession.finished(s)).toBe(false)
		t.expect(CockpitSession.input(s, "a", { fire = true })).toBe(false)
		t.expect(CockpitSession.leave(s, "b")).toBe(true)
		t.expect(CockpitSession.finished(s)).toBe(true)
	end)

	it("timeout with only slot 1 retires slot 2 so no ghost ship remains and leaving finishes", function()
		local s = CockpitSession.new("pair", 2, 600)
		CockpitSession.admit(s, "only")
		CockpitSession.ready(s, "only")
		local elapsed = 0
		local started = false
		while elapsed < 11 and not started do
			local out = CockpitSession.step(s, 0.1)
			elapsed += 0.1
			if #out > 0 then
				started = true
			end
		end
		t.expect(started).toBe(true)
		-- slot 2 was retired via TwoPlayer.leave; late admit refused
		local m = s.pair :: any
		t.expect(m.pilots[2].phase).toBe("gameover")
		t.expect(m.pilots[2].shipState).toBe("dead")
		t.expect(CockpitSession.admit(s, "late")).toBe(nil)
		-- slot 1 leaving ends the match cleanly
		t.expect(CockpitSession.leave(s, "only")).toBe(true)
		t.expect(CockpitSession.finished(s)).toBe(true)
	end)

	it("starts after PAIR_WAIT_SECONDS even if only slot 2 readies while slot 1 hangs", function()
		local s = CockpitSession.new("pair", 2, 700)
		CockpitSession.admit(s, "p1")
		CockpitSession.admit(s, "p2")
		CockpitSession.ready(s, "p2")
		local elapsed = 0
		local started = false
		while elapsed < 11 and not started do
			local out = CockpitSession.step(s, 0.1)
			elapsed += 0.1
			if #out > 0 then
				started = true
			end
		end
		t.expect(started).toBe(true)
		local m = s.pair :: any
		t.expect(m.pilots[1].phase).toBe("gameover")
		t.expect(m.pilots[2].phase).toBe("playing")
	end)

	it("emits final solo gameover snapshot once and resumes stepping after revive", function()
		local s = CockpitSession.new("solo", 1, 800)
		CockpitSession.admit(s, "p1")
		CockpitSession.ready(s, "p1")
		local run = s.solo.p1.run
		run.phase = "gameover"
		local em1 = CockpitSession.step(s, TICK)
		t.expect(#em1).toBe(1)
		t.expect(em1[1].snapshot.phase).toBe("gameover")
		t.expect(#CockpitSession.step(s, TICK * 4)).toBe(0)

		-- Downstream f0223 Classic.revive returns run.phase to "playing": doneSent must clear
		run.phase = "playing"
		run.lives = run.config.lives
		run.shipState = "dead"
		local em3 = CockpitSession.step(s, TICK)
		t.expect(#em3).toBe(1)
		t.expect(em3[1].snapshot.phase).toBe("playing")
	end)

	it("emits final pair gameover snapshot once and resumes stepping after TwoPlayer.revive", function()
		local s = CockpitSession.new("pair", 2, 801)
		CockpitSession.admit(s, "p1")
		CockpitSession.admit(s, "p2")
		CockpitSession.ready(s, "p1")
		CockpitSession.ready(s, "p2")
		local m = s.pair :: TwoPlayer.Match
		m.pilots[1].phase = "gameover"
		m.pilots[2].phase = "gameover"
		m.phase = "gameover"
		local em1 = CockpitSession.step(s, TICK)
		t.expect(#em1).toBe(2)
		t.expect(em1[1].snapshot.phase).toBe("gameover")
		t.expect(#CockpitSession.step(s, TICK * 4)).toBe(0)

		-- Downstream f0223 revives slot 1: pairDoneSent must clear and snapshots resume
		t.expect(TwoPlayer.revive(m, 1)).toBe(true)
		local em3 = CockpitSession.step(s, TICK)
		t.expect(#em3).toBe(2)
		t.expect(em3[1].snapshot.phase).toBe("playing")
	end)
end)
