--!strict
-- Tracker CLI command `members`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local store = require("../store")

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	for _, m in store.members(pos[1] or cliLib.fail("usage: members <R-id>")) do
		print(gitroot.callerPath(m.dir))
	end
end
