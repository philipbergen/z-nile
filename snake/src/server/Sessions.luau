--!strict
-- Solo server session adapter (f0213): runs one independent SnakeSession per admitted player.
local Places = require("@game/ReplicatedStorage/Arcade/Places")
local Remotes = require("@game/ReplicatedStorage/Snake/RemoteNames")
local Rng = require("@game/ReplicatedStorage/Arcade/Logic/Rng")
local SnakeSession = require("@game/ReplicatedStorage/Snake/Logic/SnakeSession")
local Wallet = require("@game/ServerStorage/Arcade/Wallet")

export type Context = {
	game: string,
	mode: string,
	cap: number,
	admitted: (player: Player) -> boolean,
	onAdmit: (fn: (player: Player) -> ()) -> (),
}

type Entry = {
	session: SnakeSession.Session,
	draw: (number) -> number,
}

export type Hooks = {
	onJoin: ((player: Player, session: SnakeSession.Session, draw: (number) -> number) -> ())?,
	onStep: ((player: Player, session: SnakeSession.Session, events: { any }, dt: number) -> ())?,
	onTick: ((dt: number) -> ())?,
	onLeave: ((player: Player) -> ())?,
}

local Sessions = {}
local started = false

function Sessions.start(context: Context, hooks: Hooks?)
	if started then
		return
	end
	started = true

	local Players = game:GetService("Players")
	local RunService = game:GetService("RunService")
	local ServerScriptService = game:GetService("ServerScriptService")
	local TeleportService = game:GetService("TeleportService")

	local readyRemote = Remotes.get("Ready")
	local intentRemote = Remotes.get("Intent")
	local snapRemote = Remotes.get("Snapshot")

	local sessions: { [Player]: Entry } = {}
	local readyPending: { [Player]: boolean } = {}
	local refused: { [Player]: boolean } = {}
	local counter = 0

	local function sendForced(player: Player, entry: Entry)
		local snap = SnakeSession.takeSnapshot(entry.session, os.clock(), true)
		if snap ~= nil then
			snapRemote:FireClient(player, snap)
		end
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
			if ok then
				-- Guard optional task.delay so acceptance/adapters.spec.luau's task.spawn-only stub still passes.
				local delayFn = (task :: any).delay
				if type(delayFn) == "function" then
					delayFn(10, function()
						if refused[player] and player.Parent ~= nil then
							player:Kick("No plays left. Please return to the portal.")
						end
					end)
				end
			elseif player.Parent ~= nil then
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
		counter += 1
		local draw = Rng.draw(Rng.new(os.time() + player.UserId * 31 + counter))
		local session = SnakeSession.new(player.DisplayName, draw)
		local entry: Entry = { session = session, draw = draw }
		sessions[player] = entry
		if hooks ~= nil and hooks.onJoin ~= nil then
			hooks.onJoin(player, session, draw)
		end
		if readyPending[player] then
			readyPending[player] = nil
			sendForced(player, entry)
		end
	end)

	readyRemote.OnServerEvent:Connect(function(player: Player)
		if not context.admitted(player) or refused[player] then
			return
		end
		local entry = sessions[player]
		if entry == nil then
			readyPending[player] = true
			return
		end
		sendForced(player, entry)
	end)

	intentRemote.OnServerEvent:Connect(function(player: Player, kind: any, value: any)
		if not context.admitted(player) or refused[player] then
			return
		end
		local entry = sessions[player]
		if entry == nil then
			return
		end
		SnakeSession.intent(entry.session, kind, value, os.clock())
	end)

	RunService.Heartbeat:Connect(function(dt: number)
		if hooks ~= nil and hooks.onTick ~= nil then
			hooks.onTick(dt)
		end
		local now = os.clock()
		for player, entry in sessions do
			if player.Parent ~= nil then
				local events = SnakeSession.step(entry.session, dt, entry.draw)
				if hooks ~= nil and hooks.onStep ~= nil then
					hooks.onStep(player, entry.session, events, dt)
				end
				local snap = SnakeSession.takeSnapshot(entry.session, now, false)
				if snap ~= nil then
					snapRemote:FireClient(player, snap)
				end
			end
		end
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		if hooks ~= nil and hooks.onLeave ~= nil then
			hooks.onLeave(player)
		end
		sessions[player] = nil
		readyPending[player] = nil
		refused[player] = nil
	end)
end

return Sessions
