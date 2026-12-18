--!strict
-- c0447 AC2: `./zn go-status` prints every engine command marked Luau or Go, the Luau lines left in each of
-- z-nile/engine, z-nile/lib and scripts/, the count of specs reaching engine Luau per spec tree (split into
-- naming and through-helper), and the helpers that still name it.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0447-status.
-- c0524 override: after the cutover the real repository's inventory is 100% Go: every command Go, no Luau line left in
-- z-nile/engine, z-nile/lib or scripts/, no live spec reaching engine Luau and no helper naming it. The fixture brings
-- an engine module of its own, so its counts still follow its files.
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
			-- c0524 override: every command is Go
			t.expect(has(out, "Commands")).toBe(true)
			t.expect(string.match(out, "Commands %(%d+ Go, 0 Luau%)") ~= nil).toBe(true)
			t.expect(string.match(out, "\nversion%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\ninit%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\nlive%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\naudit%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\nlist%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\ngo%-status%s+Go") ~= nil).toBe(true)
			t.expect(string.match(out, "\n[%w%-]+  Luau") == nil).toBe(true)

			-- 2. Luau lines left in each of z-nile/engine, z-nile/lib, and scripts/
			-- c0524 override: none
			t.expect(has(out, "Engine Luau lines")).toBe(true)
			t.expect(string.match(out, "z%-nile/engine%s+0 lines") ~= nil).toBe(true)
			t.expect(string.match(out, "z%-nile/lib%s+0 lines") ~= nil).toBe(true)
			t.expect(string.match(out, "scripts%s+0 lines") ~= nil).toBe(true)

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
				-- c0524 override: no live spec reaches engine Luau (a tracker root's done/ records stay as they were)
				if string.sub(tree, 1, 1) ~= "." then
					local row = string.match(out, "\n" .. string.gsub(tree, "%-", "%%-") .. "%s[^\n]*") or ""
					t.expect(`{tree}: {has(row, "reaching=0 ")}`).toBe(`{tree}: true`)
				end
			end

			-- 4. Helpers that still name engine Luau
			-- c0524 override: none outside a tracker root (an item's acceptance helper or experiment there is its record)
			local section = string.match(out, "Helpers naming engine Luau %(%d+%):\n(.-)\n\n")
				or string.match(out, "Helpers naming engine Luau %(%d+%):\n(.*)$")
			t.assert(section ~= nil, `missing the helpers section in:\n{out}`)
			local live: { string } = {}
			for line in string.gmatch(section :: string, "[^\n]+") do
				local file = string.match(line, "^(%S+):")
				if file and string.sub(file, 1, 1) ~= "." then
					table.insert(live, line)
				end
			end
			t.expect(table.concat(live, "\n")).toBe("")
			for _, helper in
				{
					"z-nile/tests/lib/scanners.luau",
					"z-nile/tests/lib/loops.luau",
					"z-nile/tests/lib/cachepaths.luau",
				}
			do
				t.expect(has(out, helper)).toBe(false)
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
			-- c0524 override: the engine is deleted from the checkout; the fixture brings the module its specs reach,
			-- alone in its folder (a copy of a checkout that still has the old engine drops it first)
			if fs.isDir(`{BASE}/z-nile/engine`) then
				fs.removeDir(`{BASE}/z-nile/engine`)
			end
			write(BASE, "z-nile/engine/paths.luau", "--!strict\nreturn {}\n")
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
			-- c0524 override: the fixture's one engine module is counted
			t.expect(string.match(out, "z%-nile/engine%s+2 lines %(1 files%)") ~= nil).toBe(true)

			fs.removeDir(BASE)
			t.expect(fs.isDir(BASE)).toBe(false)
		end
	)
end)
