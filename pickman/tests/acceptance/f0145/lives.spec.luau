--!strict
-- f0145 AC3: the hiscore shows how many lives a run spent. Narrowed by c0380 (f0186 replaces lives on the boards
-- with revives) and by c0198 (arcade's Hiscores, f0197, drops the stored lives field entirely in favour of revives,
-- 0 for none). The lobby's panel still keeps each row's rank, name, score and level first and no lives mark on a
-- row without lives.
local Hiscores = require("@arcade/Logic/Hiscores")
local t = require("@tests/lib/t")

local NOW = 1792108800

return t.spec("f0145 lives spent on the hiscore rows", function(it)
	it("arcade Hiscores keeps revives (0 for none) in place of lives", function()
		t.expect(Hiscores.revivesOf(3)).toBe(3)
		t.expect(Hiscores.revivesOf(0)).toBe(0)
		for _, bad in { -1, 2.5, 0 / 0, math.huge, "3", true } :: { any } do
			t.expect(Hiscores.revivesOf(bad)).toBe(0)
		end
		t.expect(Hiscores.revivesOf(nil)).toBe(0)
	end)

	it("a game over submission carries score, level, run and revives (0 when absent)", function()
		local _, sub = Hiscores.onStep(
			Hiscores.newRun(),
			{ { kind = "GameOver", score = 900, level = 2, lives = 6 } :: any },
			true,
			Hiscores.LEAVE_STEPS
		)
		t.expect(sub ~= nil).toBe(true)
		t.expect((sub :: Hiscores.Submission).revives).toBe(0)
		t.expect((sub :: any).lives).toBe(nil)
	end)

	it("a stored row carries revives and drops lives", function()
		local store = Hiscores.fake()
		Hiscores.submit(store, { name = "Ada", userId = "7", level = 3, score = 800, revives = 2 }, NOW)
		Hiscores.submit(store, { name = "Bea", userId = "2", level = 1, score = 600 }, NOW)
		local rows = Hiscores.top(store, "all", NOW)
		t.expect(#rows).toBe(2)
		t.expect(rows[1].name).toBe("Ada")
		t.expect(rows[1].revives).toBe(2)
		t.expect(rows[2].revives).toBe(0)
		t.expect(Hiscores.boardRows(rows)[1].revives).toBe(2)
	end)

	it("a broken revives value is read as zero, never as a count", function()
		local rows = Hiscores.rows(
			{ { { key = "7", score = 800 } } },
			function(): (Hiscores.Companion?, string?)
				return { name = "Ada", userId = "7", level = 3, score = 800, revives = "6" } :: any, nil
			end,
			Hiscores.N
		)
		t.expect((rows :: { Hiscores.Row })[1].revives).toBe(0)
	end)
end)
