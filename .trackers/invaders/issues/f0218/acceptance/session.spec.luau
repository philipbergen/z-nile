--!strict
-- f0218 AC5: CannonSession steps solo Classic runs and two-player TwoPlayer matches at fixed 60 Hz, validates
-- modes, sanitizes inputs, latches fire edges, enforces caps, throttles steady-state snapshots, waits on slot 2
-- ready with exact PAIR_WAIT_SECONDS expiry (removing timed-out unready players), supports pair early-start on
-- pre-start leave, retires leavers with FlyOff, emits final gameover once, and resumes after Classic.revive.
local CannonSession = require("@logic/CannonSession")
local CannonSnapshot = require("@logic/CannonSnapshot")
local Classic = require("@logic/Classic")
local TwoPlayer = require("@logic/TwoPlayer")
local t = require("@tests/lib/t")

return t.spec("f0218 CannonSession", function(it)
	it("rejects invalid modes on construction", function()
		local ok = pcall(function()
			CannonSession.new("arena" :: any, 2, 1)
		end)
		t.expect(ok).toBe(false)
	end)

	it("runs independent solo seats up to cap, gates ready, sanitizes input, and latches fire", function()
		local s = CannonSession.new("solo", 2, 10)
		t.expect(CannonSession.admit(s, "p1")).toBe(1)
		t.expect(CannonSession.admit(s, "p1")).toBe(1)
		t.expect(CannonSession.admit(s, "p2")).toBe(1)
		t.expect(CannonSession.admit(s, "p3")).toBe(nil)
		t.expect(CannonSession.input(s, "p3", { move = 1, fire = true })).toBe(false)
		t.expect(CannonSession.ready(s, "p3")).toBe(false)

		t.expect(CannonSession.ready(s, "p1")).toBe(true)
		t.expect(CannonSession.input(s, "p1", { move = 1, fire = true })).toBe(true)
		t.expect(CannonSession.input(s, "p1", { move = 1, fire = false })).toBe(true)

		local em = CannonSession.step(s, 0.05) -- 3 ticks at 60 Hz, coalesced to 1 emission for p1
		t.expect(#em).toBe(1)
		t.expect(em[1].playerId).toBe("p1")
		t.expect(CannonSnapshot.isSafe(em[1].snapshot)).toBe(true)
		local p1Info = CannonSession.runOf(s, "p1")
		t.expect(p1Info ~= nil and p1Info.run ~= nil).toBe(true)
		t.expect((p1Info :: any).run.shotsFired).toBe(1)
		t.expect((p1Info :: any).run.cannon > Classic.CONFIG.cannonStart).toBe(true)
		local p2Info = CannonSession.runOf(s, "p2")
		t.expect((p2Info :: any).run.cannon).toBe(Classic.CONFIG.cannonStart)
		t.expect(CannonSession.finished(s)).toBe(false)

		-- Junk input moves nothing
		CannonSession.input(s, "p1", { move = 99, fire = "yes" })
		CannonSession.step(s, 1 / 60)
		t.expect((p1Info :: any).run.cannon).toBe(Classic.CONFIG.cannonStart + 3)

		-- Clamped dt never spirals past MAX_TICKS_PER_STEP
		local startShot = (p1Info :: any).run.cannon
		CannonSession.input(s, "p1", { move = 1, fire = false })
		CannonSession.step(s, 10)
		t.expect((p1Info :: any).run.cannon - startShot <= CannonSession.MAX_TICKS_PER_STEP).toBe(true)

		-- Leaving drops solo seat
		t.expect(CannonSession.leave(s, "p1")).toBe(true)
		t.expect(CannonSession.runOf(s, "p1")).toBe(nil)
		t.expect(CannonSession.leave(s, "p1")).toBe(false)
	end)

	it("throttles quiet ticks to SNAPSHOT_EVERY (2) and emits immediately on events", function()
		local s = CannonSession.new("solo", 1, 3)
		CannonSession.admit(s, "p1")
		CannonSession.ready(s, "p1")
		-- Drain initial ready emission
		local first = CannonSession.step(s, 1 / 60)
		t.expect(#first).toBe(1)
		-- Ensure no march/shot event happens on next 2 quiet ticks
		local run = (CannonSession.runOf(s, "p1") :: any).run :: Classic.Game
		run.formation.elapsed = 0
		run.reloadElapsed = 0
		run.mystery.elapsed = 0
		CannonSession.input(s, "p1", { move = 0, fire = false })
		local q1 = CannonSession.step(s, 1 / 60)
		t.expect(#q1).toBe(0)
		local q2 = CannonSession.step(s, 1 / 60)
		t.expect(#q2).toBe(1)
		-- Event tick emits immediately on tick 1
		CannonSession.input(s, "p1", { move = 0, fire = true })
		local evTick = CannonSession.step(s, 1 / 60)
		t.expect(#evTick).toBe(1)
	end)

	it(
		"starts pair match when both ready, replicates viewer frames, and retires leavers with FlyOff",
		function()
			local s = CannonSession.new("pair", 2, 77)
			t.expect(CannonSession.admit(s, "a")).toBe(1)
			t.expect(CannonSession.admit(s, "b")).toBe(2)
			t.expect(CannonSession.admit(s, "c")).toBe(nil)

			t.expect(CannonSession.ready(s, "a")).toBe(true)
			t.expect(CannonSession.ready(s, "b")).toBe(true)
			local em = CannonSession.step(s, 1 / 60)
			t.expect(s.pairStarted).toBe(true)
			t.expect(#em).toBe(2)
			local byId: { [string]: any } = {}
			for _, e in em do
				byId[e.playerId] = e.snapshot
			end
			t.expect(byId.a.you).toBe(1)
			t.expect(byId.b.you).toBe(2)

			CannonSession.input(s, "b", { move = -1, fire = false })
			CannonSession.step(s, 0.05)
			t.expect(CannonSession.leave(s, "b")).toBe(true)
			local pair = s.pair :: TwoPlayer.Match
			t.expect(pair.sides[2].out).toBe(true)
			t.expect(pair.sides[1].out).toBe(false)
			t.expect(CannonSession.finished(s)).toBe(false)

			local after = CannonSession.step(s, 1 / 60)
			t.expect(#after).toBe(1)
			t.expect(after[1].playerId).toBe("a")
			local sawFlyOff = false
			for _, ev in after[1].snapshot.events do
				if ev.kind == "FlyOff" and ev.player == 2 then
					sawFlyOff = true
				end
			end
			t.expect(sawFlyOff).toBe(true)

			t.expect(CannonSession.leave(s, "a")).toBe(true)
			t.expect(CannonSession.finished(s)).toBe(true)
		end
	)

	it("waits on slot 2 ready alone, holds before PAIR_WAIT_SECONDS, and removes timed-out slot 1", function()
		local s = CannonSession.new("pair", 2, 12)
		t.expect(CannonSession.admit(s, "p1")).toBe(1)
		t.expect(CannonSession.admit(s, "p2")).toBe(2)
		-- Only slot 2 readies; slot 1 stays admitted and unready
		t.expect(CannonSession.ready(s, "p2")).toBe(true)

		-- At 9.9 s (99 x 0.1 s), match must NOT have started yet
		for _ = 1, 99 do
			CannonSession.step(s, CannonSession.MAX_DT)
		end
		t.expect(s.pairStarted).toBe(false)

		-- At 10.0 s (100th step), match starts, slot 1 is retired and removed from pairSlots
		local em = CannonSession.step(s, CannonSession.MAX_DT)
		t.expect(s.pairStarted).toBe(true)
		local pair = s.pair :: TwoPlayer.Match
		t.expect(pair.sides[1].out).toBe(true)
		t.expect(pair.sides[2].out).toBe(false)
		t.expect(#em).toBe(1)
		t.expect(em[1].playerId).toBe("p2")
		local sawFlyOff = false
		for _, ev in em[1].snapshot.events do
			if ev.kind == "FlyOff" and ev.player == 1 then
				sawFlyOff = true
			end
		end
		t.expect(sawFlyOff).toBe(true)

		-- Timed-out player 1 is cleanly removed (no ghost input, no duplicate leave/FlyOff, no late join)
		t.expect(CannonSession.input(s, "p1", { move = 1, fire = true })).toBe(false)
		t.expect(CannonSession.leave(s, "p1")).toBe(false)
		t.expect(CannonSession.admit(s, "late")).toBe(nil)
	end)

	it("starts pair early when slot 1 leaves before start while slot 2 is ready", function()
		local s = CannonSession.new("pair", 2, 19)
		t.expect(CannonSession.admit(s, "p1")).toBe(1)
		t.expect(CannonSession.admit(s, "p2")).toBe(2)
		t.expect(CannonSession.ready(s, "p2")).toBe(true)
		t.expect(s.pairStarted).toBe(false)
		t.expect(CannonSession.leave(s, "p1")).toBe(true)
		local em = CannonSession.step(s, 1 / 60)
		t.expect(s.pairStarted).toBe(true)
		t.expect(#em).toBe(1)
		t.expect(em[1].playerId).toBe("p2")
		local sawFlyOff = false
		for _, ev in em[1].snapshot.events do
			if ev.kind == "FlyOff" and ev.player == 1 then
				sawFlyOff = true
			end
		end
		t.expect(sawFlyOff).toBe(true)
	end)

	it("emits final solo gameover snapshot once and resumes stepping after Classic.revive", function()
		local s = CannonSession.new("solo", 1, 5)
		CannonSession.admit(s, "p1")
		CannonSession.ready(s, "p1")
		local info = CannonSession.runOf(s, "p1")
		local run = (info :: any).run :: Classic.Game
		run.phase = "gameover"
		run.reason = "lives"

		local em1 = CannonSession.step(s, 1 / 60)
		t.expect(#em1).toBe(1)
		t.expect(em1[1].snapshot.phase).toBe("gameover")
		local em2 = CannonSession.step(s, 0.1)
		t.expect(#em2).toBe(0)

		-- Downstream f0219 revives the solo run: CannonSession must clear doneSent and resume
		t.expect(Classic.revive(run)).toBe(true)
		local em3 = CannonSession.step(s, 0.05)
		t.expect(#em3).toBe(1)
		t.expect(em3[1].snapshot.phase).toBe("playing")
	end)
end)
