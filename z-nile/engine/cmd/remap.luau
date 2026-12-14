--!strict
-- Tracker CLI command `remap`, split from z-nile/engine/main.luau (c0441).
local audit = require("../audit")
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local compactLib = require("../compact")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local idalloc = require("../idalloc")
local idsLib = require("../ids")
local mergerecords = require("../mergerecords")
local originLib = require("../origin")
local process = require("@lune/process")
local publish = require("../publish")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local stdio = require("@lune/stdio")
local store = require("../store")

-- `remap`: a branch that was in flight during a compaction takes the new ids (c0870): origin/main's map, plus numbers
-- from origin's counter for the branch's own items, then one commit. Merge origin/main afterwards.
return function(_pos: { string }, _opts: cliLib.Opts, _usage: string)
	gitroot.refuseInMainCheckout("remap")
	gitroot.refuseDirty("remap")
	sh.git({ "fetch", "-q", "origin", "main" })
	local shown = sh.run("git", { "show", `origin/main:{idsLib.MAP_FILE}` })
	if not shown.ok then
		cliLib.fail(`remap: origin/main has no {idsLib.MAP_FILE}: nothing was compacted`)
	end
	if fs.isFile(idsLib.MAP_FILE) and fs.readFile(idsLib.MAP_FILE) == shown.stdout then
		cliLib.fail("remap: this branch already has origin/main's compaction")
	end
	-- a remap whose merge conflicted kept its commit but has no local map yet: its ids are already the new ones, and a
	-- second remap would renumber them again (R0270 review 001 F6)
	local since = sh.git({ "log", "--format=%s", `{sh.git({ "merge-base", "HEAD", "origin/main" })}..HEAD` })
	for subject in string.gmatch(since, "[^\n]+") do
		if subject == "tracker: remap ids" then
			cliLib.fail(
				"remap: this branch already ran remap; finish it with git merge origin/main and resolve by hand"
			)
		end
	end
	local map = idsLib.parseMap(shown.stdout)
	if not map then
		cliLib.fail(`remap: origin/main's {idsLib.MAP_FILE} does not parse`)
	end
	local m = map :: { [string]: string }
	local found = audit.scan(".")
	local unmapped: { string } = {}
	for _, f in found do
		if not m[f.id] and not table.find(unmapped, f.id) then
			table.insert(unmapped, f.id)
		end
	end
	-- The branch's own items, in plan order (number, then prefix), take consecutive numbers from origin's counter,
	-- which one publish raises past the last of them. Only origin's ids count: the branch's are in the old scheme.
	local order = idsLib.plan(unmapped)
	table.sort(unmapped, function(a, b)
		return order[a] < order[b]
	end)
	local function number(c: idsLib.Counters, used: { string }): idsLib.Counters
		local raised: idsLib.Counters = { issue = c.issue, raft = c.raft }
		for _, space in { "issue", "raft" } do
			local n = idsLib.nextFree(cliLib.asSpace(space), c, used)
			for _, id in unmapped do
				if idsLib.spaceOf(id) == space then
					m[id] = store.formatId(string.sub(id, 1, 1), n)
					n += 1
				end
			end
			if space == "raft" then
				raised.raft = n
			else
				raised.issue = n
			end
		end
		return raised
	end
	if #unmapped > 0 then
		if guardLib.publishing() then
			local r = boardrefresh.published(publish.commit(".", function(paths, read, _roots, counter)
				local c = idsLib.parse(read(counter) or "")
				if not c then
					return `origin/main has no usable {counter}`
				end
				local used = originLib.idsOf(paths, "issue")
				for _, id in originLib.idsOf(paths, "raft") do
					table.insert(used, id)
				end
				return { { path = counter, content = idsLib.format(number(c, used), stamps.phrase()) } }
			end, "tracker: reserve numbers for a remap"))
			if not r.ok then
				cliLib.fail(`remap: could not reserve numbers on origin/main: {r.reason}`)
			end
		else
			local _, paths = originLib.originTree()
			local live = sh.run("git", { "show", `origin/main:{idsLib.FILE}` })
			local c = if live.ok then idsLib.parse(live.stdout) else nil
			if not c then
				for _, legacy in idsLib.LEGACY_COUNTERS do
					local prev = sh.run("git", { "show", `origin/main:{legacy}` })
					if prev.ok then
						c = idsLib.parse(prev.stdout)
						if c then
							break
						end
					end
				end
			end
			if not c then
				cliLib.fail(`remap: origin/main has no usable {idsLib.FILE}`)
			end
			local used = originLib.idsOf(paths, "issue")
			for _, id in originLib.idsOf(paths, "raft") do
				table.insert(used, id)
			end
			number(c :: idsLib.Counters, used)
		end
	end
	idalloc.keepRecords(".", m, function()
		compactLib.apply(m, found)
	end)
	local problems = audit.run(".")
	if audit.errors(problems) > 0 then
		for _, p in problems do
			stdio.ewrite(audit.format(p) .. "\n")
		end
		sh.git({ "reset", "--quiet", "--hard", "HEAD" })
		cliLib.fail("remap: the remapped tree fails the audit (above); nothing was committed")
	end
	sh.git({ "add", "-A" })
	sh.git({ "commit", "--quiet", "-m", "tracker: remap ids" })
	-- Then merge origin/main against the merge base with the same map applied: every path then matches on all three
	-- sides, so git never has to guess a rename (similar documents, such as stubs, get paired wrongly).
	local mb = sh.git({ "merge-base", "HEAD", "origin/main" })
	-- in a fresh temporary folder, never at a fixed name under .cache: a spec may have swapped a link in there, and git
	-- would build (and remove) the worktree through it (R0026 review 001 F2)
	local tmpBase = string.gsub(process.env.TMPDIR or "", "/+$", "")
	local scratch = `{sh.must(
		"mktemp",
		{ "-d", `{if tmpBase == "" then "/tmp" else tmpBase}/tracker-remap-base.XXXXXX` }
	)}/base`
	-- any failure here leaves the scratch worktree removed and says what to do (R0270 review 001 F5)
	local built, baseTree = pcall(function(): string
		sh.git({ "worktree", "add", "-q", "--detach", scratch, mb })
		idalloc.keepRecords(scratch, m, function()
			compactLib.apply(m, audit.scan(scratch), scratch)
		end)
		-- the scratch worktree's tracked state as a commit object, with no ref moved: empty when nothing changed
		local addBase = process.exec("git", { "add", "-A" }, { cwd = scratch })
		local saved = process.exec("git", { "stash", "create" }, { cwd = scratch })
		if not addBase.ok or not saved.ok then
			error(addBase.stderr .. saved.stderr, 0)
		end
		local commit = sh.trim(saved.stdout)
		local tree = process.exec(
			"git",
			{ "rev-parse", (if commit == "" then mb else commit) .. "^{tree}" },
			{ cwd = scratch }
		)
		if not tree.ok then
			error(tree.stderr, 0)
		end
		return sh.trim(tree.stdout)
	end)
	sh.run("git", { "worktree", "remove", "--force", scratch })
	sh.run("git", { "worktree", "prune" })
	pcall(fs.removeDir, (string.gsub(scratch, "/base$", "")))
	if not built then
		cliLib.fail(
			`remap committed, but the remapped merge base could not be built ({baseTree}): git merge origin/main and resolve by hand`
		)
	end
	local mt = sh.run("git", { "merge-tree", `--merge-base={baseTree}`, "HEAD", "origin/main" }) -- writes a tree (two commits)
	local mtTree = string.match(mt.stdout, "^(%x+)")
	-- c0263: item records are settled by id whether or not git reported a conflict (it can pair a record with another
	-- item's and exit 0); any other conflict, or a record that cannot be settled, stops as it always did
	local settled = if mtTree then mergerecords.settleRemapRecords(mt.stdout, mtTree, baseTree) else nil
	if not settled then
		cliLib.fail(
			`remap committed, but merging origin/main conflicts: git merge origin/main and resolve (a provenance.md both sides appended: keep the common rows, then origin/main's new rows, then yours)\n{mt.stdout}`
		)
	end
	local tree: string = settled :: string
	local merge = sh.git({
		"commit-tree",
		tree,
		"-p",
		"HEAD",
		"-p",
		"origin/main",
		"-m",
		"Merge origin/main after remap",
	})
	sh.git({ "merge", "--quiet", "--ff-only", merge })
	local lines: { string } = {}
	for _, f in found do
		if m[f.id] ~= f.id then
			table.insert(lines, `{f.id} -> {m[f.id]}`)
		end
	end
	table.sort(lines)
	print(table.concat(lines, "\n"))
end
