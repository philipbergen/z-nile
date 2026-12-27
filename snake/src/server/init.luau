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
	if context.mode ~= "solo" then
		error(`snake: unsupported mode "{tostring(context.mode)}"`, 2)
	end
	started = true
	local Sessions = require("@self/Sessions")
	Sessions.start(context)
end

return Server
