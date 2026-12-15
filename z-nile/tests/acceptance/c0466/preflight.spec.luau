--!strict
-- c0466 AC5: the steps `./zn finish` runs before its own specs (engine/preflight.luau): `check.sh --static` first, then
-- the steps --static does not run, in order, stopping at the first failure and naming it.
local preflight = require("@znile/engine/preflight")
local t = require("@tests/lib/t")

return t.spec("preflight", function(it)
	-- c0545 override: machine-wide gatequeue guard spec removed
	it("AC5: the order is static, then watch-check, zn --help and the four guard specs", function()
		local names = {}
		for _, s in preflight.steps() do
			table.insert(names, s.name)
		end
		t.expect(table.concat(names, ","))
			.toBe("static,watch-check,zn-help,scanning-loops,c0193-tree,c0077-cache-paths,repo-fence")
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
		t.expect(n).toBe(7)
	end)
	it("AC5: the affected run leaves out the guard specs preflight already ran green", function()
		local left = preflight.leftOver(
			{ "z-nile/tests/tooling/repo-fence.spec.luau", "z-nile/tests/tooling/other.spec.luau" },
			{ "repo-fence" }
		)
		t.expect(#left).toBe(1)
		t.expect(left[1]).toBe("z-nile/tests/tooling/other.spec.luau")
	end)

	it(
		"AC5: a refusal or a queue wait is printed under the step name, and a spec run skips the preflight",
		function()
			t.expect(preflight.label("static", "waiting for the gate queue"))
				.toBe("preflight static: waiting for the gate queue")
			t.expect(preflight.skip("promoted")).toBe(true)
			t.expect(preflight.skip("full")).toBe(false)
		end
	)
end)
