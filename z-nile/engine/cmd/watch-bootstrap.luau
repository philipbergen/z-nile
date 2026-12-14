--!strict
-- Tracker CLI command `watch-bootstrap`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local watchcmd = require("../watchcmd")

-- `reap` is also what `sync` and the gate run (`--auto`): quiet unless it stops something, a no-op inside a check run
-- (the guards protect this repository there), and never a reason for the caller to fail.
return function(_pos: { string }, _opts: cliLib.Opts, _usage: string)
	watchcmd.bootstrap()
end
