--!strict
-- Pure unit tests for z-nile/engine/sendback.luau (f0465 AC4, AC5, AC6, AC7).
local sendback = require("@znile/engine/sendback")
local t = require("@tests/lib/t")

local HASH_A = string.rep("a", 64)
local HASH_B = string.rep("b", 64)
local HASH_C = string.rep("c", 64)
local PATCH_A = string.rep("1", 40)
local PATCH_B = string.rep("2", 40)

local function sampleDoc(status: string, design: string, extra: string?): string
	return table.concat({
		"---",
		"id: c0010",
		"type: chore",
		"title: Sample",
		"slug: sample",
		"raft: ",
		`design: {design}`,
		`status: {status}`,
		extra or "risk: normal",
		"---",
		"",
		"# c0010: Sample",
		"",
		"## Problem",
		"Original body.",
		"",
	}, "\n")
end

return t.spec("sendback rework.md parser, guards, and state", function(it)
	it("parses and renders single and multi-entry rework.md round-trip", function()
		local text1, n1, err1 = sendback.append(nil, {
			stage = "design",
			when = "2026-11-20T18:42:00Z",
			run = "20261120T184000Z-a1b2",
			guess = "G2",
			rejected = HASH_A,
			owner = "keep the old layout",
			lesson = "Check layout first.",
			ask = "Does layout match?",
			into = "z-design/check-layout",
		})
		t.expect(err1).toBe(nil)
		t.expect(n1).toBe(1)
		t.expect(text1 ~= nil).toBe(true)

		local text2, n2, err2 = sendback.append(text1, {
			stage = "code",
			when = "2026-11-20T18:43:00Z",
			guess = "none",
			rejected = `patch {PATCH_A}`,
			owner = "use beta instead",
		})
		t.expect(err2).toBe(nil)
		t.expect(n2).toBe(2)

		local parsed, perr = sendback.parse(text2 :: string)
		t.expect(perr).toBe(nil)
		local entries = parsed :: { sendback.Entry }
		t.expect(#entries).toBe(2)
		t.expect(entries[1].n).toBe(1)
		t.expect(entries[1].stage).toBe("design")
		t.expect(entries[1].run).toBe("20261120T184000Z-a1b2")
		t.expect(entries[1].guess).toBe("G2")
		t.expect(entries[1].rejected).toBe(HASH_A)
		t.expect(entries[1].owner).toBe("keep the old layout")
		t.expect(entries[1].lesson).toBe("Check layout first.")
		t.expect(entries[1].ask).toBe("Does layout match?")
		t.expect(entries[1].into).toBe("z-design/check-layout")
		t.expect(entries[2].n).toBe(2)
		t.expect(entries[2].stage).toBe("code")
		t.expect(entries[2].run).toBe(nil)
		t.expect(entries[2].guess).toBe("none")
		t.expect(entries[2].rejected).toBe(`patch {PATCH_A}`)
		t.expect(sendback.render(entries)).toBe(text2)
	end)

	it("refuses malformed rework.md texts", function()
		local cases = {
			"not a header\n",
			"# rework\n",
			`# rework\n## W2 (design, 2026-11-20T18:42:00Z)\n- guess: none\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (bogus, 2026-11-20T18:42:00Z)\n- guess: none\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (design, 2026-11-20)\n- guess: none\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (design, 2026-11-20T18:42:00Z, badrun)\n- guess: none\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (design, 2026-11-20T18:42:00Z)\n- guess: G1\n- guess: G2\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (design, 2026-11-20T18:42:00Z)\n- guess: G1\n- extra: nope\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (design, 2026-11-20T18:42:00Z)\n- guess: G0\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (design, 2026-11-20T18:42:00Z)\n- guess: none\n- rejected: patch {PATCH_A}\n- owner: fix\n`,
			`# rework\n## W1 (code, 2026-11-20T18:42:00Z)\n- guess: none\n- rejected: {HASH_A}\n- owner: fix\n`,
			`# rework\n## W1 (design, 2026-11-20T18:42:00Z)\n- guess: none\n- rejected: {HASH_A}\n- owner: fix\n- lesson: Only lesson.\n`,
			`# rework\n## W1 (design, 2026-11-20T18:42:00Z)\n- guess: none\n- rejected: {HASH_A}\n- owner: fix\n- lesson: Rule.\n- ask: No question mark\n`,
		}
		for _, text in cases do
			local parsed, err = sendback.parse(text)
			t.expect(parsed).toBe(nil)
			t.expect(err ~= nil).toBe(true)
		end
	end)

	it("validates appendOnly and rejects rewriting prior entries or skipping entries", function()
		local t1 = (
			sendback.append(nil, {
				stage = "design",
				when = "2026-11-20T18:42:00Z",
				guess = "G1",
				rejected = HASH_A,
				owner = "first",
			})
		) :: string
		local stage1, err1 = sendback.appendOnly(nil, t1)
		t.expect(err1).toBe(nil)
		t.expect(stage1).toBe("design")

		local t2 = (
			sendback.append(t1, {
				stage = "idea",
				when = "2026-11-20T18:43:00Z",
				guess = "none",
				rejected = HASH_A,
				owner = "second",
			})
		) :: string
		local stage2, err2 = sendback.appendOnly(t1, t2)
		t.expect(err2).toBe(nil)
		t.expect(stage2).toBe("idea")

		-- Same count refused
		local _, sameErr = sendback.appendOnly(t1, t1)
		t.expect(sameErr ~= nil).toBe(true)

		-- +2 entries at once refused
		local _, twoErr = sendback.appendOnly(nil, t2)
		t.expect(twoErr ~= nil).toBe(true)

		-- Mutated first entry refused
		local tampered = string.gsub(t2, "first", "altered")
		local _, modErr = sendback.appendOnly(t1, tampered)
		t.expect(modErr ~= nil).toBe(true)
	end)

	it("validates docGuard for design->draft and status transitions", function()
		local orig = sampleDoc("prepared-quiet-copper-falcon", "ready")
		local okNew = sampleDoc("new-brisk-heron-badger", "draft")
		t.expect(sendback.docGuard(orig, okNew)).toBe(nil)

		-- Preserving existing preparing stamp
		local origPrep = sampleDoc("preparing-amber-otter-marble", "ready")
		local okKeepPrep = sampleDoc("preparing-amber-otter-marble", "draft")
		t.expect(sendback.docGuard(origPrep, okKeepPrep)).toBe(nil)

		-- Changing preparing stamp to a different preparing stamp refused
		local badDiffPrep = sampleDoc("preparing-other-otter-marble", "draft")
		t.expect(sendback.docGuard(origPrep, badDiffPrep) ~= nil).toBe(true)

		-- Non-draft design refused
		local badReady = sampleDoc("new-brisk-heron-badger", "ready")
		t.expect(sendback.docGuard(orig, badReady) ~= nil).toBe(true)

		-- Body change refused
		local badBody = string.gsub(okNew, "Original body.", "Changed body.")
		t.expect(sendback.docGuard(orig, badBody) ~= nil).toBe(true)

		-- Other frontmatter key change refused
		local badRisk = sampleDoc("new-brisk-heron-badger", "draft", "risk: easy")
		t.expect(sendback.docGuard(orig, badRisk) ~= nil).toBe(true)

		-- Closed document refused
		local closedDoc = sampleDoc("closed-quiet-copper-falcon", "ready", "wont_do: duplicate")
		t.expect(sendback.docGuard(closedDoc, okNew) ~= nil).toBe(true)
	end)

	it("reseals matching idea/design hashes and skips code entries", function()
		local t1 = (
			sendback.append(nil, {
				stage = "design",
				when = "2026-11-20T18:42:00Z",
				guess = "G1",
				rejected = HASH_A,
				owner = "first",
			})
		) :: string
		local t2 = (
			sendback.append(t1, {
				stage = "code",
				when = "2026-11-20T18:43:00Z",
				guess = "none",
				rejected = `patch {PATCH_A}`,
				owner = "second",
			})
		) :: string
		local resealed = sendback.reseal(t2, HASH_A, HASH_B)
		t.expect(resealed ~= nil).toBe(true)
		local entries = sendback.parse(resealed :: string) :: { sendback.Entry }
		t.expect(entries[1].rejected).toBe(HASH_B)
		t.expect(entries[2].rejected).toBe(`patch {PATCH_A}`)
		t.expect(sendback.reseal(t2, HASH_C, HASH_B)).toBe(nil)
	end)

	it("advances UTC timestamps monotonically across boundaries", function()
		t.expect(sendback.nextIso("2026-11-20T18:42:59Z")).toBe("2026-11-20T18:43:00Z")
		t.expect(sendback.nextIso("2026-12-31T23:59:59Z")).toBe("2027-01-01T00:00:00Z")
		t.expect(sendback.nextIso("2028-02-28T23:59:59Z")).toBe("2028-02-29T00:00:00Z")
		t.expect(sendback.nextIso("2027-02-28T23:59:59Z")).toBe("2027-03-01T00:00:00Z")
		t.expect(sendback.afterIso("2026-11-20T18:42:00Z", "2026-11-20T18:42:00Z"))
			.toBe("2026-11-20T18:42:01Z")
		t.expect(sendback.afterIso("2026-11-20T18:42:05Z", "2026-11-20T18:42:00Z"))
			.toBe("2026-11-20T18:42:05Z")
		t.expect(sendback.afterIso("2026-11-20T18:42:00Z", nil)).toBe("2026-11-20T18:42:00Z")
	end)

	it(
		"evaluates entryOpen, state, needsIdea, maxIdeaN, and backlog/unfinished/finished layerState",
		function()
			local t1 = (
				sendback.append(nil, {
					stage = "idea",
					when = "2026-11-20T18:42:00Z",
					guess = "none",
					rejected = HASH_A,
					owner = "rethink goal",
				})
			) :: string
			local t2 = (
				sendback.append(t1, {
					stage = "design",
					when = "2026-11-20T18:43:00Z",
					guess = "G1",
					rejected = HASH_A,
					owner = "tighten spec",
				})
			) :: string
			local entries = sendback.parse(t2) :: { sendback.Entry }
			t.expect(sendback.maxIdeaN(entries)).toBe(1)

			-- Both open while draft or hash unchanged; needsIdea stays true even though design is newer
			local sOpen = sendback.state(entries, false, HASH_A, "backlog", nil, nil)
			t.expect(sOpen.open).toBe(true)
			t.expect(#sOpen.openEntries).toBe(2)
			t.expect(sOpen.needsIdea).toBe(true)
			t.expect(sOpen.maxIdeaN).toBe(1)
			t.expect(sOpen.since).toBe(nil)

			-- Once design is ready AND hash changed, closed -> since = 2 (no approval yet)
			local sSince = sendback.state(entries, true, HASH_B, "backlog", nil, nil)
			t.expect(sSince.open).toBe(false)
			t.expect(sSince.since).toBe(2)

			-- Once approved AFTER latest rework, since = nil
			local sClear = sendback.state(entries, true, HASH_B, "backlog", nil, "2026-11-20T18:44:00Z")
			t.expect(sClear.open).toBe(false)
			t.expect(sClear.since).toBe(nil)
			t.expect(sClear.maxIdeaN).toBe(1)

			-- Code rework: ignored in backlog (pre-code), open on unfinished WIP layer when newer than last approval,
			-- open on finished layer whenever patch-id matches rejected (even if a newer pre-code approval exists),
			-- and closed on finished layer when patch-id changed.
			local tc = (
				sendback.append(nil, {
					stage = "code",
					when = "2026-11-20T19:00:00Z",
					guess = "G1",
					rejected = `patch {PATCH_A}`,
					owner = "fix code",
				})
			) :: string
			local cEntries = sendback.parse(tc) :: { sendback.Entry }
			t.expect(sendback.state(cEntries, true, HASH_B, "backlog", nil, "2026-11-20T18:00:00Z").open)
				.toBe(false)
			t.expect(sendback.state(cEntries, true, HASH_B, "backlog", nil, "2026-11-20T18:00:00Z").since)
				.toBe(nil)
			local cWip = sendback.state(cEntries, true, HASH_B, "unfinished", nil, "2026-11-20T18:00:00Z")
			t.expect(cWip.open).toBe(true)
			t.expect(cWip.since).toBe(nil)
			local cWipApproved =
				sendback.state(cEntries, true, HASH_B, "unfinished", nil, "2026-11-20T19:00:01Z")
			t.expect(cWipApproved.open).toBe(false)
			t.expect(cWipApproved.since).toBe(nil)

			local cOpen = sendback.state(cEntries, true, HASH_B, "finished", PATCH_A, "2026-11-20T18:00:00Z")
			t.expect(cOpen.open).toBe(true)
			t.expect(cOpen.since).toBe(nil)

			-- Even with a newer pre-code approval row, re-committing the exact rejected patch stays open!
			local cRecommitted =
				sendback.state(cEntries, true, HASH_B, "finished", PATCH_A, "2026-11-20T20:00:00Z")
			t.expect(cRecommitted.open).toBe(true)
			t.expect(cRecommitted.since).toBe(nil)

			local cClosed =
				sendback.state(cEntries, true, HASH_B, "finished", PATCH_B, "2026-11-20T18:00:00Z")
			t.expect(cClosed.open).toBe(false)
			t.expect(cClosed.since).toBe(1)

			local cApproved =
				sendback.state(cEntries, true, HASH_B, "finished", PATCH_B, "2026-11-20T19:00:01Z")
			t.expect(cApproved.open).toBe(false)
			t.expect(cApproved.since).toBe(nil)

			-- Reverting back to a rejected design hash reopens even after a later approval; unrelated draft does not.
			local sReverted = sendback.state(entries, true, HASH_A, "backlog", nil, "2026-11-20T18:44:00Z")
			t.expect(sReverted.open).toBe(true)
			local sRaisedDraft =
				sendback.state(entries, false, HASH_B, "backlog", nil, "2026-11-20T18:44:00Z")
			t.expect(sRaisedDraft.open).toBe(false)
		end
	)
end)
