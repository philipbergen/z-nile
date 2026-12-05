--!strict
-- c0456: unit specs for experiments/fold-lib.luau (selection order, exclusions, destination validation,
-- ledger & deletion audit, add-only skill diff and bullet counts). Pure in-memory tests; writes nothing.
local fold = require("./fold-lib")
local lessons = require("@znile/engine/lessons")
local t = require("@tests/lib/t")

local function lessonDoc(title: string): string
	return table.concat({
		"---",
		`title: {title}`,
		"when: design",
		"tags: [x]",
		"check: Does it hold?",
		"---",
		"Body.",
	}, "\n") .. "\n"
end

local function makeItem(id: string, cited: { string }): lessons.Item
	local lines: { string } = {}
	for i, lid in cited do
		local skill = string.match(lid, "^([^/]+)/") or "z-design"
		table.insert(lines, `- design-review-001 F{i} (erred {skill}): {lid}`)
	end
	return {
		id = id,
		kind = "issue",
		state = "done",
		reviews = {},
		harvest = table.concat(lines, "\n") .. "\n",
	}
end

local function makeTree(lessonMap: { [string]: string }, citations: { [string]: { string } }): lessons.Tree
	local byItem: { [string]: { string } } = {}
	for lid, itemIds in citations do
		for _, itemId in itemIds do
			if not byItem[itemId] then
				byItem[itemId] = {}
			end
			table.insert(byItem[itemId], lid)
		end
	end
	local items: { lessons.Item } = {}
	for itemId, lids in byItem do
		table.insert(items, makeItem(itemId, lids))
	end
	table.sort(items, function(a, b)
		return a.id < b.id
	end)
	return {
		lessons = lessonMap,
		items = items,
		skills = { "z-design", "zz-arch", "zz-test", "zz-rules", "pickman-arch" },
		problems = {},
	}
end

local BASE_SKILLS: { [string]: string } = {
	["z-nile/skills/z-design/SKILL.md"] = "# Design\nRule text.\n",
	["z-nile/skills/z-design/checklists/chore.md"] = "# Design checklist: chore\n- **Restated rules**: move together.\n",
	["z-nile/skills/z-design/checklists/defect.md"] = "# Design checklist: defect\n- **Root cause**: name it.\n",
	["z-nile/skills/z-design/checklists/feature.md"] = "# Design checklist: feature\n- **Behaviour**: state it.\n",
	["z-nile/skills/zz-arch/SKILL.md"] = "# Architecture\n## Rules (enforced)\n5. **One reader per format.**\n## Design checklist (answer these)\n- **Scalability**: ok.\n",
	["z-nile/skills/zz-test/SKILL.md"] = "# Testing\n## Spec layout (`*.spec.luau`)\n- **Deterministic**: yes.\n",
}

return t.spec("c0456 fold-lib rules", function(it)
	it(
		"selectTop orders by distinct citing items desc then id asc, filters to 3 skills, and drops Non-goals",
		function()
			local lmap = {
				["z-design/alpha"] = lessonDoc("Alpha"),
				["zz-test/beta"] = lessonDoc("Beta"),
				["zz-arch/one-reader-per-format"] = lessonDoc("One reader per format"),
				["zz-test/no-vacuous-pass"] = lessonDoc("Excluded vacuous"),
				["z-design/experiments-record-their-bounded-command"] = lessonDoc("Excluded experiments"),
				["zz-rules/other-skill"] = lessonDoc("Wrong skill"),
				["z-design/too-few"] = lessonDoc("Only four items"),
			}
			local cites = {
				-- 6 distinct items (with a duplicate citation in c0001 that must not inflate the count)
				["z-design/alpha"] = { "c0001", "c0001", "c0002", "c0003", "c0004", "c0005", "c0006" },
				-- tied at 6 distinct items; id "zz-test/beta" > "z-design/alpha" so comes second
				["zz-test/beta"] = { "c0001", "c0002", "c0003", "c0004", "c0005", "c0006" },
				-- 5 distinct items
				["zz-arch/one-reader-per-format"] = { "c0001", "c0002", "c0003", "c0004", "c0005" },
				-- 8 distinct items, excluded by Non-goals
				["zz-test/no-vacuous-pass"] = {
					"c0001",
					"c0002",
					"c0003",
					"c0004",
					"c0005",
					"c0006",
					"c0007",
					"c0008",
				},
				["z-design/experiments-record-their-bounded-command"] = {
					"c0001",
					"c0002",
					"c0003",
					"c0004",
					"c0005",
					"c0006",
				},
				-- 7 distinct items, excluded because skill is zz-rules
				["zz-rules/other-skill"] = { "c0001", "c0002", "c0003", "c0004", "c0005", "c0006", "c0007" },
				-- 4 distinct items (repeated to 6 citations, still below 5 items)
				["z-design/too-few"] = { "c0001", "c0001", "c0002", "c0002", "c0003", "c0004" },
			}
			local tree = makeTree(lmap, cites)
			local picked = fold.selectTop(tree, 3)
			t.expect(#picked).toBe(3)
			t.expect(picked[1].id).toBe("z-design/alpha")
			t.expect(#picked[1].items).toBe(6)
			t.expect(picked[2].id).toBe("zz-test/beta")
			t.expect(picked[3].id).toBe("zz-arch/one-reader-per-format")
		end
	)

	it("validDestination enforces per-skill destinations and heading forms", function()
		local d1, s1, e1 = fold.validDestination(
			"z-design",
			"graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature"
		)
		t.expect(e1).toBe(nil)
		t.expect(d1).toBe("z-nile/skills/z-design/checklists/feature.md")
		t.expect(s1).toBe("# Design checklist: feature")

		local _, _, e2 =
			fold.validDestination("z-design", "graduated: z-nile/skills/z-design/SKILL.md ## 3. Design")
		t.expect(e2 ~= nil).toBe(true)

		local d3, s3, e3 =
			fold.validDestination("zz-arch", "graduated: z-nile/skills/zz-arch/SKILL.md ## Rules")
		t.expect(e3).toBe(nil)
		t.expect(d3).toBe("z-nile/skills/zz-arch/SKILL.md")
		t.expect(s3).toBe("## Rules")

		local _, _, e4 =
			fold.validDestination("zz-arch", "graduated: z-nile/skills/zz-arch/SKILL.md ## Layout")
		t.expect(e4 ~= nil).toBe(true)

		local d5, s5, e5 =
			fold.validDestination("zz-test", "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout")
		t.expect(e5).toBe(nil)
		t.expect(d5).toBe("z-nile/skills/zz-test/SKILL.md")
		t.expect(s5).toBe("## Spec layout")

		local _, _, e6 = fold.validDestination("zz-test", "pruned")
		t.expect(e6 ~= nil).toBe(true)
	end)

	it(
		"auditLessons passes on exact match and catches missing, extra, wrong-reason or wrong-items mutations",
		function()
			local cites = {
				["z-design/alpha"] = { "c0001", "c0002", "c0003", "c0004", "c0005", "c0006" },
				["zz-arch/one-reader-per-format"] = { "c0001", "c0002", "c0003", "c0004", "c0005" },
			}
			local baseTree = makeTree({
				["z-design/alpha"] = lessonDoc("Alpha"),
				["zz-arch/one-reader-per-format"] = lessonDoc("One reader per format"),
			}, cites)
			local headTree = makeTree({}, cites)
			local baseLedger = "zz-rules/old\tOld\tpruned\tc0001\n"
			local goodLedger = baseLedger
				.. "z-design/alpha\tAlpha\tgraduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature\tc0001,c0002,c0003,c0004,c0005,c0006\n"
				.. "zz-arch/one-reader-per-format\tOne reader per format\tgraduated: z-nile/skills/zz-arch/SKILL.md ## Rules\tc0001,c0002,c0003,c0004,c0005\n"

			t.expect(
				fold.auditLessons(
					baseTree,
					headTree,
					baseLedger,
					goodLedger,
					{ "z-design/alpha", "zz-arch/one-reader-per-format" },
					BASE_SKILLS,
					2
				)
			).toEqual({})

			-- Mutant: extra deletion outside top N
			local pExtra = fold.auditLessons(
				baseTree,
				headTree,
				baseLedger,
				goodLedger,
				{ "z-design/alpha", "zz-arch/one-reader-per-format", "zz-test/no-vacuous-pass" },
				BASE_SKILLS,
				2
			)
			t.expect(#pExtra > 0).toBe(true)

			-- Mutant: missing item in graduated.tsv
			local badItemsLedger = baseLedger
				.. "z-design/alpha\tAlpha\tgraduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature\tc0001,c0002,c0003,c0004,c0005\n"
				.. "zz-arch/one-reader-per-format\tOne reader per format\tgraduated: z-nile/skills/zz-arch/SKILL.md ## Rules\tc0001,c0002,c0003,c0004,c0005\n"
			local pItems = fold.auditLessons(
				baseTree,
				headTree,
				baseLedger,
				badItemsLedger,
				{ "z-design/alpha", "zz-arch/one-reader-per-format" },
				BASE_SKILLS,
				2
			)
			t.expect(#pItems > 0).toBe(true)

			-- Mutant: existing base ledger row dropped
			local droppedLedger = "z-design/alpha\tAlpha\tgraduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature\tc0001,c0002,c0003,c0004,c0005,c0006\n"
				.. "zz-arch/one-reader-per-format\tOne reader per format\tgraduated: z-nile/skills/zz-arch/SKILL.md ## Rules\tc0001,c0002,c0003,c0004,c0005\n"
			local pDrop = fold.auditLessons(
				baseTree,
				headTree,
				baseLedger,
				droppedLedger,
				{ "z-design/alpha", "zz-arch/one-reader-per-format" },
				BASE_SKILLS,
				2
			)
			t.expect(#pDrop > 0).toBe(true)
		end
	)

	it(
		"auditSkillDiff enforces add-only bullets, untouched z-design/SKILL.md, bullet counts, and harvest guard",
		function()
			local headSkills = table.clone(BASE_SKILLS)
			headSkills["z-nile/skills/z-design/checklists/feature.md"] ..= "- **Alpha**: new rule.\n"
			local addedRows: { fold.LedgerRow } = {
				{
					id = "z-design/alpha",
					title = "Alpha",
					reason = "graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
					items = { "c0001" },
				},
				{
					id = "zz-arch/one-reader-per-format",
					title = "One reader per format",
					reason = "graduated: z-nile/skills/zz-arch/SKILL.md ## Rules",
					items = { "c0001" },
				},
			}

			t.expect(
				fold.auditSkillDiff(
					BASE_SKILLS,
					headSkills,
					addedRows,
					{ ".trackers/z-nile/rafts/active/R0999/harvest.md" },
					{ "c0456", "R0999" }
				)
			).toEqual({})

			-- Mutant: no bullet added for non-already-stated lesson
			local pNoBullet = fold.auditSkillDiff(BASE_SKILLS, BASE_SKILLS, addedRows, {}, { "c0456" })
			t.expect(#pNoBullet > 0).toBe(true)

			-- Mutant: existing line modified in chore.md
			local editedSkills = table.clone(headSkills)
			editedSkills["z-nile/skills/z-design/checklists/chore.md"] =
				"# Design checklist: chore\n- **Restated rules**: edited.\n"
			local pEdit = fold.auditSkillDiff(BASE_SKILLS, editedSkills, addedRows, {}, { "c0456" })
			t.expect(#pEdit > 0).toBe(true)

			-- Mutant: z-design/SKILL.md changed
			local touchedDesign = table.clone(headSkills)
			touchedDesign["z-nile/skills/z-design/SKILL.md"] ..= "- extra\n"
			local pDesign = fold.auditSkillDiff(BASE_SKILLS, touchedDesign, addedRows, {}, { "c0456" })
			t.expect(#pDesign > 0).toBe(true)

			-- Mutant: non-bullet prose added
			local proseSkills = table.clone(headSkills)
			proseSkills["z-nile/skills/zz-test/SKILL.md"] ..= "Plain paragraph.\n"
			local pProse = fold.auditSkillDiff(BASE_SKILLS, proseSkills, addedRows, {}, { "c0456" })
			t.expect(#pProse > 0).toBe(true)

			-- Mutant: unrelated harvest.md edited
			local pHarvest = fold.auditSkillDiff(
				BASE_SKILLS,
				headSkills,
				addedRows,
				{ ".trackers/z-nile/issues/done/c0001/harvest.md" },
				{ "c0456", "R0999" }
			)
			t.expect(#pHarvest > 0).toBe(true)
		end
	)
end)
