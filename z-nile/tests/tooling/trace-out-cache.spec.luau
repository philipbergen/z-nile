--!strict
-- tests/run --trace-out bypasses the spec pass cache (c0441): a spec the cache would skip still runs, so its traced
-- commands are recorded. Runs a copied runner in a standalone $TMPDIR repo, where the cache is live (f0507's harness).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REAL_HOME = string.gsub(process.env.HOME or "", "/+$", "")
local REQ = "req" .. "uire"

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

-- git only inside the fresh $TMPDIR fixture repo: no redirecting flags, and its toplevel must be the repo itself.
local function tmpGit(tmpBase: string, repo: string, args: { string })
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
	t.assert(
		string.sub(physRepo, 1, #tmpBase + 1) == tmpBase .. "/" and fs.isDir(`{physRepo}/.git`),
		`refusing git outside tmp fixture: {physRepo}`
	)
	local topCheck = process.exec("git", { "rev-parse", "--show-toplevel" }, { cwd = physRepo })
	t.assert(
		topCheck.ok and (string.gsub(topCheck.stdout, "%s+$", "")) == physRepo,
		`git toplevel mismatch for {physRepo}: {topCheck.stdout}`
	)
	local r = process.exec("git", args, { cwd = physRepo })
	t.assert(r.ok, `git {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`)
end

local function commitTmp(tmpBase: string, repo: string, msg: string)
	tmpGit(tmpBase, repo, { "add", "-A" })
	tmpGit(tmpBase, repo, {
		"-c",
		"user.name=c0441",
		"-c",
		"user.email=c0441@example.invalid",
		"commit",
		"-qm",
		msg,
	})
end

-- A spec that adds one to a counter file each time it really runs.
local function countingSpec(counterPath: string): string
	return table.concat({
		"--!strict",
		`local fs = {REQ}("@lune/fs")`,
		`local t = {REQ}("@tests/lib/t")`,
		'return t.spec("count", function(it)',
		'\tit("counts", function()',
		`\t\tlocal p = "{counterPath}"`,
		"\t\tlocal cur = if fs.isFile(p) then (tonumber(fs.readFile(p)) or 0) else 0",
		"\t\tfs.writeFile(p, tostring(cur + 1))",
		"\t\tt.expect(1).toBe(1)",
		"\tend)",
		"end)",
	}, "\n") .. "\n"
end

local function readCount(path: string): number
	if not fs.isFile(path) then
		return 0
	end
	return tonumber(fs.readFile(path)) or 0
end

-- A standalone $TMPDIR repo with a copied runner (its fence.enter line and preflightJail call stubbed only because this
-- spec runs inside the outer jail), as f0507's runner spec builds it.
local function buildEnv(): { tmp: string, repo: string, fakeHome: string, counters: string }
	local tmp = makeTempDir("c0441-traceout")
	local repo = `{tmp}/repo`
	local fakeHome = `{tmp}/home`
	local counters = `{tmp}/counters`
	fs.writeDir(repo)
	fs.writeDir(fakeHome)
	fs.writeDir(counters)
	if fs.isDir(`{REAL_HOME}/.rokit`) then
		t.assert(process.exec("ln", { "-s", `{REAL_HOME}/.rokit`, `{fakeHome}/.rokit` }).ok, "link .rokit")
	end
	for _, rel in
		{
			"z-nile/tests/run.luau",
			"z-nile/tests/lib",
			"z-nile/tests/vacuous-exempt.txt",
			"z-nile/lib",
			"zn",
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
	-- the registry's reader (Go ./zn roots, c0524): the fence refuses a registry whose ./zn does not run
	t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod +x zn")
	if fs.isDir(`{repo}/z-nile/lib/git-hooks`) then
		process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` })
	end
	local runPath = `{repo}/z-nile/tests/run.luau`
	local stripped, count = string.gsub(fs.readFile(runPath), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
	t.assert(count == 1, "expected exactly one fence.enter() line in z-nile/tests/run.luau")
	stripped = string.gsub(stripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
	fs.writeFile(runPath, stripped)
	writeAt(repo, ".models.toml", "[dispatch]\nstall_seconds = 120\n")
	writeAt(repo, ".trackers/z-nile/.gitkeep", "")
	writeAt(repo, ".trackers/pickman/.gitkeep", "")
	writeAt(repo, ".trackers/portal/.gitkeep", "")
	writeAt(repo, "pickman/default.project.json", '{"name":"pickman"}\n')
	writeAt(repo, "portal/default.project.json", '{"name":"portal"}\n')
	writeAt(repo, "z-nile/tests/vacuous-exempt.txt", "# fixture\nc9999\n")
	local init = process.exec("git", { "init", "-q", "-b", "main", repo })
	t.assert(init.ok, `git init failed: {init.stderr}`)
	commitTmp(tmp, repo, "seed")
	return { tmp = tmp, repo = repo, fakeHome = fakeHome, counters = counters }
end

local function runRunner(cwd: string, fakeHome: string, args: { string })
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("lune", argv, {
		cwd = cwd,
		env = {
			HOME = fakeHome,
			ZN_MEASURED = "1",
			ZN_SPEC_CACHE = "",
			PICKMAN_RESULTS = "",
			PICKMAN_JOBS = "",
		},
	})
end

return t.spec("tests/run --trace-out runs specs the pass cache would skip", function(it)
	it("a cached passing spec runs again under --trace-out and is written to the trace", function()
		local e = buildEnv()
		local ok, err = pcall(function()
			local counter = `{e.counters}/count`
			writeAt(e.repo, "z-nile/tests/tooling/count.spec.luau", countingSpec(counter))
			commitTmp(e.tmp, e.repo, "add spec")
			local home = `{e.repo}/z-nile`
			local spec = "tests/tooling/count.spec.luau"

			local cold = runRunner(home, e.fakeHome, { spec })
			t.expect(cold.ok).toBe(true)
			t.expect(readCount(counter)).toBe(1)
			-- the cache is live here: a second plain run is a hit and does not run the spec
			local warm = runRunner(home, e.fakeHome, { spec })
			t.expect(warm.ok).toBe(true)
			t.expect(has(warm.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)
			t.expect(readCount(counter)).toBe(1)

			local traced = runRunner(home, e.fakeHome, { "--trace-out", ".cache/c0441-trace.tsv", spec })
			t.expect(traced.ok).toBe(true)
			t.expect(readCount(counter)).toBe(2)
			t.expect(fs.readFile(`{home}/.cache/c0441-trace.tsv`))
				.toBe("z-nile/tests/tooling/count.spec.luau\t-\n")
		end)
		pcall(fs.removeDir, e.tmp)
		if not ok then
			error(err)
		end
	end)
end)
