--!strict
-- Revives (f0223): handles Asteroids revive consumption, refunds, decline-during-write, purchase
-- fallback, additive Receipts.start fan-out (c0569), close-before-receipt wait, and admission gating.
-- Zero load-time side effects; everything runs in start().
local Outcome = require("@game/ReplicatedStorage/Asteroids/Logic/Outcome")
local PaidPlay = require("@game/ReplicatedStorage/Arcade/Logic/PaidPlay")
local Receipts = require("@game/ServerStorage/Arcade/Receipts")
local Wallet = require("@game/ServerStorage/Arcade/Wallet")

export type Hooks = {
	outcome: (player: Player) -> Outcome.State?,
	applyRevive: (player: Player) -> boolean,
	onRevived: ((player: Player) -> ())?,
	admitted: ((player: Player) -> boolean)?,
}
export type Controller = {
	allowOffer: (player: Player) -> (),
	tell: (player: Player) -> (),
	tellMode: (player: Player) -> (),
	leaving: (player: Player) -> (),
}

type Flight = { held: boolean, declined: boolean }

local TITLE = Outcome.TITLE

local Revives = {}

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

function Revives.start(hooks: Hooks): Controller
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local remotes = ReplicatedStorage:WaitForChild("Asteroids"):WaitForChild("Remotes") :: Folder
	local reviveRemote = ensureRemote(remotes, "Revive")
	local payStatusRemote = ensureRemote(remotes, "PayStatus")

	local flying: { [Player]: Flight } = {}

	local function isAdmitted(player: Player): boolean
		return hooks.admitted == nil or hooks.admitted(player)
	end

	local function present(player: Player): boolean
		return player.Parent ~= nil
	end

	local function tellMode(player: Player)
		if not isAdmitted(player) or not present(player) then
			return
		end
		payStatusRemote:FireClient(player, Wallet.mode(TITLE), nil)
	end

	local function tell(player: Player)
		if not isAdmitted(player) or not present(player) then
			return
		end
		local record = Wallet.read(player, TITLE)
		if record ~= nil and present(player) and isAdmitted(player) then
			payStatusRemote:FireClient(player, Wallet.mode(TITLE), PaidPlay.status(record, os.time()))
		end
	end

	local function useOne(player: Player): "none" | "busy" | "used" | "empty" | "unknown"
		local o = hooks.outcome(player)
		if o == nil or not Outcome.offering(o) then
			return "none"
		end
		if flying[player] ~= nil then
			return "busy"
		end
		local heldHere = not Outcome.holding(o)
		local flight: Flight = { held = heldHere, declined = false }
		flying[player] = flight
		if heldHere then
			Outcome.hold(o, true)
		end
		local used = Wallet.useRevive(player, TITLE)
		flying[player] = nil
		if used == true then
			local here = present(player) and isAdmitted(player)
			if here and not flight.declined and Outcome.offering(o) and hooks.applyRevive(player) then
				Outcome.revive(o)
				if hooks.onRevived ~= nil then
					hooks.onRevived(player)
				end
				tell(player)
				return "used"
			end
			Wallet.refund(player, TITLE, "revive")
			if flight.held and Outcome.offering(o) then
				Outcome.hold(o, false)
			end
			if flight.declined and Outcome.offering(o) then
				Outcome.decline(o)
			end
			tell(player)
			return "none"
		end
		if flight.held and Outcome.offering(o) then
			Outcome.hold(o, false)
		end
		if flight.declined then
			if Outcome.offering(o) then
				Outcome.decline(o)
			end
			return "none"
		end
		if used == false then
			return "empty"
		end
		return "unknown"
	end

	local function askFor(player: Player)
		if not isAdmitted(player) then
			return
		end
		local o = hooks.outcome(player)
		if o == nil or not Outcome.offering(o) or Outcome.holding(o) then
			return
		end
		local res = useOne(player)
		if res == "empty" or res == "unknown" then
			if Outcome.offering(o) and present(player) and isAdmitted(player) then
				if Receipts.ask(player, TITLE, "revive") then
					Outcome.hold(o, true)
				end
				if res == "empty" then
					tell(player)
				end
			end
		end
	end

	local function handleDecline(player: Player)
		if not isAdmitted(player) then
			return
		end
		local o = hooks.outcome(player)
		if o == nil or not Outcome.offering(o) then
			return
		end
		local flight = flying[player]
		if flight ~= nil then
			flight.declined = true
			return
		end
		Outcome.decline(o)
	end

	reviveRemote.OnServerEvent:Connect(function(player: Player, action: any)
		if not isAdmitted(player) then
			return
		end
		if action == "ask" then
			askFor(player)
		elseif action == "decline" then
			handleDecline(player)
		end
	end)

	local function onGranted(player: Player, name: string, kind: PaidPlay.Kind)
		if name ~= TITLE or kind ~= "revive" or not isAdmitted(player) then
			return
		end
		tell(player)
		local o = hooks.outcome(player)
		if o == nil or not Outcome.offering(o) then
			return
		end
		local res = useOne(player)
		local mode = Wallet.mode(TITLE)
		if mode == "test" then
			if res == "none" or res == "empty" or res == "unknown" then
				if Outcome.offering(o) then
					Outcome.hold(o, false)
				end
			end
		elseif mode == "live" then
			if res == "empty" then
				tell(player)
			elseif res == "unknown" then
				task.delay(Wallet.USE_SECONDS, function()
					if present(player) and isAdmitted(player) then
						local cur = hooks.outcome(player)
						if cur ~= nil and Outcome.offering(cur) then
							local retryRes = useOne(player)
							if retryRes == "empty" then
								tell(player)
							end
						end
					end
				end)
			end
		end
	end

	local function onClosed(player: Player, name: string, kind: PaidPlay.Kind, bought: boolean)
		if name ~= TITLE or kind ~= "revive" or not isAdmitted(player) then
			return
		end
		local o = hooks.outcome(player)
		if o == nil or not Outcome.offering(o) then
			return
		end
		if bought then
			Outcome.awaitReceipt(o)
		else
			Outcome.hold(o, false)
		end
	end

	Receipts.start({
		granted = onGranted,
		closed = onClosed,
	})

	return {
		allowOffer = function(player: Player)
			local o = hooks.outcome(player)
			if o ~= nil then
				Outcome.allowOffer(o, Outcome.OFFER_TICKS)
			end
		end,
		tell = tell,
		tellMode = tellMode,
		leaving = function(player: Player)
			flying[player] = nil
		end,
	}
end

return Revives
