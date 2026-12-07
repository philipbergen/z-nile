--!strict
-- Tracker CLI command `stamp`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local stamps = require("../stamps")
local statusLib = require("../status")

-- Prints a fresh stamp for a state (diagnostics, and how specs prove that stamps differ between processes).
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local state = pos[1]
	if not state or not statusLib.parse(state) then
		cliLib.fail("usage: stamp <new|preparing|prepared|active|done>")
	end
	print(stamps.stamp(state))
end
