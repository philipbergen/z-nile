--!strict
-- c0581 AC1: the pure rules of the z-nile Luau spec suspension (z-nile/tests/lib/suspend.luau). The runner reads
-- origin/main's z-nile/settings.toml and the changed spec files at its edge and asks this module which of the
-- selected files run and which report SKIP.
local suspend = require("@tests/lib/suspend")
local t = require("@tests/lib/t")

local ON_FILE = '[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "suspended"\n'

local function input(over: { [string]: any }): suspend.Input
	local base: { [string]: any } = {
		home = "z-nile",
		files = {
			"tests/tooling/a.spec.luau",
			"tests/acceptance/c0001/b.spec.luau",
			"../.trackers/z-nile/issues/c0555/acceptance/own.spec.luau",
			"../.trackers/z-nile/issues/active/c0556/experiments/E1-probe.spec.luau",
			"tests/tooling/changed.spec.luau",
		},
		switch = "suspended",
		changed = { ["tests/tooling/changed.spec.luau"] = true },
		env = nil,
		traceOut = false,
	}
	for k, v in over do
		base[k] = v
	end
	return (base :: any) :: suspend.Input
end

return t.spec("c0581: the suspension's pure rules", function(it)
	it("reads the switch only as [gate] luau_specs = suspended", function()
		local s, err = suspend.parse(ON_FILE)
		t.expect(s).toBe("suspended")
		t.expect(err).toBe(nil)
		-- the file is not on origin/main: nothing is suspended, and nothing is wrong
		s, err = suspend.parse(nil)
		t.expect(s).toBe("on")
		t.expect(err).toBe(nil)
		-- a settings file without [gate], or with an empty one, suspends nothing and is not an error
		s, err = suspend.parse('[tracker]\nmode = "in-repo"\n')
		t.expect(s).toBe("on")
		t.expect(err).toBe(nil)
		s, err = suspend.parse('[tracker]\nmode = "in-repo"\n\n[gate]\n')
		t.expect(s).toBe("on")
		t.expect(err).toBe(nil)
	end)

	it("any other value, type, key or text runs the specs and names the file", function()
		for _, text in
			{
				'[gate]\nluau_specs = "off"\n',
				'[gate]\nluau_specs = "Suspended"\n',
				"[gate]\nluau_specs = true\n",
				'[gate]\nluau_specs = "suspended"\nluau_specs = "suspended"\n',
				'[gate]\nluau_specs = "suspended"\nluau_spec = "suspended"\n',
				'gate = "suspended"\n',
				"not toml [",
			}
		do
			local s, err = suspend.parse(text)
			t.expect(s).toBe("on")
			t.expect(type(err)).toBe("string")
			t.expect(string.find(err :: string, "z-nile/settings.toml", 1, true) ~= nil).toBe(true)
		end
	end)

	it("skips only the unchanged suite specs of z-nile's home, in order", function()
		local p = suspend.partition(input({}))
		t.expect(p.skip).toEqual({ "tests/tooling/a.spec.luau", "tests/acceptance/c0001/b.spec.luau" })
		t.expect(p.run).toEqual({
			"../.trackers/z-nile/issues/c0555/acceptance/own.spec.luau",
			"../.trackers/z-nile/issues/active/c0556/experiments/E1-probe.spec.luau",
			"tests/tooling/changed.spec.luau",
		})
	end)

	it("a suite path is judged after it is normalized", function()
		local p = suspend.partition(input({
			files = { "./tests/a.spec.luau", "tests/../tests/b.spec.luau", "tests/./c.spec.luau" },
			changed = { ["tests/c.spec.luau"] = true },
		}))
		t.expect(p.skip).toEqual({ "./tests/a.spec.luau", "tests/../tests/b.spec.luau" })
		t.expect(p.run).toEqual({ "tests/./c.spec.luau" })
	end)

	it(
		"runs everything when the switch is off, the home is another, the override is set or a trace is asked",
		function()
			local all = input({}).files
			for _, over in
				{
					{ switch = "on" },
					{ home = "pickman" },
					{ home = "." },
					{ env = "run" },
					{ env = "anything" },
					{ traceOut = true },
				} :: { { [string]: any } }
			do
				local p = suspend.partition(input(over))
				t.expect(p.skip).toEqual({})
				t.expect(p.run).toEqual(all)
			end
			-- an empty override is no override
			t.expect(#suspend.partition(input({ env = "" })).skip).toBe(2)
		end
	)

	it("never skips the repository-guard specs the gate, finish and promote-check force", function()
		-- c0720 override: the six ported z-nile guard/meta specs run natively in Go and are omitted from suspend.GUARDS;
		-- c0193/tree.spec.luau remains in suspend.GUARDS.
		t.assert(
			table.find(suspend.GUARDS, "tests/acceptance/c0193/tree.spec.luau") ~= nil,
			"suspend.GUARDS does not list tests/acceptance/c0193/tree.spec.luau"
		)
		for _, ported in
			{
				"tests/tooling/repo-fence.spec.luau",
				"tests/acceptance/c0077/cache-paths.spec.luau",
				"tests/meta/architecture.spec.luau",
				"tests/meta/scanning-loops.spec.luau",
				"tests/acceptance/c0049/spec-isolation.spec.luau",
				"tests/acceptance/d0603/signal-jail.spec.luau",
			}
		do
			t.assert(table.find(suspend.GUARDS, ported) == nil, `suspend.GUARDS still lists ported {ported}`)
		end
		local p = suspend.partition(input({
			files = {
				"tests/a.spec.luau",
				"tests/acceptance/c0193/tree.spec.luau",
				"./tests/acceptance/c0193/tree.spec.luau",
			},
			changed = {},
		}))
		t.expect(p.skip).toEqual({ "tests/a.spec.luau" })
		t.expect(p.run)
			.toEqual({ "tests/acceptance/c0193/tree.spec.luau", "./tests/acceptance/c0193/tree.spec.luau" })
	end)

	it("runs everything when the changed files could not be read", function()
		local p = suspend.partition(input({ changed = false }))
		t.expect(p.skip).toEqual({})
		t.expect(#p.run).toBe(5)
	end)

	it("reads the changed suite specs from git's lists, as home paths", function()
		-- the branch's commits since its merge base, its uncommitted changes, its untracked files (as changed.files reads them)
		local changed = suspend.changedSpecs({
			"z-nile/tests/tooling/x.spec.luau\nz-nile/tests/lib/t.luau\nz-nile/engine/main.luau\n",
			"pickman/tests/unit/y.spec.luau\nz-nile/tests/acceptance/c0001/z.spec.luau\n",
			"z-nile/tests/tooling/new.spec.luau\n",
		})
		t.expect(changed).toEqual({
			["tests/tooling/x.spec.luau"] = true,
			["tests/acceptance/c0001/z.spec.luau"] = true,
			["tests/tooling/new.spec.luau"] = true,
		})
		t.expect(suspend.changedSpecs({ "", "", "" })).toEqual({})
	end)

	it("a skipped file's record is loaded, has no case and says why", function()
		local r = suspend.skipRecord("tests/tooling/a.spec.luau")
		t.expect(r.file).toBe("tests/tooling/a.spec.luau")
		t.expect(r.loaded).toBe(true)
		t.expect(r.cases).toEqual({})
		t.expect(r.seconds).toBe(0)
		t.expect(string.sub(r.detail, 1, 5)).toBe("SKIP ")
	end)
end)
