--!strict
-- Tracker CLI command `reap`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local dc = require("../discardedge")
local guardLib = require("../guard")
local process = require("@lune/process")
local reapLib = require("../reap")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")

-- `reap` finds this user's leaked processes (z-nile/engine/reap.luau decides; this reads `ps` and `lsof` and signals,
-- zz-test skill, "Bounded commands"). Returns true when a leak could not be stopped.
local function reapRun(opts: { [string]: { string } }): boolean
	local quiet = opts["--quiet"] ~= nil
	if process.os ~= "macos" then
		if quiet then
			return false -- `--auto` on another host: the reaper reads BSD `ps`, so there is nothing to do
		end
		stdio.ewrite("reap: supported on macOS only (it reads BSD ps and lsof)\n")
		process.exit(2)
	end
	local function num(flag: string, default: number): number
		local v = opts[flag] and opts[flag][1]
		if v == nil then
			return default
		end
		if not string.match(v, "^%d+$") then
			stdio.ewrite(`reap: {flag} needs a whole number of seconds\n`)
			process.exit(2)
		end
		return tonumber(v) :: number
	end
	local listing = "pid=,ppid=,uid=,etime=,time=,lstart=,command="
	local procs, problems = reapLib.parse(sh.must("env", { "LC_ALL=C", "ps", "-axww", "-o", listing }))
	if #problems > 0 then
		-- one line under --quiet: a host whose `ps` prints another layout must not print a page at every sync
		stdio.ewrite(
			if quiet
				then `reap: skipped ({#problems} unreadable ps lines)\n`
				else table.concat(problems, "\n") .. "\n"
		)
		if quiet then
			return false
		end
	end
	local byPid: { [number]: reapLib.Proc } = {}
	for _, pr in procs do
		byPid[pr.pid] = pr
	end
	local psEnv = sh.must("env", { "LC_ALL=C", "ps", "-axww", "-E", "-o", "pid=,command=" })
	for pid, deadline in reapLib.markers(psEnv, procs) do
		byPid[pid].deadline = deadline
	end
	for pid, conv in reapLib.conversations(psEnv, procs) do
		byPid[pid].conversation = conv
	end
	local conversation: string? = opts["--conversation"] and opts["--conversation"][1]
	if conversation ~= nil then
		if
			conversation == ""
			or not string.match(conversation, "^[%w_%-%.]+$")
			or string.find(conversation, "..", 1, true) ~= nil
		then
			stdio.ewrite(`reap: --conversation {conversation} is not a valid conversation id\n`)
			process.exit(2)
		end
	end
	-- the reaper and its ancestors: this process's parent shell is the first
	local me = tonumber(sh.trim(sh.must("sh", { "-c", "echo $PPID" }))) or 0
	local self: { number } = { me }
	local at = byPid[me]
	while at ~= nil and at.ppid > 1 and #self < 64 do
		table.insert(self, at.ppid)
		at = byPid[at.ppid]
	end
	local roots: { string } = opts["--root"] or {}
	local under: number? = if opts["--under"]
		then tonumber(opts["--under"][1])
		elseif opts["--session-end"] then reapLib.sessionRoot(procs, self)
		else nil
	local minAge = num("--min-age", 60)
	local home = process.env.HOME or ""
	local bad = reapLib.checkOptions({
		roots = roots,
		under = if opts["--under"] then under else nil,
		underIsClaude = under ~= nil and byPid[under] ~= nil and reapLib.SESSION_CLIS[reapLib.name(
			byPid[under].command
		)] == true,
		minAge = minAge,
		home = home,
	})
	if bad then
		stdio.ewrite(`reap: {bad}\n`)
		process.exit(2)
	end
	local main = ""
	if #roots == 0 then
		local common = sh.git({ "rev-parse", "--path-format=absolute", "--git-common-dir" })
		main = (string.gsub(common, "/%.git/?$", ""))
	end
	local temp = sh.trim(sh.run("getconf", { "DARWIN_USER_TEMP_DIR" }).stdout)
	local scope = reapLib.scope(
		main,
		sh.trim(sh.must("id", { "-u" })),
		if temp ~= "" then "/private" .. (string.gsub(temp, "/+$", "")) else "",
		roots
	)
	local options: reapLib.Options = {
		uid = tonumber(sh.trim(sh.must("id", { "-u" }))) :: number,
		now = os.time(),
		minAge = minAge,
		grace = 5,
		roots = scope.roots,
		scratch = scope.scratch,
		self = self,
		under = under,
		conversation = conversation,
		sessionAnywhere = scope.sessionAnywhere,
	}
	local want = reapLib.wantCwd(procs, options)
	for i = 1, #want, 200 do
		local chunk = table.move(want, i, math.min(i + 199, #want), 1, {})
		-- lsof exits 1 when some pid is gone; what it printed is still right
		local r = sh.run("lsof", { "-a", "-d", "cwd", "-Fpn", "-p", table.concat(chunk, ",") })
		local current: reapLib.Proc? = nil
		for line in string.gmatch(r.stdout, "[^\n]+") do
			local tag, rest = string.sub(line, 1, 1), string.sub(line, 2)
			if tag == "p" then
				current = byPid[tonumber(rest) :: number]
			elseif tag == "n" and current ~= nil then
				current.cwd = rest
			end
		end
	end
	local targets = reapLib.decide(procs, options)
	local dry = opts["--dry-run"] ~= nil
	local lines: { string } = {}
	local failed = false
	-- Every target's tree is checked first (each process is still the one the snapshot saw: a pid may have been reused;
	-- a changed root leaves its target alone, a changed descendant is left out), then all are signalled together: TERM,
	-- a shared wait of up to two seconds, KILL for what is left. One wait for all keeps a session end inside its budget.
	local stopping: { { target: reapLib.Target, pids: { string } } } = {}
	-- the start time of every process of every tree, read once: a pid whose start time still is the snapshot's is the
	-- same process (a pid may have been reused since)
	local snapshot: { [string]: string } = {}
	for _, t in targets do
		snapshot[tostring(t.proc.pid)] = t.proc.start
		for _, d in t.tree do
			snapshot[tostring(d.pid)] = d.start
		end
	end
	local ids: { string } = {}
	for id in snapshot do
		table.insert(ids, id)
	end
	-- the pids of `ids` that are running now and are still the snapshot's process: one `ps` for all (a zombie is gone)
	local function running(ofIds: { string }): { string }
		if #ofIds == 0 then
			return {}
		end
		local r =
			sh.run("env", { "LC_ALL=C", "ps", "-o", "pid=,stat=,lstart=", "-p", table.concat(ofIds, ",") })
		local same: { [string]: boolean } = {}
		for line in string.gmatch(r.stdout, "[^\n]+") do
			local pid, stat, started = string.match(line, "^%s*(%d+)%s+(%S+)%s+(.-)%s*$")
			if pid and stat and started and string.sub(stat, 1, 1) ~= "Z" and snapshot[pid] == started then
				same[pid] = true
			end
		end
		local left: { string } = {}
		for _, id in ofIds do
			if same[id] then
				table.insert(left, id)
			end
		end
		return left
	end
	local alive: { [string]: boolean } = {}
	for _, id in running(ids) do
		alive[id] = true
	end
	for _, t in targets do
		if dry then
			table.insert(lines, reapLib.line(t, "would stop"))
			continue
		end
		local pids: { string } = {}
		local root = tostring(t.proc.pid)
		if alive[root] then
			table.insert(pids, root)
			for _, d in t.tree do
				if alive[tostring(d.pid)] then
					table.insert(pids, tostring(d.pid))
				end
			end
			table.insert(stopping, { target = t, pids = pids })
		else
			table.insert(lines, reapLib.line(t, "left alone (changed since the snapshot)"))
		end
	end
	local all: { string } = {}
	for _, item in stopping do
		for _, pid in item.pids do
			table.insert(all, pid)
		end
	end
	if #all > 0 then
		sh.run("kill", { "-TERM", table.unpack(all) })
		-- a shared wait, bounded by the clock (two seconds), polling every tenth of a second: one `ps` and one `sleep` a poll
		local left = all
		local deadline = os.time() + 2
		repeat
			left = running(left)
			if #left == 0 then
				break
			end
			sh.run("sleep", { "0.1" })
		until os.time() >= deadline
		left = running(left)
		if #left > 0 then
			sh.run("kill", { "-KILL", table.unpack(left) }) -- only what is still the snapshot's process
			sh.run("sleep", { "0.2" })
		end
	end
	local remaining: { [string]: boolean } = {}
	for _, pid in running(all) do
		remaining[pid] = true
	end
	for _, item in stopping do
		local stuck = false
		for _, pid in item.pids do
			stuck = stuck or remaining[pid] == true
		end
		failed = failed or stuck
		table.insert(lines, reapLib.line(item.target, if stuck then "COULD NOT STOP" else "stopped"))
	end
	if #lines == 0 and not quiet then
		table.insert(lines, "reap: no leaked processes")
	end
	for _, l in lines do
		stdio.ewrite(l .. "\n")
	end
	local log = opts["--log"] and opts["--log"][1]
	if log ~= nil and #targets > 0 then
		-- one appending write per line (O_APPEND is atomic for a line, so two reapers never interleave inside one)
		local when = os.date("%Y-%m-%d %H:%M:%S ") :: string
		for _, l in lines do
			sh.run("sh", { "-c", 'printf "%s\\n" "$1" >> "$2"', "_", when .. l, log })
		end
	end
	return failed
end

return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	if opts["--auto"] == nil then
		-- c0277: a plain `./zn reap` also lists the discarded worktrees left over (their work ended, but they still hold
		-- work that exists nowhere else); it removes none. The session-end and quiet forms say nothing of them.
		if opts["--session-end"] == nil and opts["--quiet"] == nil and not guardLib.guarded(true) then
			local swept, found = pcall(dc.sweepDiscarded, false)
			if swept then
				for _, line in (found :: any).left do
					stdio.ewrite(`reap: discarded worktree left over {line}\n`)
				end
			end
		end
		if reapRun(opts) then
			process.exit(1)
		end
		return
	end
	if guardLib.guarded(true) then
		return
	end
	opts["--quiet"] = { "true" }
	local ok, err = pcall(reapRun, opts)
	if not ok then
		stdio.ewrite(`reap: skipped ({err})\n`)
	end
end
