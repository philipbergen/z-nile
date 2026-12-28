--!strict
-- f0222 AC7: shared-place hosting contract (f0550/f0568), standalone namespaced layout, portal/games.project.json
-- Rojo build & require resolution, and asteroids-arch Layout docs.
local Hosted = require("@arcade/Hosted")
local fs = require("@lune/fs")
local place = require("@tests/lib/place")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function hasScript(dir: string): { string }
	local bad: { string } = {}
	if not fs.isDir(dir) then
		return bad
	end
	for _, entry in fs.readDir(dir) do
		local path = `{dir}/{entry}`
		if fs.isDir(path) then
			for _, sub in hasScript(path) do
				table.insert(bad, sub)
			end
		elseif string.match(entry, "%.server%.luau$") or string.match(entry, "%.client%.luau$") then
			table.insert(bad, path)
		end
	end
	return bad
end

local function scripts(root: any): { any }
	local out = {}
	for _, d in root:GetDescendants() do
		if d.ClassName == "Script" or d.ClassName == "LocalScript" then
			table.insert(out, d)
		end
	end
	return out
end

local function checkTreeRequires(root: any, label: string)
	for _, d in root:GetDescendants() do
		if d.ClassName == "ModuleScript" or d.ClassName == "Script" or d.ClassName == "LocalScript" then
			for _, spec in place.requireSpecs(d.Source) do
				local target = place.resolveRequire(d, spec)
				t.expect(`{label}/{d.Name} -> {spec} {if target then "resolves" else "nowhere"}`)
					.toBe(`{label}/{d.Name} -> {spec} resolves`)
			end
		end
	end
end

return t.spec("f0222 place and hosting layout", function(it)
	it(
		"namespaces asteroids/default.project.json under Asteroids and Games.asteroids with Bootstrap scripts",
		function()
			t.expect(fs.isFile("default.project.json")).toBe(true)
			local proj = serde.decode("json", fs.readFile("default.project.json"))
			local tree = proj.tree
			t.expect(tree.Players["$properties"].CharacterAutoLoads).toBe(false)
			local rs = tree.ReplicatedStorage
			local ss = tree.ServerStorage
			local sss = tree.ServerScriptService
			local sps = tree.StarterPlayer.StarterPlayerScripts
			t.expect(rs.Asteroids ~= nil and rs.Asteroids["$path"]).toBe("src/shared")
			local remotes = rs.Asteroids.Remotes
			t.expect(remotes ~= nil and remotes["$className"]).toBe("Folder")
			t.expect(remotes.Ready ~= nil and remotes.Ready["$className"]).toBe("RemoteEvent")
			t.expect(remotes.Input ~= nil and remotes.Input["$className"]).toBe("RemoteEvent")
			t.expect(remotes.Snapshot ~= nil and remotes.Snapshot["$className"]).toBe("RemoteEvent")
			t.expect(rs.Games ~= nil and rs.Games.asteroids ~= nil and rs.Games.asteroids["$path"])
				.toBe("src/client")
			t.expect(ss.Games ~= nil and ss.Games.asteroids ~= nil and ss.Games.asteroids["$path"])
				.toBe("src/server")
			t.expect(sss.Bootstrap ~= nil and sss.Bootstrap["$path"]).toBe("src/bootstrap/server")
			t.expect(sps.Bootstrap ~= nil and sps.Bootstrap["$path"]).toBe("src/bootstrap/client")
			-- legacy place-wide roots removed
			t.expect(rs.Shared).toBe(nil)
			t.expect(rs.Remotes).toBe(nil)
			t.expect(sss.Server).toBe(nil)
			t.expect(sps.Client).toBe(nil)
		end
	)

	it("keeps src/server and src/client as modules with zero Script/LocalScript files", function()
		t.expect(fs.isFile("src/server/init.luau")).toBe(true)
		t.expect(fs.isFile("src/client/init.luau")).toBe(true)
		t.expect(fs.isFile("src/bootstrap/server/Main.server.luau")).toBe(true)
		t.expect(fs.isFile("src/bootstrap/client/Main.client.luau")).toBe(true)
		t.expect(hasScript("src/server")).toEqual({})
		t.expect(hasScript("src/client")).toEqual({})
	end)

	it(
		"mounts asteroids in portal/games.project.json, builds it cleanly with 2 scripts, and resolves all requires",
		function()
			local gp = "../portal/games.project.json"
			t.expect(fs.isFile(gp)).toBe(true)
			local proj = serde.decode("json", fs.readFile(gp))
			local mounted = Hosted.mounted(proj)
			t.expect(table.find(mounted, "asteroids") ~= nil).toBe(true)
			local rs = proj.tree.ReplicatedStorage
			local ss = proj.tree.ServerStorage
			t.expect(rs.Asteroids ~= nil and rs.Asteroids["$path"]).toBe("../asteroids/src/shared")
			local gRemotes = rs.Asteroids.Remotes
			t.expect(gRemotes ~= nil and gRemotes["$className"]).toBe("Folder")
			t.expect(gRemotes.Ready ~= nil and gRemotes.Ready["$className"]).toBe("RemoteEvent")
			t.expect(gRemotes.Input ~= nil and gRemotes.Input["$className"]).toBe("RemoteEvent")
			t.expect(gRemotes.Snapshot ~= nil and gRemotes.Snapshot["$className"]).toBe("RemoteEvent")
			t.expect(rs.Games.asteroids["$path"]).toBe("../asteroids/src/client")
			t.expect(ss.Games.asteroids["$path"]).toBe("../asteroids/src/server")
			-- build shared place with Rojo and verify script count + require resolution
			local dm = place.load(gp)
			local found = {}
			for _, s in scripts(dm) do
				table.insert(found, `{s.ClassName} {s.Parent.Name}.{s.Name}`)
			end
			table.sort(found)
			t.expect(found).toEqual({ "LocalScript Dispatch.Main", "Script Host.Main" })
			local astShared = dm:GetService("ReplicatedStorage"):FindFirstChild("Asteroids")
			local astServer =
				dm:GetService("ServerStorage"):FindFirstChild("Games"):FindFirstChild("asteroids")
			local astClient =
				dm:GetService("ReplicatedStorage"):FindFirstChild("Games"):FindFirstChild("asteroids")
			t.expect(astShared ~= nil).toBe(true)
			t.expect(astServer ~= nil and astServer.ClassName).toBe("ModuleScript")
			t.expect(astClient ~= nil and astClient.ClassName).toBe("ModuleScript")
			checkTreeRequires(astShared, "ReplicatedStorage.Asteroids")
			checkTreeRequires(astServer, "ServerStorage.Games.asteroids")
			checkTreeRequires(astClient, "ReplicatedStorage.Games.asteroids")
			-- also check standalone Main entries lazily register asteroids
			local serverMain = fs.readFile("../portal/src/games/server/Main.server.luau")
			local clientMain = fs.readFile("../portal/src/games/client/Main.client.luau")
			t.expect(string.find(serverMain, "asteroids%s*=%s*function%s*%(%)") ~= nil).toBe(true)
			t.expect(string.find(clientMain, "asteroids%s*=%s*function%s*%(%)") ~= nil).toBe(true)
		end
	)

	it("updates asteroids-arch Layout docs to match the namespaced shared-place layout", function()
		local doc = fs.readFile("skills/asteroids-arch/SKILL.md")
		t.expect(string.find(doc, "ReplicatedStorage%.Asteroids", 1) ~= nil).toBe(true)
		t.expect(string.find(doc, "ServerStorage%.Games%.asteroids", 1) ~= nil).toBe(true)
		t.expect(string.find(doc, "ReplicatedStorage%.Games%.asteroids", 1) ~= nil).toBe(true)
		t.expect(string.find(doc, "src/bootstrap/", 1) ~= nil).toBe(true)
	end)
end)
