--!strict
-- Shared tracker CLI helpers (checks), split from z-nile/engine/main.luau (c0441).
local checkpaths = require("./checkpaths")
local cliLib = require("./cli")
local process = require("@lune/process")
local sh = require("../lib/sh")
local stdio = require("@lune/stdio")
local store = require("./store")

local checks = {}

-- List mode (AC_LIST) would make check.sh verify nothing and still print a clean summary.
function checks.refuseListMode()
	local v = process.env.AC_LIST
	if v ~= nil and v ~= "" then
		cliLib.fail("AC_LIST is set: checks would only be listed, not run; unset it")
	end
end

-- Runs check.sh for an item. A raft's check.sh is responsible for running its members' checks.
function checks.runCheck(item: store.Item): boolean
	checks.refuseListMode()
	local lintProblems =
		checkpaths.lintItem(".", item, if item.kind == "raft" then store.members(item.id) else nil)
	if #lintProblems > 0 then
		for _, p in lintProblems do
			stdio.ewrite(`check.sh lint: {p}\n`)
		end
		return false
	end
	print(`\n=== {item.id} check.sh`)
	return sh.stream("bash", { `{item.dir}/check.sh` })
end

return checks
