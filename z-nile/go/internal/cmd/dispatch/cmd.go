// Package dispatch is ./zn dispatch: it runs the pipeline's script steps itself and its model steps headless on .models.toml's CLIs, and
// chains them from an item's tracker state up to the run's pull request. The rules are internal/dispatch's; this package reads, starts and
// records.
//
// A model step runs with the agent's own GitHub credential, which cannot merge or bypass main's protection. The tracker's pushes from inside a
// step go through this process's broker, which checks them and pushes with the person's credential. Only the dispatcher merges. After every
// step a tripwire checks that main and the main checkout moved only as the dispatcher moved them.
package dispatch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/work"
	"znile/internal/dispatch"
	"znile/internal/gitx"
	"znile/internal/mergetrain"
	"znile/internal/modelstep"
	"znile/internal/plumbing"
	"znile/internal/proc"
	"znile/internal/projects"
	"znile/internal/store"
)

const (
	usage    = `usage: ./zn dispatch <id> | new "<description>" | <step> <id> [--mode design|raft|final|code] [--through <issue>] | stop|retry|status <id> | <tributary> [--dry-run] [--project <name>] [--cli <name>]`
	usageNew = `usage: ./zn dispatch new "<description>" [--project <name>]`
	vetGone  = "dispatch vet is gone: a run accepts main as it is when it starts; ./zn dispatch retry <id> continues an item a tripwire stopped"
)

var stepShape = regexp.MustCompile(`^[a-z][a-z0-9]*-`)

// Deps is what a test replaces. A zero field is the real thing.
type Deps struct {
	Now     func() time.Time
	NewID   func() string // a fresh lower-case uuid
	Drive   func(context.Context, modelstep.RunRequest) (modelstep.RunResult, string)
	Git     string // the real git, which a step's wrapper calls; "" is the first on PATH outside z-nile/bin
	GH      string // the real gh
	SameRun func(modelstep.Identity) bool
	Kill    func(pgid int)
	// LandLimit bounds the ./zn done that lands a run at its gate: above every limit the merge train puts on a slot, so the train
	// ends a slot and zn done rolls its worktree back before the dispatcher would stop it.
	LandLimit time.Duration
}

func (d Deps) withDefaults() Deps {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.NewID == nil {
		d.NewID = modelstep.NewSession
	}
	if d.Drive == nil {
		d.Drive = modelstep.Launch
	}
	if d.SameRun == nil {
		d.SameRun = modelstep.SameRun
	}
	if d.Kill == nil {
		d.Kill = func(pgid int) { _ = proc.KillGroup(pgid, 0) }
	}
	if d.LandLimit <= 0 {
		d.LandLimit = mergetrain.DefaultSlotLifetime + 30*time.Minute
	}
	return d
}

type options struct {
	dryRun      bool
	cli         string
	cliGiven    bool
	project     string
	mode        string
	through     string
	description string
	forIssue    string   // a raft step: the issue whose worktree it works in
	before      []string // a capture: the issues main had before it
}

// dispatcher is one run of the command.
type dispatcher struct {
	ctx       context.Context
	env       guardutil.Env
	deps      Deps
	root      string // the checkout the command ran in
	main      string // the main checkout
	home      string // the folder of every run's state
	nested    string // the state folder this run claimed under the step that started it
	cli       string // --cli
	guard     guard
	locks     map[string]*os.File
	beatUntil atomic.Int64
}

func (d *dispatcher) say(format string, args ...any) { fmt.Fprintf(d.env.Stdout, format+"\n", args...) }

func (d *dispatcher) warn(format string, args ...any) {
	fmt.Fprintf(d.env.Stderr, format+"\n", args...)
}

func (d *dispatcher) stamp() string { return d.deps.Now().UTC().Format("2006-01-02T15:04:05Z") }

// Run is ./zn dispatch. It returns 0 when the item is done, 1 for a failure, 3 when a person is needed, 4 at a gate that waits, 5 for a
// tripwire and 6 when origin/main received an unverified external commit.
func Run(ctx context.Context, env guardutil.Env, args []string, deps Deps) int {
	ctx, end := gitx.StartSession(ctx) // one Reader per repository for the run's reads (f0643 R18)
	defer end()
	e := env.Normalized()
	code, err := run(ctx, e, args, deps.withDefaults())
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "dispatch", err)
	}
	return code
}

func run(ctx context.Context, env guardutil.Env, args []string, deps Deps) (int, error) {
	pos, given := cli.ParseFlags(args, nil)
	if len(pos) == 0 {
		return 0, stateutil.CLIFail(usage)
	}
	main, err := cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	if err != nil {
		return 0, err
	}
	root := env.RepoRoot
	if top, _, code, gerr := cli.GitRun(ctx, root, env.Environ, "rev-parse", "--show-toplevel"); gerr == nil && code == 0 && strings.TrimSpace(top) != "" {
		root = strings.TrimSpace(top)
	}
	if abs, aerr := filepath.Abs(root); aerr == nil {
		root = abs
	}
	if phys, perr := cli.PhysicalDir(root); perr == nil {
		root = phys
	}
	d := &dispatcher{ctx: ctx, env: env, deps: deps, root: root, main: main, home: spendutil.DispatchHomeAt(main), locks: map[string]*os.File{}}
	defer d.end()
	first := func(name string) string {
		if values := given[name]; len(values) > 0 {
			return values[0]
		}
		return ""
	}
	_, dry := given["--dry-run"]
	_, cliGiven := given["--cli"]
	return d.command(pos, options{dryRun: dry, cli: first("--cli"), cliGiven: cliGiven, project: first("--project"), mode: first("--mode"), through: first("--through")})
}

// end gives back what the run took, whatever happened: its own fetch refs and its locks.
func (d *dispatcher) end() {
	d.dropRefs(d.main)
	for dir := range d.locks {
		d.unlock(dir)
	}
}

func (d *dispatcher) command(pos []string, opts options) (int, error) {
	verb := dispatch.StepKey(pos[0]) // z-code and z-idea mean the stored keys z-run and z-ticket
	arg := ""
	if len(pos) > 1 {
		arg = pos[1]
	}
	needID := func() error {
		if arg == "" {
			return stateutil.CLIFailf("usage: ./zn dispatch %s <id>", verb)
		}
		return nil
	}
	switch {
	case verb == "vet":
		return 0, stateutil.CLIFail(vetGone)
	case verb == "new":
		if arg == "" {
			return 0, stateutil.CLIFail(usageNew)
		}
		opts.description = arg
		return d.top("", opts, func(st *State) (int, error) { return d.chain(st, "", opts) })
	case verb == "status" || verb == "stop" || verb == "retry":
		if err := needID(); err != nil {
			return 0, err
		}
		switch verb {
		case "status":
			return dispatch.ExitDone, d.status(arg)
		case "stop":
			return dispatch.ExitDone, d.stop(arg)
		}
		return d.retry(arg, opts)
	case dispatch.IsStep(verb) || dispatch.IsReadInside(verb):
		if err := needID(); err != nil {
			return 0, err
		}
		var extra []string
		if verb == "fold" || verb == "recombine" {
			extra = pos[1:]
		}
		return d.oneStep(verb, arg, opts, nil, extra)
	}
	if !store.IsIssueID(verb) && !store.IsRaftID(verb) {
		if reg, rerr := projects.Load(d.root); rerr == nil {
			scope := ""
			if opts.project != "" {
				p, ok := reg.Named(opts.project)
				if !ok {
					return 0, fmt.Errorf("unknown project %q", opts.project)
				}
				scope = p.Root
			} else if here := cli.HereDir(d.root, d.env.Environ); here != "" {
				if p, ok := reg.InDir(here); ok {
					scope = p.Root
				}
			}
			if listed, lerr := query.ListTributaries(d.root, reg, scope); lerr == nil {
				names := slices.DeleteFunc(listed, func(name string) bool { return name == query.TributaryEarlier })
				if slices.Contains(names, verb) {
					if len(pos) > 1 {
						return 0, stateutil.CLIFail(usage)
					}
					return d.pickInTributary(verb, scope, opts)
				}
			}
		}
	}
	if stepShape.MatchString(verb) {
		if err := needID(); err != nil {
			return 0, err
		}
		return d.oneStep(verb, arg, opts, nil, nil)
	}
	return d.top(verb, opts, func(st *State) (int, error) { return d.chain(st, verb, opts) })
}

func (d *dispatcher) pickInTributary(trib, scope string, opts options) (int, error) {
	if err := d.choose(opts); err != nil {
		return 0, err
	}
	if cli.HasOrigin(d.ctx, d.root, d.env.Environ) && !opts.dryRun {
		_, _, _, _ = cli.GitRun(d.ctx, d.root, d.env.Environ, "fetch", "--quiet", "origin", "main")
	}
	in, err := work.Collect(d.ctx, d.env, "")
	if err != nil {
		return 0, err
	}
	in.Scope, in.Tributary = scope, trib
	cliName := d.cli
	if cliName == "" {
		cliName = cli.EnvLookup(d.env.Environ, "ZN_CLI")
	}
	if cliName != "" {
		var layers []guardutil.ModelsLayer
		if opts.dryRun {
			read := func(rel string) (string, bool) {
				out, _, ok := d.gitRaw(d.root, "show", "origin/main:"+rel)
				return out, ok
			}
			present := func(rel string) bool { return guardutil.IsFile(filepath.Join(d.root, filepath.FromSlash(rel))) }
			layers, err = guardutil.WalkLayersAt("", read, present)
		} else {
			layers, err = d.layers("")
		}
		if err != nil {
			return 0, err
		}
		if len(layers) > 0 {
			if _, cerr := guardutil.Config(layers); cerr != nil {
				return 0, cerr
			}
			session, problem, serr := model.SessionModel(guardutil.EnvMap(d.env.Environ), layers, cliName)
			if serr != nil {
				return 0, serr
			}
			if problem != "" {
				in.Capable = &work.Capability{CLI: cliName, Lacks: func(string, string, int) string {
					return fmt.Sprintf("a session that names its model (%s)", problem)
				}}
			} else {
				in.Capable = work.CapabilityOf(layers, cliName, session)
			}
		}
	}
	dec, ok, err := work.PickTributaryUnit(in, trib)
	if err != nil {
		return 0, err
	}
	picked := dec.Raft
	if picked == "" {
		picked = dec.Ticket
	}
	if opts.dryRun {
		if !ok || picked == "" {
			d.say("nothing eligible in tributary %s", trib)
		} else {
			d.say("next: %s (tributary %s)", picked, trib)
		}
		return dispatch.ExitDone, nil
	}
	if !ok || picked == "" {
		d.say("stop: nothing eligible in tributary %s", trib)
		return dispatch.ExitGate, nil
	}
	return d.top(picked, opts, func(st *State) (int, error) { return d.chain(st, picked, opts) })
}

// choose takes --cli for this run.
func (d *dispatcher) choose(opts options) error {
	if opts.cliGiven && !slices.Contains(guardutil.CLIs, opts.cli) {
		return fmt.Errorf("--cli %s is not a supported CLI (%s)", opts.cli, strings.Join(guardutil.CLIs, ", "))
	}
	d.cli = opts.cli
	return nil
}

// begin runs the guards that every run which starts a step goes through. It returns the exit code and whether the run stops.
func (d *dispatcher) begin(st *State) (code int, stopped bool, err error) {
	res, err := d.guardStart()
	if res.Kind == vetOK || err != nil {
		return 0, false, err
	}
	if res.Kind == vetNetwork && (st.Outcome == dispatch.OutcomeTripwire || st.Outcome == dispatch.OutcomePausedMain || st.Outcome == outcomeLost) {
		d.say("stop: %s", res.Detail)
		return dispatch.ExitFailure, true, nil
	}
	st.Outcome, st.Detail = res.outcome(), res.Detail
	d.say("stop: %s", res.Detail)
	return res.exitCode(), true, save(st)
}

// top is a run a person started: it takes the item's lock, and a dry run takes none and writes nothing.
func (d *dispatcher) top(id string, opts options, body func(*State) (int, error)) (int, error) {
	key := id
	if key == "" {
		key = "new"
	}
	dir := d.dirOf(key)
	if opts.dryRun {
		return body(blank(key, dir))
	}
	if refusal := d.lock(dir); refusal != "" {
		d.say("stop: %s", refusal)
		return dispatch.ExitFailure, nil
	}
	st := loadAt(key, dir)
	if st.Outcome == outcomeRunning { // the lock was free, so the dispatcher that left this is gone: its step is lost, never gone on with
		st.Outcome, st.Detail, st.Run = outcomeLost, "its dispatcher died mid-step", nil
		d.say("stop: %[1]s's last step was lost (its dispatcher died): ./zn dispatch retry %[1]s", key)
		return dispatch.ExitFailure, save(st)
	}
	if st.Outcome == dispatch.OutcomeNetwork {
		st.Outcome, st.Detail = "", ""
	}
	if code, stopped, err := d.begin(st); stopped || err != nil {
		return code, err
	}
	if err := d.flush(st); err != nil {
		return 0, err
	}
	if err := save(st); err != nil {
		return 0, err
	}
	return body(st)
}

// retry clears an item's last outcome and runs the same step again, or the chain. An answered questions.md moves out of the way first.
func (d *dispatcher) retry(id string, opts options) (int, error) {
	dir := d.dirOf(id)
	if refusal := d.lock(dir); refusal != "" {
		d.say("stop: %s", refusal)
		return dispatch.ExitFailure, nil
	}
	st := loadAt(id, dir)
	if code, stopped, err := d.begin(st); stopped || err != nil {
		return code, err
	}
	if err := d.flush(st); err != nil {
		return 0, err
	}
	if questions := filepath.Join(dir, questionsFile); guardutil.IsFile(questions) {
		n := 1
		for guardutil.IsFile(answered(dir, n)) {
			n++
		}
		if err := os.Rename(questions, answered(dir, n)); err != nil {
			return 0, err
		}
	}
	st.Outcome, st.Detail = "", ""
	if err := save(st); err != nil {
		return 0, err
	}
	if st.Mode != modeStep || st.Step == "" {
		return d.chain(st, id, opts)
	}
	if st.ReviewMode != "" {
		opts.mode = st.ReviewMode
	}
	return d.oneStep(st.Step, id, opts, st, nil)
}

func answered(dir string, n int) string { return filepath.Join(dir, fmt.Sprintf("answered-%d.md", n)) }

// oneStep runs one step on one item. Started from inside a dispatched step, as a review from its author, it gets a state folder of its own
// under the author's.
func (d *dispatcher) oneStep(step, id string, opts options, given *State, extra []string) (int, error) {
	def, err := dispatch.LookupStep(step)
	if err != nil {
		return 0, err
	}
	if err := d.choose(opts); err != nil {
		return 0, err
	}
	if step == reviewStep {
		if _, err := dispatch.LessonsOf(step, opts.mode); err != nil {
			return 0, err
		}
	}
	if opts.dryRun {
		return dispatch.ExitDone, d.planStep(def, step, id, opts, extra)
	}
	body := func(st *State) (int, error) {
		st.Mode = modeStep
		var outcome string
		var err error
		if def.Kind == dispatch.StepKindScript {
			outcome, err = d.scriptStep(st, step, id, extra)
		} else {
			outcome, err = d.modelStep(st, step, id, opts)
		}
		switch {
		case err != nil:
			return 0, err
		case guardutil.IsFile(filepath.Join(st.Dir, questionsFile)):
			d.say("stop: needs the user: answer %s/questions.md, then ./zn dispatch retry %s", st.Dir, id)
			return dispatch.ExitUser, nil
		case outcome == dispatch.OutcomeTripwire:
			return dispatch.ExitTripwire, nil
		case outcome == dispatch.OutcomePausedMain:
			return dispatch.ExitPaused, nil
		case outcome == dispatch.OutcomeNetwork:
			return dispatch.ExitFailure, nil
		}
		if open := d.stagedOpen(id); len(open) > 0 {
			d.say("stop: needs the user: %[1]s has %[2]s under ## Open to the human in its stage with no ruling; rule on each in the staged document, then ./zn dispatch retry %[1]s", id, strings.Join(open, ", "))
			return dispatch.ExitUser, nil
		}
		if outcome != dispatch.OutcomeOK {
			return dispatch.ExitFailure, nil
		}
		if step == "z-run" && store.IsRaftID(id) {
			if o := d.itemOnMain(id); o != nil && o.state == "active" {
				branch := d.runBranch(id, o.front["issues"])
				ready, openHuman, unapproved := d.raftFinish(id, o, branch)
				if len(openHuman) > 0 {
					d.say("stop: needs the user: %[1]s has %[2]s under ## Open to the human with no ruling; rule on each in the document, then ./zn dispatch retry %[1]s", id, strings.Join(openHuman, ", "))
					return dispatch.ExitUser, nil
				}
				if ready && len(unapproved) > 0 {
					st.Outcome = dispatch.OutcomeAwaitingApproval
					st.Detail = dispatch.AwaitingApprovalDetail(id, unapproved)
					if err := save(st); err != nil {
						return 0, err
					}
					d.say("stop: %s", st.Detail)
					return dispatch.ExitGate, nil
				}
				if ready && !slices.Contains(d.autoMerge(id), dispatch.GateRun) {
					pr := 0
					if viewed := d.prView(branch); viewed != nil && viewed.State == "OPEN" {
						pr = viewed.Number
					}
					st.Outcome = dispatch.OutcomeAwaitingLand
					st.Detail = dispatch.AwaitingLandDetail(id, pr)
					if err := save(st); err != nil {
						return 0, err
					}
					d.say("stop: %s", st.Detail)
					return dispatch.ExitGate, nil
				}
			}
		}
		return dispatch.ExitDone, nil
	}
	if given != nil {
		return body(given)
	}
	parent := d.getenv("ZN_DISPATCH_DIR")
	if parent == "" {
		return d.top(id, opts, body)
	}
	if err := d.claimNested(parent, step, opts.mode, id); err != nil {
		return 0, err
	}
	defer d.keepBeating(d.nested)()
	return body(loadAt(id, d.nested))
}

// planStep prints what one step would run, for a dry run.
func (d *dispatcher) planStep(def dispatch.Step, step, id string, opts options, extra []string) error {
	d.say("step=%s id=%s kind=%s", step, id, def.Kind)
	if def.Kind == dispatch.StepKindScript {
		argv, err := dispatch.ScriptArgv(step, id, extra)
		if err == nil {
			d.say("run=%s", strings.Join(argv, " "))
		}
		return err
	}
	p, err := d.resolve(step, id, "", opts.mode)
	if err != nil {
		return err
	}
	for _, line := range p.describe() {
		d.say("%s", line)
	}
	if p.note != "" {
		d.say("note: %s", p.note)
	}
	if p.same != nil {
		said, writer := "no", ""
		if *p.same {
			said = "yes"
		}
		if p.spec.Writer != "" {
			writer = " writer=" + p.spec.Writer
		}
		d.say("same-model=%s%s", said, writer)
	}
	if step != reviewStep || opts.mode != "final" {
		return nil
	}
	author := p.author
	if author == "" {
		author = "?"
	}
	d.say("final review: the one review of %s; another model than %s, the model that wrote the code, is preferred", id, author)
	lapsed, err := d.lapsed(step, opts.mode, id)
	if lapsed != "" {
		d.say("final review: %s was readied as light and is not light at its tip: %s", id, lapsed)
	}
	return err
}

// stagedOpen is what id's stage holds under ## Open to the human with no ruling (f0618): a staged step's findings stop
// the run for a person as a worktree's did.
func (d *dispatcher) stagedOpen(id string) []string {
	dir := d.stageOf(id)
	if dir == "" {
		return nil
	}
	meta, err := plumbing.LoadStage(dir)
	if err != nil {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(meta.ItemDir), id+".md"))
	if err != nil {
		return nil
	}
	return query.OpenPending(string(raw))
}
