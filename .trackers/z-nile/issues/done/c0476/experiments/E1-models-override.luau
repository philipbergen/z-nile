--!strict
-- E1: Prove the <game>/.models.toml 3D override recipe parses and merges cleanly over the root .models.toml.
-- Read-only over the checkout; writes nothing.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local rootText = fs.readFile(`{TOP}/.models.toml`)
local overrideText = table.concat({
	"# <game>/.models.toml (or .trackers/<game>/.models.toml in unified-tracker repos)",
	"[clis.agy]",
	'heavy = { model = "claude-opus-5-5-high" }',
	'ultra = { model = "claude-opus-5-5-high" }',
	"",
}, "\n")

local layers = {
	models.parse(rootText, ".models.toml"),
	models.parse(overrideText, "pickman/.models.toml"),
}

local heavy, hErr = models.resolveAlias(layers, "agy", "heavy")
assert(heavy ~= nil, `heavy alias failed: {hErr}`)
assert(heavy.model == "claude-opus-5-5-high", `expected claude-opus-5-5-high, got {heavy.model}`)

local ultra, uErr = models.resolveAlias(layers, "agy", "ultra")
assert(ultra ~= nil, `ultra alias failed: {uErr}`)
assert(ultra.model == "claude-opus-5-5-high", `expected claude-opus-5-5-high, got {ultra.model}`)

local light, lErr = models.resolveAlias(layers, "agy", "light")
assert(light ~= nil, `light alias failed: {lErr}`)
assert(light.model == "gemini-4-hydrogen-high", `expected root light inherited, got {light.model}`)

local designSpec, dErr = models.resolveActivity(layers, "agy", "design", "normal")
assert(designSpec ~= nil, `design normal failed: {dErr}`)
assert(designSpec.model == "claude-opus-5-5-high", `expected design normal override, got {designSpec.model}`)

local reviewNormal, rnErr = models.resolveReview(layers, "agy", "final-review", "normal", {})
assert(reviewNormal ~= nil, `final-review normal failed: {rnErr}`)
assert(
	reviewNormal.model == "gemini-4-carbon-medium",
	`expected review.heavy inherited, got {reviewNormal.model}`
)

local reviewRisky, rrErr = models.resolveReview(layers, "agy", "final-review", "risky", {})
assert(reviewRisky ~= nil, `final-review risky failed: {rrErr}`)
assert(
	reviewRisky.model == "claude-opus-5-5-high",
	`expected final-review risky ultra override, got {reviewRisky.model}`
)

print(
	`E1 PASS: heavy={heavy.model}, ultra={ultra.model}, light={light.model}, design(normal)={designSpec.model}, final-review(normal)={reviewNormal.model}, final-review(risky)={reviewRisky.model}`
)
