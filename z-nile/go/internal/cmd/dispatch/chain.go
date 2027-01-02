package dispatch

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/dispatch"
	"znile/internal/frontmatter"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/workprofile"
)

// onMain is an item as origin/main has it.
type onMain struct {
	path   string
	front  map[string]string
	state  string
	status string
}

// fetchTree fetches origin's main and lists the tracker's files on it.
func (d *dispatcher) fetchTree() ([]string, bool) {
	if !cli.HasOrigin(d.ctx, d.root, d.env.Environ) {
		return nil, false
	}
	d.git(d.root, "fetch", "-q", "origin", "main") // offline, the last fetch answers
	return stateutil.OriginTree(d.ctx, d.root, d.env.Environ)
}

func (d *dispatcher) itemOnMain(id string) *onMain {
	files, ok := d.fetchTree()
	doc := stateutil.DocPath(files, id)
	if !ok || doc == "" {
		return nil
	}
	text, _, ok := d.gitRaw(d.root, "show", "origin/main:"+doc)
	if !ok {
		return nil
	}
	front, state := cli.LenientFront(text), string(stateutil.StateOfPath(doc))
	busRecs, _ := stateutil.ReadStatusOverlay(d.ctx, d.root, d.env.Environ, true, false)
	blob := stateutil.OriginBlobSHA(d.ctx, d.root, d.env.Environ, doc)
	eff, stamp, applied := stateutil.EffectiveStatusOverlayFor(front, state, blob, busRecs, id)
	if applied && stamp != "" {
		front["status"] = stamp
	}
	return &onMain{path: doc, front: front, state: state, status: eff}
}

// stateOnMain is where an item lies on origin/main, "" when main does not list it.
func (d *dispatcher) stateOnMain(id string) string {
	if o := d.itemOnMain(id); o != nil {
		return o.state
	}
	return ""
}

func (d *dispatcher) issuesOnMain() []string {
	files, _ := d.fetchTree()
	return stateutil.IDsOf(files, store.KindIssue)
}

// autoMerge is what .models.toml lets the dispatcher merge for an item. What cannot be read lets it merge nothing.
func (d *dispatcher) autoMerge(id string) []string {
	dir := "."
	if id != "" {
		tracker, err := store.OpenTracker(d.root)
		if err != nil {
			return nil
		}
		item, err := tracker.Find(id)
		if err != nil {
			return nil
		}
		if item != nil {
			dir = item.Dir
		}
	}
	prof, perr := workprofile.FromEnv(d.ctx, d.main, d.env.Environ)
	if perr != nil {
		return nil
	}
	if prof != nil {
		return prof.AutoMergeGates()
	}
	layers, err := d.layers(dir)
	if err != nil {
		return nil
	}
	return guardutil.SettingsOf(layers).AutoMerge
}

func (d *dispatcher) prView(branch string) *dispatch.PR {
	if !d.onGitHub() {
		return nil
	}
	out, _, ok := d.gh("pr", "view", branch, "--json", "number,state,isDraft,mergeable,statusCheckRollup,headRefOid")
	if !ok {
		return nil
	}
	return parsePR(out)
}

// facts is what the chain sees of id now.
func (d *dispatcher) facts(st *State, id, description string) (dispatch.Facts, error) {
	f := dispatch.Facts{ID: id, Kind: "none", Where: "none", Status: "none", Description: description,
		Questions: guardutil.IsFile(filepath.Join(st.Dir, questionsFile)), AutoMerge: d.autoMerge(id)}
	var o *onMain
	if id != "" {
		o = d.itemOnMain(id)
	}
	f.OwnClaim = slices.ContainsFunc(st.History, func(a Attempt) bool { return a.Step == "z-design" })
	if st.Outcome != "" && st.Step != "" && st.Outcome != outcomeRunning {
		f.Last = &dispatch.LastStep{Step: st.Step, Outcome: st.Outcome}
	}
	if f.Last != nil && f.Last.Outcome == dispatch.OutcomeOK && st.Worktree != "" && id != "" {
		if out, _, ok := d.zn(st.Worktree, "lessons", "--uncovered", id); !ok {
			for _, line := range strings.Split(out, "\n") {
				if line != "" {
					f.Uncovered = append(f.Uncovered, line)
				}
			}
		}
	}
	if o == nil {
		return f, nil
	}
	f.Kind, f.Where, f.Status, f.Design, f.Raft, f.Folder = "issue", o.state, o.status, o.front["design"], o.front["raft"], path.Dir(o.path)
	if o.status == "blocked" {
		f.Blocked = o.front["blocked"]
		if f.Blocked == "" {
			f.Blocked = "blocked"
		}
	} else if f.Kind == "issue" && f.Raft != "" {
		if ro := d.itemOnMain(f.Raft); ro != nil {
			if ro.status == "blocked" {
				f.Blocked = ro.front["blocked"]
				if f.Blocked == "" {
					f.Blocked = "blocked"
				}
				f.BlockedBy = f.Raft
			} else if d.resolvedDecision(f.Raft) != "" {
				f.ResolvedBy = f.Raft
			}
		}
	}
	f.Idea = o.front["idea"]
	if store.IsRaftID(id) {
		f.Kind = "raft"
	}
	if roots, ok := d.rootsAt(d.mainRef()); ok {
		f.Root, _, _ = projects.RootOf(o.path, roots)
	}
	if f.Kind == "issue" {
		if raw, err := os.ReadFile(filepath.Join(d.main, ".worktree", "raft-"+id, filepath.FromSlash(o.path))); err == nil {
			f.LocalRaft = cli.LenientFront(string(raw))["raft"]
		}
	}
	text := st.Worktree
	if dir := d.stageOf(id); dir != "" {
		text = dir // a staged item's text is its stage's (f0618)
	}
	if text != "" {
		if raw, err := os.ReadFile(filepath.Join(text, filepath.FromSlash(o.path))); err == nil {
			f.OpenHuman = d.filterRuledOpen(id, query.OpenPending(string(raw)))
		}
	}
	f.StagedGate, f.StagedID = d.stagedGate(f, o.path)
	branch := ""
	if f.Kind == "raft" && f.Where == "active" {
		branch = d.runBranch(id, o.front["issues"])
		if !f.Questions && len(f.OpenHuman) == 0 && len(f.Uncovered) == 0 {
			ready, openHuman, unapproved := d.raftFinish(id, o, branch)
			if len(openHuman) > 0 {
				f.OpenHuman = openHuman
			} else {
				f.ReadyToFinish = ready
				f.Unapproved = unapproved
			}
		}
	}
	switch {
	case f.Kind == "issue" && (f.Status == "preparing" || (f.Status == "new" && f.OwnClaim)):
		branch = "prep-" + o.front["slug"]
	case f.Kind == "issue" && f.Status == "prepared" && f.Raft == "":
		branch = "raft-" + id
	}
	if branch == "" {
		return f, nil
	}
	f.PR = d.prView(branch)
	if f.PR == nil || f.PR.State != "OPEN" {
		return f, nil
	}
	f.PR.Branch = branch
	if f.Kind == "raft" {
		var err error
		f.PR.Judged, err = d.judgeRun(f.PR)
		return f, err
	}
	gate := dispatch.GateRaft
	if f.Status == "preparing" {
		gate = dispatch.GatePrep
	}
	var err error
	f.PR.Judged, err = d.judgePR(gate, id, f.PR, f.Folder)
	return f, err
}

func (d *dispatcher) mainRef() string {
	if d.guard.fresh != "" {
		return d.guard.fresh
	}
	return "origin/main"
}

func describeAction(a dispatch.Action) string {
	switch a.Kind {
	case dispatch.ActionKindStep:
		return fmt.Sprintf("next: %s %s", a.Step, a.Target)
	case dispatch.ActionKindMerge:
		return fmt.Sprintf("next: merge the %s PR #%d", a.Gate, a.PR)
	}
	return "stop: " + a.Why
}

// chain runs id's next step until a gate, a question, a failure or the end.
func (d *dispatcher) chain(st *State, id string, opts options) (int, error) {
	if err := d.choose(opts); err != nil {
		return 0, err
	}
	// a one-step run's outcome is not the chain's; a tripped wire, paused main or a lost step stops every run until a person retries it
	if st.Mode != modeChain && st.Outcome != dispatch.OutcomeTripwire && st.Outcome != dispatch.OutcomePausedMain && st.Outcome != outcomeLost {
		st.Outcome = ""
	}
	st.Mode = modeChain
	description := opts.description
	for range dispatch.MaxActions {
		if id != "" && !opts.dryRun {
			if cerr := d.carryResolution(st, id); cerr != nil {
				return 0, cerr
			}
		}
		f, err := d.facts(st, id, description)
		if err != nil {
			return 0, err
		}
		action := dispatch.Next(f)
		d.say("%s", describeAction(action))
		if opts.dryRun {
			return dispatch.ExitDone, d.describeStep(action)
		}
		switch {
		case action.Kind == dispatch.ActionKindStop:
			if action.Step == dispatch.StepFlush {
				if err := d.flush(st); err != nil {
					return 0, err
				}
				if dispatch.IsAwaitingOutcome(st.Outcome) {
					st.Outcome, st.Detail = dispatch.OutcomeOK, action.Why
				}
			} else if dispatch.IsAwaitingOutcome(action.Outcome) {
				st.Outcome, st.Detail = action.Outcome, action.Why
			}
			return action.Code, save(st)
		case action.Kind == dispatch.ActionKindMerge:
			code, err := d.mergeGate(st, id, action, *f.PR)
			if code != dispatch.ExitDone || err != nil {
				return code, err
			}
			continue
		case action.Step == dispatch.StepFollow:
			next, refusal, err := d.follow(st, action.Target)
			if err != nil {
				return 0, err
			}
			if refusal != "" {
				d.say("stop: %s", refusal)
				return dispatch.ExitFailure, nil
			}
			id, st = action.Target, next
			continue
		}
		def, err := dispatch.LookupStep(action.Step)
		if err != nil {
			return 0, err
		}
		if def.Kind == dispatch.StepKindScript {
			if _, err := d.scriptStep(st, action.Step, action.Target, nil); err != nil {
				return 0, err
			}
		} else {
			if id != "" {
				if cerr := d.carryResolution(st, id); cerr != nil {
					return 0, cerr
				}
			}
			stepOpts := opts
			stepOpts.forIssue = id
			capture := action.Step == "z-ticket"
			pushesBefore := len(st.Pushes)
			if capture {
				stepOpts.before = d.issuesOnMain()
			}
			outcome, err := d.modelStep(st, action.Step, action.Target, stepOpts)
			if err != nil {
				return 0, err
			}
			if id != "" {
				if o := d.itemOnMain(id); o != nil && o.status == "blocked" {
					refused := d.cleanupAfterBlock(st, id, o)
					reason := o.front["blocked"]
					if reason == "" {
						reason = "blocked"
					}
					if refused != "" {
						d.say("stop: %s is blocked (%s; set aside %s): ./zn resolve %s <decision>", id, reason, refused, id)
					} else {
						d.say("stop: %s is blocked (%s): ./zn resolve %s <decision>", id, reason, id)
					}
					return dispatch.ExitUser, nil
				}
			}
			if code, handled, qerr := d.handleStepQuestions(st, action.Step, id, pushesBefore, false); qerr != nil {
				return 0, qerr
			} else if handled {
				return code, nil
			}
			if capture && outcome == dispatch.OutcomeOK { // adopt already locked st.Dir and unlocked the "new" folder
				id, description = st.ID, ""
			}
		}
		d.zn(d.main, "sync") // the next facts are fetched anyway
	}
	d.say("stop: the chain ran %d actions without reaching a gate", dispatch.MaxActions)
	return dispatch.ExitFailure, nil
}

// mergeGate merges a gate's pull request and compares what landed with what was judged. A difference is kept as a step of its own, so the next
// run reads it and holds.
func (d *dispatcher) mergeGate(st *State, id string, action dispatch.Action, pr dispatch.PR) (int, error) {
	if action.Gate == dispatch.GateRun {
		return d.landRunWithState(st, id, action, pr)
	}
	ok, err := d.merge(st, action.PR, action.Head)
	if err != nil {
		return 0, err
	}
	if !ok {
		d.say("stop: the %s PR #%d did not merge", action.Gate, action.PR)
		return dispatch.ExitFailure, nil
	}
	why, err := d.afterMerge(pr, id)
	if why == "" || err != nil {
		return dispatch.ExitDone, err
	}
	st.Step, st.Outcome, st.Detail = dispatch.StepMergeCheck, dispatch.OutcomeTripwire, why
	st.History = append(st.History, Attempt{Step: st.Step, Outcome: st.Outcome, Detail: why})
	now := d.deps.Now()
	d.logAttempt(st.Dir, st.History[len(st.History)-1], now, now)
	d.say("stop: %s", why)
	return dispatch.ExitTripwire, save(st)
}

// follow goes on with the raft an issue is in, under the raft's own lock and state. Rows both kept for this moment are written on the way.
func (d *dispatcher) follow(st *State, raft string) (next *State, refusal string, err error) {
	if err := d.flush(st); err != nil {
		return nil, "", err
	}
	st.Follows = raft
	if err := save(st); err != nil {
		return nil, "", err
	}
	d.unlock(st.Dir)
	dir := d.dirOf(raft)
	if refusal := d.lock(dir); refusal != "" {
		return nil, refusal, nil
	}
	next = loadAt(raft, dir)
	next.Mode = modeChain
	if err := d.flush(next); err != nil {
		return nil, "", err
	}
	if err := save(next); err != nil {
		return nil, "", err
	}
	next.History = append(next.History, st.History...)
	return next, "", nil
}

// describeStep prints what a dry run would start.
func (d *dispatcher) describeStep(action dispatch.Action) error {
	def, err := dispatch.LookupStep(action.Step)
	if action.Kind != dispatch.ActionKindStep || err != nil || def.Kind != dispatch.StepKindModel {
		return nil
	}
	p, err := d.resolve(action.Step, action.Target, "", "")
	if err != nil {
		d.say("error: %v", err)
		return nil
	}
	for _, line := range p.describe() {
		d.say("%s", line)
	}
	if p.note != "" {
		d.say("note: %s", p.note)
	}
	return nil
}

// stagedGate says whether id stands prepared in a stage that waits for a person (f0618): an issue's prep stage whose
// document is design: ready and prepared while origin's is not, or a raft stage whose raft takes the issue and is
// prepared, when auto_merge leaves that kind to a human. It returns the kind and the staged item, "" when none waits.
func (d *dispatcher) stagedGate(f dispatch.Facts, docPath string) (string, string) {
	if f.Kind != "issue" || f.Design == "ready" && f.Status == "prepared" {
		return "", ""
	}
	if meta, dir, found, err := plumbing.FindStage(d.main, f.ID); err == nil && found && meta.Kind == plumbing.KindPrep {
		front := readFront(filepath.Join(dir, filepath.FromSlash(docPath)))
		if front["design"] == "ready" && strings.HasPrefix(front["status"], "prepared-") && !slices.Contains(f.AutoMerge, dispatch.GatePrep) {
			return dispatch.GatePrep, f.ID
		}
	}
	if slices.Contains(f.AutoMerge, dispatch.GateRaft) {
		return "", ""
	}
	stages, _ := filepath.Glob(filepath.Join(d.main, filepath.FromSlash(plumbing.StageDirRel), "R*", plumbing.StageMetaFile))
	for _, file := range stages {
		meta, err := plumbing.LoadStage(filepath.Dir(file))
		if err != nil || meta.Kind != plumbing.KindRaft {
			continue
		}
		front := readFront(filepath.Join(filepath.Dir(file), filepath.FromSlash(meta.ItemDir), meta.ID+".md"))
		if strings.HasPrefix(front["status"], "prepared-") && slices.Contains(frontmatter.IDList(front["issues"]), f.ID) {
			return dispatch.GateRaft, meta.ID
		}
	}
	return "", ""
}

// readFront is a document's front matter as it stands, empty when it cannot be read.
func readFront(file string) map[string]string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return map[string]string{}
	}
	return cli.LenientFront(string(raw))
}
