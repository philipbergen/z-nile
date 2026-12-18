--!strict
-- c0614 AC2: check.sh --static and --affected cache passing rojo sourcemap, rojo build, and luau-lsp analyze
-- results per project home keyed by home git subtree SHA, shared arcade folders, .luaurc, and tool version
-- pins, invalidating on any input/config/tool edit, corrupt/symlink receipt, --full, or ZN_STATIC_CACHE=off.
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
local BASE = `{HERE}/.cache/c0614-home-cache`
local REAL_HOME = process.env.HOME or ""
local REAL_LUNE = trim(process.exec("sh", { "-c", "command -v lune" }).stdout)
local LUNE_VER = string.match(trim(process.exec("lune", { "--version" }).stdout), "%S+$") or "0.10.5"

local REGISTRY = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "arcade"',
	'root = ".trackers/arcade"',
	"",
	"[[project]]",
	'name = "snake"',
	'root = ".trackers/snake"',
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

local function makeRepo(name: string): (string, { [string]: string }, string, string)
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	local origin = `{dir}/origin.git`
	local repo = `{dir}/repo`
	local bin = `{dir}/bin`
	local fakeHome = `{dir}/home`
	local cacheDir = `{dir}/static-cache`
	local log = `{dir}/calls.log`
	fs.writeDir(dir)
	fs.writeDir(bin)
	fs.writeDir(cacheDir)
	fs.writeDir(`{fakeHome}/.lune/.typedefs/{LUNE_VER}`)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", origin }).ok, "init bare")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "init repo")
	fixture.git(repo, { "config", "user.name", "c0614-cache" })
	fixture.git(repo, { "config", "user.email", "c0614-cache@example.invalid" })
	fixture.git(repo, { "remote", "add", "origin", origin })

	engine.copy(TOP, repo)
	writeFile(`{repo}/z-nile/projects.toml`, REGISTRY)
	for _, rmDir in { "z-nile/skills", "z-nile/go", "z-nile/app", ".agents" } do
		if fs.isDir(`{repo}/{rmDir}`) then
			fs.removeDir(`{repo}/{rmDir}`)
		end
	end
	for _, p in { "pickman", "arcade", "snake", "z-nile" } do
		fs.writeDir(`{repo}/.trackers/{p}/issues`)
		writeFile(`{repo}/.trackers/{p}/issues/.gitkeep`, "")
	end
	for _, cfg in { ".luaurc", "z-nile/.luaurc", "rokit.toml", "stylua.toml", "selene.toml" } do
		if fs.isFile(`{TOP}/{cfg}`) then
			writeFile(`{repo}/{cfg}`, fs.readFile(`{TOP}/{cfg}`))
		end
	end
	writeFile(`{repo}/.gitignore`, ".cache/\nsourcemap.json\n")
	for _, h in { "pickman", "arcade", "snake" } do
		writeFile(`{repo}/{h}/.luaurc`, '{\n  "languageMode": "strict"\n}\n')
		writeFile(
			`{repo}/{h}/default.project.json`,
			`\{ "name": "{h}", "tree": \{ "$className": "DataModel", "Shared": \{ "$path": "src/shared" \} \} \}\n`
		)
		writeFile(`{repo}/{h}/src/shared/main.luau`, `--!strict\nreturn "{h}"\n`)
		writeFile(`{repo}/{h}/tests/unit/main.spec.luau`, "--!strict\nreturn nil\n")
	end
	local repoCache = `{repo}/.` .. "cache"
	writeFile(`{repoCache}/globalTypes.d.luau`, "-- stub defs v1\n")

	local logSnippet = 'printf "%s|%s|%s\\n" "$(pwd -P)" "$(basename "$0")" "$*" >> "$STUB_LOG"\n'
	writeFile(`{bin}/stylua`, "#!/bin/sh\nexit 0\n")
	writeFile(`{bin}/selene`, "#!/bin/sh\nexit 0\n")
	writeFile(
		`{bin}/rojo`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "Rojo ${STUB_ROJO_VER:-7.7.1}"; exit 0; fi\n'
			.. logSnippet
			.. 'if [ -n "${STUB_FAIL_ROJO:-}" ]; then echo "rojo boom" >&2; exit 1; fi\n'
			.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n'
			.. '[ -n "$o" ] && echo "{}" > "$o"\nexit 0\n'
	)
	writeFile(
		`{bin}/luau-lsp`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "${STUB_LSP_VER:-1.70.1}"; exit 0; fi\n'
			.. logSnippet
			.. 'if [ -n "${STUB_FAIL_LSP:-}" ]; then echo "lsp boom" >&2; exit 1; fi\n'
			.. "exit 0\n"
	)
	writeFile(`{bin}/lune`, `#!/bin/sh\nHOME="{REAL_HOME}" exec "{REAL_LUNE}" "$@"\n`)
	for _, tool in { "stylua", "selene", "rojo", "luau-lsp", "lune" } do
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
		ZN_STATIC_CACHE_DIR = cacheDir,
	}
	return repo, env, log, cacheDir
end

return t.spec("c0614 AC2: per-home tree-SHA rojo and luau-lsp static cache", function(it)
	it(
		"check.sh --static and --affected cache passing rojo sourcemap, rojo build, and luau-lsp analyze per home and never cache failures",
		function()
			-- c0524: the static cache is Go (z-nile/go/internal/cmd/staticcache); z-nile/static-cache.luau is gone
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/cmd/staticcache/staticcache.go`),
				"missing the Go static cache"
			)
			local repo, env, log, cacheDir = makeRepo("reuse")

			-- 1. Cold run for pickman and snake: runs rojo sourcemap, rojo build, and luau-lsp analyze
			fs.writeFile(log, "")
			local cold = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--project", "snake", "--static" },
				{ env = env }
			)
			t.assert(cold.ok, `cold static run failed: {cold.stdout}{cold.stderr}`)
			local coldCalls = fs.readFile(log)
			t.expect(has(coldCalls, "rojo|sourcemap default.project.json -o sourcemap.json")).toBe(true)
			t.expect(has(coldCalls, "rojo|build pickman/default.project.json")).toBe(true)
			t.expect(has(coldCalls, "rojo|build snake/default.project.json")).toBe(true)
			t.expect(has(coldCalls, "luau-lsp|analyze")).toBe(true)
			t.expect(#fs.readDir(cacheDir) > 0).toBe(true)

			-- 2. Warm run with identical tree: hits cache for every home (zero rojo or luau-lsp calls)
			fs.writeFile(log, "")
			local warm = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--project", "snake", "--static" },
				{ env = env }
			)
			t.assert(warm.ok, `warm static run failed: {warm.stdout}{warm.stderr}`)
			local warmCalls = fs.readFile(log)
			t.expect(has(warmCalls, "rojo|")).toBe(false)
			t.expect(has(warmCalls, "luau-lsp|")).toBe(false)

			-- 3. Failing run writes no receipt: editing pickman and failing luau-lsp stays uncached on retry
			writeFile(`{repo}/pickman/src/shared/main.luau`, '--!strict\nreturn "pickman-bad"\n')
			local failEnv = table.clone(env)
			failEnv.STUB_FAIL_LSP = "1"
			local bad = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = failEnv }
			)
			t.expect(bad.ok).toBe(false)

			fs.writeFile(log, "")
			local retryBad = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = failEnv }
			)
			t.expect(retryBad.ok).toBe(false)
			t.expect(has(fs.readFile(log), "luau-lsp|analyze")).toBe(true)
		end
	)

	it(
		"home cache invalidates on home edit, shared arcade change, .luaurc change, tool version pin change, corrupt or symlinked receipt, --full, and ZN_STATIC_CACHE=off",
		function()
			-- c0524: the static cache is Go (z-nile/go/internal/cmd/staticcache); z-nile/static-cache.luau is gone
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/cmd/staticcache/staticcache.go`),
				"missing the Go static cache"
			)
			local repo, env, log, cacheDir = makeRepo("invalidate")

			-- Populate cache for pickman and snake
			local seed = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--project", "snake", "--static" },
				{ env = env }
			)
			t.assert(seed.ok, `seed run failed: {seed.stdout}{seed.stderr}`)

			-- 1. Edit pickman only: pickman misses, snake still hits
			writeFile(`{repo}/pickman/src/shared/main.luau`, '--!strict\nreturn "pickman-v2"\n')
			fs.writeFile(log, "")
			local rHome = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--project", "snake", "--static" },
				{ env = env }
			)
			t.assert(rHome.ok, `pickman edit run failed: {rHome.stdout}{rHome.stderr}`)
			local homeCalls = fs.readFile(log)
			t.expect(has(homeCalls, "rojo|build pickman/default.project.json")).toBe(true)
			t.expect(has(homeCalls, "rojo|build snake/default.project.json")).toBe(false)

			-- 2. Edit shared arcade/src: invalidates pickman (dependent game home)
			writeFile(`{repo}/arcade/src/shared/main.luau`, '--!strict\nreturn "arcade-v2"\n')
			fs.writeFile(log, "")
			local rArcade = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = env }
			)
			t.assert(rArcade.ok, `arcade edit run failed: {rArcade.stdout}{rArcade.stderr}`)
			local arcadeCalls = fs.readFile(log)
			t.expect(has(arcadeCalls, "rojo|sourcemap default.project.json -o sourcemap.json")).toBe(true)
			t.expect(has(arcadeCalls, "rojo|build pickman/default.project.json")).toBe(true)
			t.expect(has(arcadeCalls, "luau-lsp|analyze")).toBe(true)

			-- 3. Edit root .luaurc: invalidates pickman
			writeFile(`{repo}/.luaurc`, fs.readFile(`{repo}/.luaurc`) .. "\n")
			fs.writeFile(log, "")
			local rLuaurc = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = env }
			)
			t.assert(rLuaurc.ok, `.luaurc edit run failed: {rLuaurc.stdout}{rLuaurc.stderr}`)
			t.expect(has(fs.readFile(log), "luau-lsp|analyze")).toBe(true)

			-- 4. Change tool version pin (STUB_ROJO_VER): invalidates rojo build and sourcemap
			local verEnv = table.clone(env)
			verEnv.STUB_ROJO_VER = "7.7.2"
			fs.writeFile(log, "")
			local rVer = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = verEnv }
			)
			t.assert(rVer.ok, `tool version change failed: {rVer.stdout}{rVer.stderr}`)
			t.expect(has(fs.readFile(log), "rojo|build pickman/default.project.json")).toBe(true)

			-- 5. Corrupt every receipt file + replace one with a symlink -> fails closed (re-runs tools)
			local entries = fs.readDir(cacheDir)
			t.assert(#entries > 0, "expected receipts in cacheDir")
			writeFile(`{BASE}/sym-target.json`, '{"version":1,"ok":true}')
			for idx, entry in entries do
				local p = `{cacheDir}/{entry}`
				if idx == 1 then
					fs.removeFile(p)
					t.assert(process.exec("ln", { "-s", `{BASE}/sym-target.json`, p }).ok, "ln -s failed")
				elseif fs.isFile(p) then
					fs.writeFile(p, "{not-valid-json")
				end
			end
			fs.writeFile(log, "")
			local rCorrupt = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = verEnv }
			)
			t.assert(rCorrupt.ok, `corrupt cache run failed: {rCorrupt.stdout}{rCorrupt.stderr}`)
			t.expect(has(fs.readFile(log), "rojo|build pickman/default.project.json")).toBe(true)
			t.expect(has(fs.readFile(log), "luau-lsp|analyze")).toBe(true)

			-- 6. ZN_STATIC_CACHE=off bypasses warm cache completely
			local offEnv = table.clone(verEnv)
			offEnv.ZN_STATIC_CACHE = "off"
			fs.writeFile(log, "")
			local rOff = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = offEnv }
			)
			t.assert(rOff.ok, `ZN_STATIC_CACHE=off failed: {rOff.stdout}{rOff.stderr}`)
			t.expect(has(fs.readFile(log), "rojo|build pickman/default.project.json")).toBe(true)
			t.expect(has(fs.readFile(log), "luau-lsp|analyze")).toBe(true)

			-- 7. --full never reuses cached results (plan shows no "(cached)")
			local fullPlan = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--full", "--plan" },
				{ env = verEnv }
			)
			t.assert(fullPlan.ok, `full --plan failed: {fullPlan.stdout}{fullPlan.stderr}`)
			t.expect(has(fullPlan.stdout, "(cached)")).toBe(false)
			fs.removeDir(BASE)
		end
	)
end)
