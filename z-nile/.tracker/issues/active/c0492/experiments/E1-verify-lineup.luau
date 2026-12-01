--!strict
-- E1 for c0492: verify in memory that replacing [clis.agy].xlight with gemini-4-hydrogen-medium and
-- [clis.agy.review].heavy with gemini-4-carbon-medium loads cleanly, stays xhigh-free, keeps same-model=no on every
-- same-risk writer/review pair on agy, keeps every other agy entry and every non-agy CLI unchanged, and keeps the
-- frozen pin restoration intact.
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local models = require("@znile/engine/models")
local modelspin = require("@tests/lib/modelspin")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local origRaw = fs.readFile(`{TOP}/.models.toml`)

local patched, n1 = string.gsub(
	origRaw,
	'xlight = { model = "gemini%-3%.8%-flash%-high" }',
	'xlight = { model = "gemini-4-hydrogen-medium" }',
	1
)
assert(n1 == 1, `expected 1 xlight replacement, got {n1}`)
local n2: number
patched, n2 = string.gsub(
	patched,
	'heavy = { model = "gemini%-4%-argon%-high" }',
	'heavy = { model = "gemini-4-carbon-medium" }',
	1
)
assert(n2 == 1, `expected 1 review.heavy replacement, got {n2}`)

local origLayers = { models.parse(origRaw, ".models.toml") }
models.config(origLayers)
local newLayers = { models.parse(patched, ".models.toml") }
models.config(newLayers)

-- 1. Exact agy lineup and modelsOf
local function alias(l: { models.Layer }, a: string): string?
	local s = models.resolveAlias(l, "agy", a)
	return if s then s.model else nil
end
assert(alias(newLayers, "xlight") == "gemini-4-hydrogen-medium", "xlight")
assert(alias(newLayers, "light") == "gemini-4-hydrogen-high", "light")
assert(alias(newLayers, "heavy") == "gemini-4-neon-high", "heavy")
assert(alias(newLayers, "ultra") == "gemini-4-carbon-high", "ultra")
local agyTbl = newLayers[1].clis.agy
assert(agyTbl.review.light.model == "gemini-4-neon-medium", "review.light")
assert(agyTbl.review.heavy.model == "gemini-4-carbon-medium", "review.heavy")

local wantModels = {
	"gemini-4-carbon-high",
	"gemini-4-carbon-medium",
	"gemini-4-hydrogen-high",
	"gemini-4-hydrogen-medium",
	"gemini-4-neon-high",
	"gemini-4-neon-medium",
}
local gotModels = models.modelsOf(newLayers, "agy")
assert(
	table.concat(gotModels, ",") == table.concat(wantModels, ","),
	`modelsOf mismatch: {table.concat(gotModels, ",")}`
)

-- 2. Zero xhigh anywhere in [clis.*] and [roles.*] and resolved activities
local function hasXhigh(s: string): boolean
	return string.find(string.lower(s), "xhigh", 1, true) ~= nil
end
for cli, def in newLayers[1].clis do
	for _, a in models.ALIASES do
		local sp = (def :: any)[a]
		if sp then
			assert(sp.effort ~= "xhigh" and not hasXhigh(sp.model), `xhigh in {cli}.{a}`)
		end
	end
	if def.review then
		for a, sp in def.review do
			assert(sp.effort ~= "xhigh" and not hasXhigh(sp.model), `xhigh in {cli}.review.{a}`)
		end
	end
end
for role, def in newLayers[1].roles do
	assert(def.effort ~= "xhigh" and not hasXhigh(def.model or ""), `xhigh in roles.{role}`)
end

-- 3. same-model=no on every same-risk writer/review pair on agy
local pairs = {
	{ "idea", "idea-challenge" },
	{ "design", "design-review" },
	{ "raft", "raft-review" },
	{ "code", "final-review" },
}
for _, pair in pairs do
	for _, lvl in rounds.LEVELS do
		local level: any = lvl
		local w = models.resolveActivity(newLayers, "agy", pair[1], level) :: models.Spec
		local r = models.resolveActivity(newLayers, "agy", pair[2], level) :: models.Spec
		assert(not models.sameModel(w.model, r.model), `sameModel for {pair[1]}/{pair[2]} at {lvl}`)
		local rev = models.resolveReview(newLayers, "agy", pair[2], level, { w.model }) :: models.Spec
		assert(rev.sameAsAuthor == nil, `sameAsAuthor set for {pair[2]} at {lvl}`)
		local line = modelcmd.line(pair[2], level, rev, rev.sameAsAuthor == true)
		assert(string.find(line, "same-model=no", 1, true) ~= nil, `missing same-model=no: {line}`)
	end
end

-- 4. Non-agy CLIs unchanged across all aliases and activities
local acts = table.clone(models.ACTIVITIES)
for _, a in { "design-answer", "final-answer", "trace", "fix" } do
	table.insert(acts, a)
end
local function shown(s: models.Spec?, why: string?): string
	return if s
		then `{s.model}@{tostring(s.effort)} ctx={tostring(s.context)} tokens={tostring(s.maxTokens)}`
		else `- {tostring(why)}`
end
for _, cli in { "claude", "grok", "agent", "kimi" } do
	for _, a in models.ALIASES do
		assert(
			shown(models.resolveAlias(newLayers, cli, a)) == shown(models.resolveAlias(origLayers, cli, a)),
			`non-agy alias changed: {cli}.{a}`
		)
	end
	for _, act in acts do
		for _, lvl in rounds.LEVELS do
			assert(
				shown(models.resolveReview(newLayers, cli, act, lvl :: any, {}, nil))
					== shown(models.resolveReview(origLayers, cli, act, lvl :: any, {}, nil)),
				`non-agy activity changed: {cli}.{act}/{lvl}`
			)
		end
	end
end

-- 5. modelspin on patched root has no retired ids and contains both new ids
local pinLines = modelspin.lines(newLayers)
local pinText = table.concat(pinLines, "\n")
assert(string.find(pinText, "gemini-4-hydrogen-medium", 1, true) ~= nil, "missing hydrogen-medium in pin")
assert(string.find(pinText, "gemini-4-carbon-medium", 1, true) ~= nil, "missing carbon-medium in pin")
assert(string.find(pinText, "gemini-3.8-flash-high", 1, true) == nil, "retired flash-high still in pin")
assert(string.find(pinText, "gemini-4-argon-high", 1, true) == nil, "retired argon-high still in pin")

print(`E1 PASSED: agy modelsOf = {table.concat(gotModels, ", ")}; pin lines = {#pinLines}`)
