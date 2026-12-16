--!strict
-- c0557 AC2: New pure Luau test-runner modules z-nile/tests/lib/{graph,testprojects,testwatch,testselect,sealcore}.luau
-- exist, are --!strict with zero Engine Luau imports in code, pass positive and fail-closed refusal boundary tests,
-- register z-nile/tests/lib/graph.luau (both stripComments loops with testgraph.stripComments) in loops.luau and
-- scanners.luau, and add zero while/repeat loops in testprojects, testwatch, testselect, and sealcore; while
-- z-nile/lib/graph.luau exists, z-nile/tests/lib/graph.luau is byte-identical to it (W3).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local loops = require("@tests/lib/loops")
local process = require("@lune/process")
local scanners = require("@tests/lib/scanners")
local t = require("@tests/lib/t")

local LIB_PREFIX = "@tests/lib/"
local function reqLib(name: string): any
	return (require :: any)(LIB_PREFIX .. name)
end

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local AT = "@"
local FORBIDDEN_ALIASES = {
	AT .. "znile/" .. "engine/",
	AT .. "znile/" .. "lib/",
	AT .. "scripts/",
}

return t.spec("c0557 AC2 new pure Luau test-runner modules", function(it)
	it(
		"new pure Luau test-runner modules in z-nile/tests/lib pass strictness, boundary parity, loop, and scanner checks",
		function()
			local graph: any = reqLib("graph")
			local sealcore: any = reqLib("sealcore")
			local testprojects: any = reqLib("testprojects")
			local testselect: any = reqLib("testselect")
			local testwatch: any = reqLib("testwatch")
			-- 0. Self-check graph.stripComments preserves `--` inside strings while stripping inline/block comments
			local sample =
				`local a = "x -- {AT}scripts/keep"\nlocal b = 1 -- {AT}scripts/drop\n--[=[ {AT}scripts/block ]=] local c = 2`
			local sampleOut = graph.stripComments(sample)
			t.expect(string.find(sampleOut, AT .. "scripts/keep", 1, true) ~= nil).toBe(true)
			t.expect(string.find(sampleOut, AT .. "scripts/drop", 1, true) == nil).toBe(true)
			t.expect(string.find(sampleOut, AT .. "scripts/block", 1, true) == nil).toBe(true)

			local newMods = {
				"z-nile/tests/lib/graph.luau",
				"z-nile/tests/lib/testprojects.luau",
				"z-nile/tests/lib/testwatch.luau",
				"z-nile/tests/lib/testselect.luau",
				"z-nile/tests/lib/sealcore.luau",
			}
			for _, rel in newMods do
				local full = `{TOP}/{rel}`
				t.assert(fs.isFile(full), `missing {rel}`)
				local text = fs.readFile(full)
				t.expect(string.match(text, "^%-%-!strict") ~= nil).toBe(true)
				local codeOnly = graph.stripComments(text)
				for _, bad in FORBIDDEN_ALIASES do
					t.expect(`{rel} has {bad}: {string.find(codeOnly, bad, 1, true) ~= nil}`)
						.toBe(`{rel} has {bad}: false`)
				end
				if rel ~= "z-nile/tests/lib/graph.luau" then
					t.expect(`{rel} loops: {#loops.find(text)}`).toBe(`{rel} loops: 0`)
				end
			end

			-- 0b. W3 (R0301 final-review-001 F3): while z-nile/lib/graph.luau exists, the relocated copy is byte-identical
			-- to it, so the game suites keep every fix the original has. c0524 retires the tie when it deletes the original.
			local graphOriginal = `{TOP}/z-nile/lib/graph.luau`
			if fs.isFile(graphOriginal) then
				local same = fs.readFile(`{TOP}/z-nile/tests/lib/graph.luau`) == fs.readFile(graphOriginal)
				t.expect(`z-nile/tests/lib/graph.luau equals z-nile/lib/graph.luau: {same}`)
					.toBe("z-nile/tests/lib/graph.luau equals z-nile/lib/graph.luau: true")
			end

			-- 1. graph.luau registered in loops.ALLOWED (both stripComments loops with sweep) and scanners.CASES
			local graphLoops = loops.ALLOWED["z-nile/tests/lib/graph.luau"]
			t.assert(
				graphLoops ~= nil and #graphLoops >= 6,
				"loops.ALLOWED missing z-nile/tests/lib/graph.luau"
			)
			local sweepCount = 0
			for _, entry in graphLoops :: { loops.Allowed } do
				if entry.sweep == "testgraph.stripComments" then
					sweepCount += 1
				end
			end
			t.expect(sweepCount).toBe(2)
			local foundScanner = false
			for _, c in scanners.CASES do
				if c.name == "testgraph.stripComments" then
					foundScanner = true
					t.expect(c.module).toBe("@tests/lib/graph")
					t.expect(c.witness ~= nil).toBe(true)
				end
			end
			t.expect(foundScanner).toBe(true)

			-- 2. graph behavioral & boundary checks
			t.expect(graph.PLACE_LIB).toBe("tests/lib/place.luau")
			t.expect(graph.stripComments('local s = "--keep"\n--drop\nlocal x = 1 --[[block]]\n'))
				.toBe('local s = "--keep"\n\nlocal x = 1 \n')
			t.expect(graph.insideFolder("src/shared")).toBe(true)
			t.expect(graph.insideFolder("src/../src/shared")).toBe(true)
			t.expect(graph.insideFolder("../arcade/src")).toBe(false)
			t.expect(graph.insideFolder("/abs/path")).toBe(false)
			t.expect(graph.srcAliasAllowed("./Foo")).toBe(true)
			t.expect(graph.srcAliasAllowed("../Foo")).toBe(true)
			t.expect(graph.srcAliasAllowed("@self/Sub")).toBe(true)
			t.expect(graph.srcAliasAllowed("@game/ReplicatedStorage/Shared/X")).toBe(true)
			t.expect(graph.srcAliasAllowed("@game/ServerStorage/Arcade/W", false)).toBe(false)
			t.expect(graph.srcAliasAllowed("@game/ServerStorage/Arcade/W", true)).toBe(true)
			t.expect(graph.srcAliasAllowed("@logic/Maze")).toBe(false)
			local proj = {
				tree = {
					["$className"] = "DataModel",
					ReplicatedStorage = {
						Shared = { ["$path"] = "src/shared/" },
						Bad = { ["$path"] = { "one-elem-array" } },
					},
					ServerScriptService = { Server = { ["$path"] = { optional = "src/server" } } },
				},
			}
			local roots = graph.gameRoots(proj)
			t.expect(#roots).toBe(2)
			t.expect(roots[1].instance).toBe("ServerScriptService/Server")
			t.expect(roots[2].path).toBe("src/shared")
			local bad = graph.unreadable(proj)
			t.expect(#bad).toBe(1)
			t.expect(bad[1].instance).toBe("ReplicatedStorage/Bad")

			-- 3. testprojects positive & refusal boundaries
			local reg = testprojects.load(TOP)
			t.assert(#reg.projects >= 2, "expected registered projects from z-nile/projects.toml")
			t.expect(table.find(testprojects.roots(reg), ".trackers/z-nile") ~= nil).toBe(true)
			t.expect(testprojects.shapeOk(".trackers/pickman")).toBe(true)
			t.expect(testprojects.shapeOk(".trackers/__root__")).toBe(true)
			t.expect(testprojects.shapeOk(".trackers/next")).toBe(false)
			t.expect(testprojects.shapeOk("../escape")).toBe(false)
			local parsed, perr = testprojects.parse(
				'retired = ["tracker"]\n[[project]]\nname = "app"\nroot = ".trackers/__root__"\n'
			)
			t.expect(perr).toBe(nil)
			t.expect(testprojects.rootProject(parsed).name).toBe("app")
			local bad1, err1 =
				testprojects.parse('unknown = 1\n[[project]]\nname = "a"\nroot = ".trackers/a"\n')
			t.expect(bad1).toBe(nil)
			t.expect(string.find(err1 or "", "unknown key", 1, true) ~= nil).toBe(true)
			local bad2, err2 =
				testprojects.parse('[[project]]\nname = "z-nile"\nroot = ".trackers/__root__"\n')
			t.expect(bad2).toBe(nil)
			t.expect(err2 ~= nil).toBe(true)

			-- 4. testwatch positive & refusal boundaries
			t.expect(testwatch.fileFor("z-nile/tests/acceptance/c0001/a.spec.luau"))
				.toBe("z-nile/tests/acceptance/c0001/watch.txt")
			t.expect(testwatch.fileFor("z-nile/tests/tooling/foo.spec.luau"))
				.toBe("z-nile/tests/tooling/foo.watch.txt")
			local wl, werr = testwatch.parse("a/b.luau\nc/d.luau\n")
			t.expect(werr).toBe(nil)
			t.expect(wl).toEqual({ "a/b.luau", "c/d.luau" })
			local _, wdup = testwatch.parse("a.luau\na.luau\n")
			t.expect(string.find(wdup or "", "duplicated", 1, true) ~= nil).toBe(true)
			local _, word = testwatch.parse("b.luau\na.luau\n")
			t.expect(string.find(word or "", "out of order", 1, true) ~= nil).toBe(true)
			local _, wdir = testwatch.parse("dir/\n")
			t.expect(string.find(wdir or "", "directory", 1, true) ~= nil).toBe(true)

			-- 5. testselect positive & refusal boundaries
			local inp, ierr = testselect.parseInputs(
				"# comment\ntests/a.spec.luau\tportal/architecture.md\ntests/b.spec.luau\tref:refs/heads/main\ntests/c.spec.luau\t*\n",
				"portal/",
				{ ".trackers/portal" }
			)
			t.expect(ierr).toBe(nil)
			t.expect(inp["portal/tests/a.spec.luau"]).toEqual({ "portal/architecture.md" })
			t.expect(inp["portal/tests/b.spec.luau"]).toEqual({ "ref:refs/heads/main" })
			local _, ibad1 = testselect.parseInputs(
				"tests/a.spec.luau\t.trackers/portal\n",
				"portal/",
				{ ".trackers/portal" }
			)
			t.expect(string.find(ibad1 or "", "project root", 1, true) ~= nil).toBe(true)
			local _, ibad2 = testselect.parseInputs("tests/a.spec.luau\t../escape\n", "portal/", {})
			t.expect(string.find(ibad2 or "", "..", 1, true) ~= nil).toBe(true)
			local _, ibad3 = testselect.parseInputs("tests/a.spec.luau\tref:bad\n", "portal/", {})
			t.expect(string.find(ibad3 or "", "full ref name", 1, true) ~= nil).toBe(true)

			-- 6. sealcore positive, HTML-comment/cutoff, & fail-closed refusal boundaries in .cache/c0557-testlib
			t.expect(sealcore.contractWho("  Alice\tBob \n")).toBe("Alice Bob")
			t.expect(sealcore.pathsRootOf(".trackers/z-nile/issues/c0557")).toBe(".trackers/z-nile")
			t.expect(
				sealcore.openlistPending(
					"## Open to the human\n- F1: open\n- F2: done\n  Ruled (user, 2026-12-07): ok\n"
				)
			).toEqual({ "F1" })
			local outcomes = sealcore.traceExtractOutcomes(
				"- First outcome\n<!-- multi-line\n- Ignored comment bullet\n-->\n- Second outcome\n**Scope decision (user, 2026-12-07)**: stop here\n- After cutoff\n"
			)
			t.expect(outcomes).toEqual({ "First outcome", "Second outcome" })
			local unclosed = sealcore.traceExtractOutcomes("- Kept\n<!-- unclosed tail\n- Hidden\n")
			t.expect(unclosed).toEqual({ "Kept" })
			local parsedTrace, terr = sealcore.traceParse(
				"# Trace: R0010\n\nCommit: abc123\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| c0010:P1: hi | d | t | c |\n\n## Source files\n\n| file | claims |\n|---|---|\n| src/a.luau | c0010:P1 |\n"
			)
			t.expect(terr).toBe(nil)
			t.expect(parsedTrace.commit).toBe("abc123")
			t.expect(#parsedTrace.claims).toBe(1)
			t.expect(parsedTrace.claims[1].claimId).toBe("c0010:P1")

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0557-testlib`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(`{base}/z-nile`)
			fs.writeFile(
				`{base}/z-nile/projects.toml`,
				'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			local idir = ".trackers/z-nile/issues/c0001"
			fs.writeDir(`{base}/{idir}/acceptance`)
			fs.writeFile(
				`{base}/{idir}/c0001.md`,
				"---\nid: c0001\nrisk: risky\ndesign: ready\n---\n## Problem\np1\n## Solution\ns1\n## Design\nd1\n## Acceptance criteria\n- AC1: a\n## Test plan\nMutants: mutants.md\n"
			)
			fs.writeFile(
				`{base}/{idir}/check.sh`,
				'check "AC1: a" test -n ".trackers/z-nile/issues/active/c0001/c0001.md"\nfinish\n'
			)
			fs.writeFile(`{base}/{idir}/acceptance/a.spec.luau`, "--!strict\nreturn {}\n")
			fs.writeFile(
				`{base}/{idir}/guesses.md`,
				"# guesses\n- G1 (design, 2026-12-07): Which? Chose: A Why: simple\n"
			)
			local item = {
				id = "c0001",
				kind = "issue",
				state = "backlog",
				dir = idir,
				doc = `{idir}/c0001.md`,
				slug = "x",
				root = ".trackers/z-nile",
			}
			local appText, aerr = sealcore.approvalAppend(base, item, "tester", "2026-12-07T00:00:00Z")
			t.expect(aerr).toBe(nil)
			t.assert(appText ~= nil, "expected approval text")
			t.expect(string.find(appText :: string, "risk=", 1, true) ~= nil).toBe(true)
			t.expect(string.find(appText :: string, "guesses=", 1, true) ~= nil).toBe(true)
			t.expect(string.find(appText :: string, "a.spec.luau=", 1, true) ~= nil).toBe(true)
			fs.writeFile(`{base}/{sealcore.approvalFile(item)}`, appText :: string)
			local v1, verr1 = sealcore.approvalVerdict(base, item)
			t.expect(verr1).toBe(nil)
			t.expect(v1.state).toBe("holds")
			-- Rewriting /issues/active/ to /issues/done/ in check.sh must keep approval holding (canonCheck)
			fs.writeFile(
				`{base}/{idir}/check.sh`,
				'check "AC1: a" test -n ".trackers/z-nile/issues/done/c0001/c0001.md"\nfinish\n'
			)
			local vCanon, verrCanon = sealcore.approvalVerdict(base, item)
			t.expect(verrCanon).toBe(nil)
			t.expect(vCanon.state).toBe("holds")
			fs.writeFile(`{base}/{idir}/check.sh`, 'check "AC1: changed" true\nfinish\n')
			local v2 = sealcore.approvalVerdict(base, item)
			t.expect(v2.state).toBe("changed")
			t.expect(v2.changed).toEqual({ "check.sh" })
			-- Malformed guesses.md fails closed in both approvalAppend and approvalVerdict
			fs.writeFile(`{base}/{idir}/guesses.md`, "not a guesses header\n")
			local badApp, badAppErr = sealcore.approvalAppend(base, item, "tester", "2026-12-07T00:00:00Z")
			t.expect(badApp).toBe(nil)
			t.expect(badAppErr ~= nil).toBe(true)
			local badV, badVErr = sealcore.approvalVerdict(base, item)
			t.expect(badV).toBe(nil)
			t.expect(badVErr ~= nil).toBe(true)
			fs.removeDir(base)
		end
	)
end)
