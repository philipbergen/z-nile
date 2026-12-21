--!strict
-- The Rojo project maps src/ onto the DataModel the way the game expects.
-- Narrowed by c0649 (2026-12-17): each path is today's or f0568's namespaced one, through @tests/lib/moved; a Main
-- is the script that runs at load (f0568's Bootstrap.Main).
local moved = require("@tests/lib/moved")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local game = place.load()

local function find(path: { string }): any
	return moved.find(game, path)
end

return t.spec("place structure", function(it)
	it("Server.Main is a Script", function()
		local main = moved.boot(game, "server")
		t.expect(main and main.ClassName).toBe("Script")
	end)

	it("Client.Main is a LocalScript", function()
		local main = moved.boot(game, "client")
		t.expect(main and main.ClassName).toBe("LocalScript")
	end)

	it("Shared.Logic exists", function()
		t.expect(find({ "ReplicatedStorage", "Shared", "Logic" }) ~= nil).toBe(true)
	end)
end)
