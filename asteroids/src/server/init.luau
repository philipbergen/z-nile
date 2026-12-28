--!strict
-- Asteroids server entry (f0222, f0223): thin shared-place adapter running solo Classic seats or one
-- TwoPlayer match through CockpitSession, wired to Outcome, Submits, Revives, and Returns.
-- Zero load-time side effects; everything runs in start().
local Classic = require("@game/ReplicatedStorage/Asteroids/Logic/Classic")
local CockpitSession = require("@game/ReplicatedStorage/Asteroids/Logic/CockpitSession")
local CockpitSnapshot = require("@game/ReplicatedStorage/Asteroids/Logic/CockpitSnapshot")
local Config = require("@game/ReplicatedStorage/Asteroids/Config")
local Outcome = require("@game/ReplicatedStorage/Asteroids/Logic/Outcome")
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Receipts = require("@game/ServerStorage/Arcade/Receipts")
local Remotes = require("@game/ReplicatedStorage/Asteroids/RemoteNames")
local Returns = require("@self/Returns")
local Revives = require("@self/Revives")
local Submits = require("@self/Submits")
local TwoPlayer = require("@game/ReplicatedStorage/Asteroids/Logic/TwoPlayer")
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

local function cloneOutcome(o: Outcome.State?): CockpitSnapshot.OutcomeSnap?
	if type(o) ~= "table" then
		return nil
	end
	return {
		phase = o.phase :: string,
		offerTicks = o.offerTicks,
		timer = o.timer,
		held = o.held,
		waiting = o.waiting,
		score = o.score,
		wave = o.wave,
		revives = o.revives,
		refused = o.refused,
	}
end

local function outcomeSignature(o: Outcome.State?): string?
	if type(o) ~= "table" then
		return nil
	end
	local sec = if type(Outcome.offerSeconds) == "function" then Outcome.offerSeconds(o.timer) else 0
	return `{o.phase}:{sec}:{if o.held then "1" else "0"}:{if o.waiting > 0 then "1" else "0"}:{o.revives}:{if o.refused
		then "1"
		else "0"}`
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
	Submits.start()

	local session = CockpitSession.new(mode, context.cap, os.time())
	local arrived: { [Player]: boolean } = {}
	local readyPending: { [Player]: boolean } = {}
	local sentBack: { [Player]: boolean } = {}
	local byId: { [string]: Player } = {}
	local outcomes: { [Player]: Outcome.State } = {}
	local lastOutcomeSig: { [Player]: string } = {}
	local returnsListeners: { (player: Player) -> () } = {}
	local outcomeAcc = 0

	local remotesFolder = getRemotes()
	local readyRemote = getRemote(remotesFolder, Remotes.READY)
	local inputRemote = getRemote(remotesFolder, Remotes.INPUT)
	local snapshotRemote = getRemote(remotesFolder, Remotes.SNAPSHOT)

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

	local function sendSnapshotFor(player: Player)
		if player.Parent == nil or not context.admitted(player) then
			return
		end
		local id = tostring(player.UserId)
		local o: Outcome.State? = outcomes[player]
		local snap: CockpitSnapshot.Snapshot? = nil
		if session.mode == "solo" then
			local seat = session.solo[id]
			if seat ~= nil then
				session.seq += 1
				snap = CockpitSnapshot.fromClassic(session.seq, seat.run, {})
			end
		elseif session.pair ~= nil then
			local slot = session.pairSlots[id]
			if slot ~= nil then
				session.seq += 1
				snap = CockpitSnapshot.fromTwoPlayer(session.seq, session.pair, slot, {})
			end
		end
		if snap ~= nil then
			snap.outcome = cloneOutcome(o)
			local sig = outcomeSignature(o)
			if sig ~= nil then
				lastOutcomeSig[player] = sig
			end
			snapshotRemote:FireClient(player, snap)
		end
	end

	local function applyRevive(player: Player): boolean
		local id = tostring(player.UserId)
		if session.mode == "solo" then
			local seat = session.solo[id]
			if seat == nil then
				return false
			end
			return Classic.revive(seat.run)
		end
		local m = session.pair
		local slot = session.pairSlots[id]
		if m == nil or slot == nil then
			return false
		end
		return TwoPlayer.revive(m, slot)
	end

	local revives: any = Revives.start({
		outcome = function(player: Player): Outcome.State?
			return outcomes[player]
		end,
		applyRevive = applyRevive,
		onRevived = function(player: Player)
			sendSnapshotFor(player)
		end,
		admitted = context.admitted,
	})

	Returns.start(
		function(player: Player): boolean
			local o = outcomes[player]
			return o ~= nil and Outcome.isOver(o)
		end,
		context.admitted,
		function(fn: (player: Player) -> ())
			table.insert(returnsListeners, fn)
			for player in arrived do
				if player.Parent ~= nil and context.admitted(player) then
					fn(player)
				end
			end
		end
	)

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
			local verdict, arrivalStart = Wallet.arrive(player, "asteroids")
			if player.Parent == nil or not context.admitted(player) then
				readyPending[player] = nil
				return
			end
			if verdict == "back" and not inStudio() then
				readyPending[player] = nil
				local existing = outcomes[player]
				if existing ~= nil then
					Outcome.refuse(existing)
				end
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
			local o: any = Outcome.new()
			if type(o) == "table" then
				outcomes[player] = o
			end
			Submits.ready(id, player)
			if revives ~= nil then
				if revives.allowOffer ~= nil then
					revives.allowOffer(player)
				end
				if arrivalStart ~= nil then
					if revives.tell ~= nil then
						revives.tell(player)
					end
				elseif revives.tellMode ~= nil then
					revives.tellMode(player)
				end
			end
			for _, fn in table.clone(returnsListeners) do
				fn(player)
			end
			if readyPending[player] then
				readyPending[player] = nil
				CockpitSession.ready(session, id)
			end
		end)
	end)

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
		lastOutcomeSig[player] = nil
		if revives ~= nil and revives.leaving ~= nil then
			revives.leaving(player)
		end
		local o = outcomes[player]
		outcomes[player] = nil
		if o ~= nil then
			local ev = Outcome.leave(o)
			if type(ev) == "table" then
				Submits.step(id, ev, false)
			end
		end
		CockpitSession.leave(session, id)
	end)

	RunService.Heartbeat:Connect(function(dt: number)
		-- 1. Step simulation
		local emissions = CockpitSession.step(session, dt)

		-- 2. Feed Outcome.onRunOver per player (pair reads p.phase and m.wave)
		if session.mode == "solo" then
			for _, playerId in session.soloOrder do
				local seat = session.solo[playerId]
				local player: Player? = byId[playerId]
				local o = if player ~= nil then outcomes[player] else nil
				if
					seat ~= nil
					and seat.run.phase == "gameover"
					and player ~= nil
					and player.Parent ~= nil
					and context.admitted(player)
					and o ~= nil
				then
					local ev = Outcome.onRunOver(o, seat.run.score, seat.run.wave, seat.run.revives)
					if type(ev) == "table" and #ev > 0 then
						Submits.step(playerId, ev, true)
					end
				end
			end
		elseif session.pair ~= nil then
			local m = session.pair
			for playerId, slot in session.pairSlots do
				local p = m.pilots[slot]
				local player: Player? = byId[playerId]
				local o = if player ~= nil then outcomes[player] else nil
				if
					p ~= nil
					and p.phase == "gameover"
					and not p.left
					and player ~= nil
					and player.Parent ~= nil
					and context.admitted(player)
					and o ~= nil
				then
					local ev = Outcome.onRunOver(o, p.score, m.wave, p.revives)
					if type(ev) == "table" and #ev > 0 then
						Submits.step(playerId, ev, true)
					end
				end
			end
		end

		-- 3. Fixed 60 Hz Outcome accumulator clamped to CockpitSession.MAX_DT / MAX_TICKS_PER_STEP
		local clampedDt = if type(dt) == "number"
				and dt == dt
				and math.abs(dt) ~= math.huge
				and dt > 0
			then math.min(dt, CockpitSession.MAX_DT)
			else 0
		local tickRate = if type(Outcome.TICK_RATE) == "number" and Outcome.TICK_RATE > 0
			then Outcome.TICK_RATE
			else session.tickRate
		local stepDt = 1 / tickRate
		outcomeAcc += clampedDt
		local ticks = 0
		while ticks < CockpitSession.MAX_TICKS_PER_STEP and outcomeAcc + 1e-9 >= stepDt do
			outcomeAcc = math.max(0, outcomeAcc - stepDt)
			ticks += 1
		end
		if outcomeAcc >= stepDt then
			outcomeAcc = 0
		end
		if ticks > 0 then
			for player, o in outcomes do
				local here = player.Parent ~= nil and context.admitted(player)
				local id = tostring(player.UserId)
				for _ = 1, ticks do
					local ev = Outcome.tick(o)
					if type(ev) == "table" and #ev > 0 then
						Submits.step(id, ev, here)
					end
				end
			end
		end

		-- 4. Attach cloned snap.outcome and fire emissions
		local sentSet: { [Player]: boolean } = {}
		for _, em in emissions do
			local player: Player? = byId[em.playerId]
			if player ~= nil and player.Parent ~= nil and context.admitted(player) then
				local o = outcomes[player]
				em.snapshot.outcome = cloneOutcome(o)
				local sig = outcomeSignature(o)
				if sig ~= nil then
					lastOutcomeSig[player] = sig
				end
				sentSet[player] = true
				snapshotRemote:FireClient(player, em.snapshot)
			end
		end

		-- 5. Post-doneSent outcome change pushes (keeps offer countdown & gameover states live)
		for player, o in outcomes do
			if not sentSet[player] and player.Parent ~= nil and context.admitted(player) then
				local sig = outcomeSignature(o)
				if sig ~= nil and sig ~= lastOutcomeSig[player] then
					sendSnapshotFor(player)
				end
			end
		end
	end)
end

return Server
