--!strict
-- d0535 AC2: the bounded runner (z-nile/lib/bounded.pl) takes `--own-status` from a caller whose command reports its own
-- failures (the gate, the spec runner, the watch net). With it, a status 1 is the command's own even when the command and
-- its children together used 90% or more of the per-process CPU limit: it keeps status 1 and gets the CPU note, never
-- "stopped at the CPU limit". A status of 128+SIGXCPU (152) is still the limit's. Without the option nothing changes
-- (c0191: a Lune process the limit stops ends with status 1, so status 1 stays the limit's by default).
-- Nothing burns CPU: a stand-in `times` (FAKE_CPU, in a perl driver that loads the runner, c0191's pattern) gives the
-- CPU the command "used". Fixture files live under this home's .cache/d0535-bounded.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

type Result = { ok: boolean, code: number, stdout: string, stderr: string }

local ROOT = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BOUNDED = `{ROOT}/z-nile/lib/bounded.pl`
local WORK = `{(string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))}/.cache/d0535-bounded`

-- the stand-in CPU meter: `times` reports FAKE_CPU seconds of children's user time
local DRIVER = [=[
BEGIN {
	*CORE::GLOBAL::times = sub () { defined $ENV{FAKE_CPU} ? ( 0, 0, $ENV{FAKE_CPU} + 0, 0 ) : CORE::times() };
}
$0 = shift @ARGV;
do $0 or die "driver: $@ $!";
]=]

local function standIn(args: { string }, cpu: string): Result
	fs.writeDir(WORK)
	fs.writeFile(`{WORK}/driver.pl`, DRIVER)
	local full = { `{WORK}/driver.pl`, BOUNDED }
	for _, a in args do
		table.insert(full, a)
	end
	local r = process.exec("perl", full, { env = { FAKE_CPU = cpu } })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

return t.spec("d0535 bounded runner: a command's own status", function(it)
	it(
		"with --own-status a failure near the CPU allowance keeps status 1 and gets the note, not the CPU limit",
		function()
			local r =
				standIn({ "--own-status", "--time", "60", "--cpu", "1", "--", "sh", "-c", "exit 1" }, "1")
			t.expect(r.code).toBe(1)
			t.expect(has(r.stderr, "stopped at the CPU limit")).toBe(false)
			t.expect(has(r.stderr, "note: the command and its children used")).toBe(true)
			-- c0191's default stands: the same failure without the option is the limit's
			local plain = standIn({ "--time", "60", "--cpu", "1", "--", "sh", "-c", "exit 1" }, "1")
			t.expect(plain.code).toBe(125)
			t.expect(has(plain.stderr, "stopped at the CPU limit (--cpu 1 s")).toBe(true)
		end
	)

	it("with --own-status a status of 128+SIGXCPU near the allowance is still the CPU limit", function()
		local r = standIn({ "--own-status", "--time", "60", "--cpu", "1", "--", "sh", "-c", "exit 152" }, "1")
		t.expect(r.code).toBe(125)
		t.expect(has(r.stderr, "stopped at the CPU limit (--cpu 1 s")).toBe(true)
	end)

	it(
		"with --own-status a command that ends well inside the allowance keeps its status and stays quiet",
		function()
			local r =
				standIn({ "--own-status", "--time", "60", "--cpu", "1", "--", "sh", "-c", "exit 3" }, "0.1")
			t.expect(r.code).toBe(3)
			t.expect(r.stderr).toBe("")
		end
	)
end)
