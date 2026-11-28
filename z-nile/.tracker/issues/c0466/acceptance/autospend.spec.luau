--!strict
-- c0466 AC1-AC3: the pure rules of the automatic spend rows (engine/autospend.luau): the key of a round, the skip rule
-- over every writer's rows, the raft-round subject prefix and the span a row holds (from the item's last mark, never
-- the whole session).
local autospend = require("@znile/engine/autospend")
local t = require("@tests/lib/t")

local function row(phase: string, subject: string): any
	return { phase = phase, subject = subject }
end

return t.spec("autospend", function(it)
	it("AC1: a round's key is its file name, a raft's round's key carries the raft id", function()
		t.expect(autospend.key("design-review-001", nil)).toBe("design-review-001")
		t.expect(autospend.key("design-refute-002", "R0158")).toBe("R0158 design-refute-002")
		t.expect(autospend.key(nil, nil)).toBe("")
	end)

	it("AC1: a row with reading notes after the key is covered (typed rows end in notes)", function()
		local rows = {
			row("design-review", "design-review-001 claude unmeasured; grok unmeasured; agent unmeasured; kimi unmeasured"),
			row("design-review", "design-review-002 (declared)"),
		}
		t.expect(autospend.covered(rows, "design-review", "design-review-001")).toBe(true)
		t.expect(autospend.covered(rows, "design-review", "design-review-002")).toBe(true)
	end)

	it("AC1: a longer file name or another phase or another raft is not covered", function()
		local rows = { row("design-review", "design-review-0011 x"), row("prep", "design-review-001") }
		t.expect(autospend.covered(rows, "design-review", "design-review-001")).toBe(false)
		t.expect(autospend.covered({ row("design-review", "design-review-001") }, "design-review", "R0158 design-review-001")).toBe(false)
		t.expect(autospend.covered({ row("design-review", "R0158 design-review-001 note") }, "design-review", "R0158 design-review-001")).toBe(true)
	end)

	it("AC1: for capture and prep the key is empty and any row of that phase covers", function()
		t.expect(autospend.covered({ row("prep", "prep") }, "prep", "")).toBe(true)
		t.expect(autospend.covered({ row("capture", "capture") }, "prep", "")).toBe(false)
		t.expect(autospend.covered({}, "capture", "")).toBe(false)
	end)

	it("AC2: a raft-mode round row from any source is prefixed with the raft id", function()
		t.expect(autospend.raftSubject("R0158", "design-review-001")).toBe("R0158 design-review-001")
		t.expect(autospend.raftSubject("R0158", "R0158 design-review-001")).toBe("R0158 design-review-001")
	end)

	it("AC3: a span runs from the item's last mark and a missing mark is unmeasured, not the session", function()
		local marks = { { id = "c0466", phase = "mark", ms = 1000 }, { id = "c0466", phase = "mark", ms = 5000 }, { id = "c0999", phase = "mark", ms = 9000 } }
		t.expect(autospend.lastMark(marks, "c0466")).toBe(5000)
		t.expect(autospend.lastMark(marks, "c0123")).toBe(nil)
	end)
end)
