--!strict
-- Which processes are leaks (c0191): the pure part of `./zn reap`. `parse` reads `ps -axww -E -o pid=,ppid=,uid=,etime=,time=,
-- lstart=,command=` (the command column carries the environment after the arguments, for the user's own processes);
-- `wantCwd` names the processes whose folder must be read next (`lsof`); `decide` says which to stop and why. Nothing
-- here reads or signals a process: engine/cmd/reap.luau does (zz-arch skill: pure over texts, reads at the edge).
-- A process is stopped only on an explicit yes, when all of these hold:
--   - it is the user's, neither the reaper nor one of its ancestors, and neither a detached `git maintenance` / file-system
--     monitor nor anything below one (they are meant to outlive their parent), and (for the ORPHANED rule only) not the
--     watch net's group shell nor anything below it while it is younger than the net's limit (NET_SCRIPT: the kick
--     detaches it on purpose);
--   - it is in scope: its working folder is under one of `roots` (the repository's main checkout, which holds every
--     worktree), or under one of `scratch` (this repository's own Claude session folders and the spec runner's temp
--     folders, named by prefix: another project's folders are not in scope);
--   - and one of:
--     MARKED: a program of TARGETS or INTERPRETERS (never a macOS application) that carries ZN_BOUNDED_DEADLINE (set by
--       `./zn run`) whose time passed more than `grace` seconds ago;
--     ORPHANED: its name is one of ORPHANABLE (the tool programs and interpreters, what a loop or a follow runs: `sleep`,
--       `tail`, `gh`, `grep`, ...) or it is a tool shell, every ancestor up to launchd (pid 1) is one of CHAIN (so no
--       terminal, session or app owns it), and it is older than `minAge`;
--     SESSION END: it is a tool shell of the ending session (`under`: a direct child of the session's `claude` process
--       whose command sources one of Claude Code's shell snapshots), whatever it is running: the shell and everything
--       below it are stopped (a loop runs in the shell itself, and its children are `sleep` and `gh`).
-- Anything not known (a folder that could not be read, an ancestor missing from the table) keeps the process.

local reap = {}

export type Proc = {
	pid: number,
	ppid: number,
	uid: number,
	age: number, -- seconds since it started
	cpu: number, -- CPU seconds used
	start: string, -- `ps lstart`, with the pid it names a process
	command: string, -- the arguments (never the environment: it can hold secrets)
	cwd: string?,
	deadline: string?, -- ZN_BOUNDED_DEADLINE, from `markers`
	conversation: string?, -- ANTIGRAVITY_CONVERSATION_ID, from `conversations`
}

export type Options = {
	uid: number,
	now: number, -- epoch seconds
	minAge: number, -- seconds an orphan must have lived
	grace: number, -- seconds past its deadline that a marked process is given
	roots: { string }, -- folders a process's working folder must be under
	scratch: { string }, -- prefixes of this repository's Claude session folders and the spec runner's temp folders
	self: { number }, -- the reaper's pid and its ancestors
	under: number?, -- an ending session's process: its tool shells, and what runs below them, are leaks too
	conversation: string?, -- agy conversation id passed via --conversation on Stop
	sessionAnywhere: boolean, -- the session rule needs no folder in scope: the shells are the session's by ancestry (the default scope; an explicit --root keeps the folder test)
}

export type Target = { proc: Proc, why: string, tree: { Proc } }

reap.SESSION_CLIS = { claude = true, agy = true } :: { [string]: boolean }

reap.TARGETS =
	{ lune = true, git = true, sh = true, bash = true, perl = true, ["zn-sync-board"] = true } :: { [string]: boolean }
reap.INTERPRETERS = {
	node = true,
	python = true,
	python3 = true,
	ruby = true,
	deno = true,
	bun = true,
	luau = true,
	rojo = true,
} :: { [string]: boolean }
reap.ORPHANABLE = {
	lune = true,
	git = true,
	sh = true,
	bash = true,
	perl = true,
	node = true,
	python = true,
	python3 = true,
	ruby = true,
	deno = true,
	bun = true,
	luau = true,
	rojo = true,
	sleep = true,
	tail = true,
	gh = true,
	grep = true,
	ugrep = true, -- Claude Code's tool shells run `grep` as `ugrep` and `find` as `bfs`
	bfs = true,
	watch = true,
	yes = true,
	caffeinate = true,
	["zn-sync-board"] = true,
} :: { [string]: boolean }
reap.CHAIN = {
	ugrep = true,
	bfs = true,
	sleep = true,
	tail = true,
	gh = true,
	grep = true,
	watch = true,
	yes = true,
	caffeinate = true,
	node = true,
	python = true,
	python3 = true,
	lune = true,
	git = true,
	sh = true,
	bash = true,
	zsh = true,
	perl = true,
	env = true,
	["sandbox-exec"] = true,
	["zn-sync-board"] = true,
} :: { [string]: boolean }

-- `[[dd-]hh:]mm:ss[.cc]` to seconds; nil when it is not one
function reap.seconds(text: string): number?
	local days, rest = string.match(text, "^(%d+)%-(.+)$")
	local d = if days then tonumber(days) :: number else 0
	local parts = {}
	for p in string.gmatch(rest or text, "[^:]+") do
		local n = tonumber(p)
		if n == nil then
			return nil
		end
		table.insert(parts, n)
	end
	if #parts < 2 or #parts > 3 then
		return nil
	end
	local total = 0
	for _, n in parts do
		total = total * 60 + n
	end
	return math.floor(total + d * 86400)
end

-- The processes of a `ps` listing, and the lines that are not one (a problem is named, never skipped silently).
function reap.parse(text: string): ({ Proc }, { string })
	local procs: { Proc } = {}
	local problems: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		local pid, ppid, uid, etime, cpu, start, command = string.match(
			line,
			"^%s*(%d+)%s+(%d+)%s+(%-?%d+)%s+(%S+)%s+(%S+)%s+(%a%a%a %a%a%a +%d+ [%d:]+ %d+)%s+(.*)$"
		)
		local age = if etime then reap.seconds(etime) else nil
		local used = if cpu then reap.seconds(cpu) else nil
		if pid and age and used then
			table.insert(procs, {
				pid = tonumber(pid) :: number,
				ppid = tonumber(ppid) :: number,
				uid = tonumber(uid) :: number,
				age = age,
				cpu = used,
				start = start :: string,
				command = command :: string,
			})
		else
			table.insert(problems, `unreadable ps line: {string.sub(line, 1, 80)}`)
		end
	end
	return procs, problems
end

-- macOS runs every python3 (Homebrew, Command Line Tools, python.org, Xcode) as `.../Python.framework/.../Python.app/Contents/MacOS/Python`
-- (F1 of review 001): that exact form is the interpreter, not a macOS application, so it is read as `python3`.
function reap.isFrameworkPython(command: string): boolean
	local first = string.match(command, "^%s*(%S+)") or ""
	return string.find(first, "/Python.framework/", 1, true) ~= nil
		and string.match(first, "/Python%.app/Contents/MacOS/Python$") ~= nil
end

-- The program's name: the first word of the command, without its folder or a login dash (`-/bin/zsh`).
function reap.name(command: string): string
	local first = string.match(command, "^%s*(%S+)") or ""
	if reap.isFrameworkPython(command) then
		return "python3"
	end
	return string.match((string.gsub(first, "^%-", "")), "([^/]*)$") or first
end

-- The command to show, cut at 100 characters.
function reap.shown(command: string): string
	local c = string.gsub(command, "%s+", " ")
	return if #c > 100 then string.sub(c, 1, 100) .. "..." else c
end

local function under(path: string, root: string): boolean
	local r = (string.gsub(root, "/+$", ""))
	return path == r or string.sub(path, 1, #r + 1) == r .. "/"
end

-- A scratch prefix names a folder (the next character is `/` or, for a worktree session's folder, `--`), or, when it ends
-- in a dot, the start of a folder name that a random suffix follows (`pickman-run.Xy12`)
local function underScratch(path: string, prefix: string): boolean
	if string.sub(prefix, -1) == "." then
		return string.sub(path, 1, #prefix) == prefix
			and string.match(string.sub(path, #prefix + 1), "^[%w]+/?") ~= nil
	end
	local rest = string.sub(path, #prefix + 1)
	return string.sub(path, 1, #prefix) == prefix
		and (rest == "" or string.sub(rest, 1, 1) == "/" or string.sub(rest, 1, 2) == "--")
end

local function inScope(cwd: string?, roots: { string }, scratch: { string }): boolean
	if cwd == nil or cwd == "" then
		return false
	end
	for _, root in roots do
		if root ~= "" and under(cwd, root) then
			return true
		end
	end
	for _, prefix in scratch do
		if prefix ~= "" and underScratch(cwd, prefix) then
			return true
		end
	end
	return false
end

-- A detached `git maintenance` and the file-system monitor are meant to outlive their parent
local function legitGit(p: Proc): boolean
	return reap.name(p.command) == "git"
		and (
			string.find(p.command, "maintenance", 1, true) ~= nil
			or string.find(p.command, "fsmonitor", 1, true) ~= nil
		)
end

-- A legit git, or any ancestor of the process up to launchd is one: the `gc`, `repack` and `pack-objects` a detached
-- maintenance starts are as legitimate as it is
local function underLegitGit(p: Proc, byPid: { [number]: Proc }): boolean
	local at: Proc? = p
	for _ = 1, 64 do
		if at == nil then
			return false
		end
		if legitGit(at) then
			return true
		end
		if at.ppid <= 1 then
			return false
		end
		at = byPid[at.ppid]
	end
	return false
end

-- ZN_BOUNDED_DEADLINE per pid, from `ps -axww -E -o pid=,command=`: the environment follows the arguments,
-- space-separated, so only the text after the arguments `parse` already has for that pid is read (a process whose
-- arguments merely spell `ZN_BOUNDED_DEADLINE=...` has no such variable, and one that changed between the two `ps`
-- calls is not read at all). Only this value is kept, never the rest of the environment. macOS withholds the
-- environment of its own binaries (`sleep`, `perl`, `sh`), so a marked process is found only when it is not one.
function reap.markers(text: string, procs: { Proc }): { [number]: string }
	local byPid: { [number]: Proc } = {}
	for _, p in procs do
		byPid[p.pid] = p
	end
	local out: { [number]: string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		local pid, rest = string.match(line, "^%s*(%d+)%s+(.*)$")
		local proc = if pid then byPid[tonumber(pid) :: number] else nil
		if proc and rest and string.sub(rest, 1, #proc.command) == proc.command then
			local deadline =
				string.match(string.sub(rest, #proc.command + 1), "[ \t]ZN_BOUNDED_DEADLINE=(%d+)")
			if deadline then
				out[proc.pid] = deadline
			end
		end
	end
	return out
end

-- ANTIGRAVITY_CONVERSATION_ID per pid, from the same `ps -axww -E -o pid=,command=` text as `markers` (zero extra `ps`
-- calls), with the same command-prefix guard so arguments spelling the variable name are ignored.
function reap.conversations(text: string, procs: { Proc }): { [number]: string }
	local byPid: { [number]: Proc } = {}
	for _, p in procs do
		byPid[p.pid] = p
	end
	local out: { [number]: string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		local pid, rest = string.match(line, "^%s*(%d+)%s+(.*)$")
		local proc = if pid then byPid[tonumber(pid) :: number] else nil
		if proc and rest and string.sub(rest, 1, #proc.command) == proc.command then
			local conv = string.match(
				string.sub(rest, #proc.command + 1),
				"[ \t]ANTIGRAVITY_CONVERSATION_ID=([%w_%-%.]+)"
			)
			if conv then
				out[proc.pid] = conv
			end
		end
	end
	return out
end

-- The ending session's process: the nearest ancestor of the reaper (`self`, nearest first) in `SESSION_CLIS` (`claude`
-- or `agy`); nil when there is none. Stopping at the nearest session CLI prevents nested sessions from cross-killing.
function reap.sessionRoot(procs: { Proc }, self: { number }): number?
	local byPid: { [number]: Proc } = {}
	for _, p in procs do
		byPid[p.pid] = p
	end
	for _, pid in self do
		local p = byPid[pid]
		if p ~= nil and reap.SESSION_CLIS[reap.name(p.command)] then
			return pid
		end
	end
	return nil
end

-- A `go test` binary built in a temporary go-build* folder (`.../go-build<id>/.../<pkg>.test`).
function reap.isGoTestBinary(command: string): boolean
	local first = string.match(command, "^%s*(%S+)") or ""
	local exe = (string.gsub(first, "^%-", ""))
	if exe == "" or string.find(exe, ".app/Contents/", 1, true) ~= nil then
		return false
	end
	local segs = string.split(exe, "/")
	if #segs < 2 then
		return false
	end
	local base = segs[#segs]
	if #base <= 5 or base == "..test" or string.sub(base, -5) ~= ".test" then
		return false
	end
	for i = 1, #segs - 1 do
		if string.sub(segs[i], 1, 8) == "go-build" then
			return true
		end
	end
	return false
end

-- Detached `cmd.Dir = "/"` go-build*/*.test autostart orphans prove repository scope via their executable path or `--dir`.
function reap.goTestCommandInScope(command: string, roots: { string }, scratch: { string }): boolean
	if not reap.isGoTestBinary(command) then
		return false
	end
	local tokens: { string } = {}
	for tok in string.gmatch(command, "%S+") do
		table.insert(tokens, tok)
	end
	if #tokens == 0 then
		return false
	end
	local exe = (string.gsub(tokens[1], "^%-", ""))
	if inScope(exe, roots, scratch) then
		return true
	end
	for i = 2, #tokens do
		local tok = tokens[i]
		if tok == "--dir" and i < #tokens then
			if inScope(tokens[i + 1], roots, scratch) then
				return true
			end
		elseif string.sub(tok, 1, 6) == "--dir=" then
			if inScope(string.sub(tok, 7), roots, scratch) then
				return true
			end
		end
	end
	return false
end

-- Claude Code runs each Bash command in a shell that sources one of its shell snapshots (`<config>/shell-snapshots/`;
-- the config folder is `~/.claude` unless CLAUDE_CONFIG_DIR says otherwise, so only the last folder is matched)
function reap.isToolShell(command: string): boolean
	return string.find(command, "/shell-snapshots/", 1, true) ~= nil
end

-- Antigravity tool shell shape (`zsh`/`bash`/`sh` invoked with `-c`), used for manual `--under <agy-pid>` without
-- `--conversation`.
function reap.isAgyToolShell(command: string): boolean
	local nm = reap.name(command)
	if nm ~= "zsh" and nm ~= "bash" and nm ~= "sh" then
		return false
	end
	return string.match(command, "^%s*%S+%s+%-c%s+") ~= nil or string.match(command, "^%s*%S+%s+%-c$") ~= nil
end

-- The watch net the kick detaches (d0383 F2). The kick starts it as `bash -c <NET_SCRIPT> zn-watch-net-kick <root> ...`: a
-- subshell whose parent exits at once, so it is an orphan by the rules below, and so is everything under it. Without an
-- exemption the next `./zn sync` or gate start, a minute later, would stop the whole run. Exactly that command shape is
-- exempt, and only while it is younger than the net's own limit (NET_MAX_AGE: its `./zn run --time 3600` and a margin): the
-- script text is compared whole and the shell's $0 is a word no other command uses, so nothing a person or a spec starts
-- by accident matches, and a net that outlived its deadline is an ordinary orphan again.
-- The script is the one `watchcmd.kick` runs; $1 is the checkout, $2 the log, $3 the ready file, $4 the exit file,
-- $5 the net's start limit, $6 the time its rounds may use (empty: NET_SECONDS). The script clears ZN_BOUNDED_DEADLINE, the
-- one marker the reaper's rules read (the ZN_MEASURE* variables only steer the run's own record): a kick made under a
-- bounded run would otherwise hand its deadline to the net's outer `./zn run` wrapper, which waits with the environment it
-- was started with, and the reaper would stop the whole net once that deadline passed. The net now outlives its kicker
-- (NET_DETACH), so that deadline can pass while the net runs: this is what the `unset` is for. On a macOS whose `ps` shows
-- no environment for system bash and perl the reaper cannot see that deadline either way, so the reaper's view is not
-- testable here; the script's effect is (a stub `zn` records the variable it sees: tests/tooling/watch-net-quick). The
-- `ulimit -St` raises the soft CPU limit to the hard one: a kicker's `./zn run` sets both, but a kicker that lowered only the
-- soft one would otherwise make the net's own `./zn run` (which lowers from the soft) shrink the hard limit too. A hard
-- limit below the net's floor is refused by the kick (lib/cpulimit), since it cannot be raised from inside. The shell itself still carries it
-- (its exec-time environment), which is why `decide` skips the net's shell whole while it is young.
reap.NET_ARGV0 = "zn-watch-net-kick"
-- The kick runs `perl -e NET_DETACH bash -c NET_SCRIPT zn-watch-net-kick ...`: perl makes itself a group leader of a new
-- process group and execs the bash, so the net, which stays in that group, is not in the kicker's. A `./zn run` kicker's
-- group kill (when its command ends or its deadline passes) and a terminal's hangup signal to the kicker's group do not
-- reach it; its own `./zn run --time` bounds it. The process the reaper sees is still `bash -c <script> ...`.
-- The net's tree runs with SIGINT and SIGQUIT ignored (bash does that to a `( … ) &` list without job control, and
-- `./zn run` forks before it sets handlers); nothing depends on it: the net is stopped by TERM and KILL (its own bound, the reaper).
reap.NET_DETACH = "setpgrp(0, 0); exec @ARGV or die"
-- The net's own time limit (`./zn run --time`), the one number NET_SCRIPT spells, NET_MAX_AGE and the net's rounds use.
reap.NET_SECONDS = 3600
reap.NET_SCRIPT = `unset ZN_BOUNDED_DEADLINE; ulimit -St "$(ulimit -Ht)" 2>/dev/null; cd "$1" || exit 1; ( ./zn run --own-status --time {reap.NET_SECONDS} -- ./zn watch-net --ready "$3" --start "$5" --limit "$6" > "$2" 2>&1;`
	.. ' echo $? > "$4.tmp"; mv "$4.tmp" "$4" ) > /dev/null 2>&1 & echo $!'
reap.NET_MAX_AGE = reap.NET_SECONDS + 600
reap.BOARD_ARGV0 = "zn-sync-board"
reap.BOARD_SECONDS = 300
reap.BOARD_MAX_AGE = reap.BOARD_SECONDS + 60

function reap.isNet(p: Proc): boolean
	if reap.name(p.command) ~= "bash" or p.age > reap.NET_MAX_AGE then
		return false
	end
	local rest = string.match(p.command, "^%s*%S+ (.*)$") or ""
	local prefix = `-c {reap.NET_SCRIPT} {reap.NET_ARGV0} /`
	return string.sub(rest, 1, #prefix) == prefix
end

-- c0609: detached `./zn sync` board refresh (`zn-sync-board z-nile/lib/bounded.pl --time 300 ... --board-only` or
-- Go `zn-sync-board run --time 300 -- ... --board-only`). Sheltered only under BOARD_MAX_AGE from orphan checks.
function reap.isBoardRefresh(p: Proc): boolean
	return reap.name(p.command) == reap.BOARD_ARGV0
		and p.age <= reap.BOARD_MAX_AGE
		and (string.find(p.command, "bounded.pl", 1, true) ~= nil or string.find(
			p.command,
			"run --time",
			1,
			true
		) ~= nil)
		and string.find(p.command, "--board-only", 1, true) ~= nil
end

-- The net's shell (or detached board refresh), or any ancestor up to launchd
local function underNet(p: Proc, byPid: { [number]: Proc }): boolean
	local at: Proc? = p
	for _ = 1, 64 do
		if at == nil then
			return false
		end
		if reap.isNet(at) or reap.isBoardRefresh(at) then
			return true
		end
		if at.ppid <= 1 then
			return false
		end
		at = byPid[at.ppid]
	end
	return false
end

-- Whether every ancestor up to launchd is one of CHAIN (or a go-build*/*.test binary); false when one is not, or is missing from the table
local function ownerless(p: Proc, byPid: { [number]: Proc }): boolean
	local seen = 0
	local at = p.ppid
	while at ~= 1 do
		seen += 1
		local parent = byPid[at]
		if
			parent == nil
			or seen > 64
			or not (reap.CHAIN[reap.name(parent.command)] or reap.isGoTestBinary(parent.command))
		then
			return false
		end
		at = parent.ppid
	end
	return true
end

-- Pids whose working folder `decide` needs: the user's processes that could be a leak by name, as a tool shell, by a
-- deadline, or as direct children / conversation-matched descendants of an ending session
function reap.wantCwd(procs: { Proc }, opts: Options): { number }
	local want: { number } = {}
	for _, p in procs do
		if p.uid == opts.uid and not table.find(opts.self, p.pid) then
			if
				p.deadline ~= nil
				or reap.ORPHANABLE[reap.name(p.command)]
				or reap.isGoTestBinary(p.command)
				or reap.isToolShell(p.command)
				or (opts.under ~= nil and p.ppid == opts.under)
				or (opts.conversation ~= nil and p.conversation == opts.conversation)
			then
				table.insert(want, p.pid)
			end
		end
	end
	return want
end

-- Descendants of `p` belonging to the same session: stops before any nested `SESSION_CLIS` boundary so an inner
-- `agy`/`claude` session's descendants are never attributed to an outer wrapper. Bounded `for` iteration (zz-arch #9).
local function ownSubtree(p: Proc, procs: { Proc }): { Proc }
	local out: { Proc } = {}
	local inTree: { [number]: boolean } = { [p.pid] = true }
	for _ = 1, #procs do
		local grew = false
		for _, q in procs do
			if
				not inTree[q.pid]
				and inTree[q.ppid]
				and q.pid > 1
				and not reap.SESSION_CLIS[reap.name(q.command)]
			then
				inTree[q.pid] = true
				table.insert(out, q)
				grew = true
			end
		end
		if not grew then
			break
		end
	end
	return out
end

local function treeOf(p: Proc, procs: { Proc }): { Proc }
	local out: { Proc } = {}
	local inTree: { [number]: boolean } = { [p.pid] = true }
	local grew = true
	while grew do
		grew = false
		for _, q in procs do
			if not inTree[q.pid] and inTree[q.ppid] and q.pid > 1 then
				inTree[q.pid] = true
				table.insert(out, q)
				grew = true
			end
		end
	end
	return out
end

-- The leaks among `procs` (each with `cwd` filled in where it could be read), each with why and its descendants.
function reap.decide(procs: { Proc }, opts: Options): { Target }
	local byPid: { [number]: Proc } = {}
	for _, p in procs do
		byPid[p.pid] = p
	end
	local underProc: Proc? = if opts.under ~= nil then byPid[opts.under] else nil
	local underIsAgy = underProc ~= nil and reap.name(underProc.command) == "agy"
	local targets: { Target } = {}
	local taken: { [number]: boolean } = {}
	for _, p in procs do
		if
			p.pid <= 1
			or p.uid ~= opts.uid
			or table.find(opts.self, p.pid)
			or underLegitGit(p, byPid)
			or reap.isNet(p)
			or reap.isBoardRefresh(p)
		then
			continue
		end
		-- the net's group shell itself is never stopped while it is young (it may carry its kicker's deadline); the group below
		-- it is sheltered from the orphan rule only (its detached shape trips that one): a process below it
		-- that is past its own `./zn run` deadline, or belongs to an ending session, is stopped like any other
		local sheltered = underNet(p, byPid)
		local scoped = inScope(p.cwd, opts.roots, opts.scratch)
			or reap.goTestCommandInScope(p.command, opts.roots, opts.scratch)
		-- the session's own tool shell is the session's wherever it has been (a `mktemp -d` clone, `/tmp`): ownership is
		-- known by ancestry, and the folder scope is only a proxy for ownership when the owner is gone
		local sessionShell = false
		if opts.under ~= nil and p.ppid == opts.under then
			if underIsAgy then
				if opts.conversation ~= nil and opts.conversation ~= "" then
					if not reap.SESSION_CLIS[reap.name(p.command)] then
						local hasTarget, hasOther, anyScoped = false, false, scoped
						local function inspect(q: Proc)
							if q.conversation == opts.conversation then
								hasTarget = true
								if inScope(q.cwd, opts.roots, opts.scratch) then
									anyScoped = true
								end
							elseif q.conversation ~= nil and q.conversation ~= "" then
								hasOther = true
							end
						end
						inspect(p)
						for _, q in ownSubtree(p, procs) do
							inspect(q)
						end
						sessionShell = hasTarget and not hasOther and anyScoped
					end
				else
					sessionShell = reap.isAgyToolShell(p.command) and scoped
				end
			else
				sessionShell = reap.isToolShell(p.command) and (scoped or opts.sessionAnywhere)
			end
		end
		if not scoped and not sessionShell then
			continue
		end
		local name = reap.name(p.command)
		local why: string? = nil
		local deadline = p.deadline
		local stamp = if deadline and string.match(deadline, "^%d%d%d%d%d%d%d%d%d%d$")
			then tonumber(deadline)
			else nil
		if
			scoped
			and stamp ~= nil
			and stamp + opts.grace < opts.now
			and (reap.TARGETS[name] or reap.INTERPRETERS[name] or reap.isGoTestBinary(p.command))
			and (
				string.find(p.command, ".app/Contents/", 1, true) == nil or reap.isFrameworkPython(p.command)
			)
		then
			why = `past its ./zn run deadline by {opts.now - stamp}s`
		elseif sessionShell then
			why = "started by the session that is ending"
		elseif
			scoped
			and (reap.ORPHANABLE[name] or reap.isGoTestBinary(p.command) or reap.isToolShell(p.command))
			and p.age >= opts.minAge
			and not sheltered
			and ownerless(p, byPid)
		then
			why = "orphaned (its parent is gone)"
		end
		if why ~= nil then
			table.insert(targets, { proc = p, why = why, tree = treeOf(p, procs) })
			taken[p.pid] = true
		end
	end
	-- a target inside another target's tree is stopped with that tree: it is listed once
	local kept: { Target } = {}
	for _, t in targets do
		local nested = false
		for _, other in targets do
			if other ~= t then
				for _, d in other.tree do
					if d.pid == t.proc.pid then
						nested = true
					end
				end
			end
		end
		if not nested then
			table.insert(kept, t)
		end
	end
	return kept
end

-- The default scope, or the one the caller named (pure, so the facts the edge reads are the only thing it adds): `main` is
-- the repository's main checkout (it holds every worktree), `uid` the user's id, `temp` the physical user temp folder
-- (`/private/var/folders/.../T`, or "" when unknown), `roots` the `--root` folders given. An explicit root replaces every
-- default scope, the session rule's reach included (`sessionAnywhere`), which keeps the end-to-end check safe; with none, the
-- folder is this repository's main checkout, this repository's own Claude session folders (named by the path slug Claude
-- derives from the main checkout: `/` and `.` become `-`) and the runner's temp folders.
export type Scope = { roots: { string }, scratch: { string }, sessionAnywhere: boolean }
function reap.scope(main: string, uid: string, temp: string, roots: { string }): Scope
	if #roots > 0 then
		return { roots = roots, scratch = {}, sessionAnywhere = false }
	end
	local slug = string.gsub(main, "[/%.]", "-")
	local scratch: { string } = { `/private/tmp/claude-{uid}/{slug}` }
	if temp ~= "" then
		table.insert(scratch, `{temp}/claude-{uid}/{slug}`)
		table.insert(scratch, `{temp}/pickman-run.`)
		table.insert(scratch, `{temp}/pickman-guard.`)
	end
	return { roots = { main }, scratch = scratch, sessionAnywhere = true }
end

-- The refusals of the command line (nil when the options are fine): the combinations that turn the reaper on a live
-- machine. `underIsClaude` says the `--under` pid is a `claude` process. Without a `--root` the reaper has its default
-- scope, so it takes no `--under` that is not a session's own process and no age below a minute.
export type Args = { roots: { string }, under: number?, underIsClaude: boolean, minAge: number, home: string }
function reap.checkOptions(a: Args): string?
	for _, root in a.roots do
		local trimmed = (string.gsub(root, "/+$", ""))
		if string.sub(root, 1, 1) ~= "/" or trimmed == "" or trimmed == (string.gsub(a.home, "/+$", "")) then
			return `--root {root} must be an absolute folder that is neither / nor the home folder`
		end
		if string.find("/" .. root .. "/", "/%.%./") then
			return `--root {root} must not contain ..`
		end
	end
	local explicit = #a.roots > 0
	if a.under ~= nil then
		if a.under <= 1 then
			return `--under {a.under} is no session's process`
		end
		if not a.underIsClaude and not explicit then
			return `--under {a.under} is not a claude process: name a --root to use it on other processes`
		end
	end
	if a.minAge < 60 and not explicit then
		return `--min-age {a.minAge} is under 60 seconds: name a --root to use it`
	end
	return nil
end

local function human(seconds: number): string
	if seconds >= 3600 then
		return string.format("%dh%02dm", seconds // 3600, (seconds % 3600) // 60)
	end
	return string.format("%dm%02ds", seconds // 60, seconds % 60)
end

-- One line per leak, for the person who ran the reaper or reads the log.
function reap.line(t: Target, verb: string): string
	local p = t.proc
	local more = if #t.tree > 0 then ` +{#t.tree} child(ren)` else ""
	return `reap: {verb} pid {p.pid}{more}, age {human(p.age)}, cpu {human(p.cpu)}, {t.why}, cwd {p.cwd or "?"}: {reap.shown(
		p.command
	)}`
end

return reap
