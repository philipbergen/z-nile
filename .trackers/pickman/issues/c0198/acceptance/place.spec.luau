--!strict
-- c0198 AC1: Pickman's own Hiscores copy, HiscoreStore adapter and Hiscores unit specs are deleted,
-- architecture.md records Hiscores as the arcade library's with no new deps edge, no file under src/
-- requires the deleted modules, and both place project files map ReplicatedStorage.Arcade and ServerStorage.Arcade.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function walkLuau(dir: string, out: { string })
	for _, entry in fs.readDir(dir) do
		local full = `{dir}/{entry}`
		if fs.isDir(full) then
			walkLuau(full, out)
		elseif string.sub(entry, -5) == ".luau" then
			table.insert(out, full)
		end
	end
end

return t.spec("c0198 old copy deleted and places mapped", function(it)
	it("deletes src/shared/Logic/Hiscores, src/server/HiscoreStore.luau and tests/unit/Hiscores", function()
		t.expect(fs.isDir("src/shared/Logic/Hiscores")).toBe(false)
		t.expect(fs.isFile("src/server/HiscoreStore.luau")).toBe(false)
		t.expect(fs.isDir("tests/unit/Hiscores")).toBe(false)
	end)

	it("updates architecture.md without adding any Logic dependency edge", function()
		local arch = fs.readFile("architecture.md")
		t.expect((string.find(arch, "| Hiscores |", 1, true))).toBe(nil)
		t.expect(string.find(arch, "Hiscores is the arcade library's", 1, true) ~= nil).toBe(true)
		t.expect(string.find(arch, "Boards.open(HiscoreGames.pickman.prefix)", 1, true) ~= nil).toBe(true)
		local deps = string.match(arch, "```deps\n(.-)```") or ""
		t.expect((string.find(deps, "Hiscores", 1, true))).toBe(nil)
	end)

	it(
		"leaves no require of Shared/Logic/Hiscores, Pickman/Logic/Hiscores, ./HiscoreStore or @self/HiscoreStore under src/",
		function()
			local files: { string } = {}
			walkLuau("src", files)
			table.sort(files)
			local hits: { string } = {}
			for _, path in files do
				local stripped = string.gsub(fs.readFile(path), "%-%-[^\n]*", "")
				if
					string.find(stripped, "Shared/Logic/Hiscores", 1, true) ~= nil
					or string.find(stripped, "Pickman/Logic/Hiscores", 1, true) ~= nil
					or string.find(stripped, "./HiscoreStore", 1, true) ~= nil
					or string.find(stripped, "@self/HiscoreStore", 1, true) ~= nil
				then
					table.insert(hits, path)
				end
			end
			t.expect(table.concat(hits, ", ")).toBe("")
		end
	)

	it("keeps ReplicatedStorage.Arcade and ServerStorage.Arcade mapped in both project files", function()
		for _, path in { "default.project.json", "lobby.project.json" } do
			local project = serde.decode("json", fs.readFile(path))
			t.expect(project.tree.ReplicatedStorage.Arcade["$path"]).toBe("../arcade/src/shared")
			t.expect(project.tree.ServerStorage.Arcade["$path"]).toBe("../arcade/src/server")
		end
	end)
end)
