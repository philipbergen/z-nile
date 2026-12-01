--!strict
-- f0459 AC5: the root .models.toml's agy block is the 5-family Gemini lineup, each at the effort that its id carries, and
-- every activity of an agy worker resolves inside it (E1 of f0459 ran the same resolution on a patched copy). The idea
-- activity keeps `heavy`, and no other CLI's alias moves: every answer for the other four is compared with a frozen copy.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function top(): string
	return (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
end

local function root(): { models.Layer }
	return { models.parse(fs.readFile(`{top()}/.models.toml`), ".models.toml") }
end

local function pick(l: { models.Layer }, cli: string, activity: string, level: string): string?
	local spec = models.resolveReview(l, cli, activity, level :: any, {}, nil)
	return if spec then spec.model else nil
end

-- design-review-001 F12: today's root tables of every CLI but agy, and its activities, frozen here when f0459 was designed:
-- every answer the root file gives those CLIs after the change must be the answer this gives
local BEFORE = [[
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

return t.spec("f0459 the agy lineup", function(it)
	it("AC5: agy's four aliases are hydrogen-medium, hydrogen-high, neon-high and carbon-high", function()
		local l = root()
		local function alias(a: string): string?
			local spec = models.resolveAlias(l, "agy", a)
			return if spec then spec.model else nil
		end
		t.expect(alias("xlight")).toBe("gemini-4-hydrogen-medium")
		t.expect(alias("light")).toBe("gemini-4-hydrogen-high")
		t.expect(alias("heavy")).toBe("gemini-4-neon-high")
		t.expect(alias("ultra")).toBe("gemini-4-carbon-high")
	end)

	it(
		"AC5: the reviews take neon-medium (light) and carbon-medium (heavy), and a risky review takes carbon-high",
		function()
			local l = root()
			t.expect(pick(l, "agy", "final-review", "easy")).toBe("gemini-4-neon-medium")
			t.expect(pick(l, "agy", "final-review", "normal")).toBe("gemini-4-carbon-medium")
			t.expect(pick(l, "agy", "final-review", "risky")).toBe("gemini-4-carbon-high")
			t.expect(pick(l, "agy", "design-review", "normal")).toBe("gemini-4-carbon-medium")
			t.expect(pick(l, "agy", "raft-review", "easy")).toBe("gemini-4-neon-medium")
			t.expect(pick(l, "agy", "idea-challenge", "normal")).toBe("gemini-4-neon-medium")
		end
	)

	it(
		"AC5: the writers take hydrogen-medium, hydrogen-high and neon-high by risk, and idea uses xlight",
		function()
			local l = root()
			t.expect(pick(l, "agy", "design", "easy")).toBe("gemini-4-hydrogen-medium")
			t.expect(pick(l, "agy", "code", "normal")).toBe("gemini-4-hydrogen-high")
			t.expect(pick(l, "agy", "raft", "risky")).toBe("gemini-4-neon-high")
			for _, level in { "easy", "normal", "risky" } do
				t.expect(pick(l, "agy", "idea", level)).toBe("gemini-4-hydrogen-medium")
			end
		end
	)

	it(
		"AC5: the table holds exactly the six ids, none with xhigh, so a session on any of them is a model of agy",
		function()
			local held = models.modelsOf(root(), "agy")
			t.expect(held).toEqual({
				"gemini-4-carbon-high",
				"gemini-4-carbon-medium",
				"gemini-4-hydrogen-high",
				"gemini-4-hydrogen-medium",
				"gemini-4-neon-high",
				"gemini-4-neon-medium",
			})
		end
	)

	it(
		"AC5: no other CLI's alias, review alias or activity moves: every answer for claude, grok, agent and kimi is today's",
		function()
			local now = root()
			local before = { models.parse(BEFORE, ".models.toml") }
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
				for _, alias in models.ALIASES do
					t.expect(shown(models.resolveAlias(now, cli, alias)))
						.toBe(shown(models.resolveAlias(before, cli, alias)))
					compared += 1
				end
				for _, activity in acts do
					for _, level in { "easy", "normal", "risky" } do
						t.expect(shown(models.resolveReview(now, cli, activity, level :: any, {}, nil)))
							.toBe(shown(models.resolveReview(before, cli, activity, level :: any, {}, nil)))
						compared += 1
					end
				end
			end
			t.expect(compared).toBe(4 * (4 + 13 * 3))
		end
	)
end)
