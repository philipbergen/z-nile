--!strict
-- Submits (f0219): thin server adapter opening Invaders hiscore boards and holding BindToClose
-- until active runs and in-flight board writes settle. Zero load-time side effects.
local Boards = require("@game/ServerStorage/Arcade/Boards")
local HiscoreGames = require("@game/ReplicatedStorage/Arcade/HiscoreGames")
local Hiscores = require("@game/ReplicatedStorage/Arcade/Logic/Hiscores")
local RunEnd = require("@game/ReplicatedStorage/Invaders/Logic/RunEnd")

type Entry = { userId: string, name: string }

local Submits = {}
local started = false
local boards: Boards.Game? = nil
local held: { [Player]: Entry } = {}
local heldCount = 0

function Submits.start(): boolean
	if started then
		return false
	end
	started = true
	boards = Boards.open(HiscoreGames.invaders.prefix)
	game:BindToClose(Submits.close)
	return true
end

function Submits.ready(player: Player)
	if held[player] ~= nil then
		return
	end
	local rawName = if type(player.DisplayName) == "string" and player.DisplayName ~= ""
		then player.DisplayName
		else player.Name
	held[player] = {
		userId = tostring(player.UserId),
		name = Hiscores.cleanName(rawName),
	}
	heldCount += 1
end

function Submits.release(player: Player)
	if held[player] == nil then
		return
	end
	held[player] = nil
	heldCount = math.max(0, heldCount - 1)
end

function Submits.dispatch(player: Player, events: { RunEnd.Event })
	local handle = boards
	local entry = held[player]
	for _, ev in events do
		if ev.kind == "Submit" and handle ~= nil and entry ~= nil then
			-- Exact arcade Boards.submit order: (userId, name, score, wave, revives, run).
			handle.submit(entry.userId, entry.name, ev.score or 0, ev.wave or 1, ev.revives or 0, ev.run or 1)
		end
	end
	Submits.release(player)
end

function Submits.pending(): number
	return heldCount
end

function Submits.close()
	local waited = 0
	local handle = boards
	while Hiscores.holdClose(heldCount, if handle ~= nil then handle.pending() else 0, waited) do
		waited += task.wait(0.25)
	end
end

return Submits
