--!strict
-- c0474 AC2: agy's cost-optimal Gemini lineup and same-model=no for every writer/review pair at the same risk level.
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

return t.spec("c0474 agy lineup and same-model=no", function(it)
	it("AC2: [clis.agy] and [clis.agy.review] set the cost-optimal Gemini lineup", function()
		local l = root()
		local function alias(a: string): string?
			local s = models.resolveAlias(l, "agy", a)
			return if s then s.model else nil
		end
		t.expect(alias("xlight")).toBe("gemini-4-hydrogen-medium")
		t.expect(alias("light")).toBe("gemini-4-hydrogen-high")
		t.expect(alias("heavy")).toBe("gemini-4-neon-high")
		t.expect(alias("ultra")).toBe("gemini-4-carbon-high")

		local agy = l[1].clis.agy
		t.expect(agy.review.light.model).toBe("gemini-4-neon-medium")
		t.expect(agy.review.heavy.model).toBe("gemini-4-carbon-medium")

		t.expect(models.modelsOf(l, "agy")).toEqual({
			"gemini-4-carbon-high",
			"gemini-4-carbon-medium",
			"gemini-4-hydrogen-high",
			"gemini-4-hydrogen-medium",
			"gemini-4-neon-high",
			"gemini-4-neon-medium",
		})
		t.expect(table.find(models.modelsOf(l, "agy"), "gemini-4-hydrogen-xhigh")).toBe(nil)

		local function pick(act: string, lvl: rounds.Level): string?
			local s = models.resolveActivity(l, "agy", act, lvl)
			return if s then s.model else nil
		end
		t.expect(pick("idea", "normal")).toBe("gemini-4-hydrogen-medium")
		t.expect(pick("idea-challenge", "normal")).toBe("gemini-4-neon-medium")
		t.expect(pick("design", "easy")).toBe("gemini-4-hydrogen-medium")
		t.expect(pick("design", "normal")).toBe("gemini-4-neon-high")
		t.expect(pick("design", "risky")).toBe("gemini-4-neon-high")
		t.expect(pick("design-review", "easy")).toBe("gemini-4-neon-medium")
		t.expect(pick("design-review", "normal")).toBe("gemini-4-carbon-medium")
		t.expect(pick("design-review", "risky")).toBe("gemini-4-carbon-high")
		t.expect(pick("approve", "normal")).toBe("gemini-4-neon-high")
	end)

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
end)
