--!strict
-- Tracker CLI command `workstreams`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local stdio = require("@lune/stdio")
local store = require("../store")
local wsplan = require("../wsplan")

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local raft = store.get(pos[1] or cliLib.fail("usage: workstreams <R-id>"))
	if raft.kind ~= "raft" then
		cliLib.fail(`{raft.id} is not a raft`)
	end
	local text, warnings, planError = wsplan.workstreamPlan(raft)
	if planError then
		cliLib.fail(planError)
	end
	for _, w in warnings do
		stdio.ewrite(w .. "\n")
	end
	print(text)
end
