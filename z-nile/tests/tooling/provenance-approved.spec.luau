--!strict
-- c0283 unit tests: pure `provenance.approved`, `provenance.approvedPublishProblem`, and `layergit.isPostFinishPath`.
local contract = require("@znile/engine/contract")
local layergit = require("@znile/engine/layergit")
local provenance = require("@znile/engine/provenance")
local t = require("@tests/lib/t")
local trace = require("@znile/engine/trace")

local HASH = string.rep("ab", 32)
local OTHER = string.rep("cd", 32)
local NOW = "2026-11-14 09:30"

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

local function makeApproval(rows: { { when: string?, who: string, hash: string } }): string
	local parsed: { contract.Row } = {}
	for i, r in rows do
		table.insert(parsed, {
			when = r.when or `2026-11-1{i}T09:00:00Z`,
			who = r.who,
			hash = r.hash,
			parts = { design = HASH, ["check.sh"] = HASH },
		})
	end
	return contract.render(parsed)
end

local function makeProvenance(
	id: string,
	rows: { { when: string?, event: string, actor: string, detail: string } }
): string
	local out = { `# Provenance: {id}`, "", "| when | event | actor | detail |", "|---|---|---|---|" }
	for i, r in rows do
		table.insert(out, `| {r.when or `2026-11-1{i} 09:00`} | {r.event} | {r.actor} | {r.detail} |`)
	end
	return table.concat(out, "\n") .. "\n"
end

return t.spec("provenance.approved, approvedPublishProblem, and post-finish path", function(it)
	it("provenance.approved creates a new record and appends keeping earlier rows verbatim", function()
		local first, err = provenance.approved(nil, "c0010", "Ann Lee", HASH, NOW)
		t.expect(err).toBe(nil)
		t.expect(first).toBe(
			`# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| {NOW} | approved | human:Ann Lee | design={string.sub(
				HASH,
				1,
				12
			)} |\n`
		)

		local ranked = makeProvenance("c0010", {
			{ when = "2026-11-10 08:00", event = "ranked", actor = "human:Cy", detail = "rank=1" },
		})
		local second, err2 =
			provenance.approved(ranked, "c0010", "Ann Lee (walkthrough 20261114T090000Z-abcd)", OTHER, NOW)
		t.expect(err2).toBe(nil)
		t.expect(has(second, "| 2026-11-10 08:00 | ranked | human:Cy | rank=1 |")).toBe(true)
		t.expect(
			has(
				second,
				`| {NOW} | approved | human:Ann Lee (walkthrough 20261114T090000Z-abcd) | design={string.sub(
					OTHER,
					1,
					12
				)} |`
			)
		).toBe(true)
	end)

	it("provenance.approved refuses bad hashes, bad who values, and unparseable records", function()
		for _, badHash in { "", string.rep("ab", 31), string.rep("ab", 33), string.rep("zz", 32) } do
			local res, err = provenance.approved(nil, "c0010", "Ann", badHash, NOW)
			t.expect(res).toBe(nil)
			t.expect(has(err, "sha256")).toBe(true)
		end
		for _, badWho in
			{ "", " Ann", "Ann|Bob", "Ann\nBob", "Ann\rBob", "Ann (from git)", "Ann (from git, first add)" }
		do
			local res, err = provenance.approved(nil, "c0010", badWho, HASH, NOW)
			t.expect(res).toBe(nil)
			t.expect(err ~= nil).toBe(true)
		end
		local badRec, errRec = provenance.approved("# broken\n", "c0010", "Ann", HASH, NOW)
		t.expect(badRec).toBe(nil)
		t.expect(errRec ~= nil).toBe(true)
	end)

	it("provenance.approvedPublishProblem validates the matching pair and refuses mismatches", function()
		local app1 = makeApproval({ { who = "Ann Lee", hash = HASH } })
		local prov1 = makeProvenance("c0010", {
			{ event = "approved", actor = "human:Ann Lee", detail = `design={string.sub(HASH, 1, 12)}` },
		})
		t.expect(provenance.approvedPublishProblem(nil, prov1, "c0010", nil, app1)).toBe(nil)

		-- appending a second pair onto existing provenance + approval succeeds
		local app2 = makeApproval({ { who = "Ann Lee", hash = HASH }, { who = "Bob", hash = OTHER } })
		local prov2 = makeProvenance("c0010", {
			{ event = "approved", actor = "human:Ann Lee", detail = `design={string.sub(HASH, 1, 12)}` },
			{ event = "approved", actor = "human:Bob", detail = `design={string.sub(OTHER, 1, 12)}` },
		})
		t.expect(provenance.approvedPublishProblem(prov1, prov2, "c0010", app1, app2)).toBe(nil)

		-- replacing an unreadable approval.md with 1 row succeeds
		t.expect(provenance.approvedPublishProblem(
			prov1,
			prov2,
			"c0010",
			"not an approval\n",
			makeApproval({
				{ who = "Bob", hash = OTHER },
			})
		)).toBe(nil)

		-- replacing an unreadable approval.md with 2 rows fails
		t.expect(
			has(
				provenance.approvedPublishProblem(prov1, prov2, "c0010", "not an approval\n", app2),
				"exactly one"
			)
		).toBe(true)

		-- unparseable new approval.md refuses
		t.expect(provenance.approvedPublishProblem(nil, prov1, "c0010", nil, "bad\n") ~= nil).toBe(true)

		-- 0 or 2 new provenance rows refuse
		t.expect(has(provenance.approvedPublishProblem(prov1, prov1, "c0010", app1, app2), "no row"))
			.toBe(true)
		t.expect(has(provenance.approvedPublishProblem(nil, prov2, "c0010", nil, app1), "exactly one"))
			.toBe(true)

		-- 0 or 2 new approval rows refuse
		t.expect(has(provenance.approvedPublishProblem(prov1, prov2, "c0010", app1, app1), "exactly one"))
			.toBe(true)
		local app3 = makeApproval({
			{ who = "Ann Lee", hash = HASH },
			{ who = "Bob", hash = OTHER },
			{ who = "Cy", hash = HASH },
		})
		t.expect(has(provenance.approvedPublishProblem(prov1, prov2, "c0010", app1, app3), "exactly one"))
			.toBe(true)

		-- rewritten old approval row refuses
		local appRewritten = makeApproval({ { who = "Eve", hash = HASH }, { who = "Bob", hash = OTHER } })
		t.expect(
			has(
				provenance.approvedPublishProblem(prov1, prov2, "c0010", app1, appRewritten),
				"differs from origin/main"
			)
		).toBe(true)

		-- mismatched human, agent actor, wrong hash, wrong prefix length, wrong event
		local wrongHuman = makeProvenance("c0010", {
			{ event = "approved", actor = "human:Eve", detail = `design={string.sub(HASH, 1, 12)}` },
		})
		t.expect(has(provenance.approvedPublishProblem(nil, wrongHuman, "c0010", nil, app1), "human"))
			.toBe(true)

		local agentActor = makeProvenance("c0010", {
			{
				event = "approved",
				actor = "agent:x effort high",
				detail = `design={string.sub(HASH, 1, 12)}`,
			},
		})
		t.expect(has(provenance.approvedPublishProblem(nil, agentActor, "c0010", nil, app1), "human"))
			.toBe(true)

		local wrongHash = makeProvenance("c0010", {
			{ event = "approved", actor = "human:Ann Lee", detail = `design={string.sub(OTHER, 1, 12)}` },
		})
		t.expect(has(provenance.approvedPublishProblem(nil, wrongHash, "c0010", nil, app1), "design="))
			.toBe(true)

		local wrongLen = makeProvenance("c0010", {
			{ event = "approved", actor = "human:Ann Lee", detail = `design={string.sub(HASH, 1, 13)}` },
		})
		t.expect(has(provenance.approvedPublishProblem(nil, wrongLen, "c0010", nil, app1), "design="))
			.toBe(true)

		local wrongEvent = makeProvenance("c0010", {
			{ event = "ranked", actor = "human:Ann Lee", detail = `design={string.sub(HASH, 1, 12)}` },
		})
		t.expect(provenance.approvedPublishProblem(nil, wrongEvent, "c0010", nil, app1) ~= nil).toBe(true)
	end)

	it("layergit.isPostFinishPath accepts issue provenance.md and rejects non-issue provenance.md", function()
		t.expect(layergit.isPostFinishPath(".trackers/z-nile/issues/active/c0283/provenance.md", "R0251"))
			.toBe(true)
		t.expect(layergit.isPostFinishPath(".trackers/pickman/issues/c0010/provenance.md", "R0251"))
			.toBe(true)
		t.expect(layergit.isPostFinishPath(".trackers/z-nile/rafts/active/R0251/provenance.md", "R0251"))
			.toBe(false)
		t.expect(layergit.isPostFinishPath(".trackers/z-nile/issues/active/c0283/extra.md", "R0251"))
			.toBe(false)
	end)

	it("trace.staleReason allows approval.md and provenance.md after trace.md on the top layer", function()
		local issues: { trace.IssueDoc } = {
			{
				id = "c0010",
				docPath = ".trackers/z-nile/issues/active/c0010/c0010.md",
				checkPath = ".trackers/z-nile/issues/active/c0010/check.sh",
				dirPath = ".trackers/z-nile/issues/active/c0010",
				home = "z-nile",
				capturedText = "",
				docText = "",
			},
		}
		local raftDir = ".trackers/z-nile/rafts/active/R0010"
		local layers: { trace.LayerHistory } = {
			{
				name = "R0010/1/c0010",
				issue = "c0010",
				title = "alpha",
				base = "main0",
				tip = "app1",
				stackedOnBelow = true,
				commits = {
					{
						sha = "fin1",
						parent = "main0",
						subject = "c0010: alpha",
						files = { "z-nile/engine/provenance.luau" },
					},
					{
						sha = "rev1",
						parent = "fin1",
						subject = "R0010: final-review-001",
						files = { `{raftDir}/trace.md`, `{raftDir}/final-review-001.md` },
					},
					{
						sha = "app1",
						parent = "rev1",
						subject = "tracker: approve c0010",
						files = {
							".trackers/z-nile/issues/active/c0010/approval.md",
							".trackers/z-nile/issues/active/c0010/provenance.md",
						},
					},
				},
			},
		}
		t.expect((trace.staleReason("R0010", raftDir, issues, layers, "fin1"))).toBe(nil)
	end)
end)
