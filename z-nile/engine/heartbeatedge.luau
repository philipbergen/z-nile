--!strict
-- The work heartbeat's edge (c0265): the one place that reads and writes the heartbeat branches and asks origin who holds
-- what. The rules are heartbeat.luau; the commands are cmd/beat.luau, cmd/lost.luau and cmd/status.luau.
local board = require("./board")
local cliLib = require("./cli")
local dispatcherLib = require("./dispatcher")
local frontLib = require("./front")
local fs = require("@lune/fs")
local gitroot = require("./gitroot")
local guardLib = require("./guard")
local heartbeat = require("./heartbeat")
local originLib = require("./origin")
local process = require("@lune/process")
local projects = require("./projects")
local publish = require("./publish")
local reap = require("./reap")
local sh = require("../lib/sh")
local stamps = require("./stamps")
local statusLib = require("./status")
local stdio = require("@lune/stdio")
local store = require("./store")
local task = require("@lune/task")

local hb = {}
hb.task = task

-- A network call of the heartbeat, bounded: it runs in a process group of its own that is killed after ZN_NET_SECONDS
-- (spec runs only; 10 s otherwise), which counts as unreadable. Always `<cmd> <subcommand> ...` from the checkout.
hb.BOUND =
	[[use POSIX ":sys_wait_h"; my $n = shift; my $pid = fork(); if (!$pid) { setpgrp(0,0); exec(@ARGV) or exit 127 } my $t = time + $n; while (1) { my $k = waitpid($pid, WNOHANG); if ($k == $pid) { exit($? & 127 ? 128 + ($? & 127) : $? >> 8) } if (time >= $t) { kill "KILL", -$pid; waitpid($pid, 0); exit 124 } select(undef, undef, undef, 0.05) }]]
-- Whether this process runs inside a spec or a fenced check (the guards' answer, asked once): the only runs that honour
-- ZN_NOW, ZN_BEAT_EVERY and ZN_NET_SECONDS.
hb.specRunCache = nil :: boolean?
function hb.specRun(): boolean
	if hb.specRunCache == nil then
		hb.specRunCache = guardLib.checking()
	end
	return hb.specRunCache == true
end

function hb.netRun(cmdName: string, args: { string }): sh.Result
	local secs = heartbeat.setting(process.env, "ZN_NET_SECONDS", 10, hb.specRun())
	local a = { "-e", hb.BOUND, tostring(secs), cmdName }
	for _, x in args do
		table.insert(a, x)
	end
	local r = sh.run("perl", a)
	if not r.ok and sh.trim(r.stderr) == "" then
		return { ok = false, code = r.code, stdout = r.stdout, stderr = `timed out after {secs} s\n` }
	end
	return r
end

-- hb.netRun, retried once after a second when a sibling checkout holds the lock of a ref both fetch into (the refs under
-- refs/remotes/origin and refs/zn/hb-seen are shared by every worktree); a second failure is the answer.
function hb.netRetry(cmdName: string, args: { string }): sh.Result
	local r = hb.netRun(cmdName, args)
	if not r.ok and string.find(r.stderr, "cannot lock ref", 1, true) then
		task.wait(1)
		return hb.netRun(cmdName, args)
	end
	return r
end

function hb.hbNow(): number
	return heartbeat.clock(process.env, os.time(), hb.specRun())
end

-- Every heartbeat branch on origin: one fetch into refs/zn/hb-seen, then one listing. Beats, the problems (a branch that
-- is not a beat, with its cure), and an error when the branches could not be read.
function hb.readBeats(): ({ heartbeat.Beat }, { string }, string?)
	local f =
		hb.netRetry("git", { "fetch", "-q", "--prune", "origin", `+{heartbeat.PREFIX}*:refs/zn/hb-seen/*` })
	if not f.ok then
		return {}, {}, sh.trim(f.stderr .. f.stdout)
	end
	local l =
		sh.run("git", { "for-each-ref", "--format=%(refname) %(objectname) %(subject)", "refs/zn/hb-seen/" })
	if not l.ok then
		return {}, {}, sh.trim(l.stderr)
	end
	local entries: { heartbeat.Entry } = {}
	for line in string.gmatch(l.stdout, "[^\n]+") do
		local ref, sha, subject = string.match(line, "^refs/zn/hb%-seen/(%S+) (%x+) ?(.*)$")
		if ref then
			table.insert(
				entries,
				{ ref = heartbeat.PREFIX .. ref, sha = sha :: string, subject = subject :: string }
			)
		end
	end
	local beats, problems = heartbeat.parse(entries)
	return beats, problems, nil
end

-- What a claim is: an item on origin/main (publish.allowed does not see a retired raft's folder), not done, whose effective state is preparing or active and whose
-- stored status carries a stamp. `since` (the epoch the stamp landed) only when asked: it costs a git log per claim.
function hb.claimsOf(paths: { string }, withSince: boolean, at: string?): { heartbeat.Claim }
	local out, why = hb.claimsRead(paths, withSince, at)
	return out or cliLib.fail(why :: string)
end

-- The same, returning nil and why when the registry cannot be read, for the automatic beat, which never fails the command
-- it rides on (`fail` exits the process and no pcall catches it).
function hb.claimsRead(paths: { string }, withSince: boolean, at: string?): ({ heartbeat.Claim }?, string?)
	local ref = at or "origin/main"
	local roots = originLib.originRoots()
	if not roots then
		return nil, `origin/main has no readable {projects.FILE}`
	end
	local out: { heartbeat.Claim } = {}
	for _, p in paths do
		local fid, file = string.match(p, "/([fdcR]%d%d%d%d)/([^/]+)$")
		if fid and file == `{fid}.md` and publish.allowed(p, roots) and frontLib.stateOfPath(p) ~= "done" then
			local front = frontLib.frontOf(sh.git({ "show", `{ref}:{p}` }))
			local st = statusLib.effective(front, frontLib.stateOfPath(p))
			if (st == "preparing" or st == "active") and statusLib.phrase(front.status) then
				local held = front.status
				local match = { fid }
				if store.isRaftId(fid) and front.issues then
					for m in string.gmatch(front.issues, "%a%d%d%d%d") do
						table.insert(match, m)
					end
				end
				local since: number? = nil
				if withSince then
					local r = sh.run("git", { "log", "-1", "--format=%ct", `-Sstatus: {held}`, ref, "--", p })
					since = if r.ok then tonumber(sh.trim(r.stdout)) else nil
				end
				local claim: heartbeat.Claim =
					{ id = fid, state = st, stamp = held, since = since, match = match }
				table.insert(out, claim)
			end
		end
	end
	return out, nil
end

-- The open pull requests (title and head branch), or nil and why. Asked only when some claim is stale.
function hb.readPrs(): ({ heartbeat.Pr }?, string?)
	local r =
		hb.netRun("gh", { "pr", "list", "--state", "open", "--json", "title,headRefName", "--limit", "200" })
	if not r.ok then
		return nil, sh.trim(r.stderr .. r.stdout)
	end
	local ok, data = pcall(function()
		return require("@lune/serde").decode("json", r.stdout)
	end)
	if not ok or type(data) ~= "table" or (next(data :: any) ~= nil and (data :: any)[1] == nil) then
		return nil, "gh did not answer with a list"
	end
	if #(data :: { any }) >= 200 then
		return nil, "gh listed 200 pull requests: there may be more than it shows"
	end
	local out: { heartbeat.Pr } = {}
	for _, e in data :: { any } do
		table.insert(out, { title = tostring(e.title or ""), head = tostring(e.headRefName or "") })
	end
	return out, nil
end

-- The epoch the heartbeat landed on origin/main: the newest first-parent commit that added its pure module (heartbeat.landingArgs;
-- a squash merge keeps one, a merge commit is read at the merge, and compaction renumbers items, not engine files). Unreadable: math.huge, so a claim that never beat is never lost for
-- lack of it. A claim made at or before it reads `nobeat` until it beats once (the user's decision, 2026-11-08).
function hb.landingEpoch(): number
	local r = sh.run("git", heartbeat.landingArgs())
	return (if r.ok then tonumber(string.match(r.stdout, "%d+")) else nil) or math.huge
end

export type Judged = {
	verdicts: { heartbeat.Verdict },
	problems: { string },
	beatsError: string?,
	prsError: string?,
}

-- The verdicts of every claim on origin/main (paths as originPaths returned them): judged from the beats, then settled
-- (lost or parked) when the pull requests could be read. Whatever cannot be read leaves a stale claim stale: unknown is
-- never lost.
function hb.judgeAll(paths: { string }): Judged
	local claims = hb.claimsOf(paths, true)
	local beats, problems, err = hb.readBeats()
	if err then
		return { verdicts = {}, problems = {}, beatsError = err }
	end
	local verdicts = heartbeat.judge(claims, beats, hb.hbNow(), nil, hb.landingEpoch())
	local anyStale = false
	for _, v in verdicts do
		anyStale = anyStale or v.kind == "stale"
	end
	if not anyStale or #problems > 0 then
		return { verdicts = verdicts, problems = problems }
	end
	local prs, prsErr = hb.readPrs()
	if not prs then
		return { verdicts = verdicts, problems = problems, prsError = prsErr }
	end
	local runs: { [string]: boolean } = {}
	for _, c in claims do
		for _, id in c.match do
			if dispatcherLib.waitsOnUser(gitroot.mainRoot(), id) then
				runs[id] = true
			end
		end
	end
	local parked = heartbeat.parkedBy(prs, claims, runs)
	return { verdicts = heartbeat.settle(verdicts, parked), problems = problems }
end

-- The verdicts of every claim by id, and why none could be relied on (the beats, the pull requests or a malformed beat
-- branch could not be read), for the commands that decide on one claim (a takeover, c0274; a worktree takeover, c0277).
function hb.judgedFor(paths: { string }): ({ [string]: heartbeat.Verdict }, string?)
	local judged: { [string]: heartbeat.Verdict } = {}
	local j = hb.judgeAll(paths)
	for _, v in j.verdicts do
		judged[v.id] = v
	end
	local why = if j.beatsError
		then `heartbeats unreadable: {j.beatsError}`
		elseif j.problems[1] then j.problems[1]
		elseif j.prsError then `pull requests unreadable: {j.prsError}`
		else nil
	return judged, why
end

-- c0276: the verdicts the board marks its cards with: the same reads as `status` (one fetch of main, one of the beat
-- branches, the pull requests only when a claim is stale). Nil, and the board builds without marks, in a protected
-- checkout (asked first, quietly: no remote is read) or without an origin; whatever cannot be read leaves the page
-- built with what is known (unreadable pull requests leave stale claims stale) and says so in one `warning: board:` line.
function hb.boardVerdicts(fresh: boolean): ({ board.Verdict }?, { string })
	local notes: { string } = {}
	if guardLib.guarded(true) or not guardLib.publishing() then
		return nil, notes
	end
	-- each failure is one line on stderr and one note on the page (a rebuild by an agent whose stderr nobody reads must
	-- not leave a page that looks as if nothing is lost)
	local function say(text: string)
		stdio.ewrite(`warning: board: {text}\n`)
		table.insert(notes, text)
	end
	-- total: whatever throws below (a document another checkout moved between two reads) is one warning, never a failed
	-- build; the guard above stays outside it, so a protected checkout stays silent
	local ok, verdicts = pcall(function(): { board.Verdict }?
		if not fresh then
			local f = hb.netRetry("git", { "fetch", "-q", "origin", "main" })
			if not f.ok then
				say("origin/main could not be read; built without lost-work marks")
				return nil
			end
		end
		local readable, paths = originLib.originTree()
		if not readable or originLib.originRoots() == nil then
			say("origin/main's projects could not be read; built without lost-work marks")
			return nil
		end
		local j = hb.judgeAll(paths)
		if j.beatsError then
			say("heartbeats unreadable; built without lost-work marks")
			return nil
		end
		for _, p in j.problems do
			say(p)
		end
		if j.prsError then
			say("pull requests unreadable; stale claims are shown unconfirmed")
		end
		-- the board's own record type: board.luau names no heartbeat type, and a table type with more fields is not one
		local marks: { board.Verdict } = {}
		for _, v in j.verdicts do
			table.insert(marks, { id = v.id, kind = v.kind, silent = v.silent })
		end
		return marks
	end)
	if not ok then
		say("the lost-work marks could not be read; built without them")
		return nil, notes
	end
	return verdicts, notes
end

function hb.silentMinutes(v: heartbeat.Verdict): number
	return math.floor(v.silent / 60)
end

-- The claim stamp origin/main shows for `id`, or nil and why it is not a claim.
function hb.claimStampOf(paths: { string }, id: string): (string?, string)
	local p = frontLib.docPath(paths, id)
	if not p then
		return nil, `{id} is not on origin/main`
	end
	local front = frontLib.frontOf(sh.git({ "show", `origin/main:{p :: string}` }))
	local st = statusLib.effective(front, frontLib.stateOfPath(p :: string))
	if st == "done" then
		return nil, `{id} is done: no claim to beat`
	end
	if (st == "preparing" or st == "active") and statusLib.phrase(front.status) then
		return front.status, ""
	end
	return nil, `{id} is {st} on origin/main: no claim to beat (claim it with ./zn status {id} preparing)`
end

function hb.lostText(id: string, now: string?): string
	return heartbeat.lostText(id, now)
end

-- origin/main's paths for a beat: the fetch is bounded like every network call of the heartbeat. Paths, or nil and why.
function hb.beatPaths(): ({ string }?, string?)
	local f = hb.netRetry("git", { "fetch", "-q", "origin", "main" })
	if not f.ok then
		return nil, sh.trim(f.stderr .. f.stdout)
	end
	local ok, paths = originLib.originTree()
	if not ok then
		return nil, `cannot read origin/main's project roots ({projects.FILE})`
	end
	return paths, nil
end

-- The stamp `id` holds on origin/main now: (stamp, nil), (nil, nil) when it is no longer a claim, (nil, why) unreadable.
function hb.stampNow(id: string): (string?, string?)
	local paths, err = hb.beatPaths()
	if not paths then
		return nil, err
	end
	local current = hb.claimStampOf(paths, id)
	return current, nil
end

-- Pushes one beat for `held`: the plan's branch write (with its lease) and its best-effort deletions. Returns nil when
-- written (or already newer), else the text to say and whether it means the claim was lost (taken over or ended).
function hb.beatOnce(id: string, held: string, remembered: string?): (string?, boolean, string?)
	local lease = remembered -- c0275: the sha this checkout last wrote; a second attempt reads the sha it sees
	for attempt = 1, 2 do
		-- the beats first, then main: a branch seen was seen before the claimed set was read, so a taker's branch
		-- (younger than anything read here) is never judged unclaimed
		local beats, _, err = hb.readBeats()
		if err then
			return err, false
		end
		local paths, perr = hb.beatPaths()
		if not paths then
			return perr, false
		end
		-- one main for the whole attempt: the claimed set and the beat commit's tree and parent all name this sha (sibling
		-- worktrees share origin/main and may fetch it forward at any moment)
		local at = sh.git({ "rev-parse", "origin/main" })
		local claimed: { [string]: boolean } = {}
		local standing, claimsWhy = hb.claimsRead(paths, false, at)
		if not standing then
			return claimsWhy, false
		end
		for _, c in standing do
			claimed[c.stamp] = true
		end
		local now = hb.hbNow()
		local plan = heartbeat.plan(held, now, beats, claimed, now, lease)
		for _, d in plan.delete do
			-- best effort: a refused or hung prune never fails the beat
			hb.netRun("git", { "push", "-q", "origin", `--force-with-lease={d.ref}:{d.lease}`, `:{d.ref}` })
		end
		local w = plan.write
		if w == nil then
			-- already newer: the sha of the branch that is there
			for _, b in beats do
				if b.stamp == held then
					return nil, false, b.sha
				end
			end
			return nil, false
		end
		local tree = sh.git({ "rev-parse", `{at}^\{tree}` })
		local tip = at
		-- authored by the checkout's own identity: a commit made for the real origin is never a fixture-looking one
		-- (the spec runner's tripwire reads a new ref authored @example.invalid as a fixture leak)
		local c = sh.run("git", { "commit-tree", tree, "-p", tip, "-m", w.subject })
		if not c.ok then
			return sh.trim(c.stderr), false
		end
		local sha = sh.trim(c.stdout)
		local r = hb.netRun(
			"git",
			{ "push", "-q", `--force-with-lease={w.ref}:{w.lease}`, "origin", `{sha}:{w.ref}` }
		)
		if r.ok then
			if w.lease == "" then
				-- create-only: a takeover may have landed between the main read and the branch read
				local again, why = hb.stampNow(id)
				if why then
					return why, false
				end
				if again ~= held then
					hb.netRun(
						"git",
						{ "push", "-q", "origin", `--force-with-lease={w.ref}:{sha}`, `:{w.ref}` }
					)
					return hb.lostText(id, again), true
				end
			end
			return nil, false, sha
		end
		lease = nil
		local msg = sh.trim(r.stderr .. r.stdout)
		-- a rejected write: re-read, and learn whether the claim is still this one's
		local nowStamp, why = hb.stampNow(id)
		if why then
			return why, false
		end
		local seen, _, err2 = hb.readBeats()
		if err2 then
			return err2, false
		end
		local verdict = heartbeat.rejected(held, nowStamp, seen)
		if verdict.action == "lost" then
			return hb.lostText(id, nowStamp), true
		end
		if attempt == 2 then
			return msg, false
		end
		-- a lease rejection (git's "stale info") is a co-beater of the same claim: retried silently
		if string.find(msg, "(stale info)", 1, true) == nil then
			stdio.ewrite(`beat: {id}: {msg}\n`)
		end
	end
	return "the beat did not land", false
end

-- c0274: after a takeover published the new stamp, creates the taker's heartbeat branch and deletes the old owner's in
-- ONE atomic push (the user: "the take over deletes the heartbeat branch and creates a new one, this would tell the
-- process that it lost the ownership if it comes back around"). The old owner's lease is the sha read, so a beat that
-- landed meanwhile fails the whole push: re-read and repeat once. A failure after that is said and the takeover stands
-- (main shows the new stamp, so the old owner's stamp-bound beat is refused anyway; the pruner deletes the old branch).
function hb.swapBranches(id: string, old: string, new: string)
	local last = ""
	for _ = 1, 2 do
		local beats, _, err = hb.readBeats()
		if err then
			last = err
			break
		end
		local at = sh.git({ "rev-parse", "origin/main" })
		local now = hb.hbNow()
		local plan = heartbeat.takeoverPlan(old, new, now, beats)
		local w = plan.write :: { ref: string, subject: string, lease: string }
		local c = sh.run(
			"git",
			{ "commit-tree", sh.git({ "rev-parse", `{at}^\{tree}` }), "-p", at, "-m", w.subject }
		)
		if not c.ok then
			last = sh.trim(c.stderr)
			break
		end
		local sha = sh.trim(c.stdout)
		local args = { "push", "-q", "--atomic", `--force-with-lease={w.ref}:{w.lease}` }
		for _, d in plan.delete do
			table.insert(args, `--force-with-lease={d.ref}:{d.lease}`)
		end
		table.insert(args, "origin")
		table.insert(args, `{sha}:{w.ref}`)
		for _, d in plan.delete do
			table.insert(args, `:{d.ref}`)
		end
		local r = hb.netRun("git", args)
		if r.ok then
			return
		end
		last = sh.trim(r.stderr .. r.stdout)
	end
	stdio.ewrite(`takeover: {id}: the heartbeat branch swap failed ({last}); the claim stands\n`)
end

-- ---- c0275: automatic beats ----
-- A claim beats from the moment it is made, every `./zn` command in its worktree keeps it alive (one beat per interval, no
-- network call inside it), long commands tick while they run, and a background beater (`beat --watch` under `./zn run`)
-- keeps it alive while the session thinks or waits. All of it is best effort: a beat never fails the command it rides on.

-- The worktree's throttle mark for a claim, `.cache/tracker-beats/<id>` (`<stamp> <epoch> <sha>`). The main checkout holds
-- no work: it never writes or reads one (the dispatcher's and `ready`'s beats there are ref pushes only).
hb.MARKS = ".cache/tracker-beats"
hb.BEATER_DIR = ".cache/tracker-beater"

function hb.beaterFile(id: string): string
	return `{hb.BEATER_DIR}/{id}`
end

function hb.markFile(id: string): string
	return `{hb.MARKS}/{id}`
end

function hb.readMark(id: string): heartbeat.Mark?
	local f = hb.markFile(id)
	return if fs.isFile(f) then heartbeat.markParse(fs.readFile(f)) else nil
end

function hb.writeMark(id: string, m: heartbeat.Mark)
	if hb.inMain() then
		return
	end
	-- best effort: the mark only throttles. `writeReplacing` runs a script by this checkout's absolute path, so it fails in a
	-- worktree renamed while a beat was under way, and the beater must live to say that its worktree is gone
	pcall(function()
		fs.writeDir(hb.MARKS)
		sh.writeReplacing(hb.markFile(id), heartbeat.markText(m))
	end)
end

-- The worktree's local state of a claim ends (its mark and its beater's pid file; the beater loop itself stops, since its
-- worktree no longer holds the claim).
function hb.dropMark(id: string)
	if fs.isFile(hb.markFile(id)) then
		fs.removeFile(hb.markFile(id))
	end
	if fs.isFile(hb.beaterFile(id)) then
		fs.removeFile(hb.beaterFile(id))
	end
end

function hb.markIds(): { string }
	local out: { string } = {}
	if fs.isDir(hb.MARKS) then
		for _, f in fs.readDir(hb.MARKS) do
			table.insert(out, f)
		end
	end
	table.sort(out)
	return out
end

-- Whether an automatic beat may run here at all: the same answer every heartbeat path asks. `publishing()` is the engine's
-- own fence answer (it is false in a checkout a check protects), one reader that fails closed: a nested `./zn` in a check
-- or spec flow of the real repository never fetches or pushes.
function hb.mayBeat(): boolean
	return guardLib.publishing(true)
end

-- Whether this is the main checkout, asked once per process (it costs two git calls).
hb.memo = {} :: { main: boolean? }
function hb.inMain(): boolean
	if hb.memo.main == nil then
		hb.memo.main = gitroot.inMainCheckout()
	end
	return hb.memo.main == true
end

-- One beat attempt for the stamp `held` of `id`, with the worktree's mark: it leases on the sha it last wrote and records
-- the attempt, a failed one too (a hung or offline remote then costs one bounded attempt per interval). Returns the text
-- to say and whether it means the claim was lost.
function hb.attempt(id: string, held: string): (string?, boolean)
	local before = if hb.inMain() then nil else hb.readMark(id) -- the main checkout holds no work and no mark
	local ok, msg, lost, sha = pcall(hb.beatOnce, id, held, heartbeat.leaseOf(before, held))
	if not ok then
		return tostring(msg), false
	end
	if lost then
		hb.dropMark(id)
	elseif hb.inMain() or stamps.stampMemory(id) == held then
		-- only while this worktree still holds the claim: a give-back that ran meanwhile is not undone by a late write
		hb.writeMark(id, heartbeat.markAfter(held, hb.hbNow(), before, sha))
	end
	return msg, lost == true
end

-- Says what a beat attempt reported: a lost claim in the words `--watch` uses, any other failure with the item named.
function hb.say(id: string, msg: string?, lost: boolean?)
	if msg then
		stdio.ewrite(if lost then `{msg}\n` else `beat: {id}: {msg}\n`)
	end
end

-- Deletes the heartbeat branch of a stamp no claim holds any more (the claim was given back, stopped or finished). Best
-- effort with a lease on the sha read: a vanished or refused delete never fails the command (the pruner is the backstop).
function hb.dropBranch(ofStamp: string)
	if not hb.mayBeat() then
		return
	end
	pcall(function()
		local beats = hb.readBeats()
		local paths = hb.beatPaths()
		if not paths then
			return
		end
		local at = sh.git({ "rev-parse", "origin/main" })
		local claims = hb.claimsRead(paths, false, at)
		if not claims then
			return
		end
		for _, c in claims do
			if c.stamp == ofStamp then
				return -- another item still holds it: the claim goes on
			end
		end
		for _, b in beats do
			if b.stamp == ofStamp then
				hb.netRun("git", { "push", "-q", "origin", `--force-with-lease={b.ref}:{b.sha}`, `:{b.ref}` })
			end
		end
	end)
end

-- The background beater of a claim held in this worktree (the user, 2026-11-11: "Background beater"). It is
-- `./zn run --time 3600 -- ./zn beat <id> --watch --session <pid>`, started detached (a double fork and a new session,
-- so it outlives the command that started it; `./zn run` stops its command when its starter dies, so the starter is
-- the process that becomes its parent only after it has been left to init) with its output in a log. It ends at its
-- bound, when the claim is restamped, when its session ends and when its worktree goes away.
hb.DAEMON =
	[[use strict; use warnings; use POSIX qw(setsid); my ($dir, $log, @cmd) = @ARGV; my $orig = $$; my $pid = fork; die "fork: $!" unless defined $pid; if ($pid) { print "$pid\n"; exit 0 } setsid(); my $left = 100; while ($left-- > 0 && getppid() == $orig) { select(undef, undef, undef, 0.05) } exit 1 if getppid() == $orig; chdir $dir or exit 1; open STDIN, '<', '/dev/null'; open STDOUT, '>>', $log; open STDERR, '>&', \*STDOUT; exec @cmd or exit 127;]]

-- This process's ancestors, nearest first, as far as the process table can be read.
function hb.ancestors(): { { pid: number, command: string } }
	local chain: { { pid: number, command: string } } = {}
	local at = tonumber(sh.trim(sh.run("sh", { "-c", "echo $PPID" }).stdout))
	while at ~= nil and at > 1 and #chain < 24 do
		local r = sh.run("env", { "LC_ALL=C", "ps", "-o", "ppid=,command=", "-p", tostring(at) })
		local ppid, command = string.match(sh.trim(r.stdout), "^(%d+)%s+(.*)$")
		if not r.ok or ppid == nil or command == nil then
			break
		end
		table.insert(chain, { pid = at, command = command })
		at = tonumber(ppid)
	end
	return chain
end

-- The nearest ancestor of this process that is the session's CLI, nil for any other CLI.
function hb.sessionPid(): number?
	return heartbeat.sessionPid(hb.ancestors())
end

-- Whether the pid in a beater's pid file answers `kill -0`, and whether the process table lists it as a runner of
-- `beat --watch` (nil where it cannot be read; a pid reused by another process within the hour is not one).
function hb.beaterAlive(pid: string): (boolean, boolean?)
	if not sh.run("kill", { "-0", pid }).ok then
		return false, nil
	end
	local read, r = pcall(sh.run, "env", { "LC_ALL=C", "ps", "-o", "command=", "-p", pid })
	if read and (r :: sh.Result).ok and sh.trim((r :: sh.Result).stdout) ~= "" then
		return true, reap.isBeater((r :: sh.Result).stdout)
	end
	return true, nil
end

-- Whether the pid file of `id` names a running beater (see heartbeat.beaterRunning).
function hb.beaterNamed(id: string): boolean
	local file = hb.beaterFile(id)
	if not fs.isFile(file) then
		return false
	end
	local text = fs.readFile(file)
	local pid = string.match(text, "^(%d+)")
	if pid == nil then
		return false
	end
	local alive, listed = hb.beaterAlive(pid)
	return heartbeat.beaterRunning(text, os.time(), alive, listed)
end

-- One start at a time per claim: a lock folder made with mkdir (atomic), taken over when it is more than a minute old (an
-- engine that died while starting). True when this process may start the beater.
function hb.startLock(id: string): boolean
	local lock = hb.beaterFile(id) .. ".lock"
	local script =
		'mkdir "$1" 2>/dev/null && exit 0; if [ -n "$(find "$1" -maxdepth 0 -mmin +1 2>/dev/null)" ]; then rmdir "$1" && mkdir "$1" 2>/dev/null && exit 0; fi; exit 1'
	return sh.run("sh", { "-c", script, "_", lock }).ok
end

-- Starts the beater of `id` when it should run and none does. Best effort, silent: a beater that cannot start only
-- leaves the claim to the beats of the commands run in its worktree.
-- A running beater is seen without the lock (it is stable); "none runs" is decided under the lock, after reading the pid file
-- again, so a command that read "none" before another wrote the file starts nothing (final-review F6). The lock is released
-- on every path (review-005 F2).
function hb.ensureBeater(id: string)
	local facts = {
		dispatched = process.env.ZN_DISPATCH == "1",
		main = hb.inMain(),
		guarded = guardLib.guarded(true),
		running = false,
		held = hb.inMain() or stamps.stampMemory(id) ~= "",
		specRun = hb.specRun(),
		forced = process.env.ZN_BEATER == "1",
	}
	if not heartbeat.beaterStart(facts) or hb.beaterNamed(id) then
		return
	end
	fs.writeDir(hb.BEATER_DIR)
	if not hb.startLock(id) then
		return -- another command is starting it
	end
	local lock = hb.beaterFile(id) .. ".lock"
	local ok, err = pcall(function(): string?
		if hb.beaterNamed(id) then
			return nil -- one started while this command waited for the lock
		end
		local top = sh.git({ "rev-parse", "--show-toplevel" })
		-- the process table may be unreadable (a sandbox): the beater is then bound by its time and its worktree only
		local readable, session = pcall(hb.sessionPid)
		local argv = heartbeat.beaterArgv(top, id, if readable then session else nil)
		fs.writeDir(hb.BEATER_DIR)
		-- ZN_MEASURED: the beater is not a measured piece of the claim's work (`./zn run` would add its hour to the ticket's spend)
		local args = { "ZN_MEASURED=1", "perl", "-e", hb.DAEMON, top, `{hb.BEATER_DIR}/{id}.log` }
		for _, a in argv do
			table.insert(args, a)
		end
		local r = sh.run("env", args)
		local pid = string.match(sh.trim(r.stdout), "^(%d+)$")
		if r.ok and pid then
			sh.writeReplacing(hb.beaterFile(id), `{pid} {os.time() + heartbeat.BEATER_SECONDS}`)
		end
		return nil
	end)
	sh.run("rmdir", { lock })
	if not ok then
		error(err, 0)
	end
end

-- Whether another beater of `id` already runs: the pid file names a live runner of `beat --watch` that is not an ancestor
-- of this process (the file names this loop's own runner). A duplicate, started by a command that raced or by an interrupted
-- start, ends at once (review-005 F2). Unreadable process tables answer no.
function hb.otherBeater(id: string): string?
	local file = hb.beaterFile(id)
	local text = if fs.isFile(file) then fs.readFile(file) else ""
	local pid = string.match(text, "^(%d+)")
	if pid == nil then
		return nil
	end
	local alive, listed = hb.beaterAlive(pid)
	if not alive or listed ~= true then
		return nil
	end
	local read, chain = pcall(hb.ancestors)
	if not read or #chain == 0 then
		return nil
	end
	for _, p in chain do
		if tostring(p.pid) == pid then
			return nil
		end
	end
	return pid
end

-- The first beat of a claim just published (an issue's, a raft's, a takeover's after its swap): best effort, said on
-- stderr while the claim stands. In a worktree it also writes the throttle mark, whether or not the beat landed (so a
-- claim whose first beat failed is beaten by the worktree's next command after an interval), and starts the beater.
function hb.firstBeat(id: string, held: string)
	if not hb.mayBeat() then
		return
	end
	local ok, err = pcall(function()
		local msg, lost = hb.attempt(id, held)
		hb.say(id, msg, lost)
		if not lost then
			hb.ensureBeater(id)
		end
	end)
	if not ok then
		stdio.ewrite(`beat: {id}: {err}\n`)
	end
end

-- A claim given back, stopped or finished: its worktree stops beating it and its heartbeat branch goes.
function hb.ended(id: string, ofStamp: string?)
	hb.dropMark(id)
	if ofStamp ~= nil and ofStamp ~= "" then
		hb.dropBranch(ofStamp)
	end
end

-- Every claim this worktree holds a mark for: dropped with a word when it was taken over or ended (a takeover or a
-- give-back), else beaten when due (and its beater started when none runs). One fetch of main for all of them. Never
-- fails the caller; a long command calls it again at every interval while it runs.
function hb.autobeat(): string?
	local ids = hb.markIds() -- one folder read first: a worktree with no claim pays nothing more
	if #ids == 0 or hb.inMain() or not hb.mayBeat() then
		return nil
	end
	local now = hb.hbNow()
	local every = heartbeat.setting(process.env, "ZN_BEAT_EVERY", heartbeat.INTERVAL, hb.specRun())
	local paths: { string }? = nil
	local err: string? = nil
	local read = false
	for _, id in ids do
		local ok, said = pcall(function(): string?
			local mark = hb.readMark(id)
			if mark == nil then
				hb.dropMark(id) -- damaged: nothing to bind a beat to
				return nil
			end
			hb.ensureBeater(id)
			if not heartbeat.due(mark.epoch, now, every) then
				return nil
			end
			if not read then
				paths, err = hb.beatPaths()
				read = true
			end
			if paths == nil then
				hb.writeMark(id, heartbeat.markAfter(mark.stamp, now, mark, nil))
				return `beat: {id}: {err}`
			end
			local current = hb.claimStampOf(paths, id)
			local held = heartbeat.holds(mark.stamp, current)
			if held == "taken" or held == "ended" then
				hb.dropMark(id)
				-- a prep that ended normally and an item later readied (preparing-… then active-…) is an ended claim, not a taken one
				local told = if heartbeat.lostKind(mark.stamp, current) == "taken" then current else nil
				return `{hb.lostText(id, told)}{if told then ": stop working it" else ""}`
			end
			local msg, lost = hb.attempt(id, mark.stamp)
			return if msg == nil then nil elseif lost then msg else `beat: {id}: {msg}`
		end)
		if not ok then
			stdio.ewrite(`beat: {id}: {said}\n`)
		elseif said then
			stdio.ewrite(`{said}\n`)
		end
	end
	return nil
end

-- c0275: the start and the end of a command's automatic beats (main.luau's last lines call them: the chunk is at Luau's
-- limit of local registers, so no top-level local holds the ticker). `readOnly`: the command is on the READ_ONLY list.
function hb.begin(name: string, readOnly: boolean)
	if readOnly or name == "beat" or name == "reap" then
		return
	end
	local ok, why = pcall(hb.autobeat)
	if not ok then
		stdio.ewrite(`beat: {why}\n`)
	end
	if heartbeat.LONG_COMMANDS[name] and #hb.markIds() > 0 then
		local held: any = hb
		held.ticker = hb.task.spawn(function()
			local every = heartbeat.setting(process.env, "ZN_BEAT_EVERY", heartbeat.INTERVAL, hb.specRun())
			while true do
				hb.task.wait(every)
				local ticked, e = pcall(hb.autobeat)
				if not ticked then
					stdio.ewrite(`beat: {e}\n`)
				end
			end
		end)
	end
end

function hb.finish()
	local held: any = hb
	if held.ticker then
		hb.task.cancel(held.ticker)
		held.ticker = nil
	end
end

return hb
