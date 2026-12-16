--!strict
-- Content-addressed blast-radius tree-SHA proof receipts (c0613).
-- Pure key derivation, receipt validation, and fast done-tree validation; edge I/O uses
-- scrubbed-env Perl lstat / O_RDONLY|O_NOFOLLOW / O_CREAT|O_EXCL|O_NOFOLLOW + rename(2).
-- Zero while/repeat loops (zz-arch Rule 9).

local changed = require("./changed")
local checkpaths = require("../engine/checkpaths")
local context = require("./context")
local fs = require("@lune/fs")
local graph = require("./graph")
local process = require("@lune/process")
local projects = require("../engine/projects")
local provenance = require("../engine/provenance")
local sel = require("./select")
local serde = require("@lune/serde")
local settings = require("./settings")
local staticcache = require("./staticcache")
local store = require("../engine/store")
local trace = require("../engine/trace")
local treehash = require("../engine/treehash")
local watch = require("./watch")

local proofcache = {}

proofcache.VERSION = 1
proofcache.MAX_RECEIPT_BYTES = 262144

export type Kind = "gate-affected" | "item-check" | "finish" | "promote-check"

export type ToolPins = {
	os: string,
	lune: string,
	stylua: string,
	selene: string,
	luauLsp: string,
	rojo: string,
	goVersion: string,
	nodeVersion: string,
	rokitSha: string,
	globalTypesSha: string,
}

export type GateState = {
	luauSpecs: string,
	goTestCache: string,
	mutants: string,
	lessonsHarvest: string,
	preCodeApproval: string,
	envOverrides: { [string]: string },
}

export type GateKeyInput = {
	pickedProjects: { string },
	blastDigest: string,
	trackerLuauSha: string,
	luauScopeSha: string,
	baseEngineSha: string,
	toolPins: ToolPins,
	gateState: GateState,
	selectedSpecs: { string },
	goChecks: boolean,
	appPageWanted: boolean,
}

export type ItemCheckKeyInput = {
	itemId: string,
	itemKind: string,
	blastDigest: string,
	trackerLuauSha: string,
	itemBlobsSha: string,
	memberIds: { string },
	toolPins: ToolPins,
	gateState: GateState,
	selectedSpecs: { string },
}

export type FinishKeyInput = {
	issueId: string,
	baseSha: string,
	blastDigest: string,
	trackerLuauSha: string,
	itemBlobsSha: string,
	toolPins: ToolPins,
	gateState: GateState,
	selectedSpecs: { string },
}

export type PromoteCheckKeyInput = {
	itemId: string,
	itemKind: string,
	blastDigest: string,
	trackerLuauSha: string,
	itemBlobsSha: string,
	memberIds: { string },
	toolPins: ToolPins,
	gateState: GateState,
}

export type Receipt = {
	version: number,
	key: string,
	kind: Kind,
	ok: boolean,
	head: string,
	blastSha: string,
	resultsText: string?,
}

export type DoneRaftInfo = {
	id: string,
	doneDir: string,
	activeDir: string,
}

export type DoneMemberInfo = {
	id: string,
	doneDir: string,
	activeDir: string,
	promotedDir: string,
}

export type DoneValidateInput = {
	root: string,
	project: string,
	home: string,
	checkResults: boolean?,
	raft: DoneRaftInfo,
	members: { DoneMemberInfo },
}

-- The rules validateDoneFast applies, evaluated from their owners by its caller (z-nile/proof-cache.luau's
-- validate-done, from the tree being checked): the repository fence (z-nile/tests/lib/fencerules.luau) and the
-- .cache folders specs may share (z-nile/tests/lib/cachepaths.luau SHARED_BY_DESIGN). R0310 final-review-001 F3, F5.
export type DoneRules = {
	fenceProblems: (path: string, text: string) -> { string },
	sharedCacheDirs: { [string]: boolean },
}

export type GateInputOpts = {
	goChecks: boolean?,
	appPageWanted: boolean?,
}

-- The gate's stages between its static stages and its specs, in its order: the z-nile/ CLIs `gate_tracker_stages` in
-- z-nile/check.sh runs (R0310 final-review-001 F2, F7). They read the tracker (every watch file; each item's status,
-- design, depends_on and Touched modules), which no key covers, so finish runs them before it writes a gate receipt
-- and done runs them on a receipt hit. proof-cache.spec holds this list to the gate's function.
proofcache.TRACKER_STAGES = { "watch-check", "reach-check" }

-- The `lune` argument lists of the tracker stages; `base` goes to reach-check, as the gate's `--base` does.
function proofcache.trackerStageArgs(base: string?): { { string } }
	local out: { { string } } = {}
	for _, stage in proofcache.TRACKER_STAGES do
		local args = { "run", `z-nile/{stage}` }
		if stage == "reach-check" and base ~= nil and base ~= "" then
			table.insert(args, "--base")
			table.insert(args, base)
		end
		table.insert(out, args)
	end
	return out
end

-- The gate input's selected specs (`<project>:<home-relative path>`) that the gate runs and `results.txt` does not list:
-- a gate receipt from finish stands for the gate's specs only when there are none (R0310 final-review-001 F7). The gate
-- runs its selection with `--exclude-slow`, so a project's slow tier (`slow`, by project; only z-nile has one) is left
-- out, as the gate leaves it out (final-review-002 F2). A spec listed with no case counts: it is how the runner records
-- a suspended spec, which the gate skips the same way. An unreadable results text, or a spec of a project the registry
-- does not name, counts as missing.
function proofcache.specsMissingFromResults(
	selected: { string },
	homes: { [string]: string },
	slow: { [string]: { [string]: any } },
	resultsText: string
): { string }
	local parsed = trace.parseResults(resultsText)
	local missing: { string } = {}
	for _, tagged in selected do
		local proj, rel = string.match(tagged, "^([^:]+):(.+)$")
		local tier = if proj ~= nil then slow[proj] else nil
		if tier ~= nil and rel ~= nil and tier[rel] ~= nil then
			continue
		end
		local home = if proj ~= nil then homes[proj] else nil
		local path = if home == nil or rel == nil then nil elseif home == "." then rel else `{home}/{rel}`
		if parsed == nil or path == nil or parsed[path] == nil then
			table.insert(missing, tagged)
		end
	end
	return missing
end

local ENGINE_GUARD_SPECS: { string } = {
	"tests/tooling/repo-fence.spec.luau",
	"tests/acceptance/c0077/cache-paths.spec.luau",
	"tests/meta/architecture.spec.luau",
	"tests/meta/scanning-loops.spec.luau",
}

local PREFLIGHT_SPEC_PATHS: { string } = {
	"z-nile:tests/meta/scanning-loops.spec.luau",
	"z-nile:tests/acceptance/c0193/tree.spec.luau",
	"z-nile:tests/acceptance/c0077/cache-paths.spec.luau",
	"z-nile:tests/tooling/repo-fence.spec.luau",
}

local APP_NODE_FILES: { string } = {
	"z-nile/tests/tooling/app-surfaces.node.js",
	"z-nile/tests/tooling/app-live.node.js",
	"z-nile/tests/tooling/app-links.node.js",
	"z-nile/tests/tooling/app-md.node.js",
	"z-nile/tests/acceptance/f0483/setup-ui.node.js",
}

local APP_TOUCH_PATHS: { string } = {
	"z-nile/app",
	"z-nile/tests/tooling/app-page-harness.js",
	"z-nile/tests/tooling/app-surfaces.node.js",
	"z-nile/tests/tooling/app-live.node.js",
	"z-nile/tests/tooling/app-links.node.js",
	"z-nile/tests/tooling/app-md.node.js",
	"z-nile/tests/acceptance/f0483/setup-ui.node.js",
}

local OVERRIDE_KEYS: { string } = {
	"ZN_GO_TEST_CACHE",
	"ZN_LESSONS_HARVEST",
	"ZN_LUAU_SPECS",
	"ZN_MUTANTS",
	"ZN_PRE_CODE_APPROVAL",
}

local REGULAR_MODE: { [string]: boolean } = {
	["100644"] = true,
	["100755"] = true,
}

local CACHE_DIR_PAT = "%." .. "cache/([%w_%-]+)"

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function isHex64(s: string?): boolean
	return type(s) == "string" and #s == 64 and string.match(s, "^[0-9a-f]+$") ~= nil
end

local function isHex40(s: string?): boolean
	return type(s) == "string" and #s == 40 and string.match(s, "^[0-9a-f]+$") ~= nil
end

local function sortedCopy(list: { string }): { string }
	local out = table.clone(list)
	table.sort(out)
	return out
end

local function sortedUnique(list: { string }): { string }
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	for _, v in list do
		if v ~= "" and not seen[v] then
			seen[v] = true
			table.insert(out, v)
		end
	end
	table.sort(out)
	return out
end

local function hasPrefix(path: string, prefix: string): boolean
	return path == prefix or string.sub(path, 1, #prefix + 1) == prefix .. "/"
end

local function touchesAny(files: { string }, prefixes: { string }): boolean
	for _, raw in prefixes do
		local clean = string.gsub(raw, "/+$", "")
		if clean ~= "" then
			for _, f in files do
				if hasPrefix(f, clean) then
					return true
				end
			end
		end
	end
	return false
end

function proofcache.isDisabled(envValue: string?): boolean
	return envValue == "off"
end

function proofcache.proofDir(env: { [string]: string }): string?
	if proofcache.isDisabled(env.ZN_PROOF_CACHE) then
		return nil
	end
	local explicit = env.ZN_PROOF_CACHE_DIR
	if explicit ~= nil and explicit ~= "" then
		local clean = string.gsub(trim(explicit), "/+$", "")
		return if clean ~= "" then clean else nil
	end
	local jail = env.PICKMAN_TEST_JAIL
	if jail ~= nil and jail ~= "" then
		return nil
	end
	local xdg = env.XDG_CACHE_HOME
	if xdg ~= nil and xdg ~= "" then
		local clean = string.gsub(trim(xdg), "/+$", "")
		if clean ~= "" then
			return `{clean}/zn/proofs`
		end
	end
	local home = env.HOME
	if home ~= nil and home ~= "" then
		local clean = string.gsub(trim(home), "/+$", "")
		if clean ~= "" then
			return `{clean}/.cache/zn/proofs`
		end
	end
	return nil
end

local function appendToolPins(parts: { string }, tp: ToolPins)
	table.insert(parts, `os={tp.os}`)
	table.insert(parts, `lune={tp.lune}`)
	table.insert(parts, `stylua={tp.stylua}`)
	table.insert(parts, `selene={tp.selene}`)
	table.insert(parts, `luauLsp={tp.luauLsp}`)
	table.insert(parts, `rojo={tp.rojo}`)
	table.insert(parts, `goVersion={tp.goVersion}`)
	table.insert(parts, `nodeVersion={tp.nodeVersion}`)
	table.insert(parts, `rokitSha={tp.rokitSha}`)
	table.insert(parts, `globalTypesSha={tp.globalTypesSha}`)
end

local function appendGateState(parts: { string }, gs: GateState)
	table.insert(parts, `luauSpecs={gs.luauSpecs}`)
	table.insert(parts, `goTestCache={gs.goTestCache}`)
	table.insert(parts, `mutants={gs.mutants}`)
	table.insert(parts, `lessonsHarvest={gs.lessonsHarvest}`)
	table.insert(parts, `preCodeApproval={gs.preCodeApproval}`)
	local ov = gs.envOverrides or {}
	for _, k in OVERRIDE_KEYS do
		table.insert(parts, `env.{k}={ov[k] or ""}`)
	end
end

local function toolPinsValid(tp: ToolPins?): boolean
	if tp == nil then
		return false
	end
	if
		tp.os == ""
		or tp.lune == ""
		or tp.stylua == ""
		or tp.selene == ""
		or tp.luauLsp == ""
		or tp.rojo == ""
	then
		return false
	end
	if tp.rokitSha ~= "" and not isHex64(tp.rokitSha) then
		return false
	end
	if tp.globalTypesSha ~= "" and not isHex64(tp.globalTypesSha) then
		return false
	end
	return true
end

local function gateStateValid(gs: GateState?): boolean
	if gs == nil then
		return false
	end
	return gs.luauSpecs ~= ""
		and gs.goTestCache ~= ""
		and gs.mutants ~= ""
		and gs.lessonsHarvest ~= ""
		and gs.preCodeApproval ~= ""
end

function proofcache.gateKey(input: GateKeyInput): string?
	if
		#input.pickedProjects == 0
		or not isHex64(input.blastDigest)
		or not isHex64(input.trackerLuauSha)
		or not isHex64(input.luauScopeSha)
		or (input.baseEngineSha ~= "" and not isHex64(input.baseEngineSha))
		or not toolPinsValid(input.toolPins)
		or not gateStateValid(input.gateState)
	then
		return nil
	end
	local picked = sortedUnique(input.pickedProjects)
	if #picked == 0 then
		return nil
	end
	local specs = sortedUnique(input.selectedSpecs)
	local parts: { string } = {
		`zn-proof-v{proofcache.VERSION}`,
		"kind=gate-affected",
		`pickedCount={#picked}`,
	}
	for _, p in picked do
		table.insert(parts, `picked={p}`)
	end
	table.insert(parts, `blastDigest={input.blastDigest}`)
	table.insert(parts, `trackerLuauSha={input.trackerLuauSha}`)
	table.insert(parts, `luauScopeSha={input.luauScopeSha}`)
	table.insert(parts, `baseEngineSha={input.baseEngineSha}`)
	table.insert(parts, `goChecks={if input.goChecks then "1" else "0"}`)
	table.insert(parts, `appPageWanted={if input.appPageWanted then "1" else "0"}`)
	appendToolPins(parts, input.toolPins)
	appendGateState(parts, input.gateState)
	table.insert(parts, `specCount={#specs}`)
	for _, s in specs do
		table.insert(parts, `spec={s}`)
	end
	return serde.hash("sha256", table.concat(parts, "\n"))
end

function proofcache.itemCheckKey(input: ItemCheckKeyInput): string?
	if
		input.itemId == ""
		or (input.itemKind ~= "issue" and input.itemKind ~= "raft")
		or not isHex64(input.blastDigest)
		or not isHex64(input.trackerLuauSha)
		or not isHex64(input.itemBlobsSha)
		or not toolPinsValid(input.toolPins)
		or not gateStateValid(input.gateState)
	then
		return nil
	end
	local members = sortedUnique(input.memberIds)
	local specs = sortedUnique(input.selectedSpecs)
	local parts: { string } = {
		`zn-proof-v{proofcache.VERSION}`,
		"kind=item-check",
		`itemId={input.itemId}`,
		`itemKind={input.itemKind}`,
		`blastDigest={input.blastDigest}`,
		`trackerLuauSha={input.trackerLuauSha}`,
		`itemBlobsSha={input.itemBlobsSha}`,
		`memberCount={#members}`,
	}
	for _, m in members do
		table.insert(parts, `member={m}`)
	end
	appendToolPins(parts, input.toolPins)
	appendGateState(parts, input.gateState)
	table.insert(parts, `specCount={#specs}`)
	for _, s in specs do
		table.insert(parts, `spec={s}`)
	end
	return serde.hash("sha256", table.concat(parts, "\n"))
end

function proofcache.finishKey(input: FinishKeyInput): string?
	if
		input.issueId == ""
		or not isHex40(input.baseSha)
		or not isHex64(input.blastDigest)
		or not isHex64(input.trackerLuauSha)
		or not isHex64(input.itemBlobsSha)
		or not toolPinsValid(input.toolPins)
		or not gateStateValid(input.gateState)
	then
		return nil
	end
	local specs = sortedUnique(input.selectedSpecs)
	local parts: { string } = {
		`zn-proof-v{proofcache.VERSION}`,
		"kind=finish",
		`issueId={input.issueId}`,
		`baseSha={input.baseSha}`,
		`blastDigest={input.blastDigest}`,
		`trackerLuauSha={input.trackerLuauSha}`,
		`itemBlobsSha={input.itemBlobsSha}`,
	}
	appendToolPins(parts, input.toolPins)
	appendGateState(parts, input.gateState)
	table.insert(parts, `specCount={#specs}`)
	for _, s in specs do
		table.insert(parts, `spec={s}`)
	end
	return serde.hash("sha256", table.concat(parts, "\n"))
end

function proofcache.promoteCheckKey(input: PromoteCheckKeyInput): string?
	if
		input.itemId == ""
		or (input.itemKind ~= "issue" and input.itemKind ~= "raft")
		or not isHex64(input.blastDigest)
		or not isHex64(input.trackerLuauSha)
		or not isHex64(input.itemBlobsSha)
		or not toolPinsValid(input.toolPins)
		or not gateStateValid(input.gateState)
	then
		return nil
	end
	local members = sortedUnique(input.memberIds)
	local parts: { string } = {
		`zn-proof-v{proofcache.VERSION}`,
		"kind=promote-check",
		`itemId={input.itemId}`,
		`itemKind={input.itemKind}`,
		`blastDigest={input.blastDigest}`,
		`trackerLuauSha={input.trackerLuauSha}`,
		`itemBlobsSha={input.itemBlobsSha}`,
		`memberCount={#members}`,
	}
	for _, m in members do
		table.insert(parts, `member={m}`)
	end
	appendToolPins(parts, input.toolPins)
	appendGateState(parts, input.gateState)
	return serde.hash("sha256", table.concat(parts, "\n"))
end

function proofcache.validateReceipt(raw: string, expectedKey: string, expectedKind: Kind): Receipt?
	if not isHex64(expectedKey) or #raw == 0 or #raw > proofcache.MAX_RECEIPT_BYTES then
		return nil
	end
	local ok, doc = pcall(serde.decode, "json" :: "json", raw)
	if not ok or type(doc) ~= "table" then
		return nil
	end
	local d = doc :: { [string]: any }
	if
		d.version ~= proofcache.VERSION
		or d.key ~= expectedKey
		or d.kind ~= expectedKind
		or d.ok ~= true
		or not isHex40(d.head)
		or not isHex64(d.blastSha)
	then
		return nil
	end
	local resultsText: string? = nil
	if expectedKind == "finish" then
		if type(d.resultsText) ~= "string" then
			return nil
		end
		local parsed, parseErr = trace.parseResults(d.resultsText)
		if parsed == nil or parseErr ~= nil then
			return nil
		end
		resultsText = d.resultsText
	elseif d.resultsText ~= nil then
		if type(d.resultsText) ~= "string" then
			return nil
		end
		resultsText = d.resultsText
	end
	return {
		version = proofcache.VERSION,
		key = expectedKey,
		kind = expectedKind,
		ok = true,
		head = d.head :: string,
		blastSha = d.blastSha :: string,
		resultsText = resultsText,
	}
end

-- ================================================================================================
-- Edge I/O layer (scrubbed-env Perl lstat / O_RDONLY|O_NOFOLLOW / O_CREAT|O_EXCL|O_NOFOLLOW + rename)
-- ================================================================================================

local function runPerl(script: string, args: { string }, stdin: string?): process.ExecResult
	local argv: { string } = { "-u", "PERL5OPT", "-u", "PERL5LIB", "-u", "PERLLIB", "perl", "-e", script }
	for _, a in args do
		table.insert(argv, a)
	end
	local opts = if stdin ~= nil then { stdio = { stdin = stdin } } else nil
	return process.exec("/usr/bin/env", argv, opts)
end

local DIR_SAFE_PL = table.concat({
	"use strict; use warnings;",
	"my ($dir, $stop) = @ARGV;",
	'exit 1 unless defined $dir && $dir ne "";',
	"$dir =~ s{/+$}{};",
	'if (defined $stop && $stop ne "") {',
	"  $stop =~ s{/+$}{};",
	'  exit 1 unless $dir eq $stop || index($dir, "$stop/") == 0;',
	"  my @st0 = lstat($stop); exit 1 unless @st0 && !-l _ && -d _;",
	'  my $rel = $dir eq $stop ? "" : substr($dir, length($stop) + 1);',
	"  my $cur = $stop;",
	"  for my $seg (split m{/}, $rel) {",
	'    next if $seg eq "";',
	'    $cur .= "/$seg";',
	"    my @st = lstat($cur); exit 1 unless @st && !-l _ && -d _;",
	"  }",
	"  exit 0;",
	"}",
	"my @check = ($dir);",
	"my $p1 = $dir; $p1 =~ s{/[^/]+$}{};",
	'if ($p1 ne "" && $p1 ne "/tmp" && $p1 ne "/var") {',
	"  unshift @check, $p1;",
	"  my $p2 = $p1; $p2 =~ s{/[^/]+$}{};",
	'  if ($p2 ne "" && $p2 ne "/tmp" && $p2 ne "/var") { unshift @check, $p2; }',
	"}",
	"for my $d (@check) { my @st = lstat($d); exit 1 unless @st && !-l _ && -d _; }",
	"exit 0;",
}, "\n")

function proofcache.dirSafe(dir: string, stopAt: string?): boolean
	if dir == "" then
		return false
	end
	local ok, r = pcall(runPerl, DIR_SAFE_PL, { dir, stopAt or "" })
	return ok and r.ok
end

local READ_RECEIPT_PL = table.concat({
	"use strict; use warnings; use Fcntl qw(O_RDONLY O_NOFOLLOW O_NONBLOCK);",
	"binmode(STDOUT);",
	"my ($dir, $key, $max) = @ARGV;",
	'exit 1 unless defined $dir && $dir ne "" && defined $key && $key =~ /^[0-9a-f]{64}$/ && defined $max && $max =~ /^\\d+$/;',
	"$dir =~ s{/+$}{};",
	"my @check = ($dir);",
	"my $p1 = $dir; $p1 =~ s{/[^/]+$}{};",
	'if ($p1 ne "" && $p1 ne "/tmp" && $p1 ne "/var") {',
	"  unshift @check, $p1;",
	"  my $p2 = $p1; $p2 =~ s{/[^/]+$}{};",
	'  if ($p2 ne "" && $p2 ne "/tmp" && $p2 ne "/var") { unshift @check, $p2; }',
	"}",
	"for my $d (@check) { my @st = lstat($d); exit 1 unless @st && !-l _ && -d _; }",
	'my $path = "$dir/$key.json";',
	"my $fh;",
	"sysopen($fh, $path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK) or exit 1;",
	"binmode($fh);",
	"my @st = stat($fh);",
	"if (!@st || !-f $fh || $st[7] <= 0 || $st[7] > $max) { close($fh); exit 1; }",
	'my $buf = ""; my $chunk = "";',
	"for (1..32) {",
	"  my $n = sysread($fh, $chunk, 65536);",
	"  if (!defined $n) { close($fh); exit 1; }",
	"  last if $n == 0;",
	"  $buf .= $chunk;",
	"  if (length($buf) > $max) { close($fh); exit 1; }",
	"}",
	"close($fh);",
	"exit 1 if length($buf) == 0 || length($buf) > $max;",
	"print $buf;",
	"exit 0;",
}, "\n")

function proofcache.readReceipt(dir: string, key: string, kind: Kind): Receipt?
	if dir == "" or not isHex64(key) then
		return nil
	end
	local ok, r = pcall(runPerl, READ_RECEIPT_PL, { dir, key, tostring(proofcache.MAX_RECEIPT_BYTES) })
	if not ok or not r.ok then
		return nil
	end
	return proofcache.validateReceipt(r.stdout, key, kind)
end

local WRITE_RECEIPT_PL = table.concat({
	"use strict; use warnings; use Fcntl qw(O_WRONLY O_CREAT O_EXCL O_NOFOLLOW);",
	"binmode(STDIN);",
	"my ($dir, $key, $max) = @ARGV;",
	'exit 1 unless defined $dir && $dir ne "" && defined $key && $key =~ /^[0-9a-f]{64}$/ && defined $max && $max =~ /^\\d+$/;',
	"$dir =~ s{/+$}{};",
	"my $p1 = $dir; $p1 =~ s{/[^/]+$}{};",
	"my $p2 = $p1;  $p2 =~ s{/[^/]+$}{};",
	"my $p3 = $p2;  $p3 =~ s{/[^/]+$}{};",
	'if ($p3 ne "" && $p3 ne "/tmp" && $p3 ne "/var") { my @s0 = lstat($p3); if (@s0) { exit 1 if -l _ || !-d _; } else { mkdir($p3, 0700); } }',
	"for my $d ($p2, $p1, $dir) {",
	'  next if $d eq "" || $d eq "/tmp" || $d eq "/var";',
	"  my @st = lstat($d);",
	"  if (@st) { exit 1 if -l _ || !-d _; }",
	"  else {",
	"    mkdir($d, 0700) or do { my @s2 = lstat($d); exit 1 unless @s2 && !-l _ && -d _; };",
	"    my @s3 = lstat($d); exit 1 unless @s3 && !-l _ && -d _;",
	"  }",
	"}",
	'local $/; my $buf = <STDIN>; $buf = "" unless defined $buf;',
	"exit 1 if length($buf) == 0 || length($buf) > $max;",
	'my $tmp = "$dir/.$key.$$." . int(rand(1000000000)) . ".tmp";',
	"my $fh;",
	"sysopen($fh, $tmp, O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW, 0600) or exit 1;",
	"binmode($fh);",
	"my $off = 0;",
	"for (1..20000) {",
	"  last if $off >= length($buf);",
	"  my $w = syswrite($fh, $buf, length($buf) - $off, $off);",
	"  if (!defined $w || $w <= 0) { close($fh); unlink($tmp); exit 1; }",
	"  $off += $w;",
	"}",
	"if ($off < length($buf) || !close($fh)) { unlink($tmp); exit 1; }",
	'if (!rename($tmp, "$dir/$key.json")) { unlink($tmp); exit 1; }',
	"exit 0;",
}, "\n")

function proofcache.writeReceipt(dir: string, receipt: Receipt): boolean
	if
		dir == ""
		or receipt.version ~= proofcache.VERSION
		or not isHex64(receipt.key)
		or receipt.ok ~= true
		or not isHex40(receipt.head)
		or not isHex64(receipt.blastSha)
	then
		return false
	end
	local body: { [string]: any } = {
		version = receipt.version,
		key = receipt.key,
		kind = receipt.kind,
		ok = true,
		head = receipt.head,
		blastSha = receipt.blastSha,
	}
	if receipt.kind == "finish" then
		if type(receipt.resultsText) ~= "string" then
			return false
		end
		local parsed, parseErr = trace.parseResults(receipt.resultsText)
		if parsed == nil or parseErr ~= nil then
			return false
		end
		body.resultsText = receipt.resultsText
	elseif receipt.resultsText ~= nil then
		body.resultsText = receipt.resultsText
	end
	local payload = serde.encode("json" :: "json", body)
	if #payload == 0 or #payload > proofcache.MAX_RECEIPT_BYTES then
		return false
	end
	local ok, r = pcall(
		runPerl,
		WRITE_RECEIPT_PL,
		{ dir, receipt.key, tostring(proofcache.MAX_RECEIPT_BYTES) },
		payload
	)
	return ok and r.ok
end

local READ_REGULAR_PL = table.concat({
	"use strict; use warnings; use Fcntl qw(O_RDONLY O_NOFOLLOW O_NONBLOCK);",
	"binmode(STDOUT);",
	"my ($path, $max) = @ARGV;",
	'exit 2 unless defined $path && $path ne "" && defined $max && $max =~ /^\\d+$/;',
	"my @ls = lstat($path);",
	"exit 3 unless @ls;",
	"exit 4 if -l _ || !-f _;",
	"my $fh; sysopen($fh, $path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK) or exit 4;",
	"binmode($fh);",
	"my @st = stat($fh); if (!@st || !-f $fh || $st[7] < 0 || $st[7] > $max) { close($fh); exit 4; }",
	"local $/; my $buf = <$fh>; close($fh);",
	'$buf = "" unless defined $buf;',
	"print $buf;",
	"exit 0;",
}, "\n")

-- Returns ("ok", contents) | ("missing", "") | ("bad", "")
local function readRegularFileSafe(absPath: string, maxBytes: number): (string, string)
	local ok, r = pcall(runPerl, READ_REGULAR_PL, { absPath, tostring(maxBytes) })
	if not ok then
		return "bad", ""
	end
	if r.code == 0 then
		return "ok", r.stdout
	elseif r.code == 3 then
		return "missing", ""
	end
	return "bad", ""
end

local function readGlobalTypesSha(root: string, defsPath: string?): string?
	local resolvedDefs = defsPath or ".cache/globalTypes.d.luau"
	local absDefs = if string.sub(resolvedDefs, 1, 1) == "/" then resolvedDefs else `{root}/{resolvedDefs}`
	local state, content = readRegularFileSafe(absDefs, 4194304)
	if state == "ok" then
		if #content == 0 then
			return nil
		end
		return serde.hash("sha256", content)
	elseif state == "bad" then
		return nil
	end
	-- Linked worktree fallback to main checkout's downloaded globalTypes.d.luau
	if defsPath == nil or defsPath == ".cache/globalTypes.d.luau" then
		local commonRes = process.exec(
			"git",
			{ "rev-parse", "--path-format=absolute", "--git-common-dir" },
			{ cwd = root }
		)
		if commonRes.ok then
			local common = trim(commonRes.stdout)
			local mainRoot = string.gsub(common, "/%.git$", "")
			if mainRoot ~= "" and mainRoot ~= root then
				local fallback = `{mainRoot}/.cache/globalTypes.d.luau`
				local fbState, fbContent = readRegularFileSafe(fallback, 4194304)
				if fbState == "ok" and #fbContent > 0 then
					return serde.hash("sha256", fbContent)
				end
			end
		end
	end
	return nil
end

function proofcache.isCleanTree(root: string): boolean
	local r = process.exec("git", { "status", "--porcelain=v1", "--untracked-files=all" }, { cwd = root })
	return r.ok and r.stdout == ""
end

function proofcache.isCleanExcept(root: string, allowedRelPaths: { string }): boolean
	local r = process.exec(
		"git",
		{ "status", "--porcelain=v1", "-z", "--untracked-files=all" },
		{ cwd = root }
	)
	if not r.ok then
		return false
	end
	if r.stdout == "" then
		return true
	end
	local allowed: { [string]: boolean } = {}
	for _, p in allowedRelPaths do
		allowed[p] = true
	end
	local parts = string.split(r.stdout, "\0")
	local skipNext = false
	for i = 1, #parts do
		if skipNext then
			skipNext = false
			continue
		end
		local rec = parts[i]
		if rec == "" then
			continue
		end
		if #rec < 4 or string.sub(rec, 3, 3) ~= " " then
			return false
		end
		local xy = string.sub(rec, 1, 2)
		local x = string.sub(xy, 1, 1)
		local y = string.sub(xy, 2, 2)
		if x == "U" or y == "U" or xy == "AA" or xy == "DD" then
			return false
		end
		local path = string.sub(rec, 4)
		if not allowed[path] then
			return false
		end
		if x == "R" or x == "C" or y == "R" or y == "C" then
			local orig = parts[i + 1]
			if orig == nil or orig == "" or not allowed[orig] then
				return false
			end
			skipNext = true
		end
	end
	return true
end

-- ================================================================================================
-- Input derivation helpers
-- ================================================================================================

local function gitAt(root: string): treehash.Git
	return function(args: { string }): (boolean, string)
		local r = process.exec("git", args, { cwd = root })
		return r.ok, r.stdout
	end
end

local function parseLsTree(raw: string): { staticcache.TreeEntry }?
	if raw == "" then
		return {}
	end
	local parts = string.split(raw, "\0")
	local out: { staticcache.TreeEntry } = {}
	for i = 1, #parts do
		local rec = parts[i]
		if rec == "" then
			continue
		end
		local mode, kind, sha, name = string.match(rec, "^(%d+) (%S+) (%x+)\t(.+)$")
		if mode == nil or kind == nil or sha == nil or name == nil then
			return nil
		end
		table.insert(out, { mode = mode, kind = kind, sha = sha, name = name })
	end
	return out
end

local function computeTrackerLuauSha(root: string, rev: string, trackerRoots: { string }): string?
	local roots = sortedUnique(trackerRoots)
	if #roots == 0 then
		return serde.hash("sha256", "zn-tracker-luau-v1\n")
	end
	local args = { "ls-tree", "-r", "-z", rev, "--" }
	for _, r in roots do
		table.insert(args, r)
	end
	local res = process.exec("git", args, { cwd = root })
	if not res.ok then
		return nil
	end
	local entries = parseLsTree(res.stdout)
	if entries == nil then
		return nil
	end
	local lines: { string } = {}
	for _, e in entries :: { staticcache.TreeEntry } do
		if string.sub(e.name, -5) == ".luau" then
			if not REGULAR_MODE[e.mode] or e.kind ~= "blob" then
				return nil
			end
			table.insert(lines, `{e.name}\0{e.mode}\0{e.sha}`)
		end
	end
	table.sort(lines)
	return serde.hash("sha256", "zn-tracker-luau-v1\n" .. table.concat(lines, "\n"))
end

local function computeItemBlobsSha(root: string, rev: string, dirs: { string }): string?
	local uniqDirs = sortedUnique(dirs)
	local args = { "ls-tree", "-r", "-z", rev, "--" }
	for _, d in uniqDirs do
		table.insert(args, `{d}/check.sh`)
		table.insert(args, `{d}/acceptance`)
	end
	if #uniqDirs == 0 then
		return serde.hash("sha256", "zn-item-blobs-v1\n")
	end
	local res = process.exec("git", args, { cwd = root })
	if not res.ok then
		return nil
	end
	local entries = parseLsTree(res.stdout)
	if entries == nil then
		return nil
	end
	local lines: { string } = {}
	for _, e in entries :: { staticcache.TreeEntry } do
		if string.sub(e.name, -21) == "/acceptance/watch.txt" then
			continue
		end
		if not REGULAR_MODE[e.mode] or e.kind ~= "blob" then
			return nil
		end
		table.insert(lines, `{e.name}\0{e.mode}\0{e.sha}`)
	end
	table.sort(lines)
	return serde.hash("sha256", "zn-item-blobs-v1\n" .. table.concat(lines, "\n"))
end

local function luauDirsFor(root: string, reg: projects.Registry, picked: { string }): { string }
	local pickedSet: { [string]: boolean } = {}
	for _, p in picked do
		pickedSet[p] = true
	end
	local out: { string } = {}
	local seen: { [string]: boolean } = {}
	local function addDir(d: string)
		if d ~= "" and not seen[d] and fs.isDir(`{root}/{d}`) then
			seen[d] = true
			table.insert(out, d)
		end
	end
	for _, proj in reg.projects do
		if not pickedSet[proj.name] then
			continue
		end
		local pfx = if proj.home == "." then "" else proj.home .. "/"
		if proj.home == "." or fs.isDir(`{root}/{pfx}src`) then
			addDir(`{pfx}src`)
			addDir(`{pfx}tests`)
			addDir(`{pfx}scripts`)
		else
			addDir(proj.home)
		end
		if proj.name == "z-nile" then
			addDir("scripts")
		end
		addDir(proj.root)
	end
	return out
end

local function resolveMergeBase(root: string, rev: string, baseRef: string?): string?
	local ref = baseRef
	if ref == nil or ref == "" then
		local hasOrigin =
			process.exec("git", { "rev-parse", "--verify", "-q", "origin/main" }, { cwd = root }).ok
		ref = if hasOrigin then "origin/main" else "main"
	end
	local mb = process.exec("git", { "merge-base", rev, ref :: string }, { cwd = root })
	if not mb.ok then
		return nil
	end
	local sha = trim(mb.stdout)
	return if sha ~= "" then sha else nil
end

local function computeLuauScopeSha(
	root: string,
	rev: string,
	changedFiles: { string },
	picked: { string },
	reg: projects.Registry,
	baseRef: string?
): string?
	local mb = resolveMergeBase(root, rev, baseRef)
	if mb == nil then
		return nil
	end
	local luauDirs = luauDirsFor(root, reg, picked)
	local filteredChanged: { string } = {}
	local candidates: { string } = {}
	local candSeen: { [string]: boolean } = {}
	for _, f in changedFiles do
		local baseName = string.match(f, "([^/]+)$") or f
		if baseName == "stylua.toml" or baseName == "selene.toml" then
			table.insert(filteredChanged, f)
		elseif string.sub(f, -5) == ".luau" then
			table.insert(filteredChanged, f)
			if not candSeen[f] then
				candSeen[f] = true
				table.insert(candidates, f)
			end
		end
	end
	local existing: { [string]: boolean } = {}
	local symlinks: { [string]: boolean } = {}
	local baseBlobs: { [string]: string } = {}
	local workBlobs: { [string]: string } = {}
	if #candidates > 0 and #candidates <= staticcache.MAX_INCREMENTAL_FILES then
		local revArgs = { "ls-tree", "-z", rev, "--" }
		local baseArgs = { "ls-tree", "-z", mb :: string, "--" }
		for _, c in candidates do
			table.insert(revArgs, c)
			table.insert(baseArgs, c)
		end
		local revRes = process.exec("git", revArgs, { cwd = root })
		local baseRes = process.exec("git", baseArgs, { cwd = root })
		if not revRes.ok or not baseRes.ok then
			return nil
		end
		local revEntries = parseLsTree(revRes.stdout)
		local baseEntries = parseLsTree(baseRes.stdout)
		if revEntries == nil or baseEntries == nil then
			return nil
		end
		for _, e in revEntries :: { staticcache.TreeEntry } do
			existing[e.name] = true
			if e.mode == "120000" then
				symlinks[e.name] = true
			else
				workBlobs[e.name] = e.sha
			end
		end
		for _, e in baseEntries :: { staticcache.TreeEntry } do
			baseBlobs[e.name] = e.sha
		end
	elseif #candidates > staticcache.MAX_INCREMENTAL_FILES then
		for _, c in candidates do
			existing[c] = true
		end
	end
	local plan = staticcache.planLuau({
		mode = "affected",
		gitOk = true,
		changedFiles = filteredChanged,
		luauDirs = luauDirs,
		existingFiles = existing,
		baseBlobs = baseBlobs,
		workBlobs = workBlobs,
		symlinkFiles = symlinks,
	})
	local lines: { string } = {
		"zn-luau-scope-v1",
		`stylua.full={if plan.stylua.full then "1" else "0"}`,
	}
	for _, tgt in sortedCopy(plan.stylua.targets) do
		table.insert(lines, `stylua.t={tgt}`)
	end
	table.insert(lines, `selene.full={if plan.selene.full then "1" else "0"}`)
	for _, tgt in sortedCopy(plan.selene.targets) do
		table.insert(lines, `selene.t={tgt}`)
	end
	return serde.hash("sha256", table.concat(lines, "\n"))
end

local function computeBaseEngineSha(root: string, rev: string, picked: { string }, baseRef: string?): string?
	if table.find(picked, "z-nile") == nil then
		return ""
	end
	local mb = resolveMergeBase(root, rev, baseRef)
	if mb == nil then
		return nil
	end
	local res = process.exec(
		"git",
		{ "ls-tree", "-r", "-z", mb :: string, "--", "z-nile/engine" },
		{ cwd = root }
	)
	if not res.ok then
		return nil
	end
	local entries = parseLsTree(res.stdout)
	if entries == nil then
		return nil
	end
	local paths: { string } = {}
	for _, e in entries :: { staticcache.TreeEntry } do
		if string.sub(e.name, -5) == ".luau" then
			table.insert(paths, e.name)
		end
	end
	table.sort(paths)
	return serde.hash("sha256", "zn-base-engine-v1\n" .. table.concat(paths, "\n"))
end

local function probeToolVersion(root: string, cmd: string, args: { string }): string?
	local ok, r = pcall(process.exec, cmd, args, { cwd = root })
	if not ok or not r.ok then
		return nil
	end
	local v = trim(r.stdout)
	return if v ~= "" then v else nil
end

local function readRokitSha(root: string, rev: string): string?
	local existsRes = process.exec("git", { "cat-file", "-e", `{rev}:rokit.toml` }, { cwd = root })
	if not existsRes.ok then
		return ""
	end
	local showRes = process.exec("git", { "show", `{rev}:rokit.toml` }, { cwd = root })
	if not showRes.ok then
		return nil
	end
	return serde.hash("sha256", showRes.stdout)
end

local function hasRobloxSrc(root: string, reg: projects.Registry, picked: { string }): boolean
	local pickedSet: { [string]: boolean } = {}
	for _, p in picked do
		pickedSet[p] = true
	end
	for _, proj in reg.projects do
		if not pickedSet[proj.name] then
			continue
		end
		local pfx = if proj.home == "." then "" else proj.home .. "/"
		if fs.isDir(`{root}/{pfx}src`) and (proj.home ~= "." or fs.isFile(`{root}/default.project.json`)) then
			return true
		end
	end
	return false
end

local function readToolPins(
	root: string,
	rev: string,
	needRobloxDefs: boolean,
	needGo: boolean,
	needNode: boolean,
	defsPath: string?
): ToolPins?
	local normOs = if process.os == "macos" then "darwin" else process.os
	local luneVer = probeToolVersion(root, "lune", { "--version" })
	local styluaVer = probeToolVersion(root, "stylua", { "--version" })
	local seleneVer = probeToolVersion(root, "selene", { "--version" })
	local lspVer = probeToolVersion(root, "luau-lsp", { "--version" })
	local rojoVer = probeToolVersion(root, "rojo", { "--version" })
	if not (luneVer and styluaVer and seleneVer and lspVer and rojoVer) then
		return nil
	end
	local goVer = ""
	if needGo then
		local g = probeToolVersion(root, "go", { "version" })
		if g == nil then
			return nil
		end
		goVer = g
	end
	local nodeVer = ""
	if needNode then
		local n = probeToolVersion(root, "node", { "--version" })
		if n == nil then
			return nil
		end
		nodeVer = n
	end
	local rokitSha = readRokitSha(root, rev)
	if rokitSha == nil then
		return nil
	end
	local defsSha = ""
	if needRobloxDefs then
		local d = readGlobalTypesSha(root, defsPath)
		if d == nil then
			return nil
		end
		defsSha = d
	end
	return {
		os = normOs,
		lune = luneVer,
		stylua = styluaVer,
		selene = seleneVer,
		luauLsp = lspVer,
		rojo = rojoVer,
		goVersion = goVer,
		nodeVersion = nodeVer,
		rokitSha = rokitSha,
		globalTypesSha = defsSha,
	}
end

local function readGateState(root: string, env: { [string]: string }): GateState?
	local gate, err = settings.readOrigin(root)
	if err ~= nil then
		return nil
	end
	local envOverrides: { [string]: string } = {
		ZN_LUAU_SPECS = env.ZN_LUAU_SPECS or "",
		ZN_GO_TEST_CACHE = env.ZN_GO_TEST_CACHE or "",
		ZN_MUTANTS = env.ZN_MUTANTS or "",
		ZN_LESSONS_HARVEST = env.ZN_LESSONS_HARVEST or "",
		ZN_PRE_CODE_APPROVAL = env.ZN_PRE_CODE_APPROVAL or "",
	}
	return {
		luauSpecs = gate.luau_specs :: string,
		goTestCache = gate.go_test_cache :: string,
		mutants = gate.mutants :: string,
		lessonsHarvest = gate.lessons_harvest :: string,
		preCodeApproval = gate.pre_code_approval :: string,
		envOverrides = envOverrides,
	}
end

local function selectSpecsFor(
	root: string,
	reg: projects.Registry,
	changedFiles: { string },
	projectList: { projects.Project },
	ownAcceptance: boolean,
	includeEngineGuards: boolean
): { string }?
	local built, _ = context.build(reg)
	if built == nil then
		return nil
	end
	local ctx = built :: sel.Context
	ctx.current = context.currentSpecs(root, reg, changedFiles)
	if ownAcceptance then
		ctx.own = ctx.current
	end
	local engineTouched = includeEngineGuards and touchesAny(changedFiles, { "z-nile/engine" })
	local out: { string } = {}
	local seen: { [string]: boolean } = {}
	local function addSpec(projName: string, homeRelSpec: string)
		local tagged = `{projName}:{homeRelSpec}`
		if not seen[tagged] then
			seen[tagged] = true
			table.insert(out, tagged)
		end
	end
	for _, p in projectList do
		local homePrefix = if p.home == "." then "" else p.home .. "/"
		if not fs.isDir(`{root}/{homePrefix}tests`) then
			continue
		end
		local res = sel.affected(ctx, changedFiles, p.name)
		if res == "ALL" then
			return nil
		end
		for _, s in res :: { string } do
			if fs.isFile(`{root}/{homePrefix}{s}`) then
				addSpec(p.name, s)
			end
		end
		if p.name == "z-nile" and engineTouched then
			for _, g in ENGINE_GUARD_SPECS do
				if fs.isFile(`{root}/z-nile/{g}`) then
					addSpec("z-nile", g)
				end
			end
		end
	end
	table.sort(out)
	return out
end

local function computeBlastDigestForProjects(
	root: string,
	rev: string,
	reg: projects.Registry,
	projNames: { string },
	changedFiles: { string }?
): (string?, { string })
	local uniq = sortedUnique(projNames)
	local forceAll = false
	if changedFiles ~= nil and treehash.touchesUnowned(changedFiles, reg) then
		forceAll = true
	end
	for _, n in uniq do
		local p = projects.named(reg, n)
		if n == "z-nile" or p == nil or p.home == "." then
			forceAll = true
			break
		end
	end
	local rawDigest: string?
	if forceAll then
		rawDigest = treehash.blastRadius(rev, "z-nile", reg, "ALL", gitAt(root))
	elseif #uniq > 0 then
		local extra: { string } = {}
		for i = 2, #uniq do
			table.insert(extra, uniq[i])
		end
		rawDigest = treehash.blastRadius(rev, uniq[1], reg, extra, gitAt(root))
	else
		return nil, {}
	end
	if rawDigest == nil then
		return nil, {}
	end
	local trackerRoots: { string } = {}
	if forceAll then
		trackerRoots = projects.roots(reg)
	else
		for _, n in uniq do
			local p = projects.named(reg, n)
			if p then
				table.insert(trackerRoots, p.root)
			end
		end
		local zn = projects.named(reg, "z-nile")
		if zn then
			table.insert(trackerRoots, zn.root)
		end
	end
	return serde.hash("sha256", rawDigest :: string), sortedUnique(trackerRoots)
end

local function appPageWantedAt(root: string, picked: { string }, changedFiles: { string }): boolean
	if table.find(picked, "z-nile") == nil then
		return false
	end
	if not fs.isFile(`{root}/z-nile/app/index.html`) then
		return false
	end
	local hasAnyNode = false
	for _, f in APP_NODE_FILES do
		if fs.isFile(`{root}/{f}`) then
			hasAnyNode = true
			break
		end
	end
	if not hasAnyNode then
		return false
	end
	return touchesAny(changedFiles, APP_TOUCH_PATHS)
end

function proofcache.computeGateInputAtRev(
	root: string,
	rev: string,
	changedFiles: { string },
	picked: { string },
	baseRef: string?,
	defsPath: string?,
	env: { [string]: string },
	opts: GateInputOpts?
): (GateKeyInput?, string?)
	local okReg, reg = pcall(projects.load, root)
	if not okReg or reg == nil then
		return nil, "could not load projects.toml"
	end
	local registry = reg :: projects.Registry
	local pickedUniq = sortedUnique(picked)
	if #pickedUniq == 0 then
		return nil, "no picked projects"
	end
	local selectedSpecs = selectSpecsFor(root, registry, changedFiles, registry.projects, false, true)
	if selectedSpecs == nil then
		return nil, "could not select affected specs"
	end
	local blastProjects = table.clone(pickedUniq)
	for _, tagged in selectedSpecs :: { string } do
		local owner = string.match(tagged, "^([^:]+):")
		if owner then
			table.insert(blastProjects, owner)
		end
	end
	local blastDigest, trackerRoots =
		computeBlastDigestForProjects(root, rev, registry, blastProjects, changedFiles)
	if blastDigest == nil then
		return nil, "could not compute blast-radius digest"
	end
	local trackerLuauSha = computeTrackerLuauSha(root, rev, trackerRoots)
	if trackerLuauSha == nil then
		return nil, "could not compute tracker .luau digest"
	end
	local luauScopeSha = computeLuauScopeSha(root, rev, changedFiles, pickedUniq, registry, baseRef)
	if luauScopeSha == nil then
		return nil, "could not compute luau scope digest"
	end
	local baseEngineSha = computeBaseEngineSha(root, rev, pickedUniq, baseRef)
	if baseEngineSha == nil then
		return nil, "could not compute base engine digest"
	end
	local goChecks = if opts ~= nil and opts.goChecks ~= nil
		then opts.goChecks :: boolean
		else (table.find(pickedUniq, "z-nile") ~= nil and fs.isDir(`{root}/z-nile/go`) and touchesAny(
			changedFiles,
			{ "z-nile/go" }
		))
	local appWanted = if opts ~= nil and opts.appPageWanted ~= nil
		then opts.appPageWanted :: boolean
		else appPageWantedAt(root, pickedUniq, changedFiles)
	local needRoblox = hasRobloxSrc(root, registry, pickedUniq)
	local toolPins = readToolPins(root, rev, needRoblox, goChecks, appWanted, defsPath)
	if toolPins == nil then
		return nil, "could not read tool version pins or globalTypes"
	end
	local gateState = readGateState(root, env)
	if gateState == nil then
		return nil, "could not read origin/main settings.toml"
	end
	return {
		pickedProjects = pickedUniq,
		blastDigest = blastDigest :: string,
		trackerLuauSha = trackerLuauSha :: string,
		luauScopeSha = luauScopeSha :: string,
		baseEngineSha = baseEngineSha :: string,
		toolPins = toolPins :: ToolPins,
		gateState = gateState :: GateState,
		selectedSpecs = selectedSpecs :: { string },
		goChecks = goChecks,
		appPageWanted = appWanted,
	},
		nil
end

function proofcache.computeGateInput(
	root: string,
	picked: { string },
	baseRef: string?,
	defsPath: string?,
	env: { [string]: string },
	opts: GateInputOpts?
): (GateKeyInput?, string?)
	local headRes = process.exec("git", { "rev-parse", "--verify", "-q", "HEAD" }, { cwd = root })
	if not headRes.ok then
		return nil, "no HEAD commit"
	end
	local files = changed.files(baseRef, root)
	return proofcache.computeGateInputAtRev(root, "HEAD", files, picked, baseRef, defsPath, env, opts)
end

function proofcache.computeItemInput(
	root: string,
	itemId: string,
	itemKind: string,
	itemDir: string,
	memberDirs: { string }?,
	memberIds: { string }?,
	env: { [string]: string }
): (ItemCheckKeyInput?, string?)
	local okReg, reg = pcall(projects.load, root)
	if not okReg or reg == nil then
		return nil, "could not load projects.toml"
	end
	local registry = reg :: projects.Registry
	local itemRoot = projects.rootOf(itemDir, projects.roots(registry))
	local proj = if itemRoot then projects.projectOf(registry, itemRoot) else nil
	if proj == nil then
		return nil, `unknown project for {itemDir}`
	end
	local p = proj :: projects.Project
	local changedFiles = changed.files(nil, root)
	local selectedSpecs = selectSpecsFor(root, registry, changedFiles, { p }, false, p.name == "z-nile")
	if selectedSpecs == nil then
		return nil, "could not select item specs"
	end
	local blastDigest, trackerRoots = computeBlastDigestForProjects(root, "HEAD", registry, { p.name }, nil)
	if blastDigest == nil then
		return nil, "could not compute item blast digest"
	end
	local trackerLuauSha = computeTrackerLuauSha(root, "HEAD", trackerRoots)
	if trackerLuauSha == nil then
		return nil, "could not compute tracker .luau digest"
	end
	local blobDirs = { itemDir }
	if memberDirs then
		for _, d in memberDirs do
			table.insert(blobDirs, d)
		end
	end
	local itemBlobsSha = computeItemBlobsSha(root, "HEAD", blobDirs)
	if itemBlobsSha == nil then
		return nil, "could not compute item blobs digest"
	end
	local needRoblox = hasRobloxSrc(root, registry, { p.name })
	local needGo = p.name == "z-nile"
		and fs.isDir(`{root}/z-nile/go`)
		and touchesAny(changedFiles, { "z-nile/go" })
	local toolPins = readToolPins(root, "HEAD", needRoblox, needGo, false, nil)
	if toolPins == nil then
		return nil, "could not read tool pins"
	end
	local gateState = readGateState(root, env)
	if gateState == nil then
		return nil, "could not read origin/main settings.toml"
	end
	return {
		itemId = itemId,
		itemKind = itemKind,
		blastDigest = blastDigest :: string,
		trackerLuauSha = trackerLuauSha :: string,
		itemBlobsSha = itemBlobsSha :: string,
		memberIds = sortedUnique(memberIds or {}),
		toolPins = toolPins :: ToolPins,
		gateState = gateState :: GateState,
		selectedSpecs = selectedSpecs :: { string },
	},
		nil
end

function proofcache.computeFinishInput(
	root: string,
	issueId: string,
	issueDir: string,
	baseSha: string,
	env: { [string]: string }
): (FinishKeyInput?, string?)
	if not isHex40(baseSha) then
		return nil, "invalid baseSha"
	end
	local okReg, reg = pcall(projects.load, root)
	if not okReg or reg == nil then
		return nil, "could not load projects.toml"
	end
	local registry = reg :: projects.Registry
	local diffRes = process.exec("git", { "diff", "--name-only", `{baseSha}..HEAD` }, { cwd = root })
	if not diffRes.ok then
		return nil, "could not diff baseSha..HEAD"
	end
	local changedFiles: { string } = {}
	for line in string.gmatch(diffRes.stdout, "[^\n]+") do
		table.insert(changedFiles, line)
	end
	local selectedSpecs = selectSpecsFor(root, registry, changedFiles, registry.projects, true, false)
	if selectedSpecs == nil then
		return nil, "could not select finish specs"
	end
	local specsWithGuards = table.clone(selectedSpecs :: { string })
	for _, g in PREFLIGHT_SPEC_PATHS do
		table.insert(specsWithGuards, g)
	end
	specsWithGuards = sortedUnique(specsWithGuards)

	local itemRoot = projects.rootOf(issueDir, projects.roots(registry))
	local itemProj = if itemRoot then projects.projectOf(registry, itemRoot) else nil
	local rules = sel.rules(registry)
	local staticProjs = sel.staticProjects(rules, changedFiles)
	local blastProjects: { string } = {}
	if staticProjs == "ALL" then
		table.insert(blastProjects, "z-nile")
	else
		for _, n in staticProjs :: { string } do
			table.insert(blastProjects, n)
		end
	end
	if itemProj then
		table.insert(blastProjects, itemProj.name)
	end
	for _, tagged in selectedSpecs :: { string } do
		local owner = string.match(tagged, "^([^:]+):")
		if owner then
			table.insert(blastProjects, owner)
		end
	end
	local blastDigest, trackerRoots =
		computeBlastDigestForProjects(root, "HEAD", registry, blastProjects, changedFiles)
	if blastDigest == nil then
		return nil, "could not compute finish blast digest"
	end
	local trackerLuauSha = computeTrackerLuauSha(root, "HEAD", trackerRoots)
	if trackerLuauSha == nil then
		return nil, "could not compute tracker .luau digest"
	end
	local itemBlobsSha = computeItemBlobsSha(root, "HEAD", { issueDir })
	if itemBlobsSha == nil then
		return nil, "could not compute issue blobs digest"
	end
	local pickedForTools = sortedUnique(blastProjects)
	local needRoblox = hasRobloxSrc(root, registry, pickedForTools)
	local needGo = table.find(pickedForTools, "z-nile") ~= nil
		and fs.isDir(`{root}/z-nile/go`)
		and touchesAny(changedFiles, { "z-nile/go" })
	local toolPins = readToolPins(root, "HEAD", needRoblox, needGo, false, nil)
	if toolPins == nil then
		return nil, "could not read tool pins"
	end
	local gateState = readGateState(root, env)
	if gateState == nil then
		return nil, "could not read origin/main settings.toml"
	end
	return {
		issueId = issueId,
		baseSha = baseSha,
		blastDigest = blastDigest :: string,
		trackerLuauSha = trackerLuauSha :: string,
		itemBlobsSha = itemBlobsSha :: string,
		toolPins = toolPins :: ToolPins,
		gateState = gateState :: GateState,
		selectedSpecs = specsWithGuards,
	},
		nil
end

function proofcache.computePromoteInput(
	root: string,
	itemId: string,
	itemKind: string,
	itemDir: string,
	memberDirs: { string }?,
	memberIds: { string }?,
	env: { [string]: string }
): (PromoteCheckKeyInput?, string?)
	local okReg, reg = pcall(projects.load, root)
	if not okReg or reg == nil then
		return nil, "could not load projects.toml"
	end
	local registry = reg :: projects.Registry
	local itemRoot = projects.rootOf(itemDir, projects.roots(registry))
	local proj = if itemRoot then projects.projectOf(registry, itemRoot) else nil
	if proj == nil then
		return nil, `unknown project for {itemDir}`
	end
	local p = proj :: projects.Project
	local blastDigest, trackerRoots = computeBlastDigestForProjects(root, "HEAD", registry, { p.name }, nil)
	if blastDigest == nil then
		return nil, "could not compute promote blast digest"
	end
	local trackerLuauSha = computeTrackerLuauSha(root, "HEAD", trackerRoots)
	if trackerLuauSha == nil then
		return nil, "could not compute tracker .luau digest"
	end
	local blobDirs = { itemDir }
	if memberDirs then
		for _, d in memberDirs do
			table.insert(blobDirs, d)
		end
	end
	local itemBlobsSha = computeItemBlobsSha(root, "HEAD", blobDirs)
	if itemBlobsSha == nil then
		return nil, "could not compute promote blobs digest"
	end
	local needRoblox = hasRobloxSrc(root, registry, { p.name })
	local toolPins = readToolPins(root, "HEAD", needRoblox, false, false, nil)
	if toolPins == nil then
		return nil, "could not read tool pins"
	end
	local gateState = readGateState(root, env)
	if gateState == nil then
		return nil, "could not read origin/main settings.toml"
	end
	return {
		itemId = itemId,
		itemKind = itemKind,
		blastDigest = blastDigest :: string,
		trackerLuauSha = trackerLuauSha :: string,
		itemBlobsSha = itemBlobsSha :: string,
		memberIds = sortedUnique(memberIds or {}),
		toolPins = toolPins :: ToolPins,
		gateState = gateState :: GateState,
	},
		nil
end

-- ================================================================================================
-- Staged done-tree blast-radius & 1-to-1 promoted blob verification (zn done)
-- ================================================================================================

local function isTrackerFilePath(path: string, roots: { string }): boolean
	if
		path == ".trackers/next"
		or path == ".trackers/watch-passed"
		or path == "z-nile/next"
		or path == "z-nile/watch-passed"
	then
		return true
	end
	for _, r in roots do
		local pfx = r .. "/"
		if string.sub(path, 1, #pfx) == pfx then
			local rel = string.sub(path, #pfx + 1)
			if
				string.sub(rel, 1, 7) == "issues/"
				or string.sub(rel, 1, 6) == "rafts/"
				or rel == "tributaries.toml"
				or rel == "model-consent.md"
			then
				return true
			end
		end
	end
	return false
end

function proofcache.verifyStagedDoneTree(
	root: string,
	landSha: string,
	raftProject: string,
	reg: projects.Registry,
	extraProjects: { string } | string,
	members: { DoneMemberInfo }
): boolean
	local wtRes = process.exec("git", { "write-tree" }, { cwd = root })
	if not wtRes.ok then
		return false
	end
	local stagedTree = trim(wtRes.stdout)
	if not isHex40(stagedTree) then
		return false
	end

	local promotedPrefixes: { [string]: boolean } = {}
	for _, m in members do
		if m.promotedDir ~= "" then
			promotedPrefixes[m.promotedDir .. "/"] = true
		end
		-- Verify 1-to-1 blob parity between <m.activeDir>/acceptance at landSha and <m.promotedDir> at stagedTree
		local srcRes = process.exec(
			"git",
			{ "ls-tree", "-r", "-z", landSha, "--", `{m.activeDir}/acceptance` },
			{ cwd = root }
		)
		if not srcRes.ok then
			return false
		end
		local srcEntries = parseLsTree(srcRes.stdout)
		if srcEntries == nil then
			return false
		end
		local srcMap: { [string]: { mode: string, sha: string } } = {}
		local srcCount = 0
		local srcPrefix = `{m.activeDir}/acceptance/`
		for _, e in srcEntries :: { staticcache.TreeEntry } do
			if not REGULAR_MODE[e.mode] or e.kind ~= "blob" then
				return false
			end
			if string.sub(e.name, 1, #srcPrefix) ~= srcPrefix then
				return false
			end
			local rel = string.sub(e.name, #srcPrefix + 1)
			srcMap[rel] = { mode = e.mode, sha = e.sha }
			srcCount += 1
		end

		if srcCount == 0 then
			if m.promotedDir ~= "" then
				local dstRes = process.exec(
					"git",
					{ "ls-tree", "-r", "-z", stagedTree, "--", m.promotedDir },
					{ cwd = root }
				)
				if not dstRes.ok or dstRes.stdout ~= "" then
					return false
				end
			end
		else
			if m.promotedDir == "" then
				return false
			end
			local dstRes = process.exec(
				"git",
				{ "ls-tree", "-r", "-z", stagedTree, "--", m.promotedDir },
				{ cwd = root }
			)
			if not dstRes.ok then
				return false
			end
			local dstEntries = parseLsTree(dstRes.stdout)
			if dstEntries == nil then
				return false
			end
			local dstCount = 0
			local dstPrefix = m.promotedDir .. "/"
			for _, e in dstEntries :: { staticcache.TreeEntry } do
				if not REGULAR_MODE[e.mode] or e.kind ~= "blob" then
					return false
				end
				if string.sub(e.name, 1, #dstPrefix) ~= dstPrefix then
					return false
				end
				local rel = string.sub(e.name, #dstPrefix + 1)
				local want = srcMap[rel]
				if want == nil or want.mode ~= e.mode or want.sha ~= e.sha then
					return false
				end
				dstCount += 1
			end
			if dstCount ~= srcCount then
				return false
			end
		end
	end

	-- Verify stagedTree matches landSha on every blast-radius path outside tracker roots and promoted dirs
	local blastPaths = treehash.blastPaths(raftProject, reg, extraProjects)
	local diffArgs = { "diff-tree", "-r", "--no-renames", "--raw", "-z", landSha, stagedTree, "--" }
	for _, bp in blastPaths do
		table.insert(diffArgs, bp)
	end
	local diffRes = process.exec("git", diffArgs, { cwd = root })
	if not diffRes.ok then
		return false
	end
	if diffRes.stdout == "" then
		return true
	end
	local roots = projects.roots(reg)
	local parts = string.split(diffRes.stdout, "\0")
	local i = 1
	for _ = 1, #parts do
		if i > #parts then
			break
		end
		local meta = parts[i]
		if meta == "" then
			i += 1
			continue
		end
		local path = parts[i + 1]
		i += 2
		if path == nil or path == "" then
			return false
		end
		local oldMode, newMode, status = string.match(meta, "^:(%d+) (%d+) %x+ %x+ (%a)$")
		if oldMode == nil or newMode == nil or status == nil then
			return false
		end
		local inPromoted = false
		for pfx in promotedPrefixes do
			if string.sub(path, 1, #pfx) == pfx then
				inPromoted = true
				break
			end
		end
		if inPromoted then
			if status ~= "A" or not REGULAR_MODE[newMode] then
				return false
			end
		elseif isTrackerFilePath(path, roots) then
			if status ~= "D" and not REGULAR_MODE[newMode] then
				return false
			end
		else
			return false
		end
	end
	return true
end

-- ================================================================================================
-- Fast static validation for zn done proof-receipt reuse (validateDoneFast)
-- ================================================================================================

local function collectSpecsUnder(root: string, relDir: string, out: { [string]: string })
	local absDir = `{root}/{relDir}`
	if not fs.isDir(absDir) then
		return
	end
	for _, name in fs.readDir(absDir) do
		local rel = `{relDir}/{name}`
		local abs = `{root}/{rel}`
		if fs.isDir(abs) then
			collectSpecsUnder(root, rel, out)
		elseif string.sub(name, -10) == ".spec.luau" then
			local st, content = readRegularFileSafe(abs, 1048576)
			if st == "ok" then
				out[rel] = content
			end
		end
	end
end

-- the frontmatter's one reader is store.frontOf; a document with no frontmatter block is nil here (R0310 F5)
local function parseFrontmatter(doc: string): { [string]: string }?
	if string.match(doc, "^%-%-%-\n(.-)\n%-%-%-") == nil then
		return nil
	end
	return store.frontOf(doc)
end

local function parseIssuesList(raw: string?): { string }
	if raw == nil then
		return {}
	end
	local inner = string.match(raw, "^%[(.*)%]$")
	if inner == nil then
		return {}
	end
	local out: { string } = {}
	for tok in string.gmatch(inner, "[^,%s]+") do
		table.insert(out, tok)
	end
	return out
end

-- The problems the gate would find in one promoted file (`rel` under `root`, its text `fText`): the fence's banned
-- names and identities (a .luau, .sh or extensionless file), and for a .luau file a missing --!strict header and the
-- requires graph.build refuses (one that resolves to no file, one that is not a string literal). The differential
-- case in tests/tooling/proof-cache.spec.luau runs it over every promoted file of the real tree (R0310 F5).
function proofcache.promotedFileProblems(
	root: string,
	rel: string,
	fText: string,
	rules: DoneRules
): { string }
	local problems: { string } = {}
	local name = string.match(rel, "[^/]+$") or rel
	local isLuau = string.sub(name, -5) == ".luau"
	local isSh = string.sub(name, -3) == ".sh"
	local isExtensionless = string.find(name, ".", 2, true) == nil
	if isLuau or isSh or isExtensionless then
		for _, p in rules.fenceProblems(rel, fText) do
			table.insert(problems, p)
		end
	end

	if isLuau then
		if not string.match(fText, "^%-%-!strict") then
			table.insert(problems, `{rel}: missing --!strict header`)
		end
		-- the requires the gate refuses (tests/meta/architecture.spec.luau through graph.build, and luau-lsp): one
		-- that resolves to no file, and one that is not a string literal (R0310 final-review-001 F3, F5)
		local _, unresolved, dynamic = graph.requiresOf(if root == "." then rel else `{root}/{rel}`, fText)
		for _, reqSpec in unresolved do
			local how = if string.sub(reqSpec, 1, 1) == "@" then "" else "relative "
			table.insert(
				problems,
				`{rel}: unresolved {how}require("{reqSpec}"): no such module in the done tree (a promoted spec's requires resolve through its home's .luaurc aliases, as @tests/lib/<helper> does)`
			)
		end
		if dynamic then
			table.insert(problems, `{rel}: dynamic require (not a string literal) is disallowed`)
		end
	end

	return problems
end

-- Runs validate-done in a child from `root` (`lune run z-nile/proof-cache -- validate-done`), so the rules it applies
-- are the ones of the tree being checked, evaluated from their owners. Returns whether it passed and what it said.
-- The input goes through a private temp file outside the repository.
function proofcache.validateDoneInTree(root: string, input: DoneValidateInput): (boolean, string)
	local made = process.exec(
		"mktemp",
		{ `{string.gsub(process.env.TMPDIR or "/tmp", "/+$", "")}/zn-validate-done.XXXXXX` }
	)
	if not made.ok then
		return false, `could not make a temp file: {made.stderr}`
	end
	local path = trim(made.stdout)
	local okW = pcall(fs.writeFile, path, serde.encode("json" :: "json", input))
	if not okW then
		pcall(fs.removeFile, path)
		return false, "could not write the validate-done input"
	end
	local r = process.exec(
		"lune",
		{ "run", "z-nile/proof-cache", "--", "validate-done", "--json", path },
		{ cwd = root }
	)
	pcall(fs.removeFile, path)
	return r.ok, trim(r.stdout .. "\n" .. r.stderr)
end

function proofcache.validateDoneFast(input: DoneValidateInput, rules: DoneRules): { string }
	local problems: { string } = {}
	local root = input.root
	local checkResults = if input.checkResults == nil then true else input.checkResults

	-- 1. Validate moved raft done/ folder and frontmatter
	local raftDocRel = `{input.raft.doneDir}/{input.raft.id}.md`
	if fs.isDir(`{root}/{input.raft.activeDir}`) or fs.isFile(`{root}/{input.raft.activeDir}`) then
		table.insert(problems, `{input.raft.activeDir}: active raft directory still exists`)
	end
	local rState, rText = readRegularFileSafe(`{root}/{raftDocRel}`, 1048576)
	local raftListed: { [string]: boolean } = {}
	if rState ~= "ok" then
		table.insert(problems, `{raftDocRel}: missing or non-regular done raft document`)
	else
		local fm = parseFrontmatter(rText)
		if fm == nil then
			table.insert(problems, `{raftDocRel}: missing YAML frontmatter`)
		else
			if fm.id ~= input.raft.id or (fm.type or "") == "" or (fm.slug or "") == "" then
				table.insert(problems, `{raftDocRel}: invalid frontmatter (id/type/slug)`)
			end
			if fm.design ~= "ready" then
				table.insert(problems, `{raftDocRel}: raft design must be ready (got {fm.design or "nil"})`)
			end
			for _, id in parseIssuesList(fm.issues) do
				raftListed[id] = true
			end
		end
	end

	-- 2. Validate moved member done/ folders, emergent-aware frontmatter, and provenance.md
	local movedIds: { string } = { input.raft.id }
	local nonEmergentIds: { [string]: boolean } = {}
	local lintMembers: { checkpaths.LintTarget } = {}
	for _, m in input.members do
		table.insert(movedIds, m.id)
		table.insert(lintMembers, { dir = m.doneDir, id = m.id, kind = "issue", state = "active" })
		if fs.isDir(`{root}/{m.activeDir}`) or fs.isFile(`{root}/{m.activeDir}`) then
			table.insert(problems, `{m.activeDir}: active member directory still exists`)
		end
		local mDocRel = `{m.doneDir}/{m.id}.md`
		local mState, mText = readRegularFileSafe(`{root}/{mDocRel}`, 1048576)
		if mState ~= "ok" then
			table.insert(problems, `{mDocRel}: missing or non-regular done issue document`)
		else
			local fm = parseFrontmatter(mText)
			if fm == nil then
				table.insert(problems, `{mDocRel}: missing YAML frontmatter`)
			else
				if fm.id ~= m.id or (fm.type or "") == "" or (fm.slug or "") == "" then
					table.insert(problems, `{mDocRel}: invalid frontmatter (id/type/slug)`)
				end
				if fm.emergent == "true" then
					if fm.design ~= "ready" and fm.design ~= "draft" then
						table.insert(
							problems,
							`{mDocRel}: emergent member design must be ready or draft (got {fm.design or "nil"})`
						)
					end
					if fm.raft ~= input.raft.id then
						table.insert(
							problems,
							`{mDocRel}: emergent member raft must be {input.raft.id} (got {fm.raft or ""})`
						)
					end
				else
					nonEmergentIds[m.id] = true
					if fm.design ~= "ready" then
						table.insert(
							problems,
							`{mDocRel}: non-emergent member design must be ready (got {fm.design or "nil"})`
						)
					end
					if not raftListed[m.id] then
						table.insert(
							problems,
							`{mDocRel}: non-emergent member missing from {raftDocRel} issues:`
						)
					end
				end
			end
		end

		local provRel = `{m.doneDir}/provenance.md`
		local pState, pText = readRegularFileSafe(`{root}/{provRel}`, 1048576)
		if pState ~= "ok" then
			table.insert(problems, `{provRel}: missing or non-regular provenance.md`)
		else
			local rows, pErr = provenance.parse(pText)
			if rows == nil or pErr ~= nil then
				table.insert(problems, `{provRel}: {pErr or "failed to parse"}`)
			end
		end
	end
	for listedId in raftListed do
		if not nonEmergentIds[listedId] then
			table.insert(
				problems,
				`{raftDocRel}: issues: lists {listedId}, which is missing from moved non-emergent members`
			)
		end
	end

	-- 3. Validate moved done/ check.sh files (stale active/ paths, checkpaths.lintItem with state="active", repo-fence)
	local checkTargets: { { target: checkpaths.LintTarget, members: { checkpaths.LintTarget }? } } = {
		{
			target = { dir = input.raft.doneDir, id = input.raft.id, kind = "raft", state = "active" },
			members = lintMembers,
		},
	}
	for _, m in input.members do
		table.insert(checkTargets, {
			target = { dir = m.doneDir, id = m.id, kind = "issue", state = "active" },
			members = nil,
		})
	end
	for _, ct in checkTargets do
		local chkRel = `{ct.target.dir}/check.sh`
		local cState, cText = readRegularFileSafe(`{root}/{chkRel}`, 1048576)
		if cState == "bad" then
			table.insert(problems, `{chkRel}: non-regular or symlinked check.sh`)
		elseif cState == "ok" then
			for _, id in movedIds do
				if string.find(cText, `/active/{id}`, 1, true) ~= nil then
					table.insert(problems, `{chkRel}: stale active/ path for {id}`)
				end
			end
			local okLint, lintRes = pcall(checkpaths.lintItem, root, ct.target, ct.members)
			if not okLint then
				table.insert(problems, `{chkRel}: checkpaths lint error: {tostring(lintRes)}`)
			else
				for _, p in lintRes :: { string } do
					table.insert(problems, `{chkRel}: {p}`)
				end
			end
			for _, p in rules.fenceProblems(chkRel, cText) do
				table.insert(problems, p)
			end
		end
	end

	-- 4. Validate promoted acceptance files, spec-isolation, results.txt, and watch.txt
	local sharedCacheDirs = rules.sharedCacheDirs
	local allSpecs: { [string]: string } = {}
	local okReg, reg = pcall(projects.load, root)
	if okReg and reg ~= nil then
		local seenDirs: { [string]: boolean } = {}
		for _, p in (reg :: projects.Registry).projects do
			local relTests = if p.home == "." then "tests" else `{p.home}/tests`
			if not seenDirs[relTests] then
				seenDirs[relTests] = true
				collectSpecsUnder(root, relTests, allSpecs)
			end
		end
	else
		local relTests = if input.home == "." then "tests" else `{input.home}/tests`
		collectSpecsUnder(root, relTests, allSpecs)
	end

	local cacheUsers: { [string]: { [string]: boolean } } = {}
	for spPath, spText in allSpecs do
		for dir in string.gmatch(spText, CACHE_DIR_PAT) do
			if not sharedCacheDirs[dir] then
				if cacheUsers[dir] == nil then
					cacheUsers[dir] = {}
				end
				cacheUsers[dir][spPath] = true
			end
		end
	end

	for _, m in input.members do
		if m.promotedDir == "" then
			continue
		end
		local promAbs = `{root}/{m.promotedDir}`
		if not fs.isDir(promAbs) then
			continue
		end
		local entries = fs.readDir(promAbs)
		table.sort(entries)
		local promotedSpecs: { string } = {}
		local hasWatch = false
		for _, name in entries do
			local rel = `{m.promotedDir}/{name}`
			local abs = `{root}/{rel}`
			if name == "watch.txt" then
				hasWatch = true
				local wState, wText = readRegularFileSafe(abs, 262144)
				if wState ~= "ok" then
					table.insert(problems, `{rel}: unreadable or symlinked watch.txt`)
				else
					local parsedWatch, wErr = watch.parse(wText)
					if parsedWatch == nil or wErr ~= nil then
						table.insert(problems, `{rel}: invalid watch.txt: {wErr or "parse failed"}`)
					elseif #(parsedWatch :: { string }) == 0 then
						table.insert(problems, `{rel}: empty watch.txt`)
					else
						for _, target in parsedWatch :: { string } do
							local tState = readRegularFileSafe(`{root}/{target}`, 4194304)
							if tState ~= "ok" then
								table.insert(problems, `{rel}: watch.txt names missing path {target}`)
							end
						end
					end
				end
				continue
			end

			local fState, fText = readRegularFileSafe(abs, 1048576)
			if fState ~= "ok" then
				table.insert(problems, `{rel}: non-regular or symlinked promoted file`)
				continue
			end

			for _, p in proofcache.promotedFileProblems(root, rel, fText, rules) do
				table.insert(problems, p)
			end

			if string.sub(name, -10) == ".spec.luau" then
				table.insert(promotedSpecs, name)
				-- Check .cache/<dir> collisions against all specs
				for dir in string.gmatch(fText, CACHE_DIR_PAT) do
					if not sharedCacheDirs[dir] and cacheUsers[dir] ~= nil then
						local others: { string } = {}
						for userPath in cacheUsers[dir] do
							if userPath ~= rel then
								table.insert(others, userPath)
							end
						end
						if #others > 0 then
							table.sort(others)
							table.insert(
								problems,
								`{rel}: fixture dir {dir} collides with {table.concat(others, ", ")}`
							)
						end
					end
				end
			end
		end

		if #promotedSpecs > 0 then
			if not hasWatch then
				table.insert(problems, `{m.promotedDir}/watch.txt: missing watch.txt for promoted specs`)
			end
			if checkResults then
				local resRel = `{m.doneDir}/results.txt`
				local resState, resText = readRegularFileSafe(`{root}/{resRel}`, 2097152)
				if resState ~= "ok" then
					table.insert(problems, `{resRel}: missing or non-regular results.txt`)
				else
					local parsedRes, resErr = trace.parseResults(resText)
					if parsedRes == nil or resErr ~= nil then
						table.insert(problems, `{resRel}: invalid results.txt: {resErr or "parse failed"}`)
					else
						local map = parsedRes :: { [string]: { [string]: boolean } }
						for _, specName in promotedSpecs do
							local activeKey = `{m.activeDir}/acceptance/{specName}`
							local promKey = `{m.promotedDir}/{specName}`
							local cases = map[activeKey] or map[promKey]
							if cases == nil or next(cases) == nil then
								table.insert(
									problems,
									`{resRel}: missing green results.txt entry for {specName}`
								)
							end
						end
					end
				end
			end
		end
	end

	table.sort(problems)
	return problems
end

return proofcache
