--!strict
-- f0218 AC8: Invaders namespacing (default.project.json), standalone bootstraps behaviour, shared-place
-- mounting (portal/games.project.json including RemoteEvents and both comment-stripped lazy Main loaders),
-- cross-home inputs.tsv watches, single closed deps block in architecture.md, and invaders-arch layout table.
local Hosted = require("@arcade/Hosted")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function stripComments(src: string): string
	local s = string.gsub(src, "%-%-%[(=*)%[.-%]%1%]", "")
	return (string.gsub(s, "%-%-[^\n]*", ""))
end

return t.spec("f0218 place and shared-place wiring", function(it)
	it(
		"namespaces invaders/default.project.json with working standalone bootstraps and zero Scripts in src/server or src/client",
		function()
			local proj = serde.decode("json", fs.readFile("default.project.json"))
			local tree = proj.tree
			t.expect(tree.Players["$properties"].CharacterAutoLoads).toBe(false)
			t.expect(tree.ReplicatedStorage.Invaders["$path"]).toBe("src/shared")
			t.expect(tree.ReplicatedStorage.Invaders.Remotes["$className"]).toBe("Folder")
			t.expect(tree.ReplicatedStorage.Invaders.Remotes.Ready["$className"]).toBe("RemoteEvent")
			t.expect(tree.ReplicatedStorage.Invaders.Remotes.Input["$className"]).toBe("RemoteEvent")
			t.expect(tree.ReplicatedStorage.Invaders.Remotes.Snapshot["$className"]).toBe("RemoteEvent")
			t.expect(tree.ReplicatedStorage.Games.invaders["$path"]).toBe("src/client")
			t.expect(tree.ServerStorage.Games.invaders["$path"]).toBe("src/server")
			t.expect(tree.ServerScriptService.Bootstrap["$path"]).toBe("src/bootstrap/server")
			t.expect(tree.StarterPlayer.StarterPlayerScripts.Bootstrap["$path"]).toBe("src/bootstrap/client")
			t.expect(tree.ReplicatedStorage.Shared).toBe(nil)
			t.expect(tree.ServerScriptService.Server).toBe(nil)
			t.expect(tree.StarterPlayer.StarterPlayerScripts.Client).toBe(nil)

			for _, dir in { "src/server", "src/client" } do
				for _, name in fs.readDir(dir) do
					local isScript = string.match(name, "%.server%.luau$") ~= nil
						or string.match(name, "%.client%.luau$") ~= nil
					t.expect(`{dir}/{name} script={tostring(isScript)}`).toBe(`{dir}/{name} script=false`)
				end
			end

			local built = place.load()
			t.expect(built:GetService("ServerStorage").Games:FindFirstChild("invaders") ~= nil).toBe(true)
			t.expect(built:GetService("ReplicatedStorage").Games:FindFirstChild("invaders") ~= nil).toBe(true)

			-- Execute standalone bootstraps against minimal stubs to confirm they call Server.start/Client.start
			local srvBoot = built:GetService("ServerScriptService"):FindFirstChild("Bootstrap")
			local srvMain = srvBoot and srvBoot:FindFirstChild("Main")
			t.expect(srvMain ~= nil and srvMain.ClassName == "Script").toBe(true)
			local cliBoot = built
				:GetService("StarterPlayer")
				:FindFirstChild("StarterPlayerScripts")
				:FindFirstChild("Bootstrap")
			local cliMain = cliBoot and cliBoot:FindFirstChild("Main")
			t.expect(cliMain ~= nil and cliMain.ClassName == "LocalScript").toBe(true)

			local gotCtx: any = nil
			local cliStarted = 0
			local fakePlayers = {
				GetPlayers = function()
					return {}
				end,
				PlayerAdded = { Connect = function() end },
				PlayerRemoving = { Connect = function() end },
			}
			local srvEnv: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						if name == "Players" then
							return fakePlayers
						end
						return {}
					end,
				},
				require = function(spec: string): any
					if spec == "@game/ServerStorage/Games/invaders" then
						return {
							start = function(ctx: any)
								gotCtx = ctx
							end,
						}
					elseif spec == "@game/ReplicatedStorage/Arcade/GameTable" then
						return {
							cap = function()
								return 8
							end,
						}
					end
					error(`unexpected bootstrap require {spec}`)
				end,
				table = table,
				pcall = pcall,
				tostring = tostring,
				error = error,
				assert = assert,
			}
			luau.load((srvMain :: any).Source, { debugName = "SrvBoot", environment = srvEnv })()
			t.expect(gotCtx ~= nil and gotCtx.game == "invaders" and gotCtx.mode == "solo").toBe(true)
			t.expect(type(gotCtx.admitted) == "function" and type(gotCtx.onAdmit) == "function").toBe(true)

			local cliEnv: { [string]: any } = {
				require = function(spec: string)
					assert(spec == "@game/ReplicatedStorage/Games/invaders", `unexpected {spec}`)
					return {
						start = function()
							cliStarted += 1
						end,
					}
				end,
			}
			luau.load((cliMain :: any).Source, { debugName = "CliBoot", environment = cliEnv })()
			t.expect(cliStarted).toBe(1)
		end
	)

	it(
		"mounts invaders and its Remotes in portal/games.project.json and both shared-place Main lazy loaders",
		function()
			local gamesJson = serde.decode("json", fs.readFile("../portal/games.project.json"))
			local mounted = Hosted.mounted(gamesJson)
			t.expect(table.find(mounted, "invaders") ~= nil).toBe(true)
			local inv = gamesJson.tree.ReplicatedStorage.Invaders
			t.expect(inv["$path"]).toBe("../invaders/src/shared")
			t.expect(inv.Remotes["$className"]).toBe("Folder")
			t.expect(inv.Remotes.Ready["$className"]).toBe("RemoteEvent")
			t.expect(inv.Remotes.Input["$className"]).toBe("RemoteEvent")
			t.expect(inv.Remotes.Snapshot["$className"]).toBe("RemoteEvent")
			t.expect(gamesJson.tree.ServerStorage.Games.invaders["$path"]).toBe("../invaders/src/server")
			t.expect(gamesJson.tree.ReplicatedStorage.Games.invaders["$path"]).toBe("../invaders/src/client")

			local serverMain = stripComments(fs.readFile("../portal/src/games/server/Main.server.luau"))
			local clientMain = stripComments(fs.readFile("../portal/src/games/client/Main.client.luau"))
			t.expect(string.find(serverMain, "invaders%s*=%s*function%(%)") ~= nil).toBe(true)
			t.expect(string.find(serverMain, "@game/ServerStorage/Games/invaders", 1, true) ~= nil).toBe(true)
			t.expect(string.find(clientMain, "invaders%s*=%s*function%(%)") ~= nil).toBe(true)
			t.expect(string.find(clientMain, "@game/ReplicatedStorage/Games/invaders", 1, true) ~= nil)
				.toBe(true)
		end
	)

	it(
		"documents features in a single deps block, updates invaders-arch, and registers cross-home inputs.tsv",
		function()
			local arch = fs.readFile("architecture.md")
			for _, feat in
				{
					"Logic/CannonInput",
					"Logic/FieldRadar",
					"Logic/BeatCue",
					"Logic/CannonSnapshot",
					"Logic/CannonSession",
				}
			do
				t.expect(string.find(arch, feat, 1, true) ~= nil).toBe(true)
			end
			local _, depsCount = string.gsub(arch, "```deps\n", "")
			t.expect(depsCount).toBe(1)
			local depsBlock = string.match(arch, "```deps\n(.-)```") or ""
			for _, edge in
				{
					"CannonSnapshot -> Formation",
					"CannonSnapshot -> Barriers",
					"CannonSnapshot -> Mystery",
					"CannonSnapshot -> Classic",
					"CannonSnapshot -> TwoPlayer",
					"CannonSession -> Classic",
					"CannonSession -> TwoPlayer",
					"CannonSession -> CannonSnapshot",
				}
			do
				t.expect(string.find(depsBlock, edge, 1, true) ~= nil).toBe(true)
			end

			local skill = fs.readFile("skills/invaders-arch/SKILL.md")
			t.expect(string.find(skill, "ReplicatedStorage.Invaders", 1, true) ~= nil).toBe(true)
			t.expect(string.find(skill, "ServerStorage.Games.invaders", 1, true) ~= nil).toBe(true)
			t.expect(string.find(skill, "ReplicatedStorage.Games.invaders", 1, true) ~= nil).toBe(true)

			local tsv = fs.readFile("tests/inputs.tsv")
			for _, path in
				{
					"portal/games.project.json",
					"portal/src/games/",
					"invaders/architecture.md",
					"invaders/skills/invaders-arch/SKILL.md",
				}
			do
				t.expect(string.find(tsv, `tests/acceptance/f0218/place.spec.luau\t{path}`, 1, true) ~= nil)
					.toBe(true)
			end
		end
	)
end)
