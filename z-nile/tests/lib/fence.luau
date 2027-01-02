--!strict
-- The spec runner's guard for the repository it runs in (zz-test skill, "Specs never touch the real
-- repository"). tests/run calls `fence.enter()` right after its AC_LIST refusal.
--
-- A top-level run (no valid PICKMAN_TEST_FENCE for this checkout):
--   1. takes this checkout's lock, .cache/tests-run.lock, so two runs never share the .cache fixtures;
--   2. snapshots what no check may change (see `snapshot`);
--   3. re-runs itself under z-nile/lib/fence.sh's guards (git fenced inside .cache, inherited repository
--      overrides unset, ref updates in the real repository refused, no pushes into it), with the marker;
--   4. snapshots again, releases the lock, and fails the run if anything a check must not change did.
-- A run with a valid marker (a worker, or a run started from inside a run) is already guarded: it only
-- records its pid in the lock, so the lock stays held while any guarded process lives.
local fs = require("@lune/fs")
local process = require("@lune/process")
local stdio = require("@lune/stdio")
local task = require("@lune/task")
local okScratch, scratchMod = pcall(function(): any
	return require("./scratch")
end)
local scratch: any = if okScratch then scratchMod else nil
local okTestpool, testpoolMod = pcall(function(): any
	return require("./testpool")
end)
local testpool: any = if okTestpool then testpoolMod else nil

local fence = {}

local MARKER = "PICKMAN_TEST_FENCE"
-- The repository root: three folders above this file (z-nile/tests/lib/). A run starts in a project's home inside it
-- (pickman/, z-nile/, c0120); the guards' shell half is always the root's z-nile/lib/fence.sh.
-- a path with its `.` and `..` segments resolved (`lune run ../z-nile/tests/run` keeps them in debug.info, code review
-- 004 F6)
local function normalize(path: string): string
	local out: { string } = {}
	for seg in string.gmatch(path, "[^/]+") do
		if seg == ".." and #out > 0 and out[#out] ~= ".." then
			table.remove(out)
		elseif seg ~= "." then
			table.insert(out, seg)
		end
	end
	return (if string.sub(path, 1, 1) == "/" then "/" else "") .. table.concat(out, "/")
end
fence.normalize = normalize
local ROOT = string.match(normalize(debug.info(1, "s")), "^(.*)/[^/]+/[^/]+/[^/]+/[^/]+$") or "." -- z-nile/tests/lib/<file>

-- Every project's home (a folder name, or "." for an optional root catch-all project, f0490), from fence.sh's
-- pickman_fence_homes: the registry's homes, or in a copy with no engine or registry the top folders holding a
-- .tracker/ or .trackers/<name>. Nil when it names none (a copy with neither).
-- The registry is read by Go `./zn roots` (c0524), which records itself in ZN_SPEC_TRACE: the harness's own read is no
-- spec's, so it runs with the variable empty.
function fence.homes(): { string }?
	local r = process.exec(
		"bash",
		{ "-c", '. "$1/z-nile/lib/fence.sh" && pickman_fence_homes "$1"', "_", ROOT },
		{ env = { ZN_SPEC_TRACE = "" } }
	)
	if not r.ok then
		stdio.ewrite(`tests/run: cannot read {ROOT}'s homes: {r.stderr}refusing. Stop and report this.\n`)
		process.exit(1)
	end
	local out: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		table.insert(out, line)
	end
	return if #out > 0 then out else nil
end
local DEFAULT_WAIT_SECONDS = 240
local UNOWNED_SECONDS = 2
local FIXTURE_EMAIL = "@example.invalid" -- every fixture commits as <name>@example.invalid
-- inherited repository overrides that would point git (and so every fixture) at another repository
local OVERRIDES = {
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_INDEX_FILE",
	"GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_NAMESPACE",
	"GIT_PREFIX",
	"GIT_CONFIG_PARAMETERS",
	"GIT_CONFIG_COUNT",
	-- and, for the guards' own reads only, the ceiling: from a project home an inherited ceiling at the checkout's
	-- root would hide the repository they protect (code review 002 F1). The specs keep theirs.
	"GIT_CEILING_DIRECTORIES",
}

-- d0298: what `./zn dispatch` gives a model step (dispatcher.luau's step environment, credential.agentEnv, adapters.STEP_ENV) and no spec
-- may inherit: its run state, the publish broker, the real git and gh, and the agent's token for git (fence.sh already
-- removes the gh tokens and replaces gh's configuration and git's). The runner unsets them, and drops the z-nile/bin wrapper from PATH (fence.stepPath), before any spec starts.
fence.STEP_VARS = {
	"ZN_DISPATCH",
	"ZN_HEADLESS",
	"ZN_DISPATCH_DIR",
	"ZN_DISPATCH_HOME",
	"ZN_REAL_GIT",
	"ZN_REAL_GH",
	"ZN_PUBLISH_BROKER",
	"ZN_PUBLISH_TOKEN",
	"ZN_DISPATCHER_PID",
	"ZN_DISPATCH_CLI", -- the CLI the person chose for the run, passed down to a review the step starts (f0421 step 6)
	"ZN_CLI", -- the CLI that runs the step (f0421 step 6): `./zn model` and a nested dispatch read it
	"ZN_AGENT_GH_TOKEN",
	"ZN_ACTOR", -- c0282: the actor of a dispatched step; never inherited by specs
	"ZN_VIA", -- c0282: the dispatcher script step; never inherited by specs
	"BASH_MAX_TIMEOUT_MS", -- adapters.STEP_ENV["claude-cli"]: a model step's tool setting; no spec reads it
	"ZN_STAGE_DIR", -- f0618: the stage a staged step works in; a spec never inherits the run's stage
	"ZN_STAGE_ROOT", -- f0618: the main checkout of that stage
	"ZN_WORK_PROFILE", -- c0433: the session's work profile; a spec never inherits it
}

-- A spec must not depend on which AI CLI runs the gate: no variable that names the caller's CLI (the session variables
-- `modelcmd.cliOf` reads, engine/modelcmd.luau SESSION_VARS; a spec asserts the two lists agree) nor the account label
-- (ZN_ACCOUNT, workerlive) nor the folder agy's transcript is read from (ANTIGRAVITY_APP_DATA_DIR, sessionread.agyPath)
-- reaches a spec. ZN_CLI is on STEP_VARS. A spec names the CLI it means (`--cli claude`).
fence.CLI_VARS = {
	"CLAUDE_CODE_SESSION_ID",
	"KIMI_SESSION_ID",
	"GROK_SESSION_ID",
	"ZN_ACCOUNT",
	"ANTIGRAVITY_CONVERSATION_ID",
	"ANTIGRAVITY_APP_DATA_DIR",
	-- agy's agent marker (engine/agentenv.luau OWNERS; modelcmd reads none for agy): the promoted terminal fixtures
	-- (c0369's approve specs) clear the markers by hand without it, so a gate run from an agy session would refuse them
	"ANTIGRAVITY_AGENT",
}

-- d0298: the rest of a step's environment, which no spec inherits either but which the runner leaves to others:
-- fence.sh (pickman_fence) unsets the gh tokens and the ssh agent, points gh at an empty configuration folder, turns
-- git's prompts off and replaces the git configuration entries (GIT_CONFIG_*, by prefix); PATH is fence.stepPath's;
-- GH_PROMPT_DISABLED only turns gh's prompts off. A variable added to the step's environment goes on one of the two lists.
fence.STEP_HANDLED = {
	"PATH",
	"GH_PROMPT_DISABLED",
	"GH_TOKEN",
	"GITHUB_TOKEN",
	"GH_CONFIG_DIR",
	"GIT_TERMINAL_PROMPT",
	"SSH_AUTH_SOCK",
	"GIT_CONFIG_*",
}

-- PATH without any entry that is a checkout's z-nile/bin (the dispatched step's wrapper), the rest in order.
function fence.stepPath(path: string): string
	local out: { string } = {}
	for entry in string.gmatch(path, "[^:]+") do
		if not string.match(entry, "/z%-nile/bin/?$") then
			table.insert(out, entry)
		end
	end
	return table.concat(out, ":")
end

-- Returns the validated external scratch base (<phys>/tmp) when ZN_SCRATCH_DIR is non-empty, else "".
function fence.scratchBaseFor(rawScratch: string?, tmpBase: string): string
	if rawScratch ~= nil and rawScratch ~= "" then
		return tmpBase
	end
	return ""
end

-- Reports whether main's pooled znlive binary propagates PICKMAN_TEST_SCRATCH_BASE when ZN_SCRATCH_DIR is set.
function fence.poolSupportsScratch(rawScratch: string?, typesText: string?): boolean
	if rawScratch == nil or rawScratch == "" then
		return true
	end
	return typesText ~= nil and string.find(typesText, "PICKMAN_TEST_SCRATCH_BASE", 1, true) ~= nil
end

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

-- Runs git in `cwd` with every inherited override and the ceiling removed, returning `(ok, rawStdout)` without
-- trimming NULs (used by `speccache` so every `GIT_*` override name stays inside `fence.luau`).
function fence.cleanGit(cwd: string, args: { string }, stdin: string?): (boolean, string)
	local argv: { string } = {}
	for _, name in OVERRIDES do
		table.insert(argv, "-u")
		table.insert(argv, name)
	end
	table.insert(argv, "git")
	table.insert(argv, "-C")
	table.insert(argv, cwd)
	for _, a in args do
		table.insert(argv, a)
	end
	local opts = if stdin ~= nil then { stdio = { stdin = stdin } } else nil
	local ok, r = pcall(process.exec, "env", argv, opts)
	if not ok or not r.ok then
		return false, ""
	end
	return true, r.stdout
end

-- git in the current directory with every inherited override and the ceiling removed; trimmed stdout, or nil on
-- failure. A caller that takes the answer for a repository treats an empty one as "found nothing", never as an answer.
local function git(args: { string }): string?
	local argv: { string } = {}
	for _, name in OVERRIDES do
		table.insert(argv, "-u")
		table.insert(argv, name)
	end
	table.insert(argv, "git")
	for _, a in args do
		table.insert(argv, a)
	end
	local ok, r = pcall(process.exec, "env", argv)
	if not ok or not r.ok then
		return nil
	end
	return trim(r.stdout)
end

local function shell(script: string): string
	local r = process.exec("sh", { "-c", script })
	return trim(r.stdout)
end

-- Whether a process exists. Inside the jail a signal to a process outside it is refused (the jail's signal rule,
-- c0078), and inside an outer sandbox too (Claude Code's own allows signals only within it), so there `Operation not
-- permitted` means it exists outside. Otherwise it means another user's process, which can't hold this user's lock:
-- dead, so a stale lock naming a reused pid can still be taken over.
function fence.alive(pid: string): boolean
	if string.match(pid, "^%d+$") == nil then
		return false
	end
	local r = process.exec("kill", { "-0", pid })
	if r.ok then
		return true
	end
	local jail = process.env.PICKMAN_TEST_JAIL or ""
	-- an outer sandbox (Claude Code's own) refuses signals outside it too (R0026 review 001 F3)
	local confined = jail == "sandbox-exec" or string.sub(jail, 1, 14) == "outer sandbox "
	return confined and string.find(r.stderr, "Operation not permitted", 1, true) ~= nil
end
local alive = fence.alive

-- The pid of this Lune process: the parent of the shell that prints it.
local function myPid(): string
	return shell("echo $PPID")
end
fence.myPid = myPid

-- A file's trimmed contents, or "" when it is missing: another run may release its lock while this one reads it.
local function readMaybe(path: string): string
	local ok, text = pcall(fs.readFile, path)
	return if ok then trim(text) else ""
end

-- Prints a process's start id, or exits 1: the start the kernel recorded for it, as exact as the kernel keeps it, and
-- never derived from the clock, so the same process always prints the same id and a later process with the same pid
-- prints another. Perl, so no setuid tool is needed (the jail and any sandbox refuse the setuid /bin/ps).
-- macOS: sysctl kern.proc.pid.<pid>, a kinfo_proc that starts with the start time (a timeval: "<sec>.<usec>").
-- Linux: /proc/sys/kernel/random/boot_id and /proc/<pid>/stat field 22, the start in clock ticks after boot.
local STARTED = table.concat({
	"my $pid = shift; exit 1 unless defined $pid && $pid =~ /^\\d+$/;",
	"if ($^O eq 'darwin') { my $mib = pack('i4', 1, 14, 1, $pid); my $buf = \"\\0\" x 4096;",
	"my $len = pack('Q', length $buf); exit 1 unless syscall(202, $mib, 4, $buf, $len, 0, 0) == 0",
	"&& unpack('Q', $len) > 0; my ($sec, $usec) = unpack('q l', $buf); exit 1 unless $sec > 0;",
	'print "$sec.$usec\\n"; exit 0 }',
	"if ($^O eq 'linux') { open(my $b, '<', '/proc/sys/kernel/random/boot_id') or exit 1; my $boot = <$b>;",
	"close $b; chomp $boot; open(my $st, '<', \"/proc/$pid/stat\") or exit 1; my $line = <$st>; close $st;",
	"$line =~ s/^.*\\)\\s+//s or exit 1; my $ticks = (split /\\s+/, $line)[19];",
	"exit 1 unless $boot ne '' && defined $ticks && $ticks =~ /^\\d+$/; print \"$boot:$ticks\\n\"; exit 0 }",
	"exit 1;",
}, " ")
fence.STARTED = STARTED

-- A process's start id (see STARTED), or nil when it can't be read (not a pid, an exited process, another system).
function fence.startOf(pid: string): string?
	if string.match(pid, "^%d+$") == nil then
		return nil
	end
	local ok, r = pcall(process.exec, "perl", { "-e", STARTED, pid })
	if not ok or not r.ok then
		return nil
	end
	local id = trim(r.stdout)
	return if id ~= "" then id else nil
end

-- Whether a recorded pid still holds what records it (c0127): it is alive, and it is not a reused pid, whose start
-- id differs from the one recorded with it. No recorded id (a record from an older runner, or one whose id is not
-- written yet) or an id that can't be read now leaves it holding, as before.
function fence.holds(isAlive: boolean, recorded: string?, current: string?): boolean
	if not isAlive then
		return false
	end
	if recorded == nil or current == nil then
		return true
	end
	return recorded == current
end

-- Writes `text` to `path` whole or not at all: a reader sees the old file or the new one, never a part (c0127).
-- `me` (this process's pid, read once by the caller) names the temp file, so no subprocess runs here.
local function writeWhole(path: string, text: string, me: string)
	local temp = `{path}.part-{me}`
	if pcall(fs.writeFile, temp, text) then
		if not pcall(fs.move, temp, path, true) then
			pcall(fs.removeFile, temp)
		end
	end
end

-- Whether the process `pid`, whose start id was recorded in the file `idPath`, still holds. Its id is read only
-- once the pid is known to be alive.
local function stillHolds(pid: string, idPath: string): boolean
	if not alive(pid) then
		return false
	end
	local recorded = readMaybe(idPath)
	if recorded == "" then
		return true
	end
	return fence.holds(true, recorded, fence.startOf(pid))
end

type Record = { pid: string, path: string }

-- Every pid the lock records, with the file that holds its recorded start id: `pid-<n>` itself for a worker,
-- `start-<pid>` for the top process (whose `pid` file holds its pid).
local function lockRecords(lock: string): { Record }
	local records: { Record } = {}
	local listed, names = pcall(fs.readDir, lock)
	if listed then
		for _, name in names do
			local pid = if name == "pid" then readMaybe(`{lock}/pid`) else string.match(name, "^pid%-(%d+)$")
			if pid and pid ~= "" then
				table.insert(records, {
					pid = pid,
					-- a worker's id is its record's content; the top's record holds its pid, so its id is beside it
					path = if name == "pid" then `{lock}/start-{pid}` else `{lock}/{name}`,
				})
			end
		end
	end
	return records
end

local function lockPids(lock: string): { string }
	local pids: { string } = {}
	for _, r in lockRecords(lock) do
		table.insert(pids, r.pid)
	end
	return pids
end

local function anyHolder(records: { Record }): boolean
	for _, r in records do
		if stillHolds(r.pid, r.path) then
			return true
		end
	end
	return false
end

-- Whether the takeover's owner still holds it. `<mutex>/owner` holds its pid and start id in one file ("<pid>
-- <id>", written whole), so both are read at one moment; a mutex with only `pid` (an older runner, or an id that
-- could not be read) is judged by that pid alone, as before.
local function ownerHolds(mutex: string, owner: string): boolean
	local pid, id = string.match(readMaybe(`{mutex}/owner`), "^(%d+) (%S+)$")
	if pid == nil then
		return alive(owner)
	end
	return alive(pid) and fence.holds(true, id, fence.startOf(pid))
end

-- Removes `lock` if no process recorded in it still holds it (`stillHolds`: gone, or a reused pid). Only the
-- holder of the takeover mutex removes a lock, so two waiters can never both remove one (and so never remove a
-- fresh lock).
-- `me` and `myId` are this process's pid and start id, read once by takeLock before it waits (review 001 F1): the
-- claim (mkdir) and its record (the owner file, then `pid`) stay a few writes apart, with no subprocess between.
local function takeOverIfStale(lock: string, unownedFor: number, me: string, myId: string?)
	local mutex = `{lock}.takeover`
	if not process.exec("mkdir", { mutex }).ok then
		local owner = readMaybe(`{mutex}/pid`)
		local ok, meta = pcall(fs.metadata, mutex)
		local age = if ok and meta.modifiedAt then os.time() - meta.modifiedAt.unixTimestamp else 0
		if (owner ~= "" and not ownerHolds(mutex, owner)) or (owner == "" and age >= UNOWNED_SECONDS) then
			pcall(fs.removeDir, mutex) -- its holder died mid-takeover, or never claimed it
		end
		return
	end
	if myId then
		writeWhole(`{mutex}/owner`, `{me} {myId}`, me)
	end
	fs.writeFile(`{mutex}/pid`, me)
	local records = lockRecords(lock)
	local stale = if #records == 0 then unownedFor >= UNOWNED_SECONDS else not anyHolder(records)
	-- a test can widen the window between judging and removing, where a second waiter would race
	local pause = tonumber(process.env.PICKMAN_TEST_TAKEOVER_PAUSE or "")
	if stale and pause then
		task.wait(pause)
	end
	if stale then
		pcall(fs.removeDir, lock)
	end
	pcall(fs.removeDir, mutex)
end

local function takeLock(lock: string)
	local limit = tonumber(process.env.PICKMAN_TEST_LOCK_WAIT or "") or DEFAULT_WAIT_SECONDS
	local started = os.time()
	local unowned, said = 0, false
	-- this process's own facts, read once: they don't change while it waits
	local me = myPid()
	local myId = fence.startOf(me)
	while not process.exec("mkdir", { lock }).ok do
		local pids = lockPids(lock)
		unowned = if #pids == 0 then unowned + 0.1 else 0
		takeOverIfStale(lock, unowned, me, myId)
		if fs.isDir(lock) then
			local holder = if #pids > 0 then table.concat(pids, ", ") else "starting"
			if os.time() - started >= limit then
				stdio.ewrite(
					`another test run (pid {holder}) is using this checkout's fixtures ({lock}); gave up after {limit}s\n`
				)
				process.exit(1)
			end
			if not said then
				stdio.ewrite(`waiting for another test run (pid {holder}) in this checkout to finish\n`)
				said = true
			end
			task.wait(0.1)
		end
	end
	if myId then
		writeWhole(`{lock}/start-{me}`, myId, me)
	end
	fs.writeFile(`{lock}/pid`, me)
end

type Snapshot = {
	config: string,
	branch: string,
	head: string,
	worktrees: string,
	fixtureRefs: { [string]: boolean },
}

-- What no check may change: remote, core and user config (gh's remote.*.gh-resolved aside), which branch
-- this checkout is on and its commit, worktrees registered under .cache, and refs whose tip a fixture wrote.
local function snapshot(cache: string): Snapshot
	local config: { string } = {}
	for line in
		string.gmatch(git({ "config", "--local", "--get-regexp", "^(remote|core|user)\\." }) or "", "[^\n]+")
	do
		if not string.match(line, "^remote%.[^ ]+%.gh%-resolved ") then
			table.insert(config, line)
		end
	end
	-- under this run's .cache, or any .cache of the checkout: a run from a project's home (c0120) must not register
	-- one under the root's .cache either, which its jail closes only on macOS
	local inside: { string } = {}
	local top = git({ "rev-parse", "--show-toplevel" }) or ""
	for path in string.gmatch(git({ "worktree", "list", "--porcelain" }) or "", "worktree ([^\n]+)") do
		local underTop = top ~= ""
			and string.sub(path, 1, #top + 1) == top .. "/"
			and string.find(path, "/.cache/", #top, true)
		if string.sub(path, 1, #cache + 1) == cache .. "/" or underTop then
			table.insert(inside, path)
		end
	end
	table.sort(inside)
	local refs: { [string]: boolean } = {}
	local listed = git({ "for-each-ref", "--format=%(refname) %(objectname) %(authoremail)" }) or ""
	for line in string.gmatch(listed, "[^\n]+") do
		if string.find(line, FIXTURE_EMAIL .. ">", 1, true) then
			refs[(string.gsub(line, " <.*$", ""))] = true
		end
	end
	return {
		config = table.concat(config, "\n"),
		branch = git({ "symbolic-ref", "-q", "HEAD" }) or "(detached)",
		head = git({ "rev-parse", "HEAD" }) or "",
		worktrees = table.concat(inside, ", "),
		fixtureRefs = refs,
	}
end

-- Differences that only a check could have caused; an empty list means the repository is as it was.
local function changes(before: Snapshot, after: Snapshot): { string }
	local out: { string } = {}
	local function differ(label: string, a: string, b: string)
		if a ~= b then
			table.insert(out, `  {label}\n    before: {a}\n    after:  {b}`)
		end
	end
	differ("remote, core and user config", before.config, after.config)
	differ("HEAD (the branch this checkout is on)", before.branch, after.branch)
	differ("worktrees registered under .cache", before.worktrees, after.worktrees)
	if before.head ~= after.head then
		-- someone may commit or pull in this checkout meanwhile: fine, unless history was rewritten or a
		-- fixture identity wrote the new commits
		local forward = before.head ~= ""
			and git({ "merge-base", "--is-ancestor", before.head, after.head }) ~= nil
		local authors = if forward
			then git({ "log", "--format=%ae", `{before.head}..{after.head}` }) or ""
			else ""
		if not forward then
			differ("HEAD moved to a commit that does not descend from it", before.head, after.head)
		elseif string.find(authors, FIXTURE_EMAIL, 1, true) then
			differ("HEAD gained commits written by a fixture", before.head, after.head)
		end
	end
	local added: { string } = {}
	for ref in after.fixtureRefs do
		if not before.fixtureRefs[ref] then
			table.insert(added, ref)
		end
	end
	table.sort(added)
	if #added > 0 then
		table.insert(out, `  refs written by a fixture appeared\n    {table.concat(added, "\n    ")}`)
	end
	return out
end

local function guarded(here: string): boolean
	local marker = process.env[MARKER]
	if marker == nil or marker == "" then
		return false
	end
	local ceiling = ":" .. (process.env.GIT_CEILING_DIRECTORIES or "") .. ":"
	-- this checkout itself, or a fixture copy under its .cache (never another checkout below it, such as
	-- .worktree/X under a marker leaked from the main checkout)
	local inside = here == marker or string.sub(here, 1, #marker + 8) == marker .. "/.cache/"
	if inside and string.find(ceiling, `:{marker}/.cache:`, 1, true) then
		return true
	end
	stdio.ewrite(`note: ignoring {MARKER}={marker}: not a guard for this checkout\n`)
	return false
end

-- Whether this process is inside a guarded run (a worker, or a run started from inside one). It only reports; it changes
-- nothing. The spec runner uses it to build the live daemon only in its top process, outside the jail (f0424).
function fence.guardedRun(): boolean
	return guarded(shell("pwd -P"))
end

-- A path with its symlinks resolved (the sandbox matches resolved paths), or the path itself when it is missing.
local function resolved(path: string): string
	local r = process.exec("realpath", { path })
	return if r.ok then trim(r.stdout) else path
end

-- The repositories this run must not write: this checkout, and every repository an outer guard protects (a
-- copy of the tree under a checkout's .cache runs its own gate, and must not write the real checkout either).
local function protectedPaths(here: string): { string }
	local repos: { string } = {}
	local common = git({ "rev-parse", "--path-format=absolute", "--git-common-dir" })
	if common and common ~= "" then
		table.insert(repos, common)
	end
	for real in string.gmatch(process.env.PICKMAN_FENCE_REAL_GIT or "", "[^:]+") do
		table.insert(repos, real)
	end
	local paths = { here }
	-- the checkout's own root, when the run starts in a project's home inside it (c0120)
	local top = git({ "rev-parse", "--show-toplevel" })
	if top and top ~= "" and top ~= here then
		table.insert(paths, top)
	end
	for _, repo in repos do
		table.insert(paths, repo)
		table.insert(paths, (string.gsub(repo, "/%.git$", "")))
	end
	return paths
end

-- The jail's profile: no write to the protected paths or the person's git configuration, except .cache.
-- The jail's profile. Specs may write only inside this checkout's .cache (not the .cache entry itself: replaced by a
-- symlink, it would turn later writes into writes elsewhere, review 004 F1), the run's own temp folder (TMPDIR; macOS
-- `mktemp` is pointed there too, review 004 F2), and /dev: the repository,
-- every directory above it (renaming one away, writing inside and renaming it back would escape a narrower rule),
-- and the person's home (tools such as the runner itself, shell start-up files, settings, launch agents, all run
-- later without the jail) are denied. No IP networking except loopback: a spec's `-c protocol.allow=always` reaches
-- nothing, while local test servers still work (review 001 F1 and F2, review 002 F2 and F3).
-- The shared live daemon's socket folders: the user's temp folder (where.StableDir, `getconf DARWIN_USER_TEMP_DIR`)
-- and /tmp, its fallback for a long path. A spec's own named daemons keep their sockets in the run's TMPDIR, below
-- the temp folder, so a rule anchored at these folders' own entries leaves them alone.
local function daemonSocketDirs(): { string }
	local dirs: { string } = { "/tmp", "/private/tmp" }
	local r = process.exec("getconf", { "DARWIN_USER_TEMP_DIR" })
	local temp = if r.ok then (string.gsub(trim(r.stdout), "/+$", "")) else ""
	if temp ~= "" then
		table.insert(dirs, temp)
		table.insert(dirs, resolved(temp))
	end
	return dirs
end

export type TmpSource = { path: string, ownHome: boolean, fixture: boolean }
export type TmpFolder = {
	path: string,
	writable: boolean,
	entries: { string },
	ownHome: boolean,
	fixture: boolean,
}

local function nearestTmpRoot(p: string?): string?
	if not p or p == "" then
		return nil
	end
	local clean = string.gsub(p, "/+$", "")
	local last: string? = nil
	local i = 1
	while true do
		local at = string.find(clean, "/.cache/.tmp", i, true)
		if not at then
			break
		end
		local after = string.sub(clean, at + 12, at + 12)
		if after == "" or after == "/" then
			last = string.sub(clean, 1, at + 11)
		end
		i = at + 12
	end
	return last
end

-- Pure: which .cache/.tmp folders an outer-sandbox probe must inspect (each once, first wins).
function fence.tmpFolders(
	here: string,
	top: string,
	main: string,
	tmpdir: string?,
	ceilings: string
): { TmpSource }
	local caches: { string } = {}
	for entry in string.gmatch(ceilings or "", "[^:]+") do
		if string.sub(entry, -7) == "/.cache" then
			table.insert(caches, entry)
		end
	end
	local function isFixture(p: string): boolean
		for _, c in caches do
			if p == c or string.sub(p, 1, #c + 1) == c .. "/" then
				return true
			end
		end
		return false
	end
	local out: { TmpSource } = {}
	local seen: { [string]: boolean } = {}
	local function add(p: string?, ownHome: boolean)
		if not p or p == "" then
			return
		end
		local norm = string.gsub(p, "/+$", "")
		if norm == "" or seen[norm] then
			return
		end
		seen[norm] = true
		table.insert(out, { path = norm, ownHome = ownHome, fixture = isFixture(norm) })
	end
	add(`{here}/.cache/.tmp`, true)
	add(`{top}/.cache/.tmp`, false)
	add(`{main}/.cache/.tmp`, false)
	add(nearestTmpRoot(tmpdir), false)
	return out
end

-- Pure: which .cache/.tmp folders are open to specs in an outer sandbox.
function fence.tmpLeaks(folders: { TmpFolder }): { string }
	local leaks: { string } = {}
	for _, f in folders do
		if f.fixture or not f.writable then
			continue
		end
		if f.ownHome then
			local bad = false
			for _, name in f.entries do
				local isDot = string.sub(name, 1, 1) == "."
				local isRun = string.sub(name, 1, 12) == "pickman-run."
				local isPool = string.match(name, "^zp%-[0-9a-f]+$") ~= nil
				if not isDot and not isRun and not isPool then
					bad = true
					break
				end
			end
			if bad then
				table.insert(leaks, `another temporary tree in {f.path}`)
			end
		else
			table.insert(leaks, `{f.path} is open to the specs`)
		end
	end
	return leaks
end

-- Pure: whether a direct child of this home's .cache/.tmp may be cleared at run start.
function fence.clearable(name: string, isLink: boolean, holds: boolean): boolean
	return not isLink and not holds and string.sub(name, 1, 12) == "pickman-run."
end

-- Pure: the exact macOS sandbox-exec profile for specs.
-- Allows /dev, this checkout's .cache minus .cache/.tmp, and the run's own folder in that order (later rules win).
function fence.profileFor(
	cache: string,
	cacheResolved: string,
	runTemp: string,
	runTempResolved: string
): string
	local rules = {
		"(version 1)",
		"(allow default)",
		"(deny network-outbound (remote ip))",
		'(allow network-outbound (remote ip "localhost:*"))',
		'(deny file-write* (subpath "/"))',
		'(allow file-write* (subpath "/dev"))',
	}
	for _, dir in { cache, cacheResolved } do
		table.insert(rules, `(allow file-write* (subpath "{dir}"))`)
	end
	for _, dir in { cache, cacheResolved } do
		table.insert(rules, `(deny file-write* (subpath "{dir}/.tmp"))`)
	end
	for _, dir in { runTemp, runTempResolved } do
		table.insert(rules, `(allow file-write* (subpath "{dir}"))`)
	end
	for _, dir in { cache, cacheResolved } do
		table.insert(rules, `(deny file-write* (literal "{dir}"))`) -- later rules win
		-- no symlink at the top of .cache, made or renamed there: unjailed writers (the gate's rojo build, the
		-- tracker's focus and claim files, the board) would write through it into the repository (review 005 F1)
		local pattern = string.gsub(dir, "[%.%[%]%*%^%$%(%)%+%?{}|\\]", "\\%0")
		table.insert(
			rules,
			`(deny file-write-create (require-all (vnode-type SYMLINK) (regex #"^{pattern}/[^/]+$")))`
		)
	end
	-- no connection to the shared live daemon's socket: its pool-exec runs a command outside this jail (the daemon's
	-- challenge refuses a jailed caller too; this keeps the two jails alike, f0616 final-review-001 F2)
	for _, dir in daemonSocketDirs() do
		local pattern = string.gsub(dir, "[%.%[%]%*%^%$%(%)%+%?{}|\\]", "\\%0")
		table.insert(rules, `(deny network-outbound (regex #"^{pattern}/zl-[0-9]+-[0-9a-f]+\\.sock$"))`)
	end
	-- no signal leaves the jail: a spec can signal (and probe with kill -0) only processes of its own sandbox, never
	-- the runner's top process, the launcher or its watchdog; the sweeper relies on it (c0078, c0076). Later rules win;
	-- no-log keeps the sweeper's refused probes out of the system log
	table.insert(rules, "(deny signal (with no-log))")
	table.insert(rules, "(allow signal (target same-sandbox))")
	return table.concat(rules, "")
end

local function profile(cache: string, runTemp: string): string
	return fence.profileFor(cache, resolved(cache), runTemp, resolved(runTemp))
end

-- Exact text of z-nile/shim/mktemp (embedded so fixtures copying tests/lib stay self-contained; shim.spec pins equality).
fence.MKTEMP_SHIM = table.concat({
	"#!/bin/sh\n",
	"# the run's mktemp: with no template, into the run's own TMPDIR (macOS mktemp ignores TMPDIR without a template)\n",
	'f=""\n',
	'p=""\n',
	"has_t=0\n",
	"has_p=0\n",
	"has_tpl=0\n",
	"args_left=$#\n",
	'while [ "$args_left" -gt 0 ]; do\n',
	'\ta="$1"\n',
	"\tshift\n",
	"\targs_left=$((args_left - 1))\n",
	'\tcase "$a" in\n',
	"\t--)\n",
	'\t\tif [ "$args_left" -gt 0 ]; then\n',
	"\t\t\thas_tpl=1\n",
	"\t\tfi\n",
	'\t\texec /usr/bin/mktemp $f ${p:+-t "$p"} -- "$@"\n',
	"\t\t;;\n",
	'\t-d | -q | -u) f="$f $a" ;;\n',
	"\t-t)\n",
	"\t\thas_t=1\n",
	'\t\tif [ "$args_left" -gt 0 ]; then\n',
	'\t\t\tp="$1"\n',
	"\t\t\tshift\n",
	"\t\t\targs_left=$((args_left - 1))\n",
	"\t\tfi\n",
	"\t\t;;\n",
	"\t-p)\n",
	"\t\thas_p=1\n",
	'\t\tif [ "$args_left" -gt 0 ]; then\n',
	'\t\t\tdir="$1"\n',
	"\t\t\tshift\n",
	"\t\t\targs_left=$((args_left - 1))\n",
	'\t\t\texec /usr/bin/mktemp $f -p "$dir" "$@"\n',
	"\t\tfi\n",
	"\t\t;;\n",
	"\t-*)\n",
	'\t\tcase "$a" in\n',
	"\t\t*t)\n",
	'\t\t\trest="${a%?}"\n',
	'\t\t\tcase "$rest" in\n',
	"\t\t\t-[dqu]*)\n",
	'\t\t\t\tf="$f $rest"\n',
	"\t\t\t\thas_t=1\n",
	'\t\t\t\tif [ "$args_left" -gt 0 ]; then\n',
	'\t\t\t\t\tp="$1"\n',
	"\t\t\t\t\tshift\n",
	"\t\t\t\t\targs_left=$((args_left - 1))\n",
	"\t\t\t\tfi\n",
	"\t\t\t\t;;\n",
	'\t\t\t*) exec /usr/bin/mktemp "$a" "$@" ;;\n',
	"\t\t\tesac\n",
	"\t\t\t;;\n",
	'\t\t-[dqu][dqu]*) f="$f $a" ;;\n',
	'\t\t*) exec /usr/bin/mktemp "$a" "$@" ;;\n',
	"\t\tesac\n",
	"\t\t;;\n",
	"\t*)\n",
	"\t\thas_tpl=1\n",
	'\t\texec /usr/bin/mktemp $f "$a" "$@"\n',
	"\t\t;;\n",
	"\tesac\n",
	"done\n",
	'if [ "$has_p" -eq 0 ] && [ "$has_tpl" -eq 0 ]; then\n',
	'\tif [ -z "${TMPDIR:-}" ] || [ ! -d "$TMPDIR" ]; then\n',
	'\t\techo "mktemp: TMPDIR is unset or not a folder; falling back to system temp" >&2\n',
	'\t\texec /usr/bin/mktemp $f ${p:+-t "$p"}\n',
	"\tfi\n",
	'\ttdir="${TMPDIR%/}"\n',
	'\tcase "$tdir" in\n',
	"\t*/.cache/.tmp | */.cache/.tmp/*) ;;\n",
	'\t*) echo "mktemp: TMPDIR ($tdir) is not under a .cache/.tmp folder" >&2 ;;\n',
	"\tesac\n",
	'\t[ -n "$p" ] || p="tmp"\n',
	'\texec /usr/bin/mktemp $f "$tdir/$p.XXXXXXXXXX"\n',
	"fi\n",
	'exec /usr/bin/mktemp $f ${p:+-t "$p"}\n',
})

-- Which protected paths this process can write: harmless probe files, removed at once.
local function writable(here: string): { string }
	local open: { string } = {}
	local tag = myPid()
	for _, dir in protectedPaths(here) do
		local probe = `{dir}/.pickman-jail-probe-{tag}`
		if fs.isDir(dir) and pcall(fs.writeFile, probe, "") then
			pcall(fs.removeFile, probe)
			table.insert(open, dir)
		end
	end
	return open
end

-- What an outer sandbox leaves open that the jail would close (review 002 F4): a file in the person's home, a
-- folder above the checkout (outside any checkout's .cache named in the ceiling, which an outer jail allows), and
-- the network. Each probe is harmless if it succeeds: the file is removed at once, `touch -c -r d d` sets a folder's
-- times to their own values, and the connect goes to TEST-NET, where nothing listens.
local function escapes(here: string): { string }
	local out: { string } = {}
	local home = process.env.HOME or ""
	if home ~= "" then
		local probe = `{home}/.pickman-jail-probe-{myPid()}`
		if pcall(fs.writeFile, probe, "") then
			pcall(fs.removeFile, probe)
			table.insert(out, `the home folder {home}`)
		end
	end
	local shared = `/private/tmp/pickman-jail-probe-{myPid()}`
	if pcall(fs.writeFile, shared, "") then
		pcall(fs.removeFile, shared)
		table.insert(out, "the shared temp folder /private/tmp")
	end
	local ut = process.exec("getconf", { "DARWIN_USER_TEMP_DIR" })
	local userTemp = if ut.ok then (string.gsub(ut.stdout, "/*%s*$", "")) else ""
	if userTemp ~= "" then
		local probe = `{userTemp}/pickman-jail-probe-{myPid()}`
		if pcall(fs.writeFile, probe, "") then
			pcall(fs.removeFile, probe)
			table.insert(out, `the user temp folder {userTemp}`)
		end
	end
	local caches: { string } = {}
	for entry in string.gmatch(process.env.GIT_CEILING_DIRECTORIES or "", "[^:]+") do
		if string.sub(entry, -7) == "/.cache" then
			table.insert(caches, entry)
		end
	end
	local up = string.match(here, "^(.*)/[^/]+$")
	while up and up ~= "" do
		local inCache = false
		for _, c in caches do
			if up == c or string.sub(up, 1, #c + 1) == c .. "/" then
				inCache = true
			end
		end
		if not inCache and process.exec("touch", { "-c", "-r", up, up }).ok then
			table.insert(out, `the folder {up}`)
			break
		end
		up = string.match(up, "^(.*)/[^/]+$")
	end
	local net = process.exec("perl", {
		"-MIO::Socket::INET",
		"-e",
		'my $s = IO::Socket::INET->new(PeerAddr => "192.0.2.1", PeerPort => 9, Timeout => 2); print $s ? "connected" : "$!"',
	})
	if net.stdout ~= "Operation not permitted" then
		table.insert(out, "the network")
	end
	return out
end

-- Whether this unjailed run is a fixture of a jailed outer run, proven by probes rather than read from the
-- environment: an outer guard protects other repositories (PICKMAN_FENCE_REAL_GIT holds more than this
-- checkout's own), none of them or their checkouts is writable from here (so an outer jail holds them), the only
-- writable protected paths are this checkout and its own git directory, and the checkout lies under a
-- checkout's .cache (a ceiling entry ending in /.cache).
local function fixtureOfGuarded(here: string, open: { string }): boolean
	local own = git({ "rev-parse", "--path-format=absolute", "--git-common-dir" })
	local mine: { [string]: boolean } = { [here] = true }
	-- the checkout's own top too: a run starts in a project's home below it (c0120)
	local top = git({ "rev-parse", "--show-toplevel" })
	if top and top ~= "" then
		mine[top] = true
	end
	if own and own ~= "" then
		mine[own] = true
		mine[(string.gsub(own, "/%.git$", ""))] = true
	end
	local outer = false
	for real in string.gmatch(process.env.PICKMAN_FENCE_REAL_GIT or "", "[^:]+") do
		if real ~= own and fs.isDir(real) then -- a stale or made-up entry proves no outer guard
			outer = true
		end
	end
	if not outer then
		return false
	end
	for _, path in open do
		if not mine[path] then
			return false -- an outer guard's repository is writable: nothing jails it
		end
	end
	for entry in string.gmatch(process.env.GIT_CEILING_DIRECTORIES or "", "[^:]+") do
		local cacheEntry = string.sub(entry, -7) == "/.cache"
		if cacheEntry and string.sub(here, 1, #entry + 1) == entry .. "/" then
			return true
		end
	end
	return false
end

-- Whether links can be made in `dir`, probed at a fresh, unpredictable name: "made" (and removed at once), "refused"
-- (only for `Operation not permitted`, a sandbox's refusal), or "error" and ln's message (a missing folder, ...). A
-- file a spec left at a predictable name can't turn a permissive sandbox into a refusing one (c0078).
function fence.linkProbe(dir: string): (string, string)
	local letters = shell("LC_ALL=C tr -dc a-z0-9 </dev/urandom 2>/dev/null | head -c 8")
	local probe = `{dir}/pickman-link-probe-{myPid()}-{letters}`
	local r = process.exec("ln", { "-s", "/nonexistent", probe })
	if r.ok then
		process.exec("rm", { "-f", probe })
		return "made", ""
	end
	if string.find(r.stderr, "Operation not permitted", 1, true) then
		return "refused", trim(r.stderr)
	end
	return "error", trim(r.stderr)
end

-- The jail's root (c0076): runs the specs, waits, then kills every process it can signal. Under the jail's signal rule
-- that is exactly the run's leftovers, whatever session or group they moved to. Run as
--   perl -e SWEEPER <outside-pid | -> <command> <args...>
-- It exits with the command's status (a signal death as 128+n); 70 without sweeping unless a signal to the outside pid
-- (`-`: its parent, the launcher) is refused with EPERM; 71 if processes keep appearing. PICKMAN_SWEEP_ONLY, a file of
-- pids, narrows the candidates (a test seam; the runner removes it with `env -u`).
fence.SWEEPER = table.concat({
	"use Errno;",
	-- a Ctrl-C or a forwarded signal stops the specs, not the sweeper
	"$SIG{$_} = 'IGNORE' for qw(INT TERM HUP);",
	"my $outside = shift @ARGV; my $form = $outside eq '-'; my $parent = getppid();",
	-- the launcher form watches its parent, read once now: the launcher outlives a Ctrl-C to the top process
	'if ($form) { if ($parent == 1) { print STDERR "sweeper: no launcher above me (parent 1); nothing swept\n"; exit 70 }',
	"$outside = $parent }",
	'my $pid = fork; die "fork: $!" unless defined $pid;',
	"if ($pid == 0) { $SIG{$_} = 'DEFAULT' for qw(INT TERM HUP); exec { $ARGV[0] } @ARGV or die \"exec: $!\"; }",
	"waitpid($pid, 0); my $st = $?; my $code = $st & 127 ? 128 + ($st & 127) : $st >> 8;",
	-- interlock: sweep only where a signal to a live process outside is refused, or kill 0 would reach every process
	-- the user owns. One probe can be fooled (an EPERM from root's or another user's pid), so: only on macOS, where the
	-- jail is; an explicit pid only inside a jailed spec run (explicit pids are for specs); the launcher form only
	-- while its parent is the one it started under (R0026 review 001 F1)
	"my $refuse = $^O ne 'darwin' ? \"no jail on $^O\" : (!$form && ($ENV{PICKMAN_TEST_JAIL} // '') ne 'sandbox-exec')",
	"? 'an explicit pid outside a jailed spec run' : undef;",
	'$refuse //= "not in a jail that refuses signals to other processes (pid $outside answered)"',
	"unless $outside =~ /^\\d+$/ && (!$form || getppid() == $parent) && !kill(0, $outside) && $!{EPERM};",
	'if (defined $refuse) { print STDERR "sweeper: $refuse; nothing swept\n"; exit 70 }',
	-- candidates: every pid (macOS PID_MAX is 99999), or those PICKMAN_SWEEP_ONLY lists; a seam that can't be read
	-- refuses, never widens the sweep
	"my @cand = 2 .. 99999; my $only = $ENV{PICKMAN_SWEEP_ONLY}; if (defined $only && $only ne '') {",
	"open(my $f, '<', $only) or do { print STDERR \"sweeper: test seam $only unreadable ($!); nothing swept\n\"; exit 70 };",
	"local $/; my $t = <$f>; @cand = grep { /^\\d+$/ } split /\\s+/, ($t // '') }",
	-- kept: itself and its ancestors among what it can signal (pgrep -a: BSD pgrep hides its own ancestors otherwise)
	"my %keep = ($$ => 1); my %up; my @can = grep { $_ != $$ && kill(0, $_) } @cand;",
	"for my $p (@can, $$) { for my $c (split /\\s+/, `pgrep -a -P $p 2>/dev/null`) { $up{$c} = $p if $c =~ /^\\d+$/ } }",
	"my %can = map { $_ => 1 } @can; my $anc = getppid(); while ($can{$anc} && !$keep{$anc}) { $keep{$anc} = 1; $anc = $up{$anc} // 0 }",
	-- passes: stop then kill what is left (stopped first, so none can fork while the others die), until nothing is
	"my %gone; for my $pass (1 .. 50) { 1 while waitpid(-1, 1) > 0;",
	-- a process that just ended can linger a moment as a zombie (kill 0 still answers) until launchd reaps it: what
	-- is found is probed again after a short pause, so only what still lives is stopped and counted
	"my @found = grep { !$keep{$_} && kill(0, $_) } @cand;",
	"if (@found) { select(undef, undef, undef, 0.05); @found = grep { kill(0, $_) } @found }",
	'unless (@found) { my $n = keys %gone; print STDERR "sweeper: stopped $n process(es) the specs left running\n" if $n; exit $code }',
	"kill 'STOP', @found; kill 'KILL', @found; $gone{$_} = 1 for @found; select(undef, undef, undef, 0.05) }",
	'print STDERR "sweeper: processes keep appearing; this run is not clean\n"; exit 71;',
}, " ")

-- The jail (macOS). It returns the command prefix and what the run is told. Off macOS there is no jail
-- (environment guards only). On macOS a run that can't be jailed (inside another sandbox, which can't be
-- nested, or without sandbox-exec) goes on only if it provably can't write the repository, or if it is a
-- fixture of a guarded checkout (whose own jail then protects the real repository); otherwise it refuses.
local function jail(here: string, cache: string, runTemp: string): ({ string }, string)
	if process.os ~= "macos" then
		return {}, "none (not macOS: environment guards only)"
	end
	local rules = profile(cache, runTemp)
	local started, trial = pcall(process.exec, "sandbox-exec", { "-p", rules, "/usr/bin/true" })
	if started and trial.ok then
		-- the jail's root is the sweeper, in the launcher form, without the caller's test seam (c0076)
		return {
			"sandbox-exec",
			"-p",
			rules,
			"env",
			"-u",
			"PICKMAN_SWEEP_ONLY",
			"perl",
			"-e",
			fence.SWEEPER,
			"-",
		},
			"sandbox-exec"
	end
	local why = if started
		then "already inside a sandbox, and macOS can't nest them"
		else "sandbox-exec is missing"
	local open = writable(here)
	local leaks = escapes(here)
	-- c0194: check every .cache/.tmp folder of this checkout, main checkout, and TMPDIR
	local top = git({ "rev-parse", "--show-toplevel" }) or here
	local common = git({ "rev-parse", "--path-format=absolute", "--git-common-dir" }) or ""
	local mainCo = if common ~= "" then (string.gsub(common, "/%.git$", "")) else top
	local probedFolders: { TmpFolder } = {}
	for _, src in
		fence.tmpFolders(here, top, mainCo, process.env.TMPDIR, process.env.GIT_CEILING_DIRECTORIES or "")
	do
		if fs.isDir(src.path) then
			local probe = `{src.path}/.pickman-jail-probe-{myPid()}`
			local isW = false
			if pcall(fs.writeFile, probe, "") then
				pcall(fs.removeFile, probe)
				isW = true
			end
			local entries: { string } = {}
			if isW then
				local okR, list = pcall(fs.readDir, src.path)
				if okR and list then
					entries = list
				end
			end
			table.insert(probedFolders, {
				path = src.path,
				writable = isW,
				entries = entries,
				ownHome = src.ownHome,
				fixture = src.fixture,
			})
		end
	end
	for _, msg in fence.tmpLeaks(probedFolders) do
		table.insert(leaks, msg)
	end
	-- an outer sandbox must also refuse a symlink at the top of .cache (unjailed writers would follow one)
	local verdict, detail = fence.linkProbe(cache)
	if verdict == "error" then
		stdio.ewrite(`cannot probe the outer sandbox for links at the top of .cache: {detail}\n`)
		pcall(fs.removeDir, runTemp)
		process.exit(1)
	elseif verdict == "made" and #open == 0 then
		table.insert(leaks, "a symlink at the top of .cache")
	end
	if #open == 0 and #leaks == 0 then
		stdio.ewrite(`note: not jailed ({why}); the outer sandbox protects the repository\n`)
		return {}, "outer sandbox (protects the repository)"
	end
	if #leaks == 0 and fixtureOfGuarded(here, open) then
		stdio.ewrite(`note: not jailed ({why}); this is a fixture of a guarded checkout\n`)
		return {}, "outer sandbox (a fixture of a guarded checkout)"
	end
	stdio.ewrite(
		`cannot jail this run ({why}), and it could write the repository or reach past the jail ({table.concat(
			open,
			", "
		)}{if #open > 0 and #leaks > 0 then ", " else ""}{table.concat(leaks, ", ")}). `
			.. 'Run specs outside the sandbox you are in (zz-test skill, "Specs never touch the real repository").\n'
	)
	pcall(fs.removeDir, runTemp)
	process.exit(1)
	return {}, ""
end

-- The launcher: runs the specs in a process group of their own, and stops whatever is left in it when they end (review
-- 005 F2: a background process a spec left would outlive the run). It stays in the terminal's group and passes on
-- INT, TERM and HUP, so Ctrl-C still stops a run. A watchdog in the specs' group stops that group if the launcher dies,
-- however it died (c0079). A process that leaves the group on purpose (setsid) is the jail's sweeper's (c0076).
local REAPER = table.concat({
	-- the watchdog's pipe: the launcher holds the only write end, so a read sees end-of-file exactly when it is gone
	'pipe(my $r, my $w) or die "pipe: $!";',
	'my $pid = fork; die "fork: $!" unless defined $pid;',
	-- the specs' process: a group of its own, the watchdog, then the command
	"if ($pid == 0) { setpgrp(0, 0);",
	'my $wd = fork; die "fork: $!" unless defined $wd;',
	-- the watchdog: ignores the signals the launcher forwards, waits for end-of-file, then kills its group
	"if ($wd == 0) { close $w; $SIG{$_} = 'IGNORE' for qw(INT TERM HUP);",
	"open STDIN, '<', '/dev/null'; open STDOUT, '>', '/dev/null'; open STDERR, '>', '/dev/null';",
	"sysread($r, my $eof, 1); kill 'KILL', -getpgrp(); exit 0; }",
	-- the command holds neither end, so it can't keep the watchdog waiting
	'close $r; close $w; exec { $ARGV[0] } @ARGV or die "exec: $!"; }',
	-- the launcher keeps $w open until it exits
	"close $r; setpgrp($pid, $pid); my $t0 = time;",
	"for my $s (qw(INT TERM HUP)) { $SIG{$s} = sub { kill $s, -$pid } }",
	"waitpid($pid, 0); my $st = $?;",
	-- c0132: a killed sweeper is reported before the group is stopped, while everything left in it is still there. The
	-- watchdog was forked before sandbox-exec, so it is outside the jail: a spec's group signal can't reach it, a group
	-- signal from outside does. It is the member whose command line is this launcher's own (a fork, never exec'd). pgrep,
	-- not ps: /bin/ps is setuid, which the jail refuses to exec. What can't be read is `?`, never a finding
	[=[my $swept = ($ENV{PICKMAN_REAP_SWEPT} // '') eq '1' && ($st & 127); my @report;]=],
	[=[if ($swept) { my $secs = time - $t0; my $at = localtime;]=],
	[=[my $top = $ENV{PICKMAN_REAP_TOP} // ''; my $up = 'unknown';]=],
	[=[if ($top =~ /^[1-9]\d*$/) { $up = (kill(0, $top) || $!{EPERM}) ? 'alive' : 'gone' } else { $top = '?' }]=],
	[=[my ($mem) = (`sysctl -n kern.memorystatus_level 2>/dev/null` // '') =~ /^(\d+)/; $mem //= '?';]=],
	[=[my ($swap) = (`sysctl -n vm.swapusage 2>/dev/null` // '') =~ /used = (\S+)/; $swap //= '?';]=],
	[=[my $self = $$; my $own = getpgrp(); my $me;]=],
	[=[for (`pgrep -lf -a -g $own 2>/dev/null`) { $me = $1 if /^$self (.*)$/ }]=],
	[=[my @group = `pgrep -lf -a -g $pid 2>/dev/null`; my $x = ($? == -1 || ($? & 127)) ? -1 : $? >> 8;]=],
	[=[my $wd = '?'; my @list; my $count = 'group unread'; my $reading = 'unread, no conclusion';]=],
	[=[if (defined $me && ($x == 0 || $x == 1)) { $wd = 'gone';]=],
	[=[for (@group) { next unless /^(\d+) (.*)$/; my ($p, $c) = ($1, $2);]=],
	[=[if ($c eq $me) { $wd = "alive (pid $p)" } else { push @list, "tests/run:   $p " . substr($c, 0, 200) . "\n" } }]=],
	[=[my $n = @list; $count = "$n other process(es) still in the group";]=],
	[=[if ($wd eq 'gone') { $reading = $n ? "the watchdog was signalled with the sweeper, the rest of the group was not"]=],
	[=[: "the whole group was signalled from outside the jail" }]=],
	[=[else { $reading = $n ? "the sweeper's pid alone was signalled"]=],
	[=[: "the whole group was signalled from inside the jail, or the sweeper alone after the specs ended" } }]=],
	[=[@report = (sprintf("tests/run: the jail's sweeper was killed (signal %d): processes the specs left may still run. Stop and report this.\n", $st & 127),]=],
	[=["tests/run: who: at $at, ${secs}s after the specs started; launcher $self (the run's top process $top, $up); memory $mem% free, swap used $swap; specs group $pid (the sweeper's own pid); watchdog $wd; $count; reading: $reading\n",]=],
	[=[@list) }]=],
	-- whatever is left in the group, the watchdog included
	"kill 'KILL', -$pid;",
	-- with the specs stopped, unlink every symlink at the top of the cache folder it was given, never following one
	-- and never recursing: a spec may have swapped one in, and unjailed writers run next (c0077). Here, not in the top
	-- Lune: the launcher survives a Ctrl-C or a TERM to the top process alone, so nothing skips this
	"my $c = $ENV{PICKMAN_REAP_CACHE}; if (defined $c && $c ne '' && opendir(my $dh, $c)) {",
	"for my $e (readdir $dh) { unlink \"$c/$e\" if $e ne '.' && $e ne '..' && -l \"$c/$e\" } closedir $dh }",
	-- a spec can kill the jail's sweeper (same sandbox): then its leftovers may live on, so the run fails (c0076)
	"if ($swept) {",
	"if (defined $c && $c ne '' && opendir(my $sdh, $c)) {",
	'for my $se (readdir $sdh) { unlink "$c/$se" if $se =~ /^spec-cache-stage-.*\\.json$/ } closedir $sdh }',
	"print STDERR @report; exit 1 }",
	"exit($st & 127 ? 128 + ($st & 127) : $st >> 8);",
}, " ")
fence.REAPER = REAPER

-- Every concurrent runner on this machine, in any checkout, shares these eight worker lanes. The guard creates their
-- files before entering the jail; workers only read and flock them, so the kernel releases a lane when its holder dies.
fence.WORKER_LANES = 8
fence.WORKER_LANE = table.concat({
	"use Fcntl qw(LOCK_EX LOCK_NB);",
	'my $dir = shift @ARGV; die "worker lane: missing directory or command\n" unless defined $dir && @ARGV;',
	"while (1) {",
	"for my $n (1 .. " .. tostring(fence.WORKER_LANES) .. ") {",
	'open(my $fh, "<", "$dir/$n") or die "worker lane $dir/$n: $!\n";',
	"next unless flock($fh, LOCK_EX | LOCK_NB);",
	'my $pid = fork; die "fork: $!\n" unless defined $pid;',
	"if ($pid == 0) { exec { $ARGV[0] } @ARGV or exit 127 }",
	"waitpid($pid, 0); my $st = $?; exit($st & 127 ? 128 + ($st & 127) : $st >> 8);",
	"}",
	"select(undef, undef, undef, 0.05);",
	"}",
}, " ")

local function workerLanes(): string
	local id = process.exec("id", { "-u" })
	if not id.ok or string.match(trim(id.stdout), "^%d+$") == nil then
		stdio.ewrite(`tests/run: cannot read this user's id for the shared worker lanes: {id.stderr}\n`)
		process.exit(1)
	end
	local dir =
		`{if process.os == "macos" then "/private/tmp" else "/tmp"}/pickman-spec-lanes-{trim(id.stdout)}`
	if process.exec("test", { "-L", dir }).ok or fs.isFile(dir) then
		stdio.ewrite(`tests/run: {dir} is not a plain folder; refusing to use the shared worker lanes\n`)
		process.exit(1)
	end
	fs.writeDir(dir)
	local mode = process.exec("chmod", { "700", dir })
	if not mode.ok then
		stdio.ewrite(`tests/run: cannot protect {dir}: {mode.stderr}\n`)
		process.exit(1)
	end
	for n = 1, fence.WORKER_LANES do
		local file = `{dir}/{n}`
		if process.exec("test", { "-L", file }).ok or fs.isDir(file) then
			stdio.ewrite(`tests/run: {file} is not a plain file; refusing to use the shared worker lanes\n`)
			process.exit(1)
		end
		if not fs.isFile(file) then
			fs.writeFile(file, "")
		end
	end
	return dir
end

-- The CPU-time limit, in seconds, of every process of a spec run (`ulimit -t`, c0191): inherited by each worker and each
-- spec's children, and kept after one is orphaned. A limit the caller already has stays when it is lower (it cannot be
-- raised again), so a run under `./zn run --cpu 100` or the engine's 1800 s gets the smaller. PICKMAN_SPEC_CPU sets it; unset or empty is 1200; anything but a
-- whole number of 1 to 86400 refuses the run (exit 2) before a spec starts.
function fence.specCpu(): number
	local v = process.env.PICKMAN_SPEC_CPU
	if v == nil or v == "" then
		return 1200
	end
	local n = tonumber(v)
	if not string.match(v, "^%d+$") or n == nil or n < 1 or n > 86400 then
		stdio.ewrite(
			`tests/run: PICKMAN_SPEC_CPU must be a whole number of seconds, 1 to 86400 (got "{v}")\n`
		)
		process.exit(2)
	end
	return n :: number
end

-- Pre-run repository, .cache and CPU-limit checks shared by `fence.enter()` and the all-hit spec-cache shortcut.
-- Returns the validated CPU limit and `:`-joined fence ceiling directories; exits 2 on invalid `PICKMAN_SPEC_CPU`
-- or 1 on any guard refusal.
local function runPreflightGuards(root: string, here: string, cache: string): (number, string)
	local cpuLimit = fence.specCpu() -- a bad value refuses here, before anything is made or locked
	-- a symlink or a file there would turn every guard write into a write elsewhere (review 004 F1)
	if process.exec("test", { "-L", cache }).ok or (fs.isFile(cache)) then
		stdio.ewrite(`{cache} is not a plain folder (a symlink or a file); refusing. Stop and report this.\n`)
		process.exit(1)
	end
	fs.writeDir(cache)
	-- a symlink at the top of .cache, left from before the jail closed it, is unlinked (never followed)
	for _, name in fs.readDir(cache) do
		if process.exec("test", { "-L", `{cache}/{name}` }).ok then
			process.exec("rm", { "-f", `{cache}/{name}` })
		end
	end
	if scratch then
		local stampOk, stampErr = scratch.stampNoIndex(cache)
		if not stampOk then
			stdio.ewrite(`tests/run: cannot stamp {cache}: {stampErr or "unknown error"}\n`)
			process.exit(1)
		end
	end
	-- The checkout's own .cache and every project home's (c0120 design review 005 F2, code review 004 F3), from the one
	-- owner of that set, fence.sh's pickman_fence_all (code review 005 F2): ceiling, refusals and sentinel now, while
	-- unjailed (the jail lets the run write only its home's .cache); the ceiling again inside the jail's shell, from
	-- the same list.
	local all = process.exec("bash", {
		"-c",
		'. "$1/z-nile/lib/fence.sh" && pickman_fence_all "$1" strict && pickman_fence_dirs "$1"',
		"_",
		root,
	}, { env = { ZN_SPEC_TRACE = "" } }) -- the harness's own registry read is no spec's (see fence.homes)
	if not all.ok then
		stdio.ewrite(`tests/run: cannot fence {root}'s homes: {all.stderr}refusing. Stop and report this.\n`)
		process.exit(1)
	end
	local fenced: { string } = {}
	for line in string.gmatch(all.stdout, "[^\n]+") do
		table.insert(fenced, line)
	end
	local ceilings = table.concat(fenced, ":")
	-- the guards protect the repository git finds here; finding none refuses, never "nothing to protect" (code review
	-- 002 F1): the tripwire, the protected paths and the fence would all read nothing
	if (git({ "rev-parse", "--path-format=absolute", "--git-common-dir" }) or "") == "" then
		stdio.ewrite(
			`tests/run: {here} is in no git repository (or git can't read it); refusing. Stop and report this.\n`
		)
		process.exit(1)
	end
	-- the tripwire tells fixture writes by their author; that only works while this repository has a real identity
	local email = git({ "config", "user.email" }) or ""
	if string.find(email, FIXTURE_EMAIL, 1, true) then
		local origin = git({ "config", "--show-origin", "user.email" }) or ""
		stdio.ewrite(
			`this repository's git identity is a fixture identity ({email}, from {origin}): a check wrote it. `
				.. "Stop and report this; do not repair the repository yourself (zz-test skill).\n"
		)
		process.exit(1)
	end
	return cpuLimit, ceilings
end

-- Runs the exact pre-run repository/config/.cache/CPU-limit checks of `fence.enter()` before serving an all-hit
-- spec-cache shortcut (f0507).
function fence.preflightGuards(root: string)
	local here = shell("pwd -P")
	runPreflightGuards(root, here, `{here}/.cache`)
end

local function resolveScratchBase(here: string): (string, string)
	local raw: string? = nil
	if scratch then
		local resolvedDir, resolveErr = scratch.resolveScratchDir()
		if resolveErr ~= nil then
			stdio.ewrite(`tests/run: {resolveErr}\n`)
			process.exit(2)
		end
		raw = resolvedDir
	else
		local envRaw = process.env.ZN_SCRATCH_DIR
		if envRaw ~= nil and envRaw ~= "" then
			stdio.ewrite("tests/run: ZN_SCRATCH_DIR is set but tests/lib/scratch.luau is missing; refusing\n")
			process.exit(2)
		end
	end
	if raw ~= nil and raw ~= "" then
		local roots: { string } = { here, ROOT }
		local top = git({ "rev-parse", "--show-toplevel" })
		if top and top ~= "" then
			table.insert(roots, top)
		end
		local common = git({ "rev-parse", "--path-format=absolute", "--git-common-dir" })
		if common and common ~= "" then
			table.insert(roots, common)
			table.insert(roots, (string.gsub(common, "/%.git$", "")))
		end
		local phys, err = scratch.validateScratchDir(raw, roots)
		if not phys then
			stdio.ewrite(`tests/run: {err}\n`)
			process.exit(2)
		end
		local tmpDir = `{phys :: string}/tmp`
		fs.writeDir(tmpDir)
		local ok, sErr = scratch.stampNoIndex(tmpDir)
		if not ok then
			stdio.ewrite(`tests/run: cannot stamp {tmpDir}: {sErr or "unknown error"}\n`)
			process.exit(2)
		end
		return tmpDir, phys :: string
	end
	-- Default (c0194): <here>/.cache/.tmp, link-checked and stamped with .metadata_never_index.
	local cache = `{here}/.cache`
	if process.exec("test", { "-L", cache }).ok or fs.isFile(cache) then
		stdio.ewrite(`{cache} is not a plain folder (a symlink or a file); refusing. Stop and report this.\n`)
		process.exit(1)
	end
	fs.writeDir(cache)
	local tmpDir = `{cache}/.tmp`
	if process.exec("test", { "-L", tmpDir }).ok or fs.isFile(tmpDir) then
		stdio.ewrite(
			`{tmpDir} is not a plain folder (a symlink or a file); refusing. Stop and report this.\n`
		)
		process.exit(1)
	end
	fs.writeDir(tmpDir)
	local marker = `{tmpDir}/.metadata_never_index`
	if not process.exec("test", { "-L", marker }).ok and not fs.isDir(marker) and not fs.isFile(marker) then
		pcall(fs.writeFile, marker, "")
	end
	return tmpDir, ""
end

-- Clears unowned pickman-run.* folders in tmpDir (c0194).
local function clearUnownedRuns(tmpDir: string)
	if not fs.isDir(tmpDir) then
		return
	end
	local okR, names = pcall(fs.readDir, tmpDir)
	if not okR or not names then
		return
	end
	for _, name in names do
		if string.sub(name, 1, 12) == "pickman-run." then
			local full = `{tmpDir}/{name}`
			local isLink = process.exec("test", { "-L", full }).ok
			local holds = false
			if not isLink then
				local okO, rec = pcall(fs.readFile, `{full}/.pickman-owner`)
				if okO and rec then
					local pid, recStart = string.match(rec, "^(%d+)\t([^\r\n]*)")
					if pid then
						if alive(pid) then
							local ls = fence.startOf(pid)
							if ls == nil or recStart == "" or recStart == "?" then
								holds = true
							else
								holds = (ls == recStart)
							end
						end
					end
				end
			end
			if fence.clearable(name, isLink, holds) then
				process.exec("rm", { "-rf", full })
			end
		end
	end
end

-- Runs the exact host jail / outer-sandbox safety probe of `fence.enter()` and returns the live `jailMode` string
-- for `PICKMAN_RESULTS.jail` (f0507). Exits 1 if macOS is inside an unsafe outer sandbox.
local function currentEnvTable(): { [string]: string }
	local out: { [string]: string } = {}
	for k, v in process.env do
		if type(k) == "string" and type(v) == "string" then
			out[k] = v
		end
	end
	return out
end

local function isOuterConfined(): boolean
	if process.os ~= "macos" then
		return false
	end
	local fenceSh = `{ROOT}/z-nile/lib/fence.sh`
	if not fs.isFile(fenceSh) then
		return false
	end
	local ok, r = pcall(process.exec, "bash", {
		"-c",
		'. "$1" && _pickman_signal_jail_outer_confined',
		"_",
		fenceSh,
	})
	return ok and r.ok
end

function fence.preflightJail(here: string, cache: string): string
	local tmpBase = resolveScratchBase(here)
	if process.os ~= "macos" then
		return "none (not macOS: environment guards only)"
	end
	if testpool then
		local envMap = currentEnvTable()
		local bin = testpool.findBinary(ROOT, envMap, guarded(here))
		if bin ~= nil and not isOuterConfined() then
			if testpool.canSandbox(bin, envMap) then
				return "sandbox-exec"
			end
		end
	end
	local made = process.exec("mktemp", { "-d", `{tmpBase}/pickman-run.XXXXXX` })
	if not made.ok then
		stdio.ewrite(`tests/run: could not make the run's temp folder: {made.stderr}\n`)
		process.exit(1)
	end
	local runTemp = resolved((string.gsub(made.stdout, "%s+$", "")))
	local me = myPid()
	if scratch then
		scratch.writeOwner(runTemp, me, fence.startOf(me))
	end
	local _, jailed = jail(here, cache, runTemp)
	pcall(fs.removeDir, runTemp)
	return jailed
end

-- c0524 (G2): names the prebuilt Go zn (ZN_PREBUILT_ZN, <root>/.cache/bin/zn, built by tests/run before the jail) in
-- `env`, the environment of the jailed child, when this run has one; a fixture checkout's ./zn runs it in the jail,
-- where nothing can be built. Returns `env`.
function fence.passPrebuiltZn(env: { [string]: string }): { [string]: string }
	local prebuilt = process.env.ZN_PREBUILT_ZN or ""
	if prebuilt ~= "" then
		env.ZN_PREBUILT_ZN = prebuilt
	end
	return env
end

function fence.enter()
	local here = shell("pwd -P")
	if guarded(here) then
		local lock = `{process.env[MARKER]}/.cache/tests-run.lock`
		if fs.isDir(lock) then
			local me = myPid()
			-- the record and its start id are one file, written whole: a reader sees no record, or both
			writeWhole(`{lock}/pid-{me}`, fence.startOf(me) or "", me)
		end
		return
	end
	local tmpBase, resolvedScratch = resolveScratchBase(here)
	local cache = `{here}/.cache`
	local cpuLimit, ceilings = runPreflightGuards(ROOT, here, cache)
	local lanes = workerLanes()
	process.env.PICKMAN_WORKER_LANES = lanes

	-- Pre-jailed macOS znlive worker pool path (f0616): avoids per-invocation sandbox-exec, perl REAPER/SWEEPER,
	-- bash pickman_fence, and browser-guard re-exec while preserving every fence, c0610, and tripwire invariant.
	if process.os == "macos" and testpool then
		local envMap = currentEnvTable()
		local bin = testpool.findBinary(ROOT, envMap, false)
		if bin ~= nil and (envMap.ZN_LIVE_BIN == nil or envMap.ZN_LIVE_BIN == "") then
			-- Before c0194 lands on main, main's znlive pool lacks the .tmp deny rule and scratch base;
			-- fall back to the direct sandbox-exec path until main has c0194's profile.go.
			local mainRoot = string.match(bin, "^(.*)/[^/]+/bin/znlive$")
			if mainRoot and mainRoot ~= "" then
				local okProf, profText =
					pcall(fs.readFile, `{mainRoot}/z-nile/go/internal/testpool/profile.go`)
				if not okProf or string.find(profText, "/.tmp", 1, true) == nil then
					bin = nil
				elseif resolvedScratch ~= "" then
					local okTypes, typesText =
						pcall(fs.readFile, `{mainRoot}/z-nile/go/internal/testpool/types.go`)
					if not fence.poolSupportsScratch(resolvedScratch, if okTypes then typesText else nil) then
						bin = nil
					end
				end
			end
		end
		if bin ~= nil and not isOuterConfined() then
			local lock = `{cache}/tests-run.lock`
			takeLock(lock)
			local before = snapshot(cache)
			local homeRel = if here == ROOT
				then "."
				elseif string.sub(here, 1, #ROOT + 1) == ROOT .. "/" then string.sub(here, #ROOT + 2)
				else ""
			local runner = if fs.isFile("tests/run.luau") then "tests/run" else "z-nile/tests/run"
			local cmd: { string } = { "lune", "run", runner, "--" }
			for _, a in process.args do
				if a ~= "--" then
					table.insert(cmd, a)
				end
			end
			local ceilList: { string } = {}
			for entry in string.gmatch(ceilings, "[^:]+") do
				table.insert(ceilList, entry)
			end
			local realGitDirs: { string } = {}
			local common = git({ "rev-parse", "--path-format=absolute", "--git-common-dir" })
			if common and common ~= "" then
				table.insert(realGitDirs, common)
			end
			for rg in string.gmatch(process.env.PICKMAN_FENCE_REAL_GIT or "", "[^:]+") do
				table.insert(realGitDirs, rg)
			end
			local luneVerRes = process.exec("lune", { "--version" })
			local luneVer = if luneVerRes.ok then trim(luneVerRes.stdout) else ""
			local pin = testpool.toolPin(ROOT, bin, luneVer, resolvedScratch)
			local poolEnv = currentEnvTable()
			fence.passPrebuiltZn(poolEnv)
			poolEnv.PICKMAN_WORKER_LANES = lanes
			poolEnv.PATH = fence.stepPath(process.env.PATH or "")
			local mode, code = testpool.exec({
				bin = bin,
				checkoutRoot = ROOT,
				home = homeRel,
				cwd = here,
				toolPin = pin,
				cpuLimit = cpuLimit,
				ceilings = ceilList,
				realGitDirs = realGitDirs,
				scratchDir = resolvedScratch,
				statusDir = tmpBase,
				command = cmd,
				env = poolEnv,
			})
			if mode == "ran" then
				for _, name in fs.readDir(cache) do
					if process.exec("test", { "-L", `{cache}/{name}` }).ok then
						process.exec("rm", { "-f", `{cache}/{name}` })
					end
				end
				local after = snapshot(cache)
				local changed = changes(before, after)
				if code == 0 and #changed == 0 and scratch then
					scratch.sweepCacheFixtures(cache)
				end
				pcall(fs.removeDir, lock)
				if scratch then
					scratch.sweepTmpDir(tmpBase, nil)
				end
				if #changed > 0 then
					for _, name in fs.readDir(cache) do
						if string.match(name, "^spec%-cache%-stage%-.*%.json$") ~= nil then
							pcall(fs.removeFile, `{cache}/{name}`)
						end
					end
					stdio.ewrite(
						`\nREPOSITORY CHANGED during the test run: a check must never touch the real repository (zz-test skill).\n{table.concat(
							changed,
							"\n"
						)}\nStop and report this; do not repair the repository yourself.\n`
					)
					code = if code == 0 then 1 else code
				end
				process.exit(code)
			end
			pcall(fs.removeDir, lock)
		end
	end
	-- decide the jail first: a run that must refuse does so before it takes the lock
	-- the run's own temp folder, outside the checkout (a spec's `mktemp -d` must land outside .cache) and fresh,
	-- so nothing outside the jail runs from it; removed when the run ends
	local made = process.exec("mktemp", { "-d", `{tmpBase}/pickman-run.XXXXXX` })
	if not made.ok then
		stdio.ewrite(`tests/run: could not make the run's temp folder: {made.stderr}\n`)
		process.exit(1)
	end
	local runTemp = resolved((string.gsub(made.stdout, "%s+$", "")))
	local me = myPid()
	local myStart = fence.startOf(me)
	writeWhole(`{runTemp}/.pickman-owner`, `{me}\t{myStart or "?"}\n`, me)
	if scratch then
		scratch.writeOwner(runTemp, me, myStart)
	end
	if process.os == "macos" then
		-- macOS mktemp ignores TMPDIR without a template and uses the user temp folder, which the jail closes
		fs.writeDir(`{runTemp}/bin`)
		fs.writeFile(`{runTemp}/bin/mktemp`, fence.MKTEMP_SHIM)
		process.exec("chmod", { "+x", `{runTemp}/bin/mktemp` })
	end
	local prefix, jailed = jail(here, cache, runTemp)
	if string.sub(jailed, 1, 14) == "outer sandbox " then
		-- the lock code runs here, inside that sandbox: fence.alive must read its refusals as "alive" (review 001 F3)
		process.env.PICKMAN_TEST_JAIL = jailed
	end
	clearUnownedRuns(tmpBase)
	local lock = `{cache}/tests-run.lock`
	takeLock(lock)
	local before = snapshot(cache)
	local argv = {
		"-c",
		"unset PICKMAN_REAP_SWEPT PICKMAN_REAP_CACHE PICKMAN_REAP_TOP ZN_SCRATCH_DIR PICKMAN_TEST_SCRATCH_BASE "
			.. table.concat(fence.STEP_VARS, " ")
			.. " "
			.. table.concat(fence.CLI_VARS, " ")
			.. '; PATH="$7"; { [ ! -f "$4/z-nile/lib/cpu.sh" ] || { . "$4/z-nile/lib/cpu.sh" && zn_lower_cpu "$6"; }; } && . "$4/z-nile/lib/fence.sh" && { old=$IFS; IFS=:; for d in $5; do pickman_fence_ceiling "$d" || exit 1; done; IFS=$old; } && pickman_fence "$1" specs "$2" && export PICKMAN_TEST_FENCE="$1" PICKMAN_TEST_JAIL="$2" TMPDIR="$3" PATH="$3/bin:$PATH" && { [ -z "$8" ] || export PICKMAN_TEST_SCRATCH_BASE="$8"; } && shift 8 && runner=tests/run; [ -f tests/run.luau ] || runner=z-nile/tests/run; exec lune run "$runner" -- "$@"',
		"_",
		here,
		jailed,
		runTemp,
		ROOT,
		ceilings,
		tostring(cpuLimit),
		fence.stepPath(process.env.PATH or ""),
		fence.scratchBaseFor(resolvedScratch, tmpBase),
	}
	for _, a in process.args do
		if a ~= "--" then
			table.insert(argv, a)
		end
	end
	local command = "bash"
	if #prefix > 0 then
		command = prefix[1]
		local rest = table.move(prefix, 2, #prefix, 1, {})
		table.insert(rest, "bash")
		for _, a in argv do
			table.insert(rest, a)
		end
		argv = rest
	end
	-- through the launcher: the specs get their own process group, which is stopped when they end, before the
	-- second snapshot, so nothing they left behind changes the repository after it
	local launched = { "-e", REAPER, command }
	for _, a in argv do
		table.insert(launched, a)
	end
	-- the launcher's own settings (PICKMAN_REAP_*) reach it alone: the bash line above unsets them for the specs
	local launchEnv: { [string]: string } = {
		PICKMAN_REAP_CACHE = cache,
		PICKMAN_REAP_SWEPT = if prefix[1] == "sandbox-exec" then "1" else "",
		PICKMAN_REAP_TOP = myPid(),
	}
	-- c0524 (G2): the Go zn the runner built before the jail, which a fixture's ./zn inside the jail runs
	fence.passPrebuiltZn(launchEnv)
	local r = process.exec("perl", launched, {
		stdio = "forward",
		env = launchEnv,
	})
	-- with the specs stopped, unlink any symlink one swapped in at the top of .cache (review 006 F1); the launcher
	-- did so already, this is belt and braces
	for _, name in fs.readDir(cache) do
		if process.exec("test", { "-L", `{cache}/{name}` }).ok then
			process.exec("rm", { "-f", `{cache}/{name}` })
		end
	end
	local after = snapshot(cache)
	local code = r.code
	local changed = changes(before, after)
	if code == 0 and #changed == 0 and scratch then
		scratch.sweepCacheFixtures(cache)
	end
	pcall(fs.removeDir, lock)
	pcall(fs.removeDir, runTemp)
	if scratch then
		scratch.sweepTmpDir(tmpBase, runTemp)
	end
	if #changed > 0 then
		for _, name in fs.readDir(cache) do
			if string.match(name, "^spec%-cache%-stage%-.*%.json$") ~= nil then
				pcall(fs.removeFile, `{cache}/{name}`)
			end
		end
		stdio.ewrite(
			`\nREPOSITORY CHANGED during the test run: a check must never touch the real repository (zz-test skill).\n{table.concat(
				changed,
				"\n"
			)}\nStop and report this; do not repair the repository yourself.\n`
		)
		code = if code == 0 then 1 else code
	end
	process.exit(code)
end

return fence
