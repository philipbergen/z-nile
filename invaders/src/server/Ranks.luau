--!strict
-- Ranks (f0219): listens to Invaders board placements and sends Rank(run, rank, missed) to present players.
-- Zero load-time side effects.
local Boards = require("@game/ServerStorage/Arcade/Boards")
local HiscoreGames = require("@game/ReplicatedStorage/Arcade/HiscoreGames")

local Ranks = {}
local started = false

local function ensureFolder(parent: Instance, name: string): Folder
	local existing = parent:FindFirstChild(name)
	if existing ~= nil then
		return existing :: Folder
	end
	local folder = Instance.new("Folder")
	folder.Name = name
	folder.Parent = parent
	return folder
end

local function ensureRemote(folder: Folder, name: string): RemoteEvent
	local existing = folder:FindFirstChild(name)
	if existing ~= nil then
		return existing :: RemoteEvent
	end
	local remote = Instance.new("RemoteEvent")
	remote.Name = name
	remote.Parent = folder
	return remote
end

function Ranks.start(remotes: Folder?): boolean
	if started then
		return false
	end
	started = true

	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local folder = remotes or ensureFolder(ensureFolder(ReplicatedStorage, "Invaders"), "Remotes")
	local rankRemote = ensureRemote(folder, "Rank")

	local boards = Boards.open(HiscoreGames.invaders.prefix)
	boards.listen(function(userId: string, run: number, rank: number?, missed: number?)
		local numericId = tonumber(userId)
		if numericId == nil then
			return
		end
		local player = Players:GetPlayerByUserId(numericId)
		if player ~= nil and player.Parent ~= nil then
			rankRemote:FireClient(player, run, rank, missed)
		end
	end)
	return true
end

return Ranks
