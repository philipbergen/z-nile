--!strict
-- The z-nile Luau spec suspension (c0581): pure rules the spec runner (z-nile/tests/run.luau) asks at its edge.
-- While origin/main's z-nile/settings.toml has `[gate] luau_specs = "suspended"`, an outermost z-nile runner reports
-- every selected suite spec under tests/ as SKIP, except the repository-guard specs (GUARDS) and the suite specs the
-- branch added or changed; every other path (a ticket's .trackers/**/acceptance/ and experiments/ specs) runs. Only the
-- owner removes the line. ZN_LUAU_SPECS (any non-empty value) runs everything it is given. The runner reads git; this
-- module reads nothing.
local serde = require("@lune/serde")

local suspend = {}

export type Switch = "suspended" | "on"
export type Input = {
	home: string, -- the runner's home ("z-nile", "pickman", "." ...)
	files: { string }, -- the selected spec paths, as the runner holds them (home-relative)
	switch: Switch,
	changed: { [string]: boolean } | false, -- home-relative suite specs the branch changed; false: could not be read
	env: string?, -- process.env.ZN_LUAU_SPECS
	traceOut: boolean, -- --trace-out was given
	-- selected paths that name no file (the runner's edge reads the disk): they always run, and fail to load as they
	-- would unsuspended; absent: every path names a file (final-review-001 F1)
	missing: { [string]: boolean }?,
}
export type Partition = { run: { string }, skip: { string } }
export type Record = {
	file: string,
	loaded: boolean,
	cases: { { name: string, ok: boolean } },
	detail: string,
	seconds: number,
}

suspend.SETTINGS = "z-nile/settings.toml"
suspend.ENV = "ZN_LUAU_SPECS"

-- R17: the repository-guard specs the gate (its engine guard loop), finish's preflight and promote-check/done force.
-- They run wherever they are selected. tests/acceptance/c0581/docs.spec.luau reads the three callers and fails when
-- one names a guard spec this list lacks.
suspend.GUARDS = {
	"tests/tooling/repo-fence.spec.luau",
	"tests/acceptance/c0077/cache-paths.spec.luau",
	"tests/meta/architecture.spec.luau",
	"tests/meta/scanning-loops.spec.luau",
	"tests/acceptance/c0193/tree.spec.luau",
	"tests/tooling/gatequeue.spec.luau",
	"tests/acceptance/c0049/spec-isolation.spec.luau",
	"tests/acceptance/d0603/signal-jail.spec.luau",
} :: { string }

local function problem(rule: string): (Switch, string?)
	return "on", `{suspend.SETTINGS}: {rule}`
end

-- R2: only `[gate] luau_specs = "suspended"`, exactly, suspends. No text, no [gate] or an empty [gate] is "on" with no
-- error; anything else is "on" with an error naming the file.
function suspend.parse(text: string?): (Switch, string?)
	if text == nil then
		return "on", nil
	end
	local ok, doc = pcall(serde.decode, "toml" :: "toml", text)
	if not ok then
		return problem(`does not read as TOML ({tostring(doc)})`)
	end
	if type(doc) ~= "table" then
		return problem("does not read as a TOML table")
	end
	local gate = (doc :: any).gate
	if gate == nil then
		return "on", nil
	end
	if type(gate) ~= "table" then
		return problem("gate must be a [gate] section")
	end
	local keys = 0
	for key, value in gate do
		keys += 1
		if key ~= "luau_specs" then
			return problem(`[gate] has the unknown key {tostring(key)} (only luau_specs = "suspended")`)
		end
		if value ~= "suspended" then
			return problem(`[gate] luau_specs must be "suspended", not {tostring(value)}`)
		end
	end
	if keys == 0 then
		return "on", nil
	end
	return "suspended", nil
end

-- R7: the branch's changed suite specs, from the three git lists changed.files reads (its commits since the merge
-- base, its uncommitted changes, its untracked files), restricted to z-nile/tests/**/*.spec.luau, as home paths.
function suspend.changedSpecs(lists: { string }): { [string]: boolean }
	local out: { [string]: boolean } = {}
	for _, text in lists do
		for line in string.gmatch(text, "[^\n]+") do
			local rest = string.match(line, "^z%-nile/(tests/.+%.spec%.luau)$")
			if rest then
				out[rest] = true
			end
		end
	end
	return out
end

-- `./` and `..` segments resolved; leading `..` segments kept
local function normalize(path: string): string
	local absolute = string.sub(path, 1, 1) == "/"
	local out: { string } = {}
	for _, seg in string.split(path, "/") do
		if seg == "" or seg == "." then
			continue
		elseif seg == ".." and #out > 0 and out[#out] ~= ".." then
			table.remove(out)
		else
			table.insert(out, seg)
		end
	end
	return (if absolute then "/" else "") .. table.concat(out, "/")
end

-- R3-R6, R17: which of the selected files run and which report SKIP, each list in the input's order. A selected path
-- that names no file is never skipped (final-review-001 F1): a mistyped or unwritten spec fails as it does unsuspended.
function suspend.partition(input: Input): Partition
	local all = table.clone(input.files)
	local changed = input.changed
	if
		input.switch ~= "suspended"
		or input.home ~= "z-nile"
		or (input.env ~= nil and input.env ~= "")
		or input.traceOut
		or changed == false
	then
		return { run = all, skip = {} }
	end
	local run, skip = {}, {}
	for _, file in input.files do
		local norm = normalize(file)
		if
			string.sub(norm, 1, 6) == "tests/"
			and not (changed :: { [string]: boolean })[norm]
			and table.find(suspend.GUARDS, norm) == nil
			and not (input.missing ~= nil and input.missing[file])
		then
			table.insert(skip, file)
		else
			table.insert(run, file)
		end
	end
	return { run = run, skip = skip }
end

-- R8: the line a skipped file prints
function suspend.skipLine(file: string): string
	return `SKIP {file}: z-nile Luau specs are suspended (origin/main:{suspend.SETTINGS})`
end

-- R11: a skipped file's record in PICKMAN_RESULTS: loaded, no case, says why
function suspend.skipRecord(file: string): Record
	return { file = file, loaded = true, cases = {}, detail = suspend.skipLine(file), seconds = 0 }
end

return suspend
