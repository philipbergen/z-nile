--!strict
-- Tracker CLI command `watch-net`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local watchLib = require("../../lib/watch")
local watchcmd = require("../watchcmd")

-- Edits the main checkout's `.worktree/watch-net`, never this checkout's files, and pushes a repair onto main.
-- `--ready FILE`: written when the net has its worktree (the kick that started it waits for it).
return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	local watchlib = watchLib
	local ready = if opts["--ready"] then opts["--ready"][1] else nil
	local start = if opts["--start"] then watchlib.waitSeconds(opts["--start"][1]) else nil
	local limit = if opts["--limit"] then watchlib.waitSeconds(opts["--limit"][1]) else nil
	watchcmd.net({ ready = ready, start = start, limit = limit })
end
