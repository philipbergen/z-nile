--!strict
-- Server adapter: turns a session's game over into one hiscore submit on the arcade library's Boards.
-- Sessions hands it every step's events; Hiscores.onStep decides what counts, and boards.submit (which returns at
-- once) writes it. The only dedupe is each session's own run state. A closing server is held until the runs and
-- writes in flight are done.
local Boards = require("@game/ServerStorage/Arcade/Boards")
local HiscoreGames = require("@game/ReplicatedStorage/Arcade/HiscoreGames")
local Hiscores = require("@game/ReplicatedStorage/Arcade/Logic/Hiscores")

local boards = Boards.open(HiscoreGames.pickman.prefix)

type Held = { state: Hiscores.RunState, userId: string, name: string }

local Submits = {}

local held: { [any]: Held } = {}
local count = 0

-- A session was made on Ready: its first run, and who it is, captured now.
function Submits.ready(s: any, player: Player)
	local display = player.DisplayName
	local name =
		Hiscores.cleanName(if type(display) == "string" and display ~= "" then display else player.Name)
	if held[s] == nil then
		count += 1
	end
	held[s] = { state = Hiscores.newRun(), userId = tostring(player.UserId), name = name }
end

-- Hears one step's events. False tells Sessions to let a parked session go.
function Submits.step(s: any, events: { any }, here: boolean): boolean
	local h = held[s]
	if h == nil then
		return false
	end
	local nextState, submission = Hiscores.onStep(h.state, events, here, Hiscores.LEAVE_STEPS)
	h.state = nextState
	if submission then
		boards.submit(
			h.userId,
			h.name,
			submission.score,
			submission.level,
			submission.revives, -- f0186: the paid revives it used (0 for none)
			submission.run
		)
	end
	if nextState.drop then
		held[s] = nil
		count -= 1
		return false
	end
	return true
end

-- Runs held: made on Ready, released when `step` says to let the session go.
function Submits.pending(): number
	return count
end

-- Holds a closing server while a run or a write is pending, for at most Hiscores.CLOSE_WAIT seconds. The engine
-- keeps stepping while this waits, so a parked run reaches its game over and submits.
function Submits.close()
	local waited = 0
	while Hiscores.holdClose(Submits.pending(), boards.pending(), waited) do
		waited += task.wait(0.25)
	end
end

game:BindToClose(Submits.close)

return Submits
