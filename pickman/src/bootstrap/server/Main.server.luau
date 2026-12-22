--!strict
-- Standalone Pickman server bootstrap (f0568): tracks Players as a solo context and starts ServerStorage.Games.pickman.
-- Never mounted in portal/games.project.json, where Host provides the context.
local Players = game:GetService("Players")

local GameTable = require("@game/ReplicatedStorage/Arcade/GameTable")

local present: { [Player]: boolean } = {}
local listeners: { (player: Player) -> () } = {}

local function admit(player: Player)
	if present[player] then
		return
	end
	present[player] = true
	for _, fn in table.clone(listeners) do
		task.spawn(fn, player)
	end
end

Players.PlayerAdded:Connect(admit)
Players.PlayerRemoving:Connect(function(player: Player)
	present[player] = nil
end)
for _, player in Players:GetPlayers() do
	admit(player)
end

local context = {
	game = "pickman",
	mode = "solo",
	cap = GameTable.cap("pickman", "solo") or 8,
	admitted = function(player: Player): boolean
		return present[player] == true
	end,
	onAdmit = function(fn: (player: Player) -> ())
		table.insert(listeners, fn)
		for _, player in Players:GetPlayers() do
			if present[player] then
				task.spawn(fn, player)
			end
		end
	end,
}

require("@game/ServerStorage/Games/pickman").start(context)
