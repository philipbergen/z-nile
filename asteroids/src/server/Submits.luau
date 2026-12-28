--!strict
-- Submits (f0223): writes finished Asteroids runs to Boards.open(HiscoreGames.asteroids.prefix),
-- notifies Asteroids.Remotes.Rank, and holds BindToClose while writes are pending.
-- Zero load-time side effects; everything runs in start().
local Boards = require("@game/ServerStorage/Arcade/Boards")
local HiscoreGames = require("@game/ReplicatedStorage/Arcade/HiscoreGames")
local Hiscores = require("@game/ReplicatedStorage/Arcade/Logic/Hiscores")

type Held = {
	userId: string,
	name: string,
	state: Hiscores.RunState,
}

local Submits = {}
local started = false
local boards: Boards.Game? = nil
local rankRemote: RemoteEvent? = nil
local runs: { [any]: Held } = {}

local function ensureRemote(folder: Folder, name: string): RemoteEvent
	local found = folder:FindFirstChild(name)
	if found ~= nil then
		return found :: RemoteEvent
	end
	local remote = Instance.new("RemoteEvent")
	remote.Name = name
	remote.Parent = folder
	return remote
end

function Submits.start()
	if started then
		return
	end
	started = true

	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local remotes = ReplicatedStorage:WaitForChild("Asteroids"):WaitForChild("Remotes") :: Folder
	rankRemote = ensureRemote(remotes, "Rank")

	local handle = Boards.open(HiscoreGames.asteroids.prefix)
	boards = handle
	handle.listen(function(userId: string, run: number, rank: number?, missed: number?)
		local num = tonumber(userId)
		if num == nil then
			return
		end
		local player = Players:GetPlayerByUserId(num)
		if player ~= nil and player.Parent ~= nil and rankRemote ~= nil then
			rankRemote:FireClient(player, run, rank, missed)
		end
	end)
	game:BindToClose(Submits.close)
end

function Submits.ready(key: any, player: Player)
	local rawName = player.DisplayName
	if type(rawName) ~= "string" or rawName == "" then
		rawName = player.Name
	end
	runs[key] = {
		userId = tostring(player.UserId),
		name = Hiscores.cleanName(rawName),
		state = Hiscores.newRun(),
	}
end

function Submits.step(key: any, events: { any }, here: boolean): boolean
	local h = runs[key]
	if h == nil then
		return false
	end
	local nextState, sub = Hiscores.onStep(h.state, events, here, 0)
	h.state = nextState
	if sub ~= nil and boards ~= nil then
		boards.submit(h.userId, h.name, sub.score, sub.level, sub.revives, sub.run)
	end
	if nextState.drop then
		runs[key] = nil
		return false
	end
	return true
end

function Submits.pending(): number
	local n = 0
	for _ in runs do
		n += 1
	end
	return n
end

function Submits.close()
	local waited = 0
	while Hiscores.holdClose(Submits.pending(), if boards ~= nil then boards.pending() else 0, waited) do
		waited += task.wait(0.25)
	end
end

return Submits
