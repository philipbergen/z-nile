--!strict
-- c0474 AC4 (updated by c0500): frozen 5e8f5eaa4 snapshot and models-pin.expected.txt stay byte-identical and
-- match modelspin.lines line-for-line; root .models.toml preserves c0474's structural non-model scope invariants
-- (dispatch settings, agent caps, CLI alias-presence sets, activity tiers/caps, zero xhigh) and modelspin.lines
-- renders cleanly without hard-pinning root model strings.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local modelspin = require("@tests/lib/modelspin")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local FIXTURES = `{TOP}/z-nile/tests/fixtures/models`
-- SHA-256 of the frozen 5e8f5eaa4 snapshot and its expected output (neither is edited).
local FROZEN_TOML_SHA256 = "10ef778b859b72230687aaaf0909e4f521d11ed18b6de0052797a42b0e4024be"
local FROZEN_PIN_SHA256 = "f590901e79eedce49103cc523c929420cb2ac229120e05be8a68da72dba233dd"

local function linesOf(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

return t.spec("c0474 pin scope and frozen snapshot", function(it)
	it(
		"AC4: root-5e8f5eaa4.models.toml and models-pin.expected.txt stay frozen and root .models.toml keeps structural scope invariants",
		function()
			local frozenRaw = fs.readFile(`{FIXTURES}/root-5e8f5eaa4.models.toml`)
			local wantRaw = fs.readFile(`{FIXTURES}/models-pin.expected.txt`)
			t.expect(serde.hash("sha256", frozenRaw)).toBe(FROZEN_TOML_SHA256)
			t.expect(serde.hash("sha256", wantRaw)).toBe(FROZEN_PIN_SHA256)

			-- Engine pin on the frozen snapshot still reproduces models-pin.expected.txt line-for-line
			local frozenLayers = { models.parse(frozenRaw, ".models.toml") }
			local gotFrozen = modelspin.lines(frozenLayers)
			local want = linesOf(wantRaw)
			local first = 0
			for i = 1, math.max(#gotFrozen, #want) do
				if gotFrozen[i] ~= want[i] then
					first = i
					break
				end
			end
			t.expect(
				if first == 0
					then ""
					else `line {first}: got {tostring(gotFrozen[first])}; want {tostring(want[first])}`
			).toBe("")
			t.expect(#gotFrozen).toBe(#want)

			-- Root .models.toml preserves structural non-model invariants relative to the frozen snapshot
			local rootLayers = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
			models.config(rootLayers)
			local rootLayer = rootLayers[1]
			local frozenLayer = frozenLayers[1]

			-- Dispatch auto_merge, timeout invariants, and agent caps preserved
			local rootSettings = models.settings(rootLayers)
			local frozenSettings = models.settings(frozenLayers)
			t.expect(rootSettings.autoMerge).toEqual(frozenSettings.autoMerge)
			t.expect(rootSettings.stallSeconds > 0).toBe(true)
			t.expect(rootSettings.toolSeconds >= rootSettings.stallSeconds).toBe(true)
			t.expect(rootLayer.clis.agent.max_calls).toBe(frozenLayer.clis.agent.max_calls)
			t.expect(rootLayer.clis.agent.max_minutes).toBe(frozenLayer.clis.agent.max_minutes)

			-- CLI alias-presence sets and zero xhigh
			for _, cli in { "claude", "agy" } do
				for _, alias in models.ALIASES do
					local entry = (rootLayer.clis[cli] :: any)[alias]
					t.expect(entry ~= nil and entry.model ~= "").toBe(true)
					t.expect(entry.effort == "xhigh").toBe(false)
					t.expect(hasXhigh(entry.model)).toBe(false)
				end
			end
			t.expect(rootLayer.clis.claude.ultra.effort).toBe("high")
			t.expect(rootLayer.clis.claude.ultra.context).toBe(1000000)
			-- c0640: grok's xlight matches agent's (still no heavy/ultra)
			t.expect(rootLayer.clis.grok.xlight ~= nil and rootLayer.clis.grok.xlight.model ~= "").toBe(true)
			t.expect(rootLayer.clis.grok.xlight.model).toBe(rootLayer.clis.agent.xlight.model)
			t.expect(rootLayer.clis.grok.light ~= nil and rootLayer.clis.grok.light.model ~= "").toBe(true)
			t.expect(rootLayer.clis.grok.heavy).toBe(nil)
			t.expect(rootLayer.clis.grok.ultra).toBe(nil)
			for _, alias in models.ALIASES do
				local entry = (rootLayer.clis.agent :: any)[alias]
				t.expect(entry ~= nil and entry.model ~= "").toBe(true)
				t.expect(entry.effort == "xhigh").toBe(false)
				t.expect(hasXhigh(entry.model)).toBe(false)
			end
			t.expect(rootLayer.clis.agent.review).toBe(nil)
			do
				local def = rootLayer.clis.kimi
				t.expect(def.xlight).toBe(nil)
				t.expect(def.light).toBe(nil)
				t.expect(def.heavy ~= nil and def.heavy.model ~= "").toBe(true)
				t.expect(def.ultra).toBe(nil)
			end
			t.expect(rootLayer.clis.agy.review ~= nil).toBe(true)
			for _, alias in { "light", "heavy" } do
				local rev = rootLayer.clis.agy.review[alias]
				t.expect(rev ~= nil and rev.model ~= "").toBe(true)
				t.expect(rev.effort).toBe(nil)
				t.expect(hasXhigh(rev.model)).toBe(false)
			end

			-- Legacy roles keep c0474's high-effort cap and non-model structure
			for _, role in { "idea-challenge", "design-challenge", "final-review" } do
				t.expect(rootLayer.roles[role].effort).toBe("high")
			end
			for role, fDef in frozenLayer.roles do
				local rDef = rootLayer.roles[role]
				t.expect(rDef ~= nil).toBe(true)
				t.expect(rDef.rank).toBe(fDef.rank)
				t.expect(rDef.max_tokens).toBe(fDef.max_tokens)
				t.expect(rDef.cli).toBe(fDef.cli)
				t.expect(rDef.runtime).toBe(fDef.runtime)
				t.expect(rDef.effort == "xhigh").toBe(false)
				t.expect(hasXhigh(rDef.model or "")).toBe(false)
			end
		end
	)

	it(
		"AC4: modelspin.lines renders root .models.toml cleanly with zero xhigh and models-pin-agy-ultra.expected.txt is structurally well-formed",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			local layers = { models.parse(raw, ".models.toml") }
			models.config(layers)
			local got = modelspin.lines(layers)
			local rendered = table.concat(got, "\n")
			t.expect(#got > 0).toBe(true)
			t.expect(hasXhigh(rendered)).toBe(false)
			for _, cli in models.CLIS do
				t.expect(has(rendered, `cli {cli} `)).toBe(true)
			end
			local agyModels = models.modelsOf(layers, "agy")
			t.expect(#agyModels > 0).toBe(true)
			t.expect(has(rendered, `  models {table.concat(agyModels, ",")} needsSession=true`)).toBe(true)
			for _, m in agyModels do
				t.expect(has(rendered, `  session {m}`)).toBe(true)
			end
			for _, act in models.ACTIVITIES do
				t.expect(has(rendered, `activity {act} `)).toBe(true)
			end
			t.expect(has(rendered, `  alias ultra {layers[1].clis.agy.ultra.model}@-`)).toBe(true)

			-- Fixture file models-pin-agy-ultra.expected.txt stays well-formed with zero xhigh
			local wantText = fs.readFile(`{FIXTURES}/models-pin-agy-ultra.expected.txt`)
			t.expect(#wantText > 0).toBe(true)
			t.expect(hasXhigh(wantText)).toBe(false)
			for _, cli in models.CLIS do
				t.expect(has(wantText, `cli {cli} `)).toBe(true)
			end
			for _, act in models.ACTIVITIES do
				t.expect(has(wantText, `activity {act} `)).toBe(true)
			end
		end
	)
end)
