--!strict
-- Tracker CLI command `check`, split from z-nile/engine/main.luau (c0441).
local checks = require("../checks")
local cliLib = require("../cli")
local process = require("@lune/process")
local sh = require("../../lib/sh")
local store = require("../store")

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	if not checks.runCheck(store.get(pos[1] or cliLib.fail("usage: check <id>"))) then
		sh.exitIfNotStarted()
		process.exit(1)
	end
end
