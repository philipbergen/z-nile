--!strict
local questions = require("@znile/engine/questions")
local t = require("@tests/lib/t")
local trail = require("@znile/engine/trail")

return t.spec("questions.md parser and answer writer", function(it)
	it("treats empty, whitespace-only, and heading-only files as unanswered (fail-closed)", function()
		for _, raw in { "", "   \n\t\n", "# questions\n", "# questions\n\n" } do
			local parsed = questions.parse(raw)
			t.expect(parsed.answered).toBe(false)
			t.expect(questions.isUnanswered(raw)).toBe(true)
			t.expect(#parsed.sha256).toBe(64)
		end
	end)

	it(
		"parses ## Q<n> sections, bold options with cost, and multi-line Answer / **Answer:** lines",
		function()
			local raw =
				"## Q1: Storage backend\nPick where state lives.\n\n- **Option A** (cost: fast): In memory\n- **Option B** (cost: durable): On disk\n\n## Q2: Retry hint\nShow inline?\n\n- **Yes** (cost: trivial): Clear\n"
			local doc = questions.parse(raw)
			t.expect(doc.answered).toBe(false)
			t.expect(#doc.sections).toBe(2)
			t.expect(doc.sections[1].key).toBe("Q1")
			t.expect(doc.sections[1].heading).toBe("Q1: Storage backend")
			t.expect(#doc.sections[1].options).toBe(2)
			t.expect(doc.sections[1].options[1].label).toBe("Option A")
			t.expect(doc.sections[1].options[1].cost).toBe("fast")

			local updated, err = questions.applyAnswers(raw, {
				{ key = "Q1", choice = "Option B", note = "durable" },
				{ key = "Q2", choice = "Yes" },
			})
			t.expect(err).toBe(nil)
			t.expect(updated ~= nil).toBe(true)
			t.expect(string.find(updated :: string, "## Q1: Storage backend", 1, true) ~= nil).toBe(true)
			t.expect(string.find(updated :: string, "**Answer:** Option B — durable", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(updated :: string, "**Answer:** Yes", 1, true) ~= nil).toBe(true)
			t.expect(questions.isUnanswered(updated :: string)).toBe(false)

			-- Recognizes plain Answer: with multi-line continuation
			local manual = "## Q1: Check\nPrompt\n\nAnswer: Line 1\nLine 2\n"
			local mp = questions.parse(manual)
			t.expect(mp.answered).toBe(true)
			t.expect(mp.sections[1].answer).toBe("Line 1\nLine 2")
		end
	)

	it("supports single free-text fallback docs and rejects unknown section keys", function()
		local raw = "Should we keep the legacy flag?\n"
		t.expect(questions.isUnanswered(raw)).toBe(true)
		local updated, err = questions.applyAnswers(raw, { { choice = "Yes, keep it" } })
		t.expect(err).toBe(nil)
		t.expect(questions.isUnanswered(updated :: string)).toBe(false)

		local _, badErr = questions.applyAnswers("## Q1: Only one\nPrompt\n", {
			{ key = "Q99", choice = "Nope" },
		})
		t.expect(badErr ~= nil).toBe(true)
	end)

	it("replaces existing Answer lines instead of duplicating and refuses duplicate ## Q<n> keys", function()
		local raw =
			"## Q1: First\nPrompt 1\n\n- **A**: one\n- **B**: two\n\n## Q2: Second\nPrompt 2\n\n- **Yes**: ok\n"
		local pass1, err1 = questions.applyAnswers(raw, {
			{ key = "Q1", choice = "A" },
		})
		t.expect(err1).toBe(nil)
		t.expect(questions.isUnanswered(pass1 :: string)).toBe(true)

		local pass2, err2 = questions.applyAnswers(pass1 :: string, {
			{ key = "Q1", choice = "B", note = "revised" },
			{ key = "Q2", choice = "Yes" },
		})
		t.expect(err2).toBe(nil)
		local s2 = pass2 :: string
		local count = 0
		for _ in string.gmatch(s2, "%*%*Answer:%*%*") do
			count += 1
		end
		t.expect(count).toBe(2)
		t.expect(string.find(s2, "**Answer:** A", 1, true) == nil).toBe(true)
		t.expect(string.find(s2, "**Answer:** B — revised", 1, true) ~= nil).toBe(true)
		t.expect(questions.isUnanswered(s2)).toBe(false)

		-- Re-answering a zero-section free-text file replaces the prior Answer block instead of appending
		local free1, ferr1 = questions.applyAnswers("Free prompt?\n", { { choice = "First" } })
		t.expect(ferr1).toBe(nil)
		local free2, ferr2 = questions.applyAnswers(free1 :: string, { { choice = "Second" } })
		t.expect(ferr2).toBe(nil)
		local fcount = 0
		for _ in string.gmatch(free2 :: string, "%*%*Answer:%*%*") do
			fcount += 1
		end
		t.expect(fcount).toBe(1)
		t.expect(string.find(free2 :: string, "**Answer:** First", 1, true) == nil).toBe(true)
		t.expect(string.find(free2 :: string, "**Answer:** Second", 1, true) ~= nil).toBe(true)

		-- Duplicate ## Q1 keys are flagged unanswered and refused by applyAnswers
		local dup = "## Q1: One\nA\n\n**Answer:** x\n\n## Q1: Two\nB\n\n**Answer:** y\n"
		t.expect(questions.parse(dup).answered).toBe(false)
		t.expect(questions.isUnanswered(dup)).toBe(true)
		local dupOut, dupErr = questions.applyAnswers(dup, { { key = "Q1", choice = "z" } })
		t.expect(dupOut).toBe(nil)
		t.expect(dupErr ~= nil and string.find(dupErr, "duplicate", 1, true) ~= nil).toBe(true)
	end)

	it("excludes questions.md and mutants.md from trail.isDoc", function()
		t.expect(trail.isDoc("questions.md")).toBe(false)
		t.expect(trail.isDoc("mutants.md")).toBe(false)
		t.expect(trail.isDoc("f0482.md")).toBe(true)
	end)
end)
