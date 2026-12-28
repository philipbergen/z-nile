--!strict
-- Snake server entry (f0213): zero load-time side effects; boots solo Sessions once on start(context).
export type Context = {
	game: string,
	mode: string,
	cap: number,
	admitted: (player: Player) -> boolean,
	onAdmit: (fn: (player: Player) -> ()) -> (),
}

local Server = {}
local started = false

function Server.start(context: Context)
	if started then
		return
	end
	if context.mode ~= "solo" and context.mode ~= "arena" then
		error(`snake: unsupported mode "{tostring(context.mode)}"`, 2)
	end
	started = true

	local Submits = require("@self/Submits")
	local Revives = require("@self/Revives")
	local Returns = require("@self/Returns")

	if type(Submits.start) == "function" then
		Submits.start()
	end

	local entries: { [Player]: any } = {}
	local leaving: { [Player]: boolean } = {}
	local function isOver(player: Player): boolean
		local entry = entries[player]
		return entry ~= nil and entry.offer ~= nil and entry.offer.phase == "gameover"
	end

	local function flushLeaving()
		if type(Submits.step) ~= "function" then
			return
		end
		for lp in table.clone(leaving) do
			if not Submits.step(lp, {}, false) then
				leaving[lp] = nil
			end
		end
	end

	if type(Revives.start) == "function" then
		Revives.start(function(player: Player): any
			return entries[player]
		end, function(player: Player, events: { any }, isLeaving: boolean?)
			if type(Submits.step) == "function" then
				local here = not isLeaving and not leaving[player] and player.Parent ~= nil
				if not Submits.step(player, events, here) then
					leaving[player] = nil
				end
			end
		end)
	end

	if type(Returns.start) == "function" then
		Returns.start(isOver)
	end

	if context.mode == "solo" then
		local Sessions = require("@self/Sessions")
		Sessions.start(context, {
			onJoin = function(player: Player, session: any, draw: (number) -> number)
				if type(Revives.newOffer) ~= "function" then
					return
				end
				local offer = Revives.newOffer("solo")
				Revives.allow(offer)
				entries[player] = {
					offer = offer,
					apply = function(): boolean
						local w = session.world
						if w == nil then
							return false
						end
						local ok = Revives.applyWorld(w, 1, draw)
						return ok
					end,
				}
				if type(Submits.ready) == "function" then
					Submits.ready(player, player)
				end
				if type(Revives.tell) == "function" then
					Revives.tell(player)
				end
			end,
			onTick = function()
				flushLeaving()
			end,
			onStep = function(player: Player, session: any, events: { any }, dt: number)
				local entry = entries[player]
				if entry == nil then
					return
				end
				local w = session.world
				for _, ev in events do
					if ev.kind == "over" and w ~= nil and w.snakes[1] ~= nil then
						local outEvs = Revives.onOver(entry.offer, w.snakes[1].score, w.map)
						if #outEvs > 0 and type(Submits.step) == "function" then
							Submits.step(player, outEvs, not leaving[player] and player.Parent ~= nil)
						end
						if type(Revives.push) == "function" then
							Revives.push(player, entry.offer)
						end
					end
				end
				if type(Revives.tick) == "function" then
					Revives.tick(player, dt)
				end
			end,
			onLeave = function(player: Player)
				leaving[player] = true
				if type(Revives.left) == "function" then
					Revives.left(player)
				end
				if type(Submits.step) == "function" then
					if not Submits.step(player, {}, false) then
						leaving[player] = nil
					end
				end
				entries[player] = nil
			end,
		})
	elseif context.mode == "arena" then
		local ArenaSession = require("@self/ArenaSession")
		ArenaSession.start(context, {
			onJoin = function(player: Player, arena: any, draw: (number) -> number)
				if type(Revives.newOffer) ~= "function" then
					return
				end
				local uid = tostring(player.UserId)
				local offer = Revives.newOffer("arena")
				Revives.allow(offer)
				entries[player] = {
					offer = offer,
					-- Resolve slot dynamically at revive time so map-clear compaction never uses a stale index.
					apply = function(): boolean
						local w = arena.world
						local slot = arena.slots[uid]
						if w == nil or slot == nil then
							return false
						end
						local ok = Revives.applyWorld(w, slot, draw)
						return ok
					end,
				}
				if type(Submits.ready) == "function" then
					Submits.ready(player, player)
				end
				if type(Revives.tell) == "function" then
					Revives.tell(player)
				end
			end,
			onStep = function(arena: any, events: { any }, dt: number)
				flushLeaving()
				local w = arena.world
				if w ~= nil then
					for _, ev in events do
						if ev.kind == "over" then
							for player, entry in entries do
								local slot = arena.slots[tostring(player.UserId)]
								if slot == ev.id and w.snakes[slot] ~= nil then
									local outEvs = Revives.onOver(entry.offer, w.snakes[slot].score, w.map)
									if #outEvs > 0 and type(Submits.step) == "function" then
										Submits.step(
											player,
											outEvs,
											not leaving[player] and player.Parent ~= nil
										)
									end
									if type(Revives.push) == "function" then
										Revives.push(player, entry.offer)
									end
								end
							end
						end
					end
				end
				if type(Revives.tick) == "function" then
					for player in entries do
						Revives.tick(player, dt)
					end
				end
			end,
			onLeave = function(player: Player)
				leaving[player] = true
				if type(Revives.left) == "function" then
					Revives.left(player)
				end
				if type(Submits.step) == "function" then
					if not Submits.step(player, {}, false) then
						leaving[player] = nil
					end
				end
				entries[player] = nil
			end,
			isOver = isOver,
		})
	end
end

return Server
