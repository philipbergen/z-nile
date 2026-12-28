--!strict
-- Thin server adapter for submitting finished Snake runs to arcade Boards (f0215).
-- Zero load-time side effects; lazily ensures RankStatus in ReplicatedStorage.Snake.Remotes.
local Boards = require("@game/ServerStorage/Arcade/Boards")
local HiscoreGames = require("@game/ReplicatedStorage/Arcade/HiscoreGames")
local Hiscores = require("@game/ReplicatedStorage/Arcade/Logic/Hiscores")
local World = require("@game/ReplicatedStorage/Snake/Logic/World")

type Entry = {
	player: Player,
	userId: string,
	name: string,
	state: Hiscores.RunState,
}

local Submits = {}
local started = false
local boards: any = nil
local entries: { [any]: Entry } = {}
local pendingDrives = 0

local function ensureRemote(folder: Instance, name: string): RemoteEvent
	local found = folder:FindFirstChild(name)
	if found ~= nil then
		return found :: RemoteEvent
	end
	if (Instance :: any) ~= nil then
		local r = Instance.new("RemoteEvent")
		r.Name = name
		r.Parent = folder
		return r
	end
	return folder:WaitForChild(name) :: RemoteEvent
end

function Submits.start()
	if started then
		return
	end
	started = true

	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	local remotes = ReplicatedStorage:WaitForChild("Snake"):WaitForChild("Remotes")
	local rankRemote = ensureRemote(remotes, "RankStatus")

	boards = Boards.open(HiscoreGames.snake.prefix)
	boards.listen(function(userId: string, run: number, rank: number?, missed: number?)
		local uid = tonumber(userId)
		if uid == nil then
			return
		end
		local player = Players:GetPlayerByUserId(uid)
		if player ~= nil and player.Parent ~= nil then
			rankRemote:FireClient(player, run, rank, missed)
		end
	end)

	game:BindToClose(function()
		Submits.close()
	end)
end

function Submits.ready(key: any, player: Player)
	entries[key] = {
		player = player,
		userId = tostring(player.UserId),
		name = player.DisplayName,
		state = Hiscores.newRun(),
	}
end

function Submits.step(key: any, events: { any }, here: boolean): boolean
	local entry = entries[key]
	if entry == nil then
		return false
	end
	local nextState, submission = Hiscores.onStep(entry.state, events, here, World.Offer.LEAVE_WINDOW)
	entry.state = nextState
	if submission ~= nil and boards ~= nil then
		boards.submit(
			entry.userId,
			entry.name,
			submission.score,
			submission.level,
			submission.revives,
			submission.run
		)
	end
	if nextState.drop then
		entries[key] = nil
		return false
	end
	return true
end

function Submits.pending(): number
	local n = 0
	for _ in entries do
		n += 1
	end
	return n
end

function Submits.close()
	local waited = 0
	local drives = if boards ~= nil and type(boards.pending) == "function"
		then boards.pending()
		else pendingDrives
	while Hiscores.holdClose(Submits.pending(), drives, waited) do
		task.wait(0.25)
		waited += 0.25
		drives = if boards ~= nil and type(boards.pending) == "function"
			then boards.pending()
			else pendingDrives
	end
end

return Submits
