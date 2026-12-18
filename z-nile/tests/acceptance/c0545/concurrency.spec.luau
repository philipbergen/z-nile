--!strict
-- c0545 AC2: concurrent outermost tests/run invocations across separate checkouts overlap without
-- serializing on any machine-wide lock, while z-nile/lib/kzone.sh remains wired in z-nile/check.sh.
-- Requires only @lune/* and @tests/lib/* (z-design rule for z-nile acceptance specs).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REQ = "req" .. "uire"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function copyRunner(dest: string)
	fs.writeDir(`{dest}/z-nile/tests`)
	local cpRun = process.exec("cp", { "-R", `{TOP}/z-nile/tests/run.luau`, `{dest}/z-nile/tests/run.luau` })
	if not cpRun.ok then
		error(`cp run.luau failed: {cpRun.stderr}`)
	end
	local cpLib = process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{dest}/z-nile/tests/lib` })
	if not cpLib.ok then
		error(`cp tests/lib failed: {cpLib.stderr}`)
	end
	fs.writeFile(`{dest}/.luaurc`, fs.readFile(`{TOP}/.luaurc`))
	fs.writeFile(`{dest}/z-nile/.luaurc`, fs.readFile(`{TOP}/z-nile/.luaurc`))
end

local function probeSpec(mine: string, peer: string): string
	return table.concat({
		"--!strict",
		`local fs = {REQ}("@lune/fs")`,
		`local t = {REQ}("@tests/lib/t")`,
		`local task = {REQ}("@lune/task")`,
		'return t.spec("c0545 rendezvous", function(it)',
		'\tit("overlaps with sibling runner", function()',
		`\t\tfs.writeFile("{mine}", "here\\n")`,
		"\t\tlocal sawPeer = false",
		"\t\tfor _ = 1, 1200 do",
		`\t\t\tif fs.isFile("{peer}") then`,
		"\t\t\t\tsawPeer = true",
		"\t\t\t\tbreak",
		"\t\t\tend",
		"\t\t\ttask.wait(0.05)",
		"\t\tend",
		"\t\tt.expect(sawPeer).toBe(true)",
		"\tend)",
		"end)",
	}, "\n") .. "\n"
end

return t.spec("c0545 AC2 concurrent spec runs and preserved kzone guard", function(it)
	it("two outermost tests/run invocations in separate checkouts overlap without taking a lock", function()
		local fA = trackerfix.new("c0545-conc-a")
		local fB = trackerfix.new("c0545-conc-b")
		copyRunner(fA.main)
		copyRunner(fB.main)

		local rv = `{fA.base}/rv`
		local qdir = `{fA.base}/qdir`
		fs.writeDir(rv)
		fs.writeDir(qdir)

		fs.writeDir(`{fA.main}/z-nile/tests/probe`)
		fs.writeDir(`{fB.main}/z-nile/tests/probe`)
		fs.writeFile(`{fA.main}/z-nile/tests/probe/a.spec.luau`, probeSpec(`{rv}/a.in`, `{rv}/b.in`))
		fs.writeFile(`{fB.main}/z-nile/tests/probe/b.spec.luau`, probeSpec(`{rv}/b.in`, `{rv}/a.in`))

		local resA: process.ExecResult? = nil
		local resB: process.ExecResult? = nil
		local envVars = {
			ZN_MEASURED = "",
			ZN_GATE_QUEUE = "",
			ZN_GATE_QUEUE_DIR = qdir,
			ZN_GATE_WAIT = "2",
			ZN_SPEC_CACHE = "off",
		}
		task.spawn(function()
			resA = process.exec("lune", { "run", "tests/run", "--", "tests/probe/a.spec.luau" }, {
				cwd = `{fA.main}/z-nile`,
				env = envVars,
			})
		end)
		task.spawn(function()
			resB = process.exec("lune", { "run", "tests/run", "--", "tests/probe/b.spec.luau" }, {
				cwd = `{fB.main}/z-nile`,
				env = envVars,
			})
		end)
		for _ = 1, 3600 do
			if resA ~= nil and resB ~= nil then
				break
			end
			task.wait(0.05)
		end
		t.assert(resA ~= nil and resB ~= nil, "concurrent tests/run processes did not complete in time")
		local a = resA :: process.ExecResult
		local b = resB :: process.ExecResult
		t.expect(a.code).toBe(0)
		t.expect(b.code).toBe(0)
		t.expect(has(a.stdout .. a.stderr, "waiting for another gate")).toBe(false)
		t.expect(has(b.stdout .. b.stderr, "waiting for another gate")).toBe(false)
		t.expect(has(a.stdout .. a.stderr, "ZN_GATE_QUEUE")).toBe(false)
		t.expect(has(b.stdout .. b.stderr, "ZN_GATE_QUEUE")).toBe(false)
		t.expect(fs.isFile(`{qdir}/lock`)).toBe(false)
	end)

	it(
		"z-nile/check.sh keeps kzone.sh refusal at 10,000,000 before bounded.pl and skips it for --plan",
		function()
			local f = trackerfix.new("c0545-kzone")
			local bin = `{f.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(
				`{bin}/zprint`,
				'#!/bin/sh\necho "zone name elem cur max cur max cur alloc alloc"\necho "data.kalloc.1024 1024 0K 0K 0 0 10000000 0K 0"\n'
			)
			process.exec("chmod", { "+x", `{bin}/zprint` })
			fs.writeFile(`{f.main}/z-nile/check.sh`, fs.readFile(`{TOP}/z-nile/check.sh`))
			fs.writeFile(`{f.main}/z-nile/lib/kzone.sh`, fs.readFile(`{TOP}/z-nile/lib/kzone.sh`))

			local kEnv = {
				PATH = `{bin}:{process.env.PATH or ""}`,
				ZN_MEASURED = "",
			}
			local refused = process.exec("bash", { "z-nile/check.sh", "--static" }, {
				cwd = f.main,
				env = kEnv,
			})
			t.expect(refused.code).toBe(1)
			t.expect(has(refused.stderr, "10000000")).toBe(true)
			t.expect(has(refused.stderr, "reboot")).toBe(true)

			local planOk = process.exec("bash", { "z-nile/check.sh", "--plan" }, {
				cwd = f.main,
				env = kEnv,
			})
			t.expect(planOk.code).toBe(0)

			local checkText = fs.readFile(`{TOP}/z-nile/check.sh`)
			local outer = string.find(checkText, 'if [[ -z "${ZN_MEASURED:-}" ]]; then', 1, true)
			local guard = string.find(checkText, "kzone_guard || exit 1", 1, true)
			-- c0524: the bounded run is the Go ./zn run, where it was z-nile/lib's bounded.pl
			local bounded = string.find(checkText, 'zn" run --time 3600', 1, true)
			t.expect(outer ~= nil and guard ~= nil and bounded ~= nil).toBe(true)
			t.expect((outer :: number) < (guard :: number) and (guard :: number) < (bounded :: number))
				.toBe(true)
			-- R1: the outermost block runs the bounded gate directly after the guard, with nothing between them.
			-- The bounded line is the pinned form, or the same form with --own-status before or after --time 3600.
			local function outerBlock(boundedLine: string): string
				return table.concat({
					'  if [[ "$mode" != plan ]]; then',
					'    . "$root/z-nile/lib/kzone.sh"',
					"    kzone_guard || exit 1",
					"  fi",
					"  set +e",
					"  " .. boundedLine,
					"  code=$?",
					"  set -e",
					'  exit "$code"',
				}, "\n")
			end
			local pinned = '"$root/zn" run --time 3600 -- env -u ZN_VACUOUS_PARENT ZN_MEASURED=1 "$0" "$@"'
			local ownAfter =
				'"$root/zn" run --time 3600 --own-status -- env -u ZN_VACUOUS_PARENT ZN_MEASURED=1 "$0" "$@"'
			local ownBefore =
				'"$root/zn" run --own-status --time 3600 -- env -u ZN_VACUOUS_PARENT ZN_MEASURED=1 "$0" "$@"'
			local accepted = false
			for _, variant in { pinned, ownAfter, ownBefore } do
				if has(checkText, outerBlock(variant)) then
					accepted = true
				end
			end
			t.assert(
				accepted,
				"z-nile/check.sh's outermost block is not the guard followed by the direct bounded run"
			)
		end
	)
end)
