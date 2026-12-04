--!strict
-- f0459 AC5 (c0494 override): structural invariants on root .models.toml (valid TOML, zero xhigh,
-- agy aliases and review sub-table resolve every activity with distinct writer/reviewer families,
-- all five CLIs configured and every activity/level delivered), while exact-string resolution and
-- multi-CLI isolation pins run on synthetic fixture TOMLs.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")
local t = require("@tests/lib/t")

local function top(): string
	return (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
end

local function root(): { models.Layer }
	local layers = { models.parse(fs.readFile(`{top()}/.models.toml`), ".models.toml") }
	models.config(layers)
	return layers
end

local function pick(l: { models.Layer }, cli: string, activity: string, level: string): string?
	local spec = models.resolveReview(l, cli, activity, level :: any, {}, nil)
	return if spec then spec.model else nil
end

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

local SYNTHETIC = [[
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
]]

return t.spec("f0459 the agy lineup", function(it)
	it("AC5: root .models.toml defines all four agy aliases and review sub-table with zero xhigh", function()
		local l = root()
		for _, alias in models.ALIASES do
			local spec = models.resolveAlias(l, "agy", alias)
			t.expect(spec ~= nil and spec.model ~= "").toBe(true)
			t.expect((spec :: models.Spec).effort == "xhigh").toBe(false)
			t.expect(hasXhigh((spec :: models.Spec).model)).toBe(false)
		end
		local agy = l[1].clis.agy
		t.expect(agy ~= nil and agy.review ~= nil).toBe(true)
		local held = models.modelsOf(l, "agy")
		t.expect(#held >= 4).toBe(true)
		for _, m in held do
			t.expect(hasXhigh(m)).toBe(false)
		end
	end)

	it(
		"AC5: every activity resolves on agy and every writer/review pair uses distinct model families",
		function()
			local l = root()
			for _, act in models.ACTIVITIES do
				for _, lvl in rounds.LEVELS do
					local m = pick(l, "agy", act, lvl)
					t.expect(m ~= nil and m ~= "").toBe(true)
					t.expect(hasXhigh(m :: string)).toBe(false)
				end
			end
			for _, pair in models.PAIRS do
				for _, lvl in rounds.LEVELS do
					local w = pick(l, "agy", pair[1], lvl) :: string
					local r = pick(l, "agy", pair[2], lvl) :: string
					t.expect(models.sameModel(w, r)).toBe(false)
				end
			end
		end
	)

	it(
		"AC5: root .models.toml configures all five CLIs, delivers every activity/level, and stays xhigh-free",
		function()
			local l = root()
			for _, cli in models.CLIS do
				t.expect(l[1].clis[cli] ~= nil).toBe(true)
				for _, m in models.modelsOf(l, cli) do
					t.expect(hasXhigh(m)).toBe(false)
				end
			end
			for _, act in models.ACTIVITIES do
				for _, lvl in models.levelsOf(act) do
					local deliverLevel: rounds.Level? = if lvl == "all" then nil else lvl :: any
					t.expect(#models.deliverers(l, act, deliverLevel) > 0).toBe(true)
				end
			end
		end
	)

	it(
		"AC5: synthetic fixture TOML pins exact agy review-table resolution and non-agy CLI isolation",
		function()
			local base = { models.parse(SYNTHETIC, ".models.toml") }
			local function alias(a: string): string?
				local spec = models.resolveAlias(base, "agy", a)
				return if spec then spec.model else nil
			end
			t.expect(alias("xlight")).toBe("gemini-4-hydrogen-medium")
			t.expect(alias("light")).toBe("gemini-4-hydrogen-high")
			t.expect(alias("heavy")).toBe("gemini-4-neon-high")
			t.expect(alias("ultra")).toBe("gemini-4-carbon-high")
			t.expect(pick(base, "agy", "final-review", "easy")).toBe("gemini-4-neon-medium")
			t.expect(pick(base, "agy", "final-review", "normal")).toBe("gemini-4-carbon-medium")
			t.expect(pick(base, "agy", "final-review", "risky")).toBe("gemini-4-carbon-high")
			t.expect(pick(base, "agy", "idea", "normal")).toBe("gemini-4-hydrogen-medium")
			t.expect(pick(base, "agy", "idea-challenge", "normal")).toBe("gemini-4-neon-medium")
			t.expect(models.modelsOf(base, "agy")).toEqual({
				"gemini-4-carbon-high",
				"gemini-4-carbon-medium",
				"gemini-4-hydrogen-high",
				"gemini-4-hydrogen-medium",
				"gemini-4-neon-high",
				"gemini-4-neon-medium",
			})

			-- Changing [clis.agy] leaves claude, grok, agent, and kimi resolution identical
			local swappedAgy = (
				string.gsub(
					SYNTHETIC,
					'xlight = { model = "gemini%-4%-hydrogen%-medium" }',
					'xlight = { model = "gemini-4-hydrogen-low" }',
					1
				)
			)
			local alt = { models.parse(swappedAgy, ".models.toml") }
			local function shown(s: models.Spec?, why: string?): string
				return if s
					then `{s.model}@{tostring(s.effort)} ctx={tostring(s.context)} tokens={tostring(
						s.maxTokens
					)} calls={tostring(s.maxCalls)} minutes={tostring(s.maxMinutes)}`
					else `- {tostring(why)}`
			end
			local acts = table.clone(models.ACTIVITIES)
			for _, a in { "design-answer", "final-answer", "trace", "fix" } do
				table.insert(acts, a)
			end
			local compared = 0
			for _, cli in { "claude", "grok", "agent", "kimi" } do
				for _, a in models.ALIASES do
					t.expect(shown(models.resolveAlias(alt, cli, a)))
						.toBe(shown(models.resolveAlias(base, cli, a)))
					compared += 1
				end
				for _, activity in acts do
					for _, level in { "easy", "normal", "risky" } do
						t.expect(shown(models.resolveReview(alt, cli, activity, level :: any, {}, nil)))
							.toBe(shown(models.resolveReview(base, cli, activity, level :: any, {}, nil)))
						compared += 1
					end
				end
			end
			t.expect(compared).toBe(4 * (4 + 13 * 3))
		end
	)
end)
