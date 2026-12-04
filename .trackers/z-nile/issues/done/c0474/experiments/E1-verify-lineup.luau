--!strict
-- E1: verify the proposed c0474 .models.toml edits in memory against models.luau and modelspin.luau.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local modelspin = require("@tests/lib/modelspin")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local rootRaw = fs.readFile(`{TOP}/.models.toml`)
local frozenRaw = fs.readFile(`{TOP}/z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml`)

local function replaceOnce(text: string, from: string, to: string, label: string): string
	local a, b = string.find(text, from, 1, true)
	if not a or not b then
		error(`missing {label}: {from}`, 2)
	end
	return string.sub(text, 1, a - 1) .. to .. string.sub(text, b + 1)
end

-- Apply c0474's exact edits in memory
local patched = rootRaw
patched = replaceOnce(
	patched,
	'[roles.idea-challenge]\nmodel = "claude-opus-5-5"\ncli = "claude"\nruntime = "claude-cli"\nrank = 4\nmax_tokens = 300000\neffort = "xhigh"',
	'[roles.idea-challenge]\nmodel = "claude-opus-5-5"\ncli = "claude"\nruntime = "claude-cli"\nrank = 4\nmax_tokens = 300000\neffort = "high"',
	"roles.idea-challenge"
)
patched = replaceOnce(
	patched,
	'[roles.design-challenge]\nmodel = "claude-opus-5-5"\ncli = "claude"\nruntime = "claude-cli"\nrank = 4\nmax_tokens = 3000000\neffort = "xhigh"',
	'[roles.design-challenge]\nmodel = "claude-opus-5-5"\ncli = "claude"\nruntime = "claude-cli"\nrank = 4\nmax_tokens = 3000000\neffort = "high"',
	"roles.design-challenge"
)
patched = replaceOnce(
	patched,
	'[roles.final-review]\nmodel = "claude-fable-5-2"\ncli = "claude"\nruntime = "claude-cli"\nrank = 4\nmax_tokens = 2000000\neffort = "xhigh"',
	'[roles.final-review]\nmodel = "claude-fable-5-2"\ncli = "claude"\nruntime = "claude-cli"\nrank = 4\nmax_tokens = 2000000\neffort = "high"',
	"roles.final-review"
)
patched = replaceOnce(
	patched,
	'ultra = { model = "claude-fable-5-2", effort = "xhigh", context = 1000000 }',
	'ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }',
	"clis.claude.ultra"
)
patched = replaceOnce(
	patched,
	[[[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-xhigh" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
heavy = { model = "gemini-4-argon-high" }]],
	[[[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-argon-high" }]],
	"clis.agy"
)
patched = replaceOnce(
	patched,
	[[[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"]],
	[[[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"]],
	"activities.idea..design"
)
patched = replaceOnce(
	patched,
	[[[activities.final-review]
max_tokens = 2000000
easy = "light"
normal = "heavy"
risky = "ultra"]],
	[[[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"]],
	"activities.final-review"
)

local layers = { models.parse(patched, ".models.toml") }
models.config(layers)

-- 1. Check zero xhigh in [clis.*] and [roles.*]
local layer = layers[1]
for cli, def in layer.clis do
	for _, k in { "xlight", "light", "heavy", "ultra" } do
		local s = def[k]
		if s then
			assert(s.effort ~= "xhigh", `{cli}.{k} effort is xhigh`)
			assert(
				not string.find(string.lower(s.model), "xhigh", 1, true),
				`{cli}.{k} model has xhigh: {s.model}`
			)
		end
	end
	if def.review then
		for k, s in def.review do
			assert(s.effort ~= "xhigh", `{cli}.review.{k} effort is xhigh`)
			assert(
				not string.find(string.lower(s.model), "xhigh", 1, true),
				`{cli}.review.{k} model has xhigh`
			)
		end
	end
end
for role, def in layer.roles do
	assert(def.effort ~= "xhigh", `roles.{role} effort is xhigh`)
	assert(not string.find(string.lower(def.model or ""), "xhigh", 1, true), `roles.{role} model has xhigh`)
end
print("E1.1 zero xhigh: PASS")

-- 2. Check agy same-model=no for all same-risk writer/review pairs
local pairs = {
	{ "idea", "idea-challenge" },
	{ "design", "design-review" },
	{ "raft", "raft-review" },
	{ "code", "final-review" },
}
for _, p in pairs do
	for _, lvl in rounds.LEVELS do
		local w = models.resolveActivity(layers, "agy", p[1], lvl :: rounds.Level)
		local r = models.resolveActivity(layers, "agy", p[2], lvl :: rounds.Level)
		assert(w ~= nil and r ~= nil, `missing {p[1]}/{p[2]} at {lvl}`)
		assert(
			not models.sameModel(w.model, r.model),
			`sameModel true for {p[1]}({w.model}) vs {p[2]}({r.model}) at {lvl}`
		)
		local rev = models.resolveReview(layers, "agy", p[2], lvl :: rounds.Level, { w.model })
		assert(rev ~= nil and rev.sameAsAuthor == nil, `sameAsAuthor set for {p[2]} at {lvl}`)
	end
end
print("E1.2 agy same-model=no: PASS")

-- 3. Check deliverers and modelsOf
local function csv(list: { string }): string
	return table.concat(list, ",")
end
assert(
	csv(models.deliverers(layers, "idea", "normal")) == "claude,agy",
	csv(models.deliverers(layers, "idea", "normal"))
)
assert(
	csv(models.deliverers(layers, "idea-challenge", "normal")) == "claude,grok,agy",
	csv(models.deliverers(layers, "idea-challenge", "normal"))
)
assert(
	csv(models.deliverers(layers, "design", "normal")) == "claude,agent,kimi,agy",
	csv(models.deliverers(layers, "design", "normal"))
)
assert(
	csv(models.modelsOf(layers, "agy"))
		== "gemini-3.8-flash-high,gemini-4-argon-high,gemini-4-carbon-high,gemini-4-hydrogen-high,gemini-4-neon-high,gemini-4-neon-medium",
	csv(models.modelsOf(layers, "agy"))
)
print("E1.3 deliverers and modelsOf: PASS")

-- 4. Check restoring changed keys reproduces models-pin.expected.txt
local restored = patched
local fa = (string.find(frozenRaw, "\n%[clis%.agy%]\n") :: number) + 1
local fb = string.find(frozenRaw, "\n%[activities%.idea%]", fa) :: number
local la = (string.find(restored, "\n%[clis%.agy%]\n") :: number) + 1
local lb = string.find(restored, "\n%[activities%.idea%]", la) :: number
restored = string.sub(restored, 1, la - 1) .. string.sub(frozenRaw, fa, fb - 1) .. string.sub(restored, lb)
restored = replaceOnce(
	restored,
	'ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }',
	'ultra = { model = "claude-fable-5-2", effort = "xhigh", context = 1000000 }',
	"restore claude.ultra"
)
-- Restore the 3 roles' effort and the 4 changed activities cleanly
local function restoreSection(src: string, frozen: string, header: string): string
	local a1, b1 = string.find(src, header, 1, true)
	local end1 = string.find(src, "\n%[", (b1 :: number) + 1) or (#src + 1)
	local a2, b2 = string.find(frozen, header, 1, true)
	local end2 = string.find(frozen, "\n%[", (b2 :: number) + 1) or (#frozen + 1)
	return string.sub(src, 1, (a1 :: number) - 1)
		.. string.sub(frozen, a2 :: number, end2 - 1)
		.. string.sub(src, end1)
end
restored = restoreSection(restored, frozenRaw, "[roles.idea-challenge]\n")
restored = restoreSection(restored, frozenRaw, "[roles.design-challenge]\n")
restored = restoreSection(restored, frozenRaw, "[roles.final-review]\n")
restored = restoreSection(restored, frozenRaw, "[activities.idea]\n")
restored = restoreSection(restored, frozenRaw, "[activities.idea-challenge]\n")
restored = restoreSection(restored, frozenRaw, "[activities.design]\n")
restored = restoreSection(restored, frozenRaw, "[activities.final-review]\n")

local gotLines = modelspin.lines({ models.parse(restored, ".models.toml") })
local wantLines: { string } = {}
for line in string.gmatch(fs.readFile(`{TOP}/z-nile/tests/fixtures/models/models-pin.expected.txt`), "[^\n]+") do
	table.insert(wantLines, line)
end
assert(#gotLines == #wantLines, `line count {#gotLines} ~= {#wantLines}`)
for i = 1, #wantLines do
	assert(gotLines[i] == wantLines[i], `line {i}: got {gotLines[i]}, want {wantLines[i]}`)
end
print("E1.4 restored matches models-pin.expected.txt: PASS")
