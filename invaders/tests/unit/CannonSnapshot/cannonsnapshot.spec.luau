--!strict
-- CannonSnapshot unit specs: bit packing, solo/pair viewer-frame projection, waiting mask, box helpers, and isSafe.
local CannonSnapshot = require("@logic/CannonSnapshot")
local Classic = require("@logic/Classic")
local TwoPlayer = require("@logic/TwoPlayer")
local t = require("@tests/lib/t")

return t.spec("CannonSnapshot unit", function(it)
	it("packs and unpacks boolean arrays losslessly", function()
		local bits = { true, true, false, true, false, false, true }
		t.expect(CannonSnapshot.packBits(bits)).toBe("1101001")
		t.expect(CannonSnapshot.unpackBits("1101001")).toEqual(bits)
		t.expect(CannonSnapshot.packBits({})).toBe("")
		t.expect(CannonSnapshot.unpackBits("")).toEqual({})
	end)

	it("encodes solo Classic run with canonical alienBox and bunkerBlockBox", function()
		local run = Classic.new(5)
		run.cannon = 80
		run.shot = { x = 80, d = 50 }
		local snap = CannonSnapshot.fromClassic(3, run, { { kind = "March", interval = 55 } })
		t.expect(snap.seq).toBe(3)
		t.expect(snap.mode).toBe("solo")
		t.expect(snap.you).toBe(1)
		t.expect(#snap.sides).toBe(1)
		t.expect(snap.sides[1].mirrored).toBe(false)
		t.expect(#snap.sides[1].alive).toBe(55)
		t.expect(#snap.sides[1].blocks).toBe(192)
		t.expect(CannonSnapshot.isSafe(snap)).toBe(true)

		local ax0, ad0, ax1, ad1 =
			CannonSnapshot.alienBox(snap.sides[1], 2, 3, snap.fieldWidth, snap.fieldDepth)
		t.expect(ax0).toBe(run.formation.x + 2 * run.formation.config.colSpacing)
		t.expect(ad0).toBe(run.formation.d + 1 * run.formation.config.rowSpacing)
		t.expect(ax1 - ax0).toBe(run.formation.config.width)
		t.expect(ad1 - ad0).toBe(run.formation.config.depth)

		local bx0, bd0, bx1, bd1 =
			CannonSnapshot.bunkerBlockBox(snap.sides[1], 2, 3, 4, snap.fieldWidth, snap.fieldDepth)
		t.expect(bx0).toBe(run.barriers.layout.lefts[2] + 3 * run.barriers.layout.block)
		t.expect(bd0).toBe(run.barriers.layout.near + 2 * run.barriers.layout.block)
		t.expect(bx1 - bx0).toBe(run.barriers.layout.block)
		t.expect(bd1 - bd0).toBe(run.barriers.layout.block)
	end)

	it("masks waiting aliens and flips mirrored entities in pair snapshots", function()
		local m = TwoPlayer.new(11)
		local w = Classic.CONFIG.fieldWidth
		local d = TwoPlayer.CONFIG.fieldDepth
		m.sides[1].waiting[1] = false
		m.sides[2].waiting[1] = true
		m.sides[2].waiting[2] = false
		m.sides[2].run.cannon = 40
		m.sides[2].run.shot = { x = 40, d = 60 }
		m.mystery.x = 20

		local s1 = CannonSnapshot.fromTwoPlayer(1, m, 1)
		local s2 = CannonSnapshot.fromTwoPlayer(1, m, 2)
		t.expect(string.sub(s1.sides[1].alive, 1, 1)).toBe("1")
		t.expect(string.sub(s1.sides[2].alive, 1, 2)).toBe("01")
		t.expect(s1.sides[2].mirrored).toBe(true)
		t.expect(s2.sides[2].mirrored).toBe(false)
		t.expect(s1.sides[2].cannon).toBe(w - 1 - 40)
		t.expect((s1.sides[2].shot :: any).d).toBe(d - 1 - 60)
		t.expect((s2.mystery :: any).x).toBe(w - (20 + m.mystery.config.width))
		t.expect(CannonSnapshot.isSafe(s1)).toBe(true)
		t.expect(CannonSnapshot.isSafe(s2)).toBe(true)
	end)

	it("rejects unsafe shapes, sparse arrays, non-finite numbers, and bad bitstrings", function()
		local snap: any = CannonSnapshot.fromClassic(1, Classic.new(1))
		t.expect(CannonSnapshot.isSafe(snap)).toBe(true)
		t.expect(CannonSnapshot.isSafe("nope")).toBe(false)

		local sSparse = table.clone(snap)
		sSparse.sides = { [2] = snap.sides[1] }
		t.expect(CannonSnapshot.isSafe(sSparse)).toBe(false)

		local sBadBit = table.clone(snap)
		local side = table.clone(snap.sides[1])
		side.alive = "01a"
		sBadBit.sides = { side }
		t.expect(CannonSnapshot.isSafe(sBadBit)).toBe(false)

		local sBadBunker = table.clone(snap)
		local side2 = table.clone(snap.sides[1])
		side2.bunkerLefts = { [2] = 76 }
		sBadBunker.sides = { side2 }
		t.expect(CannonSnapshot.isSafe(sBadBunker)).toBe(false)
	end)
end)
