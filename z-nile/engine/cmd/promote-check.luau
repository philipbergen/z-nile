--!strict
-- Tracker CLI command `promote-check`, split from z-nile/engine/main.luau (c0441).
local checkpaths = require("../checkpaths")
local cliLib = require("../cli")
local fs = require("@lune/fs")
local promotedLib = require("../promoted")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local store = require("../store")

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
	local lintProblems =
		checkpaths.lintItem(".", raft, if raft.kind == "raft" then store.members(raft.id) else nil)
	if #lintProblems > 0 then
		for _, p in lintProblems do
			stdio.ewrite(`check.sh lint: {p}\n`)
		end
		cliLib.fail("check.sh static lint failed (see above)")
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
	print("promote-check OK")
end
