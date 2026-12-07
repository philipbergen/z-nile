--!strict
-- c0441 AC4: ZN_SPEC_TRACE in main.luau records dispatched commands and `usage`, supports nested `:`-separated
-- trace directories, records even failing commands, and fails closed (exit 2, zero files written) on any
-- invalid, relative, symlinked, missing, or out-of-scope directory.
-- Requires only @tests/lib/* and @lune/* (z-design rule for z-nile acceptance specs).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function phys(dir: string): string
	local r = process.exec("pwd", { "-P" }, { cwd = dir })
	if not r.ok then
		error(`pwd -P failed in {dir}: {r.stderr}`)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function listNames(dir: string): { string }
	local names = fs.readDir(dir)
	table.sort(names)
	return names
end

return t.spec("c0441 ZN_SPEC_TRACE engine command trace", function(it)
	it("records commands, usage, failing commands, and nested trace dirs; no-op when unset", function()
		local f = trackerfix.new("c0441-trace")
		local traceRoot = `{f.main}/.cache/spec-trace`
		fs.writeDir(`{traceRoot}/one`)
		fs.writeDir(`{traceRoot}/two`)
		local d1 = phys(`{traceRoot}/one`)
		local d2 = phys(`{traceRoot}/two`)

		-- Unset or empty: no files written
		local unsetRes = fixture.exec(
			f.main,
			"bash",
			{ "./zn", "stamp", "new" },
			{ env = { ZN_SPEC_TRACE = "" } }
		)
		t.expect(unsetRes.ok).toBe(true)
		t.expect(listNames(d1)).toEqual({})

		-- Normal command
		local stampRes = fixture.exec(
			f.main,
			"bash",
			{ "./zn", "stamp", "new" },
			{ env = { ZN_SPEC_TRACE = d1 } }
		)
		t.expect(stampRes.ok).toBe(true)
		t.expect(fs.isFile(`{d1}/stamp`)).toBe(true)
		t.expect(fs.readFile(`{d1}/stamp`)).toBe("")

		-- Usage path (help and unknown command)
		local helpRes = fixture.exec(f.main, "bash", { "./zn", "--help" }, { env = { ZN_SPEC_TRACE = d1 } })
		t.expect(helpRes.ok).toBe(true)
		t.expect(fs.isFile(`{d1}/usage`)).toBe(true)

		-- Failing command still records
		local failRes = fixture.exec(
			f.main,
			"bash",
			{ "./zn", "find", "c9999" },
			{ env = { ZN_SPEC_TRACE = d1 } }
		)
		t.expect(failRes.ok).toBe(false)
		t.expect(fs.isFile(`{d1}/find`)).toBe(true)

		-- Nested `:`-separated dirs record into both
		local nestedRes = fixture.exec(
			f.main,
			"bash",
			{ "./zn", "list" },
			{ env = { ZN_SPEC_TRACE = `{d1}:{d2}` } }
		)
		t.expect(nestedRes.ok).toBe(true)
		t.expect(fs.isFile(`{d1}/list`)).toBe(true)
		t.expect(fs.isFile(`{d2}/list`)).toBe(true)
	end)

	it(
		"fails closed with exit 2 and writes zero files on invalid, relative, symlinked, or out-of-scope entries",
		function()
			local f = trackerfix.new("c0441-trace-bad")
			local traceRoot = `{f.main}/.cache/spec-trace`
			fs.writeDir(`{traceRoot}/valid`)
			fs.writeDir(`{f.main}/.cache/not-trace`)
			local validDir = phys(`{traceRoot}/valid`)
			local outsideDir = phys(`{f.main}/.cache/not-trace`)
			local linkDir = `{traceRoot}/link-dir`
			local ln = process.exec("ln", { "-s", validDir, linkDir })
			t.expect(ln.ok).toBe(true)

			local cases: { { label: string, val: string } } = {
				{ label = "relative path", val = ".cache/spec-trace/valid" },
				{ label = "dotdot segment", val = `{validDir}/../valid` },
				{ label = "symlinked dir", val = linkDir },
				{ label = "outside spec-trace", val = outsideDir },
				{ label = "missing dir", val = `{traceRoot}/missing` },
				{ label = "empty segment", val = `{validDir}:` },
				{ label = "valid paired with bad writes nothing to valid", val = `{validDir}:{outsideDir}` },
			}
			for _, c in cases do
				local r = fixture.exec(f.main, "bash", { "./zn", "stamp", "new" }, {
					env = { ZN_SPEC_TRACE = c.val },
				})
				t.expect(`{c.label}: code={r.code}`).toBe(`{c.label}: code=2`)
				t.expect(string.find(r.stderr, "ZN_SPEC_TRACE", 1, true) ~= nil).toBe(true)
				t.expect(listNames(validDir)).toEqual({})
			end
		end
	)
end)
