--!strict
-- Tracker CLI. Run through ./zn at the repository root (c0114). See z-nile/skills/zz-rules/SKILL.md.
local beathook = require("./beathook")
local cli = require("./cli")
local fs = require("@lune/fs")
local process = require("@lune/process")
local sh = require("../lib/sh")
local spectrace = require("./spectrace")
local stdio = require("@lune/stdio")
local workerlive = require("./workerlive")

local USAGE = [[
usage: ./zn <command> ...
  new issue <f|d|c> <slug> [--raft R0010] [--desc "<line>"] [--fixes <ids>] [--project <name>]
                                                create an issue (emergent if the raft is active) in the project
                                                whose folder you are in, or --project (refused elsewhere)
  new raft <feature|defect|chore> <slug> <issue>... [--single] [--project <name>]
                                                make a raft of new issues (claimed with it) or prepared ones (z-raft)
  fold <R-id> <issue>...                        put prepared, raftless issues into a prepared backlog raft (z-raft)
  unfold <R-id> <issue>...                      take members out of a backlog raft, back to no raft (z-raft)
  recombine <keeper> <other> [<issue>...]       move the other backlog raft's members (all, or those named) into the
                                                keeper; retire the other when it ends up empty (z-raft)
  release <R-id> [--force]                      give back a rafting claim: what carries its stamp goes back to
                                                prepared (design ready) or new (z-raft)
  raft-plan [--apply]                           no default raft (f0464): names ./zn ready <id> for each prepared, raftless issue
  beat <id> [--watch] [--adopt] [--stamp S]     beat a claim: replace its heartbeat branch hb/<stamp> on origin (--watch: every
                                                5 minutes, only under ./zn run --time S -- ./zn beat <id> --watch). A
                                                checkout beats only the claim it made; --adopt takes on one it did not
                                                (--stamp S: only while main still shows S)
  lost                                          list lost claims, longest silent first (a stale claim no pull request
                                                names; status marks them too)
  status [<id>] [<to>]                          list statuses on origin/main, show one, or move one (new|preparing|prepared; ready claims active)
  close <issue> --reason "<why>" [--carry]      close an issue as won't do: publish its closed status and wont_do: reason
                                                (--carry: edit this tree only, landed by the branch's pull request)
  sync [--fetch]                                bring origin/main into this checkout (--fetch: update origin/main only)
  land [-m <message>]                           in a capture worktree: merge origin/main, run the gate, push the capture to main
  stamp <state>                                 print a fresh status stamp (diagnostics)
  run [--time S] [--cpu S] -- <command>         run a command that stops at its limits, when it ends and when you do
                                                (the bounded runner, z-nile/lib/bounded.pl; started before this engine)
  gate-queue                                    print who runs the gate on this machine and who waits, or "no gate is running"
                                                (the machine-wide queue, z-nile/lib/gatequeue.pl; d0426)
  reap [--dry-run] [--min-age S] [--root DIR]... [--under PID | --session-end] [--conversation ID] [--log FILE] [--quiet] [--auto]
                                                stop this user's leaked tool processes: orphans, commands past their
                                                ./zn run deadline, and (at a session end) the session's own
  find <id>                                     print the item's current directory (from where ./zn was run)
  list [backlog|active|done|closed] [<tributary>] [--project <name>]
                                                list items: of --project, of the project whose folder you are
                                                in, or of every project at the checkout's root
  members <R-id>                                print directories of every issue in the raft (from where ./zn was run)
  busy [<path>...]                              list what holds <path>s (default: every project root and promoted-spec
                                                folder): rafts active on origin/main, branches and worktrees that
                                                change them; exits 1 when anything does (read-only)
  check <id>                                    run an item's check.sh (a raft runs its own)
  check-design <id|R-id>                        lint an issue's or raft's design (checks (a)-(d))
  go-status                                     print Go vs Luau command inventory, engine Luau line counts, per-tree spec reach counts, and naming helpers
  renumber <old|item directory> [<new>]         step an id (conflict resolution), or one copy of a duplicated id;
                                                <new> defaults to the next free number (.trackers/next, by one)
  audit                                         check the whole tracker tree: duplicates, documents, the counter
  compact [--force]                             renumber every item from 0001 (a fresh worktree on origin/main)
  remap                                         bring a branch from before a compaction onto the new ids
  migrate                                       rename legacy-named documents to <ID>.md (adds slug: to the frontmatter)
  approve <issue-id> [--check|--publish]       record the human's approval, check it, or publish it to origin/main
  approve [<R-id>] [--walk <issue-id>] [--queue]
                                                walk the owner through every ticket that waits for approval (a raft, one
                                                ticket, or the folder's project): writes a run, starts the CLI on it, then --apply
  approve --ruling <run> <issue-id> approve|change ...   a session writes one ruling; it records nothing
  approve --apply <run>                         the person's y/N for each ruling in a terminal; only this records
  rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons
                                                send an issue back to idea, design or code (human terminal only)
  guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text>
                                                record one guess in the issue's guesses.md (commits nothing)
  guesses <issue-id|R-id> [--check]             print each issue's guesses and its approval state (--check: do they parse)
  ready <R-id|issue-id> [--on <R-id>]           claim the raft, move it to active/ on origin/main, write <root>/rafts/active/<R>/prompt.md
  stop <R-id>                                   give back a readied or started raft: move it out of active/ on origin/main, remove its prompt
  stop <issue>                                  give back one active issue whose raft is retired, missing or empty
  start <R-id>                                  open the next layer: branch R0010/1/c0010, claim commit, draft PR on the layer below
  finish <issue-id>                             make that layer one commit ("<issue>: <title>") once its checks are green,
                                                and write that ticket's watch files from the layer's own diff
  restack <R-id> [--continue | --abort]         rebase each layer onto the one below; a conflict leaves the rebase in progress (exit 3)
                                                for you to resolve, then --continue; --abort puts every branch back; a red check stops
  salvage <R-id> --from <stopped-R-id>          cherry-pick eligible unraised layers from a raise-stopped raft into <R-id>
  stack <R-id>                                  print the layers, from git (read-only)
  trace <R-id> [--check]                        print the final review's traceability table skeleton, or verify trace.md
  focus <issue-id>                              attribute following commits to this issue
  commit -m <msg> [--issue <id>]... [--phase build|code-review|deliver] [--model <id>]
                                                stage all, record spend, commit, push. --time and --tokens are ignored
  spend <id> --phase capture|prep|design-review|deliver [--begin] [--model <id>] [--note <text>]
                                                explicit row for callers (normal stages are written automatically); --time and --tokens are ignored
  record --id <id> --phase <phase> [--report <file>] [--wall <s>] [--cpu <s>] [--ai <s>] [--tokens <n>]
                                                write one measured row (the tool's own; not for typed numbers)
  provenance record <id> unblocked|confirmed|ranked [--actor <actor>] [--detail <k=v>]
                                                append one row to the item's provenance.md on origin/main (c0263)
                                                status <id> new, new raft, fold, recombine, new issue --raft and done
                                                also take --actor and write their lifecycle row (c0282)
  dispatch <id> [--dry-run] [--cli <name>]      run the chain on an item from its tracker state (idea, design, bundle,
                                                ready, code), stopping at a merge gate, questions.md or a failure
  dispatch new "<description>" [--project <name>] [--dry-run]
                                                capture a new issue (z-idea) and run its chain
  dispatch <step> <id> [--mode design|raft|final] [--dry-run] [--cli <name>]
                                                run one step: a model step on the one CLI that runs it (--cli, ZN_CLI or the role's), a script step itself
  dispatch stop|retry|status <id> [--cli <name>]
                                                stop a running step (its process group), rerun the failed step, show it
  done <R-id>                                   land the stack: one --no-ff merge onto main, one binding commit (refuses an unfinished layer)
  watch-bootstrap                               write every spec's watch file from the commit that added it (once)
  watch-kick [--wait S] [--start S] [--limit S]    start watch-net after a landing; returns once it has its worktree, or says why not (log: .cache/watch-net/)
  watch-net [--ready FILE] [--start S] [--limit S] run every project's fast suite on current main, then the slow tier,
                                                and push a missed test's files or a slow-tier defect onto main
                                                (S: positive whole seconds, else the default; --limit lowers the time the net's rounds may use, at most and by default 3600)
  worktree <R-id|name>                          create or reuse .worktree/<R-id|name>: a raft's is detached until a layer exists, then on that layer
  worktree <name> --takeover [--item <id>]      discard a lost claim's worktree (directory and branch renamed, marked) and continue in a numbered copy <name>-<n>;
  worktree --takeover <id>                      by id, the worktree that holds the claim (its work is kept and listed)
  worktree-prune                                remove worktrees of rafts that are done on main
  workstreams <R-id>                            plan parallel workstreams (waves) for a raft
  promote-check <R-id|issue-id>                 dry-run: would promoted acceptance specs pass type check + meta + spec-isolation?
  prompt <R-id> [--path]                        print a readied raft's prompt.md (--path: its path)
  work [<R-id>|<issue-id>|<tributary>] [--ui]   print the z-work skill (the worker a person starts; --ui opens the web app). With a raft, also its graph; with an issue, that issue; with a tributary, that theme.
  work next [--released <n>] [--gave <unit>] [--one] [<R-id>|<issue-id>|<tributary>]
                                                the one next action. Nothing named: the next step of any ticket in this folder's project, or any project from the checkout root (most unblocking first). A tributary named: the same, limited to its units and the units they depend on. A raft named: the next step of the raft or of a raft it waits on (--one: the raft's own)
  work graph <R-id>                             the raft and every unit it waits on, by band, with what each needs and what is owed
  work queue                                    one line per raft in that same set that work next will not take, the first reason
  work status                                   who holds which raft in that same set, which layer, since when
  capture <id>                                  print the item's document as captured (read-only)
  who <id>                                      print the item's provenance, from git and its record (read-only)
  model <activity|alias> [--risk easy|normal|risky | --for <id>] [--cli <name>]
                                                print the one line naming the model, effort and context the CLI runs it on (exit 1: it cannot deliver it)
  model --can [--cli <name>]                    print every activity/level the CLI can deliver, comma-separated
  rounds <issue-or-raft-id> [--kind design|code|final]
                                                print where the item's reviews stand: the next round, the answer, or settled
  idea <id> [--text <rough>] [--cli <name>]     write the idea as checkable outcomes, challenge it up to [rounds] idea times, revise each round
  metrics [<id>] [--include-active]            cost per issue and rework %; with an id, its approvals
  app [--open] [--port N] [--page FILE]        make the live daemon serve the app on 127.0.0.1 (opt-in; starts the daemon if none runs) and
                                                print its URL; --open also opens the browser (this runs before the engine, like live)
  board [--out PATH] [-O]                       write the tracker as one HTML page (default .cache/board.html)
                                                and open it in the browser; -O only writes it
  lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--full] [<word>...]
                                                list skill lessons; also --tags, --check, --graduate, --check-review <path>, --uncovered <id>... and --unattributed <id>...
  skills [--check]                              link .claude/skills/<name> to every skill folder (z-nile/skills,
                                                <project>/skills) and write .agents/skills.json; --check writes nothing and exits 1 on a problem
  doctor [--parity] [--models]                  fast read-only host and repository parity check (--parity: repo parity only; --models: live CLI model catalog preflight)]]

-- ./zn changes into the repository root before it starts Lune, so the working directory is the
-- checkout the tracker belongs to. A fixture whose own `.git` is missing would otherwise fall through to an
-- enclosing repository, the real one, and change it.
local function guardRepoRoot()
	local here = sh.run("pwd", { "-P" })
	local top = sh.run("git", { "rev-parse", "--show-toplevel" })
	-- no repository at all (a sandbox outside any checkout) cannot fall through to another one
	if here.ok and top.ok and sh.trim(top.stdout) ~= sh.trim(here.stdout) then
		cli.fail(
			`refusing to run: git's repository root is "{sh.trim(top.stdout)}", not "{sh.trim(here.stdout)}" (is .git missing here?)`
		)
	end
	-- the root alone is not enough: an inherited git-directory variable makes the working directory the root while
	-- git reads and writes another repository. So git's directory must be this checkout's own .git (a directory,
	-- or in a linked worktree a `gitdir:` file).
	local dir = sh.run("git", { "rev-parse", "--absolute-git-dir" })
	if here.ok and dir.ok then
		local root = sh.trim(here.stdout)
		local own: string? = nil
		if fs.isDir(`{root}/.git`) then
			own = `{root}/.git`
		elseif fs.isFile(`{root}/.git`) then
			local target = string.match(fs.readFile(`{root}/.git`), "^gitdir:%s*(.-)%s*$")
			if target then
				own = if string.sub(target, 1, 1) == "/" then target else `{root}/{target}`
			end
		end
		local function physical(path: string): string?
			local r = sh.run("sh", { "-c", 'cd "$1" 2>/dev/null && pwd -P', "_", path })
			return if r.ok then sh.trim(r.stdout) else nil
		end
		local used = physical(sh.trim(dir.stdout))
		if not own or physical(own) ~= used then
			cli.fail(
				`refusing to run: git's repository is "{used or sh.trim(dir.stdout)}", not this checkout's own .git in "{root}"`
			)
		end
	end
end

-- `valued` names switches that take a value for this command (`guess --open <text>`), whatever they are elsewhere.
local function flags(args: { string }, valued: { [string]: boolean }?): ({ string }, { [string]: { string } })
	local pos: { string } = {}
	local opts: { [string]: { string } } = {}
	local i = 1
	while i <= #args do
		local a = args[i]
		local takesValue = valued ~= nil and valued[a] == true
		if
			not takesValue
			and (
				(valued ~= nil and valued[a] == false)
				or a == "--single"
				or a == "--path"
				or a == "--include-active"
				or a == "--open"
				or a == "--fetch"
				or a == "--force"
				or a == "-O"
				or a == "--full"
				or a == "--check"
				or a == "--tags"
				or a == "--graduate"
				or a == "--uncovered"
				or a == "--unattributed"
				or a == "--watch"
				or a == "--adopt"
				or a == "--takeover"
				or a == "--apply"
				or a == "--dry-run"
				or a == "--quiet"
				or a == "--auto"
				or a == "--session-end"
				or a == "--begin"
				or a == "--sessions"
				or a == "--carry"
				or a == "--one"
				or a == "--queue"
				or a == "--continue"
				or a == "--abort"
				or a == "--parity"
				or a == "--models"
				or a == "--ui"
				or a == "--lessons"
				or a == "--help"
			)
		then
			opts[a] = { "true" }
		elseif string.sub(a, 1, 1) == "-" then
			opts[a] = opts[a] or {}
			table.insert(opts[a], args[i + 1] or "")
			i += 1
		elseif a ~= "--" then
			table.insert(pos, a)
		end
		i += 1
	end
	return pos, opts
end

local DISPATCH: { [string]: () -> cli.Handler } = {
	approve = function()
		return require("./cmd/approve")
	end,
	audit = function()
		return require("./cmd/audit")
	end,
	beat = function()
		return require("./cmd/beat")
	end,
	board = function()
		return require("./cmd/board")
	end,
	busy = function()
		return require("./cmd/busy")
	end,
	capture = function()
		return require("./cmd/capture")
	end,
	check = function()
		return require("./cmd/check")
	end,
	["check-design"] = function()
		return require("./cmd/check-design")
	end,
	close = function()
		return require("./cmd/close")
	end,
	commit = function()
		return require("./cmd/commit")
	end,
	compact = function()
		return require("./cmd/compact")
	end,
	dispatch = function()
		return require("./cmd/dispatch")
	end,
	doctor = function()
		return require("./cmd/doctor")
	end,
	done = function()
		return require("./cmd/done")
	end,
	find = function()
		return require("./cmd/find")
	end,
	finish = function()
		return require("./cmd/finish")
	end,
	focus = function()
		return require("./cmd/focus")
	end,
	fold = function()
		return require("./cmd/fold")
	end,
	["gate-queue"] = function()
		return require("./cmd/gate-queue")
	end,
	["go-status"] = function()
		return require("./cmd/go-status")
	end,
	guess = function()
		return require("./cmd/guess")
	end,
	guesses = function()
		return require("./cmd/guesses")
	end,
	idea = function()
		return require("./cmd/idea")
	end,
	land = function()
		return require("./cmd/land")
	end,
	lessons = function()
		return require("./cmd/lessons")
	end,
	list = function()
		return require("./cmd/list")
	end,
	lost = function()
		return require("./cmd/lost")
	end,
	members = function()
		return require("./cmd/members")
	end,
	metrics = function()
		return require("./cmd/metrics")
	end,
	migrate = function()
		return require("./cmd/migrate")
	end,
	model = function()
		return require("./cmd/model")
	end,
	new = function()
		return require("./cmd/new")
	end,
	["promote-check"] = function()
		return require("./cmd/promote-check")
	end,
	prompt = function()
		return require("./cmd/prompt")
	end,
	provenance = function()
		return require("./cmd/provenance")
	end,
	["raft-plan"] = function()
		return require("./cmd/raft-plan")
	end,
	ready = function()
		return require("./cmd/ready")
	end,
	reap = function()
		return require("./cmd/reap")
	end,
	recombine = function()
		return require("./cmd/recombine")
	end,
	record = function()
		return require("./cmd/record")
	end,
	release = function()
		return require("./cmd/release")
	end,
	remap = function()
		return require("./cmd/remap")
	end,
	renumber = function()
		return require("./cmd/renumber")
	end,
	restack = function()
		return require("./cmd/restack")
	end,
	rework = function()
		return require("./cmd/rework")
	end,
	rounds = function()
		return require("./cmd/rounds")
	end,
	salvage = function()
		return require("./cmd/salvage")
	end,
	skills = function()
		return require("./cmd/skills")
	end,
	spend = function()
		return require("./cmd/spend")
	end,
	stack = function()
		return require("./cmd/stack")
	end,
	stamp = function()
		return require("./cmd/stamp")
	end,
	start = function()
		return require("./cmd/start")
	end,
	status = function()
		return require("./cmd/status")
	end,
	stop = function()
		return require("./cmd/stop")
	end,
	sync = function()
		return require("./cmd/sync")
	end,
	trace = function()
		return require("./cmd/trace")
	end,
	unfold = function()
		return require("./cmd/unfold")
	end,
	["watch-bootstrap"] = function()
		return require("./cmd/watch-bootstrap")
	end,
	["watch-kick"] = function()
		return require("./cmd/watch-kick")
	end,
	["watch-net"] = function()
		return require("./cmd/watch-net")
	end,
	who = function()
		return require("./cmd/who")
	end,
	work = function()
		return require("./cmd/work")
	end,
	workstreams = function()
		return require("./cmd/workstreams")
	end,
	worktree = function()
		return require("./cmd/worktree")
	end,
	["worktree-prune"] = function()
		return require("./cmd/worktree-prune")
	end,
}

local args = table.clone(process.args)
if args[1] == "--" then
	table.remove(args, 1)
end
local name = args[1]
local loader = if name then DISPATCH[name] else nil
local traceOk, traceErr =
	spectrace.record(process.env.ZN_SPEC_TRACE, if loader then name :: string else "usage")
if not traceOk then
	stdio.ewrite(`{traceErr}\n`)
	process.exit(2)
end
if not loader then
	print(USAGE)
	process.exit(if name and name ~= "--help" and name ~= "-h" then 1 else 0)
end
-- Every command that can change a repository checks first that git's root is the checkout the tracker
-- lives in, whatever PICKMAN_PUBLISH says. Only commands that read the tracker run in `.git`-less
-- sandboxes on purpose (specs do), so they alone are exempt.
local READ_ONLY: { [string]: boolean } = {
	list = true,
	audit = true,
	find = true,
	members = true,
	metrics = true,
	board = true,
	workstreams = true,
	["promote-check"] = true,
	stack = true,
	stamp = true,
	trace = true,
	guesses = true,
	doctor = true,
	["go-status"] = true,
}
if not READ_ONLY[name :: string] then
	beathook.refuseDiscarded(name :: string) -- c0277
	guardRepoRoot()
end
local rest = table.move(args, 2, #args, 1, {})
local pos, opts = flags(
	rest,
	if name == "guess"
		then { ["--open"] = true }
		elseif name == "model" then { ["--can"] = false }
		elseif name == "rework" then {
			["--stage"] = true,
			["--guess"] = true,
			["--note"] = true,
			["--lesson"] = true,
			["--ask"] = true,
			["--into"] = true,
			["--lessons"] = false,
			["--help"] = false,
		}
		else nil
)
-- f0420: every command of a worker session beats its heartbeat (`work` does its own; `doctor` stays purely read-only)
if name ~= "work" and name ~= "live" and name ~= "doctor" then
	workerlive.beat()
end
-- c0275: automatic beats: every command run in a worktree keeps its claims alive, and a long one ticks.
local beatDone = if READ_ONLY[name :: string] then nil else beathook.begin(name :: string)
local ok, err = pcall(function()
	local handler = (loader :: () -> cli.Handler)()
	handler(pos, opts, USAGE)
end)
if beatDone then
	beatDone()
end
if not ok then
	cli.fail(`tracker {name}: {err}`)
end
