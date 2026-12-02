--!strict
-- f0483 AC2: re-running `zn init` shows previous answers as defaults, applies only changed settings,
-- and writes nothing when nothing changed.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0483 AC2 re-runnable zn init defaults and minimal apply", function(it)
	it("shows prior answers as defaults, writes nothing on no-op, and writes only changed files", function()
		local here = zn.checkout()
		if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
			error("missing z-nile/go/internal/setup package", 0)
		end
		local godir, env = zn.copyGo("f0483-init-rerun")
		local r1 = zn.goTest(godir, env, "./internal/setup", "TestRerun|TestPlanApply")
		if not r1.ok then
			error(`go test ./internal/setup rerun failed:\n{r1.stdout}\n{r1.stderr}`, 0)
		end
		local r2 = zn.goTest(godir, env, "./cmd/zn", "TestInitRerun")
		if not r2.ok then
			error(`go test ./cmd/zn TestInitRerun failed:\n{r2.stdout}\n{r2.stderr}`, 0)
		end
	end)
end)
