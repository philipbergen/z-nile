--!strict
-- f0486 AC6: Go formatting, `go vet ./...`, and f0486 Go unit tests pass across `internal/release` and `cmd/zn`.
-- (The full `go test ./...` suite including PTY/rokit-Lune tests runs in `z-nile/check.sh` outside the spec jail.)
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0486 AC6 Go suite passes for internal/release and cmd/zn release/upgrade tests", function(it)
	it(
		"passes gofmt, go vet ./..., go test ./internal/release, and release/upgrade tests in ./cmd/zn",
		function()
			zn.needGo()
			local base = zn.fresh("f0486-go-suite/run")
			local home = `{base}/home`
			fs.writeDir(home)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{zn.checkout()}/z-nile/go`, godir })
			if not cp.ok then
				error(`cp z-nile/go failed: {cp.stderr}`, 2)
			end

			local env = zn.goEnv(home)
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.expect(fmtRes.ok).toBe(true)
			t.expect(fmtRes.stdout).toBe("")

			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			if not vetRes.ok then
				error(`go vet failed:\n{vetRes.stdout}\n{vetRes.stderr}`, 2)
			end

			local testRel = process.exec("go", { "test", "-v", "-count=1", "./internal/release" }, {
				cwd = godir,
				env = env,
			})
			if not testRel.ok then
				error(`go test ./internal/release failed:\n{testRel.stdout}\n{testRel.stderr}`, 2)
			end
			if string.find(testRel.stdout .. testRel.stderr, "no tests to run", 1, true) ~= nil then
				error("go test ./internal/release matched no tests", 2)
			end

			local testCmd = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^(TestRelease|TestUpgrade|TestClassifyReleaseArgs)",
				"./cmd/zn",
			}, { cwd = godir, env = env })
			if not testCmd.ok then
				error(`go test ./cmd/zn release/upgrade failed:\n{testCmd.stdout}\n{testCmd.stderr}`, 2)
			end
			if string.find(testCmd.stdout .. testCmd.stderr, "no tests to run", 1, true) ~= nil then
				error("go test ./cmd/zn release/upgrade matched no tests", 2)
			end
		end
	)
end)
