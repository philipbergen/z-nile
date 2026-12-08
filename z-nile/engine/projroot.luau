--!strict
-- Shared tracker CLI helpers (projroot), split from z-nile/engine/main.luau (c0441).
local cliLib = require("./cli")
local fs = require("@lune/fs")
local gitroot = require("./gitroot")
local projects = require("./projects")
local tributaries = require("./tributaries")

local projroot = {}

-- The project a command works in (c0114, decided with the user: "The directory gives the project unless it's given,
-- so at root without project=fail, deduce from PWD with --project override"): the one `--project <name>` names,
-- else the one whose folder holds the directory ./zn was run from. Anywhere else (the checkout's root, or a folder no
-- project holds) the command refuses and names --project. Pickman has no folder before c0120, so its work always
-- passes --project pickman until then. Returns the project's root.
function projroot.projectRoot(opts: { [string]: { string } }, what: string): string
	local reg = projects.load()
	local names: { string } = {}
	for _, q in reg.projects do
		table.insert(names, q.name)
	end
	local list = table.concat(names, ", ")
	local name = opts["--project"] and opts["--project"][1]
	if name then
		local p = projects.named(reg, name)
		if not p then
			cliLib.fail(`--project {name}: not a project in {projects.FILE} ({list})`)
		end
		return (p :: projects.Project).root
	end
	local here = gitroot.hereDir()
	local p = projects.inDir(reg, here)
	if p then
		return p.root
	end
	local where = if here == "" then "the checkout's root" else here
	return cliLib.fail(
		`{what}: no project holds {where}: run it in a project's folder or pass --project <name> ({list})`
	)
end

-- Prints every item it can read, both copies of a duplicated id included, then fails on the problems that stop
-- store.find (c0880): the other commands refuse such a tree, so `list` says where the trouble is.
-- The project `list` shows (c0114): --project's, else the one whose folder holds the directory ./zn was run from;
-- nil (every project) at the checkout's root or in a folder no project holds. Decided with the user (2026-10-21):
-- "list shows all projects": only the commands that create an item, and so must choose its project, refuse there; reading needs none.
function projroot.listedRoot(opts: { [string]: { string } }): string?
	if opts["--project"] then
		return projroot.projectRoot(opts, "list")
	end
	local here = gitroot.hereDir()
	if here == "" then
		return nil
	end
	local p = projects.inDir(projects.load(), here)
	return if p then p.root else nil
end

-- f0422: the tributary names `list` knows for the roots it shows: each root's defined ones in order, then the two
-- implicit ones. A tributaries.toml that does not read fails, naming the file.
function projroot.listTributaries(only: string?): { string }
	local roots: { string } = if only then { only } else projects.roots(projects.load())
	local names: { string } = {}
	for _, root in roots do
		local path = tributaries.pathOf(root)
		if fs.isFile(path) then
			local list, problem = tributaries.parse(fs.readFile(path))
			if not list then
				cliLib.fail(`list: {path}: {problem}`)
			end
			for _, tr in list :: { tributaries.Tributary } do
				if not table.find(names, tr.name) then
					table.insert(names, tr.name)
				end
			end
		end
	end
	table.insert(names, tributaries.UNSORTED)
	table.insert(names, tributaries.EARLIER)
	return names
end

return projroot
