--!strict
-- Skill folders and their links (c0115). z-nile's skills live in z-nile/skills/<name>/SKILL.md and a project's own
-- in <project>/skills/<name>/SKILL.md (the project's name in z-nile/projects.toml); the harnesses find each through
-- .claude/skills/<name>, a committed relative link to the real folder (../../<folder>/<name>). `plan` and `diff` are
-- pure; `load` only reads, and `apply` writes the links. The one reader of the skill folders (lesson
-- zz-arch/one-reader-per-format): lessons.luau and the prompt take their folders from `skills.folders`.
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("./projects")
local serde = require("@lune/serde")

local skills = {}

skills.LINKS = ".claude/skills"
skills.AGENTS_DIR = ".agents"
skills.AGENTS_MANIFEST = ".agents/skills.json"
skills.ZNILE = "z-nile"
-- The skills a raft's prompt names from z-nile, in this order; the raft's project's own skills follow (c0115).
-- The prompt gives each path and when to read it. It does not paste the file.
skills.INLINED = { "zz-execute", "zz-rules", "zz-arch", "zz-test", "zz-review" }

-- One folder of skills: the project it belongs to and its repo-relative path ("z-nile/skills").
export type Folder = { project: string, path: string }
-- One entry found in a folder: its folder name and its SKILL.md text (nil when it has none).
export type Entry = { name: string, text: string? }
export type Found = { folder: Folder, entries: { Entry } }
-- A skill: its name, its project and its real folder ("z-nile/skills/zz-test").
-- `extends` (c0184) is the name of the skill whose rules this one defers to: a raft prompt inlines it after the project's own.
export type Skill = { name: string, project: string, dir: string, extends: string? }
-- What .claude/skills holds: per entry name, the link's target, or false for anything that is not a link.
export type Present = { [string]: string | false }

-- Every project's skills folder, z-nile's first: "<home>/skills" for each project of the registry, its home being the
-- folder that holds its root (`pickman/` for `pickman/.tracker`, c0120), and z-nile's even when the registry does not
-- list it.
function skills.folders(reg: projects.Registry): { Folder }
	local out: { Folder } = { { project = skills.ZNILE, path = `{skills.ZNILE}/skills` } }
	for _, p in reg.projects do
		if p.name ~= skills.ZNILE then
			-- a parsed registry's roots are all `<name>/.tracker` (projects.parse), so every project has a folder
			table.insert(out, { project = p.name, path = `{projects.folderOf(p.root) or p.name}/skills` })
		end
	end
	return out
end

local PLAIN_BAD_START: { [string]: boolean } = {
	["`"] = true,
	["@"] = true,
	["["] = true,
	["{"] = true,
	["*"] = true,
	["&"] = true,
	["!"] = true,
	["|"] = true,
	[">"] = true,
	["%"] = true,
	["#"] = true,
	[","] = true,
	["]"] = true,
	["}"] = true,
}

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^[ \t]+", ""), "[ \t]+$", ""))
end

-- Validates and unquotes a single YAML scalar value from SKILL.md frontmatter. Pure, bounded loops only.
local function parseYamlScalar(key: string, rawVal: string): (string?, string?)
	local first = string.sub(rawVal, 1, 1)
	if first == "'" then
		if #rawVal < 2 or string.sub(rawVal, #rawVal, #rawVal) ~= "'" then
			return nil, `unclosed single-quoted YAML value for {key}`
		end
		local inner = string.sub(rawVal, 2, #rawVal - 1)
		local stripped = string.gsub(inner, "''", "")
		if string.find(stripped, "'", 1, true) ~= nil then
			return nil, `unescaped single quote in YAML value for {key}`
		end
		return (string.gsub(inner, "''", "'")), nil
	elseif first == '"' then
		if #rawVal < 2 or string.sub(rawVal, #rawVal, #rawVal) ~= '"' then
			return nil, `unclosed double-quoted YAML value for {key}`
		end
		local inner = string.sub(rawVal, 2, #rawVal - 1)
		local trailing = string.match(inner, "(\\*)$") or ""
		if #trailing % 2 == 1 then
			return nil, `unclosed double-quoted YAML value for {key}`
		end
		local escaped = false
		for i = 1, #inner do
			local ch = string.sub(inner, i, i)
			if ch == "\\" then
				escaped = not escaped
			elseif ch == '"' then
				if not escaped then
					return nil, `unescaped double quote in YAML value for {key}`
				end
				escaped = false
			else
				escaped = false
			end
		end
		local unescaped = string.gsub(inner, '\\(["\\])', "%1")
		return unescaped, nil
	elseif PLAIN_BAD_START[first] then
		return nil, `unquoted YAML value for {key} starts with reserved indicator '{first}' (quote the value)`
	elseif
		(first == "-" or first == "?" or first == ":")
		and (#rawVal == 1 or string.sub(rawVal, 2, 2) == " " or string.sub(rawVal, 2, 2) == "\t")
	then
		return nil, `unquoted YAML value for {key} starts with indicator '{first}' (quote the value)`
	end
	return rawVal, nil
end

-- Validates a SKILL.md YAML frontmatter block and returns its key->scalar map or a problem message. Pure.
local function parseFrontmatter(text: string): ({ [string]: string }?, string?)
	local norm = (string.gsub(text, "\r\n", "\n"))
	local front = string.match(norm, "^%-%-%-\n(.-)\n%-%-%-\n")
		or string.match(norm, "^%-%-%-\n(.-)\n%-%-%-$")
	if front == nil then
		return nil, "missing or unclosed YAML frontmatter"
	end
	local values: { [string]: string } = {}
	local seen: { [string]: boolean } = {}
	local allowIndented = false
	for line in string.gmatch(front .. "\n", "([^\n]*)\n") do
		local stripped = trim(line)
		if stripped == "" or string.sub(stripped, 1, 1) == "#" then
			continue
		end
		if string.match(line, "^[ \t]+") then
			if not allowIndented then
				return nil, `unexpected indented YAML frontmatter line: {stripped}`
			end
			continue
		end
		local key, rawVal = string.match(line, "^([A-Za-z0-9_%-]+):%s*(.-)%s*$")
		if key == nil or rawVal == nil then
			return nil, `invalid YAML frontmatter line: {stripped}`
		end
		if seen[key] then
			return nil, `duplicate YAML frontmatter key {key}`
		end
		seen[key] = true
		if rawVal == "" or string.match(rawVal, "^[|>][%+%-]?$") ~= nil then
			allowIndented = true
		else
			allowIndented = false
			local parsed, err = parseYamlScalar(key, rawVal)
			if err ~= nil then
				return nil, err
			end
			values[key] = parsed :: string
		end
	end
	return values, nil
end

-- The value of `key:` in a SKILL.md's frontmatter, or nil.
local function frontValue(text: string, key: string): string?
	local norm = (string.gsub(text, "\r\n", "\n"))
	local front = string.match(norm, "^%-%-%-\n(.-)\n%-%-%-\n")
		or string.match(norm, "^%-%-%-\n(.-)\n%-%-%-$")
		or string.match(norm, "^%-%-%-\n(.-)\n%-%-%-")
	if not front then
		return nil
	end
	for line in string.gmatch(front, "[^\n]+") do
		local v = string.match(line, `^{key}:%s*(.-)%s*$`)
		if v then
			local parsed, err = parseYamlScalar(key, v)
			if err == nil and parsed ~= nil then
				return parsed
			end
			return v
		end
	end
	return nil
end

-- The `name:` of a SKILL.md's frontmatter, or nil.
function skills.frontName(text: string): string?
	return frontValue(text, "name")
end

local function starts(s: string, prefix: string): boolean
	return string.sub(s, 1, #prefix) == prefix
end

-- The skills of the folders found, and every problem with them. Pure. A skill with a problem is left out.
function skills.plan(found: { Found }): ({ Skill }, { string })
	local out: { Skill } = {}
	local problems: { string } = {}
	local where: { [string]: string } = {}
	for _, f in found do
		for _, e in f.entries do
			local dir = `{f.folder.path}/{e.name}`
			if not e.text then
				table.insert(problems, `{dir}: no SKILL.md`)
				continue
			end
			local fields, fmErr = parseFrontmatter(e.text :: string)
			if fmErr ~= nil then
				table.insert(problems, `{dir}/SKILL.md: {fmErr}`)
				continue
			end
			local front = (fields :: { [string]: string }).name
			if front ~= e.name then
				table.insert(
					problems,
					`{dir}/SKILL.md: its name: is {front or "missing"}, not its folder's name {e.name}`
				)
				continue
			end
			local zn = starts(e.name, "z-") or starts(e.name, "zz-")
			if f.folder.project == skills.ZNILE and not zn then
				table.insert(
					problems,
					`{dir}: a z-nile skill is named z-… (the pipeline) or zz-… (inside a step)`
				)
				continue
			elseif f.folder.project ~= skills.ZNILE and zn then
				table.insert(
					problems,
					`{dir}: the z- and zz- prefixes are z-nile's; a {f.folder.project} skill is named {f.folder.project}-…`
				)
				continue
			elseif f.folder.project ~= skills.ZNILE and not starts(e.name, f.folder.project .. "-") then
				table.insert(problems, `{dir}: a {f.folder.project} skill is named {f.folder.project}-…`)
				continue
			end
			if where[e.name] then
				table.insert(problems, `skill {e.name} is in two folders: {where[e.name]} and {dir}`)
				continue
			end
			where[e.name] = dir
			table.insert(out, {
				name = e.name,
				project = f.folder.project,
				dir = dir,
				extends = (fields :: { [string]: string }).extends,
			})
		end
	end
	table.sort(out, function(a, b)
		return a.name < b.name
	end)
	-- a skill that extends another names a skill that is there, not itself and not itself an extender (one level), and a
	-- z-nile skill extends nothing (c0184)
	local extOf: { [string]: string } = {}
	for _, sk in out do
		if sk.extends then
			extOf[sk.name] = sk.extends
		end
	end
	local kept: { Skill } = {}
	for _, sk in out do
		local base = sk.extends
		local why: string? = nil
		if base then
			if sk.project == skills.ZNILE then
				why = "a z-nile skill extends nothing"
			elseif base == sk.name or not where[base] then
				why = `extends {base}, which is no other skill`
			elseif extOf[base] then
				why = `extends {base}, which itself extends {extOf[base]}: one level only`
			end
		end
		if why then
			table.insert(problems, `{sk.dir}/SKILL.md: {why}`)
		else
			table.insert(kept, sk)
		end
	end
	return kept, problems
end

-- The names of the skills the project's skills extend (c0184): the rules they defer to, which a raft's prompt carries
-- with its own (its skills, and their lessons). Pure.
function skills.bases(list: { Skill }, project: string?): { [string]: boolean }
	local out: { [string]: boolean } = {}
	for _, sk in list do
		if sk.project == project and project ~= skills.ZNILE and sk.extends then
			out[sk.extends] = true
		end
	end
	return out
end

-- The SKILL.md files a raft's prompt names, real paths (c0115): z-nile's `INLINED`, then every skill of the raft's
-- project (none more for z-nile's own rafts), then each skill those extend (c0184), once each. Pure. The prompt
-- links these paths; it does not paste them.
function skills.inlined(list: { Skill }, project: string?): { string }
	local byName: { [string]: Skill } = {}
	for _, sk in list do
		byName[sk.name] = sk
	end
	local out: { string } = {}
	local seen: { [string]: boolean } = {}
	local function add(name: string, fallback: string)
		if seen[name] then
			return
		end
		seen[name] = true
		local sk = byName[name]
		table.insert(out, if sk then `{sk.dir}/SKILL.md` else fallback)
	end
	for _, name in skills.INLINED do
		add(name, `{skills.ZNILE}/skills/{name}/SKILL.md`)
	end
	if project and project ~= skills.ZNILE then
		for _, sk in list do
			if sk.project == project then
				add(sk.name, "")
			end
		end
		local bases = skills.bases(list, project)
		for _, sk in list do
			if bases[sk.name] then
				add(sk.name, "")
			end
		end
	end
	return out
end

-- The relative target of a skill's link in .claude/skills.
function skills.target(s: Skill): string
	return `../../{s.dir}`
end

-- What is wrong with .claude/skills for these skills. Pure; an empty list means it is exactly one link per skill.
function skills.diff(list: { Skill }, present: Present): { string }
	local problems: { string } = {}
	local want: { [string]: string } = {}
	for _, s in list do
		want[s.name] = skills.target(s)
	end
	local names: { string } = {}
	for name in want do
		table.insert(names, name)
	end
	for name in present do
		if not want[name] then
			table.insert(names, name)
		end
	end
	table.sort(names)
	for _, name in names do
		local path = `{skills.LINKS}/{name}`
		local have, target = present[name], want[name]
		if have == false then
			table.insert(
				problems,
				if target
					then `{path}: not a link (it must be a link to {target})`
					else `{path}: not a link, and no skill folder has that name (move what it holds, then remove it)`
			)
		elseif not target then
			table.insert(problems, `{path}: no skill folder of that name (remove it)`)
		elseif have == nil then
			table.insert(problems, `{path}: missing (a link to {target})`)
		elseif have ~= target then
			table.insert(problems, `{path}: links to {have}, not {target}`)
		end
	end
	return problems
end

local function readlink(path: string): string | false
	local r = process.exec("readlink", { path })
	if not r.ok then
		return false
	end
	return (string.gsub(r.stdout, "\n$", ""))
end

-- Batched readlink across many paths in one perl process (O(1) subprocesses); falls back to per-path readlink if perl
-- is unavailable. Returns target string for symlinks, false otherwise.
function skills.readlinkMany(paths: { string }): { [string]: string | false }
	local out: { [string]: string | false } = {}
	if #paths == 0 then
		return out
	end
	local args: { string } = {
		"-e",
		'for my $p (@ARGV) { my $t = readlink($p); print defined($t) ? "L$t\\0" : "N\\0"; }',
		"--",
	}
	for _, p in paths do
		table.insert(args, p)
	end
	local r = process.exec("perl", args)
	if r.ok then
		local parts = string.split(r.stdout, "\0")
		if #parts >= #paths then
			for i, p in paths do
				local part = parts[i]
				if string.sub(part, 1, 1) == "L" then
					out[p] = string.sub(part, 2)
				else
					out[p] = false
				end
			end
			return out
		end
	end
	for _, p in paths do
		out[p] = readlink(p)
	end
	return out
end

-- Canonical `.agents/skills.json` manifest (Antigravity schema) in `skills.folders(registry)` order. Pure.
function skills.agentsManifest(folders: { Folder }): string
	if #folders == 0 then
		return '{\n  "entries": []\n}\n'
	end
	local lines: { string } = { "{", '  "entries": [' }
	for i, folder in folders do
		local comma = if i < #folders then "," else ""
		table.insert(lines, '    { "path": ' .. serde.encode("json", folder.path) .. " }" .. comma)
	end
	table.insert(lines, "  ]")
	table.insert(lines, "}")
	return table.concat(lines, "\n") .. "\n"
end

local function isArrayTable(v: any): boolean
	if type(v) ~= "table" then
		return false
	end
	local count = 0
	for k in v do
		if type(k) ~= "number" or k < 1 or k ~= math.floor(k) then
			return false
		end
		count += 1
	end
	for i = 1, count do
		if v[i] == nil then
			return false
		end
	end
	return true
end

-- What is wrong with `.agents/skills.json` for these folders. Pure; empty when valid.
function skills.diffAgentsManifest(folders: { Folder }, actual: string?): { string }
	if actual == nil then
		return { `{skills.AGENTS_MANIFEST}: missing` }
	end
	local ok, decoded = pcall(function(): any
		return serde.decode("json", actual)
	end)
	if not ok or type(decoded) ~= "table" then
		return { `{skills.AGENTS_MANIFEST}: invalid JSON` }
	end
	local tbl = decoded :: { [any]: any }
	if tbl[1] ~= nil then
		return { `{skills.AGENTS_MANIFEST}: invalid JSON` }
	end
	local problems: { string } = {}
	local extraKeys: { string } = {}
	for k in tbl do
		if k ~= "entries" then
			table.insert(extraKeys, tostring(k))
		end
	end
	table.sort(extraKeys)
	for _, k in extraKeys do
		table.insert(problems, `{skills.AGENTS_MANIFEST}: unexpected key {k}`)
	end
	local entries = tbl.entries
	if not isArrayTable(entries) then
		table.insert(problems, `{skills.AGENTS_MANIFEST}: missing or invalid entries array`)
		return problems
	end
	local seen: { [string]: boolean } = {}
	local gotPaths: { string } = {}
	local hadEntryError = false
	for i, entry in entries :: { any } do
		if
			type(entry) ~= "table"
			or (entry :: { [any]: any })[1] ~= nil
			or type((entry :: { [string]: any }).path) ~= "string"
			or (entry :: { [string]: any }).path == ""
		then
			table.insert(
				problems,
				`{skills.AGENTS_MANIFEST}: entries[{i}] must be an object with a string path`
			)
			hadEntryError = true
			continue
		end
		local p = (entry :: { [string]: any }).path :: string
		if seen[p] then
			table.insert(problems, `{skills.AGENTS_MANIFEST}: duplicate entry {p}`)
			hadEntryError = true
		else
			seen[p] = true
			table.insert(gotPaths, p)
		end
	end
	local wantSet: { [string]: boolean } = {}
	local wantPaths: { string } = {}
	for _, f in folders do
		wantSet[f.path] = true
		table.insert(wantPaths, f.path)
	end
	local hadSetMismatch = false
	for _, p in wantPaths do
		if not seen[p] then
			table.insert(problems, `{skills.AGENTS_MANIFEST}: missing entry {p}`)
			hadSetMismatch = true
		end
	end
	for _, p in gotPaths do
		if not wantSet[p] then
			table.insert(problems, `{skills.AGENTS_MANIFEST}: unexpected entry {p}`)
			hadSetMismatch = true
		end
	end
	if not hadEntryError and not hadSetMismatch and #gotPaths == #wantPaths then
		for i = 1, #wantPaths do
			if gotPaths[i] ~= wantPaths[i] then
				table.insert(
					problems,
					`{skills.AGENTS_MANIFEST}: entries out of order (expected {table.concat(wantPaths, ", ")})`
				)
				break
			end
		end
	end
	return problems
end

-- `.claude`, `.claude/skills`, `.agents` and `.agents/skills.json` must be real entries of the repository: a link
-- there would make `skills` read or write outside it. fs.isDir follows links, so this asks readlinkMany. Only reads.
function skills.linkedParents(root: string): { string }
	local rels = { ".claude", skills.LINKS, skills.AGENTS_DIR, skills.AGENTS_MANIFEST }
	local fulls: { string } = {}
	for _, rel in rels do
		table.insert(fulls, `{root}/{rel}`)
	end
	local linked = skills.readlinkMany(fulls)
	local out: { string } = {}
	for i, rel in rels do
		local target = linked[fulls[i]]
		if target then
			if rel == skills.AGENTS_MANIFEST then
				table.insert(
					out,
					`{rel}: a link (to {target}), not a file of this repository; make it a real file`
				)
			else
				table.insert(
					out,
					`{rel}: a link (to {target}), not a folder of this repository; make it a real folder`
				)
			end
		end
	end
	return out
end

-- Reads every skills folder of `root`'s registry and what `root`/.claude/skills holds. Only reads.
function skills.load(root: string): ({ Found }, Present)
	local ok, reg = pcall(projects.load, root)
	if not ok then
		error(`skills: {reg}`, 0) -- a missing or bad registry refuses (c0114): never guess the skills folders
	end
	local registry: projects.Registry = reg :: projects.Registry
	local found: { Found } = {}
	for _, folder in skills.folders(registry) do
		local base = `{root}/{folder.path}`
		local entries: { Entry } = {}
		if fs.isDir(base) then
			local names = fs.readDir(base)
			table.sort(names)
			for _, name in names do
				if string.sub(name, 1, 1) ~= "." and fs.isDir(`{base}/{name}`) then
					local file = `{base}/{name}/SKILL.md`
					table.insert(
						entries,
						{ name = name, text = if fs.isFile(file) then fs.readFile(file) else nil }
					)
				end
			end
		end
		table.insert(found, { folder = folder, entries = entries })
	end
	local present: Present = {}
	local links = `{root}/{skills.LINKS}`
	if fs.isDir(links) then
		local names = fs.readDir(links)
		local fulls: { string } = {}
		for _, name in names do
			table.insert(fulls, `{links}/{name}`)
		end
		local targets = skills.readlinkMany(fulls)
		for i, name in names do
			present[name] = targets[fulls[i]]
		end
	end
	return found, present
end

-- Reads `.agents/skills.json` under `root`. Refuses when it is a directory instead of a file.
function skills.readAgentsManifest(root: string): (string?, string?)
	local path = `{root}/{skills.AGENTS_MANIFEST}`
	if fs.isDir(path) then
		return nil, `{skills.AGENTS_MANIFEST}: is a directory, not a file`
	end
	if fs.isFile(path) then
		return fs.readFile(path), nil
	end
	return nil, nil
end

-- Every tracked path under .claude/skills that is not a plain link one level deep, or tracked `.agents` / symlinked
-- `.agents/skills.json`.
function skills.trackedNonLinks(root: string): { string }
	local r = process.exec("git", {
		"-C",
		root,
		"ls-files",
		"-s",
		"--",
		".claude",
		skills.LINKS,
		skills.AGENTS_DIR,
		skills.AGENTS_MANIFEST,
	})
	local out: { string } = {}
	if not r.ok then
		return out
	end
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local mode, path = string.match(line, "^(%d+) %x+ %d+\t(.+)$")
		if not mode or not path then
			continue
		end
		if path == ".claude" or path == skills.LINKS or path == skills.AGENTS_DIR then
			table.insert(out, `{path}: tracked itself (mode {mode}); it must be a real folder`)
		elseif path == skills.AGENTS_MANIFEST then
			if mode == "120000" then
				table.insert(out, `{path}: tracked as a link (mode {mode}), not a regular file`)
			elseif mode ~= "100644" and mode ~= "100755" then
				table.insert(out, `{path}: tracked with mode {mode}, not a regular file`)
			end
		elseif string.sub(path, 1, #skills.LINKS + 1) == skills.LINKS .. "/" then
			local rest = string.sub(path, #skills.LINKS + 2)
			if mode ~= "120000" then
				table.insert(out, `{path}: tracked as a file (mode {mode}), not a link`)
			elseif string.find(rest, "/", 1, true) then
				table.insert(
					out,
					`{path}: a link inside a skill's entry; only one link per skill, at {skills.LINKS}/<name>`
				)
			end
		end
	end
	return out
end

-- Writes `.agents/skills.json` under `root` for `folders`. Idempotent; refuses linked parents or a directory at the
-- manifest path.
function skills.applyAgents(root: string, folders: { Folder }): ({ string }, { string })
	local refused = skills.linkedParents(root)
	if #refused > 0 then
		return {}, refused
	end
	local path = `{root}/{skills.AGENTS_MANIFEST}`
	if fs.isDir(path) then
		return {}, { `{skills.AGENTS_MANIFEST}: is a directory, not a file` }
	end
	local want = skills.agentsManifest(folders)
	if fs.isFile(path) and fs.readFile(path) == want then
		return {}, {}
	end
	fs.writeDir(`{root}/{skills.AGENTS_DIR}`)
	fs.writeFile(path, want)
	return { `wrote {skills.AGENTS_MANIFEST}` }, {}
end

-- Unified parity checker for `cmd.skills --check` and `doctor` (zz-arch rule 5). Never follows a linked parent.
function skills.checkRoot(root: string): (number, { string }, { string })
	local found, present = skills.load(root)
	local list, planProblems = skills.plan(found)
	local folders: { Folder } = {}
	for _, f in found do
		table.insert(folders, f.folder)
	end
	local parents = skills.linkedParents(root)
	local parityProblems = table.clone(parents)
	if #parents == 0 then
		for _, p in skills.diff(list, present) do
			table.insert(parityProblems, p)
		end
		local actual, readErr = skills.readAgentsManifest(root)
		if readErr ~= nil then
			table.insert(parityProblems, readErr)
		else
			for _, p in skills.diffAgentsManifest(folders, actual) do
				table.insert(parityProblems, p)
			end
		end
	end
	for _, p in skills.trackedNonLinks(root) do
		table.insert(parityProblems, p)
	end
	return #list, planProblems, parityProblems
end

-- Writes .claude/skills under `root` as one link per skill: removes every link that is wrong or extra and makes
-- every missing one. Refuses (returns the problems, writing nothing) when an entry there is not a link.
function skills.apply(root: string, list: { Skill }, present: Present): ({ string }, { string })
	local links = `{root}/{skills.LINKS}`
	local refused: { string } = skills.linkedParents(root)
	if #refused > 0 then
		return {}, refused
	end
	for name, have in present do
		if have == false then
			table.insert(
				refused,
				`{skills.LINKS}/{name}: not a link; move what it holds into the skill's real folder and remove it`
			)
		end
	end
	if #refused > 0 then
		table.sort(refused)
		return {}, refused
	end
	local want: { [string]: string } = {}
	for _, s in list do
		want[s.name] = skills.target(s)
	end
	local done: { string } = {}
	for name, have in present do
		if want[name] ~= have then
			local r = process.exec("rm", { "-f", `{links}/{name}` })
			if not r.ok then
				error(`could not remove {skills.LINKS}/{name}: {r.stderr}`)
			end
			table.insert(done, `removed {skills.LINKS}/{name}`)
		end
	end
	fs.writeDir(links)
	for _, s in list do
		if present[s.name] ~= want[s.name] then
			local r = process.exec("ln", { "-s", want[s.name], `{links}/{s.name}` })
			if not r.ok then
				error(`could not link {skills.LINKS}/{s.name}: {r.stderr}`)
			end
			table.insert(done, `linked {skills.LINKS}/{s.name} -> {want[s.name]}`)
		end
	end
	table.sort(done)
	return done, {}
end

-- c0436: the two skills renamed for their stage, which keep their old names as one-line alias skills. A lesson id or
-- step in an old record (a harvest ledger, a review) that names the old skill reads as the new one.
skills.MOVED = { ["z-ticket"] = "z-idea", ["z-run"] = "z-code" } :: { [string]: string }

-- A lesson id `<skill>/<slug>` with a moved skill's old name read as its new one; every other id as it is.
function skills.movedId(id: string): string
	local old, slug = string.match(id, "^([^/]+)/(.+)$")
	local new = old and skills.MOVED[old]
	if new then
		return `{new}/{slug}`
	end
	return id
end

-- c0115 rename map: begin (the one place old skill names stay; absence.spec leaves exactly this block out)
-- c0115: the old skill folders a lesson id's first segment may still name, and the skill each was renamed to. Every
-- architecture lesson was the tooling's, so it became zz-arch's.
skills.RENAMED = {
	["make-issue"] = "z-ticket",
	["ticket-prep"] = "z-design",
	["ready-raft"] = "z-ready",
	["launch-raft"] = "z-run",
	["execute-raft"] = "zz-execute",
	["stop-raft"] = "z-stop",
	review = "zz-review",
	tracker = "zz-rules",
	metrics = "zz-stats",
	testing = "zz-test",
	architecture = "zz-arch",
} :: { [string]: string }

-- c0115: the real folder each old skill's path became (`architecture` meant the game's rules: pickman-arch).
skills.RENAMED_PATH = {
	["make-issue"] = "z-nile/skills/z-ticket",
	["ticket-prep"] = "z-nile/skills/z-design",
	["ready-raft"] = "z-nile/skills/z-ready",
	["launch-raft"] = "z-nile/skills/z-run",
	["execute-raft"] = "z-nile/skills/zz-execute",
	["stop-raft"] = "z-nile/skills/z-stop",
	review = "z-nile/skills/zz-review",
	tracker = "z-nile/skills/zz-rules",
	metrics = "z-nile/skills/zz-stats",
	testing = "z-nile/skills/zz-test",
	architecture = "pickman/skills/pickman-arch",
} :: { [string]: string }
-- The six old names that are only ever skill names, and the five ordinary words that name one only as "<word> skill".
skills.HYPHENATED = { "make-issue", "ticket-prep", "ready-raft", "launch-raft", "execute-raft", "stop-raft" }
skills.WORDS = { "review", "tracker", "metrics", "testing", "architecture" }
-- c0115's freeze mark (G14): a file the move takes away, so the freeze is on while origin/main still holds it.
skills.MOVE_MARK = ".claude/skills/testing/SKILL.md"
-- c0115 rename map: end

-- One old lesson id found in prose: its span, its old and new skill, and its slug (its renamed lesson exists).
export type OldId = { from: number, to: number, old: string, new: string, slug: string }

-- Every lesson that exists in `root`'s skills folders, as "<skill>/<slug>". Only reads.
function skills.lessonIndex(root: string): { [string]: boolean }
	local out: { [string]: boolean } = {}
	local ok, reg = pcall(projects.load, root)
	if not ok then
		error(`skills: {reg}`, 0)
	end
	for _, folder in skills.folders(reg :: projects.Registry) do
		local base = `{root}/{folder.path}`
		if fs.isDir(base) then
			for _, skill in fs.readDir(base) do
				local dir = `{base}/{skill}/lessons`
				if fs.isDir(`{base}/{skill}`) and fs.isDir(dir) then
					for _, name in fs.readDir(dir) do
						local slug = string.match(name, "^(.+)%.md$")
						if slug and string.sub(name, 1, 1) ~= "." then
							out[`{skill}/{slug}`] = true
						end
					end
				end
			end
		end
	end
	return out
end

local function nameChar(c: string): boolean
	return c ~= "" and string.match(c, "[%w_%-]") ~= nil
end

-- The prose old-id rule (c0115 §5): a token `<old>/<slug>`, with <old> a key of RENAMED, not after a name character,
-- `/` or `.`, counts only where its renamed lesson `<new>/<slug>` exists, so look-alike paths (tracker/next,
-- scripts/tracker/x, review/x) never count. It covers all text but a ledger's parsed ids, which lessons.ledgerOldIds
-- reads through lessons.parseHarvest, the format's one reader (the rename script, AC4 and AC5 all call these). Pure.
function skills.oldLessonIds(text: string, existing: { [string]: boolean }): { OldId }
	local out: { OldId } = {}
	for old, new in skills.RENAMED do
		local pos = 1
		while true do
			local a, b = string.find(text, old .. "/", pos, true)
			if not a then
				break
			end
			pos = (b :: number) + 1
			local prev = string.sub(text, (a :: number) - 1, (a :: number) - 1)
			local slug = string.match(string.sub(text, (b :: number) + 1), "^([%w][%w%-]*)")
			if slug and not nameChar(prev) and prev ~= "/" and prev ~= "." then
				local target = skills.MOVED[new] or new -- c0436: the oldest name became z-ticket, which became z-idea
				local known = existing[`{target}/{slug}`] == true
				if known then
					table.insert(out, {
						from = a :: number,
						to = (b :: number) + #slug,
						old = old,
						new = target,
						slug = slug,
					})
				end
			end
		end
	end
	table.sort(out, function(x, y)
		return x.from < y.from
	end)
	return out
end

-- `text` (prose) with every old id whose renamed lesson exists renamed, and the count.
function skills.renameLessonIds(text: string, existing: { [string]: boolean }): (string, number)
	local parts: { string } = {}
	local last, n = 1, 0
	for _, id in skills.oldLessonIds(text, existing) do
		table.insert(parts, string.sub(text, last, id.from - 1))
		table.insert(parts, `{id.new}/{id.slug}`)
		last = id.to + 1
		n += 1
	end
	table.insert(parts, string.sub(text, last))
	return table.concat(parts), n
end

-- One old skill name found in a text: its span, the form it takes, and what replaces it.
export type OldName = { from: number, to: number, form: string, new: string }

-- The one old-name rule (c0115 §8; AC4 checks with it and the rename script renames lesson bodies with it). The
-- forms: a path through `.claude/skills/<old>`; a hyphenated name, bare or as a /command (not after a name character
-- or `.`, and not a promoted spec's file name `<old>.spec…`); "`<word>` skill" and "<word> skill" for the ordinary
-- words. Overlaps keep the earliest, longest match. Pure; sorted by position.
function skills.oldNames(text: string): { OldName }
	local found: { OldName } = {}
	local function each(needle: string, ok: (number, number) -> boolean, new: string)
		local pos = 1
		while true do
			local a, b = string.find(text, needle, pos, true)
			if not a then
				return
			end
			pos = (b :: number) + 1
			if ok(a :: number, b :: number) then
				table.insert(found, { from = a :: number, to = b :: number, form = needle, new = new })
			end
		end
	end
	local function before(a: number): string
		return string.sub(text, a - 1, a - 1)
	end
	local function after(b: number): string
		return string.sub(text, b + 1, b + 1)
	end
	for old, path in skills.RENAMED_PATH do
		each(`.claude/skills/{old}`, function(_, b)
			return not nameChar(after(b))
		end, path)
	end
	for _, old in skills.HYPHENATED do
		each(old, function(a, b)
			local prev = before(a)
			return not nameChar(prev)
				and prev ~= "."
				and not nameChar(after(b))
				and string.sub(text, b + 1, b + 5) ~= ".spec"
		end, skills.RENAMED[old])
	end
	for _, old in skills.WORDS do
		local new = string.match(skills.RENAMED_PATH[old], "[^/]+$") :: string
		each(`\`{old}\` skill`, function()
			return true
		end, `\`{new}\` skill`)
		each(`{old} skill`, function(a)
			local prev = before(a)
			return not nameChar(prev) and prev ~= "`"
		end, `{new} skill`)
	end
	table.sort(found, function(x, y)
		if x.from ~= y.from then
			return x.from < y.from
		end
		return x.to > y.to
	end)
	local out: { OldName } = {}
	local last = 0
	for _, f in found do
		if f.from > last then
			table.insert(out, f)
			last = f.to
		end
	end
	return out
end

-- `text` with every old skill name replaced by its new one, and the count.
function skills.renameOldNames(text: string): (string, number)
	local parts: { string } = {}
	local last = 1
	local found = skills.oldNames(text)
	for _, f in found do
		table.insert(parts, string.sub(text, last, f.from - 1))
		table.insert(parts, f.new)
		last = f.to + 1
	end
	table.insert(parts, string.sub(text, last))
	return table.concat(parts), #found
end

return skills
