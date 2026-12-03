--!strict
-- f0483 AC1: interactive `zn init` in a terminal offers in-repo (default when owning origin), separate repo,
-- and local-only modes while non-interactive forms behave unchanged.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0483 AC1 interactive zn init tracker modes and non-interactive preservation", function(it)
	it("runs interactive tracker-mode wizard tests in internal/setup and cmd/zn", function()
		local here = zn.checkout()
		if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
			error("missing z-nile/go/internal/setup package", 0)
		end
		local godir, env = zn.copyGo("f0483-init-modes")
		local r1 = zn.goTest(godir, env, "./internal/setup", "TestWizardModes|TestRecommendedMode")
		if not r1.ok then
			error(`go test ./internal/setup failed:\n{r1.stdout}\n{r1.stderr}`, 0)
		end
		local r2 = zn.goTest(godir, env, "./cmd/zn", "TestInit")
		if not r2.ok then
			error(`go test ./cmd/zn failed:\n{r2.stdout}\n{r2.stderr}`, 0)
		end
	end)

	it("preserves non-interactive walkthrough when run without a terminal", function()
		local godir, env = zn.copyGo("f0483-init-notty")
		local base = zn.fresh("f0483-init-notty-repo")
		process.exec("git", { "init", "-q", "-b", "main" }, { cwd = base, env = env })
		local bin = `{base}/zn-bin`
		local build = process.exec("go", { "build", "-o", bin, "./cmd/zn" }, { cwd = godir, env = env })
		if not build.ok then
			error(`go build ./cmd/zn failed: {build.stderr}`, 0)
		end
		local res = process.exec(bin, { "init" }, { cwd = base, env = env })
		t.expect(res.code).toBe(0)
		t.expect(string.find(res.stdout, "EMPTY", 1, true) ~= nil).toBe(true)
		t.expect(fs.isDir(`{base}/.tracker`)).toBe(false)
		t.expect(fs.isFile(`{base}/.models.toml`)).toBe(false)
	end)
end)
