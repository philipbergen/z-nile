--!strict
-- c0557 AC6: z-nile/go-migration.md records Owner Ruling Q3C (2026-12-07) including the c0524 design
-- rework contract, watch-check passes with updated watch files, and legacy Luau engine/lib/scripts
-- modules remain intact while z-nile/engine/main.luau exists.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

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
