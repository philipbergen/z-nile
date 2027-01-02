--!strict
-- Pure scratch helpers and runner/fence IO adapters for stamping, ZN_SCRATCH_DIR validation,
-- no_log detection, per-spec and end-of-run cache fixture cleanup, and leaked TMPDIR sweeping (c0610).
-- Lives under z-nile/tests/lib/ with zero Engine Luau imports so partial runner copies stay self-contained.
local fs = require("@lune/fs")
local process = require("@lune/process")

local scratch = {}

local BACKUP_ATTR = "com.apple.metadata:com_apple_backup_excludeItem"
local BACKUP_HEX =
	"62706c69737430305f1011636f6d2e6170706c652e6261636b75706408000000000000010100000000000000010000000000000000000000000000001c"

-- Runtime directories under a home's cache folder that must always be preserved by fixture sweeps.
scratch.PRESERVED_CACHE_DIRS = {
	["tests-run.lock"] = true,
	["tests-run.lock.takeover"] = true,
	["gh-none"] = true,
	sim = true,
	["spec-trace"] = true,
	bin = true,
	["go-build"] = true,
	dispatch = true,
	["watch-net"] = true,
	live = true,
	approve = true,
	work = true,
	["idea-run"] = true,
	zn = true,
	plumbing = true, -- f0618: the items' stages (.cache/plumbing/<id>/), which hold work nobody has landed yet
	[".tmp"] = true, -- c0194: temporary trees under .cache/.tmp (managed by ./zn tmp sweep and clearUnownedRuns)
	["c0194-runner"] = true, -- c0194: AC3 jailed-cases-ran marker read by check.sh after tests/run exits
} :: { [string]: boolean }

local SWEEPABLE_TMP_DIR_PREFIXES = {
	"pickman-run.",
	"pickman-guard.",
	"pickman-jail-probe-",
	"zn-decoy-",
	"zn-home-",
	"zn-parity.",
	"znbuild-ref.",
	"check-build.",
	"par.",
}

local SWEEPABLE_TMP_FILE_PREFIXES = {
	"gate-report.",
	"globalTypes.",
	"zn-preflight-results.",
}

local CACHE_DIR_PAT = "%." .. "cache/([%w_%-]+)"

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function stripSlash(p: string): string
	if p == "/" then
		return p
	end
	return (string.gsub(p, "/+$", ""))
end

local function physicalDir(dir: string): string?
	local r = process.exec("sh", { "-c", 'cd "$1" 2>/dev/null && pwd -P', "_", dir })
	if not r.ok then
		return nil
	end
	local out = trim(r.stdout)
	return if out ~= "" then stripSlash(out) else nil
end

-- Pure: whether `name` is a preserved runtime directory under a cache folder.
function scratch.isPreservedCacheDir(name: string): boolean
	return scratch.PRESERVED_CACHE_DIRS[name] == true
end

-- Pure: whether `name` matches an explicit sweepable scratch prefix in TMPDIR (never pickman-spec-lanes-*).
function scratch.isSweepableTmpEntry(name: string, isDir: boolean): boolean
	if name == "" or string.sub(name, 1, 19) == "pickman-spec-lanes-" then
		return false
	end
	local prefixes: { string } = if isDir then SWEEPABLE_TMP_DIR_PREFIXES else SWEEPABLE_TMP_FILE_PREFIXES
	for _, p in prefixes do
		if string.sub(name, 1, #p) == p then
			return true
		end
	end
	return false
end

-- Pure: parses strict [scratch] / dir TOML config (R1-R4). Returns (dir?, err?).
function scratch.parseScratchConfig(text: string, path: string): (string?, string?)
	local inScratch = false
	local seenDir = false
	local dirVal: string? = nil
	local lineNo = 0
	local normalized = string.gsub(text, "\r\n", "\n") .. "\n"
	for raw in string.gmatch(normalized, "([^\n]*)\n") do
		lineNo += 1
		local line = trim(raw)
		if line ~= "" and string.sub(line, 1, 1) ~= "#" then
			if string.sub(line, 1, 1) == "[" then
				local closeIdx = string.find(line, "]", 1, true)
				if not closeIdx then
					return nil, `{path}:{lineNo}: malformed section header`
				end
				local sec = trim(string.sub(line, 2, closeIdx - 1))
				local rest = trim(string.sub(line, closeIdx + 1))
				if rest ~= "" and string.sub(rest, 1, 1) ~= "#" then
					return nil, `{path}:{lineNo}: unexpected trailing text after section header`
				end
				if sec ~= "scratch" then
					return nil, `{path}:{lineNo}: unknown section [{sec}]`
				end
				inScratch = true
			else
				local eqIdx = string.find(line, "=", 1, true)
				if not eqIdx then
					return nil, `{path}:{lineNo}: malformed line (expected key = value)`
				end
				if not inScratch then
					return nil, `{path}:{lineNo}: key outside [scratch] section`
				end
				local key = trim(string.sub(line, 1, eqIdx - 1))
				if key ~= "dir" then
					return nil, `{path}:{lineNo}: unknown key "{key}" in [scratch]`
				end
				if seenDir then
					return nil, `{path}:{lineNo}: duplicate key "dir" in [scratch]`
				end
				local valPart = trim(string.sub(line, eqIdx + 1))
				local quote = string.sub(valPart, 1, 1)
				if quote == '"' then
					local chars: { string } = {}
					local escaped = false
					local closeIdx: number? = nil
					for i = 2, #valPart do
						local ch = string.sub(valPart, i, i)
						if escaped then
							if ch == "n" then
								table.insert(chars, "\n")
							elseif ch == "t" then
								table.insert(chars, "\t")
							elseif ch == "r" then
								table.insert(chars, "\r")
							elseif ch == "\\" or ch == '"' then
								table.insert(chars, ch)
							else
								return nil, `{path}:{lineNo}: invalid escape \\{ch}`
							end
							escaped = false
						elseif ch == "\\" then
							escaped = true
						elseif ch == '"' then
							closeIdx = i
							break
						else
							table.insert(chars, ch)
						end
					end
					if closeIdx == nil then
						return nil, `{path}:{lineNo}: unclosed double-quoted string`
					end
					local rest = trim(string.sub(valPart, (closeIdx :: number) + 1))
					if rest ~= "" and string.sub(rest, 1, 1) ~= "#" then
						return nil, `{path}:{lineNo}: unexpected trailing text after string value`
					end
					seenDir = true
					local decoded = table.concat(chars)
					dirVal = if decoded ~= "" then decoded else nil
				elseif quote == "'" then
					local closeIdx = string.find(valPart, "'", 2, true)
					if not closeIdx then
						return nil, `{path}:{lineNo}: unclosed single-quoted string`
					end
					local rest = trim(string.sub(valPart, closeIdx + 1))
					if rest ~= "" and string.sub(rest, 1, 1) ~= "#" then
						return nil, `{path}:{lineNo}: unexpected trailing text after string value`
					end
					seenDir = true
					local decoded = string.sub(valPart, 2, closeIdx - 1)
					dirVal = if decoded ~= "" then decoded else nil
				else
					return nil, `{path}:{lineNo}: dir value must be a quoted string`
				end
			end
		end
	end
	return dirVal, nil
end

-- Resolves effective scratch directory following R1-R5 (ZN_SCRATCH_DIR > config.toml > unset).
function scratch.resolveScratchDir(env: { [string]: string }?): (string?, string?)
	local e: { [string]: string } = env or (process.env :: any)
	local envVal = e.ZN_SCRATCH_DIR
	if envVal ~= nil then
		if envVal ~= "" then
			return envVal, nil
		end
		return nil, nil
	end
	if (e.PICKMAN_TEST_JAIL or "") ~= "" or e.PICKMAN_FENCE_SPECS == "1" then
		return nil, nil
	end
	local cfgPath: string? = nil
	if (e.XDG_CONFIG_HOME or "") ~= "" then
		cfgPath = `{stripSlash(e.XDG_CONFIG_HOME)}/zn/config.toml`
	elseif (e.HOME or "") ~= "" then
		cfgPath = `{stripSlash(e.HOME)}/.config/zn/config.toml`
	end
	if cfgPath == nil then
		return nil, nil
	end
	local cfgDir = string.match(cfgPath, "^(.*)/[^/]+$")
	if cfgDir and cfgDir ~= "" then
		if process.exec("test", { "-L", cfgDir }).ok then
			return nil, `scratch config: {cfgDir} is a symlink; refusing`
		end
		if fs.isFile(cfgDir) then
			return nil, `scratch config: {cfgDir} is not a directory; refusing`
		end
	end
	if process.exec("test", { "-L", cfgPath }).ok then
		return nil, `scratch config: {cfgPath} is a symlink; refusing`
	end
	if fs.isDir(cfgPath) then
		return nil, `scratch config: {cfgPath} is a directory; refusing`
	end
	if not fs.isFile(cfgPath) then
		if process.exec("test", { "-e", cfgPath }).ok then
			return nil, `scratch config: {cfgPath} is not a regular file; refusing`
		end
		return nil, nil
	end
	local ok, text = pcall(fs.readFile, cfgPath)
	if not ok or type(text) ~= "string" then
		return nil, `scratch config: cannot read {cfgPath}`
	end
	return scratch.parseScratchConfig(text, cfgPath)
end

-- Pure: validates a physically resolved scratch path against physically resolved protected roots.
function scratch.validateScratchPath(phys: string, physRoots: { string }): string?
	local clean = stripSlash(phys)
	if clean == "" or string.sub(clean, 1, 1) ~= "/" then
		return `ZN_SCRATCH_DIR: must be an absolute path (got "{phys}")`
	end
	if clean == "/" then
		return "ZN_SCRATCH_DIR: must not resolve to /"
	end
	for _, rawRoot in physRoots do
		if rawRoot ~= "" then
			local r = stripSlash(rawRoot)
			if
				clean == r
				or string.sub(clean, 1, #r + 1) == r .. "/"
				or string.sub(r, 1, #clean + 1) == clean .. "/"
			then
				return `ZN_SCRATCH_DIR: "{clean}" overlaps protected root "{r}"; refusing`
			end
		end
	end
	return nil
end

local ATOMIC_TOUCH = [[
use strict; use warnings;
use Fcntl qw(O_WRONLY O_CREAT O_EXCL O_NOFOLLOW);
my ($dir, $dest) = @ARGV;
my @c = ("a".."z", "0".."9");
my ($tmp, $fh);
for (1..8) {
  my $cand = "$dir/.metadata_never_index.zn-tmp.$$." . join("", map { $c[rand @c] } 1..6);
  if (sysopen($fh, $cand, O_WRONLY|O_CREAT|O_EXCL|O_NOFOLLOW, 0644)) { $tmp = $cand; last; }
  die "create: $!\n" unless $!{EEXIST};
}
die "no free temp name\n" unless defined $tmp;
close $fh or do { unlink $tmp; die "close: $!\n" };
chmod 0644, $tmp;
rename($tmp, $dest) or do { unlink $tmp; die "rename: $!\n" };
]]

-- Stamps `dir` with .metadata_never_index and macOS backup-exclusion xattr without following symlinks.
function scratch.stampNoIndex(dir: string): (boolean, string?)
	if dir == "" then
		return false, "stampNoIndex: empty directory path"
	end
	local clean = stripSlash(dir)
	if process.exec("test", { "-L", clean }).ok or not fs.isDir(clean) then
		return false, `stampNoIndex: {clean} is not a plain directory (symlink or missing); refusing`
	end
	local marker = `{clean}/.metadata_never_index`
	local isSym = process.exec("test", { "-L", marker }).ok
	if not isSym and fs.isDir(marker) then
		return false, `stampNoIndex: {marker} is a directory; refusing`
	end
	if isSym or not fs.isFile(marker) then
		local r = process.exec("perl", { "-e", ATOMIC_TOUCH, clean, marker })
		if not r.ok then
			return false, `stampNoIndex: {trim(r.stderr)}`
		end
	end
	if process.os == "macos" then
		local probe = process.exec("xattr", { "-s", "-p", BACKUP_ATTR, clean })
		if not probe.ok then
			local set = process.exec("xattr", { "-s", "-wx", BACKUP_ATTR, BACKUP_HEX, clean })
			if not set.ok then
				local lower = string.lower(set.stderr)
				if
					string.find(lower, "operation not supported", 1, true)
					or string.find(lower, "not supported", 1, true)
				then
					return true, nil
				end
				return false, `stampNoIndex: xattr failed on {clean}: {trim(set.stderr)}`
			end
		end
	end
	return true, nil
end

-- Validates raw ZN_SCRATCH_DIR against protected roots (resolving both to physical paths).
-- Returns (nil, nil) when unset/empty, (phys, nil) when valid, or (nil, errMsg) when invalid.
function scratch.validateScratchDir(raw: string?, roots: { string }): (string?, string?)
	if raw == nil or raw == "" then
		return nil, nil
	end
	if string.sub(raw, 1, 1) ~= "/" then
		return nil, `ZN_SCRATCH_DIR: must be an absolute path (got "{raw}")`
	end
	local clean = stripSlash(raw)
	if process.exec("test", { "-L", clean }).ok then
		return nil, `ZN_SCRATCH_DIR: must not be a symlink (got "{raw}")`
	end
	if not fs.isDir(clean) then
		return nil, `ZN_SCRATCH_DIR: directory does not exist (got "{raw}")`
	end
	local phys = physicalDir(clean)
	if not phys then
		return nil, `ZN_SCRATCH_DIR: cannot resolve physical path for "{raw}"`
	end
	local physRoots: { string } = {}
	for _, r in roots do
		if r ~= "" then
			local pr = physicalDir(r)
			table.insert(physRoots, pr or stripSlash(r))
		end
	end
	local pathErr = scratch.validateScratchPath(phys, physRoots)
	if pathErr then
		return nil, pathErr
	end
	for _, sub in { "tmp", "go-build" } do
		local subPath = `{phys}/{sub}`
		if process.exec("test", { "-L", subPath }).ok or fs.isFile(subPath) then
			return nil,
				`ZN_SCRATCH_DIR: {subPath} must be a plain directory (not a symlink or file); refusing`
		end
	end
	return phys, nil
end

local HAS_NO_LOG = [[
use strict; use warnings;
my $cur = shift;
$cur =~ s{/+$}{} if $cur ne "/";
my @st0 = stat($cur) or exit 1;
my $dev = $st0[0];
for (1..128) {
  my @st = stat($cur) or exit 1;
  exit 1 if $st[0] != $dev;
  exit 0 if -e "$cur/.fseventsd/no_log";
  last if $cur eq "/";
  my $parent = $cur;
  $parent =~ s{/[^/]+$}{};
  $parent = "/" if $parent eq "";
  last if $parent eq $cur;
  $cur = $parent;
}
exit 1;
]]

-- Walks parent directories on the same filesystem device to detect .fseventsd/no_log.
function scratch.hasNoLog(phys: string): boolean
	if phys == "" or not fs.isDir(phys) then
		return false
	end
	return process.exec("perl", { "-e", HAS_NO_LOG, phys }).ok
end

-- Writes `<dir>/.zn-owner` atomically as `<pid> <startId>\n` when both are non-empty.
function scratch.writeOwner(dir: string, pid: string, startId: string?)
	if dir == "" or pid == "" or startId == nil or startId == "" then
		return
	end
	local path = `{dir}/.zn-owner`
	local temp = `{path}.part-{pid}`
	if pcall(fs.writeFile, temp, `{pid} {startId}\n`) then
		if not pcall(fs.move, temp, path, true) then
			pcall(fs.removeFile, temp)
		end
	end
end

-- Reads unique trimmed non-empty directory paths recorded in a per-spec fixture manifest file.
function scratch.readManifest(manifestPath: string): { string }
	local out: { string } = {}
	if manifestPath == "" or not fs.isFile(manifestPath) then
		return out
	end
	local ok, text = pcall(fs.readFile, manifestPath)
	if not ok or type(text) ~= "string" then
		return out
	end
	local seen: { [string]: boolean } = {}
	for line in string.gmatch(text, "[^\n]+") do
		local p = stripSlash(trim(line))
		if p ~= "" and not seen[p] then
			seen[p] = true
			table.insert(out, p)
		end
	end
	return out
end

-- Extracts unique literal cache subdir names mentioned in a spec file.
function scratch.literalCacheDirs(specPath: string): { string }
	local out: { string } = {}
	if specPath == "" or not fs.isFile(specPath) then
		return out
	end
	local ok, text = pcall(fs.readFile, specPath)
	if not ok or type(text) ~= "string" then
		return out
	end
	local seen: { [string]: boolean } = {}
	for name in string.gmatch(text, CACHE_DIR_PAT) do
		if not seen[name] then
			seen[name] = true
			table.insert(out, name)
		end
	end
	return out
end

local function removePlainDir(path: string)
	if process.exec("test", { "-L", path }).ok or not fs.isDir(path) then
		return
	end
	pcall(process.exec, "chmod", { "-R", "u+w", path })
	pcall(fs.removeDir, path)
end

-- Deletes passing spec fixture subdirectories under cacheDir (preserving runtime dirs and fixture-templates).
function scratch.cleanupSpecFixtures(cacheDir: string, specPath: string, manifestPath: string?)
	local cleanCache = stripSlash(cacheDir)
	if cleanCache == "" or process.exec("test", { "-L", cleanCache }).ok or not fs.isDir(cleanCache) then
		if manifestPath then
			pcall(fs.removeFile, manifestPath)
		end
		return
	end
	local physCache = physicalDir(cleanCache) or cleanCache
	local targets: { [string]: boolean } = {}
	for _, name in scratch.literalCacheDirs(specPath) do
		if not scratch.PRESERVED_CACHE_DIRS[name] and name ~= "fixture-templates" and name ~= "tests-run" then
			targets[`{cleanCache}/{name}`] = true
		end
	end
	if manifestPath then
		for _, entry in scratch.readManifest(manifestPath) do
			local rel: string? = nil
			if string.sub(entry, 1, #cleanCache + 1) == cleanCache .. "/" then
				rel = string.sub(entry, #cleanCache + 2)
			elseif string.sub(entry, 1, #physCache + 1) == physCache .. "/" then
				rel = string.sub(entry, #physCache + 2)
			end
			if rel and rel ~= "" then
				local segs = string.split(rel, "/")
				local first = segs[1]
				local bad = first == "" or first == "." or first == ".."
				for _, s in segs do
					if s == "" or s == "." or s == ".." then
						bad = true
					end
				end
				if
					not bad
					and not scratch.PRESERVED_CACHE_DIRS[first]
					and first ~= "fixture-templates"
					and first ~= "tests-run"
				then
					targets[`{cleanCache}/{rel}`] = true
				end
			end
		end
		pcall(fs.removeFile, manifestPath)
	end
	for path in targets do
		removePlainDir(path)
	end
end

-- End-of-run sweep: deletes all remaining plain fixture subdirectories (including fixture-templates) in cacheDir.
-- Never touches symlinks, regular files, or PRESERVED_CACHE_DIRS.
function scratch.sweepCacheFixtures(cacheDir: string)
	local clean = stripSlash(cacheDir)
	if clean == "" or process.exec("test", { "-L", clean }).ok or not fs.isDir(clean) then
		return
	end
	local ok, entries = pcall(fs.readDir, clean)
	if not ok or type(entries) ~= "table" then
		return
	end
	for _, name in entries :: { string } do
		local keepCheck = process.env.ZN_AC_RUNNING == "1"
			and string.match(name, "^[fdc]%d%d%d%d%-check$") ~= nil
		if not scratch.PRESERVED_CACHE_DIRS[name] and not keepCheck then
			local full = `{clean}/{name}`
			if not process.exec("test", { "-L", full }).ok and fs.isDir(full) then
				removePlainDir(full)
			end
		end
	end
end

local SWEEP_TMP = [[
use strict; use warnings;
use Cwd qw(realpath);
use Errno qw(EPERM);
use File::Path qw(remove_tree);
my ($base, $keep) = @ARGV;
exit 0 if !defined($base) || $base eq "" || $base eq "/" || -l $base || !-d $base;
my $keep_phys = (defined($keep) && $keep ne "") ? realpath($keep) : undef;
my $max_age = 3600;
if (defined($ENV{ZN_TMP_SWEEP_AGE}) && $ENV{ZN_TMP_SWEEP_AGE} =~ /^\d+$/) {
  $max_age = int($ENV{ZN_TMP_SWEEP_AGE});
}
sub start_id {
  my ($pid) = @_;
  return undef unless defined $pid && $pid =~ /^\d+$/;
  if ($^O eq "darwin") {
    my $mib = pack("i4", 1, 14, 1, $pid);
    my $buf = "\0" x 4096;
    my $len = pack("Q", length $buf);
    return undef unless syscall(202, $mib, 4, $buf, $len, 0, 0) == 0 && unpack("Q", $len) > 0;
    my ($sec, $usec) = unpack("q l", $buf);
    return undef unless $sec > 0;
    return "$sec.$usec";
  }
  if ($^O eq "linux") {
    open(my $b, "<", "/proc/sys/kernel/random/boot_id") or return undef;
    my $boot = <$b>; close $b; chomp $boot;
    open(my $sf, "<", "/proc/$pid/stat") or return undef;
    my $line = <$sf>; close $sf;
    return undef unless defined $line && $line =~ s/^.*\)\s+//s;
    my $ticks = (split /\s+/, $line)[19];
    return undef unless $boot ne "" && defined $ticks && $ticks =~ /^\d+$/;
    return "$boot:$ticks";
  }
  return undef;
}
opendir(my $dh, $base) or exit 0;
my @names = readdir($dh);
closedir($dh);
my $now = time();
for my $name (@names) {
  next if $name eq "." || $name eq "..";
  next if $name =~ /^pickman-spec-lanes-/;
  my $full = "$base/$name";
  next if defined($keep) && $keep ne "" && $full eq $keep;
  if (defined $keep_phys) {
    my $fp = realpath($full);
    next if defined($fp) && $fp eq $keep_phys;
  }
  my @st = lstat($full) or next;
  next if -l _;
  next if $st[4] != $<;
  if (-d _) {
    next unless $name =~ /^(?:pickman-run\.|pickman-guard\.|pickman-jail-probe-|zn-decoy-|zn-home-|zn-parity\.|znbuild-ref\.|check-build\.|par\.)/;
    my $owner_file = "$full/.zn-owner";
    my $decided = 0;
    my $should_del = 0;
    if (-f $owner_file && !-l $owner_file) {
      if (open(my $of, "<", $owner_file)) {
        local $/;
        my $txt = <$of>;
        close $of;
        if (defined($txt) && $txt =~ /^\s*(\d+)\s+(\S+)\s*$/) {
          $decided = 1;
          my ($pid, $rec) = ($1, $2);
          my $sig_ok = kill(0, $pid);
          my $eperm = (!$sig_ok && $!{EPERM});
          my $cur = start_id($pid);
          my $alive = $sig_ok || $eperm || defined($cur);
          if (!$alive || (defined($cur) && $cur ne $rec)) {
            $should_del = 1;
          }
        }
      }
    }
    if (!$decided) {
      my $age = $now - $st[9];
      my $floor = ($name =~ /^(?:pickman-run\.|pickman-guard\.)/) ? ($max_age < 5 ? 5 : $max_age) : $max_age;
      $should_del = 1 if $age >= $floor;
    }
    if ($should_del) {
      remove_tree($full, { error => \my $err });
    }
  } elsif (-f _) {
    next unless $name =~ /^(?:gate-report\.|globalTypes\.|zn-preflight-results\.)/;
    if (($now - $st[9]) >= $max_age) {
      unlink($full);
    }
  }
}
]]

-- Sweeps dead-owner and stale leaked pickman/zn scratch entries in tmpBase (never pickman-spec-lanes-*).
function scratch.sweepTmpDir(tmpBase: string, keepPath: string?)
	local clean = stripSlash(tmpBase)
	if clean == "" or clean == "/" or process.exec("test", { "-L", clean }).ok or not fs.isDir(clean) then
		return
	end
	pcall(process.exec, "perl", { "-e", SWEEP_TMP, clean, keepPath or "" })
end

return scratch
