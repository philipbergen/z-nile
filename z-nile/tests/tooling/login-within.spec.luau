--!strict
-- d0583: the login-fails-fast Go test passes under load. Its helper runWithin must not fail a run for elapsed time alone:
-- a run that has not reached the stub ssh's passphrase prompt is given until the outer bound. This spec runs the two Go
-- tests that pin it (the login test, and the new case that a slow run which has not prompted still passes).
local process = require("@lune/process")
local t = require("@tests/lib/t")

local GO_TESTS = "^(TestALoginThatCannotBeAskedForFailsFast|TestRunWithinWaitsForASlowRunThatHasNotPrompted)$"

return t.spec("d0583: the login-fails-fast Go test and its slow-run case pass", function(it)
	it("runs both Go tests and each one passes", function()
		local r = process.exec(
			"go",
			{ "test", "-count=1", "-v", "-run", GO_TESTS, "./cmd/zn" },
			{ cwd = "go", env = { GOCACHE = `{process.cwd}/.cache/d0583-go-build` } } -- the build cache under the checkout's .cache
		)
		local out = r.stdout .. r.stderr
		if not r.ok then
			error(`go test failed: {out}`, 0)
		end
		for _, name in
			{ "TestALoginThatCannotBeAskedForFailsFast", "TestRunWithinWaitsForASlowRunThatHasNotPrompted" }
		do
			if not string.find(out, `--- PASS: {name} `, 1, true) then
				error(`no PASS line for {name}: {out}`, 0)
			end
		end
	end)
end)
