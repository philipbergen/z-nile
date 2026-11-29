--!strict
-- f0483 AC3: `zn init` and `zn init --models` scan installed CLIs, recommend Gemini 4 Cost-Optimal
-- (falling back to claude), mark new models, warn on xhigh, flag same-family reviews, and write valid .models.toml.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec(
	"f0483 AC3 live CLI scanning, presets, new-model marks, xhigh and same-family checks",
	function(it)
		it(
			"verifies CLI scanning, presets, new marks, xhigh warning, and same-family flags in Go tests",
			function()
				local here = zn.checkout()
				if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
					error("missing z-nile/go/internal/setup package", 0)
				end
				local godir, env = zn.copyGo("f0483-init-models")
				local r1 = zn.goTest(
					godir,
					env,
					"./internal/setup",
					"TestScanCLIs|TestPresets|TestNewModels|TestXHighWarning|TestSameFamily|TestWizardModels"
				)
				if not r1.ok then
					error(`go test ./internal/setup models failed:\n{r1.stdout}\n{r1.stderr}`, 0)
				end
				local r2 = zn.goTest(godir, env, "./cmd/zn", "TestInitModels")
				if not r2.ok then
					error(`go test ./cmd/zn TestInitModels failed:\n{r2.stdout}\n{r2.stderr}`, 0)
				end
			end
		)

		it(
			"refuses `zn init --models` without a terminal and keeps engine models validation green",
			function()
				local godir, env = zn.copyGo("f0483-models-notty")
				local base = zn.fresh("f0483-models-notty-repo")
				local bin = `{base}/zn-bin`
				local build = process.exec(
					"go",
					{ "build", "-o", bin, "./cmd/zn" },
					{ cwd = godir, env = env }
				)
				if not build.ok then
					error(`go build ./cmd/zn failed: {build.stderr}`, 0)
				end
				local res = process.exec(bin, { "init", "--models" }, { cwd = base, env = env })
				t.expect(res.code).toBe(2)
				t.expect(string.find(res.stderr, "terminal", 1, true) ~= nil).toBe(true)

				-- Verify the emitted Gemini 4 Cost-Optimal preset parses and resolves cleanly in Luau models.luau.
				local agyPreset = [[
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
				local layers = { models.parse(agyPreset, ".models.toml") }
				models.config(layers)
				local function checkPair(w: string, r: string, lvl: rounds.Level)
					local ws = models.resolveActivity(layers, "agy", w, lvl)
					t.expect(ws ~= nil).toBe(true)
					local rs = models.resolveActivity(layers, "agy", r, lvl, (ws :: models.Spec).model)
					t.expect(rs ~= nil).toBe(true)
					t.expect((rs :: models.Spec).sameAsAuthor).toBe(nil)
				end
				for _, pair in models.PAIRS do
					checkPair(pair[1], pair[2], "normal")
					if pair[1] ~= "idea" then
						checkPair(pair[1], pair[2], "easy")
						checkPair(pair[1], pair[2], "risky")
					end
				end
			end
		)
	end
)
