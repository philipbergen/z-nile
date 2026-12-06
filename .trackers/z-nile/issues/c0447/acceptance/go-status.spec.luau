--!strict
-- c0447 AC2: `./zn go-status` prints every engine command marked Luau or Go, the Luau lines left in each of
-- z-nile/engine, z-nile/lib and scripts/, the count of specs reaching engine Luau per spec tree (split into
-- naming and through-helper), and the helpers that still name it.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0447-status.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0447-status`
local REQ = "req" .. "uire"
local AT = "@"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function write(root: string, rel: string, text: string)
	local full = `{root}/{rel}`
	local dir = string.match(full, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(full, text)
end

local function reqSpec(target: string): string
	return "--!strict\nlocal _ = " .. REQ .. '("' .. target .. '")\nreturn {}\n'
end

return t.spec("c0447 go-status command", function(it)
	it(
		"prints commands (Luau/Go), engine Luau line counts, per-tree spec counts, and naming helpers on the real repo",
		function()
			local r = process.exec("bash", { `{TOP}/zn`, "go-status" }, { cwd = TOP })
			t.assert(r.ok, `go-status failed (code {r.code}):\n{r.stderr}{r.stdout}`)
			local out = r.stdout

			-- 1. Every engine command marked Luau or Go
			t.expect(has(out, "Commands")).toBe(true)
			t.expect(string.match(out, "\nversion%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\ninit%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\nlive%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\naudit%s+Luau") ~= nil).toBe(true)
			t.expect(string.match(out, "\nlist%s+Luau") ~= nil).toBe(true)
			t.expect(string.match(out, "\ngo%-status%s+Luau") ~= nil).toBe(true)

			-- 2. Luau lines left in each of z-nile/engine, z-nile/lib, and scripts/
			t.expect(has(out, "Engine Luau lines")).toBe(true)
			t.expect(string.match(out, "z%-nile/engine%s+%d+") ~= nil).toBe(true)
			t.expect(string.match(out, "z%-nile/lib%s+%d+") ~= nil).toBe(true)
			t.expect(string.match(out, "scripts%s+%d+") ~= nil).toBe(true)

			-- 3. Per-tree spec counts split into naming and through-helper
			t.expect(has(out, "Specs reaching engine Luau")).toBe(true)
			t.expect(has(out, "naming")).toBe(true)
			t.expect(has(out, "through-helper")).toBe(true)
			for _, tree in
				{
					"z-nile/tests/tooling",
					"z-nile/tests/acceptance",
					"z-nile/tests/meta",
					"pickman/tests",
					"portal/tests",
					".trackers/z-nile",
				}
			do
				t.expect(has(out, tree)).toBe(true)
			end

			-- 4. Helpers that still name engine Luau
			t.expect(has(out, "Helpers naming engine Luau")).toBe(true)
			for _, helper in
				{
					"z-nile/tests/lib/scanners.luau",
					"z-nile/tests/lib/seal.luau",
					"z-nile/tests/lib/loops.luau",
					"z-nile/tests/lib/fakecli.luau",
					"z-nile/tests/lib/deploylist.luau",
					"z-nile/tests/lib/cachepaths.luau",
					"z-nile/tests/lib/netfix.luau",
				}
			do
				t.expect(has(out, helper)).toBe(true)
			end
		end
	)

	it(
		"reflects real file, helper, spec and command changes in a fixture rather than printing fixed numbers",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			engine.copy(TOP, BASE)
			engine.roots(BASE)
			write(
				BASE,
				".luaurc",
				'{\n  "languageMode": "strict",\n  "aliases": { "tests": "./z-nile/tests", "scripts": "./scripts", "znile": "./z-nile" }\n}\n'
			)
			write(
				BASE,
				"z-nile/.luaurc",
				'{\n  "languageMode": "strict",\n  "aliases": { "tests": "./tests" }\n}\n'
			)
			write(
				BASE,
				"pickman/.luaurc",
				'{\n  "languageMode": "strict",\n  "aliases": { "tests": "./tests", "scripts": "./scripts", "znile": "../z-nile" }\n}\n'
			)
			write(BASE, "z-nile/tests/lib/t.luau", "--!strict\nreturn {}\n")
			write(
				BASE,
				"z-nile/tests/lib/h1.luau",
				"--!strict\nreturn " .. REQ .. '("' .. AT .. 'znile/engine/paths")\n'
			)
			write(BASE, "z-nile/tests/tooling/s-direct.spec.luau", reqSpec(AT .. "znile/engine/paths"))
			write(BASE, "z-nile/tests/tooling/s-helper.spec.luau", reqSpec("@tests/lib/h1"))
			write(BASE, "z-nile/tests/tooling/s-clean.spec.luau", reqSpec("@tests/lib/t"))
			write(BASE, "pickman/scripts/lib/beta.luau", "--!strict\nreturn {}\n")
			write(BASE, "pickman/tests/acceptance/c0064/plan.spec.luau", reqSpec(AT .. "scripts/lib/beta"))
			local init = process.exec("git", { "init", "-q", "-b", "main" }, { cwd = BASE })
			t.assert(init.ok, `git init failed: {init.stderr}`)
			fixture.git(BASE, { "config", "user.name", "c0447" })
			fixture.git(BASE, { "config", "user.email", "c0447@example.invalid" })
			fixture.git(BASE, { "add", "-A" })
			fixture.git(BASE, { "commit", "-q", "-m", "seed" })

			local r = fixture.exec(BASE, "bash", { "./zn", "go-status" }, {
				env = { PICKMAN_PUBLISH = "0" },
			})
			t.assert(r.ok, `fixture go-status failed (code {r.code}):\n{r.stderr}{r.stdout}`)
			local out = r.stdout
			-- z-nile/tests/tooling has 3 specs: 2 reaching (1 naming, 1 through-helper), 1 clean
			local row = string.match(out, "z%-nile/tests/tooling[^\n]*")
			t.assert(row ~= nil, `missing z-nile/tests/tooling row in:\n{out}`)
			t.expect(has(row :: string, "naming=1")).toBe(true)
			t.expect(has(row :: string, "through-helper=1")).toBe(true)
			local pickRow = string.match(out, "pickman/tests[^\n]*")
			t.assert(pickRow ~= nil, `missing pickman/tests row in:\n{out}`)
			t.expect(has(pickRow :: string, "naming=1")).toBe(true)
			t.expect(has(out, "z-nile/tests/lib/h1.luau")).toBe(true)

			fs.removeDir(BASE)
			t.expect(fs.isDir(BASE)).toBe(false)
		end
	)
end)
