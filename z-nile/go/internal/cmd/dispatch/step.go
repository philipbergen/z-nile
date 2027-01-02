package dispatch

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/budget"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/completion"
	"znile/internal/dispatch"
	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/modelstep"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/workprofile"
)

const reviewStep = "zz-review"

var (
	unfiledName = regexp.MustCompile(`^review-unfiled-([0-9]+)\.md$`)
	identName   = regexp.MustCompile(`^(.*?) <`)
)

// pick is what one model step runs on. Spec is nil when the primary CLI cannot deliver it, with the refusal (nothing starts);
// on verified quota only, the delivering siblings are tried in order.
type pick struct {
	activity string
	level    string
	cli      string
	spec     *guardutil.Spec
	refusal  string
	settings guardutil.Settings
	author   string // the model that wrote the text, "" when it could not be read
	authors  []string
	priors   []string
	pool     []guardutil.ReviewPick
	same     *bool // a review on a model that wrote the text, which is allowed and not preferred; nil when no writer is known
	note     string
	layers   []guardutil.ModelsLayer
	turn     int // f0661: the ticket's turn, which picks the entry of a rotating level
}

func (p pick) describe() []string {
	if p.spec == nil {
		return dispatch.Describe(nil, p.refusal)
	}
	s := p.spec
	return dispatch.Describe(&dispatch.ModelSpec{CLI: s.CLI, Runtime: s.Runtime, Model: s.Model, Effort: s.Effort,
		MaxTokens: s.MaxTokens, MaxCalls: s.MaxCalls, MaxMinutes: s.MaxMinutes}, "")
}

func (d *dispatcher) getenv(name string) string { return cli.EnvLookup(d.env.Environ, name) }

// personsCLI is the CLI the person chose for this run, "" for none. A nested run takes the choice its top run passed down, never ZN_CLI, which
// names the CLI of its author's own step.
func (d *dispatcher) personsCLI() string {
	switch {
	case d.cli != "":
		return d.cli
	case d.getenv("ZN_DISPATCH_DIR") != "":
		return d.getenv("ZN_DISPATCH_CLI")
	}
	return d.getenv("ZN_CLI")
}

// writers returns the models that wrote the text activity reviews, each once, and why none is known: the models of the item's spend rows, and
// for a final review those of its z-run in the dispatcher's own state, whose rows wait there until the item is done.
func (d *dispatcher) writers(tracker *store.Tracker, item store.Item, activity string) ([]string, string) {
	phase := spendutil.WriterPhase[activity]
	if phase == "" {
		return nil, ""
	}
	found, why := spendutil.SpendWriters(tracker, item, phase, d.root)
	if phase == "build" {
		for _, dir := range spendutil.DispatchRuns(filepath.Join(d.home, item.ID)) {
			for _, row := range loadAt(item.ID, dir).Pending {
				if row.Phase == "deliver" && row.ID == item.ID && row.Model != "" && !slices.Contains(found, row.Model) {
					found = append(found, row.Model)
				}
			}
		}
	}
	switch {
	case len(found) > 0:
		return found, ""
	case strings.Contains(why, "could not be read"):
		return nil, why
	case phase == "build":
		return nil, item.ID + " has no build spend row with a model and no z-code row in the dispatcher's state"
	}
	return nil, fmt.Sprintf("%s has no %s spend row with a model", item.ID, phase)
}

func frontierLevelsFrom(level string) []string {
	switch level {
	case "easy":
		return []string{"easy", "normal", "risky"}
	case "normal":
		return []string{"normal", "risky"}
	default:
		return []string{level}
	}
}

// resolve settles the one CLI that runs a step and what it runs on. The risk level is the item's own.
func (d *dispatcher) resolve(step, id, project, mode string) (pick, error) {
	return d.resolveWithFrontier(step, id, project, mode, false)
}

func (d *dispatcher) resolveWithFrontier(step, id, project, mode string, frontier bool) (pick, error) {
	activity := guardutil.ActivityFor(step, mode)
	if activity == "" {
		return pick{}, fmt.Errorf("%s is not a model step", step)
	}
	p := pick{activity: activity, level: "normal"}
	var tracker *store.Tracker
	var item *store.Item
	dir := ""
	if id == "" {
		reg, err := projects.Load(d.root)
		if err != nil {
			return pick{}, err
		}
		if project == "" {
			dir = reg.Projects[0].Home
		} else if named, ok := reg.Named(project); ok {
			dir = named.Home
		} else {
			return pick{}, fmt.Errorf("no project %s in %s", project, projects.File)
		}
	} else {
		var err error
		if tracker, item, err = d.item(id); err != nil {
			return pick{}, err
		}
		if p.level, err = query.ItemRiskLevel(tracker.BaseDir, tracker, item); err != nil {
			return pick{}, err
		}
		if p.turn, err = query.TurnFor(d.root, tracker, item, activity); err != nil {
			return pick{}, err
		}
		dir = item.Dir
	}
	var err error
	if p.layers, err = d.layers(dir); err != nil {
		return pick{}, err
	}
	name, problem, err := guardutil.CLIFor(p.layers, activity, d.personsCLI(), "", "dispatch")
	if err != nil {
		return pick{}, err
	}
	if name == "" {
		return pick{}, fmt.Errorf("%s", problem)
	}
	p.cli, p.settings = name, guardutil.SettingsOf(p.layers)
	var authors []string
	if item != nil {
		var why string
		authors, why = d.writers(tracker, *item, activity)
		p.authors = authors
		if why != "" {
			p.note = fmt.Sprintf("the writer's model could not be read (%s): same-model is not reported", why)
		}
		if len(authors) > 0 {
			p.author = authors[0]
		} else if activity == "final-review" { // the configuration's own code model is only a guess, so no same-model fact rests on it
			if p.author, err = guardutil.BuilderGuessAt(p.layers, name, p.level, p.turn); err != nil {
				return pick{}, err
			}
		}
	}
	consent, err := d.consent()
	if err != nil {
		return pick{}, err
	}
	spec, why, err := guardutil.ResolveReviewWithConsent(p.layers, name, activity, p.level, authors, "", p.turn, consent)
	if err != nil {
		return pick{}, err
	}
	if step == reviewStep {
		if item != nil {
			p.priors = spendutil.PriorReviewers(tracker, *item, activity, d.root)
		}
		candidates := make([]guardutil.Spec, 0, 4)
		seen := make(map[string]bool)
		addCand := func(sp guardutil.Spec) {
			key := sp.CLI + "\x00" + sp.Model + "\x00" + sp.Effort
			if !seen[key] {
				seen[key] = true
				candidates = append(candidates, sp)
			}
		}
		if frontier {
			frontierList := guardutil.FrontierOf(p.layers)
			levels := frontierLevelsFrom(p.level)
			resolveFrontierCLI := func(cliName string) (*guardutil.Spec, error) {
				for _, lvl := range levels {
					sp, _, rerr := guardutil.ResolveReviewWithConsent(p.layers, cliName, activity, lvl, authors, "", p.turn, consent)
					if rerr != nil {
						return nil, rerr
					}
					if sp != nil && guardutil.IsFrontier(sp.Model, sp.Effort, frontierList) {
						return sp, nil
					}
				}
				return nil, nil
			}
			if sp, ferr := resolveFrontierCLI(name); ferr != nil {
				return pick{}, ferr
			} else if sp != nil {
				addCand(*sp)
			}
			for _, lvl := range levels {
				siblings, serr := guardutil.FallbackSpecsFrontier(p.layers, name, activity, lvl, authors, p.turn)
				if serr != nil {
					return pick{}, serr
				}
				for _, sb := range siblings {
					if guardutil.IsFrontier(sb.Model, sb.Effort, frontierList) {
						addCand(sb)
					}
				}
			}
		} else {
			if spec != nil {
				addCand(*spec)
			}
			if p.settings.Fallthrough {
				siblings, serr := guardutil.FallbackSpecsAt(p.layers, name, activity, p.level, authors, p.turn)
				if serr != nil {
					return pick{}, serr
				}
				for _, sb := range siblings {
					addCand(sb)
				}
			}
		}
		p.pool = guardutil.OrderReviewPool(candidates, guardutil.FamiliesOf(p.layers), authors, p.priors)
		if len(p.pool) > 0 {
			best := p.pool[0].Spec
			p.spec = &best
			p.cli = best.CLI
			if len(authors) > 0 {
				same := best.SameAsAuthor
				p.same = &same
			}
			return p, nil
		}
		if frontier {
			p.refusal = fmt.Sprintf("no configured CLI delivers a frontier model for %s/%s", activity, p.level)
			return p, nil
		}
	}
	if p.spec = spec; spec == nil {
		p.refusal, err = guardutil.Refusal(p.layers, name, activity, p.level, why)
		return p, err
	}
	if len(authors) > 0 {
		p.same = &spec.SameAsAuthor
	}
	return p, nil
}

// item finds an item in the checkout the command ran in: a review's author's worktree, which holds the text it judges.
// A staged item (f0618) is read from its stage, which holds its text as the step left it: a risk the design raised
// picks the risky reviewer, and a raft `zn new raft` staged resolves before it lands.
func (d *dispatcher) item(id string) (*store.Tracker, *store.Item, error) {
	if dir := d.stageOf(id); dir != "" {
		if reg, err := projects.Load(d.main); err == nil {
			tracker := store.NewTracker(dir, reg)
			if item, err := tracker.Get(id); err == nil && item != nil {
				return tracker, item, nil
			}
		}
	}
	tracker, err := store.OpenTracker(d.root)
	if err != nil {
		return nil, nil, err
	}
	item, err := tracker.Get(id)
	return tracker, item, err
}

// stageOf is the folder of id's open stage, "" for none: the one ZN_STAGE_DIR names when it is id's, else the one
// under the main checkout when the command runs there. A worktree's command reads its own checkout.
func (d *dispatcher) stageOf(id string) string {
	if id == "" {
		return ""
	}
	if dir := d.getenv(plumbing.StageDirEnv); dir != "" {
		if _, err := plumbing.StageOf(dir, id); err == nil {
			return filepath.Clean(dir)
		}
	}
	if d.root != d.main {
		return ""
	}
	if _, dir, found, err := plumbing.FindStage(d.main, id); err == nil && found {
		return dir
	}
	return ""
}

// lapsed says why a raft readied as light is not light at its tip, for its final review's prompt; "" for anything else.
func (d *dispatcher) lapsed(step, mode, id string) (string, error) {
	if step != reviewStep || mode != "final" || !store.IsRaftID(id) {
		return "", nil
	}
	tracker, raft, err := d.item(id)
	if err != nil {
		return "", err
	}
	if v := deliveryutil.LightGitOf(d.ctx, d.root, d.env.Environ, tracker, *raft); v.Claimed && !v.Light {
		return v.Why, nil
	}
	return "", nil
}

// modelRun is one model step from its worktree to its spend row.
type modelRun struct {
	*dispatcher
	st                 *State
	step, id           string
	opts               options
	pick               pick
	cwd                string // the worktree the step works in
	stageDir           string // the item's stage, "" for none (f0618)
	stateDir           string
	item               *store.Item // a review's item, whose folder takes the review
	round              *dispatch.RoundStep
	minRound           int
	attempts           []Attempt
	attemptSpecs       []*guardutil.Spec
	activeSpec         *guardutil.Spec
	primaryQuotaDetail string
	outcome            string
	budgetCfg          budget.Config
	budgetPrimary      string
	budgetThemes       []string
	budgetChecked      bool
	pushedThisAttempt  bool
}

func (r *modelRun) addAttempt(a Attempt, spec *guardutil.Spec) {
	now := r.deps.Now()
	r.addAttemptTimed(a, spec, now, now)
}

func (r *modelRun) addAttemptTimed(a Attempt, spec *guardutil.Spec, started, ended time.Time) {
	r.attempts = append(r.attempts, a)
	r.attemptSpecs = append(r.attemptSpecs, spec)
	r.logAttempt(r.stateDir, a, started, ended)
}

func (r *modelRun) refuse(outcome, name, runtime, model, why string) {
	r.outcome = outcome
	r.addAttempt(Attempt{Step: r.step, CLI: name, Runtime: runtime, Model: model, Outcome: outcome, Detail: why}, nil)
}

// fail ends the step after its CLI already ended, with a reason of its own.
func (r *modelRun) fail(why string) {
	r.refuse(outcomeFailed, "", "", "", why)
	r.st.History = append(r.st.History, r.attempts[len(r.attempts)-1])
	r.warn("dispatch: %s", why)
}

func (r *modelRun) isReview() bool { return r.step == reviewStep && r.id != "" }

func (r *modelRun) reviewPrefix() string {
	switch r.opts.mode {
	case "final":
		return "final-review-"
	case "code":
		return "review-"
	default:
		return "design-review-"
	}
}

// modelStep runs a model step on its primary CLI; on verified quota only, the delivering siblings are tried in order.
func (d *dispatcher) modelStep(st *State, step, id string, opts options) (string, error) {
	p, err := d.resolveWithFrontier(step, id, opts.project, opts.mode, opts.frontier)
	if err != nil {
		return "", err
	}
	if p.note != "" {
		d.say("dispatch: %s", p.note)
	}
	r := &modelRun{dispatcher: d, st: st, step: step, id: id, opts: opts, pick: p, stateDir: st.Dir, activeSpec: p.spec, outcome: outcomeFailed}
	if err := r.place(); err != nil {
		return "", err
	}
	prompt, err := r.prompt()
	if err != nil {
		return "", err
	}
	if err := r.prepare(); err != nil {
		return "", err
	}
	if len(r.attempts) == 0 {
		if err := r.start(prompt); err != nil {
			return "", err
		}
	}
	if r.outcome == dispatch.OutcomeOK {
		if _, _, terr := r.exchangeRead(st); terr != nil {
			r.outcome = outcomeFailed
			if n := len(r.attempts); n > 0 {
				r.attempts[n-1].Detail = terr.Error()
			} else {
				r.refuse(outcomeFailed, "", "", "", terr.Error())
			}
			r.warn("dispatch: %s", terr.Error())
		}
	}
	st.History = append(st.History, r.attempts...)
	target := id
	var adoptedFrom string
	if step == "z-ticket" && r.outcome == dispatch.OutcomeOK && !pathExists(filepath.Join(r.stateDir, questionsFile)) {
		target, adoptedFrom = r.adopt()
	}
	if step == "z-raft" && r.outcome == dispatch.OutcomeOK && !store.IsRaftID(id) {
		// z-raft started on an issue spends on the raft it made, whose members share the row
		if raft := d.raftMadeFor(id); raft != "" {
			target = raft
		}
	}
	if step == "z-raft" && r.outcome == dispatch.OutcomeOK && r.stageDir == "" && r.activeSpec != nil && r.activeSpec.Substituted && !r.guard.subLanded {
		if _, dir, found, ferr := plumbing.FindStage(r.main, target); ferr == nil && found && dir != "" {
			if _, _, err := r.appendRaftStageSubGuesses(dir, target, r.activeSpec); err != nil {
				r.warn("dispatch: could not record substitution guess: %v", err)
			}
		}
	}
	filed := ""
	if r.isReview() && r.outcome == dispatch.OutcomeOK {
		filed = r.fileReview()
		if filed != "" && (r.opts.mode == "design" || r.opts.mode == "raft") && r.activeSpec != nil && r.activeSpec.Substituted {
			if err := r.recordSubstitutionGuess(r.itemRoot(), step, r.id, r.activeSpec); err != nil {
				r.warn("dispatch: could not record substitution guess: %v", err)
			}
		}
	}
	if target != "" {
		phase, err := dispatch.PhaseOf(step, opts.mode)
		if err != nil {
			return "", err
		}
		note, attemptNotes := r.notesFor(target, filed)
		d.recordWithNotes(st, target, phase, r.attempts, note, attemptNotes, step == reviewStep, r.itemRoot())
	}
	// a step that refused before its CLI started names itself too, or the chain would read no last step and run it again
	st.Step, st.Outcome, st.Run = step, r.outcome, nil
	if r.outcome == "quota" && r.primaryQuotaDetail != "" {
		st.Detail = r.primaryQuotaDetail
	} else {
		st.Detail = r.attempts[len(r.attempts)-1].Detail
	}
	var tokens int64
	for _, a := range r.attempts {
		tokens += a.Tokens
	}
	st.Tokens = &tokens
	if err := save(st); err != nil {
		return "", err
	}
	if adoptedFrom != "" {
		d.unlock(adoptedFrom)
	}
	return r.outcome, nil
}

// place settles the worktree the step works in: a review runs in its author's, any other step in its own. A
// tracker-only step (f0618) works from the main checkout instead: a capture and a raft with no stage yet (their
// commands open one), a design in its item's stage, which it opens or reuses as a retry left it, and a design or raft
// review of a staged item, which is filed into the stage.
func (r *modelRun) place() (err error) {
	switch {
	case r.step == reviewStep:
		r.cwd = r.root
		if dir := r.getenv(plumbing.StageDirEnv); dir != "" && r.opts.mode != "final" && r.opts.mode != "code" {
			if _, err := plumbing.StageOf(dir, r.id); err != nil {
				return err
			}
			r.stageDir = filepath.Clean(dir) // a staged item's review, started by its step (f0618)
		}
		inMain, merr := cli.InMainCheckout(r.ctx, r.root, r.env.Environ)
		if merr != nil {
			return fmt.Errorf("zz-review cannot verify worktree: %w", merr)
		}
		if (inMain || r.cwd == r.main) && r.stageDir == "" && r.opts.mode != "final" && r.opts.mode != "code" && r.id != "" {
			// a design or raft review started from the main checkout with no ZN_STAGE_DIR (a z-raft step that made
			// its raft, a person's main-checkout session) reviews the item's stage there (final-review-001 F3)
			if _, dir, found, ferr := plumbing.FindStage(r.main, r.id); ferr != nil {
				return ferr
			} else if found {
				r.stageDir = dir
			}
		}
		if (inMain || r.cwd == r.main) && r.stageDir == "" {
			return fmt.Errorf("zz-review runs in its author's worktree, not the main checkout")
		}
		if r.id == "" {
			return nil
		}
		var tracker *store.Tracker
		if tracker, r.item, err = r.dispatcher.item(r.id); err != nil {
			return err
		}
		if r.opts.mode == "code" {
			if r.item.Kind != store.KindIssue {
				return fmt.Errorf("--mode code takes an issue id, not %s", r.id)
			}
			rawDoc, rerr := os.ReadFile(filepath.Join(r.itemRoot(), filepath.FromSlash(r.item.Doc)))
			if rerr != nil {
				return rerr
			}
			fm := cli.LenientFront(string(rawDoc))
			risk := fm["risk"]
			if completion.RequiresReview(guardutil.IssueRiskOnMain(r.ctx, r.cwd, r.env.Environ, *r.item)) {
				risk = "risky"
			}
			if !completion.RequiresReview(risk) {
				return fmt.Errorf("--mode code is only for risk: risky issues (%s is %s)", r.id, fm["risk"])
			}
			if _, _, ok, _ := r.codeFinishStamp(tracker); !ok {
				return fmt.Errorf("%s is not finished: zn finish %s", r.id, r.id)
			}
			return nil
		}
		r.round, err = r.roundStep(tracker)
		return err
	case r.pick.spec == nil: // nothing starts, so no worktree is made either
		r.cwd = r.main
		return nil
	}
	switch r.step {
	case "z-ticket":
		r.cwd = r.main
		return nil
	case "z-design":
		_, r.stageDir, err = plumbing.EnsureStage(r.ctx, r.main, r.env.Environ, plumbing.KindPrep, r.id)
		r.cwd = r.main
		return err
	case "z-raft":
		r.cwd = r.main
		if store.IsRaftID(r.id) {
			if _, _, found, ferr := plumbing.FindStage(r.main, r.id); ferr != nil {
				return ferr
			} else if found {
				_, r.stageDir, err = plumbing.EnsureStage(r.ctx, r.main, r.env.Environ, plumbing.KindRaft, r.id)
			}
		}
		return err
	}
	r.cwd, err = r.worktree(r.id)
	return err
}

// itemRoot is the folder an item's paths are read from: its stage, or the step's checkout.
func (r *modelRun) itemRoot() string {
	if r.stageDir != "" {
		return r.stageDir
	}
	return r.cwd
}

// codeFinishStamp resolves the finish commit SHA and patch-id for a code-mode review target issue.
func (r *modelRun) codeFinishStamp(tracker *store.Tracker) (finishSHA, patchID string, ok bool, err error) {
	if r.item == nil || r.item.Kind != store.KindIssue {
		return "", "", false, nil
	}
	rawDoc, rerr := os.ReadFile(filepath.Join(r.itemRoot(), filepath.FromSlash(r.item.Doc)))
	if rerr != nil {
		return "", "", false, rerr
	}
	raftID := cli.LenientFront(string(rawDoc))["raft"]
	if raftID == "" {
		return "", "", false, nil
	}
	raft, gerr := tracker.Get(raftID)
	if gerr != nil {
		return "", "", false, gerr
	}
	issues, oerr := deliveryutil.OrderedMembers(r.itemRoot(), tracker, *raft)
	if oerr != nil {
		return "", "", false, oerr
	}
	allLayers := guardutil.LayersOf(r.ctx, r.cwd, r.env.Environ, raftID)
	layer, hasLayer := guardutil.LayersByIssue(allLayers)[r.item.ID]
	if !hasLayer {
		return "", "", false, nil
	}
	mainSHA, _ := guardutil.MainTip(r.ctx, r.cwd, r.env.Environ)
	base, _, berr := guardutil.LayerBelow(r.ctx, r.cwd, r.env.Environ, tracker, raftID, issues, allLayers, r.item.ID, mainSHA)
	if berr != nil || base == "" {
		return "", "", false, nil
	}
	tip, _ := guardutil.LocalOrOriginTip(r.ctx, r.cwd, r.env.Environ, layer)
	fsha, pid, fin := guardutil.FinishStamp(r.ctx, r.cwd, r.env.Environ, tracker, layer, base, tip)
	return fsha, pid, fin, nil
}

// roundStep says where the item's review stands under the rounds its level and the pinned main allow; nil in raft or code mode.
func (r *modelRun) roundStep(tracker *store.Tracker) (*dispatch.RoundStep, error) {
	if r.opts.mode == "raft" || r.opts.mode == "code" {
		return nil, nil
	}
	kind := "design"
	if r.opts.mode == "final" {
		kind = "final"
	}
	minRound := 1
	if kind == "final" && guardutil.Marked(r.ctx, r.cwd, r.env.Environ, *r.item) {
		onMain := guardutil.Rounds(r.ctx, r.cwd, r.env.Environ, guardutil.MainRef(r.ctx, r.cwd, r.env.Environ), r.item.Dir, "final-review-")
		minRound = completion.NextRound(onMain, nil)
	} else if kind == "design" && r.item != nil {
		mainRef := guardutil.MainRef(r.ctx, r.cwd, r.env.Environ)
		minRound = query.DesignMinRound(r.ctx, r.cwd, r.env.Environ, mainRef, r.item)
	}
	r.minRound = minRound
	var verifyReady func() bool
	if kind == "design" && r.item != nil && r.item.Kind == store.KindIssue {
		verifyReady = func() bool {
			return deliveryutil.DesignCapVerificationReady(r.ctx, r.env, r.itemRoot(), tracker, r.item)
		}
	}
	step, _, err := query.StepForSinceWith(r.itemRoot(), tracker, r.item, kind, minRound, func(itemDir string) (query.RoundLimits, error) {
		layers, lerr := r.layers(itemDir)
		if lerr != nil {
			return query.RoundLimits{}, lerr
		}
		limits := query.RoundLimits(guardutil.RoundsOf(layers))
		if prof, perr := workprofile.FromEnv(r.ctx, r.cwd, r.env.Environ); perr != nil {
			return query.RoundLimits{}, perr
		} else if prof != nil {
			n := prof.ReviewRounds
			return query.RoundLimits{
				Idea:   n,
				Design: map[string]int{"easy": n, "normal": n, "risky": n},
				Code:   map[string]int{"easy": n, "normal": n, "risky": n},
			}, nil
		}
		return limits, nil
	}, verifyReady)
	if err != nil {
		return nil, err
	}
	got := dispatch.RoundStep(step)
	return &got, nil
}

func (r *modelRun) prompt() (string, error) {
	in := dispatch.PromptInput{Step: r.step, ID: r.id, Mode: r.opts.mode, Through: r.opts.through, Marked: r.opts.mode == "final" && r.item != nil && guardutil.Marked(r.ctx, r.cwd, r.env.Environ, *r.item), SkillPath: "z-nile/skills/" + dispatch.SkillName(r.step) + "/SKILL.md",
		Worktree: r.cwd, StateDir: r.stateDir, Description: r.opts.description, Project: r.opts.project,
		Staged: r.cwd == r.main && r.step != reviewStep || r.stageDir != "", StageDir: r.stageDir}
	if r.st != nil {
		if entries, _, err := r.exchangeRead(r.st); err != nil {
			return "", err
		} else {
			if r.getenv("ZN_DISPATCH_DIR") == "" && len(entries) > 0 && entries[len(entries)-1].Kind == "question" && !pathExists(filepath.Join(r.stateDir, questionsFile)) {
				if _, aerr := r.exchangeAdd(r.st, "answer", dispatch.ExchangeWithdrawn, ""); aerr != nil {
					return "", aerr
				}
				entries, _, err = r.exchangeRead(r.st)
				if err != nil {
					return "", err
				}
			}
			ex := exchangeInfoFrom(r.st, entries, r.step)
			if parentDir := r.getenv("ZN_DISPATCH_DIR"); parentDir != "" {
				if parentEx, perr := r.exchangeReadParent(parentDir); perr == nil && parentEx != nil {
					if ex == nil {
						ex = &dispatch.ExchangeInfo{Dir: exchangeDir(r.stateDir)}
					}
					ex.Parent = parentEx
				}
			}
			in.Exchange = ex
		}
	}
	if r.step == "z-run" {
		path, _, ok := r.zn(r.main, "prompt", r.id, "--path")
		if !ok {
			return "", fmt.Errorf("%[1]s has no readied prompt: zn ready %[1]s first", r.id)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s prompt %s: %w", r.id, path, err)
		}
		if err := os.MkdirAll(r.stateDir, 0o755); err != nil {
			return "", fmt.Errorf("mkdir %s: %w", r.stateDir, err)
		}
		dst := filepath.Join(r.stateDir, "prompt.md")
		if err := fsx.ReplaceFile(dst, data, 0o644); err != nil {
			return "", fmt.Errorf("copy %s prompt to %s: %w", r.id, dst, err)
		}
		in.PromptPath = dst
	}
	if r.round != nil && r.round.Kind == "file" {
		in.Round = r.round.Number
		in.MinRound = r.minRound
	}
	var err error
	if in.Lapsed, err = r.lapsed(r.step, r.opts.mode, r.id); err != nil {
		return "", err
	}
	if r.step == reviewStep && (r.opts.mode == "final" || r.opts.mode == "code") {
		var raftItem *store.Item
		if r.opts.mode == "final" && r.item != nil && r.item.Kind == store.KindRaft {
			raftItem = r.item
		} else if r.opts.mode == "code" && r.item != nil && r.item.Kind == store.KindIssue {
			if rawDoc, rerr := os.ReadFile(filepath.Join(r.itemRoot(), filepath.FromSlash(r.item.Doc))); rerr == nil {
				if raftID := cli.LenientFront(string(rawDoc))["raft"]; raftID != "" {
					if tr, terr := store.OpenTracker(r.cwd); terr == nil {
						if ri, gerr := tr.Find(raftID); gerr == nil && ri != nil {
							raftItem = ri
						}
					}
				}
			}
		}
		if raftItem != nil {
			if raftDoc, ok := deliveryutil.ReadRaftDocForClosing(r.ctx, r.cwd, r.env.Environ, *raftItem); ok {
				diffs, _, derr := deliveryutil.LoadClosesDiffs(r.ctx, r.cwd, r.env.Environ, raftDoc)
				if derr != nil {
					return "", derr
				}
				in.ClosesDiffs = diffs
			}
		}
	}
	return dispatch.Prompt(in), nil
}

// prepare makes the step's state folder and refuses what its own files already decide, before a token is spent.
func (r *modelRun) prepare() error {
	if err := os.MkdirAll(r.stateDir, 0o755); err != nil {
		return err
	}
	if r.pick.note != "" {
		appendLine(filepath.Join(r.stateDir, trailFile), "dispatch: "+r.pick.note)
	}
	if r.isReview() {
		_ = os.Remove(r.draft()) // one an earlier run left is never this run's review
		filing, err := r.filing()
		if err != nil {
			return err
		}
		if filing.Refusal != "" {
			r.refuse(outcomeFailed, "", "", "", filing.Refusal)
			r.warn("dispatch: %s", filing.Refusal)
			return nil
		}
	}
	if r.pick.spec == nil {
		r.st.CLI = r.pick.cli
		r.refuse("undeliverable", r.pick.cli, "", "", r.pick.refusal)
		r.warn("dispatch: %s", r.pick.refusal)
		return nil
	}
	if err := r.checkBudget(); err != nil {
		return err
	}
	return nil
}

func (r *modelRun) budgetMainRef() string {
	if r.guard.models != "" {
		return r.guard.models
	}
	return "origin/main"
}

func (r *modelRun) resolveUnitTributaries() (primary string, themes []string, where string) {
	primary = "unsorted"
	if r.id == "" {
		return primary, []string{primary}, ""
	}
	var docText string
	var memberLines []string
	if tracker, item, err := r.dispatcher.item(r.id); err == nil && item != nil {
		where = string(item.State)
		if raw, rerr := os.ReadFile(filepath.Join(tracker.BaseDir, filepath.FromSlash(item.Doc))); rerr == nil {
			docText = string(raw)
		}
		if item.Kind == store.KindRaft {
			if members, merr := tracker.Members(item.ID); merr == nil {
				for _, m := range members {
					if raw, rerr := os.ReadFile(filepath.Join(tracker.BaseDir, filepath.FromSlash(m.Doc))); rerr == nil {
						memberLines = append(memberLines, cli.LenientFront(string(raw))["tributary"])
					}
				}
			}
		}
	}
	if docText == "" {
		if o := r.itemOnMain(r.id); o != nil {
			where = o.state
			if t := o.front["tributary"]; t != "" {
				primary = t
			}
			return primary, query.TributaryThemesOf(primary, memberLines), where
		}
	}
	if t := cli.LenientFront(docText)["tributary"]; t != "" {
		primary = t
	}
	return primary, query.TributaryThemesOf(primary, memberLines), where
}

func (r *modelRun) checkBudget() error {
	cfg, err := budget.ReadOriginConfig(r.ctx, r.main, r.env.Environ, r.budgetMainRef())
	if err != nil {
		spec := *r.pick.spec
		r.refuse(outcomeFailed, spec.CLI, spec.Runtime, guardutil.SpecID(spec), err.Error())
		r.warn("dispatch: %s", err.Error())
		return nil
	}
	r.budgetCfg = cfg
	r.budgetChecked = true
	if !cfg.Present {
		return nil
	}
	primary, themes, where := r.resolveUnitTributaries()
	r.budgetPrimary = primary
	r.budgetThemes = themes

	// Soft wall check applies only to new backlog starts (never draining active runs or nested reviews).
	if r.id != "" && where != string(store.StateActive) && r.getenv("ZN_DISPATCH_DIR") == "" {
		rows, lerr := budget.ReadLedger(r.ctx, r.main, r.env.Environ, true)
		if lerr != nil {
			spec := *r.pick.spec
			r.refuse(outcomeFailed, spec.CLI, spec.Runtime, guardutil.SpecID(spec), fmt.Sprintf("cannot read budget ledger: %v", lerr))
			r.warn("dispatch: cannot read budget ledger: %v", lerr)
			return nil
		}
		if blocked, reason, _ := budget.CheckStart(cfg, rows, themes, r.deps.Now()); blocked {
			spec := *r.pick.spec
			r.refuse("budget-wall", spec.CLI, spec.Runtime, guardutil.SpecID(spec), reason)
			r.warn("dispatch: %s", reason)
			return nil
		}
	}
	return nil
}

func (r *modelRun) hardCapForSpec(spec guardutil.Spec, adapter modelstep.Adapter) (capUSD float64, pricing *modelstep.Pricing, refuseWhy string) {
	if !r.budgetCfg.Present {
		return 0, nil, ""
	}
	capUSD, trib, ok := budget.HardCapFor(r.budgetCfg, r.budgetThemes)
	if !ok {
		return 0, nil, ""
	}
	if !adapter.RequestCostMetered {
		return 0, nil, fmt.Sprintf("tributary %s has hard_cap_usd $%.2f but %s/%s cannot be metered at request time (origin/main:%s)", trib, capUSD, spec.CLI, spec.Runtime, budget.ConfigPath)
	}
	p, priced := r.budgetCfg.PricingFor(spec.Model, spec.Effort)
	if !priced {
		return 0, nil, fmt.Sprintf("tributary %s has hard_cap_usd $%.2f but model %s (effort %q) has no [pricing.%q] entry (origin/main:%s)", trib, capUSD, spec.Model, spec.Effort, guardutil.SpecID(spec), budget.ConfigPath)
	}
	return capUSD, &modelstep.Pricing{
		InputPerMTok:      p.InputPerMTok,
		CacheWritePerMTok: p.CacheWritePerMTok,
		CacheReadPerMTok:  p.CacheReadPerMTok,
		OutputPerMTok:     p.OutputPerMTok,
	}, ""
}

// appendLine adds a line to a log a person reads; a log that cannot be written stops no step.
func appendLine(path, line string) {
	if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 && raw[len(raw)-1] != '\n' {
		line = "\n" + line
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line + "\n")
	_ = f.Close()
}

// start runs the primary CLI and, on verified quota only, falls back across ordered sibling CLIs that deliver the same alias.
func (r *modelRun) start(prompt string) error {
	path := r.realPath()
	token, err := r.agentToken()
	if err != nil {
		spec := *r.pick.spec
		r.refuse(outcomeFailed, spec.CLI, spec.Runtime, guardutil.SpecID(spec), err.Error())
		r.warn("dispatch: %s", err.Error())
		return nil
	}
	// the top run of a step serves the broker and watches main; a run a step started uses the broker it was given
	brokerDir, brokerToken := r.getenv("ZN_PUBLISH_BROKER"), r.getenv("ZN_PUBLISH_TOKEN")
	serving := brokerDir == ""
	if serving {
		brokerDir, brokerToken = filepath.Join(r.stateDir, "broker"), r.deps.NewID()
		r.guard.target = r.id
	}
	cfg, err := guardutil.Config(r.pick.layers)
	if err != nil {
		return err
	}
	runOne := func(spec guardutil.Spec, isFallback bool) (string, string, error) {
		r.pushedThisAttempt = false
		specCopy := spec
		model := guardutil.SpecID(spec)
		adapter, err := modelstep.Get(spec.Runtime)
		if err != nil {
			return "", "", err
		}
		argv := adapter.Argv(modelstep.Request{Prompt: prompt, Model: spec.Model, Effort: spec.Effort, Cwd: r.cwd, Session: r.deps.NewID()})
		bin := guardutil.ResolveBinInDir(r.root, argv[0], path)
		if bin == "" {
			why := fmt.Sprintf("%s is not installed (the %s CLI), so %s/%s on %s cannot run: install it, start a worker whose CLI has it, or set --cli", argv[0], spec.CLI, r.pick.activity, r.pick.level, model)
			r.addAttempt(Attempt{Step: r.step, CLI: spec.CLI, Runtime: spec.Runtime, Model: model, Outcome: "missing", Detail: why}, &specCopy)
			if isFallback {
				return "skip", why, nil
			}
			r.outcome = outcomeFailed
			r.warn("dispatch: %s", why)
			return "stop", why, nil
		}
		if doctor.Checking(r.ctx, r.root, r.env.Environ) {
			if why := doctor.OutsideCache(r.root, argv[0], bin); why != "" {
				r.outcome = outcomeFailed
				r.addAttempt(Attempt{Step: r.step, CLI: spec.CLI, Runtime: spec.Runtime, Model: model, Outcome: outcomeFailed, Detail: why}, &specCopy)
				r.warn("dispatch: %s", why)
				return "stop", why, nil
			}
		}
		hardCapUSD, pricing, capRefuse := r.hardCapForSpec(spec, adapter)
		if capRefuse != "" {
			r.addAttempt(Attempt{Step: r.step, CLI: spec.CLI, Runtime: spec.Runtime, Model: model, Outcome: outcomeFailed, Detail: capRefuse}, &specCopy)
			if isFallback {
				r.say("dispatch: %s", capRefuse)
				appendLine(filepath.Join(r.stateDir, trailFile), "dispatch: "+capRefuse)
				return "skip", capRefuse, nil
			}
			r.outcome = outcomeFailed
			r.warn("dispatch: %s", capRefuse)
			return "stop", capRefuse, nil
		}
		check, err := guardutil.PreflightCLI(r.ctx, spec.CLI, bin, r.pick.layers, modelstep.WithEnv(r.env.Environ, map[string]string{"PATH": path}), nil)
		if err != nil {
			return "", "", err
		}
		if why := guardutil.FormatRefusal("dispatch", check); why != "" {
			r.addAttempt(Attempt{Step: r.step, CLI: spec.CLI, Runtime: spec.Runtime, Model: model, Outcome: outcomeFailed, Detail: why}, &specCopy)
			if isFallback {
				r.say("dispatch: %s", why)
				appendLine(filepath.Join(r.stateDir, trailFile), "dispatch: "+why)
				return "skip", why, nil
			}
			r.outcome = outcomeFailed
			r.warn("dispatch: %s", why)
			return "stop", why, nil
		}
		if serving {
			res, err := r.vetMainResult()
			if err != nil {
				return "", "", err
			}
			if res.Kind != vetOK {
				out := res.outcome()
				r.outcome = out
				r.addAttempt(Attempt{Step: r.step, CLI: spec.CLI, Runtime: spec.Runtime, Model: model, Outcome: out, Detail: res.Detail}, &specCopy)
				r.warn("dispatch: %s: %s", vetLabel(res.Kind), res.Detail)
				return "stop", res.Detail, nil
			}
		}
		environ, err := r.environ(spec, cfg.Legacy, token, brokerDir, brokerToken, path)
		if err != nil {
			return "", "", err
		}
		began := r.deps.Now()
		r.say("dispatch: %s %s on %s (%s, %s, max_tokens %d)", r.step, r.id, spec.CLI, spec.Runtime, model, spec.MaxTokens)
		st := r.st
		st.Step, st.CLI, st.Runtime, st.Model, st.Worktree, st.StartedAt, st.Outcome, st.ReviewMode = r.step, spec.CLI, spec.Runtime, model, r.cwd, r.stamp(), outcomeRunning, r.opts.mode
		// a stop marker of an earlier run goes before the state says running: one written after is this run's
		_ = os.Remove(filepath.Join(r.stateDir, modelstep.StopFile))
		if err := save(st); err != nil {
			return "", "", err
		}
		request := modelstep.RunRequest{
			Argv: argv, Program: bin, Cwd: r.cwd, Env: environ, Adapter: adapter, Cap: spec.MaxTokens,
			HardCapUSD: hardCapUSD, Pricing: pricing,
			StallSeconds: r.pick.settings.StallSeconds, ToolSeconds: r.pick.settings.ToolSeconds, StateDir: r.stateDir,
			OnStart: func(id modelstep.Identity) {
				st.Run = &group{PGID: id.PGID, LockFile: id.LockFile}
				if err := save(st); err != nil {
					r.warn("dispatch: the run's state could not be written, so zn dispatch stop cannot reach it: %v", err)
				}
			},
			OnLine: func(line string, tokens int) {
				appendLine(filepath.Join(r.stateDir, trailFile), line)
				_ = os.WriteFile(filepath.Join(r.stateDir, tokensFile), []byte(strconv.Itoa(tokens)+"\n"), 0o644) // the next line writes it again
			},
		}
		if adapter.CallCapped {
			request.MaxCalls, request.MaxSeconds = spec.MaxCalls, spec.MaxMinutes*60
		}
		var before snapshot
		var attemptStart time.Time
		serve := func() {
			serveBroker(brokerDir, brokerToken, func(req publish.BrokerRequest) publish.BrokerResult {
				var intent func(base, sha string) error
				if r.step == "z-ticket" {
					intent = func(base, sha string) error {
						r.pushedThisAttempt = true
						st.Pushes = append(st.Pushes, PushIntent{Base: base, SHA: sha})
						return save(st)
					}
				} else {
					intent = func(_, _ string) error {
						r.pushedThisAttempt = true
						return nil
					}
				}
				res := r.answerStepWithIntent(r.id, req, intent)
				if res.OK && req.Ref == "" {
					st.Pushed = append(st.Pushed, res.SHA)
				}
				return res
			})
		}
		if serving {
			request.SandboxProfile = r.writeJailProfile()
			if r.shouldPrewarmTestPool(request.SandboxProfile) {
				r.prewarmTestPool()
			}
			clearViolations(r.stateDir)
			attemptStart = time.Now().UTC()
			before = r.snapshot()
			request.OnTick = serve
		} else {
			request.BeatFile = filepath.Join(r.stateDir, beatFile)
		}
		if serving {
			r.guard.subSpec = nil
			r.guard.subActivity = ""
			r.guard.subStep = ""
			r.guard.subLanded = false
			if spec.Substituted && (r.step == "z-design" || r.step == "z-raft") {
				r.guard.subSpec = &specCopy
				r.guard.subActivity = r.pick.activity
				r.guard.subStep = r.step
			}
			defer func() {
				r.guard.subSpec = nil
				r.guard.subActivity = ""
				r.guard.subStep = ""
			}()
		}
		var guessSnap map[string]guessBackup
		var raftStageRef, raftPrevSHA, raftNewSHA string
		if r.stageDir != "" && (r.step == "z-design" || r.step == "z-raft") {
			if r.step == "z-raft" && store.IsRaftID(r.id) {
				if spec.Substituted {
					prev, next, gerr := r.appendRaftStageSubGuesses(r.stageDir, r.id, &specCopy)
					if gerr != nil {
						return "", "", gerr
					}
					if next != "" {
						if meta, _, found, _ := plumbing.FindStage(r.main, r.id); found {
							raftStageRef = meta.StageRef
						}
						raftPrevSHA, raftNewSHA = prev, next
					}
				}
			} else {
				guessSnap = r.snapshotGuesses(r.stageDir, r.id)
				if spec.Substituted {
					if gerr := r.recordSubstitutionGuess(r.stageDir, r.step, r.id, &specCopy); gerr != nil {
						return "", "", gerr
					}
				}
			}
		}
		pushedBefore := len(st.Pushed)
		res, _ := r.deps.Drive(r.ctx, request)
		r.holdBeat() // the review still lands and the spend is still recorded
		outcome, detail := string(res.Outcome), res.Detail
		if outcome == "quota" {
			detail = fmt.Sprintf("%s is out of quota (%s)", spec.CLI, detail)
		}
		if serving {
			serve()
			vres, err := r.tripwireState(before, r.stateDir, attemptStart, res.WriteJailed)
			if err != nil {
				return "", "", err
			}
			if vres.Kind != vetOK {
				outcome, detail = vres.outcome(), vres.Detail
				r.warn("dispatch: %s: %s", vetLabel(vres.Kind), vres.Detail)
			}
		}
		if spec.Substituted && outcome != dispatch.OutcomeOK && len(st.Pushed) == pushedBefore {
			if guessSnap != nil {
				r.restoreGuesses(guessSnap)
			}
			if raftStageRef != "" && raftPrevSHA != "" && raftNewSHA != "" {
				r.restoreRaftStageRef(raftStageRef, raftPrevSHA, raftNewSHA)
			}
		}
		r.outcome = outcome
		r.activeSpec = &specCopy
		r.addAttemptTimed(Attempt{Step: r.step, CLI: spec.CLI, Runtime: spec.Runtime, Model: model, Outcome: outcome, Detail: detail,
			Tokens: int64(res.Tokens), CostUSD: res.CostUSD, Minutes: math.Round(r.deps.Now().Sub(began).Minutes()*10) / 10, Wall: res.Wall, CPU: res.CPU}, &specCopy, began, r.deps.Now())
		if r.budgetCfg.Present && res.CostUSD > 0 {
			trib := r.budgetPrimary
			if trib == "" {
				trib = "unsorted"
			}
			periodKind := "monthly"
			if tc, ok := r.budgetCfg.Tributary(trib); ok {
				periodKind = tc.Period
			}
			now := r.deps.Now().UTC()
			periodKey, _, _, _ := budget.PeriodFor(periodKind, now)
			phase, _ := dispatch.PhaseOf(r.step, r.opts.mode)
			row := budget.LedgerRow{
				When:      now,
				Tributary: trib,
				Period:    periodKey,
				RunID:     filepath.Base(r.stateDir),
				ItemID:    r.id,
				Phase:     phase,
				Model:     model,
				CostUSD:   res.CostUSD,
				Tokens:    int64(res.Tokens),
				Outcome:   outcome,
			}
			if _, berr := budget.AppendLedger(r.ctx, r.main, r.env.Environ, []budget.LedgerRow{row}, fmt.Sprintf("budget: %s %s %s $%.4f", trib, r.id, outcome, res.CostUSD)); berr != nil {
				r.warn("dispatch: could not append budget ledger row: %v", berr)
			}
		}
		r.say("dispatch: %s on %s: %s (%s), %d tokens", r.step, spec.CLI, outcome, detail, res.Tokens)
		if r.isReview() && outcome != dispatch.OutcomeOK { // only the attempt that ends the step well lands a review
			_ = os.Rename(r.draft(), filepath.Join(r.stateDir, fmt.Sprintf("review-attempt-%d.md", len(r.attempts))))
		}
		return outcome, detail, nil
	}
	runWithSchemaRetry := func(spec guardutil.Spec, isFallback bool) (string, string, error) {
		retries := 0
		for {
			outcome, detail, err := runOne(spec, isFallback)
			if err != nil {
				return "", "", err
			}
			if spec.Runtime != "claude-cli" || outcome != modelstep.OutcomeSchemaEnforcementFailed || retries >= modelstep.ClaudeSchemaRetryLimit {
				return outcome, detail, nil
			}
			retries++
			msg := fmt.Sprintf("dispatch: %s hit %s; retrying %s (%d/%d)", spec.CLI, modelstep.OutcomeSchemaEnforcementFailed, guardutil.SpecID(spec), retries, modelstep.ClaudeSchemaRetryLimit)
			r.say("%s", msg)
			appendLine(filepath.Join(r.stateDir, trailFile), msg)
		}
	}
	pushesBefore := len(r.st.Pushes)
	if len(r.pick.pool) > 0 && (r.pick.settings.Fallthrough || r.opts.frontier) {
		anyQuota := false
		lastSkipWhy := ""
		for i, cand := range r.pick.pool {
			hasMore := i+1 < len(r.pick.pool)
			outcome, detail, err := runWithSchemaRetry(cand.Spec, true)
			if err != nil {
				return err
			}
			if outcome == dispatch.OutcomeOK {
				r.outcome = dispatch.OutcomeOK
				break
			}
			if outcome == "skip" {
				lastSkipWhy = detail
				continue
			}
			if outcome == "quota" {
				anyQuota = true
				if r.primaryQuotaDetail == "" {
					r.primaryQuotaDetail = detail
				}
				r.outcome = "quota"
				if r.pushedThisAttempt || len(r.st.Pushes) > pushesBefore || pathExists(filepath.Join(r.stateDir, questionsFile)) {
					r.say("dispatch: %s hit quota after pushing or writing questions.md; not falling back", cand.Spec.CLI)
					break
				}
				if hasMore {
					next := r.pick.pool[i+1].Spec
					msg := fmt.Sprintf("dispatch: %s hit quota; falling back to %s (%s, %s)", cand.Spec.CLI, next.CLI, next.Runtime, guardutil.SpecID(next))
					r.say("%s", msg)
					appendLine(filepath.Join(r.stateDir, trailFile), msg)
					continue
				}
				break
			}
			break
		}
		if r.outcome != dispatch.OutcomeOK {
			if anyQuota {
				r.outcome = "quota"
			} else if lastSkipWhy != "" {
				r.outcome = outcomeFailed
				r.warn("dispatch: %s", lastSkipWhy)
				if len(r.attempts) > 0 && r.attempts[len(r.attempts)-1].Detail == "" {
					r.attempts[len(r.attempts)-1].Detail = lastSkipWhy
				}
			}
		}
		if r.outcome == "quota" {
			r.warn("dispatch: %s is out of quota; rerun with --cli <name> to run it on another CLI", r.pick.cli)
		}
		return nil
	}
	primary := *r.pick.spec
	primaryOutcome, primaryDetail, err := runWithSchemaRetry(primary, false)
	if err != nil {
		return err
	}
	if primaryOutcome == "quota" && (r.pushedThisAttempt || len(r.st.Pushes) > pushesBefore || pathExists(filepath.Join(r.stateDir, questionsFile))) {
		r.say("dispatch: %s hit quota after pushing or writing questions.md; not falling back", primary.CLI)
	} else if primaryOutcome == "quota" {
		r.primaryQuotaDetail = primaryDetail
		prevCLI := primary.CLI
		fallbacks, err := guardutil.FallbackSpecsAt(r.pick.layers, r.pick.cli, r.pick.activity, r.pick.level, r.pick.authors, r.pick.turn)
		if err != nil {
			return err
		}
		for _, fb := range fallbacks {
			msg := fmt.Sprintf("dispatch: %s hit quota; falling back to %s (%s, %s)", prevCLI, fb.CLI, fb.Runtime, guardutil.SpecID(fb))
			r.say("%s", msg)
			appendLine(filepath.Join(r.stateDir, trailFile), msg)
			fbOutcome, _, err := runWithSchemaRetry(fb, true)
			if err != nil {
				return err
			}
			if fbOutcome == dispatch.OutcomeOK {
				r.outcome = dispatch.OutcomeOK
				break
			}
			if fbOutcome == "quota" {
				r.outcome = "quota"
				prevCLI = fb.CLI
				if r.pushedThisAttempt || len(r.st.Pushes) > pushesBefore || pathExists(filepath.Join(r.stateDir, questionsFile)) {
					r.say("dispatch: %s hit quota after pushing or writing questions.md; not falling back", fb.CLI)
					break
				}
				continue
			}
			if fbOutcome != "skip" {
				break
			}
		}
	}
	if r.outcome == "quota" {
		r.warn("dispatch: %s is out of quota; rerun with --cli <name> to run it on another CLI", r.pick.cli)
	}
	return nil
}

// writeJailProfile builds the SBPL write-jail profile for this serving step.
func (r *modelRun) writeJailProfile() string {
	wt := ""
	ownGitDir := ""
	if r.cwd != "" && r.cwd != r.main {
		wt = r.cwd
		ownGitDir = readOwnGitDir(r.cwd)
	}
	var homeCaches []string
	if reg, ok := r.registryAt(r.mainRef()); ok {
		for _, p := range reg.Projects {
			if hc := dispatch.HomeCacheDir(r.main, p.Home); hc != "" {
				homeCaches = append(homeCaches, hc)
			}
		}
	}
	expand := func(p string) []string {
		clean := filepath.Clean(p)
		resolved := guardutil.ResolveExistingPrefix(clean)
		if resolved != "" && resolved != clean {
			return []string{clean, resolved}
		}
		return []string{clean}
	}
	return dispatch.BuildWriteJailProfile(dispatch.WriteJailPaths{
		Main:       r.main,
		Worktree:   wt,
		OwnGitDir:  ownGitDir,
		StageDir:   r.stageDir,
		HomeCaches: homeCaches,
	}, expand)
}

func readOwnGitDir(worktree string) string {
	dotGit := filepath.Join(worktree, ".git")
	st, err := os.Lstat(dotGit)
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	raw, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(raw))
	if nl := strings.IndexByte(line, '\n'); nl >= 0 {
		line = strings.TrimSpace(line[:nl])
	}
	target, ok := strings.CutPrefix(line, "gitdir:")
	if !ok {
		return ""
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(worktree, target)
	}
	return filepath.Clean(target)
}

func (r *modelRun) shouldPrewarmTestPool(profile string) bool {
	return profile != "" && runtime.GOOS == "darwin" &&
		r.getenv("ZN_LIVE") != "off" && r.getenv("ZN_TEST_POOL") != "off" &&
		!doctor.Checking(r.ctx, r.root, r.env.Environ)
}

func (r *modelRun) prewarmTestPool() {
	znliveBin := filepath.Join(r.main, ".cache", "bin", "znlive")
	if !guardutil.IsFile(znliveBin) {
		return
	}
	pctx, cancel := context.WithTimeout(r.ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pctx, znliveBin, "pool-status", "--autostart")
	cmd.Dir = r.main
	cmd.Env = r.env.Environ
	_ = cmd.Run()
}

// realPath is PATH without any z-nile/bin, so that the real git and gh are found there and never the wrappers.
func (d *dispatcher) realPath() string {
	path := d.getenv("PATH")
	if path == "" {
		path = "/usr/bin:/bin"
	}
	var out []string
	for _, dir := range filepath.SplitList(path) {
		at := dir
		if !filepath.IsAbs(at) {
			at = filepath.Join(d.root, at)
		}
		if dir != "" && !guardutil.IsWrapperBinDir(at) {
			out = append(out, dir)
		}
	}
	return gitx.PreferRealGitPath(strings.Join(out, string(filepath.ListSeparator)))
}

// environ is a step's whole environment. A name added here goes on one of z-nile/lib/fence.sh's lists too, or a spec run would see it.
func (r *modelRun) environ(spec guardutil.Spec, legacy bool, token, brokerDir, brokerToken, path string) ([]string, error) {
	repo, err := cli.PhysicalDir(r.root)
	if err != nil {
		return nil, err
	}
	set := map[string]string{
		"PATH":                filepath.Join(repo, "z-nile", "bin") + string(filepath.ListSeparator) + path,
		"ZN_DISPATCH":         "1",
		"ZN_HEADLESS":         "1",
		"ZN_DISPATCH_DIR":     r.stateDir,
		"ZN_DISPATCH_HOME":    r.home,
		"ZN_REAL_GIT":         r.realTool(r.deps.Git, "git"),
		"ZN_REAL_GH":          r.realTool(r.deps.GH, "gh"),
		"ZN_PUBLISH_BROKER":   brokerDir,
		"ZN_PUBLISH_TOKEN":    brokerToken,
		"ZN_DISPATCHER_PID":   strconv.Itoa(os.Getpid()),
		"ZN_CLI":              spec.CLI, // a ./zn model or a nested dispatch in the step reads it
		"ZN_ACTOR":            stateutil.ProvenanceAgent(spec.Model, spec.Effort),
		plumbing.StageDirEnv:  r.stageDir,
		plumbing.StageRootEnv: "",
	}
	if r.stageDir != "" {
		set[plumbing.StageRootEnv] = r.main
	}
	// the session of the shell that started the run is not the step's: its CLI sets its own
	for _, pair := range guardutil.SessionVars {
		set[pair[0]] = ""
	}
	if r.personsCLI() != "" || !legacy {
		set["ZN_DISPATCH_CLI"] = spec.CLI
	}
	own, err := agentEnv(r.env.Environ, token, filepath.Join(r.stateDir, "gh"))
	if err != nil {
		return nil, err
	}
	for _, more := range []map[string]string{own, modelstep.StepEnv[spec.Runtime]} {
		for name, value := range more {
			set[name] = value
		}
	}
	return modelstep.WithEnv(r.env.Environ, set), nil
}

// realTool is the real git or gh, "" when PATH has none.
func (d *dispatcher) realTool(given, name string) string {
	if given != "" {
		return given
	}
	return guardutil.ResolveRealBinInDir(d.root, name, d.realPath())
}

// draft is the one place a reviewer writes: the dispatcher numbers the review and moves it to the item's folder.
func (r *modelRun) draft() string { return filepath.Join(r.stateDir, "review.md") }

// filing says which round a review would be filed as now.
func (r *modelRun) filing() (dispatch.Filing, error) {
	in := dispatch.FilingInput{Mode: r.opts.mode, Dir: r.item.Dir, Prefix: r.reviewPrefix(), RaftID: r.id,
		Reviews: query.FilesWith(filepath.Join(r.itemRoot(), filepath.FromSlash(r.item.Dir)), r.reviewPrefix())}
	if r.opts.mode == "raft" {
		raw, err := os.ReadFile(filepath.Join(r.itemRoot(), filepath.FromSlash(r.item.Doc)))
		if err != nil {
			return dispatch.Filing{}, err
		}
		in.Grouped = cli.LenientFront(string(raw))["grouped"]
		return dispatch.PlanFiling(in), nil
	}
	if r.opts.mode == "code" {
		tracker, _, err := r.dispatcher.item(r.id)
		if err != nil {
			return dispatch.Filing{}, err
		}
		fsha, pid, fin, ferr := r.codeFinishStamp(tracker)
		if ferr != nil {
			return dispatch.Filing{}, ferr
		}
		if !fin {
			return dispatch.Filing{Refusal: fmt.Sprintf("%s is not finished: zn finish %s", r.id, r.id)}, nil
		}
		revName, revText, refName, refText, num := guardutil.LatestIssueReview(r.ctx, r.itemRoot(), r.env.Environ, "", r.item.Dir)
		if num > 0 {
			rawDoc, _ := os.ReadFile(filepath.Join(r.itemRoot(), filepath.FromSlash(r.item.Doc)))
			docText := string(rawDoc)
			in.Current = completion.Current(revText, refText, fsha, pid)
			risk := cli.LenientFront(docText)["risk"]
			if completion.RequiresReview(guardutil.IssueRiskOnMain(r.ctx, r.cwd, r.env.Environ, *r.item)) {
				risk = "risky"
			}
			in.Unanswered = completion.Layer(completion.LayerInput{
				Risk:       risk,
				FinishSHA:  fsha,
				PatchID:    pid,
				Review:     revText,
				Refute:     refText,
				Doc:        docText,
				ReviewName: revName,
				RefuteName: refName,
				TargetID:   r.item.ID,
				Checks:     guardutil.AnswerChecksFor(r.ctx, r.cwd, r.env.Environ, tracker, *r.item),
				IsBacklog: func(id string) bool {
					found, ferr := tracker.Find(id)
					return ferr == nil && found != nil && found.Kind == store.KindIssue && found.State == store.StateBacklog
				},
			})
			// If the only failure is currency (stale review that IS otherwise answered), allow next round.
			if in.Unanswered != "" && !in.Current {
				if strings.Contains(in.Unanswered, "not current") || strings.Contains(in.Unanswered, "no Commit:/Patch: stamp") {
					in.Unanswered = ""
				}
			}
		}
		return dispatch.PlanFiling(in), nil
	}
	if r.opts.mode == "final" {
		in.OnMain = guardutil.Rounds(r.ctx, r.cwd, r.env.Environ, "origin/main", r.item.Dir, "final-review-")
		in.Frontier = r.opts.frontier
	}
	tracker, _, err := r.dispatcher.item(r.id)
	if err != nil {
		return dispatch.Filing{}, err
	}
	in.Step, err = r.roundStep(tracker)
	return dispatch.PlanFiling(in), err
}

// fileReview moves the reviewer's one file into the item's folder and returns its name without the suffix. One that cannot be filed is kept
// under a number no run uses again, and the step fails.
func (r *modelRun) fileReview() string {
	if !guardutil.IsFile(r.draft()) {
		r.fail(fmt.Sprintf("the reviewer wrote no review (%s)", r.draft()))
		return ""
	}
	dir := r.item.Dir
	filing, err := r.filing()
	why := filing.Refusal
	if err != nil {
		why = fmt.Sprintf("%s could not be read (%v)", dir, err)
	}
	stem := fmt.Sprintf("%s%03d", r.reviewPrefix(), filing.Number)
	if why == "" && r.opts.mode == "code" {
		rawDraft, rerr := os.ReadFile(r.draft())
		if rerr != nil {
			why = fmt.Sprintf("could not read review draft (%v)", rerr)
		} else if completion.HasStamp(string(rawDraft)) {
			why = "reviewer wrote a Commit: or Patch: stamp; the dispatcher stamps per-layer reviews"
		} else if tracker, _, terr := r.dispatcher.item(r.id); terr != nil {
			why = fmt.Sprintf("could not open tracker (%v)", terr)
		} else if fsha, pid, ok, cerr := r.codeFinishStamp(tracker); cerr != nil || !ok {
			why = fmt.Sprintf("%s is not finished: zn finish %s", r.id, r.id)
		} else {
			stamped := completion.Stamp(string(rawDraft), fsha, pid)
			if werr := os.WriteFile(r.draft(), []byte(stamped), 0o644); werr != nil {
				why = fmt.Sprintf("could not stamp review (%v)", werr)
			}
		}
	}
	if why == "" {
		if profile, _ := workprofile.RawFromEnv(r.env.Environ); profile != "" {
			rawDraft, rerr := os.ReadFile(r.draft())
			if rerr != nil {
				why = fmt.Sprintf("could not read review draft (%v)", rerr)
			} else {
				stamped := workprofile.StampReview(string(rawDraft), profile)
				if werr := os.WriteFile(r.draft(), []byte(stamped), 0o644); werr != nil {
					why = fmt.Sprintf("could not stamp review profile (%v)", werr)
				}
			}
		}
	}
	traceDest := ""
	traceDraft := filepath.Join(r.stateDir, "trace.md")
	if why == "" && r.opts.mode == "final" {
		if !guardutil.IsFile(traceDraft) {
			why = fmt.Sprintf("the reviewer wrote no trace.md (%s)", traceDraft)
		} else if guardutil.Marked(r.ctx, r.cwd, r.env.Environ, *r.item) {
			traceDest = filepath.Join(r.itemRoot(), filepath.FromSlash(dir), fmt.Sprintf("trace-%03d.md", filing.Number))
		} else {
			traceDest = filepath.Join(r.itemRoot(), filepath.FromSlash(dir), "trace.md")
		}
	}
	if why == "" {
		err := os.Rename(r.draft(), filepath.Join(r.itemRoot(), filepath.FromSlash(dir), stem+".md"))
		if err == nil && traceDest != "" {
			err = os.Rename(traceDraft, traceDest)
		}
		if err == nil {
			line := fmt.Sprintf("dispatch: the review is %s/%s.md", dir, stem)
			r.say("%s", line)
			log := filepath.Join(r.home, r.id)
			if os.MkdirAll(log, 0o755) == nil {
				appendLine(filepath.Join(log, "filed.log"), line) // ./zn commit reads it to see who filed the review
			}
			return stem
		}
		why = fmt.Sprintf("%s/%s.md could not be written (%v)", dir, stem, err)
	}
	kept := filepath.Join(r.stateDir, fmt.Sprintf("review-unfiled-%d.md", nextUnfiled(r.stateDir)))
	if err := os.Rename(r.draft(), kept); err != nil {
		r.fail(fmt.Sprintf("%s; the review could not be kept: it stays at %s", why, r.draft()))
	} else {
		r.fail(fmt.Sprintf("%s; the review is kept at %s", why, kept))
	}
	return ""
}

func nextUnfiled(dir string) int {
	last := 0
	entries, _ := os.ReadDir(dir) // no folder, no review kept yet
	for _, e := range entries {
		if m := unfiledName.FindStringSubmatch(e.Name()); m != nil {
			n, _ := strconv.Atoi(m[1])
			last = max(last, n)
		}
	}
	return last + 1
}

// notesFor returns the winning spend-row subject and per-attempt subjects using each attempt's own same-model status.
func (r *modelRun) notesFor(target, filed string) (string, []string) {
	base := filed
	if base == "" {
		base = "dispatch " + r.step
	} else if r.opts.mode == "raft" && strings.HasPrefix(target, "R") {
		base = spendutil.RaftSubject(target, base)
	}
	forSpec := func(spec *guardutil.Spec) string {
		s := base
		if len(r.pick.authors) > 0 && spec != nil && spec.SameAsAuthor && spec.Writer != "" {
			s = s + " " + spendutil.ReviewRecNote(spec.Writer)
		}
		if spec != nil && spec.Substituted {
			if subNote := guardutil.SubstitutionNote(*spec); subNote != "" {
				s = s + " " + subNote
			}
		}
		return s
	}
	perAttempt := make([]string, len(r.attempts))
	for i := range r.attempts {
		if r.isReview() && r.attempts[i].Outcome != dispatch.OutcomeOK {
			perAttempt[i] = fmt.Sprintf("dispatch zz-review (%s)", r.attempts[i].Outcome)
			continue
		}
		var sp *guardutil.Spec
		if i < len(r.attemptSpecs) {
			sp = r.attemptSpecs[i]
		}
		perAttempt[i] = forSpec(sp)
	}
	return forSpec(r.activeSpec), perAttempt
}

type guessBackup struct {
	exists bool
	data   []byte
}

func (r *modelRun) snapshotGuesses(root, targetID string) map[string]guessBackup {
	if root == "" || filepath.Clean(root) == filepath.Clean(r.main) || targetID == "" {
		return nil
	}
	tracker, item, err := r.dispatcher.item(targetID)
	if err != nil || item == nil {
		return nil
	}
	var issues []store.Item
	if item.Kind == store.KindRaft {
		members, merr := tracker.Members(item.ID)
		if merr != nil {
			return nil
		}
		issues = members
	} else {
		issues = []store.Item{*item}
	}
	snap := make(map[string]guessBackup, len(issues))
	for _, iss := range issues {
		gPath := filepath.Join(root, filepath.FromSlash(iss.Dir), query.GuessesFile)
		raw, rerr := os.ReadFile(gPath)
		if rerr == nil {
			snap[gPath] = guessBackup{exists: true, data: raw}
		} else {
			snap[gPath] = guessBackup{exists: false}
		}
	}
	return snap
}

func (r *modelRun) restoreGuesses(snap map[string]guessBackup) {
	for gPath, bk := range snap {
		if bk.exists {
			_ = fsx.ReplaceFile(gPath, bk.data, 0o644)
		} else {
			_ = os.Remove(gPath)
		}
	}
}

func (r *modelRun) appendRaftStageSubGuesses(stageDir, raftID string, spec *guardutil.Spec) (prevSHA, newSHA string, err error) {
	if spec == nil || !spec.Substituted || !store.IsRaftID(raftID) {
		return "", "", nil
	}
	meta, foundDir, found, ferr := plumbing.FindStage(r.main, raftID)
	if ferr != nil {
		return "", "", ferr
	}
	if !found || meta.Kind != plumbing.KindRaft {
		return "", "", fmt.Errorf("raft stage %s not found", raftID)
	}
	if stageDir == "" {
		stageDir = foundDir
	}
	prevRaw, _, ok := r.gitRaw(r.main, "rev-parse", "--verify", "-q", meta.StageRef)
	prevSHA = strings.TrimSpace(prevRaw)
	if !ok || prevSHA == "" {
		return "", "", fmt.Errorf("stage ref %s is missing", meta.StageRef)
	}
	raftDocRel := meta.ItemDir + "/" + raftID + ".md"
	raftText := ""
	if raw, rerr := os.ReadFile(filepath.Join(stageDir, filepath.FromSlash(raftDocRel))); rerr == nil {
		raftText = string(raw)
	} else if show, _, sok := r.gitRaw(r.main, "show", prevSHA+":"+raftDocRel); sok {
		raftText = show
	}
	if raftText == "" {
		return prevSHA, "", nil
	}
	doc, perr := frontmatter.Parse(raftText)
	if perr != nil {
		return prevSHA, "", perr
	}
	issuesRaw, _ := doc.Get("issues")
	memberIDs := frontmatter.IDList(issuesRaw)
	if len(memberIDs) == 0 {
		return prevSHA, "", nil
	}
	when := r.deps.Now().UTC().Format("2006-01-02")
	modelID := guardutil.SpecID(*spec)
	var changes []gitx.TreeChange
	for _, mid := range memberIDs {
		docRel := meta.Root + "/issues/" + mid + "/" + mid + ".md"
		if _, _, exists := r.gitRaw(r.main, "show", prevSHA+":"+docRel); !exists {
			continue
		}
		gRel := meta.Root + "/issues/" + mid + "/" + query.GuessesFile
		existing, _, _ := r.gitRaw(r.main, "show", prevSHA+":"+gRel)
		updated, _, added, aerr := query.AppendSubstitutionGuess(existing, "raft", when, r.pick.activity, spec.SubstitutedFrom, spec.StandInAlias, modelID)
		if aerr != nil {
			return prevSHA, "", aerr
		}
		if added {
			changes = append(changes, gitx.TreeChange{Path: gRel, Mode: "100644", Content: []byte(updated)})
		}
	}
	if len(changes) == 0 {
		return prevSHA, "", nil
	}
	sha, cerr := gitx.PlumbingCommit(r.ctx, r.main, changes, gitx.CommitOptions{
		Env:       r.env.Environ,
		Parent:    prevSHA,
		Message:   "tracker: record substitution guess for " + raftID,
		UpdateRef: meta.StageRef,
	})
	if cerr != nil {
		return prevSHA, "", cerr
	}
	return prevSHA, sha, nil
}

func (r *modelRun) restoreRaftStageRef(stageRef, prevSHA, expectedNewSHA string) {
	_, _, _ = r.gitRaw(r.main, "update-ref", stageRef, prevSHA, expectedNewSHA)
}

func (r *modelRun) recordSubstitutionGuess(root, stepName, targetID string, spec *guardutil.Spec) error {
	if spec == nil || !spec.Substituted || targetID == "" {
		return nil
	}
	if root == "" || filepath.Clean(root) == filepath.Clean(r.main) {
		return fmt.Errorf("refusing to write substitution guess into main checkout %s", root)
	}
	if store.IsRaftID(targetID) {
		_, _, err := r.appendRaftStageSubGuesses(root, targetID, spec)
		return err
	}
	guessStep := "design"
	if stepName == "z-raft" || r.opts.mode == "raft" {
		guessStep = "raft"
	}
	tracker, item, err := r.dispatcher.item(targetID)
	if err != nil || item == nil {
		return err
	}
	var issues []store.Item
	if item.Kind == store.KindRaft {
		members, merr := tracker.Members(item.ID)
		if merr != nil {
			return merr
		}
		issues = members
	} else {
		issues = []store.Item{*item}
	}
	when := r.deps.Now().UTC().Format("2006-01-02")
	modelID := guardutil.SpecID(*spec)
	for _, iss := range issues {
		gPath := filepath.Join(root, filepath.FromSlash(iss.Dir), query.GuessesFile)
		existing := ""
		if raw, rerr := os.ReadFile(gPath); rerr == nil {
			existing = string(raw)
		}
		updated, _, added, aerr := query.AppendSubstitutionGuess(existing, guessStep, when, r.pick.activity, spec.SubstitutedFrom, spec.StandInAlias, modelID)
		if aerr != nil {
			return aerr
		}
		if added {
			if err := os.MkdirAll(filepath.Dir(gPath), 0o755); err != nil {
				return err
			}
			if err := fsx.ReplaceFile(gPath, []byte(updated), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// adopt gives the run the one issue its capture put on main. It acquires the new issue's lock before writing
// its state and clears the "new" state folder out of running so the next `dispatch new` does not see a lost run.
func (r *modelRun) adopt() (string, string) {
	var made []string
	for _, id := range r.issuesOnMain() {
		if !slices.Contains(r.opts.before, id) {
			made = append(made, id)
		}
	}
	if len(made) != 1 {
		r.refuse(outcomeFailed, "", "", "", fmt.Sprintf("z-idea made %d issues on origin/main, not one", len(made)))
		return r.id, ""
	}
	newID := made[0]
	newDir := filepath.Join(r.home, newID)
	wasDir := r.st.Dir
	if refusal := r.lock(newDir); refusal != "" {
		r.refuse(outcomeFailed, "", "", "", refusal)
		return r.id, ""
	}
	if pathExists(filepath.Join(newDir, "state.json")) {
		r.unlock(newDir)
		r.refuse(outcomeFailed, "", "", "", fmt.Sprintf("%s already has dispatch state; run zn dispatch retry new to adopt its exchange without overwriting it", newID))
		return r.id, ""
	}
	if err := r.joinAndMoveExchange(r.st, newID, newDir); err != nil {
		r.unlock(newDir)
		r.refuse(outcomeFailed, "", "", "", err.Error())
		return r.id, ""
	}
	r.st.Sealed = nil
	r.st.Pushes = nil
	if wasDir != "" && wasDir != newDir {
		_ = os.Remove(filepath.Join(wasDir, "state.json"))
	}
	if existing := loadAt(newID, newDir); existing != nil {
		if len(existing.History) > 0 {
			r.st.History = append(existing.History, r.st.History...)
		}
		if len(existing.Pending) > 0 {
			r.st.Pending = append(existing.Pending, r.st.Pending...)
		}
		if len(existing.Merged) > 0 {
			r.st.Merged = append(existing.Merged, r.st.Merged...)
		}
		if len(existing.Pushed) > 0 {
			r.st.Pushed = append(existing.Pushed, r.st.Pushed...)
		}
		if len(existing.Sealed) > 0 {
			r.st.Sealed = existing.Sealed
		}
	}
	r.st.ID, r.st.Dir = newID, newDir
	if wasDir == newDir {
		return newID, ""
	}
	return newID, wasDir
}

// scriptStep runs a step that is one ./zn command and no model.
func (d *dispatcher) scriptStep(st *State, step, id string, extra []string) (string, error) {
	argv, err := dispatch.ScriptArgv(step, id, extra)
	if err != nil {
		return "", err
	}
	def, err := dispatch.LookupStep(step)
	if err != nil {
		return "", err
	}
	dir := d.main
	if def.Where == dispatch.WhereWorktree {
		if dir, err = d.worktree("raft-" + strings.ToLower(id)); err != nil {
			return "", err
		}
	}
	d.say("dispatch: %s %s: %s (in %s)", step, id, strings.Join(argv, " "), dir)
	// the rows it records name the person who started the run, and the step
	set := map[string]string{"ZN_VIA": "dispatch:" + step}
	if ident, ok := d.git(dir, "var", "GIT_AUTHOR_IDENT"); ok {
		if m := identName.FindStringSubmatch(ident); m != nil && m[1] != "" {
			set["ZN_ACTOR"] = stateutil.ProvenanceHuman(m[1])
		}
	}
	began := d.deps.Now()
	code := d.runZn(dir, modelstep.WithEnv(d.env.Environ, set), d.env.Stdout, d.env.Stderr, argv[1:]...)
	st.Step, st.CLI, st.Runtime, st.Model, st.Worktree, st.Outcome, st.Detail = step, "", "", "", dir, dispatch.OutcomeOK, "done"
	if code != 0 {
		st.Outcome, st.Detail = outcomeFailed, fmt.Sprintf("exit %d", code)
	}
	st.History = append(st.History, Attempt{Step: step, Runtime: dispatch.StepKindScript, Outcome: st.Outcome, Detail: st.Detail})
	d.logAttempt(st.Dir, st.History[len(st.History)-1], began, d.deps.Now())
	return st.Outcome, save(st)
}
