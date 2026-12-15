--!strict
-- Shared tracker CLI helpers (boardrefresh), split from z-nile/engine/main.luau (c0441).
local claimsLib = require("./claims")
local cliLib = require("./cli")
local fs = require("@lune/fs")
local heartbeat = require("./heartbeat")
local liveemit = require("./liveemit")
local originLib = require("./origin")
local projects = require("./projects")
local publish = require("./publish")
local sh = require("../lib/sh")
local stamps = require("./stamps")
local statusLib = require("./status")
local stdio = require("@lune/stdio")
local store = require("./store")

local boardrefresh = {}

-- The item directory a tracker path lives in (`<root>/(issues|rafts)/[active/|done/]<id>`), or nil when `path`
-- is not a file of an item. `roots` includes retired roots, so a root that just left the registry is still swept.
function boardrefresh.itemDirOf(path: string, roots: { string }): string?
	local top, rest = projects.rootOf(path, roots)
	if not top or not rest then
		return nil
	end
	local kind, tail = string.match(rest, "^(issues)/(.*)$")
	if not kind then
		kind, tail = string.match(rest, "^(rafts)/(.*)$")
	end
	if not kind or not tail then
		return nil
	end
	local a, b = string.match(tail, "^([^/]+)/([^/]+)")
	if not a or not b then
		return nil
	end
	local id, state = a, ""
	if a == "active" or a == "done" then
		id, state = b, `{a}/`
	end
	local isId = if kind == "rafts" then store.isRaftId(id) else store.isIssueId(id)
	if not isId then
		return nil
	end
	return `{top}/{kind}/{state}{id}`
end

-- A pull that moves an item directory away leaves its ignored and untracked files behind (a raft's prompt.md, a
-- Finder .DS_Store): the main checkout would then hold one id in two directories. Only the item directories the
-- commits from `old` to `new` deleted a file from are looked at (`git diff-tree`), never one `ls-tree` per item.
-- A directory with nothing tracked at HEAD loses its ignored files and is removed; untracked files that are not
-- ignored are kept, and named in a warning. Run after every pull or fast-forward in the main checkout.
function boardrefresh.sweepStale(root: string, old: string, new: string)
	if old == new then
		return
	end
	-- every root the pulled registry names, retired ones too: a root move leaves the old folders behind (c0114)
	local ok, reg = pcall(projects.load, root, true)
	if not ok then
		cliLib.fail(`sweep: {reg}`) -- never guess which folders hold items (c0114)
	end
	local diff = sh.run("git", {
		"-C",
		root,
		"diff-tree",
		"-r",
		"--name-status",
		"--no-renames",
		old,
		new,
	})
	if not diff.ok then
		cliLib.fail(`sweep: {sh.trim(diff.stderr)}`)
	end
	local roots: { string } = projects.allRoots(reg :: projects.Registry)
	local seen: { [string]: boolean } = {}
	for line in string.gmatch(diff.stdout, "[^\n]+") do
		local kind, path = string.match(line, "^(%u+)\t(.+)$")
		-- a move is a deletion and an addition (--no-renames); only the path that left can leave a stale folder
		if kind == "D" and path then
			local dir = boardrefresh.itemDirOf(path, roots)
			if dir then
				seen[dir] = true
			end
		end
	end
	for dir in seen do
		local base = `{root}/{dir}`
		if fs.isDir(base) then
			-- a directory with anything tracked at HEAD is a live item (a readied raft, or an item mid-edit)
			local tracked = sh.run("git", { "-C", root, "ls-tree", "-r", "--name-only", "HEAD", "--", dir })
			if tracked.ok and sh.trim(tracked.stdout) == "" then
				-- only ignored files (a prompt.md, Finder litter): untracked work is never deleted, only named
				sh.run("git", { "-C", root, "clean", "-ffdXq", "--", dir })
				local left = if fs.isDir(base) then fs.readDir(base) else {}
				if fs.isDir(base) and #left == 0 then
					fs.removeDir(base)
				elseif #left > 0 then
					local name = string.match(dir, "([^/]+)$") or dir
					stdio.ewrite(
						`warning: {dir} is no longer tracked but holds untracked files ({table.concat(
							left,
							", "
						)}); move them and remove it, or ./zn will see {name} twice\n`
					)
				end
			end
		end
	end
end

-- Every publish.commit call site goes through this. A publish pushes and does nothing else: it does not fast-forward
-- the main checkout, sweep it, or rebuild the board. `./zn sync` fast-forwards and sweeps; `./zn board` builds the page.
function boardrefresh.published(r: publish.Result): publish.Result
	if r.ok and r.sha then
		liveemit.poke(r.subject, r.sha) -- f0424: wakes the live layer's waiters; never fails or slows the command
	end
	return r
end

-- The three words of a fresh stamp: the phrase that makes every write of tracker/next differ (c0870).
-- A claim stamp (`active-…`) that no item on origin/main carries, done/ included: `stop` gives back exactly the
-- issues that carry the raft's stamp, so two claims must never share one. One `git grep` over the fetched tree.
function boardrefresh.freshStamp(state: string): string
	local roots = originLib.originRoots()
		or cliLib.fail(`cannot check a claim stamp: origin/main has no readable {projects.FILE}`)
	local value = statusLib.fresh(function()
		return stamps.stamp(state)
	end, function(v: string): boolean
		local taken, err = claimsLib.taken(".", v, nil, roots)
		if taken == nil then
			cliLib.fail(`cannot check a claim stamp against origin/main: {err}`)
		end
		if taken then
			return true
		end
		-- c0265: a stamp is the lease's identity, so a value with a heartbeat branch (a young ended claim) is taken too;
		-- where the branches cannot be read the draw stands, as origin/main alone decides then
		local remote = sh.run("git", { "ls-remote", "--heads", "origin", heartbeat.branch(v) })
		return remote.ok and sh.trim(remote.stdout) ~= ""
	end)
	return value or cliLib.fail("could not draw a claim stamp that origin/main does not already carry")
end

function boardrefresh.claimStamp(): string
	return boardrefresh.freshStamp("active")
end

return boardrefresh
