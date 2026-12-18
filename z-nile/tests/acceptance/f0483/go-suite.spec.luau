--!strict
-- f0483 AC8: gofmt, go vet ./..., go test ./..., and app-live.node.js pass across z-nile/go and z-nile/app.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function homeDir(): string
	return fixture.physical(".") :: string
end

local function fresh(base: string): string
	if fs.isDir(base) then
		fs.removeDir(base)
	end
	fs.writeDir(base)
	return base
end

local function goEnv(base: string): { [string]: string }
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	local fhome = `{base}/home`
	fs.writeDir(fhome)
	fs.writeFile(`{fhome}/.gitconfig`, "[user]\n\tname = f0483\n\temail = f0483@example.invalid\n")
	local cache = `{base}/go-cache`
	fs.writeDir(cache)
	env.HOME = fhome
	env.GOCACHE = `{cache}/go-build`
	env.GOPATH = `{cache}/gopath`
	env.GOFLAGS = "-modcacherw"
	env.GOTOOLCHAIN = "local"
	env.GOTELEMETRY = "off"
	env.GIT_OPTIONAL_LOCKS = "0"
	env.XDG_CACHE_HOME = ""
	env.ZN_CACHE = ""
	env.ZN_TOP = ""
	env.ZN_CWD = ""
	env.ZN_LIVE = ""
	env.ZN_LIVE_BIN = ""
	env.ZN_LIVE_DIR = ""
	env.ZN_LIVE_ROOT = ""
	env.ZN_LIVE_SOCKDIR = ""
	return env
end

return t.spec("f0483 AC8 Go formatting, vet, Go package suite, and app-live.node.js", function(it)
	it("passes gofmt -l, go vet ./..., and go test -count=1 on Go packages", function()
		local here = checkout()
		local base = fresh(`{homeDir()}/.cache/f0483-go-suite`)
		local godir = `{base}/go`
		local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
		if not cp.ok then
			error(`cp z-nile/go failed: {cp.stderr}`, 0)
		end
		local env = goEnv(base)

		local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
		t.expect(fmtRes.ok).toBe(true)
		t.expect(fmtRes.stdout).toBe("")

		local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
		if not vetRes.ok then
			error(`go vet ./... failed ({vetRes.code}):\n{vetRes.stdout}\n{vetRes.stderr}`, 0)
		end

		-- z-nile/check.sh runs full `go test -count=1 ./...` unjailed in its Go test stage; inside the spec jail
		-- we run the packages that do not depend on unjailed daemon sockets (c0524: the Lune packer cmd/znpack is gone).
		local testRes = process.exec("perl", {
			"-e",
			'$SIG{HUP} = "DEFAULT"; exec @ARGV',
			"go",
			"test",
			"-v",
			"-count=1",
			"./internal/setup",
			"./internal/live",
			"./internal/livecmd",
			"./internal/web",
			"./internal/wire",
		}, { cwd = godir, env = env })
		if not testRes.ok then
			error(`go test packages failed ({testRes.code}):\n{testRes.stdout}\n{testRes.stderr}`, 0)
		end
		if string.find(testRes.stdout, "--- PASS:", 1, true) == nil then
			error(`go test packages reported no passing tests:\n{testRes.stdout}`, 0)
		end

		local znRes = process.exec("perl", {
			"-e",
			'$SIG{HUP} = "DEFAULT"; exec @ARGV',
			"go",
			"test",
			"-v",
			"-count=1",
			"-run",
			"TestInit|TestWizard|TestWork|TestApp",
			"./cmd/zn",
		}, { cwd = godir, env = env })
		if not znRes.ok then
			error(`go test ./cmd/zn failed ({znRes.code}):\n{znRes.stdout}\n{znRes.stderr}`, 0)
		end
		if string.find(znRes.stdout, "no tests to run", 1, true) ~= nil then
			error(`go test ./cmd/zn matched no tests:\n{znRes.stdout}`, 0)
		end
		if string.find(znRes.stdout, "--- PASS:", 1, true) == nil then
			error(`go test ./cmd/zn reported no passing tests:\n{znRes.stdout}`, 0)
		end
	end)

	it("passes z-nile/tests/tooling/app-live.node.js", function()
		if not nodecheck.ok() then
			error("node is required for app-live.node.js", 0)
		end
		local here = checkout()
		local r =
			process.exec("node", { `{here}/z-nile/tests/tooling/app-live.node.js`, `{here}/z-nile/app` })
		if not r.ok then
			error(`app-live.node.js failed:\n{r.stdout}\n{r.stderr}`, 0)
		end
	end)
end)
