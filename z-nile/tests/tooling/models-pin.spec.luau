--!strict
-- f0421 slice 3, AC28: nothing changes for a table that does not use slice 3's keys. The root `.models.toml` as origin/main
-- held it at 5e8f5eaa4 (tests/fixtures/models/root-5e8f5eaa4.models.toml) resolves every activity, the answers, trace and fix
-- included, at easy, normal and risky, for all five CLIs, for no session and for each model a session may name, and gives the
-- same can-lists, deliverers, needs, waiting lines, aliases, builder guesses and refusals as the engine gave before slice 3
-- (tests/fixtures/models/models-pin.expected.txt, captured from that engine and committed before any engine change). The
-- real root file is tied to tests/fixtures/models/models-pin-agy-ultra.expected.txt (and, with agy's table restored to
-- root-5e8f5eaa4.models.toml's, to models-pin.expected.txt) while it has no [catalog] (S1b's seed retires that case). Outside the pin: what the
-- identity change makes one model (`-fast`, `none`, `minimal`; the pin's authors carry none of them), which
-- tests/tooling/models-identity.spec.luau covers.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local modelspin = require("@tests/lib/modelspin")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local FIXTURES = "tests/fixtures/models"

local function expected(): { string }
	local out: { string } = {}
	for line in string.gmatch(fs.readFile(`{FIXTURES}/models-pin.expected.txt`), "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

local function frozen(): { models.Layer }
	return { models.parse(fs.readFile(`{FIXTURES}/root-5e8f5eaa4.models.toml`), ".models.toml") }
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

local function expectedAgyModels(agy: any): { string }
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

return t.spec("f0421 slice 3: every answer for today's root table is pinned", function(it)
	it("the frozen root table gives every pinned answer, line for line", function()
		local now = modelspin.lines(frozen())
		local want = expected()
		-- the first line that differs, so a red run names the answer that changed
		local first = 0
		for i = 1, math.max(#now, #want) do
			if now[i] ~= want[i] then
				first = i
				break
			end
		end
		t.expect(
			if first == 0
				then ""
				else `line {first}: got {tostring(now[first])}; want {tostring(want[first])}`
		)
			.toBe("")
		t.expect(#now).toBe(#want)
	end)

	it(
		"the pin covers what it says: five CLIs, agy's five session models and the answer activities",
		function()
			-- computed by the engine, so this case fails when the engine cannot answer (review-005 F11)
			local now = table.concat(modelspin.lines(frozen()), "\n")
			for _, cli in models.CLIS do
				t.expect(string.find(now, `cli {cli} `, 1, true) ~= nil).toBe(true)
			end
			for _, m in
				{
					"gemini-4-argon-high",
					"gemini-4-argon-medium",
					"gemini-4-neon-high",
					"gemini-4-neon-low",
					"gemini-4-neon-medium",
				}
			do
				t.expect(string.find(now, `  session {m}\n`, 1, true) ~= nil).toBe(true)
			end
			for _, act in { "design-answer", "final-answer", "trace", "fix" } do
				t.expect(string.find(now, `    {act}/risky `, 1, true) ~= nil).toBe(true)
			end
			t.expect(string.find(
				now,
				-- f0459: agy hands a review on another of its models to ./zn dispatch, so it waits for agy plain
				"  normal waiting=final-review/normal (heavy: claude, agent, kimi, agy)",
				1,
				true
			) ~= nil).toBe(true)
		end
	)

	it(
		"the real root file loads cleanly, preserves structural lineup invariants and renders modelspin.lines with zero xhigh while it has no [catalog] (S1b's seed retires this case)",
		function()
			local top = (
				string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", "")
			)
			local raw = fs.readFile(`{top}/.models.toml`)
			local layers = { models.parse(raw, ".models.toml") }
			if layers[1].catalog ~= nil then
				t.assert(true, "skip: root .models.toml already seeded [catalog] (retired by AC32)")
				return -- S1b seeded the root file: its answers are AC32's to pin
			end
			models.config(layers)
			local agy = layers[1].clis.agy
			t.expect(agy ~= nil and agy.ultra ~= nil and agy.ultra.model ~= "").toBe(true)
			local ultra = models.resolveAlias(layers, "agy", "ultra")
			t.expect(ultra ~= nil and ultra.model).toBe(agy.ultra.model)
			local wantAgyModels = expectedAgyModels(agy)
			t.expect(#wantAgyModels >= 2).toBe(true)
			t.expect(models.modelsOf(layers, "agy")).toEqual(wantAgyModels)

			-- Non-model structure matches the frozen snapshot's dispatch settings and CLI tier shapes
			local frozenLayers = frozen()
			local rootSettings = models.settings(layers)
			local frozenSettings = models.settings(frozenLayers)
			t.expect(rootSettings.autoMerge).toEqual(frozenSettings.autoMerge)
			t.expect(rootSettings.stallSeconds > 0).toBe(true)
			t.expect(rootSettings.toolSeconds >= rootSettings.stallSeconds).toBe(true)
			t.expect(layers[1].clis.agent.max_calls).toBe(frozenLayers[1].clis.agent.max_calls)
			t.expect(layers[1].clis.agent.max_minutes).toBe(frozenLayers[1].clis.agent.max_minutes)

			-- modelspin.lines renders all 5 CLIs, all configured agy sessions, all activities, zero xhigh
			local rendered = table.concat(modelspin.lines(layers), "\n")
			t.expect(hasXhigh(rendered)).toBe(false)
			for _, cli in models.CLIS do
				t.expect(has(rendered, `cli {cli} `)).toBe(true)
			end
			t.expect(has(rendered, `  models {table.concat(wantAgyModels, ",")} needsSession=true`))
				.toBe(true)
			for _, m in wantAgyModels do
				t.expect(has(rendered, `  session {m}`)).toBe(true)
			end
			for _, act in models.ACTIVITIES do
				t.expect(has(rendered, `activity {act} `)).toBe(true)
			end
			t.expect(has(rendered, `  alias ultra {agy.ultra.model}@-`)).toBe(true)
		end
	)
end)
