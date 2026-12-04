--!strict
-- f0482 AC4: drives app-owner-ui.node.js over z-nile/app/{index.html,live.js} (gated via @tests/lib/nodecheck).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function nodeScript(home: string): string
	local id = renamed.id("f0482")
	local candidates = {
		`{home}/tests/` .. `acceptance/{id}/app-owner-ui.node.js`,
		`{home}/.tracker/issues/{id}/acceptance/app-owner-ui.node.js`,
		`{home}/.tracker/issues/active/{id}/acceptance/app-owner-ui.node.js`,
		`{home}/.tracker/issues/done/{id}/acceptance/app-owner-ui.node.js`,
	}
	for _, p in candidates do
		if fs.isFile(p) then
			return p
		end
	end
	error("cannot locate app-owner-ui.node.js", 0)
end

return t.spec("f0482 browser SPA owner UI, token hygiene, shortcuts, and WCAG 2.1 AA", function(it)
	it("passes all Node DOM, security, shortcut, and contrast assertions", function()
		if not nodecheck.ok() then
			return
		end
		local home = fixture.physical(".") :: string
		local r = process.exec("node", { nodeScript(home), `{home}/app` })
		if not r.ok then
			error(`app-owner-ui.node.js failed:\n{r.stdout}{r.stderr}`, 0)
		end
	end)
end)
