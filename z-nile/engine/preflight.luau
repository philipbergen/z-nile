--!strict
-- Pure preflight order and runner for `./zn finish` (c0466): static gate, watch-check, zn --help, and guard specs.
local trace = require("./trace")

local preflight = {}

export type Step = {
	name: string,
	kind: "static" | "watch-check" | "zn-help" | "spec",
	path: string?,
}

local STEPS: { Step } = {
	{ name = "static", kind = "static" },
	{ name = "watch-check", kind = "watch-check" },
	{ name = "zn-help", kind = "zn-help" },
	{ name = "scanning-loops", kind = "spec", path = "z-nile/tests/meta/scanning-loops.spec.luau" },
	{ name = "c0193-tree", kind = "spec", path = "z-nile/tests/acceptance/c0193/tree.spec.luau" },
	{
		name = "c0077-cache-paths",
		kind = "spec",
		path = "z-nile/tests/acceptance/c0077/cache-paths.spec.luau",
	},
	{ name = "repo-fence", kind = "spec", path = "z-nile/tests/tooling/repo-fence.spec.luau" },
	{ name = "gatequeue", kind = "spec", path = "z-nile/tests/tooling/gatequeue.spec.luau" },
}

-- Ordered preflight steps run before `./zn finish` runs its own affected specs.
function preflight.steps(): { Step }
	return table.clone(STEPS)
end

-- Runs every preflight step in order via `exec`, returning the first failing step name or nil when all pass.
function preflight.run(exec: (Step) -> boolean): string?
	for _, step in STEPS do
		if not exec(step) then
			return step.name
		end
	end
	return nil
end

-- Splits `specs` into `(remaining, satisfied)` where `satisfied` holds the repo-relative paths of guard specs already
-- run green by preflight. `prefix` is optional home prefix (e.g. "z-nile/").
function preflight.split(specs: { string }, green: { string }, prefix: string?): ({ string }, { string })
	local covered: { [string]: boolean } = {}
	local greenSet: { [string]: boolean } = {}
	for _, name in green do
		greenSet[name] = true
	end
	for _, step in STEPS do
		if step.kind == "spec" and step.path and greenSet[step.name] then
			covered[step.path] = true
		end
	end
	local remaining: { string } = {}
	local satisfied: { string } = {}
	local homePrefix = prefix or ""
	for _, spec in specs do
		if covered[spec] then
			table.insert(satisfied, spec)
		elseif covered[homePrefix .. spec] then
			table.insert(satisfied, homePrefix .. spec)
		else
			table.insert(remaining, spec)
		end
	end
	return remaining, satisfied
end

-- Filters out guard specs already run green by preflight. `prefix` is optional home prefix (e.g. "z-nile/").
function preflight.leftOver(specs: { string }, green: { string }, prefix: string?): { string }
	local remaining, _ = preflight.split(specs, green, prefix)
	return remaining
end

-- Merges green preflight results for `satisfied` (repo-relative spec paths) into `resultsText`.
function preflight.mergeResults(preflightText: string, resultsText: string, satisfied: { string }): string
	if #satisfied == 0 then
		return resultsText
	end
	local preMap, _ = trace.parseResults(preflightText)
	if preMap == nil then
		return resultsText
	end
	local resMap, _ = trace.parseResults(resultsText)
	local merged: { [string]: { [string]: boolean } } = resMap or {}
	for _, specPath in satisfied do
		local entry = preMap[specPath]
		if entry ~= nil and merged[specPath] == nil then
			merged[specPath] = entry
		end
	end
	local recorded: { trace.RecordedSpec } = {}
	for specPath, casesMap in merged do
		local list: { string } = {}
		for caseName in casesMap do
			table.insert(list, caseName)
		end
		table.sort(list)
		table.insert(recorded, { spec = specPath, cases = list })
	end
	return trace.renderResults(recorded)
end

-- Formats a preflight step status/refusal line under its step name.
function preflight.label(name: string, why: string): string
	return `preflight {name}: {why}`
end

-- True inside a promoted spec run (`doneGate == "promoted"`), where finish skips preflight as it skips affected specs.
function preflight.skip(doneGate: string): boolean
	return doneGate == "promoted"
end

return preflight
