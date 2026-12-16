--!strict
-- Pure project registry reader for Luau test-runner helpers (relocated from z-nile/engine/projects.luau, c0557).
-- Zero Engine Luau imports and zero while/repeat loops (zz-arch rules 1, 3-9).
local fs = require("@lune/fs")
local serde = require("@lune/serde")

local testprojects = {}

export type Project = { name: string, root: string, home: string }
export type Registry = { projects: { Project }, retired: { string } }

testprojects.FILE = "z-nile/projects.toml"
testprojects.LEGACY = "tracker"
testprojects.ROOT_TRACKER = ".trackers/__root__"

local NAME = "^[a-z][a-z0-9]*$"
local RESERVED: { [string]: boolean } = { next = true, ["watch-passed"] = true }

local function nameOk(name: string): boolean
	if string.match(name, NAME) then
		return true
	end
	return string.match(name, "^[a-z][a-z0-9%-]*[a-z0-9]$") ~= nil and string.find(name, "--", 1, true) == nil
end

function testprojects.shapeOk(root: string): boolean
	if root == testprojects.LEGACY or root == testprojects.ROOT_TRACKER then
		return true
	end
	local unified = string.match(root, "^%.trackers/([^/]+)$")
	if unified then
		return nameOk(unified) and not RESERVED[unified]
	end
	local seg = string.match(root, "^([^/]+)/%.tracker$")
	return seg ~= nil and nameOk(seg)
end

function testprojects.isCatchAll(p: Project): boolean
	return p.root == testprojects.ROOT_TRACKER
end

function testprojects.rootProject(reg: Registry): Project?
	for _, p in reg.projects do
		if p.root == testprojects.ROOT_TRACKER then
			return p
		end
	end
	return nil
end

function testprojects.parse(text: string): (Registry?, string?)
	local ok, decoded = pcall(serde.decode, "toml" :: "toml", text)
	if not ok or type(decoded) ~= "table" then
		return nil, `{testprojects.FILE} is not valid TOML: {string.match(tostring(decoded), "[^\n]+") or ""}`
	end
	local doc = decoded :: { [string]: any }
	for k in doc do
		if k ~= "project" and k ~= "retired" then
			return nil, `{testprojects.FILE}: unknown key {k}`
		end
	end
	local list = doc.project
	if type(list) ~= "table" or #list == 0 then
		return nil, `{testprojects.FILE}: no [[project]] entries`
	end
	local out: { Project } = {}
	local names: { [string]: boolean } = {}
	local roots: { [string]: boolean } = {}
	local rootHomeRoot: string? = nil
	for i, p in list do
		if type(p) ~= "table" then
			return nil, `{testprojects.FILE}: project {i} is not a table`
		end
		for k in p do
			if k ~= "name" and k ~= "root" then
				return nil, `{testprojects.FILE}: project {i} has an unknown key {k}`
			end
		end
		local name, root = p.name, p.root
		if type(name) ~= "string" or not nameOk(name) then
			return nil, `{testprojects.FILE}: project {i} needs a name of lowercase words joined by hyphens`
		end
		if type(root) == "string" and root == `.trackers/{name}` and RESERVED[name] then
			return nil, `{testprojects.FILE}: project name {name} is reserved under .trackers/`
		end
		local rootAllowed = type(root) == "string"
			and (
				root == testprojects.LEGACY
				or root == `.trackers/{name}`
				or root == `{name}/.tracker`
				or (root == testprojects.ROOT_TRACKER and name ~= "z-nile")
			)
		if not rootAllowed then
			if name == "z-nile" then
				return nil,
					`{testprojects.FILE}: {name}'s root must be ".trackers/{name}", "{name}/.tracker" or "{testprojects.LEGACY}"`
			end
			return nil,
				`{testprojects.FILE}: {name}'s root must be ".trackers/{name}", "{name}/.tracker", "{testprojects.ROOT_TRACKER}" or "{testprojects.LEGACY}"`
		end
		local rootStr = root :: string
		local home: string = if rootStr == testprojects.LEGACY
				or rootStr == testprojects.ROOT_TRACKER
			then "."
			else name
		if names[name] then
			return nil, `{testprojects.FILE}: project {name} is listed twice`
		end
		if home == "." and rootHomeRoot ~= nil then
			if rootStr == testprojects.LEGACY and rootHomeRoot == testprojects.LEGACY then
				return nil, `{testprojects.FILE}: root {rootStr} is listed twice`
			end
			return nil, `{testprojects.FILE}: at most one project may have home "."`
		end
		if roots[rootStr] then
			return nil, `{testprojects.FILE}: root {rootStr} is listed twice`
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
			return nil, `{testprojects.FILE}: retired must be a list of roots`
		end
		for _, r in raw do
			if type(r) ~= "string" or not testprojects.shapeOk(r) then
				return nil,
					`{testprojects.FILE}: retired root {tostring(r)} is not ".trackers/<name>", "<name>/.tracker" or "{testprojects.LEGACY}"`
			end
			if roots[r] then
				return nil, `{testprojects.FILE}: {r} is both a root and retired`
			end
			roots[r] = true
			table.insert(retired, r)
		end
	end
	return { projects = out, retired = retired }, nil
end

function testprojects.roots(reg: Registry): { string }
	local out: { string } = {}
	for _, p in reg.projects do
		table.insert(out, p.root)
	end
	return out
end

function testprojects.allRoots(reg: Registry): { string }
	local out = testprojects.roots(reg)
	for _, r in reg.retired do
		table.insert(out, r)
	end
	return out
end

function testprojects.rootOf(path: string, roots: { string }): (string?, string?)
	for _, r in roots do
		if string.sub(path, 1, #r + 1) == r .. "/" then
			return r, string.sub(path, #r + 2)
		end
	end
	return nil, nil
end

function testprojects.projectOf(reg: Registry, root: string): Project?
	for _, p in reg.projects do
		if p.root == root then
			return p
		end
	end
	return nil
end

function testprojects.homeOf(reg: Registry, path: string): string
	for _, p in reg.projects do
		if string.sub(path, 1, #p.root + 1) == p.root .. "/" then
			return p.home
		end
	end
	return "."
end

function testprojects.promotedDir(reg: Registry, root: string, id: string): string
	local home = testprojects.homeOf(reg, `{root}/{id}`)
	return if home == "." then `tests/acceptance/{id}` else `{home}/tests/acceptance/{id}`
end

function testprojects.acceptanceRoots(reg: Registry): { string }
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

function testprojects.folderOf(root: string): string?
	if root == testprojects.ROOT_TRACKER or root == testprojects.LEGACY then
		return nil
	end
	return string.match(root, "^%.trackers/([^/]+)$") or string.match(root, "^([^/]+)/%.tracker$")
end

function testprojects.inDir(reg: Registry, dir: string): Project?
	local norm = if dir == "." then "" else dir
	for _, p in reg.projects do
		if
			p.root ~= testprojects.LEGACY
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
	return testprojects.rootProject(reg)
end

function testprojects.named(reg: Registry, name: string): Project?
	for _, p in reg.projects do
		if p.name == name then
			return p
		end
	end
	return nil
end

local cache: { [string]: Registry } = {}

function testprojects.load(dir: string?, fresh: boolean?): Registry
	local base = dir or "."
	local hit = if fresh then nil else cache[base]
	if hit then
		return hit
	end
	local path = `{base}/{testprojects.FILE}`
	if not fs.isFile(path) then
		error(`no {testprojects.FILE} in {base}: the tracker refuses to guess the project roots`, 0)
	end
	local parsed, err = testprojects.parse(fs.readFile(path))
	if not parsed then
		error(err, 0)
	end
	local reg: Registry = parsed
	cache[base] = reg
	return reg
end

return testprojects
