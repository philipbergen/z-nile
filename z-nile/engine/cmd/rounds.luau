--!strict
-- Tracker CLI command `rounds`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local roundscmd = require("../roundscmd")

-- f0421: where an item's reviews stand, in one line (engine/roundscmd.luau)
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	roundscmd.run(pos, opts)
end
