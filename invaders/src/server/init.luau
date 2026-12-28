--!strict
-- Invaders server entry (f0218, f0219): thin shared-place adapter running solo Classic seats or one
-- TwoPlayer match through CannonSession, wired to Endings for boards, revives, and portal returns.
-- Zero load-time side effects; everything runs in start().
local CannonSession = require("@game/ReplicatedStorage/Invaders/Logic/CannonSession")
local Classic = require("@game/ReplicatedStorage/Invaders/Logic/Classic")
local Endings = require("@self/Endings")
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Receipts = require("@game/ServerStorage/Arcade/Receipts")
local Remotes = require("@game/ReplicatedStorage/Invaders/RemoteNames")
local RunEnd = require("@game/ReplicatedStorage/Invaders/Logic/RunEnd")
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
	local endingsAdmitted: { [Player]: boolean } = {}
	local endingsListeners: { (player: Player) -> () } = {}
	local endingsAcc = 0

	local function endingsOnAdmit(fn: (player: Player) -> ())
		table.insert(endingsListeners, fn)
		for player in endingsAdmitted do
			if player.Parent ~= nil and context.admitted(player) then
				fn(player)
			end
		end
	end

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

	local teleportInitFailed = (TeleportService :: any).TeleportInitFailed
	if teleportInitFailed ~= nil then
		teleportInitFailed:Connect(function(player: Player)
			if sentBack[player] and player.Parent ~= nil then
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
			endingsAdmitted[player] = true
			for _, fn in table.clone(endingsListeners) do
				fn(player)
			end
		end)
	end)

	local remotesFolder = getRemotes()
	local readyRemote = getRemote(remotesFolder, Remotes.READY)
	local inputRemote = getRemote(remotesFolder, Remotes.INPUT)
	local snapshotRemote = getRemote(remotesFolder, Remotes.SNAPSHOT)

	Endings.start({
		mode = mode,
		admitted = context.admitted,
		onAdmit = endingsOnAdmit,
		revive = function(player: Player): boolean
			local info = CannonSession.runOf(session, tostring(player.UserId))
			if info == nil then
				return false
			end
			if info.mode == "solo" then
				return if info.run ~= nil then Classic.revive(info.run) else false
			end
			return if info.match ~= nil then TwoPlayer.revive(info.match, info.slot) else false
		end,
		retire = function(player: Player)
			if session.mode ~= "pair" then
				return
			end
			local info = CannonSession.runOf(session, tostring(player.UserId))
			if info ~= nil and info.match ~= nil and TwoPlayer.retire(info.match, info.slot) then
				table.insert(session.pairEvents, { kind = "FlyOff", player = info.slot })
				session.pairEmitNow = true
			end
		end,
		remotes = remotesFolder,
	})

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
		endingsAdmitted[player] = nil
		byId[id] = nil
		CannonSession.leave(session, id)
	end)

	RunService.Heartbeat:Connect(function(dt: number)
		local emissions = CannonSession.step(session, dt)
		for _, em in emissions do
			local player: Player? = byId[em.playerId]
			if player ~= nil and player.Parent ~= nil and context.admitted(player) then
				snapshotRemote:FireClient(player, em.snapshot)
			end
		end

		if session.mode == "solo" then
			for _, playerId in session.soloOrder do
				local seat = session.solo[playerId]
				local player: Player? = byId[playerId]
				if
					seat ~= nil
					and seat.run.phase == "gameover"
					and player ~= nil
					and player.Parent ~= nil
					and context.admitted(player)
				then
					local reason: RunEnd.Reason = if seat.run.reason == "invasion"
						then "invasion"
						else "lives"
					Endings.enterGameOver(player, {
						score = seat.run.score,
						wave = seat.run.wave,
						revives = seat.run.revives,
						reason = reason,
					})
				end
			end
		elseif session.pair ~= nil then
			for playerId, slot in session.pairSlots do
				local side = session.pair.sides[slot]
				local player: Player? = byId[playerId]
				if
					side ~= nil
					and side.run.phase == "gameover"
					and not side.out
					and player ~= nil
					and player.Parent ~= nil
					and context.admitted(player)
				then
					local reason: RunEnd.Reason = if side.run.reason == "invasion"
						then "invasion"
						else "lives"
					Endings.enterGameOver(player, {
						score = side.run.score,
						wave = session.pair.wave,
						revives = side.run.revives,
						reason = reason,
					})
				end
			end
		end

		local clampedDt = if type(dt) == "number"
				and dt == dt
				and dt > 0
			then math.min(dt, CannonSession.MAX_DT)
			else 0
		endingsAcc += clampedDt
		local tickRate = if type(RunEnd.TICK_RATE) == "number" and RunEnd.TICK_RATE > 0
			then RunEnd.TICK_RATE
			else session.tickRate
		local stepDt = 1 / tickRate
		local ticks = 0
		while ticks < CannonSession.MAX_TICKS_PER_STEP and endingsAcc + 1e-9 >= stepDt do
			endingsAcc = math.max(0, endingsAcc - stepDt)
			ticks += 1
		end
		if endingsAcc >= stepDt then
			endingsAcc = 0
		end
		if ticks > 0 then
			for player in endingsAdmitted do
				if player.Parent ~= nil and context.admitted(player) then
					for _ = 1, ticks do
						Endings.step(player)
					end
				end
			end
		end
	end)
end

return Server
