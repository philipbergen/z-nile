--!strict
-- Invaders server entry (f0218): thin shared-place adapter running solo Classic seats or one
-- TwoPlayer match through CannonSession. Zero load-time side effects; everything runs in start().
local CannonSession = require("@game/ReplicatedStorage/Invaders/Logic/CannonSession")
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Receipts = require("@game/ServerStorage/Arcade/Receipts")
local Remotes = require("@game/ReplicatedStorage/Invaders/Remotes")
local TwoPlayer = require("@game/ReplicatedStorage/Invaders/Logic/TwoPlayer")
local Wallet = require("@game/ServerStorage/Arcade/Wallet")

export type Context = {
	game: string,
	mode: string,
	cap: number,
	admitted: (player: Player) -> boolean,
	onAdmit: (fn: (player: Player) -> ()) -> (),
}

local BACK_SECONDS = 10
local BACK_MESSAGE = "Start a game from the portal."

local Server = {}
local started = false

local function getRemotes(): Folder
	local rs = game:GetService("ReplicatedStorage")
	local inv = rs:FindFirstChild(Remotes.FOLDER) or rs:WaitForChild(Remotes.FOLDER)
	local folder = inv:FindFirstChild(Remotes.REMOTES) or inv:WaitForChild(Remotes.REMOTES)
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
		error(`Invaders server: invalid mode "{tostring(context.mode)}"`, 2)
	end
	local mode: CannonSession.Mode = context.mode
	started = true

	local Players = game:GetService("Players")
	local RunService = game:GetService("RunService")
	local ServerScriptService = game:GetService("ServerScriptService")
	local TeleportService = game:GetService("TeleportService")

	Receipts.start()

	local session = CannonSession.new(mode, context.cap, os.time())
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
		task.delay(BACK_SECONDS, function()
			if player.Parent ~= nil then
				player:Kick(BACK_MESSAGE)
			end
		end)
	end

	local function admitIntoSession(player: Player)
		local id = tostring(player.UserId)
		byId[id] = player
		CannonSession.admit(session, id)
		if readyPending[player] then
			readyPending[player] = nil
			CannonSession.ready(session, id)
		end
	end

	context.onAdmit(function(player: Player)
		task.spawn(function()
			local verdict = Wallet.arrive(player, "invaders")
			if player.Parent == nil or not context.admitted(player) then
				readyPending[player] = nil
				return
			end
			if verdict == "back" and not inStudio() then
				readyPending[player] = nil
				sendBack(player)
				return
			end
			arrived[player] = true
			admitIntoSession(player)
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
		CannonSession.ready(session, tostring(player.UserId))
	end)

	inputRemote.OnServerEvent:Connect(function(player: Player, raw: any)
		if not context.admitted(player) or not arrived[player] then
			return
		end
		CannonSession.input(session, tostring(player.UserId), raw)
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		local id = tostring(player.UserId)
		readyPending[player] = nil
		arrived[player] = nil
		sentBack[player] = nil
		byId[id] = nil
		CannonSession.leave(session, id)
	end)

	RunService.Heartbeat:Connect(function(dt: number)
		-- Pre-f0219 fallback: retire any pair side reaching gameover so the partner's wave completes.
		if session.mode == "pair" and session.pair ~= nil then
			for slot = 1, #session.pair.sides do
				local side = session.pair.sides[slot]
				if side.run.phase == "gameover" and not side.out then
					if TwoPlayer.retire(session.pair, slot) then
						table.insert(session.pairEvents, { kind = "FlyOff", player = slot })
						session.pairEmitNow = true
					end
				end
			end
		end
		local emissions = CannonSession.step(session, dt)
		for _, em in emissions do
			local player: Player? = byId[em.playerId]
			if player ~= nil and player.Parent ~= nil and context.admitted(player) then
				snapshotRemote:FireClient(player, em.snapshot)
			end
		end
	end)
end

return Server
