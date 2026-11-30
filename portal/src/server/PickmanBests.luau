--!strict
-- PickmanBests (f0396): server adapter for Pickman's start-level DataStore ("PickmanBest").
-- Reads each joining player's stored best into the PickmanBest player attribute, and persists
-- StartLevel.choose via UpdateAsync with a bounded wait before Pickman teleports.
local DataStoreService = game:GetService("DataStoreService")
local Players = game:GetService("Players")

local StartLevel = require("@game/ReplicatedStorage/Shared/Logic/StartLevel")

local PickmanBests = {}

local started = false
local store: DataStore? = nil

local function open(): DataStore?
	if store == nil then
		local ok, s = pcall(function(): DataStore
			return DataStoreService:GetDataStore(StartLevel.STORE)
		end)
		store = if ok then s else nil
	end
	return store
end

local function within(seconds: number, fn: () -> ())
	local co = coroutine.running()
	local done, waiting = false, false
	task.spawn(function()
		pcall(fn)
		done = true
		if waiting then
			waiting = false
			task.spawn(co)
		end
	end)
	if not done then
		waiting = true
		task.delay(seconds, function()
			if waiting then
				waiting = false
				task.spawn(co)
			end
		end)
		coroutine.yield()
	end
end

local function show(player: Player)
	local s = open()
	if s == nil then
		return
	end
	local ok, raw = pcall(function(): any
		return s:GetAsync(tostring(player.UserId))
	end)
	if ok and player.Parent ~= nil then
		player:SetAttribute(StartLevel.ATTRIBUTE, StartLevel.decode(raw).best)
	end
end

-- Connects PlayerAdded and loads existing players' PickmanBest attribute; idempotent.
function PickmanBests.start()
	if started then
		return
	end
	started = true
	Players.PlayerAdded:Connect(show)
	for _, player in Players:GetPlayers() do
		task.spawn(show, player)
	end
end

-- Validates and writes the player's chosen start level, yielding up to StartLevel.CHOOSE_WAIT seconds.
function PickmanBests.choose(player: Player, requested: any)
	local s = open()
	if s == nil then
		return
	end
	local key = tostring(player.UserId)
	within(StartLevel.CHOOSE_WAIT, function()
		s:UpdateAsync(key, function(raw: any): any
			return StartLevel.choose(StartLevel.decode(raw), requested)
		end)
	end)
end

return PickmanBests
