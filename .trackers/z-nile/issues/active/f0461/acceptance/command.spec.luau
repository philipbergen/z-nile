--!strict
-- f0461 AC5 and AC6: `./zn check-design <id|R-id>` and the refusal of `./zn status <id> prepared`. The cases that need a
-- repository run in a trackerfix fixture under .cache with its own origin; the easy-path cases are pure.
local checkdesign = require("@znile/engine/checkdesign")
local d = require("./doc-lib")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local ROOT = ".trackers/z-nile"
local HEAD =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'

local function issue(
	id: string,
	overrides: string,
	checked: { string },
	labels: { string }
): { [string]: string }
	local text = string.gsub(d.text({ overrides = overrides, checked = checked }), "c9999", id) :: string
	local sh = string.gsub(d.checkSh(labels), "c9999", id) :: string
	return {
		[`{ROOT}/issues/{id}/{id}.md`] = text,
		[`{ROOT}/issues/{id}/check.sh`] = HEAD .. string.sub(sh, #"#!/usr/bin/env bash\n" + 1),
	}
end

local function merge(...: { [string]: string }): { [string]: string }
	local out = {}
	for _, m in { ... } do
		for k, v in m do
			out[k] = v
		end
	end
	return out
end

return t.spec("f0461 check-design command and status", function(it)
	it("an easy ticket with a short note runs only (a) and (c)", function()
		local i = d.input({
			risk = "easy",
			short = true,
			checked = { "- AC1: x" },
			unknowns = { "- E1: no state at all" },
			plan = { "- `gone.spec.luau` :: nothing -> AC1" },
		}, { "AC1" })
		i.acceptance = {}
		t.expect(checkdesign.problems(i))
			.toEqual({ "(c) Regression guard: `Overrides:` still holds the template text `<promoted specs`" })
		i.doc = string.gsub(i.doc, "Overrides:[^\n]*\n", "Overrides: none\n") :: string
		t.expect(checkdesign.problems(i)).toEqual({})
		i.checkSh = d.checkSh({})
		t.expect(#d.kind(checkdesign.problems(i), "a")).toBe(1) -- (a) still runs
	end)

	it("an easy ticket with no short note runs all four", function()
		local i = d.input({
			risk = "easy",
			unknowns = { "- E1: no state at all" },
			overrides = "Overrides: none",
			checked = { "- AC1: x" },
		}, { "AC1" })
		t.expect(#d.kind(checkdesign.problems(i), "d")).toBe(1)
	end)

	it(
		"check-design prints every problem in order and exits 1, and prints nothing and exits 0 when clean",
		function()
			local f = trackerfix.new(
				"f0461-check-design",
				merge(
					issue("c0001", "Overrides: <promoted specs>", { "- AC1: one", "- AC2: two" }, { "AC1" }),
					issue("c0002", "Overrides: none", { "- AC1: one" }, { "AC1" })
				)
			)
			local bad = trackerfix.tr(f, f.main, { "check-design", "c0001" })
			t.expect(bad.code).toBe(1)
			local lines = {}
			for line in string.gmatch(bad.stdout, "[^\n]+") do
				table.insert(lines, line)
			end
			t.expect(#lines).toBe(2)
			t.expect(string.sub(lines[1], 1, 3) .. string.sub(lines[2], 1, 3)).toBe("(a)(c)")
			t.expect(string.find(lines[1], "AC2", 1, true) ~= nil).toBe(true)
			t.expect((string.find(bad.stdout, "c0001:", 1, true))).toBe(nil) -- a single ticket's lines carry no id
			local clean = trackerfix.tr(f, f.main, { "check-design", "c0002" })
			t.expect(clean.code).toBe(0)
			t.expect(clean.stdout).toBe("")
		end
	)

	it("check-design with no id or an unknown id fails with usage or the unknown id", function()
		local f = trackerfix.new(
			"f0461-check-usage",
			issue("c0002", "Overrides: none", { "- AC1: one" }, { "AC1" })
		)
		local none = trackerfix.tr(f, f.main, { "check-design" })
		t.expect(none.code ~= 0).toBe(true)
		t.expect(string.find(none.stdout .. none.stderr, "usage", 1, true) ~= nil).toBe(true)
		local unknown = trackerfix.tr(f, f.main, { "check-design", "c7777" })
		t.expect(unknown.code ~= 0).toBe(true)
		t.expect(string.find(unknown.stdout .. unknown.stderr, "c7777", 1, true) ~= nil).toBe(true)
	end)

	it("a raft id checks each member in order and starts every line with that member's id", function()
		local f = trackerfix.new(
			"f0461-check-raft",
			merge(
				issue("c0001", "Overrides: <promoted specs>", { "- AC1: one", "- AC2: two" }, { "AC1" }),
				issue("c0002", "Overrides: none", { "- AC7: seven" }, { "AC1" }),
				issue("c0003", "Overrides: none", { "- AC1: one" }, { "AC1" }),
				{
					[`{ROOT}/rafts/R0001/R0001.md`] = "---\nid: R0001\ntype: chore\ntitle: R\nslug: r\nissues: [c0001, c0002]\ndesign: ready\ncreated: 2026-11-10\nstatus: prepared-quiet-copper-falcon\n---\n\n# R0001\n\n## Theme\nT\n",
					[`{ROOT}/rafts/R0002/R0002.md`] = "---\nid: R0002\ntype: chore\ntitle: R\nslug: r\nissues: [c0003]\ndesign: ready\ncreated: 2026-11-10\nstatus: prepared-quiet-copper-falcon\n---\n\n# R0002\n\n## Theme\nT\n",
				}
			)
		)
		local got = trackerfix.tr(f, f.main, { "check-design", "R0001" })
		t.expect(got.code).toBe(1)
		local prefixes = {}
		for line in string.gmatch(got.stdout, "[^\n]+") do
			table.insert(prefixes, string.sub(line, 1, 7))
		end
		-- c0001: (a) AC2 and (c) template; c0002: (a) AC7 has no check line and (a) AC1 has a check line but no AC1 under Checked
		-- two lines each, as the single-ticket case pins for c0001 (design review 002 F1)
		t.expect(prefixes).toEqual({ "c0001: ", "c0001: ", "c0002: ", "c0002: " })
		local clean = trackerfix.tr(f, f.main, { "check-design", "R0002" })
		t.expect(clean.code).toBe(0)
		t.expect(clean.stdout).toBe("")
	end)

	it("a ticket with no check.sh has every Checked AC reported", function()
		local files = issue("c0004", "Overrides: none", { "- AC1: one" }, { "AC1" })
		files[`{ROOT}/issues/c0004/check.sh`] = nil
		local f = trackerfix.new("f0461-no-check-sh", files)
		local got = trackerfix.tr(f, f.main, { "check-design", "c0004" })
		t.expect(got.code).toBe(1)
		t.expect(string.find(got.stdout, "(a) AC1", 1, true) ~= nil).toBe(true)
	end)
end)
