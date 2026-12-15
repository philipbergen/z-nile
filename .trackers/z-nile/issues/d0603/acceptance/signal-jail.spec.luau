--!strict
-- d0603 AC1: pickman_signal_jail in z-nile/lib/fence.sh validates CLI flags, detects an
-- already-confining outer sandbox, refuses --require on non-macOS without running the command,
-- runs non---require on non-macOS with PICKMAN_SIGNAL_JAIL=none, and verifies fence.luau's
-- signal rule, run.luau's enter() call, checkout containment and sibling-home forwarding, and
-- peeled env/flag safety before delegating bare, env-prefixed, or sibling-home lune run tests/run.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function homeDir(): string
	return fixture.physical(".") :: string
end

local function fresh(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("d0603 AC1 pickman_signal_jail contract", function(it)
	it("rejects invalid flags and missing command with exit 2", function()
		local fenceSh = `{TOP}/z-nile/lib/fence.sh`
		local missing = process.exec("bash", {
			"-c",
			'source "$1" && pickman_signal_jail --require',
			"_",
			fenceSh,
		})
		t.expect(missing.code).toBe(2)
		t.expect(has(missing.stderr, "pickman_signal_jail")).toBe(true)

		local unknown = process.exec("bash", {
			"-c",
			'source "$1" && pickman_signal_jail --bogus-flag -- /usr/bin/true',
			"_",
			fenceSh,
		})
		t.expect(unknown.code).toBe(2)
		t.expect(has(unknown.stderr, "pickman_signal_jail")).toBe(true)
	end)

	it("enforces --require refusal on non-macOS and allows unjailed fallback without --require", function()
		local base = fresh(`{homeDir()}/.cache/d0603-jail/nonmacos`)
		local fakeBin = `{base}/bin`
		fs.writeDir(fakeBin)
		fs.writeFile(`{fakeBin}/uname`, "#!/bin/sh\necho Linux\n")
		t.expect(process.exec("chmod", { "+x", `{fakeBin}/uname` }).ok).toBe(true)

		local marker = `{base}/ran`
		local env = (table.clone(process.env) :: any) :: { [string]: string }
		env.PATH = `{fakeBin}:{process.env.PATH or "/usr/bin:/bin"}`

		local req = process.exec("bash", {
			"-c",
			'source "$1" && pickman_signal_jail --require -- /bin/sh -c \'touch "$1"\' _ "$2"',
			"_",
			`{TOP}/z-nile/lib/fence.sh`,
			marker,
		}, { env = env })
		t.expect(req.ok).toBe(false)
		t.expect(has(req.stderr, "signal confinement")).toBe(true)
		t.expect(fs.isFile(marker)).toBe(false)

		local fallback = process.exec("bash", {
			"-c",
			'source "$1" && pickman_signal_jail -- /bin/sh -c \'printf "%s" "$PICKMAN_SIGNAL_JAIL"\'',
			"_",
			`{TOP}/z-nile/lib/fence.sh`,
		}, { env = env })
		t.expect(fallback.ok).toBe(true)
		t.expect(fallback.stdout).toBe("none")
		t.expect(has(fallback.stderr, "static AST check")).toBe(true)
	end)

	it("detects outer signal-confining sandbox when already jailed", function()
		if process.os ~= "macos" then
			t.assert(true, "macOS-only outer sandbox check")
			return
		end
		local r = process.exec("bash", {
			"-c",
			'source "$1" && pickman_signal_jail --require -- /bin/sh -c \'printf "%s" "$PICKMAN_SIGNAL_JAIL"\'',
			"_",
			`{TOP}/z-nile/lib/fence.sh`,
		})
		t.assert(r.ok, `pickman_signal_jail inside tests/run failed ({r.code}): {r.stderr}`)
		t.expect(r.stdout).toBe("outer-sandbox")
	end)

	it(
		"enforces lune run tests/run delegation guards for fence.luau, run.luau enter(), sibling-home forwarding, env flags, and PICKMAN_TEST_FENCE while allowing intact bare, env-prefixed, and sibling-home runs",
		function()
			if process.os ~= "macos" then
				t.assert(true, "macOS-only delegation check")
				return
			end
			local base = fresh(`{homeDir()}/.cache/d0603-jail/delegate`)
			local home = `{base}/z-nile`
			local sibling = `{base}/pickman`
			fs.writeDir(`{home}/lib`)
			fs.writeDir(`{home}/tests/lib`)
			fs.writeDir(`{sibling}/tests`)
			t.expect(process.exec("cp", { `{TOP}/z-nile/lib/fence.sh`, `{home}/lib/fence.sh` }).ok).toBe(true)

			local goodFence =
				'--!strict\nlocal _a = "(deny signal (with no-log))"\nlocal _b = "(allow signal (target same-sandbox))"\nreturn {}\n'
			local badFence = "--!strict\nreturn {}\n"
			local goodRun = "--!strict\n" .. "req" .. 'uire("./lib/fence").enter()\n'
			local badRun = "--!strict\nreturn {}\n"
			local goodSiblingRun = "--!strict\nreturn " .. "req" .. 'uire("../../z-nile/tests/run")\n'
			local badSiblingRun = "--!strict\nreturn {}\n"

			local fakeBin = `{base}/bin`
			fs.writeDir(fakeBin)
			local marker = `{base}/lune-ran`
			fs.writeFile(`{fakeBin}/lune`, `#!/bin/sh\necho "$PICKMAN_SIGNAL_JAIL" > "{marker}"\nexit 0\n`)
			t.expect(process.exec("chmod", { "+x", `{fakeBin}/lune` }).ok).toBe(true)

			local env = (table.clone(process.env) :: any) :: { [string]: string }
			env.PATH = `{fakeBin}:{process.env.PATH or "/usr/bin:/bin"}`

			local function runJailIn(cwd: string, cmdArgs: string)
				if fs.isFile(marker) then
					fs.removeFile(marker)
				end
				return process.exec("bash", {
					"-c",
					`source "$1" && pickman_signal_jail --require -- {cmdArgs}`,
					"_",
					`{home}/lib/fence.sh`,
				}, { cwd = cwd, env = env })
			end

			local function runJail(cmdArgs: string)
				return runJailIn(home, cmdArgs)
			end

			-- 1. Missing signal rule in fence.luau -> refused, fake lune never runs
			fs.writeFile(`{home}/tests/lib/fence.luau`, badFence)
			fs.writeFile(`{home}/tests/run.luau`, goodRun)
			local r1 = runJail("lune run tests/run -- tests/x.spec.luau")
			t.expect(r1.ok).toBe(false)
			t.expect(fs.isFile(marker)).toBe(false)

			-- 2. Missing require("./lib/fence").enter() in run.luau -> refused, fake lune never runs
			fs.writeFile(`{home}/tests/lib/fence.luau`, goodFence)
			fs.writeFile(`{home}/tests/run.luau`, badRun)
			local r2 = runJail("lune run tests/run -- tests/x.spec.luau")
			t.expect(r2.ok).toBe(false)
			t.expect(fs.isFile(marker)).toBe(false)

			-- 3. Peeled env flag (-u) -> refused
			fs.writeFile(`{home}/tests/run.luau`, goodRun)
			local r3 = runJail("env -u ZN_FOO lune run tests/run -- tests/x.spec.luau")
			t.expect(r3.ok).toBe(false)
			t.expect(fs.isFile(marker)).toBe(false)

			-- 4. Peeled PICKMAN_TEST_FENCE=... -> refused
			local r4 = runJail("env PICKMAN_TEST_FENCE=/tmp lune run tests/run -- tests/x.spec.luau")
			t.expect(r4.ok).toBe(false)
			t.expect(fs.isFile(marker)).toBe(false)

			-- 5. Intact bare `lune run tests/run` -> allowed and runs fake lune
			local r5 = runJail("lune run tests/run -- tests/x.spec.luau")
			t.assert(r5.ok, `intact bare lune run tests/run failed ({r5.code}): {r5.stderr}`)
			t.expect(fs.isFile(marker)).toBe(true)

			-- 6. Intact env-prefixed `env ZN_LUAU_SPECS=run lune run tests/run` -> allowed and runs fake lune
			local r6 = runJail("env ZN_LUAU_SPECS=run lune run tests/run -- tests/x.spec.luau")
			t.assert(r6.ok, `intact env-prefixed lune run tests/run failed ({r6.code}): {r6.stderr}`)
			t.expect(fs.isFile(marker)).toBe(true)

			-- 7. Sibling home tests/run.luau missing z-nile/tests/run forwarding -> refused
			fs.writeFile(`{sibling}/tests/run.luau`, badSiblingRun)
			local r7 = runJailIn(sibling, "lune run tests/run -- tests/x.spec.luau")
			t.expect(r7.ok).toBe(false)
			t.expect(fs.isFile(marker)).toBe(false)

			-- 8. Intact sibling home tests/run.luau forwarding to z-nile/tests/run -> allowed
			fs.writeFile(`{sibling}/tests/run.luau`, goodSiblingRun)
			local r8 = runJailIn(sibling, "lune run tests/run -- tests/x.spec.luau")
			t.assert(r8.ok, `intact sibling-home lune run tests/run failed ({r8.code}): {r8.stderr}`)
			t.expect(fs.isFile(marker)).toBe(true)
		end
	)
end)
