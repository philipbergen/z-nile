--!strict
-- c0545 AC1: gatequeue.pl, gatequeue.sh, cmd/gate-queue.luau, gatequeue specs/watch files,
-- `./zn gate-queue`, runtime callers, and exit-75 NOT_STARTED / ac.sh plumbing are removed.
-- Requires only @lune/* and @tests/lib/* (z-design rule for z-nile acceptance specs).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- c0524: the Luau engine is gone, and the Go zn that replaced it is where gate-queue plumbing would live: the non-test
-- Go files under z-nile/go are walked where z-nile/engine's Luau was.
local function walkGo(dir: string, out: { string })
	local entries = fs.readDir(dir)
	table.sort(entries)
	for _, name in entries do
		local p = `{dir}/{name}`
		if fs.isDir(p) then
			walkGo(p, out)
		elseif string.sub(name, -3) == ".go" and string.sub(name, -8) ~= "_test.go" then
			table.insert(out, p)
		end
	end
end

return t.spec("c0545 AC1 gate-queue files, CLI, and callers removed", function(it)
	it("deleted gate-queue implementation, command, spec, and watch files are absent", function()
		local deleted = {
			"z-nile/lib/" .. "gatequeue.pl",
			"z-nile/lib/gatequeue.sh",
			"z-nile/engine/cmd/gate-queue.luau",
			"z-nile/tests/tooling/gatequeue.spec.luau",
			"z-nile/tests/tooling/gatequeue.watch.txt",
			"z-nile/tests/tooling/gatequeue-net.spec.luau",
			"z-nile/tests/tooling/gatequeue-net.watch.txt",
		}
		for _, rel in deleted do
			t.assert(not fs.isFile(`{TOP}/{rel}`), `expected deleted file to be absent: {rel}`)
		end
	end)

	it("./zn --help omits gate-queue and ./zn gate-queue is refused as unknown (exit 1)", function()
		local f = trackerfix.new("c0545-cli", {
			[".trackers/next"] = "issue 1000 alpha-bravo-charlie\nraft 1000 delta-echo-foxtrot\n",
		})
		local help = fixture.exec(f.main, "bash", { "./zn", "--help" })
		t.expect(help.ok).toBe(true)
		t.expect(has(help.stdout, "gate-queue")).toBe(false)

		local removed = fixture.exec(f.main, "bash", { "./zn", "gate-queue" })
		t.expect(removed.ok).toBe(false)
		t.expect(removed.code).toBe(1)
		-- c0524: an unknown command is refused by the Go zn, not the engine's usage banner
		t.expect(has(removed.stdout .. removed.stderr, "unknown command: gate-queue")).toBe(true)
	end)

	it("runtime gate, runner, engine, and helper files hold no gatequeue or NOT_STARTED plumbing", function()
		local targets: { string } = {
			`{TOP}/z-nile/check.sh`,
			`{TOP}/z-nile/tests/run.luau`,
			`{TOP}/z-nile/lib/ac.sh`,
			`{TOP}/z-nile/tests/lib/netfix.luau`,
			`{TOP}/z-nile/tests/lib/restackfix.luau`,
		}
		walkGo(`{TOP}/z-nile/go`, targets)

		local banned = {
			"gatequeue",
			"gate-queue",
			"ZN_GATE_QUEUE",
			"ZN_GATE_WAIT",
			"NOT_STARTED",
			"exitIfNotStarted",
		}
		local leaks: { string } = {}
		for _, abs in targets do
			local rel = string.sub(abs, #TOP + 2)
			local text = fs.readFile(abs)
			for _, tok in banned do
				if has(text, tok) then
					table.insert(leaks, `{rel} still references {tok}`)
				end
			end
		end
		t.expect(table.concat(leaks, "\n")).toBe("")
	end)

	it("z-nile/lib/ac.sh treats an exit-75 check command as a normal failure (exit 1, not 75)", function()
		local ac = process.exec("bash", {
			"-c",
			`cd "{TOP}" && . z-nile/lib/ac.sh; check "AC1: exit75" sh -c 'exit 75'; finish`,
		})
		t.expect(ac.code).toBe(1)
		t.expect(has(ac.stdout, "another gate held the machine")).toBe(false)
	end)
end)
