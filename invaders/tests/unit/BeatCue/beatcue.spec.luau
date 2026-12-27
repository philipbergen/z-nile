--!strict
-- BeatCue unit specs: beat timing, 4-note cycle, viewer filtering, mystery state, hit flash, and safe tick.
local BeatCue = require("@logic/BeatCue")
local t = require("@tests/lib/t")

return t.spec("BeatCue unit", function(it)
	it("computes shrinking gapSeconds and clamped rate for thinning intervals", function()
		local b55 = BeatCue.beatFor(55)
		local b27 = BeatCue.beatFor(27)
		local b13 = BeatCue.beatFor(13)
		local b0 = BeatCue.beatFor(0)
		t.expect(math.abs(b55.gapSeconds - 55 / 60) < 1e-6).toBe(true)
		t.expect(math.abs(b55.rate - 1) < 1e-6).toBe(true)
		t.expect(b27.gapSeconds < b55.gapSeconds).toBe(true)
		t.expect(b27.rate > b55.rate).toBe(true)
		t.expect(b13.rate).toBe(4)
		t.expect(b0.gapSeconds).toBe(1 / 60)
		t.expect(b0.rate).toBe(4)
	end)

	it("clamps very slow intervals to rate 0.5", function()
		local slow = BeatCue.beatFor(200, 60)
		t.expect(slow.rate).toBe(0.5)
	end)

	it("cycles notes 1..4 on viewer March/Advance events and ignores opponent", function()
		local s = BeatCue.new(1)
		local notes = {}
		local events: { BeatCue.RuleEvent } = {
			{ kind = "March", player = 1, interval = 55 },
			{ kind = "Advance", player = 1, interval = 40 },
			{ kind = "March", player = 2, interval = 10 },
			{ kind = "March", interval = 30 },
			{ kind = "March", player = 1, interval = 20 },
			{ kind = "March", player = 1, interval = 10 },
		}
		for _, ev in events do
			for _, c in BeatCue.apply(s, { ev }) do
				table.insert(notes, c.note)
			end
		end
		t.expect(notes).toEqual({ 1, 2, 3, 4, 1 })
	end)

	it("updates mysteryActive, flashes hitFlash for viewer/solo only, and ignores bad dt", function()
		local s = BeatCue.new(1)
		BeatCue.apply(s, { { kind = "MysteryAppear" } })
		t.expect(s.mysteryActive).toBe(true)
		BeatCue.apply(s, { { kind = "WaveClear" } })
		t.expect(s.mysteryActive).toBe(false)

		BeatCue.apply(s, { { kind = "CannonHit", player = 2 } })
		t.expect(s.hitFlash).toBe(0)

		BeatCue.apply(s, { { kind = "CannonHit", player = 1 } })
		t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
		BeatCue.tick(s, 0)
		t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
		BeatCue.tick(s, -0.1)
		t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
		BeatCue.tick(s, 0 / 0)
		t.expect(s.hitFlash).toBe(BeatCue.HIT_FLASH_SECONDS)
		BeatCue.tick(s, 0.1)
		t.expect(math.abs(s.hitFlash - (BeatCue.HIT_FLASH_SECONDS - 0.1)) < 1e-6).toBe(true)
		BeatCue.tick(s, 1)
		t.expect(s.hitFlash).toBe(0)
	end)

	it("passes through PlayerFire, AlienHit, and FlyOff cues", function()
		local s = BeatCue.new(2)
		local cues = BeatCue.apply(s, {
			{ kind = "PlayerFire", player = 2 },
			{ kind = "AlienHit", player = 1, points = 20 },
			{ kind = "FlyOff", player = 1 },
		})
		t.expect(#cues).toBe(3)
		t.expect(cues[1].kind).toBe("playerFire")
		t.expect(cues[2].kind).toBe("alienHit")
		t.expect(cues[2].points).toBe(20)
		t.expect(cues[3].kind).toBe("flyOff")
		t.expect(cues[3].player).toBe(1)
	end)
end)
