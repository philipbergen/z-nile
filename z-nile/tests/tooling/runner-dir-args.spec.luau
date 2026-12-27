--!strict
-- c0809: passing a directory path after `--` to `lune run tests/run` (with or without trailing slashes) expands its
-- specs using `collect`, while explicit spec files run as before and missing paths still fail.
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

local function passSpec(name: string): string
	return table.concat({
		"--!strict",
		`local t = {REQ}("@tests/lib/t")`,
		`return t.spec("{name}", function(it)`,
		`\tit("{name} passes", function()`,
		`\t\tprint("RAN:{name}")`,
		"\t\tt.expect(true).toBe(true)",
		"\tend)",
		"end)",
		"",
	}, "\n")
end

type World = { repo: string, home: string, fakeHome: string }

local function build(): World
	local tmp = makeTempDir("c0809-runner-dir-args")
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
	t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod +x zn")
	local runPath = `{repo}/z-nile/tests/run.luau`
	local stripped, count = string.gsub(fs.readFile(runPath), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
	t.assert(count == 1, "expected exactly one fence.enter() line in z-nile/tests/run.luau")
	stripped = string.gsub(stripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
	fs.writeFile(runPath, stripped)
	writeAt(repo, "z-nile/tests/vacuous-exempt.txt", "# fixture\nc9999\n")
	writeAt(repo, "z-nile/tests/unit/Flow/alpha.spec.luau", passSpec("alpha"))
	writeAt(repo, "z-nile/tests/unit/Flow/nested/beta.spec.luau", passSpec("beta"))
	writeAt(repo, "z-nile/tests/unit/Other/gamma.spec.luau", passSpec("gamma"))
	writeAt(repo, "z-nile/tests/unit/Empty/notes.txt", "no specs here\n")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init")
	local add = process.exec("git", { "add", "-A" }, { cwd = repo })
	t.assert(add.ok, add.stderr)
	local commit = process.exec(
		"git",
		{ "-c", "user.name=c0809", "-c", "user.email=c0809@example.invalid", "commit", "-qm", "seed" },
		{ cwd = repo }
	)
	t.assert(commit.ok, commit.stderr)
	return { repo = repo, home = `{repo}/z-nile`, fakeHome = fakeHome }
end

local function runRunner(w: World, args: { string })
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec("lune", argv, {
		cwd = w.home,
		env = {
			HOME = w.fakeHome,
			PATH = process.env.PATH,
			ZN_LUAU_SPECS = "run",
			ZN_MEASURED = "1",
			ZN_SPEC_CACHE = "off",
			PICKMAN_OPEN_GUARD = "",
			PICKMAN_RESULTS = "",
			PICKMAN_JOBS = "1",
		},
	})
	return r, `code {r.code}\n--- stdout\n{r.stdout}\n--- stderr\n{r.stderr}`
end

return t.spec("runner-dir-args", function(it)
	local world: World? = nil
	local function getWorld(): World
		if not world then
			world = build()
		end
		return world :: World
	end

	it("expands a directory argument without a trailing slash", function()
		local r, shown = runRunner(getWorld(), { "tests/unit/Flow" })
		t.assert(r.ok, shown)
		t.expect(string.find(r.stdout, "RAN:alpha", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "RAN:beta", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "RAN:gamma", 1, true) == nil).toBe(true)
	end)

	it("expands a directory argument with trailing slashes", function()
		local r, shown = runRunner(getWorld(), { "tests/unit/Flow/" })
		t.assert(r.ok, shown)
		t.expect(string.find(r.stdout, "RAN:alpha", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "RAN:beta", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "RAN:gamma", 1, true) == nil).toBe(true)
	end)

	it("runs an explicit spec file argument as before", function()
		local r, shown = runRunner(getWorld(), { "tests/unit/Other/gamma.spec.luau" })
		t.assert(r.ok, shown)
		t.expect(string.find(r.stdout, "RAN:gamma", 1, true) ~= nil).toBe(true)
		t.expect(string.find(r.stdout, "RAN:alpha", 1, true) == nil).toBe(true)
	end)

	it("does not fall back to the full suite for a directory with no spec files", function()
		local r, shown = runRunner(getWorld(), { "tests/unit/Empty" })
		t.assert(r.ok, shown)
		t.expect(string.find(r.stdout, "RAN:alpha", 1, true) == nil).toBe(true)
		t.expect(string.find(r.stdout, "RAN:beta", 1, true) == nil).toBe(true)
		t.expect(string.find(r.stdout, "RAN:gamma", 1, true) == nil).toBe(true)
	end)

	it("fails on a missing non-directory path argument", function()
		local r, shown = runRunner(getWorld(), { "tests/unit/DoesNotExist.spec.luau" })
		t.assert(not r.ok, shown)
	end)
end)
