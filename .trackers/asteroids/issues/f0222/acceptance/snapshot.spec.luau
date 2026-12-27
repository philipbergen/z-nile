--!strict
-- f0222 AC5: CockpitSnapshot encoding (solo & 2-player), JSON safety, respawn flicker, and wrap-aware interpolation.
local Classic = require("@logic/Classic")
local CockpitSnapshot = require("@logic/CockpitSnapshot")
local Field = require("@logic/Field")
local TwoPlayer = require("@logic/TwoPlayer")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local F = Field.CLASSIC

return t.spec("f0222 cockpit snapshot", function(it)
	it("encodes a solo Classic run into a JSON-safe snapshot", function()
		local g = Classic.new(42)
		local events = Classic.step(g, { fire = true })
		local snap = CockpitSnapshot.fromClassic(1, g, events)
		t.expect(CockpitSnapshot.isSafe(snap)).toBe(true)
		t.expect(snap.seq).toBe(1)
		t.expect(snap.mode).toBe("solo")
		t.expect(snap.you).toBe(1)
		t.expect(snap.wave).toBe(1)
		t.expect(#snap.ships).toBe(1)
		t.expect(snap.ships[1].slot).toBe(1)
		t.expect(#snap.rocks).toBe(#g.rocks)
		t.expect(#snap.shots).toBe(1)
		t.expect(#snap.events).toBe(#events)
		local round = serde.decode("json", serde.encode("json", snap))
		t.expect(round.mode).toBe("solo")
		t.expect(#round.rocks).toBe(#g.rocks)
		t.expect(CockpitSnapshot.isSafe(round)).toBe(true)
	end)

	it("encodes a TwoPlayer match for either viewer slot with both ships", function()
		local m = TwoPlayer.new(99)
		local inputs: { Classic.Input? } = { { fire = true }, { thrust = true } }
		local events = TwoPlayer.step(m, inputs)
		local snap2 = CockpitSnapshot.fromTwoPlayer(5, m, 2, events)
		t.expect(CockpitSnapshot.isSafe(snap2)).toBe(true)
		t.expect(snap2.mode).toBe("pair")
		t.expect(snap2.you).toBe(2)
		t.expect(#snap2.ships).toBe(2)
		t.expect(snap2.ships[1].slot).toBe(1)
		t.expect(snap2.ships[2].slot).toBe(2)
		t.expect(#snap2.shots).toBe(1)
		t.expect(snap2.shots[1].slot).toBe(1)
		local round = serde.decode("json", serde.encode("json", snap2))
		t.expect(round.you).toBe(2)
		t.expect(#round.ships).toBe(2)
	end)

	it("flickers protected ships at FLICKER_TICKS half-cycles and keeps unprotected ships visible", function()
		local half = CockpitSnapshot.FLICKER_TICKS
		t.expect(half).toBe(6)
		t.expect(CockpitSnapshot.flickerVisible(0)).toBe(true)
		t.expect(CockpitSnapshot.flickerVisible(-5)).toBe(true)
		t.expect(CockpitSnapshot.flickerVisible(1)).toBe(true)
		t.expect(CockpitSnapshot.flickerVisible(half)).toBe(false)
		t.expect(CockpitSnapshot.flickerVisible(half + 1)).toBe(false)
		t.expect(CockpitSnapshot.flickerVisible(half * 2)).toBe(true)
	end)

	it("interpolates positions across the wrap edge and headings mod 256 the short way round", function()
		-- x goes from 1014 to 10 (delta +20 across width 1024): midpoint is 0
		local bx, by = CockpitSnapshot.blendPos(F, 1014, 760, 10, 8, 0.5)
		t.expect(math.abs(bx) < 1e-6).toBe(true)
		t.expect(math.abs(by) < 1e-6).toBe(true)
		-- heading 250 -> 6 (delta +12 mod 256): midpoint is 0
		local h = CockpitSnapshot.blendHeading(250, 6, 0.5)
		t.expect(math.abs(h) < 1e-6 or math.abs(h - 256) < 1e-6).toBe(true)
		-- reverse direction 6 -> 250: midpoint is 0
		local hr = CockpitSnapshot.blendHeading(6, 250, 0.5)
		t.expect(math.abs(hr) < 1e-6 or math.abs(hr - 256) < 1e-6).toBe(true)
	end)

	it("rejects malformed, sparse, infinite, and NaN snapshots in isSafe", function()
		t.expect(CockpitSnapshot.isSafe(nil)).toBe(false)
		t.expect(CockpitSnapshot.isSafe({ mode = "arena" })).toBe(false)

		local nanShip = CockpitSnapshot.fromClassic(1, Classic.new(1), {})
		nanShip.ships[1].x = 0 / 0
		t.expect(CockpitSnapshot.isSafe(nanShip)).toBe(false)

		local infRock = CockpitSnapshot.fromClassic(1, Classic.new(1), {})
		infRock.rocks[1].vx = math.huge
		t.expect(CockpitSnapshot.isSafe(infRock)).toBe(false)

		local badSaucer = CockpitSnapshot.fromClassic(1, Classic.new(1), {})
		badSaucer.saucer = { kind = "large", x = -math.huge, y = 10, vx = 1, vy = 0 }
		t.expect(CockpitSnapshot.isSafe(badSaucer)).toBe(false)

		local badShot = CockpitSnapshot.fromClassic(1, Classic.new(1), {})
		badShot.shots = { { slot = 1, x = 0 / 0, y = 0, vx = 1, vy = 0 } }
		t.expect(CockpitSnapshot.isSafe(badShot)).toBe(false)

		local badSaucerShot = CockpitSnapshot.fromClassic(1, Classic.new(1), {})
		badSaucerShot.saucerShots = { { x = 0, y = math.huge, vx = 0, vy = 1 } }
		t.expect(CockpitSnapshot.isSafe(badSaucerShot)).toBe(false)

		local sparse = CockpitSnapshot.fromClassic(1, Classic.new(1), {})
		local hole: { [number]: CockpitSnapshot.RockSnap } = {}
		hole[2] = sparse.rocks[1]
		sparse.rocks = hole :: any
		t.expect(CockpitSnapshot.isSafe(sparse)).toBe(false)
	end)

	it("accepts optional revives and 9-field outcome and rejects malformed outcome or revives", function()
		local m = TwoPlayer.new(77)
		m.pilots[1].revives = 2
		local pairSnap = CockpitSnapshot.fromTwoPlayer(2, m, 1, {})
		t.expect(pairSnap.ships[1].revives).toBe(2)
		t.expect(pairSnap.ships[2].revives).toBe(0)
		t.expect(pairSnap.outcome).toBe(nil)
		t.expect(CockpitSnapshot.isSafe(pairSnap)).toBe(true)

		pairSnap.outcome = {
			phase = "offer",
			offerTicks = 600,
			timer = 450,
			held = false,
			waiting = 0,
			score = 1200,
			wave = 3,
			revives = 2,
			refused = false,
		}
		t.expect(CockpitSnapshot.isSafe(pairSnap)).toBe(true)
		local round = serde.decode("json", serde.encode("json", pairSnap))
		t.expect(CockpitSnapshot.isSafe(round)).toBe(true)

		local badRevives = CockpitSnapshot.fromClassic(3, Classic.new(1), {})
		badRevives.ships[1].revives = math.huge
		t.expect(CockpitSnapshot.isSafe(badRevives)).toBe(false)

		local badPhase = CockpitSnapshot.fromClassic(4, Classic.new(1), {})
		badPhase.outcome = {
			phase = "bogus",
			offerTicks = 600,
			timer = 0,
			held = false,
			waiting = 0,
			score = 0,
			wave = 1,
			revives = 0,
			refused = false,
		}
		t.expect(CockpitSnapshot.isSafe(badPhase)).toBe(false)

		local badTimer = CockpitSnapshot.fromClassic(5, Classic.new(1), {})
		badTimer.outcome = {
			phase = "offer",
			offerTicks = 600,
			timer = 0 / 0,
			held = false,
			waiting = 0,
			score = 0,
			wave = 1,
			revives = 0,
			refused = false,
		}
		t.expect(CockpitSnapshot.isSafe(badTimer)).toBe(false)
	end)
end)
