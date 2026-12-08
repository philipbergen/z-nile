--!strict
-- Tracker CLI command `find`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local store = require("../store")

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	print(gitroot.callerPath(store.get(pos[1] or cliLib.fail("usage: find <id>")).dir))
end
