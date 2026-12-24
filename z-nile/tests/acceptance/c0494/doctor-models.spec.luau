--!strict
-- c0494 AC1: `./zn doctor --models` queries live installed CLI model catalogs (`agy models`,
-- `grok models`, `agent models`, `kimi provider list --json`), fails fast naming stale
-- `.models.toml` keys and available replacements without caching or rewriting `.models.toml`,
-- fails closed on catalog command errors/empty output/bad config/bad flags, stays read-only and
-- skips `workerlive.beat()`, while bare `./zn doctor` stays offline without invoking AI CLIs.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function realBin(name: string): string
	local r = process.exec("/usr/bin/which", { name })
	local p = (string.gsub(r.stdout, "%s+$", ""))
	if not (r.ok and string.sub(p, 1, 1) == "/") then
		r = process.exec("sh", { "-c", `command -v {name}` })
		p = (string.gsub(r.stdout, "%s+$", ""))
	end
	assert(r.ok and string.sub(p, 1, 1) == "/", `missing system tool {name}`)
	return p
end

local function realLune(): string
	local p = realBin("lune")
	local home = process.env.HOME or ""
	if home ~= "" and has(p, "/.rokit/bin/") then
		local root = `{home}/.rokit/tool-storage/lune-org/lune`
		if fs.isDir(root) then
			local dirs = fs.readDir(root)
			table.sort(dirs)
			for i = #dirs, 1, -1 do
				local cand = `{root}/{dirs[i]}/lune`
				if fs.isFile(cand) then
					return cand
				end
			end
		end
	end
	return p
end

local function link(target: string, dest: string)
	local r = process.exec("ln", { "-s", target, dest })
	assert(r.ok, r.stderr)
end

local function writeExec(path: string, body: string)
	fs.writeFile(path, body)
	local r = process.exec("chmod", { "+x", path })
	assert(r.ok, r.stderr)
end

local VALID_MODELS = [[
[dispatch]
auto_merge = ["prep", "raft"]
stall_seconds = 300
tool_seconds = 900

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }

[clis.grok]
light = { model = "grok-4.7", effort = "high" }

[clis.agent]
heavy = { model = "claude-opus-5-5", effort = "high" }
max_calls = 200
max_minutes = 240

[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }

[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]]

local STALE_MODELS = string.gsub(
	string.gsub(
		string.gsub(
			string.gsub(
				string.gsub(
					VALID_MODELS,
					'xlight = { model = "gemini%-4%-hydrogen%-medium" }',
					'xlight = { model = "gemini-3.8-flash-high" }',
					1
				),
				'heavy = { model = "gemini%-4%-carbon%-medium" }',
				'heavy = { model = "gemini-4-argon-high" }',
				1
			),
			'light = { model = "grok%-4%.7", effort = "high" }',
			'light = { model = "grok-3-retired", effort = "high" }',
			1
		),
		'%[clis%.agent%]\nheavy = { model = "claude%-opus%-5%-5", effort = "high" }',
		'[clis.agent]\nheavy = { model = "claude-opus-4-retired", effort = "high" }',
		1
	),
	'heavy = { model = "kimi%-code%-k3%.1%-pro" }',
	'heavy = { model = "kimi-code-k1-retired" }',
	1
)

local AGY_CATALOG_ALL = table.concat({
	"gemini-4-neon-high\tGemini 4 Neon (High)",
	"gemini-4-neon-medium\tGemini 4 Neon (Medium)",
	"gemini-4-carbon-high\tGemini 4 Carbon (High)",
	"gemini-4-carbon-medium\tGemini 4 Carbon (Medium)",
	"gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)",
	"gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)",
	"gemini-4-hydrogen-low\tGemini 4 Hydrogen (Low)",
	"",
}, "\n")

local GROK_CATALOG = table.concat({
	"You are not authenticated.",
	"",
	"Default model: grok-4.7-build-fast",
	"",
	"Available models:",
	"  - grok-4.7",
	"  * grok-4.7-build-fast (default)",
	"  - grok-4.6",
	"",
}, "\n")

local AGENT_CATALOG = table.concat({
	"Available models",
	"",
	"auto - Auto (default)",
	"claude-opus-5-5-medium - Claude Opus 5.5 1M",
	"claude-opus-5-5-high - Claude Opus 5.5 1M High",
	"claude-sonnet-5-5-high - Claude Sonnet 5.5 1M High",
	"",
}, "\n")

local KIMI_CATALOG = [[{
  "providers": { "managed:kimi-code": { "type": "kimi" } },
  "models": {
    "kimi-code/k3.1-pro": { "displayName": "K3.1 Pro" },
    "kimi-code/k3": { "displayName": "K3" }
  }
}
]]

local function buildBaseBin(binDir: string, trapPath: string)
	if fs.isDir(binDir) then
		fs.removeDir(binDir)
	end
	fs.writeDir(binDir)
	for _, name in
		{
			"bash",
			"sh",
			"env",
			"perl",
			"git",
			"dirname",
			"pwd",
			"cat",
			"rm",
			"ln",
			"sed",
			"grep",
			"head",
			"test",
		}
	do
		link(realBin(name), `{binDir}/{name}`)
	end
	link(realLune(), `{binDir}/lune`)
	link(trapPath, `{binDir}/gh`)
	for _, tool in { "rokit", "rojo", "selene", "stylua", "luau-lsp" } do
		link(trapPath, `{binDir}/{tool}`)
	end
	-- c0733: stub zn on PATH so prereq:zn passes in offline synthetic PATH fixtures
	local fakeZn = `{binDir}/.fake-zn`
	writeExec(
		fakeZn,
		'#!/bin/sh\nif [ "$1" = version ]; then sha=$(git log -1 --format=%H origin/main -- z-nile 2>/dev/null); echo "zn ${sha:-0123456789ab}"; exit 0; fi\nexit 1\n'
	)
	link(fakeZn, `{binDir}/zn`)
end

local function installCatalogCli(
	binDir: string,
	name: string,
	catFile: string,
	rcFile: string,
	checkCmd: string
)
	writeExec(
		`{binDir}/{name}`,
		table.concat({
			"#!/bin/sh",
			`if {checkCmd}; then`,
			`  cat "{catFile}" 2>/dev/null || true`,
			`  rc=0; [ -f "{rcFile}" ] && rc=$(cat "{rcFile}")`,
			'  exit "$rc"',
			"fi",
			`echo "unexpected invocation: {name} $*" >&2`,
			"exit 98",
			"",
		}, "\n")
	)
end

return t.spec("c0494 ./zn doctor --models live CLI catalog preflight", function(it)
	local f = trackerfix.new("c0494-doc-mod", {
		["rokit.toml"] = fs.readFile(`{TOP}/rokit.toml`),
		[".models.toml"] = VALID_MODELS,
		[".claude/settings.json"] = fs.readFile(`{TOP}/.claude/settings.json`),
		[".agents/hooks.json"] = fs.readFile(`{TOP}/.agents/hooks.json`),
		[".agents/agents/verifier.md"] = fs.readFile(`{TOP}/.agents/agents/verifier.md`),
	})
	local wt = `{f.base}/wt`
	fixture.git(f.main, { "worktree", "add", "-q", "-b", "doc-models", wt, "main" })
	t.expect(trackerfix.tr(f, wt, { "skills" }).ok).toBe(true)
	fixture.git(wt, { "add", "-A" })
	fixture.git(wt, { "commit", "-q", "-m", "parity" })

	local fakeHome = `{f.base}/home`
	fs.writeDir(fakeHome)
	local cats = `{f.base}/cats`
	fs.writeDir(cats)
	local trapLog = `{f.base}/trap.log`
	local trap = `{f.base}/trap`
	writeExec(trap, `#!/bin/sh\necho "$0 $*" >> "{trapLog}"\nexit 99\n`)

	local fullBin = `{f.base}/bin-full`
	buildBaseBin(fullBin, trap)
	fs.writeFile(`{cats}/agy.txt`, AGY_CATALOG_ALL)
	fs.writeFile(`{cats}/grok.txt`, GROK_CATALOG)
	fs.writeFile(`{cats}/agent.txt`, AGENT_CATALOG)
	fs.writeFile(`{cats}/kimi.txt`, KIMI_CATALOG)
	installCatalogCli(fullBin, "agy", `{cats}/agy.txt`, `{cats}/agy.rc`, '[ "$1" = "models" ]')
	installCatalogCli(fullBin, "grok", `{cats}/grok.txt`, `{cats}/grok.rc`, '[ "$1" = "models" ]')
	installCatalogCli(fullBin, "agent", `{cats}/agent.txt`, `{cats}/agent.rc`, '[ "$1" = "models" ]')
	installCatalogCli(
		fullBin,
		"kimi",
		`{cats}/kimi.txt`,
		`{cats}/kimi.rc`,
		'[ "$1" = "provider" ] && [ "$2" = "list" ] && [ "$3" = "--json" ]'
	)
	link(trap, `{fullBin}/claude`)

	local function runDoc(
		cwd: string,
		binDir: string,
		args: { string },
		extra: { [string]: string }?
	): fixture.Result
		local argv = { `{cwd}/zn` }
		for _, a in args do
			table.insert(argv, a)
		end
		local env: { [string]: string } = { PATH = binDir, HOME = fakeHome }
		for k, v in (extra or {}) :: { [string]: string } do
			env[k] = v
		end
		local r = process.exec("bash", argv, { cwd = cwd, env = env })
		return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
	end

	it(
		"AC1: ./zn doctor --models queries live CLI catalogs and passes when all configured models exist",
		function()
			local r = runDoc(wt, fullBin, { "doctor", "--models" })
			if not r.ok then
				error(`doctor --models failed ({r.code}): {r.stdout}\n{r.stderr}`)
			end
			t.expect(has(r.stdout, "OK   models:live:agy:")).toBe(true)
			t.expect(has(r.stdout, "OK   models:live:grok:")).toBe(true)
			t.expect(has(r.stdout, "OK   models:live:agent:")).toBe(true)
			t.expect(has(r.stdout, "OK   models:live:kimi:")).toBe(true)
			t.expect(has(r.stdout, "WARN models:live:claude:")).toBe(true)
			t.expect(has(r.stdout, "doctor: ok")).toBe(true)
			-- claude was never executed (no catalog command), read-only working tree
			t.expect(fs.isFile(trapLog)).toBe(false)
			t.expect(fixture.git(wt, { "status", "--porcelain" })).toBe("")

			-- skips workerlive.beat()
			local rLive = runDoc(wt, fullBin, { "doctor", "--models" }, {
				ZN_LIVE = "",
				ZN_WORKER = "w-c0494",
				ZN_LIVE_BIN = trap,
				ZN_LIVE_DIR = `{f.base}/live`,
			})
			t.expect(rLive.code).toBe(0)
			t.expect(fs.isFile(trapLog)).toBe(false)

			-- works in a .git-less directory (READ_ONLY exemption)
			local nogit = `{f.base}/nogit`
			local cp = process.exec("cp", { "-R", wt, nogit })
			assert(cp.ok, cp.stderr)
			process.exec("rm", { "-rf", `{nogit}/.git` })
			local rNoGit = runDoc(nogit, fullBin, { "doctor", "--models" })
			t.expect(rNoGit.code).toBe(0)
			t.expect(has(rNoGit.stdout, "doctor: ok")).toBe(true)

			-- bare ./zn doctor still never invokes any AI CLI binary
			local trapOnlyBin = `{f.base}/bin-traps`
			buildBaseBin(trapOnlyBin, trap)
			for _, cli in { "agy", "claude", "grok", "agent", "kimi" } do
				link(trap, `{trapOnlyBin}/{cli}`)
			end
			local rBare = runDoc(wt, trapOnlyBin, { "doctor" })
			t.expect(rBare.code).toBe(0)
			t.expect(fs.isFile(trapLog)).toBe(false)
		end
	)

	it(
		"AC1: ./zn doctor --models fails fast naming stale .models.toml keys and available replacements without caching or rewriting",
		function()
			fs.writeFile(`{wt}/.models.toml`, STALE_MODELS)
			local beforeRaw = fs.readFile(`{wt}/.models.toml`)

			local r = runDoc(wt, fullBin, { "doctor", "--models" })
			t.expect(r.code).toBe(1)
			t.expect(has(r.stdout, "FAIL models:live:agy:")).toBe(true)
			t.expect(has(r.stdout, "[clis.agy].xlight")).toBe(true)
			t.expect(has(r.stdout, "gemini-3.8-flash-high")).toBe(true)
			t.expect(has(r.stdout, "[clis.agy.review].heavy")).toBe(true)
			t.expect(has(r.stdout, "gemini-4-argon-high")).toBe(true)
			t.expect(has(r.stdout, "gemini-4-hydrogen-high")).toBe(true)

			t.expect(has(r.stdout, "FAIL models:live:grok:")).toBe(true)
			t.expect(has(r.stdout, "[clis.grok].light")).toBe(true)
			t.expect(has(r.stdout, "grok-3-retired")).toBe(true)
			t.expect(has(r.stdout, "grok-4.7")).toBe(true)

			t.expect(has(r.stdout, "FAIL models:live:agent:")).toBe(true)
			t.expect(has(r.stdout, "[clis.agent].heavy")).toBe(true)
			t.expect(has(r.stdout, "claude-opus-4-retired")).toBe(true)
			t.expect(has(r.stdout, "claude-opus-5-5-high")).toBe(true)

			t.expect(has(r.stdout, "FAIL models:live:kimi:")).toBe(true)
			t.expect(has(r.stdout, "[clis.kimi].heavy")).toBe(true)
			t.expect(has(r.stdout, "kimi-code-k1-retired")).toBe(true)
			t.expect(has(r.stdout, "kimi-code-k3.1-pro")).toBe(true)

			-- Non-goal 2: .models.toml is never rewritten
			t.expect(fs.readFile(`{wt}/.models.toml`)).toBe(beforeRaw)

			-- Non-goal 1 (narrowed by c0754 5-minute TTL cache): immediate-retirement re-check bypasses cache
			fs.writeFile(`{wt}/.models.toml`, VALID_MODELS)
			t.expect(runDoc(wt, fullBin, { "doctor", "--models" }).code).toBe(0)
			-- Live catalog retires gemini-4-hydrogen-medium immediately
			local retiredAgy = (string.gsub(AGY_CATALOG_ALL, "gemini%-4%-hydrogen%-medium\t[^\n]+\n", "", 1))
			fs.writeFile(`{cats}/agy.txt`, retiredAgy)
			local rRet = runDoc(wt, fullBin, { "doctor", "--models" }, { ZN_MODEL_PREFLIGHT_CACHE = "off" })
			t.expect(rRet.code).toBe(1)
			t.expect(has(rRet.stdout, "[clis.agy].xlight")).toBe(true)
			t.expect(has(rRet.stdout, "gemini-4-hydrogen-medium")).toBe(true)
			t.expect(has(rRet.stdout, "gemini-4-hydrogen-low")).toBe(true)
			-- restore catalog
			fs.writeFile(`{cats}/agy.txt`, AGY_CATALOG_ALL)
		end
	)

	it(
		"AC1: ./zn doctor --models fails closed on catalog command errors, empty catalogs, invalid config, and bad flags",
		function()
			fs.writeFile(`{wt}/.models.toml`, VALID_MODELS)

			-- Catalog command exits non-zero -> FAIL
			fs.writeFile(`{cats}/agy.rc`, "1")
			local rErr = runDoc(wt, fullBin, { "doctor", "--models" })
			t.expect(rErr.code).toBe(1)
			t.expect(has(rErr.stdout, "FAIL models:live:agy:")).toBe(true)
			fs.removeFile(`{cats}/agy.rc`)

			-- Catalog command returns no parseable models -> FAIL
			fs.writeFile(`{cats}/agy.txt`, "Fetching available models...\n")
			local rEmpty = runDoc(wt, fullBin, { "doctor", "--models" })
			t.expect(rEmpty.code).toBe(1)
			t.expect(has(rEmpty.stdout, "FAIL models:live:agy:")).toBe(true)
			fs.writeFile(`{cats}/agy.txt`, AGY_CATALOG_ALL)

			-- Uninstalled CLI warns without failing while installed agy passes
			local onlyAgyBin = `{f.base}/bin-only-agy`
			buildBaseBin(onlyAgyBin, trap)
			installCatalogCli(onlyAgyBin, "agy", `{cats}/agy.txt`, `{cats}/agy.rc`, '[ "$1" = "models" ]')
			local rOnlyAgy = runDoc(wt, onlyAgyBin, { "doctor", "--models" })
			t.expect(rOnlyAgy.code).toBe(0)
			t.expect(has(rOnlyAgy.stdout, "OK   models:live:agy:")).toBe(true)
			t.expect(has(rOnlyAgy.stdout, "WARN models:live:grok:")).toBe(true)

			-- Zero configured CLIs installed -> FAIL
			local noCliBin = `{f.base}/bin-no-cli`
			buildBaseBin(noCliBin, trap)
			local rNoCli = runDoc(wt, noCliBin, { "doctor", "--models" })
			t.expect(rNoCli.code).toBe(1)
			t.expect(has(rNoCli.stdout, "FAIL models:live:")).toBe(true)

			-- Invalid .models.toml -> structured FAIL (not unhandled crash)
			fs.writeFile(`{wt}/.models.toml`, "[not valid toml ==\n")
			local rBadToml = runDoc(wt, fullBin, { "doctor", "--models" })
			t.expect(rBadToml.code).toBe(1)
			t.expect(has(rBadToml.stdout, "FAIL models:live:")).toBe(true)
			fs.writeFile(`{wt}/.models.toml`, VALID_MODELS)

			-- Invalid flag combinations refuse with usage containing [--parity] [--models]
			for _, badArgs in
				{
					{ "doctor", "--parity", "--models" },
					{ "doctor", "--models", "extra" },
					{ "doctor", "--bogus" },
				}
			do
				local rBad = runDoc(wt, fullBin, badArgs)
				t.expect(rBad.code).toBe(1)
				t.expect(has(rBad.stderr, "usage: ./zn doctor [--parity] [--models]")).toBe(true)
			end
		end
	)
end)
