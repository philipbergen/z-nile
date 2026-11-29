--!strict
-- f0459 AC5: the root .models.toml's agy block is the 5-family Gemini lineup, each at the effort that its id carries, and
-- every activity of an agy worker resolves inside it (E1 of f0459 ran the same resolution on a patched copy). The idea
-- activity keeps `heavy`, and no other CLI's alias moves.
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

return t.spec("f0459 the agy lineup", function(it)
	it("AC5: agy's four aliases are flash-high, hydrogen-high, hydrogen-xhigh and carbon-high", function()
		local l = root()
		local function alias(a: string): string?
			local spec = models.resolveAlias(l, "agy", a)
			return if spec then spec.model else nil
		end
		t.expect(alias("xlight")).toBe("gemini-3.8-flash-high")
		t.expect(alias("light")).toBe("gemini-4-hydrogen-high")
		t.expect(alias("heavy")).toBe("gemini-4-hydrogen-xhigh")
		t.expect(alias("ultra")).toBe("gemini-4-carbon-high")
	end)

	it(
		"AC5: the reviews take neon-high (light) and argon-high (heavy), and a risky review takes carbon-high",
		function()
			local l = root()
			t.expect(pick(l, "agy", "final-review", "easy")).toBe("gemini-4-neon-high")
			t.expect(pick(l, "agy", "final-review", "normal")).toBe("gemini-4-argon-high")
			t.expect(pick(l, "agy", "final-review", "risky")).toBe("gemini-4-carbon-high")
			t.expect(pick(l, "agy", "design-review", "normal")).toBe("gemini-4-argon-high")
			t.expect(pick(l, "agy", "raft-review", "easy")).toBe("gemini-4-neon-high")
			t.expect(pick(l, "agy", "idea-challenge", "normal")).toBe("gemini-4-carbon-high")
		end
	)

	it(
		"AC5: the writers take flash, hydrogen-high and hydrogen-xhigh by risk, and idea stays heavy",
		function()
			local l = root()
			t.expect(pick(l, "agy", "design", "easy")).toBe("gemini-3.8-flash-high")
			t.expect(pick(l, "agy", "code", "normal")).toBe("gemini-4-hydrogen-high")
			t.expect(pick(l, "agy", "raft", "risky")).toBe("gemini-4-hydrogen-xhigh")
			for _, level in { "easy", "normal", "risky" } do
				t.expect(pick(l, "agy", "idea", level)).toBe("gemini-4-hydrogen-xhigh")
			end
		end
	)

	it(
		"AC5: the table holds exactly the six ids, none at medium effort, so a session on any of them is a model of agy",
		function()
			local held = models.modelsOf(root(), "agy")
			t.expect(held).toEqual({
				"gemini-3.8-flash-high",
				"gemini-4-argon-high",
				"gemini-4-carbon-high",
				"gemini-4-hydrogen-high",
				"gemini-4-hydrogen-xhigh",
				"gemini-4-neon-high",
			})
		end
	)

	it("AC5: another CLI's aliases are unchanged", function()
		local l = root()
		t.expect(pick(l, "claude", "code", "normal")).toBe("claude-sonnet-5-5")
		t.expect(pick(l, "claude", "final-review", "risky")).toBe("claude-fable-5-2")
		t.expect(pick(l, "grok", "design", "normal")).toBe("grok-4.7")
		t.expect(pick(l, "kimi", "code", "risky")).toBe("kimi-code-k3.1-pro")
		t.expect(pick(l, "agent", "code", "risky")).toBe("claude-opus-5-5")
	end)
end)
