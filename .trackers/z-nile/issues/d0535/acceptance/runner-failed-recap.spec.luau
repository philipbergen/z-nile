--!strict
-- d0535 AC4: a spec run that fails names its cause at its end. Before the summary line (which stays the last line of
-- stdout, as c0049 pins), the runner prints one `failed: <spec file>` line for each spec file with a failed case or that
-- did not load, in the order the files were given; a passing run prints none. R0239's done log named its one failing
-- spec 160 lines above its end, and the only cause on its last lines was a wrong "stopped at the CPU limit".
-- Fixtures are written under this home's .cache/d0535-runner and run through the real runner as child processes.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

type Result = { ok: boolean, code: number, stdout: string, stderr: string }

local root = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{root}/.cache/d0535-runner`
local rel = ".cache/d0535-runner" -- the runner takes paths relative to its home

local function reset()
	if fs.isDir(base) then
		fs.removeDir(base)
	end
	fs.writeDir(base)
end

local function fixture(name: string, source: string): string
	fs.writeFile(`{base}/{name}.spec.luau`, source)
	return `{rel}/{name}.spec.luau`
end

local REQ = "req" .. "uire" -- keeps literal require text out of this file (graph scanner)
-- one case that makes an assertion (the runner fails a case that makes none), then runs `body`
local function cases(body: string): string
	return 'return { name = "fixture", cases = { { name = "case", fn = function() '
		.. REQ
		.. '("@tests/lib/t").expect(1).toBe(1); '
		.. body
		.. " end } } }"
end

local function run(files: { string }): Result
	local full = { "run", "tests/run", "--", "--jobs", "2" }
	for _, f in files do
		table.insert(full, f)
	end
	local r = process.exec("lune", full, { cwd = root, env = { PICKMAN_JOBS = "", ZN_SPEC_CACHE = "off" } })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function lines(s: string): { string }
	local out: { string } = {}
	for line in string.gmatch(s, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

return t.spec("d0535 a failing spec run names its failing specs at its end", function(it)
	it(
		"each failing or unloadable spec file gets a failed: line just before the summary, which stays last",
		function()
			reset()
			local good = fixture("a-good", cases(""))
			local bad = fixture("b-bad", cases('error("broken on purpose")'))
			local broken = fixture("c-broken", "return {{{ not luau")
			local r = run({ good, bad, broken })
			t.expect(r.ok).toBe(false)
			local out = lines(r.stdout)
			t.expect(out[#out]).toBe("1 passed, 2 failed, 3 spec files")
			t.expect(out[#out - 2]).toBe(`failed: {bad}`)
			t.expect(out[#out - 1]).toBe(`failed: {broken}`)
		end
	)

	it("a passing run prints no failed: line", function()
		reset()
		local r = run({ fixture("a-good", cases("")) })
		t.expect(r.ok).toBe(true)
		t.expect(string.find(r.stdout, "\nfailed: ", 1, true) == nil).toBe(true)
		local out = lines(r.stdout)
		t.expect(out[#out]).toBe("1 passed, 0 failed, 1 spec files")
	end)
end)
