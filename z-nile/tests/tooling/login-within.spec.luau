--!strict
-- d0583: a run that has not reached the passphrase prompt is not failed for elapsed time, and a run that has prompted is
-- failed past its bound. The Go tests of the login bound run from z-nile/go, with the build cache under .cache: each must
-- print a `--- PASS` line.
local fixture = require("@tests/lib/fixture")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TESTS = {
	"TestALoginThatCannotBeAskedForFailsFast",
	"TestRunWithinWaitsForASlowRunThatHasNotPrompted",
	"TestWaitWithinFailsAPromptedRunQuickly",
}

return t.spec("d0583 the login-fails-fast Go tests pass under load", function(it)
	it(
		"AC1: a run that has not reached the passphrase prompt is not failed for elapsed time; the login-fails-fast Go test passes under load",
		function()
			local home = fixture.physical(".") :: string
			local cache = `{home}/.cache/d0583-go`
			local cmd =
				`mkdir -p "{cache}" && cd "{home}/go" && GOCACHE="{cache}" GOTELEMETRY=off go test -count=1 -v -timeout 300s -run '^({table.concat(
					TESTS,
					"|"
				)})$' ./cmd/zn 2>&1`
			local r = process.exec("sh", { "-c", cmd })
			local out = r.stdout .. r.stderr
			for _, name in TESTS do
				t.assert(has(out, `--- PASS: {name}`), `{name} did not pass:\n{out}`)
			end
		end
	)
end)
