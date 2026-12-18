--!strict
-- Spec pass cache (f0507): deterministic SHA-256 fingerprinting over blast-radius trees, working-tree
-- changes, mode flags and Lune version; fail-closed entry/stage validation; and atomic, symlink-safe
-- batch I/O under ~/.cache/zn/spec-pass/ outside the spec jail.
--
-- Top-level requires stay within @lune/* and ./ (z-nile/tests/lib/*) so partial-copy runner fixtures
-- never fail at load time. Optional sibling helpers (./testprojects, ./testwatch, ./testselect)
-- load lazily inside functions after fs.isFile + pcall(require, ...), failing closed when absent.
-- Zero while/repeat loops (zz-arch rule 9).

local fence = require("./fence")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")

local speccache = {}

speccache.VERSION = 1
speccache.MAX_ENTRY_BYTES = 262144
speccache.MAX_STAGE_BYTES = 16777216
speccache.ENABLED_ENV = "ZN_SPEC_CACHE"

export type Scope = "project" | "tracker" | "repo"
export type TreeEntry = { mode: string, hash: string }
export type StatusEntry = { xy: string, path: string, origPath: string? }
export type TreeDigests = { project: string, tracker: string, repo: string }
export type CaseResult = { name: string, ok: boolean }
export type CacheEntry = {
	version: number,
	key: string,
	file: string,
	luneVersion: string,
	loaded: boolean,
	passed: number,
	failed: number,
	detail: string,
	seconds: number,
	cases: { CaseResult },
}
export type StageResult = {
	file: string,
	loaded: boolean,
	cases: { CaseResult },
	detail: string,
	seconds: number,
}
export type ModeFlags = {
	requireAssertions: boolean,
	checkActive: boolean,
	fileExempt: boolean,
	vacuousParent: string,
}
export type FingerprintInput = {
	os: string,
	luneVersion: string,
	home: string,
	file: string,
	scope: Scope,
	flags: ModeFlags,
	specText: string,
	digests: TreeDigests,
	extraSha: string,
}
export type Snapshot = {
	os: string,
	luneVersion: string,
	home: string,
	entries: { [string]: TreeEntry },
	digests: TreeDigests,
	trackerRoots: { string }?,
	registeredHomes: { string }?,
	mounted: { string }?,
}

local REPO_ROOT = string.match(fence.normalize(debug.info(1, "s")), "^(.*)/[^/]+/[^/]+/[^/]+/[^/]+$") or "."

local DEFAULT_CROSS_HOMES: { string } = {
	"pickman",
	"arcade",
	"portal",
	"snake",
	"invaders",
	"asteroids",
	"artillery",
}

local REPO_TOKENS: { string } = {
	"repo-fence",
	"spec-isolation",
	"cachepaths",
	"homespec",
	"tests/lib/loops",
	"tests/lib/scanners",
	"deploylist",
	".spec.luau",
	"@tests/acceptance/",
	"z-nile/affected",
	"z-nile/watch-check",
	"z-nile/reach-check",
	"z-nile/go-parity",
	"go-status",
	"z-nile/vacuous-exempt",
	-- c0524: the Go forms of the whole-repository commands
	"reach-check",
	"watch-check",
	'"affected"',
	"zn affected",
	'"vacuous-exempt"',
}

local TRACKER_TOKENS: { string } = {
	".trackers",
	".tracker",
	"tracker/",
	"skills/",
	"SKILL.md",
	"lessons/",
	"graduated.tsv",
	"legacy-lessons.txt",
	"AGENTS.md",
	"SETUP.md",
	"README.md",
	".claude/",
	".agents/",
	"inputs.tsv",
	"tributaries.toml",
	"projects.toml",
	"game-design.md",
	"architecture.md",
	"trackerfix",
	"engine.copy",
	"audit.run",
	"board.collect",
	"lessons.load",
	"store.list",
	"store.find",
	"store.members",
	"skills.check",
	"skills.load",
	"workread",
	"unitsfacts",
	"checkpaths",
}

local function loadSelect(): any?
	if not fs.isFile(`{REPO_ROOT}/z-nile/tests/lib/testselect.luau`) then
		return nil
	end
	local ok, mod = pcall(require, "./testselect")
	return if ok then mod else nil
end

local function loadProjects(): any?
	if not fs.isFile(`{REPO_ROOT}/z-nile/tests/lib/testprojects.luau`) then
		return nil
	end
	local ok, mod = pcall(require, "./testprojects")
	return if ok then mod else nil
end

local function loadGraph(): any?
	if not fs.isFile(`{REPO_ROOT}/z-nile/tests/lib/graph.luau`) then
		return nil
	end
	local ok, mod = pcall(require, "./graph")
	return if ok then mod else nil
end

local function loadWatch(): any?
	if not fs.isFile(`{REPO_ROOT}/z-nile/tests/lib/testwatch.luau`) then
		return nil
	end
	local ok, mod = pcall(require, "./testwatch")
	return if ok then mod else nil
end

local function isHex64(s: string): boolean
	return #s == 64 and string.match(s, "^[0-9a-f]+$") ~= nil
end

local function isFiniteNonNegative(n: any): boolean
	return type(n) == "number" and n == n and n ~= math.huge and n ~= -math.huge and n >= 0
end

local function hasTrackerOrSkillsPath(path: string): boolean
	return path == ".trackers"
		or string.sub(path, 1, 10) == ".trackers/"
		or path == ".tracker"
		or string.sub(path, 1, 9) == ".tracker/"
		or string.find(path, "/.tracker/", 1, true) ~= nil
		or path == "tracker"
		or string.sub(path, 1, 8) == "tracker/"
		or string.sub(path, 1, 7) == "skills/"
		or string.find(path, "/skills/", 1, true) ~= nil
		or string.sub(path, 1, 8) == ".claude/"
		or string.sub(path, 1, 8) == ".agents/"
end

local function isUnderTrackerRoot(path: string, trackerRoots: { string }): boolean
	for _, r in trackerRoots do
		if path == r or string.sub(path, 1, #r + 1) == r .. "/" then
			return true
		end
	end
	return path == ".trackers"
		or string.sub(path, 1, 10) == ".trackers/"
		or path == ".tracker"
		or string.sub(path, 1, 9) == ".tracker/"
		or string.find(path, "/.tracker/", 1, true) ~= nil
		or path == "tracker"
		or string.sub(path, 1, 8) == "tracker/"
end

-- the files every spec runs on, whatever its home: the runner and its helpers, the gate's shell library (its *.sh
-- files and the fence's git hooks), the registry, and the Go zn every fixture's ./zn runs (c0524: the root launcher
-- and its sources; the registry's reader is `zn roots`)
local function isSharedHarness(path: string): boolean
	return path == "z-nile/tests/run.luau"
		or string.sub(path, 1, 17) == "z-nile/tests/lib/"
		or path == "z-nile/tests/vacuous-exempt.txt"
		or string.sub(path, 1, 11) == "z-nile/lib/"
		or path == "z-nile/projects.toml"
		or path == "zn"
		or string.sub(path, 1, 10) == "z-nile/go/"
end

function speccache.isDisabled(envValue: string?): boolean
	return envValue == "off"
end

function speccache.isFixturePath(path: string): boolean
	return path == ".cache"
		or string.sub(path, 1, 7) == ".cache/"
		or string.sub(path, -7) == "/.cache"
		or string.find(path, "/.cache/", 1, true) ~= nil
end

function speccache.isCachePath(path: string): boolean
	return speccache.isFixturePath(path) or path == ".worktree" or string.sub(path, 1, 10) == ".worktree/"
end

function speccache.dir(homeEnv: string?): string?
	if homeEnv == nil then
		return nil
	end
	local trimmed = string.gsub(homeEnv, "/+$", "")
	if trimmed == "" then
		return nil
	end
	return `{trimmed}/.cache/zn/spec-pass`
end

function speccache.parseLsTree(raw: string): ({ [string]: TreeEntry }?, string?)
	local parts = string.split(raw, "\0")
	local out: { [string]: TreeEntry } = {}
	for i = 1, #parts do
		local rec = parts[i]
		if rec == "" then
			continue
		end
		local mode, kind, hash, path = string.match(rec, "^(%d+) (%S+) (%x+)\t(.+)$")
		if mode == nil or kind == nil or hash == nil or path == nil then
			return nil, "malformed ls-tree entry"
		end
		if mode == "160000" then
			return nil, "gitlink"
		end
		out[path] = { mode = mode, hash = hash }
	end
	return out, nil
end

function speccache.parseStatus(raw: string): { StatusEntry }
	local parts = string.split(raw, "\0")
	local out: { StatusEntry } = {}
	local skipNext = false
	for i = 1, #parts do
		if skipNext then
			skipNext = false
			continue
		end
		local rec = parts[i]
		if #rec >= 4 and string.sub(rec, 3, 3) == " " then
			local xy = string.sub(rec, 1, 2)
			local path = string.sub(rec, 4)
			local x = string.sub(xy, 1, 1)
			local y = string.sub(xy, 2, 2)
			local origPath: string? = nil
			if x == "R" or x == "C" or y == "R" or y == "C" then
				if i + 1 <= #parts and parts[i + 1] ~= "" then
					origPath = parts[i + 1]
					skipNext = true
				end
			end
			table.insert(out, { xy = xy, path = path, origPath = origPath })
		end
	end
	table.sort(out, function(a: StatusEntry, b: StatusEntry): boolean
		if a.path ~= b.path then
			return a.path < b.path
		end
		return a.xy < b.xy
	end)
	return out
end

function speccache.parseInputs(
	raw: string,
	homePrefix: string?,
	roots: { string }?
): ({ [string]: { string } }?, string?)
	local sel = loadSelect()
	if sel == nil then
		return nil, "select module unavailable"
	end
	return sel.parseInputs(raw, homePrefix or "", roots)
end

function speccache.classify(
	home: string,
	specFile: string,
	specText: string,
	watchPaths: { string }?,
	inputRules: { string }?,
	registeredHomes: { string }?
): Scope?
	local starInput = false
	if inputRules ~= nil then
		for _, rule in inputRules do
			if string.sub(rule, 1, 4) == "ref:" then
				return nil
			end
			if rule == "*" then
				starInput = true
			end
		end
	end

	-- Sequestered specs, tests/meta/, inputs "*" and repo-wide meta/scanner/spec-reading specs classify as "repo".
	if
		starInput
		or string.sub(specFile, 1, 10) == ".trackers/"
		or string.find(specFile, "/.trackers/", 1, true) ~= nil
		or string.sub(specFile, 1, 9) == ".tracker/"
		or string.find(specFile, "/.tracker/", 1, true) ~= nil
		or string.sub(specFile, 1, 8) == "tracker/"
		or string.find(specFile, "/tracker/", 1, true) ~= nil
		or string.sub(specFile, 1, 11) == "tests/meta/"
		or string.find(specFile, "/tests/meta/", 1, true) ~= nil
	then
		return "repo"
	end
	for _, tok in REPO_TOKENS do
		if string.find(specText, tok, 1, true) ~= nil then
			return "repo"
		end
	end
	if home == "z-nile" then
		for _, h in registeredHomes or DEFAULT_CROSS_HOMES do
			if h ~= "." and h ~= "z-nile" and string.find(specText, h .. "/", 1, true) ~= nil then
				return "repo"
			end
		end
	end

	-- Tracker/skill/lesson/doc specs classify as "tracker".
	for _, tok in TRACKER_TOKENS do
		if string.find(specText, tok, 1, true) ~= nil then
			return "tracker"
		end
	end
	if watchPaths ~= nil then
		for _, p in watchPaths do
			if hasTrackerOrSkillsPath(p) then
				return "tracker"
			end
		end
	end
	if inputRules ~= nil then
		for _, r in inputRules do
			if hasTrackerOrSkillsPath(r) then
				return "tracker"
			end
		end
	end

	return "project"
end

function speccache.inProjectBlastRadius(
	home: string,
	path: string,
	registeredHomes: { string },
	trackerRoots: { string },
	mounted: { string }?
): boolean
	if speccache.isCachePath(path) then
		return false
	end
	if string.sub(path, -10) == ".spec.luau" then
		return false
	end
	if
		string.sub(path, 1, 7) == "skills/"
		or string.find(path, "/skills/", 1, true) ~= nil
		or string.sub(path, 1, 8) == ".claude/"
		or string.sub(path, 1, 8) == ".agents/"
	then
		return false
	end
	-- Shared root configs and metadata (including .trackers/compaction.txt and any */.models.toml).
	if
		path == ".models.toml"
		or string.sub(path, -13) == "/.models.toml"
		or string.sub(path, 1, 8) == ".github/"
		or path == "CLAUDE.md"
		or path == ".trackers/compaction.txt"
		or path == "z-nile/compaction.txt"
		or path == "zn"
		or string.sub(path, 1, 8) == "scripts/"
		or path == ".luaurc"
		or path == "rokit.toml"
		or path == "selene.toml"
		or path == "stylua.toml"
		or path == ".gitignore"
	then
		return true
	end
	if isUnderTrackerRoot(path, trackerRoots) then
		return false
	end
	if home == "z-nile" then
		return string.sub(path, 1, 7) == "z-nile/"
	end
	if home == "." then
		if isSharedHarness(path) then
			return true
		end
		for _, h in registeredHomes do
			if h ~= "." and (path == h or string.sub(path, 1, #h + 1) == h .. "/") then
				return false
			end
		end
		return true
	end
	-- a folder of another home this home's places map is built into them (c0648)
	local folders: { string } = mounted or {}
	for _, m in folders do
		if path == m or string.sub(path, 1, #m + 1) == m .. "/" then
			return true
		end
	end
	return string.sub(path, 1, #home + 1) == home .. "/"
		or string.sub(path, 1, 7) == "arcade/"
		or isSharedHarness(path)
end

function speccache.inTrackerExtra(path: string, trackerRoots: { string }): boolean
	if speccache.isCachePath(path) then
		return false
	end
	if string.sub(path, -10) == ".spec.luau" then
		return true
	end
	if isUnderTrackerRoot(path, trackerRoots) then
		return true
	end
	return string.sub(path, 1, 7) == "skills/"
		or string.find(path, "/skills/", 1, true) ~= nil
		or string.sub(path, 1, 8) == ".claude/"
		or string.sub(path, 1, 8) == ".agents/"
		or path == "AGENTS.md"
		or path == "SETUP.md"
		or path == "README.md"
		or path == "game-design.md"
		or string.sub(path, -15) == "/game-design.md"
		or path == "architecture.md"
		or string.sub(path, -16) == "/architecture.md"
end

function speccache.treeDigests(
	entries: { [string]: TreeEntry },
	home: string,
	registeredHomes: { string },
	trackerRoots: { string },
	mounted: { string }?
): TreeDigests
	local paths: { string } = {}
	for path in entries do
		if not speccache.isCachePath(path) then
			table.insert(paths, path)
		end
	end
	table.sort(paths)
	local projLines: { string } = {}
	local trkLines: { string } = {}
	local repoLines: { string } = {}
	for _, path in paths do
		local e = entries[path]
		local line = `{path}\0{e.mode}\0{e.hash}\n`
		table.insert(repoLines, line)
		if speccache.inProjectBlastRadius(home, path, registeredHomes, trackerRoots, mounted) then
			table.insert(projLines, line)
			table.insert(trkLines, line)
		elseif speccache.inTrackerExtra(path, trackerRoots) then
			table.insert(trkLines, line)
		end
	end
	return {
		project = serde.hash("sha256", table.concat(projLines)),
		tracker = serde.hash("sha256", table.concat(trkLines)),
		repo = serde.hash("sha256", table.concat(repoLines)),
	}
end

function speccache.extraDigest(
	entries: { [string]: TreeEntry },
	watchPaths: { string }?,
	inputRules: { string }?
): string
	local exactSet: { [string]: boolean } = {}
	local prefixSet: { [string]: boolean } = {}
	local exactList: { string } = {}
	local prefixList: { string } = {}
	local function addRule(rule: string)
		if rule == "" or rule == "*" or string.sub(rule, 1, 4) == "ref:" then
			return
		end
		if string.sub(rule, -1) == "/" then
			if not prefixSet[rule] then
				prefixSet[rule] = true
				table.insert(prefixList, rule)
			end
		else
			if not exactSet[rule] then
				exactSet[rule] = true
				table.insert(exactList, rule)
			end
		end
	end
	if watchPaths ~= nil then
		for _, p in watchPaths do
			addRule(p)
		end
	end
	if inputRules ~= nil then
		for _, r in inputRules do
			addRule(r)
		end
	end
	if #exactList == 0 and #prefixList == 0 then
		return ""
	end
	table.sort(exactList)
	table.sort(prefixList)

	local lines: { string } = {}
	for _, p in exactList do
		local e = entries[p]
		if e ~= nil and not speccache.isCachePath(p) then
			table.insert(lines, `{p}\0{e.mode}\0{e.hash}\n`)
		else
			table.insert(lines, `{p}\0MISSING\n`)
		end
	end
	if #prefixList > 0 then
		local sortedKeys: { string } = {}
		for k in entries do
			if not speccache.isCachePath(k) then
				table.insert(sortedKeys, k)
			end
		end
		table.sort(sortedKeys)
		for _, pref in prefixList do
			table.insert(lines, `DIR\0{pref}\n`)
			for _, k in sortedKeys do
				if string.sub(k, 1, #pref) == pref then
					local e = entries[k]
					table.insert(lines, `{k}\0{e.mode}\0{e.hash}\n`)
				end
			end
		end
	end
	return serde.hash("sha256", table.concat(lines))
end

function speccache.fingerprint(input: FingerprintInput): string
	local scopeDigest = if input.scope == "project"
		then input.digests.project
		elseif input.scope == "tracker" then input.digests.tracker
		else input.digests.repo
	local payload = table.concat({
		"zn-spec-pass-v1",
		`os={input.os}`,
		`lune={input.luneVersion}`,
		`home={input.home}`,
		`file={input.file}`,
		`scope={input.scope}`,
		`reqAssert={if input.flags.requireAssertions then "1" else "0"}`,
		`checkActive={if input.flags.checkActive then "1" else "0"}`,
		`fileExempt={if input.flags.fileExempt then "1" else "0"}`,
		`vacuousParent={input.flags.vacuousParent}`,
		`specSha={serde.hash("sha256", input.specText)}`,
		`treeSha={scopeDigest}`,
		`extraSha={input.extraSha}`,
	}, "\0")
	return serde.hash("sha256", payload)
end

function speccache.encodeEntry(entry: CacheEntry): string
	return serde.encode("json" :: "json", entry)
end

local function validateCases(rawCases: any, requireAllOk: boolean): { CaseResult }?
	if type(rawCases) ~= "table" then
		return nil
	end
	local tbl = rawCases :: { [any]: any }
	local n = #tbl
	local keyCount = 0
	for k in tbl do
		if type(k) ~= "number" or k < 1 or k > n or k ~= math.floor(k) then
			return nil
		end
		keyCount += 1
	end
	if keyCount ~= n then
		return nil
	end
	local out: { CaseResult } = {}
	for i = 1, n do
		local c = tbl[i]
		if type(c) ~= "table" or type(c.name) ~= "string" or type(c.ok) ~= "boolean" then
			return nil
		end
		if requireAllOk and c.ok ~= true then
			return nil
		end
		table.insert(out, { name = c.name :: string, ok = c.ok :: boolean })
	end
	return out
end

function speccache.validateEntry(
	raw: string,
	expectedKey: string,
	expectedFile: string,
	expectedLuneVersion: string,
	maxBytes: number?
): CacheEntry?
	local cap = maxBytes or speccache.MAX_ENTRY_BYTES
	if #raw == 0 or #raw > cap then
		return nil
	end
	local ok, doc = pcall(serde.decode, "json" :: "json", raw)
	if not ok or type(doc) ~= "table" then
		return nil
	end
	local d = doc :: { [string]: any }
	if
		d.version ~= speccache.VERSION
		or d.key ~= expectedKey
		or d.file ~= expectedFile
		or d.luneVersion ~= expectedLuneVersion
		or d.loaded ~= true
		or d.failed ~= 0
		or d.detail ~= ""
		or not isFiniteNonNegative(d.seconds)
		or type(d.passed) ~= "number"
		or d.passed ~= math.floor(d.passed)
		or d.passed < 0
	then
		return nil
	end
	local cases = validateCases(d.cases, true)
	if cases == nil or d.passed ~= #cases then
		return nil
	end
	return {
		version = speccache.VERSION,
		key = expectedKey,
		file = expectedFile,
		luneVersion = expectedLuneVersion,
		loaded = true,
		passed = #cases,
		failed = 0,
		detail = "",
		seconds = d.seconds :: number,
		cases = cases,
	}
end

function speccache.validateStageRecord(rec: any, expectedFile: string): StageResult?
	if type(rec) ~= "table" then
		return nil
	end
	local r = rec :: { [string]: any }
	if
		r.file ~= expectedFile
		or type(r.loaded) ~= "boolean"
		or type(r.detail) ~= "string"
		or not isFiniteNonNegative(r.seconds)
	then
		return nil
	end
	local cases = validateCases(r.cases, false)
	if cases == nil then
		return nil
	end
	return {
		file = expectedFile,
		loaded = r.loaded :: boolean,
		cases = cases,
		detail = r.detail :: string,
		seconds = r.seconds :: number,
	}
end

function speccache.summaryLine(cached: number, executed: number): string
	return `spec-cache: {cached} cached, {executed} executed`
end

-- ================================================================================================
-- Edge I/O layer (scrubbed-env Perl + fence.cleanGit; called only from unjailed top-level runner)
-- ================================================================================================

local function runPerl(script: string, args: { string }, stdin: string?): process.ExecResult
	local argv: { string } = { "-u", "PERL5OPT", "-u", "PERL5LIB", "-u", "PERLLIB", "perl", "-e", script }
	for _, a in args do
		table.insert(argv, a)
	end
	local opts = if stdin ~= nil then { stdio = { stdin = stdin } } else nil
	return process.exec("/usr/bin/env", argv, opts)
end

local function decodeHex(hex: string): string
	return (
		string.gsub(hex, "..", function(pair: string): string
			return string.char(tonumber(pair, 16) :: number)
		end)
	)
end

local function gitBlobSha1(bytes: string): string
	return serde.hash("sha1", `blob {#bytes}\0{bytes}`)
end

function speccache.luneVersion(): string?
	local ok, r = pcall(process.exec, "lune", { "--version" })
	if not ok or not r.ok then
		return nil
	end
	local v = string.gsub(string.gsub(r.stdout, "^%s+", ""), "%s+$", "")
	return if v ~= "" then v else nil
end

-- Lazily resolves and parses a spec's watch file via ./testwatch. Returns `(true, paths)` when parsed,
-- `(true, nil)` when no watch file exists, or `(false, nil)` when a watch file exists but fails to parse or
-- testwatch.luau is absent (fail closed).
function speccache.readWatch(root: string, repoRelSpec: string): (boolean, { string }?)
	local wMod = loadWatch()
	if wMod == nil then
		local beside = string.gsub(repoRelSpec, "%.spec%.luau$", ".watch.txt")
		local accDir = string.match(repoRelSpec, "^(.-/tests/acceptance/[^/]+)/%S+%.spec%.luau$")
			or string.match(repoRelSpec, "^(tests/acceptance/[^/]+)/%S+%.spec%.luau$")
		if fs.isFile(`{root}/{beside}`) or (accDir ~= nil and fs.isFile(`{root}/{accDir}/watch.txt`)) then
			return false, nil
		end
		return true, nil
	end
	local wRel: string = wMod.fileFor(repoRelSpec)
	local full = `{root}/{wRel}`
	if not fs.isFile(full) then
		return true, nil
	end
	local okR, text = pcall(fs.readFile, full)
	if not okR or type(text) ~= "string" then
		return false, nil
	end
	local parsed, _err = wMod.parse(text)
	if parsed == nil then
		return false, nil
	end
	return true, parsed
end

-- Batch lstat of dirty paths under `root`: reads NUL-separated repo-relative paths on stdin, outputs one
-- `<kind>\t<modeOrEmpty>\t<hexTargetOrEmpty>\t<hexPath>\n` line per path.
local LSTAT_BATCH = table.concat({
	"use strict; use warnings; binmode(STDIN); binmode(STDOUT);",
	'my $root = shift @ARGV; exit 1 unless defined $root && $root ne "";',
	'local $/ = "\\0";',
	"while (my $rel = <STDIN>) {",
	'  chomp $rel; next if $rel eq "";',
	'  my $full = "$root/$rel";',
	'  my $hp = unpack("H*", $rel);',
	"  my @st = lstat($full);",
	'  if (!@st) { print "missing\t\t\t$hp\\n"; next; }',
	"  if (-l _) {",
	"    my $t = readlink($full);",
	'    if (!defined $t) { print "error\t\t\t$hp\\n"; next; }',
	'    print "symlink\t120000\t" . unpack("H*", $t) . "\t$hp\\n";',
	"  } elsif (-d _) {",
	'    print "dir\t\t\t$hp\\n";',
	"  } elsif (-f _) {",
	'    my $mode = ($st[2] & 0111) ? "100755" : "100644";',
	'    print "file\t$mode\t\t$hp\\n";',
	"  } else {",
	'    print "other\t\t\t$hp\\n";',
	"  }",
	"}",
}, "\n")

type DiskInfo = { kind: string, mode: string, target: string }

local function inspectDiskBatch(root: string, paths: { string }): { [string]: DiskInfo }?
	if #paths == 0 then
		return {}
	end
	local stdin = table.concat(paths, "\0") .. "\0"
	local ok, r = pcall(runPerl, LSTAT_BATCH, { root }, stdin)
	if not ok or not r.ok then
		return nil
	end
	local out: { [string]: DiskInfo } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local fields = string.split(line, "\t")
		if #fields ~= 4 then
			return nil
		end
		local kind, mode, hexTarget, hexPath = fields[1], fields[2], fields[3], fields[4]
		local rel = decodeHex(hexPath)
		local target = if hexTarget ~= "" then decodeHex(hexTarget) else ""
		out[rel] = { kind = kind, mode = mode, target = target }
	end
	return out
end

local function hashRegularFiles(root: string, paths: { string }): { [string]: string }?
	if #paths == 0 then
		return {}
	end
	local out: { [string]: string } = {}
	local plain: { string } = {}
	local withNewline: { string } = {}
	for _, p in paths do
		if string.find(p, "\n", 1, true) ~= nil then
			table.insert(withNewline, p)
		else
			table.insert(plain, p)
		end
	end
	if #plain > 0 then
		local ok, stdout =
			fence.cleanGit(root, { "hash-object", "--stdin-paths" }, table.concat(plain, "\n") .. "\n")
		if not ok then
			return nil
		end
		local hashes: { string } = {}
		for h in string.gmatch(stdout, "[^\r\n]+") do
			table.insert(hashes, h)
		end
		if #hashes ~= #plain then
			return nil
		end
		for i = 1, #plain do
			out[plain[i]] = hashes[i]
		end
	end
	for _, p in withNewline do
		local ok, stdout = fence.cleanGit(root, { "hash-object", "--", p })
		if not ok then
			return nil
		end
		local h = string.match(stdout, "^(%x+)")
		if h == nil then
			return nil
		end
		out[p] = h
	end
	return out
end

local function readStageEntries(root: string, paths: { string }): { [string]: TreeEntry }?
	if #paths == 0 then
		return {}
	end
	local argv = { "ls-files", "--stage", "-z", "--" }
	for _, p in paths do
		table.insert(argv, p)
	end
	local ok, raw = fence.cleanGit(root, argv)
	if not ok then
		return nil
	end
	local parts = string.split(raw, "\0")
	local out: { [string]: TreeEntry } = {}
	for i = 1, #parts do
		local rec = parts[i]
		if rec == "" then
			continue
		end
		local mode, hash, stage, path = string.match(rec, "^(%d+) (%x+) (%d+)\t(.+)$")
		if mode == nil or hash == nil or stage == nil or path == nil then
			return nil
		end
		if mode == "160000" or stage ~= "0" then
			return nil
		end
		out[path] = { mode = mode, hash = hash }
	end
	return out
end

function speccache.snapshot(root: string, home: string, knownHomes: { string }?): Snapshot?
	local luneVer = speccache.luneVersion()
	if luneVer == nil then
		return nil
	end
	local okTree, rawTree = fence.cleanGit(root, { "ls-tree", "-r", "--full-tree", "-z", "HEAD" })
	if not okTree then
		return nil
	end
	local entries, treeErr = speccache.parseLsTree(rawTree)
	if entries == nil or treeErr ~= nil then
		return nil
	end
	local okSt, rawSt = fence.cleanGit(root, { "status", "-z", "--porcelain=v1", "-uall" })
	if not okSt then
		return nil
	end
	local statusEntries = speccache.parseStatus(rawSt)

	local registeredHomes: { string } = {}
	local trackerRoots: { string } = {}
	local projMod = loadProjects()
	if projMod ~= nil and fs.isFile(`{root}/z-nile/projects.toml`) then
		local okP, reg = pcall(projMod.load, root, true)
		if not okP or reg == nil then
			return nil
		end
		for _, p in (reg :: any).projects do
			table.insert(registeredHomes, p.home)
		end
		trackerRoots = (projMod :: any).roots(reg)
	else
		registeredHomes = knownHomes or { home }
		trackerRoots = { ".trackers/pickman", ".trackers/z-nile", "tracker" }
	end

	-- Fail closed on any unmerged conflict state before applying overlays.
	for _, entry in statusEntries do
		local x = string.sub(entry.xy, 1, 1)
		local y = string.sub(entry.xy, 2, 2)
		if x == "U" or y == "U" or entry.xy == "AA" or entry.xy == "DD" then
			return nil
		end
	end

	-- Pass 1: retire rename sources (never copies) before overlaying destination/replacement paths.
	for _, entry in statusEntries do
		if
			string.sub(entry.xy, 1, 1) == "R"
			and entry.origPath ~= nil
			and not speccache.isCachePath(entry.origPath)
		then
			entries[entry.origPath] = nil
		end
	end

	-- Collect unique non-cache dirty paths for batched disk inspection and staged index lookup.
	local trackedList: { StatusEntry } = {}
	local untrackedList: { StatusEntry } = {}
	local inspectSet: { [string]: boolean } = {}
	local inspectPaths: { string } = {}
	local stageSet: { [string]: boolean } = {}
	local stagePaths: { string } = {}
	for _, entry in statusEntries do
		if speccache.isCachePath(entry.path) then
			continue
		end
		if not inspectSet[entry.path] then
			inspectSet[entry.path] = true
			table.insert(inspectPaths, entry.path)
		end
		if entry.xy == "??" then
			table.insert(untrackedList, entry)
		else
			table.insert(trackedList, entry)
			local x = string.sub(entry.xy, 1, 1)
			local y = string.sub(entry.xy, 2, 2)
			if x ~= " " and x ~= "D" and y ~= " " then
				if not stageSet[entry.path] then
					stageSet[entry.path] = true
					table.insert(stagePaths, entry.path)
				end
			end
		end
	end

	local diskMap = inspectDiskBatch(root, inspectPaths)
	if diskMap == nil then
		return nil
	end

	local regularFiles: { string } = {}
	for _, p in inspectPaths do
		local info = diskMap[p]
		if info == nil then
			return nil
		end
		if info.kind == "dir" or info.kind == "other" or info.kind == "error" then
			return nil
		end
		if info.kind == "file" then
			table.insert(regularFiles, p)
		end
	end
	local regularHashes = hashRegularFiles(root, regularFiles)
	if regularHashes == nil then
		return nil
	end

	local stageMap = readStageEntries(root, stagePaths)
	if stageMap == nil then
		return nil
	end

	local function diskEntryFor(path: string): (string?, string?)
		local info = diskMap[path]
		if info == nil or info.kind == "missing" then
			return nil, nil
		end
		if info.kind == "symlink" then
			return "120000", gitBlobSha1(info.target)
		end
		local sha = regularHashes[path]
		if sha == nil then
			return nil, nil
		end
		return info.mode, sha
	end

	-- Pass 2a: overlay tracked/staged entries (processed before untracked so `D ` + `??` from `git rm --cached`
	-- clears the tracked entry first and Pass 2b then writes a distinct `staged-del+untracked:` entry).
	local stagedDeleted: { [string]: boolean } = {}
	for _, entry in trackedList do
		local x = string.sub(entry.xy, 1, 1)
		local y = string.sub(entry.xy, 2, 2)
		if x == "D" then
			entries[entry.path] = nil
			stagedDeleted[entry.path] = true
			continue
		end
		local diskMode, diskSha = diskEntryFor(entry.path)
		if diskMode == nil or diskSha == nil then
			if x ~= " " then
				local st = stageMap[entry.path]
				if st == nil then
					return nil
				end
				entries[entry.path] = { mode = "staged-only:" .. st.mode, hash = st.hash }
			else
				entries[entry.path] = nil
			end
		else
			local finalHash = diskSha
			if x ~= " " and y ~= " " then
				local st = stageMap[entry.path]
				if st == nil then
					return nil
				end
				if st.mode ~= diskMode or st.hash ~= diskSha then
					finalHash = `{diskSha}:staged:{st.mode}:{st.hash}`
				end
			end
			entries[entry.path] = { mode = diskMode, hash = finalHash }
		end
	end

	-- Pass 2b: overlay untracked (`??`) entries with `untracked:` (or `staged-del+untracked:` when paired
	-- with a staged deletion from `git rm --cached`) so `git add` / `git rm --cached` change the digest
	-- while `git add` -> `git commit` preserves continuity.
	for _, entry in untrackedList do
		local diskMode, diskSha = diskEntryFor(entry.path)
		if diskMode == nil or diskSha == nil then
			entries[entry.path] = nil
		else
			local prefix = if stagedDeleted[entry.path] then "staged-del+untracked:" else "untracked:"
			entries[entry.path] = { mode = prefix .. diskMode, hash = diskSha }
		end
	end

	-- the folders of other homes this home's places map (c0648); a place that does not read keeps the cache off
	local mounted: { string } = {}
	if home ~= "z-nile" then
		local graphMod = loadGraph() -- a fixture without the graph library has no reader of places, as before c0648
		if graphMod ~= nil then
			local okM, found = pcall(graphMod.mountedFolders, root, home)
			if not okM then
				return nil
			end
			mounted = found
		end
	end
	local digests = speccache.treeDigests(entries, home, registeredHomes, trackerRoots, mounted)
	return {
		os = process.os,
		luneVersion = luneVer,
		home = home,
		entries = entries,
		digests = digests,
		trackerRoots = trackerRoots,
		registeredHomes = registeredHomes,
		mounted = mounted,
	}
end

local READ_BATCH = table.concat({
	"use strict; use warnings; use Fcntl qw(O_RDONLY O_NOFOLLOW O_NONBLOCK);",
	"binmode(STDIN); binmode(STDOUT);",
	"my ($dir, $max) = @ARGV;",
	'exit 0 unless defined $dir && $dir ne "" && defined $max && $max =~ /^\\d+$/;',
	"my $p1 = $dir; $p1 =~ s{/[^/]+$}{};",
	"my $p2 = $p1;  $p2 =~ s{/[^/]+$}{};",
	"for my $d ($p2, $p1, $dir) {",
	"  my @st = lstat($d);",
	"  exit 0 unless @st && !-l _ && -d _;",
	"}",
	"while (my $key = <STDIN>) {",
	"  chomp $key;",
	"  next unless $key =~ /^[0-9a-f]{64}$/;",
	'  my $path = "$dir/$key.json";',
	"  my $fh;",
	"  next unless sysopen($fh, $path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK);",
	"  binmode($fh);",
	"  my @st = stat($fh);",
	"  if (!@st || !-f $fh || $st[7] <= 0 || $st[7] > $max) { close($fh); next; }",
	'  my $buf = ""; my $chunk = "";',
	"  while (length($buf) <= $max) {",
	"    my $n = sysread($fh, $chunk, 65536);",
	'    if (!defined $n) { $buf = ""; last; }',
	"    last if $n == 0;",
	"    $buf .= $chunk;",
	"  }",
	"  close($fh);",
	"  next if length($buf) == 0 || length($buf) > $max;",
	'  print "$key\\t" . unpack("H*", $buf) . "\\n";',
	"}",
}, "\n")

function speccache.readBatch(cacheDir: string, keys: { string }): { [string]: string }
	local out: { [string]: string } = {}
	if cacheDir == "" or #keys == 0 then
		return out
	end
	local validKeys: { string } = {}
	local seen: { [string]: boolean } = {}
	for _, k in keys do
		if isHex64(k) and not seen[k] then
			seen[k] = true
			table.insert(validKeys, k)
		end
	end
	if #validKeys == 0 then
		return out
	end
	local ok, r = pcall(
		runPerl,
		READ_BATCH,
		{ cacheDir, tostring(speccache.MAX_ENTRY_BYTES) },
		table.concat(validKeys, "\n") .. "\n"
	)
	if not ok or not r.ok then
		return out
	end
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local k, hex = string.match(line, "^([0-9a-f]+)\t([0-9a-f]+)$")
		if k ~= nil and hex ~= nil and seen[k] then
			out[k] = decodeHex(hex)
		end
	end
	return out
end

local WRITE_BATCH = table.concat({
	"use strict; use warnings; use Fcntl qw(O_WRONLY O_CREAT O_EXCL O_NOFOLLOW);",
	"binmode(STDIN);",
	"my ($dir, $max) = @ARGV;",
	'exit 1 unless defined $dir && $dir ne "" && defined $max && $max =~ /^\\d+$/;',
	"my $p1 = $dir; $p1 =~ s{/[^/]+$}{};",
	"my $p2 = $p1;  $p2 =~ s{/[^/]+$}{};",
	"my $p3 = $p2;  $p3 =~ s{/[^/]+$}{};",
	'if ($p3 ne "" && !-d $p3) { mkdir($p3, 0700); }',
	"for my $d ($p2, $p1, $dir) {",
	"  my @st = lstat($d);",
	"  if (@st) { exit 1 if -l _ || !-d _; }",
	"  else {",
	"    mkdir($d, 0700) or do { my @s2 = lstat($d); exit 1 unless @s2 && !-l _ && -d _; };",
	"    my @s3 = lstat($d); exit 1 unless @s3 && !-l _ && -d _;",
	"  }",
	"}",
	"my $seq = 0;",
	"while (my $hdr = <STDIN>) {",
	"  chomp $hdr;",
	"  my ($key, $len) = split /\\t/, $hdr, 2;",
	"  exit 1 unless defined $key && $key =~ /^[0-9a-f]{64}$/ && defined $len && $len =~ /^\\d+$/;",
	"  exit 1 if $len == 0 || $len > $max;",
	'  my $buf = "";',
	"  while (length($buf) < $len) {",
	"    my $got = read(STDIN, my $chunk, $len - length($buf));",
	"    exit 1 unless defined $got && $got > 0;",
	"    $buf .= $chunk;",
	"  }",
	'  my $nl = ""; read(STDIN, $nl, 1);',
	"  $seq++;",
	'  my $tmp = "$dir/.$key.$$.$seq.tmp";',
	"  my $fh;",
	"  sysopen($fh, $tmp, O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW, 0600) or exit 1;",
	"  binmode($fh);",
	"  my $off = 0;",
	"  while ($off < length($buf)) {",
	"    my $w = syswrite($fh, $buf, length($buf) - $off, $off);",
	"    if (!defined $w || $w <= 0) { close($fh); unlink($tmp); exit 1; }",
	"    $off += $w;",
	"  }",
	"  if (!close($fh)) { unlink($tmp); exit 1; }",
	'  if (!rename($tmp, "$dir/$key.json")) { unlink($tmp); exit 1; }',
	"}",
	"exit 0;",
}, "\n")

function speccache.writeBatch(cacheDir: string, items: { { key: string, payload: string } }): boolean
	if cacheDir == "" then
		return false
	end
	if #items == 0 then
		return true
	end
	local chunks: { string } = {}
	for _, item in items do
		if not isHex64(item.key) or #item.payload == 0 or #item.payload > speccache.MAX_ENTRY_BYTES then
			return false
		end
		table.insert(chunks, `{item.key}\t{#item.payload}\n{item.payload}\n`)
	end
	local ok, r =
		pcall(runPerl, WRITE_BATCH, { cacheDir, tostring(speccache.MAX_ENTRY_BYTES) }, table.concat(chunks))
	return ok and r.ok
end

local READ_STAGE = table.concat({
	"use strict; use warnings; use Fcntl qw(O_RDONLY O_NOFOLLOW O_NONBLOCK);",
	"binmode(STDOUT);",
	"my ($path, $max) = @ARGV;",
	'exit 1 unless defined $path && $path ne "" && defined $max && $max =~ /^\\d+$/;',
	"my $fh;",
	"sysopen($fh, $path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK) or exit 1;",
	"binmode($fh);",
	"my @st = stat($fh);",
	"if (!@st || !-f $fh || $st[7] <= 0 || $st[7] > $max) { close($fh); exit 1; }",
	'my $buf = ""; my $chunk = "";',
	"while (length($buf) <= $max) {",
	"  my $n = sysread($fh, $chunk, 65536);",
	"  if (!defined $n) { close($fh); exit 1; }",
	"  last if $n == 0;",
	"  $buf .= $chunk;",
	"}",
	"close($fh);",
	"exit 1 if length($buf) == 0 || length($buf) > $max;",
	"print $buf;",
	"exit 0;",
}, "\n")

function speccache.readStageFile(path: string): string?
	if path == "" then
		return nil
	end
	local ok, r = pcall(runPerl, READ_STAGE, { path, tostring(speccache.MAX_STAGE_BYTES) })
	if not ok or not r.ok then
		return nil
	end
	if #r.stdout == 0 or #r.stdout > speccache.MAX_STAGE_BYTES then
		return nil
	end
	return r.stdout
end

local WRITE_ATOMIC = table.concat({
	"use strict; use warnings; use Fcntl qw(O_WRONLY O_CREAT O_EXCL O_NOFOLLOW);",
	"binmode(STDIN);",
	"my ($base, $rel) = @ARGV;",
	'exit 1 unless defined $base && $base ne "" && defined $rel && $rel ne "";',
	"my @segs = split m{/}, $rel;",
	"exit 1 unless @segs >= 1;",
	'for my $s (@segs) { exit 1 if $s eq "" || $s eq "." || $s eq ".."; }',
	"my $fname = pop @segs;",
	"my $cur = $base;",
	"my @st0 = lstat($cur);",
	"if (@st0) { exit 1 if -l _ || !-d _; }",
	"else {",
	"  mkdir($cur, 0700) or do { my @s2 = lstat($cur); exit 1 unless @s2 && !-l _ && -d _; };",
	"  my @s3 = lstat($cur); exit 1 unless @s3 && !-l _ && -d _;",
	"}",
	"for my $s (@segs) {",
	'  $cur .= "/$s";',
	"  my @st = lstat($cur);",
	"  if (@st) { exit 1 if -l _ || !-d _; }",
	"  else {",
	"    mkdir($cur, 0700) or do { my @s2 = lstat($cur); exit 1 unless @s2 && !-l _ && -d _; };",
	"    my @s3 = lstat($cur); exit 1 unless @s3 && !-l _ && -d _;",
	"  }",
	"}",
	'local $/; my $buf = <STDIN>; $buf = "" unless defined $buf;',
	'my $tmp = "$cur/.atomic.$$." . int(rand(1000000000)) . ".tmp";',
	"my $fh;",
	"sysopen($fh, $tmp, O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW, 0600) or exit 1;",
	"binmode($fh);",
	"my $off = 0;",
	"while ($off < length($buf)) {",
	"  my $w = syswrite($fh, $buf, length($buf) - $off, $off);",
	"  if (!defined $w || $w <= 0) { close($fh); unlink($tmp); exit 1; }",
	"  $off += $w;",
	"}",
	"if (!close($fh)) { unlink($tmp); exit 1; }",
	'if (!rename($tmp, "$cur/$fname")) { unlink($tmp); exit 1; }',
	"exit 0;",
}, "\n")

function speccache.writeFileAtomic(baseCacheDir: string, targetPath: string, content: string): boolean
	local base = string.gsub(baseCacheDir, "/+$", "")
	if base == "" then
		return false
	end
	if string.sub(targetPath, 1, #base + 1) ~= base .. "/" then
		return false
	end
	local rel = string.sub(targetPath, #base + 2)
	if rel == "" then
		return false
	end
	for _, seg in string.split(rel, "/") do
		if seg == "" or seg == "." or seg == ".." then
			return false
		end
	end
	local ok, r = pcall(runPerl, WRITE_ATOMIC, { base, rel }, content)
	return ok and r.ok
end

return speccache
