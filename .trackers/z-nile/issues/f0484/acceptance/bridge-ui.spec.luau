--!strict
-- f0484 AC5: drives bridge-ui.node.js over z-nile/app/{index.html,live.js} (gated via @tests/lib/nodecheck).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local OWN = string.match(debug.info(1, "s"), "^(.*)/[^/]+$") or "."
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function nodeScript(home: string): string
	local candidates = {
		`{OWN}/bridge-ui.node.js`,
		`{home}/tests/acceptance/f0484/bridge-ui.node.js`,
		`{TOP}/.trackers/z-nile/issues/f0484/acceptance/bridge-ui.node.js`,
		`{TOP}/.trackers/z-nile/issues/active/f0484/acceptance/bridge-ui.node.js`,
		`{TOP}/.trackers/z-nile/issues/done/f0484/acceptance/bridge-ui.node.js`,
	}
	for _, p in candidates do
		if fs.isFile(p) then
			return p
		end
	end
	error("cannot locate bridge-ui.node.js", 0)
end

return t.spec("f0484 browser New Idea paste detection and source-changed approval notices", function(it)
	it(
		"detects pasted sources in New Idea modal, surfaces sign-in errors, and renders escaped source-changed notices on idea, design, and landing approval pages",
		function()
			if not nodecheck.ok() then
				return
			end
			local home = fixture.physical(".") :: string
			local r = process.exec("node", { nodeScript(home), `{home}/app` })
			if not r.ok then
				error(`bridge-ui.node.js failed:\n{r.stdout}{r.stderr}`, 0)
			end
		end
	)
end)
