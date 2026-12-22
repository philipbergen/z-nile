--!strict
-- Server entry module (f0568): performs zero side effects at load; boots Pickman's server adapters once on start(context).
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
	started = true

	require("@self/Ranks").start()
	local Bests = require("@self/Bests")
	local Sessions = require("@self/Sessions")
	Bests.start(context.onAdmit)
	Sessions.starts(Bests.startOf)
	Sessions.listen(Bests.reached)
	Sessions.made(require("@self/Continues").start(Sessions.session, context.admitted))
	Sessions.start(require("@self/Submits"), context.admitted)
	require("@self/Returns").start(Sessions.isOver, context.admitted, context.onAdmit)
	print("[pickman] server started")
end

return Server
