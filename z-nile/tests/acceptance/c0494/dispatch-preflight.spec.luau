--!strict
-- c0494 AC2: `./zn dispatch` preflights the selected CLI's live model catalog before launching the
-- model step and fails fast naming stale `.models.toml` keys and available replacements with zero
-- prompt invocations and zero tokens spent, never caches the catalog across runs, never rewrites
-- `.models.toml`, and leaves `--dry-run` and `claude` unaffected.
local fakecli = require("@tests/lib/fakecli")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

local MODELS = [[
[dispatch]
stall_seconds = 120
tool_seconds = 240

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.grok]
light = { model = "grok-4.7", effort = "high" }

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }

[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-argon-high" }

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

local AGY_LIVE_NO_ARGON = table.concat({
	"gemini-4-neon-high\tGemini 4 Neon (High)",
	"gemini-4-neon-medium\tGemini 4 Neon (Medium)",
	"gemini-4-carbon-high\tGemini 4 Carbon (High)",
	"gemini-4-carbon-medium\tGemini 4 Carbon (Medium)",
	"gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)",
	"gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)",
	"",
}, "\n")

local AGY_LIVE_WITH_ARGON = AGY_LIVE_NO_ARGON .. "gemini-4-argon-high\tGemini 4 Argon (High)\n"

local GROK_LIVE_NO_47 = table.concat({
	"Available models:",
	"  - grok-4.6",
	"  * grok-4.5 (default)",
	"",
}, "\n")

return t.spec("c0494 ./zn dispatch live CLI model preflight", function(it)
	local h = fakecli.new("c0494-disp-pre", {
		[".models.toml"] = MODELS,
		[".trackers/pickman/issues/c0010/c0010.md"] = trackerfix.stub(
			"c0010",
			"preflight-thing",
			"new-quiet-copper-falcon"
		),
		[".trackers/pickman/issues/c0020/c0020.md"] = trackerfix.stub(
			"c0020",
			"second-thing",
			"new-quiet-copper-falcon"
		),
	})

	it(
		"AC2: ./zn dispatch fails fast before starting the CLI when any configured model for that CLI is missing or the catalog fails",
		function()
			fakecli.clear(h)
			-- agy.review.heavy is gemini-4-argon-high, which live catalog retired even though design/normal's heavy is present
			fs.writeFile(`{h.fakes}/agy.models`, AGY_LIVE_NO_ARGON)
			local beforeModels = fs.readFile(`{h.f.main}/.models.toml`)

			local r = fakecli.zn(h, { "dispatch", "z-design", "c0010", "--cli", "agy" })
			t.expect(r.ok).toBe(false)
			local combined = r.stdout .. "\n" .. r.stderr
			t.expect(has(combined, "[clis.agy.review].heavy")).toBe(true)
			t.expect(has(combined, "gemini-4-argon-high")).toBe(true)
			t.expect(has(combined, "gemini-4-carbon-high")).toBe(true)
			-- Zero prompt invocations and zero tokens spent
			t.expect(fakecli.log(h)).toBe("")
			local st = fakecli.state(h, "c0010")
			t.expect(st.outcome).toBe("failed")
			t.expect(st.tokens or 0).toBe(0)
			-- .models.toml never rewritten
			t.expect(fs.readFile(`{h.f.main}/.models.toml`)).toBe(beforeModels)

			-- Also works for grok when grok-4.7 is retired
			fakecli.clear(h)
			fs.writeFile(`{h.fakes}/grok.models`, GROK_LIVE_NO_47)
			local rGrok = fakecli.zn(h, { "dispatch", "z-raft", "c0010", "--cli", "grok" })
			-- z-raft normal is light -> grok-4.7
			t.expect(rGrok.ok).toBe(false)
			t.expect(has(rGrok.stderr .. rGrok.stdout, "[clis.grok].light")).toBe(true)
			t.expect(has(rGrok.stderr .. rGrok.stdout, "grok-4.7")).toBe(true)
			t.expect(has(rGrok.stderr .. rGrok.stdout, "grok-4.6")).toBe(true)
			t.expect(fakecli.log(h)).toBe("")

			-- Catalog command exits non-zero -> fail closed before starting prompt
			fakecli.clear(h)
			fs.writeFile(`{h.fakes}/agy.models`, "")
			fs.writeFile(`{h.fakes}/agy.models.rc`, "1")
			local rFail = fakecli.zn(h, { "dispatch", "z-design", "c0010", "--cli", "agy" })
			t.expect(rFail.ok).toBe(false)
			t.expect(has(rFail.stderr .. rFail.stdout, "agy models")).toBe(true)
			t.expect(fakecli.log(h)).toBe("")

			-- Empty catalog -> fail closed before starting prompt
			fakecli.clear(h)
			fs.writeFile(`{h.fakes}/agy.models`, "Fetching available models...\n")
			local rEmpty = fakecli.zn(h, { "dispatch", "z-design", "c0010", "--cli", "agy" })
			t.expect(rEmpty.ok).toBe(false)
			t.expect(fakecli.log(h)).toBe("")
		end
	)

	it(
		"AC2: ./zn dispatch does not cache the live catalog across runs, runs normally when valid, and leaves claude and --dry-run unaffected",
		function()
			fakecli.clear(h)
			fs.writeFile(`{h.fakes}/agy.models`, AGY_LIVE_WITH_ARGON)

			-- Valid catalog -> step runs and succeeds
			local rOk = fakecli.zn(h, { "dispatch", "z-design", "c0010", "--cli", "agy" })
			if not rOk.ok then
				error(`dispatch valid agy failed ({rOk.code}): {rOk.stdout}\n{rOk.stderr}`)
			end
			t.expect(has(fakecli.log(h), "agy step=z-design")).toBe(true)
			t.expect(has(rOk.stdout, "411 tokens")).toBe(true)

			-- Live catalog immediately retires gemini-4-neon-high -> second dispatch fails fast (c0754 5-minute TTL cache bypassed)
			fakecli.clear(h)
			local noNeon = (string.gsub(AGY_LIVE_WITH_ARGON, "gemini%-4%-neon%-high\t[^\n]+\n", "", 1))
			fs.writeFile(`{h.fakes}/agy.models`, noNeon)
			local rStale = fakecli.zn(h, { "dispatch", "z-design", "c0020", "--cli", "agy" }, {
				ZN_MODEL_PREFLIGHT_CACHE = "off",
			})
			t.expect(rStale.ok).toBe(false)
			t.expect(has(rStale.stderr .. rStale.stdout, "[clis.agy].heavy")).toBe(true)
			t.expect(has(rStale.stderr .. rStale.stdout, "gemini-4-neon-high")).toBe(true)
			t.expect(has(rStale.stderr .. rStale.stdout, "gemini-4-neon-medium")).toBe(true)
			t.expect(fakecli.log(h)).toBe("")

			-- --dry-run starts nothing even with a failing catalog
			fs.writeFile(`{h.fakes}/agy.models.rc`, "1")
			local rDry = fakecli.zn(h, { "dispatch", "z-design", "c0020", "--cli", "agy", "--dry-run" })
			t.expect(rDry.ok).toBe(true)
			t.expect(fakecli.log(h)).toBe("")

			-- claude (no catalog command) still dispatches normally
			fakecli.clear(h)
			local rClaude = fakecli.zn(h, { "dispatch", "z-design", "c0020", "--cli", "claude" })
			if not rClaude.ok then
				error(`dispatch claude failed ({rClaude.code}): {rClaude.stdout}\n{rClaude.stderr}`)
			end
			t.expect(has(fakecli.log(h), "claude step=z-design")).toBe(true)
		end
	)
end)
