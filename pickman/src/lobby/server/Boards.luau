--!strict
-- Lobby server adapter: creates the Board remote and serves Pickman's boards through the arcade library's Boards.
-- It only reads; all caching, coalescing, failure waits and per-player bests live in ServerStorage.Arcade.Boards.
local ReplicatedStorage = game:GetService("ReplicatedStorage")

local ArcadeBoards = require("@game/ServerStorage/Arcade/Boards")
local HiscoreGames = require("@game/ReplicatedStorage/Arcade/HiscoreGames")

local Boards = {}

function Boards.start()
	local remotes = ReplicatedStorage:WaitForChild("Remotes")
	local remote = Instance.new("RemoteEvent")
	remote.Name = "Board"
	remote.Parent = remotes
	ArcadeBoards.open(HiscoreGames.pickman.prefix).serve(remote)
end

return Boards
