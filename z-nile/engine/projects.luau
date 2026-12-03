--!strict
-- The project registry (c0114): z-nile/projects.toml names every project, the tracker root that holds its issues
-- and rafts, and (c0120) its home: the folder its check.sh files and specs run in. A directory that is not listed is
-- not a project. `parse` and the path helpers are pure; `load` reads the
-- working tree and `at` reads a commit. The publish guard reads the registry only from origin/main (publish.luau).
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")

local projects = {}

export type Project = { name: string, root: string, home: string }
export type Registry = { projects: { Project }, retired: { string } }

projects.FILE = "z-nile/projects.toml"
-- The one root a tree had before c0114. A tree or a commit with no registry has exactly this root.
projects.LEGACY = "tracker"
-- Optional catch-all root project (f0490): tracks repository root (home = ".") outside other registered homes.
projects.ROOT_TRACKER = ".trackers/__root__"

local NAME = "^[a-z][a-z0-9]*$"
-- Project names that would collide with top-level files under .trackers/ (.trackers/next, .trackers/watch-passed;
-- matches Go reservedProjects, c0489).
local RESERVED: { [string]: boolean } = { next = true, ["watch-passed"] = true }

local function nameOk(name: string): boolean
	if string.match(name, NAME) then
		return true
	end
	return string.match(name, "^[a-z][a-z0-9%-]*[a-z0-9]$") ~= nil and string.find(name, "--", 1, true) == nil
end

-- A root has one of four shapes: `.trackers/__root__` (optional catch-all root project, f0490),
-- `.trackers/<name>` (canonical since c0489, excluding reserved names), `<name>/.tracker` (retired pre-c0489 shape),
-- or the legacy `tracker`. Nothing else (no `.`, `..`, absolute path, `src`, other dunder names, or deeper folders)
-- can ever be a root.
function projects.shapeOk(root: string): boolean
	if root == projects.LEGACY or root == projects.ROOT_TRACKER then
		return true
	end
	local unified = string.match(root, "^%.trackers/([^/]+)$")
	if unified then
		return nameOk(unified) and not RESERVED[unified]
	end
	local seg = string.match(root, "^([^/]+)/%.tracker$")
	return seg ~= nil and nameOk(seg)
end

-- Whether `p` is the optional repository-root catch-all project (f0490).
function projects.isCatchAll(p: Project): boolean
	return p.root == projects.ROOT_TRACKER
end

-- The single catch-all root project (root = ".trackers/__root__") in `reg`, or nil when none is registered.
function projects.rootProject(reg: Registry): Project?
	for _, p in reg.projects do
		if p.root == projects.ROOT_TRACKER then
			return p
		end
	end
	return nil
end

-- The registry of a tree or commit from before c0114, which has no registry file: the one root `tracker`.

-- The registry in `text`, or nil and the first problem. Every key is known, every name and root is valid and unique,
-- and a project's root is `<name>/.tracker` or the legacy `tracker` (which at most one project holds).
function projects.parse(text: string): (Registry?, string?)
	local ok, decoded = pcall(serde.decode, "toml" :: "toml", text)
	if not ok or type(decoded) ~= "table" then
		return nil, `{projects.FILE} is not valid TOML: {string.match(tostring(decoded), "[^\n]+") or ""}`
	end
	local doc = decoded :: { [string]: any }
	for k in doc do
		if k ~= "project" and k ~= "retired" then
			return nil, `{projects.FILE}: unknown key {k}`
		end
	end
	local list = doc.project
	if type(list) ~= "table" or #list == 0 then
		return nil, `{projects.FILE}: no [[project]] entries`
	end
	local out: { Project } = {}
	local names: { [string]: boolean } = {}
	local roots: { [string]: boolean } = {}
	local rootHomeRoot: string? = nil
	for i, p in list do
		if type(p) ~= "table" then
			return nil, `{projects.FILE}: project {i} is not a table`
		end
		for k in p do
			if k ~= "name" and k ~= "root" then
				return nil, `{projects.FILE}: project {i} has an unknown key {k}`
			end
		end
		local name, root = p.name, p.root
		if type(name) ~= "string" or not nameOk(name) then
			return nil, `{projects.FILE}: project {i} needs a name of lowercase words joined by hyphens`
		end
		if type(root) == "string" and root == `.trackers/{name}` and RESERVED[name] then
			return nil, `{projects.FILE}: project name {name} is reserved under .trackers/`
		end
		local rootAllowed = type(root) == "string"
			and (
				root == projects.LEGACY
				or root == `.trackers/{name}`
				or root == `{name}/.tracker`
				or (root == projects.ROOT_TRACKER and name ~= "z-nile")
			)
		if not rootAllowed then
			if name == "z-nile" then
				return nil,
					`{projects.FILE}: {name}'s root must be ".trackers/{name}", "{name}/.tracker" or "{projects.LEGACY}"`
			end
			return nil,
				`{projects.FILE}: {name}'s root must be ".trackers/{name}", "{name}/.tracker", "{projects.ROOT_TRACKER}" or "{projects.LEGACY}"`
		end
		-- the home (c0120, f0490): the folder that holds the root, where the project's check.sh files and specs run.
		-- Both the legacy root `tracker` and the catch-all `.trackers/__root__` run from the repository root (".").
		local rootStr = root :: string
		local home: string = if rootStr == projects.LEGACY or rootStr == projects.ROOT_TRACKER
			then "."
			else name
		if names[name] then
			return nil, `{projects.FILE}: project {name} is listed twice`
		end
		if home == "." and rootHomeRoot ~= nil then
			if rootStr == projects.LEGACY and rootHomeRoot == projects.LEGACY then
				return nil, `{projects.FILE}: root {rootStr} is listed twice`
			end
			return nil, `{projects.FILE}: at most one project may have home "."`
		end
		if roots[rootStr] then
			return nil, `{projects.FILE}: root {rootStr} is listed twice`
		end
		if home == "." then
			rootHomeRoot = rootStr
		end
		names[name], roots[rootStr] = true, true
		table.insert(out, { name = name, root = rootStr, home = home :: string })
	end
	local retired: { string } = {}
	local raw = doc.retired
	if raw ~= nil then
		if type(raw) ~= "table" then
			return nil, `{projects.FILE}: retired must be a list of roots`
		end
		for _, r in raw do
			if type(r) ~= "string" or not projects.shapeOk(r) then
				return nil,
					`{projects.FILE}: retired root {tostring(r)} is not ".trackers/<name>", "<name>/.tracker" or "{projects.LEGACY}"`
			end
			if roots[r] then
				return nil, `{projects.FILE}: {r} is both a root and retired`
			end
			roots[r] = true
			table.insert(retired, r)
		end
	end
	return { projects = out, retired = retired }, nil
end

-- The current roots, in registry order.
function projects.roots(reg: Registry): { string }
	local out: { string } = {}
	for _, p in reg.projects do
		table.insert(out, p.root)
	end
	return out
end

-- Every root that ever held items: the current ones, then the retired ones. History readers (the trail, the board's
-- history) walk these; nothing else does.
function projects.allRoots(reg: Registry): { string }
	local out = projects.roots(reg)
	for _, r in reg.retired do
		table.insert(out, r)
	end
	return out
end

-- The root of `roots` that a repo-relative `path` lies under, and the rest of the path after `<root>/`.
function projects.rootOf(path: string, roots: { string }): (string?, string?)
	for _, r in roots do
		if string.sub(path, 1, #r + 1) == r .. "/" then
			return r, string.sub(path, #r + 2)
		end
	end
	return nil, nil
end

function projects.projectOf(reg: Registry, root: string): Project?
	for _, p in reg.projects do
		if p.root == root then
			return p
		end
	end
	return nil
end

-- The home of the project whose current root holds the repo-relative `path` (c0120): where that project's check.sh
-- files and specs run, the folder that holds its root. A path under no current root (a retired root, a fixture's loose
-- file) has the repository root, which belongs to no project.
function projects.homeOf(reg: Registry, path: string): string
	for _, p in reg.projects do
		if string.sub(path, 1, #p.root + 1) == p.root .. "/" then
			return p.home
		end
	end
	return "."
end

-- Where `done` promotes the acceptance specs of the item `id` in the root `root` (c0120): its project's
-- `<home>/tests/acceptance/<id>`, `tests/acceptance/<id>` for the root's. The one reader of that place: `done`,
-- `promote-check` and c0120's sequestration check (AC18) all take it from here (code review 006 F1).
function projects.promotedDir(reg: Registry, root: string, id: string): string
	local home = projects.homeOf(reg, `{root}/{id}`)
	return if home == "." then `tests/acceptance/{id}` else `{home}/tests/acceptance/{id}`
end

-- Every project's promoted-spec folder (c0120): `<home>/tests/acceptance`, `tests/acceptance` for the root's, once
-- each, in registry order.
function projects.acceptanceRoots(reg: Registry): { string }
	local out: { string } = {}
	local seen: { [string]: boolean } = {}
	for _, p in reg.projects do
		local dir = if p.home == "." then "tests/acceptance" else `{p.home}/tests/acceptance`
		if not seen[dir] then
			seen[dir] = true
			table.insert(out, dir)
		end
	end
	return out
end

-- The project named `name`, or nil.
-- The home folder a project's root belongs to (`z-nile` for `.trackers/z-nile` or `z-nile/.tracker`); nil for the
-- catch-all `.trackers/__root__` and legacy `tracker`, neither of which owns a dedicated subfolder.
function projects.folderOf(root: string): string?
	if root == projects.ROOT_TRACKER or root == projects.LEGACY then
		return nil
	end
	return string.match(root, "^%.trackers/([^/]+)$") or string.match(root, "^([^/]+)/%.tracker$")
end

-- The project whose home or tracker root holds `dir` (a path relative to the checkout; "" or "." is its root),
-- falling back to an explicit `.trackers/__root__` catch-all project outside named homes, unregistered/retired
-- tracker roots, and the `.trackers` parent.
function projects.inDir(reg: Registry, dir: string): Project?
	local norm = if dir == "." then "" else dir
	for _, p in reg.projects do
		if
			p.root ~= projects.LEGACY
			and (norm == p.root or string.sub(norm, 1, #p.root + 1) == p.root .. "/")
		then
			return p
		end
		if p.home ~= "." and (norm == p.home or string.sub(norm, 1, #p.home + 1) == p.home .. "/") then
			return p
		end
	end
	if norm == ".trackers" or string.sub(norm, 1, 10) == ".trackers/" then
		return nil
	end
	for _, r in reg.retired do
		if norm == r or string.sub(norm, 1, #r + 1) == r .. "/" then
			return nil
		end
	end
	return projects.rootProject(reg)
end

function projects.named(reg: Registry, name: string): Project?
	for _, p in reg.projects do
		if p.name == name then
			return p
		end
	end
	return nil
end

local cache: { [string]: Registry } = {}

-- The working tree's registry under `dir` (default: the current directory, which tracker commands set to the
-- checkout). A missing file and a file that does not parse are both errors: the tracker never guesses which roots a
-- project has (c0114, decided with the user). A tree from before c0114 runs its own engine, which needs no registry.
function projects.load(dir: string?, fresh: boolean?): Registry
	local base = dir or "."
	local hit = if fresh then nil else cache[base]
	if hit then
		return hit
	end
	local path = `{base}/{projects.FILE}`
	if not fs.isFile(path) then
		error(`no {projects.FILE} in {base}: the tracker refuses to guess the project roots`, 0)
	end
	local parsed, err = projects.parse(fs.readFile(path))
	if not parsed then
		error(err, 0)
	end
	local reg: Registry = parsed
	cache[base] = reg
	return reg
end

-- The registry at commit `rev` (as `git show <rev>:z-nile/projects.toml` in `cwd`). Nil and the reason when the file
-- is missing (a commit from before c0114) or bad: every reader refuses then, never guessing the roots.
function projects.at(rev: string, cwd: string?): (Registry?, string?)
	local listed = process.exec("git", { "ls-tree", "--name-only", rev, "--", projects.FILE }, { cwd = cwd })
	if not listed.ok then
		return nil, `cannot read {rev}: {listed.stderr}`
	end
	if string.match(listed.stdout, "%S") == nil then
		return nil, `{rev} has no {projects.FILE}`
	end
	local shown = process.exec("git", { "show", `{rev}:{projects.FILE}` }, { cwd = cwd })
	if not shown.ok then
		return nil, `cannot read {rev}:{projects.FILE}`
	end
	return projects.parse(shown.stdout)
end

return projects
