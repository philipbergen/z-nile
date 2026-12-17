--!strict
-- c0614 AC1: check.sh --static and --affected scope stylua --check and selene to changed-blob .luau files
-- (skipping both when zero .luau files changed or only mode changed), falling back to full project
-- directories only when stylua.toml, selene.toml, or --full is active.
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
local BASE = `{HERE}/.cache/c0614-luau-inc`
local REAL_HOME = process.env.HOME or ""
local REAL_LUNE = trim(process.exec("sh", { "-c", "command -v lune" }).stdout)
local LUNE_VER = string.match(trim(process.exec("lune", { "--version" }).stdout), "%S+$") or "0.10.5"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function lineOf(text: string, label: string): string
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, #label + 2) == label .. ": " then
			return string.sub(line, #label + 3)
		end
	end
	return ""
end

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function makeRepo(name: string): (string, { [string]: string }, string)
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	local origin = `{dir}/origin.git`
	local repo = `{dir}/repo`
	local bin = `{dir}/bin`
	local fakeHome = `{dir}/home`
	local log = `{dir}/calls.log`
	fs.writeDir(dir)
	fs.writeDir(bin)
	fs.writeDir(`{fakeHome}/.lune/.typedefs/{LUNE_VER}`)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", origin }).ok, "init bare")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "init repo")
	fixture.git(repo, { "config", "user.name", "c0614-inc" })
	fixture.git(repo, { "config", "user.email", "c0614-inc@example.invalid" })
	fixture.git(repo, { "remote", "add", "origin", origin })

	engine.copy(TOP, repo)
	engine.roots(repo)
	for _, rmDir in { "z-nile/skills", "z-nile/go", "z-nile/app", ".agents" } do
		if fs.isDir(`{repo}/{rmDir}`) then
			fs.removeDir(`{repo}/{rmDir}`)
		end
	end
	for _, cfg in { ".luaurc", "z-nile/.luaurc", "rokit.toml", "stylua.toml", "selene.toml" } do
		if fs.isFile(`{TOP}/{cfg}`) then
			writeFile(`{repo}/{cfg}`, fs.readFile(`{TOP}/{cfg}`))
		end
	end
	writeFile(`{repo}/.gitignore`, ".cache/\nsourcemap.json\n")
	writeFile(`{repo}/pickman/.luaurc`, '{\n  "languageMode": "strict"\n}\n')
	writeFile(
		`{repo}/pickman/default.project.json`,
		'{ "name": "pickman", "tree": { "$className": "DataModel", "Shared": { "$path": "src/shared" } } }\n'
	)
	writeFile(`{repo}/pickman/stylua.toml`, fs.readFile(`{TOP}/stylua.toml`))
	writeFile(`{repo}/pickman/selene.toml`, fs.readFile(`{TOP}/selene.toml`))
	writeFile(`{repo}/pickman/src/shared/a.luau`, "--!strict\nreturn { a = 1 }\n")
	writeFile(`{repo}/pickman/src/shared/b.luau`, "--!strict\nreturn { b = 2 }\n")
	writeFile(`{repo}/pickman/tests/unit/a.spec.luau`, "--!strict\nreturn nil\n")
	writeFile(`{repo}/pickman/notes.md`, "# notes\n")
	writeFile(`{repo}/z-nile/other.luau`, "--!strict\nreturn 1\n")

	-- Pre-seed globalTypes stub so check.sh never downloads inside the jail
	local repoCache = `{repo}/.` .. "cache"
	writeFile(`{repoCache}/globalTypes.d.luau`, "-- stub defs\n")

	local logSnippet = 'printf "%s|%s\\n" "$(basename "$0")" "$*" >> "$STUB_LOG"\n'
	for _, tool in { "stylua", "selene", "luau-lsp" } do
		writeFile(
			`{bin}/{tool}`,
			"#!/bin/sh\n"
				.. 'if [ "$1" = "--version" ]; then echo "'
				.. tool
				.. ' 1.0.0"; exit 0; fi\n'
				.. logSnippet
				.. "exit 0\n"
		)
	end
	writeFile(
		`{bin}/rojo`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "Rojo 7.7.1"; exit 0; fi\n'
			.. logSnippet
			.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n'
			.. '[ -n "$o" ] && echo "{}" > "$o"\nexit 0\n'
	)
	writeFile(`{bin}/lune`, `#!/bin/sh\nHOME="{REAL_HOME}" exec "{REAL_LUNE}" "$@"\n`)
	for _, tool in { "stylua", "selene", "luau-lsp", "rojo", "lune" } do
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
	}
	return repo, env, log
end

return t.spec("c0614 AC1: changed-blob incremental stylua and selene checks", function(it)
	it(
		"check.sh --affected and --static scope stylua and selene to changed-blob .luau files and skip them when zero .luau files changed",
		function()
			-- c0524: the static cache is Go (z-nile/go/internal/cmd/staticcache); z-nile/static-cache.luau is gone
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/cmd/staticcache/staticcache.go`),
				"missing the Go static cache"
			)
			local repo, env, log = makeRepo("scope")

			-- 1. Single changed .luau file in pickman/src/shared/a.luau + untracked hidden .trackers spec
			writeFile(`{repo}/pickman/src/shared/a.luau`, "--!strict\nreturn { a = 2 }\n")
			writeFile(
				`{repo}/.trackers/pickman/issues/c0001/acceptance/added.spec.luau`,
				"--!strict\nreturn nil\n"
			)

			local planAff = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--affected", "--plan" },
				{ env = env }
			)
			t.assert(planAff.ok, `affected --plan failed: {planAff.stdout}{planAff.stderr}`)
			local fmtPlan = lineOf(planAff.stdout, "format")
			local lintPlan = lineOf(planAff.stdout, "lint")
			t.expect(has(fmtPlan, "pickman/src/shared/a.luau")).toBe(true)
			t.expect(has(fmtPlan, ".trackers/pickman/issues/c0001/acceptance/added.spec.luau")).toBe(true)
			t.expect(has(fmtPlan, "pickman/src/shared/b.luau")).toBe(false)
			t.expect(has(fmtPlan, "pickman/src ")).toBe(false)
			t.expect(lintPlan).toBe(fmtPlan)

			fs.writeFile(log, "")
			local runStat = fixture.exec(repo, "bash", { "z-nile/check.sh", "--static" }, { env = env })
			t.assert(runStat.ok, `static run failed: {runStat.stdout}{runStat.stderr}`)
			local calls = fs.readFile(log)
			t.expect(
				has(
					calls,
					"stylua|--check .trackers/pickman/issues/c0001/acceptance/added.spec.luau pickman/src/shared/a.luau"
				)
			).toBe(true)
			t.expect(
				has(
					calls,
					"selene|--quiet .trackers/pickman/issues/c0001/acceptance/added.spec.luau pickman/src/shared/a.luau"
				)
			).toBe(true)
			t.expect(has(calls, "pickman/src/shared/b.luau")).toBe(false)

			-- 2. Non-.luau edit + mode-only chmod on an unchanged .luau file (same git blob SHA): both skipped
			fixture.git(repo, { "checkout", "--", "pickman/src/shared/a.luau" })
			fs.removeFile(`{repo}/.trackers/pickman/issues/c0001/acceptance/added.spec.luau`)
			writeFile(`{repo}/pickman/notes.md`, "# changed notes\n")
			t.assert(process.exec("chmod", { "+x", `{repo}/pickman/src/shared/b.luau` }).ok, "chmod failed")

			fs.writeFile(log, "")
			local runNone = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = env }
			)
			t.assert(runNone.ok, `zero-luau static run failed: {runNone.stdout}{runNone.stderr}`)
			local noneCalls = fs.readFile(log)
			t.expect(has(noneCalls, "stylua|")).toBe(false)
			t.expect(has(noneCalls, "selene|")).toBe(false)
		end
	)

	it(
		"check.sh falls back to full project directories when stylua.toml, selene.toml, or --full is active",
		function()
			-- c0524: the static cache is Go (z-nile/go/internal/cmd/staticcache); z-nile/static-cache.luau is gone
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/cmd/staticcache/staticcache.go`),
				"missing the Go static cache"
			)
			local repo, env, log = makeRepo("fallback")
			writeFile(`{repo}/pickman/src/shared/a.luau`, "--!strict\nreturn { a = 9 }\n")

			-- 1. Editing stylua.toml falls back stylua to full dirs while selene stays incremental
			writeFile(`{repo}/stylua.toml`, fs.readFile(`{repo}/stylua.toml`) .. "\n")
			fs.writeFile(log, "")
			local rSty = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = env }
			)
			t.assert(rSty.ok, `stylua.toml fallback failed: {rSty.stdout}{rSty.stderr}`)
			local styCalls = fs.readFile(log)
			t.expect(has(styCalls, "stylua|--check pickman/src pickman/tests .trackers/pickman")).toBe(true)
			t.expect(has(styCalls, "selene|--quiet pickman/src/shared/a.luau")).toBe(true)

			-- 2. Reverting stylua.toml and editing pickman/selene.toml falls back selene to full dirs while stylua stays incremental
			fixture.git(repo, { "checkout", "--", "stylua.toml" })
			writeFile(`{repo}/pickman/selene.toml`, fs.readFile(`{repo}/pickman/selene.toml`) .. "\n")
			fs.writeFile(log, "")
			local rSel = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--static" },
				{ env = env }
			)
			t.assert(rSel.ok, `selene.toml fallback failed: {rSel.stdout}{rSel.stderr}`)
			local selCalls = fs.readFile(log)
			t.expect(has(selCalls, "stylua|--check pickman/src/shared/a.luau")).toBe(true)
			t.expect(has(selCalls, "selene|--quiet pickman/src pickman/tests .trackers/pickman")).toBe(true)

			-- 3. --full --plan always uses full project directories for both stylua and selene
			fixture.git(repo, { "checkout", "--", "pickman/selene.toml" })
			local planFull = fixture.exec(
				repo,
				"bash",
				{ "z-nile/check.sh", "--project", "pickman", "--full", "--plan" },
				{ env = env }
			)
			t.assert(planFull.ok, `full --plan failed: {planFull.stdout}{planFull.stderr}`)
			t.expect(has(lineOf(planFull.stdout, "format"), "pickman/src pickman/tests .trackers/pickman"))
				.toBe(true)
			t.expect(has(lineOf(planFull.stdout, "lint"), "pickman/src pickman/tests .trackers/pickman"))
				.toBe(true)
			fs.removeDir(BASE)
		end
	)
end)
