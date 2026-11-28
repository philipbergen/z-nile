--!strict
-- c0466 AC5: the steps `./zn finish` runs before its own specs (engine/preflight.luau): `check.sh --static` first, then
-- the steps --static does not run, in order, stopping at the first failure and naming it.
local preflight = require("@znile/engine/preflight")
local t = require("@tests/lib/t")

return t.spec("preflight", function(it)
	it("AC5: the order is static, then watch-check, zn --help and the five guard specs", function()
		local names = {}
		for _, s in preflight.steps() do
			table.insert(names, s.name)
		end
		t.expect(table.concat(names, ",")).toBe(
			"static,watch-check,zn-help,scanning-loops,c0193-tree,c0077-cache-paths,repo-fence,gatequeue"
		)
	end)

	it("AC5: the first failure stops the run and is named", function()
		local ran = {}
		local failed = preflight.run(function(step)
			table.insert(ran, step.name)
			return step.name ~= "zn-help"
		end)
		t.expect(failed).toBe("zn-help")
		t.expect(table.concat(ran, ",")).toBe("static,watch-check,zn-help")
	end)

	it("AC5: all green runs every step and names none", function()
		local n = 0
		t.expect(preflight.run(function()
			n += 1
			return true
		end)).toBe(nil)
		t.expect(n).toBe(8)
	end)
end)
