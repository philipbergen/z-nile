--!strict
-- Thin server adapter for the shared N-player Snake arena (f0212).
-- Zero load-time side effects; accepts optional hooks for f0215.
local Arena = require("@game/ReplicatedStorage/Snake/Logic/Arena")
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Rng = require("@game/ReplicatedStorage/Arcade/Logic/Rng")
local Wallet = require("@game/ServerStorage/Arcade/Wallet")
local _Travel = require("@game/ReplicatedStorage/Arcade/Logic/Travel")

export type Context = {
	game: string,
	mode: string,
	cap: number,
	admitted: (player: Player) -> boolean,
	onAdmit: (fn: (player: Player) -> ()) -> (),
}

export type Hooks = {
	onJoin: ((player: Player, arena: Arena.Arena, draw: (number) -> number) -> ())?,
	onStep: ((arena: Arena.Arena, events: { Arena.Event }, dt: number, draw: (number) -> number) -> ())?,
	onLeave: ((player: Player) -> ())?,
	isOver: ((player: Player) -> boolean)?,
}

local ArenaSession = {}
local started = false

function ArenaSession.start(context: Context, hooks: Hooks?)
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
	local readyRemote = remotes:WaitForChild("Ready") :: RemoteEvent
	local intentRemote = remotes:WaitForChild("Intent") :: RemoteEvent
	local snapRemote = remotes:WaitForChild("Snapshot") :: RemoteEvent

	local arena = Arena.new()
	local draw = Rng.draw(Rng.new(os.time()))
	local joined: { [Player]: boolean } = {}
	local readyPending: { [Player]: boolean } = {}
	local refused: { [Player]: boolean } = {}
	local seenMap: { [Player]: number } = {}
	local seenRoster: { [Player]: number } = {}
	local lastSnapAt: { [Player]: number } = {}

	local function emitSnapshot(player: Player, snap: Arena.CompactSnapshot, now: number)
		local selfId = arena.slots[tostring(player.UserId)]
		snapRemote:FireClient(player, snap, selfId)
		seenMap[player] = arena.mapSeq
		seenRoster[player] = arena.rosterSeq
		lastSnapAt[player] = now
	end

	local function sendSnapshot(player: Player, now: number, force: boolean)
		local needStatic = force or seenMap[player] ~= arena.mapSeq or seenRoster[player] ~= arena.rosterSeq
		local snap = Arena.snapshot(arena, needStatic)
		if snap == nil then
			return
		end
		emitSnapshot(player, snap, now)
	end

	local function refuseBack(player: Player)
		refused[player] = true
		readyPending[player] = nil
		local ids = Places.read(function(attr: string): any
			return ServerScriptService:GetAttribute(attr)
		end)
		if ids.Portal ~= nil then
			local dest = ids.Portal
			local ok = pcall(function()
				TeleportService:TeleportAsync(dest, { player })
			end)
			if not ok and player.Parent ~= nil then
				player:Kick("No plays left. Please return to the portal.")
			end
		elseif player.Parent ~= nil then
			player:Kick("No plays left. Please return to the portal.")
		end
	end

	context.onAdmit(function(player: Player)
		local verdict = Wallet.arrive(player, "snake")
		if player.Parent == nil or not context.admitted(player) then
			readyPending[player] = nil
			return
		end
		if verdict == "back" and not RunService:IsStudio() then
			refuseBack(player)
			return
		end
		local ok = Arena.join(arena, tostring(player.UserId), player.DisplayName, draw)
		if not ok then
			readyPending[player] = nil
			return
		end
		joined[player] = true
		if hooks ~= nil and hooks.onJoin ~= nil then
			hooks.onJoin(player, arena, draw)
		end
		if readyPending[player] then
			readyPending[player] = nil
			sendSnapshot(player, os.clock(), true)
		end
	end)

	readyRemote.OnServerEvent:Connect(function(player: Player)
		if not context.admitted(player) or refused[player] then
			return
		end
		if not joined[player] then
			readyPending[player] = true
			return
		end
		sendSnapshot(player, os.clock(), true)
	end)

	intentRemote.OnServerEvent:Connect(function(player: Player, kind: any, value: any)
		if not context.admitted(player) or refused[player] or not joined[player] then
			return
		end
		Arena.intent(arena, tostring(player.UserId), kind, value, os.clock())
	end)

	local minGap = 1 / Arena.SNAPSHOT_RATE
	RunService.Heartbeat:Connect(function(dt: number)
		local events = Arena.step(arena, dt, draw)
		if hooks ~= nil and hooks.onStep ~= nil then
			hooks.onStep(arena, events, dt, draw)
		end
		local now = os.clock()
		local staticSnap: Arena.CompactSnapshot? = nil
		local steadySnap: Arena.CompactSnapshot? = nil
		for player in joined do
			if player.Parent ~= nil then
				local mapDirty = seenMap[player] ~= arena.mapSeq
				local rosterDirty = seenRoster[player] ~= arena.rosterSeq
				local last = lastSnapAt[player]
				if mapDirty or rosterDirty then
					if staticSnap == nil then
						staticSnap = Arena.snapshot(arena, true)
					end
					if staticSnap ~= nil then
						emitSnapshot(player, staticSnap, now)
					end
				elseif last == nil or now - last >= minGap - 1e-9 then
					if steadySnap == nil then
						steadySnap = Arena.snapshot(arena, false)
					end
					if steadySnap ~= nil then
						emitSnapshot(player, steadySnap, now)
					end
				end
			end
		end
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		if hooks ~= nil and hooks.onLeave ~= nil then
			hooks.onLeave(player)
		end
		if joined[player] then
			Arena.leave(arena, tostring(player.UserId))
		end
		joined[player] = nil
		readyPending[player] = nil
		refused[player] = nil
		seenMap[player] = nil
		seenRoster[player] = nil
		lastSnapAt[player] = nil
	end)
end

return ArenaSession
