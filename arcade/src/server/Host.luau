--!strict
-- Host (f0550): server-only adapter for the shared game place. Reads the server-only record keyed by
-- game.PrivateServerId from ArcadeServers (never join data), sets ReplicatedStorage's ArcadeGame attribute, starts
-- that game once, admits waiting and later arrivals up to the cap with ArcadeAdmitted, and sends refused players back
-- to the portal (or kicks them after REFUSE_SECONDS, or immediately with no portal id).
local GameTable = require("@game/ReplicatedStorage/Arcade/GameTable")
local Hosted = require("@game/ReplicatedStorage/Arcade/Hosted")
local Logic = require("@game/ReplicatedStorage/Arcade/Logic/Host")
local Places = require("@game/ReplicatedStorage/Arcade/Places")

local MemoryStoreService = game:GetService("MemoryStoreService")
local Players = game:GetService("Players")
local ReplicatedStorage = game:GetService("ReplicatedStorage")
local RunService = game:GetService("RunService")
local ServerScriptService = game:GetService("ServerScriptService")
local TeleportService = game:GetService("TeleportService")

export type Context = {
	game: string,
	mode: string,
	cap: number,
	admitted: (player: Player) -> boolean,
	onAdmit: (fn: (player: Player) -> ()) -> (),
}
export type Entry = { start: (context: Context) -> () }

local Host = {}

local started = false

function Host.start(games: { [string]: () -> Entry })
	if started then
		return
	end
	started = true

	local ids = Places.read(function(attribute: string): any
		return ServerScriptService:GetAttribute(attribute)
	end)
	local portalId = ids.Portal

	local lineup = Logic.lineup(GameTable.LIST :: any, games)
	local state = Logic.new(os.clock())
	local byId: { [string]: Player } = {}
	local admittedMap: { [Player]: boolean } = {}
	local admittedOrder: { Player } = {}
	local listeners: { (Player) -> () } = {}
	local inFlight = false
	local map: any = nil
	local shouldRead = false

	local function idOf(player: Player): string
		return tostring(player.UserId)
	end

	local function here(player: any): boolean
		return player ~= nil and player.Parent ~= nil
	end

	local function admit(player: Player)
		if not here(player) or admittedMap[player] then
			return
		end
		admittedMap[player] = true
		table.insert(admittedOrder, player)
		player:SetAttribute(Logic.ADMITTED, true)
		for _, fn in table.clone(listeners) do
			task.spawn(fn, player)
		end
	end

	local function refuse(player: Player, reason: Logic.Reason)
		if not here(player) then
			return
		end
		player:SetAttribute(Logic.REFUSED, reason)
		local kickText = Hosted.KICK[reason] or Hosted.KICK.unknown
		if portalId == nil then
			player:Kick(kickText)
			return
		end
		local dest = portalId :: number
		task.spawn(function()
			local ok = pcall(function()
				TeleportService:TeleportAsync(dest, { player })
			end)
			if not ok then
				task.delay(1, function()
					if here(player) then
						pcall(function()
							TeleportService:TeleportAsync(dest, { player })
						end)
					end
				end)
			end
		end)
		task.delay(Logic.REFUSE_SECONDS, function()
			if here(player) then
				player:Kick(kickText)
			end
		end)
	end

	local function apply(verdicts: { Logic.Verdict })
		for _, v in verdicts do
			local player = byId[v.id]
			if here(player) then
				if v.answer == "admit" then
					admit(player)
				else
					refuse(player, v.answer)
				end
			end
		end
	end

	local function launch(record: Logic.Record)
		ReplicatedStorage:SetAttribute(Logic.ATTRIBUTE, record.title)
		local context: Context = {
			game = record.title,
			mode = record.mode,
			cap = record.cap,
			admitted = function(player: Player): boolean
				return admittedMap[player] == true and here(player)
			end,
			onAdmit = function(fn: (player: Player) -> ())
				table.insert(listeners, fn)
				for _, p in table.clone(admittedOrder) do
					if admittedMap[p] and here(p) then
						task.spawn(fn, p)
					end
				end
			end,
		}
		task.spawn(function()
			local ok, err = pcall(function()
				local loader = games[record.title]
				local entry = loader()
				entry.start(context)
			end)
			if not ok then
				warn(`Host: failed to start {record.title}: {tostring(err)}`)
			end
			apply(Logic.started(state, ok, os.clock()))
		end)
	end

	local function handleRead(raw: any)
		local before = Logic.phase(state)
		apply(Logic.read(state, raw, lineup, os.clock()))
		if before == "reading" and Logic.phase(state) == "starting" and state.record ~= nil then
			launch(state.record)
		end
	end

	local function readOnce()
		if inFlight or not Logic.due(state, os.clock()) then
			return
		end
		inFlight = true
		task.spawn(function()
			local ok, raw = pcall(function()
				if map == nil then
					map = MemoryStoreService:GetHashMap(Logic.MAP)
				end
				return map:GetAsync(game.PrivateServerId)
			end)
			inFlight = false
			handleRead(if ok then raw else nil)
		end)
	end

	local function arrive(player: Player)
		local id = idOf(player)
		byId[id] = player
		local answer = Logic.arrive(state, id)
		if answer == "admit" then
			admit(player)
		elseif answer == "full" or answer == "unknown" then
			refuse(player, answer)
		end
	end

	local function leave(player: Player)
		local id = idOf(player)
		if byId[id] == player then
			byId[id] = nil
		end
		admittedMap[player] = nil
		local idx = table.find(admittedOrder, player)
		if idx ~= nil then
			table.remove(admittedOrder, idx)
		end
		Logic.leave(state, id)
	end

	for _, player in Players:GetPlayers() do
		arrive(player)
	end
	Players.PlayerAdded:Connect(arrive)
	Players.PlayerRemoving:Connect(leave)
	RunService.Heartbeat:Connect(function()
		apply(Logic.tick(state, os.clock()))
		if shouldRead and not inFlight and Logic.due(state, os.clock()) then
			readOnce()
		end
	end)

	if game.PrivateServerOwnerId ~= 0 then
		handleRead(false)
	elseif game.PrivateServerId == "" then
		if RunService:IsStudio() then
			local studioGame = ServerScriptService:GetAttribute("StudioGame")
			local cap = GameTable.cap(studioGame, "solo")
			if type(studioGame) == "string" and cap ~= nil then
				handleRead(Logic.record(studioGame, "solo", cap))
			else
				handleRead(false)
			end
		else
			handleRead(false)
		end
	else
		shouldRead = true
		readOnce()
	end
end

return Host
