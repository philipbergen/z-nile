--!strict
-- Tracker CLI command `watch-kick`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local process = require("@lune/process")
local watchLib = require("../../lib/watch")
local watchcmd = require("../watchcmd")

-- Returns once the net is known to have started (its worktree is made or reused, or another net is already running: exit 0),
-- and exits 1 with a line on stderr when it is not (the net's own error line when it exited). The net runs under ./zn run
-- and writes this kick's files in the main checkout's .cache/watch-net/. `--wait` is the kick's backstop, `--start` the net's
-- own limit on getting its worktree (seconds; flags, because an inherited variable would reach the net's own suite).
return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	-- a value that is not a positive whole number is the default (watch.waitSeconds)
	local watchlib = watchLib
	local wait = if opts["--wait"] then watchlib.waitSeconds(opts["--wait"][1]) else nil
	local start = if opts["--start"] then watchlib.waitSeconds(opts["--start"][1]) else nil
	local limit = if opts["--limit"] then watchlib.waitSeconds(opts["--limit"][1]) else nil
	if not watchcmd.kick({ wait = wait, start = start, limit = limit }) then
		process.exit(1)
	end
end
