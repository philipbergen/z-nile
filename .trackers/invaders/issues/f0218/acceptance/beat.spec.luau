--!strict
-- f0218 AC3: BeatCue drives the 4-note march beat speeding up as the formation thins (capped at rate 4 for
-- interval <= 13), ignores opponent march and hit events, handles solo (player == nil) events, guards
-- BeatCue.tick against non-positive/NaN dt, and tracks mystery ship loop and fly-off cues.
local BeatCue = require("@logic/BeatCue")
local t = require("@tests/lib/t")

return t.spec("f0218 BeatCue", function(it)
	it("computes shrinking gapSeconds and non-decreasing playback rate capped at 4", function()
		local slow = BeatCue.beatFor(55, 60)
		local mid = BeatCue.beatFor(20, 60)
		local fast = BeatCue.beatFor(13, 60)
		local fastest = BeatCue.beatFor(1, 60)
		t.expect(math.abs(slow.gapSeconds - 55 / 60) < 1e-6).toBe(true)
		t.expect(mid.gapSeconds < slow.gapSeconds).toBe(true)
		t.expect(fast.gapSeconds < mid.gapSeconds).toBe(true)
		t.expect(fastest.gapSeconds < fast.gapSeconds).toBe(true)
		t.expect(mid.rate > slow.rate).toBe(true)
		t.expect(fast.rate > mid.rate).toBe(true)
		t.expect(fastest.rate).toBe(4)
		t.expect(BeatCue.beatFor(10, 60).rate).toBe(4)
	end)

	it("cycles 4 bass notes on viewer March and Advance events only, ignoring the opponent's side", function()
		local s = BeatCue.new(1)
		local got = {}
		for _, iv in { 55, 40, 20, 10, 1 } do
			local kind = if iv == 20 then "Advance" else "March"
			local cues = BeatCue.apply(s, { { kind = kind, player = 1, interval = iv } })
			t.expect(#cues).toBe(1)
			t.expect(cues[1].kind).toBe("beat")
			table.insert(got, cues[1].note)
		end
		t.expect(got).toEqual({ 1, 2, 3, 4, 1 })

		local soloCues = BeatCue.apply(s, { { kind = "March", interval = 12 } })
		t.expect(#soloCues).toBe(1)
		t.expect(soloCues[1].note).toBe(2)

		local oppCues = BeatCue.apply(s, { { kind = "March", player = 2, interval = 5 } })
		t.expect(#oppCues).toBe(0)
		t.expect(s.note).toBe(2)
	end)

	it(
		"tracks mystery loop, solo/viewer/opponent CannonHit flash, safe tick dt, and fly-off event",
		function()
			local s = BeatCue.new(1)
			t.expect(s.mysteryActive).toBe(false)

			local c1 = BeatCue.apply(s, { { kind = "MysteryAppear" } })
			t.expect(s.mysteryActive).toBe(true)
			t.expect(c1[1].kind).toBe("mysteryAppear")
			BeatCue.apply(s, { { kind = "MysteryHit", player = 1, points = 300 } })
			t.expect(s.mysteryActive).toBe(false)
			BeatCue.apply(s, { { kind = "MysteryAppear" } })
			BeatCue.apply(s, { { kind = "MysteryLeave" } })
			t.expect(s.mysteryActive).toBe(false)
			BeatCue.apply(s, { { kind = "MysteryAppear" } })
			BeatCue.apply(s, { { kind = "WaveClear", wave = 1 } })
			t.expect(s.mysteryActive).toBe(false)

			-- Opponent CannonHit does not flash viewer 1
			BeatCue.apply(s, { { kind = "CannonHit", player = 2, lives = 2 } })
			t.expect(s.hitFlash).toBe(0)

			-- Solo CannonHit (player == nil) flashes viewer
			BeatCue.apply(s, { { kind = "CannonHit", lives = 2 } })
			t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
			-- Non-positive and NaN dt leave hitFlash unchanged
			BeatCue.tick(s, -1)
			t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
			BeatCue.tick(s, 0 / 0)
			t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
			BeatCue.tick(s, 1)
			t.expect(s.hitFlash).toBe(0)

			local hitCues = BeatCue.apply(s, {
				{ kind = "PlayerFire", player = 1 },
				{ kind = "AlienHit", player = 1, shooter = 1, row = 1, col = 1, points = 10 },
				{ kind = "CannonHit", player = 1, lives = 1 },
				{ kind = "FlyOff", player = 2 },
			})
			t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
			local kinds = {}
			for _, c in hitCues do
				table.insert(kinds, c.kind)
			end
			t.expect(kinds).toEqual({ "playerFire", "alienHit", "cannonHit", "flyOff" })
		end
	)
end)
