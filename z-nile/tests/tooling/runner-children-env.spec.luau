--!strict
-- c0581 R12: every runner process the spec runner starts gets ZN_LUAU_SPECS=run, so the suspension's partition happens
-- once, in the outermost runner, and a spec's own nested runner runs what it is given. A copy of the runner in a fresh
-- repository under $TMPDIR (f0507's pattern) with no origin (so nothing is suspended) and the spec-pass cache off runs
-- specs that assert the variable: in one process, in workers, and under the measurement wrapper. The outer run starts with
-- ZN_PROOF_CACHE=off and ZN_STATIC_CACHE=off (the watch net's export) and each spec sees both on (R0310 final-review-001 F1).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REAL_HOME = string.gsub(process.env.HOME or "", "/+$", "")
local REQ = "req" .. "uire"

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

local function envSpec(name: string): string
	return table.concat({
		"--!strict",
		`local process = {REQ}("@lune/process")`,
		`local t = {REQ}("@tests/lib/t")`,
		`return t.spec("{name}", function(it)`,
		`\tit("{name} sees ZN_LUAU_SPECS=run", function()`,
		'\t\tt.expect(process.env.ZN_LUAU_SPECS).toBe("run")',
		"\tend)",
		-- R0310 final-review-001 F1: the outer run below starts with the watch net's cache switches off; a spec sees
		-- each at its default, so a fixture gate it starts can write and read its own receipts
		`\tit("{name} sees ZN_PROOF_CACHE=on and ZN_STATIC_CACHE=on under an outer run with both off", function()`,
		'\t\tt.expect(process.env.ZN_PROOF_CACHE).toBe("on")',
		'\t\tt.expect(process.env.ZN_STATIC_CACHE).toBe("on")',
		"\tend)",
		"end)",
		"",
	}, "\n")
end

type World = { repo: string, home: string, fakeHome: string }

local function build(): World
	local tmp = makeTempDir("c0581-children-env")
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
	writeAt(repo, "z-nile/tests/one.spec.luau", envSpec("one"))
	writeAt(repo, "z-nile/tests/two.spec.luau", envSpec("two"))
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init")
	local add = process.exec("git", { "add", "-A" }, { cwd = repo })
	t.assert(add.ok, add.stderr)
	local commit = process.exec(
		"git",
		{ "-c", "user.name=c0581", "-c", "user.email=c0581@example.invalid", "commit", "-qm", "seed" },
		{ cwd = repo }
	)
	t.assert(commit.ok, commit.stderr)
	return { repo = repo, home = `{repo}/z-nile`, fakeHome = fakeHome }
end

local function run(w: World, args: { string }, extra: { [string]: string }?)
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	-- an outermost runner again: no override, no spec-pass cache, no results file, and no live browser guard, so the
	-- runner starts its guard child (a spec never runs in the process the variable was cleared in)
	local env: { [string]: string } = {
		HOME = w.fakeHome,
		PICKMAN_OPEN_GUARD = "",
		ZN_LUAU_SPECS = "",
		ZN_MEASURED = "1",
		ZN_SPEC_CACHE = "off",
		PICKMAN_RESULTS = "",
		PICKMAN_JOBS = "",
		-- the watch net's export (net.go): every spec must still see both switches on
		ZN_PROOF_CACHE = "off",
		ZN_STATIC_CACHE = "off",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	local r = process.exec("lune", argv, { cwd = w.home, env = env })
	return r, `code {r.code}\n--- stdout\n{r.stdout}\n--- stderr\n{r.stderr}`
end

return t.spec("c0581: every runner the spec runner starts gets ZN_LUAU_SPECS=run", function(it)
	local w = build()

	it(
		"a spec run in one process, in workers and under the measurement wrapper sees ZN_LUAU_SPECS=run",
		function()
			local r, shown = run(w, { "tests/one.spec.luau" })
			t.assert(r.ok and string.find(r.stdout, "2 passed, 0 failed", 1, true) ~= nil, shown)
			r, shown = run(w, { "--jobs", "2", "tests/one.spec.luau", "tests/two.spec.luau" })
			t.assert(r.ok and string.find(r.stdout, "4 passed, 0 failed", 1, true) ~= nil, shown)
			r, shown = run(w, { "tests/one.spec.luau" }, { ZN_MEASURED = "", ZN_GATE_QUEUE = "off" })
			t.assert(r.ok and string.find(r.stdout, "2 passed, 0 failed", 1, true) ~= nil, shown)
		end
	)

	-- final-review-001 F5: with a live browser guard the runner starts no guard child, so each of the other three env
	-- tables is the first to set the variable in one run: the cache child's (cache on), a worker's (cache off,
	-- --jobs 2) and the measurement wrapper's (unmeasured)
	it(
		"with a live browser guard, the cache child, each worker and the measured child see ZN_LUAU_SPECS=run",
		function()
			local guard = `{w.fakeHome}/live-guard`
			fs.writeDir(guard)
			fs.writeFile(`{guard}/open`, "#!/bin/sh\nexit 0\n")
			local live = { PICKMAN_OPEN_GUARD = guard }
			local r, shown = run(
				w,
				{ "tests/one.spec.luau" },
				{ PICKMAN_OPEN_GUARD = guard, ZN_SPEC_CACHE = "" }
			)
			t.assert(r.ok and string.find(r.stdout, "2 passed, 0 failed", 1, true) ~= nil, shown)
			t.assert(string.find(r.stdout, "spec-cache: 0 cached, 1 executed", 1, true) ~= nil, shown)
			r, shown = run(w, { "--jobs", "2", "tests/one.spec.luau", "tests/two.spec.luau" }, live)
			t.assert(r.ok and string.find(r.stdout, "4 passed, 0 failed", 1, true) ~= nil, shown)
			r, shown = run(
				w,
				{ "tests/one.spec.luau" },
				{ PICKMAN_OPEN_GUARD = guard, ZN_MEASURED = "", ZN_GATE_QUEUE = "off" }
			)
			t.assert(r.ok and string.find(r.stdout, "2 passed, 0 failed", 1, true) ~= nil, shown)
		end
	)
end)
