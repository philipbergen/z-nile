--!strict
-- f0483 AC6: z-nile/app/live.js captures #t= into memory via history.replaceState without web storage,
-- renders and updates the Setup view securely, and leaves z-nile/app/index.html matching the mockup.
local fs = require("@lune/fs")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function nodeScript(here: string): string
	local id = renamed.id("f0483")
	local candidates = {
		`{here}/z-nile/tests/` .. `acceptance/{id}/setup-ui.node.js`,
		`{here}/z-nile/.tracker/issues/active/{id}/acceptance/setup-ui.node.js`,
		`{here}/z-nile/.tracker/issues/{id}/acceptance/setup-ui.node.js`,
	}
	for _, p in candidates do
		if fs.isFile(p) then
			return p
		end
	end
	error(`missing setup-ui.node.js in {table.concat(candidates, ", ")}`, 2)
end

return t.spec("f0483 AC6 Setup web view in live.js and mockup parity", function(it)
	it("verifies #t= token capture, Setup rendering, escaping, and no storage in node", function()
		if not nodecheck.ok() then
			error("node is required to run AC6 live.js checks", 0)
		end
		local here = zn.checkout()
		local r = process.exec("node", { nodeScript(here), `{here}/z-nile/app` })
		if not r.ok then
			error(`Setup UI node check failed:\n{r.stdout}\n{r.stderr}`, 0)
		end
	end)

	it("keeps z-nile/app/index.html identical to f0425 mockup aside from title and live.js", function()
		local here = zn.checkout()
		local f0425 = renamed.id("f0425")
		local mockups = {
			`{here}/z-nile/.tracker/issues/{f0425}/mockup/index.html`,
			`{here}/z-nile/.tracker/issues/active/{f0425}/mockup/index.html`,
			`{here}/z-nile/.tracker/issues/done/{f0425}/mockup/index.html`,
		}
		local mockPath: string? = nil
		for _, p in mockups do
			if fs.isFile(p) then
				mockPath = p
				break
			end
		end
		t.expect(mockPath ~= nil).toBe(true)
		local expected = string.gsub(
			fs.readFile(mockPath :: string),
			"<title>z%-nile app mockup</title>",
			"<title>z-nile app</title>",
			1
		)
		expected = string.gsub(expected, "</body>", '<script src="live.js"></script>\n</body>', 1)
		t.expect(fs.readFile(`{here}/z-nile/app/index.html`)).toBe(expected)
	end)
end)
