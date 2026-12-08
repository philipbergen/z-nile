--!strict
-- Tracker CLI command `check-design`, split from z-nile/engine/main.luau (c0441).
local checkdesigncmd = require("../checkdesigncmd")
local cliLib = require("../cli")

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	checkdesigncmd.run(pos)
end
