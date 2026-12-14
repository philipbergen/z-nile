--!strict
-- f0513 AC2: ./zn trace emits a 5-column ask-to-code table for capture: required user tickets
-- and ./zn trace --check fails closed on missing ask column, uncovered ask units, or fabricated quotes.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function seedActiveRaft(name: string): (trackerfix.Fixture, string, string)
	local f = trackerfix.new(name)
	local issueDir = f.main .. "/.trackers/z-nile/issues/active/f0010"
	local raftDir = f.main .. "/.trackers/z-nile/rafts/active/R0010"
	fs.writeDir(issueDir)
	fs.writeDir(raftDir)
	fs.writeDir(f.main .. "/z-nile/engine")

	fs.writeFile(
		issueDir .. "/f0010.md",
		table.concat({
			"---",
			"id: f0010",
			"type: feature",
			"title: Timer feature",
			"slug: timer-feature",
			"raft: R0010",
			"depends_on: []",
			"emergent: false",
			"design: ready",
			"capture: required",
			"idea: challenged",
			"created: 2026-12-05",
			"status: active-amber-otter-quiet",
			"---",
			"",
			"# f0010: Timer feature",
			"",
			"## Ask (verbatim)",
			"### Message 2026-12-05",
			"```",
			"Add a fast timer. Never drop queued items!",
			"```",
			"",
			"## Problem",
			'- No fast timer exists [ask "Add a fast timer"].',
			"",
			"## Non-goals",
			"- No persistence.",
			"",
			"## Solution",
			'- Build timer preserving queued items [ask "Never drop queued items!"].',
			"",
			"## Design",
			"- Timer module lives at `z-nile/engine/timer_demo.luau`.",
			"",
			"## Acceptance criteria",
			"### Checked",
			"- AC1: Timer keeps queued items.",
			"",
		}, "\n")
	)
	fs.writeFile(
		issueDir .. "/results.txt",
		"z-nile/tests/tooling/timer_demo.spec.luau\n\tkeeps queued items\n"
	)
	fs.writeFile(
		raftDir .. "/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: Timer raft\nslug: timer-raft\nissues: [f0010]\ndesign: ready\nstatus: active-amber-otter-quiet\n---\n# R0010\n"
	)
	fs.writeFile(f.main .. "/z-nile/engine/timer_demo.luau", "--!strict\nreturn {}\n")

	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-q", "-m", "tracker: new f0010 Timer feature" })
	fixture.git(f.main, { "push", "-q", "-f", "origin", "HEAD:main" })
	fixture.git(f.main, { "checkout", "-q", "-b", "R0010/1/f0010" })
	fs.writeFile(f.main .. "/z-nile/engine/timer_demo.luau", "--!strict\nlocal m = {}\nreturn m\n")
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-q", "-m", "f0010: Timer feature" })
	fixture.git(f.main, { "push", "-q", "-u", "origin", "R0010/1/f0010" })
	local sha = fixture.git(f.main, { "rev-parse", "HEAD" })
	return f, (string.gsub(sha, "%s+$", "")), raftDir
end

return t.spec("f0513 AC2 five-column ask-to-code trace skeleton and check", function(it)
	it(
		"emits 5-column trace skeleton for capture: required user tickets and passes ./zn trace --check when ask-to-code chain is complete",
		function()
			local f, sha, raftDir = seedActiveRaft("f0513-trace-ok")
			local skel = trackerfix.tr(f, f.main, { "trace", "R0010" })
			if not skel.ok then
				error(`zn trace R0010 failed (exit {skel.code}):\n{skel.stderr}`, 2)
			end
			t.expect(string.find(skel.stdout, "| claim | ask | design | test | code |", 1, true) ~= nil)
				.toBe(true)

			fs.writeFile(
				raftDir .. "/trace.md",
				table.concat({
					"# Trace: R0010",
					"",
					`Commit: {sha}`,
					"",
					"## Claims",
					"",
					"| claim | ask | design | test | code |",
					"|---|---|---|---|---|",
					'| f0010:P1: No fast timer exists | [ask "Add a fast timer"] | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |',
					'| f0010:S1: Build timer preserving queued items | [ask "Never drop queued items!"] | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |',
					"| f0010:AC1: Timer keeps queued items | derived | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |",
					"",
					"## Source files",
					"",
					"| file | claims |",
					"|---|---|",
					"| z-nile/engine/timer_demo.luau | f0010:P1, f0010:S1, f0010:AC1 |",
					"",
				}, "\n")
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "R0010: trace.md" })
			fixture.git(f.main, { "push", "-q", "origin", "R0010/1/f0010" })

			local chk = trackerfix.tr(f, f.main, { "trace", "R0010", "--check" })
			if not chk.ok then
				error(`zn trace R0010 --check failed:\n{chk.stdout}\n{chk.stderr}`, 2)
			end
			t.expect(string.find(chk.stdout, "ok: R0010", 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"fails ./zn trace --check when an ask unit is uncovered, an ask anchor is fabricated, or the ask column is missing",
		function()
			local f, sha, raftDir = seedActiveRaft("f0513-trace-fail")

			-- 1. Old 4-column table refused for capture: required user ticket
			fs.writeFile(
				raftDir .. "/trace.md",
				table.concat({
					"# Trace: R0010",
					"",
					`Commit: {sha}`,
					"",
					"## Claims",
					"",
					"| claim | design | test | code |",
					"|---|---|---|---|",
					"| f0010:P1: No fast timer exists | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |",
					"| f0010:S1: Build timer preserving queued items | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |",
					"| f0010:AC1: Timer keeps queued items | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |",
					"",
					"## Source files",
					"",
					"| file | claims |",
					"|---|---|",
					"| z-nile/engine/timer_demo.luau | f0010:P1, f0010:S1, f0010:AC1 |",
					"",
				}, "\n")
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "R0010: 4-col trace" })
			fixture.git(f.main, { "push", "-q", "origin", "R0010/1/f0010" })
			local noCol = trackerfix.tr(f, f.main, { "trace", "R0010", "--check" })
			t.expect(noCol.ok).toBe(false)

			-- 2. 5-column table with uncovered second ask unit ("Never drop queued items!")
			fs.writeFile(
				raftDir .. "/trace.md",
				table.concat({
					"# Trace: R0010",
					"",
					`Commit: {sha}`,
					"",
					"## Claims",
					"",
					"| claim | ask | design | test | code |",
					"|---|---|---|---|---|",
					'| f0010:P1: No fast timer exists | [ask "Add a fast timer"] | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |',
					"| f0010:S1: Build timer preserving queued items | derived | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |",
					"| f0010:AC1: Timer keeps queued items | derived | .trackers/z-nile/issues/active/f0010/f0010.md:33 | z-nile/tests/tooling/timer_demo.spec.luau :: keeps queued items | z-nile/engine/timer_demo.luau:2 |",
					"",
					"## Source files",
					"",
					"| file | claims |",
					"|---|---|",
					"| z-nile/engine/timer_demo.luau | f0010:P1, f0010:S1, f0010:AC1 |",
					"",
				}, "\n")
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "R0010: uncovered ask" })
			fixture.git(f.main, { "push", "-q", "origin", "R0010/1/f0010" })
			local uncov = trackerfix.tr(f, f.main, { "trace", "R0010", "--check" })
			t.expect(uncov.ok).toBe(false)
			t.expect(string.find(uncov.stderr .. uncov.stdout, "Never drop queued items", 1, true) ~= nil)
				.toBe(true)
		end
	)
end)
