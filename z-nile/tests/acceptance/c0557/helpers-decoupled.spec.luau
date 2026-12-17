--!strict
-- c0557 AC3: All 11 decoupled shared z-nile/tests/lib helpers, all 7 <game>/tests/lib/place.luau
-- wrappers, and all 11 permanent Luau guard/runner specs under z-nile/tests/ are decoupled from
-- Engine Luau; cachepaths.luau and loops.luau contain zero Engine Luau requires; and speccache,
-- deploylist, netfix, seal (idempotency plus verified against real `./zn approve --check` with
-- risk/guesses/specs/canonCheck), and fakecli (both spend.md and spend.d/*.tsv) preserve exact
-- runtime behavior.
local deploylist = require("@tests/lib/deploylist")
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local netfix: any = require("@tests/lib/netfix")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local speccache = require("@tests/lib/speccache")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local AT = "@"
local FORBIDDEN_REQS = {
	AT .. "znile/" .. "engine/",
	AT .. "znile/" .. "lib/",
	AT .. "scripts/",
	"../../lib/graph",
	"../../../scripts/lib/graph",
}

-- Strips inline `--` and block `--[=[...]=]` Luau comments while keeping string literals intact (zero while loops).
local function stripLuauComments(src: string): string
	local out: { string } = {}
	local i = 1
	local n = #src
	for _ = 1, n do
		if i > n then
			break
		end
		local b = string.byte(src, i)
		if b == 45 and string.byte(src, i + 1) == 45 then
			local eq = string.match(src, "^%[(=*)%[", i + 2)
			if eq ~= nil then
				local _, closeEnd = string.find(src, "]" .. eq .. "]", i + 4 + #eq, true)
				i = if closeEnd then closeEnd + 1 else n + 1
			else
				local nl = string.find(src, "\n", i + 2, true)
				if nl then
					table.insert(out, "\n")
					i = nl + 1
				else
					i = n + 1
				end
			end
		elseif b == 91 then
			local eq = string.match(src, "^%[(=*)%[", i)
			if eq ~= nil then
				local _, closeEnd = string.find(src, "]" .. eq .. "]", i + 2 + #eq, true)
				local stop = closeEnd or n
				table.insert(out, string.sub(src, i, stop))
				i = stop + 1
			else
				table.insert(out, "[")
				i += 1
			end
		elseif b == 34 or b == 39 or b == 96 then
			local j = i + 1
			for _ = j, n do
				if j > n then
					break
				end
				local c = string.byte(src, j)
				if c == 92 then
					j += 2
				elseif c == b then
					j += 1
					break
				else
					j += 1
				end
			end
			table.insert(out, string.sub(src, i, math.min(j - 1, n)))
			i = j
		else
			table.insert(out, string.sub(src, i, i))
			i += 1
		end
	end
	return table.concat(out)
end

return t.spec("c0557 AC3 shared helpers and permanent guard specs decoupled", function(it)
	it(
		"all shared z-nile/tests/lib helpers and permanent Luau guard specs are decoupled and preserve runtime behavior",
		function()
			-- 0. Self-check comment stripper preserves `--` inside strings while stripping inline/block comments
			local sample =
				`local a = "x -- {AT}scripts/keep"\nlocal b = 1 -- {AT}scripts/drop\n--[=[ {AT}scripts/block ]=] local c = 2`
			local sampleOut = stripLuauComments(sample)
			t.expect(string.find(sampleOut, AT .. "scripts/keep", 1, true) ~= nil).toBe(true)
			t.expect(string.find(sampleOut, AT .. "scripts/drop", 1, true) == nil).toBe(true)
			t.expect(string.find(sampleOut, AT .. "scripts/block", 1, true) == nil).toBe(true)

			-- 1. go-status reports none of the 11 decoupled shared helpers or 7 game place wrappers
			local st = process.exec("bash", { `{TOP}/zn`, "go-status" }, { cwd = TOP })
			t.assert(st.ok, `go-status failed ({st.code}):\n{st.stderr}{st.stdout}`)
			local helperStart = string.find(st.stdout, "Helpers naming engine Luau", 1, true)
			local helperSection = if helperStart then string.sub(st.stdout, helperStart) else ""
			local mustBeClean = {
				"z-nile/tests/lib/place.luau:",
				"z-nile/tests/lib/home.luau:",
				"z-nile/tests/lib/homespec.luau:",
				"z-nile/tests/lib/placespec.luau:",
				"z-nile/tests/lib/speccache.luau:",
				"z-nile/tests/lib/deploylist.luau:",
				"z-nile/tests/lib/netfix.luau:",
				"z-nile/tests/lib/seal.luau:",
				"z-nile/tests/lib/trackerfix.luau:",
				"z-nile/tests/lib/restackfix.luau:",
				"z-nile/tests/lib/fakecli.luau:",
				"pickman/tests/lib/place.luau:",
				"portal/tests/lib/place.luau:",
				"arcade/tests/lib/place.luau:",
				"snake/tests/lib/place.luau:",
				"invaders/tests/lib/place.luau:",
				"asteroids/tests/lib/place.luau:",
				"artillery/tests/lib/place.luau:",
			}
			for _, marker in mustBeClean do
				t.expect(`{marker} still listed: {string.find(helperSection, marker, 1, true) ~= nil}`)
					.toBe(`{marker} still listed: false`)
			end

			-- 2. Shared helpers AND the 11 permanent Luau guard/runner specs have zero forbidden imports in code
			local checkSources = {
				"z-nile/tests/lib/place.luau",
				"z-nile/tests/lib/home.luau",
				"z-nile/tests/lib/speccache.luau",
				"z-nile/tests/lib/deploylist.luau",
				"z-nile/tests/lib/netfix.luau",
				"z-nile/tests/lib/seal.luau",
				"z-nile/tests/lib/fakecli.luau",
				"z-nile/tests/lib/cachepaths.luau",
				"z-nile/tests/lib/loops.luau",
				"z-nile/tests/acceptance/c0049/spec-isolation.spec.luau",
				"z-nile/tests/acceptance/c0184/docs.spec.luau",
				"z-nile/tests/acceptance/c0184/homes.spec.luau",
				"z-nile/tests/acceptance/c0185/graph.spec.luau",
				"z-nile/tests/acceptance/c0185/library.spec.luau",
				"z-nile/tests/acceptance/c0185/place.spec.luau",
				"z-nile/tests/acceptance/c0246/paths.spec.luau",
				"z-nile/tests/tooling/affected.spec.luau",
				"z-nile/tests/tooling/game-roots.spec.luau",
				"z-nile/tests/tooling/home-rojo-failclosed.spec.luau",
				"z-nile/tests/tooling/repo-fence.spec.luau",
			}
			for _, rel in checkSources do
				local codeOnly = stripLuauComments(fs.readFile(`{TOP}/{rel}`))
				for _, bad in FORBIDDEN_REQS do
					t.expect(`{rel} names {bad}: {string.find(codeOnly, bad, 1, true) ~= nil}`)
						.toBe(`{rel} names {bad}: false`)
				end
			end

			-- 3. deploylist.ignored reads the live registry without @znile/engine/projects
			local ignored = deploylist.ignored(TOP)
			t.expect(table.find(ignored, ".trackers/z-nile/**") ~= nil).toBe(true)
			t.expect(table.find(ignored, ".trackers/pickman/**") ~= nil).toBe(true)
			t.expect(ignored[#ignored]).toBe(".trackers/next")

			-- 4. netfix exports SPEC_DEFAULT = 1200 and fail-closed cpuLimitOk boundary behavior
			t.expect(netfix.SPEC_DEFAULT).toBe(1200)
			t.expect(netfix.cpuLimitOk("unlimited", 1200)).toBe(true)
			t.expect(netfix.cpuLimitOk("1200", 1200)).toBe(true)
			t.expect(netfix.cpuLimitOk("1800", 1200)).toBe(true)
			t.expect(netfix.cpuLimitOk("1199", 1200)).toBe(false)
			t.expect(netfix.cpuLimitOk("", 1200)).toBe(false)
			t.expect(netfix.cpuLimitOk("abc", 1200)).toBe(false)
			t.expect(netfix.cpuLimitOk("-1", 1200)).toBe(false)

			-- 5. speccache.parseInputs and speccache.readWatch work cleanly (positive + fail-closed)
			local inputs, ierr =
				speccache.parseInputs("tests/x.spec.luau\t*\n", "z-nile/", { ".trackers/z-nile" })
			t.expect(ierr).toBe(nil)
			t.expect((inputs :: any)["z-nile/tests/x.spec.luau"]).toEqual({ "*" })
			local home = fixture.physical(".") :: string
			local wbase = `{home}/.cache/c0557-helpers-watch`
			if fs.isDir(wbase) then
				fs.removeDir(wbase)
			end
			fs.writeDir(`{wbase}/z-nile/tests/tooling`)
			fs.writeFile(`{wbase}/z-nile/tests/tooling/ok.watch.txt`, "a.luau\nb.luau\n")
			local okW, pathsW = speccache.readWatch(wbase, "z-nile/tests/tooling/ok.spec.luau")
			t.expect(okW).toBe(true)
			t.expect(pathsW).toEqual({ "a.luau", "b.luau" })
			fs.writeFile(`{wbase}/z-nile/tests/tooling/bad.watch.txt`, "z.luau\na.luau\n")
			local okBad, pathsBad = speccache.readWatch(wbase, "z-nile/tests/tooling/bad.spec.luau")
			t.expect(okBad).toBe(false)
			t.expect(pathsBad).toBe(nil)
			fs.removeDir(wbase)

			-- 6. seal.stamp produces an approval.md (with risk: risky, guesses.md, acceptance/*.spec.luau, and
			--    /issues/active/ canonCheck) accepted as holding by real `./zn approve c0001 --check`, and
			--    fakecli.rows parses both spend.md (legacy 10-cell and 14-cell unmeasured rows) and spend.d/*.tsv.
			local f = trackerfix.new("c0557-helpers-seal", {
				[".trackers/pickman/issues/c0001/c0001.md"] = table.concat({
					"---",
					"id: c0001",
					"type: chore",
					"title: Sample",
					"slug: sample",
					"raft:",
					"depends_on: []",
					"risk: risky",
					"design: ready",
					"status: prepared-amber-calm-fox",
					"---",
					"# c0001: Sample",
					"## Problem",
					"Sample problem.",
					"## Solution",
					"Sample solution.",
					"## Design",
					"Sample design.",
					"## Acceptance criteria",
					"- AC1: sample check",
					"## Test plan",
					"Mutants: mutants.md",
				}, "\n") .. "\n",
				[".trackers/pickman/issues/c0001/check.sh"] = 'check "AC1: sample" test -n ".trackers/pickman/issues/active/c0001/c0001.md"\nfinish\n',
				[".trackers/pickman/issues/c0001/guesses.md"] = "# guesses\n- G1 (design, 2026-12-07): Which? Chose: A Why: simple\n",
				[".trackers/pickman/issues/c0001/acceptance/a.spec.luau"] = "--!strict\nreturn {}\n",
			})
			-- trackerfix.new already stamped c0001; immediate seal.stamp must be idempotent (0 writes)
			local approvalPath = `{f.main}/.trackers/pickman/issues/c0001/approval.md`
			t.expect(seal.stamp(f.main, "fixture")).toBe(0)
			-- Removing approval.md makes seal.stamp write 1 fresh approval; a repeat call is idempotent (0)
			fs.removeFile(approvalPath)
			local wrote = seal.stamp(f.main, "fixture")
			t.expect(wrote).toBe(1)
			t.expect(seal.stamp(f.main, "fixture")).toBe(0)
			local stamped = fs.readFile(approvalPath)
			t.expect(string.find(stamped, "risk=", 1, true) ~= nil).toBe(true)
			t.expect(string.find(stamped, "guesses=", 1, true) ~= nil).toBe(true)
			t.expect(string.find(stamped, "a.spec.luau=", 1, true) ~= nil).toBe(true)
			local chk = trackerfix.tr(f, f.main, { "approve", "c0001", "--check" })
			t.assert(chk.ok, `approve --check rejected seal.stamp output:\n{chk.stdout}\n{chk.stderr}`)
			t.expect(string.find(chk.stdout, "c0001 approved ", 1, true) ~= nil).toBe(true)
			t.expect(string.find(chk.stdout, " by fixture", 1, true) ~= nil).toBe(true)

			-- Seed zn-dispatch with both spend.md (10-cell + 14-cell unmeasured) and spend.d/dev.tsv
			local dispWt = `{fixture.physical(f.main) :: string}/.worktree/zn-dispatch`
			fixture.git(f.main, { "worktree", "add", "-q", "-b", "zn-dispatch", dispWt, "HEAD" })
			fs.writeFile(`{dispWt}/.trackers/pickman/issues/c0001/spend.md`, table.concat({
				"# Spend: c0001 Sample",
				"| # | when | subject | + | - | min | how | phase | tokens | model | wall | cpu | ai | test |",
				"|---|---|---|---|---|---|---|---|---|---|---|---|---|---|",
				"| 1 | 2026-12-06 10:00 | legacy row | 12 | 3 | 1.5 | auto | prep | 400 | claude-opus-5-5 |",
				"| 2 | 2026-12-06 11:00 | unmeasured row | 5 | 1 | 2.0 | auto | build | unmeasured | claude-opus-5-5 | 3.5 | unmeasured | 1.2 | 0.8 |",
			}, "\n") .. "\n")
			fs.writeDir(`{dispWt}/.trackers/pickman/issues/c0001/spend.d`)
			fs.writeFile(
				`{dispWt}/.trackers/pickman/issues/c0001/spend.d/dev.tsv`,
				"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
					.. "2026-12-07 12:00\tprep c0001\t10\t2\tprep\t500\tclaude-opus-5-5\t1.500\t0.200\t\t\t\n"
			)
			fixture.git(dispWt, { "add", "-A" })
			fixture.git(dispWt, {
				"-c",
				"user.name=c0557",
				"-c",
				"user.email=c0557@example.invalid",
				"commit",
				"-q",
				"-m",
				"spend rows",
			})
			local rows = fakecli.rows({ f = f } :: any, "c0001")
			t.assert(rows ~= nil and #rows == 3, "fakecli.rows must parse both spend.md and spend.d TSV")
			t.expect((rows :: any)[1].phase).toBe("prep")
			t.expect((rows :: any)[1].tokens).toBe(400)
			t.expect((rows :: any)[1].added).toBe(12)
			t.expect((rows :: any)[2].phase).toBe("build")
			t.expect((rows :: any)[2].tokens).toBe(nil)
			t.expect((rows :: any)[2].wall).toBe(3.5)
			t.expect((rows :: any)[2].cpu).toBe(nil)
			t.expect((rows :: any)[2].ai).toBe(1.2)
			t.expect((rows :: any)[2].test).toBe(0.8)
			t.expect((rows :: any)[2].unmeasured).toBe("tokens,cpu")
			t.expect((rows :: any)[3].phase).toBe("prep")
			t.expect((rows :: any)[3].tokens).toBe(500)
			t.expect((rows :: any)[3].model).toBe("claude-opus-5-5")
		end
	)
end)
