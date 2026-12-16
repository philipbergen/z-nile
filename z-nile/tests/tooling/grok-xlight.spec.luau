--!strict
-- c0640: [clis.grok].xlight matches [clis.agent].xlight.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function root(): { models.Layer }
	local layers = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
	models.config(layers)
	return layers
end

return t.spec("c0640 grok xlight matches agent", function(it)
	it("[clis.grok].xlight matches [clis.agent].xlight", function()
		local l = root()
		local agent = l[1].clis.agent.xlight
		local grok = l[1].clis.grok.xlight
		t.expect(agent ~= nil and agent.model ~= "").toBe(true)
		t.expect(grok ~= nil).toBe(true)
		t.expect((grok :: any).model).toBe(agent.model)
		-- Comment documents the match (and that grok is no longer light-only).
		local raw = fs.readFile(`{TOP}/.models.toml`)
		t.expect(string.find(raw, "grok's xlight matches", 1, true) ~= nil).toBe(true)
	end)
end)
