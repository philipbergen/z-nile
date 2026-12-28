--!strict
-- Asteroids server entry (f0222): thin shared-place adapter running solo Classic seats or one
-- TwoPlayer match through CockpitSession. Zero load-time side effects; everything runs in start().
local CockpitSession = require("@game/ReplicatedStorage/Asteroids/Logic/CockpitSession")
local Config = require("@game/ReplicatedStorage/Asteroids/Config")
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Receipts = require("@game/ServerStorage/Arcade/Receipts")
local Remotes = require("@game/ReplicatedStorage/Asteroids/Remotes")
local Wallet = require("@game/ServerStorage/Arcade/Wallet")

export type Context = {
	game: string,
	mode: string,
	cap: number,
	admitted: (player: Player) -> boolean,
	onAdmit: (fn: (player: Player) -> ()) -> (),
}

local BACK_MESSAGE = "Start a game from the portal."

local Server = {}
local started = false

local function getRemotes(): Folder
	local rs = game:GetService("ReplicatedStorage")
	local ast = rs:FindFirstChild(Remotes.FOLDER) or rs:WaitForChild(Remotes.FOLDER)
	local folder = ast:FindFirstChild(Remotes.REMOTES) or ast:WaitForChild(Remotes.REMOTES)
	return folder :: Folder
end

local function getRemote(folder: Folder, name: string): RemoteEvent
	return (folder:FindFirstChild(name) or folder:WaitForChild(name)) :: RemoteEvent
end

function Server.start(context: Context)
	if started then
		return
	end
	if context.mode ~= "solo" and context.mode ~= "pair" then
		error(`Asteroids server: invalid mode "{tostring(context.mode)}"`, 2)
	end
	local mode: CockpitSession.Mode = context.mode
	started = true

	local Players = game:GetService("Players")
	local RunService = game:GetService("RunService")
	local ServerScriptService = game:GetService("ServerScriptService")
	local TeleportService = game:GetService("TeleportService")

	Receipts.start()

	local session = CockpitSession.new(mode, context.cap, os.time())
	local arrived: { [Player]: boolean } = {}
	local readyPending: { [Player]: boolean } = {}
	local sentBack: { [Player]: boolean } = {}
	local byId: { [string]: Player } = {}

	local function inStudio(): boolean
		local ok, isSt = pcall(function(): boolean
			return (RunService :: any):IsStudio()
		end)
		return ok and isSt == true
	end

	local function sendBack(player: Player)
		if sentBack[player] then
			return
		end
		sentBack[player] = true
		local ids = Places.read(function(attr: string): any
			return ServerScriptService:GetAttribute(attr)
		end)
		local portalId = ids.Portal
		if portalId == nil then
			player:Kick(BACK_MESSAGE)
			return
		end
		local ok = pcall(function()
			TeleportService:TeleportAsync(portalId, { player })
		end)
		if not ok then
			player:Kick(BACK_MESSAGE)
			return
		end
		task.delay(Config.BACK_SECONDS, function()
			if player.Parent ~= nil then
				player:Kick(BACK_MESSAGE)
			end
		end)
	end

	local teleportInitFailed = (TeleportService :: any).TeleportInitFailed
	if teleportInitFailed ~= nil then
		teleportInitFailed:Connect(function(player: Player)
			if sentBack[player] and player.Parent ~= nil then
				player:Kick(BACK_MESSAGE)
			end
		end)
	end

	context.onAdmit(function(player: Player)
		task.spawn(function()
			local verdict = Wallet.arrive(player, "asteroids")
			if player.Parent == nil or not context.admitted(player) then
				readyPending[player] = nil
				return
			end
			if verdict == "back" and not inStudio() then
				readyPending[player] = nil
				sendBack(player)
				return
			end
			local id = tostring(player.UserId)
			local slot = CockpitSession.admit(session, id)
			if slot == nil then
				readyPending[player] = nil
				return
			end
			byId[id] = player
			arrived[player] = true
			if readyPending[player] then
				readyPending[player] = nil
				CockpitSession.ready(session, id)
			end
		end)
	end)

	local remotesFolder = getRemotes()
	local readyRemote = getRemote(remotesFolder, Remotes.READY)
	local inputRemote = getRemote(remotesFolder, Remotes.INPUT)
	local snapshotRemote = getRemote(remotesFolder, Remotes.SNAPSHOT)

	readyRemote.OnServerEvent:Connect(function(player: Player)
		if not context.admitted(player) then
			return
		end
		if not arrived[player] then
			readyPending[player] = true
			return
		end
		CockpitSession.ready(session, tostring(player.UserId))
	end)

	inputRemote.OnServerEvent:Connect(function(player: Player, raw: any)
		if not context.admitted(player) or not arrived[player] then
			return
		end
		CockpitSession.input(session, tostring(player.UserId), raw)
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		local id = tostring(player.UserId)
		readyPending[player] = nil
		arrived[player] = nil
		sentBack[player] = nil
		byId[id] = nil
		CockpitSession.leave(session, id)
	end)

	RunService.Heartbeat:Connect(function(dt: number)
		local emissions = CockpitSession.step(session, dt)
		for _, em in emissions do
			local player: Player? = byId[em.playerId]
			if player ~= nil and player.Parent ~= nil and context.admitted(player) then
				snapshotRemote:FireClient(player, em.snapshot)
			end
		end
	end)
end

return Server
