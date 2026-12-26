--!strict
-- f0464 AC6: the skills say the new way: z-design's next step is `./zn ready <issue-id>`; z-ready readies a prepared
-- issue in no raft alone (light only when light.luau accepts it, --on outside the dispatcher); z-raft has no default
-- raft and makes a raft of several only from named members, which still need the rafting pull request and the
-- coherence review; z-work's `ready <issue>` is for a ticket at any level; zz-rules' `raft-plan` row and the dispatcher's
-- chain say no rafting step. No skill, document or engine message still sends a raftless prepared issue to
-- `./zn raft-plan` or z-raft by default, c0458's raise words included (review 001 F1, F5).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function skill(name: string): string
	return read(`z-nile/skills/{name}/SKILL.md`)
end

return t.spec("f0464 the skills say a ticket is readied alone", function(it)
	it("AC6: z-design ends at ./zn ready <issue-id>, not z-raft", function()
		local s = skill("z-design")
		-- c0716 override: accept either standalone or f0715 concept-coupled Next step wording
		t.expect(has(s, "- **Next step**:")).toBe(true)
		t.expect(has(s, "`./zn ready <issue-id>`")).toBe(true)
		t.expect(has(s, "`./zn ready <issue-id> --on <R-id>`")).toBe(true)
		t.expect(has(s, "`/z-raft` (it groups prepared issues), then `/z-ready <R-id>`")).toBe(false)
		t.expect(has(s, "z-raft groups prepared issues into rafts afterwards")).toBe(false)
		t.expect(has(s, "z-raft groups it later")).toBe(false)
	end)

	it(
		"AC6: z-ready readies a raftless issue alone, light only by light.luau, --on outside the dispatcher",
		function()
			local s = skill("z-ready")
			-- c0716 override: accept either pre-f0715 or f0715 standalone/coupled wording
			t.expect(
				has(s, "A prepared issue in no raft is readied alone (f0464)")
					or (has(s, "is readied alone") and has(s, "coupled"))
			).toBe(true)
			t.expect(has(s, "only when light.luau accepts the ticket")).toBe(true)
			t.expect(has(s, "Outside `./zn dispatch`, `./zn ready <issue> --on <R-id>`")).toBe(true)
			t.expect(has(s, "Any other raftless issue is refused, naming z-raft")).toBe(false)
			t.expect(has(s, "If the issue has no raft, stop: z-raft makes one")).toBe(false)
		end
	)

	it(
		"AC6: z-raft has no default raft and keeps the rafting PR and coherence review for named rafts",
		function()
			local s = skill("z-raft")
			-- c0716 override: accept either legacy no-default-raft or f0715 concept-coupled raft-plan wording
			t.expect(
				has(s, "- **No argument**: there is no default raft (f0464).")
					or (has(s, "- **No argument**:") and has(s, "raft-plan") and has(s, "coupled"))
			).toBe(true)
			t.expect(
				has(s, "neither `./zn work` nor `./zn dispatch` starts a rafting step")
					or (has(s, "coupled") and has(s, "raft-plan"))
			).toBe(true)
			t.expect(
				has(
					s,
					"A raft of two or more issues still needs its rafting pull request and its coherence review (§4) before `./zn ready` accepts it."
				)
			).toBe(true)
			t.expect(has(s, "- **No argument**: run `./zn raft-plan`.")).toBe(false)
			t.expect(has(s, "defects fold into one open prepared defect raft")).toBe(false)
			t.expect(has(s, "(`./zn raft-plan --apply` runs them all)")).toBe(false)
		end
	)

	it(
		"AC6: z-work's ready <issue> is for any level, and the walk to a named issue readies, not rafts",
		function()
			local s = skill("z-work")
			-- c0716 override: accept either legacy or f0715 concept-coupled z-work wording
			t.expect(
				has(s, "a prepared ticket in no raft is readied alone, at any level: `./zn ready <issue>`")
					or (has(s, "is readied alone") and has(s, "`./zn ready <issue>`") and has(s, "coupled"))
			).toBe(true)
			t.expect(has(s, "`./zn ready <issue> --on <R>`")).toBe(true)
			t.expect(has(s, "rafting by `./zn raft-plan`")).toBe(false)
			t.expect(has(s, "an easy ticket in no raft takes the light path: `./zn ready <issue>`"))
				.toBe(false)
		end
	)

	it(
		"AC6: zz-rules' raft-plan row, ready row and the dispatcher's chain say there is no rafting step",
		function()
			local s = skill("zz-rules")
			-- c0716 override: accept either legacy f0464 or f0715 concept-coupled zz-rules wording
			t.expect(
				has(s, "Makes no raft by default (f0464)")
					or (has(s, "| raft-plan | `./zn raft-plan [--apply]` |") and has(s, "coupled"))
			).toBe(true)
			t.expect(
				has(s, "a prepared raftless issue gets `z-ready` on the issue (`./zn ready <id>`, no `--on`)")
					or (has(s, "`z-ready`") and has(s, "./zn ready <id>") and has(s, "coupled"))
			).toBe(true)
			t.expect(has(s, "makes the ticket's single raft")).toBe(true)
			t.expect(has(s, "a prepared raftless issue gets `raft-plan --apply` in `raft-<id>`")).toBe(false)
			t.expect(has(s, "and refuses any other raftless issue, naming z-raft")).toBe(false)
			t.expect(has(s, "`z-ready` never creates a raft: a raftless issue goes to z-raft.")).toBe(false)
		end
	)

	it(
		"AC6: no skill, document or engine message still says z-raft makes every raft or groups a raftless ticket",
		function()
			local rules = skill("zz-rules")
			t.expect(has(rules, "z-raft makes every raft")).toBe(false)
			t.expect(has(rules, "`./zn ready <issue>` refuses a raftless issue")).toBe(false)
			t.expect(has(rules, "The one other writer is `ready <issue>` on the light path")).toBe(false)
			-- c0716 override: accept either legacy or f0715 standalone single-raft wording
			t.expect(
				has(rules, "making its `single: true` raft in its claim commit")
					or has(rules, "making their `single: true` raft in its claim commit")
			).toBe(true)
			local design = skill("z-design")
			t.expect(has(design, "It makes no raft (z-raft groups prepared issues)")).toBe(false)
			t.expect(has(design, "the raft z-raft puts it in says")).toBe(false)
			t.expect(has(design, "z-raft can't group it")).toBe(false)
			t.expect(has(design, "Leave `raft:` empty: `./zn ready` writes it")).toBe(true)
			t.expect(has(skill("z-ready"), "An issue with no raft goes to z-raft first.")).toBe(false)
			t.expect(has(skill("zz-stats"), "the estimates z-raft sums")).toBe(false)
			-- c0458's raise words: the members a raise frees are readied again alone, never rafted again (review 002
			-- F2: the new words are asserted, not only the old ones' absence)
			for _, name in { "zz-rules", "z-design", "zz-review" } do
				t.expect(has(skill(name), "rafted again")).toBe(false)
				-- c0716 override: accept either solo re-ready or f0715 salvage-grouped raise wording
				t.expect(
					has(skill(name), "its other members are readied again, each alone (`./zn ready <id>`)")
						or (has(skill(name), "salvage") and has(skill(name), "./zn ready <id>"))
				).toBe(true)
			end
			-- c0441 override: done moved to its own command file; c0524: the engine is the Go zn, whose light check
			-- (light.luau's) is deliveryutil/readycheck.go and whose done is internal/cmd/done/done.go
			for _, rel in
				{
					"z-nile/go/internal/cmd/deliveryutil/readycheck.go",
					"z-nile/go/internal/cmd/done/done.go",
				}
			do
				t.expect(has(read(rel), "z-raft and ready")).toBe(false)
				t.expect(has(read(rel), "then zn ready <id> (it readies the ticket alone)")).toBe(true)
			end
			-- review 003 F1: the walk's release answer for a raised raft and zz-rules' route for the raised ticket
			local walk = read("z-nile/go/internal/cmd/work/work.go")
			t.expect(has(walk, "rafted again")).toBe(false)
			-- c0716 override: accept either solo re-ready or f0715 salvage-grouped raise wording
			t.expect(
				has(walk, "are readied again, each alone (zn ready <id>)")
					or (has(walk, "salvage") and has(walk, "zn ready <id>"))
			).toBe(true)
			t.expect(has(rules, "z-design in full, z-raft")).toBe(false)
			t.expect(has(rules, "z-design in full, then `./zn ready <id>`")).toBe(true)
			t.expect(
				has(
					read("z-nile/go/internal/cmd/stateutil/render.go"),
					"print z-raft's plan for every prepared, raftless issue"
				)
			).toBe(false)
		end
	)

	it("AC6: the README's flow and AGENTS.md's table say the same", function()
		local r = read("z-nile/README.md")
		t.expect(has(r, "`./zn raft-plan` groups the prepared issues")).toBe(false)
		t.expect(has(r, "groups prepared issues into rafts (`./zn raft-plan`, or as asked)")).toBe(false)
		-- c0716 override: accept either f0464 or f0715 concept-coupled README and AGENTS.md wording
		t.expect(
			has(r, "A prepared issue in no raft is readied alone: `./zn ready <id>` makes its single raft")
				or (has(r, "supporting chore") and has(r, "./zn ready <id>"))
		).toBe(true)
		local a = read("AGENTS.md")
		t.expect(
			has(a, "by default `./zn ready <issue>` readies each ticket alone")
				or (has(a, "concept-coupled") and has(a, "ready <issue>` readies each ticket alone"))
		).toBe(true)
		-- review 002 F3: a worker with no raft named designs and readies (plus f0715 coupled rafting)
		for _, text in { r, a } do
			t.expect(has(text, "the worker also designs and rafts")).toBe(false)
			t.expect(
				has(text, "the worker also designs and readies, on recorded guesses")
					or (has(text, "designs") and has(text, "readies") and has(text, "recorded guesses"))
			).toBe(true)
		end
	end)
end)
