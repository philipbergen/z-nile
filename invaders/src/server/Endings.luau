--!strict
-- Endings (f0219): coordinator uniting RunEnd, Submits, Ranks, Returns, and Revives for solo and pair runs.
-- Zero load-time side effects; sibling requires use "./<Name>" for compatibility with wiring.spec.luau.
local Ranks = require("./Ranks")
local Returns = require("./Returns")
local Revives = require("./Revives")
local RunEnd = require("@game/ReplicatedStorage/Invaders/Logic/RunEnd")
local Submits = require("./Submits")

export type Config = {
	mode: RunEnd.Mode,
	admitted: (player: Player) -> boolean,
	onAdmit: (fn: (player: Player) -> ()) -> (),
	revive: (player: Player) -> boolean,
	retire: (player: Player) -> (),
	remotes: Folder?,
}

local Endings = {}
local started = false
local activeCfg: Config? = nil
local states: { [Player]: RunEnd.State } = {}

local function dispatchEvents(player: Player, events: { RunEnd.Event })
	local cfg = activeCfg
	if cfg == nil or #events == 0 then
		return
	end
	local hasSubmit = false
	local hasRetire = false
	for _, ev in events do
		if ev.kind == "Submit" then
			hasSubmit = true
		elseif ev.kind == "Retire" then
			hasRetire = true
		end
	end
	if hasSubmit then
		Submits.dispatch(player, events)
	end
	if hasRetire then
		cfg.retire(player)
	end
end

function Endings.stateOf(player: Player): RunEnd.State?
	return states[player]
end

function Endings.canReturn(player: Player): boolean
	local s = states[player]
	return s ~= nil and RunEnd.canReturn(s)
end

function Endings.enterGameOver(player: Player, snap: RunEnd.Snapshot): boolean
	local s = states[player]
	if s == nil then
		return false
	end
	local ok, events = RunEnd.enterGameOver(s, snap)
	if ok then
		dispatchEvents(player, events)
		Revives.sync(player)
	end
	return ok
end

function Endings.step(player: Player)
	local s = states[player]
	if s == nil then
		return
	end
	local events = RunEnd.step(s)
	if #events > 0 then
		dispatchEvents(player, events)
	end
	Revives.sync(player)
end

function Endings.start(cfg: Config): boolean
	if started then
		return false
	end
	started = true
	activeCfg = cfg

	Submits.start()
	Ranks.start(cfg.remotes)
	Returns.start(Endings.canReturn, cfg.admitted, cfg.onAdmit, cfg.remotes)

	local arrive = Revives.start({
		state = function(player: Player): RunEnd.State?
			return states[player]
		end,
		admitted = cfg.admitted,
		revive = cfg.revive,
		retire = cfg.retire,
		submit = function(player: Player, events: { RunEnd.Event })
			Submits.dispatch(player, events)
		end,
		release = function(player: Player)
			Submits.release(player)
			local s = states[player]
			if s ~= nil and s.left then
				states[player] = nil
			end
		end,
	}, cfg.remotes)

	cfg.onAdmit(function(player: Player)
		if states[player] == nil then
			states[player] = RunEnd.new(cfg.mode)
		end
		Submits.ready(player)
		arrive(player)
	end)

	return true
end

return Endings
