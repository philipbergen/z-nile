--!strict
-- Tracker CLI command `lost` (c0265).
local cliLib = require("../cli")
local guardLib = require("../guard")
local hb = require("../heartbeatedge")
local heartbeat = require("../heartbeat")
local originLib = require("../origin")
local process = require("@lune/process")
local stdio = require("@lune/stdio")

return function(_pos: { string }, _opts: cliLib.Opts, _usage: string)
	if guardLib.guarded(true) then
		stdio.ewrite("lost: not read in a protected checkout (no remote is read)\n")
		return
	end
	if not guardLib.publishing() then
		cliLib.fail("lost needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	end
	local j = hb.judgeAll(originLib.originPaths())
	if j.beatsError then
		stdio.ewrite(`lost: heartbeats unreadable: {j.beatsError}\n`)
		process.exit(1)
	end
	for _, p in j.problems do
		stdio.ewrite(`lost: {p}\n`)
	end
	if j.prsError then
		stdio.ewrite(`lost: pull requests unreadable: {j.prsError}\n`)
		process.exit(1)
	end
	for _, v in heartbeat.order(j.verdicts) do
		if v.kind == "lost" then
			print(`{v.id} {v.state} {hb.silentMinutes(v)}m`)
		end
	end
end
