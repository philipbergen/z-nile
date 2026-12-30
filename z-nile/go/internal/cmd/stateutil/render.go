package stateutil

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"znile/internal/assets"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/raftcheck"
	"znile/internal/store"
)

// TemplatesDir is the repo-relative directory holding issue and raft templates.
const TemplatesDir = "z-nile/templates"

// UsageText is the full tracker CLI usage banner matching z-nile/engine/main.luau:USAGE.
const UsageText = `usage: zn <command> ...
  new issue <f|d|c> <slug> [--raft R0010] [--desc "<line>"] [--fixes <ids>] [--project <name>] [--approval <auto|post-code|pre-code|both>] [--cohort <slug>]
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
  raft-plan [--apply]                           propose concept-coupled new raft / fold commands (--apply executes them)
  rebalance-tributaries [--project <name>] [--apply]
                                                preview or assign unassigned/absent open idle backlog tickets to
                                                tributaries.toml (--apply runs in a worktree only)
  tributary-describe [--project <name>] [--tributary <name>] [--refresh] [--force] [--quiet] [--cli <name>] [--json]
                                                generate, cache, and print didactic descriptions for tributaries
  status [<id>] [<to>]                          list statuses on origin/main, show one, or move one (new|preparing|prepared; ready claims active)
  close <issue> --reason "<why>" [--carry]      close an issue as won't do: publish its closed status and wont_do: reason
                                                (--carry: edit this tree only, merged by the branch's pull request)
  sync [--fetch | --sync-board]                 bring origin/main into this checkout (--fetch: update origin/main only; --sync-board: wait for board refresh)
  publish [-m <message>]                        in a capture worktree: merge origin/main, run the gate, push the capture to main
  publish --capture|--prep|--raft <id> [-m <message>]
                                                publish an item's stage (.cache/plumbing/<id>/) on origin/main: merge-tree
                                                onto fresh main, check what the step may change, push; no pull request
  land [-m <message>] [--capture|--prep|--raft <id>]
                                                deprecated compatibility alias for publish
  stage <id> [--kind capture|prep|raft]         open (or reuse) an item's worktree-free stage, .cache/plumbing/<id>/
  stage status <id> | stage drop <id>           show an item's stage, or drop it and refs/zn/stage/<id>
  stamp <state>                                 print a fresh status stamp (diagnostics)
  run [--time S] [--cpu S] -- <command>         run a command that stops at its limits, when it ends and when you do
                                                (the bounded runner, z-nile/lib/bounded.pl; started before this engine)
  reap [--dry-run] [--min-age S] [--root DIR]... [--under PID | --session-end] [--conversation ID] [--log FILE] [--quiet] [--auto]
                                                stop this user's leaked tool processes: orphans, commands past their
                                                zn run deadline, and (at a session end) the session's own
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
  go-status                                     print Go vs Luau command inventory, engine Luau line counts, per-tree spec reach counts, and naming helpers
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
                                                stop a running step (its process group), rerun the failed step, show it; retry takes --answer "<text>" | --answer-file <path>, and --forget-exchange sets a damaged exchange aside
  done <R-id>                                   land the stack: one --no-ff merge onto main, one binding commit (refuses an unfinished layer)
  watch-bootstrap                               write every spec's watch file from the commit that added it (once)
  watch-kick [--wait S] [--start S] [--limit S]    start watch-net after a merge or landing; returns once it has its worktree, or says why not (log: .cache/watch-net/)
  watch-net [--ready FILE] [--start S] [--limit S] run every project's fast suite on current main, then the slow tier,
                                                and push a missed test's files or a slow-tier defect onto main
                                                (S: positive whole seconds, else the default; --limit lowers the time the net's rounds may use, at most and by default 3600)
  worktree <R-id|name>                          create or reuse .worktree/<R-id|name>: a raft's is detached until a layer exists, then on that layer
  worktree-prune [--all-merged]                 remove worktrees of rafts that are done on main (--all-merged: also clean merged/closed prep/capture/raft and >7d scratch worktrees)
  workstreams <R-id>                            plan parallel workstreams (waves) for a raft
  promote-check <R-id|issue-id>                 dry-run: would promoted acceptance specs pass type check + meta + spec-isolation?
  prompt <R-id> [--path]                        print a readied raft's prompt.md (--path: its path)
  work [<R-id>|<issue-id>|<tributary>] [--ui]   print the z-work skill (the worker a person starts; --ui opens the web app). With a raft, also its graph; with an issue, that issue; with a tributary, that theme.
  work next [--released <n>] [--gave <unit>] [--one] [<R-id>|<issue-id>|<tributary>]
                                                the one next action. Nothing named: the next step of any ticket in this folder's project, or any project from the checkout root (most unblocking first). A tributary named: the same, limited to its units and the units they depend on. A raft named: the next step of the raft or of a raft it waits on (--one: the raft's own)
  work fanout [--dry-run] [--json] [--fresh] [--concurrency <n>] [--max-waves <n>]
                                                plan or run bounded parallel idea/design dispatches and disjoint ready rafts, isolating stopped items and dependents
  work graph <R-id>                             the raft and every unit it waits on, by band, with what each needs and what is owed
  work queue                                    one line per raft in that same set that work next will not take, the first reason
  work status                                   who holds which raft in that same set, which layer, since when
  capture <id>                                  print the item's document as captured (read-only)
  who <id>                                      print the item's provenance, from git and its record (read-only)
  model <activity|alias> [--risk easy|normal|risky | --for <id>] [--cli <name>]
                                                print the one line naming the model, effort and context the CLI runs it on (exit 1: it cannot deliver it)
  model --can [--cli <name>]                    print every activity/level the CLI can deliver, comma-separated
  model --consent <cli>                         record human consent for one-step-down model substitutes on <cli> (human terminal only)
  rounds <issue-or-raft-id> [--kind design|code|final]
                                                print where the item's reviews stand: the next round, the answer, or settled
  idea <id> [--text <rough>] [--cli <name>]     write the idea as checkable outcomes, challenge it up to [rounds] idea times, revise each round
  metrics [<id>] [--include-active]            cost per issue and rework %; with an id, its approvals
  outcome <record|list> ...                     record or list post-merge outcomes in <root>/outcomes.md
  app [--open] [--port N] [--page FILE]        make the live daemon serve the app on 127.0.0.1 (opt-in; starts the daemon if none runs) and
                                                print its URL; --open also opens the browser (this runs before the engine, like live)
  board [--out PATH] [-O]                       write the tracker as one HTML page (default .cache/board.html)
                                                and open it in the browser; -O only writes it
  lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--full] [<word>...]
                                                list skill lessons; also --tags, --check, --graduate, --check-review <path>, --uncovered <id>..., --escapes <id>... and --unattributed <id>...
  skills [--check]                              link .claude/skills/<name> to every skill folder (z-nile/skills,
                                                <project>/skills) and write .agents/skills.json; --check writes nothing and exits 1 on a problem
  doctor [--parity] [--models]                  fast read-only host and repository parity check (--parity: repo parity only; --models: live CLI model catalog preflight)`

var (
	fixesIDRe      = regexp.MustCompile(`^[fdcR]\d{4}$`)
	problemComment = regexp.MustCompile(`(?s)## Problem\n<!--.*?-->`)
)

// Templates reads a template the binary carries (assets.Template; a test stands in for a build without them).
var Templates = assets.Template

// RenderTemplateFile reads repo-relative template path under dir and renders it with vars. A template of TemplatesDir
// that dir does not hold (a host's tracker, whose z-nile/ is data only) is read from the templates the binary carries.
func RenderTemplateFile(dir, relPath string, vars map[string]string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(relPath)))
	if errors.Is(err, fs.ErrNotExist) {
		if rel, ok := strings.CutPrefix(relPath, TemplatesDir+"/"); ok {
			if b, found := Templates(rel); found {
				raw, err = b, nil
			}
		}
	}
	if err != nil {
		return "", EngineErr(err)
	}
	return raftcheck.Render(string(raw), vars), nil
}

// ProjectNameOf returns the project name owning root in dir's registry, or root itself if unknown.
func ProjectNameOf(dir, root string) (string, error) {
	reg, err := projects.Load(dir)
	if err != nil {
		return "", EngineErr(err)
	}
	if p, ok := reg.ProjectOf(root); ok {
		return p.Name, nil
	}
	return root, nil
}

// SlugToTitle converts a kebab-case slug into a capitalized space-separated title matching cli.luau:title.
func SlugToTitle(slug string) string {
	s := strings.ReplaceAll(slug, "-", " ")
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// TodayLocal returns today's local wall-clock date as YYYY-MM-DD (matching cli.luau:today for created: fields).
func TodayLocal() string {
	return time.Now().Format("2006-01-02")
}

// TodayUTC returns today's UTC date as YYYY-MM-DD (matching os.date("!%Y-%m-%d") for guesses.md).
func TodayUTC() string {
	return time.Now().UTC().Format("2006-01-02")
}

// WithDescAndFixes applies --fixes (defects only, defaulting to --raft for emergent defects) and --desc to an issue document.
func WithDescAndFixes(doc string, opts map[string][]string) (string, error) {
	isDefect := strings.Contains(doc, "\ntype: defect\n")
	fixes := ""
	hasFixes := false
	if vals := opts["--fixes"]; len(vals) > 0 {
		fixes = vals[0]
		hasFixes = true
	}
	if hasFixes && !isDefect {
		return "", CLIFail("--fixes names what a defect fixes: it is for `new issue d`")
	}
	if !hasFixes && isDefect {
		if vals := opts["--raft"]; len(vals) > 0 && vals[0] != "" {
			fixes = vals[0]
			hasFixes = true
		}
	}
	if hasFixes {
		named := make([]string, 0)
		for _, part := range strings.Split(fixes, ",") {
			if part == "" {
				continue
			}
			id := strings.TrimSpace(part)
			if !fixesIDRe.MatchString(id) {
				return "", CLIFailf("--fixes: %s is not an issue or raft id (--fixes f0033,R0044)", id)
			}
			named = append(named, id)
		}
		if len(named) == 0 {
			return "", CLIFail("--fixes needs at least one id")
		}
		var err error
		doc, err = WithFront(doc, "fixes", "["+strings.Join(named, ", ")+"]")
		if err != nil {
			return "", err
		}
	}
	if vals := opts["--desc"]; len(vals) > 0 {
		desc := vals[0]
		loc := problemComment.FindStringIndex(doc)
		if loc != nil {
			doc = doc[:loc[0]] + "## Problem\n" + desc + doc[loc[1]:]
		}
	}
	return doc, nil
}

// LocalIDs scans all tracker item IDs of space ("issue" or "raft") in dir without failing on malformed documents.
func LocalIDs(dir string, reg projects.Registry, space string) []string {
	found := query.ScanItems(dir, reg)
	out := make([]string, 0)
	for _, f := range found {
		if sp, ok := guardutil.SpaceOf(f.ID); ok && sp == space {
			out = append(out, f.ID)
		}
	}
	return out
}

// LocalCounters reads the local live counter file (.trackers/next, else first parseable legacy counter).
func LocalCounters(dir string) (guardutil.Counter, bool) {
	primary := filepath.Join(dir, filepath.FromSlash(guardutil.CounterFile))
	if raw, err := os.ReadFile(primary); err == nil {
		return guardutil.ParseCounter(string(raw))
	}
	for _, legacy := range guardutil.LegacyCounters {
		p := filepath.Join(dir, filepath.FromSlash(legacy))
		if raw, err := os.ReadFile(p); err == nil {
			if c, ok := guardutil.ParseCounter(string(raw)); ok {
				return c, true
			}
		}
	}
	return guardutil.Counter{}, false
}

// NextFreeID returns max(counter[space], Highest(space, used)+1) matching ids.luau:nextFree.
func NextFreeID(space string, c guardutil.Counter, used []string) int {
	base := c.Issue
	if space == "raft" {
		base = c.Raft
	}
	above := guardutil.Highest(space, used) + 1
	if above > base {
		return above
	}
	return base
}

// FormatCounter formats c and phrase into the two-line .trackers/next counter file content.
func FormatCounter(c guardutil.Counter, phrase string) string {
	return fmt.Sprintf("issue %d %s\nraft %d %s\n", c.Issue, phrase, c.Raft, phrase)
}

// ReserveID allocates the next free number of space from counter using read, returning its raised publish.Change.
func ReserveID(space string, used []string, read func(string) (string, bool, error), counter string) (n int, hasCounter bool, change *publish.Change, err error) {
	text, exists, rerr := read(counter)
	if rerr != nil {
		return 0, false, nil, rerr
	}
	if !exists {
		return 0, false, nil, nil
	}
	c, ok := guardutil.ParseCounter(text)
	if !ok {
		return 0, false, nil, fmt.Errorf("%s on origin/main does not parse", counter)
	}
	chosen := NextFreeID(space, c, used)
	if chosen > 9999 {
		return 0, false, nil, fmt.Errorf("no number above 9999 is free")
	}
	raised := c
	if space == "raft" {
		raised.Raft = chosen + 1
	} else {
		raised.Issue = chosen + 1
	}
	phrase, perr := CryptoPhrase()
	if perr != nil {
		return 0, false, nil, perr
	}
	return chosen, true, &publish.Change{
		Path:    counter,
		Content: FormatCounter(raised, phrase),
	}, nil
}

// ReserveIDOnOrigin pushes only the raised counter to origin/main and returns the reserved number (hasCounter=false if absent).
func ReserveIDOnOrigin(ctx context.Context, env guardutil.Env, space string, extra []string) (int, bool, error) {
	return ReserveIDOnOriginCheck(ctx, env, space, extra, nil)
}

// ReserveIDOnOriginCheck checks snap via check before reserving and pushing only the raised counter to origin/main.
func ReserveIDOnOriginCheck(ctx context.Context, env guardutil.Env, space string, extra []string, check func(publish.Snapshot) error) (int, bool, error) {
	e := env.Normalized()
	pub := Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if err := RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return 0, false, err
	}
	chosen := 0
	hasCounter := false
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		if check != nil {
			if err := check(snap); err != nil {
				return nil, err
			}
		}
		kind := "issue"
		if space == "raft" {
			kind = "raft"
		}
		used := IDsOf(snap.Paths, storeKindOf(kind))
		used = append(used, extra...)
		n, hc, change, err := ReserveID(space, used, snap.Read, snap.Counter)
		if err != nil {
			return nil, err
		}
		chosen = n
		hasCounter = hc
		if change == nil {
			return nil, nil
		}
		return []publish.Change{*change}, nil
	}
	msg := func() string {
		if hasCounter {
			return fmt.Sprintf("tracker: reserve %s number %d", space, chosen)
		}
		return fmt.Sprintf("tracker: reserve %s number ?", space)
	}
	_, err := PublishCommit(ctx, e, build, msg, publish.Options{
		Guard: GuardOptions(nil),
		Env:   e.Environ,
	})
	if err != nil {
		var ce CLIFailError
		if errors.As(err, &ce) {
			return 0, false, err
		}
		return 0, false, CLIFailf("could not reserve a number on origin/main: %s", err.Error())
	}
	return chosen, hasCounter, nil
}

func storeKindOf(space string) store.Kind {
	if space == "raft" {
		return store.KindRaft
	}
	return store.KindIssue
}

// ItemDocPath matches <root>/<dir>/[active/|done/|retired/]<id>/<id>.md across roots (unlike publish.ItemPath, it includes retired/).
func ItemDocPath(rel string, roots []string, dir string, isID func(string) bool) (id, itemDir string, ok bool) {
	for _, root := range roots {
		rest, hasRoot := strings.CutPrefix(rel, root+"/"+dir+"/")
		if !hasRoot {
			continue
		}
		for _, st := range []string{"active/", "done/", "retired/"} {
			if s, found := strings.CutPrefix(rest, st); found {
				rest = s
				break
			}
		}
		slash := strings.IndexByte(rest, '/')
		if slash <= 0 {
			return "", "", false
		}
		candID := rest[:slash]
		candRel := rest[slash+1:]
		if !isID(candID) || candRel != candID+".md" {
			return "", "", false
		}
		return candID, rel[:len(rel)-len(candRel)-1], true
	}
	return "", "", false
}
