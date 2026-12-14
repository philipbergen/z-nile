--!strict
-- f0421 step 8b (the capability filter in `work next`): a worker is handed an activity only when its CLI can deliver the model
-- that activity needs at the unit's risk level. Pure: a fixture config (the design's seed, here as text), facts in, answers out.
--   - a unit whose next activity the worker's CLI lacks is skipped for one it can do, and stays in the facts (a dependent never
--     reads it as landed);
--   - when every unit open to it needs what its CLI lacks, the answer is a wait that starts `waiting for a worker with `
--     (work.WAITING, the words ./zn model's exit 1 prints too) and the z-work skill matches that same constant;
--   - a worker that cannot be named (nil capability) gets what it always got.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local work = require("@znile/engine/work")
local workcan = require("@znile/engine/workcan")
local workerlive = require("@znile/engine/workerlive")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string?, needle: string): boolean
	return string.find(text or "", needle, 1, true) ~= nil
end

-- f0459: an agy session's model is read from its transcript.jsonl: a conversation under .cache whose last finished model
-- step names `model` (no transcript when nil). The environment names agy by its conversation.
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local CONV = "f0459-work-can"
local function agyOn(model: string?): { [string]: string }
	local dir = `{HERE}/.cache/f0459-work-can-agy/{model or "none"}`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	process.exec("rm", { "-rf", dir })
	fs.writeDir(logs)
	if model ~= nil then
		fs.writeFile(
			`{logs}/transcript.jsonl`,
			`\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n`
		)
	end
	return { ANTIGRAVITY_APP_DATA_DIR = dir, ANTIGRAVITY_CONVERSATION_ID = CONV }
end

-- A fixture configuration: claude has all four aliases, grok only light, kimi only heavy (an invented fixture, not the seed).
local CONFIG = [[
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "xhigh" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "light"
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
max_tokens = 2000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]]

local LAYERS = { models.parse(CONFIG, ".models.toml") }

local function cap(cli: string): work.Capability
	return workcan.of(LAYERS, cli)
end

local function raft(id: string, over: { [string]: any }?): work.RaftFact
	local r: work.RaftFact = {
		id = id,
		title = id,
		where = "backlog",
		status = "prepared",
		designReady = true,
		depsMet = true,
		questions = false,
		issues = {},
		layers = {},
		holder = "",
		since = "",
		stacked = false,
		finalReview = "none",
		trace = false,
		traceOk = false,
		root = ".trackers/z-nile",
	}
	for k, v in (over or {}) :: { [string]: any } do
		(r :: any)[k] = v
	end
	return r
end

-- An active raft whose one layer is finished and stacked, with its trace: its next action is the final review, round 1
-- (c0458: there is no per-layer code review).
local function reviewable(id: string, ticket: string, over: { [string]: any }?): work.RaftFact
	local r = raft(id, {
		where = "active",
		issues = { ticket },
		layers = {
			{
				position = 1,
				issue = ticket,
				name = `{id}/1/{ticket}`,
				commits = 3,
				onlyStart = false,
				finished = true,
			},
		},
		stacked = true,
		trace = true,
	})
	for k, v in (over or {}) :: { [string]: any } do
		(r :: any)[k] = v
	end
	return r
end

local function issue(id: string, over: { [string]: any }?): work.IssueFact
	local i: work.IssueFact = {
		id = id,
		root = ".trackers/z-nile",
		status = "new",
		raft = "",
		designReady = false,
		sized = false,
		deps = {},
		draftBlock = "",
	}
	for k, v in (over or {}) :: { [string]: any } do
		(i :: any)[k] = v
	end
	return i
end

return t.spec("f0421 step 8b: the capability filter of work next", function(it)
	it("models.waiting is the one wording: the need and the CLIs that deliver it", function()
		t.expect(models.waiting(LAYERS, "final-review", "normal"))
			.toBe("final-review/normal (heavy: claude, kimi)")
		t.expect(models.waiting(LAYERS, "final-review", "risky")).toBe("final-review/risky (ultra: claude)")
	end)

	it(
		"a worker whose CLI lacks the next activity of the only unit waits, naming activity, unit and need",
		function()
			local d = work.decide({
				asked = "R0100",
				rafts = { reviewable("R0100", "c0100") },
				issues = { issue("c0100", { status = "active", raft = "R0100" }) },
				capable = cap("grok"),
			})
			t.expect(d.action).toBe("wait")
			t.expect(d.owed).toBe(nil)
			t.expect(string.sub(d.why, 1, #work.WAITING)).toBe(work.WAITING)
			t.expect(has(d.why, "final-review/normal (heavy: claude, kimi)")).toBe(true)
			t.expect(has(d.why, "R0100")).toBe(true)
			t.expect(has(d.why, "grok")).toBe(true)
			t.expect(has(d.why, "is not landed yet:")).toBe(false) -- never the Stops text: the person owes nothing
			-- the same raft on a CLI that has heavy is handed the review
			local ok = work.decide({
				asked = "R0100",
				rafts = { reviewable("R0100", "c0100") },
				issues = { issue("c0100", { status = "active", raft = "R0100" }) },
				capable = cap("claude"),
			})
			t.expect(ok.action).toBe("final-review")
		end
	)

	it(
		"f0459 agy (the repository's own table): every agy session is handed each review it delivers on any of its models (c0458: final reviews by level)",
		function()
			local root = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(root)
			local revNorm = (models.resolveActivity(root, "agy", "final-review", "normal") :: models.Spec).model
			local ultra = (models.resolveActivity(root, "agy", "final-review", "risky") :: models.Spec).model
			local approve = (models.resolveActivity(root, "agy", "approve", "normal") :: models.Spec).model
			local allAgy = models.modelsOf(root, "agy")
			t.expect(#allAgy >= 2).toBe(true)
			local nonApprove = if ultra ~= approve
				then ultra
				elseif allAgy[1] ~= approve then allAgy[1]
				else allAgy[2]

			local revCap = workcan.of(root, "agy", revNorm)
			local normal = work.decide({
				asked = "R0100",
				rafts = { reviewable("R0100", "c0100") },
				issues = { issue("c0100", { status = "active", raft = "R0100" }) },
				capable = revCap,
			})
			t.expect(normal.action).toBe("final-review")
			-- a risky raft's final review is ultra: a review.heavy session hands it to ./zn dispatch, so it is handed it
			local risky = work.decide({
				asked = "R0300",
				rafts = { reviewable("R0300", "c0300", { level = "risky" }) },
				issues = { issue("c0300", { status = "active", raft = "R0300", level = "risky" }) },
				capable = revCap,
			})
			t.expect(risky.action).toBe("final-review")
			local otherCap = workcan.of(root, "agy", nonApprove)
			local otherNormal = work.decide({
				asked = "R0100",
				rafts = { reviewable("R0100", "c0100") },
				issues = { issue("c0100", { status = "active", raft = "R0100" }) },
				capable = otherCap,
			})
			t.expect(otherNormal.action).toBe("final-review")
			-- an activity with no dispatch step stays on the session's own model: approve runs on agy's heavy model
			t.expect(has(otherCap.lacks("approve", "normal"), `agy running {approve}`)).toBe(true)
			t.expect(workcan.of(root, "agy", approve).lacks("approve", "normal")).toBe(nil)
			-- an easy raft's final review is light: the review.heavy session hands it on
			local revEasy = work.decide({
				asked = "R0400",
				rafts = { reviewable("R0400", "c0400", { level = "easy" }) },
				issues = { issue("c0400", { status = "active", raft = "R0400", level = "easy" }) },
				capable = revCap,
			})
			t.expect(revEasy.action).toBe("final-review")
		end
	)

	it(
		"answering a review is the writer's activity, not the reviewer's: a worker that can code is handed it",
		function()
			local d = work.decide({
				asked = "R0100",
				rafts = { reviewable("R0100", "c0100", { finalReview = "open", finalRound = 1 }) },
				issues = { issue("c0100", { status = "active", raft = "R0100" }) },
				capable = cap("grok"), -- grok has light: code/normal
			})
			t.expect(d.action).toBe("final-review")
		end
	)

	it(
		"an unnamed pick skips the unit it cannot do for one it can, and the skipped one stays a fact",
		function()
			local issues = {
				issue("c0090"), -- design/normal: light
				issue("c0095", { level = "risky" }), -- design/risky: heavy
				issue("c0099", { deps = { "c0090" }, status = "prepared", designReady = true, sized = true }),
			}
			local claude =
				work.decide({ rafts = {}, issues = issues, session = "s", capable = cap("claude") })
			t.expect(claude.ticket).toBe("c0090")
			local kimi = work.decide({ rafts = {}, issues = issues, session = "s", capable = cap("kimi") })
			t.expect(kimi.ticket).toBe("c0095") -- kimi has heavy only
			t.expect(kimi.action).toBe("draft")
			-- a risky design grok lacks (heavy) with a dependent grok CAN raft (raft/normal is light): the dependent is never
			-- handed out as if the skipped one had landed
			local fact = work.decide({
				rafts = {},
				issues = {
					issue("c0090", { level = "risky" }),
					issue(
						"c0099",
						{ deps = { "c0090" }, status = "prepared", designReady = true, sized = true }
					),
				},
				session = "s",
				capable = cap("grok"),
			})
			t.expect(fact.action).toBe("wait")
			t.expect(fact.ticket).toBe("c0090")
			-- c0099 depends on the skipped c0090: it is never handed out as if c0090 had landed
			local grok = work.decide({
				rafts = {},
				issues = { issues[1], issues[3] },
				session = "s",
				capable = cap("kimi"),
			})
			t.expect(grok.action).toBe("wait")
			t.expect(grok.ticket ~= "c0099").toBe(true)
		end
	)

	it("when every unit needs what the CLI lacks, an unnamed worker waits with the same words", function()
		local d = work.decide({
			rafts = {},
			issues = { issue("c0090"), issue("c0091") },
			session = "s",
			capable = cap("kimi"),
		})
		t.expect(d.action).toBe("wait")
		t.expect(string.sub(d.why, 1, #work.WAITING)).toBe(work.WAITING)
		t.expect(has(d.why, "design/normal (light: claude, grok)")).toBe(true)
		t.expect(has(d.why, "c0090")).toBe(true)
		t.expect(d.ticket).toBe("c0090")
		t.expect(work.report({ rafts = {}, issues = {}, session = "s" }, d)).toBe(work.say(d))
	end)

	it("with no capability nothing changes", function()
		local d = work.decide({ rafts = {}, issues = { issue("c0090") }, session = "s" })
		t.expect(d.action).toBe("draft")
	end)

	it("a skipped unit of a named raft's closure goes to the unit that can be worked", function()
		local dep = reviewable("R0090", "c0090") -- its next action is a review: heavy
		local top = raft("R0100", { issues = { "c0100" }, outside = { "c0090", "c0080" }, depsMet = false })
		local other = reviewable("R0080", "c0080", { finalReview = "open", finalRound = 1 }) -- an answer: code
		local issues = {
			issue("c0080", { status = "active", raft = "R0080" }),
			issue("c0090", { status = "active", raft = "R0090" }),
			issue("c0100", { status = "prepared", raft = "R0100", deps = { "c0090", "c0080" } }),
		}
		local d = work.decide({
			asked = "R0100",
			rafts = { top, dep, other },
			issues = issues,
			capable = cap("grok"),
		})
		t.expect(d.raft).toBe("R0080")
		-- when R0080 needs a review as well, nothing is left that grok can deliver: the wait names both, and R0100 stays blocked
		local second = reviewable("R0080", "c0080")
		local d2 = work.decide({
			asked = "R0100",
			rafts = { top, dep, second },
			issues = issues,
			capable = cap("grok"),
		})
		t.expect(d2.action).toBe("wait")
		t.expect(string.sub(d2.why, 1, #work.WAITING)).toBe(work.WAITING)
		t.expect(has(d2.why, "R0080")).toBe(true)
		t.expect(has(d2.why, "R0090")).toBe(true)
		t.expect(has(d2.why, "final-review/normal (heavy: claude, kimi)")).toBe(true)
		t.expect(has(d2.why, "grok cannot deliver it")).toBe(true)
		t.expect(d2.raft).toBe("R0100")
	end)

	it(
		"the next blocker (documents f0420 behaviour): an unnamed reviewer is not offered a raft another account's durable claim holds",
		function()
			-- grok built R0100 and asked again: its live claim is given up, and the review waits for a CLI with heavy. A claude worker
			-- that names the raft is handed the review (the named walk ignores who holds it), but one that asks with no raft is
			-- offered only the raft its own author holds, and the durable claim says grok's author. The filter works for a named
			-- raft; for an unnamed pick the raft must be released per activity (f0420 step 5) before the reviewer is ever offered it.
			local r = reviewable("R0100", "c0100", { holder = "Grok Worker <g@h>" })
			local issues = { issue("c0100", { status = "active", raft = "R0100" }) }
			local named = work.decide({
				asked = "R0100",
				rafts = { r },
				issues = issues,
				author = "Claude Worker <c@h>",
				capable = cap("claude"),
			})
			t.expect(named.action).toBe("final-review")
			local unnamed = work.decide({
				rafts = { r },
				issues = issues,
				author = "Claude Worker <c@h>",
				session = "s",
				capable = cap("claude"),
			})
			t.expect(unnamed.action ~= "final-review").toBe(true)
			-- and the same raft is offered to the author who holds it
			local holder = work.decide({
				rafts = { r },
				issues = issues,
				author = "Grok Worker <g@h>",
				session = "s",
				capable = cap("claude"),
			})
			t.expect(holder.action).toBe("final-review")
			-- the filter is what keeps grok, the holder, from being handed the review it cannot run
			local grok = work.decide({
				rafts = { r },
				issues = issues,
				author = "Grok Worker <g@h>",
				session = "s",
				capable = cap("grok"),
			})
			t.expect(grok.action).toBe("wait")
			t.expect(has(grok.why, "final-review/normal")).toBe(true)
		end
	)

	it(
		"a spec of the skill: z-work says what the wait is and what to do, with the engine's own words",
		function()
			local skill = fs.readFile(`{TOP}/z-nile/skills/z-work/SKILL.md`)
			t.expect(has(skill, work.WAITING)).toBe(true)
			t.expect(has(skill, "does not clear by itself")).toBe(true)
		end
	)

	it(
		"workerlive.capability names the worker's CLI from the environment, and never under dispatch",
		function()
			local function layersOf(): { any }?
				return LAYERS
			end
			local grok = workerlive.capability({ ZN_CLI = "grok" }, layersOf)
			t.expect(grok ~= nil).toBe(true)
			t.expect((grok :: work.Capability).cli).toBe("grok")
			t.expect((workerlive.capability({ ZN_CLI = "grok", ZN_DISPATCH = "1" }, layersOf))).toBe(nil)
			t.expect((workerlive.capability({}, layersOf))).toBe(nil) -- no CLI can be told: no filter
			t.expect((workerlive.capability({ ZN_CLI = "grok" }, function()
				return nil
			end))).toBe(nil) -- the file cannot be read: no filter
		end
	)

	it(
		"work status names a unit no registered worker can deliver, and the kind of worker it waits for",
		function()
			local r = reviewable("R0100", "c0100")
			local workers = { { id = "grok-1@h", cli = "grok", can = models.canList(LAYERS, "grok") } }
			local lines = workcan.waitingFor(
				{ r },
				workers,
				function(a: string, l: "easy" | "normal" | "risky"): string
					return models.waiting(LAYERS, a, l)
				end
			)
			t.expect(#lines).toBe(1)
			t.expect(lines[1])
				.toBe("R0100: waiting for a worker with final-review/normal (heavy: claude, kimi)")
			local both =
				{ workers[1], { id = "claude-2@h", cli = "claude", can = models.canList(LAYERS, "claude") } }
			t.expect(
				#workcan.waitingFor({ r }, both, function(a: string, l: "easy" | "normal" | "risky"): string
					return models.waiting(LAYERS, a, l)
				end)
			)
				.toBe(0)
			t.expect(#workcan.waitingFor({ r }, {}, function(): string
				return ""
			end)).toBe(0) -- no worker registered: nothing is said to wait
		end
	)

	it("work.WAITING is the literal the skill and ./zn model print", function()
		t.expect(work.WAITING).toBe("waiting for a worker with ")
	end)

	it(
		"c0458 E3: a raft of one easy and two normal tickets has its final review at normal (heavy)",
		function()
			-- the raft's level is its highest member's (rounds.highest), as workread sets it: normal
			local layers = {}
			for n, id in { "c0500", "c0501", "c0502" } do
				table.insert(layers, {
					position = n,
					issue = id,
					name = `R0500/{n}/{id}`,
					commits = 2,
					onlyStart = false,
					finished = true,
				})
			end
			local r = reviewable(
				"R0500",
				"c0500",
				{ level = "normal", issues = { "c0500", "c0501", "c0502" }, layers = layers }
			)
			local members = {
				issue("c0500", { status = "active", raft = "R0500", level = "easy" }),
				issue("c0501", { status = "active", raft = "R0500", level = "normal" }),
				issue("c0502", { status = "active", raft = "R0500", level = "normal" }),
			}
			local d = work.decide({ asked = "R0500", rafts = { r }, issues = members, capable = cap("kimi") })
			t.expect(d.action).toBe("final-review") -- kimi has heavy only: final-review/normal is heavy
			local _, _, level = work.activityOf({ rafts = { r }, issues = members }, d)
			t.expect(level).toBe("normal")
			local grok =
				work.decide({ asked = "R0500", rafts = { r }, issues = members, capable = cap("grok") })
			t.expect(grok.action).toBe("wait") -- grok has light only: not the easy member's level
			t.expect(has(grok.why, "final-review/normal (heavy: claude, kimi)")).toBe(true)
		end
	)

	it("a raft's own level is the level it is judged at: risky review needs ultra", function()
		local risky = reviewable("R0300", "c0300", { level = "risky" })
		local issues = { issue("c0300", { status = "active", raft = "R0300", level = "risky" }) }
		-- kimi has heavy only: a normal review (heavy) is handed, a risky one (ultra) waits
		local normal = work.decide({
			asked = "R0300",
			rafts = { reviewable("R0300", "c0300") },
			issues = issues,
			capable = cap("kimi"),
		})
		t.expect(normal.action).toBe("final-review")
		local d = work.decide({ asked = "R0300", rafts = { risky }, issues = issues, capable = cap("kimi") })
		t.expect(d.action).toBe("wait")
		t.expect(has(d.why, "final-review/risky (ultra: claude)")).toBe(true)
	end)

	it("more lacking units than any counter: the last decision is checked too (finding 1)", function()
		local issues: { work.IssueFact } = {}
		for n = 1000, 1069 do
			table.insert(issues, issue(`c{n}`))
		end
		local d = work.decide({ rafts = {}, issues = issues, session = "s", capable = cap("kimi") })
		t.expect(d.action).toBe("wait")
		t.expect(string.sub(d.why, 1, #work.WAITING)).toBe(work.WAITING)
	end)

	it("a named raft: a unit held by another worker leads, the lacking unit follows (finding 4)", function()
		local held = reviewable("R0090", "c0090", { finalReview = "open", finalRound = 1 })
		local lacks = reviewable("R0080", "c0080")
		local top = raft("R0100", { issues = { "c0100" }, outside = { "c0090", "c0080" }, depsMet = false })
		local d = work.decide({
			asked = "R0100",
			rafts = { top, held, lacks },
			issues = {
				issue("c0080", { status = "active", raft = "R0080" }),
				issue("c0090", { status = "active", raft = "R0090" }),
				issue("c0100", { status = "prepared", raft = "R0100", deps = { "c0090", "c0080" } }),
			},
			claims = { R0090 = "claude-7@h" },
			capable = cap("grok"),
		})
		t.expect(d.action).toBe("wait")
		t.expect(has(d.why, "R0090 is held by claude-7@h")).toBe(true)
		t.expect(has(d.why, work.WAITING .. "final-review/normal")).toBe(true)
		t.expect(string.sub(d.why, 1, #work.WAITING) ~= work.WAITING).toBe(true) -- it clears by itself: not the stop
	end)

	it("ready hands out the raft only to a CLI that can build it (finding 7)", function()
		local r = raft("R0200", { issues = { "c0200" } })
		local issues =
			{ issue("c0200", { raft = "R0200", status = "prepared", designReady = true, sized = true }) }
		local claude = work.decide({ rafts = { r }, issues = issues, session = "s", capable = cap("claude") })
		t.expect(claude.action).toBe("ready")
		local kimi = work.decide({ rafts = { r }, issues = issues, session = "s", capable = cap("kimi") })
		t.expect(kimi.action).toBe("wait") -- code/normal is light, which kimi lacks
		t.expect(has(kimi.why, "code/normal (light: claude, grok)")).toBe(true)
	end)

	it("the whole action-to-activity map (findings 5, 6, 7)", function()
		local function of(action: string, raftId: string, ticket: string, rafts: { work.RaftFact }?)
			local d: work.Decision = { raft = raftId, layer = "", ticket = ticket, action = action, why = "" }
			local activity = work.activityOf({ rafts = rafts or {}, issues = {} }, d)
			return activity
		end
		local R = raft("R0001", { where = "active" })
		local function states(field: string, value: string, action: string): string?
			local r = raft("R0001", { where = "active" });
			(r :: any)[field] = value
			return of(action, "R0001", "", { r })
		end
		t.expect(of("draft", "", "c1")).toBe("design")
		t.expect(of("rafting", "", "c1")).toBe("raft")
		t.expect(of("implement", "R0001", "c1", { R })).toBe("code")
		t.expect(of("finish", "R0001", "c1", { R })).toBe("code")
		t.expect(of("trace", "R0001", "", { R })).toBe("code")
		t.expect(of("review", "R0001", "", { R })).toBe(nil) -- c0458: no code review action is left
		t.expect(of("final-review", "R0001", "", { R })).toBe("final-review")
		t.expect(of("ready", "R0001", "", { R })).toBe("code")
		t.expect(of("ready", "", "c1")).toBe("code")
		t.expect(of("fix", "R0001", "", { R })).toBe("raft")
		t.expect(of("fix", "R0001", "c1", { R })).toBe("design")
		t.expect(of("fix", "", "c1")).toBe(nil)
		for _, mechanical in { "restack", "resume", "release", "done", "wait", "none", "end" } do
			t.expect(of(mechanical, "R0001", "", { R })).toBe(nil)
		end
		for _, state in { "open", "malformed", "rule" } do
			t.expect(states("finalReview", state, "final-review")).toBe("code")
		end
		t.expect(states("finalReview", "due", "final-review")).toBe("final-review")
	end)

	it("a member that is new and needs z-design waits for a CLI with design (finding 5)", function()
		local r = raft("R0200", { issues = { "c0200" }, designReady = false })
		local d = work.decide({
			asked = "R0200",
			rafts = { r },
			issues = { issue("c0200", { raft = "R0200", status = "new", level = "risky" }) },
			capable = cap("kimi"), -- design/risky is heavy: kimi has it
		})
		t.expect(d.action).toBe("fix")
		local g = work.decide({
			asked = "R0200",
			rafts = { r },
			issues = { issue("c0200", { raft = "R0200", status = "new", level = "risky" }) },
			capable = cap("grok"),
		})
		t.expect(g.action).toBe("wait")
		t.expect(has(g.why, "design/risky (heavy: claude, kimi)")).toBe(true)
	end)

	it(
		"f0421, f0459: a worker whose CLI runs several models is filtered by the model its transcript names, less what it hands on",
		function()
			local root = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(root)
			local function layersOf(): { any }?
				return root
			end
			local allAgy = models.modelsOf(root, "agy")
			t.expect(#allAgy >= 2).toBe(true)
			local ideaModel = (models.resolveActivity(root, "agy", "idea", "normal") :: models.Spec).model
			local codeNorm = (models.resolveActivity(root, "agy", "code", "normal") :: models.Spec).model
			local revNorm = (models.resolveActivity(root, "agy", "final-review", "normal") :: models.Spec).model
			local approveModel = (models.resolveActivity(root, "agy", "approve", "normal") :: models.Spec).model
			local nonIdea = if codeNorm ~= ideaModel
				then codeNorm
				elseif allAgy[1] ~= ideaModel then allAgy[1]
				else allAgy[2]
			local nonIdeaRev = if revNorm ~= ideaModel then revNorm else nonIdea

			-- no conversation named: nothing is handed over, and the one plain line says why
			local bare = workerlive.capability({ ZN_CLI = "agy" }, layersOf)
			t.expect(bare ~= nil).toBe(true)
			t.expect(has(bare.lacks("code", "normal"), "agy runs more than one model")).toBe(true)
			t.expect(has(bare.lacks("code", "normal"), "ANTIGRAVITY_CONVERSATION_ID is not set")).toBe(true)
			local coder = workerlive.capability(agyOn(nonIdea), layersOf)
			t.expect(coder.lacks("code", "easy")).toBe(nil)
			t.expect(coder.lacks("code", "normal")).toBe(nil)
			t.expect(coder.lacks("code", "risky")).toBe(nil)
			-- a review runs on agy's review.heavy, which this session hands to ./zn dispatch: it is offered
			t.expect(coder.lacks("final-review", "normal")).toBe(nil)
			-- idea has no dispatch step: it waits for agy on its own model
			t.expect(has(coder.lacks("idea", "normal"), `agy running {ideaModel}`)).toBe(true)
			local reviewer = workerlive.capability(agyOn(nonIdeaRev), layersOf)
			t.expect(reviewer.lacks("final-review", "easy")).toBe(nil)
			t.expect(reviewer.lacks("final-review", "normal")).toBe(nil)
			t.expect(reviewer.lacks("code", "normal")).toBe(nil)
			t.expect(reviewer.lacks("idea", "normal") ~= nil).toBe(true)
			-- `work next` hands both sessions the review
			local facts = {
				asked = "R0100",
				rafts = { reviewable("R0100", "c0100") },
				issues = { issue("c0100", { status = "active", raft = "R0100" }) },
			}
			facts.capable = coder
			t.expect(work.decide(facts).action).toBe("final-review")
			facts.capable = reviewer
			t.expect(work.decide(facts).action).toBe("final-review")
			-- a CLI with one model, and claude, read no agy transcript
			local grokEnv = agyOn(codeNorm)
			grokEnv.ZN_CLI = "grok"
			local grok = workerlive.capability(grokEnv, layersOf)
			t.expect(grok.lacks("code", "normal")).toBe(nil)
			local claudeEnv = agyOn(codeNorm)
			claudeEnv.ZN_CLI = "claude"
			local claude = workerlive.capability(claudeEnv, layersOf)
			t.expect(claude.lacks("final-review", "normal")).toBe(nil)
			-- the registration's list: the same filter, or the problem and no list
			local can, problem = workerlive.canFor("agy", agyOn(approveModel), layersOf)
			t.expect(table.concat(can, ","))
				.toBe(table.concat(models.canList(root, "agy", approveModel), ","))
			t.expect(table.find(can, "approve/normal") ~= nil).toBe(true)
			t.expect(table.find(can, "code/normal") ~= nil).toBe(true)
			t.expect(table.find(can, "final-review/normal") ~= nil).toBe(true)
			if approveModel ~= ideaModel then
				t.expect(table.find(can, "idea/normal") == nil).toBe(true)
			end
			t.expect(problem).toBe(nil)
			local none, why = workerlive.canFor("agy", agyOn(nil), layersOf)
			t.expect(#none).toBe(0)
			t.expect(has(why, "agy's transcript.jsonl cannot be read")).toBe(true)
			local kimi = workerlive.canFor("kimi", {}, layersOf)
			t.expect(#kimi > 0).toBe(true)
		end
	)

	it(
		"f0421 slice 3, f0459: a session's model is sent at registration, marked (declared) only when no file the engine reads names it",
		function()
			local root = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(root)
			local function layersOf(): { any }?
				return root
			end
			local sampleAgy = models.modelsOf(root, "agy")[1]
			-- the registration's list comes with the session's model, read from its transcript
			local can, problem, session = workerlive.canFor("agy", agyOn(sampleAgy), layersOf)
			t.expect(#can > 0).toBe(true)
			t.expect(problem).toBe(nil)
			t.expect(session).toBe(sampleAgy)
			local _, _, none = workerlive.canFor("kimi", {}, layersOf)
			t.expect(none).toBe(nil) -- one model: nothing is named
			-- a model outside agy's table names none
			local outside, why = workerlive.canFor("agy", agyOn("gemini-4-hydrogen-xhigh"), layersOf)
			t.expect(#outside).toBe(0)
			t.expect(has(why, "gemini-4-hydrogen-xhigh is not a model of agy")).toBe(true)
			-- the registration's arguments: agy's model is read (models.SESSION_READ), so it is sent bare (f0459); kimi's is
			-- declared, and a CLI that names none sends no model
			t.expect(
				workerlive.registerArgs(
					{ cli = "agy", pid = 4242 },
					{ "code/normal" },
					"gemini-4-hydrogen-high"
				)
			).toEqual({
				"--cli",
				"agy",
				"--pid",
				"4242",
				"--mode",
				"session",
				"--can",
				"code/normal",
				"--model",
				"gemini-4-hydrogen-high",
			})
			t.expect(workerlive.registerArgs({ cli = "kimi", pid = 5 }, {}, "kimi-code-k3.1-pro")).toEqual({
				"--cli",
				"kimi",
				"--pid",
				"5",
				"--mode",
				"session",
				"--model",
				"kimi-code-k3.1-pro (declared)",
			})
			t.expect(workerlive.registerArgs({ cli = "claude", pid = 7 }, {}, nil))
				.toEqual({ "--cli", "claude", "--pid", "7", "--mode", "session" })
			-- review-005 F4: a row is marked by what the engine knows. A CLI outside SESSION_READ whose model no session file
			-- named is declared; agy's is read from its transcript (f0459), so its rows are never declared
			local modelcmd = require("@znile/engine/modelcmd")
			local env: { [string]: string? } = agyOn(sampleAgy)
			t.expect(modelcmd.declaredNote(sampleAgy, env)).toBe(nil)
			t.expect(modelcmd.declaredNote("gemini-4-neon-high", env)).toBe(nil)
			t.expect(modelcmd.declaredNote("gemini-4-neon-high", { ZN_CLI = "agy" })).toBe(nil)
			t.expect(modelcmd.declaredNote("claude-opus-5-5-high", { ZN_CLI = "agent" })).toBe("(declared)")
			t.expect(modelcmd.declaredNote("kimi-code-k3.1-pro", { ZN_CLI = "kimi" })).toBe("(declared)")
			t.expect(modelcmd.declaredNote("Kimi-Code-K3.1-Pro", { KIMI_SESSION_ID = "k" }))
				.toBe("(declared)")
			t.expect(modelcmd.declaredNote(nil, { ZN_CLI = "kimi" })).toBe(nil)
			-- claude and grok sessions name their model in a session file the engine reads: never declared
			t.expect(modelcmd.declaredNote("claude-opus-5-5", { ZN_CLI = "claude" })).toBe(nil)
			t.expect(modelcmd.declaredNote("grok-4.7", { ZN_CLI = "grok" })).toBe(nil)
			-- a step ./zn dispatch started runs the model the engine started, and a row whose CLI nothing names is not marked
			t.expect(modelcmd.declaredNote("kimi-code-k3.1-pro", { ZN_CLI = "kimi", ZN_DISPATCH = "1" }))
				.toBe(nil)
			t.expect(modelcmd.declaredNote("kimi-code-k3.1-pro", {})).toBe(nil)
			-- a CLI in SESSION_READ registers its model unmarked
			t.expect(workerlive.registerArgs({ cli = "grok", pid = 9 }, {}, "grok-4.7"))
				.toEqual({ "--cli", "grok", "--pid", "9", "--mode", "session", "--model", "grok-4.7" })
		end
	)

	it(
		"review-005 F2: when the daemon refuses the registration's model, work next hands out nothing and says the daemon's line",
		function()
			local root = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(root)
			local function layersOf(): { any }?
				return root
			end
			local allAgy = models.modelsOf(root, "agy")
			t.expect(#allAgy >= 2).toBe(true)
			local first, second = allAgy[1], allAgy[2]
			local line =
				`worker agy-1@h registered running {first} and is asked to run {second}: a session's model is fixed when it registers; switch the session back to {first}, or start a new terminal on {second}`
			local facts = {
				asked = "R0100",
				rafts = { reviewable("R0100", "c0100") },
				issues = { issue("c0100", { status = "active", raft = "R0100" }) },
			}
			local d = workerlive.decide(work, facts, agyOn(second), layersOf, function(): (any, string?)
				return nil, line
			end)
			t.expect(d.action).toBe("none")
			t.expect(d.raft).toBe("")
			t.expect(has(d.why, line)).toBe(true)
			-- a join that is simply not there (no layer) answers as before: the session is handed the review
			local plain = workerlive.decide(
				work,
				{
					asked = "R0100",
					rafts = { reviewable("R0100", "c0100") },
					issues = { issue("c0100", { status = "active", raft = "R0100" }) },
				},
				agyOn(second),
				layersOf,
				function(): (any, string?)
					return nil, nil
				end
			)
			t.expect(plain.action).toBe("final-review")
		end
	)

	it(
		"review-006 F3: with a real daemon, a session registered on one model that asks with another is handed nothing",
		function()
			local live = require("@tests/lib/live")
			local liveemit = require("@znile/engine/liveemit")
			local root = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			local function layersOf(): { any }?
				return root
			end
			local function facts(): any
				return {
					asked = "R0100",
					rafts = { reviewable("R0100", "c0100") },
					issues = { issue("c0100", { status = "active", raft = "R0100" }) },
				}
			end
			live.with("f0421-work-can-model", nil, function(l)
				local sleeper = process.exec("sh", { "-c", "sleep 60 </dev/null >/dev/null 2>&1 & echo $!" })
				local pid = (string.gsub(sleeper.stdout, "%s+", ""))
				-- the layer is on for this case only, with the fixture's daemon and state (the live helper's own)
				local vars: { [string]: string } = {}
				for _, name in require("@znile/engine/agentenv").all() do
					vars[name] = ""
				end
				vars.ZN_LIVE = ""
				vars.ZN_LIVE_BIN = l.bin
				vars.ZN_LIVE_DIR = l.state
				vars.ZN_LIVE_ROOT = ""
				vars.ZN_LIVE_NO_START = ""
				vars.ZN_WORKER = ""
				vars.ZN_ACCOUNT = ""
				vars.ZN_CLI = "agy"
				vars.ZN_WORKER_PID = pid
				-- f0459: the model is the transcript's; a /model change shows as a later finished step naming another.
				local held = models.modelsOf(root, "agy")
				t.expect(#held >= 2).toBe(true)
				local was, other = held[1], held[2]
				for k, v in agyOn(was) do
					vars[k] = v
				end
				local saved: { [string]: string? } = {}
				for k, v in vars do
					saved[k] = process.env[k]
					process.env[k] = v
				end
				-- an earlier case may have found the layer off: move the module's clock past that memory
				local now = liveemit.now
				liveemit.now = function(): number
					return os.time() + 3600
				end
				local ok, err = pcall(function()
					local first = workerlive.decide(work, facts(), nil, layersOf)
					t.expect(has(first.why or "", "is fixed when it registers")).toBe(false)
					local transcript =
						`{vars.ANTIGRAVITY_APP_DATA_DIR}/brain/{CONV}/.system_generated/logs/transcript.jsonl`
					fs.writeFile(
						transcript,
						fs.readFile(transcript)
							.. `\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:05:00Z","model":"{other}","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n`
					)
					local second = workerlive.decide(work, facts(), nil, layersOf)
					t.expect(second.action).toBe("none")
					t.expect(has(second.why, `registered running {was} and is asked to run {other}`))
						.toBe(true)
					t.expect(has(second.why, "handed nothing")).toBe(true)
				end)
				liveemit.now = now
				for k in vars do
					process.env[k] = saved[k]
				end
				process.exec("kill", { pid })
				if not ok then
					error(err, 0)
				end
			end)
		end
	)

	it("workerlive.capability fails open with a reason, and never raises (findings 2, 8)", function()
		local function layersOf(): { any }?
			return LAYERS
		end
		local cap1, why1 = workerlive.capability({ ZN_CLI = "claud" }, layersOf)
		t.expect(cap1).toBe(nil)
		t.expect(has(why1, "claud is not a supported CLI (claude, grok, agent, kimi, agy)")).toBe(true)
		local _, why2 =
			workerlive.capability({ CLAUDE_CODE_SESSION_ID = "a", GROK_SESSION_ID = "b" }, layersOf)
		t.expect(has(why2, "both set")).toBe(true)
		local _, why3 = workerlive.capability({}, layersOf)
		t.expect(has(why3, "no CLI")).toBe(true)
		local _, why4 = workerlive.capability({ ZN_CLI = "grok" }, function()
			return nil
		end)
		t.expect(has(why4, "cannot be read")).toBe(true)
		-- a file that parses but fails the merge: no filter, a reason, no error
		local bad = { models.parse('[activities.code]\nmax_tokens = 1\nall = "light"\n', ".models.toml") }
		local cap5, why5 = workerlive.capability({ ZN_CLI = "grok" }, function(): { any }?
			return bad
		end)
		t.expect(cap5).toBe(nil)
		t.expect(has(why5, "activities.idea has no setting for all")).toBe(true)
		-- a file that sets no role and no activity (a repository with rounds only) filters nothing: no worker is stranded
		local bare = { models.parse("[rounds]\ncode = { risky = 4 }\n", ".models.toml") }
		local cap7, why7 = workerlive.capability({ ZN_CLI = "claude" }, function(): { any }?
			return bare
		end)
		t.expect(cap7).toBe(nil)
		t.expect(has(why7, "sets any role or activity")).toBe(true)
		-- under dispatch it is silent
		local cap6, why6 = workerlive.capability({ ZN_CLI = "grok", ZN_DISPATCH = "1" }, layersOf)
		t.expect(cap6).toBe(nil)
		t.expect(why6).toBe(nil)
	end)

	it("workerlive.decide filters by the env's CLI and never under dispatch (M3b, M3c)", function()
		local before = process.env.ZN_LIVE
		process.env.ZN_LIVE = "off" -- no live layer: only the filter is under test
		local function layersOf(): { any }?
			return LAYERS
		end
		local seen: { any } = {}
		local lib = {
			decide = function(input: any): any
				table.insert(seen, input.capable)
				return { raft = "", layer = "", ticket = "", action = "none", why = "" }
			end,
		}
		workerlive.decide(lib, {}, { ZN_CLI = "grok" }, layersOf)
		t.expect(seen[1] ~= nil and seen[1].cli == "grok").toBe(true)
		workerlive.decide(lib, {}, { ZN_CLI = "grok", ZN_DISPATCH = "1" }, layersOf)
		t.expect(seen[2]).toBe(nil)
		workerlive.decide(lib, {}, {}, layersOf)
		t.expect(seen[3]).toBe(nil)
		-- the real library, end to end: the review grok lacks is a wait
		local d = workerlive.decide(work, {
			asked = "R0100",
			rafts = { reviewable("R0100", "c0100") },
			issues = { issue("c0100", { status = "active", raft = "R0100" }) },
		}, { ZN_CLI = "grok" }, layersOf)
		t.expect(d.action).toBe("wait")
		local ok = workerlive.decide(work, {
			asked = "R0100",
			rafts = { reviewable("R0100", "c0100") },
			issues = { issue("c0100", { status = "active", raft = "R0100" }) },
		}, { ZN_CLI = "claude" }, layersOf)
		t.expect(ok.action).toBe("final-review")
		process.env.ZN_LIVE = before
	end)

	it("workerlive reads the models file from origin/main", function()
		local fixture = require("@tests/lib/fixture")
		local dir = `{HERE}/.cache/c0540-work-can-main`
		process.exec("rm", { "-rf", dir })
		fs.writeDir(dir)
		local init = process.exec("git", { "init", "-q" }, { cwd = dir })
		t.expect(init.ok).toBe(true)
		fs.writeFile(`{dir}/.models.toml`, fs.readFile(`{TOP}/.models.toml`))
		fixture.git(dir, { "add", ".models.toml" })
		fixture.git(dir, {
			"-c",
			"user.name=test",
			"-c",
			"user.email=test@example.invalid",
			"commit",
			"-q",
			"-m",
			"seed models",
		})
		-- The fixture's HEAD holds the file, so an empty walk below can only be the missing origin/main, not a missing file
		local head = process.exec("git", { "cat-file", "-e", "HEAD:.models.toml" }, { cwd = dir })
		t.expect(head.ok).toBe(true)
		-- Without refs/remotes/origin/main, layersAtMain(dir) returns an empty list (never reads working tree or HEAD)
		local missing = workerlive.layersAtMain(dir)
		t.expect(missing ~= nil and #(missing :: { any }) == 0).toBe(true)
		fixture.git(dir, { "update-ref", "refs/remotes/origin/main", "HEAD" })
		local layers = workerlive.layersAtMain(dir)
		t.expect(layers ~= nil and #(layers :: { any }) > 0).toBe(true)
		t.expect(#models.canList(layers :: any, "claude") > 0).toBe(true)
		process.exec("rm", { "-rf", dir })
	end)

	it(
		"work status: the level of the raft counts, backlog rafts do not, an unknown can is anything (finding 9)",
		function()
			local need = function(a: string, l: "easy" | "normal" | "risky"): string
				return models.waiting(LAYERS, a, l)
			end
			local kimi = { id = "kimi-1@h", cli = "kimi", can = models.canList(LAYERS, "kimi") }
			local normal = reviewable("R0100", "c0100")
			local risky = reviewable("R0300", "c0300", { level = "risky" })
			t.expect(#workcan.waitingFor({ normal }, { kimi }, need)).toBe(0)
			local lines = workcan.waitingFor({ risky }, { kimi }, need)
			t.expect(lines[1]).toBe("R0300: waiting for a worker with final-review/risky (ultra: claude)")
			local backlog = raft("R0200", { issues = { "c0200" } })
			t.expect(#workcan.waitingFor({ backlog }, { kimi }, need)).toBe(0)
			local unknown = { id = "grok-2@h", cli = "grok", can = {} }
			t.expect(#workcan.waitingFor({ risky }, { kimi, unknown }, need)).toBe(0)
			local viaLines = workerlive.waitingLines({ risky }, { kimi }, function(): { any }?
				return LAYERS
			end)
			t.expect(viaLines[1]).toBe(lines[1])
		end
	)

	it("the skill's wait stop applies named or unnamed (finding 3)", function()
		local skill = fs.readFile(`{TOP}/z-nile/skills/z-work/SKILL.md`)
		t.expect(has(skill, "whether or not a raft was named")).toBe(true)
	end)
end)
