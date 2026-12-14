--!strict
-- Tracker CLI command `model`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local dispatcherLib = require("../dispatcher")
local gitroot = require("../gitroot")
local modelcmd = require("../modelcmd")
local spend = require("../spend")

-- f0421: the model an activity runs on, in one line (engine/modelcmd.luau)
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local mainWhy = if gitroot.hasOrigin() and gitroot.inMainCheckout()
		then "spend: not recorded (main checkout: run it in the item's worktree)"
		else nil
	modelcmd.run(pos, opts, spend.autospendIO(mainWhy, "filed.log", dispatcherLib.homeAt))
end
