--!strict
-- f0459 AC6: the lifecycle guard's pure parts. `modelguard.check` takes the facts main.luau's commands gather
-- (modelcmd.guard) and answers nil or the refusal; the activity, the id `./zn model --for` takes and the dispatch step of
-- each command come from one table (design-review-001 F2, F3); a commit that adds a final review's file is told from any
-- other code-review commit by the files it adds and by the row the dispatcher recorded for its reviewer. The commands
-- themselves are run in guard-commands.spec.luau.
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local modelguard = require("@znile/engine/modelguard")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local G: any = modelguard
local M: any = modelcmd
local MO: any = models

local function has(text: string?, needle: string): boolean
	return string.find(text or "", needle, 1, true) ~= nil
end

-- a key given as NONE is left unset (a nil in a table literal sets nothing)
local NONE = {}
local function facts(over: { [string]: any }?): any
	local f: any = {
		command = "commit-build",
		id = "c0010",
		raft = "R0001",
		cli = "agy",
		dispatched = false,
		session = "gemini-4-hydrogen-high",
		expected = "gemini-4-hydrogen-high",
	}
	for k, v in (over or {}) :: any do
		f[k] = if v == NONE then nil else v
	end
	return f
end

local OTHER = "gemini-4-carbon-high"

return t.spec("f0459 the lifecycle model guard", function(it)
	it(
		"AC6: each guarded command records one activity, by the item it names and what a commit adds",
		function()
			t.expect(G.ACTIVITY["status-preparing"]).toBe("design")
			t.expect(G.ACTIVITY["status-prepared"]).toBe("design")
			t.expect(G.ACTIVITY["status-raft-preparing"]).toBe("raft")
			t.expect(G.ACTIVITY["status-raft-prepared"]).toBe("raft")
			t.expect(G.ACTIVITY["commit-build"]).toBe("code")
			t.expect(G.ACTIVITY["commit-deliver"]).toBe("code")
			t.expect(G.ACTIVITY["commit-final-review"]).toBe("final-review")
			t.expect(G.ACTIVITY["commit-code-review"]).toBe("final-answer")
			t.expect(G.ACTIVITY.finish).toBe("code")
			local n = 0
			for _ in G.ACTIVITY do
				n += 1
			end
			t.expect(n).toBe(9)
		end
	)

	it(
		"AC6: the dispatch line takes the raft for a raft's step and the issue for a design, with the review's mode",
		function()
			t.expect(G.dispatchLine("design", "f0459", nil)).toBe("./zn dispatch z-design f0459 --cli agy")
			t.expect(G.dispatchLine("code", "c0010", "R0001", "agent"))
				.toBe("./zn dispatch z-code R0001 --cli agent")
			t.expect(G.dispatchLine("raft", "R0001", "R0001")).toBe("./zn dispatch z-raft R0001 --cli agy")
			t.expect(G.dispatchLine("code", "c0010", "R0001")).toBe("./zn dispatch z-code R0001 --cli agy")
			t.expect(G.dispatchLine("final-answer", "R0001", "R0001"))
				.toBe("./zn dispatch z-code R0001 --cli agy")
			t.expect(G.dispatchLine("final-review", "R0001", "R0001"))
				.toBe("./zn dispatch zz-review R0001 --mode final --cli agy")
			t.expect(G.dispatchLine("design-review", "f0459", "R0001"))
				.toBe("./zn dispatch zz-review f0459 --mode design --cli agy")
			t.expect(G.dispatchLine("raft-review", "R0001", "R0001"))
				.toBe("./zn dispatch zz-review R0001 --mode raft --cli agy")
			t.expect(G.target("code", "c0010", "R0001")).toBe("R0001")
			t.expect(G.target("design", "c0010", "R0001")).toBe("c0010")
		end
	)

	it("AC6: an agy session on the model the activity needs runs the command", function()
		t.expect(G.check(facts())).toBe(nil)
		t.expect(G.check(facts({ command = "status-preparing", id = "f0459", raft = NONE }))).toBe(nil)
	end)

	it(
		"AC6: another model is refused, naming both models, the item, the dispatch line and what becomes of the work",
		function()
			local why = G.check(facts({ session = OTHER, command = "finish" }))
			t.expect(
				has(
					why,
					`finish: this agy session runs {OTHER}, and code for c0010 runs on gemini-4-hydrogen-high`
				)
			).toBe(true)
			t.expect(has(why, "./zn dispatch z-code R0001 --cli agy")).toBe(true)
			t.expect(has(why, "nothing is committed")).toBe(true)
			t.expect(has(why, "starts from the changes there")).toBe(true)
			local claim =
				G.check(facts({ session = OTHER, command = "status-preparing", id = "f0459", raft = NONE }))
			t.expect(has(claim, "./zn dispatch z-design f0459 --cli agy")).toBe(true)
			t.expect(has(claim, "nothing is claimed")).toBe(true)
			-- status prepared passes on the edge's words (modelcmd.handOffFirst): what to do first, or why it cannot be done
			local prepared = G.check(facts({
				session = OTHER,
				command = "status-prepared",
				id = "f0459",
				raft = NONE,
				handOff = 'commit what prep-x holds (git -C /w add -A && git -C /w commit -m "f0459: draft before the hand-off"), give the claim back with ./zn status f0459 new, then ',
				worktree = "prep-x",
			}))
			t.expect(
				has(
					prepared,
					"give the claim back with ./zn status f0459 new, then run ./zn dispatch z-design f0459 --cli agy: the step works in prep-x and starts from what it holds"
				)
			).toBe(true)
			t.expect(has(prepared, "if another worker claims f0459 in between, the step stops at its claim"))
				.toBe(true)
			local held = G.check(facts({
				session = OTHER,
				command = "status-prepared",
				id = "f0459",
				raft = NONE,
				blocked = "f0459 is claimed on origin/main (preparing-a-b-c) and prep-x, where a dispatched z-design works, does not hold that claim",
			}))
			t.expect(has(held, "does not hold that claim")).toBe(true)
			t.expect(has(held, "run ./zn dispatch")).toBe(false)
			local rafting =
				G.check(facts({ session = OTHER, command = "status-raft-prepared", id = "R0001" }))
			t.expect(has(rafting, "raft for R0001")).toBe(true)
			t.expect(has(rafting, "./zn dispatch z-raft R0001 --cli agy")).toBe(true)
			local answer = G.check(facts({ session = OTHER, command = "commit-code-review", id = "R0001" }))
			t.expect(has(answer, "final-answer for R0001")).toBe(true)
			t.expect(has(answer, "./zn dispatch z-code R0001 --cli agy")).toBe(true)
		end
	)

	it(
		"AC6: a final review's file passes, with --phase code-review, on the model the dispatcher recorded for it on any CLI, and each refusal names its own way out",
		function()
			local base = {
				command = "commit-final-review",
				id = "R0001",
				expected = "gemini-4-argon-high",
				phase = "code-review",
				review = "final-review-001",
			}
			-- design-review-002 F3: a reviewer the dispatcher ran on another CLI is the record's, not agy's table's
			local claude = facts(base)
			claude.recorded = "claude-opus-5-5"
			claude.flag = "claude-opus-5-5"
			t.expect(G.check(claude)).toBe(nil)
			local agyReview = facts(base)
			agyReview.recorded = "gemini-4-argon-high"
			agyReview.flag = "gemini-4-argon-high"
			t.expect(G.check(agyReview)).toBe(nil)
			-- no record: remove the file (a further review is refused while it is there), then the dispatch
			local noRecord = facts(base)
			noRecord.flag = "gemini-4-argon-high"
			local why = G.check(noRecord)
			t.expect(
				has(
					why,
					"no dispatched review recorded final-review-001: remove the file, then run ./zn dispatch zz-review R0001 --mode final --cli agy"
				)
			).toBe(true)
			-- a record and another --model: the record's model is the way out
			local wrongFlag = facts(base)
			wrongFlag.recorded = "claude-opus-5-5"
			wrongFlag.flag = "gemini-4-neon-high"
			t.expect(has(G.check(wrongFlag), "commit it with --model claude-opus-5-5")).toBe(true)
			-- another phase: the review's file is refused, whatever the record says
			local build = facts(base)
			build.phase = "build"
			build.recorded = "claude-opus-5-5"
			build.flag = "claude-opus-5-5"
			t.expect(has(G.check(build), "is committed with --phase code-review --model claude-opus-5-5"))
				.toBe(true)
			-- another phase and no record: the removal is named at once (design-review-003 F5)
			local bareBuild = facts(base)
			bareBuild.phase = "build"
			t.expect(
				has(
					G.check(bareBuild),
					"no dispatched review recorded it: remove the file, then run ./zn dispatch zz-review R0001 --mode final --cli agy"
				)
			).toBe(true)
			-- a session on the review's own model files it itself
			local own = facts(base)
			own.session = "gemini-4-argon-high"
			t.expect(G.check(own)).toBe(nil)
		end
	)

	it(
		"AC6: on a layer branch the layer issue's model and the raft's both pass, and a refusal names both",
		function()
			local layer = facts({
				command = "commit-build",
				id = "f0001",
				raft = "R0001",
				expected = "gemini-3.8-flash-high",
				also = "gemini-4-hydrogen-high",
			})
			layer.session = "gemini-3.8-flash-high"
			t.expect(G.check(layer)).toBe(nil)
			layer.session = "gemini-4-hydrogen-high"
			t.expect(G.check(layer)).toBe(nil)
			layer.session = OTHER
			t.expect(
				has(
					G.check(layer),
					"code for f0001 runs on gemini-3.8-flash-high (the layer's) or gemini-4-hydrogen-high (the raft's)"
				)
			).toBe(true)
		end
	)

	it(
		"AC6: an answer, trace or fix is dispatched as its writer's step, and a z-design or z-raft step's claim is given back first",
		function()
			t.expect(G.dispatchLine("trace", "R0001", "R0001")).toBe("./zn dispatch z-code R0001 --cli agy")
			t.expect(G.dispatchLine("fix", "c0010", "R0001")).toBe("./zn dispatch z-code R0001 --cli agy")
			t.expect(G.dispatchLine("design-answer", "f0459", nil))
				.toBe("./zn dispatch z-design f0459 --cli agy")
			t.expect(G.giveBack("design", "f0459", nil)).toBe("./zn status f0459 new")
			t.expect(G.giveBack("design-answer", "f0459", nil)).toBe("./zn status f0459 new")
			t.expect(G.giveBack("raft", "R0001", "R0001")).toBe("./zn release R0001")
			t.expect(G.giveBack("code", "c0010", "R0001")).toBe(nil)
			t.expect(G.giveBack("final-review", "R0001", "R0001")).toBe(nil)
			local rafting = G.check(facts({
				session = OTHER,
				command = "status-raft-prepared",
				id = "R0001",
				handOff = "give the claim back with ./zn release R0001, then ",
				worktree = "raft-r0001",
			}))
			t.expect(
				has(
					rafting,
					"give the claim back with ./zn release R0001, then run ./zn dispatch z-raft R0001 --cli agy"
				)
			).toBe(true)
			t.expect(has(rafting, "the step works in raft-r0001")).toBe(true)
		end
	)

	it(
		"AC6: the review file a commit adds and the model the dispatcher recorded for it are read exactly",
		function()
			local porcelain = table.concat({
				" M pickman/src/x.luau",
				"?? .trackers/z-nile/rafts/active/R0001/final-review-002.md",
			}, "\n")
			t.expect(G.addedReview(porcelain)).toBe("final-review-002")
			t.expect(G.addedReview("A  .trackers/z-nile/rafts/active/R0001/final-review-003.md"))
				.toBe("final-review-003")
			t.expect(G.addedReview(" M .trackers/z-nile/rafts/active/R0001/final-review-002.md")).toBe(nil)
			t.expect(G.addedReview("?? .trackers/z-nile/rafts/active/R0001/final-refute-002.md")).toBe(nil)
			local lines = {
				{
					kind = "row",
					phase = "code-review",
					id = "R0001",
					subject = "final-review-001",
					model = "m1",
				},
				{
					kind = "row",
					phase = "code-review",
					id = "R0001",
					subject = "final-review-002 (same model)",
					model = "m2",
				},
				{ kind = "row", phase = "build", id = "R0001", subject = "final-review-002", model = "m3" },
				{
					kind = "row",
					phase = "code-review",
					id = "R0009",
					subject = "final-review-002",
					model = "m4",
				},
				{
					kind = "row",
					phase = "code-review",
					id = "R0001",
					subject = "final-review-0021",
					model = "m5",
				},
			}
			t.expect(G.recordedModel(lines, "R0001", "final-review-002")).toBe("m2")
			t.expect(G.recordedModel(lines, "R0001", "final-review-001")).toBe("m1")
			t.expect(G.recordedModel(lines, "R0001", "final-review-003")).toBe(nil)
		end
	)

	it(
		"AC6: a transcript that cannot be read refuses with the reader's reason and no dispatch line",
		function()
			local why = G.check(
				facts({ session = NONE, sessionWhy = "agy's transcript.jsonl names no model yet (x)" })
			)
			t.expect(has(why, "names no model")).toBe(true)
			t.expect(has(why, "./zn dispatch")).toBe(false)
		end
	)

	it(
		"AC6: an activity agy cannot deliver at all refuses with the waiting line, not a dispatch line",
		function()
			local why = G.check(facts({
				expected = NONE,
				expectedWhy = "agy cannot deliver final-review/risky (ultra): x; waiting for a worker with final-review/risky (ultra: claude)",
			}))
			t.expect(has(why, "waiting for a worker with")).toBe(true)
			t.expect(has(why, "./zn dispatch")).toBe(false)
		end
	)

	it(
		"AC6: every other CLI, a dispatched step and a terminal run as before; agy's variable beside another's refuses",
		function()
			for _, cli in { "claude", "grok", "kimi" } do
				t.expect(G.check(facts({ cli = cli, session = "other", sessionWhy = "x" }))).toBe(nil)
			end
			local agentWhy = G.check(facts({ cli = "agent", session = "other" }))
			t.expect(has(agentWhy, "this agent session runs other")).toBe(true)
			t.expect(has(agentWhy, "--cli agent")).toBe(true)
			t.expect(G.check(facts({ cli = NONE, session = NONE, sessionWhy = "x" }))).toBe(nil)
			t.expect(G.check(facts({ dispatched = true, session = OTHER }))).toBe(nil)
			t.expect(G.check(facts({ dispatched = true, cli = NONE, clash = "x and y are both set" })))
				.toBe(nil)
			local clash = G.check(facts({
				cli = NONE,
				clash = "CLAUDE_CODE_SESSION_ID and ANTIGRAVITY_CONVERSATION_ID are both set",
			}))
			t.expect(has(clash, "are both set")).toBe(true)
		end
	)

	it("AC6: the expected model is what ./zn model resolves for the activity at the item's level", function()
		-- Structural invariants on root .models.toml (c0494 override: no exact root model-string pins)
		local l = {
			models.parse(
				fs.readFile(
					`{(string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))}/.models.toml`
				),
				".models.toml"
			),
		}
		models.config(l)
		local acts = table.clone(models.ACTIVITIES)
		for _, a in { "design-answer", "final-answer", "trace", "fix" } do
			table.insert(acts, a)
		end
		for _, act in acts do
			for _, lvl in { "easy", "normal", "risky" } do
				local spec, why = M.expected(l, "agy", act, lvl, {}, nil)
				local want = models.resolveReview(l, "agy", act, lvl :: any, {}, nil)
				t.expect(why).toBe(nil)
				t.expect(spec ~= nil and want ~= nil and spec.model == want.model).toBe(true)
			end
		end
		-- a session on another configured agy model never filters a delegated activity
		local designRisky = M.expected(l, "agy", "design", "risky", {}, nil)
		local otherSession: string? = nil
		for _, m in models.modelsOf(l, "agy") do
			if m ~= designRisky.model then
				otherSession = m
				break
			end
		end
		t.expect(otherSession ~= nil).toBe(true)
		t.expect((M.expected(l, "agy", "design", "risky", {}, otherSession)).model).toBe(designRisky.model)
		-- an activity no dispatch step delivers is filtered by the session, and its refusal is the waiting line
		local ideaChallenge =
			models.resolveReview(l, "agy", "idea-challenge", "normal", {}, nil) :: models.Spec
		local wrongForIdea: string? = nil
		for _, m in models.modelsOf(l, "agy") do
			if m ~= ideaChallenge.model then
				wrongForIdea = m
				break
			end
		end
		t.expect(wrongForIdea ~= nil).toBe(true)
		local none, waiting = M.expected(l, "agy", "idea-challenge", "normal", {}, wrongForIdea)
		t.expect(none).toBe(nil)
		t.expect(has(waiting, "waiting for a worker with idea-challenge/normal")).toBe(true)

		-- Exact-string pins kept on a synthetic fixture TOML
		local synth = {
			models.parse(
				[[
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]],
				".models.toml"
			),
		}
		t.expect((M.expected(synth, "agy", "code", "normal", {}, nil)).model).toBe("gemini-4-hydrogen-high")
		t.expect((M.expected(synth, "agy", "code", "risky", {}, nil)).model).toBe("gemini-4-neon-high")
		t.expect((M.expected(synth, "agy", "code", "easy", {}, nil)).model).toBe("gemini-4-hydrogen-medium")
		t.expect((M.expected(synth, "agy", "final-answer", "normal", {}, nil)).model)
			.toBe("gemini-4-hydrogen-high")
		t.expect((M.expected(synth, "agy", "final-review", "normal", {}, nil)).model)
			.toBe("gemini-4-carbon-medium")
		t.expect((M.expected(synth, "agy", "raft", "easy", {}, nil)).model).toBe("gemini-4-hydrogen-medium")
		t.expect((M.expected(synth, "agy", "design", "risky", {}, "gemini-4-hydrogen-high")).model)
			.toBe("gemini-4-neon-high")
		local sNone, sWaiting =
			M.expected(synth, "agy", "idea-challenge", "normal", {}, "gemini-4-hydrogen-high")
		t.expect(sNone).toBe(nil)
		t.expect(has(sWaiting, "waiting for a worker with idea-challenge/normal")).toBe(true)
	end)

	it(
		"AC6: agy hands on only the activities a dispatch step delivers, and no other CLI hands any on",
		function()
			for _, activity in
				{
					"design",
					"design-review",
					"raft",
					"raft-review",
					"code",
					"final-review",
					"final-answer",
					"design-answer",
					"trace",
					"fix",
				}
			do
				t.expect(MO.delegated("agy", activity)).toBe(true)
			end
			for _, activity in { "idea", "idea-challenge", "approve" } do
				t.expect(MO.delegated("agy", activity)).toBe(false)
			end
			for _, cli in { "claude", "grok", "kimi" } do
				t.expect(MO.delegated(cli, "code")).toBe(false)
			end
			t.expect(MO.delegated("agent", "code")).toBe(true)
			t.expect(MO.delegated("agent", "idea")).toBe(false)
			t.expect(MO.delegated("agent", "approve")).toBe(false)
		end
	)
end)
