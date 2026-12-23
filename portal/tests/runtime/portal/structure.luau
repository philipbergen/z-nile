--!strict
-- Runs inside a real Roblox server of the published portal start place (f0209), through Open Cloud's Luau
-- Execution API, not under Lune. Returns "PASS"; anything else, or an error, fails.
local game: any = (getfenv() :: any).game -- Roblox's global; the Lune type definitions don't declare it

local sss = game:GetService("ServerScriptService")
assert(
	sss:FindFirstChild("Lobby") == nil,
	"pickman's lobby (ServerScriptService.Lobby) is at the start place"
)

local server = sss:FindFirstChild("Server")
assert(server ~= nil, "ServerScriptService.Server is missing")
for _, name in { "Main", "Cards", "Plays", "BoardRelay" } do
	assert(server:FindFirstChild(name) ~= nil, "ServerScriptService.Server." .. name .. " is missing")
end

local remotes = game:GetService("ReplicatedStorage"):FindFirstChild("Remotes")
assert(remotes ~= nil, "ReplicatedStorage.Remotes is missing")
for _, name in { "Cards", "Play", "Boards" } do
	assert(remotes:FindFirstChild(name) ~= nil, "ReplicatedStorage.Remotes." .. name .. " is missing")
end
assert(remotes:FindFirstChild("Snapshot") == nil, "ReplicatedStorage.Remotes.Snapshot must not exist")

assert(
	game:GetService("ReplicatedStorage"):FindFirstChild("Arcade") ~= nil,
	"ReplicatedStorage.Arcade is missing"
)
assert(game:GetService("ServerStorage"):FindFirstChild("Arcade") ~= nil, "ServerStorage.Arcade is missing")

for _, name in { "GamesPlaceId", "PortalPlaceId" } do
	local id = sss:GetAttribute(name)
	assert(
		type(id) == "number" and id >= 1 and id == math.floor(id),
		"ServerScriptService." .. name .. " must be a whole number >= 1"
	)
end

assert(type(sss:GetAttribute("GamesHosted")) == "string", "ServerScriptService.GamesHosted must be a string")
assert(type(sss:GetAttribute("PaidPlay")) == "string", "ServerScriptService.PaidPlay must be a string")
assert(game:GetService("Players").CharacterAutoLoads == false, "CharacterAutoLoads must be false")
return "PASS"
