package approve

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	cmddone "znile/internal/cmd/done"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/trace"
	"znile/internal/completion"
	"znile/internal/stageproof"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var landReviewVerdictRe = regexp.MustCompile(`\n[Vv]erdict:\s*([A-Za-z]+)`)

func landReviewOK(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item) bool {
	lightVerdict := deliveryutil.LightGitOf(ctx, env.RepoRoot, env.Environ, tracker, raft)
	if lightVerdict.LevelProblem != "" || len(lightVerdict.Raised) > 0 {
		return false
	}
	// Reject malformed final-review Approval: lines.
	var finals []string
	if ents, err := os.ReadDir(filepath.Join(env.RepoRoot, filepath.FromSlash(raft.Dir))); err == nil {
		for _, e := range ents {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "final-review-") && strings.HasSuffix(e.Name(), ".md") {
				if raw, rerr := os.ReadFile(filepath.Join(env.RepoRoot, filepath.FromSlash(raft.Dir), e.Name())); rerr == nil {
					finals = append(finals, string(raw))
				}
			}
		}
	}
	if len(finals) > 0 {
		members, merr := tracker.Members(raft.ID)
		if merr != nil {
			return false
		}
		if len(members) > 0 {
			preOff, _ := deliveryutil.PreCodeApprovalOff(ctx, env.RepoRoot, env.Environ)
			modes := make(map[string]string, len(members))
			for _, m := range members {
				if raw, rerr := os.ReadFile(filepath.Join(env.RepoRoot, filepath.FromSlash(m.Doc))); rerr == nil {
					mf := cli.LenientFront(string(raw))
					mode, perr := trackerfmt.ResolveApprovalMode(mf["approval"], mf["risk"], mf["type"], preOff)
					if perr != nil {
						return false
					}
					modes[m.ID] = mode
				}
			}
			if _, prob := trackerfmt.ApprovalRaisedBy(finals, modes); prob != "" {
				return false
			}
		}
	}
	reviewPrefix, refutePrefix, latest := deliveryutil.LatestReview(env.RepoRoot, raft)
	if latest == 0 {
		return false
	}
	num := fmt.Sprintf("%03d", latest)
	reviewName := fmt.Sprintf("%s-%s.md", reviewPrefix, num)
	refuteName := fmt.Sprintf("%s-%s.md", refutePrefix, num)
	reviewRaw, err := os.ReadFile(filepath.Join(env.RepoRoot, filepath.FromSlash(raft.Dir), reviewName))
	if err != nil {
		return false
	}
	if m := landReviewVerdictRe.FindStringSubmatch("\n" + string(reviewRaw)); m == nil || !query.VerdictApproves(m[1]) {
		raftDoc := ""
		if raw, rerr := os.ReadFile(filepath.Join(env.RepoRoot, filepath.FromSlash(raft.Doc))); rerr == nil {
			raftDoc = string(raw)
		}
		refuteText := ""
		if raw, rerr := os.ReadFile(filepath.Join(env.RepoRoot, filepath.FromSlash(raft.Dir), refuteName)); rerr == nil {
			refuteText = string(raw)
		}
		checks := guardutil.AnswerChecksFor(ctx, env.RepoRoot, env.Environ, tracker, raft)
		problem := query.Unanswered(query.JudgedReview{
			Review:     string(reviewRaw),
			Refute:     refuteText,
			Doc:        raftDoc,
			ReviewName: reviewName,
			RefuteName: refuteName,
			IsBacklog:  checks.IsBacklog,
			Checks:     checks,
		})
		if problem != "" {
			return false
		}
	}
	if reviewOK := deliveryutil.ReviewVerdict(env.RepoRoot, raft) != ""; !reviewOK {
		return false
	}
	members, merr := tracker.Members(raft.ID)
	if merr != nil {
		return false
	}
	if len(members) > 0 {
		minRound := 1
		if guardutil.Marked(ctx, env.RepoRoot, env.Environ, raft) {
			onMain := guardutil.Rounds(ctx, env.RepoRoot, env.Environ, originMain, raft.Dir, "final-review-")
			minRound = completion.NextRound(onMain, nil)
		}
		if accRes, _, aerr := query.CheckRaftAcceptance(ctx, env.RepoRoot, env.Environ, tracker, raft, members, "", "HEAD", minRound); aerr != nil || len(accRes.Problems) > 0 {
			return false
		}
	}
	return true
}

func isGitAncestor(ctx context.Context, env guardutil.Env, a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	_, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "merge-base", "--is-ancestor", a, b)
	return err == nil && code == 0
}

// CollectLandFact evaluates all auto-land preconditions for raftID inside wtDir using store.Find.
func CollectLandFact(ctx context.Context, env guardutil.Env, wtDir, raftID string, deferDone bool) stageproof.LandFact {
	f := stageproof.LandFact{RaftID: raftID, DeferDone: deferDone}
	if raftID == "" || wtDir == "" {
		return f
	}
	e := env.Normalized()
	e.RepoRoot = wtDir
	e.RelCwd = ""
	tracker, err := store.OpenTracker(wtDir)
	if err != nil {
		return f
	}
	raft, err := tracker.Find(raftID)
	if err != nil || raft == nil || raft.Kind != store.KindRaft || raft.State != store.StateActive {
		return f
	}
	f.Active = true
	if deferDone {
		return f
	}

	stOut, _, stCode, stErr := cli.GitRun(ctx, wtDir, e.Environ, "status", "--porcelain")
	f.CleanTree = stErr == nil && stCode == 0 && stOut == ""

	allIssues, issues, frontBlocked, oerr := deliveryutil.LandingScope(ctx, e, tracker, *raft)
	layers := guardutil.LayersOf(ctx, wtDir, e.Environ, raftID)
	byIssue := guardutil.LayersByIssue(layers)
	bindLayers := make([]guardutil.Layer, 0, len(issues))
	for _, iss := range issues {
		if l, ok := byIssue[iss.ID]; ok {
			bindLayers = append(bindLayers, l)
		}
	}
	if len(layers) > 0 {
		topLayer, _ := deliveryutil.LandingTopLayer(ctx, e, tracker, raftID, issues, frontBlocked, layers)
		land, okLand := guardutil.LayerTip(ctx, wtDir, e.Environ, topLayer)
		here, _, hCode, hErr := cli.GitRun(ctx, wtDir, e.Environ, "rev-parse", "HEAD")
		f.OnTopLayer = okLand && land != "" && hErr == nil && hCode == 0 && strings.TrimSpace(here) == land
	}
	readyRec := guardutil.ReadyRecordOf(ctx, wtDir, e.Environ, raftID)
	if oerr == nil && len(issues) > 0 {
		preCodeOff, _ := deliveryutil.PreCodeApprovalOff(ctx, wtDir, e.Environ)
		floorModes := make(map[string]string, len(issues))
		anyExplicit := false
		modeErr := false
		for _, m := range issues {
			mRaw, _ := os.ReadFile(filepath.Join(wtDir, filepath.FromSlash(m.Doc)))
			bmf := cli.LenientFront(string(mRaw))
			ofm := map[string]string{}
			if origRaw, _, oCode, oErr := cli.GitRun(ctx, wtDir, e.Environ, "show", "origin/main:"+m.Doc); oErr == nil && oCode == 0 {
				ofm = cli.LenientFront(origRaw)
			}
			if bmf["approval"] != "" || ofm["approval"] != "" {
				anyExplicit = true
			}
			om, omErr := trackerfmt.ResolveApprovalMode(ofm["approval"], ofm["risk"], ofm["type"], preCodeOff)
			lm, lmErr := trackerfmt.ResolveApprovalMode(bmf["approval"], bmf["risk"], bmf["type"], preCodeOff)
			if omErr != nil || lmErr != nil {
				modeErr = true
			}
			floorModes[m.ID] = trackerfmt.EffectiveApprovalFloor(om, lm)
		}
		var finals []string
		if ents, rerr := os.ReadDir(filepath.Join(wtDir, filepath.FromSlash(raft.Dir))); rerr == nil {
			for _, ent := range ents {
				if !ent.IsDir() && strings.HasPrefix(ent.Name(), "final-review-") && strings.HasSuffix(ent.Name(), ".md") {
					if raw, ferr := os.ReadFile(filepath.Join(wtDir, filepath.FromSlash(raft.Dir), ent.Name())); ferr == nil {
						finals = append(finals, string(raw))
					}
				}
			}
		}
		approvalRaised, approvalProb := trackerfmt.ApprovalRaisedBy(finals, floorModes)
		modeList := make([]string, 0, len(issues))
		for _, m := range issues {
			mode := floorModes[m.ID]
			if raised, ok := approvalRaised[m.ID]; ok {
				mode = trackerfmt.EffectiveApprovalFloor(mode, raised)
			}
			modeList = append(modeList, mode)
		}
		raftMode := trackerfmt.StrictestApproval(modeList)
		legacy := !anyExplicit && !preCodeOff && !readyRec.Lands && len(approvalRaised) == 0

		allApproved := approvalProb == "" && !modeErr
		hasOpenRework := false
		minRound := 1
		if guardutil.Marked(ctx, wtDir, e.Environ, *raft) {
			onMain := guardutil.Rounds(ctx, wtDir, e.Environ, originMain, raft.Dir, "final-review-")
			minRound = completion.NextRound(onMain, nil)
		}
		if accRes, _, aerr := query.CheckRaftAcceptance(ctx, wtDir, e.Environ, tracker, *raft, issues, "", "HEAD", minRound); aerr != nil || len(accRes.ApprovalProblems) > 0 {
			allApproved = false
		}
		if unnamedGuess, gerr := deliveryutil.GuessedGap(wtDir, tracker, *raft); gerr != nil || unnamedGuess != "" {
			allApproved = false
		}
		for _, m := range issues {
			if memberGuess, gerr := deliveryutil.GuessedGap(wtDir, tracker, m); gerr != nil || memberGuess != "" {
				allApproved = false
			}
			mDir := filepath.Join(wtDir, filepath.FromSlash(m.Dir))
			appText := ""
			hasApp := false
			if raw, rerr := os.ReadFile(filepath.Join(mDir, query.ApprovalFile)); rerr == nil {
				appText = string(raw)
				hasApp = true
			}
			rw, rwErr := deliveryutil.ReworkStateFor(ctx, e, tracker, m, stateutil.LastApprovalWhen(appText))
			if rwErr != nil || rw.Open {
				hasOpenRework = true
			}
			if legacy {
				_, _, catCode, catErr := cli.GitRun(ctx, wtDir, e.Environ, "cat-file", "-e", "refs/remotes/origin/main:"+m.Dir+"/"+query.ApprovalFile)
				onMain := catErr == nil && catCode == 0
				if deliveryutil.ApprovalRefusal(wtDir, tracker.Registry, m, onMain) != "" || deliveryutil.GuessesWithoutApproval(wtDir, tracker, m) != "" || (rwErr == nil && rw.HasSince) {
					allApproved = false
				}
				continue
			}
			provText := ""
			if raw, rerr := os.ReadFile(filepath.Join(mDir, provenanceFile)); rerr == nil {
				provText = string(raw)
			}
			guessCount := 0
			if raw, rerr := os.ReadFile(filepath.Join(mDir, query.GuessesFile)); rerr == nil {
				if gs, gerr := query.ParseGuesses(string(raw)); gerr == nil {
					guessCount = query.CountActiveGuesses(gs)
				}
			}
			appState := "none"
			var changed []string
			hash := ""
			if parts, _, perr := query.CollectContract(wtDir, tracker.Registry, m); perr != nil {
				allApproved = false
				continue
			} else if parts != nil {
				hash = query.HashContract(parts)
				ev := trackerfmt.EvalApproval(appText, hasApp, parts)
				appState = ev.State
				changed = ev.Changed
			} else if hasApp {
				if _, aerr := query.ParseApproval(appText); aerr != nil {
					appState = "bad"
				}
			}
			var rwSince *int
			if rwErr == nil && rw.HasSince {
				s := rw.Since
				rwSince = &s
			}
			v := trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{
				Stage:            "built",
				Mode:             raftMode,
				Approval:         appState,
				Changed:          changed,
				Guesses:          guessCount,
				Lands:            readyRec.Lands,
				ReworkOpen:       rwErr == nil && rw.Open,
				ReworkSince:      rwSince,
				PostCodeApproved: hash != "" && trackerfmt.HasPostCodeApproval(provText, hash),
			})
			if v.State != "clear" {
				allApproved = false
			}
		}
		f.AllApproved = allApproved
		f.HasOpenRework = hasOpenRework
	}
	if _, holds, herr := stateutil.ReadEffectiveHoldsWithOpts(ctx, e, tracker, false, cli.HasOrigin(ctx, e.RepoRoot, e.Environ), false); herr != nil {
		f.StackHeld = true
	} else {
		_, f.StackHeld = holds[raftID]
	}

	f.ReviewOK = landReviewOK(ctx, e, tracker, *raft)

	_, ontoPr, baseErr := guardutil.RaftBase(ctx, wtDir, e.Environ, tracker, raftID)
	f.OnUnlanded = baseErr != nil || ontoPr != "main"

	if !frontBlocked && len(bindLayers) > 0 && oerr == nil && len(bindLayers) == len(issues) && !f.OnUnlanded {
		if onto, _, lerr := guardutil.LayerBelow(ctx, wtDir, e.Environ, tracker, raftID, allIssues, layers, issues[0].ID, ""); lerr == nil && onto != "" {
			allFin := true
			for _, layer := range bindLayers {
				tip, okT := guardutil.LayerTip(ctx, wtDir, e.Environ, layer)
				if !okT || tip == "" || !isGitAncestor(ctx, e, onto, tip) || !guardutil.LayerFinished(ctx, wtDir, e.Environ, tracker, layer, onto) {
					allFin = false
					break
				}
				onto = tip
			}
			f.LayersFinished = allFin
		}
	}

	if f.LayersFinished && f.ReviewOK {
		f.TraceOK = trace.Run(ctx, []string{raftID}, map[string][]string{"--check": {"true"}}, query.Options{
			Dir:    wtDir,
			Env:    e.Environ,
			Stdout: io.Discard,
			Stderr: io.Discard,
		}) == 0
	}
	return f
}

func nonApprovalReadyOf(f stageproof.LandFact) (bool, string) {
	switch {
	case !f.Active:
		return false, "not an active raft"
	case f.HasOpenRework:
		return false, "member has open rework"
	case f.StackHeld:
		return false, "raft is held in inbox pending stack resolution"
	case !f.CleanTree:
		return false, "worktree is not clean"
	case !f.OnTopLayer:
		return false, "worktree is not on the top layer"
	case !f.ReviewOK:
		return false, "final review is not resolved"
	case !f.TraceOK:
		return false, "trace --check does not pass"
	case !f.LayersFinished:
		return false, "not all layers are finished and stacked"
	case f.OnUnlanded:
		return false, "raft is built on an unlanded raft"
	default:
		return true, ""
	}
}

// MaybeAutoLand invokes runDone in-process rooted at wtDir when all auto-land preconditions for raftID hold.
func MaybeAutoLand(ctx context.Context, env guardutil.Env, wtDir, raftID string, runDone func(context.Context, guardutil.Env, []string) int) (bool, int) {
	e := env.Normalized()
	deferDone := cli.EnvLookup(e.Environ, "ZN_APPROVE_NO_DONE") == "1"
	dec := stageproof.Decide(CollectLandFact(ctx, e, wtDir, raftID, deferDone))
	if !dec.Land {
		return false, 0
	}
	if runDone == nil {
		runDone = cmddone.Run
	}
	fmt.Fprintf(e.Stdout, "All approvals hold for %s; running zn done %s\n", raftID, raftID)
	doneEnv := e
	doneEnv.RepoRoot = wtDir
	doneEnv.RelCwd = ""
	doneEnv.Environ = stateutil.WithEnvOverride(doneEnv.Environ, "ZN_TOP", wtDir)
	doneEnv.Environ = stateutil.WithEnvOverride(doneEnv.Environ, "ZN_CWD", "")
	code := runDone(ctx, doneEnv, []string{raftID})
	return code == 0, code
}
