--!strict
-- c0191 AC1 (the suite's half): the bounded runner (`./zn run`) keeps a command's status and output, hands every
-- process its limits and the deadline, refuses a limit it cannot honour, and stops a command at its wall-clock limit
-- (124). Nothing here burns CPU or leaves a process running.
-- c0524 override: the runner is the Go zn's `run` (z-nile/lib/bounded.pl is deleted). The perl stand-in clock and CPU
-- meter drove bounded.pl's own `time` and `times` and cannot drive Go, so the cases that only they could observe (the
-- CPU-limit classification of status 1 and 152, a copy without cpu.sh, the shared-CPU note, and the limit a lower
-- inherited one stops) are retired: the Go classification is z-nile/go/internal/cmd/run's TestClassifyExit. The
-- wall-clock case waits one real second instead of moving a stand-in clock. The real-limit proofs (a spinner stopped
-- by `--cpu` and by the wall clock, the whole group, the watchdog) are the Go run and proc packages' tests.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

type Result = { ok: boolean, code: number, stdout: string, stderr: string }

local ROOT = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ZN = `{ROOT}/zn`
local WORK = `{(string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))}/.cache/bounded-run`

local pidFiles: { string } = {}

local function reset()
	if fs.isDir(WORK) then
		fs.removeDir(WORK)
	end
	fs.writeDir(WORK)
	pidFiles = {}
end

-- ps is setuid and cannot start inside the jail; kill -0 answers for a process of this sandbox
local function alive(pid: string): boolean
	return pid ~= "" and process.exec("kill", { "-0", pid }).ok
end

local function readPid(name: string): string
	local path = `{WORK}/{name}`
	table.insert(pidFiles, path)
	return if fs.isFile(path) then (string.gsub(fs.readFile(path), "%s+$", "")) else ""
end

-- stops whatever a failed case left, so nothing outlives the spec
local function cleanup()
	for _, path in pidFiles do
		if fs.isFile(path) then
			local pid = (string.gsub(fs.readFile(path), "%s+$", ""))
			if alive(pid) then
				process.exec("kill", { "-KILL", pid })
			end
		end
	end
end

-- c0524 override: the runner is ./zn run
local function bounded(args: { string }): Result
	local argv = { "run" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec(ZN, argv, { cwd = WORK })
end

-- every case starts from an empty work folder and stops its own leftovers, whatever its outcome
local function wrap(fn: () -> ()): () -> ()
	return function()
		reset()
		local ok, err = pcall(fn :: () -> any)
		cleanup()
		if not ok then
			error(err, 0)
		end
	end
end

return t.spec("the bounded runner", function(it)
	it(
		"AC1: a command past --time is stopped, with exit 124 and a message naming the limit (stand-in clock)",
		wrap(function()
			local started = os.time()
			-- c0524 override: a real one-second limit (no stand-in clock drives the Go runner)
			local r = bounded({ "--time", "1", "--", "sh", "-c", "echo $$ > pid; exec sleep 61.1" })
			-- the command's sleep is 61.1 s: a runner that only flags the limit and signals nothing returns when the
			-- sleep ends, so this loose bound tells them apart
			t.expect(os.time() - started < 10).toBe(true)
			t.expect(r.code).toBe(124)
			t.expect(string.find(r.stderr, "wall-clock limit (--time 1 s)", 1, true) ~= nil).toBe(true)
			local pid = readPid("pid")
			t.expect(pid ~= "").toBe(true) -- the command did start
			t.expect(alive(pid)).toBe(false)
		end)
	)

	it(
		"AC1: a command that ends before its limit is not called stopped, though the clock is not moved",
		wrap(function()
			local r = bounded({ "--time", "60", "--", "sh", "-c", "exit 0" })
			t.expect(r.code).toBe(0)
			t.expect(r.stderr).toBe("")
		end)
	)

	it(
		"AC1: a command that ends in time keeps its exit status and stays quiet",
		wrap(function()
			local r = bounded({ "--time", "30", "--", "sh", "-c", "echo out; echo err >&2; exit 7" })
			t.expect(r.code).toBe(7)
			t.expect(r.stdout).toBe("out\n")
			t.expect(r.stderr).toBe("err\n")
		end)
	)

	it(
		"AC1: every process of the command carries the CPU limit",
		wrap(function()
			local r =
				bounded({ "--time", "30", "--cpu", "7", "--", "sh", "-c", "ulimit -t; sh -c 'ulimit -t'" })
			t.expect(r.stdout).toBe("7\n7\n")
		end)
	)

	it(
		"AC1: --cpu defaults to --time",
		wrap(function()
			local r = bounded({ "--time", "9", "--", "sh", "-c", "ulimit -t" })
			t.expect(r.stdout).toBe("9\n")
		end)
	)

	it(
		"AC1: the command carries ZN_BOUNDED_DEADLINE, the epoch second its limit ends",
		wrap(function()
			local before = os.time()
			local r = bounded({ "--time", "30", "--", "sh", "-c", 'printf %s "$ZN_BOUNDED_DEADLINE"' })
			t.expect(string.match(r.stdout, "^%d%d%d%d%d%d%d%d%d%d$") ~= nil).toBe(true)
			local deadline = tonumber(r.stdout) :: number
			t.expect(deadline >= before + 30 and deadline <= os.time() + 30).toBe(true)
		end)
	)

	it(
		"AC1: a runner that inherits an ignored SIGCHLD still reports the command's status",
		wrap(function()
			local r = process.exec(
				"perl",
				{ "-e", '$SIG{CHLD} = "IGNORE"; exec @ARGV', ZN, "run", "--", "sh", "-c", "exit 7" },
				{ cwd = WORK }
			)
			t.expect(r.code).toBe(7)
		end)
	)

	it(
		"AC1: the largest limits are accepted",
		wrap(function()
			local r = bounded({ "--time", "3600", "--cpu", "3600", "--", "true" })
			t.expect(r.code).toBe(0)
		end)
	)

	it(
		"AC1: --cpu only lowers the limit the caller has: a lower inherited one stays, and the runner says so",
		wrap(function()
			local r = process.exec("sh", {
				"-c",
				`ulimit -t 20; exec {ZN} run --time 30 --cpu 50 -- sh -c 'ulimit -t'`,
			}, { cwd = WORK })
			t.expect(r.code).toBe(0)
			t.expect(r.stdout).toBe("20\n")
			t.expect(
				string.find(r.stderr, "the caller's CPU limit of 20 s is lower than --cpu 50", 1, true) ~= nil
			)
				.toBe(true)
			local lower = process.exec("sh", {
				"-c",
				`ulimit -t 20; exec {ZN} run --time 30 --cpu 5 -- sh -c 'ulimit -t'`,
			}, { cwd = WORK })
			t.expect(lower.stdout).toBe("5\n")
			t.expect(lower.stderr).toBe("")
			-- c0524 override: what the lower limit stops, reported against that limit, was observed through the stand-in
			-- meter, which cannot drive the Go runner (TestClassifyExit holds it)
		end)
	)

	it(
		"AC1: a limit the runner cannot honour, or no command, is refused with exit 2 naming the rule",
		wrap(function()
			local cases: { { args: { string }, says: string } } = {
				{ args = { "--time", "0", "--", "true" }, says = "--time must be 1..129600" },
				{ args = { "--time", "129601", "--", "true" }, says = "--time must be 1..129600" },
				{ args = { "--time", "x", "--", "true" }, says = "--time needs a whole number" },
				{ args = { "--cpu", "0", "--", "true" }, says = "--cpu must be 1..3600" },
				{ args = { "--time", "5" }, says = "no command given" },
				{ args = { "--time", "5", "--time", "6", "--", "true" }, says = "--time given twice" },
				{ args = { "--forever", "--", "true" }, says = "unknown option --forever" },
			}
			for _, c in cases do
				local r = bounded(c.args)
				t.expect(r.code).toBe(2)
				t.expect(string.find(r.stderr, c.says, 1, true) ~= nil).toBe(true)
				t.expect(string.find(r.stderr, "usage: ./zn run", 1, true) ~= nil).toBe(true)
			end
		end)
	)

	it(
		"AC1: ./zn run is this runner, started before the engine, in the caller's folder",
		wrap(function()
			local r = process.exec(ZN, { "run", "--time", "20", "--", "pwd", "-P" }, { cwd = WORK })
			t.expect(r.code).toBe(0)
			t.expect(r.stdout).toBe(WORK .. "\n")
			local bad = process.exec(ZN, { "run", "--time", "0", "--", "true" }, { cwd = WORK })
			t.expect(bad.code).toBe(2)
		end)
	)
end)
