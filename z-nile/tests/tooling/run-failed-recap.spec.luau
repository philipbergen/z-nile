--!strict
-- d0535 (final-review-001 F3, F5): the runner's `failed: <file>` recap in the serial path (an exempt-item file included)
-- and in the concurrent path (each failing file named once), and `bounded.pl --own-status` refused when given twice.
-- Fixtures live under this home's .cache/d0535-recap and run through the real runner as child processes.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local root = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local repo = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local base = `{root}/.cache/d0535-recap`
local rel = ".cache/d0535-recap"
local REQ = "req" .. "uire" -- keeps literal require text out of this file (graph scanner)

local function reset()
	if fs.isDir(base) then
		fs.removeDir(base)
	end
	fs.writeDir(`{base}/.trackers/c0001`)
end

local function fixture(sub: string, name: string, body: string): string
	local src = 'return { name = "fixture", cases = { { name = "case", fn = function() '
		.. REQ
		.. '("@tests/lib/t").expect(1).toBe(1); '
		.. body
		.. " end } } }"
	fs.writeFile(`{base}/{sub}{name}.spec.luau`, src)
	return `{rel}/{sub}{name}.spec.luau`
end

local function run(jobs: string, files: { string }): { string }
	local full = { "run", "tests/run", "--", "--jobs", jobs }
	for _, f in files do
		table.insert(full, f)
	end
	local r = process.exec(
		"lune",
		full,
		{ cwd = root, env = { PICKMAN_JOBS = "", ZN_SPEC_CACHE = "off", PICKMAN_RESULTS = "" } }
	)
	local out: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

local function count(lines: { string }, want: string): number
	local n = 0
	for _, l in lines do
		if l == want then
			n += 1
		end
	end
	return n
end

return t.spec("d0535 failed: recap sites and --own-status twice", function(it)
	it(
		"the serial runner names an exempt-item failing file and a plain one, in order, just before the summary",
		function()
			reset()
			local exempt = fixture(".trackers/c0001/", "bad", 'error("on purpose")')
			local plain = fixture("", "bad2", 'error("on purpose")')
			local out = run("1", { exempt, plain })
			t.expect(out[#out]).toBe("0 passed, 2 failed, 2 spec files")
			t.expect(out[#out - 2]).toBe(`failed: {exempt}`)
			t.expect(out[#out - 1]).toBe(`failed: {plain}`)
		end
	)

	it("the concurrent runner names each failing file exactly once", function()
		reset()
		local a = fixture("", "a-bad", 'error("on purpose")')
		local b = fixture("", "b-bad", 'error("on purpose")')
		local out = run("2", { a, b })
		t.expect(count(out, `failed: {a}`)).toBe(1)
		t.expect(count(out, `failed: {b}`)).toBe(1)
		t.expect(out[#out]).toBe("0 passed, 2 failed, 2 spec files")
	end)

	it("bounded.pl refuses --own-status given twice", function()
		local r = process.exec(
			"perl",
			{ `{repo}/z-nile/lib/bounded.pl`, "--own-status", "--own-status", "--", "true" }
		)
		t.expect(r.code).toBe(2)
		t.expect(string.find(r.stderr, "--own-status given twice", 1, true) ~= nil).toBe(true)
	end)
end)
