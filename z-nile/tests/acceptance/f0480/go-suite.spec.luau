--!strict
-- f0480 AC8: Go formatting (`gofmt`), static checks (`go vet ./...`), and unit tests pass across
-- `z-nile/go`, including the extracted `internal/livecmd` and `cmd/zn` packages.
-- (The full `go test ./...` suite including PTY tests runs in `z-nile/check.sh` outside the spec jail.)
-- c0524: the Lune packer (cmd/znpack) and the payload package are gone; the embedded static assets are
-- internal/assets, and the front-door tests are the Go-only launcher ones.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0480 AC8 Go formatting, vet, and full Go unit test suite", function(it)
	it("passes gofmt, go vet ./..., and go test ./internal/livecmd and ./cmd/zn", function()
		zn.needGo()
		local base = zn.fresh("f0480-go-suite")
		local here = zn.checkout()
		local godir = `{base}/go`
		local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
		if not cp.ok then
			error(`cp z-nile/go failed: {cp.stderr}`, 2)
		end

		local env = zn.goEnv(zn.fixtureHome("f0480-go-suite"))
		local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
		t.expect(fmtRes.ok).toBe(true)
		t.expect(fmtRes.stdout).toBe("")

		local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
		if not vetRes.ok then
			error(`go vet ./... failed ({vetRes.code}): {vetRes.stdout}\n{vetRes.stderr}`, 2)
		end

		local livePkg = `{godir}/internal/livecmd`
		if not fs.isDir(livePkg) then
			error("missing z-nile/go/internal/livecmd package", 2)
		end

		local testPkgs = process.exec("perl", {
			"-e",
			'$SIG{HUP} = "DEFAULT"; exec @ARGV',
			"go",
			"test",
			"-count=1",
			"./internal/livecmd",
			"./internal/web",
		}, { cwd = godir, env = env })
		if not testPkgs.ok then
			error(`go test packages failed ({testPkgs.code}): {testPkgs.stdout}\n{testPkgs.stderr}`, 2)
		end

		local testPayload = process.exec("perl", {
			"-e",
			'$SIG{HUP} = "DEFAULT"; exec @ARGV',
			"go",
			"test",
			"-count=1",
			"./internal/assets",
		}, { cwd = godir, env = env })
		if not testPayload.ok then
			error(
				`go test ./internal/assets failed ({testPayload.code}): {testPayload.stdout}\n{testPayload.stderr}`,
				2
			)
		end

		local testCmd = process.exec("perl", {
			"-e",
			'$SIG{HUP} = "DEFAULT"; exec @ARGV',
			"go",
			"test",
			"-v",
			"-count=1",
			"-run",
			"^(TestPathWarning|TestInstall|TestPlanRefresh|TestRefresh|TestTheLauncherNamesTheCheckout|TestWithNoTrackerACommandRunsAtTheTop|TestParseVersionCommit)",
			"./cmd/zn",
		}, { cwd = godir, env = env })
		if not testCmd.ok then
			error(`go test ./cmd/zn failed ({testCmd.code}): {testCmd.stdout}\n{testCmd.stderr}`, 2)
		end
		if string.find(testCmd.stdout .. testCmd.stderr, "no tests to run", 1, true) ~= nil then
			error("go test ./cmd/zn matched no tests", 2)
		end
	end)
end)
