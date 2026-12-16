--!strict
-- c0557 AC5: All 34 overridden promoted acceptance specs stay strictly within c0557's Overrides:
-- (checked against working tree + untracked files across all 8 project homes including artillery),
-- preserve every it(...) case and assertion under whole-file @tests/lib/pin verification (killing
-- pin.joined and pin.without mutants, including c0447/go-status.spec.luau, c0114/gate-cover.spec.luau,
-- c0172/narrowed.spec.luau (W3: only its gate-cover row's digest follows gate-cover's new text), and the 6
-- rewired non-acceptance specs including repo-fence.spec.luau), and leave zero legacy @scripts/,
-- @znile/engine/, or @znile/lib/ imports in the 31 decoupled promoted specs.
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil
local REQ = "req" .. "uire"
local AT = "@"

local LEGACY_OPENCLOUD = `{REQ}("{AT}scripts/lib/opencloud")`
local NEW_OPENCLOUD = `{REQ}("{AT}pickman_scripts/lib/opencloud")`
local LEGACY_BETA = `{REQ}("{AT}scripts/lib/beta")`
local NEW_BETA = `{REQ}("{AT}pickman_scripts/lib/beta")`
local LEGACY_GAME_GRAPH = `{REQ}("{AT}znile/lib/graph")`
local NEW_GAME_GRAPH = `{REQ}("{AT}znile/tests/lib/graph")`
local LEGACY_SELECT = `{REQ}("{AT}znile/lib/select")`
local NEW_SELECT = `{REQ}("{AT}znile/tests/lib/testselect")`
local LEGACY_ZN_GRAPH = `{REQ}("{AT}znile/lib/graph")`
local NEW_ZN_GRAPH = `{REQ}("{AT}tests/lib/graph")`
local LEGACY_SCRIPTS_GRAPH = `{REQ}("{AT}scripts/lib/graph")`
local LEGACY_REL_SCRIPTS_GRAPH = `{REQ}("../../../scripts/lib/graph")`
local LEGACY_PROJECTS = `{REQ}("{AT}znile/engine/projects")`
local NEW_PROJECTS = `{REQ}("{AT}tests/lib/testprojects")`
local LEGACY_ENG_PROJECTS_PATH = "z-nile/" .. "engine/" .. "projects.luau"
local NEW_TEST_PROJECTS_PATH = "z-nile/tests/lib/testprojects.luau"
local REPO_FENCE_OLD_BLOCK = table.concat({
	`if fs.isFile(\`\{checkout\}/{LEGACY_ENG_PROJECTS_PATH}\`) then`,
	`\tlocal okP, lib = pcall({REQ}, "{AT}znile/engine/projects")`,
	"\tif not okP then",
	`\t\terror(\`repo-fence: {LEGACY_ENG_PROJECTS_PATH} does not load: \{lib\}\`)`,
	"\tend",
}, "\n")
local REPO_FENCE_NEW_BLOCK = table.concat({
	"if fs.isFile(`{checkout}/z-nile/projects.toml`) then",
	`\tlocal okP, lib = pcall({REQ}, "{AT}tests/lib/testprojects")`,
	"\tif not okP then",
	`\t\terror(\`repo-fence: {NEW_TEST_PROJECTS_PATH} does not load: \{lib\}\`)`,
	"\tend",
}, "\n")

type Repl = { old: string, new: string, count: number }
type SpecOverride = { path: string, repls: { Repl } }

local function one(path: string, old: string, new: string, count: number?): SpecOverride
	return { path = path, repls = { { old = old, new = new, count = count or 1 } } }
end

local PROMOTED_REWIRE: { SpecOverride } = {
	-- 24 game/portal promoted specs
	one("pickman/tests/acceptance/c0002/affected-place.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("pickman/tests/acceptance/c0003/execute.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0003/suite.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0015/config.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0015/publish.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0041/graph-build.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("pickman/tests/acceptance/c0041/graph-game.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("pickman/tests/acceptance/c0041/src-aliases.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("pickman/tests/acceptance/c0051/bounds.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0051/classify.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0051/final.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0051/key.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0051/pauses.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0051/publish.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0051/retry.spec.luau", LEGACY_OPENCLOUD, NEW_OPENCLOUD),
	one("pickman/tests/acceptance/c0064/plan.spec.luau", LEGACY_BETA, NEW_BETA),
	one("pickman/tests/acceptance/c0064/project.spec.luau", LEGACY_BETA, NEW_BETA),
	one("pickman/tests/acceptance/c0064/runtime.spec.luau", LEGACY_BETA, NEW_BETA),
	one("pickman/tests/acceptance/c0170/layout.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("pickman/tests/acceptance/f0061/lobby-tooling.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("portal/tests/acceptance/f0205/place.spec.luau", LEGACY_SELECT, NEW_SELECT),
	one("portal/tests/acceptance/f0208/place.spec.luau", LEGACY_SELECT, NEW_SELECT),
	one("portal/tests/acceptance/f0396/place.spec.luau", LEGACY_SELECT, NEW_SELECT),
	one("portal/tests/acceptance/f0396/acceptance/place.spec.luau", LEGACY_SELECT, NEW_SELECT),
	-- 7 permanent z-nile Luau guard/runner promoted specs
	one("z-nile/tests/acceptance/c0049/spec-isolation.spec.luau", LEGACY_PROJECTS, NEW_PROJECTS),
	one("z-nile/tests/acceptance/c0184/docs.spec.luau", LEGACY_PROJECTS, NEW_PROJECTS),
	one("z-nile/tests/acceptance/c0184/homes.spec.luau", LEGACY_PROJECTS, NEW_PROJECTS),
	one("z-nile/tests/acceptance/c0185/graph.spec.luau", LEGACY_ZN_GRAPH, NEW_ZN_GRAPH),
	one("z-nile/tests/acceptance/c0185/library.spec.luau", LEGACY_PROJECTS, NEW_PROJECTS),
	one("z-nile/tests/acceptance/c0185/place.spec.luau", LEGACY_ZN_GRAPH, NEW_ZN_GRAPH),
	{
		path = "z-nile/tests/acceptance/c0246/paths.spec.luau",
		repls = {
			{ old = LEGACY_ZN_GRAPH, new = NEW_ZN_GRAPH, count = 1 },
			{ old = LEGACY_PROJECTS, new = NEW_PROJECTS, count = 2 },
		},
	},
}

local NON_ACC_EDITS: { SpecOverride } = {
	one("pickman/tests/meta/architecture.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("pickman/tests/place/main-walls.spec.luau", LEGACY_GAME_GRAPH, NEW_GAME_GRAPH),
	one("z-nile/tests/tooling/affected.spec.luau", LEGACY_REL_SCRIPTS_GRAPH, NEW_ZN_GRAPH),
	one("z-nile/tests/tooling/game-roots.spec.luau", LEGACY_SCRIPTS_GRAPH, NEW_ZN_GRAPH),
	one("z-nile/tests/tooling/home-rojo-failclosed.spec.luau", LEGACY_PROJECTS, NEW_PROJECTS, 2),
	one("z-nile/tests/tooling/repo-fence.spec.luau", REPO_FENCE_OLD_BLOCK, REPO_FENCE_NEW_BLOCK),
}

local GATE_COVER_SPEC = "z-nile/tests/acceptance/c0114/gate-cover.spec.luau"
local GATE_COVER_OLD_WRITE = table.concat({
	"\t\t\t-- an engine that is there but fails to load is an error, never a fallback to fewer roots",
	`\t\t\twrite(\`\{scan\}/{LEGACY_ENG_PROJECTS_PATH}\`, "--!strict\\nreturn (\\n")`,
}, "\n")
local GATE_COVER_NEW_WRITE = table.concat({
	"\t\t\t-- a registry reader that is there but fails to load is an error, never a fallback to fewer roots",
	'\t\t\twrite(`{scan}/z-nile/projects.toml`, \'[[project]]\\nname = "z-nile"\\nroot = ".trackers/z-nile"\\n\')',
	"\t\t\t-- the registry's reader is a stand-in naming z-nile's home, so the runner's fence reaches repo-fence",
	"\t\t\twrite(`{scan}/z-nile/roots.luau`, 'print(\"z-nile\\\\tz-nile\\\\t.trackers/z-nile\")\\n')",
	`\t\t\twrite(\`\{scan\}/{NEW_TEST_PROJECTS_PATH}\`, "--!strict\\nreturn (\\n")`,
}, "\n")
local GATE_COVER_OLD_MSG =
	`\t\t\tt.expect(has(broken.stdout .. broken.stderr, "{LEGACY_ENG_PROJECTS_PATH} does not load"))`
local GATE_COVER_NEW_MSG =
	`\t\t\tt.expect(has(broken.stdout .. broken.stderr, "{NEW_TEST_PROJECTS_PATH} does not load"))`

-- W3 (R0301 final-review-001 F1): c0172/narrowed.spec.luau pins gate-cover's whole text by the SHA-256 of its exact
-- text (item ids masked, CRLF made LF; c0172's own `exact`), so gate-cover's edit changes that one row and no other.
local NARROWED_SPEC = "z-nile/tests/acceptance/c0172/narrowed.spec.luau"
local function c0172Digest(text: string): string
	local exact = string.gsub(text, "\r\n", "\n")
	exact = string.gsub(exact, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return serde.hash("sha256", exact)
end

local GO_STATUS_SPEC = "z-nile/tests/acceptance/c0447/go-status.spec.luau"
local GO_STATUS_OLD_BLOCK = table.concat({
	'\t\t\t\t\t"z-nile/tests/lib/scanners.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/seal.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/loops.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/fakecli.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/deploylist.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/cachepaths.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/netfix.luau",',
}, "\n")
local GO_STATUS_NEW_BLOCK = table.concat({
	'\t\t\t\t\t"z-nile/tests/lib/scanners.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/loops.luau",',
	'\t\t\t\t\t"z-nile/tests/lib/cachepaths.luau",',
}, "\n")

local function replaceLiteralAll(src: string, old: string, repl: string): (string, number)
	local out: { string } = {}
	local pos = 1
	local count = 0
	for _ = 1, #src + 1 do
		local s, e = string.find(src, old, pos, true)
		if not s or not e then
			table.insert(out, string.sub(src, pos))
			break
		end
		table.insert(out, string.sub(src, pos, s - 1))
		table.insert(out, repl)
		count += 1
		pos = e + 1
	end
	return table.concat(out), count
end

local function extractCases(text: string): { string }
	local norm = pin.normalise(text)
	local out: { string } = {}
	for name in string.gmatch(norm, 'it%(%s*"([^"\n]+)"') do
		table.insert(out, name)
	end
	return out
end

local function computeRewireDigest(baseSha: string, ov: SpecOverride): string
	local show = process.exec("git", { "show", `{baseSha}:{ov.path}` }, { cwd = TOP })
	t.assert(show.ok, `git show {baseSha}:{ov.path} failed: {show.stderr}`)
	local expected = show.stdout
	for _, r in ov.repls do
		local updated, cnt = replaceLiteralAll(expected, r.old, r.new)
		t.assert(
			cnt == r.count,
			`{ov.path} base blob moved: expected {r.count} occurrence(s) of {r.old}, got {cnt}`
		)
		expected = updated
	end
	return pin.digest(expected)
end

return t.spec("c0557 AC5 overridden promoted acceptance specs pinned", function(it)
	it(
		"all 34 overridden promoted acceptance specs preserve cases and assertions under whole-file pin verification",
		function()
			-- 0. When sequestered, verify every merge-base anchor up front so prep proves all 40 baseSha anchors
			local baseSha = ""
			local expectedDigests: { [string]: string } = {}
			if IS_SEQUESTERED then
				local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
				t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
				baseSha = trim(mb.stdout)

				for _, ov in PROMOTED_REWIRE do
					expectedDigests[ov.path] = computeRewireDigest(baseSha, ov)
				end
				for _, ov in NON_ACC_EDITS do
					expectedDigests[ov.path] = computeRewireDigest(baseSha, ov)
				end
				local gcShow = process.exec("git", { "show", `{baseSha}:{GATE_COVER_SPEC}` }, { cwd = TOP })
				t.assert(gcShow.ok, `git show {baseSha}:{GATE_COVER_SPEC} failed: {gcShow.stderr}`)
				local expGc1, gcCount1 =
					replaceLiteralAll(gcShow.stdout, GATE_COVER_OLD_WRITE, GATE_COVER_NEW_WRITE)
				t.assert(gcCount1 == 1, `gate-cover.spec.luau base write block moved: count={gcCount1}`)
				local expGc, gcCount2 = replaceLiteralAll(expGc1, GATE_COVER_OLD_MSG, GATE_COVER_NEW_MSG)
				t.assert(gcCount2 == 1, `gate-cover.spec.luau base msg moved: count={gcCount2}`)
				expectedDigests[GATE_COVER_SPEC] = pin.digest(expGc)

				-- c0172/narrowed: the base text with only gate-cover's row changed, from the digest of gate-cover's base
				-- text to the digest of gate-cover's text as it stands (whatever whitespace the build gave it)
				local nShow = process.exec("git", { "show", `{baseSha}:{NARROWED_SPEC}` }, { cwd = TOP })
				t.assert(nShow.ok, `git show {baseSha}:{NARROWED_SPEC} failed: {nShow.stderr}`)
				local gcNow = fs.readFile(`{TOP}/{GATE_COVER_SPEC}`)
				local expN, nCount = replaceLiteralAll(
					nShow.stdout,
					`"{c0172Digest(gcShow.stdout)}"`,
					`"{c0172Digest(gcNow)}"`
				)
				t.assert(
					nCount == 1,
					`c0172/narrowed.spec.luau base row for gate-cover moved: count={nCount}`
				)
				expectedDigests[NARROWED_SPEC] = pin.digest(expN)

				local gsShow = process.exec("git", { "show", `{baseSha}:{GO_STATUS_SPEC}` }, { cwd = TOP })
				t.assert(gsShow.ok, `git show {baseSha}:{GO_STATUS_SPEC} failed: {gsShow.stderr}`)
				local expGs, gsCount =
					replaceLiteralAll(gsShow.stdout, GO_STATUS_OLD_BLOCK, GO_STATUS_NEW_BLOCK)
				t.assert(gsCount == 1, `go-status.spec.luau base blob moved: count={gsCount}`)
				expectedDigests[GO_STATUS_SPEC] = pin.digest(expGs)
			end

			-- 1. Permanent invariant: all 31 rewired promoted specs use decoupled requires and zero legacy aliases
			local allowed: { [string]: boolean } = {
				[GATE_COVER_SPEC] = true,
				[GO_STATUS_SPEC] = true,
				[NARROWED_SPEC] = true,
			}
			for _, ov in PROMOTED_REWIRE do
				allowed[ov.path] = true
				local full = `{TOP}/{ov.path}`
				t.assert(fs.isFile(full), `missing overridden promoted spec {ov.path}`)
				local text = fs.readFile(full)
				for _, r in ov.repls do
					t.expect(`{ov.path} has new require: {string.find(text, r.new, 1, true) ~= nil}`)
						.toBe(`{ov.path} has new require: true`)
					t.expect(`{ov.path} has legacy require: {string.find(text, r.old, 1, true) ~= nil}`)
						.toBe(`{ov.path} has legacy require: false`)
				end
				t.assert(#extractCases(text) >= 1, `{ov.path} must retain its it(...) cases`)
			end

			-- Permanent invariants for c0114/gate-cover.spec.luau and c0447/go-status.spec.luau pre-cutover
			local legacyMain = `{TOP}/z-nile/` .. `engine/` .. "main.luau"
			if fs.isFile(`{TOP}/{GATE_COVER_SPEC}`) and fs.isFile(legacyMain) then
				local gc = fs.readFile(`{TOP}/{GATE_COVER_SPEC}`)
				t.expect(string.find(gc, `{NEW_TEST_PROJECTS_PATH} does not load`, 1, true) ~= nil).toBe(true)
				t.expect(string.find(gc, `{LEGACY_ENG_PROJECTS_PATH} does not load`, 1, true) == nil)
					.toBe(true)
			end
			if fs.isFile(`{TOP}/{GO_STATUS_SPEC}`) and fs.isFile(legacyMain) then
				local gs = fs.readFile(`{TOP}/{GO_STATUS_SPEC}`)
				t.expect(string.find(gs, "Helpers naming engine Luau", 1, true) ~= nil).toBe(true)
				for _, kept in
					{
						'"z-nile/tests/lib/scanners.luau"',
						'"z-nile/tests/lib/loops.luau"',
						'"z-nile/tests/lib/cachepaths.luau"',
					}
				do
					t.expect(`go-status.spec keeps {kept}: {string.find(gs, kept, 1, true) ~= nil}`)
						.toBe(`go-status.spec keeps {kept}: true`)
				end
				for _, gone in
					{
						'"z-nile/tests/lib/seal.luau"',
						'"z-nile/tests/lib/fakecli.luau"',
						'"z-nile/tests/lib/deploylist.luau"',
						'"z-nile/tests/lib/netfix.luau"',
					}
				do
					t.expect(`go-status.spec hardcodes {gone}: {string.find(gs, gone, 1, true) ~= nil}`)
						.toBe(`go-status.spec hardcodes {gone}: false`)
				end
			end

			-- 2. Whole-file merge-base pins, working-tree override check, & mutant kill checks when sequestered
			if IS_SEQUESTERED then
				local accDirs = {
					"pickman/tests/" .. "acceptance",
					"portal/tests/" .. "acceptance",
					"arcade/tests/" .. "acceptance",
					"snake/tests/" .. "acceptance",
					"invaders/tests/" .. "acceptance",
					"asteroids/tests/" .. "acceptance",
					"artillery/tests/" .. "acceptance",
					"z-nile/tests/" .. "acceptance",
				}
				-- Compare working tree (committed + unstaged + untracked) against baseSha with --no-renames
				local diffArgs = { "diff", "--no-renames", "--name-only", baseSha, "--" }
				local untrackedArgs = { "ls-files", "--others", "--exclude-standard", "--" }
				for _, d in accDirs do
					table.insert(diffArgs, d)
					table.insert(untrackedArgs, d)
				end
				local diff = process.exec("git", diffArgs, { cwd = TOP })
				t.assert(diff.ok, `git diff failed: {diff.stderr}`)
				local untracked = process.exec("git", untrackedArgs, { cwd = TOP })
				t.assert(untracked.ok, `git ls-files failed: {untracked.stderr}`)

				local ownPrefix = "z-nile/tests/acceptance/c0557/"
				local seen: { [string]: boolean } = {}
				local undeclared: { string } = {}
				for _, out in { diff.stdout, untracked.stdout } do
					for rel in string.gmatch(out, "[^\n]+") do
						if
							seen[rel]
							or string.sub(rel, -10) == "/watch.txt"
							or string.sub(rel, 1, #ownPrefix) == ownPrefix
						then
							continue
						end
						seen[rel] = true
						if not allowed[rel] then
							table.insert(undeclared, rel)
						end
					end
				end
				table.sort(undeclared)
				t.expect(undeclared).toEqual({})

				-- Whole-file anchored merge-base digest pin for all 31 rewired promoted specs
				for _, ov in PROMOTED_REWIRE do
					local headText = fs.readFile(`{TOP}/{ov.path}`)
					t.expect(`{ov.path} digest {pin.digest(headText)}`)
						.toBe(`{ov.path} digest {expectedDigests[ov.path]}`)
				end

				-- Whole-file anchored merge-base digest pin for the 6 rewired non-acceptance specs
				for _, ov in NON_ACC_EDITS do
					local headText = fs.readFile(`{TOP}/{ov.path}`)
					t.expect(`{ov.path} digest {pin.digest(headText)}`)
						.toBe(`{ov.path} digest {expectedDigests[ov.path]}`)
				end

				-- Whole-file anchored merge-base digest pin for c0114/gate-cover.spec.luau and c0447/go-status.spec.luau
				local gcHead = fs.readFile(`{TOP}/{GATE_COVER_SPEC}`)
				t.expect(`{GATE_COVER_SPEC} digest {pin.digest(gcHead)}`)
					.toBe(`{GATE_COVER_SPEC} digest {expectedDigests[GATE_COVER_SPEC]}`)
				local gsHead = fs.readFile(`{TOP}/{GO_STATUS_SPEC}`)
				t.expect(`{GO_STATUS_SPEC} digest {pin.digest(gsHead)}`)
					.toBe(`{GO_STATUS_SPEC} digest {expectedDigests[GO_STATUS_SPEC]}`)

				-- Whole-file anchored merge-base digest pin for c0172/narrowed.spec.luau (W3), and its gate-cover row
				-- names the digest of gate-cover's exact text, so c0172's own case passes
				local nHead = fs.readFile(`{TOP}/{NARROWED_SPEC}`)
				t.expect(`{NARROWED_SPEC} digest {pin.digest(nHead)}`)
					.toBe(`{NARROWED_SPEC} digest {expectedDigests[NARROWED_SPEC]}`)
				local gcRow = `"{c0172Digest(gcHead)}"`
				t.expect(`{NARROWED_SPEC} names {gcRow}: {string.find(nHead, gcRow, 1, true) ~= nil}`)
					.toBe(`{NARROWED_SPEC} names {gcRow}: true`)

				-- Mutant kill checks: pin.joined and pin.without must fail the whole-file digest on both
				-- a rewired game spec and narrowed c0447/go-status.spec.luau
				local sampleText = fs.readFile(`{TOP}/{PROMOTED_REWIRE[1].path}`)
				local sampleDigest = pin.digest(sampleText)
				t.expect(pin.digest(pin.joined(sampleText, "--!strict")) ~= sampleDigest).toBe(true)
				t.expect(
					pin.digest(
						pin.without(sampleText, 't.expect(graph.PLACE_LIB).toBe("tests/lib/place.luau")')
					) ~= sampleDigest
				).toBe(true)

				local gsDigest = pin.digest(gsHead)
				t.expect(
					pin.digest(pin.joined(gsHead, "-- 4. Helpers that still name engine Luau")) ~= gsDigest
				)
					.toBe(true)
				t.expect(
					pin.digest(
						pin.without(gsHead, 't.expect(has(out, "z-nile/tests/lib/h1.luau")).toBe(true)')
					) ~= gsDigest
				).toBe(true)
			end
		end
	)
end)
