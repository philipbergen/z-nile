--!strict
-- f0568 AC1: Pickman is mounted under its own name in both pickman/default.project.json (with small standalone
-- bootstraps) and portal/games.project.json (with the shared place's two Main files registering pickman lazily).
-- Every adapter in pickman/src/server and pickman/src/client requires Pickman Logic via @game/ReplicatedStorage/Pickman
-- and reads remotes from ReplicatedStorage.Pickman.Remotes, with zero legacy place-wide roots (Shared, Remotes, Server,
-- Client) in pickman/default.project.json and zero Scripts/LocalScripts under src/server or src/client.
-- pickman/lobby.project.json stays unchanged (Non-goal).
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local SHARED_PROJECT = "../portal/games.project.json"
local CORE_REMOTES = { "Intent", "Ready", "Snapshot" }

local function find(root: any, path: { string }): any
	local node = root
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	return node
end

local function code(src: string): string
	local s = string.gsub(src, "%-%-%[(=*)%[.-%]%1%]", "")
	s = string.gsub(s, "%-%-[^\n]*", "")
	return s
end

local function scriptList(root: any): { any }
	local out = {}
	for _, d in root:GetDescendants() do
		if d.ClassName == "Script" or d.ClassName == "LocalScript" then
			table.insert(out, d)
		end
	end
	return out
end

local function checkRemotes(root: any, label: string)
	local folder = find(root, { "ReplicatedStorage", "Pickman", "Remotes" })
	t.expect(`{label} Pickman.Remotes: {if folder then folder.ClassName else "nil"}`)
		.toBe(`{label} Pickman.Remotes: Folder`)
	local byName: { [string]: boolean } = {}
	local hasPortalReturn = false
	for _, child in folder:GetChildren() do
		t.expect(child.ClassName).toBe("RemoteEvent")
		byName[child.Name] = true
		if string.find(child.Name, "Portal", 1, true) ~= nil then
			hasPortalReturn = true
		end
	end
	for _, core in CORE_REMOTES do
		t.expect(`{label} remote {core}: {tostring(byName[core] == true)}`)
			.toBe(`{label} remote {core}: true`)
	end
	local hasLobbyReturn = byName["LobbyStatus"] == true and byName["ToLobby"] == true
	t.expect(`{label} return remotes: {tostring(hasLobbyReturn or hasPortalReturn)}`)
		.toBe(`{label} return remotes: true`)
end

local function loadShared(): any
	t.expect(`{SHARED_PROJECT} exists: {tostring(fs.isFile(SHARED_PROJECT))}`)
		.toBe(`{SHARED_PROJECT} exists: true`)
	return place.load(SHARED_PROJECT)
end

return t.spec("f0568 Pickman places and namespace", function(it)
	it(
		"pickman/default.project.json mounts Pickman under its own name with standalone bootstraps and no legacy roots",
		function()
			local game = place.load()
			local rs = game:GetService("ReplicatedStorage")
			local ss = game:GetService("ServerStorage")
			local sss = game:GetService("ServerScriptService")
			local sps = game:GetService("StarterPlayer"):FindFirstChild("StarterPlayerScripts")

			-- Namespaced Pickman layout
			t.expect(find(game, { "ReplicatedStorage", "Pickman", "Logic", "Session" }) ~= nil).toBe(true)
			checkRemotes(game, "standalone")
			local serverEntry = find(game, { "ServerStorage", "Games", "pickman" })
			t.expect(serverEntry ~= nil and serverEntry.ClassName).toBe("ModuleScript")
			local clientEntry = find(game, { "ReplicatedStorage", "Games", "pickman" })
			t.expect(clientEntry ~= nil and clientEntry.ClassName).toBe("ModuleScript")

			-- Small standalone bootstraps
			local bootServer = find(game, { "ServerScriptService", "Bootstrap", "Main" })
			t.expect(bootServer ~= nil and bootServer.ClassName).toBe("Script")
			local bootClient = find(game, { "StarterPlayer", "StarterPlayerScripts", "Bootstrap", "Main" })
			t.expect(bootClient ~= nil and bootClient.ClassName).toBe("LocalScript")

			-- Legacy place-wide roots are gone
			t.expect(rs:FindFirstChild("Shared")).toBe(nil)
			t.expect(rs:FindFirstChild("Remotes")).toBe(nil)
			t.expect(sss:FindFirstChild("Server")).toBe(nil)
			t.expect(sps and sps:FindFirstChild("Client")).toBe(nil)
			t.expect(ss:FindFirstChild("Arcade") ~= nil).toBe(true)
			t.expect(rs:FindFirstChild("Arcade") ~= nil).toBe(true)

			-- Place properties preserved (LobbyPlaceId before f0187, PortalPlaceId after f0187)
			t.expect(game:GetService("Players").CharacterAutoLoads).toBe(false)
			t.expect(sss:GetAttribute("LobbyPlaceId") == 0 or sss:GetAttribute("PortalPlaceId") == 0)
				.toBe(true)

			-- Only the two bootstrap scripts run in standalone pickman
			local found = {}
			for _, s in scriptList(game) do
				table.insert(found, `{s.ClassName} {s.Parent.Name}.{s.Name}`)
			end
			table.sort(found)
			t.expect(found).toEqual({ "LocalScript Bootstrap.Main", "Script Bootstrap.Main" })
		end
	)

	it(
		"src/server and src/client contain only ModuleScripts (init.luau entry points, no *.server.luau or *.client.luau)",
		function()
			t.expect(fs.isFile("src/server/init.luau")).toBe(true)
			t.expect(fs.isFile("src/client/init.luau")).toBe(true)
			t.expect(fs.isFile("src/server/Main.server.luau")).toBe(false)
			t.expect(fs.isFile("src/client/Main.client.luau")).toBe(false)
			for _, dir in { "src/server", "src/client" } do
				for _, name in fs.readDir(dir) do
					t.expect(string.match(name, "%.server%.luau$")).toBe(nil)
					t.expect(string.match(name, "%.client%.luau$")).toBe(nil)
				end
			end
		end
	)

	it(
		"every adapter in src/server and src/client requires Pickman Logic under ReplicatedStorage.Pickman and reads Pickman.Remotes",
		function()
			local bad: { string } = {}
			local pickmanRequires = 0
			local pickmanRemotes = 0
			for _, dir in { "src/server", "src/client" } do
				for _, name in fs.readDir(dir) do
					if string.sub(name, -5) == ".luau" then
						local path = `{dir}/{name}`
						local src = code(fs.readFile(path))
						for _, spec in place.requireSpecs(src) do
							if string.find(spec, "@game/ReplicatedStorage/Shared/", 1, true) then
								table.insert(bad, `{path} still requires {spec}`)
							elseif string.find(spec, "@game/ReplicatedStorage/Pickman/", 1, true) then
								pickmanRequires += 1
							end
						end
						if string.find(src, 'ReplicatedStorage:WaitForChild%("Remotes"%)') then
							table.insert(bad, `{path} still reads ReplicatedStorage.Remotes`)
						end
						if
							string.find(
								src,
								'ReplicatedStorage:WaitForChild%("Pickman"%):WaitForChild%("Remotes"%)'
							)
						then
							pickmanRemotes += 1
						end
					end
				end
			end
			t.expect(table.concat(bad, "; ")).toBe("")
			t.expect(pickmanRequires >= 1).toBe(true)
			t.expect(pickmanRemotes >= 1).toBe(true)
		end
	)

	it("every string require in pickman/default.project.json resolves to a ModuleScript", function()
		local game = place.load()
		local bad: { string } = {}
		for _, s in place.scripts(game) do
			for _, spec in place.requireSpecs(s.Source) do
				if place.resolveRequire(s, spec) == nil then
					table.insert(bad, `{s:GetFullName()}: {spec}`)
				end
			end
		end
		t.expect(table.concat(bad, "; ")).toBe("")
	end)

	it(
		"portal/games.project.json mounts Pickman shared, remotes, server and client entries with only Host.Main and Dispatch.Main running",
		function()
			local shared = loadShared()
			local decoded = serde.decode("json", fs.readFile(SHARED_PROJECT))
			local Hosted = require("@arcade/Hosted")
			t.expect(table.find(Hosted.mounted(decoded), "pickman") ~= nil).toBe(true)

			-- Pickman shared logic, remotes, server and client entries exist
			t.expect(find(shared, { "ReplicatedStorage", "Pickman", "Logic", "Session" }) ~= nil).toBe(true)
			checkRemotes(shared, "shared")
			local serverEntry = find(shared, { "ServerStorage", "Games", "pickman" })
			t.expect(serverEntry ~= nil and serverEntry.ClassName).toBe("ModuleScript")
			local clientEntry = find(shared, { "ReplicatedStorage", "Games", "pickman" })
			t.expect(clientEntry ~= nil and clientEntry.ClassName).toBe("ModuleScript")

			-- No generic place-wide Pickman roots leak into the shared place
			t.expect(shared:GetService("ReplicatedStorage"):FindFirstChild("Shared")).toBe(nil)
			t.expect(shared:GetService("ReplicatedStorage"):FindFirstChild("Remotes")).toBe(nil)

			-- Exactly two scripts run in the entire shared place
			local found = {}
			for _, s in scriptList(shared) do
				table.insert(found, `{s.ClassName} {s.Parent.Name}.{s.Name}`)
			end
			table.sort(found)
			t.expect(found).toEqual({ "LocalScript Dispatch.Main", "Script Host.Main" })

			-- Every string require inside Pickman's mounted shared, server and client trees resolves in the shared place
			local sharedPickman = find(shared, { "ReplicatedStorage", "Pickman" })
			t.expect(sharedPickman ~= nil).toBe(true)
			local bad: { string } = {}
			for _, root in { sharedPickman, serverEntry, clientEntry } do
				local nodes = root:GetDescendants()
				table.insert(nodes, root)
				for _, node in nodes do
					if node:IsA("LuaSourceContainer") then
						for _, spec in place.requireSpecs(node.Source) do
							if place.resolveRequire(node, spec) == nil then
								table.insert(bad, `{node:GetFullName()}: {spec}`)
							end
						end
					end
				end
			end
			t.expect(table.concat(bad, "; ")).toBe("")
		end
	)

	it("both shared-place Mains register pickman lazily without requiring it at load", function()
		local shared = loadShared()
		local sides = {
			{
				name = "server",
				main = find(shared, { "ServerScriptService", "Host", "Main" }),
				starter = find(shared, { "ServerStorage", "Arcade", "Host" }),
				entry = find(shared, { "ServerStorage", "Games", "pickman" }),
			},
			{
				name = "client",
				main = find(shared, { "StarterPlayer", "StarterPlayerScripts", "Dispatch", "Main" }),
				starter = find(shared, { "StarterPlayer", "StarterPlayerScripts", "Dispatch", "Dispatch" }),
				entry = find(shared, { "ReplicatedStorage", "Games", "pickman" }),
			},
		}
		for _, side in sides do
			t.expect(side.main ~= nil).toBe(true)
			local requiredAtLoad = false
			local calling = false
			local gotTable: any = nil
			local starter = {
				start = function(games: any)
					gotTable = games
				end,
			}
			local env = {
				require = function(spec: string): any
					local target = place.resolveRequire(side.main, spec)
					if target == side.starter then
						return starter
					elseif target == side.entry then
						if not calling then
							requiredAtLoad = true
						end
						return { tag = `pickman:{side.name}` }
					end
					return { other = spec }
				end,
			}
			luau.load(side.main.Source, { debugName = side.name, environment = env })()
			t.expect(`{side.name} requiredAtLoad={tostring(requiredAtLoad)}`)
				.toBe(`{side.name} requiredAtLoad=false`)
			t.expect(type(gotTable) == "table" and type(gotTable.pickman) == "function").toBe(true)
			calling = true
			local answer = gotTable.pickman()
			calling = false
			t.expect(answer.tag).toBe(`pickman:{side.name}`)
		end
	end)

	it("pickman/lobby.project.json stays unchanged while present (Non-goal)", function()
		if fs.isFile("lobby.project.json") then
			local lobby = place.load("lobby.project.json")
			t.expect(find(lobby, { "ReplicatedStorage", "Shared", "Logic", "Lobby" }) ~= nil).toBe(true)
			t.expect(find(lobby, { "ReplicatedStorage", "Remotes", "StartGame" }) ~= nil).toBe(true)
			t.expect(find(lobby, { "ServerScriptService", "Lobby", "Main" }) ~= nil).toBe(true)
			t.expect(find(lobby, { "StarterPlayer", "StarterPlayerScripts", "Lobby", "Main" }) ~= nil)
				.toBe(true)
		else
			-- Retired by c0188
			t.expect(fs.isFile("lobby.project.json")).toBe(false)
		end
	end)
end)
