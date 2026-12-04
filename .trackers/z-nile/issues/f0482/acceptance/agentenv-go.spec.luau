--!strict
-- f0482 AC1 & AC2: Go's internal/agentenv lists (Markers, Own) stay identical to engine/agentenv.luau's MARKERS and OWN
-- so ./zn app --owner never omits a worker CLI marker or z-nile guard variable.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function goSliceStrings(src: string, varName: string): { string }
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

local function luauAgentLists(src: string): ({ string }, { string })
	local ownersBlock = string.match(src, "agentenv%.OWNERS%s*=%s*{(.-)\n}")
	if not ownersBlock then
		error("engine/agentenv.luau does not define agentenv.OWNERS = { ... }", 0)
	end
	local markers: { string } = {}
	for varName in string.gmatch(ownersBlock :: string, '{%s*"([^"]+)"%s*,%s*"[^"]+"%s*}') do
		table.insert(markers, varName)
	end
	local ownBlock = string.match(src, "agentenv%.OWN%s*=%s*{(.-)}")
	if not ownBlock then
		error("engine/agentenv.luau does not define agentenv.OWN = { ... }", 0)
	end
	local own: { string } = {}
	for varName in string.gmatch(ownBlock :: string, '"([^"]+)"') do
		table.insert(own, varName)
	end
	return markers, own
end

return t.spec("f0482 agentenv Go parity", function(it)
	it("Go internal/agentenv Markers and Own equal engine/agentenv.luau MARKERS and OWN", function()
		local home = fixture.physical(".") :: string
		local luauPath = `{home}/engine/agentenv.luau`
		local goPath = `{home}/go/internal/agentenv/agentenv.go`
		t.expect(fs.isFile(luauPath)).toBe(true)
		t.expect(fs.isFile(goPath)).toBe(true)
		local luauMarkers, luauOwn = luauAgentLists(fs.readFile(luauPath))
		local goSrc = fs.readFile(goPath)
		local goMarkers = goSliceStrings(goSrc, "Markers")
		local goOwn = goSliceStrings(goSrc, "Own")
		t.expect(#luauMarkers > 0).toBe(true)
		t.expect(#luauOwn > 0).toBe(true)
		t.expect(table.find(luauMarkers, "ANTIGRAVITY_CONVERSATION_ID") ~= nil).toBe(true)
		t.expect(table.concat(goMarkers, ",")).toBe(table.concat(luauMarkers, ","))
		t.expect(table.concat(goOwn, ",")).toBe(table.concat(luauOwn, ","))
	end)
end)
