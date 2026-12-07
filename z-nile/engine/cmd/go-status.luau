--!strict
-- Tracker CLI command `go-status`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local goreach = require("../goreach")
local gostatus = require("../gostatus")
local stdio = require("@lune/stdio")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	if #pos > 0 or next(opts) ~= nil then
		cliLib.fail("usage: ./zn go-status")
	end
	stdio.write(gostatus.format(goreach.load(".")))
end
