--!strict
-- c0474 AC2 (c0494 override): structural invariants on root .models.toml for agy's lineup (valid
-- TOML, zero xhigh, all aliases and activities resolve, and same-model=no for every writer/review
-- pair at the same risk level), with exact-string resolution pins kept on a synthetic fixture TOML.
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function root(): { models.Layer }
	local layers = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
	models.config(layers)
	return layers
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

local SYNTHETIC = [[
[dispatch]
stall_seconds = 300
tool_seconds = 900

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

return t.spec("c0474 agy lineup and same-model=no", function(it)
	it(
		"AC2: root .models.toml [clis.agy] satisfies structural lineup invariants (valid, zero xhigh, all activities resolve)",
		function()
			local l = root()
			for _, a in models.ALIASES do
				local s = models.resolveAlias(l, "agy", a)
				t.expect(s ~= nil and s.model ~= "").toBe(true)
				local spec = s :: models.Spec
				t.expect(spec.effort == "xhigh").toBe(false)
				t.expect(hasXhigh(spec.model)).toBe(false)
			end

			local agy = l[1].clis.agy
			t.expect(agy ~= nil and agy.review ~= nil).toBe(true)
			for _, a in { "light", "heavy" } do
				local r = agy.review[a]
				t.expect(r ~= nil and r.model ~= "").toBe(true)
				t.expect(r.effort == "xhigh").toBe(false)
				t.expect(hasXhigh(r.model)).toBe(false)
			end

			local held = models.modelsOf(l, "agy")
			t.expect(#held >= 4).toBe(true)
			for i, m in held do
				t.expect(hasXhigh(m)).toBe(false)
				if i > 1 then
					t.expect(held[i - 1] < m).toBe(true)
				end
			end

			for _, act in models.ACTIVITIES do
				for _, lvl in rounds.LEVELS do
					local s = models.resolveActivity(l, "agy", act, lvl :: any)
					t.expect(s ~= nil and s.model ~= "").toBe(true)
					local spec = s :: models.Spec
					t.expect(spec.effort == "xhigh").toBe(false)
					t.expect(hasXhigh(spec.model)).toBe(false)
				end
			end
		end
	)

	it("AC2: every writer and its review at the same risk level on agy resolves same-model=no", function()
		local l = root()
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
				local rev = models.resolveReview(l, "agy", reviewAct, level, { writer.model }) :: models.Spec
				t.expect(rev.sameAsAuthor).toBe(nil)
				local line = modelcmd.line(reviewAct, level, rev, rev.sameAsAuthor == true)
				t.expect(has(line, "same-model=no")).toBe(true)
				t.expect(has(line, "same-model=yes")).toBe(false)
			end
		end
	end)

	it("AC2: synthetic fixture TOML pins exact alias, review-table, and activity resolution", function()
		local l = { models.parse(SYNTHETIC, ".models.toml") }
		models.config(l)
		local function alias(a: string): string?
			local s = models.resolveAlias(l, "agy", a)
			return if s then s.model else nil
		end
		t.expect(alias("xlight")).toBe("gemini-4-hydrogen-medium")
		t.expect(alias("light")).toBe("gemini-4-hydrogen-high")
		t.expect(alias("heavy")).toBe("gemini-4-neon-high")
		t.expect(alias("ultra")).toBe("gemini-4-carbon-high")
		t.expect(models.modelsOf(l, "agy")).toEqual({
			"gemini-4-carbon-high",
			"gemini-4-carbon-medium",
			"gemini-4-hydrogen-high",
			"gemini-4-hydrogen-medium",
			"gemini-4-neon-high",
			"gemini-4-neon-medium",
		})
		local function pick(act: string, lvl: rounds.Level): string?
			local s = models.resolveActivity(l, "agy", act, lvl)
			return if s then s.model else nil
		end
		t.expect(pick("idea", "normal")).toBe("gemini-4-hydrogen-medium")
		t.expect(pick("idea-challenge", "normal")).toBe("gemini-4-neon-medium")
		t.expect(pick("design", "easy")).toBe("gemini-4-hydrogen-medium")
		t.expect(pick("design", "normal")).toBe("gemini-4-neon-high")
		t.expect(pick("design-review", "normal")).toBe("gemini-4-carbon-medium")
		t.expect(pick("design-review", "risky")).toBe("gemini-4-carbon-high")
	end)
end)
