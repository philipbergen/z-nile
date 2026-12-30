--!strict
-- Spec runner. Usage, from a project's home (c0120: every other home's `tests/run.luau`, `pickman/tests/run.luau`, is this
-- runner, run there), which is then the folder specs run in and whose .cache holds their fixtures:
--   lune run tests/run                         -- every fast-tier tests/**/*.spec.luau under the current folder
--   lune run tests/run -- a b                  -- only the listed spec files (paths relative to the current folder)
--   lune run tests/run -- --slow               -- only z-nile/tests/slow.tsv (other homes have no slow tier)
--   lune run tests/run -- --exclude-slow a b   -- the listed files, minus that slow tier
--   --slow together with --exclude-slow is refused (exit 2) before the lock
--   --jobs N / PICKMAN_JOBS=N                  -- N concurrent workers (default min(max(cpus, 2), 8);
--                                               1 or a single file runs in-process). --jobs wins over the environment.
--   --report-seconds                           -- a worker prints its own seconds before the summary. The
--                                               coordinator passes it. A spec that starts the runner does not.
--   --require-assertions                       -- fail any passing case with zero assertions even in a .cache fixture.
-- Lanes take the files with no recorded duration first, then the recorded ones slowest first (c0154). The durations
-- file is the contract in tests/lib/schedule.luau: <home>/.cache/spec-durations.tsv. A missing file orders by path.
-- z-nile/tests/slow.tsv is a committed membership list in the same line grammar, not that hint. Each result prints
-- as its file finishes; all runners for this user share eight machine-wide worker lanes. Exits non-zero if any
-- case fails or a spec can't load.
-- While origin/main's z-nile/settings.toml has `[gate] luau_specs = "suspended"` (c0581), z-nile's unchanged suite specs
-- report SKIP and pass (tests/lib/suspend.luau); ZN_LUAU_SPECS=run (any non-empty value) runs every file it is given.

local fs = require("@lune/fs")
local livebuild = require("./lib/livebuild")
local process = require("@lune/process")
local schedule = require("./lib/schedule")
local scratch = require("./lib/scratch")
local serde = require("@lune/serde")
local slow = require("./lib/slow")
local speccache = require("./lib/speccache")
local stdio = require("@lune/stdio")
local suspend = require("./lib/suspend")
local task = require("@lune/task")
local vacuous = require("./lib/vacuous")

type Spec = { name: string, cases: { { name: string, fn: () -> () } } }

-- Where this file is (z-nile/tests/run.luau), and so the repository root, two folders above its own: every project's
-- home requires it from its own tests/run.luau, and specs are loaded relative to this file, so a spec path relative to
-- the current folder needs the current folder's place under the root in front of it ("pickman/", "z-nile/").
local fenceLib = require("./lib/fence")
-- normalized: `lune run ../z-nile/tests/run` from a home keeps the `..` in debug.info (code review 004 F6)
local RUNNER_DIR = string.match(fenceLib.normalize(debug.info(1, "s")), "^(.*)/[^/]+$") or "."
local ROOT = string.match(RUNNER_DIR, "^(.*)/[^/]+/[^/]+$") or "."
local HERE = (string.gsub(process.cwd, "/+$", ""))
-- specs run from a project's home, a folder of the registry at the top of the repository (c0120: the root belongs to
-- no project unless a `.trackers/__root__` catch-all project is registered, f0490; any other folder refuses)
local HOME: string? = if HERE == ROOT
	then "."
	elseif string.sub(HERE, 1, #ROOT + 1) == ROOT .. "/" then string.sub(HERE, #ROOT + 2)
	else nil
local known = fenceLib.homes()
if
	HOME == nil
	or HOME == ""
	or (
		if known
			then not table.find(known, HOME :: string)
			else HOME == "." or string.find(HOME :: string, "/", 1, true) ~= nil
	)
then
	stdio.ewrite(
		"tests/run: "
			.. HERE
			.. " is no project's home (z-nile/projects.toml): run specs from a project's folder (pickman/, z-nile/), as cd pickman && lune run tests/run\n"
	)
	process.exit(2)
end
local HOME_PREFIX = if HOME == "." then "" else (HOME :: string) .. "/"
local RUNNER_SCRIPT = if fs.isFile("tests/run.luau") then "tests/run" else "z-nile/tests/run"

local function collect(dir: string, out: { string })
	for _, name in fs.readDir(dir) do
		local path = `{dir}/{name}`
		if fs.isDir(path) then
			collect(path, out)
		elseif string.match(name, "%.spec%.luau$") then
			table.insert(out, path)
		end
	end
end

-- List mode (AC_LIST) makes check.sh only list its checks, so a spec run at the top of a check.sh
-- must not run either: refuse before collecting anything.
local listMode = process.env.AC_LIST
if listMode ~= nil and listMode ~= "" then
	print("AC_LIST is set: specs are not run in list mode (unset it to run them)")
	process.exit(1)
end

local function resolveTraceOut(home: string, raw: string): (string?, string?)
	local sub: string? = nil
	if string.sub(raw, 1, 7) == ".cache/" then
		sub = string.sub(raw, 8)
	elseif string.sub(raw, 1, #home + 8) == home .. "/.cache/" then
		sub = string.sub(raw, #home + 9)
	elseif string.sub(raw, 1, 1) == "/" then
		local pr = process.exec("pwd", { "-P" }, { cwd = home })
		if pr.ok then
			local phys = (string.gsub(string.gsub(pr.stdout, "%s+$", ""), "/+$", ""))
			if string.sub(raw, 1, #phys + 8) == phys .. "/.cache/" then
				sub = string.sub(raw, #phys + 9)
			end
		end
	end
	if sub == nil or sub == "" or string.sub(sub, -1) == "/" or string.find(sub, "//", 1, true) ~= nil then
		return nil, `bad --trace-out path (must lie under {home}/.cache/): {raw}`
	end
	for _, seg in string.split(sub, "/") do
		if seg == "" or seg == "." or seg == ".." then
			return nil, `bad --trace-out path (must lie under {home}/.cache/): {raw}`
		end
	end
	return `{home}/.cache/{sub}`, nil
end

-- Refused before the measurement wrapper and the lock, so a spec can ask and get the answer at once.
do
	local slowOnly, excludeSlow = false, false
	local expectTraceOut = false
	for _, arg in process.args do
		if expectTraceOut then
			local resolved, err = resolveTraceOut(HERE, arg)
			if not resolved then
				stdio.ewrite(`{err}\n`)
				process.exit(2)
			end
			expectTraceOut = false
		elseif arg == "--trace-out" then
			expectTraceOut = true
		elseif arg == "--slow" then
			slowOnly = true
		elseif arg == "--exclude-slow" then
			excludeSlow = true
		end
	end
	if expectTraceOut then
		stdio.ewrite("tests/run: --trace-out requires a path under .cache/\n")
		process.exit(2)
	end
	if slowOnly and excludeSlow then
		stdio.ewrite(
			"usage: lune run tests/run [--jobs N] [--slow | --exclude-slow] [--require-assertions] [--trace-out .cache/<file>] [spec files]\n"
		)
		stdio.ewrite("--slow and --exclude-slow conflict\n")
		process.exit(2)
	end
end

-- c0165: with PICKMAN_RESULTS set, this run records every file's cases and results (the orchestrator specs.luau reads
-- them; a run without the variable is exactly as before). A path outside this home's .cache is never written.
type FileResult = {
	file: string,
	loaded: boolean,
	cases: { { name: string, ok: boolean } },
	detail: string,
	seconds: number,
}

local USAGE =
	"usage: lune run tests/run [--jobs N] [--slow | --exclude-slow] [--require-assertions] [spec files]"

local function usageError(name: string)
	stdio.ewrite(`{USAGE}\nbad value for {name}\n`)
	process.exit(2)
end

local function parseJobs(value: string?, name: string): number?
	if value == nil then
		return nil
	end
	if not string.match(value, "^%d+$") or (tonumber(value) :: number) < 1 then
		usageError(name)
	end
	return tonumber(value)
end

local function cpuCount(): number
	local ok, r
	if process.os == "macos" then
		ok, r = pcall(process.exec, "sysctl", { "-n", "hw.ncpu" })
	else
		ok, r = pcall(process.exec, "nproc")
	end
	return if ok and type(r) == "table" and r.ok then tonumber((string.gsub(r.stdout, "%s+", ""))) or 4 else 4
end

local function parseArgs()
	local files: { string } = {}
	local hadExplicitPaths = false
	local flagJobs: number? = nil
	local slowOnly, excludeSlow = false, false
	local reportSeconds = false
	local requireAssertions = false
	local cacheChild = false
	local forceConcurrent = false
	local stageResults: string? = nil
	local traceOut: string? = nil
	local args = process.args
	local i = 1
	while i <= #args do
		local arg = args[i]
		if arg == "--jobs" then
			i += 1
			if args[i] == nil then
				usageError("--jobs")
			end
			flagJobs = parseJobs(args[i], "--jobs")
		elseif arg == "--slow" then
			slowOnly = true
		elseif arg == "--exclude-slow" then
			excludeSlow = true
		elseif arg == "--report-seconds" then
			reportSeconds = true
		elseif arg == "--require-assertions" then
			requireAssertions = true
		elseif arg == "--cache-child" then
			cacheChild = true
		elseif arg == "--force-concurrent" then
			forceConcurrent = true
		elseif arg == "--stage-results" then
			i += 1
			if args[i] == nil or args[i] == "" then
				usageError("--stage-results")
			end
			stageResults = args[i]
		elseif arg == "--trace-out" then
			i += 1
			if args[i] == nil or args[i] == "" then
				usageError("--trace-out")
			end
			local resolved, err = resolveTraceOut(HERE, args[i])
			if not resolved then
				stdio.ewrite(`{err}\n`)
				process.exit(2)
			end
			traceOut = resolved
		elseif arg ~= "--" then
			hadExplicitPaths = true
			-- accept absolute paths inside the repo (check.sh passes them)
			if string.sub(arg, 1, #process.cwd) == process.cwd then
				arg = string.sub(arg, #process.cwd + 1)
			elseif string.sub(arg, 1, #ROOT + 1) == ROOT .. "/" then
				arg = (if HOME == "." then "" else "../") .. string.sub(arg, #ROOT + 2)
			end
			if fs.isDir(arg) then
				local dir = string.gsub(arg, "/+$", "")
				if dir == "" then
					dir = "."
				end
				collect(dir, files)
			else
				table.insert(files, arg)
			end
		end
		i += 1
	end
	local jobs: number
	if flagJobs ~= nil then
		jobs = flagJobs
	else
		local env = process.env.PICKMAN_JOBS
		if env == "" then
			env = nil
		end
		jobs = parseJobs(env, "PICKMAN_JOBS") or math.min(math.max(cpuCount(), 2), 8)
	end
	local tiers = if HOME == "z-nile" then slow.load(ROOT) else {}
	-- a fast full run (no paths, not --slow) is the one that may drop durations for specs that left the home
	local fastFull = not hadExplicitPaths and not slowOnly
	if not hadExplicitPaths then
		local all: { string } = {}
		if fs.isDir("tests") then
			collect("tests", all)
		end
		files = slow.keep(all, tiers, if slowOnly then "slow" else "fast")
	elseif slowOnly or excludeSlow then
		files = slow.keep(files, tiers, if slowOnly then "slow" else "fast")
	end
	table.sort(files)
	return {
		files = files,
		jobs = jobs,
		fastFull = fastFull,
		reportSeconds = reportSeconds,
		requireAssertions = requireAssertions,
		cacheChild = cacheChild,
		forceConcurrent = forceConcurrent,
		stageResults = stageResults,
		traceOut = traceOut,
	}
end

local function validateCachePath(p: string?): string?
	if p == nil or p == "" then
		return nil
	end
	local prefix = HERE .. "/.cache/"
	if string.sub(p, 1, #prefix) ~= prefix or string.find(p, "..", 1, true) then
		return nil
	end
	return p
end

local parsed = parseArgs()

-- c0581: the z-nile Luau spec suspension. While origin/main's z-nile/settings.toml has `[gate] luau_specs = "suspended"`,
-- the outermost runner of z-nile's home reports every selected suite spec under tests/ as SKIP (tests/lib/suspend.luau
-- says which: not the repository-guard specs, not the specs the branch added or changed, never a .trackers/ spec). It
-- runs before the measurement wrapper, and hands the files left to one child runner with
-- ZN_LUAU_SPECS=run, as every runner this one starts gets, so the partition happens once.
local function gitRead(args: { string }): string?
	local full = { "-C", ROOT }
	for _, a in args do
		table.insert(full, a)
	end
	local ok, r = pcall(process.exec, "git", full)
	return if ok and r.ok then r.stdout else nil
end

-- R7: the branch's changed suite specs, as changed.files reads them; false when any of the four commands fails
local function readChangedSpecs(): { [string]: boolean } | false
	local base = gitRead({ "merge-base", "HEAD", "origin/main" })
	local mergeBase = if base then string.match(base, "%S+") else nil
	if mergeBase == nil then
		return false
	end
	local lists: { string } = {}
	for _, args in
		{
			{ "diff", "--name-only", "--no-renames", mergeBase, "--", "z-nile/tests" },
			{ "diff", "--name-only", "--no-renames", "HEAD", "--", "z-nile/tests" },
			{ "ls-files", "--others", "--exclude-standard", "--", "z-nile/tests" },
		}
	do
		local out = gitRead(args)
		if out == nil then
			return false
		end
		table.insert(lists, out)
	end
	return suspend.changedSpecs(lists)
end

local function partitionRun()
	local override = process.env[suspend.ENV]
	if
		HOME ~= "z-nile"
		or (override ~= nil and override ~= "")
		or parsed.reportSeconds
		or parsed.cacheChild
	then
		return
	end
	local switch, err = suspend.parse(gitRead({ "show", `origin/main:{suspend.SETTINGS}` }))
	if err ~= nil then
		stdio.ewrite(`tests/run: {err}: running every selected spec\n`)
	end
	if switch ~= "suspended" then
		return
	end
	local changed: { [string]: boolean } | false = readChangedSpecs()
	if changed == false then
		stdio.ewrite("tests/run: could not read which z-nile specs changed: running every selected spec\n")
	end
	-- a selected path that names no file runs, so it fails to load as it does unsuspended (final-review-001 F1)
	local missing: { [string]: boolean } = {}
	for _, file in parsed.files do
		if not fs.isFile(file) then
			missing[file] = true
		end
	end
	local part = suspend.partition({
		home = HOME :: string,
		files = parsed.files,
		switch = switch,
		changed = changed,
		env = override,
		-- R5 is decided here, by the library (final-review-001 F4): a --trace-out run is never partitioned
		traceOut = parsed.traceOut ~= nil,
		missing = missing,
	})
	if #part.skip == 0 then
		return
	end
	-- R8: every skipped file is named first, so the child's summary stays the last line
	for _, file in part.skip do
		print(suspend.skipLine(file))
	end
	print(`skipped {#part.skip} of {#parsed.files} spec files`)
	local skipRecords: { FileResult } = {}
	for _, file in part.skip do
		table.insert(skipRecords, suspend.skipRecord(file))
	end
	local resultsFile = validateCachePath(process.env.PICKMAN_RESULTS)
	local function writeAll(list: { FileResult }, jail: string)
		local path = resultsFile :: string
		local parent = string.match(path, "^(.*)/[^/]+$")
		if parent then
			fs.writeDir(parent)
		end
		local tmp = `{path}.{math.random(1, 1e9)}.tmp`
		fs.writeFile(tmp, serde.encode("json" :: "json", { jail = jail, files = list }))
		fs.move(tmp, path, true)
	end
	-- R9: nothing left to run ends here, before the wrapper, the live build, the lock and the jail
	if #part.run == 0 then
		if resultsFile then
			writeAll(skipRecords, process.env.PICKMAN_TEST_JAIL or "")
		end
		print("0 passed, 0 failed, 0 spec files")
		process.exit(0)
	end
	-- R10: the files left go to one child runner, given by name, with every argument that is not a spec path; its
	-- output is forwarded as it comes (stdout to stdout, stderr to stderr)
	local args: { string } = { "run", RUNNER_SCRIPT, "--" }
	local all = process.args
	local valueOf = false -- the previous flag takes this argument as its value
	for _, a in all do
		if valueOf then
			table.insert(args, a)
			valueOf = false
		elseif a == "--jobs" or a == "--stage-results" or a == "--trace-out" then
			table.insert(args, a)
			valueOf = true
		elseif a ~= "--" and string.sub(a, 1, 2) == "--" then
			table.insert(args, a)
		end
	end
	for _, file in part.run do
		table.insert(args, file)
	end
	local child = process.exec("lune", args, { stdio = "forward", env = { [suspend.ENV] = "run" } })
	-- R11: the child wrote the records of what it ran; the skipped files' records join them
	if resultsFile and fs.isFile(resultsFile) then
		local ok, doc = pcall(function()
			return serde.decode("json" :: "json", fs.readFile(resultsFile :: string))
		end)
		if ok and type(doc) == "table" and type((doc :: any).files) == "table" then
			local list = (doc :: any).files :: { FileResult }
			for _, rec in skipRecords do
				table.insert(list, rec)
			end
			local jail = (doc :: any).jail
			writeAll(list, if type(jail) == "string" then jail else "")
		end
	end
	process.exit(child.code)
end
partitionRun()

-- The Go zn that bounds and measures the outer run (c0524): ZN_GO_BIN when set, else the checkout's own ./zn, else
-- the prebuilt binary an outer runner handed down (ZN_PREBUILT_ZN), for a fixture checkout that has no ./zn of its own.
local function znBin(): string?
	local goBin = process.env.ZN_GO_BIN or ""
	if goBin ~= "" then
		return goBin
	end
	if fs.isFile(`{ROOT}/zn`) then
		return `{ROOT}/zn`
	end
	local prebuilt = process.env.ZN_PREBUILT_ZN or ""
	if prebuilt ~= "" then
		return prebuilt
	end
	return nil
end

-- One measurement for a spec run the gate did not already wrap. The child sees ZN_MEASURED and runs the suite.
-- The line is appended by `zn run`; this process does not start another one, and it writes no tracked path.
if process.env.ZN_MEASURED ~= "1" then
	local n = 0
	for _, a in process.args do
		if string.sub(a, -10) == ".spec.luau" then
			n += 1
		end
	end
	local subject = if n == 0 then "suite" elseif n == 1 then "1 spec" else `{n} specs`
	local branch = process.exec("git", { "-C", ROOT, "rev-parse", "--abbrev-ref", "HEAD" })
	local head = process.exec("git", { "-C", ROOT, "rev-parse", "HEAD" })
	local name = if branch.ok then string.match(branch.stdout, "%S+") or "" else ""
	if name == "HEAD" then
		name = ""
	end
	local sha = if head.ok then string.match(head.stdout, "%S+") or "" else ""
	local zn = znBin()
	if zn == nil then
		stdio.ewrite(
			"tests/run: no zn to bound the run: ZN_GO_BIN, ./zn and ZN_PREBUILT_ZN are all missing (SETUP.md)\n"
		)
		process.exit(2)
	end
	local guard = process.exec(zn :: string, { "kzone", "--guard" }, { cwd = ROOT, env = { ZN_TOP = ROOT } })
	if guard.stdout ~= "" then
		stdio.write(guard.stdout)
	end
	if guard.stderr ~= "" then
		stdio.ewrite(guard.stderr)
	end
	if guard.code ~= 0 then
		process.exit(guard.code)
	end
	local args: { string } = {}
	for _, a in
		{
			"run",
			"--time",
			"3600",
			"--",
			"env",
			"-u",
			"ZN_VACUOUS_PARENT",
			"ZN_MEASURED=1",
			"lune",
			"run",
			RUNNER_SCRIPT,
			"--",
		}
	do
		table.insert(args, a)
	end
	for _, a in process.args do
		table.insert(args, a)
	end
	local ran = process.exec(zn :: string, args, {
		-- the suite prints as it runs: without this the wrapper swallows every result line
		stdio = "inherit",
		env = {
			ZN_TOP = ROOT,
			-- c0581 R12: every runner this one starts runs what it is given; the partition happened here
			ZN_LUAU_SPECS = "run",
			-- R0310 final-review-001 F1: the net's cache switches are the outer gate's, never a spec's (see the worker env)
			ZN_PROOF_CACHE = "on",
			ZN_STATIC_CACHE = "on",
			-- c0524: the one row the bounded run writes for the suite (./zn run resets the ZN_MEASURE_* labels it is given)
			ZN_RUN_ROW = `test\ttest\t{subject}`,
			ZN_MEASURE_BUFFER = "1",
			ZN_MEASURE_KIND = "test",
			ZN_MEASURE_PHASE = "test",
			ZN_MEASURE_SUBJECT = subject,
			ZN_MEASURE_BRANCH = name,
			ZN_MEASURE_HEAD = sha,
		},
	})
	process.exit(ran.code)
end

-- c0524 (G2): the Go zn a jailed spec's fixture ./zn runs. The top process (outside the jail, in any project's home)
-- builds <root>/.cache/bin/zn once, by the gobuild.sh the gate uses, before any jailed child starts, and hands it down
-- as ZN_PREBUILT_ZN: a fixture checkout under .cache has no binary of its own, and the jail cannot build one. A run
-- that already has one (ZN_GO_BIN or ZN_PREBUILT_ZN set), a child of the orchestrator and a guarded process (a worker,
-- a nested run) build nothing. Where Go is absent or too old (gobuild.sh exits 3) nothing is built and nothing fails.
local function ensurePrebuiltZn(root: string)
	if parsed.cacheChild or fenceLib.guardedRun() then
		return
	end
	if (process.env.ZN_GO_BIN or "") ~= "" or (process.env.ZN_PREBUILT_ZN or "") ~= "" then
		return
	end
	if not fs.isFile(`{root}/z-nile/go/go.mod`) or not fs.isFile(`{root}/z-nile/lib/gobuild.sh`) then
		return
	end
	local bin = `{root}/.cache/bin/zn`
	local r = process.exec("bash", { `{root}/z-nile/lib/gobuild.sh`, root, bin, "--cmd", "zn" })
	if not r.ok and r.code ~= 3 then
		stdio.ewrite(`tests/run: building zn failed:\n{r.stderr}\n`)
	end
	if fs.isFile(bin) and process.exec("test", { "-x", bin }).ok then
		process.env.ZN_PREBUILT_ZN = bin
	end
end

-- The environment a child of this runner gets, with the prebuilt zn named in it when there is one (ensurePrebuiltZn).
local withPrebuiltZn = fenceLib.passPrebuiltZn

-- the recorded durations of this home's spec files (c0154); an unreadable record is no record (path order)
local DURATIONS = ".cache/spec-durations.tsv"
local function recorded(): schedule.Durations
	local ok, text = pcall(fs.readFile, DURATIONS)
	return (if ok then schedule.parse(text :: string) else nil) or {}
end

local function readVacuousState(requireAssertions: boolean): (boolean, { [string]: true }?, string?, boolean)
	if not requireAssertions and vacuous.inCache(ROOT) then
		return false, nil, nil, true
	end
	local listPath = `{RUNNER_DIR}/vacuous-exempt.txt`
	local readOk, text = pcall(fs.readFile, listPath)
	local parsedList = if readOk and type(text) == "string" then vacuous.parseExempt(text) else nil
	if parsedList == nil then
		stdio.ewrite(`tests/run: missing or malformed exempt list {listPath}\n`)
		process.exit(2)
		error("unreachable")
	end
	local parentId = vacuous.inherited(process.env.ZN_VACUOUS_PARENT, process.env.ZN_MEASURED, parsedList)
	if parentId ~= nil then
		return false, nil, parentId, false
	end
	return true, parsedList, nil, false
end

local function printFailed(inputFiles: { string }, failedSet: { [string]: boolean })
	local seen: { [string]: boolean } = {}
	for _, file in inputFiles do
		if failedSet[file] and not seen[file] then
			seen[file] = true
			print(`failed: {file}`)
		end
	end
end

-- Unjailed top-level spec pass cache orchestrator (f0507): computes deterministic fingerprints and serves
-- hits from ~/.cache/zn/spec-pass/ outside the spec jail; routes misses to a single jailed --cache-child.
local function runCacheOrchestrator()
	local files = parsed.files
	local jobs = parsed.jobs
	local fastFull = parsed.fastFull
	local requireAssertions = parsed.requireAssertions
	local concurrentMode = jobs > 1 and #files >= 2

	-- Validate vacuous-exempt.txt before any cache lookup (exits 2 if missing or malformed).
	local checkActive, exemptList, parentId = readVacuousState(requireAssertions)

	if #files == 0 then
		return
	end
	local anyEligible = false
	for _, f in files do
		if not speccache.isFixturePath(fenceLib.normalize(f)) then
			anyEligible = true
			break
		end
	end
	if not anyEligible then
		return
	end
	local cacheDir = speccache.dir(process.env.HOME)
	if cacheDir == nil then
		return
	end
	local snap = speccache.snapshot(ROOT, HOME :: string, known)
	if snap == nil then
		return
	end

	local inputsMap: { [string]: { string } } = {}
	local inputsPath = `{HERE}/tests/inputs.tsv`
	if fs.isFile(inputsPath) then
		local okIn, rawIn = pcall(fs.readFile, inputsPath)
		if not okIn or type(rawIn) ~= "string" then
			return
		end
		local parsedIn, _inErr = speccache.parseInputs(rawIn, "", snap.trackerRoots)
		if parsedIn == nil then
			return
		end
		inputsMap = parsedIn
	end

	local normFiles: { string } = {}
	local keys: { [number]: string } = {}
	local candidateKeys: { string } = {}
	for i, file in files do
		local normFile = fenceLib.normalize(file)
		normFiles[i] = normFile
		if speccache.isFixturePath(normFile) then
			continue
		end
		local okSpec, specText = pcall(fs.readFile, file)
		if not okSpec or type(specText) ~= "string" then
			continue
		end
		local repoRelSpec = fenceLib.normalize(HOME_PREFIX .. normFile)
		local watchOk, watchPaths = speccache.readWatch(ROOT, repoRelSpec)
		if not watchOk then
			return
		end
		local inputRules = inputsMap[normFile]
		local scope = speccache.classify(
			HOME :: string,
			normFile,
			specText,
			watchPaths,
			inputRules,
			snap.registeredHomes
		)
		if scope == nil then
			continue
		end
		local extraSha = if scope == "repo"
			then ""
			else speccache.extraDigest(snap.entries, watchPaths, inputRules)
		local fileExempt = exemptList ~= nil and vacuous.exempt(exemptList, normFile)
		local key = speccache.fingerprint({
			os = snap.os,
			luneVersion = snap.luneVersion,
			home = snap.home,
			file = normFile,
			scope = scope :: speccache.Scope,
			flags = {
				requireAssertions = requireAssertions,
				checkActive = checkActive,
				fileExempt = fileExempt,
				vacuousParent = parentId or "",
			},
			specText = specText,
			digests = snap.digests,
			extraSha = extraSha,
		})
		keys[i] = key
		table.insert(candidateKeys, key)
	end

	local rawEntries = speccache.readBatch(cacheDir, candidateKeys)
	local hits: { [number]: speccache.CacheEntry } = {}
	local missIndices: { number } = {}
	local cachedCount = 0
	for i in files do
		local key = keys[i]
		local raw = if key ~= nil then rawEntries[key] else nil
		local valid = if key ~= nil and raw ~= nil
			then speccache.validateEntry(raw, key, normFiles[i], snap.luneVersion)
			else nil
		if valid ~= nil then
			hits[i] = valid
			cachedCount += 1
		else
			table.insert(missIndices, i)
		end
	end

	local homeCache = HERE .. "/.cache"
	local function updateDurationsAtomic(merged: { FileResult })
		if not concurrentMode then
			return
		end
		local runs: schedule.Durations = {}
		local any = false
		for _, m in merged do
			local normFile = fenceLib.normalize(m.file)
			if string.sub(normFile, 1, 6) == "tests/" then
				runs[normFile] = m.seconds
				any = true
			end
		end
		if any then
			local keep: { [string]: boolean }? = nil
			if fastFull then
				local k: { [string]: boolean } = {}
				for _, f in files do
					k[fenceLib.normalize(f)] = true
				end
				keep = k
			end
			speccache.writeFileAtomic(
				homeCache,
				`{HERE}/{DURATIONS}`,
				schedule.render(recorded(), runs, keep)
			)
		end
	end

	local function printSlowest(merged: { FileResult })
		if not concurrentMode then
			return
		end
		local bySpeed = table.clone(merged)
		table.sort(bySpeed, function(a, b)
			return a.seconds > b.seconds
		end)
		local slowest = {}
		for i = 1, math.min(3, #bySpeed) do
			table.insert(slowest, string.format("%s %.1fs", bySpeed[i].file, bySpeed[i].seconds))
		end
		print(`slowest: {table.concat(slowest, ", ")}`)
	end

	local callerResults = validateCachePath(process.env.PICKMAN_RESULTS)

	if #missIndices == 0 then
		fenceLib.preflightGuards(ROOT)
		local liveJail = fenceLib.preflightJail(HERE, HERE .. "/.cache")
		if parentId ~= nil then
			local offLine = `assertion check off: started by exempt {parentId}`
			if requireAssertions then
				print(offLine)
			else
				stdio.ewrite(offLine .. "\n")
			end
		end
		local merged: { FileResult } = {}
		local totalPassed = 0
		for i = 1, #files do
			local e = hits[i]
			print(`PASS {files[i]}: {e.passed} passed, 0 failed`)
			totalPassed += e.passed
			table.insert(merged, {
				file = files[i],
				loaded = true,
				cases = e.cases,
				detail = "",
				seconds = e.seconds,
			})
		end
		updateDurationsAtomic(merged)
		if callerResults ~= nil then
			speccache.writeFileAtomic(
				homeCache,
				callerResults,
				serde.encode("json" :: "json", { jail = liveJail, files = merged })
			)
		end
		printSlowest(merged)
		print(speccache.summaryLine(cachedCount, 0))
		print(`{totalPassed} passed, 0 failed, {#files} spec files`)
		process.exit(0)
	end

	-- Any misses: on partial hits run preflight guards and jail probes before printing any cached PASS line;
	-- on 0-hit cold runs check only home .cache symlink/file and specCpu before delegating to --cache-child's fence.enter().
	if cachedCount > 0 then
		fenceLib.preflightGuards(ROOT)
		local _ = fenceLib.preflightJail(HERE, homeCache)
	else
		if process.exec("test", { "-L", homeCache }).ok or fs.isFile(homeCache) then
			return
		end
		fenceLib.specCpu()
	end

	for i = 1, #files do
		local e = hits[i]
		if e ~= nil then
			print(`PASS {files[i]}: {e.passed} passed, 0 failed`)
		end
	end

	if livebuild.wanted(HOME :: string, fs.isFile(`{ROOT}/z-nile/go/go.mod`), false) then
		livebuild.ensure(ROOT)
	end
	ensurePrebuiltZn(ROOT)

	fs.writeDir(homeCache)
	local stageFile = `{homeCache}/spec-cache-stage-{fenceLib.myPid()}-{math.random(1, 1e9)}{string.format(
		"%.0f",
		os.clock() * 1e6
	)}.json`
	local childArgs: { string } = { "run", RUNNER_SCRIPT, "--", "--cache-child" }
	if concurrentMode then
		table.insert(childArgs, "--force-concurrent")
	end
	table.insert(childArgs, "--stage-results")
	table.insert(childArgs, stageFile)
	table.insert(childArgs, "--jobs")
	table.insert(childArgs, tostring(jobs))
	if requireAssertions then
		table.insert(childArgs, "--require-assertions")
	end
	for _, idx in missIndices do
		table.insert(childArgs, files[idx])
	end
	local child = process.exec("lune", childArgs, {
		stdio = "forward",
		env = withPrebuiltZn({
			ZN_MEASURED = "1",
			PICKMAN_JOBS = "",
			ZN_LUAU_SPECS = "run",
			ZN_PROOF_CACHE = "on",
			ZN_STATIC_CACHE = "on",
		}),
	})

	local rawStage = speccache.readStageFile(stageFile)
	pcall(fs.removeFile, stageFile)

	local stageValid = false
	local stageJail = ""
	local missResults: { [number]: FileResult } = {}
	local anyMissFailed = false
	if rawStage ~= nil then
		local decOk, doc = pcall(serde.decode, "json" :: "json", rawStage)
		if decOk and type(doc) == "table" and type((doc :: any).files) == "table" then
			local rawFiles = (doc :: any).files
			if #rawFiles == #missIndices then
				stageJail = if type((doc :: any).jail) == "string" then (doc :: any).jail else ""
				local allOk = true
				for k = 1, #missIndices do
					local idx = missIndices[k]
					local rec = speccache.validateStageRecord(rawFiles[k], files[idx])
					if rec == nil then
						allOk = false
						break
					end
					missResults[idx] = rec
					if not rec.loaded then
						anyMissFailed = true
					else
						for _, c in rec.cases do
							if not c.ok then
								anyMissFailed = true
								break
							end
						end
					end
				end
				stageValid = allOk
			end
		end
	end

	if not stageValid then
		process.exit(if child.code ~= 0 then child.code else 1)
	end

	-- Fail-closed cache write guard: never cache if child exited non-zero without a recorded spec failure/unload.
	if not (child.code ~= 0 and not anyMissFailed) then
		local toStore: { { key: string, payload: string } } = {}
		local storedKeys: { [string]: boolean } = {}
		for _, idx in missIndices do
			local normFile = normFiles[idx]
			local key = keys[idx]
			local rec = missResults[idx]
			if
				key ~= nil
				and not storedKeys[key]
				and not speccache.isFixturePath(normFile)
				and rec.loaded
				and rec.detail == ""
			then
				local allCasesOk = true
				for _, c in rec.cases do
					if not c.ok then
						allCasesOk = false
						break
					end
				end
				if allCasesOk then
					storedKeys[key] = true
					local entry: speccache.CacheEntry = {
						version = speccache.VERSION,
						key = key,
						file = normFile,
						luneVersion = snap.luneVersion,
						loaded = true,
						passed = #rec.cases,
						failed = 0,
						detail = "",
						seconds = rec.seconds,
						cases = rec.cases,
					}
					local payload = speccache.encodeEntry(entry)
					if #payload <= speccache.MAX_ENTRY_BYTES then
						table.insert(toStore, { key = key, payload = payload })
					end
				end
			end
		end
		if #toStore > 0 then
			speccache.writeBatch(cacheDir, toStore)
		end
	end

	local merged: { FileResult } = {}
	local totalPassed, totalFailed = 0, 0
	for i = 1, #files do
		local e = hits[i]
		local rec: FileResult
		if e ~= nil then
			rec = {
				file = files[i],
				loaded = true,
				cases = e.cases,
				detail = "",
				seconds = e.seconds,
			}
		else
			rec = missResults[i]
		end
		table.insert(merged, rec)
		if not rec.loaded then
			totalFailed += 1
		else
			for _, c in rec.cases do
				if c.ok then
					totalPassed += 1
				else
					totalFailed += 1
				end
			end
		end
	end

	updateDurationsAtomic(merged)
	if callerResults ~= nil then
		speccache.writeFileAtomic(
			homeCache,
			callerResults,
			serde.encode("json" :: "json", { jail = stageJail, files = merged })
		)
	end
	local failedSet: { [string]: boolean } = {}
	for _, rec in merged do
		if not rec.loaded then
			failedSet[rec.file] = true
		else
			for _, c in rec.cases do
				if not c.ok then
					failedSet[rec.file] = true
					break
				end
			end
		end
	end
	printSlowest(merged)
	print(speccache.summaryLine(cachedCount, #missIndices))
	printFailed(files, failedSet)
	print(`{totalPassed} passed, {totalFailed} failed, {#files} spec files`)
	process.exit(
		if totalFailed == 0 and child.code == 0 then 0 else (if child.code ~= 0 then child.code else 1)
	)
end

if
	not fenceLib.guardedRun()
	and not parsed.cacheChild
	and parsed.traceOut == nil
	and not speccache.isDisabled(process.env.ZN_SPEC_CACHE)
	and (process.env.ZN_GO_BIN or "") == ""
	and not vacuous.inCache(ROOT)
	and not parsed.reportSeconds
then
	runCacheOrchestrator()
end

-- The live daemon z-nile's live specs need (<root>/.cache/bin/znlive): built here, in the top process before the jail
-- starts, when it is missing or older than the Go sources (f0424). A guarded process (a worker) is inside the jail and skips.
if not parsed.cacheChild then
	if livebuild.wanted(HOME :: string, fs.isFile(`{ROOT}/z-nile/go/go.mod`), fenceLib.guardedRun()) then
		livebuild.ensure(ROOT)
	end
end
-- the Go zn every home's jailed specs run their fixtures' ./zn with (c0524 G2), built here before the jail starts
ensurePrebuiltZn(ROOT)

-- Guard the repository this runs in (the fence module, fence.luau in tests' lib folder): lock, fence and ref guard,
-- tripwire. This call stays alone on its line: c0660's check removes exactly that line to run specs unguarded.
require("./lib/fence").enter()

-- Browser guard: no spec may start a real browser (`tracker.sh board` opens one unless given -O). The outermost runner
-- puts recording `open` and `xdg-open` stubs first on PATH and runs itself again as a child with that PATH (Lune can't
-- change its own environment for children). Workers and nested runners see PICKMAN_OPEN_GUARD and run normally, so
-- every opener call in the whole run lands in one log; a non-empty log fails the run. A spec that tests opening
-- puts its own stubs before these.
local guard = process.env.PICKMAN_OPEN_GUARD
-- nested only when the marker names a live guard (its `open` stub exists): a stale or stray value can't switch it off
if guard == nil or guard == "" or not fs.isFile(`{guard}/open`) then
	-- under $TMPDIR explicitly: macOS mktemp -d ignores TMPDIR without a template
	local base = string.gsub(process.env.TMPDIR or "", "/+$", "")
	local made =
		process.exec("mktemp", { "-d", `{if base == "" then "/tmp" else base}/pickman-guard.XXXXXX` })
	if not made.ok then
		stdio.ewrite(`tests/run: mktemp failed: {made.stderr}\n`)
		process.exit(1)
	end
	local dir = (string.gsub(made.stdout, "%s+$", ""))
	local me = fenceLib.myPid()
	scratch.writeOwner(dir, me, fenceLib.startOf(me))
	for _, name in { "open", "xdg-open" } do
		fs.writeFile(`{dir}/{name}`, `#!/bin/sh\necho "{name} $*" >> "{dir}/opened.log"\n`)
		process.exec("chmod", { "+x", `{dir}/{name}` })
	end
	local args = { "run", RUNNER_SCRIPT, "--" }
	for _, a in process.args do
		if a ~= "--" then
			table.insert(args, a)
		end
	end
	local ok, r = pcall(function()
		return process.exec("lune", args, {
			env = withPrebuiltZn({
				PATH = `{dir}:{process.env.PATH or ""}`,
				PICKMAN_OPEN_GUARD = dir,
				ZN_LUAU_SPECS = "run",
				ZN_PROOF_CACHE = "on",
				ZN_STATIC_CACHE = "on",
			}),
			stdio = { stdout = "forward", stderr = "forward" },
		})
	end)
	if not ok then
		fs.removeDir(dir)
		stdio.ewrite(`tests/run: could not re-run itself with the browser guard (is lune on PATH?): {r}\n`)
		process.exit(1)
	end
	local log = if fs.isFile(`{dir}/opened.log`) then fs.readFile(`{dir}/opened.log`) else ""
	fs.removeDir(dir)
	if log ~= "" then
		if parsed.cacheChild and parsed.stageResults ~= nil then
			local sp = validateCachePath(parsed.stageResults)
			if sp ~= nil then
				pcall(fs.removeFile, sp)
			end
		end
		if parsed.traceOut ~= nil then
			pcall(fs.removeFile, parsed.traceOut)
		end
		print(`FAIL a spec started a browser (tracker.sh board without -O, or an unstubbed opener):\n{log}`)
		process.exit(1)
	end
	process.exit(r.code)
end

local t = require("./lib/t")

local files = parsed.files
local jobs = parsed.jobs
local fastFull = parsed.fastFull
local reportSeconds = parsed.reportSeconds
local requireAssertions = parsed.requireAssertions
local suppressSummary = parsed.cacheChild and not reportSeconds

type Outcome = { file: string, seconds: number, code: number, stdout: string, stderr: string }

local function resultsPath(): string?
	if suppressSummary then
		return validateCachePath(parsed.stageResults)
	end
	return validateCachePath(process.env.PICKMAN_RESULTS)
end
local function writeResults(path: string, list: { FileResult })
	pcall(function()
		local tmp = `{path}.{math.random(1, 1e9)}.tmp`
		fs.writeFile(
			tmp,
			serde.encode("json" :: "json", { jail = process.env.PICKMAN_TEST_JAIL or "", files = list })
		)
		fs.move(tmp, path, true)
	end)
end

-- c0178: one line when a fixture of this run was copied, not cloned, on macOS: tests/lib/trackerfix.luau leaves one marker
-- file per process (<run>.copied.<pid>, a line per fixture) in the home's templates folder, and the run that prints the summary
-- (the coordinator, or a run in one process) reads and removes this run's. A worker prints nothing.
local function copiedLine()
	local run = string.match(process.env.TMPDIR or "", "([^/]+)/*$") or ""
	local dir = ".cache/fixture-templates"
	if run == "" or not fs.isDir(dir) then
		return
	end
	local n, first = 0, nil :: string?
	for _, name in fs.readDir(dir) do
		if string.sub(name, 1, #run + 8) == run .. ".copied." then
			local ok, text = pcall(fs.readFile, `{dir}/{name}`)
			if ok then
				for line in string.gmatch(text, "[^\n]+") do
					n += 1
					first = first or (string.match(line, "^([^\t]*)") :: string)
				end
			end
			pcall(fs.removeFile, `{dir}/{name}`)
		end
	end
	if n > 0 then
		print(
			`fixtures: {n} fixture tree(s) were copied, not cloned ({first}): the clone saving is lost for them`
		)
	end
end

-- Coordinator: `jobs` lanes pull the next file in schedule order and run it as a one-file, one-job runner process.
local checkActive, exemptList, parentId, isCacheFixture = readVacuousState(requireAssertions)
if isCacheFixture then
	if not reportSeconds then
		print("assertion check off: fixture under .cache")
	end
elseif parentId ~= nil then
	local offLine = `assertion check off: started by exempt {parentId}`
	if requireAssertions then
		print(offLine)
	elseif not reportSeconds then
		stdio.ewrite(offLine .. "\n")
	end
end

local function workerArgs(specFile: string): { string }
	local out = { "run", RUNNER_SCRIPT, "--", "--jobs", "1", "--report-seconds" }
	if requireAssertions then
		table.insert(out, "--require-assertions")
	end
	table.insert(out, specFile)
	return out
end

local function runWorker(
	file: string,
	part: string?,
	exemptParent: string?,
	useLane: boolean,
	traceDir: string?,
	manifestFile: string?
): Outcome
	local started = os.clock()
	local wargs = workerArgs(file)
	local command, args = "lune", wargs
	local lanes = if useLane then process.env.PICKMAN_WORKER_LANES else nil
	if lanes ~= nil and lanes ~= "" then
		command = "perl"
		args = { "-e", fenceLib.WORKER_LANE, lanes, "lune" }
		for _, a in wargs do
			table.insert(args, a)
		end
	end
	local env: { [string]: string } = {
		-- a fixture's ./zn land must not start the net, and a worker does not measure itself
		PICKMAN_WATCH_NET = "off",
		ZN_MEASURED = "1",
		ZN_LUAU_SPECS = "run",
		-- R0310 final-review-001 F1: the watch net runs the gate with ZN_PROOF_CACHE=off and ZN_STATIC_CACHE=off so the
		-- outer gate is uncached; a spec's fixture gate must not inherit that, or a spec that proves the cache sees none.
		-- A Lune child cannot have a variable taken away, so each is set to its default; a case that wants it off sets it.
		ZN_PROOF_CACHE = "on",
		ZN_STATIC_CACHE = "on",
	}
	withPrebuiltZn(env)
	if part then
		env.PICKMAN_RESULTS = part
	end
	if exemptParent then
		env.ZN_VACUOUS_PARENT = exemptParent
	end
	if traceDir then
		local inherited = process.env.ZN_SPEC_TRACE
		env.ZN_SPEC_TRACE = if inherited ~= nil and inherited ~= ""
			then `{traceDir}:{inherited}`
			else traceDir
	end
	if manifestFile then
		env.ZN_FIXTURE_MANIFEST = manifestFile
	end
	local ok, r = pcall(process.exec, command, args, { env = env })
	return {
		file = file,
		seconds = os.clock() - started,
		code = if ok then r.code else -1,
		stdout = if ok then r.stdout else "",
		stderr = if ok then r.stderr else tostring(r),
	}
end

local function splitOutcome(o: Outcome): (number?, number?, { string })
	local lines = {}
	-- the child's own timing, printed before the summary: the parent's clock includes the wait for a shared lane
	local own: number? = nil
	for line in string.gmatch(o.stdout, "[^\n]+") do
		local s = string.match(line, "^seconds (%d+%.%d+)$")
		if s then
			own = tonumber(s)
		else
			table.insert(lines, line)
		end
	end
	if own ~= nil then
		o.seconds = own
	end
	local last = lines[#lines]
	local p, f = string.match(last or "", "^(%d+) passed, (%d+) failed, 1 spec files$")
	if p ~= nil and f ~= nil and not (o.code ~= 0 and tonumber(f) == 0) then
		table.remove(lines)
		return tonumber(p), tonumber(f), lines
	end
	return nil, nil, lines
end

local function readWorkerPart(part: string, file: string, code: number, seconds: number): FileResult
	local got: FileResult? = nil
	local readOk, text = pcall(fs.readFile, part)
	if readOk then
		local decOk, doc = pcall(serde.decode, "json" :: "json", text :: string)
		if decOk and type(doc) == "table" and type((doc :: any).files) == "table" then
			local first = (doc :: any).files[1]
			-- a part names its own file: a spec that overwrote another worker's part cannot speak for it
			if type(first) == "table" and first.file == file then
				got = first
			end
		end
		pcall(fs.removeFile, part)
	end
	return got
		or {
			file = file,
			loaded = false,
			cases = {},
			detail = `FAIL {file}: worker exited with code {code}`,
			seconds = seconds,
		}
end

local function collectWorkerTrace(dir: string): { string }
	local cmds: { string } = {}
	local okRead, entries = pcall(fs.readDir, dir)
	if okRead and type(entries) == "table" then
		for _, entryName in entries :: { string } do
			if string.match(entryName, "^[a-z][a-z%-]*$") ~= nil then
				table.insert(cmds, entryName)
			end
			local childPath = `{dir}/{entryName}`
			if fs.isFile(childPath) then
				pcall(fs.removeFile, childPath)
			end
		end
	end
	table.sort(cmds)
	local rm = process.exec("rmdir", { dir })
	if not rm.ok then
		stdio.ewrite(`tests/run: could not remove {dir}\n`)
	end
	return cmds
end

local function nextManifestPath(tag: string): string
	local tmpBase = (string.gsub(process.env.TMPDIR or "", "/+$", ""))
	if tmpBase == "" then
		tmpBase = "/tmp"
	end
	return `{tmpBase}/zn-manifest-{tag}-{math.random(1, 1e9)}.txt`
end

local function runConcurrently()
	local outcomes: { Outcome } = {}
	local passed, failed = 0, 0
	local failedFiles: { [string]: boolean } = {}
	local function report(o: Outcome, manifestFile: string?)
		local p, f, lines = splitOutcome(o)
		if p ~= nil and f ~= nil then
			passed += p
			failed += f
			if f > 0 then
				failedFiles[o.file] = true
			end
			if #lines > 0 then
				print(table.concat(lines, "\n"))
			end
			print(`{if f == 0 then "PASS" else "FAIL"} {o.file}: {p} passed, {f} failed`)
			if f == 0 and o.code == 0 then
				scratch.cleanupSpecFixtures(`{HERE}/.cache`, o.file, manifestFile)
			elseif manifestFile then
				pcall(fs.removeFile, manifestFile)
			end
		else
			failed += 1
			failedFiles[o.file] = true
			local all = {}
			for line in string.gmatch(o.stdout .. o.stderr, "[^\n]+") do
				table.insert(all, line)
			end
			local tail = table.concat(all, "\n", math.max(1, #all - 24), #all)
			print(`FAIL {o.file}: worker exited with code {o.code}` .. if tail ~= "" then `\n{tail}` else "")
			o.stderr = ""
			if manifestFile then
				pcall(fs.removeFile, manifestFile)
			end
		end
		if o.stderr ~= "" then
			stdio.ewrite(o.stderr)
		end
	end

	local resultsFile = resultsPath()
	local traceOut = parsed.traceOut
	local physTraceRoot: string? = nil
	local tracedByIndex: { [number]: { string } } = {}
	if traceOut ~= nil then
		fs.writeDir(".cache/spec-trace")
		local pr = process.exec("pwd", { "-P" }, { cwd = ".cache/spec-trace" })
		if not pr.ok then
			stdio.ewrite(`tests/run: pwd -P failed for .cache/spec-trace: {pr.stderr}\n`)
			process.exit(1)
		end
		physTraceRoot = (string.gsub(pr.stdout, "%s+$", ""))
	end
	local queue = schedule.order(files, recorded())
	local nextIndex, running = 1, math.min(jobs, #files)
	for _ = 1, math.min(jobs, #files) do
		task.spawn(function()
			while nextIndex <= #queue do
				local index = queue[nextIndex]
				nextIndex += 1
				local file = files[index]
				local part = if resultsFile then `{resultsFile}.{index}` else nil
				local normFile = fenceLib.normalize(file)
				local exemptParent = if checkActive
						and exemptList ~= nil
						and vacuous.exempt(exemptList, normFile)
					then vacuous.itemOf(normFile)
					else nil
				local workerTraceDir: string? = nil
				if physTraceRoot ~= nil then
					workerTraceDir = `{physTraceRoot}/{index}-{math.random(1, 1e9)}`
					fs.writeDir(workerTraceDir :: string)
				end
				local manifestFile = nextManifestPath(`w{index}`)
				local outcome = runWorker(file, part, exemptParent, true, workerTraceDir, manifestFile)
				if workerTraceDir ~= nil then
					tracedByIndex[index] = collectWorkerTrace(workerTraceDir :: string)
				end
				outcomes[index] = outcome
				report(outcome, manifestFile)
			end
			running -= 1
		end)
	end
	while running > 0 do
		task.wait(0.005)
	end

	if traceOut ~= nil then
		if failed == 0 then
			local rows: { { spec: string, cmds: string } } = {}
			for index, file in files do
				local repoRel = fenceLib.normalize(HOME_PREFIX .. fenceLib.normalize(file))
				local cmds = tracedByIndex[index] or {}
				table.insert(rows, {
					spec = repoRel,
					cmds = if #cmds > 0 then table.concat(cmds, ",") else "-",
				})
			end
			table.sort(rows, function(a, b)
				return a.spec < b.spec
			end)
			local lines: { string } = {}
			for _, row in rows do
				table.insert(lines, `{row.spec}\t{row.cmds}`)
			end
			local content = if #lines > 0 then table.concat(lines, "\n") .. "\n" else ""
			if not speccache.writeFileAtomic(HERE .. "/.cache", traceOut, content) then
				stdio.ewrite(`tests/run: could not write trace output to {traceOut}\n`)
				process.exit(1)
			end
		elseif fs.isFile(traceOut) or process.exec("test", { "-L", traceOut }).ok then
			pcall(fs.removeFile, traceOut)
		end
	end

	-- record this run's durations, merged over what an earlier run recorded; written to a temporary file and renamed
	-- over the record, so a concurrent reader sees the old record or the new one, never a truncated one (design review
	-- 001 F5); not written when the run had none of the home's files. A failure to write costs only the order.
	if not suppressSummary then
		local runs: schedule.Durations = {}
		local any = false
		for _, o in outcomes do
			-- the home's own spec files only: a spec's nested run of a fixture's files (under .cache) is not this home's
			if string.sub(o.file, 1, 6) == "tests/" then
				runs[o.file] = o.seconds
				any = true
			end
		end
		if any then
			-- a full run (no files named) knows every spec file of the home: lines for files gone since are dropped
			local keep: { [string]: boolean }? = nil
			if fastFull then
				local k: { [string]: boolean } = {}
				for _, f in files do
					k[f] = true
				end
				keep = k
			end
			pcall(function()
				fs.writeDir(".cache")
				local tmp = `{DURATIONS}.{math.random(1, 1e9)}{string.format("%.0f", os.clock() * 1e6)}.tmp`
				fs.writeFile(tmp, schedule.render(recorded(), runs, keep))
				fs.move(tmp, DURATIONS, true)
			end)
		end
	end

	-- the workers' part files, merged in file order and removed; a worker that died left none: its file is not loaded
	if resultsFile then
		local merged: { FileResult } = {}
		for index, o in outcomes do
			table.insert(merged, readWorkerPart(`{resultsFile}.{index}`, o.file, o.code, o.seconds))
		end
		writeResults(resultsFile, merged)
	end

	copiedLine()
	if not suppressSummary then
		local bySpeed = table.clone(outcomes)
		table.sort(bySpeed, function(a, b)
			return a.seconds > b.seconds
		end)
		local slowest = {}
		for i = 1, math.min(3, #bySpeed) do
			table.insert(slowest, string.format("%s %.1fs", bySpeed[i].file, bySpeed[i].seconds))
		end
		print(`slowest: {table.concat(slowest, ", ")}`)
		printFailed(files, failedFiles)
		print(`{passed} passed, {failed} failed, {#files} spec files`)
	end
	process.exit(if failed == 0 then 0 else 1)
end

if parsed.traceOut ~= nil or (jobs > 1 and (#files >= 2 or (parsed.forceConcurrent and #files >= 1))) then
	runConcurrently()
end

local passed, failed = 0, 0
local serialFailed: { [string]: boolean } = {}
local results: { FileResult } = {}
local resultsFile = resultsPath()
for fileIndex, file in files do
	local normFile = fenceLib.normalize(file)
	local fileExempt = exemptList ~= nil and vacuous.exempt(exemptList, normFile)
	local fileItem = if fileExempt then vacuous.itemOf(normFile) else nil
	if checkActive and fileItem ~= nil then
		-- Exempt files run in a child worker with ZN_VACUOUS_PARENT in the OS environment so nested runner
		-- invocations inherit it (Lune's process.env mutations are not inherited by child processes).
		local part = if resultsFile then `{resultsFile}.exempt-{fileIndex}` else nil
		local manifestFile = if not reportSeconds then nextManifestPath(`e{fileIndex}`) else nil
		local outcome = runWorker(file, part, fileItem, false, nil, manifestFile)
		local p, f, lines = splitOutcome(outcome)
		if p ~= nil and f ~= nil then
			passed += p
			failed += f
			if f > 0 then
				serialFailed[file] = true
			end
			if #lines > 0 then
				print(table.concat(lines, "\n"))
			end
			if not reportSeconds then
				if f == 0 and outcome.code == 0 then
					scratch.cleanupSpecFixtures(`{HERE}/.cache`, file, manifestFile)
				elseif manifestFile then
					pcall(fs.removeFile, manifestFile)
				end
			end
		else
			failed += 1
			serialFailed[file] = true
			local all = {}
			for line in string.gmatch(outcome.stdout .. outcome.stderr, "[^\n]+") do
				table.insert(all, line)
			end
			local tail = table.concat(all, "\n", math.max(1, #all - 24), #all)
			print(
				`FAIL {file}: worker exited with code {outcome.code}` .. if tail ~= "" then `\n{tail}` else ""
			)
			outcome.stderr = ""
			if manifestFile then
				pcall(fs.removeFile, manifestFile)
			end
		end
		if outcome.stderr ~= "" then
			stdio.ewrite(outcome.stderr)
		end
		if part then
			table.insert(results, readWorkerPart(part, file, outcome.code, outcome.seconds))
		end
		continue
	end
	-- Rotate per-file manifest for serial runs so a later passing spec never cleans an earlier failing spec's fixtures.
	local serialManifest: string? = nil
	if not reportSeconds then
		serialManifest = nextManifestPath(`s{fileIndex}`)
		process.env.ZN_FIXTURE_MANIFEST = serialManifest
	end
	-- require paths are relative to this file (z-nile/tests/run.luau); a spec path is relative to the folder the run
	-- started in (a project's home, c0120)
	local started = os.clock()
	local modPath = "../../" .. HOME_PREFIX .. string.gsub(file, "%.luau$", "")
	local ok, spec = pcall(require, modPath)
	if not ok or type(spec) ~= "table" or type((spec :: any).cases) ~= "table" then
		failed += 1
		serialFailed[file] = true
		local line = `FAIL {file}: could not load spec: {spec}`
		print(line)
		table.insert(
			results,
			{ file = file, loaded = false, cases = {}, detail = line, seconds = os.clock() - started }
		)
		if serialManifest then
			process.env.ZN_FIXTURE_MANIFEST = ""
			pcall(fs.removeFile, serialManifest)
		end
		continue
	end
	local record: FileResult = { file = file, loaded = true, cases = {}, detail = "", seconds = 0 }
	local fileFailed = false
	for _, case in (spec :: Spec).cases do
		t.reset()
		local err: any = nil
		local cOk = xpcall(case.fn, function(e: any)
			err = e
		end)
		if checkActive and cOk and not fileExempt and t.assertions() == 0 then
			cOk = false
			err = vacuous.message(file, case.name)
		end
		table.insert(record.cases, { name = case.name, ok = cOk })
		if cOk then
			passed += 1
		else
			failed += 1
			fileFailed = true
			serialFailed[file] = true
			local line = `FAIL {file} :: {case.name}\n     {err}`
			print(line)
			record.detail ..= (if record.detail == "" then "" else "\n") .. line
		end
	end
	if serialManifest then
		process.env.ZN_FIXTURE_MANIFEST = ""
		if not fileFailed then
			scratch.cleanupSpecFixtures(`{HERE}/.cache`, file, serialManifest)
		else
			pcall(fs.removeFile, serialManifest)
		end
	end
	record.seconds = os.clock() - started
	table.insert(results, record)
end
if resultsFile then
	writeResults(resultsFile, results)
end

-- the coordinator asks for this so its duration is the spec's own run, not the wait for a shared lane
if reportSeconds and #results == 1 then
	print(string.format("seconds %.3f", results[1].seconds))
end
if not reportSeconds then
	copiedLine()
end
if not suppressSummary then
	if not reportSeconds then
		printFailed(files, serialFailed)
	end
	print(`{passed} passed, {failed} failed, {#files} spec files`)
end
process.exit(if failed == 0 then 0 else 1)
-- a project home requires this file as its own runner (pickman/tests/run.luau, c0120); a module returns one value
return nil
