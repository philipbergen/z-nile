--!strict
-- f0472 AC1: pure salvage planning (stop-commit parsing, raised-dependency closure, layer ordering, path exclusion,
-- and empty-start detection).
local salvageplan = require("@znile/engine/salvageplan")
local t = require("@tests/lib/t")

local function raftDoc(id: string, issues: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		"title: three tickets",
		"slug: three-tickets",
		`issues: [{issues}]`,
		"design: ready",
		"status: active-quiet-otter-silver",
		"---",
		"",
		`# {id}: three tickets`,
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

local function standardStop(): salvageplan.StopInfo
	local info, err = salvageplan.parseStopCommit(
		"R0050",
		"tracker: stop R0050 three (with parens) (c0011 raised to risky)",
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
				beforeDoc = issueDoc("c0011", "R0050", "ready", "normal", ""),
				afterDoc = issueDoc("c0011", "", "draft", "risky", ""),
			},
			{
				id = "c0012",
				beforeDoc = issueDoc("c0012", "R0050", "ready", "normal", "c0011"),
				afterDoc = issueDoc("c0012", "", "ready", "normal", "c0011"),
			},
			{
				id = "c0013",
				beforeDoc = issueDoc("c0013", "R0050", "ready", "normal", "c0012"),
				afterDoc = issueDoc("c0013", "", "ready", "normal", "c0012"),
			},
			{
				id = "c0014",
				beforeDoc = issueDoc("c0014", "R0050", "ready", "normal", "c0010"),
				afterDoc = issueDoc("c0014", "", "ready", "normal", "c0010"),
			},
		}
	)
	assert(info and err == nil, err or "expected valid stop info")
	return info
end

return t.spec("f0472 salvageplan", function(it)
	it(
		"parseStopCommit identifies raised and unraised members and refuses plain or non-stop commits",
		function()
			local info = standardStop()
			t.expect(info.raftId).toBe("R0050")
			t.expect(info.members).toEqual({ "c0010", "c0011", "c0012", "c0013", "c0014" })
			t.expect(info.raised).toEqual({ c0011 = "risky" })
			t.expect(info.unraised).toEqual({ "c0010", "c0012", "c0013", "c0014" })

			-- plain stop (issues not emptied) is refused even if a member doc is draft
			local plain, plainErr = salvageplan.parseStopCommit(
				"R0050",
				"tracker: stop R0050 three tickets",
				raftDoc("R0050", "c0010, c0011"),
				raftDoc("R0050", "c0010, c0011"),
				{
					{
						id = "c0010",
						beforeDoc = issueDoc("c0010", "R0050", "ready", "normal", ""),
						afterDoc = issueDoc("c0010", "R0050", "ready", "normal", ""),
					},
					{
						id = "c0011",
						beforeDoc = issueDoc("c0011", "R0050", "ready", "normal", ""),
						afterDoc = issueDoc("c0011", "R0050", "draft", "risky", ""),
					},
				}
			)
			t.expect(plain).toBe(nil)
			t.expect(string.find(plainErr or "", "emptied", 1, true) ~= nil).toBe(true)

			-- emptied raft with zero tickets reset to draft is refused
			local noDraft, noDraftErr = salvageplan.parseStopCommit(
				"R0050",
				"tracker: stop R0050 three tickets",
				raftDoc("R0050", "c0010"),
				raftDoc("R0050", ""),
				{
					{
						id = "c0010",
						beforeDoc = issueDoc("c0010", "R0050", "ready", "normal", ""),
						afterDoc = issueDoc("c0010", "", "ready", "normal", ""),
					},
				}
			)
			t.expect(noDraft).toBe(nil)
			t.expect(string.find(noDraftErr or "", "draft", 1, true) ~= nil).toBe(true)

			-- non-stop commit (ready) is refused
			local notStop, notStopErr = salvageplan.parseStopCommit(
				"R0050",
				"tracker: ready R0050 three tickets",
				raftDoc("R0050", "c0010"),
				raftDoc("R0050", ""),
				{}
			)
			t.expect(notStop).toBe(nil)
			t.expect(string.find(notStopErr or "", "not stopped", 1, true) ~= nil).toBe(true)
		end
	)

	it("classify and dependsOnRaised exclude direct, transitive, and cyclic raised dependencies", function()
		local info = standardStop()
		-- independent unraised sibling: eligible
		t.expect(salvageplan.classify("c0010", info).eligible).toBe(true)
		-- sibling depending only on another unraised sibling: eligible
		t.expect(salvageplan.classify("c0014", info).eligible).toBe(true)
		-- raised ticket itself: excluded
		local raised = salvageplan.classify("c0011", info)
		t.expect(raised.eligible).toBe(false)
		t.expect(string.find(raised.reason or "", "raised", 1, true) ~= nil).toBe(true)
		-- direct dependent on raised ticket: excluded
		local direct = salvageplan.classify("c0012", info)
		t.expect(direct.eligible).toBe(false)
		t.expect(string.find(direct.reason or "", "c0011", 1, true) ~= nil).toBe(true)
		-- transitive dependent on raised ticket (c0013 -> c0012 -> c0011): excluded
		local transitive = salvageplan.classify("c0013", info)
		t.expect(transitive.eligible).toBe(false)
		t.expect(string.find(transitive.reason or "", "c0011", 1, true) ~= nil).toBe(true)
		-- non-member of R0050: excluded
		local foreign = salvageplan.classify("c0099", info)
		t.expect(foreign.eligible).toBe(false)
		t.expect(string.find(foreign.reason or "", "R0050", 1, true) ~= nil).toBe(true)
		-- extraDeps (added in current doc) are honored too
		local extra = salvageplan.classify("c0010", info, { c0010 = { "c0011" } })
		t.expect(extra.eligible).toBe(false)
		t.expect(string.find(extra.reason or "", "c0011", 1, true) ~= nil).toBe(true)
		-- dependency cycle terminates safely without infinite recursion
		local cyc = salvageplan.dependsOnRaised("c0020", { c0011 = "risky" }, {
			c0020 = { "c0021" },
			c0021 = { "c0020" },
		})
		t.expect(cyc).toBe(nil)
	end)

	it(
		"plan orders contiguous salvageable layers, skips finished ones, and refuses blocked stacks",
		function()
			local info = standardStop()
			-- two eligible siblings -> salvage both
			local p1 = salvageplan.plan("R0051", info, {
				{
					id = "c0010",
					position = 1,
					branch = "R0051/1/c0010",
					finished = false,
					hasWork = false,
					fromBranch = "R0050/1/c0010",
					fromFinishSha = "aaa1111",
				},
				{
					id = "c0014",
					position = 2,
					branch = "R0051/2/c0014",
					finished = false,
					hasWork = false,
					fromBranch = "R0050/5/c0014",
					fromFinishSha = "eee5555",
				},
			})
			t.expect(p1.refusal).toBe(nil)
			t.expect(p1.salvageCount).toBe(2)
			t.expect(p1.allFinished).toBe(false)
			t.expect(p1.steps[1].action).toBe("salvage")
			t.expect(p1.steps[2].action).toBe("salvage")

			-- all eligible already finished -> allFinished = true, no refusal
			local pDone = salvageplan.plan("R0051", info, {
				{
					id = "c0010",
					position = 1,
					branch = "R0051/1/c0010",
					finished = true,
					hasWork = false,
					fromBranch = "R0050/1/c0010",
					fromFinishSha = "aaa1111",
				},
			})
			t.expect(pDone.refusal).toBe(nil)
			t.expect(pDone.salvageCount).toBe(0)
			t.expect(pDone.allFinished).toBe(true)

			-- only dependent-on-raised target -> refused naming raised ticket
			local pNone = salvageplan.plan("R0051", info, {
				{
					id = "c0012",
					position = 1,
					branch = "R0051/1/c0012",
					finished = false,
					hasWork = false,
					fromBranch = "R0050/3/c0012",
					fromFinishSha = "ccc3333",
				},
			})
			t.expect(pNone.refusal ~= nil).toBe(true)
			t.expect(string.find(pNone.refusal or "", "c0011", 1, true) ~= nil).toBe(true)

			-- unfinished non-salvageable layer 1 before eligible layer 2 -> refused naming both
			local pBlock = salvageplan.plan("R0051", info, {
				{
					id = "c0099",
					position = 1,
					branch = "R0051/1/c0099",
					finished = false,
					hasWork = false,
				},
				{
					id = "c0010",
					position = 2,
					branch = "R0051/2/c0010",
					finished = false,
					hasWork = false,
					fromBranch = "R0050/1/c0010",
					fromFinishSha = "aaa1111",
				},
			})
			t.expect(pBlock.refusal ~= nil).toBe(true)
			t.expect(string.find(pBlock.refusal or "", "c0099", 1, true) ~= nil).toBe(true)
			t.expect(string.find(pBlock.refusal or "", "c0010", 1, true) ~= nil).toBe(true)

			-- unfinished layer with real worker commits -> refused
			local pWork = salvageplan.plan("R0051", info, {
				{
					id = "c0010",
					position = 1,
					branch = "R0051/1/c0010",
					finished = false,
					hasWork = true,
					fromBranch = "R0050/1/c0010",
					fromFinishSha = "aaa1111",
				},
			})
			t.expect(pWork.refusal ~= nil).toBe(true)
			t.expect(string.find(pWork.refusal or "", "R0051/1/c0010", 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"isExcludedPath filters old raft, sibling issues, and sequestered files while keeping code and own doc",
		function()
			local roots = { ".trackers/pickman", ".trackers/z-nile" }
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/pickman/rafts/active/R0050/spend.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(true)
			t.expect(
				salvageplan.isExcludedPath(".trackers/pickman/rafts/R0050/check.sh", "R0050", "c0010", roots)
			)
				.toBe(true)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/pickman/issues/active/c0011/c0011.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(true)
			t.expect(
				salvageplan.isExcludedPath(".trackers/pickman/issues/c0011/c0011.md", "R0050", "c0010", roots)
			)
				.toBe(true)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/pickman/issues/active/c0010/check.sh",
					"R0050",
					"c0010",
					roots
				)
			).toBe(true)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/pickman/issues/active/c0010/acceptance/a.spec.luau",
					"R0050",
					"c0010",
					roots
				)
			).toBe(true)
			-- kept: implementation, tests, own issue doc, own spend.d
			t.expect(salvageplan.isExcludedPath("pickman/src/c0010.luau", "R0050", "c0010", roots))
				.toBe(false)
			t.expect(
				salvageplan.isExcludedPath("pickman/tests/unit/c0010.spec.luau", "R0050", "c0010", roots)
			)
				.toBe(false)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/pickman/issues/active/c0010/c0010.md",
					"R0050",
					"c0010",
					roots
				)
			).toBe(false)
			t.expect(
				salvageplan.isExcludedPath(
					".trackers/pickman/issues/active/c0010/spend.d/host.tsv",
					"R0050",
					"c0010",
					roots
				)
			).toBe(false)
		end
	)

	it(
		"isEmptyStartOnly accepts a single empty tracker: start commit and rejects commits with file changes",
		function()
			t.expect(salvageplan.isEmptyStartOnly(1, "tracker: start R0051 two tickets", {}, "R0051"))
				.toBe(true)
			t.expect(
				salvageplan.isEmptyStartOnly(
					1,
					"tracker: start R0051 two tickets",
					{ "pickman/src/a.luau" },
					"R0051"
				)
			).toBe(false)
			t.expect(salvageplan.isEmptyStartOnly(2, "tracker: start R0051 two tickets", {}, "R0051"))
				.toBe(false)
			t.expect(salvageplan.isEmptyStartOnly(1, "c0010: wip", {}, "R0051")).toBe(false)
			t.expect(salvageplan.isEmptyStartOnly(1, "tracker: start R0050 other", {}, "R0051")).toBe(false)
		end
	)
end)
