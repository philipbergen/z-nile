--!strict
-- Revives (f0219): arrival wallet check, revive flight state machine, Receipts fan-out,
-- leave ordering (submit -> retire -> release), and single-owner ReviveState sync.
-- Zero load-time side effects.
local PaidPlay = require("@game/ReplicatedStorage/Arcade/Logic/PaidPlay")
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Prices = require("@game/ReplicatedStorage/Arcade/Prices")
local Receipts = require("@game/ServerStorage/Arcade/Receipts")
local RunEnd = require("@game/ReplicatedStorage/Invaders/Logic/RunEnd")
local Wallet = require("@game/ServerStorage/Arcade/Wallet")

export type Hooks = {
	state: (player: Player) -> RunEnd.State?,
	admitted: (player: Player) -> boolean,
	revive: (player: Player) -> boolean,
	retire: (player: Player) -> (),
	submit: (player: Player, events: { RunEnd.Event }) -> (),
	release: (player: Player) -> (),
}

type Flight = { held: boolean, declined: boolean }

local Revives = {}
Revives.TITLE = "invaders"
Revives.BACK_SECONDS = 10
Revives.BACK_MESSAGE = "Start a game from the portal."

local activeHooks: Hooks? = nil
local stateRemote: RemoteEvent? = nil
local lastKey: { [Player]: string } = {}
local charged: { [Player]: boolean } = {}
local sentBack: { [Player]: boolean } = {}
local flying: { [Player]: Flight } = {}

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

local function viewKey(v: RunEnd.View): string
	return table.concat({
		v.phase,
		tostring(v.reason),
		tostring(v.score),
		tostring(v.wave),
		tostring(v.revives),
		tostring(v.secondsLeft),
		tostring(v.held),
		tostring(v.waitingReceipt),
		v.price,
		tostring(v.canReturn),
	}, "|")
end

function Revives.sync(player: Player)
	local hooks = activeHooks
	local remote = stateRemote
	if hooks == nil or remote == nil then
		return
	end
	if player.Parent == nil or not hooks.admitted(player) then
		return
	end
	local s = hooks.state(player)
	if s == nil then
		return
	end
	local v = RunEnd.view(s, Prices.revive)
	local key = viewKey(v)
	if lastKey[player] == key then
		return
	end
	lastKey[player] = key
	remote:FireClient(player, v)
end

function Revives.start(hooks: Hooks, remotes: Folder?): (Player) -> ()
	activeHooks = hooks

	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local RunService = game:GetService("RunService")
	local ServerScriptService = game:GetService("ServerScriptService")
	local TeleportService = game:GetService("TeleportService")

	local folder = remotes or ensureFolder(ensureFolder(ReplicatedStorage, "Invaders"), "Remotes")
	local reviveRemote = ensureRemote(folder, "Revive")
	local revStateRemote = ensureRemote(folder, "ReviveState")
	local payStatusRemote = ensureRemote(folder, "PayStatus")
	stateRemote = revStateRemote

	local function inStudio(): boolean
		local ok, isSt = pcall(function(): boolean
			return (RunService :: any):IsStudio()
		end)
		return ok and isSt == true
	end

	local function dispatchEnd(player: Player, events: { RunEnd.Event })
		if #events > 0 then
			hooks.submit(player, events)
			for _, ev in events do
				if ev.kind == "Retire" then
					hooks.retire(player)
					break
				end
			end
		end
		hooks.release(player)
	end

	local function tellMode(player: Player)
		if player.Parent == nil or not hooks.admitted(player) then
			return
		end
		payStatusRemote:FireClient(player, Wallet.mode(Revives.TITLE), nil)
	end

	local function tell(player: Player): boolean
		if player.Parent == nil or not hooks.admitted(player) then
			return false
		end
		local record = Wallet.read(player, Revives.TITLE)
		if record == nil then
			return false
		end
		payStatusRemote:FireClient(player, Wallet.mode(Revives.TITLE), PaidPlay.status(record, os.time()))
		return true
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
			player:Kick(Revives.BACK_MESSAGE)
			return
		end
		local ok = pcall(function()
			TeleportService:TeleportAsync(portalId, { player })
		end)
		if not ok then
			player:Kick(Revives.BACK_MESSAGE)
			return
		end
		task.delay(Revives.BACK_SECONDS, function()
			if player.Parent ~= nil then
				player:Kick(Revives.BACK_MESSAGE)
			end
		end)
	end

	local function useOne(player: Player): string
		if flying[player] ~= nil then
			return "busy"
		end
		if player.Parent == nil or not hooks.admitted(player) then
			return "none"
		end
		local s = hooks.state(player)
		if s == nil or s.phase ~= "offer" or s.waitingArrival then
			return "none"
		end
		local flight: Flight = { held = not s.held, declined = false }
		flying[player] = flight
		if flight.held then
			RunEnd.hold(s, true)
			Revives.sync(player)
		end
		local used = Wallet.useRevive(player, Revives.TITLE)
		flying[player] = nil
		local here = (player.Parent :: Instance?) ~= nil and hooks.admitted(player)
		local stillOffering = here
			and hooks.state(player) == s
			and s.phase == "offer"
			and not s.waitingArrival
		if used == true then
			if stillOffering and not flight.declined and hooks.revive(player) then
				RunEnd.revive(s)
				tell(player)
				Revives.sync(player)
				return "continued"
			end
			Wallet.refund(player, Revives.TITLE, "revive")
			if here then
				if flight.held then
					RunEnd.hold(s, false)
				end
				if flight.declined then
					RunEnd.decline(s)
				end
				tell(player)
				Revives.sync(player)
			end
			return "refunded"
		end
		if here then
			if flight.held then
				RunEnd.hold(s, false)
			end
			if flight.declined then
				RunEnd.decline(s)
			end
			Revives.sync(player)
		end
		if flight.declined then
			return "declined"
		end
		if not stillOffering then
			return "none"
		end
		if used == false then
			return "empty"
		end
		return "unknown"
	end

	local function arrive(player: Player)
		if charged[player] then
			return
		end
		charged[player] = true
		task.spawn(function()
			local verdict, start = Wallet.arrive(player, Revives.TITLE)
			if player.Parent == nil then
				return
			end
			local s = hooks.state(player)
			if s == nil then
				return
			end
			if verdict == "back" and not inStudio() then
				dispatchEnd(player, RunEnd.refuse(s))
				sendBack(player)
				return
			end
			local _, events = RunEnd.allowOffer(s, RunEnd.OFFER_TICKS)
			if #events > 0 then
				local hasEnd = false
				for _, ev in events do
					if ev.kind == "Submit" or ev.kind == "Retire" then
						hasEnd = true
						break
					end
				end
				if hasEnd then
					dispatchEnd(player, events)
				end
			end
			if start == nil or not tell(player) then
				tellMode(player)
			end
			Revives.sync(player)
		end)
	end

	reviveRemote.OnServerEvent:Connect(function(player: Player, action: any)
		if not hooks.admitted(player) then
			return
		end
		local s = hooks.state(player)
		if s == nil or s.phase ~= "offer" or s.waitingArrival then
			return
		end
		if action == "decline" then
			local flight = flying[player]
			if flight ~= nil then
				flight.declined = true
				return
			end
			if RunEnd.decline(s) then
				Revives.sync(player)
			end
			return
		end
		if action == "ask" then
			if s.held then
				return
			end
			local outcome = useOne(player)
			if outcome == "empty" or outcome == "unknown" then
				if Receipts.ask(player, Revives.TITLE, "revive") then
					RunEnd.hold(s, true)
					Revives.sync(player)
				end
			end
		end
	end)

	Receipts.start({
		granted = function(player: any, name: string, kind: PaidPlay.Kind)
			if not hooks.admitted(player) or name ~= Revives.TITLE or kind ~= "revive" then
				return
			end
			tell(player)
			local outcome = useOne(player)
			local s = hooks.state(player)
			if s == nil then
				return
			end
			if Wallet.mode(Revives.TITLE) == "test" then
				if outcome == "none" or outcome == "empty" or outcome == "unknown" then
					RunEnd.hold(s, false)
					Revives.sync(player)
				end
			elseif outcome == "unknown" then
				task.delay(Wallet.USE_SECONDS, function()
					if player.Parent ~= nil and hooks.admitted(player) then
						useOne(player)
					end
				end)
			end
		end,
		closed = function(player: any, name: string, kind: PaidPlay.Kind, bought: boolean)
			if not hooks.admitted(player) or name ~= Revives.TITLE or kind ~= "revive" then
				return
			end
			local s = hooks.state(player)
			if s == nil then
				return
			end
			if bought then
				RunEnd.awaitReceipt(s)
			else
				RunEnd.hold(s, false)
			end
			Revives.sync(player)
		end,
	})

	TeleportService.TeleportInitFailed:Connect(function(player: Player)
		if sentBack[player] and player.Parent ~= nil then
			player:Kick(Revives.BACK_MESSAGE)
		end
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		charged[player] = nil
		sentBack[player] = nil
		lastKey[player] = nil
		local s = hooks.state(player)
		if s == nil then
			return
		end
		dispatchEnd(player, RunEnd.leave(s))
	end)

	return arrive
end

return Revives
