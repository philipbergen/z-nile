--!strict
-- Tracker CLI command `gate-queue`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local process = require("@lune/process")
local sh = require("../../lib/sh")

-- Who runs the gate on this machine and who waits (d0426). Read-only; the reader is z-nile/lib/gatequeue.pl.
return function(_pos: { string }, _opts: cliLib.Opts, _usage: string)
	local ok = sh.stream("perl", { "z-nile/lib/gatequeue.pl", "--list" })
	if not ok then
		process.exit(1)
	end
end
