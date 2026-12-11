--!strict
-- f0578: the app page's own checks (z-nile/tests/tooling/app-surfaces.node.js), which replace the comparison with the f0425
-- mockup: the page keeps the shape other tickets' tests read (esc on one line, the two colour blocks, the mark's colours), and
-- its registry, its mock blocks and live.js's table agree (rules over the page's own registry, read from the tracker's folders).
-- The gate runs the same file in its "app page (node)" stage whatever the Luau specs do (c0581); this spec keeps the path that
-- f0437's and f0481's check.sh name, and runs while the Luau specs run.
local fixture = require("@tests/lib/fixture")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function run(part: string)
	local home = fixture.physical(".") :: string
	local root = string.match(home, "^(.*)/z%-nile/?$") or home
	return process.exec("node", { `{home}/tests/tooling/app-surfaces.node.js`, `{home}/app`, root, part })
end

return t.spec("f0578 the app page's surfaces and shape", function(it)
	it("keeps esc on one line, the colour tokens as six-digit hex and the mark readable (node)", function()
		if not nodecheck.ok() then
			t.assert(true, "node unavailable")
			return
		end
		local r = run("page")
		t.assert(r.ok, `app-surfaces.node.js page failed:\n{r.stdout}{r.stderr}`)
	end)

	it(
		"registers every surface once: done owners live, live surfaces unmarked and without a block, every surface mock or live (node)",
		function()
			if not nodecheck.ok() then
				t.assert(true, "node unavailable")
				return
			end
			local r = run("surfaces")
			t.assert(r.ok, `app-surfaces.node.js surfaces failed:\n{r.stdout}{r.stderr}`)
		end
	)
end)
