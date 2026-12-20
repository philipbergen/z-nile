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
	"znile/internal/stageproof"
	"znile/internal/store"
)

var landReviewVerdictRe = regexp.MustCompile(`\n[Vv]erdict:\s*([A-Za-z]+)`)

func landReviewOK(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item) bool {
	lightVerdict := deliveryutil.LightGitOf(ctx, env.RepoRoot, env.Environ, tracker, raft)
	if lightVerdict.LevelProblem != "" || len(lightVerdict.Raised) > 0 {
		return false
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
		problem := query.Unanswered(query.JudgedReview{
			Review:     string(reviewRaw),
			Refute:     refuteText,
			Doc:        raftDoc,
			ReviewName: reviewName,
			RefuteName: refuteName,
			IsBacklog: func(id string) bool {
				item, ierr := tracker.Find(id)
				return ierr == nil && item != nil && item.Kind == store.KindIssue && item.State == store.StateBacklog
			},
		})
		if problem != "" {
			return false
		}
	}
	return deliveryutil.ReviewVerdict(env.RepoRoot, raft) != ""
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

	layers := guardutil.LayersOf(ctx, wtDir, e.Environ, raftID)
	if len(layers) > 0 {
		topLayer := layers[len(layers)-1]
		land, okLand := guardutil.LayerTip(ctx, wtDir, e.Environ, topLayer)
		here, _, hCode, hErr := cli.GitRun(ctx, wtDir, e.Environ, "rev-parse", "HEAD")
		f.OnTopLayer = okLand && land != "" && hErr == nil && hCode == 0 && strings.TrimSpace(here) == land
	}

	issues, oerr := deliveryutil.OrderedMembers(wtDir, tracker, *raft)
	readyRec := guardutil.ReadyRecordOf(ctx, wtDir, e.Environ, raftID)
	if oerr == nil && len(issues) > 0 {
		allApproved := true
		hasOpenRework := false
		if unnamedGuess, gerr := deliveryutil.GuessedGap(wtDir, tracker, *raft); gerr != nil || unnamedGuess != "" {
			allApproved = false
		}
		for _, m := range issues {
			if memberGuess, gerr := deliveryutil.GuessedGap(wtDir, tracker, m); gerr != nil || memberGuess != "" {
				allApproved = false
			}
			appPath := filepath.Join(wtDir, filepath.FromSlash(m.Dir), query.ApprovalFile)
			appText := ""
			if raw, rerr := os.ReadFile(appPath); rerr == nil {
				appText = string(raw)
			}
			rw, rwErr := deliveryutil.ReworkStateFor(ctx, e, tracker, m, stateutil.LastApprovalWhen(appText))
			if rwErr != nil || rw.Open {
				hasOpenRework = true
			}
			if readyRec.Lands {
				gap, gerr := deliveryutil.ApprovalGap(wtDir, tracker.Registry, m)
				if gerr != nil || gap != "" || (rwErr == nil && rw.HasSince) {
					allApproved = false
				}
			} else {
				_, _, catCode, catErr := cli.GitRun(ctx, wtDir, e.Environ, "cat-file", "-e", "refs/remotes/origin/main:"+m.Dir+"/"+query.ApprovalFile)
				onMain := catErr == nil && catCode == 0
				if deliveryutil.ApprovalRefusal(wtDir, tracker.Registry, m, onMain) != "" || deliveryutil.GuessesWithoutApproval(wtDir, tracker, m) != "" || (rwErr == nil && rw.HasSince) {
					allApproved = false
				}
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

	if len(layers) > 0 && oerr == nil && len(layers) == len(issues) && !f.OnUnlanded {
		if tip0, ok0 := guardutil.LayerTip(ctx, wtDir, e.Environ, layers[0]); ok0 && tip0 != "" {
			if onto, _, lerr := guardutil.LayerOneBase(ctx, wtDir, e.Environ, tracker, raftID, tip0, ""); lerr == nil {
				allFin := true
				for i, layer := range layers {
					if layer.Position != i+1 || layer.Issue != issues[i].ID {
						allFin = false
						break
					}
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
	fmt.Fprintf(e.Stdout, "All approvals hold for %s; running ./zn done %s\n", raftID, raftID)
	doneEnv := e
	doneEnv.RepoRoot = wtDir
	doneEnv.RelCwd = ""
	doneEnv.Environ = stateutil.WithEnvOverride(doneEnv.Environ, "ZN_TOP", wtDir)
	doneEnv.Environ = stateutil.WithEnvOverride(doneEnv.Environ, "ZN_CWD", "")
	code := runDone(ctx, doneEnv, []string{raftID})
	return code == 0, code
}
