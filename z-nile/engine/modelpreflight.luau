--!strict
-- Live CLI model catalog preflight (`./zn doctor --models`, `./zn dispatch`, `./zn idea`, c0494).
-- Pure parser, configured-model extractor, matcher, replacement ranker, and evaluator over texts
-- and `.models.toml` layers; thin edge probing runs live CLI catalog commands directly with zero
-- caching and bounded process-group timeouts, failing closed on any error.
local ledger = require("./ledger")
local models = require("./models")
local process = require("@lune/process")
local serde = require("@lune/serde")

local modelpreflight = {}

export type ConfiguredEntry = {
	cli: string,
	key: string,
	model: string,
	effort: string?,
}

export type CatalogCommand = {
	cli: string,
	args: { string },
	label: string,
}

export type MissingEntry = {
	key: string,
	model: string,
	expectedId: string,
	replacements: { string },
}

export type CliCheck = {
	cli: string,
	status: "ok" | "warn" | "fail",
	detail: string,
	missing: { MissingEntry },
	available: { string },
	configuredCount: number,
}

export type ProbeResult = {
	ok: boolean,
	stdout: string,
	stderr: string,
	code: number,
	timedOut: boolean?,
	guardError: string?,
}

modelpreflight.TIMEOUT_SECONDS = 15

-- The live model catalog command for each CLI that provides one non-interactively (`claude` has
-- none: `claude models` opens an interactive session).
modelpreflight.CATALOG_COMMANDS = {
	agy = { cli = "agy", args = { "models" }, label = "agy models" },
	grok = { cli = "grok", args = { "models" }, label = "grok models" },
	agent = { cli = "agent", args = { "models" }, label = "agent models" },
	kimi = { cli = "kimi", args = { "provider", "list", "--json" }, label = "kimi provider list --json" },
} :: { [string]: CatalogCommand }

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function firstLine(s: string): string
	local t = trim(s)
	return string.match(t, "^([^\n]+)") or t
end

local function hasXhigh(id: string): boolean
	local lower = string.lower(id)
	return models.identity(id).effort == "xhigh" or string.find(lower, "xhigh", 1, true) ~= nil
end

-- Parses the stdout of `<cli>`'s catalog command into sorted, deduplicated model IDs, or returns
-- `({}, err)` when the output cannot be parsed or yields zero models. Pure.
function modelpreflight.parseCatalog(cli: string, stdout: string): ({ string }, string?)
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	local function add(id: string?)
		if id ~= nil and id ~= "" and ledger.isModel(id) and not seen[id] then
			seen[id] = true
			table.insert(out, id)
		end
	end

	if cli == "kimi" then
		local ok, decoded = pcall(function(): any
			return serde.decode("json", stdout)
		end)
		if not ok or type(decoded) ~= "table" or type((decoded :: { [string]: any }).models) ~= "table" then
			return {}, "invalid JSON or missing models map"
		end
		for rawKey in (decoded :: { [string]: any }).models :: { [string]: any } do
			if type(rawKey) == "string" then
				local norm = if string.sub(rawKey, 1, 10) == "kimi-code/"
					then "kimi-code-" .. string.sub(rawKey, 11)
					else rawKey
				add(norm)
			end
		end
	elseif cli == "agy" or cli == "grok" or cli == "agent" then
		for rawLine in string.gmatch(stdout .. "\n", "(.-)\n") do
			local clean = (string.gsub(rawLine, "\r+$", ""))
			local line = string.match(clean, "([^\r]*)$") or clean
			line = (string.gsub(line, "%s+$", ""))
			if line == "" then
				continue
			end
			if cli == "agy" then
				local id = string.match(line, "^(%S+)\t") or string.match(line, "^(%S+)  +")
				add(id)
			elseif cli == "grok" then
				local id = string.match(line, "^%s+[%-%*] (%S+)")
				add(id)
			elseif cli == "agent" then
				local id = string.match(line, "^(%S+) %- ")
				if id == nil then
					id = string.match(line, "^%s+[%-%*] (%S+)")
					if id == "auto" or id == "default" then
						id = nil
					end
				end
				add(id)
			end
		end
	else
		return {}, `unsupported catalog CLI {cli}`
	end

	table.sort(out)
	if #out == 0 then
		return {}, "returned no models"
	end
	return out, nil
end

-- Collects every configured model entry from merged `.models.toml` layers (optionally filtered to
-- one CLI), sorted deterministically by `(cli, key)`. Pure.
function modelpreflight.configuredEntries(layers: { models.Layer }, cliFilter: string?): { ConfiguredEntry }
	local cfg: any = models.config(layers)
	local entries: { ConfiguredEntry } = {}

	local function pushSetting(cli: string, key: string, s: models.Setting)
		if s.model ~= nil then
			table.insert(entries, {
				cli = cli,
				key = key,
				model = s.model :: string,
				effort = s.effort,
			})
		end
		if s.rest ~= nil then
			for i, extra in s.rest :: { models.Setting } do
				if extra.model ~= nil then
					table.insert(entries, {
						cli = cli,
						key = `{key}[{i + 1}]`,
						model = extra.model :: string,
						effort = extra.effort,
					})
				end
			end
		end
	end

	if not cfg.legacy then
		for _, cli in models.CLIS do
			if cliFilter ~= nil and cli ~= cliFilter then
				continue
			end
			local def = cfg.clis[cli]
			if def ~= nil then
				if def.aliases ~= nil then
					for _, alias in models.ALIASES do
						local s = def.aliases[alias]
						if s ~= nil then
							pushSetting(cli, `[clis.{cli}].{alias}`, s)
						end
					end
				end
				if def.review ~= nil then
					for _, alias in models.ALIASES do
						local rs = def.review[alias]
						if rs ~= nil then
							pushSetting(cli, `[clis.{cli}.review].{alias}`, rs)
						end
					end
				end
				if def.models ~= nil then
					for i, m in def.models :: { string } do
						table.insert(entries, {
							cli = cli,
							key = `[clis.{cli}].models[{i}]`,
							model = m,
							effort = nil,
						})
					end
				end
			end
		end
		-- Direct-model settings in [activities.<act>].<lvl>
		for _, act in models.ACTIVITIES do
			local aDef = cfg.activities[act]
			if aDef ~= nil and aDef.settings ~= nil then
				for _, lvl in models.levelsOf(act) do
					local s = aDef.settings[lvl]
					if s ~= nil and s.model ~= nil then
						for _, cli in models.CLIS do
							if cliFilter ~= nil and cli ~= cliFilter then
								continue
							end
							if cfg.clis[cli] ~= nil then
								local okSpec = models.resolveActivity(
									layers,
									cli,
									act,
									(if lvl == "all" then "normal" else lvl) :: any
								)
								if okSpec ~= nil and okSpec.model == s.model then
									pushSetting(cli, `[activities.{act}].{lvl}`, s)
								end
							end
						end
					end
				end
			end
		end
	else
		local roles: { [string]: { [string]: any } } = {}
		local fallbacks: { [string]: { [string]: any } } = {}
		for _, layer in layers do
			for rName, fields in layer.roles do
				roles[rName] = roles[rName] or {}
				for k, v in fields do
					roles[rName][k] = v
				end
			end
			for fbCli, fields in layer.fallbacks do
				fallbacks[fbCli] = fallbacks[fbCli] or {}
				for k, v in fields do
					fallbacks[fbCli][k] = v
				end
			end
		end
		local roleNames: { string } = {}
		for rName in roles do
			table.insert(roleNames, rName)
		end
		table.sort(roleNames)
		for _, rName in roleNames do
			local r = roles[rName]
			if
				type(r.cli) == "string"
				and type(r.model) == "string"
				and (cliFilter == nil or r.cli == cliFilter)
			then
				table.insert(entries, {
					cli = r.cli,
					key = `[roles.{rName}].model`,
					model = r.model,
					effort = if type(r.effort) == "string" then r.effort else nil,
				})
			end
		end
		local fbClis: { string } = {}
		for fbCli in fallbacks do
			table.insert(fbClis, fbCli)
		end
		table.sort(fbClis)
		for _, fbCli in fbClis do
			local fb = fallbacks[fbCli]
			if type(fb.model) == "string" and (cliFilter == nil or fbCli == cliFilter) then
				table.insert(entries, {
					cli = fbCli,
					key = `[fallback.{fbCli}].model`,
					model = fb.model,
					effort = nil,
				})
			end
		end
	end

	table.sort(entries, function(a, b)
		if a.cli ~= b.cli then
			return a.cli < b.cli
		end
		return a.key < b.key
	end)
	return entries
end

-- Whether `entry` is present in `catalogSet`, returning `(found, lookedUpId)`. Pure.
function modelpreflight.matchesCatalog(
	cli: string,
	entry: ConfiguredEntry,
	catalogSet: { [string]: boolean }
): (boolean, string)
	if cli == "agent" then
		if entry.effort ~= nil and entry.effort ~= "" then
			local combined = `{entry.model}-{entry.effort}`
			if catalogSet[combined] or catalogSet[entry.model] then
				return true, combined
			end
			return false, combined
		end
		if catalogSet[entry.model] then
			return true, entry.model
		end
		local wantFamily = string.lower(entry.model)
		for cid in catalogSet do
			if models.identity(cid).family == wantFamily then
				return true, entry.model
			end
		end
		return false, entry.model
	end
	return catalogSet[entry.model] == true, entry.model
end

-- Ranks available replacement IDs from `catalogIds` deterministically: same family first, then same
-- provider prefix + same effort, then same prefix, then remaining IDs; non-`xhigh` before `xhigh`.
function modelpreflight.suggestReplacements(
	missingId: string,
	catalogIds: { string },
	limit: number?
): { string }
	local cap = limit or 8
	local wantIdent = models.identity(missingId)
	local wantPrefix = string.match(string.lower(missingId), "^([a-z0-9]+)%-")

	type Candidate = { id: string, tier: number, xhigh: number }
	local cands: { Candidate } = {}
	for _, cid in catalogIds do
		if cid == "auto" then
			continue
		end
		local ident = models.identity(cid)
		local prefix = string.match(string.lower(cid), "^([a-z0-9]+)%-")
		local tier = 4
		if ident.family == wantIdent.family then
			tier = 1
		elseif
			wantPrefix ~= nil
			and prefix == wantPrefix
			and wantIdent.effort ~= nil
			and ident.effort == wantIdent.effort
		then
			tier = 2
		elseif wantPrefix ~= nil and prefix == wantPrefix then
			tier = 3
		end
		table.insert(cands, { id = cid, tier = tier, xhigh = if hasXhigh(cid) then 1 else 0 })
	end
	table.sort(cands, function(a, b)
		if a.tier ~= b.tier then
			return a.tier < b.tier
		end
		if a.xhigh ~= b.xhigh then
			return a.xhigh < b.xhigh
		end
		return a.id < b.id
	end)
	local out: { string } = {}
	for i = 1, math.min(cap, #cands) do
		table.insert(out, cands[i].id)
	end
	return out
end

-- Evaluates one CLI against its configured entries and live catalog probe result. Pure.
function modelpreflight.evaluateCli(
	cli: string,
	entries: { ConfiguredEntry },
	installed: boolean,
	probe: ProbeResult?
): CliCheck
	if not installed then
		return {
			cli = cli,
			status = "warn",
			detail = `{cli} not installed on PATH (skipped)`,
			missing = {},
			available = {},
			configuredCount = #entries,
		}
	end
	local cmd = modelpreflight.CATALOG_COMMANDS[cli]
	if cmd == nil then
		return {
			cli = cli,
			status = "warn",
			detail = `{cli} has no live model catalog command (skipped)`,
			missing = {},
			available = {},
			configuredCount = #entries,
		}
	end
	if probe == nil then
		return {
			cli = cli,
			status = "fail",
			detail = `live model catalog for {cli} was not probed`,
			missing = {},
			available = {},
			configuredCount = #entries,
		}
	end
	local p = probe :: ProbeResult
	if p.guardError ~= nil then
		return {
			cli = cli,
			status = "fail",
			detail = p.guardError,
			missing = {},
			available = {},
			configuredCount = #entries,
		}
	end
	if p.timedOut then
		return {
			cli = cli,
			status = "fail",
			detail = `{cmd.label} timed out after {modelpreflight.TIMEOUT_SECONDS}s`,
			missing = {},
			available = {},
			configuredCount = #entries,
		}
	end
	if not p.ok then
		local reason = firstLine(p.stderr)
		if reason == "" then
			reason = `exit {p.code}`
		end
		return {
			cli = cli,
			status = "fail",
			detail = `{cmd.label} failed ({reason})`,
			missing = {},
			available = {},
			configuredCount = #entries,
		}
	end
	local catalogIds, parseErr = modelpreflight.parseCatalog(cli, p.stdout)
	if parseErr ~= nil then
		return {
			cli = cli,
			status = "fail",
			detail = `{cmd.label} could not be parsed ({parseErr})`,
			missing = {},
			available = {},
			configuredCount = #entries,
		}
	end
	local catalogSet: { [string]: boolean } = {}
	for _, cid in catalogIds do
		catalogSet[cid] = true
	end
	local missing: { MissingEntry } = {}
	for _, entry in entries do
		local found, expectedId = modelpreflight.matchesCatalog(cli, entry, catalogSet)
		if not found then
			table.insert(missing, {
				key = entry.key,
				model = entry.model,
				expectedId = expectedId,
				replacements = modelpreflight.suggestReplacements(expectedId, catalogIds, 8),
			})
		end
	end
	if #missing == 0 then
		return {
			cli = cli,
			status = "ok",
			detail = `all {#entries} configured models present in live {cmd.label} catalog ({#catalogIds} available)`,
			missing = {},
			available = catalogIds,
			configuredCount = #entries,
		}
	end
	local parts: { string } = {}
	for _, m in missing do
		local avail = if #m.replacements > 0 then table.concat(m.replacements, ", ") else "none"
		table.insert(parts, `{m.key}={m.model} (available: {avail})`)
	end
	return {
		cli = cli,
		status = "fail",
		detail = `stale .models.toml keys not in live {cmd.label}: {table.concat(parts, "; ")}`,
		missing = missing,
		available = catalogIds,
		configuredCount = #entries,
	}
end

-- Formats a preflight refusal for `./zn dispatch` or `./zn idea`, or returns nil if not failed.
function modelpreflight.formatRefusal(command: string, check: CliCheck): string?
	if check.status ~= "fail" then
		return nil
	end
	return `{command}: live model preflight failed for {check.cli}: {check.detail}`
end

-- Thin edge: resolves the physical path of `name` on `path`, or nil.
function modelpreflight.resolveBin(name: string, path: string): string?
	local r = process.exec("sh", { "-c", 'command -v "$1"', "_", name }, { env = { PATH = path } })
	if not r.ok or trim(r.stdout) == "" then
		return nil
	end
	local found = trim(r.stdout)
	local real = process.exec("perl", { "-MCwd", "-e", "print Cwd::realpath($ARGV[0])", found })
	return if real.ok and real.stdout ~= "" then real.stdout else found
end

local TIMEOUT_PERL = [[
use strict;
use warnings;
use POSIX qw(setpgid getpgrp WNOHANG);
use Time::HiRes qw(time);
my $t = shift @ARGV;
my $origppid = getppid();
my $deadline = time + $t;
$SIG{CHLD} = 'DEFAULT';
pipe(my $r, my $w) or die "pipe: $!";
my $pid = fork();
die "fork: $!" unless defined $pid;
if ($pid == 0) {
  setpgid(0, 0);
  my $wd = fork();
  die "fork: $!" unless defined $wd;
  if ($wd == 0) {
    close $w;
    $SIG{$_} = 'IGNORE' for qw(INT TERM HUP);
    open STDIN, '<', '/dev/null';
    open STDOUT, '>', '/dev/null';
    open STDERR, '>', '/dev/null';
    my $left = $deadline + 2 - time;
    $left = 0 if $left < 0;
    my $rin = '';
    vec($rin, fileno($r), 1) = 1;
    select(my $rout = $rin, undef, undef, $left);
    kill 'TERM', -getpgrp();
    select(undef, undef, undef, 0.2);
    kill 'KILL', -getpgrp();
    exit 0;
  }
  close $r;
  close $w;
  $ENV{ZN_BOUNDED_DEADLINE} = int($deadline + 1);
  exec { $ARGV[0] } @ARGV or do { print STDERR "exec failed: $!\n"; exit 127 };
}
close $r;
setpgid($pid, $pid);
my ($timedout, $signalled, $orphaned, $stopping, $killed) = (0, 0, 0, 0, 0);
my $stop = sub { $stopping ||= time; kill 'TERM', -$pid };
for my $s (qw(INT TERM HUP)) {
  $SIG{$s} = sub {
    $signalled = $s eq 'INT' ? 2 : $s eq 'HUP' ? 1 : 15;
    $stop->();
  };
}
my $st = 0;
for (;;) {
  my $got = waitpid($pid, WNOHANG);
  if ($got == $pid || $got == -1) {
    $st = $?;
    last;
  }
  if (!$stopping) {
    if (time >= $deadline) {
      $timedout = 1;
      $stop->();
    } elsif (getppid() != $origppid) {
      $orphaned = 1;
      $stop->();
    }
  }
  if ($stopping && !$killed && time - $stopping >= 0.2) {
    kill 'KILL', -$pid;
    $killed = 1;
  }
  select(undef, undef, undef, 0.05);
}
kill 'KILL', -$pid;
close $w;
exit 124 if $timedout;
exit 128 + $signalled if $signalled;
exit 123 if $orphaned;
exit(($st & 127) ? 128 + ($st & 127) : ($st >> 8));
]]
modelpreflight.TIMEOUT_PERL = TIMEOUT_PERL

-- Thin edge: queries the live CLI catalog command with zero caching, bounded by a process-group
-- timeout. Never writes any file or caches results.
function modelpreflight.probeCli(
	cli: string,
	bin: string,
	path: string,
	guard: ((string) -> string?)?,
	timeoutSeconds: number?
): ProbeResult
	if guard ~= nil then
		local why = guard(bin)
		if why ~= nil then
			return { ok = false, stdout = "", stderr = "", code = 1, guardError = why }
		end
	end
	local cmd = modelpreflight.CATALOG_COMMANDS[cli]
	if cmd == nil then
		return { ok = false, stdout = "", stderr = `no catalog command for {cli}`, code = 1 }
	end
	local secs = timeoutSeconds or modelpreflight.TIMEOUT_SECONDS
	local argv: { string } = { "-e", TIMEOUT_PERL, tostring(secs), bin }
	for _, a in cmd.args do
		table.insert(argv, a)
	end
	local env: { [string]: string } = table.clone(process.env) :: any
	env.PATH = path
	local r = process.exec("perl", argv, { env = env })
	return {
		ok = r.ok,
		stdout = r.stdout,
		stderr = r.stderr,
		code = r.code,
		timedOut = r.code == 124,
	}
end

-- Thin edge: runs live model preflight for one installed CLI against merged `.models.toml` layers.
function modelpreflight.preflightCli(
	cli: string,
	bin: string,
	layers: { models.Layer },
	path: string,
	guard: ((string) -> string?)?
): CliCheck
	local entries = modelpreflight.configuredEntries(layers, cli)
	if modelpreflight.CATALOG_COMMANDS[cli] == nil then
		return modelpreflight.evaluateCli(cli, entries, true, nil)
	end
	local probe = modelpreflight.probeCli(cli, bin, path, guard)
	return modelpreflight.evaluateCli(cli, entries, true, probe)
end

return modelpreflight
