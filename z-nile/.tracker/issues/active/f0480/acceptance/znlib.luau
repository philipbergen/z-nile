--!strict
-- f0480: helper for f0480 acceptance specs. Builds zn into .cache/f0480-build/<label>/zn using z-nile/lib/znbuild.sh
-- on a copy of z-nile/go, creates isolated fixture checkouts and fixture HOMEs under .cache, and runs binaries
-- with clean isolated environments. Nothing outside .cache is ever written.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")

local zn = {}

export type Built = {
	ok: boolean,
	code: number,
	stderr: string,
	stdout: string,
	bin: string,
	godir: string,
}

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

-- The checkout's top (the spec runs inside it).
function zn.checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

-- This home's physical path.
function zn.home(): string
	return fixture.physical(".") :: string
end

-- A fresh folder .cache/<name> under this home.
function zn.fresh(name: string): string
	local dir = `{zn.home()}/.cache/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

-- This machine's names: Go's goos and goarch, and lune.sum's platform key.
function zn.host(): (string, string, string)
	local goos = if process.os == "macos" then "darwin" else process.os
	local goarch = if process.arch == "aarch64" then "arm64" else "amd64"
	return goos, goarch, `{goos}-{if goarch == "arm64" then "aarch64" else "x86_64"}`
end

-- The Lune a host build takes: ZN_TEST_LUNE_ZIP when set, else macOS arm64's rokit Lune.
function zn.hostLuneArgs(): { string }
	local zip = process.env.ZN_TEST_LUNE_ZIP
	if zip and zip ~= "" then
		return { "--lune-zip", zip }
	end
	local _, _, platform = zn.host()
	local home = process.env.HOME
	if platform == "darwin-aarch64" and home then
		return { "--lune", `{home}/.rokit/tool-storage/lune-org/lune/0.10.5/lune` }
	end
	return {}
end

-- Go must be installed; otherwise specs cannot pass falsely by skipping.
function zn.needGo(): boolean
	if process.exec("sh", { "-c", "command -v go" }).ok then
		return true
	end
	error("Go 1.24 or newer is needed to build zn (SETUP.md): this spec cannot pass without it", 2)
end

-- The PATH a built zn runs under: the runner's browser guard stubs first, plus system bins.
function zn.path(): string
	local guard = process.env.PICKMAN_OPEN_GUARD
	if guard and guard ~= "" and fs.isFile(`{guard}/open`) then
		return `{guard}:/usr/bin:/bin`
	end
	error("PICKMAN_OPEN_GUARD is not set or has no open stub: run this spec through tests/run", 2)
end

-- What the runner's browser guard recorded so far.
function zn.opened(): string
	local guard = process.env.PICKMAN_OPEN_GUARD
	if guard and fs.isFile(`{guard}/opened.log`) then
		return fs.readFile(`{guard}/opened.log`)
	end
	return ""
end

-- A fixture HOME under .cache/<scope>/home.
function zn.fixtureHome(scope: string): string
	local dir = `{zn.home()}/.cache/{scope}/home`
	if not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	return dir
end

-- Builds zn into .cache/f0480-build/<label>/zn using znbuild.sh on a copy of z-nile/go.
function zn.build(label: string, args: { string }, checkoutOverride: string?, homeOverride: string?): Built
	local here = zn.checkout()
	local checkout = checkoutOverride or here
	local dir = zn.fresh(`f0480-build/{label}`)
	local godir = `{dir}/go`
	local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
	if not cp.ok then
		error(`cp of z-nile/go failed: {cp.stderr}`, 2)
	end
	process.exec("rm", { "-rf", `{godir}/internal/payload/embedded` })
	local argv =
		{ `{here}/z-nile/lib/znbuild.sh`, "--out", `{dir}/zn`, "--go-dir", godir, "--checkout", checkout }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec("bash", argv, {
		env = {
			HOME = homeOverride or zn.fixtureHome("f0480-build/home"),
			GOCACHE = `{zn.home()}/.cache/f0480-build/go-build`,
			GOPATH = `{zn.home()}/.cache/f0480-build/gopath`,
			GOFLAGS = "-modcacherw",
			GOTELEMETRY = "off",
			GIT_OPTIONAL_LOCKS = "0",
		},
	})
	return {
		ok = r.ok,
		code = r.code,
		stderr = r.stderr,
		stdout = r.stdout,
		bin = `{dir}/zn`,
		godir = godir,
	}
end

-- Copies all tracked z-nile/ files (except .tracker, next, compaction.txt, tests) from the real checkout
-- into `dest`, keeping modes.
function zn.copyTooling(dest: string, includeTests: boolean?)
	local here = zn.checkout()
	local excludes =
		{ ":(exclude)z-nile/.tracker", ":(exclude)z-nile/next", ":(exclude)z-nile/compaction.txt" }
	if not includeTests then
		table.insert(excludes, ":(exclude)z-nile/tests")
	end
	local args = { "ls-files", "-z", "--", "zn", "z-nile" }
	for _, e in excludes do
		table.insert(args, e)
	end
	local listed = process.exec("git", args, { cwd = here })
	if not listed.ok then
		error(`git ls-files failed: {listed.stderr}`, 2)
	end
	for path in string.gmatch(listed.stdout, "[^\0]+") do
		if fs.isFile(`{here}/{path}`) then
			local parent = string.match(`{dest}/{path}`, "^(.*)/[^/]+$")
			if parent then
				fs.writeDir(parent)
			end
			local cp = process.exec("cp", { "-p", `{here}/{path}`, `{dest}/{path}` })
			if not cp.ok then
				error(`cp {path} failed: {cp.stderr}`, 2)
			end
		end
	end
end

-- Commits in `repo` using an @example.invalid identity.
function zn.commit(repo: string, msg: string, authorName: string?): string
	local who = authorName or "f0480-fixture"
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, {
		"-c",
		`user.name={who}`,
		"-c",
		`user.email={who}@example.invalid`,
		"commit",
		"-qm",
		msg,
	})
	return trim(fixture.git(repo, { "rev-parse", "HEAD" }))
end

-- Shared Go build environment under .cache/f0480-build with caller's fixture HOME.
function zn.goEnv(homeDir: string): { [string]: string }
	return {
		HOME = homeDir,
		GOCACHE = `{zn.home()}/.cache/f0480-build/go-build`,
		GOPATH = `{zn.home()}/.cache/f0480-build/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

-- Runs Go test functions in a copy of z-nile/go under `workDir` and fails unless every named test runs and passes.
function zn.runGoTest(workDir: string, pkg: string, pattern: string, expected: { string }?): fixture.Result
	local here = zn.checkout()
	local godir = `{workDir}/go`
	if fs.isDir(godir) then
		fs.removeDir(godir)
	end
	local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
	if not cp.ok then
		error(`cp z-nile/go failed: {cp.stderr}`, 2)
	end
	local r = process.exec("go", { "test", "-v", "-count=1", "-run", pattern, pkg }, {
		cwd = godir,
		env = zn.goEnv(zn.fixtureHome("f0480-build/go-home")),
	})
	if not r.ok then
		error(`go test {pkg} -run {pattern} failed ({r.code}):\n{r.stdout}\n{r.stderr}`, 2)
	end
	if string.find(r.stdout .. r.stderr, "no tests to run", 1, true) ~= nil then
		error(`go test {pkg} -run {pattern} matched no tests`, 2)
	end
	if expected then
		for _, name in expected do
			if string.find(r.stdout, `--- PASS: {name} `, 1, true) == nil then
				error(`expected Go test {name} in {pkg} to run and pass, output:\n{r.stdout}`, 2)
			end
		end
	end
	return r
end

-- Runs `bin` inside `cwd` under a 60s perl alarm with clean isolated environment.
function zn.run(
	bin: string,
	cwd: string,
	home: string,
	args: { string },
	extra: { [string]: string }?
): fixture.Result
	local env: { [string]: string } = {
		PATH = zn.path(),
		HOME = home,
		XDG_CACHE_HOME = "",
		ZN_CACHE = "",
		ZN_TOP = "",
		ZN_CWD = "",
		ZN_LIVE = "",
		ZN_LIVE_BIN = "",
		ZN_LIVE_DIR = "",
		ZN_LIVE_ROOT = "",
		ZN_LIVE_SOCKDIR = "",
		GIT_OPTIONAL_LOCKS = "0",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	local bounded = { "-e", "alarm 60; exec @ARGV", bin }
	for _, a in args do
		table.insert(bounded, a)
	end
	if fs.isDir(`{cwd}/.git`) or fs.isFile(`{cwd}/.git`) then
		return fixture.exec(cwd, "perl", bounded, { env = env })
	end
	return process.exec("perl", bounded, { cwd = cwd, env = env })
end

return zn
