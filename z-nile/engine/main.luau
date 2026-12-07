--!strict
-- Tracker CLI. Run through ./zn at the repository root (c0114). See z-nile/skills/zz-rules/SKILL.md.
local approval = require("./approval")
local audit = require("./audit")
local board = require("./board")
local boardview = require("./boardview")
local brokerLib = require("./broker")
local buffer = require("./buffer")
local claimsLib = require("./claims")
local closing = require("./closing")
local compactLib = require("./compact")
local contract = require("./contract")
local costrow = require("./costrow")
local dispatchLib = require("./dispatch")
local dispatcherLib = require("./dispatcher")
local fs = require("@lune/fs")
local gateLib = require("./gate")
local idea = require("./idea")
local idsLib = require("./ids")
local layergit = require("./layergit")
local ledger = require("./ledger")
local lessonsLib = require("./lessons")
local models = require("./models")
local modelstep = require("./modelstep")
local openlist = require("./openlist")
local pathsLib = require("./paths")
local process = require("@lune/process")
local projects = require("./projects")
local publish = require("./publish")
local raftcheck = require("./raftcheck")
local raftplan = require("./raftplan")
local sessionread = require("./sessionread")
local sessions = require("./sessions")
local sh = require("../lib/sh")
local skillsLib = require("./skills")
local spend = require("./spend")
local stack = require("./stack")
local statusLib = require("./status")
local stdio = require("@lune/stdio")
local store = require("./store")
local trailLib = require("./trail")
local tributaries = require("./tributaries")
local watchcmd = require("./watchcmd")

-- a space name as the union ids expects: the callers only ever hold "issue" or "raft"
local function asSpace(s: string): idsLib.Space
	return if s == "raft" then "raft" else "issue"
end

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
  app [--owner] [--open] [--port N] [--page FILE]
                                                make the live daemon serve the app on 127.0.0.1 (--owner mints an in-memory owner token from a human terminal) and
                                                print its URL; --open also opens the browser (this runs before the engine, like live)
  board [--out PATH] [-O]                       write the tracker as one HTML page (default .cache/board.html)
                                                and open it in the browser; -O only writes it
  lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--full] [<word>...]
                                                list skill lessons; also --tags, --check, --graduate, --check-review <path>, --uncovered <id>... and --unattributed <id>...
  skills [--check]                              link .claude/skills/<name> to every skill folder (z-nile/skills,
                                                <project>/skills) and write .agents/skills.json; --check writes nothing and exits 1 on a problem
  doctor [--parity] [--models]                  fast read-only host and repository parity check (--parity: repo parity only; --models: live CLI model catalog preflight)]]

local FOCUS_FILE = ".cache/tracker-focus"
local RETIRED = "retired" -- <root>/rafts/retired/<R-id>: rafts recombine retired (c0116)
-- the issue, raft and prompt templates: engine files, shared by every project (c0114)
local TEMPLATES = "z-nile/templates"

local function fail(msg: string): never
	stdio.ewrite(msg .. "\n")
	return process.exit(1)
end

local function title(slug: string): string
	local s = string.gsub(slug, "%-", " ")
	return (string.upper(string.sub(s, 1, 1)) .. string.sub(s, 2))
end

-- The name of the project whose root is `root` (the raft template's {{PROJECT}}, c0120: its RC0 runs that project's
-- gate); the working tree's registry decides, and a root no project holds is named as it is.
local function projectNameOf(root: string): string
	local p = projects.projectOf(projects.load(), root)
	return if p then p.name else root
end

local function render(path: string, vars: { [string]: string }): string
	return raftcheck.render(fs.readFile(path), vars)
end

local function today(): string
	return os.date("%Y-%m-%d") :: string
end

local function hasUpstream(): boolean
	return sh.run("git", { "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}" }).ok
end

local function push()
	if hasUpstream() then
		sh.git({ "push", "--quiet" })
	end
end

local function move(item: store.Item, state: store.State): store.Item
	local dest = store.dirFor(item.kind, state, item.id, item.root)
	sh.git({ "mv", item.dir, dest })
	return store.get(item.id)
end

local function raftBranch(raft: store.Item): string
	return `{raft.id}-{raft.slug}`
end

local function hasOrigin(): boolean
	return sh.run("git", { "remote", "get-url", "origin" }).ok
end

-- Only a GitHub origin gets draft PRs: anything else (a local bare remote in a spec) has no `gh`.
local function onGitHub(): boolean
	-- the URL as configured, before any insteadOf rewrite (c0117: a spec's GitHub-named origin is a local path)
	local r = sh.run("git", { "config", "--get", "remote.origin.url" })
	return r.ok and string.find(r.stdout, "github.com", 1, true) ~= nil
end

-- One entry per worktree of this repository: its path and, unless detached, its branch.
local function worktrees(): { { path: string, branch: string? } }
	local out = {}
	local cur: { path: string, branch: string? } = { path = "", branch = nil }
	for line in string.gmatch(sh.git({ "worktree", "list", "--porcelain" }), "[^\n]+") do
		local p = string.match(line, "^worktree (.+)$")
		if p then
			cur = { path = p, branch = nil }
			table.insert(out, cur)
		else
			local b = string.match(line, "^branch refs/heads/(.+)$")
			if b then
				cur.branch = b
			end
		end
	end
	return out
end

-- The main checkout's root: git lists it first, even when asked from a linked worktree.
local function mainRoot(): string
	return worktrees()[1].path
end

-- Tracker commands that change the tree refuse to run in the main checkout of a repo with an origin:
-- every change is made in a worktree (zz-rules skill, "Worktrees").
local function inMainCheckout(): boolean
	return sh.git({ "rev-parse", "--show-toplevel" }) == mainRoot()
end

-- `target` names the worktree and `rerun` the command to run there, when the caller knows them.
local function refuseInMainCheckout(what: string, target: string?, rerun: string?)
	if hasOrigin() and inMainCheckout() then
		local there = `cd "$(./zn worktree {target or "<target>"})"`
		fail(`{what} must run inside a worktree: {there}{if rerun then " && " .. rerun else ""}`)
	end
end

-- ./zn changes into the repository root before it starts Lune, so the working directory is the
-- checkout the tracker belongs to. A fixture whose own `.git` is missing would otherwise fall through to an
-- enclosing repository, the real one, and change it.
local function guardRepoRoot()
	local here = sh.run("pwd", { "-P" })
	local top = sh.run("git", { "rev-parse", "--show-toplevel" })
	-- no repository at all (a sandbox outside any checkout) cannot fall through to another one
	if here.ok and top.ok and sh.trim(top.stdout) ~= sh.trim(here.stdout) then
		fail(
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
			fail(
				`refusing to run: git's repository is "{used or sh.trim(dir.stdout)}", not this checkout's own .git in "{root}"`
			)
		end
	end
end

-- A check run protects this repository (the repository guards, c0640): tracker state is never published from
-- inside one (c0650). Asked once per command; the guards' own script answers, so no variable is named here.
-- Only one answer publishes: exit 0 with exactly `unguarded` on stdout. Every other outcome (fence.sh missing or
-- broken, pickman_guarded missing, a crash, any other output) counts as guarded and publishes nothing (c0114:
-- a guard's "no" is one explicit answer).
local guardedRun: boolean? = nil
local guardedSaying: string? = nil -- what to say, once, when a caller that publishes asks (not `reap --auto`, which asks quietly)
local function guarded(quiet: boolean?): boolean
	if guardedRun == nil then
		local ok, r = pcall(process.exec, "bash", {
			"-c",
			'[ -f z-nile/lib/fence.sh ] || { echo "z-nile/lib/fence.sh is missing" >&2; exit 3; }; '
				.. 'source z-nile/lib/fence.sh && pickman_guarded "$PWD"',
		})
		local answer = if ok then sh.trim(r.stdout) else ""
		guardedRun = not (ok and r.ok and answer == "unguarded")
		if ok and r.ok and answer == "guarded" then
			guardedSaying =
				`not publishing: {process.cwd} is protected by the repository guards (a check run)\n`
		elseif guardedRun then
			local why = if ok then sh.trim(r.stderr) else tostring(r)
			guardedSaying =
				`not publishing: cannot ask z-nile/lib/fence.sh whether a check runs in {process.cwd} (exit {if ok
					then r.code
					else "none"}{if why ~= "" then ": " .. why else ""})\n`
		end
	end
	if quiet ~= true and guardedSaying ~= nil then
		stdio.ewrite(guardedSaying)
		guardedSaying = nil
	end
	return guardedRun == true
end

-- Whether this process runs inside a guarded run (a spec, or a check.sh fenced through ac.sh), asked of the guards'
-- own script like `guarded` (c0117): only the exact answer `free` means no; inside one, ./zn dispatch starts no model
-- CLI but a fake one under the checkout's .cache.
local function checking(): boolean
	local ok, r = pcall(process.exec, "bash", {
		"-c",
		"[ -f z-nile/lib/fence.sh ] || exit 3; source z-nile/lib/fence.sh && pickman_checking",
	})
	return not (ok and r.ok and sh.trim(r.stdout) == "free")
end

local function publishing(): boolean
	local v = process.env.PICKMAN_PUBLISH
	return hasOrigin() and (v == nil or v == "" or v ~= "0") and not guarded()
end

local function frontOf(text: string): { [string]: string }
	local out: { [string]: string } = {}
	local block = string.match(text, "^%-%-%-\n(.-)\n%-%-%-") or ""
	-- one key per line, anchored at the line start like the writer (store.withFront)
	for line in string.gmatch(block .. "\n", "([^\n]*)\n") do
		local k, v = string.match(line, "^([%w_]+):[ ]*(.*)$")
		if k and v then
			out[k] = sh.trim(v)
		end
	end
	return out
end

local function withFront(text: string, key: string, value: string): string
	local out = store.withFront(text, key, value)
	if not out then
		fail("a tracker document has no frontmatter")
	end
	return out :: string
end

local function stateOfPath(path: string): store.State
	return if string.find(path, "/active/", 1, true)
		then "active"
		elseif string.find(path, "/done/", 1, true) then "done"
		else "backlog"
end

local function docPath(paths: { string }, id: string): string?
	for _, p in paths do
		-- the item's own document, never a file of that name nested in another item's directory
		local pid, rel = publish.itemPath(p)
		if pid == id and rel == `{id}.md` then
			return p
		end
	end
	return nil
end

-- Brings what was just published into this worktree. A merge that stops is aborted (the tree is left as it was) or
-- refused (nothing was started): the message says which, and the way through.
local function mergeOrigin()
	-- started by a host's front door (f0428): it judges every commit before it is checked out, and moves this worktree
	-- itself after the command, so nothing a pusher put on origin/main is checked out here unjudged
	if process.env.ZN_FRONT_DOOR == "1" then
		return
	end
	local ok, why, aborted = require("./mergerecords").mergeRef("origin/main")
	if not ok then
		fail(
			`merging origin/main failed{if aborted then " (merge aborted)" else " (nothing was aborted)"}; anything this command published is already on origin/main: {why}`
		)
	end
end

-- c0282: who a lifecycle row names, and the dispatcher step a script step runs under (`ZN_VIA`): both read before the
-- command changes anything, so a bad `--actor`, `ZN_ACTOR` or `ZN_VIA` refuses it whole.
local lifecycle = {} -- one local for the helpers: main.luau is at Luau's limit of 200 locals

function lifecycle.prov()
	return require("./provenance")
end

-- The live actor of a command that records: --actor, then ZN_ACTOR, then an agent-session hint, then the git name
-- (c0263's rule; `./zn provenance record` and every lifecycle command read it here).
function lifecycle.actor(opts: { [string]: { string } }?): string
	local prov = lifecycle.prov()
	local flagList = if opts then opts["--actor"] else nil
	local ident = sh.run("git", { "var", "GIT_AUTHOR_IDENT" })
	local name = if ident.ok then string.match(ident.stdout, "^(.-) <") else nil
	local env: { [string]: string? } = { CLAUDE_EFFORT = process.env.CLAUDE_EFFORT }
	for _, marker in prov.AGENT_MARKERS do
		env[marker] = process.env[marker]
	end
	local actor, why =
		prov.resolve(if flagList then flagList[1] else nil, process.env.ZN_ACTOR, prov.hint(env), name)
	if not actor then
		fail(why or "not an actor")
	end
	return actor :: string
end

function lifecycle.who(opts: { [string]: { string } }?): (string, string?)
	local prov = lifecycle.prov()
	local actor = lifecycle.actor(opts)
	if not prov.isLive(actor) then
		fail("no git identity to record: set user.name or pass --actor")
	end
	local via, why = prov.via(process.env.ZN_VIA)
	if why then
		fail(why)
	end
	return actor, via
end

function lifecycle.now(): string
	return os.date("!%Y-%m-%d %H:%M", os.time()) :: string
end

-- c0282: refuses a member whose record does not parse, naming the file, before the command publishes or moves anything
-- (appending would refuse it later, after a claim was published or the folders moved).
function lifecycle.check(dir: string)
	local path = `{dir}/provenance.md`
	if fs.isFile(path) then
		local rows, why = lifecycle.prov().parse(fs.readFile(path))
		if not rows then
			fail(`{path}: {why}`)
		end
	end
end

-- c0282: appends one row to the record in `dir` (an item's folder in this worktree) and stages it, so the commit the
-- caller makes (a pull request carries it) holds the row with the change it records. The record is created when the
-- folder has none.
function lifecycle.append(dir: string, id: string, event: string, actor: string, detail: string)
	local path = `{dir}/provenance.md`
	local text, why =
		lifecycle
			.prov()
			.record(if fs.isFile(path) then fs.readFile(path) else nil, id, event, actor, detail, lifecycle.now())
	if not text then
		error(`{path}: {why or "not a record"}`, 0)
	end
	fs.writeFile(path, text :: string)
	sh.git({ "add", path })
end

-- Real entropy, folded into 31 bits: Lune's math.randomseed saturates larger seeds, so seeding with
-- os.time() plus os.clock() (seconds since boot) gave every process the same stamp.
local function entropy(): number
	local r = sh.run("od", { "-An", "-N4", "-tu4", "/dev/urandom" })
	local n = tonumber(sh.trim(r.stdout))
	if r.ok and n then
		return n % 2147483647
	end
	return (os.time() * 31 + math.floor((os.clock() % 1) * 1e6)) % 2147483647
end

local seeded = false
local function stamp(state: string): string
	if not seeded then
		math.randomseed(entropy())
		seeded = true
	end
	return statusLib.stamp(state, function(n: number): number
		return math.random(1, n)
	end)
end

-- The active raft whose branch is the current branch. `main` carries every readied raft in active/, so "the only
-- active raft" no longer names this tree's raft.
local function currentRaft(): store.Item?
	local branch = sh.git({ "branch", "--show-current" })
	for _, r in store.all("raft") do
		if r.state == "active" and raftBranch(r) == branch then
			return r
		end
		local layer = stack.parse(branch)
		if r.state == "active" and layer and layer.raft == r.id then
			return r
		end
	end
	return nil
end

local function raftIsActiveHere(): boolean
	return currentRaft() ~= nil
end

local function claimFile(raftId: string): string
	return `.cache/tracker-claim-{raftId}`
end

-- c0116: remembers a rafting claim (`new raft`, `fold`, `recombine`) in this checkout, so a re-run resumes it and
-- `release` gives back only a claim it finds here.
local function rememberClaim(raftId: string, value: string)
	-- in a host's tracker (f0428) a folder that is a link is refused: a write never goes through one
	local why = claimsLib.remember(
		`{(string.gsub(process.cwd, "/+$", ""))}/{claimFile(raftId)}`,
		value,
		process.env.ZN_FRONT_DOOR == "1"
	)
	if why then
		fail(why)
	end
end

-- c0116 (review 001 F2): where `recombine` keeps a retired raft's folder: beside the backlog, never a lifecycle folder.
local function retiredDir(root: string, raftId: string): string
	return `{root}/rafts/{RETIRED}/{raftId}`
end

-- The claim this checkout remembers for an item (a raft, or an issue z-design claimed here), or "".
local function rememberedClaim(raftId: string): string
	return if fs.isFile(claimFile(raftId)) then sh.trim(fs.readFile(claimFile(raftId))) else ""
end

local function idsOf(paths: { string }, kind: string): { string }
	local out: { string } = {}
	for _, p in paths do
		local id, rel = publish.itemPath(p)
		if
			id
			and rel == `{id}.md`
			and (if kind == "raft" then store.isRaftId(id) else store.isIssueId(id))
		then
			table.insert(out, id)
		end
	end
	return out
end

-- origin/main's project registry as it is (no fetch), or nil and why: what the guards and every origin read trust
-- (c0114), never the working tree's. Nil and why when origin/main can't be read, has no registry (before c0114 lands:
-- the main checkout's older engine works there until then) or has one that does not parse.
local function originRegistry(): (projects.Registry?, string?)
	return projects.at("origin/main")
end

local function originRoots(): { string }?
	local reg = originRegistry()
	return if reg then projects.roots(reg) else nil
end

-- Every file path under origin/main's project roots as it is (no fetch), and whether origin/main and its registry could
-- be read. The one reader of origin/main's ids: `new` (originIds) and `renumber` (originMainIds) differ only in fetching
-- and failure.
local function originTree(): (boolean, { string })
	local roots = originRoots()
	if not roots then
		return false, {}
	end
	local args = { "ls-tree", "-r", "--name-only", "--full-tree", "origin/main", "--" }
	for _, r in roots do
		table.insert(args, r .. "/")
	end
	local r = sh.run("git", args)
	return r.ok, if r.ok then string.split(r.stdout, "\n") else {}
end

-- The ids of `kind` on origin/main, after a quiet fetch, when publishing is on; otherwise none (no network).
-- Local-only creations (emergent issues, PICKMAN_PUBLISH=0 aside) then still number above what origin holds.
local function originIds(kind: string): { string }
	if not publishing() then
		return {}
	end
	sh.run("git", { "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main" }) -- by its full name (f0428): never a tag named main
	local _, paths = originTree()
	return idsOf(paths, kind)
end

local function activeRaft(): store.Item
	local raft = currentRaft()
	if not raft then
		fail(
			`not on an active raft's branch ({sh.git({ "branch", "--show-current" })}): run it in the raft's worktree (./zn worktree <R-id>)`
		)
	end
	return raft :: store.Item
end

-- A tree from before a compaction on origin/main never acts on origin (c0870): its old-scheme ids would push the
-- counter back up, and old ids name other items there now. Asked before every publish, and by every allocating
-- command; `remap` is the way out, so it does not ask.
local function refuseStale()
	if publishing() then
		sh.run("git", { "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main" }) -- by its full name (f0428): never a tag named main
	end
	local theirs = sh.run("git", { "show", `origin/main:{idsLib.MAP_FILE}` })
	if not theirs.ok then
		return
	end
	local mine = if fs.isFile(idsLib.MAP_FILE) then fs.readFile(idsLib.MAP_FILE) else nil
	if mine ~= theirs.stdout then
		fail(
			"this tree predates the compaction on origin/main: a branch that changed tracker/ runs ./zn remap; any other merges origin/main"
		)
	end
end

-- The item directory a tracker path lives in (`<root>/(issues|rafts)/[active/|done/]<id>`), or nil when `path`
-- is not a file of an item. `roots` includes retired roots, so a root that just left the registry is still swept.
local function itemDirOf(path: string, roots: { string }): string?
	local top, rest = projects.rootOf(path, roots)
	if not top or not rest then
		return nil
	end
	local kind, tail = string.match(rest, "^(issues)/(.*)$")
	if not kind then
		kind, tail = string.match(rest, "^(rafts)/(.*)$")
	end
	if not kind or not tail then
		return nil
	end
	local a, b = string.match(tail, "^([^/]+)/([^/]+)")
	if not a or not b then
		return nil
	end
	local id, state = a, ""
	if a == "active" or a == "done" then
		id, state = b, `{a}/`
	end
	local isId = if kind == "rafts" then store.isRaftId(id) else store.isIssueId(id)
	if not isId then
		return nil
	end
	return `{top}/{kind}/{state}{id}`
end

-- A pull that moves an item directory away leaves its ignored and untracked files behind (a raft's prompt.md, a
-- Finder .DS_Store): the main checkout would then hold one id in two directories. Only the item directories the
-- commits from `old` to `new` deleted a file from are looked at (`git diff-tree`), never one `ls-tree` per item.
-- A directory with nothing tracked at HEAD loses its ignored files and is removed; untracked files that are not
-- ignored are kept, and named in a warning. Run after every pull or fast-forward in the main checkout.
local function sweepStale(root: string, old: string, new: string)
	if old == new then
		return
	end
	-- every root the pulled registry names, retired ones too: a root move leaves the old folders behind (c0114)
	local ok, reg = pcall(projects.load, root, true)
	if not ok then
		fail(`sweep: {reg}`) -- never guess which folders hold items (c0114)
	end
	local diff = sh.run("git", {
		"-C",
		root,
		"diff-tree",
		"-r",
		"--name-status",
		"--no-renames",
		old,
		new,
	})
	if not diff.ok then
		fail(`sweep: {sh.trim(diff.stderr)}`)
	end
	local roots: { string } = projects.allRoots(reg :: projects.Registry)
	local seen: { [string]: boolean } = {}
	for line in string.gmatch(diff.stdout, "[^\n]+") do
		local kind, path = string.match(line, "^(%u+)\t(.+)$")
		-- a move is a deletion and an addition (--no-renames); only the path that left can leave a stale folder
		if kind == "D" and path then
			local dir = itemDirOf(path, roots)
			if dir then
				seen[dir] = true
			end
		end
	end
	for dir in seen do
		local base = `{root}/{dir}`
		if fs.isDir(base) then
			-- a directory with anything tracked at HEAD is a live item (a readied raft, or an item mid-edit)
			local tracked = sh.run("git", { "-C", root, "ls-tree", "-r", "--name-only", "HEAD", "--", dir })
			if tracked.ok and sh.trim(tracked.stdout) == "" then
				-- only ignored files (a prompt.md, Finder litter): untracked work is never deleted, only named
				sh.run("git", { "-C", root, "clean", "-ffdXq", "--", dir })
				local left = if fs.isDir(base) then fs.readDir(base) else {}
				if fs.isDir(base) and #left == 0 then
					fs.removeDir(base)
				elseif #left > 0 then
					local name = string.match(dir, "([^/]+)$") or dir
					stdio.ewrite(
						`warning: {dir} is no longer tracked but holds untracked files ({table.concat(
							left,
							", "
						)}); move them and remove it, or ./zn will see {name} twice\n`
					)
				end
			end
		end
	end
end

-- Rebuilds `root`'s .cache/board.html, never opening a browser; a failure is one warning.
-- In-process, not a second ./zn (c0070's fallback: a second Lune process per publish cost c0053's commands spec
-- about a third more). The page is built from every project root of root's registry with this tooling's template, as
-- `board -O` writes it.
local function buildBoard(root: string)
	local ok, err = pcall(function()
		local page, model = board.buildWithModel(nil, root)
		fs.writeDir(`{root}/.cache`)
		sh.writeReplacing(`{root}/.cache/board.html`, page)
		-- f0437: the app's themes facts, from the same read, in a pcall of their own: a failure there is not the board's
		local okFacts, errFacts = pcall(function()
			require("./themewrite").refresh(
				root,
				model,
				sh.git({ "-C", root, "rev-parse", "--short", "HEAD" })
			)
		end)
		if not okFacts then
			stdio.ewrite(
				`warning: theme facts: could not refresh ({string.match(tostring(errFacts), "^[^\n]*") or ""})\n`
			)
		end
	end)
	if not ok then
		stdio.ewrite(`warning: board: could not rebuild ({string.match(tostring(err), "^[^\n]*") or ""})\n`)
	end
end

-- Every publish.commit call site goes through this. A publish pushes and does nothing else: it does not fast-forward
-- the main checkout, sweep it, or rebuild the board. `./zn sync` fast-forwards and sweeps; `./zn board` builds the page.
local function published(r: publish.Result): publish.Result
	if r.ok and r.sha then
		require("./liveemit").poke(r.subject, r.sha) -- f0424: wakes the live layer's waiters; never fails or slows the command
	end
	return r
end

-- The three words of a fresh stamp: the phrase that makes every write of tracker/next differ (c0870).
-- A claim stamp (`active-…`) that no item on origin/main carries, done/ included: `stop` gives back exactly the
-- issues that carry the raft's stamp, so two claims must never share one. One `git grep` over the fetched tree.
local function freshStamp(state: string): string
	local roots = originRoots()
		or fail(`cannot check a claim stamp: origin/main has no readable {projects.FILE}`)
	local value = statusLib.fresh(function()
		return stamp(state)
	end, function(v: string): boolean
		local taken, err = claimsLib.taken(".", v, nil, roots)
		if taken == nil then
			fail(`cannot check a claim stamp against origin/main: {err}`)
		end
		return taken == true
	end)
	return value or fail("could not draw a claim stamp that origin/main does not already carry")
end

local function claimStamp(): string
	return freshStamp("active")
end

local function phrase(): string
	return (string.match(stamp("new"), "^%a+%-(.+)$")) :: string
end

-- Moves whole item directories (every file of each id) to state `to` as one tracker-only commit on origin/main: the
-- document gets `status`, check.sh goes through paths.rewrite for every id moved here, every other file is unchanged.
-- `verify` may refuse an id from its effective status on origin/main. A string result is a refusal, as publish.commit's.
local function moveOnOrigin(
	ids: { string },
	to: store.State,
	status: string,
	message: string,
	verify: ((id: string, st: string) -> string?)?,
	whole: ((paths: { string }, read: (string) -> string?) -> string?)?,
	edits: { [string]: { [string]: string } }?, -- c0435: front-matter keys a raise-stop sets on a moved document
	options: publish.Options?
): publish.Result
	refuseStale()
	return published(publish.commit(".", function(paths, read)
		-- c0116 (review 004 F1): a check of the tree being published, in the same build
		if whole then
			local refusal = whole(paths, read)
			if refusal then
				return refusal
			end
		end
		local dirs: { [string]: string } = {}
		local sources: { [string]: string } = {}
		for _, id in ids do
			local doc = docPath(paths, id)
			if not doc then
				return `{id} is not on origin/main`
			end
			sources[id] = string.sub(doc, 1, #doc - #id - 4) -- ".../<ID>/<ID>.md" -> ".../<ID>"
			-- a published move stays under the item's own root (c0114)
			local _, _, root = publish.itemPath(doc)
			dirs[id] = store.dirFor(if store.isRaftId(id) then "raft" else "issue", to, id, root :: string)
			if verify then
				local text = read(doc) :: string
				local refusal = verify(id, statusLib.effective(frontOf(text), stateOfPath(doc)))
				if refusal then
					return refusal
				end
			end
		end
		local changes: { publish.Change } = {}
		for _, p in paths do
			local fid, rel = publish.itemPath(p)
			if not fid or not rel or sources[fid] ~= string.sub(p, 1, #p - #rel - 1) then
				continue
			end
			local text = read(p)
			if not text then
				return `cannot read {p} on origin/main`
			end
			if rel == `{fid}.md` then
				text = withFront(text, "status", status)
				for key, value in (if edits then edits[fid] else nil) or {} :: { [string]: string } do
					text = withFront(text, key, value)
				end
			elseif rel == "check.sh" then
				text = pathsLib.rewrite(text, dirs)
			end
			table.insert(changes, { path = `{dirs[fid]}/{rel}`, from = p, content = text })
		end
		return changes
	end, message, nil, options))
end

-- A status-only publish: every id's document on origin/main gets `status` (no move). `verify(id, effectiveStatus)`
-- refuses an id, inside the build, with a reason.
local function restampOnOrigin(
	ids: { string },
	status: string,
	message: string,
	verify: (id: string, st: string) -> string?
): publish.Result
	refuseStale()
	return published(publish.commit(".", function(paths, read)
		local changes: { publish.Change } = {}
		for _, id in ids do
			local doc = docPath(paths, id)
			local text = doc and read(doc)
			if not doc or not text then
				return `{id} is not on origin/main`
			end
			local refusal = verify(id, statusLib.effective(frontOf(text), stateOfPath(doc)))
			if refusal then
				return refusal
			end
			table.insert(changes, { path = doc, content = withFront(text, "status", status) })
		end
		return changes
	end, message))
end

-- Ids of `space` in the local tree, read without store.find, so a malformed tree still yields them.
local function localIds(space: string): { string }
	local out: { string } = {}
	for _, f in audit.scan(".") do
		if idsLib.spaceOf(f.id) == space then
			table.insert(out, f.id)
		end
	end
	return out
end

local function localCounters(): idsLib.Counters?
	-- the local copy of the live counter: .trackers/next, else the first legacy counter that parses (z-nile/next, tracker/next)
	if fs.isFile(idsLib.FILE) then
		return idsLib.parse(fs.readFile(idsLib.FILE))
	end
	for _, legacy in idsLib.LEGACY_COUNTERS do
		if fs.isFile(legacy) then
			local parsed = idsLib.parse(fs.readFile(legacy))
			if parsed then
				return parsed
			end
		end
	end
	return nil
end

-- The next number of `space` from origin's live counter `counter` (as `read` returns it; publish passes it: z-nile/next,
-- or tracker/next while origin has no registry), and the change that raises it. Both nil when origin has no counter:
-- the old numbering applies. The third result is an error.
local function reserve(
	space: string,
	used: { string },
	read: (string) -> string?,
	counter: string
): (number?, publish.Change?, string?)
	local text = read(counter)
	if not text then
		return nil, nil, nil
	end
	local c = idsLib.parse(text)
	if not c then
		return nil, nil, `{counter} on origin/main does not parse`
	end
	local n = idsLib.nextFree(asSpace(space), c, used)
	if n > 9999 then
		return nil, nil, "no number above 9999 is free"
	end
	local raised: idsLib.Counters = { issue = c.issue, raft = c.raft }
	if space == "raft" then
		raised.raft = n + 1
	else
		raised.issue = n + 1
	end
	return n, { path = counter, content = idsLib.format(raised, phrase()) }, nil
end

-- Reserves the next number of `space` on origin/main by pushing only the raised counter; nil when origin/main has
-- no tracker/next. `extra`: ids that count besides origin's (the local tree's).
local function reserveOnOrigin(space: string, extra: { string }): number?
	local chosen: number? = nil
	refuseStale()
	local r = published(publish.commit(".", function(paths, read, _roots, counter)
		local used = idsOf(paths, space)
		for _, id in extra do
			table.insert(used, id)
		end
		local n, change, err = reserve(space, used, read, counter)
		if err then
			return err
		end
		chosen = n
		return if change then { change :: publish.Change } else {}
	end, function()
		return `tracker: reserve {space} number {chosen or "?"}`
	end))
	if not r.ok then
		fail(`could not reserve a number on origin/main: {r.reason}`)
	end
	return chosen
end

-- Offline: the local counter when there is one (never written), else the old rule.
local function localNumber(space: string, legacy: () -> number): number
	local c = localCounters()
	if c then
		return idsLib.nextFree(asSpace(space), c, localIds(space))
	end
	return legacy()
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
				or a == "--owner-apply"
				or a == "--owner-answer"
				or a == "--owner-idea"
				or a == "--note-stdin"
				or a == "--desc-stdin"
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

-- The issue document with `--desc` (when given) in place of the Problem section's comment, and with `--fixes <id>[,<id>...]`
-- (f0453, a defect only; an emergent defect defaults to its `--raft`) as its `fixes:` list, which rework counting reads.
local function withDesc(doc: string, opts: { [string]: { string } }): string
	local isDefect = string.find(doc, "\ntype: defect\n", 1, true) ~= nil
	local fixes = opts["--fixes"] and opts["--fixes"][1]
	if fixes and not isDefect then
		fail("--fixes names what a defect fixes: it is for `new issue d`")
	end
	-- an emergent defect is found inside its raft's open work, so it fixes that raft unless told otherwise (f0453)
	if not fixes and isDefect and opts["--raft"] and opts["--raft"][1] then
		fixes = opts["--raft"][1]
	end
	if fixes then
		local named: { string } = {}
		for part in string.gmatch(fixes, "[^,]+") do
			local id = sh.trim(part)
			if not string.match(id, "^[fdcR]%d%d%d%d$") then
				fail(`--fixes: {id} is not an issue or raft id (--fixes f0033,R0044)`)
			end
			table.insert(named, id)
		end
		if #named == 0 then
			fail("--fixes needs at least one id")
		end
		doc = withFront(doc, "fixes", `[{table.concat(named, ", ")}]`)
	end
	local desc = opts["--desc"] and opts["--desc"][1]
	if not desc then
		return doc
	end
	return (string.gsub(doc, "## Problem\n<!%-%-.-%-%->", function()
		return "## Problem\n" .. desc
	end, 1))
end

-- The directory ./zn was run from, relative to the checkout ("" for its root). zn passes it as ZN_CWD with the
-- checkout as ZN_TOP; it counts only when the engine runs in that checkout, so a value inherited by a process that
-- runs another checkout's engine (a spec's fixture) means its root.
local function hereDir(): string
	local top, rel = process.env.ZN_TOP, process.env.ZN_CWD
	if not top or not rel or top == "" then
		return ""
	end
	local cwd = sh.run("pwd", { "-P" })
	if not cwd.ok or sh.trim(cwd.stdout) ~= top then
		return ""
	end
	return rel
end

-- The project a command works in (c0114, decided with the user: "The directory gives the project unless it's given,
-- so at root without project=fail, deduce from PWD with --project override"): the one `--project <name>` names,
-- else the one whose folder holds the directory ./zn was run from. Anywhere else (the checkout's root, or a folder no
-- project holds) the command refuses and names --project. Pickman has no folder before c0120, so its work always
-- passes --project pickman until then. Returns the project's root.
local function projectRoot(opts: { [string]: { string } }, what: string): string
	local reg = projects.load()
	local names: { string } = {}
	for _, q in reg.projects do
		table.insert(names, q.name)
	end
	local list = table.concat(names, ", ")
	local name = opts["--project"] and opts["--project"][1]
	if name then
		local p = projects.named(reg, name)
		if not p then
			fail(`--project {name}: not a project in {projects.FILE} ({list})`)
		end
		return (p :: projects.Project).root
	end
	local here = hereDir()
	local p = projects.inDir(reg, here)
	if p then
		return p.root
	end
	local where = if here == "" then "the checkout's root" else here
	return fail(
		`{what}: no project holds {where}: run it in a project's folder or pass --project <name> ({list})`
	)
end

-- c0114's execution window: origin/main can be read but has no registry (c0114 has not landed). The branch's engine
-- then makes no item, offline (PICKMAN_PUBLISH=0) included: it would number from the local tracker/next, the number
-- main's next capture takes. Captures come from the main checkout, whose engine predates the registry. Called after
-- refuseStale, which fetches when publishing; offline, origin/main is as last fetched, and the message says so.
local function refuseInWindow(what: string)
	if not hasOrigin() or not sh.run("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok then
		return
	end
	local _, why = projects.at("origin/main")
	if why and string.find(why, `has no {projects.FILE}`, 1, true) then
		if not publishing() then
			fail(
				`{what}: origin/main as last fetched has no {projects.FILE}: fetch (./zn sync --fetch) if c0114 has landed; otherwise capture from the main checkout until it does, never offline here`
			)
		end
		fail(
			`{what}: origin/main has no {projects.FILE} (c0114 has not landed): capture from the main checkout until it does, never offline here`
		)
	end
end

-- c0116 (review 002 F1, 003 F1): an item folder's files as path (relative to the folder) -> text, read from the
-- working tree, from origin/main, or from a publish build's tree; raftplan.recordHash picks the design files.
-- The working tree as git sees it (review 004 F1): tracked files and untracked ones that aren't ignored, so a Finder
-- .DS_Store or an editor's swap file never changes a record. Bytes from disk (the index's paths after a rewrite's git mv).
-- `tracked`: the index only (review 005 F1). A reader takes the view its own commit will carry: the carried move's raft
-- reviews may not be committed yet (tracked and untracked, ignored left out); a rewrite (compact, remap, renumber)
-- commits only tracked files, so `keepRecords` hashes the index, and a work-in-progress file never changes its hashes.
local function gitFolderFiles(dir: string, tracked: boolean?): { [string]: string }
	local out: { [string]: string } = {}
	if not fs.isDir(dir) then
		return out
	end
	local args = if tracked
		then { "ls-files", "-c", "-z", "--", "." }
		else { "ls-files", "-co", "--exclude-standard", "-z", "--", "." }
	local listed = process.exec("git", args, { cwd = dir })
	if not listed.ok then
		fail(`cannot list {dir} through git: {listed.stderr}`)
	end
	for _, rel in string.split(listed.stdout, "\0") do
		if rel ~= "" and fs.isFile(`{dir}/{rel}`) then
			out[rel] = fs.readFile(`{dir}/{rel}`)
		end
	end
	return out
end

local function treeFolderFiles(
	paths: { string },
	read: (string) -> string?,
	dir: string
): { [string]: string }
	local out: { [string]: string } = {}
	local prefix = dir .. "/"
	for _, p in paths do
		if string.sub(p, 1, #prefix) == prefix then
			local text = read(p)
			if text then
				out[string.sub(p, #prefix + 1)] = text
			end
		end
	end
	return out
end

local function originFolderFiles(dir: string): { [string]: string }
	local out: { [string]: string } = {}
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", dir .. "/" })
	if not listed.ok then
		fail(`cannot list {dir} on origin/main to record what was grouped`)
	end
	for p in string.gmatch(listed.stdout, "[^\n]+") do
		local shown = sh.run("git", { "show", `origin/main:{p}` })
		if shown.ok then
			out[string.sub(p, #dir + 2)] = shown.stdout
		end
	end
	return out
end

-- Adds to the raft document's `grouped:` record each issue's record hash as it is on origin/main now, or (`forget`)
-- drops their entries. The record rides in the rafting PR with the members' raft: lines.
local function recordGrouped(raftDoc: string, ids: { string }, forget: boolean?)
	local map, problem = raftplan.parseGrouped(store.readFront(raftDoc).grouped)
	if problem then
		fail(`{raftDoc}: {problem}`)
	end
	for _, id in ids do
		if forget then
			map[id] = nil
		else
			map[id] = raftplan.recordHash(id, originFolderFiles(store.get(id).dir))
		end
	end
	store.setFront(raftDoc, "grouped", raftplan.renderGrouped(map))
end

-- The record's entries whose member now hashes differently (`now`: id -> hash, nil when the member is absent), as
-- "<id> (<recorded> → <now>)" lines.
local function regrouped(map: { [string]: string }, now: { [string]: string? }): { string }
	local out: { string } = {}
	for id, recorded in map do
		local h = now[id]
		if h and h ~= recorded then
			table.insert(out, `{id} ({recorded} → {h})`)
		end
	end
	table.sort(out)
	return out
end

-- c0116 (review 003 F4): runs a mechanical rewrite of ids (compact, remap, renumber) under `root`, then re-records
-- every `grouped:` entry whose member matched its record before the rewrite, in the raft's document and in the
-- `Grouped:` lines its coherence reviews quote. An entry that did not match before still does not.
local function keepRecords(root: string, idMap: { [string]: string }, rewrite: () -> ())
	local function byId(): { [string]: string }
		local out: { [string]: string } = {}
		for _, f in audit.scan(root) do
			out[f.id] = `{root}/{f.path}`
		end
		return out
	end
	local before = byId()
	-- d0298: every issue whose approval held before the rewrite, judged from what git tracks
	local reg = projects.load(root)
	local function approvalView(id: string, dir: string): ({ [string]: string }, contract.Parts?)
		local files = gitFolderFiles(dir, true)
		local itemRoot = projects.rootOf(string.sub(dir, #root + 2), projects.roots(reg))
		local promoted = if itemRoot
			then gitFolderFiles(`{root}/{projects.promotedDir(reg, itemRoot, id)}`, true)
			else {}
		local parts = approval.partsOf(id, files, promoted)
		return files, parts
	end
	local approved: { [string]: string } = {} -- id -> approval.standing before the rewrite
	local reworked: { [string]: string } = {} -- f0465: id -> contract hash before the rewrite
	for id, dir in before do
		if store.isIssueId(id) then
			local files, parts = approvalView(id, dir)
			if files["approval.md"] and parts then
				local standing = approval.standing(files["approval.md"], parts)
				if standing ~= "stale" then
					approved[id] = standing
				end
			end
			if files["rework.md"] and parts then
				reworked[id] = contract.hash(parts)
			end
		end
	end
	local kept: { { raft: string, id: string, hash: string } } = {}
	for rid, dir in before do
		local doc = `{dir}/{rid}.md`
		if store.isRaftId(rid) and fs.isFile(doc) then
			local map = raftplan.parseGrouped(store.readFront(doc).grouped)
			for mid, h in map do
				local mdir = before[mid]
				if mdir and raftplan.recordHash(mid, gitFolderFiles(mdir, true)) == h then
					table.insert(kept, { raft = rid, id = mid, hash = h })
				end
			end
		end
	end
	rewrite()
	local after = byId()
	for id, standing in approved do
		local nid = idMap[id] or id
		local dir = after[nid]
		if dir and fs.isFile(`{dir}/approval.md`) then
			local _, parts = approvalView(nid, dir)
			if parts then
				local text = approval.reseal(fs.readFile(`{dir}/approval.md`), parts, standing)
				if text then
					fs.writeFile(`{dir}/approval.md`, text)
				end
			end
		end
	end
	local sendbackReseal = require("./sendback")
	for id, oldHash in reworked do
		local nid = idMap[id] or id
		local dir = after[nid]
		if dir and fs.isFile(`{dir}/rework.md`) then
			local _, parts = approvalView(nid, dir)
			if parts then
				local text =
					sendbackReseal.reseal(fs.readFile(`{dir}/rework.md`), oldHash, contract.hash(parts))
				if text then
					fs.writeFile(`{dir}/rework.md`, text)
				end
			end
		end
	end
	for _, k in kept do
		local rid, mid = idMap[k.raft] or k.raft, idMap[k.id] or k.id
		local rdir, mdir = after[rid], after[mid]
		if rdir and mdir then
			local fresh = raftplan.recordHash(mid, gitFolderFiles(mdir, true))
			local old, new = `{mid}@{k.hash}`, `{mid}@{fresh}`
			for _, name in fs.readDir(rdir) do
				if name == `{rid}.md` or string.match(name, "^design%-review%-%d+%.md$") then
					local p = `{rdir}/{name}`
					local text = fs.readFile(p)
					local parts: { string } = {}
					local at = 1
					while true do
						local a, b = string.find(text, old, at, true)
						if not a then
							break
						end
						table.insert(parts, string.sub(text, at, a - 1) .. new)
						at = (b :: number) + 1
					end
					if #parts > 0 then
						table.insert(parts, string.sub(text, at))
						fs.writeFile(p, table.concat(parts))
					end
				end
			end
		end
	end
end

local cmd = {}

function cmd.new(pos: { string }, opts: { [string]: { string } })
	local ownerIdea = pos[1] == "issue" and opts["--owner-idea"] ~= nil
	if not ownerIdea then
		refuseInMainCheckout("new")
	end
	local autospend = require("./autospend")
	local what = pos[1]
	if what == "issue" then
		local prefix, slug = pos[2], pos[3]
		if not (prefix and store.TYPES[prefix] and slug) then
			fail("usage: new issue <f|d|c> <slug> [--raft R0010] [--project <name>]")
		end
		if not string.match(slug, "^[a-z][a-z0-9%-]*$") then
			fail(`invalid slug: {slug} (lowercase words joined by hyphens)`)
		end
		local customTitle: string? = nil
		if ownerIdea then
			require("./approvewalk").refuseOwnerEnv({
				fail = fail,
				terminal = function(): boolean
					return false
				end,
				hasOrigin = hasOrigin,
				worktrees = worktrees,
				projectRoot = function(): string?
					return nil
				end,
			}, "new", slug, "./zn new issue")
			if opts["--raft"] then
				stdio.ewrite("new --owner-idea does not take --raft\n")
				process.exit(2)
			end
			if opts["--title"] then
				local rawTitle = sh.trim(opts["--title"][1])
				if rawTitle == "" or #rawTitle > 120 or string.find(rawTitle, "[%z\1-\31\127]") then
					stdio.ewrite("new --owner-idea: --title must be non-empty single-line printable text\n")
					process.exit(2)
				end
				customTitle = rawTitle
			end
			if opts["--desc-stdin"] then
				local rawDesc = stdio.readToEnd()
				local norm = (string.gsub(string.gsub(rawDesc, "\r\n", "\n"), "\r", "\n"))
				local trimmed = sh.trim(norm)
				if trimmed == "" then
					stdio.ewrite("new --owner-idea: description on stdin must be non-empty\n")
					process.exit(2)
				end
				local safeLines: { string } = {}
				for line in string.gmatch(trimmed .. "\n", "(.-)\n") do
					if string.sub(line, 1, 3) == "## " or string.sub(line, 1, 3) == "---" then
						table.insert(safeLines, "  " .. line)
					else
						table.insert(safeLines, line)
					end
				end
				opts = table.clone(opts)
				opts["--desc"] = { table.concat(safeLines, "\n") }
			end
		end
		refuseStale()
		refuseInWindow("new issue")
		local raftId = opts["--raft"] and opts["--raft"][1]
		-- an emergent issue's raft gives its project; any other issue's comes from --project or the directory
		local root = ""
		if ownerIdea then
			local reg = projects.load(".")
			local wantedProj = opts["--project"] and sh.trim(opts["--project"][1]) or ""
			if wantedProj ~= "" then
				local found = projects.named(reg, wantedProj)
				if not found then
					stdio.ewrite(`new --owner-idea: unknown project "{wantedProj}"\n`)
					process.exit(2)
				end
				root = (found :: projects.Project).root
			elseif #reg.projects == 1 then
				root = reg.projects[1].root
			else
				stdio.ewrite("new --owner-idea: --project is required in a multi-project repository\n")
				process.exit(2)
			end
		else
			root = if raftId and not opts["--project"] then "" else projectRoot(opts, "new issue")
		end
		if raftId then
			local raft = store.get(raftId) -- an unknown raft fails here
			-- an emergent issue lives beside its raft, in the raft's project
			if opts["--project"] and root ~= raft.root then
				fail(`--raft {raftId} is in {raft.root}: an emergent issue is made in its raft's project`)
			end
			root = raft.root
			local current = currentRaft()
			if not current or current.id ~= raftId then
				fail(
					`--raft {raftId}: an emergent issue is made on the raft's own branch, in its worktree (./zn worktree {raftId})`
				)
			end
		end
		local state: store.State = if raftId then "active" else "backlog"
		-- c0282: an emergent issue is rafted from the start, so its `rafted` row names who made it
		local actor: string?, via: string? = nil, nil
		if raftId then
			actor, via = lifecycle.who(opts)
		end
		if ownerIdea and not publishing() then
			fail("new --owner-idea needs publishing: an origin, and PICKMAN_PUBLISH not 0")
		end
		if state == "backlog" and publishing() then
			local chosen = ""
			refuseStale()
			local r = published(publish.commit(".", function(paths, read, roots, counter)
				if not table.find(roots, root) then
					return `{root} is not a project root in origin/main's {projects.FILE}`
				end
				local ids = idsOf(paths, "issue")
				for _, id in localIds("issue") do
					table.insert(ids, id)
				end
				local n, raise, err = reserve("issue", ids, read, counter)
				if err then
					return err
				end
				chosen = store.formatId(prefix, n or statusLib.nextNumber(ids))
				local vars = {
					ID = chosen,
					TYPE = store.TYPES[prefix],
					TITLE = customTitle or title(slug),
					SLUG = slug,
					RAFT = "",
					EMERGENT = "false",
					DATE = today(),
				}
				local doc = withDesc(render(`{TEMPLATES}/issue/doc.md`, vars), opts)
				local changes: { publish.Change } = {
					{
						path = `{root}/issues/{chosen}/{chosen}.md`,
						content = withFront(withFront(doc, "idea", "unchallenged"), "status", stamp("new")),
					},
					{
						path = `{root}/issues/{chosen}/check.sh`,
						content = render(`{TEMPLATES}/issue/check.sh`, vars),
						mode = "100755",
					},
				}
				if raise then
					table.insert(changes, raise)
				end
				return changes
			end, function()
				return `tracker: new {chosen} {slug}`
			end))
			if not r.ok then
				fail(
					-- in a host (f0428) no hint: a ticket made locally there leaves untracked files that stop the next command
					if string.find(r.reason or "", `has no {projects.FILE}`, 1, true)
							or process.env.ZN_FRONT_DOOR == "1"
						then `new: could not publish to origin/main: {r.reason}`
						else `new: could not publish to origin/main: {r.reason}\n(PICKMAN_PUBLISH=0 creates it locally instead)`
				)
			end
			if ownerIdea then
				local before = sh.git({ "rev-parse", "HEAD" })
				sh.git({ "fetch", "--quiet", "origin", "main" })
				local pulled = sh.run("git", { "pull", "--ff-only", "--quiet" })
				if not pulled.ok then
					fail(
						`new --owner-idea: cannot fast-forward main checkout: {sh.trim(
							pulled.stderr .. pulled.stdout
						)}`
					)
				end
				local repoMain = mainRoot()
				sweepStale(repoMain, before, sh.git({ "rev-parse", "HEAD" }))
				pcall(function()
					local themewrite = require("./themewrite")
					themewrite.refresh(
						repoMain,
						board.collect(nil, repoMain),
						sh.git({ "-C", repoMain, "rev-parse", "--short", "HEAD" })
					)
				end)
				pcall(function()
					require("./livecall").poke("themes", "")
				end)
				print(`{chosen}\t{root}/issues/{chosen}/{chosen}.md`)
				return
			end
			-- inside a raft's worktree the stub reaches the branch with the final merge of origin/main
			if not raftIsActiveHere() then
				mergeOrigin()
			end
			autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), chosen)
			-- started by a host's front door (ZN_ABSOLUTE_PATHS), the caller is not in this checkout: print where the file is
			print(
				`{if process.env.ZN_ABSOLUTE_PATHS == "1"
					then string.gsub(process.cwd, "/+$", "") .. "/"
					else ""}{root}/issues/{chosen}/{chosen}.md`
			)
			return
		end
		-- an emergent issue reserves its number on origin/main (only the counter is pushed); offline, the local counter
		local reserved = if publishing() then reserveOnOrigin("issue", localIds("issue")) else nil
		local n = reserved
			or localNumber("issue", function()
				return store.nextNumber("issue", originIds("issue"))
			end)
		local id = store.formatId(prefix, n)
		local dir = store.dirFor("issue", state, id, root)
		fs.writeDir(dir)
		local vars = {
			ID = id,
			TYPE = store.TYPES[prefix],
			TITLE = title(slug),
			SLUG = slug,
			RAFT = raftId or "",
			EMERGENT = if state == "active" then "true" else "false",
			DATE = today(),
		}
		fs.writeFile(
			`{dir}/{id}.md`,
			withFront(withDesc(render(`{TEMPLATES}/issue/doc.md`, vars), opts), "idea", "unchallenged")
		)
		fs.writeFile(`{dir}/check.sh`, render(`{TEMPLATES}/issue/check.sh`, vars))
		sh.must("chmod", { "+x", `{dir}/check.sh` })
		if raftId and actor then
			lifecycle.append(dir, id, "rafted", actor, lifecycle.prov().raftDetail(raftId, via))
		end
		autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), id)
		print(
			`{if process.env.ZN_ABSOLUTE_PATHS == "1" then string.gsub(process.cwd, "/+$", "") .. "/" else ""}{dir}/{id}.md`
		)
	elseif what == "raft" then
		local rtype, slug = pos[2], pos[3]
		if not (rtype and store.PREFIX[rtype] and slug) then
			fail("usage: new raft <feature|defect|chore> <slug> <issue>... [--single] [--project <name>]")
		end
		-- the raft's project comes from --project or the directory, and holds every member (c0114)
		local wanted = projectRoot(opts, "new raft")
		refuseStale()
		refuseInWindow("new raft")
		if not string.match(slug, "^[a-z][a-z0-9%-]*$") then
			fail(`invalid slug: {slug} (lowercase words joined by hyphens)`)
		end
		-- c0282: each member gets a `rafted` row; who is read before anything is published
		local actor, via = lifecycle.who(opts)
		for i = 4, #pos do
			local member = store.find(pos[i])
			if member then
				lifecycle.check(member.dir)
			end
		end
		if publishing() then
			if sh.git({ "status", "--porcelain" }) ~= "" then
				fail(
					"working tree is not clean: commit or stash first (new raft merges origin/main right after it claims)"
				)
			end
			local ids: { string } = {}
			for i = 4, #pos do
				table.insert(ids, pos[i])
			end
			if #ids == 0 then
				fail("a raft needs at least one issue")
			end
			local chosen = ""
			local root = ""
			-- c0116: one fresh value, so `release` and the same-claim test never mistake another raft's claim for it
			local claim = freshStamp("preparing")
			refuseStale()
			local r = published(publish.commit(".", function(paths, read, roots, counter)
				-- a raft lives in its members' project, and never spans two (c0114)
				root = ""
				for _, id in ids do
					local path = docPath(paths, id)
					local at: string? = nil
					if path then
						at = select(3, publish.itemPath(path))
					end
					if at then
						if root ~= "" and at ~= root then
							return `a raft holds issues of one project: {id} is in {at}, not {root}`
						end
						if at ~= wanted then
							return `the raft is made in {wanted}: {id} is in {at}`
						end
						root = at
					end
				end
				if root ~= "" and not table.find(roots, root) then
					return `{root} is not a project root in origin/main's {projects.FILE}`
				end
				local known = idsOf(paths, "raft")
				for _, raft in store.all("raft") do
					table.insert(known, raft.id)
				end
				local n, raise, err = reserve("raft", known, read, counter)
				if err then
					return err
				end
				chosen = store.formatId("R", n or statusLib.nextNumber(known))
				local changes: { publish.Change } = {}
				-- c0116: the members are all `new` (the old prep: each is claimed with the raft's stamp) or all
				-- `prepared` with a ready design (z-raft: the stamp claims the raft only, and a prepared member is never
				-- restamped). Membership itself is each issue's `raft:` line, written in this worktree and carried by the
				-- rafting PR: two PRs that raft one issue edit that one line, so the second cannot merge cleanly.
				local kinds: { [string]: boolean } = {}
				local solo: string? = nil
				local lines: { string? } = {}
				for _, id in ids do
					local path = docPath(paths, id)
					local text = path and read(path)
					if not path or not text then
						return `{id} is not on origin/main`
					end
					local front = frontOf(text)
					table.insert(lines, front.tributary)
					local owner = front.raft
					if owner and owner ~= "" then
						return `{id} already belongs to {owner}`
					end
					local st = statusLib.effective(front, stateOfPath(path))
					if stateOfPath(path) ~= "backlog" then
						return `{id} is {st} on origin/main: a raft takes backlog issues only`
					end
					if st == "prepared" and front.design ~= "ready" then
						return `{id} is prepared on origin/main without design: ready`
					end
					if st ~= "new" and st ~= "prepared" then
						return `{id} is {st} on origin/main, not new or prepared`
					end
					kinds[st] = true
					if front.solo == "true" then
						solo = id
					end
					if store.TYPES[string.sub(id, 1, 1)] ~= rtype then
						return `{id} is a {store.TYPES[string.sub(id, 1, 1)]}; a {rtype} raft cannot contain it`
					end
					-- only `status:` is written: `raft:` sits beside `depends_on:`, which a capture PR may be editing
					if st == "new" then
						table.insert(changes, { path = path, content = withFront(text, "status", claim) })
					end
				end
				if kinds.new and kinds.prepared then
					return "a raft is made of new issues (claimed with it) or of prepared ones (z-raft), not both"
				end
				if solo and #ids > 1 then
					return `{solo} is solo: true (a recorded user decision): it is rafted alone`
				end
				local vars = {
					ID = chosen,
					TYPE = rtype,
					TITLE = title(slug),
					SLUG = slug,
					SINGLE = if opts["--single"] then "true" else "false",
					ISSUES = table.concat(ids, ", "),
					DATE = today(),
					PROJECT = projectNameOf(root),
				}
				-- f0420: the raft carries its members' common tributary (empty when they differ)
				local raftText = withFront(render(`{TEMPLATES}/raft/doc.md`, vars), "status", claim)
				local common = tributaries.common(lines)
				if common then
					raftText = withFront(raftText, "tributary", common)
				end
				table.insert(changes, {
					path = `{root}/rafts/{chosen}/{chosen}.md`,
					content = raftText,
				})
				table.insert(changes, {
					path = `{root}/rafts/{chosen}/check.sh`,
					content = render(`{TEMPLATES}/raft/check.sh`, vars),
					mode = "100755",
				})
				if raise then
					table.insert(changes, raise)
				end
				return changes
			end, function()
				return `tracker: new raft {chosen} {slug}`
			end))
			if not r.ok then
				fail(`new raft: {r.reason}`)
			end
			-- this checkout's claim: a re-run here resumes it, and `release` gives back only a claim it finds here
			rememberClaim(chosen, claim)
			mergeOrigin()
			-- membership is written locally and committed, so later merges of origin/main stay clean
			local grouped: { string } = {}
			for _, id in ids do
				local item = store.get(id)
				store.setFront(item.doc, "raft", chosen)
				sh.git({ "add", item.doc })
				lifecycle.append(item.dir, id, "rafted", actor, lifecycle.prov().raftDetail(chosen, via))
				if statusLib.effective(frontOf(fs.readFile(item.doc)), item.state) == "prepared" then
					table.insert(grouped, id)
				end
			end
			if #grouped > 0 then
				local raftDoc = store.get(chosen).doc
				recordGrouped(raftDoc, grouped)
				sh.git({ "add", raftDoc })
			end
			sh.git({ "commit", "--quiet", "-m", `tracker: {chosen} members` })
			autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), chosen)
			print(`{root}/rafts/{chosen}/{chosen}.md`)
			return
		end
		local members: { store.Item } = {}
		for i = 4, #pos do
			local issue = store.get(pos[i])
			if store.typeOf(issue) ~= rtype then
				fail(`{issue.id} is a {store.typeOf(issue)}; a {rtype} raft cannot contain it`)
			end
			local current = store.readFront(issue.doc).raft
			if current and current ~= "" then
				fail(`{issue.id} already belongs to {current}`)
			end
			table.insert(members, issue)
		end
		if #members == 0 then
			fail("a raft needs at least one issue")
		end
		local root = members[1].root
		for _, m in members do
			if m.root ~= root then
				fail(`a raft holds issues of one project: {m.id} is in {m.root}, not {root}`)
			end
		end
		if root ~= wanted then
			fail(`the raft is made in {wanted}: {members[1].id} is in {root}`)
		end
		local id = store.formatId(
			"R",
			localNumber("raft", function()
				return store.nextNumber("raft", originIds("raft"))
			end)
		)
		local dir = store.dirFor("raft", "backlog", id, root)
		fs.writeDir(dir)
		local ids: { string } = {}
		for _, m in members do
			table.insert(ids, m.id)
			store.setFront(m.doc, "raft", id)
			lifecycle.append(m.dir, m.id, "rafted", actor, lifecycle.prov().raftDetail(id, via))
		end
		local vars = {
			ID = id,
			TYPE = rtype,
			TITLE = title(slug),
			SLUG = slug,
			SINGLE = if opts["--single"] then "true" else "false",
			ISSUES = table.concat(ids, ", "),
			DATE = today(),
			PROJECT = projectNameOf(root),
		}
		local localLines: { string? } = {}
		for _, m in members do
			table.insert(localLines, store.readFront(m.doc).tributary)
		end
		local localCommon = tributaries.common(localLines)
		local localText = render(`{TEMPLATES}/raft/doc.md`, vars)
		if localCommon then
			localText = withFront(localText, "tributary", localCommon)
		end
		fs.writeFile(`{dir}/{id}.md`, localText)
		fs.writeFile(`{dir}/check.sh`, render(`{TEMPLATES}/raft/check.sh`, vars))
		sh.must("chmod", { "+x", `{dir}/check.sh` })
		print(`{dir}/{id}.md`)
	else
		fail(USAGE)
	end
end

-- c0116: whether a document's `## <heading>` section holds any text beyond the template's comment.
local function sectionWritten(text: string, heading: string): boolean
	local body = string.match(text .. "\n## ", `\n## {heading}\n(.-)\n## `)
	if not body then
		return false
	end
	return string.match((string.gsub(body, "<!%-%-.-%-%->", "")), "%S") ~= nil
end

local function originPaths(): { string }
	if process.env.ZN_FRONT_DOOR == "1" then -- in a host (f0428) git's words never name the tracker's address
		local r = sh.run("git", { "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main" })
		if not r.ok then
			fail(`fetching the tracker's main failed: {publish.remoteWords(".", sh.trim(r.stderr))}`)
		end
	else
		sh.git({ "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main" }) -- by its full name (f0428): never a tag named main
	end
	local ok, paths = originTree()
	if not ok then
		fail(`cannot read origin/main's project roots ({projects.FILE})`)
	end
	return paths
end

-- Publishes `to` for `id` (and, for a raft, its members) on origin/main and brings it into this checkout. Shared by
-- `status` and by `stop`'s give-back of a legacy-started raft.
-- The latest `<prefix>-NNN.md` in a folder (design-review or review), or 0 when there is none.
local function latestRound(dir: string, prefix: string): number
	local best = 0
	if not fs.isDir(dir) then
		return 0
	end
	for _, name in fs.readDir(dir) do
		local pattern = "^" .. prefix .. "%-(%d+)%.md$"
		local found = string.match(name, pattern)
		local n = if typeof(found) == "string" then tonumber(found) else nil
		if n and n > best then
			best = n
		end
	end
	return best
end

-- What the one design review still leaves for the human, or nil when there is no review or the list is ruled.
-- f0399: a Guessed line in this item's document that names no recorded guess. A raft's line that names only a
-- guess means its first member's.
-- f0399's helpers share one table: the main chunk is near its limit of locals.
local f0399 = { lib = require("./guesses") }
function f0399.guessedGap(item: store.Item): string?
	local own = item.id
	if item.kind == "raft" then
		local first = layergit.orderedMembers(item)[1]
		own = if first then first.id else ""
	end
	return require("./readycheck").guessedProblem(
		item.id,
		fs.readFile(item.doc),
		own,
		function(id: string): string?
			local found = if store.isIssueId(id) then store.find(id) else nil
			local path = if found then `{found.dir}/{f0399.lib.FILE}` else ""
			return if path ~= "" and fs.isFile(path) then fs.readFile(path) else nil
		end
	)
end

-- f0399: a guess is only ever added. The refusal when this tree's guesses.md for `issue` no longer holds a guess
-- as `ref` has it (origin/main at any state's path, or a pushed layer branch at this path).
function f0399.guessesKept(issue: store.Item, refs: { string }): string?
	local path = `{issue.dir}/{f0399.lib.FILE}`
	local now = if fs.isFile(path) then fs.readFile(path) else nil
	for _, ref in refs do
		local places = { path }
		for _, state in { "backlog", "active", "done" } :: { store.State } do
			local at = `{store.dirFor("issue", state, issue.id, issue.root)}/{f0399.lib.FILE}`
			if not table.find(places, at) then
				table.insert(places, at)
			end
		end
		for _, at in places do
			local was = sh.run("git", { "show", `{ref}:{at}` })
			if was.ok and not f0399.lib.extends(was.stdout, now) then
				local old: { any } = f0399.lib.parse(was.stdout) or {}
				local new: { any } = (if now then f0399.lib.parse(now) else nil) or {}
				local lost = if old[1] then old[1].id else "G1"
				for i, g in old do
					local n = new[i]
					if
						not n
						or n.step ~= g.step
						or n.when ~= g.when
						or n.open ~= g.open
						or n.chose ~= g.chose
						or n.why ~= g.why
					then
						lost = g.id
						break
					end
				end
				return `{issue.id}: guesses.md no longer holds {lost} as it was pushed: a guess is never removed or changed (add a new one that names it)`
			end
		end
	end
	return nil
end

-- f0399: why `item`'s approval does not hold in this tree ("no approval", "changed: <parts>"), or nil. A contract
-- that cannot be read fails the command.
function f0399.approvalGap(item: store.Item): string?
	local found, err = approval.verdict(".", item)
	if not found then
		fail(`{item.id}: {err}`)
	end
	local verdict = found :: approval.Verdict
	if verdict.state == "holds" then
		return nil
	end
	if verdict.state == "none" then
		return "no approval"
	end
	if verdict.state == "bad" then
		fail(`{item.id}: {approval.file(item)} does not parse: {verdict.err}`)
	end
	return `changed: {table.concat(verdict.changed, ", ")}`
end

-- f0465: read rework.md for an issue from `ref` (default "origin/main"), checking both active/ and backlog paths
-- across all registered roots so a just-stopped or just-readied ticket's rework.md is never missed.
-- Fails closed on a malformed file.
function f0399.readOriginRework(id: string, ref: string?): ({ any }, string?)
	local atRef = ref or "origin/main"
	local sendback = require("./sendback")
	local reg = projects.at(atRef)
	local roots: { string } = if reg then projects.roots(reg) else store.roots()
	for _, r in roots do
		for _, st in { "active", "backlog" } :: { store.State } do
			local d = store.dirFor("issue", st, id, r)
			local got = sh.run("git", { "show", `{atRef}:{d}/{sendback.FILE}` })
			if got.ok then
				local entries, err = sendback.parse(got.stdout)
				if not entries then
					fail(`{id}: {sendback.FILE} does not parse: {err}`)
				end
				return entries :: any, got.stdout
			end
		end
	end
	return {}, nil
end

-- f0465: build contract.Parts for an issue folder inside a `publish.commit` tree snapshot (`paths`, `read`).
function f0399.treeParts(
	id: string,
	dir: string,
	paths: { string },
	read: (string) -> string?
): contract.Parts?
	local folder = treeFolderFiles(paths, read, dir)
	local promoted: { [string]: string }? = nil
	local anySpec = false
	for rel in folder do
		if string.match(rel, "^acceptance/.+%.spec%.luau$") then
			anySpec = true
			break
		end
	end
	if not anySpec then
		local reg = projects.at("origin/main")
		if reg then
			local root = projects.rootOf(dir, projects.roots(reg))
			if root then
				local dest = projects.promotedDir(reg, root, id)
				promoted = treeFolderFiles(paths, read, dest)
			end
		end
	end
	local parts = approval.partsOf(id, folder, promoted)
	return parts
end

-- f0465: evaluate sendback.state for a store.Item against `approvalWhen`, reading rework.md from origin/main
-- (or disk when there is no origin).
function f0399.reworkStateFor(item: store.Item, approvalWhen: string?): any
	local sendback = require("./sendback")
	local entries: { any } = {}
	if hasOrigin() then
		entries = f0399.readOriginRework(item.id, "origin/main")
	else
		local rwPath = `{item.dir}/{sendback.FILE}`
		if fs.isFile(rwPath) then
			local parsed, err = sendback.parse(fs.readFile(rwPath))
			if not parsed then
				fail(`{item.id}: {sendback.FILE} does not parse: {err}`)
			end
			entries = parsed :: any
		end
	end
	if #entries == 0 then
		return sendback.state({}, true, "", "backlog", nil, approvalWhen)
	end
	local front = store.readFront(item.doc)
	local parts = approval.collect(".", item)
	local hash = if parts then contract.hash(parts) else ""
	local layerState: "backlog" | "unfinished" | "finished" = "backlog"
	local finishPatchId: string? = nil
	if item.state == "active" then
		local raftId = front.raft or ""
		if raftId ~= "" then
			layerState, finishPatchId = layergit.layerReworkState(raftId, item.id)
		end
	end
	return sendback.state(entries, front.design == "ready", hash, layerState, finishPatchId, approvalWhen)
end

-- f0465: inspect a backlog issue's rework state strictly from `base` (e.g. origin/main) for land/scope guards.
function f0399.backlogReworkAt(id: string, base: string, root: string): any?
	local sendback = require("./sendback")
	local dir = store.dirFor("issue", "backlog", id, root)
	local shownRw = sh.run("git", { "show", `{base}:{dir}/{sendback.FILE}` })
	if not shownRw.ok then
		return nil
	end
	local entries, err = sendback.parse(shownRw.stdout)
	if not entries then
		fail(`{id}: {sendback.FILE} does not parse: {err}`)
	end
	local shownDoc = sh.run("git", { "show", `{base}:{dir}/{id}.md` })
	if not shownDoc.ok then
		return nil
	end
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", base, "--", dir })
	local folder: { [string]: string } = {}
	if listed.ok then
		local prefix = dir .. "/"
		for relPath in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			if string.sub(relPath, 1, #prefix) == prefix then
				local body = sh.run("git", { "show", `{base}:{relPath}` })
				if body.ok then
					folder[string.sub(relPath, #prefix + 1)] = body.stdout
				end
			end
		end
	end
	local promoted: { [string]: string } = {}
	local anySpec = false
	for rel in folder do
		if string.match(rel, "^acceptance/.+%.spec%.luau$") then
			anySpec = true
			break
		end
	end
	if not anySpec then
		local reg = projects.at(base)
		if reg then
			local dest = projects.promotedDir(reg, root, id)
			local lp = sh.run("git", { "ls-tree", "-r", "--name-only", base, "--", dest })
			if lp.ok then
				local prefix = dest .. "/"
				for relPath in string.gmatch(lp.stdout .. "\n", "([^\n]*)\n") do
					if
						string.sub(relPath, 1, #prefix) == prefix and string.match(relPath, "%.spec%.luau$")
					then
						local body = sh.run("git", { "show", `{base}:{relPath}` })
						if body.ok then
							promoted[string.sub(relPath, #prefix + 1)] = body.stdout
						end
					end
				end
			end
		end
	end
	local parts = approval.partsOf(id, folder, promoted)
	local hash = if parts then contract.hash(parts) else ""
	local f = frontOf(shownDoc.stdout)
	local lastApp = sendback.lastApprovalWhen(folder["approval.md"])
	return sendback.state(entries :: any, f.design == "ready", hash, "backlog", nil, lastApp)
end

local function designOpen(item: store.Item): string?
	local n = latestRound(item.dir, "design-review")
	if n == 0 then
		return nil
	end
	local num = string.format("%03d", n)
	local review = fs.readFile(`{item.dir}/design-review-{num}.md`)
	local refutePath = `{item.dir}/design-refute-{num}.md`
	local refute = if fs.isFile(refutePath) then fs.readFile(refutePath) else ""
	return openlist.problem(review, refute, fs.readFile(item.doc), `design-review-{num}.md`)
end

local function setStatus(id: string, to: string, opts: { [string]: { string } }?)
	-- c0282: a give-back (`status <id> new`) names who unblocked each issue it changes
	local unblocker = if to == "new" then (lifecycle.who(opts)) else nil
	local moved: { { id: string, from: string } } = {}
	local carried = false
	local told: { [string]: any } = { unit = id } -- f0424: what the design-started / design-filed event carries
	refuseStale()
	local r = published(publish.commit(".", function(paths, read)
		moved = {}
		local path = docPath(paths, id)
		local text = path and read(path)
		if not path or not text then
			return `{id} is not on origin/main`
		end
		local front = frontOf(text)
		told = {
			unit = id,
			tributary = front.tributary,
			risk = front.risk,
			project = require("./liveemit").projectOfPath(path),
		}
		local from = statusLib.effective(front, stateOfPath(path))
		carried = statusLib.carriedByPr(from, to)
		-- a carried move lands with the prep PR, so it follows the member list that PR will carry
		local list = front.issues
		if carried and store.isRaftId(id) then
			list = store.readFront(store.get(id).doc).issues
		end
		local targets = { id }
		if store.isRaftId(id) then
			for _, m in store.idList(list) do
				table.insert(targets, m)
			end
		end
		local value = stamp(to)
		local changes: { publish.Change } = {}
		local rafted = false -- c0116: a member that was prepared on origin (z-raft grouped it)
		local originHashes: { [string]: string? } = {} -- c0116 (review 002 F1, 003 F1): each member's record on origin
		local groupedHere: { string } = {} -- c0116 (review 003 F5): prepared members this rafting grouped
		for _, t in targets do
			local tp = docPath(paths, t)
			local tt = tp and read(tp)
			if not tp or not tt then
				return `{t} is not on origin/main`
			end
			local tf = frontOf(tt)
			if stateOfPath(tp) == "active" then
				local raftId = if store.isRaftId(id) then id else (tf.raft or "")
				return `{t} is readied (in active/): use ./zn stop {if raftId ~= "" then raftId else "<R-id>"}`
			end
			local cur = statusLib.effective(tf, stateOfPath(tp))
			-- c0278: closed (won't do) is final; checked after the active/ refusal, before every other
			if cur == "closed" then
				return `{t} is closed (won't do): nothing moves a closed issue`
			end
			local tDir = string.sub(tp, 1, #tp - #t - 4)
			local sendback = require("./sendback")
			local rwText = read(`{tDir}/{sendback.FILE}`)
			local rwEntries: { any }? = nil
			local rwState: any = nil
			local rwOriginHash = ""
			if rwText then
				local parsed, perr = sendback.parse(rwText)
				if not parsed then
					return `{t}: {sendback.FILE} does not parse: {perr}`
				end
				rwEntries = parsed
				local op = f0399.treeParts(t, tDir, paths, read)
				rwOriginHash = if op then contract.hash(op) else ""
				rwState = sendback.state(
					parsed,
					tf.design == "ready",
					rwOriginHash,
					"backlog",
					nil,
					sendback.lastApprovalWhen(read(`{tDir}/approval.md`))
				)
			end
			if t ~= id and carried and store.isRaftId(id) then
				originHashes[t] = raftplan.recordHash(t, treeFolderFiles(paths, read, tDir))
			end
			-- c0116 (review 001 F1): an issue in a raft is redesigned through its raft, never claimed past it
			-- f0465: an issue with an open idea/design rework on origin/main is claimed in place while keeping raft:
			if
				t == id
				and not store.isRaftId(id)
				and to == "preparing"
				and (tf.raft or "") ~= ""
				and not (rwState ~= nil and rwState.open)
			then
				return `{id} is in {tf.raft} on origin/main: z-raft takes it out first (./zn unfold {tf.raft} {id}), then z-design claims it`
			end
			if t ~= id then
				-- c0116: an issue belongs to the raft its own `raft:` line names on origin/main. A member another raft
				-- holds there is refused, unless that raft carries this raft's own claim stamp (recombine's other raft).
				local owner = tf.raft or ""
				if owner ~= "" and owner ~= id then
					local op = docPath(paths, owner)
					local ot = op and read(op)
					local same = carried
						and front.status ~= nil
						and ot ~= nil
						and frontOf(ot).status == front.status
					if not same then
						return `{t} belongs to {owner} on origin/main, not {id}`
					end
				end
				-- a prepared member is never restamped: a published move leaves it as it is, the carried move takes it
				if cur == "prepared" then
					if carried then
						if store.readFront(store.get(t).doc).design ~= "ready" then
							return `{t} is not design: ready: set it (z-design) before status {id} prepared`
						end
						rafted = true
						if owner ~= id then
							table.insert(groupedHere, t)
						end
					end
					continue
				end
				-- c0116 (review 001 F1): a preparing member is this raft's own claim (its stamp) or one this
				-- checkout made (`status <id> preparing` here); any other is another terminal's live claim
				if
					carried
					and cur == "preparing"
					and tf.status ~= front.status
					and not (tf.status ~= nil and tf.status == rememberedClaim(t))
				then
					return `{t} is claimed by another terminal ({tf.status}): drop it from {id} or release (if it is this checkout's own claim and its claim file was cleared: ./zn status {t} new, then claim it again)`
				end
			end
			if carried and t ~= id and cur ~= "preparing" then
				return `{t} is {cur} on origin/main: claim it first with ./zn status {t} preparing`
			end
			if carried then
				-- the move to `prepared` ties the two fields together: designs are ready first, and the one
				-- review's open list is empty or ruled (a refutation or an unclosed high waits for the human)
				local localItem = store.get(t)
				if store.readFront(localItem.doc).design ~= "ready" then
					return `{t} is not design: ready: set it (z-design) before status {id} prepared`
				end
				local gap = designOpen(localItem)
				if gap then
					return `{t}: {gap}`
				end
				local bad = require("./checkdesigncmd").refusal(localItem)
				if bad then
					return `{t}: {bad}`
				end
				local unnamed = f0399.guessedGap(localItem)
				if unnamed then
					return unnamed
				end
				-- f0465: carried prepared enforces ideaRecaptured + idea.designRefusal and rework.md-guess presence
				if rwEntries and not store.isRaftId(t) then
					local maxIdea = sendback.maxIdeaN(rwEntries)
					if maxIdea ~= nil then
						local readyfacts = require("./readyfacts")
						if
							not readyfacts.ideaRecaptured(
								t,
								rwEntries,
								tf.design == "ready",
								rwOriginHash,
								"origin/main"
							)
						then
							return `{t}: idea rework W{maxIdea} has not been re-captured yet. Run ./zn idea {t} --text "..." and ./zn land -m "tracker: new {t} <title>" first.`
						end
						local ideaWhy = idea.designRefusal(tt, read(`{tDir}/idea-review-001.md`), t)
						if ideaWhy then
							return ideaWhy
						end
					end
					local localGuessPath = `{localItem.dir}/{f0399.lib.FILE}`
					local localGuessText = if fs.isFile(localGuessPath)
						then fs.readFile(localGuessPath)
						else nil
					for _, e in rwEntries do
						if e.guess ~= "none" and not f0399.lib.has(localGuessText, e.guess) then
							return `{t}: rework W{e.n} cites {e.guess}, which is missing from {localGuessPath}: carry {e.guess} into {f0399.lib.FILE} before status {id} prepared`
						end
					end
				end
			end
			if
				not (
					statusLib.canMove(cur, to)
					or statusLib.canClaim(cur, to, tf.status ~= nil, store.isRaftId(id))
				)
			then
				return `{t} is {cur} on origin/main: cannot move to {to}`
			end
			if t == id and not store.isRaftId(id) and to == "preparing" then
				if rwEntries then
					local maxIdea = sendback.maxIdeaN(rwEntries)
					if maxIdea ~= nil then
						local readyfacts = require("./readyfacts")
						if
							not readyfacts.ideaRecaptured(
								t,
								rwEntries,
								tf.design == "ready",
								rwOriginHash,
								"origin/main"
							)
						then
							return `{t}: idea rework W{maxIdea} has not been re-captured yet. Run ./zn idea {t} --text "..." and ./zn land -m "tracker: new {t} <title>" first.`
						end
					end
				end
				local suffix = `/{t}.md`
				local reviewPath = if string.sub(tp, -#suffix) == suffix
					then string.sub(tp, 1, #tp - #suffix) .. "/idea-review-001.md"
					else ""
				local why = idea.designRefusal(tt, if reviewPath ~= "" then read(reviewPath) else nil, t)
				if why then
					return why
				end
			end
			table.insert(moved, { id = t, from = cur :: string })
			table.insert(changes, { path = tp, content = withFront(tt, "status", value) })
			if unblocker and not store.isRaftId(t) then
				-- c0282: the row is built from origin's file, in the same published commit as the status line
				local rec = string.gsub(tp, "[^/]+$", "provenance.md")
				local row, why =
					lifecycle.prov().record(read(rec), t, "unblocked", unblocker, "", lifecycle.now())
				if not row then
					return `{rec}: {why or "not a record"}`
				end
				table.insert(changes, { path = rec, content = row })
			end
		end
		-- c0116 (review 002 F1): a member redesigned on origin/main since z-raft grouped it (a claim and a landing inside
		-- the rafting window) leaves the rafting: its coherence review read the old design
		if carried and store.isRaftId(id) then
			local raftItem = store.get(id)
			local map, problem = raftplan.parseGrouped(store.readFront(raftItem.doc).grouped)
			if problem then
				return `{raftItem.doc}: {problem}`
			end
			local redesigned = regrouped(map, originHashes)
			if #redesigned > 0 then
				return `{table.concat(redesigned, ", ")}: changed on origin/main since {id} grouped it: drop it (./zn unfold {id} <id>), then fold it again and rerun the coherence review`
			end
			-- review 003 F5: only an old-flow member (stamped with the raft's value) goes without a record
			for _, t in groupedHere do
				if not map[t] then
					return `{t} has no grouped: record in {id}: fold it again (only a member stamped with {id}'s value is exempt)`
				end
			end
		end
		if carried and rafted then
			-- z-raft wrote the raft's own design, and a raft of several issues had its coherence review in this rafting
			local raftItem = store.get(id)
			local doc = fs.readFile(raftItem.doc)
			for _, heading in { "Theme", "Order & dependencies" } do
				if not sectionWritten(doc, heading) then
					return `{id} has no {heading}: z-raft writes it before status {id} prepared`
				end
			end
		end
		-- review 003 F2: a raft of several issues needs a coherence review of the record it now holds (after its Theme)
		if carried and store.isRaftId(id) and #targets > 2 then
			local raftItem = store.get(id)
			local map = raftplan.parseGrouped(store.readFront(raftItem.doc).grouped)
			if not raftplan.reviewCovers(gitFolderFiles(raftItem.dir), map) then
				local ids: { string } = {}
				for mid in map do
					table.insert(ids, mid)
				end
				table.sort(ids)
				return `{id}'s coherence review predates its record ({table.concat(ids, ", ")}): run a new raft-mode round (zz-review); never edit a review that is already written`
			end
		end
		if carried then
			return {}
		end
		return changes
	end, function()
		return `tracker: {id} {to}`
	end))
	if not r.ok then
		fail(r.reason or "publish failed")
	end
	if carried then
		local value = stamp(to)
		for _, m in moved do
			store.setFront(store.get(m.id).doc, "status", value)
		end
	else
		mergeOrigin()
		-- c0116: an issue claimed here is remembered, so this checkout's carried raft move may take it
		if not store.isRaftId(id) then
			if to == "preparing" then
				-- in a host's tracker the worktree has not merged what was published: read it from that commit (f0428)
				local doc = store.get(id).doc
				local text = if process.env.ZN_FRONT_DOOR == "1" and r.sha
					then sh.git({ "show", `{r.sha}:{doc}` })
					else fs.readFile(doc)
				rememberClaim(id, frontOf(text).status or "")
			elseif fs.isFile(claimFile(id)) then
				fs.removeFile(claimFile(id))
			end
		end
	end
	-- giving a claim back ends this worktree's ownership of it
	if store.isRaftId(id) and moved[1].from == "active" and fs.isFile(claimFile(id)) then
		fs.removeFile(claimFile(id))
	end
	-- f0424: told last, after the carried local writes above, so an event never names a step the tree has not taken
	if to == "preparing" or to == "prepared" then
		require("./liveemit").emit(if to == "preparing" then "design-started" else "design-filed", told)
	end
end

-- `status` lists what origin/main says about every item that is not done; `status <id>` prints one
-- item's status; `status <id> <to>` moves it (checked against origin/main, not the local file).
-- A move of a raft moves its members too. Published moves are pushed at once; the move to
-- `prepared` is carried by the prep PR and only edits the local documents. A readied item (in active/) is not
-- moved here: `stop` gives it back.
function cmd.status(pos: { string }, opts: { [string]: { string } })
	local autospend = require("./autospend")
	local id, to = pos[1], pos[2]
	if to then
		refuseInMainCheckout("status")
	end
	if not publishing() then
		fail("status needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	end
	if not id then
		local listed = originPaths()
		local roots = originRoots() :: { string }
		for _, p in listed do
			-- the item's own document only: spend.md sits beside it and must not list the item twice
			local fid, file = string.match(p, "/([fdcR]%d%d%d%d)/([^/]+)$")
			if fid and file == `{fid}.md` and publish.allowed(p, roots) and stateOfPath(p) ~= "done" then
				local front = frontOf(sh.git({ "show", `origin/main:{p}` }))
				local st = statusLib.effective(front, stateOfPath(p))
				-- c0278: a closed issue is finished, like a done one
				if st ~= "closed" then
					print(`{fid} {st} {front.title or ""}`)
				end
			end
		end
		return
	end
	if not to then
		local p = docPath(originPaths(), id)
		if not p then
			fail(`{id} is not on origin/main`)
		end
		print(
			statusLib.effective(
				frontOf(sh.git({ "show", `origin/main:{p :: string}` })),
				stateOfPath(p :: string)
			)
		)
		return
	end
	if not statusLib.parse(to) then
		fail(`unknown status {to} (new, preparing, prepared, active, done)`)
	end
	if to == "closed" then
		fail(`only ./zn close closes an issue: ./zn close {id} --reason "<why>"`)
	end
	if to == "active" then
		fail(
			"only ./zn start or ./zn ready claims active: it checks the tree, the designs and the dependencies first"
		)
	end
	if to == "prepared" and process.env.ZN_FRONT_DOOR == "1" then -- f0428: it edits tracked files in this worktree
		fail(
			`status {id} prepared: not yet available in a host repository (it edits tracked files in zn's worktree, and the tracker merge that would carry them is not built yet)`
		)
	end
	if to == "preparing" or to == "prepared" then -- f0459: the lifecycle model guard (engine/modelguard.luau)
		require("./modelcmd").guard(if store.isRaftId(id) then `status-raft-{to}` else `status-{to}`, id)
	end
	setStatus(id, to, opts)
	if to == "preparing" then
		autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), id)
	elseif to == "prepared" then
		autospend.row(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), id, "prep", "")
	end
end

-- c0278: a dependent of `id` is a live item document (backlog or active, not closed) whose depends_on holds `id`.
local function isLiveDependent(path: string, text: string, id: string): boolean
	local pid, rel = publish.itemPath(path)
	if not pid or pid == id or rel ~= `{pid}.md` or stateOfPath(path) == "done" then
		return false
	end
	if string.find(path, "/rafts/retired/", 1, true) then
		return false
	end
	local front = frontOf(text)
	if closing.isClosed(front) then
		return false
	end
	return table.find(store.idList(front.depends_on), id) ~= nil
end

-- `close <issue> --reason "<why>" [--carry]` (c0278): closes an issue as won't do. Published: one tracker-only commit
-- on origin/main that stamps its status: closed-… and appends wont_do: <why>, judged on that tree; the working tree is
-- not touched. Carried: the same edit written in this tree, judged on it, and nothing published; the branch's pull
-- request lands it. The folder stays where it is, so find, capture, lessons and spend read it as before.
function cmd.close(pos: { string }, opts: { [string]: { string } })
	local id = pos[1]
	if not id or pos[2] then
		fail(`usage: ./zn close <issue> --reason "<why>" [--carry]`)
	end
	local reasonArg = opts["--reason"] and opts["--reason"][1]
	local bad = closing.checkReason(reasonArg)
	if bad then
		fail(bad)
	end
	local reason = sh.trim(reasonArg :: string)
	local carry = opts["--carry"] ~= nil
	refuseInMainCheckout("close")
	local kind = if store.isRaftId(id) then "raft" else "issue"
	if carry then
		-- carried mode refuses a stale tree too (Design section 2, Where; R0115 review 001 F3)
		refuseStale()
		local item = store.find(id)
		local facts: closing.Facts =
			{ id = id, kind = kind, where = "none", status = "", raft = "", dependents = {} }
		if item then
			local text = fs.readFile(item.doc)
			local front = frontOf(text)
			facts.where = item.state
			facts.status = statusLib.effective(front, item.state)
			facts.raft = front.raft or ""
			for _, k in { "issue", "raft" } :: { store.Kind } do
				for _, other in store.all(k) do
					if other.state ~= "done" and isLiveDependent(other.doc, fs.readFile(other.doc), id) then
						table.insert(facts.dependents, other.id)
					end
				end
			end
			table.sort(facts.dependents)
		end
		local refused = closing.refusal(facts, "this tree")
		if refused then
			fail(refused)
		end
		local doc = (item :: store.Item).doc
		local edited = closing.edit(fs.readFile(doc), reason, stamp("closed"))
		if not edited then
			fail(`{doc} has no frontmatter`)
		end
		fs.writeFile(doc, edited :: string)
		print(`closed {id} in this tree (carried): commit it; it lands with this branch's pull request`)
		return
	end
	if not publishing() then
		fail(
			`close needs an origin remote (PICKMAN_PUBLISH=0 disables it): ./zn close {id} --reason "<why>" --carry closes it in this tree`
		)
	end
	refuseStale()
	local r = published(publish.commit(".", function(paths, read, roots, _counter, base)
		local path = docPath(paths, id)
		local text = path and read(path)
		local facts: closing.Facts =
			{ id = id, kind = kind, where = "none", status = "", raft = "", dependents = {} }
		if path and text then
			local front = frontOf(text)
			facts.where = stateOfPath(path)
			facts.status = statusLib.effective(front, facts.where)
			facts.raft = front.raft or ""
			-- one grep over the fetched base as a prefilter (E4), each hit confirmed by its depends_on list
			local args = { "grep", "-l", "-w", "-e", id, "--and", "-e", "^depends_on:", base, "--" }
			for _, root in roots do
				table.insert(args, `{root}/issues/`)
				table.insert(args, `{root}/rafts/`)
			end
			local hits, grepErr = closing.grepHits(sh.run("git", args))
			if not hits then
				return grepErr :: string
			end
			for _, hit in hits do
				local p = string.sub(hit, #base + 2)
				local dtext = read(p)
				local dep = publish.itemPath(p)
				if
					dtext
					and dep
					and isLiveDependent(p, dtext, id)
					and not table.find(facts.dependents, dep)
				then
					table.insert(facts.dependents, dep)
				end
			end
			table.sort(facts.dependents)
		end
		local refused = closing.refusal(facts, "origin/main")
		if refused then
			return refused
		end
		local edited = closing.edit(text :: string, reason, stamp("closed"))
		if not edited then
			return `{path} has no frontmatter`
		end
		return { { path = path :: string, content = edited :: string } }
	end, `tracker: close {id} won't do\n\nReason: {reason}`))
	if not r.ok then
		fail(`close: {r.reason}`)
	end
	print(`closed {id} on origin/main ({r.sha}): {reason}`)
end

-- c0116 (z-raft): an issue's raft is its own `raft:` line, written in a worktree and carried by the rafting PR, so two
-- PRs that raft one issue edit one line and the second cannot merge cleanly. The published claim stamps rafts only
-- (`preparing-…`); a prepared issue is never restamped. These commands share the start: a worktree with an origin, a
-- clean tree, and origin/main merged in first, so the local tree holds everything origin/main does.
local function raftingStart(what: string)
	refuseInMainCheckout(what)
	if not publishing() then
		fail(`{what} needs an origin remote (PICKMAN_PUBLISH=0 disables it)`)
	end
	if sh.git({ "status", "--porcelain" }) ~= "" then
		fail(`working tree is not clean: commit first ({what} merges origin/main before and after it claims)`)
	end
	refuseStale()
	local ok, why, aborted = require("./mergerecords").mergeRef("origin/main")
	if not ok then
		fail(
			`{what}: merging origin/main failed{if aborted
				then " (merge aborted)"
				else " (nothing was aborted)"}: {why}`
		)
	end
end

-- A raft's member list as a frontmatter value.
local function listValue(ids: { string }): string
	return `[{table.concat(ids, ", ")}]`
end

-- Refuses an issue that can't be rafted by z-raft: not a prepared backlog issue with a ready design, or one that
-- already names a raft (`raft:` is the lock) or is of another type or project than `raft`.
local function refuseUnraftable(issue: store.Item, raft: store.Item)
	local front = store.readFront(issue.doc)
	local st = statusLib.effective(frontOf(fs.readFile(issue.doc)), issue.state)
	if issue.state ~= "backlog" then
		fail(`{issue.id} is {st} in {issue.dir}: a raft takes backlog issues only`)
	end
	if st == "closed" then
		fail(`{issue.id} is closed (won't do): nothing moves a closed issue`)
	end
	if st ~= "prepared" or front.design ~= "ready" then
		fail(
			`{issue.id} is {st} (design: {front.design or "none"}): z-raft groups prepared issues only (z-design first)`
		)
	end
	if store.typeOf(issue) ~= store.typeOf(raft) then
		fail(`{issue.id} is a {store.typeOf(issue)}; a {store.typeOf(raft)} raft cannot contain it`)
	end
	if issue.root ~= raft.root then
		fail(`a raft holds issues of one project: {issue.id} is in {issue.root}, not {raft.root}`)
	end
end

-- `fold <R-id> <issue>...`: puts prepared, raftless issues into a prepared backlog raft. It publishes the raft's claim
-- (its status only), then writes each issue's `raft:` and the raft's `issues:` here and commits; z-raft then writes the
-- raft's design and runs the carried `status <R-id> prepared`. A raft this checkout already claimed is not claimed
-- again.
function cmd.fold(pos: { string }, opts: { [string]: { string } })
	local raftId = pos[1]
	if not raftId or not store.isRaftId(raftId) or #pos < 2 then
		fail("usage: fold <R-id> <issue>...")
	end
	local actor, via = lifecycle.who(opts)
	raftingStart("fold")
	local raft = store.get(raftId)
	if raft.kind ~= "raft" or raft.state ~= "backlog" then
		fail(`{raftId} is in {raft.dir}: fold takes a backlog raft`)
	end
	local ids: { string } = {}
	for i = 2, #pos do
		table.insert(ids, pos[i])
	end
	local members = store.members(raftId)
	local solo: string? = nil
	for _, m in members do
		if store.readFront(m.doc).solo == "true" then
			solo = m.id
		end
	end
	for _, id in ids do
		local issue = store.get(id)
		lifecycle.check(issue.dir)
		local owner = store.readFront(issue.doc).raft or ""
		if owner ~= "" then
			fail(`{id} already belongs to {owner}`)
		end
		refuseUnraftable(issue, raft)
		if store.readFront(issue.doc).solo == "true" and #members + #ids > 1 then
			solo = id
		end
	end
	if solo then
		fail(`{solo} is solo: true (a recorded user decision): it is rafted alone`)
	end
	local mine = rememberedClaim(raftId)
	local claim = freshStamp("preparing")
	local resumed = false
	refuseStale()
	local r = published(publish.commit(".", function(paths, read)
		resumed = false
		local rp = docPath(paths, raftId)
		local rt = rp and read(rp)
		if not rp or not rt then
			return `{raftId} is not on origin/main`
		end
		local rf = frontOf(rt)
		local st = statusLib.effective(rf, stateOfPath(rp))
		if st == "preparing" and mine ~= "" and rf.status == mine then
			resumed = true
		elseif st ~= "prepared" then
			return `{raftId} is {st} on origin/main: fold takes a prepared raft (or one this checkout claimed)`
		end
		for _, id in ids do
			local p = docPath(paths, id)
			local text = p and read(p)
			if not p or not text then
				return `{id} is not on origin/main`
			end
			local owner = frontOf(text).raft or ""
			if owner ~= "" then
				return `{id} already belongs to {owner} on origin/main`
			end
		end
		if resumed then
			return {}
		end
		return { { path = rp, content = withFront(rt, "status", claim) } }
	end, `tracker: fold into {raftId} (claim)`))
	if not r.ok then
		fail(`fold: {r.reason}`)
	end
	if not resumed then
		rememberClaim(raftId, claim)
		mergeOrigin()
	end
	raft = store.get(raftId)
	local list = store.idList(store.readFront(raft.doc).issues)
	for _, id in ids do
		local item = store.get(id)
		local doc = item.doc
		store.setFront(doc, "raft", raftId)
		sh.git({ "add", doc })
		lifecycle.append(item.dir, id, "rafted", actor, lifecycle.prov().raftDetail(raftId, via))
		if not table.find(list, id) then
			table.insert(list, id)
		end
	end
	store.setFront(raft.doc, "issues", listValue(list))
	-- f0420: the raft's tributary follows its members: their common line, empty when they differ
	local foldLines: { string? } = {}
	for _, id in list do
		table.insert(foldLines, store.readFront(store.get(id).doc).tributary)
	end
	store.setFront(raft.doc, "tributary", tributaries.common(foldLines) or "")
	recordGrouped(raft.doc, ids)
	sh.git({ "add", raft.doc })
	sh.git({ "commit", "--quiet", "-m", `tracker: fold {table.concat(ids, " ")} into {raftId}` })
	print(`folded {table.concat(ids, ", ")} into {raftId}`)
end

-- `unfold <R-id> <issue>...` (c0116, review 002 F3): takes members out of a backlog raft. It claims the raft as `fold`
-- does (its status only, published; this checkout's own claim is resumed), then clears each issue's `raft:`, drops it
-- from the raft's `issues:` and `grouped:` here and commits; z-raft then prepares the raft again (carried) and lands the
-- PR. A member of a landed raft goes back to z-design this way: once the PR lands, its claim is open again.
function cmd.unfold(pos: { string })
	local raftId = pos[1]
	if not raftId or not store.isRaftId(raftId) or #pos < 2 then
		fail("usage: unfold <R-id> <issue>...")
	end
	raftingStart("unfold")
	-- R0050 code review 002 F1: a raft that is retired or missing can't be claimed, so its members' raft: lines are
	-- cleared here with no claim (audit's dead-raft error names this command); the rafting PR carries them
	if not store.find(raftId) then
		local dead = "missing"
		for _, root in store.roots() do
			if fs.isDir(retiredDir(root, raftId)) then
				dead = "retired"
			end
		end
		local gone: { string } = {}
		for i = 2, #pos do
			local issue = store.get(pos[i])
			if (store.readFront(issue.doc).raft or "") ~= raftId then
				fail(`{issue.id} is not a member of {raftId}`)
			end
			if issue.state == "done" then
				fail(`{issue.id} is done: its raft: is history`)
			end
			-- review 003 F1: an active issue leaves active/ only by a published move, never in a branch
			if issue.state == "active" then
				fail(
					`{issue.id} is in active/: use ./zn stop {issue.id} (it gives the issue back to the backlog)`
				)
			end
			table.insert(gone, issue.id)
		end
		for _, id in gone do
			local doc = store.get(id).doc
			store.setFront(doc, "raft", "")
			sh.git({ "add", doc })
		end
		sh.git({
			"commit",
			"--quiet",
			"-m",
			`tracker: unfold {table.concat(gone, " ")} from {raftId} ({dead}: no claim)`,
		})
		print(`unfolded {table.concat(gone, ", ")} from {raftId} ({dead}: nothing to claim)`)
		return
	end
	local raft = store.get(raftId)
	if raft.kind ~= "raft" or raft.state ~= "backlog" then
		fail(`{raftId} is in {raft.dir}: unfold takes a backlog raft`)
	end
	local ids: { string } = {}
	for i = 2, #pos do
		local issue = store.get(pos[i])
		if (store.readFront(issue.doc).raft or "") ~= raftId then
			fail(`{issue.id} is not a member of {raftId}`)
		end
		table.insert(ids, issue.id)
	end
	local mine = rememberedClaim(raftId)
	local claim = freshStamp("preparing")
	local resumed = false
	refuseStale()
	local r = published(publish.commit(".", function(paths, read)
		resumed = false
		local rp = docPath(paths, raftId)
		local rt = rp and read(rp)
		if not rp or not rt then
			return `{raftId} is not on origin/main`
		end
		local rf = frontOf(rt)
		local st = statusLib.effective(rf, stateOfPath(rp))
		if st == "preparing" and mine ~= "" and rf.status == mine then
			resumed = true
			return {}
		elseif st ~= "prepared" then
			return `{raftId} is {st} on origin/main: unfold takes a prepared raft (or one this checkout claimed)`
		end
		return { { path = rp, content = withFront(rt, "status", claim) } }
	end, `tracker: unfold from {raftId} (claim)`))
	if not r.ok then
		fail(`unfold: {r.reason}`)
	end
	if not resumed then
		rememberClaim(raftId, claim)
		mergeOrigin()
	end
	raft = store.get(raftId)
	local left: { string } = {}
	for _, id in store.idList(store.readFront(raft.doc).issues) do
		if not table.find(ids, id) then
			table.insert(left, id)
		end
	end
	for _, id in ids do
		local doc = store.get(id).doc
		store.setFront(doc, "raft", "")
		sh.git({ "add", doc })
	end
	store.setFront(raft.doc, "issues", listValue(left))
	recordGrouped(raft.doc, ids, true)
	sh.git({ "add", raft.doc })
	sh.git({ "commit", "--quiet", "-m", `tracker: unfold {table.concat(ids, " ")} from {raftId}` })
	print(`unfolded {table.concat(ids, ", ")} from {raftId}`)
end

-- `recombine <keeper> <other> [<issue>...]`: moves the named members of the other backlog raft (all of them when none
-- is named) into the keeper. Both rafts are claimed with one fresh stamp (status lines only, published), so the
-- carried `status <keeper> prepared` sees the other raft as the same claim. The moves are written here and committed;
-- the other raft is retired only when it ends up empty: its folder moves to <root>/rafts/retired/ with `retired: <keeper>`
-- in this branch, so in the rafting PR.
function cmd.recombine(pos: { string }, opts: { [string]: { string } })
	local keeperId, otherId = pos[1], pos[2]
	if not (keeperId and otherId and store.isRaftId(keeperId) and store.isRaftId(otherId)) then
		fail("usage: recombine <keeper R-id> <other R-id> [<issue>...]")
	end
	local actor, via = lifecycle.who(opts)
	if keeperId == otherId then
		fail("recombine needs two different rafts")
	end
	raftingStart("recombine")
	local keeper, other = store.get(keeperId), store.get(otherId)
	for _, r in { keeper, other } do
		if r.kind ~= "raft" or r.state ~= "backlog" then
			fail(`{r.id} is in {r.dir}: recombine takes backlog rafts only`)
		end
		local st = statusLib.effective(frontOf(fs.readFile(r.doc)), r.state)
		if st ~= "prepared" and st ~= "new" then
			fail(
				`{r.id} is {st}: recombine takes a prepared or new raft, never one being prepared, active or done`
			)
		end
	end
	if keeper.root ~= other.root then
		fail(`rafts never cross projects: {keeperId} is in {keeper.root}, {otherId} in {other.root}`)
	end
	if store.typeOf(keeper) ~= store.typeOf(other) then
		fail(`{keeperId} is a {store.typeOf(keeper)} raft, {otherId} a {store.typeOf(other)} one`)
	end
	local inOther: { [string]: boolean } = {}
	local otherIds: { string } = {}
	for _, m in store.members(otherId) do
		inOther[m.id] = true
		table.insert(otherIds, m.id)
	end
	local moving: { string } = {}
	if #pos > 2 then
		for i = 3, #pos do
			if not inOther[pos[i]] then
				fail(`{pos[i]} is not a member of {otherId}`)
			end
			-- R0050 code review 001 F2: a repeated id would count twice toward emptying the other raft
			if table.find(moving, pos[i]) then
				fail(`{pos[i]} is named twice: name each member once`)
			end
			table.insert(moving, pos[i])
		end
	else
		moving = otherIds
	end
	local keeperMembers = store.members(keeperId)
	local all: { store.Item } = table.clone(keeperMembers)
	for _, id in moving do
		table.insert(all, store.get(id))
	end
	for _, m in all do
		lifecycle.check(m.dir)
		refuseUnraftable(m, keeper)
		if store.readFront(m.doc).solo == "true" and #all > 1 then
			fail(`{m.id} is solo: true (a recorded user decision): it is rafted alone`)
		end
	end
	-- retire only when no member of the other raft stays behind (decided by the members, never by counts: review 001 F2)
	local retire = true
	for _, id in otherIds do
		if not table.find(moving, id) then
			retire = false
			break
		end
	end
	local claim = freshStamp("preparing")
	refuseStale()
	local r = published(publish.commit(".", function(paths, read)
		local changes: { publish.Change } = {}
		for _, rid in { keeperId, otherId } do
			local rp = docPath(paths, rid)
			local rt = rp and read(rp)
			if not rp or not rt then
				return `{rid} is not on origin/main`
			end
			local st = statusLib.effective(frontOf(rt), stateOfPath(rp))
			if stateOfPath(rp) ~= "backlog" or (st ~= "prepared" and st ~= "new") then
				return `{rid} is {st} on origin/main: recombine takes a prepared or new backlog raft`
			end
			table.insert(changes, { path = rp, content = withFront(rt, "status", claim) })
		end
		for _, id in moving do
			local p = docPath(paths, id)
			local text = p and read(p)
			if not p or not text then
				return `{id} is not on origin/main`
			end
			if (frontOf(text).raft or "") ~= otherId then
				return `{id} belongs to {frontOf(text).raft or "no raft"} on origin/main, not {otherId}`
			end
		end
		return changes
	end, `tracker: recombine {otherId} into {keeperId} (claim)`))
	if not r.ok then
		fail(`recombine: {r.reason}`)
	end
	rememberClaim(keeperId, claim)
	rememberClaim(otherId, claim)
	mergeOrigin()
	keeper, other = store.get(keeperId), store.get(otherId)
	local list = store.idList(store.readFront(keeper.doc).issues)
	for _, id in moving do
		local item = store.get(id)
		local doc = item.doc
		store.setFront(doc, "raft", keeperId)
		sh.git({ "add", doc })
		lifecycle.append(item.dir, id, "rafted", actor, lifecycle.prov().raftDetail(keeperId, via))
		if not table.find(list, id) then
			table.insert(list, id)
		end
	end
	store.setFront(keeper.doc, "issues", listValue(list))
	recordGrouped(keeper.doc, moving)
	sh.git({ "add", keeper.doc })
	if retire then
		-- c0116 (review 001 F2): a retired raft keeps its folder (its design reviews, refutes and harvest.md, which
		-- lessons and metrics read) under <root>/rafts/retired/, with `retired: <keeper>`; store, the board and the plan
		-- never find it there; audit's scan and list show it, as retired; the bare status, which walks only publishable
		-- paths, never lists it (review 004 F2)
		local dest = retiredDir(other.root, otherId)
		local parent = string.match(dest, "^(.*)/[^/]+$") :: string
		if not fs.isDir(parent) then
			fs.writeDir(parent)
		end
		store.setFront(other.doc, "retired", keeperId)
		sh.git({ "add", other.doc })
		sh.git({ "mv", other.dir, dest })
	else
		local left: { string } = {}
		for _, id in store.idList(store.readFront(other.doc).issues) do
			if not table.find(moving, id) then
				table.insert(left, id)
			end
		end
		store.setFront(other.doc, "issues", listValue(left))
		recordGrouped(other.doc, moving, true)
		sh.git({ "add", other.doc })
	end
	sh.git({
		"commit",
		"--quiet",
		"-m",
		`tracker: recombine {otherId} into {keeperId} ({if #moving > 0
			then table.concat(moving, " ")
			else "no members"})`,
	})
	print(
		`recombined {otherId} into {keeperId}: {if #moving > 0
			then table.concat(moving, ", ")
			else "no members"}`
	)
	if retire then
		print(`retired {otherId}: its folder moves to {retiredDir(other.root, otherId)} in this branch`)
	else
		print(`{otherId} keeps {table.concat(store.idList(store.readFront(other.doc).issues), ", ")}`)
	end
end

-- `release <R-id> [--force]`: gives back a rafting claim (`new raft`, `fold`, `status <R> preparing`, `recombine`) in
-- one published commit. Every backlog item that carries the raft's `preparing-…` stamp on origin/main goes back:
-- `prepared` when its design there is ready, else `new`. The plain `status <R> prepared` stays carried by the PR. Only
-- the claim this checkout remembers is released, unless `--force` (for a claim the user says is abandoned).
function cmd.release(pos: { string }, opts: { [string]: { string } })
	local raftId = pos[1]
	if not raftId or not store.isRaftId(raftId) then
		fail("usage: release <R-id> [--force]")
	end
	refuseInMainCheckout("release")
	if not publishing() then
		fail("release needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	end
	refuseStale()
	local paths = originPaths()
	local rp = docPath(paths, raftId) or fail(`{raftId} is not on origin/main`)
	local value = frontOf(sh.git({ "show", `origin/main:{rp}` })).status or ""
	if not string.match(value, "^preparing%-") then
		fail(`{raftId} has no rafting claim on origin/main (status: {if value ~= "" then value else "none"})`)
	end
	local mine = rememberedClaim(raftId)
	if mine ~= value and not opts["--force"] then
		fail(
			`{raftId}'s claim {value} is not this checkout's: give back only your own claim (--force when the user says it is abandoned)`
		)
	end
	local carriers, err = claimsLib.carriers(".", value, nil, originRoots() or {})
	if not carriers then
		fail(`release: cannot list what carries {value}: {err}`)
	end
	-- what goes back: every carrier of the raft's stamp, and (review 002 F4) the issue claims this checkout remembers for
	-- the raft's members here (an issue added to it with `status <id> preparing`), each with the value it must still carry
	local wanted: { { path: string, value: string } } = {}
	for _, p in carriers :: { string } do
		table.insert(wanted, { path = p, value = value })
	end
	local raftItem = store.find(raftId)
	if raftItem then
		local names: { [string]: boolean } = {}
		for _, id in store.idList(store.readFront(raftItem.doc).issues) do
			names[id] = true
		end
		for _, m in store.members(raftId) do
			names[m.id] = true
		end
		for id in names do
			local mineIssue = rememberedClaim(id)
			local item = store.find(id)
			if mineIssue ~= "" and mineIssue ~= value and item then
				table.insert(wanted, { path = item.doc, value = mineIssue })
			end
		end
	end
	local done: { string } = {}
	refuseStale()
	local r = published(publish.commit(".", function(_, read)
		done = {}
		local changes: { publish.Change } = {}
		for _, w in wanted do
			local p = w.path
			local text = read(p)
			local id, rel = publish.itemPath(p)
			if not text or not id or rel ~= `{id}.md` or stateOfPath(p) ~= "backlog" then
				continue
			end
			local front = frontOf(text)
			if front.status ~= w.value then
				continue
			end
			local to = if front.design == "ready" then "prepared" else "new"
			table.insert(done, `{id} ({to})`)
			table.insert(changes, { path = p, content = withFront(text, "status", stamp(to)) })
		end
		if #changes == 0 then
			return `{raftId}: nothing on origin/main carries {value}`
		end
		return changes
	end, `tracker: release {raftId}`))
	if not r.ok then
		fail(`release: {r.reason}`)
	end
	for _, d in done do
		local id = string.match(d, "^(%S+)") :: string
		if fs.isFile(claimFile(id)) then
			fs.removeFile(claimFile(id))
		end
	end
	-- no merge: the branch is given up, and it may well conflict with origin/main (another rafting of its issues)
	print(`released {table.concat(done, ", ")}`)
	print(
		"this branch's own rafting commits are left as they are: reset it to origin/main or remove the worktree"
	)
end

-- Prints a fresh stamp for a state (diagnostics, and how specs prove that stamps differ between processes).
function cmd.stamp(pos: { string })
	local state = pos[1]
	if not state or not statusLib.parse(state) then
		fail("usage: stamp <new|preparing|prepared|active|done>")
	end
	print(stamp(state))
end

-- The reaper at the start of `sync` and of the gate (`reap --auto`, defined with the other commands below)
local function reapAuto()
	cmd.reap({}, { ["--auto"] = { "true" } })
end

-- `sync` brings origin/main into this checkout (a merge in a worktree, a fast-forward in the main
-- checkout). `sync --fetch` only updates origin/main: reviewers and stream agents use it, because
-- a merge would add a commit and change the diff they judge.
function cmd.sync(_: { string }, opts: { [string]: { string } })
	reapAuto()
	sh.git({ "fetch", "--quiet", "origin", "main" })
	if not opts["--fetch"] then
		if sh.git({ "rev-parse", "--show-toplevel" }) == mainRoot() then
			local before = sh.git({ "rev-parse", "HEAD" })
			sh.git({ "pull", "--quiet", "--ff-only" })
			sweepStale(mainRoot(), before, sh.git({ "rev-parse", "HEAD" }))
			buildBoard(mainRoot())
		else
			mergeOrigin()
		end
	end
	print(`synced to {sh.git({ "rev-parse", "--short", "origin/main" })}`)
end

-- What a capture may change, from `git diff --name-status --no-renames origin/main HEAD`: edits (M) to backlog
-- issue documents `<root>/issues/<ID>/<ID>.md`, under a root of `base`'s registry (c0114), that say `design: draft` on
-- both sides, with the status line unchanged, and an added or edited `spend.md` in that same issue's folder (the
-- capture row committed on the branch before land). A spend.md whose issue document this land does not change is refused.
-- Returns the first refusal (naming the path), or nil.
-- The frontmatter keys in order, or nil when one repeats: frontOf reads the last copy of a key, store.withFront
-- rewrites the first, so a document with two is refused rather than read two ways.
local function frontKeys(text: string): { string }?
	local block = string.match(text, "^%-%-%-\n(.-)\n%-%-%-") or ""
	local keys: { string } = {}
	for line in string.gmatch(block .. "\n", "([^\n]*)\n") do
		local k = string.match(line, "^([%w_]+):")
		if k then
			if table.find(keys, k) then
				return nil
			end
			table.insert(keys, k)
		end
	end
	return keys
end

-- what a capture may change in an issue's frontmatter: its title, its dependencies, its tributary (f0422) and what a defect fixes (f0453); everything else stays
local CAPTURE_KEYS: { [string]: boolean } =
	{ title = true, depends_on = true, tributary = true, fixes = true }

local function captureScope(diff: string, base: string): string?
	local reg, regErr = projects.at(base)
	if not reg then
		return `cannot read the project roots at {base}: {regErr}`
	end
	local roots = projects.roots(reg :: projects.Registry)
	local seen = false
	local captured: { [string]: boolean } = {}
	local spends: { { id: string, path: string } } = {}
	local ideaFiles: { { id: string, path: string } } = {}
	local ideaReworkCache: { [string]: boolean } = {}
	local function hasOpenIdeaRework(id: string, itemRoot: string): boolean
		local key = `{itemRoot}:{id}`
		if ideaReworkCache[key] == nil then
			local rw = f0399.backlogReworkAt(id, base, itemRoot)
			ideaReworkCache[key] = rw ~= nil and rw.open == true and rw.needsIdea == true
		end
		return ideaReworkCache[key]
	end
	for line in string.gmatch(diff, "[^\n]+") do
		seen = true
		local kind, path = string.match(line, "^(%a)\t(.+)$")
		if not kind or not path then
			return `cannot read the diff line "{line}"`
		end
		local root, rest = projects.rootOf(path, roots)
		local spendId = if root and rest then string.match(rest, "^issues/([^/]+)/spend%.md$") else nil
		local tsvId = if root and rest
			then string.match(rest, "^issues/([^/]+)/spend%.d/[%w._%-]+%.tsv$")
			else nil
		spendId = spendId or tsvId
		if spendId and store.isIssueId(spendId) and (kind == "A" or kind == "M") then
			local mode = sh.run("git", { "ls-tree", "HEAD", "--", path })
			if not mode.ok or string.sub(mode.stdout, 1, 7) ~= "100644 " then
				return `not a capture change: {path} must stay a plain file (mode 100644)`
			end
			table.insert(spends, { id = spendId, path = path })
			continue
		end
		-- f0465: an issue with an open idea rework on base may add/edit/delete idea-review-NNN.md / idea-refute-NNN.md
		local ideaId = if root and rest
			then string.match(rest, "^issues/([^/]+)/idea%-review%-%d%d%d%.md$") or string.match(
				rest,
				"^issues/([^/]+)/idea%-refute%-%d%d%d%.md$"
			)
			else nil
		if
			ideaId
			and root
			and store.isIssueId(ideaId)
			and (kind == "A" or kind == "M" or kind == "D")
			and hasOpenIdeaRework(ideaId, root)
		then
			if kind == "A" or kind == "M" then
				local mode = sh.run("git", { "ls-tree", "HEAD", "--", path })
				if not mode.ok or string.sub(mode.stdout, 1, 7) ~= "100644 " then
					return `not a capture change: {path} must stay a plain file (mode 100644)`
				end
			end
			table.insert(ideaFiles, { id = ideaId, path = path })
			continue
		end
		local a, b = nil, nil
		if root and rest then
			a, b = string.match(rest, "^issues/([^/]+)/([^/]+)%.md$")
		end
		if kind ~= "M" or not a or a ~= b or not store.isIssueId(a) then
			return `not a capture change: {kind} {path} (a capture changes only backlog issue documents; land that through a pull request)`
		end
		captured[a] = true
		local theirs = sh.run("git", { "show", `{base}:{path}` })
		local mine = sh.run("git", { "show", `HEAD:{path}` })
		if not theirs.ok or not mine.ok then
			return `cannot read {path} on both sides`
		end
		local mode = sh.run("git", { "ls-tree", "HEAD", "--", path })
		if not mode.ok or string.sub(mode.stdout, 1, 7) ~= "100644 " then
			return `not a capture change: {path} must stay a plain file (mode 100644)`
		end
		local wasKeys, nowKeys = frontKeys(theirs.stdout), frontKeys(mine.stdout)
		if not wasKeys or not nowKeys then
			return `not a capture change: {path} repeats a frontmatter key`
		end
		local was, now = frontOf(theirs.stdout), frontOf(mine.stdout)
		if now.id ~= a then
			return `not a capture change: {path} must keep id: {a}`
		end
		local allowIdeaMove = root ~= nil and hasOpenIdeaRework(a, root)
		for _, keys in { wasKeys, nowKeys } do
			for _, k in keys do
				if not CAPTURE_KEYS[k] and was[k] ~= now[k] then
					if k == "idea" and allowIdeaMove and now.idea == "challenged" then
						continue
					end
					return `not a capture change: {path} changes {k}: (a capture edits only the title, depends_on, tributary, fixes and the sections)`
				end
			end
		end
		if was.design ~= "draft" or now.design ~= "draft" then
			return `not a capture change: {path} is not design: draft on both sides (design moves only through prep)`
		end
		if was.status ~= now.status then
			return `not a capture change: {path} changes its status line (./zn status moves it)`
		end
		-- c0278: after every existing refusal, a closed issue's document is never published again, and a capture never
		-- adds a closed issue to a depends_on (one definition of closed: closing.closedDoc)
		if closing.closedDoc(theirs.stdout) then
			return `not a capture change: {path} is closed (won't do): its document is never published again`
		end
		local before = store.idList(was.depends_on)
		for _, dep in store.idList(now.depends_on) do
			if not table.find(before, dep) and store.isIssueId(dep) then
				for _, r in roots do
					local depDoc = `{r}/issues/{dep}/{dep}.md`
					local listed = sh.run("git", { "ls-tree", base, "--", depDoc })
					local shown = if listed.ok and sh.trim(listed.stdout) ~= ""
						then sh.run("git", { "show", `{base}:{depDoc}` })
						else nil
					local refusedDep = closing.addedDependency(path, dep, depDoc, listed, shown)
					if refusedDep then
						return refusedDep
					end
				end
			end
		end
	end
	for _, entry in spends do
		if not captured[entry.id] then
			return `not a capture change: {entry.path} (a capture's spend record belongs to an issue document this land changes)`
		end
	end
	for _, entry in ideaFiles do
		if not captured[entry.id] then
			return `not a capture change: {entry.path} (an idea rework's review/refute file must land alongside {entry.id}.md)`
		end
	end
	if not seen then
		return "nothing to land: this branch has no change against origin/main"
	end
	return nil
end

-- An issue the landed diff touches, that already has an approval, whose contract no longer matches.
-- An issue with no approval.md is left alone (a capture, or an item prepared before approval).
local function approvedDrift(base: string): string?
	local names = sh.git({ "diff", "--name-only", base, "HEAD" })
	local seen: { [string]: boolean } = {}
	for path in string.gmatch(names, "[^\n]+") do
		local id = string.match(path, "/issues/active/([fdc]%d%d%d%d)/")
			or string.match(path, "/issues/done/([fdc]%d%d%d%d)/")
			or string.match(path, "/issues/([fdc]%d%d%d%d)/")
			or string.match(path, "/tests/acceptance/([fdc]%d%d%d%d)/")
		if id then
			seen[id] = true
		end
	end
	local ids = {}
	for id in seen do
		table.insert(ids, id)
	end
	table.sort(ids)
	for _, id in ids do
		-- A deleted document leaves the directory (check.sh remains) and store.find throws. That is
		-- captureScope's refusal, which names the path; the approval check has nothing left to read.
		local ok, found = pcall(store.find, id)
		if not ok then
			local why = tostring(found)
			if string.find(why, "has no ", 1, true) then
				continue
			end
			return why
		end
		local item = found :: store.Item?
		if item and item.kind == "issue" then
			-- f0465: an issue with an open idea/design rework on base is intentionally editing its design/idea past an older approval.md
			local rw = f0399.backlogReworkAt(item.id, base, item.root)
			if rw and rw.open then
				continue
			end
			local problem = approval.refusal(".", item, false)
			if problem then
				return problem
			end
		end
	end
	return nil
end

-- c0072: lands a capture without a pull request. Merge origin/main, check the scope, run the static stages (not the
-- full gate: a capture is a draft backlog document), push one commit made on top of origin/main (never a force).
-- A lost push race merges the new main and retries the push, not the gate (up to 3 tries).
function cmd.land(_: { string }, opts: { [string]: { string } })
	local branch = sh.trim(sh.run("git", { "branch", "--show-current" }).stdout)
	if string.sub(branch, 1, 8) ~= "capture-" then
		fail("land is for capture worktrees (capture-<slug>)")
	end
	if sh.trim(sh.must("git", { "status", "--porcelain" })) ~= "" then
		fail("the tree is not clean: commit everything first")
	end
	if not publishing() then
		fail("land needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	end
	local root = sh.git({ "rev-parse", "--show-toplevel" })
	local raw = process.env.PICKMAN_LAND_GATE
	local override = if raw and string.match(raw, "%S") then raw else nil
	local gate = override or "z-nile/check.sh --static"
	local given = opts["-m"]
	local function take(base: string)
		local merged, why, aborted = require("./mergerecords").mergeRef(base)
		if not merged then
			fail(
				`merging origin/main failed{if aborted then " (merge aborted)" else " (nothing was aborted)"}: {why}\nthen run land again`
			)
		end
		refuseStale()
		local drift = approvedDrift(base)
		if drift then
			fail(drift)
		end
		local diff = sh.must("git", { "diff", "--name-status", "--no-renames", base, "HEAD" })
		local refusal = captureScope(diff, base)
		if refusal then
			fail(refusal)
		end
		-- f0465: landing a re-captured idea during open idea rework requires a `tracker: new <id> ...` subject
		-- checked BEFORE running the gate or pushing so a non-capture subject never pushes
		local plannedMsg = if given and given[1] and given[1] ~= "" then given[1] else nil
		local plannedSubject: string
		if plannedMsg then
			plannedSubject = string.match(plannedMsg, "^[^\n]*") or ""
		else
			local subjects = sh.git({ "log", "--reverse", "--no-merges", "--format=%s", `{base}..HEAD` })
			plannedSubject = string.match(subjects, "^[^\n]*") or "tracker: capture"
		end
		local regAt = projects.at(base)
		if regAt then
			local rootsAt = projects.roots(regAt)
			local checked: { [string]: boolean } = {}
			for line in string.gmatch(diff, "[^\n]+") do
				local _, path = string.match(line, "^(%a)\t(.+)$")
				if path then
					local itemRoot, rest = projects.rootOf(path, rootsAt)
					local id = if itemRoot and rest then string.match(rest, "^issues/([^/]+)/") else nil
					if id and itemRoot and store.isIssueId(id) and not checked[id] then
						checked[id] = true
						local rw = f0399.backlogReworkAt(id, base, itemRoot)
						if rw and rw.open and rw.needsIdea then
							local named = require("./trail").namedIds(plannedSubject)
							if not table.find(named, id) then
								fail(
									`{id}: has an open idea rework: land its re-capture with ./zn land -m "tracker: new {id} <title>" (got "{plannedSubject}")`
								)
							end
						end
					end
				end
			end
		end
	end
	sh.git({ "fetch", "--quiet", "origin", "main" })
	-- the merge, the scope and the first push all name this sha, so a push during the gate cannot become the
	-- parent of a tree it isn't in
	local base = sh.git({ "rev-parse", "--verify", "origin/main^{commit}" })
	take(base)
	print(`gate: {gate}{if override then " (gate overridden: PICKMAN_LAND_GATE)" else ""}`)
	if not sh.stream("bash", { "-c", gate }) then
		sh.exitIfNotStarted()
		fail("the gate failed: nothing was pushed")
	end
	-- The gate appended its row to the cache. Fold it into the landed tree without an extra commit on the branch.
	local names = sh.git({ "diff", "--name-only", base, "HEAD" })
	local homes: { [string]: string } = {}
	for path in string.gmatch(names, "[^\n]+") do
		local id = string.match(path, "/issues/([fdc]%d%d%d%d)/[fdc]%d%d%d%d%.md$")
		if id then
			local item = store.find(id)
			if item then
				homes[id] = item.dir
			end
		end
	end
	local landIds: { string } = {}
	for id in homes do
		table.insert(landIds, id)
	end
	table.sort(landIds)
	local autospend = require("./autospend")
	local extra: { [string]: { ledger.Row } } = {}
	local landIO = spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt)
	for _, id in landIds do
		autospend.row(landIO, id, "capture", "", { into = extra, skipMark = true })
	end
	local planned: costrow.Planned? = nil
	local foldedPaths: { string } = {}
	local function planSpend()
		planned = nil
		foldedPaths = {}
		local plannedOk, plannedOrErr = pcall(costrow.plan, root, homes, extra, false)
		if plannedOk then
			local ready = plannedOrErr :: costrow.Planned
			planned = ready
			local wroteOk, wrote = pcall(costrow.writeFiles, ready)
			if wroteOk and wrote then
				foldedPaths = wrote
			else
				planned = nil
			end
		end
	end
	local function restoreSpend()
		if planned then
			pcall(costrow.restore, planned)
			pcall(function()
				sh.git({ "reset", "--quiet" })
			end)
		end
	end
	planSpend()
	local function treeNow(): string
		if #foldedPaths == 0 then
			return sh.git({ "rev-parse", "HEAD^{tree}" })
		end
		local args = { "add", "--" }
		for _, path in foldedPaths do
			table.insert(args, path)
		end
		sh.git(args)
		return sh.git({ "write-tree" })
	end
	local message = if given and given[1] and given[1] ~= "" then given[1] else nil
	if not message then
		local subjects = sh.git({ "log", "--reverse", "--no-merges", "--format=%s", `{base}..HEAD` })
		local bodies = sh.git({ "log", "--reverse", "--no-merges", "--format=%b", `{base}..HEAD` })
		local subject = string.match(subjects, "^[^\n]*") or "tracker: capture"
		message = if bodies ~= "" then `{subject}\n\n{bodies}` else subject
	end
	local parent = base
	for _ = 1, 3 do
		local tree = treeNow()
		local sha = sh.git({ "commit-tree", tree, "-p", parent, "-m", message :: string })
		local pushed: sh.Result
		if process.env.ZN_PUBLISH_BROKER and process.env.ZN_PUBLISH_BROKER ~= "" then
			-- inside a dispatched step the agent's credential can't push to main: the dispatcher pushes it (c0117)
			local ok, said = brokerLib.request(
				process.env.ZN_PUBLISH_BROKER :: string,
				process.env.ZN_PUBLISH_TOKEN or "",
				sha,
				nil
			)
			pushed = { ok = ok, code = if ok then 0 else 1, stdout = "", stderr = said }
		else
			pushed = sh.run("git", { "push", "origin", `{sha}:refs/heads/main` })
		end
		if pushed.ok then
			if planned then
				pcall(costrow.writeBuffer, root, planned)
			end
			for _, id in landIds do
				autospend.mark(landIO, id)
			end
			sh.git({ "reset", "--hard", "--quiet", sha })
			sh.run("git", { "fetch", "--quiet", "origin", "main" })
			local suffix = if override then " (gate overridden)" else ""
			require("./liveemit").emit("merged", { ref = sha })
			print(
				`landed {sha} on main; remove this worktree: git -C {mainRoot()} worktree remove {root} && git -C {mainRoot()} branch -D {branch}{suffix}`
			)
			local kickErr: any = nil
			local kicked = xpcall(watchcmd.kick, function(e)
				kickErr = e
			end)
			if not kicked then
				stdio.ewrite(`watch-net: not started ({kickErr})\n`)
			end
			return
		end
		sh.run("git", { "fetch", "--quiet", "origin", "main" })
		local now = sh.git({ "rev-parse", "--verify", "origin/main^{commit}" })
		if now == parent then
			restoreSpend()
			fail(`the push failed (origin/main did not move): {pushed.stderr}{pushed.stdout}`)
		end
		-- origin/main moved: restore and unstage spend.d files before merging, then re-plan on the merged tree.
		restoreSpend()
		take(now)
		planSpend()
		parent = now
	end
	restoreSpend()
	fail("lost the race to main 3 times: run land again")
end

-- A repo-relative path as the caller can use it (c0120): relative to the directory ./zn was run from (hereDir, c0114's
-- ZN_CWD in ZN_TOP), so `$(./zn find <id>)/...` works from a project's home as from the root.
local function callerPath(rel: string): string
	-- started by a host's front door (ZN_ABSOLUTE_PATHS=1), the caller sits outside this checkout: an absolute path is right
	if process.env.ZN_ABSOLUTE_PATHS == "1" then
		return `{(string.gsub(process.cwd, "/+$", ""))}/{rel}`
	end
	local from = hereDir()
	if from == "" then
		return rel
	end
	local a = string.split(from, "/")
	local b = string.split(rel, "/")
	local i = 1
	while i <= #a and i <= #b and a[i] == b[i] do
		i += 1
	end
	local parts: { string } = {}
	for _ = i, #a do
		table.insert(parts, "..")
	end
	for j = i, #b do
		table.insert(parts, b[j])
	end
	return if #parts == 0 then "." else table.concat(parts, "/")
end

function cmd.find(pos: { string })
	print(callerPath(store.get(pos[1] or fail("usage: find <id>")).dir))
end

function cmd.members(pos: { string })
	for _, m in store.members(pos[1] or fail("usage: members <R-id>")) do
		print(callerPath(m.dir))
	end
end

-- The moves that freeze paths while they are in flight, and the branches each one's freeze ignores (one rule for every
-- move, in `ignoredBy`; c0115 G14, decided with the user 2026-10-24: "Yes, same rule"). A move's freeze is on while
-- `./zn busy` is given paths, all of them inside the move's own `paths` (c0115 design review 013 F5, decided with the
-- user 2026-10-25: "Scope to its paths"), and origin/main still holds its mark (a path the move takes away); then it
-- ignores, by exact name, its own roots, the branches listed as stacked on them and the branches the user approved;
-- any branch whose history holds the move commit (`pinned`); with `history`, any branch whose history holds a commit
-- of one of its roots on origin that origin/main doesn't (c0120's; useless once main takes a base as a squash, whose
-- commits never reach main: 013 F1); and an active raft that lists the item (013 F2, decided with the user 2026-10-25:
-- "Yes, ignore its own raft"). A name that only looks stacked counts for nothing.
type Freeze = {
	item: string,
	mark: string,
	roots: { [string]: string }, -- root branch -> why ("stacked on its prep")
	stacked: { [string]: boolean },
	approved: { [string]: boolean },
	paths: { string }, -- busy's paths must all lie inside these
	pinned: (() -> string?)?,
	history: boolean,
}

-- c0120's move, as the approving review pins it (`Move commit: <sha>` in the newest approved review-NNN.md in c0120's
-- folder at this checkout; AC18 reads the same line): a branch whose history holds it is built on c0120's
-- implementation, so stacked on c0120 (decided with the coordinator, 2026-10-24, after #99 merged c0120's prep into
-- main and the prep test could no longer tell a stacked branch apart). Nil when no approved review pins one.
local function c0120Move(): string?
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local best, pinned = -1, nil
	for _, dir in
		{
			".trackers/z-nile/issues/c0120",
			".trackers/z-nile/issues/active/c0120",
			".trackers/z-nile/issues/done/c0120",
			"z-nile/.tracker/issues/c0120",
			"z-nile/.tracker/issues/active/c0120",
			"z-nile/.tracker/issues/done/c0120",
		}
	do
		local path = `{top}/{dir}`
		if fs.isDir(path) then
			for _, name in fs.readDir(path) do
				local n = tonumber(string.match(name, "^review%-(%d+)%.md$"))
				if n and n > best then
					local text = fs.readFile(`{path}/{name}`)
					local sha = string.match(text, "\nMove commit: (%x+)")
					if string.find(text, "\nVerdict: approve", 1, true) and sha then
						best, pinned = n, sha
					end
				end
			end
		end
	end
	return pinned
end

-- c0115's move commit: among the commits of origin/impl-c0115 that origin/main doesn't have (the range AC13 reads),
-- the one whose subject (never a body line) starts "c0115: move the skills". Exactly one, or nil: none, two, or a
-- missing branch pins nothing (c0115 design review 014 F2).
local function c0115Move(): string?
	local r = sh.run("git", {
		"log",
		"--format=%H %s",
		"refs/remotes/origin/main..refs/remotes/origin/impl-c0115",
		"--",
	})
	if not r.ok then
		return nil
	end
	local found: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local sha, subject = string.match(line, "^(%x+) (.*)$")
		if
			sha
			and string.sub(subject :: string, 1, #"c0115: move the skills") == "c0115: move the skills"
		then
			table.insert(found, sha :: string)
		end
	end
	return if #found == 1 then found[1] else nil
end

local FREEZES: { Freeze } = {
	{
		-- decided with the user, 2026-10-23: "Re-prep R0044 after; exempt the stack" and "Named exemptions you approve";
		-- 2026-10-24: "Approve all three" (prep-c0121, proto-c0121, impl-c0120)
		item = "c0120",
		mark = "tracker/rafts/done/R0001/check.sh",
		roots = { ["prep-c0120"] = "stacked on its prep" },
		stacked = {
			["prep-c0115"] = true,
			["prep-c0116"] = true,
			["prep-c0117"] = true,
			["prep-c0118"] = true,
		},
		approved = {
			["proto-linux-jail"] = true,
			["proto-r0260"] = true,
			["prep-guard-follow-ups"] = true,
			["proto-c0117"] = true,
			["proto-c0118"] = true,
			["prep-c0121"] = true,
			["proto-c0121"] = true,
			["impl-c0120"] = true,
		},
		-- the old layout it moved and the new home (AC16: `./zn busy tracker src tests`; its spec asks about .trackers/pickman)
		paths = { "tracker", "src", "tests", "pickman", ".trackers/pickman" },
		pinned = c0120Move,
		history = true,
	},
	{
		-- c0115 (decided with the user, 2026-10-24, G14: "Yes, same rule"): the items stacked on c0115's
		-- prep or implementation (c0116, c0117, c0118, c0121) touch the skill paths by design; their prototypes are
		-- approved by name. Its mark is a file the move takes away, kept with the rename map (skillsLib.MOVE_MARK).
		item = "c0115",
		mark = skillsLib.MOVE_MARK,
		roots = { ["prep-c0115"] = "stacked on its prep", ["impl-c0115"] = "stacked on its implementation" },
		stacked = {
			["prep-c0116"] = true,
			["prep-c0117"] = true,
			["prep-c0118"] = true,
			["prep-c0121"] = true,
			["impl-c0116"] = true,
			["impl-c0117"] = true,
			["impl-c0118"] = true,
			["impl-c0121"] = true,
		},
		approved = {
			["proto-c0116"] = true,
			["proto-c0117"] = true,
			["proto-c0118"] = true,
			["proto-c0121"] = true,
		},
		paths = { ".claude/skills", "z-nile/skills", "pickman/skills" },
		pinned = c0115Move,
		history = false,
	},
}

-- Why the freeze `fr` ignores the branch `ref` (a full refname, as compact.busyRefNames gives it), or nil. Only
-- `refs/remotes/origin/` loses its `origin/`: a local branch named `origin/proto-c0117` is not proto-c0117 (c0120 code
-- review 011 F5).
local function ignoredBy(fr: Freeze, ref: string): string?
	local name = string.match(ref, "^refs/remotes/origin/(.+)$")
		or string.match(ref, "^refs/heads/(.+)$")
		or ref
	if fr.approved[name] then
		return "approved by name"
	end
	if fr.roots[name] then
		return fr.roots[name]
	end
	if fr.stacked[name] then
		return "stacked on its prep"
	end
	local pinned = if fr.pinned then fr.pinned() else nil
	if pinned and sh.run("git", { "merge-base", "--is-ancestor", pinned, ref }).ok then
		return "holds its move"
	end
	if not fr.history then
		return nil
	end
	local roots: { string } = {}
	for root in fr.roots do
		table.insert(roots, root)
	end
	table.sort(roots)
	for _, root in roots do
		local remote = `refs/remotes/origin/{root}`
		if sh.run("git", { "rev-parse", "--verify", "-q", remote }).ok then
			local base = sh.trim(sh.run("git", { "merge-base", ref, remote }).stdout)
			if
				base ~= ""
				and not sh.run("git", { "merge-base", "--is-ancestor", base, "refs/remotes/origin/main" }).ok
			then
				return fr.roots[root]
			end
		end
	end
	return nil
end

-- whether every path in `pos` is one of `inside` or under one, by whole segments ("./" and a trailing "/" ignored;
-- a path with a ".." segment is never inside: c0115 design review 014 F4)
local function allInside(pos: { string }, inside: { string }): boolean
	for _, p in pos do
		local n = string.gsub(string.gsub(p, "^%./", ""), "/+$", "")
		if n == ".." or string.find(`/{n}/`, "/../", 1, true) then
			return false
		end
		local ok = false
		for _, top in inside do
			if n == top or string.sub(n, 1, #top + 1) == `{top}/` then
				ok = true
				break
			end
		end
		if not ok then
			return false
		end
	end
	return true
end

-- The freezes that are on: `./zn busy` was given paths, all inside the move's own, and origin/main still holds the
-- move's mark. Without paths (compaction's set), or once a move lands, nothing is exempt for it, so busy agrees with
-- `./zn compact` and a later branch reusing one of these names blocks like any other (c0120 code review 011 F1).
local function freezesOn(pos: { string }): { Freeze }
	local on: { Freeze } = {}
	if #pos == 0 then
		return on
	end
	for _, fr in FREEZES do
		if
			allInside(pos, fr.paths)
			and sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{fr.mark}` }).ok
		then
			table.insert(on, fr)
		end
	end
	return on
end

-- the first freeze that ignores `ref`: its item and why, or nil
local function frozenOut(freezes: { Freeze }, ref: string): (string?, string?)
	for _, fr in freezes do
		local why = ignoredBy(fr, ref)
		if why then
			return fr.item, why
		end
	end
	return nil, nil
end

-- What holds `paths` (c0120): every raft active on origin/main (but the current branch's own), every branch that
-- changes them since it left origin/main (compaction's check, compact.busyRefNames) and every other worktree with
-- uncommitted changes under them. c0120's raft is readied only when `./zn busy tracker src tests` prints nothing.
-- While a move's freeze is on (freezesOn: c0120's, c0115's), a branch it ignores, a worktree on one, and an active raft
-- that lists the item, are named on stderr and not counted.
function cmd.busy(pos: { string })
	local current = sh.trim(sh.run("git", { "branch", "--show-current" }).stdout)
	local own = string.match(current, "^(R%d%d%d%d)%-")
	local paths = if #pos > 0 then pos else compactLib.guarded()
	local found = 0
	local ok, tree = originTree()
	if not ok then
		fail("busy: cannot read origin/main (git fetch origin main)")
	end
	local freezes = freezesOn(pos)
	local seen: { [string]: boolean } = {}
	for _, p in tree do
		local r = string.match(p, "/rafts/active/(R%d%d%d%d)/")
			or string.match(p, "^rafts/active/(R%d%d%d%d)/")
		if r and r ~= own and not seen[r] then
			seen[r] = true
			-- a move's own raft, readied for it, is no freeze on it: its document on origin/main lists the item
			-- (c0120's branch is impl2-c0120, not named by the raft)
			local doc = string.match(p, "^(.*/rafts/active/R%d%d%d%d)/")
				or string.match(p, "^(rafts/active/R%d%d%d%d)/")
			local text = sh.run("git", { "show", `refs/remotes/origin/main:{doc}/{r}.md` }).stdout
			local members =
				`,{(string.gsub(string.match(text, "\nissues:%s*%[([^%]]*)%]") or "", "%s", ""))},`
			local ownOf: string? = nil
			for _, fr in freezes do
				if string.find(members, `,{fr.item},`, 1, true) then
					ownOf = fr.item
					break
				end
			end
			if ownOf then
				stdio.ewrite(`ignored for {ownOf}'s freeze: raft {r} ({ownOf}'s own)\n`)
			else
				print(`raft {r} is active`)
				found += 1
			end
		end
	end
	for _, ref in compactLib.busyRefNames(current, paths) do
		local short = compactLib.shortRef(ref)
		local item, why = frozenOut(freezes, ref)
		if item then
			stdio.ewrite(`ignored for {item}'s freeze: {short} ({why})\n`)
		else
			print(`branch {short} changes {table.concat(paths, ", ")}`)
			found += 1
		end
	end
	local here = sh.trim(sh.run("pwd", { "-P" }).stdout)
	for _, wt in compactLib.dirtyWorktrees(here, paths) do
		-- a worktree on a branch the freeze ignores is ignored with it (the same function); a detached one is not
		local on = sh.trim(sh.run("git", { "-C", wt, "branch", "--show-current" }).stdout)
		local item, why = nil :: string?, nil :: string?
		if on ~= "" then
			item, why = frozenOut(freezes, `refs/heads/{on}`)
		end
		if item then
			stdio.ewrite(`ignored for {item}'s freeze: worktree {wt} on {on} ({why})\n`)
		else
			print(`worktree {wt} has uncommitted changes under {table.concat(paths, ", ")}`)
			found += 1
		end
	end
	if found > 0 then
		process.exit(1)
	end
end

-- Prints every item it can read, both copies of a duplicated id included, then fails on the problems that stop
-- store.find (c0880): the other commands refuse such a tree, so `list` says where the trouble is.
-- The project `list` shows (c0114): --project's, else the one whose folder holds the directory ./zn was run from;
-- nil (every project) at the checkout's root or in a folder no project holds. Decided with the user (2026-10-21):
-- "list shows all projects": only the commands that create an item, and so must choose its project, refuse there; reading needs none.
local function listedRoot(opts: { [string]: { string } }): string?
	if opts["--project"] then
		return projectRoot(opts, "list")
	end
	local here = hereDir()
	if here == "" then
		return nil
	end
	local p = projects.inDir(projects.load(), here)
	return if p then p.root else nil
end

-- f0422: the tributary names `list` knows for the roots it shows: each root's defined ones in order, then the two
-- implicit ones. A tributaries.toml that does not read fails, naming the file.
local function listTributaries(only: string?): { string }
	local roots: { string } = if only then { only } else projects.roots(projects.load())
	local names: { string } = {}
	for _, root in roots do
		local path = tributaries.pathOf(root)
		if fs.isFile(path) then
			local list, problem = tributaries.parse(fs.readFile(path))
			if not list then
				fail(`list: {path}: {problem}`)
			end
			for _, tr in list :: { tributaries.Tributary } do
				if not table.find(names, tr.name) then
					table.insert(names, tr.name)
				end
			end
		end
	end
	table.insert(names, tributaries.UNSORTED)
	table.insert(names, tributaries.EARLIER)
	return names
end

function cmd.list(pos: { string }, opts: { [string]: { string } })
	local only = listedRoot(opts)
	local found = audit.scan(".")
	-- the words: at most one state and at most one tributary, in either order
	local stateWord: string? = nil
	local tributary: string? = nil
	if #pos > 0 then
		local known = listTributaries(only)
		for _, word in pos do
			if
				table.find({ "backlog", "active", "done", "closed", "retired" }, word)
				and stateWord == nil
			then
				stateWord = word
			elseif table.find(known, word) and tributary == nil then
				tributary = word
			else
				fail(
					`list: {word} is not a state or a tributary here, or repeats one; states: backlog, active, done, closed, retired; tributaries: {table.concat(
						known,
						", "
					)}`
				)
			end
		end
	end
	local raftIds: { [string]: boolean } = {}
	for _, f in found do
		if f.kind == "raft" and not string.find(f.path .. "/", "/rafts/retired/", 1, true) then
			raftIds[f.id] = true
		end
	end
	if only then
		local kept = {}
		for _, f in found do
			if string.sub(f.path, 1, #only + 1) == only .. "/" then
				table.insert(kept, f)
			end
		end
		found = kept
	end
	table.sort(found, function(a, b)
		return if a.id == b.id then a.path < b.path else a.id < b.id
	end)
	-- f0437: a raft belongs to its own tributary and to every one its members name (tributaries.themesOf, the one rule the board,
	-- the home view, the Approvals filter and `./zn work <tributary>` share), so the members' own lines are read first
	local lineOf: { [string]: string } = {}
	for _, f in found do
		if f.kind == "issue" and fs.isFile(`{f.path}/{f.id}.md`) then
			lineOf[f.id] = store.readFront(`{f.path}/{f.id}.md`).tributary or ""
		end
	end
	for _, kind in { "raft", "issue" } do
		for _, f in found do
			local doc = `{f.path}/{f.id}.md`
			if f.kind == kind and idsLib.spaceOf(f.id) == kind and fs.isFile(doc) then
				-- review 003 F3: a retired raft is shown as retired, never as a live backlog raft no command takes
				local state = if string.find(f.path .. "/", "/rafts/retired/", 1, true)
					then "retired"
					else stateOfPath(f.path .. "/")
				-- c0278: a closed issue is shown as closed, and only when asked for (list closed)
				local fm = store.readFront(doc)
				if kind == "issue" and state == "backlog" and closing.isClosed(fm) then
					state = "closed"
				end
				local show = if stateWord then stateWord == state else state ~= "closed"
				if show and tributary then
					-- a unit is a raft, or an issue in no raft; its tributary is its own line, else unsorted or earlier-work
					local unit = if kind == "raft"
						then state ~= "retired"
						else state ~= "closed" and raftIds[fm.raft or ""] == nil
					local own = tributaries.nameOf(fm.tributary, state == "done")
					local names = { own }
					if kind == "raft" then
						local lines: { string } = {}
						for member in string.gmatch(fm.issues or "", "[%w%-_]+") do
							table.insert(lines, lineOf[member] or "")
						end
						names = tributaries.themesOf(own, lines) -- f0437 override: own plus members' (f0422 pinned own only)
					end
					show = unit and table.find(names, tributary) ~= nil
				end
				if show then
					local ftype = if kind == "issue"
						then store.TYPES[string.sub(f.id, 1, 1)]
						else (fm.type or "?")
					print(
						string.format(
							"%-6s %-8s %-8s %-7s %s",
							f.id,
							state,
							ftype,
							fm.raft or "",
							fm.title or fm.slug or ""
						)
							.. (
								if state == "closed" then `  (won't do: {closing.reasonOf(fm) or ""})` else ""
							)
					)
				end
			end
		end
	end
	local broken = 0
	for _, p in audit.run(".") do
		if audit.ITEM_CODES[p.code] then
			if process.env.ZN_ABSOLUTE_PATHS == "1" then -- started by a host's front door: the caller is outside this checkout
				p.path = callerPath(p.path)
			end
			stdio.ewrite(audit.format(p) .. "\n")
			broken += 1
		end
	end
	if broken > 0 then
		process.exit(1)
	end
	-- f0420 and c0420 share a number (issues have one number space): harmless, but worth a warning
	local byNumber: { [string]: { string } } = {}
	for _, issue in store.all("issue") do
		local n = string.sub(issue.id, 2)
		byNumber[n] = byNumber[n] or {}
		table.insert(byNumber[n], issue.id)
	end
	local shared: { string } = {}
	for n, ids in byNumber do
		if #ids > 1 then
			table.insert(shared, n)
		end
	end
	table.sort(shared)
	for _, n in shared do
		stdio.ewrite(`warning: number {n} is used by {table.concat(byNumber[n], ", ")}\n`)
	end
end

-- Who runs the gate on this machine and who waits (d0426). Read-only; the reader is z-nile/lib/gatequeue.pl.
cmd["gate-queue"] = function()
	local ok = sh.stream("perl", { "z-nile/lib/gatequeue.pl", "--list" })
	if not ok then
		process.exit(1)
	end
end

-- Every problem in the tracker tree (c0880); fails when any is an error. Read-only.
function cmd.audit()
	local problems = audit.run(".")
	for _, p in audit.tributaries(".") do
		table.insert(problems, p)
	end
	for _, p in problems do
		if process.env.ZN_ABSOLUTE_PATHS == "1" then -- started by a host's front door: the caller is outside this checkout
			p.path = callerPath(p.path)
		end
		print(audit.format(p))
	end
	local errors = audit.errors(problems)
	print(`audit: {errors} errors, {#problems - errors} warnings`)
	if errors > 0 then
		process.exit(1)
	end
end

-- List mode (AC_LIST) would make check.sh verify nothing and still print a clean summary.
local function refuseListMode()
	local v = process.env.AC_LIST
	if v ~= nil and v ~= "" then
		fail("AC_LIST is set: checks would only be listed, not run; unset it")
	end
end

-- Runs check.sh for an item. A raft's check.sh is responsible for running its members' checks.
local function runCheck(item: store.Item): boolean
	refuseListMode()
	local lintProblems = require("./checkpaths").lintItem(
		".",
		item,
		if item.kind == "raft" then store.members(item.id) else nil
	)
	if #lintProblems > 0 then
		for _, p in lintProblems do
			stdio.ewrite(`check.sh lint: {p}\n`)
		end
		return false
	end
	print(`\n=== {item.id} check.sh`)
	return sh.stream("bash", { `{item.dir}/check.sh` })
end

function cmd.check(pos: { string })
	if not runCheck(store.get(pos[1] or fail("usage: check <id>"))) then
		sh.exitIfNotStarted()
		process.exit(1)
	end
end

-- Ids of `kind` on origin/main (any state) as it is: the local tree may be behind. Unlike originIds (used by `new`),
-- it never fetches and refuses when origin/main can't be read: renumber must not guess.
local function originMainIds(kind: string): { string }
	local ok, paths = originTree()
	if not ok then
		fail("cannot read origin/main (run `git fetch origin main`), or pass <new> explicitly")
	end
	return idsOf(paths, kind)
end

-- Rewrites `old` to `new` as a whole id in every .md and .sh file under `dir`.
local function rewriteUnder(dir: string, old: string, new: string)
	for _, name in fs.readDir(dir) do
		local p = `{dir}/{name}`
		if fs.isDir(p) then
			rewriteUnder(p, old, new)
		elseif string.match(name, "%.md$") or string.match(name, "%.sh$") then
			local text = fs.readFile(p)
			local replaced, n = string.gsub(text, `%f[%w]{old}%f[^%w]`, new)
			if n > 0 then
				fs.writeFile(p, replaced)
			end
		end
	end
end

-- `renumber <old> [<new>]`, or `renumber <item directory> [<new>]` for one copy of a duplicated id: only that folder
-- moves, and ids are rewritten only inside it, because every other reference means the other copy (c0880).
function cmd.renumber(pos: { string })
	refuseInMainCheckout("renumber")
	local arg, new = pos[1], pos[2]
	if not arg then
		fail("usage: renumber <old> [<new>] (same type prefix)")
	end
	local item: store.Item
	local byDir = string.find(arg, "/", 1, true) ~= nil
	if byDir then
		local path = string.gsub(arg, "/+$", "")
		local root, under = projects.rootOf(path, store.roots())
		local kindDir, state, id = nil, nil, nil
		if root and under then
			kindDir, state, id = string.match(under, "^(%a+)/(%a+)/([^/]+)$")
			if not kindDir then
				kindDir, id = string.match(under, "^(%a+)/([^/]+)$")
				state = nil
			end
		end
		local space = id and idsLib.spaceOf(id)
		local want = if kindDir == "issues" then "issue" elseif kindDir == "rafts" then "raft" else nil
		local okState = state == nil or state == "active" or state == "done"
		if not (id and space and space == want and okState and fs.isFile(`{path}/{id}.md`)) then
			fail(`renumber: {arg} is not an item directory (<root>/<issues|rafts>/[active/|done/]<id>)`)
		end
		if state == "done" then
			local others: { string } = {}
			for _, f in audit.scan(".") do
				if f.id == id and f.path ~= path then
					table.insert(others, f.path)
				end
			end
			fail(
				`renumber: {path} is done (its specs are promoted under its id); renumber the copy that is not in done/: {table.concat(
					others,
					", "
				)}`
			)
		end
		local st: store.State = if state then state :: string else "backlog"
		item = {
			id = id :: string,
			kind = space :: string,
			state = st,
			dir = path,
			doc = `{path}/{id}.md`,
			slug = "",
			root = root :: string,
		}
	else
		local ok, got = pcall(store.get, arg)
		if not ok then
			local why = tostring(got)
			if string.find(why, "duplicate id", 1, true) then
				fail(
					`{why}\nrenumber one copy by its directory: ./zn renumber <directory> (not the one in done/)`
				)
			end
			fail(why)
		end
		item = got
	end
	local old = item.id
	if new and string.sub(old, 1, 1) ~= string.sub(new, 1, 1) then
		fail("usage: renumber <old> [<new>] (same type prefix)")
	end
	if new and store.find(new) then
		fail(`{new} already exists`)
	end
	if not new then
		refuseStale()
		local kind = item.kind
		local n: number? = nil
		if publishing() then
			n = reserveOnOrigin(kind, localIds(kind))
		elseif localCounters() then
			local used = localIds(kind)
			for _, id in originMainIds(kind) do
				table.insert(used, id)
			end
			n = idsLib.nextFree(asSpace(kind), localCounters() :: idsLib.Counters, used)
		end
		if not n then
			n = store.nextAbove(kind, originMainIds(kind))
		end
		if (n :: number) > 9999 then
			fail("no number above 9999 is free")
		end
		new = store.formatId(string.sub(old, 1, 1), n :: number)
	end
	local dest = store.dirFor(item.kind, item.state, new :: string, item.root)
	if fs.isDir(dest) then
		fail(`{new} already exists`)
	end
	-- c0116 (review 003 F4): a grouped raft keeps its record of every member the rename touches
	keepRecords(".", { [old] = new :: string }, function()
		local tracked = sh.run("git", { "ls-files", "--error-unmatch", item.doc }).ok
		if tracked then
			sh.git({ "mv", item.dir, dest })
			sh.git({ "mv", `{dest}/{old}.md`, `{dest}/{new}.md` })
		else
			fs.move(item.dir, dest)
			fs.move(`{dest}/{old}.md`, `{dest}/{new}.md`)
		end
		if not byDir then
			-- c0136: the stream reviews of this issue, in whichever raft folder holds them, take the new id too
			local folders: { string } = {}
			for _, found in audit.scan(".") do
				table.insert(folders, found.path)
			end
			compactLib.moveStreams(".", folders, { [old] = new :: string })
		end
		if byDir then
			rewriteUnder(dest, old, new :: string)
		else
			-- every reference, in every project's documents: ids are unique across the roots
			for _, r in store.roots() do
				if fs.isDir(r) then
					rewriteUnder(r, old, new :: string)
				end
			end
		end
	end)
	print(`{old} -> {new}`)
end

local function refuseDirty(what: string)
	if sh.git({ "status", "--porcelain" }) ~= "" then
		fail(`{what}: the working tree is not clean`)
	end
end

local function auditErrors(skip: (string) -> boolean): { string }
	local out: { string } = {}
	for _, p in audit.run(".") do
		if p.level == "error" and not skip(p.code) then
			table.insert(out, audit.format(p))
		end
	end
	return out
end

local function noSkip(_: string): boolean
	return false
end

-- `compact [--force]`: renumbers every item from 0001 (c0870), as one local commit in a worktree cut from origin/main.
function cmd.compact(_: { string }, opts: { [string]: { string } })
	refuseInMainCheckout("compact")
	refuseDirty("compact")
	sh.git({ "fetch", "-q", "--prune", "origin" })
	local base = sh.git({ "rev-parse", "origin/main" })
	if sh.git({ "rev-parse", "HEAD" }) ~= base then
		fail(
			"compact runs on a branch cut from origin/main with no commits of its own: HEAD is not origin/main"
		)
	end
	local busy = compactLib.busyRefs(sh.git({ "branch", "--show-current" }))
	if #busy > 0 and not opts["--force"] then
		fail(
			`compact: these branches change a project root (.trackers/<project>/, ...) or tests/acceptance/: {table.concat(
				busy,
				", "
			)}\n` .. "land or delete them first, or pass --force and run ./zn remap on each"
		)
	end
	local before = auditErrors(noSkip)
	if #before > 0 then
		fail("compact: the tracker tree has problems; fix them first:\n" .. table.concat(before, "\n"))
	end
	local found = audit.scan(".")
	local all: { string } = {}
	local counts = { issue = 0, raft = 0 }
	for _, f in found do
		table.insert(all, f.id)
		local space: string = idsLib.spaceOf(f.id) or "issue"
		counts[space] += 1
	end
	local map = idsLib.plan(all)
	keepRecords(".", map, function()
		compactLib.apply(map, found)
	end)
	fs.writeFile(idsLib.FILE, idsLib.format({ issue = counts.issue + 1, raft = counts.raft + 1 }, phrase()))
	-- a compaction before origin moved the counter moves it too: any parseable legacy counter becomes the tombstone (c0114, c0489)
	for _, legacy in idsLib.LEGACY_COUNTERS do
		if fs.isFile(legacy) and idsLib.parse(fs.readFile(legacy)) then
			fs.writeFile(legacy, idsLib.TOMBSTONE)
		end
	end
	fs.writeFile(idsLib.MAP_FILE, idsLib.formatMap(map, `./zn compact, {today()}, from origin/main {base}`))
	local after = auditErrors(noSkip)
	if #after > 0 then
		fail(
			"compact: the result fails the audit (discard it with git reset --hard HEAD):\n"
				.. table.concat(after, "\n")
		)
	end
	sh.git({ "add", "-A" })
	sh.git({ "commit", "--quiet", "-m", "tracker: compact ids" })
	print(`compacted {counts.issue} issues and {counts.raft} rafts; the map is in {idsLib.MAP_FILE}`)
	if #busy > 0 then
		print(`in flight: {table.concat(busy, ", ")}: on each, run ./zn remap before merging origin/main`)
	end
end

-- `remap`: a branch that was in flight during a compaction takes the new ids (c0870): origin/main's map, plus numbers
-- from origin's counter for the branch's own items, then one commit. Merge origin/main afterwards.
function cmd.remap()
	refuseInMainCheckout("remap")
	refuseDirty("remap")
	sh.git({ "fetch", "-q", "origin", "main" })
	local shown = sh.run("git", { "show", `origin/main:{idsLib.MAP_FILE}` })
	if not shown.ok then
		fail(`remap: origin/main has no {idsLib.MAP_FILE}: nothing was compacted`)
	end
	if fs.isFile(idsLib.MAP_FILE) and fs.readFile(idsLib.MAP_FILE) == shown.stdout then
		fail("remap: this branch already has origin/main's compaction")
	end
	-- a remap whose merge conflicted kept its commit but has no local map yet: its ids are already the new ones, and a
	-- second remap would renumber them again (R0270 review 001 F6)
	local since = sh.git({ "log", "--format=%s", `{sh.git({ "merge-base", "HEAD", "origin/main" })}..HEAD` })
	for subject in string.gmatch(since, "[^\n]+") do
		if subject == "tracker: remap ids" then
			fail(
				"remap: this branch already ran remap; finish it with git merge origin/main and resolve by hand"
			)
		end
	end
	local map = idsLib.parseMap(shown.stdout)
	if not map then
		fail(`remap: origin/main's {idsLib.MAP_FILE} does not parse`)
	end
	local m = map :: { [string]: string }
	local found = audit.scan(".")
	local unmapped: { string } = {}
	for _, f in found do
		if not m[f.id] and not table.find(unmapped, f.id) then
			table.insert(unmapped, f.id)
		end
	end
	-- The branch's own items, in plan order (number, then prefix), take consecutive numbers from origin's counter,
	-- which one publish raises past the last of them. Only origin's ids count: the branch's are in the old scheme.
	local order = idsLib.plan(unmapped)
	table.sort(unmapped, function(a, b)
		return order[a] < order[b]
	end)
	local function number(c: idsLib.Counters, used: { string }): idsLib.Counters
		local raised: idsLib.Counters = { issue = c.issue, raft = c.raft }
		for _, space in { "issue", "raft" } do
			local n = idsLib.nextFree(asSpace(space), c, used)
			for _, id in unmapped do
				if idsLib.spaceOf(id) == space then
					m[id] = store.formatId(string.sub(id, 1, 1), n)
					n += 1
				end
			end
			if space == "raft" then
				raised.raft = n
			else
				raised.issue = n
			end
		end
		return raised
	end
	if #unmapped > 0 then
		if publishing() then
			local r = published(publish.commit(".", function(paths, read, _roots, counter)
				local c = idsLib.parse(read(counter) or "")
				if not c then
					return `origin/main has no usable {counter}`
				end
				local used = idsOf(paths, "issue")
				for _, id in idsOf(paths, "raft") do
					table.insert(used, id)
				end
				return { { path = counter, content = idsLib.format(number(c, used), phrase()) } }
			end, "tracker: reserve numbers for a remap"))
			if not r.ok then
				fail(`remap: could not reserve numbers on origin/main: {r.reason}`)
			end
		else
			local _, paths = originTree()
			local live = sh.run("git", { "show", `origin/main:{idsLib.FILE}` })
			local c = if live.ok then idsLib.parse(live.stdout) else nil
			if not c then
				for _, legacy in idsLib.LEGACY_COUNTERS do
					local prev = sh.run("git", { "show", `origin/main:{legacy}` })
					if prev.ok then
						c = idsLib.parse(prev.stdout)
						if c then
							break
						end
					end
				end
			end
			if not c then
				fail(`remap: origin/main has no usable {idsLib.FILE}`)
			end
			local used = idsOf(paths, "issue")
			for _, id in idsOf(paths, "raft") do
				table.insert(used, id)
			end
			number(c :: idsLib.Counters, used)
		end
	end
	keepRecords(".", m, function()
		compactLib.apply(m, found)
	end)
	local problems = audit.run(".")
	if audit.errors(problems) > 0 then
		for _, p in problems do
			stdio.ewrite(audit.format(p) .. "\n")
		end
		sh.git({ "reset", "--quiet", "--hard", "HEAD" })
		fail("remap: the remapped tree fails the audit (above); nothing was committed")
	end
	sh.git({ "add", "-A" })
	sh.git({ "commit", "--quiet", "-m", "tracker: remap ids" })
	-- Then merge origin/main against the merge base with the same map applied: every path then matches on all three
	-- sides, so git never has to guess a rename (similar documents, such as stubs, get paired wrongly).
	local mb = sh.git({ "merge-base", "HEAD", "origin/main" })
	-- in a fresh temporary folder, never at a fixed name under .cache: a spec may have swapped a link in there, and git
	-- would build (and remove) the worktree through it (R0026 review 001 F2)
	local tmpBase = string.gsub(process.env.TMPDIR or "", "/+$", "")
	local scratch = `{sh.must(
		"mktemp",
		{ "-d", `{if tmpBase == "" then "/tmp" else tmpBase}/tracker-remap-base.XXXXXX` }
	)}/base`
	-- any failure here leaves the scratch worktree removed and says what to do (R0270 review 001 F5)
	local built, baseTree = pcall(function(): string
		sh.git({ "worktree", "add", "-q", "--detach", scratch, mb })
		keepRecords(scratch, m, function()
			compactLib.apply(m, audit.scan(scratch), scratch)
		end)
		-- the scratch worktree's tracked state as a commit object, with no ref moved: empty when nothing changed
		local addBase = process.exec("git", { "add", "-A" }, { cwd = scratch })
		local saved = process.exec("git", { "stash", "create" }, { cwd = scratch })
		if not addBase.ok or not saved.ok then
			error(addBase.stderr .. saved.stderr, 0)
		end
		local commit = sh.trim(saved.stdout)
		local tree = process.exec(
			"git",
			{ "rev-parse", (if commit == "" then mb else commit) .. "^{tree}" },
			{ cwd = scratch }
		)
		if not tree.ok then
			error(tree.stderr, 0)
		end
		return sh.trim(tree.stdout)
	end)
	sh.run("git", { "worktree", "remove", "--force", scratch })
	sh.run("git", { "worktree", "prune" })
	pcall(fs.removeDir, (string.gsub(scratch, "/base$", "")))
	if not built then
		fail(
			`remap committed, but the remapped merge base could not be built ({baseTree}): git merge origin/main and resolve by hand`
		)
	end
	local mt = sh.run("git", { "merge-tree", `--merge-base={baseTree}`, "HEAD", "origin/main" }) -- writes a tree (two commits)
	local mtTree = string.match(mt.stdout, "^(%x+)")
	-- c0263: item records are settled by id whether or not git reported a conflict (it can pair a record with another
	-- item's and exit 0); any other conflict, or a record that cannot be settled, stops as it always did
	local settled = if mtTree
		then require("./mergerecords").settleRemapRecords(mt.stdout, mtTree, baseTree)
		else nil
	if not settled then
		fail(
			`remap committed, but merging origin/main conflicts: git merge origin/main and resolve (a provenance.md both sides appended: keep the common rows, then origin/main's new rows, then yours)\n{mt.stdout}`
		)
	end
	local tree: string = settled :: string
	local merge = sh.git({
		"commit-tree",
		tree,
		"-p",
		"HEAD",
		"-p",
		"origin/main",
		"-m",
		"Merge origin/main after remap",
	})
	sh.git({ "merge", "--quiet", "--ff-only", merge })
	local lines: { string } = {}
	for _, f in found do
		if m[f.id] ~= f.id then
			table.insert(lines, `{f.id} -> {m[f.id]}`)
		end
	end
	table.sort(lines)
	print(table.concat(lines, "\n"))
end

-- Converts documents that still carry their slug in the filename (legacy layout) to `<ID>.md` with
-- `slug:` in the frontmatter. It scans directories itself and never goes through `store.find`,
-- which rejects the legacy layout, so it runs against either version of the store.
function cmd.migrate()
	refuseInMainCheckout("migrate")
	local ambiguous = false
	-- every project root's three folders of each kind (c0114)
	local folders: { { root: string, kind: string, state: string } } = {}
	for _, r in store.roots() do
		for _, k in { "issues", "rafts" } do
			for _, st in { "", "active/", "done/" } do
				table.insert(folders, { root = r, kind = k, state = st })
			end
		end
	end
	for _, folder in folders do
		local kind, state = folder.kind, folder.state
		do
			local base = `{folder.root}/{kind}/{state}`
			if fs.isDir(base) then
				local names = fs.readDir(base)
				table.sort(names)
				for _, id in names do
					local isId = if kind == "rafts" then store.isRaftId(id) else store.isIssueId(id)
					local dir = base .. id
					if isId and fs.isDir(dir) then
						local files: { string } = {}
						local hasNew = false
						for _, name in fs.readDir(dir) do
							if name == `{id}.md` then
								hasNew = true
							elseif string.match(name, `^{id}%-.+%.md$`) then
								table.insert(files, name)
							end
						end
						if #files > 0 and (hasNew or #files > 1) then
							stdio.ewrite(`{dir}: ambiguous documents: {table.concat(files, ", ")}\n`)
							ambiguous = true
						elseif #files == 1 then
							local old, new = `{dir}/{files[1]}`, `{dir}/{id}.md`
							local slug = string.match(files[1], `^{id}%-(.+)%.md$`) :: string
							if not string.match(fs.readFile(old), "^%-%-%-\n") then
								-- nothing to add the slug to: report it and leave the document alone
								stdio.ewrite(`{old}: no frontmatter; add one (id, title, slug) by hand\n`)
								ambiguous = true
								continue
							end
							if sh.run("git", { "ls-files", "--error-unmatch", old }).ok then
								sh.git({ "mv", old, new })
							else
								fs.move(old, new)
							end
							local current = store.readFront(new).slug
							if not current or current == "" then
								store.setFront(new, "slug", slug)
							end
							print(`{old} -> {new}`)
						end
					end
				end
			end
		end
	end
	if ambiguous then
		process.exit(1)
	end
end

-- Pushes the layer and opens its draft PR (when the origin is on GitHub): the end of every start.
local function pushAndOpenPr(
	raft: store.Item,
	members: { store.Item },
	branch: string,
	ftitle: string,
	reuse: boolean?,
	base: string?,
	prTitle: string?
)
	if hasOrigin() then
		sh.git({ "push", "--quiet", "-u", "origin", branch })
		layergit.notePushed(branch, sh.trim(sh.git({ "rev-parse", `refs/heads/{branch}` })))
		if not onGitHub() then
			print("origin is not GitHub: skipped draft PR")
			return
		end
		local body = `Raft **{raft.id}**: {ftitle}\n\nIssues: `
		local ids = {}
		for _, m in members do
			table.insert(ids, m.id)
		end
		body ..= table.concat(ids, ", ")
		body ..= `\n\nDocuments: \`{raft.dir}/\`. Draft until all code is written, every check.sh passes, and the adversarial review is resolved.\n`
		-- a readied raft that was stopped and readied again keeps its branch and open PR: reuse it (review 001 F3)
		local open = if not reuse
			then { ok = false, stdout = "" }
			else sh.run(
				"gh",
				{ "pr", "list", "--head", branch, "--state", "open", "--json", "url", "-q", ".[0].url" }
			)
		local existing = if open.ok then sh.trim(open.stdout) else ""
		if existing ~= "" and existing ~= "null" then
			print(`draft PR (already open): {existing}`)
			return
		end
		local heading = prTitle or `{raft.id}: {ftitle}`
		local create = {
			"pr",
			"create",
			"--draft",
			"--base",
			base or "main",
			"--head",
			branch,
			"--title",
			heading,
			"--body",
			body,
		}
		local url = sh.must("gh", create)
		print(`draft PR: {url}`)
	else
		print("no origin remote: skipped push and draft PR")
	end
end

function cmd.start(pos: { string })
	local raft = store.get(pos[1] or fail("usage: start <R-id>"))
	if raft.kind ~= "raft" then
		fail("only rafts are started; make a `--single` raft with `new raft ... --single` (z-design)")
	end
	if raft.state == "active" then
		-- a readied raft: ready claimed it and moved it to active/ on origin/main, so start only branches
		if sh.git({ "status", "--porcelain" }) ~= "" then
			fail("working tree is not clean")
		end
		if hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
			local _, originFiles = originTree()
			local theirs = docPath(originFiles, raft.id)
			local shown = if theirs then sh.run("git", { "show", `origin/main:{theirs}` }) else nil
			local readied = shown ~= nil
				and shown.ok
				and stateOfPath(theirs :: string) == "active"
				and statusLib.effective(frontOf(shown.stdout), "active") == "active"
			if not readied then
				fail(`{raft.id} is not readied on origin/main: run ./zn ready {raft.id} in the main checkout`)
			end
		end
		-- f0399: a raft readied --on an unlanded raft is cut from its base commit, not from main
		if layergit.readyRecord(raft.id).on and #layergit.layersOf(raft.id) == 0 then
			refuseInMainCheckout("start")
			if hasOrigin() then
				sh.run("git", { "fetch", "--quiet", "origin" })
			end
			layergit.buildBase(raft)
		end
		local issue, _, branch, startAt, prBase = layergit.startLayer(raft)
		if startAt ~= "" then
			refuseInMainCheckout("start")
			if layergit.shaOf(`refs/heads/{branch}`) or layergit.shaOf(`refs/remotes/origin/{branch}`) then
				fail(`{issue.id} is claimed on {branch}`)
			end
			sh.git({ "switch", "-c", branch, startAt })
			local ftitle = store.readFront(raft.doc).title or raft.slug
			sh.git({ "commit", "--quiet", "--allow-empty", "-m", `tracker: start {raft.id} {ftitle}` })
		end
		local members = store.members(raft.id)
		local ftitle = store.readFront(raft.doc).title or raft.slug
		print(`on branch {branch}; {raft.id} and {#members} issue(s) are active`)
		pushAndOpenPr(raft, members, branch, ftitle, true, prBase, `{issue.id}: {layergit.issueTitle(issue)}`)
		return
	end
	if raft.state ~= "backlog" then
		fail(`{raft.id} is already {raft.state}`)
	end
	if sh.git({ "status", "--porcelain" }) ~= "" then
		fail("working tree is not clean")
	end
	if publishing() then
		-- a worktree made before `ready` still has the raft in the backlog
		sh.git({ "fetch", "--quiet", "origin", "main" })
		local _, originFiles = originTree()
		local theirs = docPath(originFiles, raft.id)
		if theirs and stateOfPath(theirs) == "active" then
			fail(`{raft.id} is readied on origin/main: run ./zn sync first`)
		end
	end
	local members = store.members(raft.id)
	for _, m in members do
		if store.readFront(m.doc).design ~= "ready" then
			fail(`{m.id} is not design: ready (run z-design first)`)
		end
	end
	-- a dependency outside the raft must already be done: nothing else orders rafts
	local inRaft: { [string]: boolean } = {}
	for _, m in members do
		inRaft[m.id] = true
	end
	for _, m in members do
		for _, dep in store.idList(store.readFront(m.doc).depends_on) do
			if not inRaft[dep] then
				local found = store.find(dep)
				if not found or found.state ~= "done" then
					fail(
						`{m.id} depends on {dep}, which is {if found then found.state else "unknown"} as this branch sees it: it must be done first. If it has merged, run ./zn sync (or merge origin/main by hand) and retry; never edit depends_on to get past this`
					)
				end
			end
		end
	end
	local issue, _, branch, startAt, prBase = layergit.startLayer(raft)
	local prTitle = `{issue.id}: {layergit.issueTitle(issue)}`
	-- every local precondition first: a refusal after the claim would leave origin saying `active`
	local onBranch = startAt == "" or sh.git({ "branch", "--show-current" }) == branch
	if not onBranch then
		refuseInMainCheckout("start")
		if layergit.shaOf(`refs/heads/{branch}`) or layergit.shaOf(`refs/remotes/origin/{branch}`) then
			fail(`{issue.id} is claimed on {branch}`)
		end
	end
	if publishing() then
		refuseStale() -- before the claim file is written
		local ids = { raft.id }
		for _, m in members do
			table.insert(ids, m.id)
		end
		fs.writeDir(".cache")
		local mine = if fs.isFile(claimFile(raft.id)) then sh.trim(fs.readFile(claimFile(raft.id))) else ""
		-- a resumed start keeps this terminal's earlier claim while the raft on origin/main still carries it, so every
		-- member it claims now carries the raft's value (review 004 F2); any other claim is new on origin/main
		local raftOnOrigin = docPath(select(2, originTree()), raft.id)
		local carried = if raftOnOrigin
			then frontOf(sh.run("git", { "show", `origin/main:{raftOnOrigin}` }).stdout).status
			else nil
		local claim = if mine ~= "" and carried == mine then mine else claimStamp()
		-- written before the push: a start that dies right after it can then be resumed by this terminal
		sh.writeReplacing(claimFile(raft.id), claim)
		local raftPath: string? = nil
		refuseStale()
		local r = published(publish.commit(".", function(paths, read)
			local changes: { publish.Change } = {}
			for _, id in ids do
				local path = docPath(paths, id)
				if id == raft.id then
					raftPath = path
				end
				local text = path and read(path)
				if not path or not text then
					return `{id} is not on origin/main`
				end
				local raw = frontOf(text).status
				if mine ~= "" and raw == mine then
					continue -- claimed earlier by this terminal: a retry of a failed start
				end
				local st = statusLib.effective(frontOf(text), stateOfPath(path))
				if not statusLib.canMove(st, "active") then
					return `{id} is {st} on origin/main, not prepared`
				end
				table.insert(changes, { path = path, content = withFront(text, "status", claim) })
			end
			return changes
		end, `tracker: start {raft.id}`))
		-- a push that reached origin but reported failure (the connection dropped after it): origin already
		-- carries this claim, so it is ours and start goes on
		if not r.ok and raftPath then
			sh.run("git", { "fetch", "-q", "origin", "main" })
			local now = sh.run("git", { "show", `origin/main:{raftPath}` })
			if now.ok and frontOf(now.stdout).status == claim then
				r = { ok = true, sha = sh.trim(sh.run("git", { "rev-parse", "origin/main" }).stdout) }
			end
		end
		if not r.ok or not r.sha then
			-- refused, or nothing to claim (a resumed claim): keep or restore the file accordingly
			if mine ~= "" then
				sh.writeReplacing(claimFile(raft.id), mine)
			elseif fs.isFile(claimFile(raft.id)) then
				fs.removeFile(claimFile(raft.id))
			end
		end
		if not r.ok then
			fail(r.reason or "publish failed")
		end
		mergeOrigin()
		raft = store.get(raft.id)
		members = store.members(raft.id)
	end
	if not onBranch then
		sh.git({ "switch", "-c", branch, startAt })
	end
	raft = move(raft, "active")
	for _, m in members do
		move(m, "active")
	end
	local ftitle = store.readFront(raft.doc).title or raft.slug
	sh.git({ "commit", "--quiet", "-m", `tracker: start {raft.id} {ftitle}` })
	print(`on branch {branch}; {raft.id} and {#members} issue(s) are active`)
	pushAndOpenPr(raft, members, branch, ftitle, nil, prBase, prTitle)
end

-- One commit for the layer the working tree is on. Worker commits stay until this.
function cmd.finish(pos: { string })
	local id = pos[1] or fail("usage: finish <issue-id>")
	if sh.git({ "status", "--porcelain" }) ~= "" then
		fail("commit everything first (./zn commit); finish needs a clean tree")
	end
	local issue = store.get(id)
	if issue.kind ~= "issue" then
		fail(`{id} is not an issue`)
	end
	local branch = sh.git({ "branch", "--show-current" })
	local parsed = stack.parse(branch)
	if not parsed or parsed.issue ~= id then
		fail(`finish {id} on its layer branch (this is {branch})`)
	end
	local layer = parsed :: stack.Layer
	require("./modelcmd").guard("finish", id) -- f0459: the lifecycle model guard
	if hasOrigin() then
		sh.git({ "fetch", "--quiet", "origin" })
	end
	local raft = store.get(layer.raft)
	local dropped = f0399.guessesKept(issue, { "origin/main", `origin/{branch}` })
	if dropped then
		fail(dropped)
	end
	local issues = layergit.orderedMembers(raft)
	local base, basePr = layergit.layerOneBase(raft.id, "HEAD")
	local belowName = basePr
	if layer.position == 1 and basePr == "main" then
		local mb = sh.run("git", { "merge-base", layergit.mainTip(), "HEAD" })
		local mbSha = if mb.ok then sh.trim(mb.stdout) else ""
		if
			mbSha ~= ""
			and mbSha ~= base
			and sh.run("git", { "merge-base", "--is-ancestor", base, mbSha }).ok
		then
			base = mbSha
		end
	end
	if layer.position > 1 then
		local below = issues[layer.position - 1]
		if not below then
			fail(`{raft.id} has no issue at layer {layer.position - 1}`)
		end
		belowName = stack.branch(raft.id, layer.position - 1, below.id)
		base = layergit.layerTip({
			raft = raft.id,
			position = layer.position - 1,
			issue = below.id,
			name = belowName,
		}) or fail(`{belowName} does not exist: finish the layer below first`)
	end
	if not sh.run("git", { "merge-base", "--is-ancestor", base, "HEAD" }).ok then
		fail(`{branch} is not based on the layer below: ./zn restack {raft.id}`)
	end
	local mainTip = layergit.mainTip()
	if mainTip ~= "" then
		local mbHead = sh.run("git", { "merge-base", mainTip, "HEAD" })
		local mbHeadSha = if mbHead.ok then sh.trim(mbHead.stdout) else ""
		if mbHeadSha ~= "" and not sh.run("git", { "merge-base", "--is-ancestor", mbHeadSha, base }).ok then
			fail(
				`{branch} merged origin/main ahead of {belowName}: commit your changes, run ./zn restack {raft.id}, then ./zn finish {id}`
			)
		end
	end
	-- f0399: a raft readied with `Lands: approved` is built before it is approved: finish goes on and says so,
	-- and done asks. Any other raft keeps the rule it was readied under.
	if layergit.readyRecord(raft.id).lands then
		local gap = f0399.approvalGap(issue)
		if gap then
			print(
				`note: {id} is not approved ({gap}): {raft.id} will wait for ./zn approve {id} before it lands`
			)
		end
	else
		local onMain =
			sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{approval.file(issue)}` }).ok
		local drift = approval.refusal(".", issue, onMain)
		if drift then
			fail(drift)
		end
	end
	local layerPaths = layergit.diffPaths(base)
	local issueDocText = fs.readFile(issue.doc)
	local mutantsFile = `{issue.dir}/mutants.md`
	local mutantsWhy = require("./mutants").refusal({
		testPlan = contract.section(issueDocText, "Test plan"),
		risk = store.frontOf(issueDocText).risk,
		paths = layerPaths,
		file = if fs.isFile(mutantsFile) then fs.readFile(mutantsFile) else nil,
		name = id,
	})
	if mutantsWhy then
		fail(mutantsWhy)
	end
	if not runCheck(issue) then
		sh.exitIfNotStarted()
		fail(`{id} check.sh failed; not finished`)
	end
	local paths = layergit.diffPaths(base)
	if #paths == 0 then
		fail(`{id}: nothing to finish`)
	end
	watchcmd.capture({ id = id, dest = `{issue.dir}/acceptance` }, paths)
	local resultsOut = `{issue.dir}/results.txt`
	sh.writeReplacing(resultsOut, "")
	local preflight = require("./preflight")
	local greenPreflight: { string } = {}
	local preflightOut: string? = nil
	if not preflight.skip(gateLib.preflightGate(process.env :: any)) then
		local tmpBase = string.gsub(process.env.TMPDIR or "", "/+$", "")
		local scratchOut =
			sh.must("mktemp", { `{if tmpBase == "" then "/tmp" else tmpBase}/zn-preflight-results.XXXXXX` })
		preflightOut = scratchOut
		local preflightFailed = preflight.run(function(step)
			local stepOk = false
			sh.lastCode = 0
			if step.kind == "static" then
				stepOk = sh.stream("bash", { "z-nile/check.sh", "--static" })
			elseif step.kind == "watch-check" then
				stepOk = sh.stream("lune", { "run", "z-nile/watch-check" })
			elseif step.kind == "zn-help" then
				local r = sh.run("./zn", { "--help" })
				sh.lastCode = r.code
				if not r.ok then
					stdio.ewrite(r.stderr)
				end
				stepOk = r.ok
			elseif step.kind == "spec" and step.path then
				local rel = string.gsub(step.path, "^z%-nile/", "")
				stepOk = sh.stream("lune", {
					"run",
					"z-nile/specs",
					"--",
					"run",
					"--project",
					"z-nile",
					"--out",
					scratchOut,
					"--",
					rel,
				})
			end
			if not stepOk then
				stdio.ewrite(
					preflight.label(
						step.name,
						if sh.lastCode == sh.NOT_STARTED then "waiting for the gate queue" else "failed"
					) .. "\n"
				)
				return false
			end
			table.insert(greenPreflight, step.name)
			return true
		end)
		if preflightFailed then
			pcall(fs.removeFile, resultsOut)
			pcall(fs.removeFile, scratchOut)
			sh.exitIfNotStarted()
			fail(`finish: preflight {preflightFailed} failed; not finished`)
		end
	end
	if gateLib.doneGate(process.env :: any) == "promoted" then
		print("finish: inside a spec run, so the affected specs are skipped")
	else
		-- The same path the affected gate uses: one project's home per selection. tests/run from the
		-- repository root is not a project's home, so it refuses every spec.
		local reg = projects.load(".")
		for _, project in reg.projects do
			local argv = { "run", "z-nile/affected", "--", "--project", project.name, "--own-acceptance" }
			for _, path in paths do
				table.insert(argv, path)
			end
			local listed = sh.run("lune", argv)
			if not listed.ok then
				pcall(fs.removeFile, resultsOut)
				if preflightOut then
					pcall(fs.removeFile, preflightOut :: string)
				end
				fail(`affected failed: {listed.stderr}`)
			end
			local specs: { string } = {}
			for line in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
				if line ~= "" then
					table.insert(specs, line)
				end
			end
			local homePrefix = if project.home == "." then nil else project.home .. "/"
			local remaining, satisfied = preflight.split(specs, greenPreflight, homePrefix)
			specs = remaining
			if #specs > 0 then
				local run = {
					"run",
					"z-nile/specs",
					"--",
					"run",
					"--project",
					project.name,
					"--out",
					resultsOut,
					"--",
				}
				for _, spec in specs do
					table.insert(run, spec)
				end
				if not sh.stream("lune", run) then
					pcall(fs.removeFile, resultsOut)
					if preflightOut then
						pcall(fs.removeFile, preflightOut :: string)
					end
					sh.exitIfNotStarted()
					fail(`{id}: a spec the watch map selects is red`)
				end
			end
			if #satisfied > 0 and preflightOut ~= nil and fs.isFile(preflightOut :: string) then
				local cur = if fs.isFile(resultsOut) then fs.readFile(resultsOut) else ""
				sh.writeReplacing(
					resultsOut,
					preflight.mergeResults(fs.readFile(preflightOut :: string), cur, satisfied)
				)
			end
		end
	end
	if preflightOut then
		pcall(fs.removeFile, preflightOut :: string)
	end
	local saved = sh.git({ "rev-parse", "HEAD" })
	sh.git({ "reset", "--soft", base })
	-- The session running this command. The layer's base commit is not the span: it can predate the
	-- session, and the project folder holds other sessions. A missing record stays unmeasured.
	local reading = sessionread.running(nil, require("./modelcmd").agySession(require("./modelcmd").envNow()))
	print(`session: {reading.note}`)
	local rowWritten = false
	pcall(function()
		local top = sh.git({ "rev-parse", "--show-toplevel" })
		local row: ledger.Row = {
			when = os.date("!%Y-%m-%d %H:%M", os.time()) :: string,
			subject = `finish {reading.note}`,
			added = 0,
			removed = 0,
			minutes = 0,
			how = "measured",
			phase = "build",
			tokens = reading.tokens,
			model = reading.model,
			ai = reading.ai,
			unmeasured = sessionread.flags(reading),
		}
		local planned = costrow.plan(top, { [id] = issue.dir }, { [id] = { row } }, false)
		costrow.writeFiles(planned)
		costrow.writeBuffer(top, planned)
		rowWritten = true
	end)
	sh.git({ "add", "-A" })
	if sh.git({ "diff", "--cached", "--name-only" }) == "" then
		sh.git({ "reset", "--hard", saved })
		fail(`{id}: nothing to finish`)
	end
	local message = stack.finishSubject(id, layergit.issueTitle(issue))
	sh.git({ "commit", "--quiet", "-m", message })
	if hasOrigin() then
		if not stack.owns(branch, raft.id) then
			fail(`{branch} is not a layer of {raft.id}`)
		end
		local remote = layergit.shaOf(`origin/{branch}`)
		if remote then
			sh.git({
				"push",
				"--quiet",
				`--force-with-lease=refs/heads/{branch}:{remote}`,
				"origin",
				branch,
			})
		else
			sh.git({ "push", "--quiet", "-u", "origin", branch })
		end
		layergit.notePushed(branch, sh.trim(sh.git({ "rev-parse", "HEAD" })))
	end
	local told = require("./liveemit")
	told.emit("layer-finished", { unit = id, raft = raft.id, round = layer.position })
	if rowWritten then
		told.spent(id, "build", reading.model, reading.tokens, reading.ai)
	end
	print(`finished {branch}: {message}`)
end

-- Rebase every layer onto the tip below it. A red check.sh stops at that layer; a conflict leaves the rebase in
-- progress for the worker to resolve (`--continue`) or give up (`--abort`): restackcmd.luau (d0434).
function cmd.restack(pos: { string }, opts: { [string]: { string } })
	local raft = store.get(pos[1] or fail("usage: restack <R-id> [--continue | --abort]"))
	if raft.kind ~= "raft" then
		fail(`{raft.id} is not a raft`)
	end
	if opts["--continue"] and opts["--abort"] then
		fail("usage: restack <R-id> [--continue | --abort]")
	end
	local mode = if opts["--continue"] then "continue" elseif opts["--abort"] then "abort" else "start"
	-- the main checkout's zn runs in the main checkout wherever it is typed: refuse before any fetch or write (d0434)
	local flag = if mode == "start" then "" else ` --{mode}`
	refuseInMainCheckout("restack", raft.id, `./zn restack {raft.id}{flag}`)
	require("./restackcmd").run(raft, mode, { fail = fail, hasOrigin = hasOrigin, runCheck = runCheck })
end

-- What another clone can see: the layers, from git, after a fetch. No local file is the authority.
function cmd.stack(pos: { string })
	local raftId = pos[1] or fail("usage: stack <R-id>")
	if hasOrigin() then
		local fetched = sh.run("git", { "fetch", "--quiet", "origin" })
		if not fetched.ok then
			fail(`stack: fetch failed: {sh.trim(fetched.stderr)}`)
		end
	end
	local raft = store.find(raftId) or fail(`{raftId} is not in this tree`)
	if raft.kind ~= "raft" then
		fail(`{raftId} is not a raft`)
	end
	local issues = layergit.orderedMembers(raft)
	local have: { [number]: stack.Layer } = {}
	for _, layer in layergit.layersOf(raftId) do
		have[layer.position] = layer
	end
	local below = layergit.shaOf("origin/main") or layergit.shaOf("main") or ""
	local builtOn = ""
	local baseTip, basePr = layergit.raftBase(raftId)
	if basePr ~= "main" then
		below = baseTip
		local on = layergit.readyRecord(raftId).on :: string
		local onLayers = layergit.layersOf(on)
		builtOn = `built on {on} ({if #onLayers > 0 then onLayers[#onLayers].name else "no layer"})\n`
	elseif have[1] and below ~= "" then
		below = (layergit.layerOneBase(raftId, layergit.layerTip(have[1] :: stack.Layer), below))
	end
	local rows: { stack.Row } = {}
	for i, issue in issues do
		local name = stack.branch(raftId, i, issue.id)
		local layer = have[i]
		local state = "missing"
		local sha = "-"
		if layer then
			local tip = layergit.layerTip(layer) or ""
			sha = if tip == "" then "-" else string.sub(tip, 1, 12)
			if tip ~= "" and below ~= "" and layergit.layerFinished(layer, below) then
				state = "finished"
			else
				state = "claimed"
			end
			if tip ~= "" then
				below = tip
			end
		end
		table.insert(rows, { position = i, name = name, issue = issue.id, state = state, sha = sha })
	end
	print(builtOn .. stack.render(raftId, rows))
end

-- The backticked paths on the bulleted lines of an issue's "### Touched modules" section, or nil when
-- it has none (a draft issue has only the template comment).
local function touchedModules(item: store.Item): { string }?
	local text = fs.readFile(item.doc)
	local section = string.match(text, "\n### Touched modules\n(.-)\n##")
	if not section then
		return nil
	end
	local out: { string } = {}
	for path in string.gmatch("\n" .. section, "\n%-%s+`([^`]+)`") do
		table.insert(out, (string.gsub(path, "/+$", "")))
	end
	if #out == 0 then
		return nil
	end
	return out
end

-- Two paths overlap when they are equal or one is a parent directory of the other, by whole components (one rule,
-- shared with z-raft's plan, c0116).
local overlaps = raftplan.overlaps

-- The plan text for a raft, its warnings, and an error when it can't be built. Issues are placed in
-- waves: one more than the latest wave they must follow (in-raft `depends_on`, and any issue already
-- placed whose Touched modules overlap; an issue with none overlaps everything). Deterministic: the
-- lowest-id ready issue is placed first.
local function workstreamPlan(raft: store.Item): (string, { string }, string?)
	local members = store.members(raft.id)
	local isMember: { [string]: boolean } = {}
	for _, m in members do
		isMember[m.id] = true
	end
	local deps: { [string]: { string } } = {}
	local touched: { [string]: { string }? } = {}
	local warnings: { string } = {}
	for _, m in members do
		local d: { string } = {}
		for _, id in store.idList(store.readFront(m.doc).depends_on) do
			if isMember[id] then
				table.insert(d, id)
			end
		end
		deps[m.id] = d
		touched[m.id] = touchedModules(m)
		if not touched[m.id] then
			table.insert(warnings, `warning: {m.id} has no Touched modules; serialized`)
		end
	end
	local wave: { [string]: number } = {}
	local after: { [string]: { string } } = {}
	local why: { [string]: { [string]: string } } = {}
	local assigned: { string } = {}
	local remaining: { string } = {}
	for _, m in members do
		table.insert(remaining, m.id)
	end
	while #remaining > 0 do
		local pick = 0
		for i, id in remaining do
			local ready = true
			for _, d in deps[id] do
				if not wave[d] then
					ready = false
				end
			end
			if ready then
				pick = i
				break
			end
		end
		if pick == 0 then
			return "", warnings, `dependency cycle among: {table.concat(remaining, ", ")}`
		end
		local id = table.remove(remaining, pick) :: string
		local reasons: { [string]: string } = {}
		for _, d in deps[id] do
			reasons[d] = "depends_on"
		end
		for _, other in assigned do
			if not reasons[other] then
				local a, b = touched[id], touched[other]
				if not a or not b then
					reasons[other] = "no touched modules"
				else
					for _, x in a do
						for _, y in b do
							if overlaps(x, y) then
								reasons[other] = "overlap"
							end
						end
					end
				end
			end
		end
		local list: { string } = {}
		local w = 0
		for other in reasons do
			table.insert(list, other)
		end
		table.sort(list)
		for _, other in list do
			w = math.max(w, wave[other])
		end
		wave[id], after[id], why[id] = w + 1, list, reasons
		table.insert(assigned, id)
	end
	local lines = { `raft {raft.id}: {#members} issue{if #members == 1 then "" else "s"}` }
	local byWave: { [number]: { string } } = {}
	for _, m in members do
		local line = `{m.id} wave {wave[m.id]}`
		if #after[m.id] > 0 then
			local parts: { string } = {}
			for _, other in after[m.id] do
				table.insert(parts, `{other} ({why[m.id][other]})`)
			end
			line ..= ` after {table.concat(parts, ", ")}`
		end
		table.insert(lines, line)
		byWave[wave[m.id]] = byWave[wave[m.id]] or {}
		table.insert(byWave[wave[m.id]], m.id)
	end
	local parallel = "parallel: no"
	for k = 1, #members do
		if byWave[k] and #byWave[k] >= 2 then
			parallel = `parallel: yes (wave {k}: {table.concat(byWave[k], " ")})`
			break
		end
	end
	table.insert(lines, parallel)
	return table.concat(lines, "\n"), warnings, nil
end

function cmd.workstreams(pos: { string })
	local raft = store.get(pos[1] or fail("usage: workstreams <R-id>"))
	if raft.kind ~= "raft" then
		fail(`{raft.id} is not a raft`)
	end
	local text, warnings, planError = workstreamPlan(raft)
	if planError then
		fail(planError)
	end
	for _, w in warnings do
		stdio.ewrite(w .. "\n")
	end
	print(text)
end

-- `raft-plan [--apply]` (f0464): plans no raft by default; prints one `skip <id>:` line naming `./zn ready <id>` for
-- every prepared, design: ready, raftless issue in the backlog (in id order), and `--apply` (still refused in the
-- main checkout) runs nothing. A raft of several is made only from members a person names (z-raft <ids>).
cmd["raft-plan"] = function(pos: { string }, opts: { [string]: { string } })
	if #pos > 0 then
		fail("usage: raft-plan [--apply]")
	end
	if opts["--apply"] then
		refuseInMainCheckout("raft-plan --apply")
	end
	local ids: { string } = {}
	for _, it in store.all("issue") do
		local front = frontOf(fs.readFile(it.doc))
		local status = statusLib.effective(front, it.state)
		if
			it.state == "backlog"
			and status == "prepared"
			and front.design == "ready"
			and (front.raft or "") == ""
		then
			table.insert(ids, it.id)
		end
	end
	table.sort(ids)
	for _, id in ids do
		print(
			`skip {id}: no default raft (f0464): ./zn ready {id} readies it alone; a raft of several is made only from members a person names (z-raft <ids>)`
		)
	end
	if #ids == 0 then
		print("raft-plan: nothing to raft (no prepared issue without a raft)")
	end
end

function cmd.worktree(pos: { string }, opts: { [string]: { string } })
	local target = pos[1] or fail("usage: worktree <R-id|name>")
	local branch: string? = nil
	local detach = false
	local dirName: string
	if string.match(target, "^R%d%d%d%d$") then
		local missing = `{target} is not in this tree; if it was just merged, run {mainRoot()}/zn sync`
		local raft = store.find(target) or fail(missing)
		if raft.state == "done" then
			fail(`{target} is done`)
		end
		dirName = target
		-- A raft worktree is on its latest layer, or on no branch until start opens one.
		-- It does not create the old R####-<slug> branch.
		local layers = layergit.layersOf(raft.id)
		if #layers > 0 then
			branch = layers[#layers].name
		else
			detach = true
		end
	elseif string.match(target, "^[fdc]%d%d%d%d$") then
		fail("give a raft id or a name")
	elseif #target <= 60 and string.match(target, "^[a-z][a-z0-9%-]*$") then
		branch, dirName = target, target
	else
		fail(`invalid worktree name: {target}`)
	end
	local from = opts["--from"] and opts["--from"][1]
	if from then
		if string.match(target, "^R%d%d%d%d$") then
			fail("--from is for named worktrees")
		end
		if not sh.run("git", { "rev-parse", "--verify", "--quiet", from .. "^{commit}" }).ok then
			fail(`unknown ref {from}`)
		end
	end
	local root = mainRoot()
	local path = `{root}/.worktree/{dirName}`
	sh.run("git", { "worktree", "prune" }) -- forget worktrees whose directory was deleted
	if hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "--prune", "origin" })
	end
	for _, w in worktrees() do
		if w.path == path then
			print(path)
			return
		elseif branch and w.branch == branch then
			fail(`{branch} is already used by worktree at {w.path}`)
		end
	end
	local base = from
		or if sh.run("git", { "show-ref", "--verify", "--quiet", "refs/remotes/origin/main" }).ok
			then "origin/main"
			else "main"
	if detach then
		sh.git({ "worktree", "add", "--detach", path, base })
	elseif branch and sh.run("git", { "show-ref", "--verify", "--quiet", `refs/heads/{branch}` }).ok then
		local track = sh.git({ "for-each-ref", "--format=%(upstream:track)", `refs/heads/{branch}` })
		if track == "[gone]" then
			stdio.ewrite(
				`warning: the upstream of {branch} is gone (merged?); resuming it anyway: git branch -D {branch} gives a fresh start\n`
			)
		end
		sh.git({ "worktree", "add", path, branch })
	elseif
		branch and sh.run("git", { "show-ref", "--verify", "--quiet", `refs/remotes/origin/{branch}` }).ok
	then
		sh.git({ "branch", "--track", branch, `origin/{branch}` })
		sh.git({ "worktree", "add", path, branch })
	else
		-- --no-track: a bare `git push` must not target origin/main before start or landing sets the upstream
		sh.git({ "worktree", "add", "--no-track", "-b", branch :: string, path, base })
	end
	print(path)
end

cmd["worktree-prune"] = function()
	local root = mainRoot()
	sh.run("git", { "worktree", "prune" })
	if hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "--prune", "origin" })
	end
	local base = if sh.run("git", { "show-ref", "--verify", "--quiet", "refs/remotes/origin/main" }).ok
		then "origin/main"
		else "main"
	local here = sh.git({ "rev-parse", "--show-toplevel" })
	local prefix = root .. "/.worktree/"
	local failed = false
	-- a raft is finished when it is in done/ under any project root of the base branch (c0114)
	local baseReg, regErr = projects.at(base, root)
	if not baseReg then
		fail(`worktree-prune: {regErr}`) -- prune nothing rather than guess which rafts are done (c0114)
	end
	local doneRoots: { string } = projects.allRoots(baseReg :: projects.Registry)
	local function isDone(name: string): boolean
		for _, r in doneRoots do
			if sh.git({ "-C", root, "ls-tree", "-d", base, `{r}/rafts/done/{name}` }) ~= "" then
				return true
			end
		end
		return false
	end
	for _, w in worktrees() do
		local name = if string.sub(w.path, 1, #prefix) == prefix then string.sub(w.path, #prefix + 1) else nil
		if name and not string.find(name, "/", 1, true) then
			if not string.match(name, "^R%d%d%d%d$") then
				print(`kept {w.path} (named worktree: remove it when its PR has merged)`)
			elseif isDone(name) then
				-- finished: the raft is in done/ on the base branch, whatever merge strategy landed it
				if w.path == here then
					print(`skipped {w.path} (it is the current directory)`)
				else
					local r = sh.run("git", { "-C", root, "worktree", "remove", w.path })
					if r.ok then
						if w.branch then
							sh.git({ "-C", root, "branch", "-D", w.branch })
						end
						print(`removed {w.path}`)
					else
						stdio.ewrite(`kept {w.path}: {sh.trim(r.stderr)}\n`)
						failed = true
					end
				end
			end
		end
	end
	-- worktrees belong under .worktree/: flag (never move or remove) any other than the main checkout
	for _, w in worktrees() do
		if w.path ~= root and string.sub(w.path, 1, #prefix) ~= prefix then
			stdio.ewrite(
				`warning: {w.path} is outside .worktree/: move it with git worktree move, or remove it\n`
			)
		end
	end
	if failed then
		process.exit(1)
	end
end

function cmd.focus(pos: { string })
	local issue = store.get(pos[1] or fail("usage: focus <issue-id>"))
	fs.writeDir(".cache")
	sh.writeReplacing(FOCUS_FILE, issue.id)
	print(`focus: {issue.id}`)
end

-- `--model <id>` of commit and spend (c0117): the model that spent the row's tokens; nil when not given.
local function modelOption(what: string, opts: { [string]: { string } }): string?
	if not opts["--model"] then
		return nil
	end
	local raw = opts["--model"][1]
	if #opts["--model"] > 1 or not ledger.isModel(raw) then
		fail(`{what} --model takes one model id (letters, digits, '.', '_' and '-')`)
	end
	return raw
end

local function recordAndCommit(
	raft: store.Item,
	message: string,
	issueIds: { string },
	explicitMinutes: number?,
	isDone: boolean?,
	phase: string?,
	tokens: number?,
	model: string?,
	reading: sessions.Read?,
	carry: { [string]: { ledger.Row } }?
): { [string]: { ledger.Row } }
	phase = if phase and phase ~= "" then phase else "build"
	-- a conflicted `git merge --squash` leaves unmerged paths; `git add -A` would commit their markers
	if sh.git({ "ls-files", "-u" }) ~= "" then
		fail("unmerged paths: resolve the merge first")
	end
	sh.git({ "add", "-A" })
	local filedReviews = require("./liveemit").stagedReviews() -- f0424: the reviews this commit adds, told after it
	local issues: { store.Item } = {}
	local how: string
	if #issueIds > 0 then
		how = "explicit"
		for _, id in issueIds do
			table.insert(issues, store.get(id))
		end
	elseif fs.isFile(FOCUS_FILE) and store.find(sh.trim(fs.readFile(FOCUS_FILE))) then
		how = "focus"
		table.insert(issues, store.get(sh.trim(fs.readFile(FOCUS_FILE))))
	else
		how = "raft"
		issues = store.members(raft.id)
	end
	-- Typed --time and the gap since the last commit are not stored. Line counts are the diff; wall, CPU,
	-- AI time and tokens are unmeasured here (a commit did not run the process it would time).
	local minutes = explicitMinutes or 0
	local shares = spend.attribute(issues, spend.stagedStats(isDone), minutes, how, tokens)
	local foldHomes: { [string]: string } = {}
	local extraRows: { [string]: { ledger.Row } } = {}
	if reading then
		print(`session: {reading.note}`)
	end
	local kept: { spend.Share } = {}
	for _, share in shares do
		-- The ticket is folded whether or not this commit adds a line-count row. A build share that moved no
		-- lines is still not given a row of its own.
		local issue = store.get(share.id)
		foldHomes[share.id] = issue.dir
		if
			phase == "build"
			and share.added + share.removed == 0
			and share.minutes < 0.1
			and (share.tokens or 0) == 0
		then
			continue
		end
		table.insert(kept, share)
	end
	local keptAny = #kept > 0
	-- one call builds every row of the commit: the plain subject, and the session's reading on the first row only
	local rows = ledger.commitRows(
		message,
		os.date("!%Y-%m-%d %H:%M", os.time()) :: string,
		phase :: string,
		kept,
		model,
		reading,
		if reading then sessionread.flags(reading) else ""
	)
	for i, share in kept do
		local list = extraRows[share.id]
		if not list then
			list = {}
			extraRows[share.id] = list
		end
		table.insert(list, rows[i])
	end
	-- rows a discarded attempt of this commit took from the buffer (done's retry, d0331) ride in this one
	local carried: { [string]: { ledger.Row } } = carry or {}
	for id, carriedRows in carried do
		local list = extraRows[id]
		if not list then
			list = {}
			extraRows[id] = list
		end
		for _, row in carriedRows do
			table.insert(list, row)
		end
	end
	-- the session's note is kept with the commit it measured, as its last trailer: its one stored copy
	local trailers = ledger.commitTrailers(phase :: string, kept, rows, if reading then reading.note else nil)
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local planned = costrow.plan(top, foldHomes, extraRows, false)
	local took: { [string]: { ledger.Row } } = {}
	for _, source in { carried, planned.rows } do
		for id, sourceRows in source do
			local list = took[id]
			if not list then
				list = {}
				took[id] = list
			end
			for _, row in sourceRows do
				table.insert(list, row)
			end
		end
	end
	local folded = costrow.writeFiles(planned)
	if keptAny and #folded == 0 then
		fail("could not write the measured row")
	end
	spend.writeRaft(raft)
	for _, r in store.roots() do
		if fs.isDir(r) then
			sh.git({ "add", "-A", r })
		end
	end
	watchcmd.upkeep()
	local committed, commitErr = pcall(function()
		sh.git({ "commit", "--quiet", "-m", message, "-m", table.concat(trailers, "\n") })
	end)
	if not committed then
		pcall(costrow.restore, planned)
		error(commitErr, 0)
	end
	costrow.writeBuffer(top, planned)
	print(`committed: {message}\n  {table.concat(trailers, "\n  ")}`)
	local told = require("./liveemit")
	told.reviewsFiled(filedReviews)
	for i, share in kept do
		told.spent(
			share.id,
			phase :: string,
			rows[i].model,
			share.tokens,
			if i == 1 and reading then reading.ai else nil
		)
	end
	push()
	return took
end

function cmd.commit(_pos: { string }, opts: { [string]: { string } })
	local message = opts["-m"] and opts["-m"][1]
	if not message or message == "" then
		fail("usage: commit -m <msg> [--issue <id>]... [--phase build|code-review|deliver] [--model <id>]")
	end
	-- phase and tokens are checked before anything is staged
	local phase = "build"
	if opts["--phase"] then
		phase = opts["--phase"][1]
		if phase == "capture" or phase == "prep" or phase == "design-review" then
			fail(`{phase} is recorded with ./zn spend`)
		elseif phase ~= "build" and phase ~= "code-review" and phase ~= "deliver" then
			fail("commit --phase is build, code-review or deliver")
		end
	end
	if opts["--tokens"] or opts["--time"] then
		stdio.ewrite("commit: --time and --tokens are ignored; cost is measured\n")
	end
	local model = modelOption("commit", opts)
	local raft = activeRaft()
	-- f0459: the lifecycle model guard, before anything is staged: a layer's commit records its issue's code, a review's
	-- file the final review, any other code-review commit the answer to it
	local addsReview = false
	do
		local parsedLayer = stack.parse(sh.git({ "branch", "--show-current" }))
		local onLayer = parsedLayer ~= nil and parsedLayer.raft == raft.id
		local porcelain = sh.git({ "status", "--porcelain", "--untracked-files=all" })
		-- a commit that adds a final review's file records that review, whatever its phase (design-review-002 F3)
		local reviewFile = require("./modelguard").addedReview(porcelain)
		addsReview = reviewFile ~= nil
		local key = if reviewFile then "commit-final-review" else `commit-{phase}`
		local layerIssue = if onLayer and reviewFile == nil then (parsedLayer :: stack.Layer).issue else nil
		require("./modelcmd").guard(
			key,
			layerIssue or raft.id,
			{ review = reviewFile, flag = model, raft = raft.id, phase = phase }
		)
	end
	if phase == "code-review" and model ~= nil then
		-- a review on the model that wrote the code is allowed, and the record says so (reviewrec, the one note)
		local same = require("./reviewrec").noteFor(raft, "build", model, ".")
		if same ~= nil then
			message = `{message} {same}`
		end
	end
	-- f0421 slice 3: a model the engine neither read nor started is marked on its row
	local declared = require("./modelcmd").declaredNote(model, process.env :: any)
	if declared ~= nil then
		message = `{message} {declared}`
	end
	-- f0459 final-review-001 F1: from an interactive agy session a --model that is not the transcript's is said on the row; a
	-- review's file names the dispatcher's record of the reviewer's model, which the guard has just checked
	local said = if addsReview
		then nil
		else require("./modelcmd").sessionNote(model, require("./modelcmd").envNow())
	if said ~= nil then
		message = `{message} {said}`
	end
	recordAndCommit(raft, message, opts["--issue"] or {}, nil, nil, phase, nil, model)
end

-- The project home of an item (c0120): where its check.sh runs and its specs are promoted to, from the working
-- tree's registry; "." for the root's project.
local function homeOf(item: store.Item): string
	return projects.homeOf(projects.load(), item.dir)
end

-- `<home>/<rel>`, or `<rel>` for the root's home.
local function inHome(home: string, rel: string): string
	return if home == "." then rel else `{home}/{rel}`
end

-- Where a member's acceptance specs are promoted to: its project's tests/acceptance/<id> (c0120).
local function promotedDir(m: store.Item): string
	return projects.promotedDir(projects.load(), m.root, m.id)
end

-- Copy each member's acceptance specs into its project's tests/acceptance/<id>, run `check`, then remove the
-- copies. Returns check's result. Used by `done` (for real) and `promote-check` (dry run). `check` gets the copied
-- spec paths, repo-relative.
-- The issues whose specs a promotion covers: a raft's members, or an issue by itself (c0116: z-design checks an
-- issue's promotion before it has a raft).
local function promotedItems(item: store.Item): { store.Item }
	return if item.kind == "issue" then { item } else store.members(item.id)
end

local function withPromotedCopies(raft: store.Item, check: ({ string }) -> boolean): boolean
	local copied: { string } = {}
	for _, m in promotedItems(raft) do
		local acc = `{m.dir}/acceptance`
		local dest = promotedDir(m)
		if fs.isDir(acc) and not fs.isDir(dest) then
			fs.writeDir(dest)
			for _, name in fs.readDir(acc) do
				fs.writeFile(`{dest}/{name}`, fs.readFile(`{acc}/{name}`))
				if string.match(name, "%.spec%.luau$") then
					table.insert(copied, `{dest}/{name}`)
				end
			end
		end
	end
	local pok, result = pcall(check, copied)
	local ok = pok and result == true
	for _, m in promotedItems(raft) do
		local dest = promotedDir(m)
		if fs.isDir(dest) and not sh.run("git", { "ls-files", "--error-unmatch", dest }).ok then
			fs.removeDir(dest)
		end
	end
	if not pok then
		error(result, 0)
	end
	return ok
end

-- Structural checks promoted acceptance specs must pass in their project's tests/ (c0120: `home`): type check +
-- meta spec + spec-isolation (+ the specs themselves when `runSpecs`), run from that home (`spec-isolation` always
-- runs from `z-nile/`). `specs` are repo-relative.
local function promotedChecks(home: string, specs: { string }, runSpecs: boolean): boolean
	local specIsolation = "tests/acceptance/c0049/spec-isolation.spec.luau"
	local testsDir = inHome(home, "tests")
	local prefix = if home == "." then "" else home .. "/"
	local homeSpecs: { string } = {}
	if runSpecs then
		for _, p in specs do
			if string.sub(p, 1, #prefix) == prefix then
				table.insert(homeSpecs, string.sub(p, #prefix + 1))
			end
		end
	end
	if not fs.isDir(testsDir) and #specs == 0 then
		return true
	end
	local ok = true
	if fs.isDir(testsDir) then
		ok = sh.stream("luau-lsp", {
			"analyze",
			"--base-luaurc=.luaurc",
			"--platform=standard",
			"--ignore=**/.tracker/**",
			"--ignore=**/.trackers/**",
			testsDir,
		})
	end
	local runner = if home == "." and not fs.isFile("tests/run.luau") then "z-nile/tests/run" else "tests/run"
	local toRun: { string } = {}
	local seen: { [string]: boolean } = {}
	local function addRun(s: string)
		if not seen[s] then
			seen[s] = true
			table.insert(toRun, s)
		end
	end
	if home ~= "." or fs.isFile(inHome(home, "tests/meta/architecture.spec.luau")) then
		addRun("tests/meta/architecture.spec.luau")
	end
	if home == "z-nile" then
		addRun(specIsolation)
	end
	for _, s in homeSpecs do
		addRun(s)
	end
	local ran = true
	if #toRun > 0 then
		local args = { "run", runner, "--" }
		for _, s in toRun do
			table.insert(args, s)
		end
		ran = sh.streamIn(home, "lune", args)
	end
	local iso = if home == "z-nile"
		then true
		else sh.streamIn("z-nile", "lune", { "run", "tests/run", "--", specIsolation })
	return ran and iso and ok
end

-- promotedChecks for every home the specs land in (a raft's members share one project, c0114).
local function promotedChecksAll(raft: store.Item, specs: { string }, runSpecs: boolean): boolean
	local seen: { [string]: boolean } = {}
	local ok = true
	for _, m in promotedItems(raft) do
		local home = homeOf(m)
		if not seen[home] then
			seen[home] = true
			ok = promotedChecks(home, specs, runSpecs) and ok
		end
	end
	if next(seen) == nil then
		ok = promotedChecks(homeOf(raft), specs, runSpecs)
	end
	return ok
end

cmd["promote-check"] = function(pos: { string })
	local raft = store.get(pos[1] or fail("usage: promote-check <R-id|issue-id>"))
	local lintProblems = require("./checkpaths").lintItem(
		".",
		raft,
		if raft.kind == "raft" then store.members(raft.id) else nil
	)
	if #lintProblems > 0 then
		for _, p in lintProblems do
			stdio.ewrite(`check.sh lint: {p}\n`)
		end
		fail("check.sh static lint failed (see above)")
	end
	print(`=== {raft.id}: dry-run promotion of acceptance specs (type check + meta + spec-isolation)`)
	if
		not withPromotedCopies(raft, function(specs)
			-- c0116: say how many were copied, so a promotion that found nothing to copy is not mistaken for a clean one
			print(`copied {#specs} acceptance specs`)
			return promotedChecksAll(raft, specs, false)
		end)
	then
		fail("promoted acceptance specs would break tests/ (see above)")
	end
	print("promote-check OK")
end

-- Latest review round must be resolved: verdict approve, or a same-numbered refute file that
-- answers every finding id with "fixed", "refuted" or a valid "deferred <id>: <why>", or a human
-- ruling under ## Open to the human in the raft's document.
local function reviewProblem(raft: store.Item): string?
	local reviewPrefix, refutePrefix, latest = layergit.latestReview(raft)
	if latest == 0 then
		return "no final-review-NNN.md (no review-NNN.md may stand in for the final review): run the final review first"
	end
	local num = string.format("%03d", latest)
	local reviewName = `{reviewPrefix}-{num}.md`
	local refuteName = `{refutePrefix}-{num}.md`
	local review = "\n" .. fs.readFile(`{raft.dir}/{reviewName}`)
	local verdict = string.match(review, "\n[Vv]erdict:%s*(%a+)")
	if verdict == "approve" then
		return nil
	end
	local raftDoc = if fs.isFile(raft.doc) then fs.readFile(raft.doc) else ""
	local refutePath = `{raft.dir}/{refuteName}`
	return openlist.unanswered({
		review = string.sub(review, 2),
		refute = if fs.isFile(refutePath) then fs.readFile(refutePath) else "",
		doc = raftDoc,
		reviewName = reviewName,
		refuteName = refuteName,
		isBacklog = function(id: string): boolean
			local item = store.find(id)
			return item ~= nil and item.kind == "issue" and item.state == "backlog"
		end,
	})
end

local function traceProblems(raft: store.Item, printSkeletonOnly: boolean?): { string }
	local trace = require("./trace")
	local watch = require("../lib/watch")

	local function diffNamesBetween(base: string, tip: string): { string }
		local names = sh.git({ "diff", "--name-only", base, tip })
		local out: { string } = {}
		for path in string.gmatch(names .. "\n", "([^\n]*)\n") do
			if path ~= "" then
				table.insert(out, path)
			end
		end
		return out
	end

	local function gitFileTextAt(atCommit: string, path: string): string?
		local shown = sh.run("git", { "show", `{atCommit}:{path}` })
		if shown.ok then
			return shown.stdout
		end
		return nil
	end

	local function fileTextAt(atCommit: string, path: string, useWorktree: boolean): string?
		if useWorktree and fs.isFile(path) then
			return fs.readFile(path)
		end
		return gitFileTextAt(atCommit, path)
	end

	local function capturedDocText(issue: store.Item, atCommit: string): string
		local head = if sh.run("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok
			then "origin/main"
			else atCommit
		local commits, _ = trailLib.read("issues", issue.id, trailLib.isDoc, head)
		local found = if commits then (trailLib.capture(commits)) else nil
		if found then
			local shown = sh.run("git", { "show", `{found.sha}:{found.path}` })
			if shown.ok then
				return shown.stdout
			end
		end
		return fileTextAt(atCommit, issue.doc, sh.git({ "rev-parse", "HEAD" }) == atCommit) or ""
	end

	local function buildTraceIssueDocs(issues: { store.Item }, atCommit: string): { trace.IssueDoc }
		local useWorktree = sh.git({ "rev-parse", "HEAD" }) == atCommit
		local out: { trace.IssueDoc } = {}
		for _, issue in issues do
			local checkPath = `{issue.dir}/check.sh`
			local resultsPath = `{issue.dir}/results.txt`
			local docText = fileTextAt(atCommit, issue.doc, useWorktree) or ""
			local checkText = gitFileTextAt(atCommit, checkPath)
			local resultsText = gitFileTextAt(atCommit, resultsPath)
			local captured = capturedDocText(issue, atCommit)
			table.insert(out, {
				id = issue.id,
				docPath = issue.doc,
				checkPath = checkPath,
				dirPath = issue.dir,
				home = homeOf(issue),
				capturedText = if captured ~= "" then captured else docText,
				docText = docText,
				checkText = checkText,
				resultsPath = resultsPath,
				resultsText = resultsText,
			})
		end
		return out
	end

	local localOrOriginTip = layergit.localOrOriginTip

	local function collectLayerCommits(base: string, tip: string): { trace.LayerCommit }
		local raw =
			sh.git({ "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", `{base}..{tip}` })
		local out: { trace.LayerCommit } = {}
		for line in string.gmatch(raw .. "\n", "([^\n]+)\n") do
			local sha, parents, subject = string.match(line, "^(%x+)\t([^\t]*)\t(.*)$")
			if sha then
				local firstParent = string.match(parents or "", "^(%x+)") or ""
				local isSync, syncExtra = layergit.syncMergePaths(sha, parents or "")
				local files: { string } = {}
				local syncMerge = false
				if isSync then
					syncMerge = true
					files = syncExtra :: { string }
				elseif string.find(parents or "", " ", 1, true) == nil then
					local changed = if firstParent ~= ""
						then sh.git({ "diff-tree", "--no-commit-id", "--name-only", "-r", firstParent, sha })
						else sh.git({ "diff-tree", "--no-commit-id", "--name-only", "-r", sha })
					for path in string.gmatch(changed .. "\n", "([^\n]+)\n") do
						if path ~= "" then
							table.insert(files, path)
						end
					end
				end
				table.insert(out, {
					sha = sha,
					parent = firstParent,
					subject = subject or "",
					files = files,
					syncMerge = syncMerge,
				})
			end
		end
		return out
	end

	local function traceDiffBase(baseTip: string, basePr: string, topTip: string): string
		if basePr ~= "main" then
			return baseTip
		end
		local mainSha = layergit.mainTip()
		if mainSha == "" then
			return baseTip
		end
		local mb = sh.run("git", { "merge-base", mainSha, topTip })
		local mbSha = if mb.ok then sh.trim(mb.stdout) else ""
		if
			mbSha ~= ""
			and mbSha ~= baseTip
			and sh.run("git", { "merge-base", "--is-ancestor", baseTip, mbSha }).ok
		then
			return mbSha
		end
		return baseTip
	end

	local issues = layergit.orderedMembers(raft)
	local layers = layergit.layersOf(raft.id)
	if printSkeletonOnly then
		if #layers == 0 then
			fail(`{raft.id} has no layers: ./zn start {raft.id}`)
		end
		if #layers ~= #issues then
			fail(`{raft.id} has {#layers} layer(s) for {#issues} issue(s)`)
		end
		local baseTip, basePr = layergit.layerOneBase(raft.id, localOrOriginTip(layers[1]))
		local onto = baseTip
		local topFinishSha = ""
		local topTip = ""
		for i, layer in layers do
			if layer.position ~= i or layer.issue ~= issues[i].id then
				fail(`{raft.id} layer {i} is {layer.name}, expected {issues[i].id}`)
			end
			local tip = localOrOriginTip(layer) or fail(`{layer.name} has no tip`)
			if not sh.run("git", { "merge-base", "--is-ancestor", onto, tip }).ok then
				fail(`{layer.name} is not stacked on the layer below: ./zn restack {raft.id}`)
			end
			local finishSha = layergit.layerFinishSha(layer, onto, tip)
			if not finishSha then
				fail(`{layer.issue} is not finished: ./zn finish {layer.issue}`)
			end
			if i == #layers then
				topFinishSha = finishSha :: string
				topTip = tip
			end
			onto = tip
		end
		local issueDocs = buildTraceIssueDocs(issues, topTip)
		local diffBase = traceDiffBase(baseTip, basePr, topTip)
		local changedSources = watch.sourceOf(diffNamesBetween(diffBase, topTip))
		local claims, claimErrors = trace.deriveClaims(issueDocs)
		if #claimErrors > 0 then
			fail(table.concat(claimErrors, "\n"))
		end
		stdio.write(trace.skeleton(raft.id, topFinishSha, claims, changedSources))
		return {}
	end

	if #layers == 0 then
		return { `{raft.id} has no layers: ./zn start {raft.id}` }
	end
	local topLayer = layers[#layers]
	local topTip = localOrOriginTip(topLayer)
	if not topTip then
		return { `{topLayer.name} has no tip` }
	end
	local useWorktree = sh.git({ "rev-parse", "HEAD" }) == topTip
	local tracePath = `{raft.dir}/trace.md`
	local tableText = fileTextAt(topTip, tracePath, useWorktree)
	if tableText == nil then
		return { `no {tracePath}: run ./zn trace {raft.id} and fill the table` }
	end

	local baseTip, basePr = layergit.layerOneBase(raft.id, localOrOriginTip(layers[1]))
	local onto = baseTip
	local layerHistories: { trace.LayerHistory } = {}
	for _, layer in layers do
		local tip = localOrOriginTip(layer)
		local stacked = if tip ~= nil
			then sh.run("git", { "merge-base", "--is-ancestor", onto, tip }).ok
			else false
		local commits: { trace.LayerCommit } = if tip ~= nil and stacked
			then collectLayerCommits(onto, tip)
			else {}
		local issueItem = store.find(layer.issue)
		local layerTitle = if issueItem then layergit.issueTitle(issueItem) else layer.issue
		table.insert(layerHistories, {
			name = layer.name,
			issue = layer.issue,
			title = layerTitle,
			base = onto,
			tip = tip,
			stackedOnBelow = stacked,
			commits = commits,
		})
		if tip ~= nil then
			onto = tip
		end
	end

	local issueDocs = buildTraceIssueDocs(issues, topTip)
	local diffBase = traceDiffBase(baseTip, basePr, topTip)
	local diffList = diffNamesBetween(diffBase, topTip)
	local changedSources = watch.sourceOf(diffList)

	local candidatePaths: { [string]: boolean } = {}
	for _, idoc in issueDocs do
		candidatePaths[idoc.docPath] = true
		candidatePaths[idoc.checkPath] = true
	end
	for _, src in changedSources do
		candidatePaths[src] = true
	end
	for refPath in string.gmatch(tableText, "([A-Za-z0-9_./%-]+):%d+") do
		candidatePaths[refPath] = true
	end

	local filesAtCommit: { [string]: trace.FileMeta } = {}
	for path in candidatePaths do
		local text = gitFileTextAt(topTip, path)
		if text ~= nil then
			filesAtCommit[path] = { lines = trace.splitLines(text) }
		end
	end

	local raftDocText = fileTextAt(topTip, raft.doc, useWorktree) or ""
	return trace.check({
		raftId = raft.id,
		raftDir = raft.dir,
		tableText = tableText,
		layers = layerHistories,
		issues = issueDocs,
		raftDocText = raftDocText,
		changedSources = changedSources,
		filesAtCommit = filesAtCommit,
	})
end

function cmd.trace(pos: { string }, opts: { [string]: { string } })
	for k in opts do
		if k ~= "--check" then
			fail(`usage: trace <R-id> [--check] (unknown option {k})`)
		end
	end
	if #pos ~= 1 then
		fail("usage: trace <R-id> [--check]")
	end
	local raftId = pos[1]
	if hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "origin" })
	end
	local raft = store.get(raftId)
	if raft.kind ~= "raft" then
		fail(`{raft.id} is not a raft`)
	end
	if opts["--check"] then
		local findings = traceProblems(raft)
		if #findings > 0 then
			stdio.ewrite(table.concat(findings, "\n") .. "\n")
			process.exit(1)
		end
		print(`ok: {raft.id}`)
		return
	end
	traceProblems(raft, true)
end

function cmd.done(pos: { string }, opts: { [string]: { string } })
	refuseListMode()
	local raft = store.get(pos[1] or fail("usage: done <R-id>"))
	if raft.kind ~= "raft" or raft.state ~= "active" then
		fail(`{raft.id} must be an active raft`)
	end
	-- c0282: every member gets a `delivered` row naming who ran done; read before anything changes
	local actor = lifecycle.who(opts)
	for _, m in store.members(raft.id) do
		lifecycle.check(m.dir)
	end
	if sh.git({ "status", "--porcelain" }) ~= "" then
		fail("commit everything first (./zn commit); done needs a clean tree")
	end
	local whyOld = layergit.oldShapeRefusal(raft)
	if whyOld then
		fail(whyOld)
	end
	if hasOrigin() then
		sh.git({ "fetch", "--quiet", "origin" })
	end
	local issues = layergit.orderedMembers(raft)
	local layers = layergit.layersOf(raft.id)
	if #layers == 0 then
		fail(`{raft.id} has no layers: ./zn start {raft.id}`)
	end
	-- f0399: right after the fetch, as the Design says and land.spec pins (a guess removed in a commit not yet
	-- pushed is named as that, before the tree is compared with the published top layer)
	for _, m in issues do
		local dropped = f0399.guessesKept(m, { "origin/main", `origin/{layers[#layers].name}` })
		if dropped then
			fail(dropped)
		end
	end
	-- The commit that will be merged is the published top layer. The working tree has to be that
	-- commit before any check reads it: a lower layer, or a top layer behind origin, is a different tree.
	local topLayer = layers[#layers]
	local land = layergit.layerTip(topLayer) or fail(`{topLayer.name} has no tip`)
	local here = sh.git({ "rev-parse", "HEAD" })
	local hereName = sh.git({ "branch", "--show-current" })
	if hereName == "" then
		hereName = "detached HEAD"
	end
	if here ~= land then
		fail(`{hereName} is {here} and {topLayer.name} is {land}: done checks the commit it lands`)
	end
	-- c0435, c0458: a review that raised tickets is named first: their other findings are the full path's business
	local lightVerdict = require("./lightgit").of(raft)
	if lightVerdict.levelProblem then
		fail(
			`{raft.id}: {lightVerdict.levelProblem}: fix the review's Level line (easy, normal or risky) before anything lands`
		)
	end
	if lightVerdict.raised then
		local named: { string } = {}
		for ticket, level in lightVerdict.raised :: { [string]: string } do
			table.insert(named, `{ticket} to {level}`)
		end
		table.sort(named)
		fail(
			`{raft.id}: a final review raised {table.concat(named, ", ")}: nothing lands. Run ./zn stop {raft.id} (it empties the raft and gives it back to the backlog, publishes each raised risk: and sets each raised ticket back to design: draft; the other members stay prepared with no raft), then z-design in full for each raised ticket (every section, acceptance specs, experiments and size; a design review only for a risky ticket), then ./zn ready <id> (it readies the ticket alone).`
		)
	end
	local problem = reviewProblem(raft)
	if problem then
		fail(problem)
	end
	-- c0488: fail fast on an origin/main merge conflict before running slow raft check.sh
	local preOnto, preOntoPr = layergit.raftBase(raft.id)
	if preOntoPr == "main" then
		local clean, conflictDetail = layergit.canMergeCleanly(preOnto, land)
		if not clean then
			fail(stack.doneConflict(topLayer.name, raft.id, conflictDetail))
		end
	end
	if not runCheck(raft) then
		sh.exitIfNotStarted()
		fail(`{raft.id} check.sh failed; not done`)
	end
	local unnamedGuess = f0399.guessedGap(raft)
	if unnamedGuess then
		fail(unnamedGuess)
	end
	for _, m in issues do
		local memberGuess = f0399.guessedGap(m)
		if memberGuess then
			fail(memberGuess)
		end
	end
	local sendbackDone = require("./sendback")
	if layergit.readyRecord(raft.id).lands then
		-- f0399, f0465: nothing lands without an approval that holds in the tree being landed and no open/unreapproved rework
		local waiting: { string } = {}
		for _, m in issues do
			local appPath = approval.file(m)
			local appText = if fs.isFile(appPath) then fs.readFile(appPath) else nil
			local rw = f0399.reworkStateFor(m, sendbackDone.lastApprovalWhen(appText))
			if rw.open then
				fail(
					`{raft.id}: {m.id} has open rework W{rw.openEntry.n} ({rw.openEntry.stage}): finish the rework before ./zn done {raft.id}`
				)
			end
			local gap = f0399.approvalGap(m)
			if gap then
				table.insert(waiting, `{m.id} ({gap})`)
			elseif rw.since ~= nil then
				table.insert(waiting, `{m.id} (reworked since approval (W{rw.since}))`)
			end
		end
		if #waiting > 0 then
			fail(
				`{raft.id} waits for approval: {table.concat(waiting, ", ")}. The person runs ./zn approve <id> in a terminal, from anywhere in the checkout; ./zn guesses {raft.id} lists what to review.`
			)
		end
	else
		for _, m in store.members(raft.id) do
			-- An approval `ready` published stays required: deleting approval.md on the branch is not a way
			-- past the check. An item readied before approval has none on origin/main and is left alone.
			local onMain =
				sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{approval.file(m)}` }).ok
			local drift = approval.refusal(".", m, onMain)
			if drift then
				fail(drift)
			end
			local appPath = approval.file(m)
			local appText = if fs.isFile(appPath) then fs.readFile(appPath) else nil
			local rw = f0399.reworkStateFor(m, sendbackDone.lastApprovalWhen(appText))
			if rw.open then
				fail(
					`{raft.id}: {m.id} has open rework W{rw.openEntry.n} ({rw.openEntry.stage}): finish the rework before ./zn done {raft.id}`
				)
			end
			if rw.since ~= nil then
				fail(`{m.id}: reworked since approval (W{rw.since}). Run ./zn approve {m.id} again.`)
			end
		end
	end
	local verdict = layergit.reviewVerdict(raft)
	if not verdict then
		fail(`{raft.id} has no Verdict line: a verdict nobody wrote is not recorded`)
	end
	if #layers ~= #issues then
		fail(`{raft.id} has {#layers} layer(s) for {#issues} issue(s)`)
	end
	local onto, ontoPr = layergit.raftBase(raft.id)
	if ontoPr ~= "main" then
		local on = layergit.readyRecord(raft.id).on :: string
		fail(
			`{raft.id} is built on {on}, which has not landed: ./zn done {on} first, then ./zn restack {raft.id}`
		)
	end
	onto = (
		layergit.layerOneBase(raft.id, layergit.layerTip(layers[1]) or fail(`{layers[1].name} has no tip`))
	)
	local forkBase = onto
	for i, layer in layers do
		if layer.position ~= i or layer.issue ~= issues[i].id then
			fail(`{raft.id} layer {i} is {layer.name}, expected {issues[i].id}`)
		end
		local tip = layergit.layerTip(layer) or fail(`{layer.name} has no tip`)
		if not sh.run("git", { "merge-base", "--is-ancestor", onto, tip }).ok then
			fail(`{layer.name} is not stacked on the layer below: ./zn restack {raft.id}`)
		end
		if not layergit.layerFinished(layer, onto) then
			fail(`{layer.issue} is not finished: ./zn finish {layer.issue}`)
		end
		onto = tip
	end
	local traceFindings = traceProblems(raft)
	if #traceFindings > 0 then
		fail(`{raft.id} trace --check failed:\n{table.concat(traceFindings, "\n")}`)
	end
	local bindIds: { string } = {}
	for _, issue in issues do
		table.insert(bindIds, issue.id)
	end
	local landing = raft
	local treehash = require("./treehash")
	local selLib = require("../lib/select")
	local raftDiff = layergit.diffPaths(forkBase)
	local function surfaceAt(rev: string): string?
		local revReg = projects.at(rev)
		if not revReg then
			return nil
		end
		local rProj = projects.projectOf(revReg, landing.root)
		local rName = if rProj then rProj.name else ""
		local extra: { string } | string = if treehash.touchesUnowned(raftDiff, revReg)
			then "ALL"
			else selLib.staticProjects(selLib.rules(revReg), raftDiff)
		return treehash.blastRadius(rev, rName, revReg, extra)
	end
	local forkSurface = surfaceAt(forkBase)
	local testedSurface: string? = nil
	local lostRows: { [string]: { ledger.Row } } = {}
	for attempt = 1, stack.DONE_ATTEMPTS do
		local attemptRows: { [string]: { ledger.Row } } = {}
		raft = landing
		local layerBranch = sh.git({ "branch", "--show-current" })
		local baseRef = if layergit.shaOf("origin/main")
			then "origin/main"
			elseif layergit.shaOf("main") then "main"
			else layergit.mainTip()
		local mergedOnto = layergit.shaOf(baseRef) or ""
		sh.git({ "switch", "--detach", baseRef })
		local top = topLayer.name
		local merged = sh.run("git", { "merge", "--no-ff", "--no-commit", land })
		if not merged.ok then
			sh.run("git", { "merge", "--abort" })
			if layerBranch ~= "" then
				sh.git({ "switch", "--quiet", layerBranch })
			end
			fail(stack.doneConflict(top, raft.id, sh.trim(merged.stderr .. merged.stdout)))
		end
		local bound = false
		-- Promote sequestered acceptance specs into the permanent suite, then prove they still pass
		-- there (type check + structural meta spec + spec-isolation + the specs themselves). Roll back on failure.
		local promoted: { string } = {}
		for _, m in store.members(raft.id) do
			local acc = `{m.dir}/acceptance`
			if fs.isDir(acc) and #fs.readDir(acc) > 0 then
				local dest = promotedDir(m)
				fs.writeDir(string.match(dest, "^(.*)/[^/]+$") :: string)
				sh.git({ "mv", acc, dest })
				for _, name in fs.readDir(dest) do
					if string.match(name, "%.spec%.luau$") then
						table.insert(promoted, `{dest}/{name}`)
					end
				end
			end
		end
		-- Move everything to done/ now, so the gate sees the final tree. A rollback (git reset --hard HEAD) undoes
		-- both the promotion and the moves, since nothing is committed yet.
		local members = store.members(raft.id)
		local movedDirs: { string } = {}
		for _, m in members do
			table.insert(movedDirs, store.dirFor(m.kind, "done", m.id, m.root))
		end
		table.insert(movedDirs, store.dirFor(raft.kind, "done", raft.id, raft.root))
		local function rollback()
			if bound then
				sh.git({ "reset", "--hard", layerBranch })
			else
				sh.run("git", { "merge", "--abort" })
			end
			if layerBranch ~= "" then
				sh.run("git", { "switch", "--quiet", layerBranch })
			end
			-- git removes the folders it empties; if one is left, store.find would see a duplicate id
			for _, dir in movedDirs do
				if fs.isDir(dir) and #fs.readDir(dir) == 0 then
					fs.removeDir(dir)
				end
			end
		end
		-- every moved item's check.sh follows the move: its own item paths name done/ from now on (c0067)
		local doneDirs: { [string]: string } =
			{ [raft.id] = store.dirFor("raft", "done", raft.id, raft.root) }
		for _, m in members do
			doneDirs[m.id] = store.dirFor("issue", "done", m.id, m.root)
		end
		local movedItems: { store.Item } = {}
		for _, m in members do
			table.insert(movedItems, move(m, "done"))
		end
		-- c0282: the rows are staged with the moves, so a rollback (git merge --abort / reset --hard) removes them and a retry appends once
		local rowsOk, rowsErr = pcall(function()
			local detail = lifecycle.prov().raftDetail(raft.id, nil)
			for _, item in movedItems do
				lifecycle.append(item.dir, item.id, "delivered", actor, detail)
			end
		end)
		if not rowsOk then
			rollback()
			fail(`a delivered row could not be written (rolled back): {rowsErr}`)
		end
		raft = move(raft, "done")
		table.insert(movedItems, raft)
		for _, item in movedItems do
			local check = `{item.dir}/check.sh`
			if fs.isFile(check) then
				local text = fs.readFile(check)
				local rewritten = pathsLib.rewrite(text, doneDirs)
				if rewritten ~= text then
					fs.writeFile(check, rewritten)
					sh.git({ "add", check })
				end
			end
		end
		-- finish already wrote each layer's watch from that layer's own files. Capturing again, from the
		-- merge, would give every ticket the whole stack: a finish commit's subject is not an Issue: trailer.
		local curSurface = surfaceAt(mergedOnto)
		local skipGate = testedSurface ~= nil and curSurface ~= nil and curSurface == testedSurface
		if skipGate then
			print(stack.doneSkipGate(landing.id, attempt))
		elseif gateLib.doneGate(process.env) == "promoted" then
			print("done: inside a spec run, so the gate is skipped; checking the promoted specs")
			if #promoted > 0 then
				print("\n=== promoted acceptance specs: type check + meta + spec-isolation + run")
				if not promotedChecksAll(raft, promoted, true) then
					rollback()
					fail(
						"promoted acceptance specs fail in tests/acceptance (rolled back); fix and retry done"
							.. stack.restackHint(landing.id)
					)
				end
			end
		else
			print("\n=== affected gate on the done tree")
			local gateOk: boolean
			if stack.doneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) then
				gateOk = sh.stream("bash", { "z-nile/check.sh", "--affected", "--base", forkBase })
			else
				gateOk = sh.stream("bash", { "z-nile/check.sh", "--affected" })
			end
			if not gateOk then
				rollback()
				sh.exitIfNotStarted()
				fail(
					"the affected gate fails on the done tree (rolled back); fix and retry done"
						.. stack.restackHint(landing.id)
				)
			end
		end
		if not skipGate and curSurface ~= nil then
			testedSurface = curSurface
		end
		if fs.isFile(FOCUS_FILE) then
			fs.removeFile(FOCUS_FILE)
		end
		local doneTracePath = `{store.dirFor("raft", "done", raft.id, raft.root)}/trace.md`
		local reading =
			sessionread.running(nil, require("./modelcmd").agySession(require("./modelcmd").envNow()))
		local committed, commitErr = pcall(function()
			attemptRows = recordAndCommit(
				raft,
				stack.bindMessage(raft.id, bindIds, verdict :: string, doneTracePath),
				{},
				nil,
				true,
				"deliver",
				nil,
				nil,
				reading,
				lostRows
			)
		end)
		if not committed then
			rollback()
			fail(`binding commit failed (rolled back): {commitErr}`)
		end
		bound = true
		-- Remember each pull request's base, retarget it to main, and put that base back if the push fails.
		-- GitHub marks a pull request merged when its head is reachable from its base; base main does that
		-- once the binding commit is on main. Retargeting first and then failing the push would leave the
		-- pull request pointing at main while main does not have the commit.
		local retargeted: { { number: string, base: string, layer: string } } = {}
		local lostBases: { string } = {}
		local function restoreBases()
			local unrestored: { string } = {}
			for _, row in retargeted do
				if row.base ~= "main" then
					local back = sh.run("gh", { "pr", "edit", row.number, "--base", row.base })
					if not back.ok then
						table.insert(unrestored, row.layer)
						table.insert(lostBases, `gh pr edit {row.number} --base {row.base}`)
					end
				end
			end
			return unrestored
		end
		if onGitHub() then
			for _, layer in layers do
				local listed = sh.run("gh", {
					"pr",
					"list",
					"--head",
					layer.name,
					"--state",
					"open",
					"--json",
					"number",
					"-q",
					".[0].number",
				})
				local number = if listed.ok then sh.trim(listed.stdout) else ""
				if number ~= "" and number ~= "null" then
					local viewed = sh.run("gh", {
						"pr",
						"view",
						number,
						"--json",
						"baseRefName",
						"-q",
						".baseRefName",
					})
					local oldBase = if viewed.ok then sh.trim(viewed.stdout) else ""
					if oldBase == "" then
						rollback()
						fail(`could not read the pull request base for {layer.name} (rolled back)`)
					end
					local edited = sh.run("gh", { "pr", "edit", number, "--base", "main" })
					if not edited.ok then
						local unrestored = restoreBases()
						rollback()
						local extra = if #unrestored > 0
							then `; could not put back {table.concat(unrestored, ", ")}`
							else ""
						fail(`could not retarget the pull request for {layer.name} (rolled back){extra}`)
					end
					table.insert(retargeted, { number = number, base = oldBase, layer = layer.name })
				end
			end
		end
		if hasOrigin() then
			-- HEAD is detached, so the destination has to be a full ref. This is the binding commit on main.
			local pushed = sh.run("git", { "push", "--quiet", "origin", "HEAD:refs/heads/main" })
			if not pushed.ok then
				sh.run("git", { "fetch", "--quiet", "origin" })
				local now = layergit.shaOf("origin/main") or mergedOnto
				if now == sh.git({ "rev-parse", "HEAD" }) then
					-- the push reached origin and reported failure (the connection dropped after it): it landed
					print(stack.donePushLanded(landing.id))
				else
					local unrestored = restoreBases()
					rollback()
					local extra = if #unrestored > 0
						then `; could not put back {table.concat(unrestored, ", ")}`
						else ""
					local next = stack.doneRetry(now ~= mergedOnto, attempt, #unrestored == 0)
					if next == "again" then
						lostRows = attemptRows
						local nextSurface = surfaceAt(now)
						if testedSurface ~= nil and nextSurface ~= nil and nextSurface == testedSurface then
							print(stack.doneAgainSkip(landing.id, attempt + 1))
						else
							print(stack.doneAgain(landing.id, attempt + 1))
						end
						continue
					elseif next == "lost" then
						fail(stack.doneLost(landing.id, lostBases))
					elseif next == "moved" then
						fail(stack.doneMoved(landing.id))
					end
					fail(
						`could not push the binding commit to main (rolled back){extra}: {sh.trim(
							pushed.stderr
						)}`
					)
				end
			end
		end
		break
	end
	if sh.run("git", { "branch", "-f", "main", "HEAD" }).ok then
		sh.git({ "switch", "--quiet", "main" })
	else
		-- main is checked out in the main checkout. Fast-forward that checkout; this one stays on the commit.
		local root = mainRoot()
		local before = sh.git({ "-C", root, "rev-parse", "HEAD" })
		local pulled = sh.run("git", { "-C", root, "pull", "--ff-only", "--quiet" })
		if pulled.ok then
			sweepStale(root, before, sh.git({ "-C", root, "rev-parse", "HEAD" }))
		else
			stdio.ewrite(
				`landed on origin/main, but pulling the main checkout failed: {sh.trim(pulled.stderr)}\n`
			)
		end
	end
	require("./liveemit").emit(
		"landed",
		{ raft = raft.id, project = require("./liveemit").projectOf(raft.root) }
	)
	require("./workerlive").releaseUnit(raft.id, "done")
	print(`landed {raft.id}`)
end

-- The parsed lessons of a loaded tree; a lesson that fails to parse is left out and named on stderr.
local function parsedLessons(tree: lessonsLib.Tree): { lessonsLib.Lesson }
	local ids = {}
	for id in tree.lessons do
		table.insert(ids, id)
	end
	table.sort(ids)
	local out = {}
	for _, id in ids do
		local l, err = lessonsLib.parse(id, tree.lessons[id])
		if l then
			table.insert(out, l)
		else
			stdio.ewrite(`warning: {err}\n`)
		end
	end
	return out
end

local LESSONS_USAGE = "usage: ./zn lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--full] [<word>...]\n"
	.. "       ./zn lessons --tags | --check | --graduate | --check-review <review.md> | --uncovered [<id>...] | --unattributed [<id>...]"

-- `skills [--check]` (c0115): one relative link in .claude/skills per skill folder. --check only reads (the gate
-- runs it); without it the links are written, so it refuses in the main checkout like every other writer.
function cmd.skills(pos: { string }, opts: { [string]: { string } })
	for k in opts do
		if k ~= "--check" then
			fail(`usage: ./zn skills [--check] (unknown option {k})`)
		end
	end
	if #pos > 0 then
		fail("usage: ./zn skills [--check]")
	end
	if opts["--check"] then
		local count, planProblems, parityProblems = skillsLib.checkRoot(".")
		if #planProblems > 0 then
			fail(table.concat(planProblems, "\n"))
		end
		if #parityProblems > 0 then
			fail(table.concat(parityProblems, "\n") .. "\nrun ./zn skills in a worktree to fix the links")
		end
		print(`skills: {count} skills, one link each, .agents/skills.json ok`)
		return
	end
	local found, present = skillsLib.load(".")
	local list, problems = skillsLib.plan(found)
	if #problems > 0 then
		fail(table.concat(problems, "\n"))
	end
	refuseInMainCheckout("skills")
	-- a linked .claude/.agents or directory at .agents/skills.json refuses before modifying anything
	local parents = skillsLib.linkedParents(".")
	if #parents > 0 then
		fail(table.concat(parents, "\n"))
	end
	local _, manifestErr = skillsLib.readAgentsManifest(".")
	if manifestErr ~= nil then
		fail(manifestErr)
	end
	local done, refused = skillsLib.apply(".", list, present)
	if #refused > 0 then
		fail(table.concat(refused, "\n"))
	end
	local folders: { skillsLib.Folder } = {}
	for _, f in found do
		table.insert(folders, f.folder)
	end
	local agentsDone, agentsRefused = skillsLib.applyAgents(".", folders)
	if #agentsRefused > 0 then
		fail(table.concat(agentsRefused, "\n"))
	end
	for _, line in done do
		print(line)
	end
	for _, line in agentsDone do
		print(line)
	end
	print(`skills: {#list} skills linked`)
end

-- `lessons`: list, show, search, validate and report harvest coverage (c0111). Read-only. Usage errors exit 2.
function cmd.lessons(pos: { string }, opts: { [string]: { string } })
	local function usage(why: string): never
		stdio.ewrite(`{why}\n{LESSONS_USAGE}\n`)
		return process.exit(2)
	end
	local KNOWN = {
		["--skill"] = true,
		["--when"] = true,
		["--tag"] = true,
		["--full"] = true,
		["--tags"] = true,
		["--check"] = true,
		["--graduate"] = true,
		["--uncovered"] = true,
		["--unattributed"] = true,
		["--check-review"] = true,
	}
	local n = 0
	for k, values in opts do
		if not KNOWN[k] then
			usage(`unknown option {k}`)
		end
		for _, v in values do
			if v == "" then
				usage(`{k} needs a value`)
			end
		end
		n += 1
	end
	local modes = 0
	for _, k in { "--tags", "--check", "--graduate", "--uncovered", "--unattributed", "--check-review" } do
		if opts[k] then
			modes += 1
		end
	end
	if modes > 0 and (n > 1 or (not opts["--uncovered"] and not opts["--unattributed"] and #pos > 0)) then
		usage(
			"--tags, --check, --graduate, --check-review, --uncovered and --unattributed take no other option"
		)
	end
	local when = opts["--when"] and opts["--when"][1]
	if opts["--when"] and (#opts["--when"] > 1 or (when ~= "design" and when ~= "build")) then
		usage("--when is design or build")
	end
	local tree = lessonsLib.load(".")
	local sources = lessonsLib.sources(tree.items)
	if opts["--check"] then
		local problems = lessonsLib.check(tree)
		if #problems > 0 then
			print(table.concat(problems, "\n"))
			process.exit(1)
		end
		local lessonCount, entries = 0, 0
		for _ in tree.lessons do
			lessonCount += 1
		end
		for _, item in tree.items do
			if item.harvest then
				local e = lessonsLib.parseHarvest(item.id, item.harvest)
				entries += #e
			end
		end
		print(`lessons: {lessonCount} lessons, {entries} harvest entries, ok`)
		return
	end
	if opts["--check-review"] then
		-- c0136: the step lines of one review file, wherever it is (an interactive reviewer's file, a dispatcher's state
		-- folder, a stream reviewer's text a lead holds): read-only, before the file is committed and never edited
		local path = opts["--check-review"][1]
		if not fs.isFile(path) then
			usage(`{path}: no such file`)
		end
		local stem = string.match(path, "([^/]+)%.md$") or ""
		local text = fs.readFile(path)
		local out: { string } = {}
		for _, p in lessonsLib.checkNewReview(stem, text, tree.skills) do
			table.insert(out, `{path} {p}`)
		end
		if #out > 0 then
			print(table.concat(out, "\n"))
			process.exit(1)
		end
		print(`{path}: step lines ok`)
		return
	end
	if opts["--uncovered"] or opts["--unattributed"] then
		local items = tree.items
		if #pos > 0 then
			items = {}
			for _, id in pos do
				local found = false
				for _, item in tree.items do
					if item.id == id then
						table.insert(items, item)
						found = true
					end
				end
				if not found and tree.found[id] then
					print(`{id}: no reviews`)
				elseif not found then
					usage(`{id}: no such item`)
				end
			end
		end
		local gaps = if opts["--uncovered"]
			then lessonsLib.uncovered(items)
			else lessonsLib.unattributed(items)
		if #gaps > 0 then
			print(table.concat(gaps, "\n"))
			process.exit(1)
		end
		print(
			if opts["--uncovered"]
				then "harvest: every finding is covered"
				else "harvest: every entry names its step"
		)
		return
	end
	local all = parsedLessons(tree)
	if opts["--graduate"] then
		-- c0455: the lessons cited by 5 or more different items, most first (a `from:` key adds nothing)
		local rows = lessonsLib.graduate(all, sources)
		if #rows == 0 then
			print("(none)")
			return
		end
		for _, row in rows do
			print(`- {row.lesson.id} ({row.lesson.when}, {row.items} items): {row.lesson.check}`)
		end
		return
	end
	if opts["--tags"] then
		local counts: { [string]: number } = {}
		for _, l in all do
			for _, tag in l.tags do
				counts[tag] = (counts[tag] or 0) + 1
			end
		end
		local tags = {}
		for tag in counts do
			table.insert(tags, tag)
		end
		table.sort(tags, function(a, b)
			if counts[a] ~= counts[b] then
				return counts[a] > counts[b]
			end
			return a < b
		end)
		for _, tag in tags do
			print(`{tag} {counts[tag]}`)
		end
		return
	end
	local chosen = lessonsLib.select(all, sources, {
		skills = opts["--skill"],
		when = when :: any,
		tags = opts["--tag"],
		words = pos,
	})
	if not opts["--full"] then
		stdio.write(lessonsLib.index(chosen, sources))
		return
	end
	for i, l in chosen do
		if i > 1 then
			print("")
		end
		local src = table.clone(sources[l.id] or {})
		if l.from then
			table.insert(src, l.from)
		end
		print(`== {lessonsLib.folderOf(tree, l.skill)}/lessons/{l.slug}.md`)
		print(`sources: {if #src > 0 then table.concat(src, ", ") else "none"}`)
		stdio.write(tree.lessons[l.id])
	end
	if #chosen == 0 then
		print("(none)")
	end
end

-- The project whose current root is `root`, from the working tree's registry; nil when none is.
local function projectOfRoot(root: string): string?
	local ok, reg = pcall(projects.load, ".")
	if not ok then
		return nil
	end
	local p = projects.projectOf(reg :: projects.Registry, root)
	return p and p.name
end

-- The raft's project's architecture map (c0120, c0489, f0490): the path, not the text. A project without one gets a line saying so.
local function architectureOf(raft: store.Item): string
	local home = homeOf(raft)
	local path = inHome(home, "architecture.md")
	local label = projectOfRoot(raft.root) or (if home == "." then raft.root else home)
	return if fs.isFile(path)
		then `Read \`{path}\` before you change a dependency.`
		else `({label} has no architecture.md: this project has none)`
end

-- The SKILL.md files a raft's prompt names (c0115, c0184): skills.inlined over the skills found. The prompt
-- gives the path and when to read it; it pastes none of the text.
local function namedSkills(project: string?): { string }
	return skillsLib.inlined((skillsLib.plan((skillsLib.load(".")))), project)
end

local SKILL_WHEN: { [string]: string } = {
	["zz-execute"] = "Read it first and follow it step by step. It is the protocol.",
	["zz-rules"] = "Read it before creating, moving, committing or finishing tracked work.",
	["zz-arch"] = "Read it before designing or writing tooling code.",
	["zz-test"] = "Read it before writing a spec or running the gate.",
	["zz-review"] = "Read it before the adversarial review, and give it to the reviewer.",
}

local function skillLine(path: string): string
	local name = string.match(path, "([^/]+)/SKILL%.md$") or path
	local when = SKILL_WHEN[name]
	if not when then
		if string.match(name, "%-arch$") then
			when = "Read it before designing or writing that project's code."
		elseif string.match(name, "%-test$") then
			when = "Read it before writing that project's specs."
		else
			when = "Read it before the work it governs."
		end
	end
	return `- \`{path}\` — {when}`
end

-- One `## ` section of a raft document, without the heading. Missing sections are named, not invented.
local function raftSection(text: string, heading: string): string
	local hay = "\n" .. text
	local mark = "\n## " .. heading
	local s = string.find(hay, mark, 1, true)
	if not s then
		return `(no ## {heading} section)`
	end
	local body = s + #mark
	local nxt = string.find(hay, "\n## ", body, true)
	local chunk = if nxt then string.sub(hay, body, nxt - 1) else string.sub(hay, body)
	return (string.gsub(chunk, "^%s*(.-)%s*$", "%1"))
end

-- The execution prompt of a raft: theme, order and interfaces inline; every other file named by path.
local function renderPrompt(raft: store.Item): string
	local ids = {}
	local issues = {}
	for _, m in store.members(raft.id) do
		table.insert(ids, m.id)
		local issueTitle = store.readFront(m.doc).title or m.id
		local acc = `{m.dir}/acceptance`
		local accNote = if fs.isDir(acc) then `, acceptance \`{acc}/\`` else ""
		table.insert(
			issues,
			`- {m.id} {issueTitle}: document \`{m.doc}\`, checks \`{m.dir}/check.sh\`{accNote}`
		)
	end
	local project = projectOfRoot(raft.root)
	local skills = {}
	for _, path in namedSkills(project) do
		table.insert(skills, skillLine(path))
	end
	local plan, _, planError = workstreamPlan(raft)
	local planText = if planError then `plan unavailable: {planError}\nparallel: no` else plan
	local raftDoc = fs.readFile(raft.doc)
	local text = render(`{TEMPLATES}/prompt.md`, {
		RAFT_ID = raft.id,
		RAFT_TITLE = store.readFront(raft.doc).title or raft.slug,
		RAFT_TYPE = store.typeOf(raft),
		ISSUE_IDS = table.concat(ids, ", "),
		ISSUES = table.concat(issues, "\n"),
		SKILLS = table.concat(skills, "\n"),
		ARCHITECTURE = architectureOf(raft),
		ARCHITECTURE_PATH = inHome(homeOf(raft), "architecture.md"),
		RAFT_DOC = raft.doc,
		RAFT_CHECK = `{raft.dir}/check.sh`,
		THEME = raftSection(raftDoc, "Theme"),
		ORDER = raftSection(raftDoc, "Order & dependencies"),
		INTERFACES = raftSection(raftDoc, "Whole-raft design"),
		WORKSTREAMS = planText,
		PROJECT = project or raft.root,
	})
	for _, m in store.members(raft.id) do
		if store.readFront(m.doc).design ~= "ready" then
			stdio.ewrite(`warning: {m.id} is not design: ready\n`)
		end
	end
	return text
end

-- A readied raft's prompt, beside it in its project's active/ folder of the main checkout (ignored there, c0114).
local function promptPath(root: string, raftId: string): string
	return `{mainRoot()}/{root}/rafts/active/{raftId}/prompt.md`
end

-- The reader of a readied raft's prompt.md (the z-code skill's input). The decision is made from origin/main's
-- tree, never from the local store; nothing is written.
function cmd.prompt(pos: { string }, opts: { [string]: { string } })
	local id = pos[1]
	if not id or #pos > 1 or not string.match(id, "^R%d%d%d%d$") then
		fail("prompt takes a raft id (an issue's raft: ./zn find <id>)")
	end
	local notReadied = `{id} is not readied: run /z-ready {id} (./zn ready {id}) in the main checkout`
	if not hasOrigin() then
		fail(notReadied)
	end
	sh.git({ "fetch", "--quiet", "origin", "main" })
	local readTree, files = originTree()
	local theirs = if readTree then docPath(files, id) else nil
	local shown = if theirs then sh.run("git", { "show", `origin/main:{theirs}` }) else nil
	if
		not (
			shown
			and shown.ok
			and stateOfPath(theirs :: string) == "active"
			and statusLib.effective(frontOf(shown.stdout), "active") == "active"
		)
	then
		fail(notReadied)
	end
	local path = promptPath(select(3, publish.itemPath(theirs :: string)) :: string, id)
	if not fs.isFile(path) then
		fail(`no prompt for {id}: run ./zn ready {id} in the main checkout to regenerate it`)
	end
	if opts["--path"] then
		print(path)
	else
		stdio.write(fs.readFile(path))
	end
end

-- The guards of the commands that publish from the main checkout (`ready`, `stop`): it is the main checkout, the repo
-- has an origin, `main` is checked out and clean.
local function mainCheckoutGuards(name: string)
	if not inMainCheckout() then
		fail(`{name} runs in the main checkout`)
	end
	if not publishing() then
		fail(`{name} needs an origin remote`)
	end
	local branch = sh.git({ "branch", "--show-current" })
	if branch ~= "main" then
		fail(`the main checkout is on {if branch == "" then "a detached HEAD" else branch}, not main`)
	end
	local dirty = sh.git({ "status", "--porcelain" })
	if dirty ~= "" then
		fail(`the main checkout is not clean: {dirty}`)
	end
end

-- Fast-forwards the main checkout to origin/main and sweeps the item folders that fast-forward moved. A string is
-- the failure. It does not rebuild the board (`./zn board`).
local function pullMain(): string?
	local before = sh.git({ "rev-parse", "HEAD" })
	sh.git({ "fetch", "--quiet", "origin", "main" })
	local r = sh.run("git", { "pull", "--ff-only", "--quiet" })
	if not r.ok then
		return sh.trim(r.stderr .. r.stdout)
	end
	sweepStale(mainRoot(), before, sh.git({ "rev-parse", "HEAD" }))
	return nil
end

-- A controlling terminal. Lune's own stdin is not a tty even when `./zn` was started on one (a child
-- cannot inherit it), so this opens /dev/tty. `./zn` also refuses when its own stdin is not a terminal.
local function stdinIsTerminal(): boolean
	local r = process.exec("perl", {
		"-e",
		"open(my $f, q{<}, q{/dev/tty}) or exit 1; exit(-t $f ? 0 : 1)",
	})
	return r.ok
end

local function contractDirty(paths: { string }): string?
	local args = { "status", "--porcelain", "--" }
	for _, path in paths do
		table.insert(args, path)
	end
	local out = sh.git(args)
	local line = string.match(out, "^([^\n]+)")
	if not line or line == "" then
		return nil
	end
	return line
end

-- `approve <issue-id>` records the contract hash in the issue's approval.md and makes it count in the same command
-- (c0369): it finds the place (the worktree of the issue's prep branch, the worktree it runs in, or origin/main through
-- a detached worktree of its own), records there, and publishes approval.md to origin/main or pushes the branch.
-- `--publish` only retries a recorded approval. `--check` reads: it says whether the latest row still matches, and
-- which part changed.
function cmd.approve(pos: { string }, opts: { [string]: { string } })
	-- f0423: the walkthrough forms (a raft, --walk, no scope, --queue, --ruling, --apply); a bare issue id is the old form
	-- (required here, not at the top: this file is at Luau's limit of 200 locals in one scope)
	local approvewalk = require("./approvewalk")
	local walkCtx = {
		fail = fail,
		terminal = stdinIsTerminal,
		hasOrigin = hasOrigin,
		worktrees = worktrees,
		projectRoot = function(): string?
			return listedRoot(opts)
		end,
		-- f0437: the themes facts carry the approval counts of the queue just made, so they are made again with it (main checkout only)
		refreshThemes = function(root: string)
			if inMainCheckout() then
				local themewrite = require("./themewrite")
				themewrite.refresh(
					root,
					board.collect(nil, root),
					sh.git({ "-C", root, "rev-parse", "--short", "HEAD" })
				)
			end
		end,
		refuseStale = refuseStale,
		pullMain = pullMain,
		publishing = publishing,
	}
	local handled = approvewalk.run(pos, opts, walkCtx)
	if handled then
		return
	end
	local ownerApply = opts["--owner-apply"] ~= nil
	local wantHash: string? = if opts["--hash"] then sh.trim(opts["--hash"][1]) else nil
	local ownerRun: string? = if opts["--run"] then sh.trim(opts["--run"][1]) else nil
	local function failApprove(msg: string): never
		if ownerApply then
			stdio.ewrite(msg .. "\n")
			process.exit(3)
		end
		return fail(msg)
	end
	for k in opts do
		if
			k ~= "--check"
			and k ~= "--publish"
			and k ~= "--owner-apply"
			and k ~= "--hash"
			and k ~= "--run"
		then
			fail(`usage: approve <issue-id> [--check|--publish] (unknown option {k})`)
		end
	end
	if #pos ~= 1 or (opts["--check"] and (opts["--publish"] or ownerApply)) then
		fail("usage: approve <issue-id> [--check|--publish]")
	end
	local id = pos[1]
	local onlyCheck = opts["--check"] ~= nil
	if not onlyCheck then
		if ownerApply then
			approvewalk.refuseOwnerEnv(walkCtx, "approve", id, `./zn approve {id}`)
		else
			local dispatched = process.env.ZN_DISPATCH
			if dispatched and dispatched ~= "" then
				fail(
					`{id}: approve is refused while ZN_DISPATCH is set. Run ./zn approve {id} yourself, in a terminal.`
				)
			end
			local agentenv = require("./agentenv") -- (a local here: the file is at the limit of top-level locals)
			local marker = agentenv.firstSet(process.env :: any, agentenv.MARKERS)
			if marker then
				fail(approvewalk.markerRefusal(`{id}: `, marker))
			end
			local session = process.env.ZN_APPROVE_SESSION
			if session and session ~= "" then
				fail(
					`{id}: approve is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records an approval. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply {session} in a terminal.`
				)
			end
			if not stdinIsTerminal() then
				fail(
					`{id}: approve is refused without a terminal on stdin. Run ./zn approve {id} yourself, in a terminal.`
				)
			end
		end
	end
	-- c0369 review 001 F3: a raft id is refused for what it is before placement, which looks only for issues and would
	-- otherwise say there is nothing to approve; the shape is enough, since a prep's design is unknown to this checkout
	if string.match(id, "^R%d+$") then
		fail(`approve takes an issue ({id} is a raft)`)
	end
	-- c0369: the command finds the design itself. It acts in the worktree of the issue's prep branch (prep-<slug>) or the
	-- worktree it runs in, when that holds a design of its own, or, for a design that is on origin/main, in a detached
	-- worktree of origin/main it makes and removes. ZN_APPROVE_IN names the checkout a placed run acts in; it skips
	-- placement only: every refusal above has already run in this process, and the main checkout is still refused.
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local publishOnly = opts["--publish"] ~= nil
	if not onlyCheck and hasOrigin() and process.env.ZN_APPROVE_IN ~= top then
		if ownerApply then
			sh.run("git", { "fetch", "-q", "origin" })
		else
			sh.run("git", { "fetch", "-q", "origin", "main" })
		end
		local places = require("./approveplace")
		local trees = worktrees()
		local root = trees[1].path
		-- a name ./zn worktree cannot make, so no person's worktree is ever in the way
		local scratch = `{root}/.worktree/.approve-{id}`
		local detached = false
		local listed = false
		for _, w in trees do
			if w.path == scratch then
				listed, detached = true, w.branch == nil
			end
		end
		local mainCopy, seen = places.load(id, top, scratch, trees)
		-- f0465: mark any copy whose approval predates a rework so approveplace.choose doesn't skip re-approval
		if mainCopy and mainCopy.active and not ownerApply then
			sh.run("git", { "fetch", "-q", "origin" })
		end
		local rwEntriesPlace = f0399.readOriginRework(id, "origin/main")
		if #rwEntriesPlace > 0 then
			local sendbackPlace = require("./sendback")
			local layerState: "backlog" | "unfinished" | "finished" = "backlog"
			local finishPid: string? = nil
			if mainCopy and mainCopy.active and mainCopy.raft then
				layerState, finishPid = layergit.layerReworkState(mainCopy.raft, id)
			end
			local function markReworked(c: places.Copy?)
				if not c then
					return
				end
				local st = sendbackPlace.state(
					rwEntriesPlace,
					c.ready,
					c.hash or "",
					if c.active then layerState else "backlog",
					if c.active then finishPid else nil,
					c.approvalWhen
				)
				if st.since ~= nil or st.open then
					c.reworked = true
				end
			end
			markReworked(mainCopy)
			for _, w in seen do
				markReworked(w.copy)
			end
		end
		local choice, refusal = places.choose(id, mainCopy, seen, publishOnly)
		if not choice then
			if ownerApply and mainCopy and not mainCopy.ready then
				failApprove(`{id}: cannot approve draft design ({refusal or "not design: ready"})`)
			end
			failApprove(refusal :: string)
		end
		local chosen = choice :: places.Choice
		if chosen.kind == "approved" then
			if ownerApply then
				failApprove(`{id}: already approved on origin/main`)
			end
			print(`{id} is already approved on origin/main`)
			return
		end
		if chosen.kind == "pushed" then
			if ownerApply then
				failApprove(`{id}: already approved in {chosen.name}`)
			end
			-- an issue in active/: its approval is on the raft's pushed top layer and lands with the raft
			if mainCopy and mainCopy.active then
				print(`{id} is approved in {chosen.name}: it lands with {mainCopy.raft or "its raft"}`)
				return
			end
			local older = if mainCopy
					and mainCopy.ready
					and mainCopy.state ~= "holds"
				then "; origin/main's older design stays unapproved: that pull request replaces it"
				else ""
			print(`{id} is approved in {chosen.name}: it counts when its pull request merges{older}`)
			return
		end
		local target = chosen.path or scratch
		if chosen.kind == "main" then
			local sha = sh.git({ "rev-parse", "origin/main" })
			if not listed then
				if fs.isDir(scratch) or fs.isFile(scratch) then
					fail(
						`{id}: {scratch} is in the way and is not a worktree: remove it, then ./zn approve {id}`
					)
				end
				sh.git({ "worktree", "add", "-q", "--detach", scratch, sha })
				detached = true
			else
				local dirty = sh.run("git", { "-C", scratch, "status", "--porcelain" })
				if not detached or not dirty.ok or sh.trim(dirty.stdout) ~= "" then
					fail(
						`{id}: {scratch} is in the way (a worktree on a branch, or with changes): remove it, then ./zn approve {id}`
					)
				end
				sh.git({ "-C", scratch, "checkout", "-q", "--detach", sha })
			end
		end
		print(`{id}: {if chosen.record then "approving in" else "publishing from"} {chosen.name}`)
		if target ~= top then
			local args = { "run", `{top}/z-nile/engine/main`, "--", "approve", id }
			if ownerApply then
				table.insert(args, "--owner-apply")
				if wantHash then
					table.insert(args, "--hash")
					table.insert(args, wantHash)
				end
				if ownerRun and ownerRun ~= "" then
					table.insert(args, "--run")
					table.insert(args, ownerRun)
				end
			end
			if not chosen.record then
				table.insert(args, "--publish")
			end
			local childEnv: { [string]: string } = {
				ZN_TOP = target,
				ZN_CWD = "",
				ZN_APPROVE_IN = target,
			}
			if ownerRun and ownerRun ~= "" then
				childEnv.ZN_APPROVE_RUN = ownerRun
			end
			local ran = process.exec("lune", args, {
				cwd = target,
				env = childEnv,
				stdio = "inherit",
			})
			if target == scratch and detached then
				sh.run("git", { "worktree", "remove", "--force", scratch })
			end
			if ran.ok and ownerApply then
				if chosen.kind == "main" and inMainCheckout() then
					local pullErr = pullMain()
					if pullErr then
						fail(`{id}: cannot fast-forward main checkout: {pullErr}`)
					end
				end
				approvewalk.afterOwnerApprove(
					root,
					id,
					ownerRun,
					os.date("!%Y-%m-%dT%H:%M:%SZ") :: string,
					walkCtx
				)
			end
			process.exit(ran.code)
		end
		publishOnly = not chosen.record
	end
	if not onlyCheck then
		refuseInMainCheckout("approve")
	end
	local foundItem = store.find(id)
	if not foundItem then
		failApprove(`{id}: issue not found in {top}`)
	end
	local item = foundItem :: store.Item
	if item.kind ~= "issue" then
		fail(`approve takes an issue ({id} is a {item.kind})`)
	end
	if not onlyCheck and item.state == "done" then
		failApprove(`{id}: done issue cannot be approved`)
	end
	local where = if process.env.ZN_APPROVE_IN == top
			and string.match(top, "/%.worktree/%.approve%-[^/]+$")
		then "a worktree of origin/main"
		else top
	-- Makes a recorded approval count: published to origin/main when the design there is the one approved, otherwise
	-- pushed on its branch, where the prep pull request carries it.
	local function count()
		local function notYet(reason: string)
			fail(
				`{id}: approved in {where}, but it does not count yet: {reason}. Retry: ./zn approve {id} --publish`
			)
		end
		local function pushBranch()
			local branch = sh.run("git", { "symbolic-ref", "--short", "-q", "HEAD" })
			if not branch.ok or sh.trim(branch.stdout) == "" then
				notYet(`{top} is on no branch, so there is nothing to push`)
			end
			local name = sh.trim(branch.stdout)
			-- a raft's layer branch: pushed (never forced), so the layer stays finished for ./zn done (approval.md is a
			-- post-finish path) and the approval lands with the raft (the user's ruling of 2026-11-17, f0399's rule)
			local layer = stack.parse(name)
			if layer then
				local layerPush = sh.run("git", { "push", "-q", "origin", `HEAD:refs/heads/{name}` })
				if not layerPush.ok then
					notYet(`git push origin {name} failed: {sh.trim(layerPush.stderr)}`)
				end
				print(`It lands with {layer.raft}: pushed to {name}, nothing to publish.`)
				return
			end
			-- only the prep branch, or a branch already on origin, is pushed: no branch is created on origin for a prototype
			local known = sh.run("git", { "rev-parse", "-q", "--verify", `refs/remotes/origin/{name}` })
			if name ~= `prep-{item.slug}` and not known.ok then
				print(
					`{id}: approved in {where}; {name} is not on origin, so nothing is pushed: it counts when this design reaches origin/main`
				)
				return
			end
			-- never forced: a branch that moved on origin refuses, and the record stays for the retry
			local pushed = sh.run("git", { "push", "-q", "origin", `HEAD:refs/heads/{name}` })
			if not pushed.ok then
				notYet(`git push origin {name} failed: {sh.trim(pushed.stderr)}`)
			end
			print(`pushed {name}: the approval counts when its pull request merges`)
		end
		local path = approval.file(item)
		-- an issue in active/ is approved on its raft's top layer and lands with the raft: never published to main. The
		-- top layer is pushed by its own name, whatever the raft's worktree has checked out (c0369 design review 004 F1)
		if item.state == "active" then
			local raftId = store.readFront(item.doc).raft or ""
			local layers = layergit.layersOf(raftId)
			local topLayer = layers[#layers]
			if not topLayer then
				fail(`{id} is active in {raftId}, which has no layer: nothing to push`)
			end
			local name = (topLayer :: stack.Layer).name
			local onHere = sh.run("git", { "rev-parse", "-q", "--verify", `refs/heads/{name}` })
			local ref = if onHere.ok then `refs/heads/{name}` else `refs/remotes/origin/{name}`
			if not sh.run("git", { "cat-file", "-e", `{ref}:{path}` }).ok then
				fail(`{id} has no approval on {name}. Run ./zn approve {id} first.`)
			end
			-- f0465: refuse pushing a pre-rework approval past an open or newer rework
			local appShown = sh.run("git", { "show", `{ref}:{path}` })
			if appShown.ok then
				local sendbackPub = require("./sendback")
				local rwPub = f0399.reworkStateFor(item, sendbackPub.lastApprovalWhen(appShown.stdout))
				if rwPub.open then
					fail(`{id}: rework W{rwPub.openEntry.n} ({rwPub.openEntry.stage}) is still open`)
				end
				if rwPub.since ~= nil then
					fail(`{id}: reworked since approval (W{rwPub.since}). Run ./zn approve {id} again.`)
				end
			end
			if not publishing() then
				notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
			end
			-- never forced: a top layer that moved on origin refuses, and the record stays for the retry; a top layer
			-- that is only on origin is already pushed
			if onHere.ok then
				local pushed =
					sh.run("git", { "push", "-q", "origin", `refs/heads/{name}:refs/heads/{name}` })
				if not pushed.ok then
					notYet(`git push origin {name} failed: {sh.trim(pushed.stderr)}`)
				end
			end
			print(`It lands with {raftId}: pushed to {name}, nothing to publish.`)
			return
		end
		if not fs.isFile(path) then
			fail(`{id} has no approval in {where}. Run ./zn approve {id} first.`)
		end
		-- with publishing off nothing leaves this machine: the record stays, and the command says so and fails, so
		-- the worktree that holds it is kept for the retry
		if not publishing() then
			notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
		end
		local localText = fs.readFile(path)
		local function show(rel: string): string?
			local got = sh.run("git", { "show", `origin/main:{rel}` })
			return if got.ok then got.stdout else nil
		end
		local doc = show(item.doc)
		-- a draft on origin/main is not the design that was approved, whatever its text
		if not doc or frontOf(doc).design ~= "ready" then
			pushBranch()
			return
		end
		local checkRel = `{item.dir}/check.sh`
		local check = show(checkRel) or ""
		local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", item.dir })
		local folder: { [string]: string } = {}
		if listed.ok then
			local prefix = item.dir .. "/"
			for relPath in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
				if string.sub(relPath, 1, #prefix) == prefix then
					local rel = string.sub(relPath, #prefix + 1)
					local body = show(relPath)
					if body then
						folder[rel] = body
					end
				end
			end
		end
		local promoted: { [string]: string } = {}
		local readycheck = require("./readycheck")
		local anySpec = false
		for rel in folder do
			if string.match(rel, "^acceptance/.+%.spec%.luau$") then
				anySpec = true
			end
		end
		if not anySpec then
			local dest = projects.promotedDir(projects.load("."), item.root, item.id)
			local listedPromoted =
				sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", dest })
			if listedPromoted.ok then
				local prefix = dest .. "/"
				for relPath in string.gmatch(listedPromoted.stdout .. "\n", "([^\n]*)\n") do
					if
						string.sub(relPath, 1, #prefix) == prefix and string.match(relPath, "%.spec%.luau$")
					then
						local body = show(relPath)
						if body then
							promoted[string.sub(relPath, #prefix + 1)] = body
						end
					end
				end
			end
		end
		local specs = readycheck.specs(folder, promoted)
		local parts, err = contract.build(doc :: string, check, specs, folder[f0399.lib.FILE])
		if not parts then
			fail(`{id}: {err}`)
		end
		local problem = approval.reasonOf(id, path, parts :: contract.Parts, localText, true)
		if problem then
			-- the approval is not of main's design: it is of this branch's own, which its pull request carries
			local mine = approval.refusal(".", item, true)
			if mine then
				fail(mine)
			end
			pushBranch()
			return
		end
		-- origin/main's file with this approval's row appended, never the worktree's file: a row main has is never lost
		local mineRows = contract.parse(localText) or {}
		local newest = mineRows[#mineRows]
		-- the same row already last on main: a retry of a publish that landed
		local function landed(text: string?): boolean
			local rows: { contract.Row } = (if text then contract.parse(text) else nil) or {}
			local last = rows[#rows]
			return newest ~= nil
				and last ~= nil
				and last.when == newest.when
				and last.who == newest.who
				and last.hash == newest.hash
		end
		if not newest or landed(show(path)) then
			print(`{id} is already approved on origin/main`)
			return
		end
		-- f0465: refuse publishing a pre-rework approval row past a rework on origin/main
		local rwPubBack = f0399.reworkStateFor(item, (newest :: contract.Row).when)
		if rwPubBack.open then
			failApprove(`{id}: rework W{rwPubBack.openEntry.n} ({rwPubBack.openEntry.stage}) is still open`)
		end
		if rwPubBack.since ~= nil then
			failApprove(`{id}: reworked since approval (W{rwPubBack.since}). Run ./zn approve {id} again.`)
		end
		refuseStale()
		-- built from origin/main's file as each attempt reads it, so a row another machine appended meanwhile is kept
		local result = published(publish.commit(".", function(_paths, read, _roots, _counter)
			local current = read(path)
			if ownerApply and current and not contract.parse(current) then
				return `{id}: {path} on origin/main does not parse`
			end
			if landed(current) then
				return {}
			end
			local rows: { contract.Row } = (if current then contract.parse(current) else nil) or {}
			table.insert(rows, newest :: contract.Row)
			return { { path = path, content = contract.render(rows) } }
		end, `tracker: approve {id}`))
		if not result.ok then
			notYet(result.reason or "the publish failed")
		end
		print(`published {id} to origin/main: it counts now`)
	end
	if publishOnly then
		if ownerApply then
			local docTextPub = fs.readFile(item.doc)
			if closing.closedDoc(docTextPub) then
				failApprove(`{id}: closed issue cannot be approved`)
			end
			local partsPub, pathsPub, cErrPub = approval.collect(".", item)
			if not partsPub then
				failApprove(`{id}: {cErrPub or "cannot build contract"}`)
			end
			local dirtyPub = contractDirty(pathsPub)
			if dirtyPub then
				failApprove(`{id}: commit the contract first ({dirtyPub}), then ./zn approve {id}`)
			end
			if wantHash ~= nil then
				local liveHashPub = contract.hash(partsPub :: contract.Parts)
				if liveHashPub ~= wantHash then
					failApprove(
						`{id}: contract hash mismatch (page showed {wantHash}, live is {liveHashPub})`
					)
				end
			end
		end
		count()
		if ownerApply and process.env.ZN_APPROVE_IN ~= top then
			approvewalk.afterOwnerApprove(
				mainRoot(),
				id,
				ownerRun,
				os.date("!%Y-%m-%dT%H:%M:%SZ") :: string,
				walkCtx
			)
		end
		return
	end
	if onlyCheck then
		local found, err = approval.verdict(".", item)
		if not found then
			fail(`{id}: {err}`)
		end
		local verdict: approval.Verdict = found :: approval.Verdict
		if verdict.state == "none" then
			fail(`{id} has no approval`)
		end
		if verdict.state == "bad" then
			fail(`{id}: {approval.file(item)} does not parse: {verdict.err}`)
		end
		if verdict.state == "changed" then
			fail(
				`{id}'s contract changed since approval: {table.concat(verdict.changed, ", ")}. Run ./zn approve {id} again.`
			)
		end
		local row = verdict.row :: contract.Row
		local rwCheck = f0399.reworkStateFor(item, row.when)
		if rwCheck.open then
			fail(`{id}: rework W{rwCheck.openEntry.n} ({rwCheck.openEntry.stage}) is still open`)
		end
		if rwCheck.since ~= nil then
			fail(`{id}: reworked since approval (W{rwCheck.since}). Run ./zn approve {id} again.`)
		end
		print(`{id} approved {row.hash} at {row.when} by {row.who}`)
		return
	end
	local docText = fs.readFile(item.doc)
	if closing.closedDoc(docText) then
		failApprove(`{id}: closed issue cannot be approved`)
	end
	local front = store.frontOf(docText)
	if front.design ~= "ready" then
		failApprove(`{id} is not design: ready (draft)`)
	end
	-- f0399: a Guessed bullet is not waiting: approving is the person's ruling on every guess the hash covers
	local pending = openlist.waiting(docText)
	if #pending > 0 then
		failApprove(
			`{id} has an unruled open-list bullet ({table.concat(pending, ", ")}): rule each under ## Open to the human, then ./zn approve {id}`
		)
	end
	local unnamed = f0399.guessedGap(item)
	if unnamed then
		failApprove(unnamed)
	end
	if hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "origin" })
	end
	local kept = { "origin/main" }
	local onBranch = sh.git({ "branch", "--show-current" })
	if onBranch ~= "" then
		table.insert(kept, `origin/{onBranch}`)
	end
	local dropped = f0399.guessesKept(item, kept)
	if dropped then
		failApprove(dropped)
	end
	local check = `{item.dir}/check.sh`
	if not fs.isFile(check) then
		failApprove(`{id} has no check.sh`)
	end
	local named = sh.run("git", { "config", "--get", "user.name" })
	local who = if named.ok then contract.who(sh.trim(named.stdout)) else ""
	if who == "" then
		fail("approve needs a git identity (git config user.name)")
	end
	-- f0423: an approval the walkthrough's --apply records says so in its `who`
	local walkRun = ownerRun or process.env.ZN_APPROVE_RUN
	if walkRun and walkRun ~= "" then
		if not require("./approverun").validRun(walkRun) then
			fail(`{id}: ZN_APPROVE_RUN is not a run id (YYYYMMDDTHHMMSSZ-xxxx)`)
		end
		who = `{who} (walkthrough {walkRun})`
	end
	local collectedParts, paths, collectErr = approval.collect(".", item)
	if collectErr or not collectedParts then
		failApprove(`{id}: {collectErr or "cannot build contract"}`)
	end
	local dirty = contractDirty(paths)
	if dirty then
		failApprove(`{id}: commit the contract first ({dirty}), then ./zn approve {id}`)
	end
	if wantHash ~= nil then
		local liveHash = contract.hash(collectedParts :: contract.Parts)
		if liveHash ~= wantHash then
			failApprove(`{id}: contract hash mismatch (page showed {wantHash}, live is {liveHash})`)
		end
	end
	-- c0369 review 003 F6: a run never records on a detached HEAD (a rebase in progress, an executor's restack) in
	-- someone's worktree, whether it was placed there or acts where it was run (review 001 F1: the in-process run took
	-- no such check and recorded a commit nothing could push); the command's own worktree of origin/main is detached by
	-- design, and a repository with no origin records in place as before
	if hasOrigin() and where ~= "a worktree of origin/main" then
		local branch = sh.run("git", { "symbolic-ref", "--short", "-q", "HEAD" })
		if not branch.ok or sh.trim(branch.stdout) == "" then
			failApprove(
				`{id}: {top} is on no branch (a rebase or another operation may be in progress): nothing recorded`
			)
		end
	end
	-- an issue in active/ is recorded only on its raft's top layer with a clean tree (the user's ruling of 2026-11-17,
	-- f0399's rule); the refusal names the branch, never a directory
	if item.state == "active" then
		local raftId = front.raft or ""
		local layers = layergit.layersOf(raftId)
		local topLayer = layers[#layers]
		local topName = if topLayer then topLayer.name else `{raftId}'s top layer`
		local on = sh.run("git", { "symbolic-ref", "--short", "-q", "HEAD" })
		local branch = if on.ok then sh.trim(on.stdout) else ""
		local onName = if branch ~= "" then branch else "no branch"
		if not topLayer or branch ~= topName then
			failApprove(
				`{id} is active in {raftId}: run ./zn approve {id} on {topName}, its top layer; the raft's worktree is on {onName}`
			)
		end
		local status = sh.run("git", { "status", "--porcelain" })
		if not status.ok or sh.trim(status.stdout) ~= "" then
			failApprove(
				`{id} is active in {raftId}: {where} has uncommitted changes; commit them, then ./zn approve {id}`
			)
		end
	end
	-- c0369 review 003 F3: origin/main's approval.md that does not parse is replaced in the command's own worktree of
	-- origin/main (its rows cannot be read, so none is lost); anywhere else (and in --owner-apply) it is still refused
	local current = approval.file(item)
	if
		not ownerApply
		and where == "a worktree of origin/main"
		and fs.isFile(current)
		and not contract.parse(fs.readFile(current))
	then
		print(`{id}: origin/main's {current} does not parse: this approval replaces it`)
		fs.removeFile(current)
	end
	local sendbackApp = require("./sendback")
	local rwEntriesRec = if hasOrigin() then f0399.readOriginRework(id, "origin/main") else {}
	if #rwEntriesRec > 0 then
		local curAppWhen =
			sendbackApp.lastApprovalWhen(if fs.isFile(current) then fs.readFile(current) else nil)
		local rwRec = f0399.reworkStateFor(item, curAppWhen)
		if rwRec.open then
			failApprove(
				`{id}: rework W{rwRec.openEntry.n} ({rwRec.openEntry.stage}) is still open: finish the rework before approving`
			)
		end
	end
	local latestRwWhen: string? = if #rwEntriesRec > 0 then rwEntriesRec[#rwEntriesRec].when else nil
	local when = sendbackApp.afterIso(os.date("!%Y-%m-%dT%H:%M:%SZ") :: string, latestRwWhen)
	local text, aerr = approval.append(".", item, who, when)
	if not text then
		failApprove(`{id}: {aerr}`)
	end
	local path = approval.file(item)
	sh.writeReplacing(path, text :: string)
	sh.git({ "add", "--", path })
	sh.git({ "commit", "-q", "-m", `tracker: approve {id}`, "--", path })
	local rows = contract.parse(text :: string)
	local hash = if rows then rows[#rows].hash else ""
	require("./liveemit").emit("approved", { unit = id, raft = front.raft })
	print(`approved {id} {hash} in {where}`)
	if hasOrigin() then
		count()
	end
	if ownerApply and process.env.ZN_APPROVE_IN ~= top then
		approvewalk.afterOwnerApprove(mainRoot(), id, ownerRun, when, walkCtx)
	end
end

-- `rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons` (f0465):
-- sends an issue back to idea, design or code stage by publishing a rework.md entry to origin/main (human terminal only).
function cmd.rework(pos: { string }, opts: { [string]: { string } })
	local usage =
		'usage: rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons'
	local REWORK_OPTS: { [string]: boolean } = {
		["--stage"] = true,
		["--guess"] = true,
		["--note"] = true,
		["--note-stdin"] = true,
		["--hash"] = true,
		["--owner-apply"] = true,
		["--lesson"] = true,
		["--ask"] = true,
		["--into"] = true,
		["--lessons"] = true,
		["--help"] = true,
	}
	for k in opts do
		if not REWORK_OPTS[k] then
			fail(`{usage} (unknown option {k})`)
		end
	end
	if opts["--help"] then
		print(usage)
		return
	end
	if opts["--lessons"] then
		fail("rework: --lessons is not built yet (f0423)")
	end
	local ownerApply = opts["--owner-apply"] ~= nil
	local function failConflict(msg: string): never
		if ownerApply then
			stdio.ewrite(msg .. "\n")
			process.exit(3)
		end
		return fail(msg)
	end
	local id = pos[1] or ""
	local hint = if id ~= ""
		then `./zn rework {id} --stage idea|design|code --note "..."`
		else `./zn rework <issue-id> --stage idea|design|code --note "..."`
	local walkCtx = {
		fail = fail,
		terminal = stdinIsTerminal,
		hasOrigin = hasOrigin,
		worktrees = worktrees,
		projectRoot = function(): string?
			return nil
		end,
	}
	if ownerApply then
		require("./approvewalk").refuseOwnerEnv(walkCtx, "rework", id, hint)
	else
		require("./approvewalk").refuseAgentFor(walkCtx, "rework", id, hint)
	end
	if #pos ~= 1 or not store.isIssueId(id) then
		fail(usage)
	end
	local stage = if opts["--stage"] then sh.trim(opts["--stage"][1]) else ""
	if stage ~= "idea" and stage ~= "design" and stage ~= "code" then
		fail(`{id}: --stage must be idea, design, or code (got "{stage}")`)
	end
	local note = if opts["--note-stdin"]
		then sh.trim((string.gsub(stdio.readToEnd(), "[\r\n]+", " ")))
		elseif opts["--note"] then sh.trim(opts["--note"][1])
		else ""
	if note == "" then
		fail(`{id}: --note must be non-empty`)
	end
	local wantHash: string? = if opts["--hash"] then sh.trim(opts["--hash"][1]) else nil
	if wantHash ~= nil and not string.match(wantHash, "^" .. string.rep("[0-9a-f]", 64) .. "$") then
		fail(`{id}: --hash must be a 64-character lowercase hex digest`)
	end
	local guess = if opts["--guess"] then sh.trim(opts["--guess"][1]) else "none"
	if guess == "" then
		guess = "none"
	end
	if guess ~= "none" and not string.match(guess, "^G[1-9]%d*$") then
		fail(`{id}: --guess must be G<n> or none (got "{guess}")`)
	end
	local rawLesson = if opts["--lesson"] then sh.trim(opts["--lesson"][1]) else ""
	local rawAsk = if opts["--ask"] then sh.trim(opts["--ask"][1]) else ""
	local rawInto = if opts["--into"] then sh.trim(opts["--into"][1]) else ""
	local lesson: string? = if rawLesson ~= "" then rawLesson else nil
	local ask: string? = if rawAsk ~= "" then rawAsk else nil
	local into: string? = if rawInto ~= "" then rawInto else nil
	if (lesson ~= nil) ~= (ask ~= nil) then
		fail(`{id}: --lesson and --ask must be given together`)
	end
	if ask and not string.find(ask, "?", 1, true) then
		fail(`{id}: --ask must contain a question mark (?)`)
	end
	if into and not lesson then
		fail(`{id}: --into requires --lesson and --ask`)
	end
	local walkRun: string? = process.env.ZN_APPROVE_RUN
	if walkRun == "" then
		walkRun = nil
	end
	if walkRun and not require("./approverun").validRun(walkRun) then
		fail(`{id}: ZN_APPROVE_RUN is not a run id (YYYYMMDDTHHMMSSZ-xxxx)`)
	end
	if not publishing() then
		fail("rework needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	end
	sh.run("git", { "fetch", "-q", "origin" })
	local reg, regErr = projects.at("origin/main")
	if not reg then
		fail(`{id}: cannot read projects at origin/main: {regErr}`)
	end
	local roots = projects.roots(reg :: projects.Registry)
	local itemDir: string? = nil
	local itemRoot: string? = nil
	local itemState: store.State? = nil
	for _, r in roots do
		for _, st in { "active", "backlog", "done" } :: { store.State } do
			local d = store.dirFor("issue", st, id, r)
			if sh.run("git", { "cat-file", "-e", `origin/main:{d}/{id}.md` }).ok then
				itemDir, itemRoot, itemState = d, r, st
				break
			end
		end
		if itemDir then
			break
		end
	end
	if not itemDir or not itemRoot or not itemState then
		failConflict(`{id} is not an issue on origin/main`)
	end
	if itemState == "done" then
		failConflict(`{id} is done on origin/main: cannot rework a done issue`)
	end
	local originDoc = sh.git({ "show", `origin/main:{itemDir}/{id}.md` })
	if closing.closedDoc(originDoc) then
		failConflict(`{id} is closed (won't do) on origin/main: cannot rework a closed issue`)
	end
	local originFront = frontOf(originDoc)
	local raftId = originFront.raft or ""
	local sendback = require("./sendback")

	-- Read guesses.md from origin/main and (when active) the raft's top layer, plus any layer approval timestamp
	local originGuessRes = sh.run("git", { "show", `origin/main:{itemDir}/{f0399.lib.FILE}` })
	local originGuessText: string? = if originGuessRes.ok then originGuessRes.stdout else nil
	local layerGuessText: string? = nil
	local layerAppWhen: string? = nil
	local topLayerName: string? = nil
	if itemState == "active" and raftId ~= "" then
		local layers = layergit.layersOf(raftId)
		local topLayer = layers[#layers]
		if topLayer then
			topLayerName = topLayer.name
			local tip = layergit.layerTip(topLayer)
			if tip then
				local lg = sh.run("git", { "show", `{tip}:{itemDir}/{f0399.lib.FILE}` })
				if lg.ok then
					layerGuessText = lg.stdout
				end
				local la = sh.run("git", { "show", `{tip}:{itemDir}/{contract.FILE}` })
				if la.ok then
					layerAppWhen = sendback.lastApprovalWhen(la.stdout)
				end
			end
		end
	end
	-- Resolve the ticket's waiting place (prep-<slug>, active raft worktree, or origin/main) when --owner-apply or --hash is used
	local function originHashAt(dirPath: string): string?
		local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", dirPath })
		local checkPaths: { string } = {}
		if listed.ok then
			for p in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
				if p ~= "" then
					table.insert(checkPaths, p)
				end
			end
		end
		local function readOrigin(p: string): string?
			local s = sh.run("git", { "show", `origin/main:{p}` })
			return if s.ok then s.stdout else nil
		end
		local liveParts = f0399.treeParts(id, dirPath, checkPaths, readOrigin)
		return if liveParts then contract.hash(liveParts :: contract.Parts) else nil
	end

	local preCheckOriginHash = originHashAt(itemDir :: string)
	local placePath: string? = nil
	local placeGuessText: string? = nil
	local placeHash: string? = preCheckOriginHash
	if ownerApply or wantHash ~= nil then
		local places = require("./approveplace")
		local trees = worktrees()
		local topDir = sh.git({ "rev-parse", "--show-toplevel" })
		local scratch = `{trees[1].path}/.worktree/.approve-{id}`
		local mainCopy, seen = places.load(id, topDir, scratch, trees)
		local rwEntriesPlace = f0399.readOriginRework(id, "origin/main")
		if #rwEntriesPlace > 0 then
			local lState: "backlog" | "unfinished" | "finished" = "backlog"
			local fPid: string? = nil
			if mainCopy and mainCopy.active and mainCopy.raft then
				lState, fPid = layergit.layerReworkState(mainCopy.raft, id)
			end
			local function markRw(c: places.Copy?)
				if not c then
					return
				end
				local st = sendback.state(
					rwEntriesPlace,
					c.ready,
					c.hash or "",
					if c.active then lState else "backlog",
					if c.active then fPid else nil,
					c.approvalWhen
				)
				if st.since ~= nil or st.open then
					c.reworked = true
				end
			end
			markRw(mainCopy)
			for _, w in seen do
				markRw(w.copy)
			end
		end
		local choice = places.choose(id, mainCopy, seen, false)
		if choice then
			local ch = choice :: places.Choice
			if (ch.kind == "worktree" or ch.kind == "pushed") and ch.path then
				placePath = ch.path
			end
		else
			for _, w in seen do
				if (itemState == "active" and w.copy.active) or (itemState == "backlog" and w.copy.ready) then
					placePath = w.path
					break
				end
			end
		end
		if placePath ~= nil then
			local wt = placePath :: string
			local wtItem: store.Item = {
				id = id,
				kind = "issue",
				state = itemState :: store.State,
				root = itemRoot :: string,
				dir = itemDir :: string,
				doc = `{itemDir}/{id}.md`,
				slug = originFront.slug or id,
			}
			local wtParts, wtPaths, wtErr = approval.collect(wt, wtItem)
			if not wtParts then
				failConflict(`{id}: cannot build contract hash in {wt}: {wtErr or "unknown"}`)
			end
			local stArgs = { "-C", wt, "status", "--porcelain", "--" }
			for _, p in wtPaths do
				table.insert(stArgs, p)
			end
			local dirtyWt = sh.run("git", stArgs)
			if not dirtyWt.ok or sh.trim(dirtyWt.stdout) ~= "" then
				failConflict(`{id}: contract files have uncommitted changes in {wt}`)
			end
			placeHash = contract.hash(wtParts :: contract.Parts)
			local wtGuessPath = `{wt}/{itemDir}/{f0399.lib.FILE}`
			if fs.isFile(wtGuessPath) then
				placeGuessText = fs.readFile(wtGuessPath)
			end
		else
			placeGuessText = originGuessText
		end
	end

	if guess ~= "none" then
		if
			not (
				f0399.lib.has(placeGuessText, guess)
				or f0399.lib.has(originGuessText, guess)
				or f0399.lib.has(layerGuessText, guess)
			)
		then
			fail(`{id}: guess {guess} is not in guesses.md`)
		end
	end
	local layerOnlyGuess = guess ~= "none" and not f0399.lib.has(originGuessText, guess)

	if wantHash ~= nil then
		-- Verify live contract hash against the chosen place BEFORE stopping any active raft or mutating anything.
		if not placeHash then
			failConflict(`{id}: cannot build live contract hash`)
		end
		if placeHash ~= wantHash then
			failConflict(`{id}: contract hash mismatch (expected {wantHash}, live {placeHash})`)
		end
	end
	local codeRejected: string? = nil
	local postStopOriginHash: string? = nil
	if stage == "code" then
		if itemState ~= "active" or raftId == "" then
			failConflict(`{id}: code rework requires an active issue with a finished layer`)
		end
		local pid = layergit.finishPatchId(raftId, id)
		if not pid then
			failConflict(
				`{id}: has no finished layer in {raftId} (run ./zn finish {id} first, or rework at design/idea stage)`
			)
		end
		codeRejected = `patch {pid}`
	else
		if itemState == "active" then
			if raftId == "" then
				fail(`{id} is active on origin/main with no raft: stop it first`)
			end
			if not inMainCheckout() then
				fail(
					`{id} is active in {raftId}: run ./zn rework {id} --stage {stage} from the main checkout, or run ./zn stop {raftId} first`
				)
			end
			cmd.stop({ raftId })
			postStopOriginHash = originHashAt(store.dirFor("issue", "backlog", id, itemRoot :: string))
			if layerOnlyGuess and topLayerName then
				local slug = originFront.slug or id
				print(
					`Note: {guess} was recorded on layer branch {topLayerName}; carry {guess} into guesses.md during prep-{slug}.`
				)
			end
		end
	end

	local chosenN = 0
	refuseStale()
	local r = published(publish.commit(".", function(paths, read, _roots, _counter)
		local doc = docPath(paths, id)
		local curDoc = doc and read(doc)
		if not doc or not curDoc then
			return `{id} is not on origin/main`
		end
		local stNow = stateOfPath(doc)
		if stNow == "done" then
			return `{id} is done on origin/main: cannot rework a done issue`
		end
		if closing.closedDoc(curDoc) then
			return `{id} is closed (won't do) on origin/main: cannot rework a closed issue`
		end
		if stage == "code" and (stNow :: string) ~= "active" then
			return `{id} is {stNow} on origin/main: code rework requires an active issue`
		end
		if stage ~= "code" and (stNow :: string) ~= "backlog" then
			return `{id} is {stNow} on origin/main: {stage} rework requires a backlog issue`
		end
		local curDir = string.sub(doc, 1, #doc - #id - 4)
		local existingRw = read(`{curDir}/{sendback.FILE}`)
		local existingApp = read(`{curDir}/{contract.FILE}`)
		local afterWhen = sendback.lastApprovalWhen(existingApp)
		if layerAppWhen and (not afterWhen or layerAppWhen > afterWhen) then
			afterWhen = layerAppWhen
		end
		if existingRw then
			local prev, perr = sendback.parse(existingRw)
			if not prev then
				return `{id}: {sendback.FILE} does not parse: {perr}`
			end
			if #prev > 0 then
				local lastRw = prev[#prev].when
				if not afterWhen or lastRw > afterWhen then
					afterWhen = lastRw
				end
			end
		end
		local rejected = codeRejected
		if not rejected then
			local parts = f0399.treeParts(id, curDir, paths, read)
			if not parts then
				return `{id}: cannot build contract hash on origin/main`
			end
			local liveHash = contract.hash(parts)
			local expectedOriginHash = if itemState == "active"
				then postStopOriginHash
				elseif placePath ~= nil then preCheckOriginHash
				else wantHash
			if wantHash ~= nil and expectedOriginHash ~= nil and liveHash ~= expectedOriginHash then
				return `{id}: contract hash mismatch`
			end
			-- Record the rejected ready contract hash from prep-<slug> when prep-<slug> held the waiting design,
			-- so sendback.entryOpen blocks that prep-<slug> contract until edited.
			rejected = if placePath ~= nil
					and itemState ~= "active"
					and wantHash ~= nil
				then wantHash
				else liveHash
		end
		local when = sendback.afterIso(os.date("!%Y-%m-%dT%H:%M:%SZ") :: string, afterWhen)
		local newRw, n, aerr = sendback.append(existingRw, {
			stage = stage :: "idea" | "design" | "code",
			when = when,
			guess = guess,
			rejected = rejected :: string,
			owner = note,
			lesson = lesson,
			ask = ask,
			into = into,
			run = walkRun,
		})
		if not newRw or not n then
			return `{id}: {aerr or "cannot build rework.md"}`
		end
		chosenN = n
		local changes: { publish.Change } = {
			{ path = `{curDir}/{sendback.FILE}`, content = newRw },
		}
		if stage == "idea" or stage == "design" then
			local f = frontOf(curDoc)
			local updated = withFront(curDoc, "design", "draft")
			if statusLib.effective(f, "backlog") ~= "preparing" then
				updated = withFront(updated, "status", stamp("new"))
			end
			table.insert(changes, { path = doc, content = updated })
		end
		return changes
	end, function()
		return `tracker: rework {id} {stage} W{chosenN}`
	end))
	if not r.ok then
		local reason = r.reason or `rework {id}: publish failed`
		if ownerApply and string.find(reason, "hash mismatch", 1, true) then
			failConflict(reason)
		end
		fail(reason)
	end
	if inMainCheckout() then
		local pullErr = pullMain()
		if pullErr and ownerApply then
			fail(`rework {id}: cannot fast-forward main checkout: {pullErr}`)
		end
		if ownerApply then
			local repoMain = mainRoot()
			pcall(function()
				require("./approvewalk").refreshAll(repoMain)
			end)
			pcall(function()
				local themewrite = require("./themewrite")
				themewrite.refresh(
					repoMain,
					board.collect(nil, repoMain),
					sh.git({ "-C", repoMain, "rev-parse", "--short", "HEAD" })
				)
			end)
			pcall(function()
				local lc = require("./livecall")
				lc.poke("approvals", "")
				lc.poke("themes", "")
			end)
		end
	end
	print(`reworked {id} at {stage} stage (W{chosenN})`)
end

-- `guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text>` (f0399): one more line in
-- the issue's guesses.md in this worktree. It commits nothing: the guess rides with the work it belongs to.
function cmd.guess(pos: { string }, opts: { [string]: { string } })
	local usage = "usage: guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text>"
	for k in opts do
		if k ~= "--step" and k ~= "--open" and k ~= "--chose" and k ~= "--why" then
			fail(`{usage} (unknown option {k})`)
		end
	end
	if #pos ~= 1 then
		fail(usage)
	end
	refuseInMainCheckout("guess")
	local id = pos[1]
	local item = if store.isIssueId(id) then store.find(id) else nil
	if not item then
		fail(`{id} is not an issue in this checkout`)
	end
	local issue = item :: store.Item
	if issue.state == "done" then
		fail(`{id} is done: nothing left to guess`)
	end
	local function value(name: string): string
		local got = opts[name]
		return if got then got[#got] else ""
	end
	local path = `{issue.dir}/{f0399.lib.FILE}`
	local was = if fs.isFile(path) then fs.readFile(path) else nil
	local day = os.date("!%Y-%m-%d") :: string
	local text, problem =
		f0399.lib.append(was, value("--step"), day, value("--open"), value("--chose"), value("--why"))
	if not text then
		fail(`guess: {problem}`)
	end
	sh.writeReplacing(path, text :: string)
	local list = f0399.lib.parse(text :: string) :: { any }
	print(`{list[#list].id} recorded for {id}: commit it with your work`)
end

-- `guesses <issue-id|R-id> [--check]` (f0399, read-only): each issue's guesses as written, under a head line with
-- its approval state in this checkout. `--check` only says whether every guesses.md parses.
function cmd.guesses(pos: { string }, opts: { [string]: { string } })
	for k in opts do
		if k ~= "--check" then
			fail(`usage: guesses <issue-id|R-id> [--check] (unknown option {k})`)
		end
	end
	if #pos ~= 1 then
		fail("usage: guesses <issue-id|R-id> [--check]")
	end
	local target = store.get(pos[1])
	local issues: { store.Item } = if target.kind == "raft"
		then layergit.orderedMembers(target)
		else { target }
	local bad = false
	for _, issue in issues do
		local path = `{issue.dir}/{f0399.lib.FILE}`
		local text = if fs.isFile(path) then fs.readFile(path) else nil
		local list, problem = {} :: { any }, nil :: string?
		if text then
			local parsed, perr = f0399.lib.parse(text)
			list, problem = parsed or {}, perr
		end
		if opts["--check"] then
			if problem then
				stdio.ewrite(
					`{if process.env.ZN_ABSOLUTE_PATHS == "1" then callerPath(path) else path}: {problem}\n`
				)
				bad = true
			end
			continue
		end
		local state = "not approved"
		if problem then
			state = `unreadable ({problem})`
		else
			local found = approval.verdict(".", issue)
			if found and found.state == "holds" then
				state = "approved"
			elseif found and found.state == "changed" then
				state = `changed since approval ({table.concat(found.changed, ", ")})`
			end
		end
		print(`{issue.id}: {#list} guesses, {state}`)
		if text and not problem then
			for line in string.gmatch(text, "[^\n]+") do
				if string.sub(line, 1, 2) == "- " then
					print(line)
				end
			end
		end
	end
	if bad then
		process.exit(1)
	end
end

-- f0399, `ready <R> --on <D>`: the members of the active raft D that R may be built on, or the refusal.
function f0399.readyOnMembers(raft: store.Item, members: { store.Item }, onId: string): { string }
	local base = store.find(onId)
	if
		not base
		or base.state ~= "active"
		or statusLib.effective(store.readFront(base.doc), base.state) ~= "active"
	then
		fail(`--on {onId}: {onId} is not an active raft`)
	end
	local baseIssues = layergit.orderedMembers(base :: store.Item)
	local inBase: { [string]: boolean } = {}
	for _, b in baseIssues do
		inBase[b.id] = true
	end
	local isMember: { [string]: boolean } = {}
	for _, m in members do
		isMember[m.id] = true
	end
	local any = false
	local stray: string? = nil
	for _, m in members do
		for _, dep in store.idList(store.readFront(m.doc).depends_on) do
			if isMember[dep] then
				continue
			end
			if inBase[dep] then
				any = true
			else
				local found = store.find(dep)
				if not (found and found.state == "done") and not stray then
					stray =
						`--on {onId}: {m.id} depends on {dep}, which is not done and not in {onId} (a raft is built on one raft)`
				end
			end
		end
	end
	if not any then
		fail(`--on {onId}: nothing in {raft.id} depends on {onId}`)
	end
	if stray then
		fail(stray)
	end
	if hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "origin" })
	end
	local have: { [number]: stack.Layer } = {}
	for _, layer in layergit.layersOf(onId) do
		have[layer.position] = layer
	end
	local below = (layergit.layerOneBase(onId, if have[1] then layergit.layerTip(have[1]) else nil))
	local ids: { string } = {}
	for i, b in baseIssues do
		local layer = have[i]
		if not layer or layer.issue ~= b.id or not layergit.layerFinished(layer, below) then
			fail(
				`--on {onId}: {onId}'s layer for {b.id} is not finished: {raft.id} can be built on {onId} once every layer of {onId} is finished`
			)
		end
		below = layergit.layerTip(layer) or below
		table.insert(ids, b.id)
	end
	return ids
end

-- `ready <R-id|issue-id>`: claims a prepared raft, moves it and its members to active/ on origin/main (one tracker-only
-- commit, check.sh paths rewritten), pulls the main checkout and writes the ignored prompt.md. On a raft that is
-- already active it only regenerates the prompt.
function cmd.ready(pos: { string }, opts: { [string]: { string } })
	for k in opts do
		if k ~= "--on" then
			fail(`usage: ready <R-id|issue-id> [--on <R-id>] (unknown option {k})`)
		end
	end
	local dispatched = (process.env.ZN_DISPATCH or "") ~= ""
	local onId: string? = if opts["--on"] then opts["--on"][1] else nil
	if onId and dispatched then
		fail("--on is not for ./zn dispatch")
	end
	if onId and not store.isRaftId(onId) then
		fail("usage: ready <R-id|issue-id> [--on <R-id>]")
	end
	local target = store.get(pos[1] or fail("usage: ready <R-id|issue-id> [--on <R-id>]"))
	local raft = target
	-- f0464 (generalising f0420 step 3): any prepared ticket in no raft is readied alone: ready makes its single raft
	-- in the same claim commit. `light: true` stays limited to what `light.luau` accepts; `--on <R>` (outside dispatch)
	-- builds it on the finished raft that delivers its unmet dependencies.
	local singleId: string? = nil
	local lightready = require("./lightready")
	local function singleOf(item: store.Item, onMembers: { string }?): lightready.Check
		-- the one decision (lightready.check), made on origin/main as the walk makes it
		sh.run("git", { "fetch", "-q", "origin", "main" })
		local paths, read = lightready.originView()
		return lightready.check(item.id, paths, read, { onMembers = onMembers, dispatched = dispatched })
	end
	if target.kind == "issue" then
		local raftId = store.readFront(target.doc).raft
		if not raftId or raftId == "" then
			if not onId then
				local check = singleOf(target, nil)
				if check.why then
					fail(`ready: {target.id} has no raft, and ready does not ready it alone: {check.why}`)
				end
			end
			singleId = target.id
		else
			raft = store.get(raftId)
		end
	end
	if raft.kind ~= "raft" and not singleId then
		fail(`{raft.id} is not a raft`)
	end
	mainCheckoutGuards("ready")
	local pulled = pullMain()
	if pulled then
		fail(`ready: cannot fast-forward the main checkout: {pulled}`)
	end
	local readiedNow = false
	if singleId then
		-- judged again on the tree just pulled (after readyOnMembers when --on was given), then published as ONE
		-- tracker-only commit: the raft's folder is created in active/ and the ticket moves beside it, stamped with
		-- the same claim, raft: line written
		local issue = store.get(singleId)
		local onMembers: { string }? = if onId then f0399.readyOnMembers(issue, { issue }, onId) else nil
		local check = singleOf(issue, onMembers)
		if check.why then
			fail(`ready: {issue.id} has no raft, and ready does not ready it alone: {check.why}`)
		end
		local chosen = ""
		local isLight = false
		local claim = claimStamp()
		refuseStale()
		local lr = published(publish.commit(".", function(paths, read, _roots, counter)
			local doc = docPath(paths, issue.id)
			local text = doc and read(doc)
			if not doc or not text then
				return `{issue.id} is not on origin/main`
			end
			local front = frontOf(text)
			-- the one decision ready makes, on the snapshot this publish is built from (lightready.check)
			local verdict =
				lightready.check(issue.id, paths, read, { onMembers = onMembers, dispatched = dispatched })
			if verdict.why then
				return `{issue.id} has no raft, and ready does not ready it alone on origin/main: {verdict.why}`
			end
			isLight = verdict.light == true
			local _, _, root = publish.itemPath(doc)
			local known = idsOf(paths, "raft")
			for _, other in store.all("raft") do
				table.insert(known, other.id)
			end
			local n, raise, err = reserve("raft", known, read, counter)
			if err then
				return err
			end
			chosen = store.formatId("R", n or statusLib.nextNumber(known))
			local dirs = {
				[issue.id] = store.dirFor("issue", "active", issue.id, root :: string),
				[chosen] = store.dirFor("raft", "active", chosen, root :: string),
			}
			local source = string.sub(doc, 1, #doc - #issue.id - 4)
			local changes: { publish.Change } = {}
			for _, p in paths do
				local fid, rel = publish.itemPath(p)
				if not fid or fid ~= issue.id or not rel or source ~= string.sub(p, 1, #p - #rel - 1) then
					continue
				end
				local body = read(p)
				if not body then
					return `cannot read {p} on origin/main`
				end
				if rel == `{fid}.md` then
					body = withFront(withFront(body, "status", claim), "raft", chosen)
				elseif rel == "check.sh" then
					body = pathsLib.rewrite(body, dirs)
				end
				table.insert(changes, { path = `{dirs[fid :: string]}/{rel}`, from = p, content = body })
			end
			local vars = {
				ID = chosen,
				TYPE = front.type or store.typeOf(issue),
				TITLE = front.title or issue.id,
				SLUG = front.slug or issue.id,
				SINGLE = "true",
				ISSUES = issue.id,
				DATE = today(),
				PROJECT = projectNameOf(root :: string),
			}
			local rdoc = withFront(
				withFront(render(`{TEMPLATES}/raft/doc.md`, vars), "status", claim),
				"design",
				"ready"
			)
			if isLight then
				rdoc = withFront(rdoc, "light", "true")
			end
			if front.tributary and front.tributary ~= "" then
				rdoc = withFront(rdoc, "tributary", front.tributary) -- f0420: the single raft carries its ticket's tributary
			end
			local function fill(heading: string, body: string)
				rdoc = string.gsub(rdoc, `(## {heading}\n)<!%-%-.-%-%->`, function(h: string): string
					return h .. body
				end)
			end
			fill(
				"Theme",
				if isLight
					then `The light path: {issue.id} is one easy ticket in no raft, so ready made this single raft for it in its claim commit (f0420). There is no rafting step: the final review is its one review, as for every raft.`
					else `{issue.id} is one ticket in no raft, so ready made this single raft for it in its claim commit (f0464). There is no rafting step: it is built and reviewed as any raft, on its own branch and pull request.`
			)
			fill("Order & dependencies", issue.id)
			table.insert(changes, { path = `{dirs[chosen]}/{chosen}.md`, content = rdoc })
			table.insert(changes, {
				path = `{dirs[chosen]}/check.sh`,
				content = render(`{TEMPLATES}/raft/check.sh`, vars),
				mode = "100755",
			})
			if raise then
				table.insert(changes, raise)
			end
			return changes
		end, function()
			return lightready.claimMessage(chosen, issue.id, {
				dispatched = dispatched,
				on = onId,
				light = isLight,
			})
		end, nil, { lightClaim = true }))
		if not lr.ok then
			fail(`ready: {lr.reason}`)
		end
		local failedLight = pullMain()
		if failedLight then
			fail(
				`readied on origin/main, but pulling the main checkout failed: {failedLight}; run ./zn ready again on the raft it made (it regenerates the prompt)`
			)
		end
		raft = store.get(chosen)
		readiedNow = true
	end
	raft = store.get(raft.id) -- the tree is now origin/main
	local st = statusLib.effective(frontOf(fs.readFile(raft.doc)), raft.state)
	local reissue = raft.state == "active" and st == "active"
	local ids: { string } = {}
	local members = store.members(raft.id)
	for _, m in members do
		table.insert(ids, m.id)
	end
	if not reissue then
		-- d0298: the grouped: record (and its review) is judged before any member's approval, from origin/main (the
		-- tree just pulled), so a member redesigned since grouping is named with both record hashes, what z-raft must
		-- redo, instead of being refused as a stale approval. The carried move below judges it again on the tree it
		-- publishes.
		local function recordRefusal(paths: { string }, read: (string) -> string?): string?
			local readycheck = require("./readycheck")
			local rp = docPath(paths, raft.id)
			local rt = rp and read(rp)
			if not rp or not rt then
				return `{raft.id} is not on origin/main`
			end
			local built: { readycheck.Member } = {}
			for _, m in members do
				local mp = docPath(paths, m.id)
				if mp then
					table.insert(built, {
						id = m.id,
						design = "",
						doc = "",
						deps = {},
						files = treeFolderFiles(paths, read, string.sub(mp, 1, #mp - #m.id - 4)),
						specs = {},
						approval = nil,
						approvalFile = "",
					})
				end
			end
			return readycheck.record(
				raft.id,
				frontOf(rt).grouped,
				built,
				treeFolderFiles(paths, read, string.sub(rp, 1, #rp - #raft.id - 4))
			)
		end
		if raft.state == "backlog" and st == "prepared" then
			local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main" })
			if not listed.ok then
				fail("ready: cannot list origin/main")
			end
			local onOrigin: { string } = {}
			for p in string.gmatch(listed.stdout, "[^\n]+") do
				table.insert(onOrigin, p)
			end
			local early = recordRefusal(onOrigin, function(p: string): string?
				local shown = sh.run("git", { "show", `origin/main:{p}` })
				return if shown.ok then shown.stdout else nil
			end)
			if early then
				fail(`ready: {early}`)
			end
		end
		-- The checks work next makes on origin/main (readycheck.reason; work next judges the record first too, in
		-- workread.blockFor), on the tree just pulled. The publish below judges the record again on the snapshot, so a
		-- redesign that lands between the two is still refused. Neither call here is work next.
		local onMembers: { string }? = nil
		if onId then
			onMembers = f0399.readyOnMembers(raft, members, onId)
		end
		local refused = require("./readyfacts").reason(raft, members, dispatched, onMembers)
		if refused then
			fail(refused)
		end
		-- f0399: how it was readied is recorded where no worktree can edit it, the ready commit's trailers
		local trailers = ""
		if not dispatched then
			trailers = "\n\nLands: approved"
			if onId then
				trailers ..= `\nOn: {onId}`
			end
		end
		local all = { raft.id }
		for _, id in ids do
			table.insert(all, id)
		end
		local r = moveOnOrigin(
			all,
			"active",
			claimStamp(),
			`tracker: ready {raft.id} {store.readFront(raft.doc).title or raft.slug}{trailers}`,
			function(id: string, cur: string): string?
				if not statusLib.canMove(cur, "active") then
					return `{id} is {cur} on origin/main, not prepared`
				end
				return nil
			end,
			-- c0116 (review 002 F1, 004 F1): a member redesigned since z-raft grouped it is never handed out under the
			-- old review; read from the tree being published, so a redesign landing after the pull is seen too
			recordRefusal
		)
		if not r.ok then
			fail(`ready: {r.reason}`)
		end
		local failed = pullMain()
		if failed then
			fail(
				`readied on origin/main, but pulling the main checkout failed: {failed}; fix it and run ready again (it regenerates the prompt)`
			)
		end
		raft = store.get(raft.id)
	end
	local text = renderPrompt(raft)
	local path = promptPath(raft.root, raft.id)
	sh.writeReplacing(path, text)
	local plan, _, planError = workstreamPlan(raft)
	local parallel = if planError then "parallel: no" else string.match(plan, "[^\n]*$") :: string
	if readiedNow or not reissue then
		require("./liveemit").emit(
			"readied",
			{ raft = raft.id, project = require("./liveemit").projectOf(raft.root) }
		)
	end
	print(`{if reissue and not readiedNow then "regenerated" else "readied"} {raft.id}`)
	print(`prompt for {raft.id} ({table.concat(ids, ", ")}): {#text} chars -> {path}`)
	print(parallel)
end

-- `stop <issue>` (R0050 code review 003 F1): gives back one active issue whose raft is retired, missing or empty (a
-- dead raft can't be stopped as a raft): the same published move to the backlog, stamped prepared, check.sh paths
-- rewritten back, that stop gives a member. Its raft: line is left: audit then names `unfold` for it (a backlog
-- issue), which clears it in a rafting PR. An issue whose raft is live is refused: stop the raft.
local function stopIssue(id: string)
	if not store.isIssueId(id) then
		fail(`{id} is neither a raft nor an issue`)
	end
	mainCheckoutGuards("stop")
	local pulled = pullMain()
	if pulled then
		fail(`stop: cannot fast-forward the main checkout: {pulled}`)
	end
	local issue = store.get(id)
	if issue.state ~= "active" then
		fail(`{id} is in {issue.dir} on origin/main: stop <issue> gives back an active issue only`)
	end
	local fm = store.readFront(issue.doc)
	local raftId = fm.raft or ""
	-- the one rule audit uses too (audit.raftHolds, review 004 F1): refused only when stop <R-id> takes it
	local raft = if store.isRaftId(raftId) then store.find(raftId) else nil
	local raftStatus = if raft then store.readFront(raft.doc).status else nil
	if audit.raftHolds(fm, if raft then raft.dir else nil, raftStatus) then
		fail(`{id} is held by its raft {raftId}: use ./zn stop {raftId}`)
	end
	local function stillActive(item: string, now: string): string?
		return if now == "active" then nil else `{item} is {now} on origin/main, not active: nothing to stop`
	end
	local why = if raftId == "" then "no raft" else `raft {raftId} doesn't hold it`
	local r = moveOnOrigin({ id }, "backlog", stamp("prepared"), `tracker: stop {id} ({why})`, stillActive)
	if not r.ok then
		fail(`stop: {r.reason}`)
	end
	local failed = pullMain()
	if failed then
		fail(`stopped on origin/main, but pulling the main checkout failed: {failed}`)
	end
	require("./workerlive").releaseUnit(id, "back")
	print(`gave back {id} ({why}): it is in the backlog, prepared`)
end

-- `stop <R-id>`: gives back a readied raft (moves it and its members to the backlog on origin/main, stamped prepared,
-- check.sh paths rewritten back) or a raft claimed by the legacy `start` (a status-only publish). Removes prompt.md,
-- pulls the main checkout and names the raft's branch and PR, which are left as they are.
function cmd.stop(pos: { string })
	local raftId = pos[1] or fail("usage: stop <R-id> | stop <issue>")
	if not store.isRaftId(raftId) then
		stopIssue(raftId)
		return
	end
	mainCheckoutGuards("stop")
	local pulled = pullMain()
	if pulled then
		fail(`stop: cannot fast-forward the main checkout: {pulled}`)
	end
	local raft = store.get(raftId) -- looked up after the pull: the tree is now origin/main
	local st = statusLib.effective(frontOf(fs.readFile(raft.doc)), raft.state)
	-- Who is given back is decided by the claim, not by membership fields (review 003 F3, the third finding on
	-- membership): `ready` and `start` stamp the raft and every issue they claim with one fresh `active-…` value, so
	-- the claimed set is exactly the issues carrying the raft's own stamp. Neither the issues: list nor a raft: edit
	-- made since can add or drop one. An issue that names the raft but carries another status was never claimed
	-- with it (filed after the claim, say): it is left as it is and named in a warning.
	local claim = frontOf(fs.readFile(raft.doc)).status
	local ids: { string } = {}
	local left: { string } = {}
	local rtitle = store.readFront(raft.doc).title or raft.slug
	local value = stamp("prepared")
	local r: publish.Result
	if not ((raft.state == "active" or raft.state == "backlog") and st == "active") then
		fail(`{raft.id} is {st} in {raft.dir} on origin/main: only a readied or started raft is stopped`)
	end
	if not claim or not string.match(claim, "^active%-") then
		fail(`{raft.id} has no claim stamp on origin/main (status: {claim or "none"}): give it back by hand`)
	end
	for _, issue in store.all("issue") do
		local raw = frontOf(fs.readFile(issue.doc)).status
		-- a done issue of another raft that once carried this value (claims are unique only since R0025) is not ours
		local foreignDone = issue.state == "done" and store.readFront(issue.doc).raft ~= raft.id
		if raw == claim and not foreignDone then
			if issue.state ~= raft.state then
				fail(
					`{issue.id} is in {issue.dir} on origin/main, not beside {raft.id}: stop does not move it back`
				)
			end
			table.insert(ids, issue.id)
		elseif store.readFront(issue.doc).raft == raft.id and issue.state ~= "done" then
			table.insert(left, issue.id)
		end
	end
	local all = { raft.id }
	for _, id in ids do
		table.insert(all, id)
	end
	-- checked again inside the build: an item that left `active` since the pull (merged, done) is never touched
	local function stillActive(id: string, now: string): string?
		return if now == "active" then nil else `{id} is {now} on origin/main, not active: nothing to stop`
	end
	local raised, levelProblem = require("./lightgit").raisedOf(raft)
	if levelProblem then
		fail(`stop: {raft.id}: {levelProblem}: fix the review's Level line before stopping the raft`)
	end
	if raft.state == "active" and raised ~= nil and next(raised) ~= nil then
		-- c0435, c0458: a final review raised tickets. One published move gives the raft back emptied (it holds no ticket
		-- now): each raised ticket gets its risk: raised, design: draft and an empty raft:, and every other member stays
		-- prepared with an empty raft:, so ./zn ready <id> readies it alone (f0464). The raise lives on origin/main,
		-- and a failed publish leaves origin as it was (stop is simply run again).
		local raisedMap = raised :: { [string]: string }
		local ticketStamp = stamp("new")
		local edits: { [string]: { [string]: string } } = { [raft.id] = { issues = "[]" } }
		local released: { string } = {}
		local named: { string } = {}
		for _, id in ids do
			local level = raisedMap[id]
			if level then
				edits[id] = { status = ticketStamp, risk = level, design = "draft", raft = "" }
				table.insert(named, `{id} raised to {level}`)
			else
				edits[id] = { raft = "" }
				table.insert(released, id)
			end
		end
		for ticket in raisedMap do
			if not table.find(ids, ticket) then
				fail(`stop: {raft.id}: a final review raised {ticket}, which was not claimed with the raft`)
			end
		end
		r = moveOnOrigin(
			all,
			"backlog",
			value,
			`tracker: stop {raft.id} {rtitle} ({table.concat(named, ", ")})`,
			stillActive,
			nil,
			edits,
			{ raise = { raft = raft.id, raised = raisedMap, released = released } }
		)
		if r.ok then
			for _, id in ids do
				local level = raisedMap[id]
				if level then
					print(
						`{id} raised to {level}: risk: {level}, design: draft, no raft; z-design takes it from the start{if level
								== "risky"
							then " (a risky ticket needs a design review)"
							else ""}`
					)
				else
					print(`{id} is prepared with no raft: ./zn ready {id} readies it alone`)
				end
			end
		end
	elseif raft.state == "active" then
		r = moveOnOrigin(all, "backlog", value, `tracker: stop {raft.id} {rtitle}`, stillActive)
	else
		-- a legacy start claimed in place (backlog, status active): a status-only give-back, no move
		r = restampOnOrigin(all, value, `tracker: {raft.id} prepared`, stillActive)
	end
	if not r.ok then
		fail(`stop: {r.reason}`)
	end
	if #left > 0 then
		stdio.ewrite(
			`warning: {table.concat(left, ", ")} name {raft.id} but were not claimed with it; left as they are\n`
		)
	end
	local prompt = promptPath(raft.root, raft.id)
	if fs.isFile(prompt) then
		fs.removeFile(prompt)
	end
	require("./workerlive").releaseUnit(raft.id, "back")
	local failed = pullMain()
	if failed then
		fail(`stopped on origin/main, but pulling the main checkout failed: {failed}`)
	end
	if fs.isFile(claimFile(raft.id)) then
		fs.removeFile(claimFile(raft.id))
	end
	sh.run("git", { "fetch", "--quiet", "--prune", "origin" })
	local layers = layergit.layersOf(raft.id)
	local branch = if #layers > 0 then layers[#layers].name else raftBranch(raft)
	local exists = false
	if #layers > 0 then
		exists = true
		local names: { string } = {}
		for _, layer in layers do
			table.insert(names, layer.name)
		end
		branch = table.concat(names, ", ")
	else
		exists = sh.run("git", { "show-ref", "--verify", "--quiet", `refs/heads/{branch}` }).ok
			or sh.run("git", { "show-ref", "--verify", "--quiet", `refs/remotes/origin/{branch}` }).ok
	end
	if exists then
		local pr = "its pull request, if any"
		local head = if #layers > 0 then layers[1].name else branch
		if onGitHub() then
			local g = sh.run(
				"gh",
				{ "pr", "list", "--head", head, "--state", "open", "--json", "url", "-q", ".[0].url" }
			)
			local url = if g.ok then sh.trim(g.stdout) else ""
			if url ~= "" and url ~= "null" then
				pr = `its pull request {url}`
			end
		end
		print(`{branch} and {pr} are left as they are: close or keep them yourself`)
	end
	print(`stopped {raft.id} ({table.concat(ids, ", ")})`)
end

function cmd.salvage(pos: { string }, opts: { [string]: { string } })
	for k in opts do
		if k ~= "--from" then
			fail(`salvage: unknown option {k}`)
		end
	end
	if #pos ~= 1 then
		fail("usage: salvage <R-id> --from <stopped-R-id>")
	end
	local toId = pos[1]
	local fromList = opts["--from"]
	if not fromList or #fromList ~= 1 or fromList[1] == "" then
		fail("usage: salvage <R-id> --from <stopped-R-id>")
	end
	local fromId = fromList[1]
	refuseInMainCheckout("salvage", toId, `./zn salvage {toId} --from {fromId}`)
	local toRaft = store.get(toId)
	require("./salvagecmd").run(toRaft, fromId, {
		fail = fail,
		hasOrigin = hasOrigin,
		runCheck = runCheck,
		openDraftPr = function(
			raft: store.Item,
			members: { store.Item },
			branch: string,
			prBase: string,
			prTitle: string
		)
			pushAndOpenPr(
				raft,
				members,
				branch,
				store.readFront(raft.doc).title or raft.slug,
				true,
				prBase,
				prTitle
			)
		end,
		checkApproval = function(raft: store.Item, issue: store.Item): string?
			if layergit.readyRecord(raft.id).lands then
				local gap = f0399.approvalGap(issue)
				if gap then
					print(
						`note: {issue.id} is not approved ({gap}): {raft.id} will wait for ./zn approve {issue.id} before it lands`
					)
				end
				return nil
			end
			local onMain =
				sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{approval.file(issue)}` }).ok
			return approval.refusal(".", issue, onMain)
		end,
		checkGuesses = function(issue: store.Item, branch: string): string?
			return f0399.guessesKept(issue, { "origin/main", `origin/{branch}` })
		end,
	})
end

local SPEND_PHASES = { "capture", "prep", "design-review", "deliver" }

-- origin/main's issue spend.md blobs, keyed by id, loaded once. nil means this checkout has no
-- origin/main of its own (a sandbox under .cache, or a cwd that is not the git toplevel): metrics
-- then reads only the working tree, and it never fetches.
local originSpend: { [string]: { string } }? = nil
local originBody: { [string]: string } = {}
local originChecked = false

-- One git process for every origin spend.md. A process per issue is what made metrics take half a minute.
local function readBatch(paths: { string })
	if #paths == 0 then
		return
	end
	local names: { string } = {}
	for _, p in paths do
		table.insert(names, `origin/main:{p}`)
	end
	local shown = process.exec("git", { "cat-file", "--batch" }, {
		stdio = { stdin = table.concat(names, "\n") .. "\n" },
	})
	if not shown.ok then
		return
	end
	local text = shown.stdout
	local i, n = 1, 1
	while n <= #paths do
		local nl = string.find(text, "\n", i, true)
		if not nl then
			break
		end
		local header = string.sub(text, i, nl - 1)
		local size = tonumber(string.match(header, " (%d+)$"))
		if not size then
			i = nl + 1
		else
			local startAt = nl + 1
			originBody[paths[n]] = string.sub(text, startAt, startAt + size - 1)
			i = startAt + size + 1
		end
		n += 1
	end
end

local function originBlobs(id: string): { string }?
	if not originChecked then
		originChecked = true
		-- the same pair guardRepoRoot uses: process.cwd keeps a trailing slash, so it never
		-- equals git's toplevel and the origin read would never run
		local here = sh.run("pwd", { "-P" })
		local top = sh.run("git", { "rev-parse", "--show-toplevel" })
		if here.ok and top.ok and sh.trim(here.stdout) == sh.trim(top.stdout) then
			local roots = originRoots()
			local args = { "ls-tree", "-r", "--name-only", "origin/main", "--" }
			local within: { string } = roots or {}
			for _, r in within do
				table.insert(args, `{r}/issues`)
			end
			local listed = if roots then sh.run("git", args) else { ok = false, stdout = "" }
			if listed.ok then
				originSpend = {}
				local all: { string } = {}
				for path in string.gmatch(listed.stdout, "[^\n]+") do
					local found = string.match(path, "/([fdc]%d%d%d%d)/spend%.md$")
					if found and originSpend then
						local list = originSpend[found]
						if not list then
							list = {}
							originSpend[found] = list
						end
						table.insert(list, path)
						table.insert(all, path)
					end
				end
				readBatch(all)
			end
		end
	end
	if not originSpend then
		return nil
	end
	return originSpend[id] or {}
end

-- The longer of the working-tree ledger and origin/main's, when one is a prefix of the other.
-- nil means the issue is skipped. A checkout with no origin/main keeps the local read.
local function ledgerRows(issue: store.Item): { ledger.Row }?
	local function attach(rows: { ledger.Row }?): { ledger.Row }?
		if not rows then
			return nil
		end
		for _, row in costrow.readMeasured(issue.dir) do
			table.insert(rows, row)
		end
		return rows
	end
	local path = `{issue.dir}/spend.md`
	local localRows: { ledger.Row }? = nil
	local localErr: string? = nil
	if not fs.isFile(path) then
		localRows = {}
	else
		local parsed, err = ledger.parse(fs.readFile(path))
		if parsed then
			localRows = parsed.rows
		else
			localErr = err
		end
	end
	local blobs = originBlobs(issue.id)
	if not blobs then
		if localErr then
			stdio.ewrite(`metrics: {path} does not parse ({localErr}); skipped\n`)
			return nil
		end
		return attach(localRows)
	end
	if #blobs > 1 then
		stdio.ewrite(`metrics: {issue.id} spend.md appears twice on origin/main; skipped\n`)
		return nil
	end
	local originRows: { ledger.Row }? = nil
	local originErr: string? = nil
	local absent = #blobs == 0
	if not absent then
		local blob = blobs[1]
		local body = originBody[blob]
		if body == nil then
			local shown = sh.run("git", { "show", `origin/main:{blob}` })
			if not shown.ok then
				stdio.ewrite(`metrics: origin/main:{blob} could not be read; using the working tree\n`)
				absent = true
			else
				body = shown.stdout
			end
		end
		if body ~= nil then
			local parsed, err = ledger.parse(body)
			if parsed then
				originRows = parsed.rows
			else
				originErr = err
			end
		end
	end
	if localErr and (absent or originErr) then
		stdio.ewrite(`metrics: {path} does not parse ({localErr}); skipped\n`)
		if originErr then
			stdio.ewrite(`metrics: origin/main:{blobs[1]} does not parse ({originErr}); skipped\n`)
		end
		return nil
	end
	if localErr and originRows then
		stdio.ewrite(`metrics: {path} does not parse ({localErr}); using origin/main\n`)
		return attach(originRows)
	end
	if originErr then
		stdio.ewrite(`metrics: origin/main:{blobs[1]} does not parse ({originErr}); using the working tree\n`)
		return attach(localRows)
	end
	if absent or not originRows then
		return attach(localRows)
	end
	local here = localRows :: { ledger.Row }
	if ledger.extends(here, originRows) or ledger.extends(originRows, here) then
		return attach(if #originRows > #here then originRows else here)
	end
	stdio.ewrite(
		`metrics: {issue.id} spend.md on origin/main and in the working tree have diverged; skipped\n`
	)
	return nil
end

-- c0263: `provenance <subcommand>`; today only `record`. (The helpers and require are inside: main.luau is at Luau's
-- limit of 200 locals.)
function cmd.provenance(positional: { string }, options: { [string]: { string } })
	local provenance = require("./provenance")
	local liveActor = lifecycle.actor

	-- c0263: `provenance record <id> <event> [--actor A] [--detail k=v]` publishes one row of an item's provenance.md
	-- for the events other tickets call (unblocked, confirmed, ranked), built from origin/main's file. An active item
	-- takes unblocked only (the validator). (`record` alone is the measured-cost row writer; this lives under `provenance`.)
	local function recordRow(pos: { string }, opts: { [string]: { string } })
		refuseInMainCheckout("provenance record")
		if not publishing() then
			fail("provenance record needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
		end
		local id, event = pos[1], pos[2]
		if not id or not event or not (store.isIssueId(id) or store.isRaftId(id)) then
			fail(
				`usage: provenance record <id> <{table.concat(provenance.PUBLISHED, "|")}> [--actor <actor>] [--detail <k=v>]`
			)
		end
		if not table.find(provenance.PUBLISHED, event) then
			fail(
				`record publishes {table.concat(provenance.PUBLISHED, ", ")} only, not {event}: the other events are written by their own commands`
			)
		end
		local actor = liveActor(opts)
		local detail = if opts["--detail"] then opts["--detail"][1] else ""
		local when = os.date("!%Y-%m-%d %H:%M", os.time()) :: string
		refuseStale()
		local r = published(publish.commit(".", function(paths, read)
			local doc = docPath(paths, id)
			if not doc then
				return `{id} is not on origin/main`
			end
			-- backlog: unblocked, confirmed, ranked; active (an issue or a raft): unblocked; done: written in a PR
			if string.find(doc, "/done/", 1, true) then
				return `record refuses {id}: it is done, and a done item's record is written in a pull request, never published`
			elseif string.find(doc, "/active/", 1, true) and event ~= "unblocked" then
				return `record refuses {id}: it is active, and only an unblocked row is published for it, not {event}`
			end
			local rec = string.gsub(doc, "[^/]+$", "provenance.md")
			local text, why = provenance.record(read(rec), id, event, actor, detail, when)
			if not text then
				return why or "not a record"
			end
			return { { path = rec, content = text } }
		end, function()
			return `tracker: {id} record {event}`
		end))
		if not r.ok then
			fail(r.reason or "publish failed")
		end
		mergeOrigin()
	end

	local sub = positional[1]
	if sub ~= "record" then
		fail("usage: provenance record <id> unblocked|confirmed|ranked [--actor <actor>] [--detail <k=v>]")
	end
	local rest: { string } = {}
	for i = 2, #positional do
		table.insert(rest, positional[i])
	end
	recordRow(rest, options)
end

function cmd.spend(pos: { string }, opts: { [string]: { string } })
	if hasOrigin() and inMainCheckout() then
		fail(
			"spend writes its row on the work branch: run it in that worktree (./zn worktree <id>), not the main checkout"
		)
	end
	if not publishing() then
		fail(
			"spend needs an origin remote (PICKMAN_PUBLISH=0 disables it); inside a raft, record with ./zn commit --phase"
		)
	end
	local id = pos[1]
	if not id or not (store.isIssueId(id) or store.isRaftId(id)) then
		fail(
			"usage: spend <id> --phase capture|prep|design-review|deliver [--begin] [--model <id>] [--note <text>]"
		)
	end
	local phase = opts["--phase"] and opts["--phase"][1] or ""
	if phase == "build" or phase == "code-review" then
		fail(`{phase} is recorded with ./zn commit --phase`)
	elseif not table.find(SPEND_PHASES, phase) then
		fail("spend --phase is capture, prep, design-review or deliver")
	end
	if opts["--time"] or opts["--tokens"] then
		stdio.ewrite("spend: --time and --tokens are ignored; cost is measured\n")
	end
	local minutes = 0
	local tokens: number? = nil
	local model = modelOption("spend", opts)
	local note = phase
	if opts["--note"] and opts["--note"][1] ~= "" then
		note = opts["--note"][1]
	end
	if store.isRaftId(id) and phase == "design-review" then
		local autospend = require("./autospend")
		note = autospend.raftSubject(id, note)
	end
	local targets: { store.Item } = {}
	local raftItem: store.Item? = nil
	if store.isRaftId(id) then
		raftItem = store.find(id)
		targets = if raftItem then store.members(id) else {}
		if not raftItem or #targets == 0 then
			fail("run ./zn sync first")
		end
	else
		local item = store.find(id)
		if item then
			targets = { item }
		end
	end
	local stats: { { path: string, added: number, removed: number } } = {}
	local owners: { [string]: { string } }? = nil
	if phase == "prep" then
		local fetched = sh.run("git", { "fetch", "-q", "origin", "main" })
		if not fetched.ok then
			fail("could not fetch origin/main: " .. sh.trim(fetched.stderr))
		end
		if store.isIssueId(id) then
			if #targets == 1 then
				stats, owners = spend.prepStats(targets, nil)
			end
		else
			stats, owners = spend.prepStats(targets, raftItem)
		end
	end
	local issues = targets
	if store.isIssueId(id) and #targets == 0 then
		-- looked up on origin/main inside the publish; it need not exist in this checkout
		issues = {
			{
				id = id,
				kind = "issue" :: "issue",
				state = "backlog" :: "backlog",
				dir = "",
				doc = "",
				slug = "",
				root = "",
			},
		}
	end
	local shares = spend.attribute(
		issues,
		if phase == "prep" then stats else {},
		minutes :: number,
		"spend",
		tokens,
		if phase == "prep" then owners else nil
	)
	local kept: { spend.Share } = shares
	if #kept == 0 then
		fail("nothing to record")
	end
	-- one stamp for every retry of the publish, so a lost race appends the same row
	local when = os.date("!%Y-%m-%d %H:%M", os.time()) :: string
	local function activeThere(doc: string, text: string): boolean
		return string.find(doc, "/active/", 1, true) ~= nil
			or statusLib.effective(frontOf(text), stateOfPath(doc)) == "active"
	end
	local function activeReason(target: string): string
		if phase == "capture" or phase == "deliver" then
			return `{target} is active on origin/main: inside its raft, record with ./zn commit --phase`
		end
		return `{target} was readied before its {phase} spend was recorded: record nothing and report it`
	end
	-- The row is committed on this branch and pushed nowhere. It reaches main with the branch (a pull request, or
	-- `./zn land` when the commit is already in the capture tree). An item that is active on origin/main is still
	-- refused: inside a raft, `./zn commit --phase` records it.
	refuseStale()
	if publishing() then
		local fetched = sh.run("git", { "fetch", "-q", "origin", "main" })
		if not fetched.ok then
			fail("could not fetch origin/main: " .. sh.trim(fetched.stderr))
		end
		local readable, pathsOnOrigin = originTree()
		if not readable then
			fail("could not read origin/main")
		end
		local function originText(doc: string): string?
			local shown = sh.run("git", { "show", `origin/main:{doc}` })
			return if shown.ok then shown.stdout else nil
		end
		if store.isRaftId(id) then
			local doc = docPath(pathsOnOrigin, id)
			local text = if doc then originText(doc) else nil
			if doc and text and activeThere(doc, text) then
				fail(activeReason(id))
			end
		end
		for _, share in kept do
			local doc = docPath(pathsOnOrigin, share.id)
			local text = if doc then originText(doc) else nil
			if not doc or not text then
				fail(`{share.id} is not on origin/main`)
			end
			if activeThere(doc :: string, text :: string) then
				fail(activeReason(share.id))
			end
			local localItem = store.find(share.id)
			if not localItem then
				fail(`{share.id} is not in this checkout: run ./zn sync first`)
			end
			if stateOfPath(doc :: string) ~= (localItem :: store.Item).state then
				fail(
					`{share.id} is {stateOfPath(doc :: string)} on origin/main and {(localItem :: store.Item).state} in this checkout: run ./zn sync first`
				)
			end
		end
	end
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local branch, head = costrow.branchOf(top)
	if opts["--begin"] then
		local began = costrow.append(top, {
			ms = 0,
			kind = "begin",
			phase = phase,
			subject = note,
			id = id,
			branch = branch,
			head = head,
		})
		if not began then
			fail("spend: could not record the stage start")
		end
		for _, share in kept do
			print(string.format("%s %s +%d/-%d began", share.id, phase, share.added, share.removed))
		end
		return
	end
	local ai: number? = nil
	local tok: number? = nil
	local modelId = model
	local modelRead = false -- the session file named the span's model (then it is not only declared)
	local noteText = note
	local openCells = "ai,tokens"
	local buf = ""
	local bufPath = costrow.bufferFile(top)
	if fs.isFile(bufPath) then
		buf = fs.readFile(bufPath)
	end
	local since: buffer.Line? = nil
	-- f0459 final-review-001 F1: an interactive agy session's span is read from its transcript too
	local spendEnv = require("./modelcmd").envNow()
	local agySpan = require("./modelcmd").agySession(spendEnv)
	for _, line in buffer.parse(buf) do
		if line.kind == "begin" and line.phase == phase then
			local match = line.id == id
			if not match and line.id == "" then
				match = (line.branch ~= "" and line.branch == branch)
					or (line.branch == "" and line.head ~= "" and line.head == head)
			end
			if match then
				since = line
			end
		end
	end
	if since then
		local sec = math.floor(since.ms / 1000)
		local stamped = (os.date("!%Y-%m-%dT%H:%M:%S", sec) :: string) .. ".000Z"
		local untilIso = (os.date("!%Y-%m-%dT%H:%M:%S") :: string) .. ".999Z"
		local sinceUnix = sessions.unix(stamped) or 0
		local untilUnix = sessions.unix(untilIso) or sinceUnix
		local readOk, reading =
			pcall(sessionread.span, process.cwd, stamped, sinceUnix, untilIso, untilUnix, spendEnv, agySpan)
		if readOk and reading then
			local got = reading :: any
			ai = got.ai
			tok = got.tokens
			if got.model then
				modelId = got.model
				modelRead = true
			end
			if type(got.note) == "string" and got.note ~= "" then
				noteText = `{note} {got.note}`
			end
			openCells = if type(got.unmeasured) == "string" then got.unmeasured else ""
		end
	end
	-- f0459 final-review-001 F1: with no finished agy step in the span the row takes the transcript's live model; a transcript
	-- that cannot be read leaves the typed model, marked (declared): declaredNote answers nil for agy, whose model is read
	if not modelRead and agySpan then
		local live = sessionread.agyModel(spendEnv)
		if live ~= nil then
			modelId = live
			modelRead = true
		elseif modelId ~= nil and modelId ~= "" then
			noteText = `{noteText} (declared)`
		end
	end
	-- f0421 slice 3: a model the engine neither read nor started, and no session file read for this span, is marked on its row
	if not modelRead then
		local declared = require("./modelcmd").declaredNote(modelId, process.env :: any)
		if declared ~= nil then
			noteText = `{noteText} {declared}`
		end
	end
	if phase == "design-review" and modelId ~= nil and modelId ~= "" then
		-- a design review on the model that wrote the design is allowed, and the record says so (reviewrec, the one note)
		local reviewed = store.find(id)
		local same = if reviewed ~= nil
			then require("./reviewrec").noteFor(reviewed, "prep", modelId, ".")
			else nil
		if same ~= nil then
			noteText = `{noteText} {same}`
		end
	end
	local homes: { [string]: string } = {}
	local extra: { [string]: { ledger.Row } } = {}
	local memberIds: { string } = {}
	for _, share in kept do
		table.insert(memberIds, share.id)
	end
	table.sort(memberIds)
	local primary = memberIds[1]
	for _, share in kept do
		local item = store.find(share.id)
		if not item then
			fail(`{share.id} is not in this checkout: run ./zn sync first`)
		end
		local here = item :: store.Item
		homes[share.id] = here.dir
		local useAi, useTok = ai, tok
		local cellFlags = openCells
		if share.id ~= primary then
			useAi, useTok = nil, nil
			cellFlags = buffer.flags(`{cellFlags},tokens,ai`) or "tokens,ai"
		end
		extra[share.id] = {
			{
				when = when,
				subject = noteText,
				added = share.added,
				removed = share.removed,
				minutes = 0,
				how = "measured",
				phase = phase,
				tokens = useTok,
				model = modelId,
				ai = useAi,
				unmeasured = if cellFlags ~= "" then cellFlags else nil,
			},
		}
	end
	if store.isRaftId(id) then
		local raft = store.find(id)
		if raft then
			homes[id] = raft.dir
		end
	end
	local planned = costrow.plan(top, homes, extra, true)
	local wrote = costrow.writeFiles(planned)
	if #wrote == 0 then
		fail("spend: could not write the measured row")
	end
	local addArgs = { "add", "--" }
	local commitArgs = { "commit", "-q", "--only", "-m", `tracker: spend {id} {phase}`, "--" }
	for _, path in wrote do
		table.insert(addArgs, path)
		table.insert(commitArgs, path)
	end
	local added = sh.run("git", addArgs)
	if not added.ok then
		costrow.restore(planned)
		fail(`spend: could not stage the row: {sh.trim(added.stderr)}`)
	end
	local committed = sh.run("git", commitArgs)
	if not committed.ok then
		costrow.restore(planned)
		fail(`spend: could not commit the row: {sh.trim(committed.stderr .. committed.stdout)}`)
	end
	costrow.writeBuffer(top, planned)
	for _, share in kept do
		require("./liveemit").spent(
			share.id,
			phase,
			modelId,
			if share.id == primary then tok else nil,
			if share.id == primary then ai else nil
		)
		print(string.format("%s %s +%d/-%d measured", share.id, phase, share.added, share.removed))
	end
	print(sh.git({ "rev-parse", "HEAD" }))
end

-- the earliest commit time (unix seconds) that added any of `paths` (a file's homes before and after a move); nil
-- without git history
local function addedAt(paths: { string }): number?
	local args = { "log", "--diff-filter=A", "--format=%ct", "--" }
	for _, p in paths do
		table.insert(args, p)
	end
	local r = process.exec("git", args)
	if not r.ok then
		return nil
	end
	local first: number? = nil
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local n = tonumber(line)
		if n and (not first or n < first) then
			first = n
		end
	end
	return first
end

-- metrics over lessons (c0111): findings per lesson tag, and design rounds before and after lessons existed
-- c0116: the design-review-NNN.md files in one item's folder.
local function designRoundsIn(dir: string): number
	-- c0118: counted by boardview.rounds, the one rule the board's chart uses too
	local paths: { string } = {}
	for _, name in fs.readDir(dir) do
		table.insert(paths, `{dir}/{name}`)
	end
	local design = boardview.rounds(paths)
	return design
end

-- metrics asks for every raft's members several times. store.members scans every issue on each call,
-- which is what made `./zn metrics` take half a minute. Filled once at the start of that command.
local memberCache: { [string]: { store.Item } }? = nil

local function metricsMembers(raftId: string): { store.Item }
	if not memberCache then
		local built: { [string]: { store.Item } } = {}
		for _, issue in store.all("issue") do
			local rid = store.readFront(issue.doc).raft
			if rid and rid ~= "" then
				local list = built[rid]
				if not list then
					list = {}
					built[rid] = list
				end
				table.insert(list, issue)
			end
		end
		memberCache = built
	end
	local cache = memberCache :: { [string]: { store.Item } }
	local found = cache[raftId]
	if found then
		return found
	end
	local empty: { store.Item } = {}
	return empty
end

-- A raft's design rounds: z-design's reviews live on each issue and z-raft's coherence review on the raft, so they
-- roll up to the raft through its members' `raft:` lines (c0116).
local function raftDesignRounds(raft: store.Item): number
	local n = designRoundsIn(raft.dir)
	for _, m in metricsMembers(raft.id) do
		n += designRoundsIn(m.dir)
	end
	return n
end

-- c0116 (review 001 F2): every retired raft's folder and document (`<root>/rafts/retired/<R-id>`), by id.
local function retiredRafts(): { { id: string, dir: string, doc: string } }
	local out: { { id: string, dir: string, doc: string } } = {}
	for _, root in store.roots() do
		local base = `{root}/rafts/{RETIRED}`
		if fs.isDir(base) then
			for _, name in fs.readDir(base) do
				local doc = `{base}/{name}/{name}.md`
				if store.isRaftId(name) and fs.isFile(doc) then
					table.insert(out, { id = name, dir = `{base}/{name}`, doc = doc })
				end
			end
		end
	end
	table.sort(out, function(a, b)
		return a.id < b.id
	end)
	return out
end

local function metricsLessons()
	local tree = lessonsLib.load(".")
	local all: { lessonsLib.Lesson } = {}
	for id, text in tree.lessons do
		local l = lessonsLib.parse(id, text)
		if l then
			table.insert(all, l)
		end
	end
	print("\nFindings per lesson tag (harvested review findings; a finding counts once per tag).")
	print("| tag | findings | items |\n|---|---|---|")
	for _, c in lessonsLib.tagCounts(all, tree.items) do
		print(string.format("| %s | %d | %d |", c.tag, c.findings, c.items))
	end
	local rafts: { lessonsLib.RaftRounds } = {}
	for _, raft in store.all("raft") do
		local n = raftDesignRounds(raft)
		if n > 0 then
			-- a raft is dated by its `created:` day, which no compaction or renumber rewrites
			local created = store.readFront(raft.doc).created
			table.insert(
				rafts,
				{ id = raft.id, rounds = n, start = if created then lessonsLib.day(created) else nil }
			)
		end
	end
	for _, r in retiredRafts() do
		local n = designRoundsIn(r.dir)
		if n > 0 then
			local created = store.readFront(r.doc).created
			table.insert(
				rafts,
				{ id = r.id, rounds = n, start = if created then lessonsLib.day(created) else nil }
			)
		end
	end
	-- the cutoff keeps the original add: c0114 moved the file to z-nile/engine/lessons.luau
	local added = addedAt({ "scripts/tracker/lessons.luau", "z-nile/engine/lessons.luau" })
	-- `created:` is written as the local calendar day, so the cutoff is the local day of that commit too
	local split =
		lessonsLib.roundsSplit(rafts, if added then lessonsLib.day(os.date("%Y-%m-%d", added)) else nil)
	print(
		"\nDesign rounds before and after lessons (a raft's created day against the day scripts/tracker/lessons.luau was added)."
	)
	print("| | rafts | design rounds | rounds/raft |\n|---|---|---|---|")
	print(
		string.format(
			"| before | %d | %d | %.1f |",
			split.before.rafts,
			split.before.rounds,
			split.before.mean
		)
	)
	print(
		string.format("| after | %d | %d | %.1f |", split.after.rafts, split.after.rounds, split.after.mean)
	)
end

-- capture <id> (c0119): the item's document as captured, read-only. The capture is the newest commit on origin/main
-- (HEAD without one), under the item's current id, whose subject is `tracker: new` naming it, or else the document's
-- first add; the header line carries a marker for every weaker answer (trail.capture, trail.read).
function cmd.capture(pos: { string }, _opts: { [string]: { string } })
	local id = pos[1]
	if not id or not string.match(id, "^[fdcR]%d%d%d%d$") then
		fail("usage: capture <id>")
	end
	local kind = if string.sub(id, 1, 1) == "R" then "rafts" else "issues"
	local head = if process.exec("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok
		then "origin/main"
		else "HEAD"
	local commits, notes = trailLib.read(kind, id, trailLib.isDoc, head)
	local found, isCapture = nil, false
	if commits then
		found, isCapture = trailLib.capture(commits)
	end
	if not found then
		fail(`capture: no history for {id} on {head}`)
	end
	local c = found :: trailLib.Commit
	local shown = process.exec("git", { "show", `{c.sha}:{c.path}` })
	if not shown.ok then
		fail(`capture: cannot read {c.path} at {c.sha}`)
	end
	local marks = if isCapture then "" else " (no capture commit: first add)"
	if trailLib.ambiguous(commits :: { trailLib.Commit }) then
		marks ..= " (ambiguous: two items held this id at once)"
	end
	for _, note in notes do
		marks ..= ` (history before {note.sha} not followed: it changed {note.file})`
	end
	print(`capture {c.sha} {c.path} {c.subject}{marks}`)
	stdio.write(shown.stdout)
end

-- who <id> (c0280): the item's provenance, oldest first, merging what git says (idea, every change of status:,
-- unblocked, rafted, delivered, merged, plus the worker from spend rows) with provenance.md. Read-only.
function cmd.who(pos: { string }, _opts: { [string]: { string } })
	local whoLib = require("./who") -- inline: main.luau is at Luau's 200-local limit
	local provenance = require("./provenance")
	local id = pos[1]
	if not id or not (store.isIssueId(id) or store.isRaftId(id)) then
		fail("usage: who <id>")
	end
	local item = store.find(id)
	if not item then
		fail(`who: no such tracker item: {id}`)
	end
	local found = item :: store.Item
	local head = whoLib.head()
	local life, mark, why = whoLib.life(id, head)
	if not life then
		fail(`who: {why}`)
	end
	local rows: any = {}
	local recordPath = `{found.dir}/provenance.md`
	if fs.isFile(recordPath) then
		local parsed, err = provenance.parse(fs.readFile(recordPath))
		if not parsed then
			fail(`who: {recordPath}: {err}`)
		end
		rows = parsed
	end
	-- an issue's spend.md / spend.d/*.tsv are ledgers (the worker); a raft's spend.md is a roll-up of its issues
	local spendRows: any = {}
	if found.kind == "issue" then
		local loaded, err = whoLib.spendOf(found.dir)
		if not loaded then
			fail(`who: {err}`)
		end
		spendRows = loaded
	end
	local commits = life :: { trailLib.Commit }
	local entries =
		whoLib.entries(commits, whoLib.people(head), rows, spendRows, whoLib.fronts(commits), mark)
	for _, e in entries do
		print(provenance.line(e))
	end
end

-- idea <id> [--text <rough>]: the idea stage. The author drafts, the challenge role challenges (up to [rounds] idea
-- rounds), and the author answers the findings of each round when there are any. The three calls go through modelstep,
-- the same supervised start the dispatcher uses. Files land in the working tree.
function cmd.idea(pos: { string }, opts: { [string]: { string } })
	refuseInMainCheckout("idea")
	local roundsLib = require("./rounds") -- not a top-level local: main.luau is at the limit of 200
	local id = pos[1]
	if not id or not string.match(id, "^[fdc]%d%d%d%d$") then
		fail("usage: idea <id> [--text <rough>] [--cli <name>]")
	end
	local item = store.find(id)
	if not item or item.kind ~= "issue" then
		fail(`idea: {id} is not an issue in this checkout`)
	end
	local here = item :: store.Item
	if closing.isClosed(store.readFront(here.doc)) then
		fail(`idea: {id} is closed (won't do): nothing to write`)
	end
	local doc = fs.readFile(here.doc)
	local rough = if opts["--text"] and opts["--text"][1] then opts["--text"][1] else doc
	local layers = models.walk(".", here.dir)
	local calls = 0
	-- f0421 step 6: one CLI runs the idea stage (--cli, then ZN_CLI, then on a legacy walk the idea role's own CLI), and a
	-- CLI that cannot deliver an activity is an error, never a move to another CLI
	local cliFlag: string? = if opts["--cli"] then opts["--cli"][1] else nil
	local cli, cliProblem = models.cliFor(layers, "idea", cliFlag, process.env.ZN_CLI, "idea")
	if cli == nil then
		fail(cliProblem :: string)
	end
	local ideaCli = cli :: string
	local function specFor(activity: string, author: string?, announce: boolean?): models.Spec
		local spec, why = models.resolveActivity(layers, ideaCli, activity, "normal", author)
		if spec == nil then
			fail(`idea: {models.refusal(layers, ideaCli, activity, "normal", why)}`)
		end
		if announce == true and (spec :: models.Spec).sameAsAuthor then
			-- said once, before the draft; each round's challenge row carries it (the row's subject)
			stdio.ewrite(
				`idea: {activity} runs on the model that wrote the text (same-model=yes): another model is preferred and none is free\n`
			)
		end
		return spec :: models.Spec
	end
	local settings = models.settings(layers)
	local function physicalCache(): string
		-- the outermost .cache this checkout lies in, else this checkout's own
		local cwd = sh.trim(process.exec("pwd", { "-P" }).stdout) .. "/"
		local at = string.find(cwd, "/.cache/", 1, true)
		return if at then string.sub(cwd, 1, at + 7) else cwd .. ".cache/"
	end
	local function guard(bin: string): string?
		if not checking() then
			return nil
		end
		if string.sub(bin, 1, #physicalCache()) ~= physicalCache() then
			local argv = { bin }
			return `refusing to start {argv[1]}: inside a check run only a CLI under this checkout's .cache may start (found {bin})`
		end
		return nil
	end
	local function run(
		spec: models.Spec,
		prompt: string,
		phase: string,
		accept: (string) -> boolean
	): (string, string)
		local okDrive, drivenOrErr = pcall(function()
			return modelstep.drive({
				spec = spec,
				settings = settings,
				prompt = prompt,
				cwd = process.cwd,
				stateDir = `.cache/idea-run/{id}/{phase}`,
				path = process.env.PATH or "/usr/bin:/bin",
				guard = guard,
				accept = function(raw)
					return accept(idea.prose(raw))
				end,
			})
		end)
		if not okDrive then
			fail(tostring(drivenOrErr))
		end
		local driven = drivenOrErr :: modelstep.Driven
		local branch, head = costrow.branchOf(".")
		for _, a in driven.attempts do
			calls += 1
			local missing: { string } = {}
			if not a.cpu then
				table.insert(missing, "cpu")
			end
			if a.tokens <= 0 then
				table.insert(missing, "tokens")
			end
			if not a.wall then
				table.insert(missing, "wall")
			end
			costrow.append(".", {
				ms = 0,
				kind = "row",
				phase = phase,
				subject = if a.spec.sameAsAuthor and a.spec.writer ~= nil
					then `{id} {a.outcome} {require("./reviewrec").note(a.spec.writer :: string)}`
					else `{id} {a.outcome}`,
				wall = a.wall,
				cpu = a.cpu,
				tokens = if a.tokens > 0 then a.tokens else nil,
				model = models.id(a.spec),
				unmeasured = if #missing > 0 then table.concat(missing, ",") else nil,
				id = id,
				branch = branch,
				head = head,
			})
			local shown = if a.tokens > 0 then tostring(a.tokens) else "unmeasured"
			local cpuShown = if a.cpu then string.format("%.3f", a.cpu) else "unmeasured"
			local wallShown = if a.wall then string.format("%.1f", a.wall) else "unmeasured"
			local note = if a.outcome == "ok" then "" else ` {a.detail}`
			print(
				`idea: {phase} model {models.id(a.spec)} tokens {shown} wall {wallShown} cpu {cpuShown} {a.outcome}{note}`
			)
		end
		if driven.outcome ~= "ok" then
			fail(`idea: {phase}: {driven.detail}`)
			return "", ""
		end
		return idea.prose(driven.prose), driven.model
	end
	local drafted: idea.Draft? = nil
	local ideaSpec = specFor("idea", nil)
	-- refused before the draft spends a token when this CLI cannot challenge at all, or only on the model that will write the
	-- draft (the author is the draft spec's exact id on a legacy walk, its model on a new-shape one)
	specFor(
		"idea-challenge",
		if models.config(layers).legacy then models.id(ideaSpec) else ideaSpec.model,
		true
	)
	local preflightLib = require("./modelpreflight")
	local ideaPath = process.env.PATH or "/usr/bin:/bin"
	local ideaBin = preflightLib.resolveBin(ideaCli, ideaPath)
	if ideaBin ~= nil then
		local preflightCheck = preflightLib.preflightCli(ideaCli, ideaBin, layers, ideaPath, guard)
		local preflightWhy = preflightLib.formatRefusal("idea", preflightCheck)
		if preflightWhy ~= nil then
			fail(preflightWhy)
		end
	end
	local prose, wrote = run(ideaSpec, idea.authorPrompt(rough), "idea", function(text)
		drafted = idea.parseDraft(text)
		return drafted ~= nil
	end)
	-- f0421: the challenge is a loop of rounds up to [rounds] idea; it stops at the first approval with no findings, and a
	-- round whose findings were answered files the next one until the maximum. Finding ids restart at F1 each round, so
	-- every round's open lines go under ## Open to the human, qualified by the round's review file. Nothing is written
	-- until every round has run, so a challenger that fails in a later round leaves the folder as it was.
	local maxRounds = models.rounds(layers).idea
	local findings: { idea.Finding } = {}
	local verdict: string? = nil
	local body = drafted :: idea.Draft
	local answers: { [string]: string } = {}
	local current = prose
	local basis = rough
	local latest: roundsLib.Round? = nil
	local files: { { path: string, text: string } } = {}
	local openLines: { string } = {}
	local reviewPaths: { string } = {}
	local refutePaths: { string } = {}
	local lastRound = 0
	for _ = 1, maxRounds do
		local step = roundsLib.next(latest, maxRounds)
		if step.kind ~= "file" then
			break
		end
		findings = {}
		verdict = nil
		answers = {}
		-- a challenger never challenges its own model's text: the author is whoever wrote what it reads
		run(specFor("idea-challenge", wrote), idea.challengePrompt(current), "idea-challenge", function(text)
			local found, said = idea.parseReview(text)
			findings = found
			verdict = said
			return said == "approve" or said == "revise"
		end)
		if not (verdict == "approve" and #findings == 0) then
			local revised: idea.Draft? = nil
			local revisedProse, reviserModel = run(
				ideaSpec,
				idea.answerPrompt(basis, findings),
				"idea",
				function(text)
					revised = idea.parseDraft(text)
					answers = idea.parseAnswers(text)
					return revised ~= nil
				end
			)
			body = revised :: idea.Draft
			current = revisedProse
			basis = revisedProse
			wrote = reviserModel
		end
		local num = string.format("%03d", step.number)
		local reviewPath = `{here.dir}/idea-review-{num}.md`
		table.insert(
			files,
			{ path = reviewPath, text = idea.reviewText(findings, verdict or "revise", step.number) }
		)
		table.insert(reviewPaths, reviewPath)
		if #findings > 0 then
			local refutePath = `{here.dir}/idea-refute-{num}.md`
			table.insert(files, { path = refutePath, text = idea.refuteText(findings, answers, step.number) })
			table.insert(refutePaths, refutePath)
		end
		for _, line in idea.openLines(findings, answers, `idea-review-{num}`) do
			table.insert(openLines, line)
		end
		lastRound = step.number
		latest = {
			number = step.number,
			file = `idea-review-{num}.md`,
			verdict = verdict,
			responded = true,
			answered = true,
			serious = #findings > 0,
			seriousCount = #findings,
		}
	end
	fs.writeFile(here.doc, withFront(idea.apply(doc, body, openLines), "idea", "challenged"))
	for _, f in files do
		fs.writeFile(f.path, f.text)
	end
	-- a rerun removes the review and refute files an earlier run wrote above, or beside, the rounds this one wrote
	local written: { [string]: boolean } = {}
	for _, f in files do
		written[f.path] = true
	end
	for _, name in fs.readDir(here.dir) do
		local kind, digits = string.match(name, "^idea%-(%a+)%-(%d+)%.md$")
		local path = `{here.dir}/{name}`
		if (kind == "review" or kind == "refute") and digits and not written[path] then
			if kind == "refute" or (tonumber(digits) or 0) > lastRound then
				fs.removeFile(path)
			end
		end
	end
	for _, path in refutePaths do
		print(path)
	end
	print(here.doc)
	for _, path in reviewPaths do
		print(path)
	end
	print(`idea: calls {calls}`)
	print(
		`idea: verdict {verdict}; commit these and push them to origin/main before ./zn status {id} preparing`
	)
end

local function optNum(opts: { [string]: { string } }, name: string): number?
	local raw = opts[name] and opts[name][1]
	return if raw and raw ~= "" then tonumber(raw) else nil
end

local function optStr(opts: { [string]: { string } }, name: string): string?
	local raw = opts[name] and opts[name][1]
	return if raw and raw ~= "" then raw else nil
end

function cmd.record(_pos: { string }, opts: { [string]: { string } })
	local root = process.env.ZN_TOP or "."
	local phase = optStr(opts, "--phase") or "test"
	local wall, cpu = optNum(opts, "--wall"), optNum(opts, "--cpu")
	local report = optStr(opts, "--report")
	if report and fs.isFile(report) then
		local w, c = costrow.report(fs.readFile(report))
		wall = wall or w
		cpu = cpu or c
	end
	local missing: { string } = {}
	if opts["--unmeasured"] then
		for _, name in opts["--unmeasured"] do
			if name ~= "" then
				table.insert(missing, name)
			end
		end
	end
	if report and wall == nil then
		table.insert(missing, "wall")
	end
	if report and cpu == nil then
		table.insert(missing, "cpu")
	end
	local test = optNum(opts, "--test")
	if phase == "test" and test == nil then
		test = wall
	end
	local branch, head = costrow.branchOf(root)
	local kind = if phase == "test" then "test" elseif phase == "other" then "run" else "row"
	local appended = costrow.append(root, {
		ms = 0,
		kind = kind,
		phase = phase,
		subject = optStr(opts, "--subject") or "measured",
		wall = wall,
		cpu = cpu,
		ai = optNum(opts, "--ai"),
		test = test,
		tokens = optNum(opts, "--tokens"),
		model = optStr(opts, "--model"),
		unmeasured = if #missing > 0 then table.concat(missing, ",") else nil,
		id = optStr(opts, "--id") or "",
		branch = branch,
		head = head,
	})
	if not appended then
		fail("record: could not append the measurement")
	end
	print(costrow.bufferFile(root))
end

local function showSeconds(n: number, open: boolean): string
	if open and n == 0 then
		return "unmeasured"
	end
	return string.format("%.3f", n)
end

local function showTokens(n: number, open: boolean): string
	if open and n == 0 then
		return "unmeasured"
	end
	return tostring(n)
end

function cmd.metrics(pos: { string }, opts: { [string]: { string } })
	type Counted = {
		id: string,
		type: string,
		raft: string,
		added: number,
		removed: number,
		minutes: number,
		tokens: number,
		rows: { ledger.Row },
	}
	memberCache = nil
	local rows: { Counted } = {}
	local byType: { [string]: { added: number, minutes: number, count: number } } = {}
	local seenRows: { [string]: boolean } = {}
	local cachedRows: { [string]: { ledger.Row }? } = {}
	local function rowsOf(issue: store.Item): { ledger.Row }?
		if seenRows[issue.id] then
			return cachedRows[issue.id]
		end
		seenRows[issue.id] = true
		local parsed = ledgerRows(issue)
		cachedRows[issue.id] = parsed
		return parsed
	end
	for _, issue in store.all("issue") do
		if issue.state == "done" or (issue.state == "active" and opts["--include-active"]) then
			local parsed = rowsOf(issue)
			if not parsed then
				continue
			end
			local t = ledger.sum(parsed)
			local cost = ledger.cost(parsed)
			local ty = store.typeOf(issue)
			table.insert(rows, {
				id = issue.id,
				type = ty,
				raft = store.readFront(issue.doc).raft or "",
				added = t.added,
				removed = t.removed,
				minutes = cost.reported,
				tokens = cost.tokens,
				rows = parsed,
			})
			local b = byType[ty] or { added = 0, minutes = 0, count = 0 }
			b.added += t.added
			b.minutes += cost.reported
			b.count += 1
			byType[ty] = b
		end
	end
	print(
		"\nCost per issue (done, plus active with --include-active). Reported is typed minutes; wall, cpu, ai and test are measured seconds."
	)
	print(
		"| issue | type | raft | +lines | -lines | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|---|---|---|---|"
	)
	for _, r in rows do
		local cost = ledger.cost(r.rows)
		print(
			string.format(
				"| %s | %s | %s | %d | %d | %.1f | %s | %s | %s | %s | %s | %d |",
				r.id,
				r.type,
				r.raft,
				r.added,
				r.removed,
				cost.reported,
				showSeconds(cost.wall, false),
				showSeconds(cost.cpu, false),
				showTokens(cost.tokens, cost.tokensOpen),
				showSeconds(cost.ai, cost.aiOpen),
				showSeconds(cost.test, false),
				cost.n
			)
		)
	end
	print("\nTotals by type (reported minutes).")
	print("| type | issues | +lines | reported | minutes/issue |\n|---|---|---|---|---|")
	for _, ty in { "feature", "defect", "chore" } do
		local b = byType[ty] or { added = 0, minutes = 0, count = 0 }
		local per = if b.count > 0 then b.minutes / b.count else 0
		print(string.format("| %s | %d | %d | %.1f | %.1f |", ty, b.count, b.added, b.minutes, per))
	end
	local phaseMin: { [string]: { [string]: number } } = {}
	local phaseTok: { [string]: number } = {}
	for _, p in ledger.PHASES do
		phaseMin[p] = { feature = 0, defect = 0, chore = 0 }
		phaseTok[p] = 0
	end
	for _, p in ledger.EXTRA do
		phaseMin[p] = { feature = 0, defect = 0, chore = 0 }
		phaseTok[p] = 0
	end
	local unlisted: { string } = {}
	for _, r in rows do
		for _, row in r.rows do
			local tenths = math.floor(row.minutes * 10 + 0.5)
			if not phaseMin[row.phase] then
				phaseMin[row.phase] = { feature = 0, defect = 0, chore = 0 }
				phaseTok[row.phase] = 0
				table.insert(unlisted, row.phase)
			end
			phaseMin[row.phase][r.type] += tenths
			phaseTok[row.phase] += row.tokens or 0
		end
	end
	print("\nSpend by phase (agent-minutes).")
	print("| phase | feature | defect | chore | all | tokens |\n|---|---|---|---|---|---|")
	local phaseOrder = table.clone(ledger.PHASES)
	for _, p in ledger.EXTRA do
		table.insert(phaseOrder, p)
	end
	table.sort(unlisted)
	for _, p in unlisted do
		table.insert(phaseOrder, p)
	end
	for _, p in phaseOrder do
		local m = phaseMin[p]
		local all = m.feature + m.defect + m.chore
		if not table.find(ledger.PHASES, p) and all == 0 and phaseTok[p] == 0 then
			continue
		end
		print(
			string.format(
				"| %s | %.1f | %.1f | %.1f | %.1f | %d |",
				p,
				m.feature / 10,
				m.defect / 10,
				m.chore / 10,
				all / 10,
				phaseTok[p]
			)
		)
	end
	print("\nSpend per raft by phase (rafts with at least one counted issue).")
	print(
		"| raft | type | capture | prep | design-review | build | code-review | deliver | all | tokens |\n|---|---|---|---|---|---|---|---|---|---|"
	)
	local byRaft: { [string]: { Counted } } = {}
	local raftIds: { string } = {}
	for _, r in rows do
		if r.raft ~= "" then
			if not byRaft[r.raft] then
				byRaft[r.raft] = {}
				table.insert(raftIds, r.raft)
			end
			table.insert(byRaft[r.raft], r)
		end
	end
	table.sort(raftIds)
	for _, rid in raftIds do
		local raft = store.find(rid)
		local ty = if raft then store.typeOf(raft) else "?"
		local tenths: { [string]: number } = {}
		local tokens, allTenths = 0, 0
		for _, p in ledger.PHASES do
			tenths[p] = 0
		end
		for _, p in ledger.EXTRA do
			tenths[p] = 0
		end
		for _, r in byRaft[rid] do
			for _, row in r.rows do
				local n = math.floor(row.minutes * 10 + 0.5)
				tenths[row.phase] = (tenths[row.phase] or 0) + n
				allTenths += n
				tokens += row.tokens or 0
			end
		end
		print(
			string.format(
				"| %s | %s | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f | %d |",
				rid,
				ty,
				tenths.capture / 10,
				tenths.prep / 10,
				tenths["design-review"] / 10,
				tenths.build / 10,
				tenths["code-review"] / 10,
				tenths.deliver / 10,
				allTenths / 10,
				tokens
			)
		)
	end
	print("\nDesign-review cost per round (every raft with a design-review file, members in any state).")
	print(
		"| raft | design rounds | design-review minutes | minutes/round | tokens/round |\n|---|---|---|---|---|"
	)
	for _, raft in store.all("raft") do
		local rounds = raftDesignRounds(raft)
		if rounds == 0 then
			continue
		end
		local tenths, tokens = 0, 0
		for _, issue in metricsMembers(raft.id) do
			local parsed = rowsOf(issue)
			if parsed then
				for _, row in parsed do
					if row.phase == "design-review" then
						tenths += math.floor(row.minutes * 10 + 0.5)
						tokens += row.tokens or 0
					end
				end
			end
		end
		local mins = tenths / 10
		print(
			string.format(
				"| %s | %d | %.1f | %.1f | %d |",
				raft.id,
				rounds,
				mins,
				mins / rounds,
				math.floor(tokens / rounds + 0.5)
			)
		)
	end
	-- a retired raft keeps its rounds; its spend went with its members (c0116, review 001 F2)
	for _, r in retiredRafts() do
		local rounds = designRoundsIn(r.dir)
		if rounds > 0 then
			print(string.format("| %s | %d | %.1f | %.1f | %d |", r.id, rounds, 0, 0, 0))
		end
	end
	print("\nMeasured per raft (sums of its counted issues).")
	print("| raft | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|")
	for _, rid in raftIds do
		local all: { ledger.Row } = {}
		for _, r in byRaft[rid] do
			for _, row in r.rows do
				table.insert(all, row)
			end
		end
		local cost = ledger.cost(all)
		print(
			string.format(
				"| %s | %.1f | %s | %s | %s | %s | %s | %d |",
				rid,
				cost.reported,
				showSeconds(cost.wall, false),
				showSeconds(cost.cpu, false),
				showTokens(cost.tokens, cost.tokensOpen),
				showSeconds(cost.ai, cost.aiOpen),
				showSeconds(cost.test, false),
				cost.n
			)
		)
	end
	if pos[1] then
		local item = store.find(pos[1])
		local parsed: { ledger.Row }? = nil
		if item and item.kind == "issue" then
			parsed = rowsOf(item) or {}
		elseif item and item.kind == "raft" then
			local stageRows: { ledger.Row } = {}
			for _, member in metricsMembers(item.id) do
				local part = rowsOf(member)
				if part then
					for _, row in part do
						table.insert(stageRows, row)
					end
				end
			end
			parsed = stageRows
		end
		if parsed then
			print(`\nStages for {pos[1]}.`)
			print(
				"| stage | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|"
			)
			local stageOrder = table.clone(ledger.PHASES)
			for _, p in ledger.EXTRA do
				table.insert(stageOrder, p)
			end
			-- a phase no list holds is a stage too, after the listed ones (d0406)
			local unlistedStages: { string } = {}
			for _, row in parsed do
				if not table.find(stageOrder, row.phase) and not table.find(unlistedStages, row.phase) then
					table.insert(unlistedStages, row.phase)
				end
			end
			table.sort(unlistedStages)
			for _, p in unlistedStages do
				table.insert(stageOrder, p)
			end
			for _, p in stageOrder do
				local group: { ledger.Row } = {}
				for _, row in parsed do
					if row.phase == p then
						table.insert(group, row)
					end
				end
				if #group == 0 then
					continue
				end
				local cost = ledger.cost(group)
				print(
					string.format(
						"| %s | %.1f | %s | %s | %s | %s | %s | %d |",
						p,
						cost.reported,
						showSeconds(cost.wall, false),
						showSeconds(cost.cpu, false),
						showTokens(cost.tokens, cost.tokensOpen),
						showSeconds(cost.ai, cost.aiOpen),
						showSeconds(cost.test, false),
						cost.n
					)
				)
			end
		end
		if item and item.kind == "issue" then
			print(approval.summary(item))
		elseif item and item.kind == "raft" then
			for _, member in store.members(item.id) do
				print(approval.summary(member))
			end
		end
	end
	print("\nReview rounds per raft (design-review-NNN.md and review-NNN.md files).")
	print("| raft | design rounds | code rounds | format |\n|---|---|---|---|")
	-- one id-sorted list: the rafts store finds, and (c0116, review 001 F2) the retired ones, whose review files stay in
	-- rafts/retired/<R-id>
	local roundRows: { { id: string, line: string } } = {}
	local function formatOf(first: string): string
		if not fs.isFile(first) then
			return "none"
		end
		return if string.find("\n" .. fs.readFile(first), "\nConsequences:", 1, true)
			then "second-order"
			else "classic"
	end
	local function codeRounds(dir: string): number
		-- c0118: counted by boardview.rounds, the one rule the board's chart uses too
		local paths: { string } = {}
		for _, name in fs.readDir(dir) do
			table.insert(paths, `{dir}/{name}`)
		end
		local _, code = boardview.rounds(paths)
		return code
	end
	for _, raft in store.all("raft") do
		local first = `{raft.dir}/design-review-001.md`
		if not fs.isFile(first) then
			for _, m in metricsMembers(raft.id) do
				if fs.isFile(`{m.dir}/design-review-001.md`) then
					first = `{m.dir}/design-review-001.md`
					break
				end
			end
		end
		table.insert(roundRows, {
			id = raft.id,
			line = string.format(
				"| %s | %d | %d | %s |",
				raft.id,
				raftDesignRounds(raft),
				codeRounds(raft.dir),
				formatOf(first)
			),
		})
	end
	for _, r in retiredRafts() do
		table.insert(roundRows, {
			id = r.id,
			line = string.format(
				"| %s | %d | %d | %s |",
				r.id,
				designRoundsIn(r.dir),
				codeRounds(r.dir),
				formatOf(`{r.dir}/design-review-001.md`)
			),
		})
	end
	table.sort(roundRows, function(a, b)
		return a.id < b.id
	end)
	for _, row in roundRows do
		print(row.line)
	end
	print("\nDesign rounds per issue (design-review-NNN.md in the issue's own folder, from z-design; c0116).")
	print("| issue | raft | design rounds |\n|---|---|---|")
	for _, issue in store.all("issue") do
		local n = designRoundsIn(issue.dir)
		if n > 0 then
			print(string.format("| %s | %s | %d |", issue.id, store.readFront(issue.doc).raft or "", n))
		end
	end
	print(
		"\nSize estimates (z-design's size: against the changed lines counted, for counted issues with one)."
	)
	print("| issue | size | changed lines | ratio |\n|---|---|---|---|")
	for _, r in rows do
		local issue = store.find(r.id)
		local size = issue and raftplan.parseSize(store.readFront(issue.doc).size)
		if size then
			local changed = r.added + r.removed
			print(string.format("| %s | %d | %d | %.2f |", r.id, size, changed, changed / size))
		end
	end
	metricsLessons()
	-- f0453: a defect counts when what it fixes (`fixes:`) was done when it was captured; the facts are read here
	local reworkLib = require("./rework")
	print("")
	local defects: { reworkLib.Defect } = {}
	local reworkRows: { reworkLib.Row } = {}
	for _, r in rows do
		table.insert(reworkRows, { id = r.id, type = r.type, added = r.added, minutes = r.minutes })
		if r.type == "defect" then
			local issue = store.find(r.id)
			local front: { [string]: string } = if issue then store.readFront(issue.doc) else {}
			table.insert(defects, {
				id = r.id,
				created = front.created,
				fixes = reworkLib.fixesOf(front),
				ruled = issue ~= nil and reworkLib.isRuled(front, fs.readFile(issue.doc)),
			})
		end
	end
	local doneDay = require("./history").doneDays(process.env.ZN_TOP or ".") -- the day each item reached main
	for _, line in
		reworkLib.lines(
			reworkRows,
			reworkLib.classify(defects, doneDay, function(id: string): boolean
				local fixed = store.find(id)
				return fixed ~= nil and fixed.state == "done"
			end),
			doneDay ~= nil
		)
	do
		print(line)
	end
	-- d0415: spend a dispatcher run could not put on a ledger, kept on this machine (outside every total above)
	local found, root = pcall(mainRoot) -- outside a repository there is no dispatcher home
	local unrecorded: { string } = {}
	if found then
		unrecorded = dispatcherLib.pendingReport(dispatcherLib.homeAt(root :: string), nil, nil)
	end
	if #unrecorded > 0 then
		print(
			"\nUnrecorded dispatcher spend (this machine only, not yet on a ledger and in no total above; `./zn dispatch status <id>` says what becomes of each)."
		)
		for _, line in unrecorded do
			print(`  {line}`)
		end
	end
end

function cmd.board(pos: { string }, opts: { [string]: { string } })
	local given = opts["--out"] and opts["--out"][1]
	if #pos > 0 or (given and (given == "" or string.sub(given, 1, 1) == "-")) then
		fail("usage: board [--out PATH] [-O]  (an --out path can't start with -; write ./-x for such a file)")
	end
	if opts["--open"] and opts["-O"] then
		fail("board: --open and -O contradict each other (the page opens by default; -O only writes it)")
	end
	local out = given or ".cache/board.html"
	local dir = string.match(out, "^(.*)/[^/]*$")
	if dir and dir ~= "" then
		fs.writeDir(dir)
	end
	local page, model = board.buildWithModel()
	sh.writeReplacing(out, page)
	-- f0437: the app's themes facts, from the same read, only when this is the main checkout: a worktree's tracker is a branch's,
	-- never the app's. A stand-in checkout with no git has no main root, and that is no failure.
	pcall(function()
		if inMainCheckout() then
			require("./themewrite").refresh(mainRoot(), model, sh.git({ "rev-parse", "--short", "HEAD" }))
		end
	end)
	-- ./zn runs from the repo root, so say where a relative path really is
	if string.sub(out, 1, 1) ~= "/" then
		out = process.cwd .. out
	end
	print(out)
	if not opts["-O"] then
		local opener = if process.os == "macos" then "open" else "xdg-open"
		local ok, r = pcall(sh.run, opener, { out })
		if not ok or not r.ok then
			stdio.ewrite(`warning: could not open {out} with {opener}; the page is written\n`)
		end
	end
end

-- `dispatch …` (c0117): the dispatcher, dispatcher.luau, with the tracker's readers of origin/main.
function cmd.dispatch(pos: { string }, opts: { [string]: { string } })
	if dispatcherLib.onQuestionPause == nil then
		dispatcherLib.onQuestionPause = function(root: string)
			require("./approvewalk").refreshAll(root)
		end
	end
	local function origin(id: string): dispatcherLib.OriginItem?
		if not hasOrigin() then
			return nil
		end
		sh.run("git", { "fetch", "-q", "origin", "main" })
		local readTree, files = originTree()
		local path = if readTree then docPath(files, id) else nil
		if not path then
			return nil
		end
		local shown = sh.run("git", { "show", `origin/main:{path}` })
		if not shown.ok then
			return nil
		end
		local front = frontOf(shown.stdout)
		local state = stateOfPath(path)
		return { path = path, front = front, state = state, status = statusLib.effective(front, state) }
	end
	local function originIssueIds(): { string }
		sh.run("git", { "fetch", "-q", "origin", "main" })
		local _, files = originTree()
		local out: { string } = {}
		for _, p in files do
			local pid, rel = publish.itemPath(p)
			if pid and store.isIssueId(pid) and rel == `{pid}.md` then
				table.insert(out, pid)
			end
		end
		return out
	end
	local code = dispatcherLib.main({
		fail = fail,
		mainRoot = mainRoot,
		onGitHub = onGitHub,
		checking = checking,
		origin = origin,
		originIssueIds = originIssueIds,
		-- a PR's state for the chain's gates (c0117): only on a GitHub origin, through the real gh
		-- a pull request's merge commit (c0117: a commit on main that is vetted without being tracker state)
		prMerged = function(sha: string): boolean
			if not onGitHub() then
				return false
			end
			local r = sh.run("gh", { "api", `repos/\{owner\}/\{repo\}/commits/{sha}/pulls` })
			return r.ok and dispatchLib.prMergedFrom(r.stdout, sha)
		end,
		prView = function(branch: string): string?
			if not onGitHub() then
				return nil
			end
			local r = sh.run("gh", {
				"pr",
				"view",
				branch,
				"--json",
				"number,state,isDraft,mergeable,statusCheckRollup,headRefOid",
			})
			return if r.ok then r.stdout else nil
		end,
	}, pos, opts)
	process.exit(code)
end

-- `reap` finds this user's leaked processes (z-nile/engine/reap.luau decides; this reads `ps` and `lsof` and signals,
-- zz-test skill, "Bounded commands"). Returns true when a leak could not be stopped.
local function reapRun(opts: { [string]: { string } }): boolean
	local reapLib = require("./reap")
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

-- `reap` is also what `sync` and the gate run (`--auto`): quiet unless it stops something, a no-op inside a check run
-- (the guards protect this repository there), and never a reason for the caller to fail.
cmd["watch-bootstrap"] = function()
	watchcmd.bootstrap()
end

-- Returns once the net is known to have started (its worktree is made or reused, or another net is already running: exit 0),
-- and exits 1 with a line on stderr when it is not (the net's own error line when it exited). The net runs under ./zn run
-- and writes this kick's files in the main checkout's .cache/watch-net/. `--wait` is the kick's backstop, `--start` the net's
-- own limit on getting its worktree (seconds; flags, because an inherited variable would reach the net's own suite).
cmd["watch-kick"] = function(_: { string }, opts: { [string]: { string } })
	-- a value that is not a positive whole number is the default (watch.waitSeconds)
	local watchlib = require("../lib/watch")
	local wait = if opts["--wait"] then watchlib.waitSeconds(opts["--wait"][1]) else nil
	local start = if opts["--start"] then watchlib.waitSeconds(opts["--start"][1]) else nil
	local limit = if opts["--limit"] then watchlib.waitSeconds(opts["--limit"][1]) else nil
	if not watchcmd.kick({ wait = wait, start = start, limit = limit }) then
		process.exit(1)
	end
end

-- Edits the main checkout's `.worktree/watch-net`, never this checkout's files, and pushes a repair onto main.
-- `--ready FILE`: written when the net has its worktree (the kick that started it waits for it).
cmd["watch-net"] = function(_: { string }, opts: { [string]: { string } })
	local watchlib = require("../lib/watch")
	local ready = if opts["--ready"] then opts["--ready"][1] else nil
	local start = if opts["--start"] then watchlib.waitSeconds(opts["--start"][1]) else nil
	local limit = if opts["--limit"] then watchlib.waitSeconds(opts["--limit"][1]) else nil
	watchcmd.net({ ready = ready, start = start, limit = limit })
end

function cmd.reap(_: { string }, opts: { [string]: { string } })
	if opts["--auto"] == nil then
		if reapRun(opts) then
			process.exit(1)
		end
		return
	end
	if guarded(true) then
		return
	end
	opts["--quiet"] = { "true" }
	local ok, err = pcall(reapRun, opts)
	if not ok then
		stdio.ewrite(`reap: skipped ({err})\n`)
	end
end

-- f0421: where an item's reviews stand, in one line (engine/roundscmd.luau; no local here: main.luau is at Luau's limit)
cmd.rounds = function(pos: { string }, opts: { [string]: { string } })
	require("./roundscmd").run(pos, opts)
end

-- f0421: the model an activity runs on, in one line (engine/modelcmd.luau; no local here either)
cmd.model = function(pos: { string }, opts: { [string]: { string } })
	local mainWhy = if hasOrigin() and inMainCheckout()
		then "spend: not recorded (main checkout: run it in the item's worktree)"
		else nil
	require("./modelcmd").run(pos, opts, spend.autospendIO(mainWhy, "filed.log", dispatcherLib.homeAt))
end

-- f0475, c0494: fast read-only host/parity diagnostics and live CLI model preflight (engine/doctor.luau; no local here either)
cmd.doctor = function(pos: { string }, opts: { [string]: { string } })
	local function physicalCache(): string
		local cwd = sh.trim(process.exec("pwd", { "-P" }).stdout) .. "/"
		local at = string.find(cwd, "/.cache/", 1, true)
		return if at then string.sub(cwd, 1, at + 7) else cwd .. ".cache/"
	end
	local function guard(bin: string): string?
		if not checking() then
			return nil
		end
		if string.sub(bin, 1, #physicalCache()) ~= physicalCache() then
			local argv = { bin }
			return `refusing to start {argv[1]}: inside a check run only a CLI under this checkout's .cache may start (found {bin})`
		end
		return nil
	end
	require("./doctor").run(pos, opts, guard)
end
cmd["check-design"] = function(pos: { string })
	require("./checkdesigncmd").run(pos)
end

function cmd.work(pos: { string }, opts: { [string]: { string } })
	local workLib = require("./work")
	local workread = require("./workread")
	for k in opts do
		if k ~= "--released" and k ~= "--one" and k ~= "--gave" and k ~= "--ui" then
			fail(
				`usage: work [<R-id>|<issue-id>|<tributary>] | next [--released <n>] [--gave <unit>] [--one] [<R-id>|<issue-id>|<tributary>] | graph <R-id> | queue | status (unknown option {k})`
			)
		end
	end
	local released = 0
	if opts["--released"] then
		local raw = opts["--released"][1]
		local n = tonumber(raw)
		if not n or n < 0 or not string.match(raw, "^%d+$") then
			fail("usage: work next --released <n>")
		end
		released = n :: number
	end
	local function skillBody(text: string): string
		if string.sub(text, 1, 4) ~= "---\n" then
			return text
		end
		local close = string.find(text, "\n---\n", 5, true)
		if not close then
			return text
		end
		return string.sub(text, close + 5)
	end
	local sub = pos[1]
	-- The folder ./zn was run from (ZN_CWD). A project folder keeps that project's tracker root;
	-- the checkout root, and any other folder, keeps nil and the queue is every project.
	local function scopeOf(): string?
		local here = hereDir()
		if here == "" then
			return nil
		end
		local p = projects.inDir(projects.load(), here)
		return if p then p.root else nil
	end
	-- f0420: a theme at a time. A word that is no raft or ticket id must name a tributary of the project the folder holds
	-- (or of every project); one that does not is refused, naming the valid ones.
	local function themeOf(word: string): string
		local names: { string } = {}
		for _, name in listTributaries(scopeOf()) do
			if name ~= tributaries.EARLIER then
				table.insert(names, name)
			end
		end
		if word == tributaries.EARLIER then
			fail(
				`work: {word} holds only finished units, so there is nothing to work in it; tributaries: {table.concat(
					names,
					", "
				)}`
			)
		end
		if not table.find(names, word) then
			fail(
				`work: {word} is not a raft, a ticket or a tributary here; tributaries: {table.concat(
					names,
					", "
				)}`
			)
		end
		return word
	end
	if sub == "queue" then
		if #pos ~= 1 or opts["--released"] or opts["--one"] or opts["--ui"] then
			fail("usage: ./zn work queue")
		end
		if hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		local queued = workread.collect(nil)
		queued.scope = scopeOf()
		for _, line in workLib.queue(queued) do
			print(line)
		end
		return
	end
	if sub == "status" then
		if #pos ~= 1 or opts["--released"] or opts["--one"] or opts["--ui"] then
			fail("usage: ./zn work status")
		end
		if hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		local statusRafts = workLib.kept(workread.collect(nil).rafts, scopeOf())
		local lines = workLib.status(statusRafts)
		if #lines == 0 then
			print("nobody holds a raft")
		else
			for _, line in lines do
				print(line)
			end
		end
		-- f0424: the live layer's workers, when its daemon answers and has any (a read: it never starts one)
		local live = require("./liveview").slim(require("./livecall").snapshot())
		if live and #live.workers > 0 then
			for _, line in require("./liveview").workerLines(live) do
				print(line)
			end
			-- f0421 step 8b: a unit whose next activity no registered worker's CLI can deliver, and what it waits for
			for _, line in require("./workerlive").waitingLines(statusRafts, live.workers) do
				print(line)
			end
			-- a unit held by a quiet worker: who holds it, and the command that frees it when that worker is gone
			for _, line in require("./liveview").heldLines(live, nil, true) do
				print(line)
			end
		end
		return
	end
	if sub == "graph" then
		if
			#pos ~= 2
			or opts["--released"]
			or opts["--one"]
			or opts["--ui"]
			or not string.match(pos[2], "^R%d%d%d%d$")
		then
			fail("usage: ./zn work graph <R-id>")
		end
		if hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		print(require("./workgraph").of(workread.collect(nil), pos[2]))
		return
	end
	if sub == "next" then
		local asked: string? = pos[2]
		local theme: string? = nil
		if #pos > 2 or opts["--ui"] then
			fail("usage: ./zn work next [--released <n>] [--one] [<R-id>|<issue-id>|<tributary>]")
		end
		if asked and not (string.match(asked, "^R%d%d%d%d$") or string.match(asked, "^[fdc]%d%d%d%d$")) then
			if opts["--one"] then
				fail("usage: ./zn work next --one [<R-id>|<issue-id>]")
			end
			theme = themeOf(asked)
			asked = nil
		end
		if hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		local input = workread.collect(asked)
		input.scope = scopeOf()
		input.tributary = theme
		input.released = released
		input.givenBack = if opts["--gave"] then opts["--gave"][1] else nil
		-- f0420: a named raft is walked with its dependencies, unless --one asks for its own next action, and always
		-- under ZN_DISPATCH=1: the dispatcher runs one raft at a time
		input.one = opts["--one"] ~= nil or (process.env.ZN_DISPATCH or "") ~= ""
		-- f0420: a worker of the live layer leaves the units other workers hold to them and claims the one it is given
		local decision = require("./workerlive").decide(workLib, input)
		-- f0399: who carries what, so another session of this person does not resume it unnamed
		local session = input.session or ""
		if session ~= "" then
			local checkout = workread.mainCheckout()
			local item = if decision.raft ~= "" then decision.raft else decision.ticket
			local idle = decision.action == "end" or decision.action == "wait" or decision.action == "none"
			if asked then
				workread.carry(
					checkout,
					if item ~= "" then item else asked,
					if idle then nil else session,
					session
				)
			elseif item ~= "" and not idle and decision.action ~= "release" then
				workread.carry(checkout, item, session)
			end
		end
		print(workLib.report(input, decision, projects.load()))
		return
	end
	local isId = sub ~= nil
		and (string.match(sub, "^R%d%d%d%d$") or string.match(sub, "^[fdc]%d%d%d%d$")) ~= nil
	if opts["--released"] or opts["--one"] or #pos > 1 then
		fail(
			"usage: ./zn work [<R-id>|<issue-id>|<tributary>] | next [--released <n>] [--one] [<R-id>|<issue-id>|<tributary>] | graph <R-id> | queue | status"
		)
	end
	local themed: string? = if sub ~= nil and not isId then themeOf(sub) else nil
	if opts["--ui"] and (process.env.ZN_WORK_UI_OPENED or "") ~= "1" then
		if process.env.ZN_LIVE == "off" then
			stdio.ewrite("zn work --ui: live UI disabled (ZN_LIVE=off)\n")
		else
			local znBin = `{workread.mainCheckout()}/zn`
			if fs.isFile(znBin) then
				local appRes = process.exec("bash", { znBin, "app", "--open", "--url-stderr" })
				if appRes.stderr ~= "" then
					stdio.ewrite(appRes.stderr)
				end
			end
		end
	end
	require("./workerlive").register() -- f0420: the session is a worker from the moment it starts (silent, best effort)
	local path = "z-nile/skills/z-work/SKILL.md"
	if not fs.isFile(path) then
		fail(`no {path}`)
	end
	stdio.write(skillBody(fs.readFile(path)))
	if themed then
		print(
			`This session's theme is the tributary {themed}. Pass it to every ./zn work next: ./zn work next {themed}.`
		)
	elseif sub then
		local what = if string.match(sub, "^R") then "raft" else "issue"
		print(`This session's {what} is {sub}. Pass it to every ./zn work next.`)
		if what == "raft" then
			if hasOrigin() then
				sh.git({ "fetch", "--quiet", "origin", "main" })
			end
			print(require("./workgraph").of(workread.collect(nil), sub))
		end
	end
end

local args = table.clone(process.args)
if args[1] == "--" then
	table.remove(args, 1)
end
local name = args[1]
local handler = name and (cmd :: any)[name]
if not handler then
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
}
if not READ_ONLY[name :: string] then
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
			["--note-stdin"] = false,
			["--hash"] = true,
			["--owner-apply"] = false,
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
	require("./workerlive").beat()
end
local ok, err = pcall(handler, pos, opts)
if not ok then
	fail(`tracker {name}: {err}`)
end
