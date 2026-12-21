--!strict
-- f0186 AC2: a hiscore entry records how many paid revives its run used. Narrowed by c0198 onto arcade's Hiscores
-- (f0197), where a run's revives count is a whole number from 0 to 2^53 - 1 (`Hiscores.revivesOf`); none and any
-- junk value read as 0, which every board shows as REVIVES 0. Revives never rank a row, never order the list and
-- never make a row replace another; a row that does replace another carries its own run's revives.
local Hiscores = require("@arcade/Logic/Hiscores")
local t = require("@tests/lib/t")

local NOW = 1792108800

return t.spec("f0186 revives in the hiscore entries", function(it)
	it("Hiscores.revivesOf keeps a whole count from 0 to 2^53 - 1 and turns anything else into 0", function()
		t.expect(Hiscores.revivesOf(1)).toBe(1)
		t.expect(Hiscores.revivesOf(4)).toBe(4)
		t.expect(Hiscores.revivesOf(2 ^ 53 - 1)).toBe(2 ^ 53 - 1)
		for _, bad in { 0, -1, 2.5, 0 / 0, math.huge, -math.huge, 2 ^ 53, "3", true, {} } :: { any } do
			t.expect(Hiscores.revivesOf(bad)).toBe(0)
		end
		t.expect(Hiscores.revivesOf(nil)).toBe(0)
	end)

	it("a game over's revives go into the run's submission; none is 0", function()
		local function sub(event: { [string]: any }): Hiscores.Submission
			local _, s = Hiscores.onStep(Hiscores.newRun(), { event :: any }, true, Hiscores.LEAVE_STEPS)
			assert(s, "no submission")
			return s
		end
		t.expect(sub({ kind = "GameOver", score = 900, level = 2, revives = 2 }).revives).toBe(2)
		t.expect(sub({ kind = "GameOver", score = 900, level = 2, revives = 0 }).revives).toBe(0)
		t.expect(sub({ kind = "GameOver", score = 900, level = 2 }).revives).toBe(0)
		t.expect(sub({ kind = "GameOver", score = 900, level = 2 }))
			.toEqual({ score = 900, level = 2, revives = 0, run = 1 })
	end)

	it("a stored row keeps the attempt's revives, and the rows read back carry them", function()
		local store = Hiscores.fake()
		Hiscores.submit(store, { name = "Ada", userId = "7", level = 3, score = 800, revives = 2 }, NOW)
		Hiscores.submit(store, { name = "Bea", userId = "2", level = 1, score = 600 }, NOW)
		local function board(id: Hiscores.BoardId)
			local rows = Hiscores.top(store, id, NOW)
			t.expect(#rows).toBe(2)
			t.expect(rows[1].name).toBe("Ada")
			t.expect(rows[1].revives).toBe(2)
			t.expect(rows[2].revives).toBe(0)
			local sent = Hiscores.boardRows(rows)
			t.expect(sent[1].revives).toBe(2)
			t.expect(sent[2].revives).toBe(0)
		end
		board("all")
		board("day")
		board("week")
	end)

	it("a row that replaces another carries its own run's revives, not the stored row's", function()
		local stored: Hiscores.Companion = { name = "Ada", userId = "7", level = 2, score = 500, revives = 3 }
		local plain = Hiscores.commit(stored, { name = "Ada", userId = "7", level = 3, score = 800 })
		t.expect(plain ~= nil).toBe(true)
		t.expect((plain :: Hiscores.Companion).revives).toBe(0)
		local bought = Hiscores.commit(
			{ name = "Ada", userId = "7", level = 2, score = 500 },
			{ name = "Ada", userId = "7", level = 3, score = 800, revives = 1 }
		)
		t.expect((bought :: Hiscores.Companion).revives).toBe(1)
		t.expect(Hiscores.commit(nil, { name = "Ada", userId = "7", level = 3, score = 800 }))
			.toEqual({ name = "Ada", userId = "7", level = 3, score = 800, revives = 0 })
	end)

	it("revives never make a row replace another, and never rank the boards", function()
		local stored: Hiscores.Companion = { name = "Ada", userId = "7", level = 3, score = 800, revives = 4 }
		t.expect(Hiscores.commit(stored, { name = "Ada", userId = "7", level = 3, score = 800 })).toBe(nil)
		t.expect(Hiscores.commit(stored, { name = "Ada", userId = "7", level = 3, score = 800, revives = 9 }))
			.toBe(nil)
		local store = Hiscores.fake()
		Hiscores.submit(store, { name = "Bea", userId = "2", level = 3, score = 800, revives = 5 }, NOW)
		Hiscores.submit(store, { name = "Cy", userId = "3", level = 3, score = 800 }, NOW)
		Hiscores.submit(store, { name = "Al", userId = "1", level = 3, score = 800, revives = 1 }, NOW)
		local rows = Hiscores.top(store, "all", NOW)
		t.expect({ rows[1].name, rows[2].name, rows[3].name }).toEqual({ "Al", "Bea", "Cy" })
		Hiscores.submit(store, { name = "Bea", userId = "2", level = 3, score = 800 }, NOW)
		t.expect(Hiscores.top(store, "all", NOW)[2].revives).toBe(5)
	end)

	it("a broken stored count reads as zero, and a bad attempt revives is refused", function()
		local made = Hiscores.commit(
			nil,
			{ name = "Ada", userId = "7", level = 3, score = 800, revives = 0 / 0 } :: any
		)
		t.expect(made).toBe(nil)
		for _, junk in { "2", -1, 1.5, true } :: { any } do
			local rows = Hiscores.rows(
				{ { { key = "7", score = 800 } } },
				function(): (Hiscores.Companion?, string?)
					return { name = "Ada", userId = "7", level = 3, score = 800, revives = junk } :: any, nil
				end,
				Hiscores.N
			)
			t.expect(#(rows :: { Hiscores.Row })).toBe(1)
			t.expect((rows :: { Hiscores.Row })[1].revives).toBe(0)
		end
		local rows = Hiscores.rows(
			{ { { key = "7", score = 800 } } },
			function(): (Hiscores.Companion?, string?)
				return { name = "Ada", userId = "7", level = 3, score = 800, revives = 2 }, nil
			end,
			Hiscores.N
		)
		t.expect((rows :: { Hiscores.Row })[1].revives).toBe(2)
	end)

	it("the top-10 list carries each run's revives through every path, and they never order it", function()
		local run =
			Hiscores.topRun({ name = "Ada", userId = "7", level = 3, score = 800, revives = 2 }, NOW, 1, "s")
		t.expect((run :: Hiscores.TopRun).revives).toBe(2)
		local plain = Hiscores.topRun({ name = "Bea", userId = "2", level = 3, score = 800 }, NOW + 5, 1, "s")
		t.expect((plain :: Hiscores.TopRun).revives).toBe(0)
		for _, junk in { "2", -1, 1.5 } :: { any } do
			local made = Hiscores.topRun(
				{ name = "Ada", userId = "7", level = 3, score = 800, revives = junk } :: any,
				NOW,
				1,
				"s"
			)
			t.expect(made).toBe(nil)
		end
		local list = Hiscores.addRun((Hiscores.addRun({}, plain :: Hiscores.TopRun)), run :: Hiscores.TopRun)
		t.expect(list[1].revives).toBe(2)
		t.expect(list[1].name).toBe("Ada")
		t.expect(list[2].revives).toBe(0)
		local rows = Hiscores.topRows(list) :: { Hiscores.Row }
		t.expect(rows[1].revives).toBe(2)
		t.expect(rows[2].revives).toBe(0)
		t.expect(Hiscores.boardRows(rows)[1].revives).toBe(2)
		local junk: { any } = {
			{ id = "a", name = "Ada", userId = "7", score = 800, level = 3, at = 1, revives = "2" } :: any,
			{ id = "b", name = "Bea", userId = "2", score = 700, level = 3, at = 1 } :: any,
		}
		local stored = Hiscores.topRows(junk) :: { Hiscores.Row }
		t.expect(stored[1].revives).toBe(0)
		t.expect(stored[2].revives).toBe(0)
		local named = Hiscores.bestRun({
			rank = 1,
			name = "Ada",
			userId = "7",
			score = 800,
			level = 3,
			revives = 3,
			runScore = 800,
			run = "7:1:1:s",
			at = 1,
		})
		t.expect((named :: Hiscores.TopRun).revives).toBe(3)
		local unnamed = Hiscores.bestRun({
			rank = 1,
			name = "Ada",
			userId = "7",
			score = 800,
			level = 3,
			revives = 4,
			runScore = 800,
		})
		t.expect((unnamed :: Hiscores.TopRun).revives).toBe(4)
		local junkNamed = Hiscores.bestRun({
			rank = 1,
			name = "Ada",
			userId = "7",
			score = 800,
			level = 3,
			revives = 1.5,
			runScore = 800,
			run = "7:1:1:s",
			at = 1,
		})
		t.expect((junkNamed :: Hiscores.TopRun).revives).toBe(0)
		local junkUnnamed = Hiscores.bestRun({
			rank = 1,
			name = "Ada",
			userId = "7",
			score = 800,
			level = 3,
			revives = 1.5,
			runScore = 800,
		})
		t.expect((junkUnnamed :: Hiscores.TopRun).revives).toBe(0)
		local merged = Hiscores.mergeRun({}, plain :: Hiscores.TopRun, {
			{ rank = 1, name = "Cy", userId = "3", score = 900, level = 3, runScore = 900, revives = 1 },
		})
		t.expect(merged[1].name).toBe("Cy")
		t.expect(merged[1].revives).toBe(1)
	end)

	it("a player's best carries its row's revives; a best without them is 0", function()
		t.expect(Hiscores.best({ name = "Ada", userId = "7", score = 50, level = 2, revives = 2 }))
			.toEqual({ score = 50, level = 2, revives = 2 })
		t.expect(Hiscores.best({ name = "Ada", userId = "7", score = 50, level = 2 }))
			.toEqual({ score = 50, level = 2, revives = 0 })
		t.expect(Hiscores.best({ name = "Ada", userId = "7", score = 50, level = 2, revives = -1 }))
			.toEqual({ score = 50, level = 2, revives = 0 })
	end)
end)
