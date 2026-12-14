--!strict
-- c0275, c0277: what main.luau does around a command that is not read-only. main keeps every require at its top
-- (c0441), so the heartbeat edges are loaded here, on the first use: a read-only command never loads them.
local fs = require("@lune/fs")

local beathook = {}

-- c0277: a discarded worktree refuses every command but reap, before anything beats.
function beathook.refuseDiscarded(name: string)
	if fs.isFile(".cache/discarded") then
		require("./discardedge").refuseDiscarded(name)
	end
end

-- c0275: every command run in a worktree keeps its claims alive, and a long one ticks. Returns what ends the ticking.
function beathook.begin(name: string): () -> ()
	local hb = require("./heartbeatedge")
	hb.begin(name, false)
	return hb.finish
end

return beathook
