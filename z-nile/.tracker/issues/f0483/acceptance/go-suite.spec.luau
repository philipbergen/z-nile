--!strict
-- f0483 AC8: gofmt, go vet ./..., go test ./..., and app-live.node.js pass across z-nile/go and z-nile/app.
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0483 AC8 Go formatting, vet, Go package suite, and app-live.node.js", function(it)
	it("passes gofmt -l, go vet ./..., and go test -count=1 on non-host Go packages", function()
		local godir, env = zn.copyGo("f0483-go-suite")
		local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
		t.expect(fmtRes.ok).toBe(true)
		t.expect(fmtRes.stdout).toBe("")

		local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
		if not vetRes.ok then
			error(`go vet ./... failed ({vetRes.code}):\n{vetRes.stdout}\n{vetRes.stderr}`, 0)
		end

		-- Exclude packages/tests that require unjailed daemon sockets, setuid chmod, xcrun_db, or rokit Lune
		-- under macOS sandbox-exec (./internal/host, ./internal/payload, ./cmd/znlive, embedded-Lune cmd/zn);
		-- z-nile/check.sh runs full `go test -count=1 ./...` unjailed in its Go test stage.
		local testRes = zn.goTestMany(godir, env, {
			"./internal/setup",
			"./internal/live",
			"./internal/livecmd",
			"./internal/web",
			"./internal/wire",
			"./cmd/znpack",
		})
		if not testRes.ok then
			error(`go test packages failed ({testRes.code}):\n{testRes.stdout}\n{testRes.stderr}`, 0)
		end
		local znRes = zn.goTest(godir, env, "./cmd/zn", "TestInit|TestWizard|TestWork|TestApp")
		if not znRes.ok then
			error(`go test ./cmd/zn failed ({znRes.code}):\n{znRes.stdout}\n{znRes.stderr}`, 0)
		end
	end)

	it("passes z-nile/tests/tooling/app-live.node.js", function()
		if not nodecheck.ok() then
			error("node is required for app-live.node.js", 0)
		end
		local here = zn.checkout()
		local r =
			process.exec("node", { `{here}/z-nile/tests/tooling/app-live.node.js`, `{here}/z-nile/app` })
		if not r.ok then
			error(`app-live.node.js failed:\n{r.stdout}\n{r.stderr}`, 0)
		end
	end)
end)
