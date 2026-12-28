--!strict
-- Thin server adapter for returning finished Snake players to PortalPlaceId (f0215).
-- Zero load-time side effects; ignores client payloads; gates on isOver(player).
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Travel = require("@game/ReplicatedStorage/Arcade/Logic/Travel")

export type IsOver = (player: Player) -> boolean

local Returns = {}
local started = false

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

function Returns.start(isOver: IsOver)
	if started then
		return
	end
	started = true

	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local RunService = game:GetService("RunService")
	local ServerScriptService = game:GetService("ServerScriptService")
	local TeleportService = game:GetService("TeleportService")

	local remotes = ReplicatedStorage:WaitForChild("Snake"):WaitForChild("Remotes")
	local toPortal = ensureRemote(remotes, "ToPortal")
	local statusRemote = ensureRemote(remotes, "PortalStatus")

	local portalId = Places.read(function(attr: string): any
		return ServerScriptService:GetAttribute(attr)
	end).Portal
	local configured = portalId ~= nil
	local travel = Travel.new()
	local lastSent: { [Player]: string } = {}

	local function pushStatus(player: Player, phase: Travel.Phase)
		if player.Parent == nil then
			return
		end
		local key = `{phase}:{tostring(configured)}`
		if lastSent[player] ~= key then
			lastSent[player] = key
			statusRemote:FireClient(player, phase, configured)
		end
	end

	toPortal.OnServerEvent:Connect(function(player: Player)
		if not isOver(player) then
			return
		end
		if not configured or portalId == nil then
			pushStatus(player, "idle")
			return
		end
		local id = tostring(player.UserId)
		local now = os.clock()
		local answer, ticket = Travel.request(travel, id, now)
		if answer ~= "go" then
			pushStatus(player, Travel.status(travel, id, now))
			return
		end
		pushStatus(player, "going")
		local dest = portalId
		local ok = pcall(function()
			TeleportService:TeleportAsync(dest, { player })
		end)
		if ok then
			Travel.answered(travel, id, os.clock(), ticket)
		else
			Travel.failed(travel, id, os.clock(), ticket)
			pushStatus(player, "cooling")
		end
	end)

	local initFailed = (TeleportService :: any).TeleportInitFailed
	if initFailed ~= nil then
		initFailed:Connect(function(player: Player)
			local id = tostring(player.UserId)
			Travel.failed(travel, id, os.clock(), nil)
			pushStatus(player, "cooling")
		end)
	end

	local elapsed = 0
	RunService.Heartbeat:Connect(function(dt: number)
		elapsed += if type(dt) == "number" then dt else 1
		if elapsed < 1 then
			return
		end
		elapsed = 0
		local now = os.clock()
		for _, player in Players:GetPlayers() do
			local phase: Travel.Phase = Travel.status(travel, tostring(player.UserId), now)
			pushStatus(player, phase)
		end
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		Travel.left(travel, tostring(player.UserId))
		lastSent[player] = nil
	end)
end

return Returns
