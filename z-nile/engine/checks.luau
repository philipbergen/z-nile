--!strict
-- Shared tracker CLI helpers (checks), split from z-nile/engine/main.luau (c0441).
local checkpaths = require("./checkpaths")
local cliLib = require("./cli")
local gateLib = require("./gate")
local process = require("@lune/process")
local proofcache = require("../lib/proofcache")
local sh = require("../lib/sh")
local stdio = require("@lune/stdio")
local store = require("./store")

local checks = {}

local function envMap(): { [string]: string }
	local out: { [string]: string } = {}
	for k, v in process.env do
		if type(v) == "string" then
			out[k] = v
		end
	end
	return out
end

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
	local members = if item.kind == "raft" then store.members(item.id) else nil
	local lintProblems = checkpaths.lintItem(".", item, members)
	if #lintProblems > 0 then
		for _, p in lintProblems do
			stdio.ewrite(`check.sh lint: {p}\n`)
		end
		return false
	end

	local env = envMap()
	local pDir = proofcache.proofDir(env)
	local canCache = pDir ~= nil
		and (gateLib.doneGate(env) ~= "promoted" or (env.ZN_PROOF_CACHE_DIR or "") ~= "")
	local recKey: string? = nil
	local recHead: string? = nil
	local recBlast: string? = nil
	if canCache and proofcache.isCleanTree(".") then
		local mDirs: { string }? = nil
		local mIds: { string }? = nil
		if members then
			local dirs: { string } = {}
			local ids: { string } = {}
			for _, m in members do
				table.insert(dirs, m.dir)
				table.insert(ids, m.id)
			end
			mDirs = dirs
			mIds = ids
		end
		local input = proofcache.computeItemInput(".", item.id, item.kind, item.dir, mDirs, mIds, env)
		if input ~= nil then
			local key = proofcache.itemCheckKey(input)
			if key ~= nil then
				if proofcache.readReceipt(pDir :: string, key, "item-check") ~= nil then
					print(`proof-cache: hit item-check {item.id} ({string.sub(key, 1, 12)})`)
					return true
				end
				local hRes = sh.run("git", { "rev-parse", "--verify", "-q", "HEAD" })
				if hRes.ok then
					recKey = key
					recHead = sh.trim(hRes.stdout)
					recBlast = input.blastDigest
				end
			end
		end
	end

	print(`\n=== {item.id} check.sh`)
	local ok = sh.stream("bash", { `{item.dir}/check.sh` })
	if ok and recKey ~= nil and recHead ~= nil and recBlast ~= nil and pDir ~= nil then
		if proofcache.isCleanTree(".") then
			local nowHead = sh.run("git", { "rev-parse", "--verify", "-q", "HEAD" })
			if nowHead.ok and sh.trim(nowHead.stdout) == recHead then
				proofcache.writeReceipt(pDir :: string, {
					version = proofcache.VERSION,
					key = recKey :: string,
					kind = "item-check",
					ok = true,
					head = recHead :: string,
					blastSha = recBlast :: string,
				})
			end
		end
	end
	return ok
end

return checks
