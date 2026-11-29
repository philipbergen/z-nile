--!strict
local models = require("@znile/engine/models")
local rounds = require("@znile/engine/rounds")

local PRESET = [[
[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
heavy = { model = "gemini-4-argon-high" }

[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "light"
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
max_tokens = 2000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]]

local layer = models.parse(PRESET, ".models.toml")
local layers = { layer }
models.config(layers)

local function checkPair(writerAct: string, reviewAct: string, lvl: rounds.Level)
	local wSpec, wErr = models.resolveActivity(layers, "agy", writerAct, lvl)
	assert(wSpec ~= nil, wErr or "writer nil")
	local rSpec, rErr = models.resolveActivity(layers, "agy", reviewAct, lvl, wSpec.model)
	assert(rSpec ~= nil, rErr or "review nil")
	assert(
		not rSpec.sameAsAuthor,
		`same-model on {writerAct}/{lvl} ({wSpec.model}) vs {reviewAct}/{lvl} ({rSpec.model})`
	)
	print(`PASS {writerAct}/{lvl}={wSpec.model} -> {reviewAct}/{lvl}={rSpec.model} sameAsAuthor=false`)
end
for _, pair in models.PAIRS do
	checkPair(pair[1], pair[2], "normal")
	if pair[1] ~= "idea" then
		checkPair(pair[1], pair[2], "easy")
		checkPair(pair[1], pair[2], "risky")
	end
end
