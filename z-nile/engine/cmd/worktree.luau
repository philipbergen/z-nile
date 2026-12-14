--!strict
-- Tracker CLI command `worktree`, split from z-nile/engine/main.luau (c0441). The lookup is by family and `--takeover`
-- discards a lost claim's worktree (c0277, z-nile/engine/discardedge.luau).
local cliLib = require("../cli")
local dc = require("../discardedge")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	dc.worktree(pos, opts)
end
