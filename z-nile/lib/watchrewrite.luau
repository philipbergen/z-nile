--!strict
-- Pure watch-file rewrite planner for split z-nile/engine/cmd/<name>.luau modules (c0441).
-- Reads no files and starts no processes.
local graph = require("./graph")
local projects = require("../engine/projects")
local watch = require("./watch")

local watchrewrite = {}

export type RewriteInput = {
	watchPath: string,
	specPath: string,
	currentPaths: { string },
	tracedCommands: { string },
	coreClosure: { string },
	engineClosures: { [string]: { string } },
	allEngineFiles: { string },
	literalPaths: { string },
	registry: projects.Registry?,
}

-- Watch files whose specs recursively walk `z-nile/engine/` as text rather than executing a single command.
watchrewrite.WHOLE_ENGINE_WATCHES = {
	["z-nile/tests/tooling/repo-fence.watch.txt"] = true,
	["z-nile/tests/acceptance/c0077/watch.txt"] = true,
	["z-nile/tests/acceptance/c0081/watch.txt"] = true,
	["z-nile/tests/acceptance/c0191/watch.txt"] = true,
	["z-nile/tests/acceptance/d0297/watch.txt"] = true,
	["z-nile/tests/meta/architecture.watch.txt"] = true,
	["z-nile/tests/meta/scanning-loops.watch.txt"] = true,
	["z-nile/tests/tooling/light-publish.watch.txt"] = true,
} :: { [string]: boolean }

local MAIN_PATH = "z-nile/engine/main.luau"
local CMD_PREFIX = "z-nile/engine/cmd/"
local WORKERLIVE_PATH = "z-nile/engine/workerlive.luau"

-- Extracts engine source references from double-quoted, single-quoted, and backtick string literals,
-- stripping leading `{...}/` interpolation prefixes, normalizing `engine/...` to `z-nile/engine/...`,
-- and expanding interpolated `z-nile/engine/cmd/{...}.luau` against quoted command-name literals.
function watchrewrite.engineRefs(specText: string, engineFiles: { [string]: boolean }): { string }
	local out: { string } = {}
	local hasInterpCmd = false
	local function checkLiteral(lit: string)
		if
			string.match(lit, "z%-nile/engine/cmd/{[^}]+}%.luau$") ~= nil
			or string.match(lit, "^engine/cmd/{[^}]+}%.luau$") ~= nil
		then
			hasInterpCmd = true
			return
		end
		local norm = string.gsub(lit, "^{[^}]+}/", "")
		if string.sub(norm, 1, 7) == "engine/" then
			norm = "z-nile/" .. norm
		end
		if engineFiles[norm] then
			table.insert(out, norm)
		end
	end
	for lit in string.gmatch(specText, '"([^"\n]+)"') do
		checkLiteral(lit)
	end
	for lit in string.gmatch(specText, "'([^'\n]+)'") do
		checkLiteral(lit)
	end
	for lit in string.gmatch(specText, "`([^`\n]+)`") do
		checkLiteral(lit)
	end
	if hasInterpCmd then
		for cmdName in string.gmatch(specText, '"([a-z][a-z%-]*)"') do
			local candidate = `{CMD_PREFIX}{cmdName}.luau`
			if engineFiles[candidate] then
				table.insert(out, candidate)
			end
		end
		for cmdName in string.gmatch(specText, "'([a-z][a-z%-]*)'") do
			local candidate = `{CMD_PREFIX}{cmdName}.luau`
			if engineFiles[candidate] then
				table.insert(out, candidate)
			end
		end
	end
	return watch.unique(out)
end

-- Parses `tests/run --trace-out` TSV (`<spec>\t<comma-separated cmds or ->`). Refuses malformed lines.
function watchrewrite.parseTrace(text: string): ({ [string]: { string } }?, string?)
	local out: { [string]: { string } } = {}
	local lineNo = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		lineNo += 1
		if line ~= "" then
			local spec, rawCmds = string.match(line, "^([^\t]+)\t([^\t]+)$")
			if not spec or not rawCmds then
				return nil, `line {lineNo}: malformed trace line`
			end
			if rawCmds == "-" then
				out[spec] = {}
			else
				local seen: { [string]: boolean } = {}
				local cmds: { string } = {}
				for _, name in string.split(rawCmds, ",") do
					if string.match(name, "^[a-z][a-z%-]*$") == nil then
						return nil, `line {lineNo}: invalid command name "{name}"`
					end
					if not seen[name] then
						seen[name] = true
						table.insert(cmds, name)
					end
				end
				table.sort(cmds)
				out[spec] = cmds
			end
		end
	end
	return out, nil
end

-- Sorted dispatch core reachable from main.luau excluding cmd/* modules and workerlive.luau.
function watchrewrite.coreClosure(g: graph.Graph): { string }
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	local function visit(node: string)
		if seen[node] or node == WORKERLIVE_PATH or string.sub(node, 1, #CMD_PREFIX) == CMD_PREFIX then
			return
		end
		seen[node] = true
		if watch.isSource(node) then
			table.insert(out, node)
		end
		local deps = g.deps[node]
		if deps then
			for _, dep in deps do
				visit(dep)
			end
		end
	end
	visit(MAIN_PATH)
	return watch.unique(out)
end

-- Sorted source files in the transitive require closure of `z-nile/engine/cmd/<command>.luau`, or nil if absent.
function watchrewrite.commandClosure(g: graph.Graph, command: string): { string }?
	local entry = `{CMD_PREFIX}{command}.luau`
	if g.deps[entry] == nil then
		return nil
	end
	local out: { string } = {}
	for path in graph.closure(g, entry) do
		if watch.isSource(path) then
			table.insert(out, path)
		end
	end
	return watch.unique(out)
end

-- Plans the rewritten watch paths for one watch file. Fails closed on any unknown traced command.
function watchrewrite.rewrite(input: RewriteInput): ({ string }?, string?)
	local paths: { string } = {}
	for _, p in input.currentPaths do
		if p ~= MAIN_PATH then
			table.insert(paths, p)
		end
	end
	if watchrewrite.WHOLE_ENGINE_WATCHES[input.watchPath] then
		for _, p in input.allEngineFiles do
			table.insert(paths, p)
		end
	end
	for _, c in input.tracedCommands do
		if c == "usage" then
			for _, p in input.coreClosure do
				table.insert(paths, p)
			end
		else
			local closure = input.engineClosures[c]
			if closure == nil then
				return nil, `unknown traced command: {c}`
			end
			for _, p in input.coreClosure do
				table.insert(paths, p)
			end
			for _, p in closure do
				table.insert(paths, p)
			end
		end
	end
	for _, p in input.literalPaths do
		table.insert(paths, p)
	end
	local filtered = watch.unique(watch.forSuite(input.specPath, paths, input.registry))
	if #filtered == 0 then
		return { MAIN_PATH }, nil
	end
	return filtered, nil
end

-- Multi-command layer filter for watchcmd.capture (c0441 design F2): when a layer touches more than half of the
-- `totalCmds` modules under `z-nile/engine/cmd/` (a split or a sweep, not an ordinary change; final review 001 F2),
-- non-acceptance watch files outside WHOLE_ENGINE_WATCHES keep only cmd modules they already watch or reference. At
-- or below that bound, and for a layer that touches one command, every source is kept (zz-test's Capture union).
function watchrewrite.filterMultiCmdSources(
	watchPath: string,
	existingPaths: { string },
	sources: { string },
	allowedCmds: { [string]: boolean },
	totalCmds: number
): { string }
	local cmdCount = 0
	for _, s in sources do
		if string.sub(s, 1, #CMD_PREFIX) == CMD_PREFIX then
			cmdCount += 1
		end
	end
	if
		cmdCount <= 1
		or cmdCount * 2 <= totalCmds
		or watchrewrite.WHOLE_ENGINE_WATCHES[watchPath]
		or watchPath == "watch.txt"
		or string.sub(watchPath, -10) == "/watch.txt"
	then
		return sources
	end
	local existingSet: { [string]: boolean } = {}
	for _, p in existingPaths do
		existingSet[p] = true
	end
	local out: { string } = {}
	for _, s in sources do
		if string.sub(s, 1, #CMD_PREFIX) ~= CMD_PREFIX or existingSet[s] or allowedCmds[s] then
			table.insert(out, s)
		end
	end
	return out
end

return watchrewrite
