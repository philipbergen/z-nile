--!strict
-- The work heartbeat's edge (c0265): the one place that reads and writes the heartbeat branches and asks origin who holds
-- what. The rules are heartbeat.luau; the commands are cmd/beat.luau, cmd/lost.luau and cmd/status.luau.
local cliLib = require("./cli")
local dispatcherLib = require("./dispatcher")
local frontLib = require("./front")
local gitroot = require("./gitroot")
local guardLib = require("./guard")
local heartbeat = require("./heartbeat")
local originLib = require("./origin")
local process = require("@lune/process")
local projects = require("./projects")
local publish = require("./publish")
local sh = require("../lib/sh")
local statusLib = require("./status")
local stdio = require("@lune/stdio")
local store = require("./store")

local hb = {}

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
		require("@lune/task").wait(1)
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
	local ref = at or "origin/main"
	local roots = originLib.originRoots() or cliLib.fail(`origin/main has no readable {projects.FILE}`)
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
	return out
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
function hb.beatOnce(id: string, held: string): (string?, boolean)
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
		for _, c in hb.claimsOf(paths, false, at) do
			claimed[c.stamp] = true
		end
		local now = hb.hbNow()
		local plan = heartbeat.plan(held, now, beats, claimed, now)
		for _, d in plan.delete do
			-- best effort: a refused or hung prune never fails the beat
			hb.netRun("git", { "push", "-q", "origin", `--force-with-lease={d.ref}:{d.lease}`, `:{d.ref}` })
		end
		local w = plan.write
		if w == nil then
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
			return nil, false
		end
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

return hb
