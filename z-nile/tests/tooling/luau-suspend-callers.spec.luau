--!strict
-- c0581 R13, R18: the callers the owner ruled partition like any run carry no ZN_LUAU_SPECS override. go-parity's runs
-- (round 2 Q4: B) and a ticket's check.sh, through z-nile/lib/ac.sh (round 2 Q3: B), skip z-nile's unchanged suite
-- specs while origin/main suspends them; only the runner's own children and watch-net set the variable. c0524: the Luau
-- go-parity script is retired; its permanent successor is Go `zn reach-check` (internal/cmd/reachcheck), held here.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

return t.spec("c0581: go-parity and ac.sh set no ZN_LUAU_SPECS", function(it)
	it("go-parity and a ticket's check.sh partition like any run: neither names ZN_LUAU_SPECS", function()
		for _, rel in { "z-nile/go/internal/cmd/reachcheck/reachcheck.go", "z-nile/lib/ac.sh" } do
			local text = fs.readFile(`{TOP}/{rel}`)
			t.assert(string.find(text, "ZN_LUAU_SPECS", 1, true) == nil, `{rel} names ZN_LUAU_SPECS`)
		end
	end)
end)
