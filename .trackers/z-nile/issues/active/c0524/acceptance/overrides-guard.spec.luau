--!strict
-- c0524 AC8: Narrowed promoted acceptance files stay within c0524's declared Overrides:, preserve all unretired
-- it(...) cases and assertions against the merge base (with zero comment-out joins), deleted promoted files are
-- strictly Q3C white-box Engine Luau specs/helpers (or explicit RETIREMENT_FILES / retired-folder watch.txt),
-- and zero surviving promoted specs invoke deleted Lune/Perl engine scripts or embedded-Lune Go packages.
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil
local ACC_PREFIX = "z-nile/" .. "tests/" .. "acceptance/"
local REQ_PAT = "req" .. "uire%s*%(%s*[\"']([^\"']+)[\"']%s*%)"

local function ov(id: string, file: string): string
	return `{ACC_PREFIX}{renamed.id(id)}/{file}`
end

local ALLOWED_OVERRIDES: { [string]: boolean } = {
	[ov("c0047", "override-check.spec.luau")] = true,
	[ov("c0052", "new-spacing.spec.luau")] = true,
	[ov("c0052", "renumber.spec.luau")] = true,
	[ov("c0059", "adapt.spec.luau")] = true,
	[ov("c0077", "cache-paths.spec.luau")] = true,
	[ov("c0077", "replace-file.spec.luau")] = true,
	[ov("c0114", "gate-cover.spec.luau")] = true,
	[ov("c0114", "layout.spec.luau")] = true,
	[ov("c0116", "docs.spec.luau")] = true,
	[ov("c0118", "docs.spec.luau")] = true,
	[ov("c0118", "metrics.spec.luau")] = true,
	[ov("c0120", "gate-homes.spec.luau")] = true,
	[ov("c0138", "docs.spec.luau")] = true,
	[ov("c0138", "kept.spec.luau")] = true,
	[ov("c0165", "gatefix.luau")] = true,
	[ov("c0172", "merge.spec.luau")] = true,
	[ov("c0184", "generic.spec.luau")] = true,
	[ov("c0191", "bounded.spec.luau")] = true,
	[ov("c0191", "docs.spec.luau")] = true,
	[ov("c0191", "engine-cpu.spec.luau")] = true,
	[ov("c0191", "hooks.spec.luau")] = true,
	[ov("c0193", "docs.spec.luau")] = true,
	[ov("c0193", "tree.spec.luau")] = true,
	[ov("c0239", "docs.spec.luau")] = true,
	[ov("c0239", "land.spec.luau")] = true,
	[ov("c0239", "stop.spec.luau")] = true,
	[ov("c0278", "docs.spec.luau")] = true,
	[ov("c0369", "docs.spec.luau")] = true,
	[ov("c0441", "lessons-and-docs.spec.luau")] = true,
	[ov("c0447", "docs-and-gate.spec.luau")] = true,
	[ov("c0447", "go-parity.spec.luau")] = true,
	[ov("c0447", "go-status.spec.luau")] = true,
	[ov("c0447", "reach-check.spec.luau")] = true,
	[ov("c0455", "docs.spec.luau")] = true,
	[ov("c0457", "boilerplate.spec.luau")] = true,
	[ov("c0462", "fixture.spec.luau")] = true,
	[ov("c0463", "docs-and-loops.spec.luau")] = true,
	[ov("c0466", "wiring.spec.luau")] = true,
	[ov("c0488", "treehash.spec.luau")] = true,
	[ov("c0489", "layout-and-treehash.spec.luau")] = true,
	[ov("c0493", "cachepaths-shared.spec.luau")] = true,
	[ov("c0493", "promote-isolation.spec.luau")] = true,
	[ov("c0493", "select-isolation.spec.luau")] = true,
	[ov("c0494", "docs-preflight.spec.luau")] = true,
	[ov("c0522", "cmd-dispatch.spec.luau")] = true,
	[ov("c0523", "cmd-dispatch.spec.luau")] = true,
	[ov("c0545", "concurrency.spec.luau")] = true,
	[ov("c0545", "removal.spec.luau")] = true,
	[ov("c0547", "cmd-dispatch.spec.luau")] = true,
	[ov("c0552", "cmd-dispatch.spec.luau")] = true,
	[ov("c0560", "hook.spec.luau")] = true,
	[ov("c0572", "dispatch-timeouts.spec.luau")] = true,
	[ov("c0581", "docs.spec.luau")] = true,
	[ov("c0581", "runner-suspended.spec.luau")] = true,
	[ov("c0585", "runner.spec.luau")] = true,
	[ov("c0594", "port_golden_test.go")] = true,
	[ov("c0594", "port_cases_run_test.go")] = true,
	[ov("c0594", "golden-vacuous-exempt__write-and-check.txt")] = true,
	[ov("c0594", "golden-guard-bash__verdicts.txt")] = true,
	[ov("c0594", "golden-reach-check__sound-and-dual.txt")] = true,
	[ov("c0594", "golden-dispatch__chain-design.txt")] = true,
	[ov("c0594", "golden-dispatch__design-step.txt")] = true,
	[ov("c0594", "golden-dispatch__files-a-review.txt")] = true,
	[ov("c0594", "golden-dispatch__new.txt")] = true,
	[ov("c0594", "golden-dispatch__new-in-a-project.txt")] = true,
	-- The goldens the design (Goldens, E9) puts in both porttest copies, and the run list that wires them: the three W2
	-- commands' captures, go-status's with run in Go, and cacheCases in port_cases_test.go
	[ov("c0594", "golden-go-status__lists.txt")] = true,
	[ov("c0594", "golden-proof-cache__keys-and-usage.txt")] = true,
	[ov("c0594", "golden-settings__gate-keys.txt")] = true,
	[ov("c0594", "golden-static-cache__targets-and-usage.txt")] = true,
	[ov("c0594", "port_cases_test.go")] = true,
	[ov("d0297", "cli.spec.luau")] = true,
	[ov("d0603", "proc-guard.spec.luau")] = true,
	[ov("d0605", "watch-extend.spec.luau")] = true,
	[ov("f0464", "docs.spec.luau")] = true,
	[ov("f0465", "docs-and-handoff.spec.luau")] = true,
	[ov("f0472", "docs.spec.luau")] = true,
	[ov("f0475", "doctor-cli.spec.luau")] = true,
	[ov("f0480", "go-suite.spec.luau")] = true,
	[ov("f0480", "install.spec.luau")] = true,
	[ov("f0480", "path-dispatch.spec.luau")] = true,
	[ov("f0480", "payload-cmds.spec.luau")] = true,
	[ov("f0480", "refresh-user.spec.luau")] = true,
	[ov("f0480", "shared-cache.spec.luau")] = true,
	[ov("f0480", "version.spec.luau")] = true,
	[ov("f0480", "znlib.luau")] = true,
	[ov("f0483", "go-suite.spec.luau")] = true,
	[ov("f0486", "first-install.spec.luau")] = true,
	[ov("f0486", "release.spec.luau")] = true,
	[ov("f0486", "upgrade.spec.luau")] = true,
	[ov("f0486", "upgrade-guards.spec.luau")] = true,
	[ov("f0486", "upgrade-refusals.spec.luau")] = true,
	[ov("f0486", "znlib.luau")] = true,
	[ov("f0490", "root-project.spec.luau")] = true,
	[ov("f0507", "runner.spec.luau")] = true,
	-- W2 (2026-12-16, G11): parity, text-pin and fixture specs that landed or changed after the W1 prep
	[ov("c0081", "publish-guard.spec.luau")] = true,
	[ov("c0494", "lineup-invariants.spec.luau")] = true,
	[ov("c0520", "projects.spec.luau")] = true,
	[ov("c0521", "go-hygiene.spec.luau")] = true,
	[ov("c0521", "reap-parity.luau")] = true,
	[ov("c0522", "guess-and-rework.spec.luau")] = true,
	[ov("c0522", "new-status-close.spec.luau")] = true,
	[ov("c0522", "parity-cmds.spec.luau")] = true,
	[ov("c0522", "raft-lifecycle-cmds.spec.luau")] = true,
	[ov("c0523", "commit-finish-restack-salvage-done.spec.luau")] = true,
	[ov("c0523", "parity-cmds.spec.luau")] = true,
	[ov("c0523", "ready-stop-start.spec.luau")] = true,
	[ov("c0523", "worktree-focus-check.spec.luau")] = true,
	[ov("c0547", "audit-skills-doctor.spec.luau")] = true,
	[ov("c0547", "model-capture-busy.spec.luau")] = true,
	[ov("c0547", "parity-cmds.spec.luau")] = true,
	[ov("c0547", "stack-checkdesign-lessons-trace.spec.luau")] = true,
	[ov("c0552", "parity-cmds.spec.luau")] = true,
	[ov("c0609", "docs-and-guards.spec.luau")] = true,
	[ov("c0609", "gate-app-gocache.spec.luau")] = true,
	[ov("c0609", "settings-luau.spec.luau")] = true,
	[ov("c0609", "sync-async.spec.luau")] = true,
	[ov("c0610", "docs-and-guards.spec.luau")] = true,
	[ov("c0610", "worktree-prune-all-merged.spec.luau")] = true,
	[ov("c0613", "check-and-finish-reuse.spec.luau")] = true,
	[ov("c0613", "done-proof-reuse.spec.luau")] = true,
	[ov("c0613", "go-parity.spec.luau")] = true,
	[ov("c0613", "guards-and-docs.spec.luau")] = true,
	[ov("c0614", "guards-and-docs.spec.luau")] = true,
	[ov("d0634", "dispatch-gitpath.spec.luau")] = true,
	[ov("d0634", "reap-gotest.spec.luau")] = true,
	[ov("d0634", "shell-gitpath.spec.luau")] = true,
	[ov("f0612", "bind-vet.spec.luau")] = true,
	[ov("f0616", "docs-and-guards.spec.luau")] = true,
	-- Owner ruling 2026-12-16 (R0319 Q1 A): the promoted specs that reached the deleted engine, narrowed onto Go
	[ov("c0193", "finishes.spec.luau")] = true,
	[ov("c0283", "publish.spec.luau")] = true,
	[ov("c0302", "maintip.spec.luau")] = true,
	[ov("c0322", "wiring.spec.luau")] = true,
	[ov("c0463", "check-cli.spec.luau")] = true,
	-- by its folder's name: renamed.id maps c0500 through the compaction map to another item
	[`{ACC_PREFIX}c0500/promoted-specs.spec.luau`] = true,
	[ov("c0546", "go-hygiene.spec.luau")] = true,
	[ov("c0610", "cleanup-and-scratch.spec.luau")] = true,
	[ov("c0610", "stamping.spec.luau")] = true,
	-- Owner ruling 2026-12-16 (R0319 Q2 A): the rename table's forbidden literal is split
	[ov("c0114", "rewrites.luau")] = true,
	-- The same split for the deleted engine main a fixture names as data, so ./zn go-status counts no spec reaching it
	[ov("c0114", "finished.spec.luau")] = true,
	[ov("c0463", "promote-cli.spec.luau")] = true,
	-- R0319 final-review-001 F1 (the Q1 A ruling's class, applied to the specs it did not list): each read a file the
	-- cutover deleted, so it is narrowed onto what holds the same rule now, keeping every case
	[ov("c0172", "narrowed.spec.luau")] = true,
	[ov("c0447", "overrides.spec.luau")] = true,
	-- by its folder's name: renamed.id maps c0060 through the compaction map to another item
	[`{ACC_PREFIX}c0060/retrofit.spec.luau`] = true,
	[ov("c0302", "fixtures.spec.luau")] = true,
	[ov("c0322", "expectation.spec.luau")] = true,
	[ov("c0474", "review-table-checks.spec.luau")] = true,
	[`{ACC_PREFIX}c0500/isolated-pins.spec.luau`] = true,
	[`{ACC_PREFIX}c0500/tooling-specs.spec.luau`] = true,
	[`{ACC_PREFIX}c0500/lineup.luau`] = true,
	[ov("c0613", "gate-proof-cache.spec.luau")] = true,
	[ov("c0614", "home-static-cache.spec.luau")] = true,
	[ov("c0614", "luau-incremental.spec.luau")] = true,
}

-- Non-white-box files allowed to retire whole files or individual cases per ### Spec replacements in c0524.md.
local RETIREMENT_FILES: { [string]: boolean } = {
	[ov("c0114", "layout.spec.luau")] = true,
	[ov("c0138", "kept.spec.luau")] = true,
	[ov("c0191", "bounded.spec.luau")] = true,
	[ov("c0191", "engine-cpu.spec.luau")] = true,
	[ov("c0191", "proof-bounded.luau")] = true,
	[ov("c0191", "proof-limits.luau")] = true,
	[ov("c0441", "lessons-and-docs.spec.luau")] = true,
	[ov("c0441", "local-limit.spec.luau")] = true,
	[ov("c0441", "real-watches.spec.luau")] = true,
	[ov("c0441", "split-layout.spec.luau")] = true,
	[ov("c0441", "watch-trace.spec.luau")] = true,
	[ov("c0447", "go-parity.spec.luau")] = true,
	[ov("c0466", "wiring.spec.luau")] = true,
	[ov("c0488", "treehash.spec.luau")] = true,
	[ov("d0603", "proc-guard.spec.luau")] = true,
	-- Owner ruling 2026-12-16 (R0319 Q2 A): requires ./checkpaths, the re-export of the deleted engine module
	[ov("c0120", "check-paths.spec.luau")] = true,
	-- R0319 final-review-001 F1: whole-file or structural pins whose only subject is a file the cutover retired
	-- (c0114/classified, c0369/approve-branch and approve-main, c0120/check-paths, c0117/models with c0474/pin-scope
	-- and tooling/models-pin); the rules those files held, where they live on, are Go tests and the c0500 driver
	[ov("c0266", "pinned.spec.luau")] = true,
	[ov("c0283", "overrides.spec.luau")] = true,
	[ov("c0371", "uses-module.spec.luau")] = true,
	[ov("c0572", "overrides-pinned.spec.luau")] = true,
}

-- W2 (2026-12-16): the white-box retirement covers z-nile/tests/tooling/ too (go-migration.md, Owner Ruling #3).
local TOOLING_PREFIX = "z-nile/" .. "tests/" .. "tooling/"
-- The surviving tooling specs c0524 rewires onto Go zn (Design section 7 and W2 section 10); any other change to a
-- tooling spec is a deletion of a white-box spec.
local SURVIVING_TOOLING: { [string]: boolean } = {}
for _, name in
	{
		"boundcmd-cap",
		"cachepaths-shared-unit",
		"fence-every-home",
		"finish-deleted",
		"gate-engine-guards",
		"gate-proof-tracker",
		"kzone",
		"live-gate",
		"luau-suspend-callers",
		"migrate-odd",
		"own-acceptance-callers",
		"repo-fence",
		"runner-children-env",
		"runner-suspended-edges",
		"settings",
		-- R0319 final-review-001 F1: its counts follow slow.tsv, which lost the deleted specs' rows
		"slow-tier",
		"speccache-regressions",
		"stack-fix",
		"stack-land",
		"trace-out-cache",
		"tracker-guarded",
		-- Owner ruling 2026-12-16 (R0319 Q1 A): its next-number case runs the Go store
		"tracker-review-guards",
		"watch-map",
		"watchcmd-multi",
	}
do
	SURVIVING_TOOLING[`{TOOLING_PREFIX}{name}.spec.luau`] = true
end

-- Cases a surviving tooling spec renamed to what they now check (owner ruling 2026-12-16, R0319 Q2 A): the gate runs
-- no engine-locals stage (G7), so the old names claimed what is no longer true
local RENAMED_CASES: { [string]: { [string]: string } } = {
	[`{TOOLING_PREFIX}gate-engine-guards.spec.luau`] = {
		["fails the gate when the local-limit count is red"] = "a red local-limit count cannot fail the gate: the gate never asks for one",
		["runs lune run z-nile/local-limit when z-nile is in the run, and not when only another project is"] = "runs no engine-locals stage (c0524 G7), whether z-nile is in the run or only another project is",
	},
	-- R0319 final-review-001 F1: slow.tsv keeps 65 rows once the deleted specs' rows went with them
	[`{TOOLING_PREFIX}slow-tier.spec.luau`] = {
		["names 104 existing z-nile specs with their recorded seconds"] = "names 65 existing z-nile specs with their recorded seconds",
	},
}

-- The shared test helpers c0524 may change, and how (W2): loops and scanners only lose entries for deleted files and
-- modules, modelspin goes, testsettings arrives (moved from z-nile/lib/settings.luau).
local LIB_PREFIX = "z-nile/" .. "tests/" .. "lib/"
local LIB_CHANGED: { [string]: boolean } = {}
for _, name in
	{
		"cachepaths",
		"fence",
		"fencerules",
		"homespec",
		"hostile",
		"loops",
		"scanners",
		"speccache",
		"suspend",
	}
do
	LIB_CHANGED[`{LIB_PREFIX}{name}.luau`] = true
end
local LIB_DELETED: { [string]: boolean } = { [`{LIB_PREFIX}modelspin.luau`] = true }
local LIB_ADDED: { [string]: boolean } =
	{ [`{LIB_PREFIX}testsettings.luau`] = true, [`{LIB_PREFIX}donecheck.luau`] = true }

-- the require targets of a Luau text's code lines (comments skipped)
local function requiresOf(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		if string.match(line, "^%s*%-%-") == nil then
			for target in string.gmatch(line, REQ_PAT) do
				table.insert(out, target)
			end
		end
	end
	return out
end

-- a relative require resolved against the requiring file's folder, `..` collapsed (nil when it climbs out of the tree)
local function resolveRelative(fromRel: string, target: string): string?
	if string.sub(target, 1, 2) ~= "./" and string.sub(target, 1, 3) ~= "../" then
		return nil
	end
	local parts: { string } = {}
	for seg in string.gmatch(string.match(fromRel, "^(.*)/[^/]+$") or "", "[^/]+") do
		table.insert(parts, seg)
	end
	for seg in string.gmatch(target, "[^/]+") do
		if seg == ".." then
			if #parts == 0 then
				return nil
			end
			table.remove(parts)
		elseif seg ~= "." then
			table.insert(parts, seg)
		end
	end
	return table.concat(parts, "/")
end

local function isQ3CWhiteBox(baseText: string, rel: string?): boolean
	local enginePrefix = "@" .. "znile/engine/"
	local libPrefix = "@" .. "znile/lib/"
	local scriptsPrefix = "@" .. "scripts/"
	for line in string.gmatch(baseText, "[^\n]+") do
		if string.match(line, "^%s*%-%-") ~= nil then
			continue
		end
		for target in string.gmatch(line, REQ_PAT) do
			if
				string.sub(target, 1, #enginePrefix) == enginePrefix
				or string.sub(target, 1, #libPrefix) == libPrefix
				or string.sub(target, 1, #scriptsPrefix) == scriptsPrefix
				or string.find(target, "engine/", 1, true) ~= nil
				or string.find(target, "modelspin", 1, true) ~= nil
				or string.find(target, "ondisk", 1, true) ~= nil
				or string.find(target, "c0120/checkpaths", 1, true) ~= nil
			then
				return true
			end
			local resolved = if rel then resolveRelative(rel, target) else nil
			if
				resolved
				and (
					string.sub(resolved, 1, #"z-nile/engine/") == "z-nile/engine/"
					or string.sub(resolved, 1, #"z-nile/lib/") == "z-nile/lib/"
					or string.sub(resolved, 1, #"scripts/") == "scripts/"
				)
			then
				return true
			end
		end
	end
	return false
end

local function extractCases(text: string): { string }
	local norm = pin.normalise(text)
	local out: { string } = {}
	for name in string.gmatch(norm, 'it%(%s*"([^"\n]+)"') do
		table.insert(out, name)
	end
	return out
end

local function commentedAssertions(text: string): { [string]: number }
	local norm = pin.normalise(text)
	local counts: { [string]: number } = {}
	for line in string.gmatch(norm, "[^\n]+") do
		if string.match(line, "%-%-.*t%.expect%(") or string.match(line, "%-%-.*t%.assert%(") then
			counts[line] = (counts[line] or 0) + 1
		end
	end
	return counts
end

local function walkLuau(dirRel: string, skipDirRel: string, out: { string })
	local full = `{TOP}/{dirRel}`
	if not fs.isDir(full) then
		return
	end
	for _, name in fs.readDir(full) do
		local child = `{dirRel}/{name}`
		if child == skipDirRel then
			continue
		end
		if fs.isDir(`{TOP}/{child}`) then
			walkLuau(child, skipDirRel, out)
		elseif string.sub(name, -5) == ".luau" then
			table.insert(out, child)
		end
	end
end

local FORBIDDEN_PATTERNS = {
	"z-nile/lib/bounded.pl",
	"z-nile/lib/gatequeue.pl",
	"z-nile/lib/measure.pl",
	"z-nile/lib/replace-file.pl",
	"z-nile/engine/wrap",
	"cmd/znpack",
	"lune.sum",
	"internal/payload",
	"internal/lunepin",
	'"run", "z-nile/roots"',
	'"run", "z-nile/affected"',
	'"run", "z-nile/watch-check"',
	'"run", "z-nile/reach-check"',
	'"run", "z-nile/go-parity"',
	'"run", "z-nile/specs"',
	'"run", "z-nile/guard-bash"',
	'"run", "z-nile/local-limit"',
	'"run", "z-nile/watch-trace"',
	"lune run z-nile/roots",
	"lune run z-nile/affected",
	"lune run z-nile/watch-check",
	"lune run z-nile/reach-check",
	"lune run z-nile/go-parity",
	"lune run z-nile/local-limit",
	"lune run z-nile/watch-trace",
	'"run", "z-nile/settings"',
	'"run", "z-nile/proof-cache"',
	'"run", "z-nile/static-cache"',
	"lune run z-nile/settings",
	"lune run z-nile/proof-cache",
	"lune run z-nile/static-cache",
}

return t.spec("c0524 AC8 narrowed and Q3C-retired promoted acceptance spec guard", function(it)
	it(
		"narrowed and Q3C-retired promoted acceptance specs stay within Overrides:, preserve all unretired cases/assertions, and leave zero legacy engine invocations",
		function()
			-- 1. Permanent post-cutover check across all surviving promoted specs (excluding c0524's own folder)
			local ownDir = `{ACC_PREFIX}{renamed.id("c0524")}`
			local allFiles: { string } = {}
			walkLuau(string.sub(ACC_PREFIX, 1, -2), ownDir, allFiles)
			-- W2: the surviving tooling specs are held to the same patterns
			walkLuau(string.sub(TOOLING_PREFIX, 1, -2), ownDir, allFiles)
			table.sort(allFiles)
			t.assert(#allFiles > 0, "expected promoted acceptance specs to exist")

			local legacyHits: { string } = {}
			for _, rel in allFiles do
				local text = fs.readFile(`{TOP}/{rel}`)
				for line in string.gmatch(text, "[^\n]+") do
					if string.match(line, "^%s*%-%-") == nil then
						for _, pat in FORBIDDEN_PATTERNS do
							if string.find(line, pat, 1, true) ~= nil then
								table.insert(legacyHits, `{rel}: {pat}`)
								break
							end
						end
					end
				end
			end
			t.expect(legacyHits).toEqual({})

			-- 2. On the sequestered delivery branch, audit every modified or deleted promoted file against merge-base
			if IS_SEQUESTERED then
				local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
				t.assert(mb.ok, `git merge-base origin/main HEAD failed: {mb.stderr}`)
				local baseSha = trim(mb.stdout)
				local diff = process.exec(
					"git",
					{ "diff", "--name-status", "--no-renames", baseSha, "HEAD", "--", ACC_PREFIX },
					{ cwd = TOP }
				)
				t.assert(diff.ok, `git diff failed: {diff.stderr}`)

				local undeclared: { string } = {}
				local badDeletes: { string } = {}
				local droppedCases: { string } = {}
				local commentedOut: { string } = {}
				for line in string.gmatch(diff.stdout, "[^\n]+") do
					local status, rel = string.match(line, "^(%S+)\t(.+)$")
					if not status or not rel then
						continue
					end
					if
						string.sub(rel, -10) == "/watch.txt"
						or string.sub(rel, 1, #ownDir + 1) == ownDir .. "/"
					then
						continue
					end
					if status == "D" then
						-- Deletions are allowed only for Q3C white-box Engine Luau specs/helpers or explicit RETIREMENT_FILES
						local show = process.exec("git", { "show", `{baseSha}:{rel}` }, { cwd = TOP })
						if
							not RETIREMENT_FILES[rel] and not (show.ok and isQ3CWhiteBox(show.stdout, rel))
						then
							table.insert(badDeletes, rel)
						end
						continue
					end
					if not ALLOWED_OVERRIDES[rel] then
						table.insert(undeclared, rel)
						continue
					end
					if string.sub(rel, -10) == ".spec.luau" and fs.isFile(`{TOP}/{rel}`) then
						local show = process.exec("git", { "show", `{baseSha}:{rel}` }, { cwd = TOP })
						if show.ok then
							local headText = fs.readFile(`{TOP}/{rel}`)
							if not RETIREMENT_FILES[rel] then
								local headCases: { [string]: boolean } = {}
								for _, name in extractCases(headText) do
									headCases[name] = true
								end
								for _, name in extractCases(show.stdout) do
									if not headCases[name] then
										table.insert(droppedCases, `{rel}: dropped case "{name}"`)
									end
								end
							end
							local baseC = commentedAssertions(show.stdout)
							local headC = commentedAssertions(headText)
							for cLine, count in headC do
								if count > (baseC[cLine] or 0) then
									table.insert(commentedOut, `{rel}: {cLine}`)
								end
							end
						end
					end
				end
				t.expect(undeclared).toEqual({})
				t.expect(badDeletes).toEqual({})
				t.expect(droppedCases).toEqual({})
				t.expect(commentedOut).toEqual({})
			end
		end
	)

	it(
		"white-box tooling retirement and the shared test helpers loops, scanners, modelspin, ondisk and checkpaths stay within c0524's coverage",
		function()
			-- 1. Permanent: no surviving spec or helper under z-nile/tests requires a retired white-box helper or a deleted
			-- engine/lib module, and the scanning-loop list and the hostile sweep name only files and modules that exist.
			local live: { string } = {}
			walkLuau("z-nile/tests", "", live)
			table.sort(live)
			local reaching: { string } = {}
			for _, rel in live do
				if string.sub(rel, -5) == ".luau" then
					for _, target in requiresOf(fs.readFile(`{TOP}/{rel}`)) do
						local resolved = resolveRelative(rel, target)
						if
							string.find(target, "modelspin", 1, true)
							or string.find(target, "ondisk", 1, true)
							or string.find(target, "c0120/checkpaths", 1, true)
							or string.sub(target, 1, #("@" .. "znile/engine/")) == "@" .. "znile/engine/"
							or string.sub(target, 1, #("@" .. "znile/lib/")) == "@" .. "znile/lib/"
							or (
								resolved ~= nil
								and (
									string.sub(resolved, 1, 14) == "z-nile/engine/"
									or string.sub(resolved, 1, 11) == "z-nile/lib/"
								)
							)
						then
							table.insert(reaching, `{rel}: {target}`)
						end
					end
				end
			end
			t.expect(reaching).toEqual({})
			for _, rel in
				{
					`{LIB_PREFIX}modelspin.luau`,
					`{ACC_PREFIX}{renamed.id("c0042")}/ondisk.luau`,
					`{ACC_PREFIX}{renamed.id("c0120")}/checkpaths.luau`,
				}
			do
				t.expect(`{rel} exists: {fs.isFile(`{TOP}/{rel}`)}`).toBe(`{rel} exists: false`)
			end
			local loopsText = fs.readFile(`{TOP}/{LIB_PREFIX}loops.luau`)
			local staleLoops: { string } = {}
			for key in string.gmatch(loopsText, '\n\t%["([^"]+%.luau)"%]%s*=%s*{') do
				if not fs.isFile(`{TOP}/{key}`) then
					table.insert(staleLoops, key)
				end
			end
			t.expect(staleLoops).toEqual({})
			local scannersText = fs.readFile(`{TOP}/{LIB_PREFIX}scanners.luau`)
			t.expect(string.find(scannersText, 'module = "@znile/', 1, true) == nil).toBe(true)

			-- 2. Sequestered: the branch's changes to z-nile/tests/tooling and z-nile/tests/lib stay within the coverage.
			if not IS_SEQUESTERED then
				return
			end
			local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
			t.assert(mb.ok, `git merge-base origin/main HEAD failed: {mb.stderr}`)
			local baseSha = trim(mb.stdout)
			local diff = process.exec(
				"git",
				{ "diff", "--name-status", "--no-renames", baseSha, "HEAD", "--", TOOLING_PREFIX, LIB_PREFIX },
				{ cwd = TOP }
			)
			t.assert(diff.ok, `git diff failed: {diff.stderr}`)
			local outside: { string } = {}
			local dropped: { string } = {}
			for line in string.gmatch(diff.stdout, "[^\n]+") do
				local status, rel = string.match(line, "^(%S+)\t(.+)$")
				if not status or not rel then
					continue
				end
				local inTooling = string.sub(rel, 1, #TOOLING_PREFIX) == TOOLING_PREFIX
				if inTooling then
					if string.sub(rel, -10) == ".watch.txt" then
						continue
					end
					if status == "D" then
						local show = process.exec("git", { "show", `{baseSha}:{rel}` }, { cwd = TOP })
						if not (show.ok and isQ3CWhiteBox(show.stdout, rel)) then
							table.insert(outside, `{rel}: deleted but not white-box`)
						end
					elseif not SURVIVING_TOOLING[rel] then
						table.insert(outside, `{rel}: {status} outside the surviving tooling list`)
					elseif status == "M" then
						local show = process.exec("git", { "show", `{baseSha}:{rel}` }, { cwd = TOP })
						if show.ok then
							local headCases: { [string]: boolean } = {}
							for _, name in extractCases(fs.readFile(`{TOP}/{rel}`)) do
								headCases[name] = true
							end
							-- both names as extractCases gives them (normalised: an item id reads ID)
							local renames: { [string]: string } = {}
							local rawRenames = RENAMED_CASES[rel]
							if rawRenames then
								for was, now in rawRenames do
									renames[pin.normalise(was)] = pin.normalise(now)
								end
							end
							for _, name in extractCases(show.stdout) do
								local renamedTo = renames[name]
								if not headCases[name] and not (renamedTo and headCases[renamedTo]) then
									table.insert(dropped, `{rel}: dropped case "{name}"`)
								end
							end
						end
					end
				else
					local ok = (status == "M" and LIB_CHANGED[rel])
						or (status == "D" and LIB_DELETED[rel])
						or (status == "A" and LIB_ADDED[rel])
					if not ok then
						table.insert(outside, `{rel}: {status} outside the helper coverage`)
					end
				end
			end
			t.expect(outside).toEqual({})
			t.expect(dropped).toEqual({})

			-- loops and scanners only lose the entries of deleted files and modules
			local function keysOf(text: string, pat: string): { [string]: boolean }
				local out: { [string]: boolean } = {}
				for k in string.gmatch(text, pat) do
					out[k] = true
				end
				return out
			end
			local baseLoops = process.exec(
				"git",
				{ "show", `{baseSha}:{LIB_PREFIX}loops.luau` },
				{ cwd = TOP }
			)
			t.assert(baseLoops.ok, "git show loops.luau at the merge base failed")
			local headLoopKeys = keysOf(loopsText, '\n\t%["([^"]+)"%]%s*=%s*{')
			local wrongLoops: { string } = {}
			for key in keysOf(baseLoops.stdout, '\n\t%["([^"]+)"%]%s*=%s*{') do
				if not headLoopKeys[key] and fs.isFile(`{TOP}/{key}`) then
					table.insert(wrongLoops, key)
				end
			end
			table.sort(wrongLoops)
			t.expect(wrongLoops).toEqual({})
			local baseScanners = process.exec(
				"git",
				{ "show", `{baseSha}:{LIB_PREFIX}scanners.luau` },
				{ cwd = TOP }
			)
			t.assert(baseScanners.ok, "git show scanners.luau at the merge base failed")
			local headNames = keysOf(scannersText, 'name = "([^"]+)"')
			local wrongCases: { string } = {}
			for name, module in string.gmatch(baseScanners.stdout, 'name = "([^"]+)",%s*module = "([^"]+)"') do
				local mod: string = module or ""
				if not headNames[name] and string.sub(mod, 1, 7) ~= "@znile/" then
					table.insert(wrongCases, `{name} ({mod})`)
				end
			end
			table.sort(wrongCases)
			t.expect(wrongCases).toEqual({})
		end
	)
end)
