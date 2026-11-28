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
	it("AC1: a design-review the dispatcher filed (named in its trail) is not written again", function()
		local trail = "dispatch: the review is z-nile/.tracker/issues/c0466/design-review-001.md\n"
		t.expect(autospend.dispatchFiled(trail, "design-review-001")).toBe(true)
		t.expect(autospend.dispatchFiled(trail, "design-review-002")).toBe(false)
		t.expect(autospend.dispatchFiled("", "design-review-001")).toBe(false)
	end)

	it("AC1: under ZN_DISPATCH=1 the author's own stages are the dispatcher's step row, a review row is not", function()
		t.expect(autospend.writes("prep", { ZN_DISPATCH = "1" })).toBe(false)
		t.expect(autospend.writes("capture", { ZN_DISPATCH = "1" })).toBe(false)
		t.expect(autospend.writes("design-refute", { ZN_DISPATCH = "1" })).toBe(false)
		t.expect(autospend.writes("prep", {})).toBe(true)
		t.expect(autospend.writes("design-refute", {})).toBe(true)
	end)

	it("AC3: a per-file total at the mark makes the row the delta, new files count from 0, a shrunk file is unmeasured", function()
		local atMark = { ["a/wire.jsonl"] = 100 }
		local now = { ["a/wire.jsonl"] = 140, ["b/wire.jsonl"] = 7 }
		local delta, flag = autospend.delta(atMark, now)
		t.expect(delta).toBe(47)
		t.expect(flag).toBe(nil)
		local d2, f2 = autospend.delta({ ["a/wire.jsonl"] = 100 }, { ["a/wire.jsonl"] = 30 })
		t.expect(d2).toBe(nil)
		t.expect(f2).toBe("tokens")
	end)

	it("AC3: two rows in one session sum to the session's total", function()
		local m0, m1, m2 = {}, { ["w"] = 60 }, { ["w"] = 100 }
		local a = autospend.delta(m0, m1)
		local b = autospend.delta(m1, m2)
		t.expect((a :: number) + (b :: number)).toBe(100)
	end)

	it("AC3: the prep row is the pieces closed at each round plus the tail, in one row", function()
		t.expect(autospend.prepTotal({ 30, 12 }, 5)).toBe(47)
		t.expect(autospend.closesAs(0)).toBe("prep")
		t.expect(autospend.closesAs(1)).toBe("design-refute-001")
		t.expect(autospend.closesAs(3)).toBe("design-refute-003")
	end)

	it("AC3: a typed spend folds the buffer and the mark survives it, and a run after a mark keeps its stage", function()
		local lines = {
			{ kind = "mark", id = "c0466", ms = 5000 },
			{ kind = "begin", phase = "design-review", id = "c0466", ms = 6000 },
		}
		t.expect(autospend.keepsMarkOnFold(lines, "c0466")).toBe(true)
		t.expect(autospend.stageOfIgnoresMark(lines, "c0466")).toBe("design-review")
	end)

	it("AC2: a raft round's row is shared over the members, the measure on the lowest id, each prefixed", function()
		local rows = autospend.shareRaft("R0158", "design-review-001", { "c0030", "c0010", "c0020" }, 90)
		t.expect(#rows).toBe(3)
		t.expect(rows[1].id).toBe("c0010")
		t.expect(rows[1].tokens).toBe(90)
		t.expect(rows[2].tokens).toBe(nil)
		t.expect(rows[3].subject).toBe("R0158 design-review-001")
	end)

	it("AC3: the prep row counts the paths prepStats counts, from the merge base, working tree and untracked", function()
		local counts = autospend.prepCount({ "acceptance/a.spec.luau" }, { { path = "acceptance/a.spec.luau", added = 6, removed = 0 }, { path = "c0466.md", added = 99, removed = 0 } })
		t.expect(counts.added).toBe(6)
	end)
end)
