--!strict
-- f0513 AC1: ./zn idea <id> --check validates exact verbatim quote anchors against ## Ask (verbatim)
-- and ## Interview Answer blocks, allows derived unanchored bullets, and fails closed on bad/uncovered asks.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function userTicket(problem: string, solution: string, nonGoals: string): string
	return table.concat({
		"---",
		"id: f0010",
		"type: feature",
		"title: Span check test",
		"slug: span-check-test",
		"raft: ",
		"depends_on: []",
		"emergent: false",
		"design: draft",
		"capture: required",
		"idea: challenged",
		"created: 2026-12-05",
		"status: new-amber-otter-quiet",
		"---",
		"",
		"# f0010: Span check test",
		"",
		"## Ask (verbatim)",
		"### Message 2026-12-05",
		"```",
		"Add a fast timer. Never drop queued items!",
		"```",
		"",
		"## Interview",
		"### Q1",
		"Question: Should timers survive restarts?",
		"Answer: Keep them in memory only.",
		"",
		"## Problem",
		problem,
		"",
		"## Non-goals",
		nonGoals,
		"",
		"## Solution",
		solution,
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
end

return t.spec("f0513 AC1 zn idea --check verbatim quote anchors and ask coverage", function(it)
	it(
		"passes ./zn idea --check when all Ask and Interview answer units are covered by verbatim quote anchors",
		function()
			local f = trackerfix.new("f0513-idea-ok")
			local dir = f.main .. "/.trackers/z-nile/issues/f0010"
			fs.writeDir(dir)
			fs.writeFile(
				dir .. "/f0010.md",
				userTicket(
					'- No fast timer exists [ask "Add a fast timer"].\n- Derived framing bullet with no user quote.',
					'- Deliver a fast timer that preserves queued items [ask "Never drop queued items!"].',
					'- Persisting timers across restarts is out of scope [interview Q1: "Keep them in memory only."].'
				)
			)
			local r = trackerfix.tr(f, f.main, { "idea", "f0010", "--check" })
			if not r.ok then
				error(
					`zn idea f0010 --check failed (exit {r.code}):\nstdout: {r.stdout}\nstderr: {r.stderr}`,
					2
				)
			end
			t.expect(string.find(r.stdout, "ok: f0010", 1, true) ~= nil).toBe(true)
		end
	)

	it("fails closed on invalid non-substring anchor quotes and prints uncovered ask units", function()
		local f = trackerfix.new("f0513-idea-fail")
		local dir = f.main .. "/.trackers/z-nile/issues/f0010"
		fs.writeDir(dir)

		-- Case A: dropped second sentence ("Never drop queued items!")
		fs.writeFile(
			dir .. "/f0010.md",
			userTicket(
				'- No fast timer exists [ask "Add a fast timer"].',
				"- Add a timer.",
				'- No persistence [interview Q1: "Keep them in memory only."].'
			)
		)
		local drop = trackerfix.tr(f, f.main, { "idea", "f0010", "--check" })
		t.expect(drop.ok).toBe(false)
		t.expect(string.find(drop.stderr .. drop.stdout, "Never drop queued items", 1, true) ~= nil)
			.toBe(true)

		-- Case B: fabricated/paraphrased quote not literally in Ask
		fs.writeFile(
			dir .. "/f0010.md",
			userTicket(
				'- No fast timer exists [ask "Build a quick timer"].',
				'- Keep items [ask "Never drop queued items!"].',
				'- No persistence [interview Q1: "Keep them in memory only."].'
			)
		)
		local badQuote = trackerfix.tr(f, f.main, { "idea", "f0010", "--check" })
		t.expect(badQuote.ok).toBe(false)
		t.expect(string.find(badQuote.stderr .. badQuote.stdout, "Build a quick timer", 1, true) ~= nil)
			.toBe(true)
	end)
end)
