--!strict
-- Tracker CLI command `promote-check`, split from z-nile/engine/main.luau (c0441).
local checkpaths = require("../checkpaths")
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gateLib = require("../gate")
local process = require("@lune/process")
local promotedLib = require("../promoted")
local proofcache = require("../../lib/proofcache")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local store = require("../store")

local function envMap(): { [string]: string }
	local out: { [string]: string } = {}
	for k, v in process.env do
		if type(v) == "string" then
			out[k] = v
		end
	end
	return out
end

local function withPromotedCopies(raft: store.Item, check: ({ string }) -> boolean): boolean
	local copied: { string } = {}
	for _, m in promotedLib.promotedItems(raft) do
		local acc = `{m.dir}/acceptance`
		local dest = promotedLib.promotedDir(m)
		if fs.isDir(acc) and not fs.isDir(dest) then
			fs.writeDir(dest)
			for _, name in fs.readDir(acc) do
				fs.writeFile(`{dest}/{name}`, fs.readFile(`{acc}/{name}`))
				if string.match(name, "%.spec%.luau$") then
					table.insert(copied, `{dest}/{name}`)
				end
			end
		end
	end
	local pok, result = pcall(check, copied)
	local ok = pok and result == true
	for _, m in promotedLib.promotedItems(raft) do
		local dest = promotedLib.promotedDir(m)
		if fs.isDir(dest) and not sh.run("git", { "ls-files", "--error-unmatch", dest }).ok then
			fs.removeDir(dest)
		end
	end
	if not pok then
		error(result, 0)
	end
	return ok
end

return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local raft = store.get(pos[1] or cliLib.fail("usage: promote-check <R-id|issue-id>"))
	local members = if raft.kind == "raft" then store.members(raft.id) else nil
	local lintProblems = checkpaths.lintItem(".", raft, members)
	if #lintProblems > 0 then
		for _, p in lintProblems do
			stdio.ewrite(`check.sh lint: {p}\n`)
		end
		cliLib.fail("check.sh static lint failed (see above)")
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
		local input = proofcache.computePromoteInput(".", raft.id, raft.kind, raft.dir, mDirs, mIds, env)
		if input ~= nil then
			local key = proofcache.promoteCheckKey(input)
			if key ~= nil then
				if proofcache.readReceipt(pDir :: string, key, "promote-check") ~= nil then
					print(`proof-cache: hit promote-check {raft.id} ({string.sub(key, 1, 12)})`)
					print("promote-check OK")
					return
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
	print(`=== {raft.id}: dry-run promotion of acceptance specs (type check + meta + spec-isolation)`)
	if
		not withPromotedCopies(raft, function(specs)
			-- c0116: say how many were copied, so a promotion that found nothing to copy is not mistaken for a clean one
			print(`copied {#specs} acceptance specs`)
			return promotedLib.promotedChecksAll(raft, specs, false)
		end)
	then
		cliLib.fail("promoted acceptance specs would break tests/ (see above)")
	end
	if recKey ~= nil and recHead ~= nil and recBlast ~= nil and pDir ~= nil then
		if proofcache.isCleanTree(".") then
			local nowHead = sh.run("git", { "rev-parse", "--verify", "-q", "HEAD" })
			if nowHead.ok and sh.trim(nowHead.stdout) == recHead then
				proofcache.writeReceipt(pDir :: string, {
					version = proofcache.VERSION,
					key = recKey :: string,
					kind = "promote-check",
					ok = true,
					head = recHead :: string,
					blastSha = recBlast :: string,
				})
			end
		end
	end
	print("promote-check OK")
end
