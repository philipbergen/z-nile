--!strict
-- Runs inside a real Roblox server of the published place (Open Cloud Luau Execution), not under Lune.
-- Returns "PASS"; anything else, or an error, fails.
-- Narrowed by c0649 (2026-12-17): the place has today's layout or f0568's namespaced one (ServerStorage.Games.pickman,
-- ServerScriptService.Bootstrap.Main, ReplicatedStorage.Pickman.Remotes); each check holds on either.
local game: any = (getfenv() :: any).game -- Roblox's global; the Lune type definitions don't declare it

local server = game:GetService("ServerScriptService"):FindFirstChild("Server")
local main = server and server:FindFirstChild("Main")
local remotes = game:GetService("ReplicatedStorage"):FindFirstChild("Remotes")
if server == nil then -- f0568's namespaced layout
	local games = game:GetService("ServerStorage"):FindFirstChild("Games")
	server = games and games:FindFirstChild("pickman")
	local boot = game:GetService("ServerScriptService"):FindFirstChild("Bootstrap")
	main = boot and boot:FindFirstChild("Main")
	local pickman = game:GetService("ReplicatedStorage"):FindFirstChild("Pickman")
	remotes = pickman and pickman:FindFirstChild("Remotes")
end
assert(server, "ServerScriptService.Server is missing")
assert(main, "Server.Main is missing")
assert(remotes, "ReplicatedStorage.Remotes is missing")
for _, name in { "Ready", "Intent", "Snapshot", "ToLobby", "LobbyStatus" } do
	assert(remotes:FindFirstChild(name), "Remotes." .. name .. " is missing")
end
local lobby = game:GetService("ServerScriptService"):GetAttribute("LobbyPlaceId")
assert(type(lobby) == "number", "ServerScriptService.LobbyPlaceId must be a number")
assert(game:GetService("Players").CharacterAutoLoads == false, "CharacterAutoLoads must be false")
return "PASS"
