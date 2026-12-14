--!strict
-- c0521 AC4: Both-form CLI parity spec for `./zn run`, `./zn gate-queue`, and `./zn reap --auto`.
-- Runs under `lune run z-nile/go-parity` against both Luau (`ZN_GO_BIN=""`) and Go (`ZN_GO_BIN=<built zn>`),
-- and also passes standalone under `lune run tests/run`.
-- Requires only @lune/* and @tests/lib/* (zero Engine Luau). Fixtures live under .cache/c0521-cli-parity.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0521-cli-parity`
local SCRATCH = `{BASE}/scratch`

local function makeFixture(name: string): string
	local fx = `{BASE}/{name}`
	if fs.isDir(fx) then
		fs.removeDir(fx)
	end
	fs.writeDir(fx)
	engine.copy(TOP, fx)
	engine.roots(fx)
	local init = process.exec("git", { "init", "-q", "-b", "main" }, { cwd = fx })
	t.assert(init.ok, `git init failed: {init.stderr}`)
	fixture.git(fx, { "config", "user.name", "c0521" })
	fixture.git(fx, { "config", "user.email", "c0521@example.invalid" })
	fixture.git(fx, { "add", "-A" })
	fixture.git(fx, { "commit", "-q", "-m", "seed" })
	return fx
end

local function waitForFile(path: string): boolean
	for _ = 1, 200 do
		if fs.isFile(path) then
			return true
		end
		task.wait(0.05)
	end
	return false
end

return t.spec("c0521 AC4 CLI parity for run, gate-queue, and reap --auto", function(it)
	it(
		"./zn run keeps exit codes, streams, deadline, CPU limit, timeout, report, and measure buffer",
		function()
			local fx = makeFixture("run")
			local physFx = fixture.physical(fx) :: string

			-- 1. Runs in caller cwd and preserves stdout/stderr/exit code
			local rPwd = fixture.exec(fx, "./zn", { "run", "--time", "20", "--", "pwd", "-P" })
			t.expect(rPwd.code).toBe(0)
			t.expect(trim(rPwd.stdout)).toBe(physFx)
			t.expect(rPwd.stderr).toBe("")

			local rCode = fixture.exec(
				fx,
				"./zn",
				{ "run", "--time", "20", "--", "sh", "-c", "echo out; echo err >&2; exit 7" }
			)
			t.expect(rCode.code).toBe(7)
			t.expect(rCode.stdout).toBe("out\n")
			t.expect(rCode.stderr).toBe("err\n")

			-- 2. Exports ZN_BOUNDED_DEADLINE epoch and enforces --cpu
			local before = os.time()
			local rDl = fixture.exec(
				fx,
				"./zn",
				{ "run", "--time", "20", "--", "sh", "-c", 'printf %s "$ZN_BOUNDED_DEADLINE"' }
			)
			t.expect(rDl.code).toBe(0)
			t.expect(string.match(rDl.stdout, "^%d%d%d%d%d%d%d%d%d%d$") ~= nil).toBe(true)
			local dl = tonumber(rDl.stdout) :: number
			t.expect(dl >= before + 19 and dl <= os.time() + 21).toBe(true)

			local rCpu = fixture.exec(
				fx,
				"./zn",
				{ "run", "--time", "20", "--cpu", "7", "--", "sh", "-c", "ulimit -t" }
			)
			t.expect(rCpu.code).toBe(0)
			t.expect(rCpu.stdout).toBe("7\n")

			-- 3. Wall-clock timeout -> exit 124 naming limit
			local rTo = fixture.exec(fx, "./zn", { "run", "--time", "1", "--", "sh", "-c", "sleep 10" })
			t.expect(rTo.code).toBe(124)
			t.expect(has(rTo.stderr, "wall-clock limit (--time 1 s)")).toBe(true)

			-- 4. Invalid option -> exit 2 naming rule and usage
			local rBad = fixture.exec(fx, "./zn", { "run", "--time", "0", "--", "true" })
			t.expect(rBad.code).toBe(2)
			t.expect(has(rBad.stderr, "--time must be 1..129600")).toBe(true)
			t.expect(has(rBad.stderr, "usage: ./zn run")).toBe(true)

			-- 5. --report writes wall=... cpu=... and unmeasured run appends 14-column measure.tsv
			fs.writeDir(SCRATCH)
			local rep = `{SCRATCH}/rep.txt`
			local rRep = fixture.exec(
				fx,
				"./zn",
				{ "run", "--report", rep, "--time", "20", "--", "true" },
				{ env = { ZN_MEASURED = "" } }
			)
			t.expect(rRep.code).toBe(0)
			t.expect(fs.isFile(rep)).toBe(true)
			t.expect(string.match(fs.readFile(rep), "^wall=%d+%.%d%d%d cpu=%d+%.%d%d%d\n$") ~= nil).toBe(true)

			local measureFile = "measure.tsv"
			local mPath = `{fx}/.cache/{measureFile}`
			t.expect(fs.isFile(mPath)).toBe(true)
			local mLine = trim(fs.readFile(mPath))
			local cols = string.split(mLine, "\t")
			t.expect(#cols).toBe(14)
			t.expect(cols[2]).toBe("run")
			t.expect(cols[3]).toBe("other")
			t.expect(cols[4]).toBe("run")
			t.expect(cols[11]).toBe("tokens,ai")
		end
	)

	it("./zn gate-queue reports empty and live held queues", function()
		local fx = makeFixture("gatequeue")
		fs.writeDir(SCRATCH)
		local emptyDir = `{SCRATCH}/gq-empty`
		local r0 = fixture.exec(fx, "./zn", { "gate-queue" }, {
			env = { ZN_GATE_QUEUE_DIR = emptyDir },
		})
		t.expect(r0.code).toBe(0)
		t.expect(r0.stdout).toBe("no gate is running\n")

		local heldDir = `{SCRATCH}/gq-held`
		fs.writeDir(`{heldDir}/waiting`)
		local upPath = `{SCRATCH}/gq.up`
		local relPath = `{SCRATCH}/gq.rel`
		local donePath = `{SCRATCH}/gq.done`
		local holderScript = table.concat({
			"use Fcntl qw(:flock O_RDWR O_CREAT);",
			"my ($lock, $up, $rel, $done) = @ARGV;",
			"sysopen(my $fh, $lock, O_RDWR|O_CREAT, 0600) or die $!;",
			"flock($fh, LOCK_EX) or die $!;",
			"truncate($fh, 0);",
			'syswrite($fh, "pid=$$\tcheckout=/fixture/parity\tmode=affected\tsince=" . time . "\n");',
			'open(my $u, ">", $up) and close($u);',
			"for (1..300) { last if -e $rel; select(undef, undef, undef, 0.05); }",
			'open(my $d, ">", $done) and close($d);',
		}, " ")
		local holderPath = `{SCRATCH}/holder.pl`
		fs.writeFile(holderPath, holderScript)
		process.exec("sh", {
			"-c",
			`( perl "$1" "$2" "$3" "$4" "$5" ) </dev/null >/dev/null 2>&1 &`,
			"sh",
			holderPath,
			`{heldDir}/lock`,
			upPath,
			relPath,
			donePath,
		})
		t.assert(waitForFile(upPath), "holder did not acquire lock")

		local r1 = fixture.exec(fx, "./zn", { "gate-queue" }, {
			env = { ZN_GATE_QUEUE_DIR = heldDir },
		})
		fs.writeFile(relPath, "go\n")
		t.assert(waitForFile(donePath), "holder did not exit")
		t.expect(r1.code).toBe(0)
		t.expect(has(r1.stdout, "running: pid ")).toBe(true)
		t.expect(has(r1.stdout, "checkout /fixture/parity")).toBe(true)
		t.expect(has(r1.stdout, "mode affected")).toBe(true)

		local r2 = fixture.exec(fx, "./zn", { "gate-queue" }, {
			env = { ZN_GATE_QUEUE_DIR = heldDir },
		})
		t.expect(r2.code).toBe(0)
		t.expect(r2.stdout).toBe("no gate is running\n")
	end)

	it("./zn reap --auto skips silently under repository guards", function()
		local fx = makeFixture("reap-auto")
		-- Removing fence.sh exercises the fail-closed repository guard on both Luau and Go
		if fs.isFile(`{fx}/z-nile/lib/fence.sh`) then
			fs.removeFile(`{fx}/z-nile/lib/fence.sh`)
		end
		local r = fixture.exec(fx, "./zn", { "reap", "--auto" })
		t.expect(r.code).toBe(0)
		t.expect(r.stdout).toBe("")
		t.expect(r.stderr).toBe("")

		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		t.expect(fs.isDir(BASE)).toBe(false)
	end)
end)
