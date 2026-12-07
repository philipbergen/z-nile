--!strict
-- Rewrites watch files naming `z-nile/engine/main.luau` to each spec's exact exercised
-- `z-nile/engine/cmd/<name>.luau` (+ transitive require closure + engine refs) (c0441).
-- Usage: lune run z-nile/watch-trace -- [--dry-run] [--watch <watch-file>]...
local fs = require("@lune/fs")
local graph = require("./lib/graph")
local process = require("@lune/process")
local projects = require("./engine/projects")
local stdio = require("@lune/stdio")
local watch = require("./lib/watch")
local watchrewrite = require("./lib/watchrewrite")

local MAIN_PATH = "z-nile/engine/main.luau"
local TRACE_REL = ".cache/spec-trace-out.tsv"
local TRACE_FILE = `z-nile/{TRACE_REL}`

local function fail(msg: string, code: number?): never
	stdio.ewrite(`watch-trace: {msg}\n`)
	return process.exit(code or 1)
end

local dryRun = false
local explicitWatches: { string } = {}
local pendingWatch = false
for _, arg in process.args do
	if pendingWatch then
		table.insert(explicitWatches, arg)
		pendingWatch = false
	elseif arg == "--" then
		continue
	elseif arg == "--dry-run" then
		dryRun = true
	elseif arg == "--watch" then
		pendingWatch = true
	else
		fail(`unknown argument: {arg}`, 2)
	end
end
if pendingWatch then
	fail("missing value for --watch", 2)
end

local function walkWatches(dir: string, out: { string })
	if not fs.isDir(dir) then
		return
	end
	local entries = fs.readDir(dir)
	table.sort(entries)
	for _, name in entries do
		local p = `{dir}/{name}`
		if fs.isDir(p) then
			walkWatches(p, out)
		elseif watch.isWatch(p) then
			table.insert(out, p)
		end
	end
end

local function coveredSpecs(watchPath: string): { string }
	local out: { string } = {}
	if string.sub(watchPath, -10) == "/watch.txt" then
		local dir = string.sub(watchPath, 1, #watchPath - 10)
		if fs.isDir(dir) then
			for _, name in fs.readDir(dir) do
				if string.sub(name, -10) == ".spec.luau" then
					table.insert(out, `{dir}/{name}`)
				end
			end
		end
	elseif string.sub(watchPath, -10) == ".watch.txt" then
		local spec = string.sub(watchPath, 1, #watchPath - 10) .. ".spec.luau"
		if fs.isFile(spec) then
			table.insert(out, spec)
		end
	end
	table.sort(out)
	return out
end

local targetWatches: { string } = {}
if #explicitWatches > 0 then
	for _, w in explicitWatches do
		if not fs.isFile(w) then
			fail(`watch file does not exist: {w}`)
		end
		table.insert(targetWatches, w)
	end
	table.sort(targetWatches)
else
	local allWatches: { string } = {}
	walkWatches("z-nile/tests", allWatches)
	for _, w in allWatches do
		local parsed, err = watch.parse(fs.readFile(w))
		if not parsed then
			fail(`{w}: {err}`)
		end
		if table.find(parsed :: { string }, MAIN_PATH) ~= nil then
			table.insert(targetWatches, w)
		end
	end
end

if #targetWatches == 0 then
	print("watch-trace: 0 watch files to rewrite")
	process.exit(0)
end

local specsByWatch: { [string]: { string } } = {}
local currentByWatch: { [string]: { string } } = {}
local allSpecsSet: { [string]: boolean } = {}
local allSpecs: { string } = {}
for _, w in targetWatches do
	local parsed, err = watch.parse(fs.readFile(w))
	if not parsed then
		fail(`{w}: {err}`)
	end
	currentByWatch[w] = parsed :: { string }
	local specs = coveredSpecs(w)
	if #specs == 0 then
		fail(`{w} covers no spec files`)
	end
	specsByWatch[w] = specs
	for _, spec in specs do
		if not allSpecsSet[spec] then
			allSpecsSet[spec] = true
			table.insert(allSpecs, spec)
		end
	end
end
table.sort(allSpecs)

local runArgs: { string } = { "run", "tests/run", "--", "--trace-out", TRACE_REL }
for _, spec in allSpecs do
	if string.sub(spec, 1, 7) ~= "z-nile/" then
		fail(`expected spec under z-nile/: {spec}`)
	end
	table.insert(runArgs, string.sub(spec, 8))
end

local ran = process.exec("lune", runArgs, { cwd = "z-nile", stdio = "inherit" })
if not ran.ok then
	if fs.isFile(TRACE_FILE) then
		pcall(fs.removeFile, TRACE_FILE)
	end
	fail(`tests/run failed with exit code {ran.code}; no watch files modified`)
end

if not fs.isFile(TRACE_FILE) then
	fail(`trace output file missing: {TRACE_FILE}`)
end
local traceText = fs.readFile(TRACE_FILE)
pcall(fs.removeFile, TRACE_FILE)

local tracedBySpec, parseErr = watchrewrite.parseTrace(traceText)
if not tracedBySpec then
	fail(`{TRACE_FILE}: {parseErr}`)
end
local traceMap = tracedBySpec :: { [string]: { string } }

for _, spec in allSpecs do
	if traceMap[spec] == nil then
		fail(`missing trace record for spec: {spec}`)
	end
end

local g = graph.build({ "z-nile/engine", "z-nile/lib" })
local allEngineFiles = graph.listLuau("z-nile/engine")
local engineFileSet: { [string]: boolean } = {}
for _, f in allEngineFiles do
	engineFileSet[f] = true
end
local coreClosure = watchrewrite.coreClosure(g)
local engineClosures: { [string]: { string } } = {}
for _, f in allEngineFiles do
	local cmdName = string.match(f, "^z%-nile/engine/cmd/([%w%-]+)%.luau$")
	if cmdName then
		local closure = watchrewrite.commandClosure(g, cmdName)
		if closure then
			engineClosures[cmdName] = closure
		end
	end
end

local okReg, reg = pcall(projects.load, ".")
local registry: projects.Registry? = if okReg then reg :: projects.Registry else nil

local planned: { { path: string, content: string } } = {}
for _, w in targetWatches do
	local specs = specsByWatch[w]
	local cmdSet: { [string]: boolean } = {}
	local tracedCmds: { string } = {}
	local literalPaths: { string } = {}
	for _, spec in specs do
		for _, c in traceMap[spec] do
			if not cmdSet[c] then
				cmdSet[c] = true
				table.insert(tracedCmds, c)
			end
		end
		local specText = fs.readFile(spec)
		for _, ref in watchrewrite.engineRefs(specText, engineFileSet) do
			table.insert(literalPaths, ref)
		end
		for _, lit in watch.pathLiterals(specText) do
			if fs.isFile(lit) and lit ~= spec then
				table.insert(literalPaths, lit)
			end
		end
	end
	table.sort(tracedCmds)
	local rewritten, rwErr = watchrewrite.rewrite({
		watchPath = w,
		specPath = specs[1],
		currentPaths = currentByWatch[w],
		tracedCommands = tracedCmds,
		coreClosure = coreClosure,
		engineClosures = engineClosures,
		allEngineFiles = allEngineFiles,
		literalPaths = literalPaths,
		registry = registry,
	})
	if not rewritten then
		fail(`{w}: {rwErr}`)
	end
	table.insert(planned, { path = w, content = watch.render(rewritten :: { string }) })
end

local changed = 0
for _, item in planned do
	local before = fs.readFile(item.path)
	if before ~= item.content then
		changed += 1
		if not dryRun then
			fs.writeFile(item.path, item.content)
		end
	end
end

print(
	`watch-trace: {#targetWatches} watch files processed, {changed} {if dryRun
		then "would change"
		else "updated"} ({#allSpecs} specs traced)`
)
