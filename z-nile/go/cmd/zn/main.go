// Command zn is z-nile's one program: every command runs in Go. A checkout's root ./zn shim builds it into
// <checkout>/.cache/bin/zn and runs it, naming the checkout in ZN_LAUNCHER_TOP; znbuild.sh builds the standalone zn,
// which carries the web app, the tracker templates and the vendored renderer (internal/assets).
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"znile/internal/agentenv"
	"znile/internal/assets"
	cmdcheckdesign "znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	cmdgocache "znile/internal/cmd/gocache"
	"znile/internal/cmd/guardutil"
	cmdhook "znile/internal/cmd/hook"
	cmdhooks "znile/internal/cmd/hooks"
	cmdkzone "znile/internal/cmd/kzone"
	cmdquery "znile/internal/cmd/query"
	cmdreap "znile/internal/cmd/reap"
	"znile/internal/cmd/replacefile"
	cmdrun "znile/internal/cmd/run"
	cmdsync "znile/internal/cmd/sync"
	cmdtalk "znile/internal/cmd/talk"
	cmdtmp "znile/internal/cmd/tmp"
	cmdwrap "znile/internal/cmd/wrap"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/livecmd"
	"znile/internal/store"
	"znile/internal/termstyle"
	"znile/internal/workprofile"
)

// build is stamped by the build with -ldflags -X main.build=<id>.
var build = "dev"

// znileCommit is stamped by znbuild.sh with -ldflags -X main.znileCommit=<sha>.
var znileCommit = ""

// exitRefused is zn's own refusal: the commands use 1 constantly.
const exitRefused = 4

// usage is 'zn --help': every command zn runs.
const usage = `usage: zn <command> ... (zn <command> -h prints that command's entries)
  [--no-color | --color=auto|always|never]      control ANSI color and terminal layout (auto|always|never)
  new issue <f|d|c> <slug> [--raft R0010] [--wait --found "<where>" [--before <id>]] [--with <id> --found "<where>" [--before <member>]] [--desc "<line>"] [--fixes <ids>] [--project <name>] [--approval <auto|post-code|pre-code|both>] [--cohort <slug>]
                                                create an issue (emergent if the raft is active; --wait adds a waiting
                                                issue to an active raft; --with binds at design time) in the project
                                                whose folder you are in, or --project (refused elsewhere)
  reject <issue-id> --lesson <skill/slug>       reject a waiting added issue with a not-worth-doing lesson (human terminal only)
  new raft <feature|defect|chore> <slug> <issue>... [--single] [--project <name>]
                                                make a raft of new issues (claimed with it) or prepared ones (z-raft)
  pdi <new|list|show|report|check|promote|close> ...
                                                record a read-only hunch investigation under <root>/pdis/, verify write isolation, promote to z-idea, or close
  fold <R-id> <issue>...                        put prepared, raftless issues into a prepared backlog raft (z-raft)
  unfold <R-id> <issue>...                      take members out of a backlog raft, back to no raft (z-raft)
  recombine <keeper> <other> [<issue>...]       move the other backlog raft's members (all, or those named) into the
                                                keeper; retire the other when it ends up empty (z-raft)
  release <R-id> [--force]                      give back a rafting claim: what carries its stamp goes back to
                                                prepared (design ready) or new (z-raft)
  release [--dry-run] [--tag <name>] [--repo <owner/repo>] [--out-dir <dir>]
                                                build zn from origin/main and publish it as a GitHub Release
  raft-plan [--apply] [--closure <id>]          propose concept-coupled new raft / fold commands (--apply executes them; --closure scopes to one id's depends_on closure)
  rebalance-tributaries [--project <name>] [--apply]
                                                preview or assign unassigned/absent open idle backlog tickets to
                                                tributaries.toml (--apply runs in a worktree only)
  tributary-describe [--project <name>] [--tributary <name>] [--refresh] [--force] [--quiet] [--cli <name>] [--json]
                                                generate, cache, and print didactic descriptions for tributaries
  status [<id>] [<to>]                          list statuses on origin/main, show one, or move one (new|preparing|prepared; ready claims active)
  block <id> <reason> [--layer <issue>] [--stage <stage>] [--avoidable <verdict>] [--avoidable-reason <text>] [--check-cost]
                                                block a preparing or active item on origin/main with its escalation note
  resolve <id> <decision> [--answer <text>|--answer-file <path>] [--said <text>] [--title <text>] [--rule <Fn>=<ruling>]...
                                                resolve a blocked item on origin/main (amend-design|approve|split|retry|abort)
  rulings <id>                                  apply recorded ## Resolution rulings from the escalation note to ## Open to the human
  close <issue> --reason "<why>" [--carry]      close an issue as won't do: publish its closed status and wont_do: reason
                                                (--carry: edit this tree only, merged by the branch's pull request)
  sync [--fetch | --sync-board]                 bring origin/main into this checkout (--fetch: update origin/main only; --sync-board: wait for board refresh)
  publish [-m <message>] [--capture|--prep|--raft <id>]
                                                in a capture worktree (or from a stage): merge origin/main, run the gate, push to main
  land [-m <message>] [--capture|--prep|--raft <id>]
                                                deprecated compatibility alias for publish
  merge-ready [<pr>] [--base <sha>] [--head <sha>] [--main <ref>]
                                                exit 0 when main has not moved or gained only tracker-only commits
                                                disjoint from the PR (offline with no <pr>, read-only)
  stage <id> [--kind capture|prep|raft] | stage status <id> | stage drop <id>
                                                open, inspect, or drop a worktree-free stage
  stamp <state>                                 print a fresh status stamp (diagnostics)
  run [--time S] [--cpu S] -- <command>         run a command that stops at its limits, when it ends and when you do
                                                (the bounded runner; it runs in the caller's folder)
  reap [--dry-run] [--min-age S] [--root DIR]... [--under PID | --session-end] [--conversation ID] [--log FILE] [--quiet] [--auto]
                                                stop this user's leaked tool processes: orphans, commands past their
                                                zn run deadline, and (at a session end) the session's own
  replace-file [--] <dest> [<src>]              replace <dest> atomically with <src> or standard input (a link is
                                                replaced, never followed; a folder is refused)
  tmp <new|root|verify|sweep|jail|rm|leftovers> manage temporary trees under .cache/.tmp
  kzone [--guard | --json]                        print or guard the macOS data.kalloc.1024 kernel zone count
  gocache prune [--dir <path>] [--min-bytes <n>] [--dry-run] [--json]
                                                safely remove Go testlog (# test log) data entries from GOCACHE
  wrap -- git|gh <args...>                      the dispatch wrappers' rules (z-nile/bin/git, z-nile/bin/gh): run the
                                                real git or gh, refusing what a dispatched step may not do
  find <id>                                     print the item's current directory (from where zn was run)
  list [backlog|active|done|closed] [<tributary>] [--project <name>]
                                                list items: of --project, of the project whose folder you are
                                                in, or of every project at the checkout's root
  members <R-id>                                print directories of every issue in the raft (from where zn was run)
  busy [<path>...]                              list what holds <path>s (default: every project root and promoted-spec
                                                folder): rafts active on origin/main, branches and worktrees that
                                                change them; exits 1 when anything does (read-only)
  check <id>                                    run an item's check.sh (a raft runs its own)
  check-design <id|R-id>                        lint an issue's or raft's design (checks (a)-(d))
  go-status                                     print the command inventory, engine Luau line counts, per-tree spec reach counts, and naming helpers
  questions [--all] [--project <name>]          aggregate open dispatch questions.md files and Open to the human sections into one markdown view (read-only)
  taste mine [--last N]                         print the latest N owner rulings on origin/main as taste candidates (read-only)
  reach-check [--root <dir>] [--base <ref>]     the cutover's invariant: no engine Luau, lib Luau or Perl, retired script or
                                                Lune packaging, and no live spec naming them (problems on stderr, exit 1)
  renumber <old|item directory> [<new>]         step an id (conflict resolution), or one copy of a duplicated id;
                                                <new> defaults to the next free number (.trackers/next, by one)
  audit                                         check the whole tracker tree: duplicates, documents, the counter
  backtest --check "<cmd>" [--check "<cmd>"]... [--project <name>] [--limit <n>] [--timeout <sec>] [--json]
                                                run check commands against done/d* pre-fix commits and main (read-only)
  compact [--force]                             renumber every item from 0001 (a fresh worktree on origin/main)
  remap                                         bring a branch from before a compaction onto the new ids
  migrate                                       rename legacy-named documents to <ID>.md (adds slug: to the frontmatter)
  approve <issue-id>... [--check|--publish|--dry-run]
                                                record the human's approval, check it, publish it, or verify all preconditions read-only
  explain <issue-id>                            check an issue's explainer page against its current contract
  approve --wait --until <epoch> [--time <seconds>] <issue-id>...
                                                wait for local or remote approval within a bounded arm and deadline
  approve [<R-id>] [--walk <issue-id>] [--queue]
                                                walk the owner through every ticket that waits for approval (a raft, one
                                                ticket, or the folder's project): writes a run, starts the CLI on it, then --apply
  approve --ruling <run> <issue-id> approve|change ...   a session writes one ruling; it records nothing
  approve --apply <run>                         the person's y/N for each ruling in a terminal; only this records
  approve --digest <run>                        apply only the low-risk digest ruling of a run (human terminal only)
  approve --rules [--project <name>]            list origin/main approval rules and history-only proposals (read-only)
  approve --rule-approve|--rule-reject|--rule-revoke <rule-id> [--project <name>]
                                                approve, reject, or revoke a low-risk rule on origin/main (human terminal only)
  rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons
                                                send an issue back to idea, design or code (human terminal only)
  rule <issue-id> <finding-ref> --note "<text>" publish a single owner Ruled (user, YYYY-MM-DD): line onto origin/main (human terminal only)
  guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text>
                                                record one guess in the issue's guesses.md (commits nothing)
  guesses <issue-id|R-id> [--check]             print each issue's guesses and its approval state (--check: do they parse)
  decision <add|none|show|check> <issue-id>     manage or inspect an issue's didactic decisions.md walkthrough
  ready <R-id|issue-id> [--on <R-id>]... [--optimistic]  claim the raft (up to 3 --on bases), move it to active/ on origin/main, write <root>/rafts/active/<R>/prompt.md
  stop <R-id>                                   give back a readied or started raft: move it out of active/ on origin/main, remove its prompt
  stop <issue>                                  give back one active issue whose raft is retired, missing or empty
  start <R-id>                                  open the next layer: branch R0010/1/c0010, claim commit, draft PR on the layer below
  finish <issue-id>                             make that layer one commit ("<issue>: <title>") once its checks are green,
                                                and write that ticket's watch files from the layer's own diff
  restack <R-id> [--continue | --abort | --cascade]  rebase each layer onto the one below, keeping every commit; stop at the first conflict, lost commit or red check; --cascade restacks and re-checks stacked upper rafts
                                                for you to resolve, then --continue; --abort puts every branch back; a red check stops
  salvage <R-id> --from <stopped-R-id>          cherry-pick eligible unraised layers from a raise-stopped raft into <R-id>
  stack <R-id> | status [<tributary>] | resolve <R-id> --action continue|restack|drop  print layers, tributary chains, or resolve a held stack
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
                                                stop a running step (its process group), rerun the failed step, show it; retry takes --answer "<text>" | --answer-file <path>, and --forget-exchange sets a damaged exchange aside
  done <R-id> [--stage]                         land the stack: one --no-ff merge onto main, one binding commit (--stage: rehearse merge and gate, roll back, record staged.md)
  watch-bootstrap                               write every spec's watch file from the commit that added it (once)
  watch-kick [--wait S] [--start S] [--limit S]    start watch-net after a merge or landing; returns once it has its worktree, or says why not (log: .cache/watch-net/)
  watch-net [--ready FILE] [--start S] [--limit S] run every project's fast suite on current main, then the slow tier,
                                                and push a missed test's files or a slow-tier defect onto main
                                                (S: positive whole seconds, else the default; --limit lowers the time the net's rounds may use, at most and by default 3600)
  watch-check                                   check every watch file (one problem per line, exit 1)
  watch-trace                                   rewrite watch files from the specs a run traced
  worktree <R-id|name>                          create or reuse .worktree/<R-id|name>: a raft's is detached until a layer exists, then on that layer
  worktree-prune [--all-merged]                 remove worktrees of rafts that are done on main (--all-merged: also clean merged/closed prep/capture/raft and >7d scratch worktrees)
  workstreams <R-id>                            plan parallel workstreams (waves) for a raft
  plan <show|set|add|remove|move|check> ...     manage per-tributary delivery order files (<root>/plans/<tributary>.toml)
  promote-check <R-id|issue-id>                 dry-run: would promoted acceptance specs pass type check + meta + spec-isolation?
  prompt <R-id> [--path]                        print a readied raft's prompt.md (--path: its path)
  work [<R-id>|<issue-id>|<tributary>] [--ui] [--prefer <model-or-family>]   print the z-work skill (the worker a person starts; --ui opens the web app). With a raft, also its graph; with an issue, that issue; with a tributary, that theme.
  work next [--fresh] [--released <n>] [--gave <unit>] [--one] [--optimistic] [--cli <name>] [--prefer <model-or-family>] [<R-id>|<issue-id>|<tributary>]
                                                the one next action. Nothing named: the next step of any ticket in this folder's project, or any project from the checkout root (most unblocking first). A tributary named: the same, limited to its units and the units they depend on. A raft named: the next step of the raft or of a raft it waits on (--one: the raft's own). --cli none returns only mechanical actions
  work wait [--timeout <s>] [--cli <name>] [<R-id>|<issue-id>|<tributary>]
                                                wait for deliverable work without polling a model (exit 0 when claimed, 75 on timeout)
  work run --cli <name> [--once] [--max <n>] [--for <s>] [<R-id>|<issue-id>|<tributary>]
                                                loop claiming and running fresh headless sessions (summary line on exit)
  work release <unit> [--back]                  release a worker's live claim (refuses dirty or unpushed worktrees)
  work fanout [--dry-run] [--json] [--fresh] [--concurrency <n>] [--max-waves <n>]
                                                plan or run bounded parallel idea/design dispatches and disjoint ready rafts, isolating stopped items and dependents
  work graph <R-id>                             the raft and every unit it waits on, by band, with what each needs and what is owed
  work queue                                    one line per raft in that same set that work next will not take, the first reason
  work status                                   who holds which raft in that same set, which layer, since when
  capture <id>                                  print the item's document as captured (read-only)
  design-record <issue-id>                      print the issue's 12-hex design record hash from the work tree or stage (read-only)
  who <id>                                      print the item's provenance, from git and its record (read-only)
  model <activity|alias> [--risk easy|normal|risky | --for <id>] [--cli <name>]
                                                print the one line naming the model, effort and context the CLI runs it on (exit 1: it cannot deliver it)
  model --can [--cli <name>]                    print every activity/level the CLI can deliver, comma-separated
  model --consent <cli>                         record human consent for one-step-down model substitutes on <cli> (human terminal only)
  rounds <issue-or-raft-id> [--kind design|code|final]
                                                print where the item's reviews stand: the next round, the answer, or settled
  idea <id> [--text <rough>] [--cli <name>]     write the idea as checkable outcomes, challenge it up to [rounds] idea times, revise each round
  eval <target> [--trials N] [--model <alias>]... [--holdout] [--cli <name>] [--judge-cli <name>]... [--case <glob>] [--parallel N] [--dry-run]
                                                run a locked eval suite (also --relock --reason, --set-baseline <report.json>)
  metrics [<id>] [--include-active]            cost per issue and rework %; with an id, its approvals
  stats [--measure <m>] [--divide-by <d>] [--slice <s>] [--bucket <hour|day|week|month|year>] [--range <r>] [--from <d>] [--to <d>] [--json] [--refresh] [--views|--view <n>|--save <n>|--delete-view <n>]
                                                interactive stats explorer facts, queries, and saved views
  outcome <record|list> ...                     record or list post-merge outcomes in <root>/outcomes.md
  live <op> [flags]                             the live layer (register, beat, claim, status, app, shutdown, ...): its daemon
  app [--open] [--owner] [--board] [--port N] [--page FILE]
                                                make the live daemon serve the app on 127.0.0.1 (opt-in; starts the daemon if none runs) and
                                                print its URL; --open also opens the browser; --board serves .cache/board.html at /board
  talk <address> [--check] [--window] [--cli <name>] [--note-file FILE] [--dry-run]
                                                start the configured AI CLI with an item's context pack (read-only)
  board [--out PATH] [-O]                       write the tracker as one HTML page (default .cache/board.html)
                                                and open it in the browser; -O only writes it
  budget [<tributary>]                          report per-tributary period, spend, envelope, hard cap, and review state (read-only)
  lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--for <id> [--limit <K>] | --diff | --paths <p>...] [--mode design|raft|final] [--full] [<word>...]
                                                list skill lessons; also --tags, --check, --graduate, --stats, --stale, --rounds <id>, --check-review <path>, --uncovered <id>..., --escapes <id>..., --unattributed <id>..., and --approval [<id>|<word>...] [--limit <n>]
  skills [--check]                              link .claude/skills/<name> to every skill folder (z-nile/skills,
                                                <project>/skills) and write .agents/skills.json; --check writes nothing and exits 1 on a problem
  doctor [--parity] [--models]                  fast read-only host and repository parity check (--parity: repo parity only; --models: live CLI model catalog preflight)
  dream [--since <N><d|w|m|q|y>] [--cli <name>] | dream schedule on [--cli <name>]|off|status
                                                run a dream pass over recent tracker history, or manage its schedule
  affected [--go | --static | --touches <path>... | --project <name> | ...]
                                                the specs and stages a change reaches (the gate's selector)
  roots [--projects | --luau-dirs [<name>...] | --place-dirs <home>]  every project root, the registry's rows, the folders the format and lint stages read, or the src/ folders only another place of a home maps
  specs run|scope ...                           the spec runner's selection and scope (the gate's)
  preflight [--list]                            the checks a delivery runs before its first step
  guard-bash                                    judge one tool call on standard input (the pre-bash hook)
  hook <pre-bash|post-edit|post-steps|session-end>
                                                run an agent hook subcommand in the caller's folder without spawning lune or perl
  hooks [--check]                               install origin/main's reference-transaction hook (it refuses commits under
                                                a fixture identity) in the git directory every worktree shares;
                                                --check writes nothing and exits 1 on a problem
  vacuous-exempt [-- [--write | --check | --gate-needed <old> <new>]]
                                                the items exempt from the vacuous-spec rule
  local-limit                                   the local CPU and memory limits the gate's stages run under
  settings --gate <key>                         print one gate switch of origin/main's z-nile/settings.toml
  proof-cache <sub> ...                         the gate's proof receipts: what a passing run proved, and its check
  static-cache luau-targets|check|record ...    the static checks' change-keyed receipts
  init [--models] [--scratch [--scratch-dir <path>] [--scratch-quota <size>]] [--gitignore] [--track-harness] [--fork <remote>] [--upstream <remote>] [--project <name>] [<tracker-address>]
                                                set a host repository up with a tracker of its own
  install [--skills-only]                       build zn from origin/main and install it onto PATH (~/.local/bin/zn, or /usr/local/bin/zn as root) and refresh user-level skills
  upgrade                                       replace the installed zn with the latest GitHub Release
  version                                       print zn's build, platform and z-nile commit`

// deps are the things run touches outside itself, so a test can stand in for each.
type deps struct {
	ctx               context.Context                                 // the command's context, carrying its git session (nil: context.Background())
	hasAssets         func() bool                                     // the binary carries its static files (assets.HasEmbedded): a standalone zn
	extractApp        func(cacheRoot string, uid int) (string, error) // assets.ExtractApp
	replaceWith       func(path string, argv, env []string) error
	env               []string
	stdin             io.Reader
	stdout            io.Writer
	stderr            io.Writer
	cwd               func() (string, error) // the folder zn is run in
	lookup            host.Lookup            // what GitHub says about the host's remotes (zn init)
	getuid            func() int
	executable        func() (string, error)
	sysBinPath        string
	stdinIsTTY        func() bool
	stdoutIsTTY       func() bool
	colorMode         string
	runApp            func(args []string, opts livecmd.Options) int
	lowerCPU          func(uint64)
	originZnileCommit func(top string) string
	statOwner         func(path string) (bool, int)
	binVersionCommit  func(path string) string
	rebuildZn         func(top, commit, out string) error
	embeddedSkills    func() map[string][]byte
	refreshSkills     func(bin, home string) error
	userSkillsCurrent func(home, commit string) bool
	onHostNative      func(dir string, env []string)
	// reapExec and reapSignal stand in for reap's process listing and signals in tests; nil runs the real ones.
	reapExec   func(ctx context.Context, dir string, env []string, name string, args ...string) (stdout, stderr string, exitCode int, err error)
	reapSignal func(pid int, sig syscall.Signal) error

	// shimTop is the checkout whose root ./zn shim started this binary (ZN_LAUNCHER_TOP), "" for a standalone zn.
	shimTop string
	// launcherTop is the checkout a command runs in when the shim named one: shimTop, or for `work` the other
	// worktree of the same repository the caller stands in. "" means git's top of the caller's folder.
	launcherTop string
}

func main() {
	host.Prompts = terminalOf(os.Stdin) >= 0 // zn's own git may ask for a login only where a terminal is
	os.Exit(run(os.Args[1:], deps{
		hasAssets:   assets.HasEmbedded,
		replaceWith: syscall.Exec,
		env:         preferRealGit(os.Environ()),
		stdin:       os.Stdin,
		stdout:      os.Stdout,
		stderr:      os.Stderr,
		cwd:         osCwd,
		lookup:      ghLookup(runGH),
		getuid:      os.Getuid,
		executable:  os.Executable,
		stdinIsTTY:  func() bool { return terminalOf(os.Stdin) >= 0 },
		stdoutIsTTY: func() bool { return terminalOf(os.Stdout) >= 0 },
		lowerCPU:    lowerCPULimit,
	}))
}

// preferRealGit puts a real git ahead of Apple's xcrun shim on PATH (d0634), as the shell launcher did first of all.
func preferRealGit(env []string) []string {
	for i, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			out := append([]string(nil), env...)
			out[i] = "PATH=" + gitx.PreferRealGitPath(v)
			return out
		}
	}
	return env
}

func versionLabel() string {
	if len(znileCommit) >= 12 {
		return znileCommit[:12]
	}
	return build
}

// selfHelpCommands are commands whose own handler prints pinned custom or subcommand-aware help.
var selfHelpCommands = map[string]bool{
	"approve":      true,
	"eval":         true,
	"gocache":      true,
	"hook":         true,
	"kzone":        true,
	"merge-ready":  true,
	"outcome":      true,
	"questions":    true,
	"release":      true,
	"replace-file": true,
	"rework":       true,
	"run":          true,
	"tmp":          true,
	"upgrade":      true,
}

// isCommand says name is one of zn's commands (nativeGoCommands).
func isCommand(name string) bool {
	for _, c := range nativeGoCommands {
		if c == name {
			return true
		}
	}
	return false
}

// run is zn. The commands that read no tracker (help, version, run, replace-file, wrap, init, install, upgrade, a
// GitHub release, live, app) run first, in the caller's folder; every other command goes through the front door (a
// host's tracker) or runs in the checkout it was asked of.
func run(args []string, d deps) int {
	// One git session per command (f0643 R18): its Readers serve the command's reads of each repository through one
	// process, and its end closes them.
	ctx, end := gitx.StartSession(d.context())
	defer end()
	d.ctx = ctx
	if d.hasAssets == nil {
		d.hasAssets = assets.HasEmbedded
	}
	if d.extractApp == nil {
		d.extractApp = assets.ExtractApp
	}
	d = withLauncher(args, d)
	if _, set := workprofile.RawFromEnv(d.env); set {
		top := d.launcherTop
		if top == "" {
			if t, _, ok := d.repoTop(callerCwd(d), d.env); ok {
				top = t
			} else {
				top = callerCwd(d)
			}
		}
		if _, err := workprofile.FromEnv(d.context(), top, d.env); err != nil {
			fmt.Fprintln(d.stderr, err.Error())
			return 2
		}
	}
	if len(args) == 0 {
		return printUsage(d)
	}
	for len(args) > 0 && (args[0] == "--no-color" || args[0] == "--color" || strings.HasPrefix(args[0], "--color=")) {
		if args[0] == "--no-color" {
			d.colorMode = string(termstyle.ColorNever)
			args = args[1:]
		} else if val, ok := strings.CutPrefix(args[0], "--color="); ok {
			m, perr := termstyle.ParseColorMode(val)
			if perr != nil {
				fmt.Fprintln(d.stderr, perr.Error())
				return 2
			}
			d.colorMode = string(m)
			args = args[1:]
		} else {
			if len(args) < 2 {
				fmt.Fprintln(d.stderr, "--color requires a value (auto, always, or never)")
				return 2
			}
			m, perr := termstyle.ParseColorMode(args[1])
			if perr != nil {
				fmt.Fprintln(d.stderr, perr.Error())
				return 2
			}
			d.colorMode = string(m)
			args = args[2:]
		}
	}
	if len(args) == 0 {
		return printUsage(d)
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		return printUsage(d)
	}
	if isCommand(args[0]) && !selfHelpCommands[args[0]] && cli.WantsHelpFor(args[0], args[1:]) {
		if err := cli.RecordSpecTrace(cli.EnvLookup(d.env, "ZN_SPEC_TRACE"), args[0]); err != nil {
			fmt.Fprintln(d.stderr, err.Error())
			return 2
		}
		if text, ok := cli.UsageOf(usage, args[0]); ok {
			fmt.Fprintln(d.stdout, text)
		} else {
			fmt.Fprintln(d.stdout, usage)
		}
		return 0
	}
	switch args[0] {
	case "version":
		if len(args) > 1 {
			fmt.Fprintln(d.stderr, "usage: zn version")
			return 2
		}
		fmt.Fprintln(d.stdout, versionLine())
		return 0
	case "init":
		return runInit(args[1:], d)
	case "install":
		return runInstall(d, args[1:])
	case "upgrade":
		return runUpgrade(args[1:], d)
	case "run":
		return runBounded(args[1:], d)
	case "replace-file":
		return replacefile.Run(args[1:], d.stdin, d.stdout, d.stderr)
	case "gocache":
		return cmdgocache.Run(d.context(), args[1:], cmdgocache.Options{
			Env:    d.env,
			Stdout: d.stdout,
			Stderr: d.stderr,
		})
	case "tmp":
		return cmdtmp.Run(context.Background(), args[1:], cmdtmp.Options{
			Cwd:    callerCwd(d),
			Env:    d.env,
			Stdin:  d.stdin,
			Stdout: d.stdout,
			Stderr: d.stderr,
		})
	case "wrap":
		return runWrap(args[1:], d)
	case "hook":
		if err := cli.RecordSpecTrace(cli.EnvLookup(d.env, "ZN_SPEC_TRACE"), "hook"); err != nil {
			fmt.Fprintln(d.stderr, err.Error())
			return 2
		}
		return runHook(args[1:], d)
	case "kzone":
		if err := cli.RecordSpecTrace(cli.EnvLookup(d.env, "ZN_SPEC_TRACE"), "kzone"); err != nil {
			fmt.Fprintln(d.stderr, err.Error())
			return 2
		}
		return runKzone(args[1:], d)
	case "live", "app":
		return runLive(args, d)
	case "release":
		if isGitHubReleaseArgs(args[1:]) {
			return runRelease(args[1:], d)
		}
	case "sync":
		if len(args) >= 2 && args[1] == "--board-detach" {
			if len(args) < 3 || args[2] == "" {
				fmt.Fprintln(d.stderr, "sync: --board-detach requires mainRoot")
				return 2
			}
			if err := cmdsync.RunDetach(args[2], d.env); err != nil {
				fmt.Fprintf(d.stderr, "sync: %v\n", err)
				return 1
			}
			return 0
		}
	}
	if !isCommand(args[0]) {
		if err := cli.RecordSpecTrace(cli.EnvLookup(d.env, "ZN_SPEC_TRACE"), "usage"); err != nil {
			fmt.Fprintln(d.stderr, err.Error())
			return 2
		}
		fmt.Fprintf(d.stderr, "unknown command: %s\nrun zn --help for the commands\n", args[0])
		return 1
	}
	if d.launcherTop == "" && wantsFrontDoor(args) {
		tracker, err := locate(d)
		if err != nil { // refused before any git write
			fmt.Fprintf(d.stderr, "zn: %v\n", err)
			return exitRefused
		}
		if tracker != nil {
			if !allowedInAHost(args) {
				what := args[0]
				switch {
				case what == "new" && len(args) > 1:
					what += " " + args[1]
				case what == "status": // P8(b): it edits the ticket in zn's worktree, which no tracker merge carries yet
					what = "status <id> prepared (it edits tracked files in zn's worktree, and the tracker merge that would carry them is not built yet)"
				}
				return refuseInHost(what, d)
			}
			return runInTracker(args, d, tracker)
		}
	}
	return runLocal(args, d)
}

// context is the command's context: the one run made, carrying its git session.
func (d deps) context() context.Context {
	if d.ctx != nil {
		return d.ctx
	}
	return context.Background()
}

// versionLine is `zn version`: the build, the platform and, when stamped, the z-nile commit it was built from.
func versionLine() string {
	line := fmt.Sprintf("zn %s %s/%s native", versionLabel(), runtime.GOOS, runtime.GOARCH)
	if znileCommit != "" {
		line += " z-nile " + znileCommit
	}
	return line
}

// printUsage prints every command on stdout and exits 0.
func printUsage(d deps) int {
	if err := cli.RecordSpecTrace(cli.EnvLookup(d.env, "ZN_SPEC_TRACE"), "usage"); err != nil {
		fmt.Fprintln(d.stderr, err.Error())
		return 2
	}
	fmt.Fprintln(d.stdout, usage)
	return 0
}

// runLocal runs a command in the checkout it was asked of (no host's tracker applies).
func runLocal(args []string, d deps) int {
	name := args[0]
	rest, mode, err := termstyle.ExtractColorFlag(args[1:])
	if err != nil {
		fmt.Fprintln(d.stderr, err.Error())
		return 2
	}
	if mode != termstyle.ColorAuto || d.colorMode == "" {
		d.colorMode = string(mode)
	}
	args = append([]string{name}, rest...)
	switch {
	case name == "talk":
		dir, env := topEnv(d, appendRokitBin(d.env, d.env))
		rel := envLookup(env, "ZN_CWD")
		return cmdtalk.Run(d.context(), guardutil.Env{
			RepoRoot:   dir,
			RelCwd:     rel,
			Environ:    env,
			Stdin:      d.stdin,
			Stdout:     d.stdout,
			Stderr:     d.stderr,
			StdinIsTTY: d.stdinIsTTY,
		}, args[1:], cmdtalk.Deps{})
	case name == "reap":
		return cmdreap.Run(d.context(), args[1:], cmdreap.Runner{
			Dir:    callerCwd(d),
			Env:    d.env,
			Stdout: d.stdout,
			Stderr: d.stderr,
			UID:    uidOf(d),
			Exec:   d.reapExec,
			Signal: d.reapSignal,
		})
	case name == "hooks":
		top := callerCwd(d)
		if t, _, ok := d.repoTop(top, d.env); ok {
			top = t
		}
		if rc := checkConflicts(d.context(), name, args[1:], top, d.env, d.stderr); rc != 0 {
			return rc
		}
		return cmdhooks.Run(d.context(), args[1:], cmdhooks.Options{
			Dir:    callerCwd(d),
			Env:    d.env,
			Stdout: d.stdout,
			Stderr: d.stderr,
		})
	case cmdquery.Handles(name):
		lowerEngineCPU(d)
		dir, env := topEnv(d, d.env)
		if rc := checkConflicts(d.context(), name, args[1:], dir, env, d.stderr); rc != 0 {
			return rc
		}
		qOpts := cmdquery.Options{
			Dir:         dir,
			Env:         env,
			Stdout:      d.stdout,
			Stderr:      d.stderr,
			StdoutIsTTY: d.stdoutIsTTY,
			ColorMode:   d.colorMode,
		}
		if name == "rounds" {
			qOpts.VerifyDesignReady = func(ctx context.Context, itemRoot string, tracker *store.Tracker, item *store.Item) bool {
				return deliveryutil.DesignCapVerificationReady(ctx, guardutil.Env{
					RepoRoot: dir,
					Environ:  env,
					Stdout:   d.stdout,
					Stderr:   d.stderr,
				}, itemRoot, tracker, item)
			}
			qOpts.ResolveStaged = func(ctx context.Context, id string, tracker *store.Tracker) (string, *store.Item, error) {
				return cmdcheckdesign.StagedItem(ctx, dir, env, id, tracker)
			}
		}
		code, _ := cmdquery.Run(d.context(), name, args[1:], qOpts)
		return code
	case isWaveA3Cmd(name):
		lowerEngineCPU(d)
		dir, env := topEnv(d, appendRokitBin(d.env, d.env))
		return dispatchWaveA3(d.context(), name, args[1:], cmdquery.Options{
			Dir:         dir,
			Env:         env,
			Stdin:       d.stdin,
			Stdout:      d.stdout,
			Stderr:      d.stderr,
			StdinIsTTY:  d.stdinIsTTY,
			StdoutIsTTY: d.stdoutIsTTY,
			ColorMode:   d.colorMode,
		})
	}
	for _, dispatch := range []func([]string, deps) (int, bool){dispatchWaveB, dispatchWaveB2, dispatchWaveC, dispatchPorted} {
		if code, handled := dispatch(args, d); handled {
			return code
		}
	}
	fmt.Fprintf(d.stderr, "zn: %s has no runner in this build\n", name)
	return 1
}

// topEnv is the folder a command runs in (the checkout's top, else the caller's folder) and env with ZN_TOP and ZN_CWD
// naming it.
func topEnv(d deps, env []string) (string, []string) {
	cwd := callerCwd(d)
	if cwd == "" {
		return "", env
	}
	if top, rel, ok := d.repoTop(cwd, env); ok {
		return top, withEnv(env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
	}
	return cwd, env
}

// callerCwd is the folder zn was run in, or "" when it cannot be read.
func callerCwd(d deps) string {
	getwd := d.cwd
	if getwd == nil {
		getwd = os.Getwd
	}
	cwd, err := getwd()
	if err != nil {
		return ""
	}
	return cwd
}

// withLauncher reads ZN_LAUNCHER_TOP, the checkout the root ./zn shim names, and keeps it from every program zn starts.
// A standalone zn (one that carries its assets) trusts none of the launcher's or a caller's folders and resolves from
// the folder it runs in alone (f0480). A checkout's zn runs in the shim's checkout, as the shell launcher did, except
// that `work` and `dispatch zz-review` started in another worktree of the same repository run in that worktree.
func withLauncher(args []string, d deps) deps {
	top := envLookup(d.env, "ZN_LAUNCHER_TOP")
	d.env = withoutEnv(d.env, "ZN_LAUNCHER_TOP")
	if d.hasAssets() {
		d.env = withoutEnv(d.env, "ZN_CALLER_CWD")
		d.shimTop, d.launcherTop = "", ""
		return d
	}
	if top == "" || !filepath.IsAbs(top) {
		return d
	}
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	d.shimTop, d.launcherTop = top, top
	if len(args) > 0 && (args[0] == "work" || (args[0] == "dispatch" && len(args) > 1 && args[1] == "zz-review")) {
		if other := sameRepoWorktree(callerCwd(d), top, d.env); other != "" {
			d.launcherTop = other
		}
	}
	return d
}

// sameRepoWorktree is the top of the worktree cwd stands in when it is another worktree of top's repository (they
// share git's common directory), else "".
func sameRepoWorktree(cwd, top string, env []string) string {
	caller, _, ok := gitRepoTop(cwd, env)
	if !ok || caller == top {
		return ""
	}
	here, there := gitCommonDir(caller, env), gitCommonDir(top, env)
	if here == "" || here != there {
		return ""
	}
	return caller
}

// gitCommonDir is git's common directory of the repository at dir, absolute and physical, or "".
func gitCommonDir(dir string, env []string) string {
	cleanEnv := cleanGitEnv(env)
	switch _, common, place := host.LocalGitPlaces(dir, cleanEnv); place {
	case host.PlaceFound:
		return common
	case host.PlaceNone:
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	lookupEnv := cleanEnv
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, err := gitx.LookGitInEnv(dir, lookupEnv)
	if err != nil {
		return ""
	}
	out, _, code, _, native := gitx.Native(dir, cleanEnv, []string{"rev-parse", "--path-format=absolute", "--git-common-dir"})
	if !native {
		cmd := exec.CommandContext(ctx, gitPath, "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
		cmd.Env = cleanEnv
		raw, runErr := cmd.Output()
		out, code = string(raw), 0
		if runErr != nil {
			code = 1
		}
	}
	if code != 0 {
		return ""
	}
	common := strings.TrimSpace(out)
	if real, err := filepath.EvalSymlinks(common); err == nil {
		common = real
	}
	return common
}

// repoTop is the checkout a command runs in and the caller's folder relative to it: the launcher's checkout when the
// shim named one (the caller's folder relative to it when it lies inside, else its root, as the shell launcher did),
// else git's top of cwd.
func (d deps) repoTop(cwd string, env []string) (string, string, bool) {
	if d.launcherTop == "" {
		return gitRepoTop(cwd, env)
	}
	real := cwd
	if r, err := filepath.EvalSymlinks(cwd); err == nil {
		real = r
	}
	rel, err := filepath.Rel(d.launcherTop, real)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		rel = ""
	}
	return d.launcherTop, filepath.ToSlash(rel), true
}

// withoutEnv drops the named variables.
func withoutEnv(env []string, names ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, n := range names {
			drop = drop || k == n
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

// runBounded is `zn run`: the bounded runner, in the caller's folder. Started from a checkout's shim, its command sees
// ZN_TOP naming that checkout, as the shell launcher exported it.
func runBounded(args []string, d deps) int {
	runEnv, ok := waitBoardReparent(d.env)
	if !ok {
		return 1
	}
	if d.shimTop != "" {
		runEnv = withEnv(runEnv, map[string]string{"ZN_TOP": d.shimTop})
	}
	return cmdrun.Run(context.Background(), args, cmdrun.Options{
		Dir:    callerCwd(d),
		Env:    runEnv,
		Stdin:  d.stdin,
		Stdout: d.stdout,
		Stderr: d.stderr,
	})
}

// runWrap is `zn wrap -- git|gh`, the dispatch wrappers: it runs the real tool in the caller's folder, with no
// repository of its own, so z-nile/bin/git never fails outside a repository.
func runWrap(args []string, d deps) int {
	env := d.env
	if d.shimTop != "" {
		env = withEnv(env, map[string]string{"ZN_LAUNCHER_TOP": d.shimTop})
	}
	return cmdwrap.Run(context.Background(), guardutil.Env{
		RelCwd:     callerCwd(d),
		Environ:    env,
		Stdin:      d.stdin,
		Stdout:     d.stdout,
		Stderr:     d.stderr,
		StdinIsTTY: d.stdinIsTTY,
	}, args)
}

// runKzone is `zn kzone`: reads origin/main:z-nile/settings.toml only when the caller stands in a z-nile checkout.
func runKzone(args []string, d deps) int {
	root := ""
	if cwd := callerCwd(d); cwd != "" {
		if top, _, ok := d.repoTop(cwd, d.env); ok && guardutil.IsDir(filepath.Join(top, "z-nile")) {
			root = top
		}
	}
	return cmdkzone.Run(d.context(), args, cmdkzone.Options{
		Environ:  d.env,
		RepoRoot: root,
		Stdout:   d.stdout,
		Stderr:   d.stderr,
	})
}

// runHook is `zn hook <pre-bash|post-edit|post-steps|session-end>` (also routing pre-edit, keeping hookUsage pinned for c0611):
// runs in the caller's folder before the front door, restoring ZN_LAUNCHER_TOP from d.shimTop so pre-bash, pre-edit and session-end see the checkout that launched the hook.
func runHook(args []string, d deps) int {
	env := d.env
	if d.shimTop != "" {
		env = withEnv(env, map[string]string{"ZN_LAUNCHER_TOP": d.shimTop})
	}
	return cmdhook.Run(context.Background(), guardutil.Env{
		RelCwd:     callerCwd(d),
		Environ:    env,
		Stdin:      d.stdin,
		Stdout:     d.stdout,
		Stderr:     d.stderr,
		StdinIsTTY: d.stdinIsTTY,
	}, args)
}

// runLive is `zn live <op>` and `zn app`: a standalone zn serves the app it carries; a checkout's zn runs the live
// layer's own binary (live_launcher.go).
func runLive(args []string, d deps) int {
	if !d.hasAssets() {
		return runLiveLauncher(args, d)
	}
	appRoot := ""
	if args[0] == "app" || len(args) > 1 && (args[1] == "app" || args[1] == "serve") {
		root, err := extractedApp(d)
		if err != nil {
			fmt.Fprintf(d.stderr, "zn: %v\n", err)
			return exitRefused
		}
		appRoot = root
	}
	if args[0] == "app" {
		return livecmd.RunApp(args[1:], liveOpts(d, appRoot))
	}
	return livecmd.RunLive(args[1:], liveOpts(d, appRoot))
}

// extractedApp writes the app this binary carries to the private cache folder and returns the root that holds
// z-nile/app/{index.html,live.js}.
func extractedApp(d deps) (string, error) {
	cache, err := assets.CacheFolder(d.env)
	if err != nil {
		return "", err
	}
	return d.extractApp(cache, uidOf(d))
}

func lowerEngineCPU(d deps) {
	if d.lowerCPU == nil {
		return
	}
	lim := uint64(1800)
	if v := envLookup(d.env, "ZN_ENGINE_CPU"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			lim = n
		}
	}
	d.lowerCPU(lim)
}

func liveOpts(d deps, appRoot string) livecmd.Options {
	opts := livecmd.Options{
		Version:     versionLabel(),
		AppRoot:     appRoot,
		ServePrefix: []string{"live"},
		Stdout:      d.stdout,
		Stderr:      d.stderr,
		Env:         d.env,
	}
	if d.stdinIsTTY != nil {
		v := d.stdinIsTTY()
		opts.StdinTTY = &v
	}
	if d.stdoutIsTTY != nil {
		v := d.stdoutIsTTY()
		opts.StdoutTTY = &v
	}
	return opts
}

var workOwnerForbiddenEnv = append(agentenv.All(), "ZN_WORKER")

func workUIAppArgs(rest []string, d deps) (appArgs []string, wantUI, liveOff bool) {
	var pos []string
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		switch a {
		case "--ui":
			wantUI = true
		default:
			if strings.HasPrefix(a, "-") {
				return nil, false, false
			}
			pos = append(pos, a)
		}
	}
	if !wantUI || len(pos) > 1 {
		return nil, false, false
	}
	if len(pos) == 1 {
		switch pos[0] {
		case "next", "queue", "status", "graph":
			return nil, false, false
		}
	}
	if envLookup(d.env, "ZN_LIVE") == "off" {
		return nil, true, true
	}
	appArgs = []string{"--open", "--url-stderr"}
	clean := d.stdinIsTTY != nil && d.stdinIsTTY() && d.stdoutIsTTY != nil && d.stdoutIsTTY()
	if clean {
		for _, k := range workOwnerForbiddenEnv {
			if envLookup(d.env, k) != "" {
				clean = false
				break
			}
		}
	}
	if clean {
		appArgs = append(appArgs, "--owner")
	}
	return appArgs, true, false
}

func reworkNeedsTerminal(args []string) bool {
	exempt := false
	for i := 0; i < len(args); {
		a := args[i]
		switch a {
		case "--lessons", "-h", "--help", "--owner-apply":
			exempt = true
			i++
		case "--note-stdin":
			i++
		case "--stage", "--guess", "--note", "--lesson", "--ask", "--into", "--hash":
			if i+1 >= len(args) {
				return true
			}
			i += 2
		default:
			if strings.HasPrefix(a, "-") {
				return true
			}
			i++
		}
	}
	return !exempt
}

func checkReworkEnv(args []string, d deps) int {
	lead := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		lead = args[0] + ": "
	}
	hint := strings.TrimSpace("zn rework " + strings.Join(args, " "))
	if envLookup(d.env, "ZN_DISPATCH") != "" {
		fmt.Fprintf(d.stderr, "%srework is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.\n", lead, hint)
		return 1
	}
	if sess := envLookup(d.env, "ZN_APPROVE_SESSION"); sess != "" {
		fmt.Fprintf(d.stderr, "%srework is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a rework. Write rulings with zn approve --ruling, then ask the person to run zn approve --apply %s in a terminal.\n", lead, sess)
		return 1
	}
	if d.stdinIsTTY != nil && !d.stdinIsTTY() {
		fmt.Fprintf(d.stderr, "%srework is refused without a terminal on stdin. Run %s yourself, in a terminal.\n", lead, hint)
		return 1
	}
	return 0
}

func lowerCPULimit(limit uint64) {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err != nil {
		return
	}
	if limit < rl.Cur {
		rl.Cur = limit
		_ = syscall.Setrlimit(syscall.RLIMIT_CPU, &rl)
	}
}

func cleanGitEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		out = append(out, e)
	}
	return out
}

func gitRepoTop(cwd string, env []string) (top string, rel string, ok bool) {
	if cwd == "" {
		return "", "", false
	}
	realCwd := cwd
	if r, err := filepath.EvalSymlinks(cwd); err == nil {
		realCwd = r
	}
	cleanEnv := cleanGitEnv(env)
	switch localTop, _, place := host.LocalGitPlaces(realCwd, cleanEnv); place {
	case host.PlaceFound:
		r, err := filepath.Rel(localTop, realCwd)
		if err != nil || strings.HasPrefix(r, "..") {
			return "", "", false
		}
		if r == "." {
			r = ""
		}
		return localTop, filepath.ToSlash(r), true
	case host.PlaceNone:
		return "", "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	lookupEnv := cleanEnv
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, err := gitx.LookGitInEnv(realCwd, lookupEnv)
	if err != nil {
		return "", "", false
	}
	out, _, code, _, native := gitx.Native(realCwd, cleanEnv, []string{"rev-parse", "--path-format=absolute", "--show-toplevel"})
	if !native {
		cmd := exec.CommandContext(ctx, gitPath, "-C", realCwd, "rev-parse", "--path-format=absolute", "--show-toplevel")
		cmd.Env = cleanEnv
		raw, runErr := cmd.Output()
		out, code = string(raw), 0
		if runErr != nil {
			code = 1
		}
	}
	if code != 0 {
		return "", "", false
	}
	rawTop := strings.TrimSpace(out)
	if rawTop == "" {
		return "", "", false
	}
	realTop := rawTop
	if r, err := filepath.EvalSymlinks(rawTop); err == nil {
		realTop = r
	}
	r, err := filepath.Rel(realTop, realCwd)
	if err != nil || strings.HasPrefix(r, "..") {
		return "", "", false
	}
	if r == "." {
		r = ""
	}
	return realTop, filepath.ToSlash(r), true
}

func appendRokitBin(env, srcEnv []string) []string {
	home := envLookup(srcEnv, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return env
	}
	rokit := filepath.Join(home, ".rokit", "bin")
	fi, err := os.Stat(rokit)
	if err != nil || !fi.IsDir() {
		return env
	}
	out := make([]string, len(env))
	copy(out, env)
	for i, e := range out {
		if v, ok := strings.CutPrefix(e, "PATH="); ok {
			for _, part := range strings.Split(v, ":") {
				if part == rokit {
					return out
				}
			}
			if v == "" {
				out[i] = "PATH=" + rokit
			} else {
				out[i] = "PATH=" + v + ":" + rokit
			}
			return out
		}
	}
	return append(out, "PATH="+gitx.PreferRealGitPath("/usr/bin:/bin")+string(os.PathListSeparator)+rokit)
}

// runInTracker runs a host-allowed command in a host's tracker, natively: zn takes the tracker's lock, prepares the
// worktree, runs the command with what it prints passed through a filter that escapes control bytes (so text the
// tracker supplied cannot drive the terminal), and after it Refresh judges the main it published to before the
// standing worktree moves there.
func runInTracker(args []string, d deps, tracker *host.Tracker) int {
	switch {
	case cmdquery.Handles(args[0]):
		return runNativeInTracker(args, d, tracker)
	case isWaveA3Cmd(args[0]):
		return runNativeAuditInTracker(args, d, tracker)
	case isWaveBCmd(args):
		return runNativeWaveBInTracker(args, d, tracker)
	}
	return refuseInHost(args[0], d)
}

// runNativeInTracker runs a host-allowed query command natively in Go under the tracker lock, terminal output filter,
// sanitized environment, and post-run refresh.
func runNativeInTracker(args []string, d deps, tracker *host.Tracker) int {
	lock, err := host.LockTracker(tracker.Dir, 30*time.Second)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	defer lock.Release()
	env, err := enterTrackerNative(d, tracker, d.env)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	if d.onHostNative != nil {
		d.onHostNative(tracker.Work, env)
	}
	out, errOut := newTerminalFilter(d.stdout), newTerminalFilter(d.stderr)
	qOpts := cmdquery.Options{
		Dir:       tracker.Work,
		Env:       env,
		Stdout:    out,
		Stderr:    errOut,
		ColorMode: string(termstyle.ColorNever),
	}
	if args[0] == "rounds" {
		qOpts.VerifyDesignReady = func(ctx context.Context, itemRoot string, tr *store.Tracker, item *store.Item) bool {
			return deliveryutil.DesignCapVerificationReady(ctx, guardutil.Env{
				RepoRoot: tracker.Work,
				Environ:  env,
				Stdout:   out,
				Stderr:   errOut,
			}, itemRoot, tr, item)
		}
		qOpts.ResolveStaged = func(ctx context.Context, id string, tr *store.Tracker) (string, *store.Item, error) {
			return cmdcheckdesign.StagedItem(ctx, tracker.Work, env, id, tr)
		}
	}
	code, _ := cmdquery.Run(d.context(), args[0], args[1:], qOpts)
	out.Flush()
	errOut.Flush()
	refreshTracker(d, tracker)
	return code
}

// refreshTracker judges what the command published and moves the standing worktree there, saying each step.
func refreshTracker(d deps, tracker *host.Tracker) {
	steps, err := tracker.Refresh()
	for _, s := range steps {
		fmt.Fprintln(d.stderr, "zn: "+s)
	}
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: the command ran, but the tracker's worktree stays where it was: %v\n", err)
	}
}

// terminalOf is zn's terminal, or -1: only when zn's standard input and output are both terminals and zn's own group
// is the terminal's foreground group. zn started in the background (zn list &) or with its output a pipe has none; a
// terminal on zn's input that is not its controlling one (tcgetpgrp fails) is no terminal to zn.
func terminalOf(in io.Reader) int {
	f, ok := in.(*os.File)
	if !ok || !isTerminal(int(f.Fd())) || !isTerminal(int(os.Stdout.Fd())) {
		return -1
	}
	if pg, err := tcgetpgrp(int(f.Fd())); err != nil || pg != syscall.Getpgrp() {
		return -1
	}
	return int(f.Fd())
}

// noPrompts are the commands' variables when zn has no terminal: host.NoPromptEnv's (git's prompts off, ssh's askpass
// a program that fails, forced) and ZN_NO_TERMINAL, so the words for a refused login say what to do.
func noPrompts() map[string]string {
	set := map[string]string{"ZN_NO_TERMINAL": "1"}
	for _, kv := range host.NoPromptEnv() {
		k, v, _ := strings.Cut(kv, "=")
		set[k] = v
	}
	return set
}

// waitBoardReparent waits for a detached `zn-sync-board` session leader to be reparented away from its short-lived
// intermediate `--board-detach` starter and raises soft RLIMIT_CPU to the hard limit before entering `cmdrun.Run`
// (c0609 / zz-test/detached-helpers-meet-the-reaper).
func waitBoardReparent(environ []string) ([]string, bool) {
	starterRaw := ""
	clean := make([]string, 0, len(environ))
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "_ZN_BOARD_STARTER_PID="); ok {
			starterRaw = v
			continue
		}
		clean = append(clean, kv)
	}
	if starterRaw == "" {
		return environ, true
	}
	starter, err := strconv.Atoi(starterRaw)
	if err != nil || starter <= 0 {
		return clean, false
	}
	for i := 0; i < 50 && os.Getppid() == starter; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if os.Getppid() == starter {
		return clean, false
	}
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err == nil && rl.Cur < rl.Max {
		rl.Cur = rl.Max
		_ = syscall.Setrlimit(syscall.RLIMIT_CPU, &rl)
	}
	return clean, true
}
