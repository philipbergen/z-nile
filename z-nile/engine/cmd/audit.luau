--!strict
-- Tracker CLI command `audit`, split from z-nile/engine/main.luau (c0441).
local audit = require("../audit")
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local process = require("@lune/process")

-- Every problem in the tracker tree (c0880); fails when any is an error. Read-only.
return function(_pos: { string }, _opts: cliLib.Opts, _usage: string)
	local problems = audit.run(".")
	for _, p in audit.tributaries(".") do
		table.insert(problems, p)
	end
	for _, p in problems do
		if process.env.ZN_ABSOLUTE_PATHS == "1" then -- started by a host's front door: the caller is outside this checkout
			p.path = gitroot.callerPath(p.path)
		end
		print(audit.format(p))
	end
	local errors = audit.errors(problems)
	print(`audit: {errors} errors, {#problems - errors} warnings`)
	if errors > 0 then
		process.exit(1)
	end
end
