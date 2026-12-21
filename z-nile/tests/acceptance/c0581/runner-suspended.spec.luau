--!strict
-- c0581 AC2: the spec runner (z-nile/tests/run.luau) under the suspension, end to end, on a copy of the runner
-- in a fresh repository under $TMPDIR (f0507's pattern). Its origin/main is the repository itself, so a commit and a
-- fetch set what origin/main says. `old` and `slowone` fail when they run, so a SKIP line with a passing run proves
-- they did not run.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REAL_HOME = string.gsub(process.env.HOME or "", "/+$", "")
local REQ = "req" .. "uire"
local ON = '[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "suspended"\n'
local OWN = ".trackers/z-nile/issues/c9999/acceptance/own.spec.luau"
local PROBE = ".trackers/z-nile/issues/c9999/experiments/probe.spec.luau"

type ExecResult = { ok: boolean, code: number, stdout: string, stderr: string }

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function lastLine(s: string): string
	local last = ""
	for line in string.gmatch(s, "[^\n]+") do
		last = line
	end
	return last
end

local function physical(path: string): string
	local r = process.exec("sh", { "-c", 'cd "$1" && pwd -P', "_", path })
	t.assert(r.ok, `physical({path}) failed: {r.stderr}`)
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function makeTempDir(prefix: string): string
	local base = string.gsub(process.env.TMPDIR or "", "/+$", "")
	if base == "" then
		base = `{TOP}/z-nile/.cache`
	end
	if not fs.isDir(base) then
		fs.writeDir(base)
	end
	local r = process.exec("mktemp", { "-d", `{base}/{prefix}.XXXXXX` })
	t.assert(r.ok, `mktemp failed: {r.stderr}`)
	return physical((string.gsub(r.stdout, "%s+$", "")))
end

local function writeAt(root: string, rel: string, text: string)
	local full = `{root}/{rel}`
	local parent = string.match(full, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(full, text)
end

local function copyTree(srcRoot: string, dstRoot: string, rel: string)
	local src = `{srcRoot}/{rel}`
	if not fs.isFile(src) and not fs.isDir(src) then
		return
	elseif fs.isDir(src) then
		for _, name in fs.readDir(src) do
			copyTree(srcRoot, dstRoot, `{rel}/{name}`)
		end
	else
		writeAt(dstRoot, rel, fs.readFile(src))
	end
end

-- git in the fresh $TMPDIR fixture only: no redirecting flag, and the fixture is git's own top
local function tmpGit(tmp: string, repo: string, args: { string }): string
	for _, a in args do
		t.assert(
			a ~= "-C"
				and a ~= "--git-dir"
				and a ~= "--work-tree"
				and string.sub(a, 1, 10) ~= "--git-dir="
				and string.sub(a, 1, 12) ~= "--work-tree=",
			`refusing redirecting git flag: {a}`
		)
	end
	local physRepo = physical(repo)
	t.assert(string.sub(physRepo, 1, #tmp + 1) == tmp .. "/", `refusing git outside the fixture: {physRepo}`)
	local top = process.exec("git", { "rev-parse", "--show-toplevel" }, { cwd = physRepo })
	t.assert(
		top.ok and (string.gsub(top.stdout, "%s+$", "")) == physRepo,
		`not the fixture's top: {physRepo}`
	)
	local r = process.exec("git", args, { cwd = physRepo })
	t.assert(r.ok, `git {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`)
	return r.stdout
end

local function commitAll(tmp: string, repo: string, msg: string, paths: { string }?)
	local add = { "add", "-A" }
	if paths then
		add = { "add", "-A", "--" }
		for _, p in paths do
			table.insert(add, p)
		end
	end
	tmpGit(tmp, repo, add)
	local commit = { "-c", "user.name=c0581", "-c", "user.email=c0581@example.invalid", "commit", "-qm", msg }
	if paths then
		table.insert(commit, "--")
		for _, p in paths do
			table.insert(commit, p)
		end
	end
	tmpGit(tmp, repo, commit)
end

local function spec(name: string, body: string): string
	return table.concat({
		"--!strict",
		`local process = {REQ}("@lune/process")`,
		`local t = {REQ}("@tests/lib/t")`,
		"local _ = process",
		`return t.spec("{name}", function(it)`,
		`\tit("{name} case", function()`,
		body,
		"\tend)",
		"end)",
		"",
	}, "\n")
end
local PASSES = "\t\tt.expect(true).toBe(true)"
local function fails(name: string): string
	return `\t\terror("ran {name}")`
end

type World = { tmp: string, repo: string, main: string, home: string, fakeHome: string }

local function build(tag: string): World
	local tmp = makeTempDir(`c0581-{tag}`)
	local repo = `{tmp}/repo`
	local fakeHome = `{tmp}/home`
	fs.writeDir(repo)
	fs.writeDir(fakeHome)
	if fs.isDir(`{REAL_HOME}/.rokit`) then
		t.assert(process.exec("ln", { "-s", `{REAL_HOME}/.rokit`, `{fakeHome}/.rokit` }).ok, "link .rokit")
	end
	for _, rel in
		{
			"z-nile/tests/run.luau",
			"z-nile/tests/lib",
			"z-nile/tests/vacuous-exempt.txt",
			"zn",
			"z-nile/lib",
			"z-nile/projects.toml",
			"z-nile/.luaurc",
			"pickman/tests/run.luau",
			"pickman/tests/lib/t.luau",
			"pickman/.luaurc",
			"portal/tests/run.luau",
			"portal/tests/lib/t.luau",
			"portal/.luaurc",
			".luaurc",
			"rokit.toml",
			".gitignore",
		}
	do
		copyTree(TOP, repo, rel)
	end
	-- c0524: the fixture's ./zn (the shim, which runs the outer runner's prebuilt Go zn) replaces the Luau engine files
	t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod the fixture's ./zn")
	if fs.isDir(`{repo}/z-nile/lib/git-hooks`) then
		process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` })
	end
	-- the copy runs unjailed inside this spec's jail (f0507's pattern): its one fence.enter() line goes
	local runPath = `{repo}/z-nile/tests/run.luau`
	local stripped, count = string.gsub(fs.readFile(runPath), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
	t.assert(count == 1, "expected exactly one fence.enter() line in z-nile/tests/run.luau")
	stripped = string.gsub(stripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
	fs.writeFile(runPath, stripped)
	writeAt(repo, ".trackers/pickman/.gitkeep", "")
	writeAt(repo, ".trackers/portal/.gitkeep", "")
	writeAt(repo, "pickman/src/Sample.luau", "--!strict\nreturn { value = 1 }\n")
	writeAt(repo, "portal/default.project.json", '{"name":"portal"}\n')
	writeAt(repo, "z-nile/tests/vacuous-exempt.txt", "# fixture\nc9999\n")

	writeAt(repo, "z-nile/settings.toml", ON)
	writeAt(repo, "z-nile/tests/slow.tsv", "1.00\ttests/slowone.spec.luau\n")
	writeAt(repo, "z-nile/tests/old.spec.luau", spec("old", fails("old")))
	writeAt(repo, "z-nile/tests/slowone.spec.luau", spec("slowone", fails("slowone")))
	writeAt(repo, "z-nile/tests/edited.spec.luau", spec("edited", PASSES))
	-- a repository-guard spec (suspend.GUARDS): unchanged on the branch, and it still runs
	-- c0720 override: repo-fence moved to Go; seed c0193/tree.spec.luau as the remaining suspend.GUARDS spec
	writeAt(repo, "z-nile/tests/acceptance/c0193/tree.spec.luau", spec("tree", PASSES))
	-- a ticket's own specs run, and every runner they start is told to run what it is given
	writeAt(repo, OWN, spec("own", '\t\tt.expect(process.env.ZN_LUAU_SPECS).toBe("run")'))
	writeAt(repo, PROBE, spec("probe", PASSES))

	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init")
	commitAll(tmp, repo, "seed")
	tmpGit(tmp, repo, { "remote", "add", "origin", repo })
	-- main lives in its own worktree, so origin/main can move while the branch, `work`, stays where it forked
	tmpGit(tmp, repo, { "worktree", "add", "-q", "-b", "work", `{tmp}/branch`, "main" })
	local branch = `{tmp}/branch`
	tmpGit(tmp, branch, { "fetch", "-q", "origin" })
	-- the branch's own work: one suite spec edited, one added and not yet tracked
	writeAt(branch, "z-nile/tests/edited.spec.luau", spec("edited", PASSES) .. "-- edited on the branch\n")
	writeAt(branch, "z-nile/tests/new.spec.luau", spec("new", PASSES))
	return { tmp = tmp, repo = branch, main = repo, home = `{branch}/z-nile`, fakeHome = fakeHome }
end

-- a commit on main (in its own worktree) and a fetch in the branch, so origin/main moves and the branch does not
local function onMain(w: World, rel: string, text: string?, msg: string)
	if text == nil then
		tmpGit(w.tmp, w.main, { "rm", "-q", "--", rel })
	else
		writeAt(w.main, rel, text)
		tmpGit(w.tmp, w.main, { "add", "--", rel })
	end
	tmpGit(
		w.tmp,
		w.main,
		{ "-c", "user.name=c0581", "-c", "user.email=c0581@example.invalid", "commit", "-qm", msg }
	)
	tmpGit(w.tmp, w.repo, { "fetch", "-q", "origin" })
end

-- origin/main's z-nile/settings.toml becomes `text` (nil: no such file)
local function setMain(w: World, text: string?)
	onMain(w, "z-nile/settings.toml", text, "the switch")
end

local function run(w: World, args: { string }, extra: { [string]: string }?): ExecResult
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	-- this spec runs under a runner that told it to run everything: the fixture's runner is an outermost one again
	local env: { [string]: string } = {
		HOME = w.fakeHome,
		ZN_LUAU_SPECS = "",
		ZN_MEASURED = "1",
		ZN_SPEC_CACHE = "",
		PICKMAN_RESULTS = "",
		PICKMAN_JOBS = "",
		PICKMAN_OPEN_GUARD = "",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	local r = process.exec("lune", argv, { cwd = w.home, env = env })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function show(r: ExecResult): string
	return `code {r.code}\n--- stdout\n{r.stdout}\n--- stderr\n{r.stderr}`
end

local function skipped(r: ExecResult, name: string): boolean
	return has(r.stdout, `SKIP tests/{name}.spec.luau`) and not has(r.stdout .. r.stderr, `ran {name}`)
end

local function ran(r: ExecResult, name: string): boolean
	return r.code ~= 0 and has(r.stdout .. r.stderr, `ran {name}`)
end

return t.spec("c0581: the runner under the suspension", function(it)
	local w = build("runner")

	it("AC2: an unchanged suite spec is reported SKIP, is not run, and the run passes", function()
		local r = run(w, { "tests/old.spec.luau" })
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
		t.expect(lastLine(r.stdout)).toBe("0 passed, 0 failed, 0 spec files")
	end)

	it("AC2: the gate's affected, full and slow forms skip every unchanged suite spec", function()
		-- check.sh --affected: `tests/run -- --exclude-slow <selection>`
		local r = run(
			w,
			{ "--exclude-slow", "tests/old.spec.luau", "tests/slowone.spec.luau", "tests/edited.spec.luau" }
		)
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
		t.assert(not has(r.stdout .. r.stderr, "ran slowone"), show(r))
		t.expect(lastLine(r.stdout)).toBe("1 passed, 0 failed, 1 spec files")
		-- check.sh --full: `tests/run` with no file
		r = run(w, {})
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
		t.expect(lastLine(r.stdout)).toBe("3 passed, 0 failed, 3 spec files")
		-- check.sh --slow: `tests/run -- --slow`
		r = run(w, { "--slow" })
		t.assert(r.code == 0 and skipped(r, "slowone"), show(r))
		t.expect(lastLine(r.stdout)).toBe("0 passed, 0 failed, 0 spec files")
	end)

	it("AC2: a suite spec the branch changed or added still runs", function()
		local r = run(w, { "tests/edited.spec.luau", "tests/new.spec.luau", "tests/old.spec.luau" })
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
		t.expect(lastLine(r.stdout)).toBe("2 passed, 0 failed, 2 spec files")
	end)

	it("AC2: a repository-guard spec runs while an unchanged suite spec beside it skips", function()
		-- c0720 override: c0193/tree.spec.luau is the remaining suspend.GUARDS spec
		local r = run(w, { "tests/old.spec.luau", "tests/acceptance/c0193/tree.spec.luau" })
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
		t.assert(not has(r.stdout, "SKIP tests/acceptance/c0193/tree.spec.luau"), show(r))
		t.expect(lastLine(r.stdout)).toBe("1 passed, 0 failed, 1 spec files")
	end)

	it(
		"AC2: a ticket's own acceptance and experiment specs always run, by relative or absolute path",
		function()
			local r = run(w, { `../{OWN}`, `../{PROBE}`, "tests/old.spec.luau" })
			t.assert(r.code == 0 and skipped(r, "old"), show(r))
			t.expect(lastLine(r.stdout)).toBe("2 passed, 0 failed, 2 spec files")
			r = run(w, { `{w.repo}/{OWN}`, "tests/old.spec.luau" })
			t.assert(r.code == 0 and skipped(r, "old"), show(r))
			t.expect(lastLine(r.stdout)).toBe("1 passed, 0 failed, 1 spec files")
		end
	)

	it("AC2: with PICKMAN_RESULTS every skipped file has a record with no case", function()
		local results = `{w.home}/.cache/c0581-results.json`
		pcall(fs.removeFile, results)
		local r = run(w, { `../{OWN}`, "tests/old.spec.luau" }, { PICKMAN_RESULTS = results })
		t.assert(r.code == 0, show(r))
		local doc = serde.decode("json", fs.readFile(results)) :: any
		local byFile: { [string]: any } = {}
		for _, rec in doc.files do
			byFile[rec.file] = rec
		end
		t.expect(byFile["tests/old.spec.luau"].loaded).toBe(true)
		t.expect(#byFile["tests/old.spec.luau"].cases).toBe(0)
		t.expect(byFile[`../{OWN}`].cases[1].ok).toBe(true)
		-- a run that skipped every file still writes the file
		fs.removeFile(results)
		r = run(w, { "tests/old.spec.luau" }, { PICKMAN_RESULTS = results })
		t.assert(r.code == 0, show(r))
		doc = serde.decode("json", fs.readFile(results)) :: any
		t.expect(#doc.files).toBe(1)
		t.expect(doc.files[1].file).toBe("tests/old.spec.luau")
		t.expect(#doc.files[1].cases).toBe(0)
	end)

	-- c0545 override: the gate queue is gone, so the measured wrapper is observed by the row `zn run` appends
	-- (c0524: the Go zn, which the fixture's ./zn shim runs from the outer runner's ZN_PREBUILT_ZN)
	it("AC2: a run that skips every file ends before the measured wrapper", function()
		local outer = { ZN_MEASURED = "" }
		local rowFile = "measure.tsv"
		local measure = `{w.repo}/.cache/{rowFile}`
		local function rows(): number
			return if fs.isFile(measure) then #string.split(fs.readFile(measure), "\n") else 0
		end
		local before = rows()
		local r = run(w, { "tests/old.spec.luau" }, outer)
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
		t.expect(rows()).toBe(before)
		-- a run with something left to run goes through the measured wrapper as before
		r = run(w, { `../{PROBE}`, "tests/old.spec.luau" }, outer)
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
		t.assert(rows() > before, show(r))
	end)

	it("AC2: ZN_LUAU_SPECS=run runs every spec it is given", function()
		local r = run(w, { "tests/old.spec.luau" }, { ZN_LUAU_SPECS = "run" })
		t.assert(ran(r, "old"), show(r))
	end)

	it(
		"AC2: only origin/main's switch suspends: not the working tree's, not a missing origin/main",
		function()
			setMain(w, nil)
			-- the branch's working tree says suspended; origin/main does not
			writeAt(w.repo, "z-nile/settings.toml", ON)
			local r = run(w, { "tests/old.spec.luau" })
			t.assert(ran(r, "old"), show(r))
			-- an unsuspended runner still tells every runner it starts to run what it is given
			r = run(w, { `../{OWN}` })
			t.assert(r.code == 0, show(r))
			setMain(w, ON)
			r = run(w, { "tests/old.spec.luau" })
			t.assert(r.code == 0 and skipped(r, "old"), show(r))
			-- no origin/main at all: nothing is suspended
			tmpGit(w.tmp, w.repo, { "update-ref", "-d", "refs/remotes/origin/main" })
			r = run(w, { "tests/old.spec.luau" })
			t.assert(ran(r, "old"), show(r))
			tmpGit(w.tmp, w.repo, { "fetch", "-q", "origin" })
		end
	)

	it("AC2: a switch origin/main cannot read runs every spec and names the file", function()
		setMain(w, '[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "off"\n')
		local r = run(w, { "tests/old.spec.luau" })
		t.assert(ran(r, "old") and has(r.stderr, "z-nile/settings.toml"), show(r))
		setMain(w, ON)
		r = run(w, { "tests/old.spec.luau" })
		t.assert(r.code == 0 and skipped(r, "old"), show(r))
	end)

	it(
		"AC2: a suite spec only main changed since the branch forked is not the branch's: it still skips",
		function()
			onMain(
				w,
				"z-nile/tests/old.spec.luau",
				spec("old", fails("old")) .. "-- changed on main\n",
				"main edits old"
			)
			local r = run(w, { "tests/old.spec.luau" })
			t.assert(r.code == 0 and skipped(r, "old"), show(r))
		end
	)

	it("AC2: when the branch's changes cannot be read, every spec runs and the runner says why", function()
		local index = `{w.main}/.git/worktrees/branch/index`
		t.assert(fs.isFile(index), `no index at {index}`)
		local saved = fs.readFile(index)
		fs.writeFile(index, "not an index")
		local ok, r = pcall(run, w, { "tests/old.spec.luau" })
		fs.writeFile(index, saved)
		t.assert(ok, tostring(r))
		local res = r :: ExecResult
		t.assert(ran(res, "old") and has(res.stderr, "could not read which z-nile specs changed"), show(res))
		-- the index is back: the branch's changes read again and old skips
		res = run(w, { "tests/old.spec.luau" })
		t.assert(res.code == 0 and skipped(res, "old"), show(res))
	end)
end)
