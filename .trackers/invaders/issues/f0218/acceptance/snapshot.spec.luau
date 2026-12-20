--!strict
-- f0218 AC4: CannonSnapshot packs boolean grids compactly in canonical side-frame order, exposes pure
-- viewer-frame alienBox/bunkerBlockBox helpers, transforms shots/bombs/cannons/flyers/mystery into each
-- viewer's seat frame (exact half-turn for mirrored sides), and validates JSON-safety thoroughly.
local CannonSnapshot = require("@logic/CannonSnapshot")
local Classic = require("@logic/Classic")
local TwoPlayer = require("@logic/TwoPlayer")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

return t.spec("f0218 CannonSnapshot", function(it)
	it("round-trips boolean arrays through packBits and unpackBits", function()
		local raw = { true, false, false, true, true, false, true }
		local packed = CannonSnapshot.packBits(raw)
		t.expect(packed).toBe("1001101")
		t.expect(CannonSnapshot.unpackBits(packed)).toEqual(raw)
	end)

	it(
		"encodes solo Classic runs as JSON-safe viewer-frame snapshots with matching alienBox and bunkerBlockBox",
		function()
			local run = Classic.new(42)
			run.cannon = 90
			Classic.step(run, { move = 0, fire = true })
			local snap = CannonSnapshot.fromClassic(7, run, { { kind = "PlayerFire" } })
			t.expect(snap.seq).toBe(7)
			t.expect(snap.mode).toBe("solo")
			t.expect(snap.you).toBe(1)
			t.expect(snap.fieldWidth).toBe(Classic.CONFIG.fieldWidth)
			t.expect(snap.fieldDepth).toBe(Classic.CONFIG.fieldDepth)
			t.expect(#snap.sides).toBe(1)
			t.expect(snap.sides[1].cannon).toBe(run.cannon)
			t.expect(#snap.sides[1].alive).toBe(55)
			t.expect(#snap.sides[1].blocks).toBe(192)
			t.expect(#snap.flyers).toBe(0)
			t.expect(CannonSnapshot.isSafe(snap)).toBe(true)

			local ax0, ad0, ax1, ad1 =
				CannonSnapshot.alienBox(snap.sides[1], 1, 1, snap.fieldWidth, snap.fieldDepth)
			t.expect(ax0).toBe(run.formation.x)
			t.expect(ad0).toBe(run.formation.d)
			t.expect(ax1).toBe(run.formation.x + run.formation.config.width)
			t.expect(ad1).toBe(run.formation.d + run.formation.config.depth)

			local bx0, bd0, bx1, bd1 =
				CannonSnapshot.bunkerBlockBox(snap.sides[1], 1, 1, 1, snap.fieldWidth, snap.fieldDepth)
			t.expect(bx0).toBe(run.barriers.layout.lefts[1])
			t.expect(bd0).toBe(run.barriers.layout.near)
			t.expect(bx1).toBe(bx0 + run.barriers.layout.block)
			t.expect(bd1).toBe(bd0 + run.barriers.layout.block)

			local encoded = serde.encode("json", snap)
			t.expect(#encoded > 0 and #encoded < 2000).toBe(true)
			t.expect(CannonSnapshot.isSafe(serde.decode("json", encoded))).toBe(true)
		end
	)

	it(
		"transforms every entity (shots, bombs, mystery, flyers, alienBox, bunkerBlockBox) into each viewer frame",
		function()
			local m = TwoPlayer.new(99)
			local w = Classic.CONFIG.fieldWidth
			local d = TwoPlayer.CONFIG.fieldDepth
			m.sides[1].run.cannon = 50
			m.sides[2].run.cannon = 70
			m.sides[1].run.shot = { x = 40, d = 100 }
			m.sides[2].run.shot = { x = 80, d = 120 }
			m.sides[1].run.bombs = { { x = 30, d = 90, slot = 1 } }
			m.sides[2].run.bombs = { { x = 60, d = 75, slot = 2 } }
			m.mystery.x = 52
			-- Asymmetric kill (row 1, col 1), landed living (row 1, col 2), still waiting (row 1, col 3),
			-- and bunker erosion (bunker 1, row 1, col 1) on player 2
			m.sides[2].waiting[1] = false
			m.sides[2].waiting[2] = false
			m.sides[2].waiting[3] = true
			m.sides[2].run.formation.alive[1] = false
			m.sides[2].run.formation.alive[2] = true
			m.sides[2].run.formation.alive[3] = true
			m.sides[2].run.barriers.blocks[1][1] = false
			for _ = 1, 20 do
				TwoPlayer.step(m, { { move = 0, fire = false }, { move = 0, fire = false } })
			end

			local s1 = CannonSnapshot.fromTwoPlayer(1, m, 1, {})
			local s2 = CannonSnapshot.fromTwoPlayer(1, m, 2, {})
			t.expect(s1.mode).toBe("pair")
			t.expect(s1.you).toBe(1)
			t.expect(s2.you).toBe(2)

			-- Cannons
			t.expect(s1.sides[1].cannon).toBe(m.sides[1].run.cannon)
			t.expect(s1.sides[2].cannon).toBe(w - 1 - m.sides[2].run.cannon)
			t.expect(s2.sides[2].cannon).toBe(m.sides[2].run.cannon)
			t.expect(s2.sides[1].cannon).toBe(w - 1 - m.sides[1].run.cannon)

			-- Shots & bombs transformed by exact half-turn when mirrored
			local p1Shot = m.sides[1].run.shot :: any
			local p2Shot = m.sides[2].run.shot :: any
			t.expect((s1.sides[1].shot :: any).x).toBe(p1Shot.x)
			t.expect((s1.sides[1].shot :: any).d).toBe(p1Shot.d)
			t.expect((s1.sides[2].shot :: any).x).toBe(w - 1 - p2Shot.x)
			t.expect((s1.sides[2].shot :: any).d).toBe(d - 1 - p2Shot.d)
			t.expect((s2.sides[1].shot :: any).x).toBe(w - 1 - p1Shot.x)
			t.expect((s2.sides[1].shot :: any).d).toBe(d - 1 - p1Shot.d)

			t.expect(s1.sides[1].bombs[1].x).toBe(m.sides[1].run.bombs[1].x)
			t.expect(s1.sides[2].bombs[1].x).toBe(w - 1 - m.sides[2].run.bombs[1].x)
			t.expect(s1.sides[2].bombs[1].d).toBe(d - 1 - m.sides[2].run.bombs[1].d)
			t.expect(s2.sides[1].bombs[1].x).toBe(w - 1 - m.sides[1].run.bombs[1].x)

			-- Mystery ship transformed by exact half-turn box in viewer 2
			local ms1 = s1.mystery :: any
			local ms2 = s2.mystery :: any
			t.expect(ms1.x).toBe(52)
			t.expect(ms2.x).toBe(w - (ms1.x + ms1.width))
			t.expect(ms2.d).toBe(d - (ms1.d + ms1.depth))

			-- Flyers exact half-turn
			local f1, f2 = s1.flyers[1], s2.flyers[1]
			t.expect(f2.x0).toBe(w - f1.x1)
			t.expect(f2.x1).toBe(w - f1.x0)
			t.expect(f2.d0).toBe(d - f1.d1)
			t.expect(f2.d1).toBe(d - f1.d0)

			-- Asymmetric alien bits mask side.waiting: killed=0, landed living=1, still flying=0 ("010")
			t.expect(string.sub(s1.sides[2].alive, 1, 3)).toBe("010")
			t.expect(string.sub(s2.sides[2].alive, 1, 3)).toBe("010")
			t.expect(string.sub(s1.sides[2].blocks, 1, 1)).toBe("0")
			t.expect(string.sub(s2.sides[2].blocks, 1, 1)).toBe("0")
			local p2ax0, p2ad0, p2ax1, p2ad1 = CannonSnapshot.alienBox(s2.sides[2], 1, 1, w, d)
			local p1ax0, p1ad0, p1ax1, p1ad1 = CannonSnapshot.alienBox(s1.sides[2], 1, 1, w, d)
			t.expect(p1ax0).toBe(w - p2ax1)
			t.expect(p1ax1).toBe(w - p2ax0)
			t.expect(p1ad0).toBe(d - p2ad1)
			t.expect(p1ad1).toBe(d - p2ad0)

			local p2bx0, p2bd0, p2bx1, p2bd1 = CannonSnapshot.bunkerBlockBox(s2.sides[2], 1, 1, 1, w, d)
			local p1bx0, p1bd0, p1bx1, p1bd1 = CannonSnapshot.bunkerBlockBox(s1.sides[2], 1, 1, 1, w, d)
			t.expect(p1bx0).toBe(w - p2bx1)
			t.expect(p1bx1).toBe(w - p2bx0)
			t.expect(p1bd0).toBe(d - p2bd1)
			t.expect(p1bd1).toBe(d - p2bd0)

			t.expect(CannonSnapshot.isSafe(s1)).toBe(true)
			t.expect(CannonSnapshot.isSafe(s2)).toBe(true)
		end
	)

	it("isSafe rejects bad shapes, sparse arrays, non-finite fields, and invalid bitstrings", function()
		local snap: any = CannonSnapshot.fromClassic(1, Classic.new(1), {})
		t.expect(CannonSnapshot.isSafe(nil)).toBe(false)
		t.expect(CannonSnapshot.isSafe({})).toBe(false)

		local badMode = table.clone(snap)
		badMode.mode = "arena"
		t.expect(CannonSnapshot.isSafe(badMode)).toBe(false)

		local badSeq = table.clone(snap)
		badSeq.seq = 0 / 0
		t.expect(CannonSnapshot.isSafe(badSeq)).toBe(false)

		-- Sparse events array
		local badSparse = table.clone(snap)
		badSparse.events = { [2] = { kind = "March" } }
		t.expect(CannonSnapshot.isSafe(badSparse)).toBe(false)

		-- Invalid alive and blocks bitstrings
		local badAliveSide = table.clone(snap.sides[1])
		badAliveSide.alive = "1020"
		local badAlive = table.clone(snap)
		badAlive.sides = { badAliveSide }
		t.expect(CannonSnapshot.isSafe(badAlive)).toBe(false)

		local badBlocksSide = table.clone(snap.sides[1])
		badBlocksSide.blocks = "10x1"
		local badBlocks = table.clone(snap)
		badBlocks.sides = { badBlocksSide }
		t.expect(CannonSnapshot.isSafe(badBlocks)).toBe(false)

		-- Non-finite shot, flyer, and mystery
		local badShotSide = table.clone(snap.sides[1])
		badShotSide.shot = { x = math.huge, d = 10 }
		local badShot = table.clone(snap)
		badShot.sides = { badShotSide }
		t.expect(CannonSnapshot.isSafe(badShot)).toBe(false)

		local badFlyer = table.clone(snap)
		badFlyer.flyers = { { player = 1, row = 1, col = 1, x0 = 0 / 0, d0 = 0, x1 = 12, d1 = 8 } }
		t.expect(CannonSnapshot.isSafe(badFlyer)).toBe(false)

		local badMystery = table.clone(snap)
		badMystery.mystery = { x = 10, d = math.huge, width = 16, depth = 7 }
		t.expect(CannonSnapshot.isSafe(badMystery)).toBe(false)
	end)
end)
