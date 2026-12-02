--!strict
-- f0482 AC1 & AC2: Go's internal/agentenv lists (Markers, Own) stay identical to engine/agentenv.luau's MARKERS and OWN
-- so ./zn app --owner never omits a worker CLI marker or z-nile guard variable.
local agentenv = require("@znile/engine/agentenv")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function sliceStrings(src: string, varName: string): { string }
	local block = string.match(src, "var%s+" .. varName .. "%s*=%s*%[%s*%]string%s*{(.-)}")
	if not block then
		error(`go/internal/agentenv/agentenv.go does not define var {varName} = []string\{...}`, 0)
	end
	local out: { string } = {}
	for q in string.gmatch(block :: string, '"([^"]*)"') do
		table.insert(out, q)
	end
	return out
end

return t.spec("f0482 agentenv Go parity", function(it)
	it("Go internal/agentenv Markers and Own equal engine/agentenv.luau MARKERS and OWN", function()
		local home = fixture.physical(".") :: string
		local path = `{home}/go/internal/agentenv/agentenv.go`
		t.expect(fs.isFile(path)).toBe(true)
		local src = fs.readFile(path)
		local goMarkers = sliceStrings(src, "Markers")
		local goOwn = sliceStrings(src, "Own")
		t.expect(#agentenv.MARKERS > 0).toBe(true)
		t.expect(#agentenv.OWN > 0).toBe(true)
		t.expect(table.concat(goMarkers, ",")).toBe(table.concat(agentenv.MARKERS, ","))
		t.expect(table.concat(goOwn, ",")).toBe(table.concat(agentenv.OWN, ","))
	end)
end)
