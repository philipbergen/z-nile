--!strict
-- Returns (f0223): teleports players whose Asteroids run is over back to PortalPlaceId via Places
-- and Travel, gated on admission (admitted / onAdmit), with cool-downs and 1 Hz status pushes.
-- Zero load-time side effects; everything runs in start().
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Travel = require("@game/ReplicatedStorage/Arcade/Logic/Travel")

local Returns = {}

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

function Returns.start(
	isOver: (Player) -> boolean,
	admitted: ((Player) -> boolean)?,
	onAdmit: (((Player) -> ()) -> ())?
)
	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local RunService = game:GetService("RunService")
	local ServerScriptService = game:GetService("ServerScriptService")
	local TeleportService = game:GetService("TeleportService")

	local remotes = ReplicatedStorage:WaitForChild("Asteroids"):WaitForChild("Remotes") :: Folder
	local toPortal = ensureRemote(remotes, "ToPortal")
	local portalStatus = ensureRemote(remotes, "PortalStatus")

	local ids = Places.read(function(attr: string): any
		return ServerScriptService:GetAttribute(attr)
	end)
	local destination = ids.Portal
	local configured = destination ~= nil
	local travel = Travel.new()
	local lastSent: { [Player]: string } = {}
	local elapsed = 0

	local function isAdmitted(player: Player): boolean
		return admitted == nil or admitted(player)
	end

	local function push(player: Player, force: boolean)
		if player.Parent == nil or not isAdmitted(player) then
			return
		end
		local phase = Travel.status(travel, tostring(player.UserId), os.clock())
		local key = `{phase}:{if configured then "1" else "0"}`
		if not force and lastSent[player] == key then
			return
		end
		lastSent[player] = key
		portalStatus:FireClient(player, phase, configured)
	end

	if onAdmit ~= nil then
		onAdmit(function(player: Player)
			push(player, true)
		end)
	else
		Players.PlayerAdded:Connect(function(player: Player)
			push(player, true)
		end)
		for _, player in Players:GetPlayers() do
			push(player, true)
		end
	end

	toPortal.OnServerEvent:Connect(function(player: Player)
		if not isAdmitted(player) or not isOver(player) then
			return
		end
		if destination == nil then
			push(player, true)
			return
		end
		local key = tostring(player.UserId)
		local now = os.clock()
		local verdict, ticket = Travel.request(travel, key, now)
		if verdict ~= "go" then
			push(player, false)
			return
		end
		push(player, true)
		local ok = pcall(function()
			TeleportService:TeleportAsync(destination, { player })
		end)
		if ok then
			Travel.answered(travel, key, os.clock(), ticket)
		else
			Travel.failed(travel, key, os.clock(), ticket)
		end
		push(player, true)
	end)

	local initFailed = TeleportService.TeleportInitFailed
	if initFailed ~= nil then
		initFailed:Connect(function(player: Player)
			if not isAdmitted(player) then
				return
			end
			Travel.failed(travel, tostring(player.UserId), os.clock(), nil)
			push(player, true)
		end)
	end

	Players.PlayerRemoving:Connect(function(player: Player)
		Travel.left(travel, tostring(player.UserId))
		lastSent[player] = nil
	end)

	RunService.Heartbeat:Connect(function(dt: number)
		elapsed += if type(dt) == "number" and dt == dt and dt > 0 then dt else 1
		if elapsed < 1 then
			return
		end
		elapsed = 0
		for _, player in Players:GetPlayers() do
			if isAdmitted(player) then
				push(player, false)
			end
		end
	end)
end

return Returns
