--!strict
-- d0607 AC2: a control step's git reads only the fixture home's .gitconfig with none, each alone and all of the session's git config variables set.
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
local BASE = `{fixture.physical(".") :: string}/.cache/d0607-control-env-each`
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

local TOPTEST = "TestControlEnvReadsOnlyTheFixtureConfig"

return t.spec("d0607 AC2 the control steps' environment with each git config variable", function(it)
	it(
		"AC2: the control environment reads only the fixture's .gitconfig with none, each alone and all of the variables set",
		function()
			local r = goTest(`^{TOPTEST}$`)
			local out = r.stdout .. r.stderr
			t.assert(r.ok, `go test failed ({r.code}):\n{out}`)
			passed(out, TOPTEST)
			for _, case in { "none", "global", "system", "nosystem", "count", "xdg", "all" } do
				passed(out, `{TOPTEST}/{case}`)
			end
		end
	)
end)
