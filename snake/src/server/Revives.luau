--!strict
-- Thin server adapter for Snake revive offers, wallet deductions/refunds, and receipts (f0215).
-- Zero load-time side effects; owns Receipts.start handlers; shared by solo and arena sessions.
local Receipts = require("@game/ServerStorage/Arcade/Receipts")
local Wallet = require("@game/ServerStorage/Arcade/Wallet")
local World = require("@game/ReplicatedStorage/Snake/Logic/World")
local _PaidPlay = require("@game/ReplicatedStorage/Arcade/Logic/PaidPlay")

export type Entry = {
	offer: World.Offer,
	apply: () -> boolean,
}

export type Lookup = (player: Player) -> Entry?
export type OnEvents = (player: Player, events: { World.OfferEvent }, isLeaving: boolean?) -> ()

local Revives = {}
Revives.TITLE = "snake"

local started = false
local lookupFn: Lookup? = nil
local onEventsFn: OnEvents? = nil
local payRemote: RemoteEvent? = nil
local offerRemote: RemoteEvent? = nil

function Revives.push(player: Player, offer: World.Offer)
	if offerRemote ~= nil and player.Parent ~= nil then
		offerRemote:FireClient(player, {
			phase = offer.phase,
			timer = offer.timer,
			score = offer.score,
			map = offer.map,
			revives = offer.revives,
		})
	end
end

function Revives.tell(player: Player)
	if payRemote == nil or player.Parent == nil then
		return
	end
	local mode = Wallet.mode(Revives.TITLE)
	local rec = Wallet.read(player, Revives.TITLE)
	local held = if rec ~= nil and type(rec.revives) == "number" then rec.revives else 0
	payRemote:FireClient(player, mode, { revives = held })
end

function Revives.tellMode(player: Player)
	Revives.tell(player)
end

local function emit(player: Player, events: { World.OfferEvent }, isLeaving: boolean?)
	if #events > 0 and onEventsFn ~= nil then
		onEventsFn(player, events, isLeaving)
	end
end

local function applyUsedRevive(player: Player, entry: Entry)
	if player.Parent == nil or entry.offer.phase ~= "offer" then
		Wallet.refund(player, Revives.TITLE, "revive")
		Revives.tell(player)
		return
	end
	local ok = entry.apply()
	if not ok then
		World.Offer.hold(entry.offer, false)
		Wallet.refund(player, Revives.TITLE, "revive")
		Revives.tell(player)
		Revives.push(player, entry.offer)
		return
	end
	if not World.Offer.revive(entry.offer) then
		World.Offer.hold(entry.offer, false)
		Wallet.refund(player, Revives.TITLE, "revive")
		Revives.tell(player)
		Revives.push(player, entry.offer)
		return
	end
	Revives.tell(player)
	Revives.push(player, entry.offer)
end

local function handleAsk(player: Player)
	if lookupFn == nil then
		return
	end
	local entry = lookupFn(player)
	if entry == nil or entry.offer.phase ~= "offer" or entry.offer.holding then
		return
	end
	World.Offer.hold(entry.offer, true)
	local used = Wallet.useRevive(player, Revives.TITLE)
	if used == true then
		applyUsedRevive(player, entry)
		return
	end
	if player.Parent == nil or entry.offer.phase ~= "offer" then
		World.Offer.hold(entry.offer, false)
		return
	end
	Revives.push(player, entry.offer)
	local prompted = Receipts.ask(player, Revives.TITLE, "revive")
	if not prompted then
		World.Offer.hold(entry.offer, false)
		Revives.push(player, entry.offer)
	end
end

local function handleDecline(player: Player)
	if lookupFn == nil then
		return
	end
	local entry = lookupFn(player)
	if entry == nil or entry.offer.phase ~= "offer" then
		return
	end
	local evs = World.Offer.decline(entry.offer)
	emit(player, evs)
	Revives.push(player, entry.offer)
end

local function tryGrant(player: Player, isRetry: boolean)
	if lookupFn == nil then
		return
	end
	local entry = lookupFn(player)
	if entry == nil or entry.offer.phase ~= "offer" then
		return
	end
	local used = Wallet.useRevive(player, Revives.TITLE)
	if used == true then
		applyUsedRevive(player, entry)
		return
	end
	if used == nil and not isRetry then
		local delayFn = (task :: any).delay
		if type(delayFn) == "function" then
			delayFn(Wallet.USE_SECONDS, function()
				tryGrant(player, true)
			end)
		end
		return
	end
	World.Offer.hold(entry.offer, false)
	Revives.tell(player)
	Revives.push(player, entry.offer)
end

local function ensureRemote(folder: Instance, name: string): RemoteEvent
	local found = folder:FindFirstChild(name)
	if found ~= nil then
		return found :: RemoteEvent
	end
	if (Instance :: any) ~= nil then
		local r = Instance.new("RemoteEvent")
		r.Name = name
		r.Parent = folder
		return r
	end
	return folder:WaitForChild(name) :: RemoteEvent
end

function Revives.start(lookup: Lookup, onEvents: OnEvents)
	lookupFn = lookup
	onEventsFn = onEvents
	if started then
		return
	end
	started = true

	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	local remotes = ReplicatedStorage:WaitForChild("Snake"):WaitForChild("Remotes")
	local cont = ensureRemote(remotes, "Continue")
	payRemote = ensureRemote(remotes, "PayStatus")
	offerRemote = ensureRemote(remotes, "OfferState")

	Receipts.start({
		granted = function(player: Player, title: string, kind: "play" | "revive")
			if title ~= Revives.TITLE or kind ~= "revive" then
				return
			end
			tryGrant(player, false)
		end,
		closed = function(player: Player, title: string, kind: "play" | "revive", bought: boolean)
			if title ~= Revives.TITLE or kind ~= "revive" or lookupFn == nil then
				return
			end
			local entry = lookupFn(player)
			if entry == nil or entry.offer.phase ~= "offer" then
				return
			end
			if bought then
				World.Offer.awaitReceipt(entry.offer)
			else
				World.Offer.hold(entry.offer, false)
			end
			Revives.push(player, entry.offer)
		end,
	})

	cont.OnServerEvent:Connect(function(player: Player, kind: any)
		if not World.Offer.validatePayload(kind) then
			return
		end
		if kind == "ask" then
			handleAsk(player)
		elseif kind == "decline" then
			handleDecline(player)
		end
	end)

	Players.PlayerRemoving:Connect(function(player: Player)
		Revives.left(player)
	end)
end

function Revives.tick(player: Player, dt: number): { World.OfferEvent }
	if lookupFn == nil then
		return {}
	end
	local entry = lookupFn(player)
	if entry == nil then
		return {}
	end
	local wasPhase = entry.offer.phase
	local wasTimer = math.ceil(entry.offer.timer)
	local evs = World.Offer.tick(entry.offer, dt)
	if #evs > 0 then
		emit(player, evs)
	end
	if entry.offer.phase ~= wasPhase or math.ceil(entry.offer.timer) ~= wasTimer then
		Revives.push(player, entry.offer)
	end
	return evs
end

function Revives.left(player: Player): { World.OfferEvent }
	if lookupFn == nil then
		return {}
	end
	local entry = lookupFn(player)
	if entry == nil then
		return {}
	end
	local evs = World.Offer.left(entry.offer)
	if #evs > 0 then
		emit(player, evs, true)
	end
	Revives.push(player, entry.offer)
	return evs
end

function Revives.newOffer(mode: World.OfferMode): World.Offer
	return World.Offer.new(mode)
end

function Revives.allow(offer: World.Offer)
	World.Offer.allow(offer)
end

function Revives.onOver(offer: World.Offer, score: number, map: number): { World.OfferEvent }
	return World.Offer.onOver(offer, score, map)
end

function Revives.applyWorld(w: World.World, id: number, draw: World.Draw): (boolean, { World.Event })
	return World.revive(w, id, draw)
end

return Revives
