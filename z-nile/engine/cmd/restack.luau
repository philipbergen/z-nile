--!strict
-- Tracker CLI command `restack`, split from z-nile/engine/main.luau (c0441).
local checks = require("../checks")
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local restackcmd = require("../restackcmd")
local store = require("../store")

-- Rebase every layer onto the tip below it. A red check.sh stops at that layer; a conflict leaves the rebase in
-- progress for the worker to resolve (`--continue`) or give up (`--abort`): restackcmd.luau (d0434).
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local raft = store.get(pos[1] or cliLib.fail("usage: restack <R-id> [--continue | --abort]"))
	if raft.kind ~= "raft" then
		cliLib.fail(`{raft.id} is not a raft`)
	end
	if opts["--continue"] and opts["--abort"] then
		cliLib.fail("usage: restack <R-id> [--continue | --abort]")
	end
	local mode = if opts["--continue"] then "continue" elseif opts["--abort"] then "abort" else "start"
	-- the main checkout's zn runs in the main checkout wherever it is typed: refuse before any fetch or write (d0434)
	local flag = if mode == "start" then "" else ` --{mode}`
	gitroot.refuseInMainCheckout("restack", raft.id, `./zn restack {raft.id}{flag}`)
	restackcmd.run(
		raft,
		mode,
		{ fail = cliLib.fail, hasOrigin = gitroot.hasOrigin, runCheck = checks.runCheck }
	)
end
