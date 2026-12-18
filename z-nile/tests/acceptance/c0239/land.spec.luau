--!strict
-- c0239 AC5: `./zn land` (a capture's merge) runs the static stages, not the full gate. Pinned in the engine's text
-- (c0524: the Go zn's land, z-nile/go/internal/cmd/land/land.go).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local root = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

return t.spec("c0239 land keeps the full gate", function(it)
	it("AC5: land's default gate is the static stages", function()
		-- c0441 override: land moved to z-nile/engine/cmd/land.luau
		-- c0524 override: land is the Go zn's: its default gate is the static stages, which only PICKMAN_LAND_GATE replaces
		local main = fs.readFile(`{root}/z-nile/go/internal/cmd/land/land.go`)
		t.expect(string.match(main, 'staticGate%s+= "z%-nile/check%.sh %-%-static"') ~= nil).toBe(true)
		t.expect(string.find(main, 'gate, note := staticGate, ""', 1, true) ~= nil).toBe(true)
	end)
end)
