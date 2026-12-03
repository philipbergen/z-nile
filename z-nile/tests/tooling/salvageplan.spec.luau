--!strict
-- f0472: unit specs for salvageplan edge cases (multi-raise, lowest-id tie-break, finished prefix, multiple roots).
local salvageplan = require("@znile/engine/salvageplan")
local t = require("@tests/lib/t")

local function raftDoc(id: string, issues: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		"title: multi raise",
		"slug: multi-raise",
		`issues: [{issues}]`,
		"design: ready",
		"status: active-quiet-otter-silver",
		"---",
		"",
		`# {id}: multi raise`,
		"",
	}, "\n")
end

local function issueDoc(id: string, raft: string, design: string, risk: string, deps: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id} work`,
		`slug: {id}`,
		`raft: {raft}`,
		`depends_on: [{deps}]`,
		`design: {design}`,
		`risk: {risk}`,
		"status: prepared-quiet-otter-silver",
		"---",
		"",
		`# {id}: work`,
		"",
	}, "\n")
end

return t.spec("f0472 salvageplan unit cases", function(it)
	it(
		"parseStopCommit records multiple raised tickets and refuses missing raft docs or empty pre-stop",
		function()
			local info, err = salvageplan.parseStopCommit(
				"R0050",
				"tracker: stop R0050 multi raise (c0011 raised to normal, c0013 raised to risky)",
				raftDoc("R0050", "c0010, c0011, c0012, c0013, c0014"),
				raftDoc("R0050", ""),
				{
					{
						id = "c0010",
						beforeDoc = issueDoc("c0010", "R0050", "ready", "easy", ""),
						afterDoc = issueDoc("c0010", "", "ready", "easy", ""),
					},
					{
						id = "c0011",
						beforeDoc = issueDoc("c0011", "R0050", "ready", "easy", ""),
						afterDoc = issueDoc("c0011", "", "draft", "normal", ""),
					},
					{
						id = "c0012",
						beforeDoc = issueDoc("c0012", "R0050", "ready", "normal", "c0013, c0011"),
						afterDoc = issueDoc("c0012", "", "ready", "normal", "c0013, c0011"),
					},
					{
						id = "c0013",
						beforeDoc = issueDoc("c0013", "R0050", "ready", "normal", ""),
						afterDoc = issueDoc("c0013", "", "draft", "risky", ""),
					},
					{
						id = "c0014",
						beforeDoc = issueDoc("c0014", "R0050", "ready", "normal", "c0010"),
						afterDoc = issueDoc("c0014", "", "ready", "normal", "c0010"),
					},
				}
			)
			assert(info and err == nil, err or "expected valid multi-raise stop")
			t.expect(info.raised).toEqual({ c0011 = "normal", c0013 = "risky" })
			t.expect(info.unraised).toEqual({ "c0010", "c0012", "c0014" })

			-- lowest-id raised ticket reachable wins deterministically
			t.expect(salvageplan.dependsOnRaised("c0012", info.raised, info.deps)).toBe("c0011")
			t.expect(salvageplan.classify("c0014", info).eligible).toBe(true)

			-- missing before/after docs refused
			local missingDoc, missingErr = salvageplan.parseStopCommit(
				"R0050",
				"tracker: stop R0050 title",
				nil,
				raftDoc("R0050", ""),
				{}
			)
			t.expect(missingDoc).toBe(nil)
			t.expect(missingErr ~= nil).toBe(true)

			-- empty pre-stop issues refused
			local emptyPre, emptyPreErr = salvageplan.parseStopCommit(
				"R0050",
				"tracker: stop R0050 title",
				raftDoc("R0050", ""),
				raftDoc("R0050", ""),
				{}
			)
			t.expect(emptyPre).toBe(nil)
			t.expect(emptyPreErr ~= nil).toBe(true)
		end
	)

	it(
		"plan skips finished prefix before salvaging later eligible layers and refuses missing source commit",
		function()
			local info, err = salvageplan.parseStopCommit(
				"R0050",
				"tracker: stop R0050 title (c0011 raised to risky)",
				raftDoc("R0050", "c0010, c0011, c0012"),
				raftDoc("R0050", ""),
				{
					{
						id = "c0010",
						beforeDoc = issueDoc("c0010", "R0050", "ready", "normal", ""),
						afterDoc = issueDoc("c0010", "", "ready", "normal", ""),
					},
					{
						id = "c0011",
						beforeDoc = issueDoc("c0011", "R0050", "ready", "normal", ""),
						afterDoc = issueDoc("c0011", "", "draft", "risky", ""),
					},
					{
						id = "c0012",
						beforeDoc = issueDoc("c0012", "R0050", "ready", "normal", ""),
						afterDoc = issueDoc("c0012", "", "ready", "normal", ""),
					},
				}
			)
			assert(info and err == nil, err or "expected valid stop")

			local p = salvageplan.plan("R0051", info, {
				{
					id = "c0010",
					position = 1,
					branch = "R0051/1/c0010",
					finished = true,
					hasWork = false,
					fromBranch = "R0050/1/c0010",
					fromFinishSha = "aaa1111",
				},
				{
					id = "c0012",
					position = 2,
					branch = "R0051/2/c0012",
					finished = false,
					hasWork = false,
					fromBranch = "R0050/3/c0012",
					fromFinishSha = "ccc3333",
				},
			})
			t.expect(p.refusal).toBe(nil)
			t.expect(p.salvageCount).toBe(1)
			t.expect(p.allFinished).toBe(false)
			t.expect(p.steps[1].action).toBe("skip-finished")
			t.expect(p.steps[2].action).toBe("salvage")

			-- missing fromFinishSha for eligible member is refused
			local noSha = salvageplan.plan("R0051", info, {
				{
					id = "c0010",
					position = 1,
					branch = "R0051/1/c0010",
					finished = false,
					hasWork = false,
				},
			})
			t.expect(noSha.refusal ~= nil).toBe(true)
		end
	)

	it(
		"isExcludedPath enforces rules across multiple roots and keeps own approval/guesses/new-raft paths",
		function()
			local roots = { ".trackers/pickman", ".trackers/z-nile" }
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/z-nile/rafts/active/R0050/R0050.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(true)
			t.expect(
				salvageplan.isExcludedPath(".trackers/z-nile/rafts/R0050/spend.md", "R0050", "c0010", roots)
			)
				.toBe(true)
			t.expect(
				salvageplan.isExcludedPath(".trackers/z-nile/issues/c0010/check.sh", "R0050", "c0010", roots)
			)
				.toBe(true)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/z-nile/issues/c0010/acceptance/a.spec.luau",
					"R0050",
					"c0010",
					roots
				)
			).toBe(true)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/z-nile/issues/active/c0011/guesses.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(true)
			-- kept: own guesses, approval, new raft docs, source files
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/z-nile/issues/active/c0010/guesses.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(false)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/z-nile/issues/active/c0010/approval.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(false)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/z-nile/rafts/active/R0051/R0051.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(false)
		end
	)
end)
