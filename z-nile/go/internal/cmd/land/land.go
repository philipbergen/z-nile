package land

import (
	"context"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/tributarydesc"
	"znile/internal/gitx"
	"znile/internal/ideawork"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/trackerstate"
	td "znile/internal/tributarydesc"
	"znile/internal/workprofile"
)

const (
	branchPrefix   = "capture-"
	staticGate     = "z-nile/check.sh --static"
	defaultSubject = "tracker: capture"
)

var (
	landedDocRe  = regexp.MustCompile(`/issues/([fdc]\d{4})/[fdc]\d{4}\.md$`)
	approvedInRe = regexp.MustCompile(`/(?:issues/(?:active/|done/)?|tests/acceptance/)([fdc]\d{4})/`)
)

// PlannedSpend is the spend written into the tree that is about to land.
type PlannedSpend struct {
	Paths       []string     // the files written, which the landed commit holds
	Restore     func() error // puts them back as they were
	WriteBuffer func() error // takes the landed rows out of the checkout's buffer
}

// SpendPlanner records what the capture cost in the commit that lands it.
type SpendPlanner interface {
	PrepareCapture(ctx context.Context, env guardutil.Env, root string, homes map[string]string, landIDs []string) (*PlannedSpend, error)
	MarkCapture(ctx context.Context, env guardutil.Env, landIDs []string)
}

// Options are what a caller replaces of the world around the command; nil is the real one.
type Options struct {
	Spend              SpendPlanner
	BrokerPush         func(ctx context.Context, dir, token, sha string) (pushed bool, words string)
	WatchKick          func(ctx context.Context, env guardutil.Env) error
	GateRunner         func(ctx context.Context, env guardutil.Env, gate string) (ok bool, exitCode int)
	RefreshTributaries func(ctx context.Context, env guardutil.Env, targets []td.Target)
}

type spendPlanner struct{}

// PrepareCapture plans the gate's rows of the checkout's buffer and each ticket's capture row for refs/zn/state/spend (zero spend.d files on main).
func (spendPlanner) PrepareCapture(ctx context.Context, env guardutil.Env, root string, homes map[string]string, landIDs []string) (*PlannedSpend, error) {
	extra := make(map[string][]spendutil.Row)
	for _, id := range landIDs {
		row, err := model.CaptureRow(ctx, env, id)
		if err != nil {
			return nil, err
		}
		if row != nil {
			extra[id] = []spendutil.Row{*row}
		}
	}
	planned, err := spendutil.PlanFold(ctx, root, env.Environ, homes, extra, false)
	if err != nil {
		return nil, err
	}
	return &PlannedSpend{
		Paths:   nil,
		Restore: func() error { return nil },
		WriteBuffer: func() error {
			if len(planned.AllRows) > 0 {
				if _, werr := spendutil.WriteBusSpend(ctx, root, env.Environ, planned.AllRows, "tracker: publish capture spend"); werr != nil {
					return werr
				}
				stateutil.DefaultEmitter().Poke(ctx, env, "bus:spend", "")
			}
			return spendutil.WritePlannedBuffer(root, planned)
		},
	}, nil
}

// MarkCapture starts a new span for each landed ticket.
func (spendPlanner) MarkCapture(ctx context.Context, env guardutil.Env, landIDs []string) {
	for _, id := range landIDs {
		model.AutospendMark(ctx, env, id)
	}
}

// Run executes `zn publish [-m <message>]` in env and returns the exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	return RunWithOptions(ctx, env, args, Options{})
}

// RunAlias runs the deprecated `zn land` compatibility alias, warning on stderr and delegating to publish.
func RunAlias(ctx context.Context, env guardutil.Env, args []string) int {
	env = env.Normalized()
	fmt.Fprintln(env.Stderr, "note: 'zn land' is now 'zn publish' (alias kept for compatibility)")
	return Run(ctx, env, args)
}

// RunWithOptions is Run with parts of its world replaced.
func RunWithOptions(ctx context.Context, env guardutil.Env, args []string, opts Options) int {
	env = env.Normalized()
	if env.Environ == nil {
		env.Environ = os.Environ()
	}
	if opts.Spend == nil {
		opts.Spend = spendPlanner{}
	}
	if opts.GateRunner == nil {
		opts.GateRunner = func(ctx context.Context, env guardutil.Env, gate string) (bool, int) {
			return deliveryutil.StreamCommand(ctx, env.RepoRoot, env.Environ, env.Stdout, env.Stderr, "bash", "-c", gate)
		}
	}
	if opts.WatchKick == nil {
		opts.WatchKick = func(ctx context.Context, env guardutil.Env) error {
			Kick(ctx, env, KickOptions{}) // it says itself why no net started: the landing stands
			return nil
		}
	}
	if opts.RefreshTributaries == nil {
		opts.RefreshTributaries = tributarydesc.TriggerAsync
	}
	_, flags := cli.ParseFlags(args, nil)
	l := &lander{ctx: ctx, env: env, opts: opts}
	if len(flags["-m"]) > 0 {
		l.message = flags["-m"][0]
	}
	var err error
	var kinds []plumbing.Kind
	var id string
	for _, flag := range []string{"--capture", "--prep", "--raft"} {
		if ids := flags[flag]; len(ids) > 0 {
			kinds, id = append(kinds, stagedFlags[flag]), ids[len(ids)-1]
		}
	}
	switch len(kinds) {
	case 0:
		err = l.run()
	case 1:
		err = l.runStaged(kinds[0], id)
	default:
		err = stateutil.CLIFail("publish takes one of --capture, --prep and --raft")
	}
	if err != nil {
		return stateutil.WriteErr(env.Stderr, "publish", err)
	}
	return 0
}

// lander is one landing.
type lander struct {
	ctx     context.Context
	env     guardutil.Env
	opts    Options
	message string // what -m gave, "" for the branch's own commits
	root    string
	homes   map[string]string // the folder of each ticket that lands
	ids     []string          // those tickets, in order
	planned *PlannedSpend
}

func (l *lander) git(args ...string) (string, error) { return stateutil.MustGit(l.ctx, l.env, args...) }

func (l *lander) warn(format string, args ...any) { fmt.Fprintf(l.env.Stderr, format+"\n", args...) }

func (l *lander) run() error {
	branch, _, _ := stateutil.TryGit(l.ctx, l.env, "branch", "--show-current")
	if !strings.HasPrefix(branch, branchPrefix) {
		return stateutil.CLIFail("publish is for capture worktrees (capture-<slug>)")
	}
	status, err := l.git("status", "--porcelain")
	if err != nil {
		return err
	}
	if status != "" {
		return stateutil.CLIFail("the tree is not clean: commit everything first")
	}
	if !stateutil.Publishing(l.ctx, l.env.RepoRoot, l.env.Environ, l.env.Stderr) {
		return stateutil.CLIFail("publish needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	}
	if l.root, err = l.git("rev-parse", "--show-toplevel"); err != nil {
		return err
	}
	if _, err := l.git("fetch", "--quiet", "origin", "main"); err != nil {
		return err
	}
	// the merge, the scope and the first push all name this commit, so that a push during the gate cannot become the parent of a tree it
	// is not in
	base, err := l.mainCommit()
	if err != nil {
		return err
	}
	own, err := l.ownCommitPaths(base)
	if err != nil {
		return err
	}
	already, err := l.take(base, own)
	if err != nil {
		return err
	}
	if already {
		return l.alreadyLanded(base, branch)
	}
	overridden, err := l.gate()
	if err != nil {
		return err
	}
	capturePaths, err := l.diffPaths(base, "HEAD")
	if err != nil {
		return err
	}
	if err := l.findHomes(base); err != nil {
		return err
	}
	if l.message == "" {
		if l.message, err = l.branchMessage(base); err != nil {
			return err
		}
	}
	return l.push(base, base, own, capturePaths, branch, overridden)
}

func (l *lander) mainCommit() (string, error) {
	return l.git("rev-parse", "--verify", "origin/main^{commit}")
}

func (l *lander) ownCommitPaths(base string) (int, error) {
	out, err := l.git("log", "--no-merges", "--format=", "--name-only", base+"..HEAD")
	if err != nil {
		return 0, err
	}
	seen := make(map[string]bool)
	for _, line := range strings.Split(out, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			seen[p] = true
		}
	}
	return len(seen), nil
}

func (l *lander) diffPaths(from, to string) ([]string, error) {
	out, err := l.git("diff", "--name-only", from, to)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func (l *lander) isAncestor(ancestor, descendant string) bool {
	_, _, ok := stateutil.TryGit(l.ctx, l.env, "merge-base", "--is-ancestor", ancestor, descendant)
	return ok
}

func (l *lander) checkTrackerOnly(from, to string) string {
	gitFn := func(args ...string) (string, bool) {
		out, _, ok := stateutil.TryGit(l.ctx, l.env, args...)
		return out, ok
	}
	rootsAt := func(ref string) ([]string, bool) {
		reg, err := projects.AtEnv(l.ctx, l.env.RepoRoot, l.env.Environ, ref)
		if err != nil {
			return nil, false
		}
		return reg.Roots(), true
	}
	return trackerstate.CheckEach(gitFn, from, to, rootsAt, trackerstate.Options{Sequestered: true}, nil)
}

func (l *lander) alreadyLanded(base, branch string) error {
	if _, err := l.git("reset", "--hard", "--quiet", base); err != nil {
		return stateutil.CLIFailf("already landed on main at %s, but this worktree could not be reset to it: %s", base, err)
	}
	mainRoot, err := cli.MainRoot(l.ctx, l.env.RepoRoot, l.env.Environ)
	if err != nil {
		return stateutil.CLIFailf("already landed on main at %s, but the main checkout could not be found: %s", base, err)
	}
	root := path.Clean(l.root)
	_, err = fmt.Fprintf(l.env.Stdout, "already landed on main: origin/main %s holds every change of this branch; remove this worktree: git -C %s worktree remove %s && git -C %s branch -D %s\n",
		base, mainRoot, root, mainRoot, branch)
	return err
}

// take merges base, the commit of main this land builds on, and checks that the branch may land on it.
func (l *lander) take(base string, own int) (bool, error) {
	if ok, why, aborted := stateutil.MergeRef(l.ctx, l.env.RepoRoot, l.env.Environ, base); !ok {
		how := "nothing was aborted"
		if aborted {
			how = "merge aborted"
		}
		return false, stateutil.CLIFailf("merging origin/main failed (%s): %s\nthen run publish again", how, why)
	}
	if err := stateutil.RefuseStale(l.ctx, l.env.RepoRoot, l.env.Environ, true); err != nil {
		return false, err
	}
	diff, err := l.git("diff", "--name-status", "--no-renames", base, "HEAD")
	if err != nil {
		return false, err
	}
	left := 0
	for _, line := range strings.Split(diff, "\n") {
		if strings.TrimSpace(line) != "" {
			left++
		}
	}
	if ClassifyStart(own, left) == StartAlready {
		return true, nil
	}
	reg, err := projects.AtEnv(l.ctx, l.env.RepoRoot, l.env.Environ, base)
	if err != nil {
		return false, stateutil.CLIFailf("cannot read the project roots at %s: %s", base, err)
	}
	reworks := &reworkReader{lander: l, reg: reg, known: make(map[string]*stateutil.ReworkState)}
	if err := l.approvedDrift(base, reworks); err != nil {
		return false, err
	}
	show := func(rev, path string) (string, bool) {
		text, _, code, err := cli.GitRun(l.ctx, l.env.RepoRoot, l.env.Environ, "show", rev+":"+path)
		return text, err == nil && code == 0
	}
	isQueuedIdea := func(id, root, base string) bool {
		doc, ok := show(base, root+"/issues/"+id+"/"+id+".md")
		if !ok {
			return false
		}
		fm := cli.LenientFront(doc)
		return fm["idea"] == "queued" && fm["design"] == "draft"
	}
	hasFreshHeadIdeaReview := func(id, root, base string) bool {
		baseDoc, okBase := show(base, root+"/issues/"+id+"/"+id+".md")
		if !okBase {
			return false
		}
		review, okRev := show("HEAD", root+"/issues/"+id+"/idea-review-001.md")
		if !okRev || strings.TrimSpace(review) == "" {
			return false
		}
		basis := ideawork.ReviewBasis(review)
		return basis != "" && basis == ideawork.BasisDigest(baseDoc)
	}
	refused := CaptureScope(diff, base, ScopeReader{
		RegistryAt: func(string) (projects.Registry, error) { return reg, nil },
		ModeAtHead: func(path string) (string, bool) {
			listed, _, ok := stateutil.TryGit(l.ctx, l.env, "ls-tree", "HEAD", "--", path)
			mode, _, _ := strings.Cut(listed, " ")
			return mode, ok
		},
		Show: show,
		ListAtBase: func(base, path string) (string, int, bool) {
			listed, _, code, err := cli.GitRun(l.ctx, l.env.RepoRoot, l.env.Environ, "ls-tree", base, "--", path)
			return listed, code, err == nil && code == 0
		},
		HasOpenIdeaRework:      reworks.idea,
		IsQueuedIdea:           isQueuedIdea,
		HasFreshHeadIdeaReview: hasFreshHeadIdeaReview,
		IdeaRounds: func(base string) int {
			return ideaRoundsAt(l, base, ".")
		},
	})
	if reworks.err == nil && refused == "" {
		subject := l.message
		if subject == "" {
			if subject, err = l.branchSubject(base); err != nil {
				return false, err
			}
		}
		subject, _, _ = strings.Cut(subject, "\n")
		refused = IdeaReworkSubjectRefusal(diff, base, subject, reg.Roots(), reworks.idea)
		if refused == "" {
			refused = QueuedIdeaSubjectRefusal(diff, base, subject, reg.Roots(), isQueuedIdea)
		}
		if refused == "" {
			refused = SteelmanRefusal(diff, subject, reg.Roots(), show, base)
		}
	}
	if reworks.err != nil {
		return false, reworks.err
	}
	if refused != "" {
		return false, stateutil.CLIFail(refused)
	}
	return false, nil
}

// reworkReader remembers the rework state of each backlog issue at the base. err is the first state it could not read, which refuses the
// land whatever was decided without it.
type reworkReader struct {
	*lander
	reg   projects.Registry
	known map[string]*stateutil.ReworkState
	err   error
}

func (r *reworkReader) at(id, root, base string) *stateutil.ReworkState {
	key := root + ":" + id
	if st, ok := r.known[key]; ok {
		return st
	}
	st, err := deliveryutil.BacklogReworkAt(r.ctx, r.env, r.reg, id, base, root)
	if err != nil && r.err == nil {
		r.err = err
	}
	r.known[key] = st
	return st
}

// idea reports whether an idea rework of the issue is open.
func (r *reworkReader) idea(id, root, base string) bool {
	st := r.at(id, root, base)
	return st != nil && st.Open && st.NeedsIdea
}

// approvedDrift refuses a land that changes what was approved of an issue. One that was never approved is let be, and so is one whose
// rework is open, which is there to change the design.
func (l *lander) approvedDrift(base string, reworks *reworkReader) error {
	names, err := l.git("diff", "--name-only", base, "HEAD")
	if err != nil {
		return err
	}
	var ids []string
	for _, p := range strings.Split(names, "\n") {
		if m := approvedInRe.FindStringSubmatch(p); m != nil && !slices.Contains(ids, m[1]) {
			ids = append(ids, m[1])
		}
	}
	slices.Sort(ids)
	tracker, err := store.OpenTracker(l.env.RepoRoot)
	if err != nil {
		return err
	}
	for _, id := range ids {
		item, err := tracker.Find(id)
		if err != nil {
			if strings.Contains(err.Error(), "has no ") {
				continue // its document was deleted, which CaptureScope refuses by its path
			}
			return stateutil.CLIFail(err.Error())
		}
		if item == nil {
			continue
		}
		if st := reworks.at(id, item.Root, base); st != nil && st.Open {
			continue
		}
		if problem := deliveryutil.ApprovalRefusal(l.env.RepoRoot, tracker.Registry, *item, false); problem != "" {
			return stateutil.CLIFail(problem)
		}
	}
	return nil
}

// gate runs the static stages, active work profile's gate.land, or what PICKMAN_LAND_GATE names when ZN_WORK_PROFILE is unset.
func (l *lander) gate() (overridden bool, err error) {
	gate, note := staticGate, ""
	inFenceSpec := cli.EnvLookup(l.env.Environ, "PICKMAN_FENCE_SPECS") == "1" && cli.EnvLookup(l.env.Environ, "PICKMAN_DONE_GATE") != "1"
	if prof, perr := workprofile.FromEnv(l.ctx, l.env.RepoRoot, l.env.Environ); perr != nil {
		return overridden, stateutil.CLIFail(perr.Error())
	} else if !inFenceSpec && prof != nil {
		gate = "z-nile/check.sh --" + prof.Gate.Land
	} else if own := cli.EnvLookup(l.env.Environ, "PICKMAN_LAND_GATE"); strings.TrimSpace(own) != "" {
		gate, note, overridden = own, " (gate overridden: PICKMAN_LAND_GATE)", true
	}
	if _, err := fmt.Fprintf(l.env.Stdout, "gate: %s%s\n", gate, note); err != nil {
		return overridden, err
	}
	if ok, _ := l.opts.GateRunner(l.ctx, l.env, gate); ok {
		return overridden, nil
	}
	return overridden, stateutil.CLIFail("the gate failed: nothing was pushed")
}

// findHomes finds the folders of the tickets whose documents land: their spend lands with them.
func (l *lander) findHomes(base string) error {
	names, err := l.git("diff", "--name-only", base, "HEAD")
	if err != nil {
		return err
	}
	tracker, err := store.OpenTracker(l.env.RepoRoot)
	if err != nil {
		return err
	}
	l.homes = make(map[string]string)
	for _, p := range strings.Split(names, "\n") {
		m := landedDocRe.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		item, err := tracker.Find(m[1])
		if err != nil {
			return err
		}
		if item != nil {
			l.homes[m[1]] = item.Dir
		}
	}
	l.ids = guardutil.SortedKeys(l.homes)
	return nil
}

func (l *lander) branchLog(base, format string) (string, error) {
	return l.git("log", "--reverse", "--no-merges", "--format="+format, base+"..HEAD")
}

// branchSubject is the subject of the branch's first commit.
func (l *lander) branchSubject(base string) (string, error) {
	subjects, err := l.branchLog(base, "%s")
	first, _, _ := strings.Cut(subjects, "\n")
	if first == "" {
		first = defaultSubject
	}
	return first, err
}

func (l *lander) branchMessage(base string) (string, error) {
	subject, err := l.branchSubject(base)
	if err != nil {
		return "", err
	}
	bodies, err := l.branchLog(base, "%b")
	if err != nil || bodies == "" {
		return subject, err
	}
	return subject + "\n\n" + bodies, nil
}

// planSpend writes the spend into the tree. A land goes on without it.
func (l *lander) planSpend() {
	planned, err := l.opts.Spend.PrepareCapture(l.ctx, l.env, l.root, l.homes, l.ids)
	if err != nil {
		l.warn("spend: not recorded (%s)", err)
		planned = nil
	}
	l.planned = planned
}

// restoreSpend takes the spend out of the tree and the index again.
func (l *lander) restoreSpend() {
	if l.planned == nil {
		return
	}
	if err := l.planned.Restore(); err != nil {
		l.warn("spend: the files written for this publish were not put back (%s)", err)
	}
	if _, err := l.git("reset", "--quiet"); err != nil {
		l.warn("%s", err)
	}
	l.planned = nil
}

// tree is the tree to land: the branch's, with the spend in it.
func (l *lander) tree() (string, error) {
	if l.planned == nil || len(l.planned.Paths) == 0 {
		return l.git("rev-parse", "HEAD^{tree}")
	}
	if _, err := l.git(append([]string{"add", "--"}, l.planned.Paths...)...); err != nil {
		return "", err
	}
	return l.git("write-tree")
}

// push puts one commit on top of main, never by force. When main moved meanwhile it checks whether the commit already
// landed, stops on broker timeout, merges main, and reruns the gate only when main moved by more than disjoint tracker
// state. Whatever ends it, the spend it wrote is taken back unless it landed.
func (l *lander) push(parent, gated string, own int, capturePaths []string, branch string, overridden bool) (err error) {
	defer func() {
		if err != nil {
			l.restoreSpend()
		}
	}()
	for attempt := 1; attempt <= PushTries; attempt++ {
		l.planSpend()
		tree, err := l.tree()
		if err != nil {
			return err
		}
		sha, err := l.git("commit-tree", tree, "-p", parent, "-m", l.message)
		if err != nil {
			return err
		}
		pushed, words := l.pushOne(sha)
		var (
			answered   = true
			moved      bool
			contains   bool
			now        = parent
			trackerWhy string
			touched    []string
		)
		if !pushed {
			answered = !strings.HasPrefix(words, publish.BrokerNoAnswer)
			// a fetch that fails leaves main where it was, and then the push's own words are the reason
			_, _, _ = stateutil.TryGit(l.ctx, l.env, "fetch", "--quiet", "origin", "main")
			now, err = l.mainCommit()
			if err != nil {
				return err
			}
			moved = now != parent
			contains = moved && l.isAncestor(sha, now)
			if answered && moved && !contains && attempt < PushTries {
				trackerWhy = l.checkTrackerOnly(gated, now)
				changedPaths, derr := l.diffPaths(gated, now)
				if derr != nil && trackerWhy == "" {
					trackerWhy = fmt.Sprintf("could not diff %s..%s: %s", gated, now, derr)
				}
				ownPaths := slices.Clone(capturePaths)
				if l.planned != nil {
					ownPaths = append(ownPaths, l.planned.Paths...)
				}
				touched = Touched(ownPaths, changedPaths)
			}
		}
		step, why := Next(Facts{
			Attempt:    attempt,
			Max:        PushTries,
			Pushed:     pushed,
			Answered:   answered,
			Moved:      moved,
			Contains:   contains,
			TrackerWhy: trackerWhy,
			Touched:    touched,
		})
		switch step {
		case StepLanded:
			return l.landed(sha, branch, overridden, !pushed)
		case StepNoAnswer:
			l.restoreSpend()
			return stateutil.CLIFailf("%s: run publish again (its start check finds a push that landed late)", words)
		case StepUnmoved:
			l.restoreSpend()
			return stateutil.CLIFailf("the push failed (origin/main did not move): %s", words)
		case StepGiveUp:
			l.restoreSpend()
			return stateutil.CLIFailf("lost the race to main %d times: run publish again (last push: %s)", PushTries, words)
		case StepAgain, StepRegate:
			l.restoreSpend() // before the merge, which needs a clean tree
			already, err := l.take(now, own)
			if err != nil {
				return err
			}
			if already {
				return l.alreadyLanded(now, branch)
			}
			if step == StepRegate {
				if _, err := fmt.Fprintf(l.env.Stdout, "%s: running the gate again\n", why); err != nil {
					return err
				}
				overridden, err = l.gate()
				if err != nil {
					return err
				}
				gated = now
				if capturePaths, err = l.diffPaths(now, "HEAD"); err != nil {
					return err
				}
			}
			parent = now
		}
	}
	return stateutil.CLIFailf("lost the race to main %d times: run publish again", PushTries)
}

// pushOne pushes sha to main, or asks the dispatcher to: the credential of a dispatched step cannot push there.
func (l *lander) pushOne(sha string) (bool, string) {
	dir, token := cli.EnvLookup(l.env.Environ, "ZN_PUBLISH_BROKER"), cli.EnvLookup(l.env.Environ, "ZN_PUBLISH_TOKEN")
	if l.opts.BrokerPush != nil {
		return l.opts.BrokerPush(l.ctx, dir, token, sha)
	}
	if dir != "" {
		ok, words, err := publish.BrokerPush(l.ctx, dir, token, sha, "", 0)
		if err != nil {
			return false, err.Error()
		}
		return ok, words
	}
	out, words, ok := stateutil.TryGit(l.ctx, l.env, "push", "origin", sha+":refs/heads/main")
	return ok, stateutil.RemoteWords(l.ctx, l.env.RepoRoot, l.env.Environ, words+out)
}

// landed finishes a land that is on main: the worktree stands on the landed commit, and the watch net starts.
func (l *lander) landed(sha, branch string, overridden, silentPush bool) error {
	if l.planned != nil {
		if err := l.planned.WriteBuffer(); err != nil {
			l.warn("spend: the published rows are still in the buffer (%s)", err)
		}
	}
	l.opts.Spend.MarkCapture(l.ctx, l.env, l.ids)
	if _, err := l.git("reset", "--hard", "--quiet", sha); err != nil {
		return stateutil.CLIFailf("%s is on main, but this worktree could not be put on it: %s", sha, err)
	}
	_, _, _ = stateutil.TryGit(l.ctx, l.env, "fetch", "--quiet", "origin", "main") // the land stands whether origin/main is renewed here or not
	mainRoot, err := cli.MainRoot(l.ctx, l.env.RepoRoot, l.env.Environ)
	if err != nil {
		return stateutil.CLIFailf("merged %s on main, but the main checkout could not be found: %s", sha, err)
	}
	stateutil.DefaultEmitter().Emit(l.ctx, l.env, "merged", map[string]any{"ref": sha})
	suffix := ""
	if overridden {
		suffix = " (gate overridden)"
	}
	headline := fmt.Sprintf("merged %s on main", sha)
	if silentPush {
		headline = fmt.Sprintf("merged %s on main (the push reported a failure; origin/main holds the commit)", sha)
	}
	root := path.Clean(l.root)
	if _, err := fmt.Fprintf(l.env.Stdout, "%s; remove this worktree: git -C %s worktree remove %s && git -C %s branch -D %s%s\n",
		headline, mainRoot, root, mainRoot, branch, suffix); err != nil {
		return err
	}
	if err := l.opts.WatchKick(l.ctx, l.env); err != nil {
		l.warn("watch-net: not started (%s)", err)
	}
	if l.opts.RefreshTributaries != nil {
		l.opts.RefreshTributaries(l.ctx, l.env, tributarydesc.TargetsForHomes(l.root, l.homes))
	}
	return nil
}
