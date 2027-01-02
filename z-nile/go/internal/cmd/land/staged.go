package land

import (
	"fmt"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stagegate"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/tributarydesc"
	"znile/internal/ideawork"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/workprofile"
)

// stagedFlags are the land flags that name a stage to land (f0618).
var stagedFlags = map[string]plumbing.Kind{"--capture": plumbing.KindCapture, "--prep": plumbing.KindPrep, "--raft": plumbing.KindRaft}

// stagedLanding is `zn land --capture|--prep|--raft <id>`: the item's stage packed into one commit, merged onto a
// freshly fetched origin/main with merge-tree, judged by the rules of its kind and pushed (by the run's broker inside a
// dispatched step), with no worktree and no pull request. The stage is dropped once it has landed.
type stagedLanding struct {
	*lander
	kind plumbing.Kind
	id   string
	st   stateutil.Staged
}

func (l *lander) runStaged(kind plumbing.Kind, id string) error {
	if !plumbing.ValidID(id) {
		return stateutil.CLIFailf("usage: publish --%s <id> [-m <message>]", kind)
	}
	stepped := cli.EnvLookup(l.env.Environ, "ZN_DISPATCH") != "" || cli.EnvLookup(l.env.Environ, "ZN_HEADLESS") != ""
	if stepped && cli.EnvLookup(l.env.Environ, "ZN_PUBLISH_BROKER") == "" && l.opts.BrokerPush == nil {
		return stateutil.CLIFail("inside a dispatched step a publish goes through the run's broker (ZN_PUBLISH_BROKER is not set): nothing was pushed")
	}
	if !stateutil.Publishing(l.ctx, l.env.RepoRoot, l.env.Environ, l.env.Stderr) {
		return stateutil.CLIFail("publish needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	}
	st, found, err := stateutil.FindStagedAnywhere(l.ctx, l.env, id)
	if err != nil {
		return err
	}
	if !found {
		return stateutil.CLIFailf("%s has no stage to publish: open one with zn stage %s", id, id)
	}
	if st.Meta.Kind != kind {
		return stateutil.CLIFailf("%s's stage is a %s stage: publish it with zn publish --%s %s", id, st.Meta.Kind, st.Meta.Kind, id)
	}
	s := &stagedLanding{lander: l, kind: kind, id: id, st: st}
	// every git command of the landing runs in the main checkout, which holds the stage's ref
	s.env.RepoRoot = st.Main
	s.root = st.Main
	if s.message == "" {
		s.message = fmt.Sprintf("tracker: %s %s", kind, id)
	}
	return s.land()
}

func (s *stagedLanding) land() error {
	if why := s.diskScope(); why != "" {
		return stateutil.CLIFail(why)
	}
	stageSHA, baseSHA, _, err := plumbing.PackStageCommit(s.ctx, s.st.Main, s.env.Environ, s.st.Dir, s.message, "", "")
	if err != nil {
		return stateutil.CLIFailf("%s's stage: %s (nothing was pushed)", s.id, err)
	}
	ownPaths, err := s.diffPaths(baseSHA, stageSHA)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	own := len(ownPaths)
	if s.kind == plumbing.KindCapture {
		s.homes, s.ids = map[string]string{s.id: s.st.Meta.ItemDir}, []string{s.id}
	}
	gatedSHA := ""
	var stagePaths []string
	for attempt := 1; attempt <= PushTries; attempt++ {
		mainSHA, err := plumbing.FreshMain(s.ctx, s.st.Main, s.env.Environ)
		if err != nil {
			return stateutil.CLIFailf("origin/main could not be read: %s", err)
		}
		merged, _, conflicts, err := plumbing.MergeOntoMain(s.ctx, s.st.Main, s.env.Environ, baseSHA, mainSHA, stageSHA, s.message, "", "")
		if err != nil {
			return stateutil.EngineErr(err)
		}
		if len(conflicts) > 0 {
			return stateutil.CLIFailf("%s's stage conflicts with origin/main on %s: nothing was pushed (edit the stage, or zn stage drop %s and stage it again)", s.id, strings.Join(conflicts, ", "), s.id)
		}
		leftPaths, err := s.diffPaths(mainSHA, merged)
		if err != nil {
			return err
		}
		if ClassifyStart(own, len(leftPaths)) == StartAlready {
			return s.alreadyLandedStaged(mainSHA)
		}
		if why, err := s.judge(mainSHA, merged); err != nil {
			return err
		} else if why != "" {
			return stateutil.CLIFail(why)
		}
		if gatedSHA == "" {
			if _, err := s.gate(); err != nil {
				return err
			}
			gatedSHA = mainSHA
			stagePaths = leftPaths
		}
		if s.kind == plumbing.KindCapture {
			s.planSpend()
		}
		landed, pushed, words := s.pushStaged(mainSHA, merged)
		var (
			answered   = true
			moved      bool
			contains   bool
			trackerWhy string
			touched    []string
		)
		if !pushed {
			answered = !strings.HasPrefix(words, publish.BrokerNoAnswer)
			now, ferr := plumbing.FreshMain(s.ctx, s.st.Main, s.env.Environ)
			moved = ferr == nil && now != mainSHA
			contains = moved && s.isAncestor(merged, now)
			if answered && moved && !contains && attempt < PushTries {
				trackerWhy = s.checkTrackerOnly(gatedSHA, now)
				changedPaths, derr := s.diffPaths(gatedSHA, now)
				if derr != nil && trackerWhy == "" {
					trackerWhy = fmt.Sprintf("could not diff %s..%s: %s", gatedSHA, now, derr)
				}
				touched = Touched(stagePaths, changedPaths)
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
			if !pushed {
				landed = merged
			}
			return s.done(landed)
		case StepNoAnswer:
			s.restoreSpend()
			return stateutil.CLIFailf("%s: run publish again (its start check finds a push that landed late)", words)
		case StepUnmoved:
			s.restoreSpend()
			return stateutil.CLIFailf("the push failed (origin/main did not move): %s", words)
		case StepGiveUp:
			s.restoreSpend()
			return stateutil.CLIFailf("lost the race to main %d times: run publish again (last push: %s)", PushTries, words)
		case StepRegate:
			s.restoreSpend()
			if _, err := fmt.Fprintf(s.env.Stdout, "%s: running the gate again\n", why); err != nil {
				return err
			}
			gatedSHA = ""
		case StepAgain:
			s.restoreSpend()
		}
	}
	return stateutil.CLIFailf("lost the race to main %d times: run publish again", PushTries)
}

// diskScope is why a file on the stage's disk is no landing's of this kind, even one the same as main's (a file written
// there is refused, never silently dropped): a capture holds only its issue's folder, a prep its folder and skill
// lessons. A raft stage's own refusal is PackStageCommit's.
func (s *stagedLanding) diskScope() string {
	if s.kind == plumbing.KindRaft {
		return ""
	}
	files, err := plumbing.ReadStageFiles(s.st.Dir, s.st.Meta)
	if err != nil {
		return fmt.Sprintf("%s's stage: %s (nothing was pushed)", s.id, err)
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	if s.kind == plumbing.KindPrep {
		if err := plumbing.ValidatePrepPaths(s.id, s.st.Meta.ItemDir, paths); err != nil {
			return err.Error() + " (nothing was pushed)"
		}
		return ""
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, s.st.Meta.ItemDir+"/") {
			return fmt.Sprintf("not a capture of %s: %s is outside %s/ (merge that through a pull request)", s.id, p, s.st.Meta.ItemDir)
		}
	}
	return ""
}

// judge is why the merged commit may not land as this kind's, "" when it may.
func (s *stagedLanding) judge(mainSHA, merged string) (string, error) {
	g := stagegate.Gate{Ctx: s.ctx, Dir: s.st.Main, Env: s.env.Environ, Main: mainSHA, Merged: merged, ID: s.id}
	switch s.kind {
	case plumbing.KindPrep:
		return g.Prep()
	case plumbing.KindRaft:
		return g.Raft()
	}
	return s.captureScope(mainSHA, merged)
}

// captureScope is CaptureScope of a staged capture, read on the merged tree: bound to the one issue, then today's
// rules and the capture-completion case, then the open idea rework's subject.
func (s *stagedLanding) captureScope(mainSHA, merged string) (string, error) {
	diff, err := s.git("diff", "--name-status", "--no-renames", mainSHA, merged)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(diff, "\n") {
		if _, p, ok := strings.Cut(line, "\t"); ok && !strings.HasPrefix(p, s.st.Meta.ItemDir+"/") {
			return fmt.Sprintf("not a capture of %s: %s is outside %s/ (merge that through a pull request)", s.id, p, s.st.Meta.ItemDir), nil
		}
	}
	reg, err := projects.AtEnv(s.ctx, s.st.Main, s.env.Environ, mainSHA)
	if err != nil {
		return fmt.Sprintf("cannot read the project roots at %s: %s", mainSHA, err), nil
	}
	reworks := &reworkReader{lander: s.lander, reg: reg, known: make(map[string]*stateutil.ReworkState)}
	head := func(rev string) string {
		if rev == "HEAD" {
			return merged
		}
		return rev
	}
	show := func(rev, path string) (string, bool) {
		text, _, code, err := cli.GitRun(s.ctx, s.st.Main, s.env.Environ, "show", head(rev)+":"+path)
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
	refused := CaptureScope(diff, mainSHA, ScopeReader{
		RegistryAt: func(string) (projects.Registry, error) { return reg, nil },
		ModeAtHead: func(path string) (string, bool) {
			listed, _, ok := stateutil.TryGit(s.ctx, s.env, "ls-tree", merged, "--", path)
			mode, _, _ := strings.Cut(listed, " ")
			return mode, ok
		},
		Show: show,
		ListAtBase: func(base, path string) (string, int, bool) {
			listed, _, code, err := cli.GitRun(s.ctx, s.st.Main, s.env.Environ, "ls-tree", base, "--", path)
			return listed, code, err == nil && code == 0
		},
		HasOpenIdeaRework:      reworks.idea,
		IsQueuedIdea:           isQueuedIdea,
		HasFreshHeadIdeaReview: hasFreshHeadIdeaReview,
		IdeaRounds:             s.ideaRounds,
	})
	if reworks.err == nil && refused == "" {
		subject, _, _ := strings.Cut(s.message, "\n")
		refused = IdeaReworkSubjectRefusal(diff, mainSHA, subject, reg.Roots(), reworks.idea)
		if refused == "" {
			refused = QueuedIdeaSubjectRefusal(diff, mainSHA, subject, reg.Roots(), isQueuedIdea)
		}
	}
	if reworks.err != nil {
		return "", reworks.err
	}
	return refused, nil
}

// ideaRounds is the [rounds] idea limit of base's .models.toml along the issue's folder.
func (s *stagedLanding) ideaRounds(base string) int {
	return ideaRoundsAt(s.lander, base, s.st.Meta.ItemDir)
}

// ideaRoundsAt is the [rounds] idea limit of rev's .models.toml along dir (or active work profile), 0 when it cannot be read.
func ideaRoundsAt(l *lander, rev, dir string) int {
	prof, perr := workprofile.FromEnv(l.ctx, l.env.RepoRoot, l.env.Environ)
	if perr != nil {
		return 0
	}
	if prof != nil {
		return prof.ReviewRounds
	}
	layers, err := guardutil.WalkLayersAt(dir, func(rel string) (string, bool) {
		text, _, code, gerr := cli.GitRun(l.ctx, l.env.RepoRoot, l.env.Environ, "show", rev+":"+rel)
		return text, gerr == nil && code == 0
	}, nil)
	if err != nil {
		return 0
	}
	return guardutil.RoundsOf(layers).Idea
}

// pushStaged puts merged on main: by the run's broker inside a step, which may land a re-merged commit, else by a
// plain push, which fails when main moved.
func (s *stagedLanding) pushStaged(mainSHA, merged string) (landed string, pushed bool, words string) {
	if s.opts.BrokerPush != nil && s.kind == plumbing.KindCapture {
		ok, said := s.opts.BrokerPush(s.ctx, cli.EnvLookup(s.env.Environ, "ZN_PUBLISH_BROKER"), cli.EnvLookup(s.env.Environ, "ZN_PUBLISH_TOKEN"), merged)
		return merged, ok, said
	}
	if dir := cli.EnvLookup(s.env.Environ, "ZN_PUBLISH_BROKER"); dir != "" {
		req := publish.BrokerRequest{Token: cli.EnvLookup(s.env.Environ, "ZN_PUBLISH_TOKEN"), SHA: merged, Base: mainSHA}
		if s.kind != plumbing.KindCapture {
			req.Kind, req.ID = string(s.kind), s.id
		}
		res, err := publish.BrokerPushRequest(s.ctx, dir, req, 0)
		if err != nil {
			return "", false, err.Error()
		}
		if res.SHA == "" {
			res.SHA = merged
		}
		return res.SHA, res.OK, res.Message
	}
	out, said, ok := stateutil.TryGit(s.ctx, s.env, "push", "origin", merged+":refs/heads/main")
	return merged, ok, stateutil.RemoteWords(s.ctx, s.st.Main, s.env.Environ, said+out)
}

// underDispatch reports whether environ belongs to a dispatched step that must not merge into the shared main checkout.
func underDispatch(environ []string) bool {
	return cli.EnvLookup(environ, "ZN_DISPATCH") != "" ||
		cli.EnvLookup(environ, "ZN_DISPATCH_DIR") != "" ||
		cli.EnvLookup(environ, "ZN_PUBLISH_BROKER") != ""
}

// alreadyLandedStaged drops a stage whose own changes origin/main already holds and exits 0 without gating or pushing.
func (s *stagedLanding) alreadyLandedStaged(mainSHA string) error {
	if err := plumbing.DropStage(s.ctx, s.st.Main, s.env.Environ, s.id); err != nil {
		s.warn("%s is already on main, but its stage could not be dropped: %s (zn stage drop %s)", s.id, err, s.id)
	}
	if !underDispatch(s.env.Environ) {
		if words, _ := deliveryutil.PullMain(s.ctx, s.env); words != "" {
			s.warn("the main checkout was not brought up to %s: %s", mainSHA, words)
		}
	}
	_, err := fmt.Fprintf(s.env.Stdout, "already landed on main: origin/main %s holds every change of %s's %s stage\n", mainSHA, s.id, s.kind)
	return err
}

// done finishes a staged landing: the spend, the stage dropped, the main checkout brought up to it, the watch net.
func (s *stagedLanding) done(sha string) error {
	if s.planned != nil {
		if err := s.planned.WriteBuffer(); err != nil {
			s.warn("spend: the published rows are still in the buffer (%s)", err)
		}
	}
	s.opts.Spend.MarkCapture(s.ctx, s.env, s.ids)
	if err := plumbing.DropStage(s.ctx, s.st.Main, s.env.Environ, s.id); err != nil {
		s.warn("%s merged, but its stage could not be dropped: %s (zn stage drop %s)", s.id, err, s.id)
	}
	_, _, _ = stateutil.TryGit(s.ctx, s.env, "fetch", "--quiet", "origin", "main")
	if !underDispatch(s.env.Environ) {
		if words, _ := deliveryutil.PullMain(s.ctx, s.env); words != "" {
			s.warn("the main checkout was not brought up to %s: %s", sha, words)
		}
	}
	stateutil.DefaultEmitter().Emit(s.ctx, s.env, "merged", map[string]any{"ref": sha})
	stateutil.LivePoke(s.ctx, s.env, fmt.Sprintf("tracker: publish %s %s", s.kind, s.id), "")
	if _, err := fmt.Fprintf(s.env.Stdout, "merged %s on main: %s's %s, from its stage (no pull request)\n", sha, s.id, s.kind); err != nil {
		return err
	}
	if err := s.opts.WatchKick(s.ctx, s.env); err != nil {
		s.warn("watch-net: not started (%s)", err)
	}
	if s.opts.RefreshTributaries != nil {
		s.opts.RefreshTributaries(s.ctx, s.env, tributarydesc.TargetsForItem(s.st.Main, s.id, s.st.Meta.ItemDir, s.kind == plumbing.KindRaft))
	}
	return nil
}
