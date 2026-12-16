--!strict
-- Incremental stylua/selene planning and per-home rojo/luau-lsp static cache (c0614).
-- Pure planning/hashing over texts and metadata; edge I/O uses scrubbed-env Perl lstat/O_NOFOLLOW/rename(2).
-- Zero while/repeat loops (zz-arch Rule 9).

local changed = require("./changed")
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("../engine/projects")
local serde = require("@lune/serde")

local staticcache = {}

staticcache.VERSION = 1
staticcache.MAX_RECEIPT_BYTES = 65536
staticcache.MAX_INCREMENTAL_FILES = 500

export type ToolScope = {
	full: boolean,
	targets: { string },
}

export type LuauPlan = {
	stylua: ToolScope,
	selene: ToolScope,
}

export type LuauPlanInput = {
	mode: string,
	gitOk: boolean,
	changedFiles: { string },
	luauDirs: { string },
	existingFiles: { [string]: boolean },
	baseBlobs: { [string]: string }?,
	workBlobs: { [string]: string }?,
	symlinkFiles: { [string]: boolean }?,
}

export type TreeEntry = { mode: string, kind: string, sha: string, name: string }
export type DirtyEntry = { path: string, kind: string, mode: string, hash: string }

export type HomeKeyInput = {
	kind: "roblox" | "build" | "lune",
	home: string,
	projectFile: string?,
	treeEntries: { TreeEntry },
	dirtyEntries: { DirtyEntry }?,
	globalTypesSha: string?,
	toolVersions: { [string]: string },
	registeredHomes: { string }?,
}

export type Receipt = {
	version: number,
	key: string,
	kind: string,
	home: string,
	projectFile: string,
	ok: boolean,
}

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function isHex64(s: string): boolean
	return #s == 64 and string.match(s, "^[0-9a-f]+$") ~= nil
end

local function isCacheOrWorktree(path: string): boolean
	return path == ".cache"
		or string.sub(path, 1, 7) == ".cache/"
		or string.sub(path, -7) == "/.cache"
		or string.find(path, "/.cache/", 1, true) ~= nil
		or path == ".worktree"
		or string.sub(path, 1, 10) == ".worktree/"
end

local function isTrackerOrBuildOutput(path: string): boolean
	return path == ".tracker"
		or string.sub(path, 1, 9) == ".tracker/"
		or string.find(path, "/.tracker/", 1, true) ~= nil
		or path == ".trackers"
		or string.sub(path, 1, 10) == ".trackers/"
		or string.find(path, "/.trackers/", 1, true) ~= nil
		or path == "sourcemap.json"
		or string.sub(path, -15) == "/sourcemap.json"
		or string.sub(path, -5) == ".rbxl"
end

local function underDir(path: string, dir: string): boolean
	if dir == "." or dir == "" then
		return true
	end
	return path == dir or string.sub(path, 1, #dir + 1) == dir .. "/"
end

local function underAnyDir(path: string, dirs: { string }): boolean
	for _, d in dirs do
		if underDir(path, d) then
			return true
		end
	end
	return false
end

local function isConfigFile(path: string, name: string): boolean
	return path == name or string.sub(path, -#name - 1) == "/" .. name
end

function staticcache.isDisabled(envValue: string?): boolean
	return envValue == "off"
end

function staticcache.cacheDir(env: { [string]: string }): string?
	if staticcache.isDisabled(env.ZN_STATIC_CACHE) then
		return nil
	end
	local explicit = env.ZN_STATIC_CACHE_DIR
	if explicit ~= nil and explicit ~= "" then
		local clean = string.gsub(explicit, "/+$", "")
		return if clean ~= "" then clean else nil
	end
	local jail = env.PICKMAN_TEST_JAIL
	if jail ~= nil and jail ~= "" then
		return nil
	end
	local xdg = env.XDG_CACHE_HOME
	if xdg ~= nil and xdg ~= "" then
		local clean = string.gsub(xdg, "/+$", "")
		if clean ~= "" then
			return `{clean}/zn/static-pass`
		end
	end
	local home = env.HOME
	if home ~= nil and home ~= "" then
		local clean = string.gsub(home, "/+$", "")
		if clean ~= "" then
			return `{clean}/.cache/zn/static-pass`
		end
	end
	return nil
end

function staticcache.planLuau(input: LuauPlanInput): LuauPlan
	if input.mode == "full" or not input.gitOk then
		return {
			stylua = { full = true, targets = table.clone(input.luauDirs) },
			selene = { full = true, targets = table.clone(input.luauDirs) },
		}
	end

	local styluaConfigChanged = false
	local seleneConfigChanged = false
	local seen: { [string]: boolean } = {}
	local files: { string } = {}

	for _, f in input.changedFiles do
		if isCacheOrWorktree(f) then
			continue
		end
		if isConfigFile(f, "stylua.toml") then
			styluaConfigChanged = true
		end
		if isConfigFile(f, "selene.toml") then
			seleneConfigChanged = true
		end
		if
			string.sub(f, -5) == ".luau"
			and underAnyDir(f, input.luauDirs)
			and input.existingFiles[f] == true
			and not seen[f]
		then
			local isSym = input.symlinkFiles ~= nil and input.symlinkFiles[f] == true
			local skipUnchanged = false
			if not isSym and input.baseBlobs ~= nil and input.workBlobs ~= nil then
				local b = input.baseBlobs[f]
				local w = input.workBlobs[f]
				if b ~= nil and w ~= nil and b == w then
					skipUnchanged = true
				end
			end
			if not skipUnchanged then
				seen[f] = true
				table.insert(files, f)
			end
		end
	end

	table.sort(files)
	if #files > staticcache.MAX_INCREMENTAL_FILES then
		return {
			stylua = { full = true, targets = table.clone(input.luauDirs) },
			selene = { full = true, targets = table.clone(input.luauDirs) },
		}
	end

	return {
		stylua = if styluaConfigChanged
			then { full = true, targets = table.clone(input.luauDirs) }
			else { full = false, targets = table.clone(files) },
		selene = if seleneConfigChanged
			then { full = true, targets = table.clone(input.luauDirs) }
			else { full = false, targets = table.clone(files) },
	}
end

function staticcache.inputPaths(
	kind: "roblox" | "build" | "lune",
	home: string,
	hasArcade: boolean
): { string }
	local out: { string } = {}
	local seen: { [string]: boolean } = {}
	local function add(p: string)
		if p ~= "" and not seen[p] then
			seen[p] = true
			table.insert(out, p)
		end
	end
	if kind == "roblox" or kind == "build" then
		add(home)
		if hasArcade and home ~= "arcade" then
			add("arcade/src")
			add("arcade/.luaurc")
			add("arcade/default.project.json")
		end
		add(".luaurc")
		add("rokit.toml")
		return out
	end

	-- kind == "lune"
	add(home)
	if home == "z-nile" then
		add("scripts")
	elseif home ~= "." then
		if hasArcade and home ~= "arcade" then
			add("arcade")
		end
		add("z-nile")
	end
	add(".luaurc")
	add("rokit.toml")
	return out
end

local function isZnileExcludedLune(path: string, isDirty: boolean): boolean
	if
		underDir(path, "z-nile/go")
		or underDir(path, "z-nile/skills")
		or underDir(path, "z-nile/app")
		or underDir(path, "z-nile/templates")
	then
		if isDirty and (string.sub(path, -5) == ".luau" or isConfigFile(path, ".luaurc")) then
			return false
		end
		return true
	end
	return false
end

local function isSiblingHome(path: string, registeredHomes: { string }?, excludeZnile: boolean): boolean
	if registeredHomes == nil then
		return false
	end
	for _, h in registeredHomes :: { string } do
		if h ~= "." and h ~= "arcade" and (not excludeZnile or h ~= "z-nile") then
			if underDir(path, h) then
				return true
			end
		end
	end
	return false
end

local function isRelevantPath(
	kind: "roblox" | "build" | "lune",
	home: string,
	path: string,
	isDirty: boolean,
	registeredHomes: { string }?
): boolean
	if isCacheOrWorktree(path) or isTrackerOrBuildOutput(path) then
		return false
	end
	if path == ".luaurc" or path == "rokit.toml" then
		return true
	end
	if kind == "roblox" or kind == "build" then
		if
			underDir(path, "arcade/src")
			or path == "arcade/.luaurc"
			or path == "arcade/default.project.json"
		then
			return true
		end
		if home == "." then
			return not isSiblingHome(path, registeredHomes, false)
		end
		return underDir(path, home)
	end
	-- kind == "lune"
	if home == "z-nile" then
		if underDir(path, "scripts") then
			return true
		end
		if underDir(path, "z-nile") then
			return not isZnileExcludedLune(path, isDirty)
		end
		return false
	end
	if home == "." then
		if underDir(path, "z-nile") then
			return not isZnileExcludedLune(path, isDirty)
		end
		return not isSiblingHome(path, registeredHomes, true)
	end
	if underDir(path, home) or underDir(path, "arcade") then
		return true
	end
	if underDir(path, "z-nile") then
		return not isZnileExcludedLune(path, isDirty)
	end
	return false
end

function staticcache.homeKey(input: HomeKeyInput): string?
	if input.dirtyEntries == nil then
		return nil
	end
	if input.home == "." and input.registeredHomes == nil then
		return nil
	end
	if input.kind == "roblox" and (input.globalTypesSha == nil or input.globalTypesSha == "") then
		return nil
	end

	local merged: { [string]: { mode: string, hash: string } } = {}
	for _, te in input.treeEntries do
		if te.mode == "160000" or te.kind == "commit" then
			return nil
		end
		if isRelevantPath(input.kind, input.home, te.name, false, input.registeredHomes) then
			merged[te.name] = { mode = te.mode, hash = te.sha }
		end
	end

	for _, de in input.dirtyEntries :: { DirtyEntry } do
		if de.kind == "other" then
			return nil
		end
		if isRelevantPath(input.kind, input.home, de.path, true, input.registeredHomes) then
			if de.kind == "missing" then
				merged[de.path] = nil
			else
				merged[de.path] = { mode = de.mode, hash = de.hash }
			end
		end
	end

	local paths: { string } = {}
	for p in merged do
		table.insert(paths, p)
	end
	table.sort(paths)

	local parts: { string } = {
		`zn-static-pass-v{staticcache.VERSION}`,
		`kind={input.kind}`,
		`home={input.home}`,
		`projectFile={input.projectFile or ""}`,
		`rokit={input.toolVersions.rokit_sha or ""}`,
	}
	if input.kind == "roblox" then
		table.insert(parts, `rojo={input.toolVersions.rojo or ""}`)
		table.insert(parts, `luau_lsp={input.toolVersions.luau_lsp or ""}`)
		table.insert(parts, `defs={input.globalTypesSha or ""}`)
	elseif input.kind == "build" then
		table.insert(parts, `rojo={input.toolVersions.rojo or ""}`)
	else
		table.insert(parts, `luau_lsp={input.toolVersions.luau_lsp or ""}`)
		table.insert(parts, `lune={input.toolVersions.lune or ""}`)
	end
	for _, p in paths do
		local entry = merged[p]
		table.insert(parts, `{p}\0{entry.mode}\0{entry.hash}`)
	end
	return serde.hash("sha256", table.concat(parts, "\n"))
end

function staticcache.validateReceipt(
	raw: string,
	expectedKey: string,
	expectedKind: string,
	expectedHome: string,
	expectedProjectFile: string
): Receipt?
	if not isHex64(expectedKey) or #raw == 0 or #raw > staticcache.MAX_RECEIPT_BYTES then
		return nil
	end
	local ok, doc = pcall(serde.decode, "json" :: "json", raw)
	if not ok or type(doc) ~= "table" then
		return nil
	end
	local d = doc :: { [string]: any }
	if
		d.version ~= staticcache.VERSION
		or d.key ~= expectedKey
		or d.kind ~= expectedKind
		or d.home ~= expectedHome
		or d.projectFile ~= expectedProjectFile
		or d.ok ~= true
	then
		return nil
	end
	return {
		version = staticcache.VERSION,
		key = expectedKey,
		kind = expectedKind,
		home = expectedHome,
		projectFile = expectedProjectFile,
		ok = true,
	}
end

-- ================================================================================================
-- Edge I/O layer (scrubbed-env Perl lstat / O_CREAT|O_EXCL|O_NOFOLLOW + rename(2))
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

function staticcache.dirSafe(dir: string, stopAt: string?): boolean
	if dir == "" then
		return false
	end
	local ok, r = pcall(runPerl, DIR_SAFE_PL, { dir, stopAt or "" })
	return ok and r.ok
end

local READ_HIT_PL = table.concat({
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
	"for (1..16) {",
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

function staticcache.readHit(
	dir: string,
	key: string,
	kind: string,
	home: string,
	projectFile: string
): boolean
	if dir == "" or not isHex64(key) then
		return false
	end
	local ok, r = pcall(runPerl, READ_HIT_PL, { dir, key, tostring(staticcache.MAX_RECEIPT_BYTES) })
	if not ok or not r.ok then
		return false
	end
	return staticcache.validateReceipt(r.stdout, key, kind, home, projectFile) ~= nil
end

local WRITE_PASS_PL = table.concat({
	"use strict; use warnings; use Fcntl qw(O_WRONLY O_CREAT O_EXCL O_NOFOLLOW);",
	"binmode(STDIN);",
	"my ($dir, $key, $max) = @ARGV;",
	'exit 1 unless defined $dir && $dir ne "" && defined $key && $key =~ /^[0-9a-f]{64}$/ && defined $max && $max =~ /^\\d+$/;',
	"$dir =~ s{/+$}{};",
	"my $p1 = $dir; $p1 =~ s{/[^/]+$}{};",
	"my $p2 = $p1;  $p2 =~ s{/[^/]+$}{};",
	"my $p3 = $p2;  $p3 =~ s{/[^/]+$}{};",
	'if ($p3 ne "" && !-d $p3) { mkdir($p3, 0700); }',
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
	"for (1..10000) {",
	"  last if $off >= length($buf);",
	"  my $w = syswrite($fh, $buf, length($buf) - $off, $off);",
	"  if (!defined $w || $w <= 0) { close($fh); unlink($tmp); exit 1; }",
	"  $off += $w;",
	"}",
	"if ($off < length($buf) || !close($fh)) { unlink($tmp); exit 1; }",
	'if (!rename($tmp, "$dir/$key.json")) { unlink($tmp); exit 1; }',
	"exit 0;",
}, "\n")

function staticcache.writePass(
	dir: string,
	key: string,
	kind: string,
	home: string,
	projectFile: string
): boolean
	if dir == "" or not isHex64(key) then
		return false
	end
	local payload = serde.encode("json" :: "json", {
		version = staticcache.VERSION,
		key = key,
		kind = kind,
		home = home,
		projectFile = projectFile,
		ok = true,
	})
	if #payload == 0 or #payload > staticcache.MAX_RECEIPT_BYTES then
		return false
	end
	local ok, r =
		pcall(runPerl, WRITE_PASS_PL, { dir, key, tostring(staticcache.MAX_RECEIPT_BYTES) }, payload)
	return ok and r.ok
end

local LSTAT_BATCH = table.concat({
	"use strict; use warnings; binmode(STDIN); binmode(STDOUT);",
	'my $root = shift @ARGV; exit 1 unless defined $root && $root ne "";',
	'local $/ = "\\0";',
	"for (;;) {",
	"  my $rel = <STDIN>;",
	"  last unless defined $rel;",
	'  chomp $rel; next if $rel eq "";',
	'  my $full = "$root/$rel";',
	'  my $hp = unpack("H*", $rel);',
	"  my @st = lstat($full);",
	'  if (!@st) { print "missing\\t\\t\\t$hp\\n"; next; }',
	"  if (-l _) {",
	"    my $t = readlink($full);",
	'    if (!defined $t) { print "error\\t\\t\\t$hp\\n"; next; }',
	'    print "symlink\\t120000\\t" . unpack("H*", $t) . "\\t$hp\\n";',
	"  } elsif (-d _) {",
	'    print "dir\\t\\t\\t$hp\\n";',
	"  } elsif (-f _) {",
	'    my $mode = ($st[2] & 0111) ? "100755" : "100644";',
	'    print "file\\t$mode\\t\\t$hp\\n";',
	"  } else {",
	'    print "other\\t\\t\\t$hp\\n";',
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
		local r = process.exec(
			"git",
			{ "hash-object", "--stdin-paths" },
			{ cwd = root, stdio = { stdin = table.concat(plain, "\n") .. "\n" } }
		)
		if not r.ok then
			return nil
		end
		local hashes: { string } = {}
		for h in string.gmatch(r.stdout, "[^\r\n]+") do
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
		local r = process.exec("git", { "hash-object", "--", p }, { cwd = root })
		if not r.ok then
			return nil
		end
		local h = string.match(r.stdout, "^(%x+)")
		if h == nil then
			return nil
		end
		out[p] = h
	end
	return out
end

local function parseLsTreeEntries(raw: string): { TreeEntry }?
	local parts = string.split(raw, "\0")
	local out: { TreeEntry } = {}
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

local function parseStatusEntries(raw: string): { { xy: string, path: string, origPath: string? } }
	local parts = string.split(raw, "\0")
	local out: { { xy: string, path: string, origPath: string? } } = {}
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
	return out
end

local function readRegularSha256(path: string): string?
	local READ_DEFS = table.concat({
		"use strict; use warnings; use Fcntl qw(O_RDONLY O_NOFOLLOW O_NONBLOCK);",
		"binmode(STDOUT);",
		"my $path = shift @ARGV; exit 1 unless defined $path && $path ne '';",
		"my $fh; sysopen($fh, $path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK) or exit 1;",
		"binmode($fh);",
		"my @st = stat($fh); exit 1 unless @st && -f $fh && $st[7] > 0 && $st[7] <= 4194304;",
		"local $/; my $buf = <$fh>; close($fh);",
		"exit 1 unless defined $buf && length($buf) > 0;",
		"print $buf;",
	}, "\n")
	local ok, r = pcall(runPerl, READ_DEFS, { path })
	if not ok or not r.ok or #r.stdout == 0 then
		return nil
	end
	return serde.hash("sha256", r.stdout)
end

function staticcache.computeKey(
	root: string,
	kind: "roblox" | "build" | "lune",
	home: string,
	projectFile: string?,
	defsPath: string?,
	toolVersions: { [string]: string }
): string?
	local headRes = process.exec("git", { "rev-parse", "--verify", "-q", "HEAD" }, { cwd = root })
	if not headRes.ok then
		return nil
	end
	local hasArcade = fs.isDir(`{root}/arcade`)
	local paths = staticcache.inputPaths(kind, home, hasArcade)
	if #paths == 0 then
		return nil
	end

	local treeArgv = { "ls-tree", "-r", "-z", "HEAD", "--" }
	for _, p in paths do
		table.insert(treeArgv, p)
	end
	local treeRes = process.exec("git", treeArgv, { cwd = root })
	if not treeRes.ok then
		return nil
	end
	local treeEntries = parseLsTreeEntries(treeRes.stdout)
	if treeEntries == nil then
		return nil
	end

	local stArgv = { "status", "--porcelain=v1", "-z", "--untracked-files=all", "--" }
	for _, p in paths do
		table.insert(stArgv, p)
	end
	local stRes = process.exec("git", stArgv, { cwd = root })
	if not stRes.ok then
		return nil
	end
	local statusEntries = parseStatusEntries(stRes.stdout)
	for _, entry in statusEntries do
		local x = string.sub(entry.xy, 1, 1)
		local y = string.sub(entry.xy, 2, 2)
		if x == "U" or y == "U" or entry.xy == "AA" or entry.xy == "DD" then
			return nil
		end
	end

	-- rojo and luau-lsp read working-tree disk files directly rather than git's index,
	-- so the dirty overlay intentionally hashes effective working-tree disk state without reading index stage entries.
	local dirtyPaths: { string } = {}
	local dirtyPathSet: { [string]: boolean } = {}
	local dirtyEntries: { DirtyEntry } = {}
	for _, entry in statusEntries do
		if
			string.sub(entry.xy, 1, 1) == "R"
			and entry.origPath ~= nil
			and not isCacheOrWorktree(entry.origPath)
		then
			table.insert(dirtyEntries, { path = entry.origPath, kind = "missing", mode = "", hash = "" })
		end
		if not isCacheOrWorktree(entry.path) and not dirtyPathSet[entry.path] then
			dirtyPathSet[entry.path] = true
			table.insert(dirtyPaths, entry.path)
		end
	end

	local diskMap = inspectDiskBatch(root, dirtyPaths)
	if diskMap == nil then
		return nil
	end
	local regularFiles: { string } = {}
	for _, p in dirtyPaths do
		local info = (diskMap :: { [string]: DiskInfo })[p]
		if info == nil or info.kind == "dir" or info.kind == "other" or info.kind == "error" then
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

	for _, p in dirtyPaths do
		local info = (diskMap :: { [string]: DiskInfo })[p]
		if info.kind == "missing" then
			table.insert(dirtyEntries, { path = p, kind = "missing", mode = "", hash = "" })
		elseif info.kind == "symlink" then
			table.insert(dirtyEntries, {
				path = p,
				kind = "symlink",
				mode = "120000",
				hash = gitBlobSha1(info.target),
			})
		elseif info.kind == "file" then
			local sha = (regularHashes :: { [string]: string })[p]
			if sha == nil then
				return nil
			end
			table.insert(dirtyEntries, { path = p, kind = "file", mode = info.mode, hash = sha })
		end
	end

	local globalTypesSha: string? = nil
	if kind == "roblox" then
		local resolvedDefs = defsPath or ".cache/globalTypes.d.luau"
		local absDefs = if string.sub(resolvedDefs, 1, 1) == "/"
			then resolvedDefs
			else `{root}/{resolvedDefs}`
		globalTypesSha = readRegularSha256(absDefs)
		if globalTypesSha == nil then
			return nil
		end
	end

	local regHomes = staticcache.registeredHomes(root)
	if home == "." and regHomes == nil then
		return nil
	end

	return staticcache.homeKey({
		kind = kind,
		home = home,
		projectFile = projectFile,
		treeEntries = treeEntries :: { TreeEntry },
		dirtyEntries = dirtyEntries,
		globalTypesSha = globalTypesSha,
		toolVersions = toolVersions,
		registeredHomes = regHomes,
	})
end

function staticcache.gatherLuauInputs(root: string, baseRef: string?, luauDirs: { string }): LuauPlanInput
	local inRepo = process.exec("git", { "rev-parse", "--is-inside-work-tree" }, { cwd = root })
	local headOk = process.exec("git", { "rev-parse", "--verify", "-q", "HEAD" }, { cwd = root })
	if not inRepo.ok or trim(inRepo.stdout) ~= "true" or not headOk.ok then
		return {
			mode = "affected",
			gitOk = false,
			changedFiles = {},
			luauDirs = luauDirs,
			existingFiles = {},
		}
	end

	local ref = baseRef
	if not ref then
		local hasOriginMain =
			process.exec("git", { "rev-parse", "--verify", "-q", "origin/main" }, { cwd = root }).ok
		ref = if hasOriginMain then "origin/main" else "main"
	end
	local mbRes = process.exec("git", { "merge-base", "HEAD", ref :: string }, { cwd = root })
	local mergeBase = if mbRes.ok then trim(mbRes.stdout) else ""
	if mergeBase == "" then
		return {
			mode = "affected",
			gitOk = false,
			changedFiles = {},
			luauDirs = luauDirs,
			existingFiles = {},
		}
	end

	local changedFiles = changed.files(ref, root)
	local candidates: { string } = {}
	local candSeen: { [string]: boolean } = {}
	for _, f in changedFiles do
		if
			not isCacheOrWorktree(f)
			and string.sub(f, -5) == ".luau"
			and underAnyDir(f, luauDirs)
			and not candSeen[f]
		then
			candSeen[f] = true
			table.insert(candidates, f)
		end
	end

	local existingFiles: { [string]: boolean } = {}
	local symlinkFiles: { [string]: boolean } = {}
	local regularFiles: { string } = {}
	local diskMap = inspectDiskBatch(root, candidates)
	if diskMap == nil then
		return {
			mode = "affected",
			gitOk = false,
			changedFiles = changedFiles,
			luauDirs = luauDirs,
			existingFiles = {},
		}
	end
	for _, f in candidates do
		local info = (diskMap :: { [string]: DiskInfo })[f]
		if info ~= nil then
			if info.kind == "file" then
				existingFiles[f] = true
				table.insert(regularFiles, f)
			elseif info.kind == "symlink" then
				existingFiles[f] = true
				symlinkFiles[f] = true
			end
		end
	end

	local baseBlobs: { [string]: string }? = nil
	local workBlobs: { [string]: string }? = nil
	if #regularFiles > 0 and #regularFiles <= staticcache.MAX_INCREMENTAL_FILES then
		local lsArgv = { "ls-tree", "-z", mergeBase, "--" }
		for _, f in regularFiles do
			table.insert(lsArgv, f)
		end
		local lsRes = process.exec("git", lsArgv, { cwd = root })
		local wh = hashRegularFiles(root, regularFiles)
		if lsRes.ok and wh ~= nil then
			local entries = parseLsTreeEntries(lsRes.stdout)
			if entries ~= nil then
				local bb: { [string]: string } = {}
				for _, e in entries do
					bb[e.name] = e.sha
				end
				baseBlobs = bb
				workBlobs = wh
			end
		end
	end

	return {
		mode = "affected",
		gitOk = true,
		changedFiles = changedFiles,
		luauDirs = luauDirs,
		existingFiles = existingFiles,
		baseBlobs = baseBlobs,
		workBlobs = workBlobs,
		symlinkFiles = symlinkFiles,
	}
end

function staticcache.toolVersions(root: string, kind: "roblox" | "build" | "lune"): { [string]: string }?
	local versions: { [string]: string } = { rokit_sha = "" }
	local rokitMap = inspectDiskBatch(root, { "rokit.toml" })
	if rokitMap == nil then
		return nil
	end
	local rokitInfo = (rokitMap :: { [string]: DiskInfo })["rokit.toml"]
	if rokitInfo == nil then
		return nil
	end
	if rokitInfo.kind == "file" then
		local rokitSha = readRegularSha256(`{root}/rokit.toml`)
		if rokitSha == nil then
			return nil
		end
		versions.rokit_sha = rokitSha
	elseif rokitInfo.kind ~= "missing" then
		return nil
	end
	local function ver(cmd: string): string?
		local ok, r = pcall(process.exec, cmd, { "--version" }, { cwd = root })
		if not ok or not r.ok then
			return nil
		end
		local v = trim(r.stdout)
		return if v ~= "" then v else nil
	end
	if kind == "roblox" or kind == "build" then
		local rVer = ver("rojo")
		if rVer == nil then
			return nil
		end
		versions.rojo = rVer
	end
	if kind == "roblox" or kind == "lune" then
		local lspVer = ver("luau-lsp")
		if lspVer == nil then
			return nil
		end
		versions.luau_lsp = lspVer
	end
	if kind == "lune" then
		local luneVer = ver("lune")
		if luneVer == nil then
			return nil
		end
		versions.lune = luneVer
	end
	return versions
end

function staticcache.registeredHomes(root: string): { string }?
	local ok, reg = pcall(projects.load, root)
	if not ok or reg == nil then
		return nil
	end
	local out: { string } = {}
	for _, p in (reg :: projects.Registry).projects do
		table.insert(out, p.home)
	end
	return out
end

return staticcache
