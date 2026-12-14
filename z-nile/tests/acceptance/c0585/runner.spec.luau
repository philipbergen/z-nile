--!strict
-- c0585 AC1: `./zn run` (z-nile/lib/bounded.pl) takes a wall-clock limit of up to 129600 seconds (36 hours) and refuses
-- 129601 naming the new range, while `--cpu` keeps its cap of 3600 and an omitted `--cpu` takes `--time` only up to
-- 3600; the PreToolUse hook's refusals name the new limit. Nothing here waits for a limit: every command ends at once.
-- Requires only @tests/lib/* and @lune/*; z-nile is reached only through `./zn` and `lune run`.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local ZN = `{TOP}/zn`
local WORK = `{trim(process.exec("pwd", { "-P" }).stdout)}/.cache/c0585-runner`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function work(): string
	if not fs.isDir(WORK) then
		fs.writeDir(WORK)
	end
	return WORK
end

local function run(args: { string }): process.ExecResult
	local argv = { "run" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec(ZN, argv, { cwd = work() })
end

return t.spec("c0585 AC1 the bounded runner's 36-hour wall-clock limit", function(it)
	it("--time 129600 is accepted and hands the command a deadline 36 hours out", function()
		local before = os.time()
		local r = run({ "--time", "129600", "--", "sh", "-c", 'printf %s "$ZN_BOUNDED_DEADLINE"' })
		t.expect(r.code).toBe(0)
		t.assert(string.match(r.stdout, "^%d+$") ~= nil, `no deadline printed: {r.stdout} {r.stderr}`)
		local dl = tonumber(r.stdout) :: number
		t.expect(dl >= before + 129600 and dl <= os.time() + 129600 + 1).toBe(true)

		local arm = run({ "--time", "7200", "--", "true" })
		t.expect(arm.code).toBe(0)
	end)

	it("--time 129601 is refused with exit 2 naming 1..129600", function()
		local r = run({ "--time", "129601", "--", "true" })
		t.expect(r.code).toBe(2)
		t.assert(has(r.stderr, "--time must be 1..129600 seconds (got 129601)"), r.stderr)
		t.assert(has(r.stderr, "usage: ./zn run"), r.stderr)
		t.assert(has(r.stderr, "--time 1..129600, default 60"), r.stderr)
	end)

	it("--cpu keeps its cap of 3600", function()
		local over = run({ "--time", "7200", "--cpu", "3601", "--", "true" })
		t.expect(over.code).toBe(2)
		t.assert(has(over.stderr, "--cpu must be 1..3600 seconds (got 3601)"), over.stderr)
		local atCap = run({ "--time", "7200", "--cpu", "3600", "--", "true" })
		t.expect(atCap.code).toBe(0)
	end)

	it("an omitted --cpu takes --time only up to 3600", function()
		-- the spec runner's own CPU limit (PICKMAN_SPEC_CPU) may be lower than either: then the runner says which
		-- --cpu it wanted and keeps the caller's; otherwise the command sees the limit itself
		local function wanted(time: string): string
			local r = run({ "--time", time, "--", "sh", "-c", "ulimit -t" })
			t.expect(r.code).toBe(0)
			local said = string.match(r.stderr, "is lower than %-%-cpu (%d+): it stays")
			return if said then said else trim(r.stdout)
		end
		t.expect(wanted("7200")).toBe("3600")
		t.expect(wanted("129600")).toBe("3600")
		t.expect(wanted("20")).toBe("20")
	end)

	it("the PreToolUse hook's refusals name the new limit", function()
		local payload = serde.encode("json", {
			tool_name = "Bash",
			cwd = TOP,
			tool_input = { command = "while true; do sleep 20; done", run_in_background = true },
		})
		local r = process.exec("lune", { "run", `{TOP}/z-nile/guard-bash` }, {
			cwd = TOP,
			env = { ZN_CHECKOUT = TOP },
			stdio = { stdin = payload },
		})
		t.expect(r.code).toBe(2)
		t.assert(has(r.stderr, "(up to 129600"), r.stderr)
		t.expect(has(r.stderr, "up to 3600")).toBe(false)
	end)
end)
