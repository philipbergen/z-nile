--!strict
-- f0459 E1: the root .models.toml with agy's block replaced by the decided lineup parses and resolves each alias and each
-- review alias to the decided id, with one session model (the model the transcript names).
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local text = fs.readFile(".models.toml")
local start = string.find(text, "\n[clis.agy]\n", 1, true) :: number
local stop = string.find(text, "\n[activities.idea]\n", 1, true) :: number
local block = [=[
[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-xhigh" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
heavy = { model = "gemini-4-argon-high" }

]=]
local patched = string.sub(text, 1, start) .. block .. string.sub(text, stop + 1)
local layer = models.parse(patched, ".models.toml")
local layers = { layer }
for _, a in { "xlight", "light", "heavy", "ultra" } do
	local spec, why = models.resolveAlias(layers, "agy", a)
	print(a, if spec then spec.model else why)
end
print("modelsOf", table.concat(models.modelsOf(layers, "agy"), ","))
print("needsSession", models.needsSession(layers, "agy"))
for _, act in { "idea", "design", "design-review", "code", "final-review", "idea-challenge" } do
	for _, lvl in { "easy", "normal", "risky" } do
		local spec, why = models.resolveReview(layers, "agy", act, lvl :: any, {}, nil)
		print(act, lvl, if spec then spec.model else why)
	end
end
