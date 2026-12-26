--!strict
-- f0145 AC7: d0124's all-time top-10 list of runs. Narrowed by c0380 (f0186 replaces lives on the boards with
-- revives) and by c0198 (arcade's Hiscores, f0197, drops the stored lives field in favour of revives, 0 for none).
local Hiscores = require("@arcade/Logic/Hiscores")
local t = require("@tests/lib/t")

local NOW = 1792108800

return t.spec("f0145 lives spent on the top-10 list", function(it)
	it("a run's entry on the list carries its revives", function()
		local run =
			Hiscores.topRun({ name = "Ada", userId = "7", level = 3, score = 800, revives = 2 }, NOW, 1, "s")
		t.expect(run ~= nil).toBe(true)
		t.expect((run :: Hiscores.TopRun).revives).toBe(2)
		local plain = Hiscores.topRun({ name = "Bea", userId = "2", level = 1, score = 600 }, NOW, 1, "s")
		t.expect((plain :: Hiscores.TopRun).revives).toBe(0)
		local list = (
			Hiscores.addRun((Hiscores.addRun({}, run :: Hiscores.TopRun)), plain :: Hiscores.TopRun)
		)
		local rows = Hiscores.topRows(list) :: { Hiscores.Row }
		t.expect(rows[1].revives).toBe(2)
		t.expect(rows[2].revives).toBe(0)
	end)

	it("a per-player best merged into the list keeps its row's revives; a broken value is zero", function()
		local best = Hiscores.bestRun({
			rank = 1,
			name = "Ada",
			userId = "7",
			score = 800,
			level = 3,
			runScore = 800,
			revives = 4,
		})
		t.expect((best :: Hiscores.TopRun).revives).toBe(4)
		local broken = Hiscores.topRun(
			{ name = "Ada", userId = "7", level = 3, score = 800, revives = -1 } :: any,
			NOW,
			1
		)
		t.expect(broken).toBe(nil)
	end)
end)
