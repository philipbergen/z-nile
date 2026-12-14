--!strict
-- c0515 AC4: Go formatting, go vet ./..., go test ./internal/eval, and TestEval tests in ./cmd/zn pass.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function home(): string
	return fixture.physical(".") :: string
end

local function fresh(name: string): string
	local dir = `{home()}/.cache/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

return t.spec("c0515 AC4 Go suite passes for internal/eval and cmd/zn eval tests", function(it)
	it("passes gofmt, go vet, go test ./internal/eval, and TestEval in ./cmd/zn", function()
		if not process.exec("sh", { "-c", "command -v go" }).ok then
			error("Go 1.24 or newer is needed (SETUP.md): this spec cannot pass without it", 2)
		end
		local base = fresh("c0515-go-suite/run")
		local fakeHome = `{base}/home`
		local godir = `{base}/go`
		fs.writeDir(fakeHome)
		local cp = process.exec("cp", { "-R", `{checkout()}/z-nile/go`, godir })
		if not cp.ok then
			error(`cp z-nile/go failed: {cp.stderr}`, 2)
		end

		local env = {
			HOME = fakeHome,
			GOCACHE = `{home()}/.cache/c0515-go-suite/go-build`,
			GOPATH = `{home()}/.cache/c0515-go-suite/gopath`,
			GOFLAGS = "-modcacherw",
			GOTOOLCHAIN = "local",
			GOTELEMETRY = "off",
			GIT_OPTIONAL_LOCKS = "0",
			ZN_MEASURED = "1",
		}

		local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
		t.expect(fmtRes.ok).toBe(true)
		t.expect(fmtRes.stdout).toBe("")

		local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
		if not vetRes.ok then
			error(`go vet failed:\n{vetRes.stdout}\n{vetRes.stderr}`, 2)
		end

		local testEval = process.exec("go", { "test", "-v", "-count=1", "./internal/eval" }, {
			cwd = godir,
			env = env,
		})
		if not testEval.ok then
			error(`go test ./internal/eval failed:\n{testEval.stdout}\n{testEval.stderr}`, 2)
		end
		t.expect(string.find(testEval.stdout .. testEval.stderr, "no tests to run", 1, true) == nil)
			.toBe(true)

		local testCmd = process.exec("go", {
			"test",
			"-v",
			"-count=1",
			"-run",
			"^TestEval",
			"./cmd/zn",
		}, { cwd = godir, env = env })
		if not testCmd.ok then
			error(`go test ./cmd/zn TestEval failed:\n{testCmd.stdout}\n{testCmd.stderr}`, 2)
		end
		t.expect(string.find(testCmd.stdout .. testCmd.stderr, "no tests to run", 1, true) == nil).toBe(true)
	end)
end)
