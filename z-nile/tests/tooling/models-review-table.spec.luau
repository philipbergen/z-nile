--!strict
-- f0421, agy: a CLI may name other models for its review activities, in a `[clis.<cli>.review]` sub-table. An alias resolves
-- from it for design-review, raft-review, final-review and idea-challenge, and from the plain alias for every other
-- activity. A review on the writer's own model is allowed, not preferred (owner, 2026-11-24), so a table may give a writer
-- and its reviewer one model; a CLI delivers a review when its review alias resolves. The other four CLIs resolve exactly what
-- they did before the sub-table existed.
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

-- isolated base table without agy, so synthetic review-table cases stay decoupled from root .models.toml
local BASE_NO_AGY = [[
[dispatch]
auto_merge = ["prep", "raft"]
stall_seconds = 300
tool_seconds = 900
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agent]
heavy = { model = "claude-opus-5-5", effort = "high" }
max_calls = 200
max_minutes = 240
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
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
]]

local function withoutAgy(): string
	return BASE_NO_AGY
end

local function derivedAgyModels(agy: any): { string }
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	for _, alias in models.ALIASES do
		local entry = agy[alias]
		if entry ~= nil and entry.model ~= nil and not seen[entry.model] then
			seen[entry.model] = true
			table.insert(out, entry.model)
		end
	end
	if agy.review ~= nil then
		for _, entry in agy.review do
			if entry ~= nil and entry.model ~= nil and not seen[entry.model] then
				seen[entry.model] = true
				table.insert(out, entry.model)
			end
		end
	end
	table.sort(out)
	return out
end

local AGY = [[
[clis.agy]
xlight = { model = "gemini-4-neon-low" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
[clis.agy.review]
light = { model = "gemini-4-argon-medium" }
heavy = { model = "gemini-4-argon-high" }
]]

local function layers(extra: string): { models.Layer }
	return { models.parse(`{withoutAgy()}\n{extra}`, ".models.toml") }
end

local function loadError(extra: string): string
	local ok, e = pcall(function()
		models.config(layers(extra))
	end)
	t.expect(ok).toBe(false)
	return tostring(e)
end

local function model(l: { models.Layer }, cli: string, act: string, lvl: string): string
	local s = models.resolveActivity(l, cli, act, lvl :: any)
	return if s then s.model .. (if s.effort then `@{s.effort}` else "") else "-"
end

-- What the four older CLIs resolved before the sub-table existed (captured from the engine before the change), per activity at
-- easy, normal and risky.
local BEFORE = {
	"claude idea claude-haiku-5-5@low claude-haiku-5-5@low claude-haiku-5-5@low",
	"claude idea-challenge claude-sonnet-5-5@medium claude-sonnet-5-5@medium claude-sonnet-5-5@medium",
	"claude design claude-haiku-5-5@low claude-opus-5-5@high claude-opus-5-5@high",
	"claude design-review claude-sonnet-5-5@medium claude-opus-5-5@high claude-fable-5-2@high",
	"claude raft claude-haiku-5-5@low claude-sonnet-5-5@medium claude-opus-5-5@high",
	"claude raft-review claude-sonnet-5-5@medium claude-opus-5-5@high claude-fable-5-2@high",
	"claude code claude-haiku-5-5@low claude-sonnet-5-5@medium claude-opus-5-5@high",
	"claude final-review claude-sonnet-5-5@medium claude-opus-5-5@high claude-fable-5-2@high",
	"claude approve claude-opus-5-5@high claude-opus-5-5@high claude-opus-5-5@high",
	"grok idea - - -",
	"grok idea-challenge grok-4.7@high grok-4.7@high grok-4.7@high",
	"grok design - - -",
	"grok design-review grok-4.7@high - -",
	"grok raft - grok-4.7@high -",
	"grok raft-review grok-4.7@high - -",
	"grok code - grok-4.7@high -",
	"grok final-review grok-4.7@high - -",
	"grok approve - - -",
	"agent idea - - -",
	"agent idea-challenge - - -",
	"agent design - claude-opus-5-5@high claude-opus-5-5@high",
	"agent design-review - claude-opus-5-5@high -",
	"agent raft - - claude-opus-5-5@high",
	"agent raft-review - claude-opus-5-5@high -",
	"agent code - - claude-opus-5-5@high",
	"agent final-review - claude-opus-5-5@high -",
	"agent approve claude-opus-5-5@high claude-opus-5-5@high claude-opus-5-5@high",
	"kimi idea - - -",
	"kimi idea-challenge - - -",
	"kimi design - kimi-code-k3.1-pro kimi-code-k3.1-pro",
	"kimi design-review - kimi-code-k3.1-pro -",
	"kimi raft - - kimi-code-k3.1-pro",
	"kimi raft-review - kimi-code-k3.1-pro -",
	"kimi code - - kimi-code-k3.1-pro",
	"kimi final-review - kimi-code-k3.1-pro -",
	"kimi approve kimi-code-k3.1-pro kimi-code-k3.1-pro kimi-code-k3.1-pro",
}

return t.spec("f0421 agy: a CLI's review activities may run other models than its writers", function(it)
	it(
		"the repository's root file gives agy a complete zero-xhigh lineup for writing, reviewing and ultra, and loads",
		function()
			local l = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(l)
			local agy = l[1].clis.agy
			t.expect(agy ~= nil and agy.review ~= nil).toBe(true)
			for _, alias in models.ALIASES do
				local entry = (agy :: any)[alias]
				t.expect(entry ~= nil and entry.model ~= "").toBe(true)
				t.expect(entry.effort).toBe(nil)
			end
			for _, alias in { "light", "heavy" } do
				local rev = agy.review[alias]
				t.expect(rev ~= nil and rev.model ~= "").toBe(true)
				t.expect(rev.effort).toBe(nil)
			end
			t.expect(model(l, "agy", "code", "normal")).toBe(agy.light.model)
			t.expect(model(l, "agy", "design", "easy")).toBe(agy.xlight.model)
			t.expect(model(l, "agy", "design", "normal")).toBe(agy.heavy.model)
			t.expect(model(l, "agy", "code", "risky")).toBe(agy.heavy.model)
			t.expect(model(l, "agy", "final-review", "normal")).toBe(agy.review.heavy.model)
			t.expect(model(l, "agy", "design-review", "easy")).toBe(agy.review.light.model)
			t.expect(model(l, "agy", "final-review", "risky")).toBe(agy.ultra.model)
			t.expect(model(l, "agy", "idea", "normal")).toBe(agy.xlight.model)
			t.expect(model(l, "agy", "idea-challenge", "normal")).toBe(agy.review.light.model)
			local ultraAlias = models.resolveAlias(l, "agy", "ultra")
			t.expect(ultraAlias ~= nil and ultraAlias.model).toBe(agy.ultra.model)
		end
	)

	it(
		"the review table is read for review activities only: every other activity, answers included, uses the plain alias",
		function()
			local l = layers(AGY)
			t.expect(model(l, "agy", "design-answer", "normal")).toBe("gemini-4-neon-high")
			t.expect(model(l, "agy", "final-answer", "risky")).toBe("gemini-4-neon-high")
			t.expect(model(l, "agy", "approve", "normal")).toBe("gemini-4-neon-high")
			t.expect(model(l, "agy", "raft-review", "normal")).toBe("gemini-4-argon-high")
			t.expect(model(l, "agy", "raft", "normal")).toBe("gemini-4-neon-medium")
		end
	)

	it(
		"an alias the CLI defines only for review is allowed: it reviews at a level it does not write at",
		function()
			local l = layers(
				'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\n[clis.agy.review]\nheavy = { model = "gemini-4-argon-high" }\n'
			)
			t.expect(model(l, "agy", "final-review", "normal")).toBe("gemini-4-argon-high")
			t.expect(model(l, "agy", "code", "risky")).toBe("-")
			t.expect(models.can(l, "agy", "code", "normal")).toBe(true)
		end
	)

	it(
		"a review table is refused when it is not a table of aliases, or names a model the CLI lacks",
		function()
			t.expect(has(loadError("[clis.agy]\nreview = 3\n"), "clis.agy.review is a table of aliases"))
				.toBe(true)
			t.expect(
				has(
					loadError(
						'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\n[clis.agy.review]\nmedium = { model = "gemini-4-argon-medium" }\n'
					),
					"clis.agy.review.medium is not an alias (xlight, light, heavy, ultra)"
				)
			).toBe(true)
			t.expect(has(
				loadError(
					'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\n[clis.agy.review]\nheavy = { model = "claude-fable-5-2" }\n'
				),
				-- f0421 slice 3 (review-005 F5): agy runs Claude Opus and Sonnet, so the model it lacks here is Fable
				"clis.agy.review.heavy.model is claude-fable-5-2, not a model of cli agy"
			)).toBe(true)
			t.expect(
				has(
					loadError(
						'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\n[clis.agy.review]\nheavy = { model = "gemini-4-argon-high", rank = 2 }\n'
					),
					"clis.agy.review.heavy.rank is not a field"
				)
			).toBe(true)
		end
	)

	it(
		"a writer and a reviewer on one model load: another model is preferred, the same one is allowed",
		function()
			-- one CLI, one model at two efforts for writing and for reviewing: no refusal at load
			local same = layers(
				'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\nheavy = { model = "gemini-4-neon-high" }\n'
			)
			models.config(same)
			t.expect(model(same, "agy", "final-review", "normal")).toBe("gemini-4-neon-high")
			-- a review table naming the writer's own model loads too
			models.config(
				layers(
					'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\nheavy = { model = "gemini-4-argon-high" }\n[clis.agy.review]\nheavy = { model = "gemini-4-neon-high" }\n'
				)
			)
			-- neon writes, argon reviews: it loads
			models.config(layers(AGY))
		end
	)

	it(
		"a review on the author's model resolves with sameAsAuthor, and one on another model without it",
		function()
			local l = layers(AGY)
			local other = models.resolveActivity(l, "agy", "final-review", "normal", "gemini-4-neon-medium")
			t.expect(other ~= nil and other.model).toBe("gemini-4-argon-high")
			t.expect(other ~= nil and other.sameAsAuthor).toBe(nil)
			-- effort and case are ignored by sameModel: argon at any effort wrote the text
			local mine = models.resolveActivity(l, "agy", "final-review", "normal", "Gemini-4-Argon-low")
			t.expect(mine ~= nil and mine.model).toBe("gemini-4-argon-high")
			t.expect(mine ~= nil and mine.sameAsAuthor).toBe(true)
			-- several writers: any of them marks it, and none refuses it
			local many = models.resolveReview(
				l,
				"agy",
				"design-review",
				"easy",
				{ "gemini-4-neon-low", "gemini-4-argon-high" }
			)
			t.expect(many ~= nil and many.sameAsAuthor).toBe(true)
			local none = models.resolveReview(l, "agy", "design-review", "easy", { "gemini-4-neon-low" })
			t.expect(none ~= nil and none.sameAsAuthor).toBe(nil)
			-- only the author's model delivers it (a CLI with one model): still delivered
			local only = layers(
				'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\nheavy = { model = "gemini-4-neon-high" }\n'
			)
			local spec = models.resolveActivity(only, "agy", "final-review", "normal", "gemini-4-neon-low")
			t.expect(spec ~= nil and spec.sameAsAuthor).toBe(true)
		end
	)

	it(
		"a closer file's review table merges per alias: an alias it does not repeat keeps the farther file's model",
		function()
			local far = withoutAgy() .. "\n" .. AGY
			local near = '[clis.agy.review]\nheavy = { model = "gemini-4-argon-xhigh" }\n'
			local l = { models.parse(far, "far/.models.toml"), models.parse(near, "near/.models.toml") }
			models.config(l)
			t.expect(model(l, "agy", "final-review", "normal")).toBe("gemini-4-argon-xhigh") -- the near file's heavy
			t.expect(model(l, "agy", "design-review", "easy")).toBe("gemini-4-argon-medium") -- far's light, kept
			t.expect(model(l, "agy", "code", "normal")).toBe("gemini-4-neon-medium") -- writers untouched
		end
	)

	it("an empty review table, or a list where a table belongs, is refused", function()
		t.expect(has(loadError("[clis.agy]\nreview = []\n"), "clis.agy.review is empty")).toBe(true)
		t.expect(
			has(
				loadError('[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\n[clis.agy.review]\n'),
				"clis.agy.review is empty"
			)
		).toBe(true)
		t.expect(has(loadError('[clis.agy]\nreview = ["light"]\n'), "clis.agy.review is a table of aliases"))
			.toBe(true)
	end)

	it("a review that resolves on a writer's model names that writer, the one that matched", function()
		local l = layers(AGY)
		local spec = models.resolveReview(
			l,
			"agy",
			"final-review",
			"normal",
			{ "gemini-4-neon-high", "gemini-4-argon-low" }
		)
		t.expect(spec ~= nil and spec.sameAsAuthor).toBe(true)
		t.expect(spec ~= nil and spec.writer).toBe("gemini-4-argon-low")
		local plain = models.resolveReview(l, "agy", "final-review", "normal", { "gemini-4-neon-high" })
		t.expect(plain ~= nil and plain.writer).toBe(nil)
	end)

	it(
		"a CLI without subagents that runs several models needs the session's model; the others do not",
		function()
			local l = layers(AGY)
			t.expect(models.hasSubagents("claude")).toBe(true)
			t.expect(models.hasSubagents("agy")).toBe(false)
			t.expect(models.modelsOf(l, "agy")).toEqual({
				"gemini-4-argon-high",
				"gemini-4-argon-medium",
				"gemini-4-neon-high",
				"gemini-4-neon-low",
				"gemini-4-neon-medium",
			})
			t.expect(models.needsSession(l, "agy")).toBe(true)
			for _, cli in { "claude", "grok", "agent", "kimi" } do
				t.expect(models.needsSession(l, cli)).toBe(false)
			end
			-- f0459: agy hands an activity with a dispatch step on another of its models to ./zn dispatch, so a session is
			-- offered every one it delivers on any model; ones with no step (idea: xlight Neon low, idea-challenge: review.light Argon medium, approve: heavy Neon high) only on their own
			local delegated =
				"design/easy,design/normal,design/risky,design-review/easy,design-review/normal,raft/easy,raft/normal,raft/risky,raft-review/easy,raft-review/normal,code/easy,code/normal,code/risky,final-review/easy,final-review/normal"
			t.expect(table.concat(models.canList(l, "agy", "gemini-4-neon-medium"), ",")).toBe(delegated)
			t.expect(table.concat(models.canList(l, "agy", "gemini-4-argon-high"), ",")).toBe(delegated)
			t.expect(table.concat(models.canList(l, "agy", "gemini-4-neon-high"), ","))
				.toBe(`{delegated},approve/easy,approve/normal,approve/risky`)
			local spec =
				models.resolveActivity(l, "agy", "final-review", "normal", nil, "gemini-4-neon-medium")
			t.expect(spec ~= nil and spec.model).toBe("gemini-4-argon-high")
			local idea, why = models.resolveActivity(l, "agy", "idea", "normal", nil, "gemini-4-neon-medium")
			t.expect(idea).toBe(nil)
			t.expect(has(why or "", "gemini-4-neon-low")).toBe(true)
			t.expect(models.can(l, "agy", "code", "normal", "gemini-4-neon-medium")).toBe(true)
			-- the waiting line names agy plain for what it hands on, and a worker running the model for the rest
			t.expect(models.waiting(l, "final-review", "normal"))
				.toBe("final-review/normal (heavy: claude, agent, kimi, agy)")
			t.expect(models.waiting(l, "idea", "normal"))
				.toBe("idea/normal (xlight: claude, agy running gemini-4-neon-low)")
			-- a CLI with one model ignores a session model
			t.expect(models.can(l, "kimi", "final-review", "normal", "something-else"))
				.toBe(models.can(l, "kimi", "final-review", "normal"))
			t.expect(models.canList(l, "grok", "anything")).toEqual(models.canList(l, "grok"))
			t.expect(models.canList(l, "claude", "anything")).toEqual(models.canList(l, "claude"))
		end
	)

	it(
		"a CLI delivers a review when its review alias resolves, and a writer activity when its plain alias does",
		function()
			local l = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(l)
			local agy = l[1].clis.agy
			local agent = l[1].clis.agent
			t.expect(models.waiting(l, "final-review", "normal"))
				.toBe("final-review/normal (heavy: claude, agent, kimi, agy)")
			t.expect(models.waiting(l, "final-review", "risky"))
				.toBe("final-review/risky (ultra: claude, agent, agy)")
			t.expect(models.waiting(l, "design", "easy")).toBe("design/easy (xlight: claude, agent, agy)")
			-- what has no dispatch step waits for a multi-model CLI on its own model
			t.expect(models.waiting(l, "approve", "risky")).toBe(
				`approve/risky (heavy: claude, agent running {agent.heavy.model}, kimi, agy running {agy.heavy.model})`
			)
			t.expect(models.waiting(l, "idea-challenge", "normal")).toBe(
				`idea-challenge/normal (light: claude, grok, agent running {agent.light.model}, agy running {agy.review.light.model})`
			)
			t.expect(table.concat(models.canList(l, "agy"), ","))
				.toBe(table.concat(models.canList(l, "claude"), ","))
			local handed =
				"design/easy,design/normal,design/risky,design-review/easy,design-review/normal,design-review/risky,raft/easy,raft/normal,raft/risky,raft-review/easy,raft-review/normal,raft-review/risky,code/easy,code/normal,code/risky,final-review/easy,final-review/normal,final-review/risky"
			local expectedAgy = derivedAgyModels(agy)
			t.expect(models.modelsOf(l, "agy")).toEqual(expectedAgy)
			for _, m in expectedAgy do
				local parts: { string } = {}
				if m == agy.xlight.model then
					table.insert(parts, "idea/easy,idea/normal,idea/risky")
				end
				if m == agy.review.light.model then
					table.insert(parts, "idea-challenge/easy,idea-challenge/normal,idea-challenge/risky")
				end
				table.insert(parts, handed)
				if m == agy.heavy.model then
					table.insert(parts, "approve/easy,approve/normal,approve/risky")
				end
				t.expect(table.concat(models.canList(l, "agy", m), ",")).toBe(table.concat(parts, ","))
			end
			-- a review-only alias is a review capability only
			local review = layers(
				'[clis.agy]\nlight = { model = "gemini-4-neon-medium" }\n[clis.agy.review]\nheavy = { model = "gemini-4-argon-high" }\n'
			)
			t.expect(models.can(review, "agy", "final-review", "normal")).toBe(true)
			t.expect(models.can(review, "agy", "code", "risky")).toBe(false)
		end
	)

	it(
		"claude, grok, agent and kimi resolve every activity at every level unaffected by [clis.agy.review]",
		function()
			-- 1. Isolated fixture with [clis.agy.review] reproduces BEFORE line-for-line
			local synth = layers(AGY)
			local synthNow = {}
			for _, cli in { "claude", "grok", "agent", "kimi" } do
				for _, act in models.ACTIVITIES do
					table.insert(
						synthNow,
						`{cli} {act} {model(synth, cli, act, "easy")} {model(synth, cli, act, "normal")} {model(
							synth,
							cli,
							act,
							"risky"
						)}`
					)
				end
			end
			t.expect(synthNow).toEqual(BEFORE)

			-- 2. On the real root .models.toml, each non-agy CLI resolves every activity/level to its own plain alias
			local l = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(l)
			for _, cli in { "claude", "grok", "agent", "kimi" } do
				local def = l[1].clis[cli]
				t.expect(def.review).toBe(nil)
				for _, act in models.ACTIVITIES do
					for _, lvl in rounds.LEVELS do
						local actDef = l[1].activities[act]
						local chosen = (actDef :: any)[lvl] or actDef.all
						local aliasEntry = (def :: any)[chosen.alias]
						local want = if aliasEntry ~= nil
							then aliasEntry.model .. (if aliasEntry.effort then `@{aliasEntry.effort}` else "")
							else "-"
						t.expect(model(l, cli, act, lvl)).toBe(want)
					end
				end
			end
		end
	)

	it("c0474: root .models.toml has zero xhigh in [clis.*] and [roles.*]", function()
		local l = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
		models.config(l)
		local rootLayer = l[1]
		for cli, def in rootLayer.clis do
			for _, alias in models.ALIASES do
				local spec = (def :: any)[alias]
				if spec ~= nil then
					t.expect(`{cli}.{alias}:{tostring(spec.effort)}`).toBe(
						if spec.effort == "xhigh"
							then `{cli}.{alias}:not-xhigh`
							else `{cli}.{alias}:{tostring(spec.effort)}`
					)
					t.expect(has(string.lower(spec.model), "xhigh")).toBe(false)
				end
			end
			if def.models then
				for _, m in def.models do
					t.expect(has(string.lower(m), "xhigh")).toBe(false)
				end
			end
			if def.review then
				for _, spec in def.review do
					t.expect(spec.effort == "xhigh").toBe(false)
					t.expect(has(string.lower(spec.model), "xhigh")).toBe(false)
				end
			end
		end
		for role, def in rootLayer.roles do
			t.expect(`roles.{role}:{tostring(def.effort)}`).toBe(
				if def.effort == "xhigh"
					then `roles.{role}:not-xhigh`
					else `roles.{role}:{tostring(def.effort)}`
			)
			t.expect(has(string.lower(def.model or ""), "xhigh")).toBe(false)
		end
	end)

	it("c0474: every same-risk writer/review pair on agy resolves same-model=no", function()
		local l = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
		models.config(l)
		local pairs = {
			{ "idea", "idea-challenge" },
			{ "design", "design-review" },
			{ "raft", "raft-review" },
			{ "code", "final-review" },
		}
		for _, pair in pairs do
			local writerAct, reviewAct = pair[1], pair[2]
			for _, lvl in rounds.LEVELS do
				local level: any = lvl
				local writer = models.resolveActivity(l, "agy", writerAct, level) :: models.Spec
				local review = models.resolveActivity(l, "agy", reviewAct, level) :: models.Spec
				t.expect(writer ~= nil).toBe(true)
				t.expect(review ~= nil).toBe(true)
				t.expect(models.sameModel(writer.model, review.model)).toBe(false)
				local direct = models.resolveActivity(l, "agy", reviewAct, level, writer.model) :: models.Spec
				t.expect(direct.sameAsAuthor).toBe(nil)
				local resolved =
					models.resolveReview(l, "agy", reviewAct, level, { writer.model }) :: models.Spec
				t.expect(resolved.sameAsAuthor).toBe(nil)
				local line = modelcmd.line(reviewAct, level, resolved, resolved.sameAsAuthor == true)
				t.expect(has(line, "same-model=no")).toBe(true)
				t.expect(has(line, "same-model=yes")).toBe(false)
			end
		end
	end)
end)
