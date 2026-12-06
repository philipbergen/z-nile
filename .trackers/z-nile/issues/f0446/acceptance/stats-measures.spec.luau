--!strict
-- f0446 AC1: ./zn stats --json aggregates additive base measures, cache_hit_pct, cost_per_landed_line,
-- skills_sha, and work_profile slices without rafts or custom price-table dollar estimation.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local HEADER_22 = table.concat({
	"when",
	"subject",
	"added",
	"removed",
	"phase",
	"tokens",
	"model",
	"wall",
	"cpu",
	"ai",
	"test",
	"unmeasured",
	"tokens_in",
	"tokens_out",
	"tokens_cached",
	"list_usd",
	"rework_kind",
	"skills_sha",
	"work_profile",
	"cli",
	"worker",
	"alias",
}, "\t")

return t.spec("f0446 AC1 stats base measures, cache_hit_pct, and slices", function(it)
	it(
		"aggregates additive base measures, cache_hit_pct, cost_per_landed_line, skills_sha, and work_profile slices without rafts or estimated dollars",
		function()
			local f = trackerfix.new("f0446-measures")
			local f10 = f.main .. "/.trackers/z-nile/issues/done/f0010"
			local c20 = f.main .. "/.trackers/z-nile/issues/done/c0020"
			local r01 = f.main .. "/.trackers/z-nile/rafts/done/R0001"
			fs.writeDir(f10 .. "/spend.d")
			fs.writeDir(c20 .. "/spend.d")
			fs.writeDir(r01 .. "/spend.d")

			fs.writeFile(
				f10 .. "/f0010.md",
				"---\nid: f0010\ntype: feature\ntitle: Feature ten\nslug: feature-ten\nrisk: normal\ntributary: fast-gate\ncreated: 2026-11-20\nstatus: done\n---\n# f0010\n"
			)
			fs.writeFile(
				c20 .. "/c0020.md",
				"---\nid: c0020\ntype: chore\ntitle: Chore twenty\nslug: chore-twenty\nrisk: easy\ntributary: lessons\ncreated: 2026-11-21\nstatus: done\n---\n# c0020\n"
			)
			fs.writeFile(
				r01 .. "/R0001.md",
				"---\nid: R0001\ntype: feature\ntitle: Raft one\nslug: raft-one\nissues: [f0010]\nstatus: done\n---\n# R0001\n"
			)

			-- f0010 has CLI-reported list_usd = 1.50, 1000 in, 500 out, 3000 cached (cache_hit_pct = 0.75), skills_sha aaa111222333, work_profile fast
			fs.writeFile(f10 .. "/spend.d/host-a.tsv", HEADER_22 .. "\n" .. table.concat({
				"2026-11-20T10:00:00Z",
				"f0010 build",
				"100",
				"50",
				"build",
				"1500",
				"claude-sonnet-5-5",
				"120.0",
				"4.0",
				"80.0",
				"25.0",
				"",
				"1000",
				"500",
				"3000",
				"1.50",
				"first-pass",
				"aaa111222333",
				"fast",
				"claude",
				"w1",
				"light",
			}, "\t") .. "\n")
			-- c0020 has NO CLI-reported list_usd (must stay nil/unreported, never estimated) and empty work_profile (-> "none")
			fs.writeFile(c20 .. "/spend.d/host-a.tsv", HEADER_22 .. "\n" .. table.concat({
				"2026-11-21T11:00:00Z",
				"c0020 build",
				"30",
				"20",
				"build",
				"600",
				"gemini-4-neon-high",
				"60.0",
				"2.0",
				"30.0",
				"10.0",
				"",
				"400",
				"200",
				"600",
				"",
				"first-pass",
				"bbb444555666",
				"",
				"agy",
				"w2",
				"heavy",
			}, "\t") .. "\n")
			-- R0001 spend must NOT be counted as a raft measure or slice
			fs.writeFile(r01 .. "/spend.d/host-a.tsv", HEADER_22 .. "\n" .. table.concat({
				"2026-11-20T12:00:00Z",
				"R0001 deliver",
				"999",
				"999",
				"deliver",
				"9999",
				"claude-opus-5-5",
				"99.0",
				"1.0",
				"50.0",
				"10.0",
				"",
				"9000",
				"999",
				"0",
				"99.00",
				"first-pass",
				"aaa111222333",
				"fast",
				"claude",
				"w1",
				"heavy",
			}, "\t") .. "\n")

			local r = trackerfix.tr(
				f,
				f.main,
				{ "stats", "--measure", "list_usd", "--slice", "skills_sha", "--json" }
			)
			if not r.ok then
				error(`zn stats --json failed (exit {r.code}):\n{r.stderr}`, 2)
			end
			local data = serde.decode("json", r.stdout) :: any
			t.expect(data.dollar_label).toBe("list price")
			-- Total list_usd is strictly 1.50 (c0020 unreported, R0001 excluded)
			t.expect(data.totals.list_usd).toBeNear(1.50, 0.001)
			t.expect(data.totals.lines_changed).toBe(200)
			t.expect(data.totals.gate_seconds).toBeNear(35.0, 0.01)
			-- cache_hit_pct = (3000 + 600) / (1000 + 3000 + 400 + 600) = 3600 / 5000 = 0.72
			t.expect(data.totals.cache_hit_pct).toBeNear(0.72, 0.001)
			-- cost_per_landed_line = 1.50 / 200 = 0.0075
			t.expect(data.totals.cost_per_landed_line).toBeNear(0.0075, 0.0001)

			-- skills_sha slice contains both aaa111222333 and bbb444555666
			local bySha: { [string]: any } = {}
			for _, row in data.rows do
				bySha[row.key] = row
			end
			t.expect(bySha["aaa111222333"] ~= nil).toBe(true)
			t.expect(bySha["bbb444555666"] ~= nil).toBe(true)
			t.expect(bySha["aaa111222333"].cache_hit_pct).toBeNear(0.75, 0.001)
			t.expect(bySha["bbb444555666"].list_usd).toBe(nil)

			-- work_profile slice puts c0020 in "none" and f0010 in "fast"
			local rp = trackerfix.tr(
				f,
				f.main,
				{ "stats", "--measure", "tokens_total", "--slice", "work_profile", "--json" }
			)
			t.expect(rp.ok).toBe(true)
			local pdata = serde.decode("json", rp.stdout) :: any
			local byProf: { [string]: any } = {}
			for _, row in pdata.rows do
				byProf[row.key] = row
			end
			t.expect(byProf["fast"] ~= nil).toBe(true)
			t.expect(byProf["none"] ~= nil).toBe(true)
		end
	)
end)
