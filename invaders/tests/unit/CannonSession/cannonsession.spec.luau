--!strict
-- CannonSession unit specs: mode validation, solo seats, pair start/timeout/leave, gameover revive resume.
local CannonSession = require("@logic/CannonSession")
local Classic = require("@logic/Classic")
local TwoPlayer = require("@logic/TwoPlayer")
local t = require("@tests/lib/t")

return t.spec("CannonSession unit", function(it)
	it("rejects invalid modes", function()
		t.expect(function()
			CannonSession.new("coop" :: any, 2, 1)
		end).toThrow()
	end)

	it("manages solo admission, cap, re-admit, ready, input, and leave", function()
		local s = CannonSession.new("solo", 1, 7)
		t.expect(CannonSession.admit(s, "a")).toBe(1)
		t.expect(CannonSession.admit(s, "a")).toBe(1)
		t.expect(CannonSession.admit(s, "b")).toBe(nil)
		t.expect(CannonSession.ready(s, "b")).toBe(false)
		t.expect(CannonSession.input(s, "b", { move = 1, fire = true })).toBe(false)
		t.expect(CannonSession.ready(s, "a")).toBe(true)
		t.expect(CannonSession.input(s, "a", { move = 1, fire = true })).toBe(true)
		local em = CannonSession.step(s, 1 / 60)
		t.expect(#em).toBe(1)
		t.expect(em[1].snapshot.mode).toBe("solo")
		t.expect(CannonSession.finished(s)).toBe(false)
		t.expect(CannonSession.leave(s, "a")).toBe(true)
		t.expect(CannonSession.leave(s, "a")).toBe(false)
	end)

	it("resumes solo stepping when Classic.revive leaves gameover", function()
		local s = CannonSession.new("solo", 1, 9)
		CannonSession.admit(s, "a")
		CannonSession.ready(s, "a")
		local run = (CannonSession.runOf(s, "a") :: any).run :: Classic.Game
		run.phase = "gameover"
		run.reason = "invasion"

		local e1 = CannonSession.step(s, 1 / 60)
		t.expect(#e1).toBe(1)
		t.expect(e1[1].snapshot.phase).toBe("gameover")
		t.expect(#CannonSession.step(s, 0.1)).toBe(0)

		t.expect(Classic.revive(run)).toBe(true)
		local e2 = CannonSession.step(s, 1 / 60)
		t.expect(#e2).toBe(1)
		t.expect(e2[1].snapshot.phase).toBe("playing")
	end)

	it("starts pair on single ready after PAIR_WAIT_SECONDS and removes timed-out slot", function()
		local s = CannonSession.new("pair", 4, 21)
		t.expect(s.cap).toBe(2)
		t.expect(CannonSession.admit(s, "p1")).toBe(1)
		t.expect(CannonSession.ready(s, "p1")).toBe(true)

		for _ = 1, 99 do
			CannonSession.step(s, CannonSession.MAX_DT)
		end
		t.expect(s.pairStarted).toBe(false)

		local em = CannonSession.step(s, CannonSession.MAX_DT)
		t.expect(s.pairStarted).toBe(true)
		t.expect(#em).toBe(1)
		t.expect(em[1].playerId).toBe("p1")
		local match = s.pair :: TwoPlayer.Match
		t.expect(match.sides[2].out).toBe(true)
		t.expect(CannonSession.admit(s, "late")).toBe(nil)
	end)

	it("emits FlyOff once on pair leave and marks session finished when both leave", function()
		local s = CannonSession.new("pair", 2, 33)
		CannonSession.admit(s, "p1")
		CannonSession.admit(s, "p2")
		CannonSession.ready(s, "p1")
		CannonSession.ready(s, "p2")
		CannonSession.step(s, 1 / 60)

		t.expect(CannonSession.leave(s, "p2")).toBe(true)
		t.expect(CannonSession.leave(s, "p2")).toBe(false)
		local em = CannonSession.step(s, 1 / 60)
		t.expect(#em).toBe(1)
		local found = false
		for _, ev in em[1].snapshot.events do
			if ev.kind == "FlyOff" and ev.player == 2 then
				found = true
			end
		end
		t.expect(found).toBe(true)

		t.expect(CannonSession.leave(s, "p1")).toBe(true)
		t.expect(CannonSession.finished(s)).toBe(true)
	end)
end)
