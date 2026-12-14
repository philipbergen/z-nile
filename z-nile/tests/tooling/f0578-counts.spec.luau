--!strict
-- c0596: f0578's specs count surfaces from the page's registry and live.js's table, so a later ticket that adds a surface does not
-- break them. The quick part runs in the gate: surfaces AC1 and live-table AC3 to AC7, through node, against the app.
local fixture = require("@tests/lib/fixture")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")

return t.spec("c0596: f0578's specs count surfaces from the registry and live.js's table", function(it)
	it(
		"passes f0578's registry-count cases on the app (node): surfaces AC1, live-table AC3 to AC7",
		function()
			if not nodecheck.ok() then
				t.assert(true, "node unavailable")
				return
			end
			local home = fixture.physical(".") :: string
			local app = `{home}/app`
			local surfaces = `{home}/tests/acceptance/f0578/surfaces.test.mjs`
			local liveTable = `{home}/tests/acceptance/f0578/live-table.test.mjs`
			local r = process.exec("sh", {
				"-c",
				'ZN_APP_DIR="$1" node --test --test-name-pattern "^AC1:" "$2" && ZN_APP_DIR="$1" node --test --test-name-pattern "^AC(3|4|5|6|7):" "$3"',
				"sh",
				app,
				surfaces,
				liveTable,
			})
			t.assert(r.ok, `f0578 registry-count cases failed:\n{r.stdout}{r.stderr}`)
		end
	)
end)
