--!strict
-- Tracker CLI command `compact`, split from z-nile/engine/main.luau (c0441).
local audit = require("../audit")
local cliLib = require("../cli")
local compactLib = require("../compact")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local idalloc = require("../idalloc")
local idsLib = require("../ids")
local sh = require("../../lib/sh")
local stamps = require("../stamps")

local function auditErrors(skip: (string) -> boolean): { string }
	local out: { string } = {}
	for _, p in audit.run(".") do
		if p.level == "error" and not skip(p.code) then
			table.insert(out, audit.format(p))
		end
	end
	return out
end

local function noSkip(_: string): boolean
	return false
end

-- `compact [--force]`: renumbers every item from 0001 (c0870), as one local commit in a worktree cut from origin/main.
return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	gitroot.refuseInMainCheckout("compact")
	gitroot.refuseDirty("compact")
	sh.git({ "fetch", "-q", "--prune", "origin" })
	local base = sh.git({ "rev-parse", "origin/main" })
	if sh.git({ "rev-parse", "HEAD" }) ~= base then
		cliLib.fail(
			"compact runs on a branch cut from origin/main with no commits of its own: HEAD is not origin/main"
		)
	end
	local busy = compactLib.busyRefs(sh.git({ "branch", "--show-current" }))
	if #busy > 0 and not opts["--force"] then
		cliLib.fail(
			`compact: these branches change a project root (.trackers/<project>/, ...) or tests/acceptance/: {table.concat(
				busy,
				", "
			)}\n` .. "land or delete them first, or pass --force and run ./zn remap on each"
		)
	end
	local before = auditErrors(noSkip)
	if #before > 0 then
		cliLib.fail("compact: the tracker tree has problems; fix them first:\n" .. table.concat(before, "\n"))
	end
	local found = audit.scan(".")
	local all: { string } = {}
	local counts = { issue = 0, raft = 0 }
	for _, f in found do
		table.insert(all, f.id)
		local space: string = idsLib.spaceOf(f.id) or "issue"
		counts[space] += 1
	end
	local map = idsLib.plan(all)
	idalloc.keepRecords(".", map, function()
		compactLib.apply(map, found)
	end)
	fs.writeFile(
		idsLib.FILE,
		idsLib.format({ issue = counts.issue + 1, raft = counts.raft + 1 }, stamps.phrase())
	)
	-- a compaction before origin moved the counter moves it too: any parseable legacy counter becomes the tombstone (c0114, c0489)
	for _, legacy in idsLib.LEGACY_COUNTERS do
		if fs.isFile(legacy) and idsLib.parse(fs.readFile(legacy)) then
			fs.writeFile(legacy, idsLib.TOMBSTONE)
		end
	end
	fs.writeFile(
		idsLib.MAP_FILE,
		idsLib.formatMap(map, `./zn compact, {cliLib.today()}, from origin/main {base}`)
	)
	local after = auditErrors(noSkip)
	if #after > 0 then
		cliLib.fail(
			"compact: the result fails the audit (discard it with git reset --hard HEAD):\n"
				.. table.concat(after, "\n")
		)
	end
	sh.git({ "add", "-A" })
	sh.git({ "commit", "--quiet", "-m", "tracker: compact ids" })
	print(`compacted {counts.issue} issues and {counts.raft} rafts; the map is in {idsLib.MAP_FILE}`)
	if #busy > 0 then
		print(`in flight: {table.concat(busy, ", ")}: on each, run ./zn remap before merging origin/main`)
	end
end
