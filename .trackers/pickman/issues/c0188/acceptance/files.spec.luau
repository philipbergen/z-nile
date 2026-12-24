--!strict
-- c0188 AC1: lobby place files are deleted while game place and Best remain intact.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

return t.spec("c0188 lobby files retired", function(it)
	it("removes lobby place files and keeps game place and Best", function()
		local goneFiles = {
			"lobby.project.json",
			"tests/place/lobby-pad.spec.luau",
			"tests/place/lobby-pad.watch.txt",
		}
		for _, path in goneFiles do
			t.expect(`{path} exists={fs.isFile(path)}`).toBe(`{path} exists=false`)
		end
		local goneDirs = {
			"src/lobby",
			"src/shared/Logic/Lobby",
			"tests/runtime/lobby",
			"tests/unit/Lobby",
		}
		for _, dir in goneDirs do
			t.expect(`{dir} exists={fs.isDir(dir)}`).toBe(`{dir} exists=false`)
		end
		t.expect(fs.isFile("default.project.json")).toBe(true)
		t.expect(fs.isFile("src/shared/Logic/Best/init.luau")).toBe(true)
		t.expect(fs.isFile("src/server/Bests.luau")).toBe(true)
	end)
end)
