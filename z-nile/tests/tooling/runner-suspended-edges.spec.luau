--!strict
-- c0581 (final-review-001 F1, F4, F5): the edges of the spec runner's suspension, end to end, on a copy of the runner in
-- a fresh repository under $TMPDIR whose origin/main suspends z-nile's Luau specs (AC2's pattern). The fixture sits
-- below a `.cache` folder, so the assertion check is off unless `--require-assertions` turns it on. `old` fails when
-- it runs, so a SKIP line with a passing run proves it did not run.
local fs = require("@lune/fs")
local process = require("@lune/process")
local suspend = require("@tests/lib/suspend")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REAL_HOME = string.gsub(process.env.HOME or "", "/+$", "")
local REQ = "req" .. "uire"
local ON = '[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "suspended"\n'

type ExecResult = { ok: boolean, code: number, stdout: string, stderr: string }

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function physical(path: string): string
	local r = process.exec("sh", { "-c", 'cd "$1" && pwd -P', "_", path })
	t.assert(r.ok, `physical({path}) failed: {r.stderr}`)
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function makeTempDir(prefix: string): string
	local base = string.gsub(process.env.TMPDIR or "", "/+$", "")
	if base == "" then
		base = "/tmp"
	end
	local physBase = if fs.isDir(base) then physical(base) else "/tmp"
	if physBase == TOP or string.sub(physBase, 1, #TOP + 1) == TOP .. "/" then
		base = "/tmp"
	end
	local r = process.exec("mktemp", { "-d", `{base}/{prefix}.XXXXXX` })
	t.assert(r.ok, `mktemp failed: {r.stderr}`)
	local made = physical((string.gsub(r.stdout, "%s+$", "")))
	t.assert(made ~= TOP and string.sub(made, 1, #TOP + 1) ~= TOP .. "/", `temp dir inside TOP: {made}`)
	return made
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
	if fs.isDir(src) then
		for _, name in fs.readDir(src) do
			copyTree(srcRoot, dstRoot, `{rel}/{name}`)
		end
	elseif fs.isFile(src) then
		writeAt(dstRoot, rel, fs.readFile(src))
	end
end

-- git in the fresh $TMPDIR fixture only: the fixture is git's own top
local function tmpGit(tmp: string, repo: string, args: { string })
	local physRepo = physical(repo)
	t.assert(string.sub(physRepo, 1, #tmp + 1) == tmp .. "/", `refusing git outside the fixture: {physRepo}`)
	local top = process.exec("git", { "rev-parse", "--show-toplevel" }, { cwd = physRepo })
	t.assert(
		top.ok and (string.gsub(top.stdout, "%s+$", "")) == physRepo,
		`not the fixture's top: {physRepo}`
	)
	local r = process.exec("git", args, { cwd = physRepo })
	t.assert(r.ok, `git {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`)
end

local function spec(name: string, body: string): string
	return table.concat({
		"--!strict",
		`local t = {REQ}("@tests/lib/t")`,
		`return t.spec("{name}", function(it)`,
		`\tit("{name} case", function()`,
		body,
		"\tend)",
		"end)",
		"",
	}, "\n")
end

type World = { home: string, fakeHome: string }

local function build(): World
	local tmp = makeTempDir("c0581-edges")
	-- below a .cache folder: the assertion check is off there unless --require-assertions is given
	local repo = `{tmp}/.cache/repo`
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
			"z-nile/lib",
			"zn",
			"z-nile/projects.toml",
			"z-nile/.luaurc",
			".luaurc",
			"rokit.toml",
			".gitignore",
		}
	do
		copyTree(TOP, repo, rel)
	end
	-- the registry's reader (Go ./zn roots, c0524): the fence refuses a registry whose ./zn does not run
	t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod +x zn")
	-- the copy runs unjailed inside this spec's jail (f0507's pattern): its one fence.enter() line goes
	local runPath = `{repo}/z-nile/tests/run.luau`
	local stripped, count = string.gsub(fs.readFile(runPath), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
	t.assert(count == 1, "expected exactly one fence.enter() line in z-nile/tests/run.luau")
	stripped = string.gsub(stripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
	fs.writeFile(runPath, stripped)
	writeAt(repo, "z-nile/tests/vacuous-exempt.txt", "# fixture\nc9999\n")
	writeAt(repo, "z-nile/settings.toml", ON)
	writeAt(repo, "z-nile/tests/old.spec.luau", spec("old", '\t\terror("ran old")'))

	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init")
	tmpGit(tmp, repo, { "add", "-A" })
	tmpGit(
		tmp,
		repo,
		{ "-c", "user.name=c0581", "-c", "user.email=c0581@example.invalid", "commit", "-qm", "seed" }
	)
	tmpGit(tmp, repo, { "remote", "add", "origin", repo })
	tmpGit(tmp, repo, { "fetch", "-q", "origin" })
	-- the branch's own work, not yet tracked: a spec whose one case asserts nothing
	writeAt(repo, "z-nile/tests/bare.spec.luau", spec("bare", "\t\tlocal _ = 1"))
	return { home = `{repo}/z-nile`, fakeHome = fakeHome }
end

local function run(w: World, args: { string }): ExecResult
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	-- this spec runs under a runner that told it to run everything: the fixture's runner is an outermost one again
	local env: { [string]: string } = {
		HOME = w.fakeHome,
		ZN_LUAU_SPECS = "",
		ZN_MEASURED = "1",
		ZN_SPEC_CACHE = "off",
		PICKMAN_RESULTS = "",
		PICKMAN_JOBS = "",
	}
	local r = process.exec("lune", argv, { cwd = w.home, env = env })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function show(r: ExecResult): string
	return `code {r.code}\n--- stdout\n{r.stdout}\n--- stderr\n{r.stderr}`
end

return t.spec("c0581: the edges of the runner's suspension", function(it)
	it("a selected path that names no file is never skipped, and an absent list changes nothing", function()
		local files =
			{ "tests/old.spec.luau", "tests/tooling/no-such-file.spec.luau", "../x/acceptance/a.spec.luau" }
		local base = {
			home = "z-nile",
			files = files,
			switch = "suspended" :: suspend.Switch,
			changed = {},
			env = nil,
			traceOut = false,
		}
		local part = suspend.partition(base)
		t.expect(table.concat(part.skip, ","))
			.toBe("tests/old.spec.luau,tests/tooling/no-such-file.spec.luau")
		local withMissing = table.clone(base) :: any
		withMissing.missing = { ["tests/tooling/no-such-file.spec.luau"] = true }
		part = suspend.partition(withMissing)
		t.expect(table.concat(part.skip, ",")).toBe("tests/old.spec.luau")
		t.expect(table.concat(part.run, ","))
			.toBe("tests/tooling/no-such-file.spec.luau,../x/acceptance/a.spec.luau")
	end)

	local w = build()

	it("a missing tests/ path alone fails with a FAIL line and no SKIP line", function()
		local r = run(w, { "tests/tooling/no-such-file.spec.luau" })
		t.assert(r.code ~= 0, show(r))
		t.assert(has(r.stdout, "FAIL tests/tooling/no-such-file.spec.luau"), show(r))
		t.assert(not has(r.stdout, "SKIP tests/tooling/no-such-file.spec.luau"), show(r))
	end)

	it("a missing tests/ path beside an unchanged spec fails, and the unchanged spec still skips", function()
		local r = run(w, { "tests/old.spec.luau", "tests/tooling/no-such-file.spec.luau" })
		t.assert(r.code ~= 0, show(r))
		t.assert(has(r.stdout, "FAIL tests/tooling/no-such-file.spec.luau"), show(r))
		t.assert(has(r.stdout, "SKIP tests/old.spec.luau"), show(r))
		t.assert(not has(r.stdout .. r.stderr, "ran old"), show(r))
	end)

	it("a --trace-out run is never partitioned: it runs an unchanged suite spec", function()
		local r = run(w, { "--trace-out", ".cache/c0581-trace.tsv", "tests/old.spec.luau" })
		t.assert(r.code ~= 0 and has(r.stdout .. r.stderr, "ran old"), show(r))
		t.assert(not has(r.stdout, "SKIP tests/old.spec.luau"), show(r))
	end)

	it(
		"the child runner is given the parent's flags: --require-assertions fails a case that asserts nothing",
		function()
			-- the control: below .cache the assertion check is off, so the branch's bare spec passes
			local r = run(w, { "tests/old.spec.luau", "tests/bare.spec.luau" })
			t.assert(r.code == 0 and has(r.stdout, "SKIP tests/old.spec.luau"), show(r))
			r = run(w, { "--require-assertions", "tests/old.spec.luau", "tests/bare.spec.luau" })
			t.assert(r.code ~= 0 and has(r.stdout, "SKIP tests/old.spec.luau"), show(r))
			t.assert(has(r.stdout, "0 passed, 1 failed"), show(r))
		end
	)
end)
