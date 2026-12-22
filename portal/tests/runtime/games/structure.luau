--!strict
-- Runs inside a real Roblox server of the published shared game place (c0210, f0550), through Open Cloud's Luau
-- Execution API, not under Lune. Returns "PASS"; anything else, or an error, fails.
local game: any = (getfenv() :: any).game -- Roblox's global; the Lune type definitions don't declare it

local sss = game:GetService("ServerScriptService")
local host = sss:FindFirstChild("Host")
assert(host and host:FindFirstChild("Main"), "ServerScriptService.Host.Main is missing")
local scripts = game:GetService("StarterPlayer"):FindFirstChild("StarterPlayerScripts")
assert(scripts and scripts:FindFirstChild("Dispatch"), "StarterPlayerScripts.Dispatch is missing")
local clientGames = game:GetService("ReplicatedStorage"):FindFirstChild("Games")
local serverGames = game:GetService("ServerStorage"):FindFirstChild("Games")
assert(serverGames and clientGames, "ServerStorage.Games and ReplicatedStorage.Games must both exist")
for _, name in { "PortalPlaceId", "GamesPlaceId" } do
	assert(type(sss:GetAttribute(name)) == "number", "ServerScriptService." .. name .. " must be a number")
end
assert(sss:GetAttribute("GamesPlaceId") == game.PlaceId, "GamesPlaceId must be this place's own id")
assert(sss:GetAttribute("PaidPlay") == "test", "PaidPlay must be test on Beta")
local hosted = sss:GetAttribute("GamesHosted")
assert(type(hosted) == "string", "ServerScriptService.GamesHosted must be a string")
for name in string.gmatch(hosted, "[^,]+") do
	assert(
		serverGames:FindFirstChild(name),
		"GamesHosted names " .. name .. ", which ServerStorage.Games lacks"
	)
	assert(
		clientGames:FindFirstChild(name),
		"GamesHosted names " .. name .. ", which ReplicatedStorage.Games lacks"
	)
end
assert(game:GetService("Players").CharacterAutoLoads == false, "CharacterAutoLoads must be false")
return "PASS"
