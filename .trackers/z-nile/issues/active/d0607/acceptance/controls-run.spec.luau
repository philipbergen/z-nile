--!strict
-- d0607 AC1: the Init tests whose control steps read the user's global config pass, every control step running, with none of the session's git config variables set and with all of them set to hostile values.
-- The control steps of internal/host's Init tests run git on the fixture home's .gitconfig whatever git config
-- variables the session carries. The variables are set inside the Go tests (the lesson
-- dry-run-promoted-specs-under-the-guard-scan: a spec names none of them); this spec runs `go test -v` and reads
-- which subtests passed.
-- Requires only @lune/* and @tests/lib/* (c0460). Writes only under this home's .cache (the Go build cache); the Go
-- tests write only under their own temporary folders.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local GODIR = `{TOP}/z-nile/go`
local BASE = `{fixture.physical(".") :: string}/.cache/d0607-controls-run`
-- git's own binary first on PATH: on macOS /usr/bin/git is an xcrun shim, which inside the runner's jail cannot write
-- its cache and then prints an error into the git output the tests read
local GITCORE = trim(process.exec("git", { "--exec-path" }).stdout)

-- go test -v -run `run` in z-nile/go, with a Go build cache of the spec's own
local function goTest(run: string): process.ExecResult
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	for _, dir in { "home", "go-build", "gopath", "tmp" } do
		fs.writeDir(`{BASE}/{dir}`)
	end
	return process.exec(
		"go",
		{ "test", "-count=1", "-v", "-timeout", "300s", "-run", run, "./internal/host" },
		{
			cwd = GODIR,
			env = {
				HOME = `{BASE}/home`,
				PATH = `{GITCORE}:{process.env.PATH or "/usr/bin:/bin"}`,
				TMPDIR = `{BASE}/tmp`,
				GOCACHE = `{BASE}/go-build`,
				GOPATH = `{BASE}/gopath`,
				GOFLAGS = "-modcacherw",
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
			},
		}
	)
end

local function passed(out: string, name: string)
	t.assert(has(out, `--- PASS: {name} (`), `{name} did not pass:\n{out}`)
end

local TOPTEST = "TestInitControlsUnderInheritedGitConfig"
-- every control step that reads the fixture's global config, under its test
local CONTROLLED = {
	"TestInitCheckoutIsOfTheScannedCommit/a_tag_named_main",
	"TestInitCheckoutIsOfTheScannedCommit/an_attributes_macro_in_the_user's_own_file",
	"TestInitRunsNoGlobalHooks",
	"TestInitHostileTracker/a_filter_driver",
}

return t.spec(
	"d0607 AC1 the Init tests' control steps run with and without inherited git config",
	function(it)
		it(
			"AC1: with none and with all of the session's git config variables set, every control step runs and its test passes",
			function()
				local r = goTest(`^{TOPTEST}$`)
				local out = r.stdout .. r.stderr
				t.assert(r.ok, `go test failed ({r.code}):\n{out}`)
				t.assert(not has(out, "proves nothing"), `a control step did not run its program:\n{out}`)
				passed(out, TOPTEST)
				for _, case in { "none", "all" } do
					for _, name in CONTROLLED do
						passed(out, `{TOPTEST}/{case}/{name}`)
					end
				end
			end
		)
	end
)
