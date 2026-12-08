--!strict
-- Shared tracker CLI helpers (origin), split from z-nile/engine/main.luau (c0441).
local cliLib = require("./cli")
local fs = require("@lune/fs")
local guardLib = require("./guard")
local idsLib = require("./ids")
local mergerecords = require("./mergerecords")
local process = require("@lune/process")
local projects = require("./projects")
local publish = require("./publish")
local sh = require("../lib/sh")
local store = require("./store")

local originLib = {}

function originLib.idsOf(paths: { string }, kind: string): { string }
	local out: { string } = {}
	for _, p in paths do
		local id, rel = publish.itemPath(p)
		if
			id
			and rel == `{id}.md`
			and (if kind == "raft" then store.isRaftId(id) else store.isIssueId(id))
		then
			table.insert(out, id)
		end
	end
	return out
end

-- origin/main's project registry as it is (no fetch), or nil and why: what the guards and every origin read trust
-- (c0114), never the working tree's. Nil and why when origin/main can't be read, has no registry (before c0114 lands:
-- the main checkout's older engine works there until then) or has one that does not parse.
function originLib.originRegistry(): (projects.Registry?, string?)
	return projects.at("origin/main")
end

function originLib.originRoots(): { string }?
	local reg = originLib.originRegistry()
	return if reg then projects.roots(reg) else nil
end

-- Every file path under origin/main's project roots as it is (no fetch), and whether origin/main and its registry could
-- be read. The one reader of origin/main's ids: `new` (originIds) and `renumber` (originMainIds) differ only in fetching
-- and failure.
function originLib.originTree(): (boolean, { string })
	local roots = originLib.originRoots()
	if not roots then
		return false, {}
	end
	local args = { "ls-tree", "-r", "--name-only", "--full-tree", "origin/main", "--" }
	for _, r in roots do
		table.insert(args, r .. "/")
	end
	local r = sh.run("git", args)
	return r.ok, if r.ok then string.split(r.stdout, "\n") else {}
end

-- The ids of `kind` on origin/main, after a quiet fetch, when publishing is on; otherwise none (no network).
-- Local-only creations (emergent issues, PICKMAN_PUBLISH=0 aside) then still number above what origin holds.
function originLib.originIds(kind: string): { string }
	if not guardLib.publishing() then
		return {}
	end
	sh.run("git", { "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main" }) -- by its full name (f0428): never a tag named main
	local _, paths = originLib.originTree()
	return originLib.idsOf(paths, kind)
end

-- Ids of `kind` on origin/main (any state) as it is: the local tree may be behind. Unlike originIds (used by `new`),
-- it never fetches and refuses when origin/main can't be read: renumber must not guess.
function originLib.originMainIds(kind: string): { string }
	local ok, paths = originLib.originTree()
	if not ok then
		cliLib.fail("cannot read origin/main (run `git fetch origin main`), or pass <new> explicitly")
	end
	return originLib.idsOf(paths, kind)
end

function originLib.originPaths(): { string }
	if process.env.ZN_FRONT_DOOR == "1" then -- in a host (f0428) git's words never name the tracker's address
		local r = sh.run("git", { "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main" })
		if not r.ok then
			cliLib.fail(`fetching the tracker's main failed: {publish.remoteWords(".", sh.trim(r.stderr))}`)
		end
	else
		sh.git({ "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main" }) -- by its full name (f0428): never a tag named main
	end
	local ok, paths = originLib.originTree()
	if not ok then
		cliLib.fail(`cannot read origin/main's project roots ({projects.FILE})`)
	end
	return paths
end

-- A tree from before a compaction on origin/main never acts on origin (c0870): its old-scheme ids would push the
-- counter back up, and old ids name other items there now. Asked before every publish, and by every allocating
-- command; `remap` is the way out, so it does not ask.
function originLib.refuseStale()
	if guardLib.publishing() then
		sh.run("git", { "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main" }) -- by its full name (f0428): never a tag named main
	end
	local theirs = sh.run("git", { "show", `origin/main:{idsLib.MAP_FILE}` })
	if not theirs.ok then
		return
	end
	local mine = if fs.isFile(idsLib.MAP_FILE) then fs.readFile(idsLib.MAP_FILE) else nil
	if mine ~= theirs.stdout then
		cliLib.fail(
			"this tree predates the compaction on origin/main: a branch that changed tracker/ runs ./zn remap; any other merges origin/main"
		)
	end
end

-- Brings what was just published into this worktree. A merge that stops is aborted (the tree is left as it was) or
-- refused (nothing was started): the message says which, and the way through.
function originLib.mergeOrigin()
	-- started by a host's front door (f0428): it judges every commit before it is checked out, and moves this worktree
	-- itself after the command, so nothing a pusher put on origin/main is checked out here unjudged
	if process.env.ZN_FRONT_DOOR == "1" then
		return
	end
	local ok, why, aborted = mergerecords.mergeRef("origin/main")
	if not ok then
		cliLib.fail(
			`merging origin/main failed{if aborted then " (merge aborted)" else " (nothing was aborted)"}; anything this command published is already on origin/main: {why}`
		)
	end
end

-- c0116 (review 002 F1, 003 F1): an item folder's files as path (relative to the folder) -> text, read from the
-- working tree, from origin/main, or from a publish build's tree; raftplan.recordHash picks the design files.
-- The working tree as git sees it (review 004 F1): tracked files and untracked ones that aren't ignored, so a Finder
-- .DS_Store or an editor's swap file never changes a record. Bytes from disk (the index's paths after a rewrite's git mv).
-- `tracked`: the index only (review 005 F1). A reader takes the view its own commit will carry: the carried move's raft
-- reviews may not be committed yet (tracked and untracked, ignored left out); a rewrite (compact, remap, renumber)
-- commits only tracked files, so `keepRecords` hashes the index, and a work-in-progress file never changes its hashes.
function originLib.gitFolderFiles(dir: string, tracked: boolean?): { [string]: string }
	local out: { [string]: string } = {}
	if not fs.isDir(dir) then
		return out
	end
	local args = if tracked
		then { "ls-files", "-c", "-z", "--", "." }
		else { "ls-files", "-co", "--exclude-standard", "-z", "--", "." }
	local listed = process.exec("git", args, { cwd = dir })
	if not listed.ok then
		cliLib.fail(`cannot list {dir} through git: {listed.stderr}`)
	end
	for _, rel in string.split(listed.stdout, "\0") do
		if rel ~= "" and fs.isFile(`{dir}/{rel}`) then
			out[rel] = fs.readFile(`{dir}/{rel}`)
		end
	end
	return out
end

function originLib.treeFolderFiles(
	paths: { string },
	read: (string) -> string?,
	dir: string
): { [string]: string }
	local out: { [string]: string } = {}
	local prefix = dir .. "/"
	for _, p in paths do
		if string.sub(p, 1, #prefix) == prefix then
			local text = read(p)
			if text then
				out[string.sub(p, #prefix + 1)] = text
			end
		end
	end
	return out
end

function originLib.originFolderFiles(dir: string): { [string]: string }
	local out: { [string]: string } = {}
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", dir .. "/" })
	if not listed.ok then
		cliLib.fail(`cannot list {dir} on origin/main to record what was grouped`)
	end
	for p in string.gmatch(listed.stdout, "[^\n]+") do
		local shown = sh.run("git", { "show", `origin/main:{p}` })
		if shown.ok then
			out[string.sub(p, #dir + 2)] = shown.stdout
		end
	end
	return out
end

return originLib
