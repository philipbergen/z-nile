--!strict
-- Tracker CLI command `trace`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local frontLib = require("../front")
local gitroot = require("../gitroot")
local process = require("@lune/process")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local store = require("../store")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	for k in opts do
		if k ~= "--check" then
			cliLib.fail(`usage: trace <R-id> [--check] (unknown option {k})`)
		end
	end
	if #pos ~= 1 then
		cliLib.fail("usage: trace <R-id> [--check]")
	end
	local raftId = pos[1]
	if gitroot.hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "origin" })
	end
	local raft = store.get(raftId)
	if raft.kind ~= "raft" then
		cliLib.fail(`{raft.id} is not a raft`)
	end
	if opts["--check"] then
		local findings = frontLib.traceProblems(raft)
		if #findings > 0 then
			stdio.ewrite(table.concat(findings, "\n") .. "\n")
			process.exit(1)
		end
		print(`ok: {raft.id}`)
		return
	end
	frontLib.traceProblems(raft, true)
end
