--!strict
-- c0466 AC1-AC3: the pure rules of the automatic spend rows (engine/autospend.luau): the key of a round, the skip rule
-- over every writer's rows, the raft-round subject prefix and the span a row holds (from the item's last mark, never
-- the whole session).
local autospend = require("@znile/engine/autospend")
local buffer = require("@znile/engine/buffer")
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
			row(
				"design-review",
				"design-review-001 claude unmeasured; grok unmeasured; agent unmeasured; kimi unmeasured"
			),
			row("design-review", "design-review-002 (declared)"),
		}
		t.expect(autospend.covered(rows, "design-review", "design-review-001")).toBe(true)
		t.expect(autospend.covered(rows, "design-review", "design-review-002")).toBe(true)
	end)

	it("AC1: a longer file name or another phase or another raft is not covered", function()
		local rows = { row("design-review", "design-review-0011 x"), row("prep", "design-review-001") }
		t.expect(autospend.covered(rows, "design-review", "design-review-001")).toBe(false)
		t.expect(
			autospend.covered(
				{ row("design-review", "design-review-001") },
				"design-review",
				"R0158 design-review-001"
			)
		).toBe(false)
		t.expect(
			autospend.covered(
				{ row("design-review", "R0158 design-review-001 note") },
				"design-review",
				"R0158 design-review-001"
			)
		).toBe(true)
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

	it(
		"AC3: a span runs from the item's last mark and a missing mark is unmeasured, not the session",
		function()
			local marks = {
				{ id = "c0466", phase = "mark", ms = 1000 },
				{ id = "c0466", phase = "mark", ms = 5000 },
				{ id = "c0999", phase = "mark", ms = 9000 },
			}
			t.expect(autospend.lastMark(marks, "c0466")).toBe(5000)
			t.expect(autospend.lastMark(marks, "c0123")).toBe(nil)
		end
	)
	it("AC1: a design-review the dispatcher filed (named in its trail) is not written again", function()
		local trail = autospend.filedLine("z-nile/.tracker/issues/c0466", "design-review-001.md") .. "\n"
		t.expect(autospend.dispatchFiled(trail, "design-review-001")).toBe(true)
		t.expect(autospend.dispatchFiled(trail, "design-review-002")).toBe(false)
		t.expect(autospend.dispatchFiled("", "design-review-001")).toBe(false)
	end)

	it(
		"AC1: under ZN_DISPATCH=1 the author's own stages are the dispatcher's step row, a review row is not",
		function()
			t.expect(autospend.writes("prep", { ZN_DISPATCH = "1" })).toBe("lines")
			t.expect(autospend.writes("capture", { ZN_DISPATCH = "1" })).toBe("none")
			t.expect(autospend.writes("design-refute", { ZN_DISPATCH = "1" })).toBe("none")
			t.expect(autospend.writes("prep", {})).toBe("all")
			t.expect(autospend.writes("design-refute", {})).toBe("all")
		end
	)

	it(
		"AC3: a per-file total at the mark makes the row the delta, new files count from 0, a shrunk file is unmeasured",
		function()
			local atMark = { ["a/wire.jsonl"] = 100 }
			local now = { ["a/wire.jsonl"] = 140, ["b/wire.jsonl"] = 7 }
			local delta, flag = autospend.delta(atMark, now)
			t.expect(delta).toBe(47)
			t.expect(flag).toBe(nil)
			local d2, f2 = autospend.delta({ ["a/wire.jsonl"] = 100 }, { ["a/wire.jsonl"] = 30 })
			t.expect(d2).toBe(nil)
			t.expect(f2).toBe("tokens")
		end
	)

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

	it(
		"AC3: buffer.fold keeps a mark and a prep piece even when it takes begins, and a run after a mark keeps its stage",
		function()
			local function line(kind: string, phase: string, ms: number, subject: string): any
				return {
					ms = ms,
					kind = kind,
					phase = phase,
					subject = subject,
					id = "c0466",
					branch = "b",
					head = "h",
				}
			end
			local lines = {
				line("begin", "design-review", 1000, "design-review"),
				line("mark", "mark", 2000, "totals "),
				line("piece", "prep", 3000, "30"),
				line("run", "", 4000, "a run"),
			}
			local folded = buffer.fold(lines, { "c0466" }, "b", "h", 5000, true)
			local kinds = {}
			for _, l in folded.kept do
				kinds[l.kind] = true
			end
			t.expect(kinds["mark"]).toBe(true)
			t.expect(kinds["piece"]).toBe(true)
			local found = false
			for _, rows in folded.rows do
				for _, r in rows do
					if string.find(r.subject, "design-review", 1, true) then
						found = true
					end
				end
			end
			t.expect(found).toBe(true)
		end
	)

	it(
		"AC3: a mark's totals round-trip through render and parse, a path with a space and a % included",
		function()
			local totals = { ["a b/wire.jsonl"] = 100, ["c%d/wire.jsonl"] = 7 }
			local text = autospend.renderTotals(totals)
			local back = autospend.parseTotals(text)
			t.expect(back["a b/wire.jsonl"]).toBe(100)
			t.expect(back["c%d/wire.jsonl"]).toBe(7)
			t.expect(next(autospend.parseTotals(""))).toBe(nil)
		end
	)

	it("AC3: a session file missing from the current read contributes 0, it is not shrunk", function()
		local delta, flag = autospend.delta({ a = 100 }, {})
		t.expect(delta).toBe(0)
		t.expect(flag).toBe(nil)
		local d2, f2 = autospend.delta(nil, { a = 5 })
		t.expect(d2).toBe(nil) -- a mark with no totals: the kimi cells are unmeasured
		t.expect(f2).toBe("tokens")
	end)

	it(
		"AC1: a settling review with no answer is written at prepared, only the highest undispatched one",
		function()
			local rows = { { phase = "design-review", subject = "design-review-001 x" } }
			local files = { "design-review-001.md", "design-review-002.md", "design-review-003.md" }
			local one = autospend.unrowed(files, rows, "")
			t.expect(#one).toBe(1)
			t.expect(one[1]).toBe("design-review-003")
		end
	)

	it("AC1: reviews the dispatcher filed are never written again, however many", function()
		local trail = autospend.filedLine("d", "design-review-001.md")
			.. "\n"
			.. autospend.filedLine("d", "design-review-002.md")
			.. "\n"
		t.expect(#autospend.unrowed({ "design-review-001.md", "design-review-002.md" }, {}, trail)).toBe(0)
		local left = autospend.unrowed(
			{ "design-review-001.md", "design-review-002.md", "design-review-003.md" },
			{},
			trail
		)
		t.expect(left[1]).toBe("design-review-003")
	end)

	it(
		"AC3: a mark and a piece older than the age limit survive a fold while their item is not prepared",
		function()
			local old = 1000
			local lines: { any } = {
				{
					ms = old,
					kind = "mark",
					phase = "mark",
					subject = "totals ",
					id = "c0466",
					branch = "b",
					head = "h",
				},
				{
					ms = old,
					kind = "piece",
					phase = "prep",
					subject = "30",
					id = "c0466",
					branch = "b",
					head = "h",
				},
			}
			local folded = buffer.fold(lines, { "c0466" }, "b", "h", old + buffer.AGE_MS * 3, true)
			local kinds = {}
			for _, l in folded.kept do
				kinds[l.kind] = true
			end
			t.expect(kinds["mark"]).toBe(true)
			t.expect(kinds["piece"]).toBe(true)
		end
	)

	it("AC3: under dispatch the prep row keeps its lines and carries no measure, with a note", function()
		local r = autospend.dispatchedPrep(6, 0)
		t.expect(r.added).toBe(6)
		t.expect(r.tokens).toBe(nil)
		t.expect(string.find(r.subject, "measure in dispatch row", 1, true) ~= nil).toBe(true)
		t.expect(autospend.covered({ r }, "prep", "")).toBe(true)
	end)

	it(
		"AC2: a raft round's row is shared over the members, the measure on the lowest id, each prefixed",
		function()
			local rows = autospend.shareRaft("R0158", "design-review-001", { "c0030", "c0010", "c0020" }, 90)
			t.expect(#rows).toBe(3)
			t.expect(rows[1].id).toBe("c0010")
			t.expect(rows[1].tokens).toBe(90)
			t.expect(rows[2].tokens).toBe(nil)
			t.expect(rows[3].subject).toBe("R0158 design-review-001")
		end
	)

	it(
		"AC3: the prep row counts the paths prepStats counts, from the merge base, working tree and untracked",
		function()
			local counts = autospend.prepCount(
				{ "acceptance/a.spec.luau" },
				{
					{ path = "acceptance/a.spec.luau", added = 6, removed = 0 },
					{ path = "c0466.md", added = 99, removed = 0 },
				}
			)
			t.expect(counts.added).toBe(6)
		end
	)
	it(
		"AC1: on a raft a member's prefixed review row covers the round; a member's own bare row does not",
		function()
			local files = { "design-review-001.md" }
			local prefixed = { { phase = "design-review", subject = "R0158 design-review-001 x" } }
			t.expect(#autospend.unrowed(files, prefixed, "", "R0158")).toBe(0)
			local bare = { { phase = "design-review", subject = "design-review-001 x" } }
			t.expect(#autospend.unrowed(files, bare, "", "R0158")).toBe(1)
			t.expect(#autospend.unrowed(files, prefixed, "", nil)).toBe(1)
		end
	)

	it("AC3: writing a mark drops the item's older marks and no other item's", function()
		local lines: { any } = {
			{ kind = "mark", id = "c0466", ms = 1 },
			{ kind = "mark", id = "c0999", ms = 2 },
			{ kind = "piece", id = "c0466", ms = 3 },
		}
		local out = autospend.replaceMark(lines, "c0466", { kind = "mark", id = "c0466", ms = 9 })
		local marks = 0
		for _, l in out do
			if l.kind == "mark" and l.id == "c0466" then
				marks += 1
				t.expect(l.ms).toBe(9)
			end
		end
		t.expect(marks).toBe(1)
		t.expect(#out).toBe(3)
	end)
end)
