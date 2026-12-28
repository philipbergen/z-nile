--!strict
-- d0840: every sibling Instance under ReplicatedStorage and ServerStorage in the built shared game place
-- (portal/games.project.json) must have a unique name, so WaitForChild("Remotes") / FindFirstChild("Remotes")
-- never resolves to a ModuleScript instead of the Remotes Folder.
local fs = require("@lune/fs")
local process = require("@lune/process")
local roblox = require("@lune/roblox")
local t = require("@tests/lib/t")

local function checkUnique(inst: any, path: string, dups: { string })
	local seen: { [string]: string } = {}
	for _, child in inst:GetChildren() do
		local name = child.Name
		local cls = child.ClassName
		if seen[name] ~= nil then
			table.insert(dups, `{path}.{name} ({seen[name]} and {cls})`)
		else
			seen[name] = cls
		end
		checkUnique(child, `{path}.{name}`, dups)
	end
end

return t.spec("d0840 games.rbxl has no duplicate sibling names", function(it)
	it("ReplicatedStorage and ServerStorage have unique sibling names and Folder Remotes", function()
		fs.writeDir(".cache")
		local out = ".cache/d0840-games-check.rbxl"
		local res = process.exec("rojo", { "build", "games.project.json", "-o", out })
		t.expect(res.ok).toBe(true)
		local dm = roblox.deserializePlace(fs.readFile(out))
		fs.removeFile(out)

		local dups: { string } = {}
		local rs = dm:GetService("ReplicatedStorage")
		local ss = dm:GetService("ServerStorage")
		checkUnique(rs, "ReplicatedStorage", dups)
		checkUnique(ss, "ServerStorage", dups)
		t.expect(dups).toEqual({})

		for _, gameName in { "Pickman", "Snake", "Invaders", "Asteroids" } do
			local folder = rs:FindFirstChild(gameName)
			t.expect(folder ~= nil).toBe(true)
			local remotes = (folder :: any):FindFirstChild("Remotes")
			t.expect(remotes ~= nil and remotes.ClassName == "Folder").toBe(true)
		end
	end)
end)
