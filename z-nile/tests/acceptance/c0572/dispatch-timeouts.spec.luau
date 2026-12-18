--!strict
-- c0572 AC1: root .models.toml sets [dispatch] stall_seconds = 900 and tool_seconds = 2400
-- while keeping auto_merge and all other tables intact; z-nile/engine/models.luau and
-- z-nile/go/internal/cmd/guardutil/models.go default constants match 900 and 2400; and
-- guardutil Go tests verify DefaultStallSeconds, DefaultToolSeconds, SettingsOf defaults,
-- and per-layer closer overrides.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function homeDir(): string
	return fixture.physical(".") :: string
end

local function fresh(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

local function goEnv(base: string): { [string]: string }
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	local fhome = `{base}/home`
	fs.writeDir(fhome)
	fs.writeFile(`{fhome}/.gitconfig`, "[user]\n\tname = c0572\n\temail = c0572@example.invalid\n")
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

return t.spec("c0572 dispatch stall and tool timeout defaults", function(it)
	it(
		"root .models.toml sets [dispatch] stall_seconds = 900 and tool_seconds = 2400 while preserving auto_merge and all other tables",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			local cfg = serde.decode("toml", raw) :: any
			t.assert(type(cfg) == "table" and type(cfg.dispatch) == "table", "missing [dispatch] table")
			t.expect(cfg.dispatch.stall_seconds).toBe(900)
			t.expect(cfg.dispatch.tool_seconds).toBe(2400)
			t.expect(cfg.dispatch.auto_merge).toEqual({ "prep", "raft" })

			-- Other root tables remain intact and non-empty
			t.expect(type(cfg.clis)).toBe("table")
			t.expect(type(cfg.activities)).toBe("table")
			t.expect(type(cfg.roles)).toBe("table")
			t.expect(type(cfg.fallback)).toBe("table")
			t.expect(cfg.clis.agent.max_calls).toBe(200)
			t.expect(cfg.clis.agent.max_minutes).toBe(240)
		end
	)

	it(
		"models.luau and guardutil/models.go default constants match 900 and 2400 and guardutil Go tests verify SettingsOf defaults and overrides",
		function()
			-- c0524: z-nile/engine/models.luau is gone; its defaults and their use live in guardutil/models.go
			local luauSrc = fs.readFile(`{TOP}/z-nile/go/internal/cmd/guardutil/models.go`)
			t.expect(string.match(luauSrc, "DefaultStallSeconds%s*=%s*900%f[^%d]") ~= nil).toBe(true)
			t.expect(string.match(luauSrc, "DefaultToolSeconds%s*=%s*2400%f[^%d]") ~= nil).toBe(true)
			t.expect(string.match(luauSrc, "DefaultStallSeconds%s*=%s*300%f[^%d]") ~= nil).toBe(false)
			t.expect(string.match(luauSrc, "DefaultToolSeconds%s*=%s*900%f[^%d]") ~= nil).toBe(false)
			t.expect(string.find(luauSrc, "StallSeconds: DefaultStallSeconds", 1, true) ~= nil).toBe(true)
			t.expect(string.find(luauSrc, "ToolSeconds: DefaultToolSeconds", 1, true) ~= nil).toBe(true)

			local goSrc = fs.readFile(`{TOP}/z-nile/go/internal/cmd/guardutil/models.go`)
			t.expect(string.match(goSrc, "DefaultStallSeconds%s*=%s*900%f[^%d]") ~= nil).toBe(true)
			t.expect(string.match(goSrc, "DefaultToolSeconds%s*=%s*2400%f[^%d]") ~= nil).toBe(true)
			t.expect(string.match(goSrc, "DefaultStallSeconds%s*=%s*300%f[^%d]") ~= nil).toBe(false)
			t.expect(string.match(goSrc, "DefaultToolSeconds%s*=%s*900%f[^%d]") ~= nil).toBe(false)

			-- Copy z-nile/go into a jailed .cache fixture and run gofmt, go vet, and guardutil unit test
			local base = fresh(`{homeDir()}/.cache/c0572-timeouts`)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
			t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
			local env = goEnv(base)

			local fmtRes = process.exec(
				"gofmt",
				{ "-l", "internal/cmd/guardutil/models.go", "internal/cmd/guardutil/guardutil_test.go" },
				{ cwd = godir, env = env }
			)
			t.assert(fmtRes.ok, `gofmt failed ({fmtRes.code}): {fmtRes.stderr}`)
			t.expect(fmtRes.stdout).toBe("")

			local vetRes = process.exec(
				"go",
				{ "vet", "./internal/cmd/guardutil/..." },
				{ cwd = godir, env = env }
			)
			t.assert(vetRes.ok, `go vet failed ({vetRes.code}):\n{vetRes.stdout}\n{vetRes.stderr}`)

			local testRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestModelsDefaultDispatchTimeouts$",
				"./internal/cmd/guardutil",
			}, { cwd = godir, env = env })
			t.assert(
				testRes.ok,
				`go test TestModelsDefaultDispatchTimeouts failed ({testRes.code}):\n{testRes.stdout}\n{testRes.stderr}`
			)
			t.expect(
				string.find(testRes.stdout, "--- PASS: TestModelsDefaultDispatchTimeouts", 1, true) ~= nil
			)
				.toBe(true)
		end
	)
end)
