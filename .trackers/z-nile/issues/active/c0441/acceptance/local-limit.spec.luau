--!strict
-- c0441 AC2: gate check fails when any file under z-nile/engine/ (recursively, including cmd/) has > 150
-- lines starting with `local`, names the file and its count, passes at 150, ignores indented locals,
-- fails closed on an empty/missing dir, runs in z-nile/check.sh, and is allowed bare by guard-bash.
-- Requires only @tests/lib/* and @lune/* (z-design rule for z-nile acceptance specs).
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HOME = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HOME}/.cache/c0441-limit`

local function makeFile(topLocals: number, indentedLocals: number): string
	local lines: { string } = { "--!strict" }
	for i = 1, topLocals do
		table.insert(lines, `local v{i} = {i}`)
	end
	if indentedLocals > 0 then
		table.insert(lines, "local function f()")
		for i = 1, indentedLocals do
			table.insert(lines, `\tlocal iv{i} = {i}`)
		end
		table.insert(lines, "\treturn 1")
		table.insert(lines, "end")
	end
	table.insert(lines, "return 1")
	return table.concat(lines, "\n") .. "\n"
end

local function runLimit(args: { string }): process.ExecResult
	local argv = { "run", "z-nile/local-limit", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("lune", argv, { cwd = TOP })
end

return t.spec("c0441 engine local-line gate check", function(it)
	it("passes on the real z-nile/engine/ directory", function()
		local r = runLimit({})
		t.expect(r.ok).toBe(true)
		t.expect(r.stdout).toBe("")
		t.expect(r.stderr).toBe("")
	end)

	it(
		"accepts 150 ^local lines and indented locals, and rejects 151 in nested cmd/ naming file and count",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			local okDir = `{BASE}/ok`
			fs.writeDir(`{okDir}/cmd`)
			fs.writeFile(`{okDir}/at-bound.luau`, makeFile(150, 0))
			fs.writeFile(`{okDir}/cmd/indented.luau`, makeFile(10, 200))
			local pass = runLimit({ "--dir", okDir })
			t.expect(pass.ok).toBe(true)

			-- Off-by-one above the bound, inside nested cmd/
			local overFile = `{okDir}/cmd/over.luau`
			fs.writeFile(overFile, makeFile(151, 0))
			local fail = runLimit({ "--dir", okDir })
			t.expect(fail.ok).toBe(false)
			t.expect(fail.code).toBe(1)
			local msg = fail.stderr .. fail.stdout
			t.expect(string.find(msg, "cmd/over.luau", 1, true) ~= nil).toBe(true)
			t.expect(string.find(msg, "151", 1, true) ~= nil).toBe(true)
			t.expect(string.find(msg, "150", 1, true) ~= nil).toBe(true)
			t.expect((string.find(msg, "at-bound.luau", 1, true))).toBe(nil)
		end
	)

	it("fails closed on a missing or empty directory (no vacuous pass)", function()
		local emptyDir = `{BASE}/empty`
		fs.writeDir(emptyDir)
		local emptyRes = runLimit({ "--dir", emptyDir })
		t.expect(emptyRes.ok).toBe(false)
		t.expect(emptyRes.code).toBe(2)

		local missingRes = runLimit({ "--dir", `{BASE}/does-not-exist` })
		t.expect(missingRes.ok).toBe(false)
		t.expect(missingRes.code).toBe(2)
	end)

	it(
		"is wired into z-nile/check.sh for z-nile (not pickman), guards new engine files on --affected, joins light.PROTECTED, and is allowed bare by guard-bash",
		function()
			local zPlan = process.exec(
				"bash",
				{ "z-nile/check.sh", "--plan", "--project", "z-nile" },
				{ cwd = TOP }
			)
			t.expect(zPlan.ok).toBe(true)
			t.expect(string.find(zPlan.stdout, "engine locals: z-nile/engine", 1, true) ~= nil).toBe(true)

			local pPlan = process.exec(
				"bash",
				{ "z-nile/check.sh", "--plan", "--project", "pickman" },
				{ cwd = TOP }
			)
			t.expect(pPlan.ok).toBe(true)
			t.expect((string.find(pPlan.stdout, "engine locals:", 1, true))).toBe(nil)

			local checkSh = fs.readFile(`{TOP}/z-nile/check.sh`)
			t.expect(string.find(checkSh, "lune run z-nile/local-limit", 1, true) ~= nil).toBe(true)
			-- F1: brand-new engine files with no existing watch entry still run whole-engine guards on --affected
			local c0077 = renamed.id("c0077")
			t.expect(string.find(checkSh, "--touches z-nile/engine", 1, true) ~= nil).toBe(true)
			t.expect(string.find(checkSh, "tests/tooling/repo-fence.spec.luau", 1, true) ~= nil).toBe(true)
			t.expect(
				string.find(checkSh, `tests/{"acceptance"}/{c0077}/cache-paths.spec.luau`, 1, true) ~= nil
			)
				.toBe(true)
			t.expect(string.find(checkSh, "tests/meta/architecture.spec.luau", 1, true) ~= nil).toBe(true)
			t.expect(string.find(checkSh, "tests/meta/scanning-loops.spec.luau", 1, true) ~= nil).toBe(true)

			-- F6: new gate/trace/rewrite modules and extracted guard modules are protected from the light path
			local lightText = fs.readFile(`{TOP}/z-nile/engine/light.luau`)
			for _, protectedPath in
				{
					"z-nile/local-limit.luau",
					"z-nile/watch-trace.luau",
					"z-nile/lib/locallimit.luau",
					"z-nile/lib/watchrewrite.luau",
					"z-nile/engine/spectrace.luau",
					"z-nile/engine/gitroot.luau",
					"z-nile/engine/guard.luau",
					"z-nile/engine/mainguards.luau",
					"z-nile/engine/guesscheck.luau",
				}
			do
				t.expect(string.find(lightText, `"{protectedPath}"`, 1, true) ~= nil).toBe(true)
			end

			-- guard-bash accepts bare `lune run z-nile/local-limit`
			local payload = serde.encode("json" :: "json", {
				tool_name = "Bash",
				tool_input = { command = "lune run z-nile/local-limit" },
			})
			local hook = process.exec("lune", { "run", "z-nile/guard-bash" }, {
				cwd = TOP,
				stdio = { stdin = payload },
			})
			t.expect(hook.ok).toBe(true)
			t.expect((string.find(hook.stdout .. hook.stderr, "deny", 1, true))).toBe(nil)
		end
	)

	it("cleans up", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		t.expect(fs.isDir(BASE)).toBe(false)
	end)
end)
