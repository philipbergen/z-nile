--!strict
-- f0446 AC3: ./zn stats saves, lists, opens, and deletes named views and fails closed on invalid queries.
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

return t.spec("f0446 AC3 saved views and fail-closed query validation", function(it)
	it(
		"saves, lists, opens, and deletes named views via ./zn stats and refuses invalid measures, slices, or raft queries",
		function()
			local f = trackerfix.new("f0446-views")

			-- Save a named view
			local saved = trackerfix.tr(f, f.main, {
				"stats",
				"--measure",
				"cache_hit_pct",
				"--slice",
				"skills_sha",
				"--range",
				"30d",
				"--save",
				"cache-by-skills",
			})
			if not saved.ok then
				error(`zn stats --save failed (exit {saved.code}):\n{saved.stderr}`, 2)
			end

			-- List saved views
			local listed = trackerfix.tr(f, f.main, { "stats", "--views", "--json" })
			t.expect(listed.ok).toBe(true)
			local vdata = serde.decode("json", listed.stdout) :: any
			t.expect(#vdata.views).toBe(1)
			t.expect(vdata.views[1].name).toBe("cache-by-skills")
			t.expect(vdata.views[1].measure).toBe("cache_hit_pct")
			t.expect(vdata.views[1].slice).toBe("skills_sha")

			-- Re-open the saved view
			local opened = trackerfix.tr(f, f.main, { "stats", "--view", "cache-by-skills", "--json" })
			t.expect(opened.ok).toBe(true)
			local odata = serde.decode("json", opened.stdout) :: any
			t.expect(odata.query.measure).toBe("cache_hit_pct")
			t.expect(odata.query.slice).toBe("skills_sha")

			-- Delete the view and verify it is gone
			local del = trackerfix.tr(f, f.main, { "stats", "--delete-view", "cache-by-skills" })
			t.expect(del.ok).toBe(true)
			local missing = trackerfix.tr(f, f.main, { "stats", "--view", "cache-by-skills", "--json" })
			t.expect(missing.ok).toBe(false)

			-- Refusals: raft slice, unknown measure, unknown slice
			local raftSlice =
				trackerfix.tr(f, f.main, { "stats", "--measure", "tokens_total", "--slice", "raft" })
			t.expect(raftSlice.ok).toBe(false)
			local badMeasure =
				trackerfix.tr(f, f.main, { "stats", "--measure", "not_a_measure", "--slice", "stage" })
			t.expect(badMeasure.ok).toBe(false)
			local badSlice =
				trackerfix.tr(f, f.main, { "stats", "--measure", "tokens_total", "--slice", "not_a_slice" })
			t.expect(badSlice.ok).toBe(false)
		end
	)
end)
