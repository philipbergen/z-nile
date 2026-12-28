--!strict
-- Standalone Asteroids server bootstrap (f0222). Never mounted in portal/games.project.json.
local GameTable = require("@game/ReplicatedStorage/Arcade/GameTable")
local Server = require("@game/ServerStorage/Games/asteroids")

local Players = game:GetService("Players")

local admitted: { [Player]: boolean } = {}
local listeners: { (player: Player) -> () } = {}

local function admit(player: Player)
	if admitted[player] then
		return
	end
	admitted[player] = true
	for _, fn in table.clone(listeners) do
		task.spawn(fn, player)
	end
end

Players.PlayerAdded:Connect(admit)
Players.PlayerRemoving:Connect(function(player: Player)
	admitted[player] = nil
end)
for _, player in Players:GetPlayers() do
	admit(player)
end

Server.start({
	game = "asteroids",
	mode = "solo",
	cap = GameTable.cap("asteroids", "solo") or 8,
	admitted = function(player: Player): boolean
		return admitted[player] == true and player.Parent ~= nil
	end,
	onAdmit = function(fn: (player: Player) -> ())
		table.insert(listeners, fn)
		for _, player in Players:GetPlayers() do
			if admitted[player] then
				task.spawn(fn, player)
			end
		end
	end,
})
