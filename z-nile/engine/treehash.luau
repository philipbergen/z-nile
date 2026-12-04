--!strict
-- Blast-radius Merkle surface digest for `./zn done` CAS gate-skipping (c0488).
-- Pure parsing, tracker-metadata filtering, pathspec planning, and canonical digest formatting;
-- one non-recursive `git ls-tree -z --full-tree` call at the edge. Fails closed (returns nil) on
-- any git error, malformed ls-tree record, unknown/empty surface, or non-regular file under tracker metadata.
-- Uses only `for` iterators over `string.gmatch` (no while/repeat loops, c0193 Rule 9).

local projects = require("./projects")
local sh = require("../lib/sh")

local treehash = {}

export type Entry = { mode: string, kind: string, sha: string, name: string }
export type Git = (args: { string }) -> (boolean, string)

local SHARED_PINS: { string } = {
	".luaurc",
	"rokit.toml",
	"scripts",
	"selene.toml",
	"stylua.toml",
	"zn",
}

local REGULAR_MODE: { [string]: boolean } = {
	["100644"] = true,
	["100755"] = true,
}

local TRACKER_SUBTREES: { [string]: boolean } = {
	issues = true,
	rafts = true,
}

local TRACKER_FILES: { [string]: boolean } = {
	["tributaries.toml"] = true,
	["model-consent.md"] = true,
}

local ZNILE_TRACKER_FILES: { [string]: boolean } = {
	[".trackers/next"] = true,
	[".trackers/watch-passed"] = true,
	["z-nile/next"] = true,
	["z-nile/watch-passed"] = true,
}

local function defaultGit(args: { string }): (boolean, string)
	local r = sh.run("git", args)
	return r.ok, r.stdout
end

-- Parses `git ls-tree -z --full-tree` (NUL-delimited) or newline-delimited lines.
-- Fails closed (returns nil) on empty input or any non-empty malformed record.
function treehash.parseTree(text: string): { Entry }?
	if text == "" then
		return nil
	end
	local out: { Entry } = {}
	local hasNul = string.find(text, "\0", 1, true) ~= nil
	local pat = if hasNul then "[^%z]+" else "[^\n]+"
	for rec in string.gmatch(text, pat) do
		local mode, kind, sha, name = string.match(rec, "^(%d+) (%a+) (%x+)\t(.+)$")
		if not (mode and kind and sha and name) then
			return nil
		end
		table.insert(out, {
			mode = mode :: string,
			kind = kind :: string,
			sha = sha :: string,
			name = name :: string,
		})
	end
	if #out == 0 then
		return nil
	end
	return out
end

-- True ONLY for known tracker-state metadata that no gate or spec reads.
-- Docs (`architecture.md`, `game-design.md`, `z-nile/compaction.txt`), configs (`.gitattributes`),
-- symlinks (`120000`), submodules (`160000`), and any unexpected file return false (fail-closed).
function treehash.isTrackerEntry(entry: Entry, roots: { string }): boolean
	if ZNILE_TRACKER_FILES[entry.name] then
		return entry.kind == "blob" and REGULAR_MODE[entry.mode] == true
	end
	for _, r in roots do
		local prefix = r .. "/"
		if string.sub(entry.name, 1, #prefix) == prefix then
			local rel = string.sub(entry.name, #prefix + 1)
			if string.find(rel, "/", 1, true) == nil then
				if entry.kind == "tree" and TRACKER_SUBTREES[rel] then
					return true
				end
				if entry.kind == "blob" and REGULAR_MODE[entry.mode] == true and TRACKER_FILES[rel] then
					return true
				end
			end
			return false
		end
	end
	return false
end

-- True when any path in `paths` lies outside every registered non-root project's `<home>/` and `<root>/`
-- (e.g. root files such as AGENTS.md, .models.toml, .gitignore, .github/, zn, scripts/).
function treehash.touchesUnowned(paths: { string }, reg: projects.Registry): boolean
	for _, path in paths do
		local owned = false
		for _, p in reg.projects do
			if p.home ~= "." then
				local homePrefix = p.home .. "/"
				local rootPrefix = p.root .. "/"
				if
					string.sub(path, 1, #homePrefix) == homePrefix
					or string.sub(path, 1, #rootPrefix) == rootPrefix
				then
					owned = true
					break
				end
			end
		end
		if not owned then
			return true
		end
	end
	return false
end

local function addUnique(seen: { [string]: boolean }, out: { string }, path: string)
	if not seen[path] then
		seen[path] = true
		table.insert(out, path)
	end
end

-- Sorted, deduplicated pathspecs for one `git ls-tree -z --full-tree` call covering `raftProject`
-- (and any `extraProjects` touched by the raft itself). Expanding `<home>/` and `<root>/` yields O(1)
-- tree SHAs for `src/`, `tests/`, `engine/`, `lib/` while exposing direct children of `.tracker/`.
function treehash.blastPaths(
	raftProject: string,
	reg: projects.Registry,
	extraProjects: ({ string } | string)?
): { string }
	local wholeRepo = false
	if raftProject == "" or raftProject == "z-nile" then
		wholeRepo = true
	else
		local rp = projects.named(reg, raftProject)
		if rp == nil or rp.home == "." then
			wholeRepo = true
		end
	end
	if type(extraProjects) == "string" then
		wholeRepo = true
	elseif type(extraProjects) == "table" then
		for _, name in extraProjects :: { string } do
			local ep = projects.named(reg, name)
			if name == "z-nile" or ep == nil or ep.home == "." then
				wholeRepo = true
				break
			end
		end
	end

	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	local function addProject(p: projects.Project)
		if p.home == "." then
			return
		end
		local rootInsideHome = string.sub(p.root, 1, #p.home + 1) == p.home .. "/"
		if p.name == "z-nile" then
			addUnique(seen, out, "z-nile/")
			if rootInsideHome then
				addUnique(seen, out, p.root .. "/")
			end
		elseif rootInsideHome then
			addUnique(seen, out, p.home .. "/")
			addUnique(seen, out, p.root .. "/")
		else
			addUnique(seen, out, p.home)
		end
	end
	local function addUnifiedTrackers()
		local hasUnified = false
		for _, p in reg.projects do
			if string.sub(p.root, 1, 10) == ".trackers/" then
				hasUnified = true
				addUnique(seen, out, p.root .. "/")
			end
		end
		if hasUnified then
			addUnique(seen, out, ".trackers/")
		end
	end
	local znProj = projects.named(reg, "z-nile")
	if wholeRepo then
		addUnique(seen, out, ".")
		addUnique(seen, out, "z-nile/")
		if znProj == nil or string.sub(znProj.root, 1, 7) == "z-nile/" then
			addUnique(seen, out, "z-nile/.tracker/")
		end
		for _, p in reg.projects do
			addProject(p)
		end
		addUnifiedTrackers()
		table.sort(out)
		return out
	end

	local homes: { [string]: boolean } = { [raftProject] = true }
	if type(extraProjects) == "table" then
		for _, name in extraProjects :: { string } do
			homes[name] = true
		end
	end
	if homes["arcade"] then
		for _, p in reg.projects do
			if p.name ~= "z-nile" and p.home ~= "." then
				homes[p.name] = true
			end
		end
	elseif projects.named(reg, "arcade") ~= nil then
		homes["arcade"] = true
	end

	for _, pin in SHARED_PINS do
		addUnique(seen, out, pin)
	end
	addUnique(seen, out, "z-nile/")
	if znProj == nil or string.sub(znProj.root, 1, 7) == "z-nile/" then
		addUnique(seen, out, "z-nile/.tracker/")
	end
	for name in homes do
		local p = projects.named(reg, name)
		if p then
			addProject(p)
		end
	end
	addUnifiedTrackers()
	if not homes["pickman"] and projects.named(reg, "pickman") ~= nil then
		addUnique(seen, out, "pickman/tests/meta/architecture.spec.luau")
	end
	table.sort(out)
	return out
end

-- Canonical lossless, injective digest of non-tracker entries, sorted by path and NUL-delimited.
-- Nil when empty (fail-closed).
function treehash.digest(entries: { Entry }, roots: { string }): string?
	local byName: { [string]: string } = {}
	local names: { string } = {}
	for _, e in entries do
		if not treehash.isTrackerEntry(e, roots) then
			if byName[e.name] == nil then
				table.insert(names, e.name)
			end
			byName[e.name] = `{e.mode} {e.kind} {e.sha}\t{e.name}`
		end
	end
	if #names == 0 then
		return nil
	end
	table.sort(names)
	local lines: { string } = {}
	for _, name in names do
		table.insert(lines, byName[name])
	end
	return table.concat(lines, "\0")
end

-- Canonical blast-radius surface digest at commit `rev`, or nil on any failure (fail-closed).
function treehash.blastRadius(
	rev: string,
	raftProject: string,
	reg: projects.Registry,
	extraProjects: ({ string } | string)?,
	git: Git?
): string?
	if rev == "" then
		return nil
	end
	local paths = treehash.blastPaths(raftProject, reg, extraProjects)
	local args: { string } = { "ls-tree", "-z", "--full-tree", rev, "--" }
	for _, p in paths do
		table.insert(args, p)
	end
	local run = git or defaultGit
	local ok, stdout = run(args)
	if not ok or stdout == "" then
		return nil
	end
	local parsed = treehash.parseTree(stdout)
	if not parsed then
		return nil
	end
	return treehash.digest(parsed, projects.roots(reg))
end

return treehash
