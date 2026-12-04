--!strict
-- f0482 AC4: verifies app-owner-ui.node.js's normalized SHA-256 (binding it into f0482's contract hash across
-- ID renumbering) and drives app-owner-ui.node.js over z-nile/app/{index.html,live.js} (gated via @tests/lib/nodecheck).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local NODE_SHA256 = "bd381bba0c621d28db087335f3695adb64cbf31828176c76264b20233114b723"

local function nodeScript(home: string): string
	local id = renamed.id("f0482")
	local root = string.match(home, "^(.*)/[^/]+$") or home
	local candidates = {
		`{home}/tests/` .. `acceptance/{id}/app-owner-ui.node.js`,
		`{root}/.trackers/z-nile/issues/{id}/acceptance/app-owner-ui.node.js`,
		`{root}/.trackers/z-nile/issues/active/{id}/acceptance/app-owner-ui.node.js`,
		`{root}/.trackers/z-nile/issues/done/{id}/acceptance/app-owner-ui.node.js`,
	}
	for _, p in candidates do
		if fs.isFile(p) then
			return p
		end
	end
	error("cannot locate app-owner-ui.node.js", 0)
end

return t.spec("f0482 browser SPA owner UI, token hygiene, shortcuts, and WCAG 2.1 AA", function(it)
	it(
		"pins app-owner-ui.node.js digest and passes all Node DOM, security, shortcut, and contrast assertions",
		function()
			local home = fixture.physical(".") :: string
			local scriptPath = nodeScript(home)
			local normalized = (string.gsub(fs.readFile(scriptPath), "[fdcR]%d%d%d%d", "ID"))
			t.expect(serde.hash("sha256", normalized)).toBe(NODE_SHA256)
			if not nodecheck.ok() then
				return
			end
			local r = process.exec("node", { scriptPath, `{home}/app` })
			if not r.ok then
				error(`app-owner-ui.node.js failed:\n{r.stdout}{r.stderr}`, 0)
			end
		end
	)
end)
