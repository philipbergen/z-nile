--!strict
-- c0613 AC1: z-nile/check.sh --affected writes atomic content-addressed gate-affected proof receipts under
-- ZN_PROOF_CACHE_DIR (~/.cache/zn/proofs/ by default) on clean committed trees (including fresh worktrees
-- fetching globalTypes.d.luau before check-gate), reuses them across tracker-only commits and
-- --project review checks without invoking compilers/specs, never reads/writes gate receipts on --static,
-- never lets --base receipts poison default --affected, never caches dirty trees or failures, and
-- invalidates/bypasses on blast-radius edits, sequestered .luau edits, tool pins, origin/main settings.toml
-- changes, selected spec changes, corrupt/oversized/symlink receipts or dirs, --full, and ZN_PROOF_CACHE=off.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0613-gate-proof`
local REAL_HOME = process.env.HOME or ""
local REAL_LUNE = trim(process.exec("sh", { "-c", "command -v lune" }).stdout)
local LUNE_VER = string.match(trim(process.exec("lune", { "--version" }).stdout), "%S+$") or "0.10.5"
local REQ = "req" .. "uire"

local REGISTRY = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
	"",
}, "\n")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function countLines(path: string, needle: string): number
	if not fs.isFile(path) then
		return 0
	end
	local n = 0
	for line in string.gmatch(fs.readFile(path), "[^\n]+") do
		if has(line, needle) then
			n += 1
		end
	end
	return n
end

local function listJsonFiles(dir: string): { string }
	local out: { string } = {}
	if not fs.isDir(dir) then
		return out
	end
	for _, name in fs.readDir(dir) do
		if string.sub(name, -5) == ".json" then
			table.insert(out, name)
		end
	end
	table.sort(out)
	return out
end

local function makeRepo(name: string): (string, string, { [string]: string }, string, string, string)
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	local origin = `{dir}/origin.git`
	local repo = `{dir}/repo`
	local bin = `{dir}/bin`
	local fakeHome = `{dir}/home`
	local proofDir = `{dir}/proofs`
	local log = `{dir}/calls.log`
	fs.writeDir(dir)
	fs.writeDir(bin)
	fs.writeDir(proofDir)
	fs.writeDir(`{fakeHome}/.lune/.typedefs/{LUNE_VER}`)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", origin }).ok, "init bare")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "init repo")
	fixture.git(repo, { "config", "user.name", "c0613-gate" })
	fixture.git(repo, { "config", "user.email", "c0613-gate@example.invalid" })
	fixture.git(repo, { "remote", "add", "origin", origin })

	engine.copy(TOP, repo)
	writeFile(`{repo}/z-nile/projects.toml`, REGISTRY)
	for _, rmDir in { "z-nile/skills", "z-nile/go", "z-nile/app", ".agents" } do
		if fs.isDir(`{repo}/{rmDir}`) then
			fs.removeDir(`{repo}/{rmDir}`)
		end
	end
	for _, p in { "pickman", "z-nile" } do
		fs.writeDir(`{repo}/.trackers/{p}/issues`)
		writeFile(`{repo}/.trackers/{p}/issues/.gitkeep`, "")
	end
	for _, cfg in { ".luaurc", "z-nile/.luaurc", "rokit.toml", "stylua.toml", "selene.toml" } do
		if fs.isFile(`{TOP}/{cfg}`) then
			writeFile(`{repo}/{cfg}`, fs.readFile(`{TOP}/{cfg}`))
		end
	end
	writeFile(`{repo}/.gitignore`, ".cache/\nsourcemap.json\n")
	writeFile(
		`{repo}/z-nile/settings.toml`,
		'[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "suspended"\nmutants = "suspended"\n'
	)
	writeFile(`{repo}/pickman/.luaurc`, '{\n  "languageMode": "strict"\n}\n')
	writeFile(
		`{repo}/pickman/default.project.json`,
		'{ "name": "pickman", "tree": { "$className": "DataModel", "Shared": { "$path": "src/shared" } } }\n'
	)
	writeFile(`{repo}/pickman/src/shared/main.luau`, '--!strict\nreturn "v1"\n')
	writeFile(
		`{repo}/pickman/tests/unit/main.spec.luau`,
		`--!strict\nlocal t = {REQ}("@tests/lib/t")\nreturn t.spec("main", function(it)\n\tit("passes", function()\n\t\tt.expect(1).toBe(1)\n\tend)\nend)\n`
	)
	writeFile(`{repo}/pickman/tests/unit/main.watch.txt`, "pickman/src/shared/main.luau\n")
	writeFile(`{repo}/pickman/tests/run.luau`, 'print("SPEC_RAN")\n')
	local repoCache = `{repo}/.` .. "cache"
	writeFile(`{repoCache}/globalTypes.d.luau`, "-- stub defs v1\n")

	local logSnippet = 'printf "%s|%s\\n" "$(basename "$0")" "$*" >> "$STUB_LOG"\n'
	writeFile(
		`{bin}/stylua`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "stylua ${STUB_STYLUA_VER:-2.5.2}"; exit 0; fi\n'
			.. logSnippet
			.. 'if [ -n "${STUB_FAIL_STYLUA:-}" ]; then echo "stylua boom" >&2; exit 1; fi\n'
			.. 'for a; do case "$a" in *bad_format.luau|pickman/src|pickman) if [ -f pickman/src/shared/bad_format.luau ] && grep -q "BAD_FORMAT" pickman/src/shared/bad_format.luau 2>/dev/null; then echo "stylua bad_format" >&2; exit 1; fi ;; esac; done\n'
			.. "exit 0\n"
	)
	writeFile(
		`{bin}/selene`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "selene ${STUB_SELENE_VER:-0.31.0}"; exit 0; fi\n'
			.. logSnippet
			.. "exit 0\n"
	)
	writeFile(
		`{bin}/rojo`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "Rojo ${STUB_ROJO_VER:-7.7.1}"; exit 0; fi\n'
			.. logSnippet
			.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n'
			.. '[ -n "$o" ] && echo "{}" > "$o"\nexit 0\n'
	)
	writeFile(
		`{bin}/luau-lsp`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "${STUB_LSP_VER:-1.70.1}"; exit 0; fi\n'
			.. logSnippet
			.. "exit 0\n"
	)
	writeFile(
		`{bin}/curl`,
		"#!/bin/sh\n"
			.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n'
			.. '[ -n "$o" ] && printf "%s\\n" "-- stub defs v1" > "$o"\nexit 0\n'
	)
	writeFile(
		`{bin}/lune`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "run" ] && [ "$2" = "tests/run" ]; then printf "spec_runner|%s\\n" "$*" >> "$STUB_LOG"; fi\n'
			.. `HOME="{REAL_HOME}" exec "{REAL_LUNE}" "$@"\n`
	)
	for _, tool in { "stylua", "selene", "rojo", "luau-lsp", "curl", "lune" } do
		process.exec("chmod", { "+x", `{bin}/{tool}` })
	end

	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed" })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })
	fixture.git(repo, { "checkout", "-q", "-b", "work" })

	local env: { [string]: string } = {
		PATH = `{bin}:{process.env.PATH or ""}`,
		HOME = fakeHome,
		STUB_LOG = log,
		ZN_MEASURED = "1",
		ZN_STATIC_CACHE = "off",
		ZN_PROOF_CACHE_DIR = proofDir,
	}
	return repo, origin, env, log, proofDir, dir
end

return t.spec("c0613 AC1: gate-affected content-addressed proof receipts", function(it)
	it(
		"check.sh --affected writes atomic proof receipt on clean committed tree, hits warm cache in fresh worktrees without pre-existing globalTypes.d.luau, and reuses receipts across tracker-only commits and --project review checks without invoking compilers or specs",
		function()
			-- c0524: the proof cache is Go (z-nile/go/internal/cmd/proofcache); z-nile/proof-cache.luau is gone
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/cmd/proofcache/cmd.go`),
				"missing the Go proof cache"
			)
			local repo, _, env, log, proofDir, dir = makeRepo("reuse")

			-- Committed code edit on clean tree -> cold run executes compilers & specs and writes 1 receipt
			writeFile(`{repo}/pickman/src/shared/main.luau`, '--!strict\nreturn "v2"\n')
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "edit pickman src" })
			fs.writeFile(log, "")
			local cold = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(cold.ok, `cold affected failed: {cold.stdout}{cold.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)
			t.expect(countLines(log, "rojo|") > 0).toBe(true)
			t.expect(countLines(log, "spec_runner|") > 0).toBe(true)
			local receipts = listJsonFiles(proofDir)
			t.expect(#receipts).toBe(1)

			-- Subsequent tracker-only commit (trace.md + final-review-001.md) -> warm hit with 0 compilers/specs
			writeFile(`{repo}/.trackers/pickman/rafts/active/R0001/trace.md`, "# Trace: R0001\n")
			writeFile(
				`{repo}/.trackers/pickman/rafts/active/R0001/final-review-001.md`,
				"# Review 001\nVerdict: approve\n"
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "tracker-only review commit" })
			fs.writeFile(log, "")
			local warm = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(warm.ok, `warm affected failed: {warm.stdout}{warm.stderr}`)
			t.expect(has(warm.stdout, "proof-cache: hit gate-affected")).toBe(true)
			t.expect(countLines(log, "luau-lsp|")).toBe(0)
			t.expect(countLines(log, "rojo|")).toBe(0)
			t.expect(countLines(log, "stylua|")).toBe(0)
			t.expect(countLines(log, "spec_runner|")).toBe(0)

			-- Review/RC0 invocation with explicit --project pickman --affected also hits the same proof receipt
			fs.writeFile(log, "")
			local proj = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--affected" },
				{ env = env }
			)
			t.assert(proj.ok, `warm --project pickman failed: {proj.stdout}{proj.stderr}`)
			t.expect(has(proj.stdout, "proof-cache: hit gate-affected")).toBe(true)
			t.expect(countLines(log, "luau-lsp|")).toBe(0)
			t.expect(countLines(log, "spec_runner|")).toBe(0)

			-- Fresh worktree without pre-existing globalTypes.d.luau fetches globalTypes BEFORE check-gate
			-- and hits the warm ZN_PROOF_CACHE_DIR receipt on Run 1 with zero compiler/spec runs
			local wt = `{dir}/fresh-wt`
			fixture.git(repo, { "worktree", "add", "-q", "-b", "work-wt", wt, "HEAD" })
			local wtDefs = `{wt}/.` .. "cache/globalTypes.d.luau"
			t.expect(fs.isFile(wtDefs)).toBe(false)
			fs.writeFile(log, "")
			local freshHit = fixture.exec(wt, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(freshHit.ok, `fresh worktree affected failed: {freshHit.stdout}{freshHit.stderr}`)
			t.expect(has(freshHit.stdout, "proof-cache: hit gate-affected")).toBe(true)
			t.expect(fs.isFile(wtDefs)).toBe(true)
			t.expect(countLines(log, "luau-lsp|")).toBe(0)
			t.expect(countLines(log, "rojo|")).toBe(0)
			t.expect(countLines(log, "stylua|")).toBe(0)
			t.expect(countLines(log, "spec_runner|")).toBe(0)
		end
	)

	it(
		"check.sh --affected never caches dirty working trees or failures, --static never reads or writes gate receipts, --base receipts do not poison default --affected, and receipts invalidate on blast-radius edit, sequestered luau edit, tool version change, origin/main settings.toml change, selected spec change, corrupt, oversized, or symlinked receipt/dir, --full, and ZN_PROOF_CACHE=off",
		function()
			-- c0524: the proof cache is Go (z-nile/go/internal/cmd/proofcache); z-nile/proof-cache.luau is gone
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/cmd/proofcache/cmd.go`),
				"missing the Go proof cache"
			)
			local repo, origin, env, log, proofDir, dir = makeRepo("invalidate")

			-- 1. Dirty working tree (uncommitted edit): runs uncached and writes ZERO receipts
			writeFile(`{repo}/pickman/src/shared/main.luau`, '--!strict\nreturn "dirty"\n')
			fs.writeFile(log, "")
			local dirtyRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(dirtyRun.ok, `dirty affected failed: {dirtyRun.stdout}{dirtyRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)
			t.expect(#listJsonFiles(proofDir)).toBe(0)

			-- 2. Failing clean commit: writes ZERO receipts
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "commit v2" })
			local failEnv = table.clone(env)
			failEnv.STUB_FAIL_STYLUA = "1"
			local failRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = failEnv })
			t.expect(failRun.ok).toBe(false)
			t.expect(#listJsonFiles(proofDir)).toBe(0)

			-- 3. --static neither writes nor reads gate-affected receipts
			fs.writeFile(log, "")
			local staticCold = fixture.exec(repo, "bash", { "z-nile/check.sh", "--static" }, { env = env })
			t.assert(staticCold.ok, `static cold failed: {staticCold.stdout}{staticCold.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)
			t.expect(#listJsonFiles(proofDir)).toBe(0)

			-- Seed a clean passing gate-affected receipt
			local passRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(passRun.ok, `seed pass failed: {passRun.stdout}{passRun.stderr}`)
			t.expect(#listJsonFiles(proofDir)).toBe(1)

			-- --static still runs compilers even when a warm gate-affected receipt exists
			fs.writeFile(log, "")
			local staticWarm = fixture.exec(repo, "bash", { "z-nile/check.sh", "--static" }, { env = env })
			t.assert(staticWarm.ok, `static warm failed: {staticWarm.stdout}{staticWarm.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 4. Untracked file makes tree dirty -> bypasses warm receipt
			writeFile(`{repo}/pickman/src/shared/untracked.luau`, "--!strict\nreturn 0\n")
			fs.writeFile(log, "")
			local untrackedRun = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--affected" },
				{ env = env }
			)
			t.assert(untrackedRun.ok, `untracked run failed: {untrackedRun.stdout}{untrackedRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)
			fs.removeFile(`{repo}/pickman/src/shared/untracked.luau`)

			-- 5. Tool version pin change invalidates receipt
			local verEnv = table.clone(env)
			verEnv.STUB_LSP_VER = "1.71.0"
			fs.writeFile(log, "")
			local verRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = verEnv })
			t.assert(verRun.ok, `tool version change failed: {verRun.stdout}{verRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 6. ZN_PROOF_CACHE=off bypasses warm receipt
			local offEnv = table.clone(env)
			offEnv.ZN_PROOF_CACHE = "off"
			fs.writeFile(log, "")
			local offRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = offEnv })
			t.assert(offRun.ok, `ZN_PROOF_CACHE=off failed: {offRun.stdout}{offRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 7. --full always bypasses proof cache
			fs.writeFile(log, "")
			local fullRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--full" }, { env = env })
			t.assert(fullRun.ok, `--full failed: {fullRun.stdout}{fullRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 8. Corrupt receipt fails closed and re-executes
			for _, name in listJsonFiles(proofDir) do
				fs.writeFile(`{proofDir}/{name}`, "{corrupt-json")
			end
			fs.writeFile(log, "")
			local corruptRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(corruptRun.ok, `corrupt recovery failed: {corruptRun.stdout}{corruptRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 9. Oversized (> 262144 bytes) receipt fails closed and re-executes
			for _, name in listJsonFiles(proofDir) do
				fs.writeFile(`{proofDir}/{name}`, '{"pad":"' .. string.rep("x", 270000) .. '"}')
			end
			fs.writeFile(log, "")
			local overRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(overRun.ok, `oversized recovery failed: {overRun.stdout}{overRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 10. Symlinked receipt fails closed and re-executes
			local currentFiles = listJsonFiles(proofDir)
			t.assert(#currentFiles > 0, "expected recovered receipt")
			local targetPath = `{proofDir}/decoy.txt`
			fs.writeFile(targetPath, '{"version":1,"ok":true}')
			for _, name in currentFiles do
				local symPath = `{proofDir}/{name}`
				fs.removeFile(symPath)
				t.assert(process.exec("ln", { "-s", targetPath, symPath }).ok, "create receipt symlink")
			end
			fs.writeFile(log, "")
			local symRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(symRun.ok, `symlink recovery failed: {symRun.stdout}{symRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 11. Symlinked cache dir / ancestor dir fails closed (dirSafe rejects, writes nothing through symlink)
			local symDirReal = `{dir}/real-target`
			local symDirLink = `{dir}/sym-proofs`
			fs.writeDir(symDirReal)
			t.assert(process.exec("ln", { "-s", symDirReal, symDirLink }).ok, "create dir symlink")
			for _, badDir in { symDirLink, `{symDirLink}/nested` } do
				local symDirEnv = table.clone(env)
				symDirEnv.ZN_PROOF_CACHE_DIR = badDir
				fs.writeFile(log, "")
				local sdRun = fixture.exec(
					repo,
					"bash",
					{ "z-nile/check.sh", "--affected" },
					{ env = symDirEnv }
				)
				t.assert(sdRun.ok, `symlink dir run failed: {sdRun.stdout}{sdRun.stderr}`)
				t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)
			end
			t.expect(#listJsonFiles(symDirReal)).toBe(0)

			-- 12. Sequestered .luau edit under .trackers/ invalidates receipt
			writeFile(
				`{repo}/.trackers/pickman/issues/c0001/acceptance/a.spec.luau`,
				"--!strict\nreturn true\n"
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "add sequestered luau" })
			fs.writeFile(log, "")
			local seqRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(seqRun.ok, `sequestered luau run failed: {seqRun.stdout}{seqRun.stderr}`)
			t.expect(countLines(log, "stylua|") > 0).toBe(true)

			-- 13. Actual origin/main:z-nile/settings.toml commit change invalidates receipt WITHOUT envOverride
			local mainClone = `{dir}/main-clone`
			t.assert(process.exec("git", { "clone", "-q", origin, mainClone }).ok, "clone origin")
			fixture.git(mainClone, { "config", "user.name", "c0613-main" })
			fixture.git(mainClone, { "config", "user.email", "c0613-main@example.invalid" })
			writeFile(
				`{mainClone}/z-nile/settings.toml`,
				'[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "suspended"\nmutants = "on"\n'
			)
			fixture.git(mainClone, { "add", "z-nile/settings.toml" })
			fixture.git(mainClone, { "commit", "-q", "-m", "toggle mutants on origin/main" })
			fixture.git(mainClone, { "push", "-q", "origin", "main" })
			fixture.git(repo, { "fetch", "-q", "origin", "main" })
			fs.writeFile(log, "")
			local settingsRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(settingsRun.ok, `settings.toml change failed: {settingsRun.stdout}{settingsRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- And ZN_LUAU_SPECS override also invalidates receipt
			local envOverride = table.clone(env)
			envOverride.ZN_LUAU_SPECS = "run"
			fs.writeFile(log, "")
			local ovRun = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--affected" },
				{ env = envOverride }
			)
			t.assert(ovRun.ok, `ZN_LUAU_SPECS override run failed: {ovRun.stdout}{ovRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)

			-- 14. --base C1 receipt does NOT poison default --affected when C1 has a stylua defect
			writeFile(`{repo}/pickman/src/shared/bad_format.luau`, "--!strict\n-- BAD_FORMAT\nreturn 0\n")
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "C1 introduces bad_format.luau" })
			local c1Sha = trim(fixture.git(repo, { "rev-parse", "HEAD" }))
			writeFile(`{repo}/pickman/src/shared/main.luau`, '--!strict\nreturn "c2"\n')
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "C2 touches main.luau only" })
			fs.writeFile(log, "")
			local baseRun = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--affected", "--base", c1Sha },
				{ env = env }
			)
			t.assert(baseRun.ok, `--base C1 run failed: {baseRun.stdout}{baseRun.stderr}`)
			-- Default --affected (against origin/main) includes C1's bad_format.luau, must NOT hit --base C1 receipt
			fs.writeFile(log, "")
			local fullDiffRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.expect(fullDiffRun.ok).toBe(false)
			t.expect(countLines(log, "stylua|") > 0).toBe(true)
			-- Fix bad_format.luau to continue
			writeFile(`{repo}/pickman/src/shared/bad_format.luau`, "--!strict\nreturn 0\n")
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "fix bad_format.luau" })
			t.assert(
				fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env }).ok,
				"re-seed after bad_format fix"
			)

			-- 15. Selected spec set change invalidates receipt
			writeFile(
				`{repo}/pickman/tests/unit/extra.spec.luau`,
				`--!strict\nlocal t = {REQ}("@tests/lib/t")\nreturn t.spec("extra", function(it)\n\tit("ok", function()\n\t\tt.expect(2).toBe(2)\n\tend)\nend)\n`
			)
			writeFile(`{repo}/pickman/tests/unit/extra.watch.txt`, "pickman/src/shared/main.luau\n")
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "add watched spec" })
			fs.writeFile(log, "")
			local watchRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(watchRun.ok, `watch change run failed: {watchRun.stdout}{watchRun.stderr}`)
			t.expect(countLines(log, "spec_runner|") > 0).toBe(true)

			-- 16. Blast-radius source edit invalidates receipt
			writeFile(`{repo}/pickman/src/shared/main.luau`, '--!strict\nreturn "v3"\n')
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "edit src v3" })
			fs.writeFile(log, "")
			local blastRun = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(blastRun.ok, `blast-radius edit failed: {blastRun.stdout}{blastRun.stderr}`)
			t.expect(countLines(log, "luau-lsp|") > 0).toBe(true)
		end
	)
end)
