--!strict
-- R0310 final-review-001 F2: a gate-affected key leaves the tracker's non-Luau files out, and the gate's tracker stages
-- (watch-check, reach-check) may read them, so a receipt hit still runs those stages. The probe from the review: commit
-- A adds an open `design: ready` item that names a module under Touched modules; commit B changes only the item's
-- document (drops the bullet). B has A's key, and reach-check is red at B: the hit fails. Since c0524 the stages are Go
-- `zn watch-check` and `zn reach-check`, and the cutover's reach-check reads no tracker file, so the fixture's ./zn is
-- a stand-in (ZN_GO_BIN) that logs every call and runs the real zn, except that its reach-check is red while the item
-- names no module: the stage the receipt must not skip, as the gate's hit path sees it.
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
local BASE = `{HERE}/.cache/gate-proof-tracker`
local REAL_HOME = process.env.HOME or ""
local REAL_LUNE = trim(process.exec("sh", { "-c", "command -v lune" }).stdout)
-- the Go zn the runner handed this spec (tests/run.luau's ZN_PREBUILT_ZN), else the checkout's own build
local REAL_ZN = if process.env.ZN_PREBUILT_ZN and process.env.ZN_PREBUILT_ZN ~= ""
	then process.env.ZN_PREBUILT_ZN
	else `{TOP}/.cache/bin/zn`
local LUNE_VER = string.match(trim(process.exec("lune", { "--version" }).stdout), "%S+$") or "0.10.5"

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

local function itemDoc(touched: boolean): string
	return table.concat({
		"---",
		"id: c0001",
		"type: chore",
		"status: open",
		"design: ready",
		"---",
		"# c0001 a planned module",
		"",
		"### Touched modules",
		"",
		if touched then "- `z-nile/lib/notyet.luau`" else "- none yet",
		"",
	}, "\n")
end

-- A repository with the tooling, stub compilers (each start logged) and a proof directory of its own.
local function makeRepo(): (string, { [string]: string })
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	local origin = `{BASE}/origin.git`
	local repo = `{BASE}/repo`
	local bin = `{BASE}/bin`
	local fakeHome = `{BASE}/home`
	fs.writeDir(bin)
	fs.writeDir(`{BASE}/proofs`)
	fs.writeDir(`{fakeHome}/.lune/.typedefs/{LUNE_VER}`)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", origin }).ok, "init bare")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "init repo")
	fixture.git(repo, { "config", "user.name", "gate-proof-tracker" })
	fixture.git(repo, { "config", "user.email", "gate-proof-tracker@example.invalid" })
	fixture.git(repo, { "remote", "add", "origin", origin })
	engine.copy(TOP, repo)
	writeFile(`{repo}/z-nile/projects.toml`, REGISTRY)
	for _, rmDir in { "z-nile/skills", "z-nile/go", "z-nile/app", ".agents" } do
		if fs.isDir(`{repo}/{rmDir}`) then
			fs.removeDir(`{repo}/{rmDir}`)
		end
	end
	for _, p in { "pickman", "z-nile" } do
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
	writeFile(`{repo}/.` .. "cache/globalTypes.d.luau", "-- stub defs v1\n")
	local logLine = 'printf "%s|%s\\n" "$(basename "$0")" "$*" >> "$STUB_LOG"\n'
	local versions =
		{ stylua = "stylua 2.5.2", selene = "selene 0.31.0", rojo = "Rojo 7.7.1", ["luau-lsp"] = "1.70.1" }
	for tool, version in versions do
		writeFile(
			`{bin}/{tool}`,
			`#!/bin/sh\nif [ "$1" = "--version" ]; then echo "{version}"; exit 0; fi\n{logLine}`
				.. 'o=; for a; do [ "$prev" = -o ] && o=$a; prev=$a; done\n[ -n "$o" ] && echo "{}" > "$o"\nexit 0\n'
		)
	end
	writeFile(`{bin}/curl`, "#!/bin/sh\nexit 1\n")
	writeFile(`{bin}/lune`, `#!/bin/sh\nHOME="{REAL_HOME}" exec "{REAL_LUNE}" "$@"\n`)
	t.assert(process.exec("test", { "-x", REAL_ZN }).ok, `no Go zn to run at {REAL_ZN}`)
	-- the stand-in ./zn (ZN_GO_BIN): every call logged as `zn|<args>`; reach-check red while the item's document
	-- declares no module (the probe's tracker-only change), otherwise the real zn
	writeFile(
		`{bin}/zn`,
		table.concat({
			"#!/bin/sh",
			'printf "zn|%s\\n" "$*" >> "$STUB_LOG"',
			'doc="$ZN_LAUNCHER_TOP/.trackers/z-nile/issues/active/c0001/c0001.md"',
			'if [ "$1" = reach-check ] && [ -f "$doc" ] && ! grep -q "z-nile/lib/notyet.luau" "$doc"; then',
			'  echo "reach-check (stand-in): c0001 declares no Touched module" >&2',
			"  exit 1",
			"fi",
			`exec "{REAL_ZN}" "$@"`,
			"",
		}, "\n")
	)
	for _, tool in { "stylua", "selene", "rojo", "luau-lsp", "curl", "lune", "zn" } do
		process.exec("chmod", { "+x", `{bin}/{tool}` })
	end
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed" })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })
	fixture.git(repo, { "checkout", "-q", "-b", "work" })
	return repo,
		{
			PATH = `{bin}:{process.env.PATH or ""}`,
			HOME = fakeHome,
			STUB_LOG = `{BASE}/calls.log`,
			ZN_MEASURED = "1",
			ZN_STATIC_CACHE = "off",
			ZN_PROOF_CACHE = "on",
			ZN_PROOF_CACHE_DIR = `{BASE}/proofs`,
			ZN_GO_BIN = `{bin}/zn`,
		}
end

-- the stand-in ./zn's calls since the last read, as their arguments; the log is emptied
local function znCalls(): { string }
	local log = `{BASE}/calls.log`
	local out: { string } = {}
	if fs.isFile(log) then
		for line in string.gmatch(fs.readFile(log), "[^\n]+") do
			local args = string.match(line, "^zn|(.*)$")
			if args then
				table.insert(out, args)
			end
		end
		fs.removeFile(log)
	end
	return out
end

local function called(calls: { string }, command: string): boolean
	for _, c in calls do
		if c == command or string.sub(c, 1, #command + 1) == command .. " " then
			return true
		end
	end
	return false
end

return t.spec("gate proof receipts and the tracker stages (R0310 F2)", function(it)
	it(
		"a receipt hit still runs reach-check: a tracker-only commit that turns it red fails the gate",
		function()
			local repo, env = makeRepo()
			local item = `{repo}/.trackers/z-nile/issues/active/c0001`
			writeFile(`{item}/c0001.md`, itemDoc(true))
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "A: a planned module, declared" })

			local cold = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(cold.ok, `A: cold gate failed: {cold.stdout}{cold.stderr}`)
			t.expect(has(cold.stdout, "proof-cache: hit gate-affected")).toBe(false)
			znCalls()
			local warm = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			t.assert(warm.ok, `A: warm gate failed: {warm.stdout}{warm.stderr}`)
			t.expect(has(warm.stdout, "proof-cache: hit gate-affected")).toBe(true)
			-- the hit ran both tracker stages
			local warmCalls = znCalls()
			t.expect(called(warmCalls, "watch-check")).toBe(true)
			t.expect(called(warmCalls, "reach-check")).toBe(true)

			writeFile(`{item}/c0001.md`, itemDoc(false))
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "B: the bullet dropped (tracker-only)" })
			local broken = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected" }, { env = env })
			local said = broken.stdout .. broken.stderr
			t.expect(has(said, "proof-cache: hit gate-affected")).toBe(true)
			t.assert(not broken.ok, `B: the gate passed on a hit with reach-check red:\n{said}`)
			t.assert(has(said, "reach-check (stand-in): c0001 declares no Touched module"), said)
			t.assert(has(said, "reach-check failed"), said)
			t.expect(has(said, "GATE PASSED")).toBe(false)
		end
	)
end)
