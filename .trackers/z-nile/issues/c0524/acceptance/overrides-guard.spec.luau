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
}

local function isQ3CWhiteBox(baseText: string): boolean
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
}

return t.spec("c0524 AC8 narrowed and Q3C-retired promoted acceptance spec guard", function(it)
	it(
		"narrowed and Q3C-retired promoted acceptance specs stay within Overrides:, preserve all unretired cases/assertions, and leave zero legacy engine invocations",
		function()
			-- 1. Permanent post-cutover check across all surviving promoted specs (excluding c0524's own folder)
			local ownDir = `{ACC_PREFIX}{renamed.id("c0524")}`
			local allFiles: { string } = {}
			walkLuau(string.sub(ACC_PREFIX, 1, -2), ownDir, allFiles)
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
						if not RETIREMENT_FILES[rel] and not (show.ok and isQ3CWhiteBox(show.stdout)) then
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
end)
