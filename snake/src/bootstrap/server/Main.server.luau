--!strict
-- Standalone Snake server bootstrap (f0213): tracks Players as a solo context and starts ServerStorage.Games.snake.
-- Never mounted in portal/games.project.json, where Host provides the context.
local Players = game:GetService("Players")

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
	game = "snake",
	mode = "solo",
	cap = 8,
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

require("@game/ServerStorage/Games/snake").start(context)
