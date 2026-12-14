--!strict
-- Shared tracker CLI helpers (promoted), split from z-nile/engine/main.luau (c0441).
local fs = require("@lune/fs")
local projects = require("./projects")
local sh = require("../lib/sh")
local store = require("./store")

local promotedLib = {}

-- The project home of an item (c0120): where its check.sh runs and its specs are promoted to, from the working
-- tree's registry; "." for the root's project.
function promotedLib.homeOf(item: store.Item): string
	return projects.homeOf(projects.load(), item.dir)
end

-- `<home>/<rel>`, or `<rel>` for the root's home.
function promotedLib.inHome(home: string, rel: string): string
	return if home == "." then rel else `{home}/{rel}`
end

-- Where a member's acceptance specs are promoted to: its project's tests/acceptance/<id> (c0120).
function promotedLib.promotedDir(m: store.Item): string
	return projects.promotedDir(projects.load(), m.root, m.id)
end

-- Copy each member's acceptance specs into its project's tests/acceptance/<id>, run `check`, then remove the
-- copies. Returns check's result. Used by `done` (for real) and `promote-check` (dry run). `check` gets the copied
-- spec paths, repo-relative.
-- The issues whose specs a promotion covers: a raft's members, or an issue by itself (c0116: z-design checks an
-- issue's promotion before it has a raft).
function promotedLib.promotedItems(item: store.Item): { store.Item }
	return if item.kind == "issue" then { item } else store.members(item.id)
end

-- Structural checks promoted acceptance specs must pass in their project's tests/ (c0120: `home`): type check +
-- meta spec + spec-isolation (+ the specs themselves when `runSpecs`), run from that home (`spec-isolation` always
-- runs from `z-nile/`). `specs` are repo-relative.
function promotedLib.promotedChecks(home: string, specs: { string }, runSpecs: boolean): boolean
	local specIsolation = "tests/acceptance/c0049/spec-isolation.spec.luau"
	local testsDir = promotedLib.inHome(home, "tests")
	local prefix = if home == "." then "" else home .. "/"
	local homeSpecs: { string } = {}
	if runSpecs then
		for _, p in specs do
			if string.sub(p, 1, #prefix) == prefix then
				table.insert(homeSpecs, string.sub(p, #prefix + 1))
			end
		end
	end
	if not fs.isDir(testsDir) and #specs == 0 then
		return true
	end
	local ok = true
	if fs.isDir(testsDir) then
		ok = sh.stream("luau-lsp", {
			"analyze",
			"--base-luaurc=.luaurc",
			"--platform=standard",
			"--ignore=**/.tracker/**",
			"--ignore=**/.trackers/**",
			testsDir,
		})
	end
	local runner = if home == "." and not fs.isFile("tests/run.luau") then "z-nile/tests/run" else "tests/run"
	local toRun: { string } = {}
	local seen: { [string]: boolean } = {}
	local function addRun(s: string)
		if not seen[s] then
			seen[s] = true
			table.insert(toRun, s)
		end
	end
	if home ~= "." or fs.isFile(promotedLib.inHome(home, "tests/meta/architecture.spec.luau")) then
		addRun("tests/meta/architecture.spec.luau")
	end
	if home == "z-nile" then
		addRun(specIsolation)
	end
	for _, s in homeSpecs do
		addRun(s)
	end
	local ran = true
	if #toRun > 0 then
		local args = { "run", runner, "--" }
		for _, s in toRun do
			table.insert(args, s)
		end
		ran = sh.streamIn(home, "lune", args)
	end
	local iso = if home == "z-nile"
		then true
		else sh.streamIn("z-nile", "lune", { "run", "tests/run", "--", specIsolation })
	return ran and iso and ok
end

-- promotedChecks for every home the specs land in (a raft's members share one project, c0114).
function promotedLib.promotedChecksAll(raft: store.Item, specs: { string }, runSpecs: boolean): boolean
	local seen: { [string]: boolean } = {}
	local ok = true
	for _, m in promotedLib.promotedItems(raft) do
		local home = promotedLib.homeOf(m)
		if not seen[home] then
			seen[home] = true
			ok = promotedLib.promotedChecks(home, specs, runSpecs) and ok
		end
	end
	if next(seen) == nil then
		ok = promotedLib.promotedChecks(promotedLib.homeOf(raft), specs, runSpecs)
	end
	return ok
end

return promotedLib
