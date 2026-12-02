--!strict
-- f0483: shared helper for f0483 acceptance specs. All fixture dirs stay inside this home's .cache.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")

local znlib = {}

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

function znlib.checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

function znlib.home(): string
	return fixture.physical(".") :: string
end

function znlib.fresh(name: string): string
	local dir = `{znlib.home()}/.cache/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

function znlib.fixtureHome(scope: string): string
	local dir = znlib.fresh(`{scope}-home`)
	fs.writeFile(`{dir}/.gitconfig`, "[user]\n\tname = f0483\n\temail = f0483@example.invalid\n")
	return dir
end

function znlib.needGo()
	if not process.exec("sh", { "-c", "command -v go" }).ok then
		error("Go 1.24 or newer is needed (SETUP.md)", 2)
	end
end

function znlib.goEnv(homeDir: string): { [string]: string }
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	local cacheBase = `{znlib.home()}/.cache/f0483-go-cache`
	fs.writeDir(cacheBase)
	env.HOME = homeDir
	env.GOCACHE = `{cacheBase}/go-build`
	env.GOPATH = `{cacheBase}/gopath`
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

function znlib.copyGo(label: string): (string, { [string]: string })
	znlib.needGo()
	local base = znlib.fresh(label)
	local here = znlib.checkout()
	local godir = `{base}/go`
	local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
	if not cp.ok then
		error(`cp z-nile/go failed: {cp.stderr}`, 2)
	end
	local home = znlib.fixtureHome(label)
	return godir, znlib.goEnv(home)
end

function znlib.goTest(
	godir: string,
	env: { [string]: string },
	pkg: string,
	runPattern: string?
): process.ExecResult
	local args = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test", "-count=1" }
	if runPattern and runPattern ~= "" then
		table.insert(args, "-run")
		table.insert(args, runPattern)
	end
	table.insert(args, pkg)
	return process.exec("perl", args, { cwd = godir, env = env })
end

function znlib.goTestMany(godir: string, env: { [string]: string }, pkgs: { string }): process.ExecResult
	local args = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test", "-count=1" }
	for _, pkg in pkgs do
		table.insert(args, pkg)
	end
	return process.exec("perl", args, { cwd = godir, env = env })
end

function znlib.guardPath(): string
	local guard = process.env.PICKMAN_OPEN_GUARD
	if guard and guard ~= "" and fs.isFile(`{guard}/open`) then
		return `{guard}:/usr/bin:/bin`
	end
	error("PICKMAN_OPEN_GUARD is not set: run through tests/run", 2)
end

return znlib
