--!strict
-- Returns (f0219): authoritative return-to-portal adapter reusing Places and Travel.
-- Zero load-time side effects.
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Travel = require("@game/ReplicatedStorage/Arcade/Logic/Travel")

local Returns = {}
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

function Returns.start(
	isOver: (Player) -> boolean,
	admitted: ((Player) -> boolean)?,
	onAdmit: (((Player) -> ()) -> ())?,
	remotes: Folder?
): boolean
	if started then
		return false
	end
	started = true

	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local RunService = game:GetService("RunService")
	local ServerScriptService = game:GetService("ServerScriptService")
	local TeleportService = game:GetService("TeleportService")

	local checkAdmit: (Player) -> boolean = if admitted ~= nil
		then admitted
		else function(_player: Player): boolean
			return true
		end

	local ids = Places.read(function(attr: string): any
		return ServerScriptService:GetAttribute(attr)
	end)
	local portalId: number? = ids.Portal

	local folder = remotes or ensureFolder(ensureFolder(ReplicatedStorage, "Invaders"), "Remotes")
	local toPortalRemote = ensureRemote(folder, "ToPortal")
	local statusRemote = ensureRemote(folder, "PortalStatus")

	local travel = Travel.new()
	local lastSent: { [Player]: string } = {}
	local elapsed = 0

	local function pushStatus(player: Player, force: boolean)
		if player.Parent == nil or not checkAdmit(player) then
			return
		end
		local phase = Travel.status(travel, tostring(player.UserId), os.clock())
		local available = portalId ~= nil
		local key = `{phase}:{tostring(available)}`
		if not force and lastSent[player] == key then
			return
		end
		lastSent[player] = key
		statusRemote:FireClient(player, phase, available)
	end

	local function handleAdmit(player: Player)
		pushStatus(player, true)
	end

	if onAdmit ~= nil then
		onAdmit(handleAdmit)
	else
		Players.PlayerAdded:Connect(handleAdmit)
		for _, player in Players:GetPlayers() do
			handleAdmit(player)
		end
	end

	toPortalRemote.OnServerEvent:Connect(function(player: Player)
		if not checkAdmit(player) or not isOver(player) then
			return
		end
		local dest = portalId
		if dest == nil then
			pushStatus(player, true)
			return
		end
		local id = tostring(player.UserId)
		local now = os.clock()
		local answer, ticket = Travel.request(travel, id, now)
		if answer ~= "go" then
			pushStatus(player, false)
			return
		end
		pushStatus(player, true)
		local ok = pcall(function()
			TeleportService:TeleportAsync(dest, { player })
		end)
		if ok then
			Travel.answered(travel, id, os.clock(), ticket)
		else
			Travel.failed(travel, id, os.clock(), ticket)
		end
		pushStatus(player, false)
	end)

	TeleportService.TeleportInitFailed:Connect(function(player: Player)
		if not checkAdmit(player) then
			return
		end
		Travel.failed(travel, tostring(player.UserId), os.clock())
		pushStatus(player, false)
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		lastSent[player] = nil
		Travel.left(travel, tostring(player.UserId))
	end)

	RunService.Heartbeat:Connect(function(dt: number?)
		elapsed += if type(dt) == "number" and dt > 0 then dt else 1
		if elapsed < 1 then
			return
		end
		elapsed = 0
		for _, player in Players:GetPlayers() do
			if checkAdmit(player) then
				pushStatus(player, false)
			end
		end
	end)

	return true
end

return Returns
