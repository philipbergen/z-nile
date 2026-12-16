--!strict
-- Which specs does a change affect?
--   lune run z-nile/affected                    -- changes vs origin/main (or main) + working tree
--   lune run z-nile/affected -- --base <ref>    -- changes vs <ref>
--   lune run z-nile/affected -- <file> ...      -- explicit changed files
--   ... --project <name>                         -- that project's specs only, relative to its home
--   ... --static                                 -- print the projects whose static stages the change affects
--                                                -- ("ALL", or one name per line), not the specs
--   ... --touches <folder>                       -- print "yes" when the change touches a path under the folder, else
--                                                -- "no" (the gate's test for z-nile/go, f0424)
--   ... --own-acceptance                         -- also the layer's own sequestered acceptance specs (./zn finish
--                                                -- only: it records them in results.txt; the gate never passes it)
-- Prints one spec path per line (repo-relative; home-relative with --project). Always includes
-- z-nile/tests/acceptance/c0049/spec-isolation.spec.luau when any non-sequestered *.spec.luau changes. Prints
-- nothing when no watch file names a changed path. Never prints "ALL": a full run is --full, not a fallback.
-- On a layer branch (R0010/1/c0010), a change that includes a source file selects that ticket's
-- promoted acceptance specs (tests/acceptance/<id>/) when the ticket has no watch file yet, and only when one of its
-- watch files names the path once the watches exist. On an old raft branch (R####-…), a source change selects that
-- raft's members' promoted ones. A sequestered spec (under a project root: an item's acceptance/ or proofs/) is
-- printed only with --own-acceptance, and then only the current layer's ticket's (every member's on an old raft
-- branch) (d0297): the gate never runs one.

local changes = require("./lib/changed")
local context = require("./lib/context")
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("./engine/projects")
local sel = require("./lib/select")
local stdio = require("@lune/stdio")

local base: string? = nil
local only: string? = nil
local staticOnly = false
local ownAcceptance = false
local touchesList: { string } = {}
local explicit: { string } = {}
local i = 1
local nArgs = #process.args
while i <= nArgs do
	local a = process.args[i]
	if a == "--base" then
		base = process.args[i + 1]
		i += 1
	elseif a == "--static" then
		staticOnly = true
	elseif a == "--touches" then
		i += 1
		local val = process.args[i]
		if not val or val == "" then
			stdio.ewrite("affected: --touches requires a value\n")
			process.exit(2)
		end
		table.insert(touchesList, val)
	elseif a == "--own-acceptance" then
		ownAcceptance = true
	elseif a == "--project" then
		only = process.args[i + 1]
		i += 1
	elseif a ~= "--" and a ~= "--graph-only" then
		-- --graph-only is accepted so older callers still run; the require graph is not read
		table.insert(explicit, a)
	end
	i += 1
end

local reg = projects.load()
if only and not projects.named(reg, only) then
	stdio.ewrite(`affected: no project {only} in {projects.FILE}\n`)
	process.exit(2)
end
local rules = sel.rules(reg)
local files = if #explicit > 0 then explicit else changes.files(base)
if #touchesList > 0 then
	for _, raw in touchesList do
		local clean = string.gsub(raw, "/+$", "")
		if clean ~= "" then
			local prefix = clean .. "/"
			for _, f in files :: { string } do
				if f == clean or string.sub(f, 1, #prefix) == prefix then
					print("yes")
					process.exit(0)
				end
			end
		end
	end
	print("no")
	process.exit(0)
end
if staticOnly then
	local answer = sel.staticProjects(rules, files)
	if answer == "ALL" then
		print("ALL")
	else
		for _, name in answer :: { string } do
			print(name)
		end
	end
	process.exit(0)
end

local built, why = context.build(reg)
if built == nil then
	stdio.ewrite(`affected: {why}\n`)
	process.exit(2)
end
local ctx = built :: sel.Context
ctx.current = context.currentSpecs(".", reg, files)
if ownAcceptance then
	ctx.own = ctx.current
end
local result = sel.affected(ctx, files, only)
-- A deleted spec is a changed path, and the pure selector still names it. There is nothing to run.
local homePrefix = ""
if only then
	local home = (projects.named(reg, only) :: any).home
	homePrefix = if home == "." then "" else home .. "/"
end
for _, s in result :: { string } do
	if fs.isFile(`{homePrefix}{s}`) then
		print(s)
	end
end
