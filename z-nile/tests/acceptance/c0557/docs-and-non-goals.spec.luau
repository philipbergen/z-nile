--!strict
-- c0557 AC6: z-nile/go-migration.md records Owner Ruling Q3C (2026-12-07) including the c0524 design
-- rework contract (with the spec runner's z-nile/tests/lib/suspend.luau -> z-nile/lib/settings.luau require and the
-- z-nile/tests/lib/graph.luau same-change rule, W3), watch-check passes with updated watch files, every z-nile watch
-- file that names a tests/lib helper requiring one of the five relocated modules names that module too (checked while
-- sequestered, W3), and legacy Luau engine/lib/scripts modules remain intact while z-nile/engine/main.luau exists.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local IS_SEQUESTERED = string.find(debug.info(1, "s"), ".trackers/", 1, true) ~= nil
local LIB = "z-nile/tests/lib/"
local MODULES = { "graph", "testprojects", "testwatch", "testselect", "sealcore" }

-- the tests/lib helpers each tests/lib helper requires by name ("./x" or "@tests/lib/x", plain or through pcall)
local function libRequires(): { [string]: { string } }
	local out: { [string]: { string } } = {}
	for _, entry in fs.readDir(`{TOP}/{LIB}`) do
		local name = string.match(entry, "^([%w_%-]+)%.luau$")
		if name ~= nil then
			local deps: { string } = {}
			local text = fs.readFile(`{TOP}/{LIB}{entry}`)
			for _, pat in { 'require%(%s*"([^"]+)"', 'pcall%(%s*require%s*,%s*"([^"]+)"' } do
				for spec in string.gmatch(text, pat) do
					local dep = string.match(spec, "^%./([%w_%-]+)$")
						or string.match(spec, "^@tests/lib/([%w_%-]+)$")
					if dep ~= nil and fs.isFile(`{TOP}/{LIB}{dep}.luau`) and not table.find(deps, dep) then
						table.insert(deps, dep)
					end
				end
			end
			out[name] = deps
		end
	end
	return out
end

-- does helper `from` require `target`, directly or through other tests/lib helpers?
local function reaches(
	reqs: { [string]: { string } },
	from: string,
	target: string,
	seen: { [string]: boolean }
): boolean
	if seen[from] then
		return false
	end
	seen[from] = true
	local deps: { string } = reqs[from] or {}
	for _, dep in deps do
		if dep == target or reaches(reqs, dep, target, seen) then
			return true
		end
	end
	return false
end

local function runWatchCheck(): process.ExecResult
	local luauScript = `{TOP}/z-nile/watch-check.luau`
	if fs.isFile(luauScript) then
		return process.exec("lune", { "run", `{TOP}/z-nile/watch-check` }, { cwd = TOP })
	end
	return process.exec("bash", { `{TOP}/zn`, "watch-check" }, { cwd = TOP })
end

return t.spec("c0557 AC6 migration ruling, watch-check, and non-goals", function(it)
	it(
		"go-migration.md records Q3C and c0524 rework contract, watch-check passes, and legacy Luau modules stay intact pre-cutover",
		function()
			-- 1. z-nile/go-migration.md records Owner Ruling Q3C (2026-12-07) superseding c0524 Q3A and
			--    explicitly naming the c0524 design rework contract before c0524 ready/execution
			local doc = fs.readFile(`{TOP}/z-nile/go-migration.md`)
			t.expect(string.find(doc, "Q3C", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "c0557", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "c0524", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "white-box", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "rework", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "modelspin", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "overrides-guard", 1, true) ~= nil).toBe(true)
			-- W3 (R0301 final-review-001 F6, F3): the runner's suspension switch still requires z-nile/lib/settings.luau,
			-- and a change to z-nile/lib/graph.luau is made in its copy in the same change until c0524 deletes it
			t.expect(string.find(doc, "z-nile/tests/lib/suspend.luau", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "z-nile/lib/settings.luau", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "z-nile/tests/lib/graph.luau", 1, true) ~= nil).toBe(true)
			t.expect(string.find(doc, "same change", 1, true) ~= nil).toBe(true)

			-- 2. Watch files track relocated graph.luau, testprojects.luau, and (pre-cutover) guard-bash.luau, and watch-check passes
			local archWatch = fs.readFile(`{TOP}/z-nile/tests/meta/architecture.watch.txt`)
			t.expect(string.find(archWatch, "z-nile/tests/lib/graph.luau", 1, true) ~= nil).toBe(true)
			local fenceWatch = fs.readFile(`{TOP}/z-nile/tests/tooling/repo-fence.watch.txt`)
			t.expect(string.find(fenceWatch, "z-nile/tests/lib/testprojects.luau", 1, true) ~= nil).toBe(true)
			if fs.isFile(`{TOP}/z-nile/guard-bash.luau`) then
				local bpWatch = fs.readFile(`{TOP}/z-nile/tests/meta/bound-every-probe.watch.txt`)
				t.expect(string.find(bpWatch, "z-nile/guard-bash.luau", 1, true) ~= nil).toBe(true)
			end
			local wc = runWatchCheck()
			t.assert(wc.ok, `watch-check failed ({wc.code}):\n{wc.stderr}{wc.stdout}`)

			-- 2b. W3 (R0301 final-review-001 F4): the selector reads watch files and does not follow requires, so each
			--     relocated module joins every z-nile watch file that names a tests/lib helper requiring it, directly or
			--     through other helpers. The helpers' requires are read whole; the rule is checked on this layer's tree
			--     (while sequestered): later layers' watch files are written by ./zn finish under its own rule.
			local reqs = libRequires()
			local reach: { [string]: { string } } = {}
			for _, m in MODULES do
				local list: { string } = {}
				for helper in reqs do
					if helper ~= m and reaches(reqs, helper, m, {}) then
						table.insert(list, helper)
					end
				end
				table.sort(list)
				reach[m] = list
			end
			for _, pair in
				{
					{ "sealcore", "seal" },
					{ "sealcore", "trackerfix" },
					{ "graph", "place" },
					{ "graph", "home" },
					{ "testprojects", "cachepaths" },
					{ "testwatch", "speccache" },
					{ "testselect", "speccache" },
				}
			do
				t.expect(`{pair[2]} reaches {pair[1]}: {table.find(reach[pair[1]], pair[2]) ~= nil}`)
					.toBe(`{pair[2]} reaches {pair[1]}: true`)
			end
			if IS_SEQUESTERED then
				local ls = process.exec(
					"git",
					{ "ls-files", "--cached", "--others", "--exclude-standard", "--", "z-nile/tests" },
					{ cwd = TOP }
				)
				t.assert(ls.ok, `git ls-files failed: {ls.stderr}`)
				local missing: { string } = {}
				local namingHelper = 0
				for rel in string.gmatch(ls.stdout, "[^\n]+") do
					local isWatch = string.sub(rel, -10) == ".watch.txt"
						or string.sub(rel, -10) == "/watch.txt"
					if isWatch and fs.isFile(`{TOP}/{rel}`) then
						local lines: { [string]: boolean } = {}
						for line in string.gmatch(fs.readFile(`{TOP}/{rel}`), "[^\n]+") do
							lines[line] = true
						end
						if lines[`{LIB}trackerfix.luau`] then
							namingHelper += 1
						end
						for _, m in MODULES do
							if not lines[`{LIB}{m}.luau`] then
								for _, helper in reach[m] do
									if lines[`{LIB}{helper}.luau`] then
										table.insert(missing, `{rel}: {LIB}{m}.luau (through {helper}.luau)`)
										break
									end
								end
							end
						end
					end
				end
				t.expect(namingHelper > 0).toBe(true)
				table.sort(missing)
				t.expect(missing).toEqual({})
			end

			-- 3. Non-goal fence (gated on legacy engine still existing so this spec stays green after c0524)
			local legacyMain = `{TOP}/z-nile/` .. `engine/` .. "main.luau"
			if fs.isFile(legacyMain) then
				for _, rel in
					{
						"z-nile/lib/graph.luau",
						"z-nile/lib/select.luau",
						"z-nile/lib/watch.luau",
						"z-nile/lib/cpulimit.luau",
						"z-nile/lib/sh.luau",
						"scripts/tracker/store.luau",
					}
				do
					t.expect(`{rel} exists: {fs.isFile(`{TOP}/{rel}`)}`).toBe(`{rel} exists: true`)
				end
			end
		end
	)
end)
