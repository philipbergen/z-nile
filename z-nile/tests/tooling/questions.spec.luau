--!strict
local questions = require("@znile/engine/questions")
local t = require("@tests/lib/t")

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
end)
