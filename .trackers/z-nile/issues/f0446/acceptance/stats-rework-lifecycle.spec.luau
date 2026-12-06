--!strict
-- f0446 AC2: Three-kind rework (review_finding, send_back, defect) shown apart and summed,
-- rework_pct per base measure, lifecycle durations, owner vs worker wait, and finding/guess shares.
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

return t.spec("f0446 AC2 rework breakdown, lifecycle durations, and quality shares", function(it)
	it(
		"splits and sums three-kind rework, computes rework_pct, lifecycle stage durations, owner vs worker wait, and finding/guess quality shares",
		function()
			local f = trackerfix.new("f0446-rework")
			local f10 = f.main .. "/.trackers/z-nile/issues/done/f0010"
			local d11 = f.main .. "/.trackers/z-nile/issues/done/d0011"
			fs.writeDir(f10 .. "/spend.d")
			fs.writeDir(d11 .. "/spend.d")

			fs.writeFile(
				f10 .. "/f0010.md",
				"---\nid: f0010\ntype: feature\ntitle: Base feature\nslug: base-feature\nrisk: normal\ntributary: fast-gate\ncreated: 2026-11-10\nstatus: done\n---\n# f0010\n"
			)
			fs.writeFile(
				f10 .. "/design-review-001.md",
				"# Design review 001\n### F1\nFirst finding\n### F2\nSecond finding\n"
			)
			fs.writeFile(f10 .. "/design-review-002.md", "# Design review 002\n### F1\nRound 2 finding\n")
			fs.writeFile(
				f10 .. "/guesses.md",
				"# Guesses\n- G1 (design, 2026-11-10): a Chose: x Why: y\n- G2 (design, 2026-11-10): b Chose: z Why: w\n"
			)
			fs.writeFile(
				f10 .. "/rework.md",
				"# rework\n## W1 (design, 2026-11-11T00:00:00Z)\n- guess: G2\n- rejected: abc\n- owner: change z\n"
			)
			fs.writeFile(f10 .. "/approval.md", "# Approval\n- 2026-11-12T00:00:00Z owner: hash123\n")
			fs.writeFile(f10 .. "/spend.d/host-a.tsv", HEADER_22 .. "\n" .. table.concat({
				"2026-11-10T10:00:00Z",
				"f0010 build",
				"60",
				"0",
				"build",
				"600",
				"claude-sonnet-5-5",
				"60.0",
				"1.0",
				"40.0",
				"5.0",
				"",
				"400",
				"200",
				"0",
				"0.60",
				"first-pass",
				"sha1",
				"none",
				"claude",
				"w1",
				"light",
			}, "\t") .. "\n" .. table.concat({
				"2026-11-10T11:00:00Z",
				"f0010 review fix",
				"20",
				"0",
				"build",
				"200",
				"claude-sonnet-5-5",
				"20.0",
				"1.0",
				"10.0",
				"5.0",
				"",
				"100",
				"100",
				"0",
				"0.20",
				"review-finding",
				"sha1",
				"none",
				"claude",
				"w1",
				"light",
			}, "\t") .. "\n" .. table.concat({
				"2026-11-11T11:00:00Z",
				"f0010 send-back",
				"10",
				"0",
				"prep",
				"100",
				"claude-opus-5-5",
				"10.0",
				"1.0",
				"10.0",
				"0.0",
				"",
				"50",
				"50",
				"0",
				"0.10",
				"send-back",
				"sha1",
				"none",
				"claude",
				"w1",
				"heavy",
			}, "\t") .. "\n")

			fs.writeFile(
				d11 .. "/d0011.md",
				"---\nid: d0011\ntype: defect\ntitle: Shipped fix\nslug: shipped-fix\nfixes: [f0010]\nrisk: easy\ntributary: fast-gate\ncreated: 2026-11-15\nstatus: done\n---\n# d0011\n"
			)
			fs.writeFile(d11 .. "/spend.d/host-a.tsv", HEADER_22 .. "\n" .. table.concat({
				"2026-11-15T12:00:00Z",
				"d0011 fix",
				"10",
				"0",
				"build",
				"100",
				"claude-sonnet-5-5",
				"10.0",
				"1.0",
				"10.0",
				"5.0",
				"",
				"50",
				"50",
				"0",
				"0.10",
				"defect",
				"sha1",
				"none",
				"claude",
				"w1",
				"light",
			}, "\t") .. "\n")

			local r = trackerfix.tr(
				f,
				f.main,
				{ "stats", "--measure", "tokens_total", "--slice", "pass_kind", "--json" }
			)
			if not r.ok then
				error(`zn stats rework failed (exit {r.code}):\n{r.stderr}`, 2)
			end
			local data = serde.decode("json", r.stdout) :: any
			t.expect(data.rework.first_pass).toBe(600)
			t.expect(data.rework.by_kind.review_finding).toBe(200)
			t.expect(data.rework.by_kind.send_back).toBe(100)
			t.expect(data.rework.by_kind.defect).toBe(100)
			t.expect(data.rework.total).toBe(400)
			-- rework_pct = 400 / 1000 = 0.40
			t.expect(data.rework.pct).toBeNear(0.40, 0.001)
			-- 2 findings in round 1 out of 3 total -> 0.6667
			t.expect(data.quality.first_round_finding_share).toBeNear(2 / 3, 0.01)
			-- 1 unchanged guess (G1) out of 2 (G2 reworked in W1) -> 0.5
			t.expect(data.quality.unchanged_guess_share).toBeNear(0.5, 0.01)
			t.expect(type(data.lifecycle.idea_to_landed_seconds)).toBe("number")
			t.expect(type(data.lifecycle.owner_wait_seconds)).toBe("number")
			t.expect(type(data.lifecycle.worker_wait_seconds)).toBe("number")
			t.expect(type(data.lifecycle.stages)).toBe("table")
		end
	)
end)
