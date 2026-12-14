// Package done implements the native Go `./zn done` command.
package done

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/trace"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/store"
)

type notStartedErr struct{}

// Error implements the error interface.
func (notStartedErr) Error() string { return "not started" }

// reviewVerdictRe is legacy Luau's "\n[Vv]erdict:%s*(%a+)": the space class crosses a newline, as Lua's %s does.
var reviewVerdictRe = regexp.MustCompile(`\n[Vv]erdict:\s*([A-Za-z]+)`)

// Run executes `./zn done <R-id>` and returns its exit code (0, 1, or 75 when the gate queue is busy).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	if err := runDone(ctx, e, args); err != nil {
		if errors.Is(err, notStartedErr{}) {
			return deliveryutil.ExitGateNotStarted(e.Stderr)
		}
		return stateutil.WriteErr(e.Stderr, "done", err)
	}
	return 0
}

func reviewProblem(repoRoot string, tracker *store.Tracker, raft store.Item) string {
	reviewPrefix, refutePrefix, latest := deliveryutil.LatestReview(repoRoot, raft)
	if latest == 0 {
		return "no final-review-NNN.md (no review-NNN.md may stand in for the final review): run the final review first"
	}
	num := fmt.Sprintf("%03d", latest)
	reviewName := fmt.Sprintf("%s-%s.md", reviewPrefix, num)
	refuteName := fmt.Sprintf("%s-%s.md", refutePrefix, num)
	reviewRaw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Dir), reviewName))
	if err != nil {
		return err.Error()
	}
	review := "\n" + string(reviewRaw)
	if m := reviewVerdictRe.FindStringSubmatch(review); m != nil && query.VerdictApproves(m[1]) {
		return ""
	}
	raftDoc := ""
	if raw, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Doc))); rerr == nil {
		raftDoc = string(raw)
	}
	refuteText := ""
	if raw, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Dir), refuteName)); rerr == nil {
		refuteText = string(raw)
	}
	return query.Unanswered(query.JudgedReview{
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
}

func runDone(ctx context.Context, e guardutil.Env, args []string) error {
	if err := deliveryutil.RefuseListMode(e.Environ); err != nil {
		return err
	}
	pos, opts := cli.ParseFlags(args, nil)
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: done <R-id>")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if raft.Kind != store.KindRaft || raft.State != store.StateActive {
		return stateutil.CLIFailf("%s must be an active raft", raft.ID)
	}

	actor, _, err := stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
	if err != nil {
		return err
	}
	initMembers, err := tracker.Members(raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	for _, m := range initMembers {
		if cerr := stateutil.CheckRecord(e.RepoRoot, m.Dir); cerr != nil {
			return cerr
		}
	}

	stOut, stErr, stCode, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	if err != nil || stCode != 0 {
		return deliveryutil.GitFailure([]string{"status", "--porcelain"}, stCode, stOut, stErr, err)
	}
	if stOut != "" {
		return stateutil.CLIFail("commit everything first (./zn commit); done needs a clean tree")
	}
	if whyOld := deliveryutil.OldShapeRefusal(ctx, e, *raft); whyOld != "" {
		return stateutil.CLIFail(whyOld)
	}
	hasOrigin := cli.HasOrigin(ctx, e.RepoRoot, e.Environ)
	if hasOrigin {
		if gout, fErr, fCode, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin"}, fCode, gout, fErr, ferr)
		}
	}

	issues, err := deliveryutil.OrderedMembers(e.RepoRoot, tracker, *raft)
	if err != nil {
		return err
	}
	layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	if len(layers) == 0 {
		return stateutil.CLIFailf("%s has no layers: ./zn start %s", raft.ID, raft.ID)
	}
	topLayer := layers[len(layers)-1]
	for _, m := range issues {
		dropped, gerr := deliveryutil.GuessesKept(ctx, e, m, []string{"origin/main", "origin/" + topLayer.Name})
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if dropped != "" {
			return stateutil.CLIFail(dropped)
		}
	}

	land, okLand := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, topLayer)
	if !okLand || land == "" {
		return stateutil.CLIFailf("%s has no tip", topLayer.Name)
	}
	here, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	hereName, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	if err != nil {
		return err
	}
	if hereName == "" {
		hereName = "detached HEAD"
	}
	if here != land {
		return stateutil.CLIFailf("%s is %s and %s is %s: done checks the commit it lands", hereName, here, topLayer.Name, land)
	}

	lightVerdict := deliveryutil.LightGitOf(ctx, e.RepoRoot, e.Environ, tracker, *raft)
	if lightVerdict.LevelProblem != "" {
		return stateutil.CLIFailf("%s: %s: fix the review's Level line (easy, normal or risky) before anything lands", raft.ID, lightVerdict.LevelProblem)
	}
	if len(lightVerdict.Raised) > 0 {
		named := make([]string, 0, len(lightVerdict.Raised))
		for ticket, level := range lightVerdict.Raised {
			named = append(named, fmt.Sprintf("%s to %s", ticket, level))
		}
		sort.Strings(named)
		return stateutil.CLIFailf("%s: a final review raised %s: nothing lands. Run ./zn stop %s (it empties the raft and gives it back to the backlog, publishes each raised risk: and sets each raised ticket back to design: draft; the other members stay prepared with no raft), then z-design in full for each raised ticket (every section, acceptance specs, experiments and size; a design review only for a risky ticket), then ./zn ready <id> (it readies the ticket alone).", raft.ID, strings.Join(named, ", "), raft.ID)
	}

	if problem := reviewProblem(e.RepoRoot, tracker, *raft); problem != "" {
		return stateutil.CLIFail(problem)
	}

	preOnto, preOntoPr, err := guardutil.RaftBase(ctx, e.RepoRoot, e.Environ, tracker, raft.ID)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if preOntoPr == "main" {
		if clean, detail := deliveryutil.CanMergeCleanly(ctx, e, preOnto, land); !clean {
			return stateutil.CLIFail(deliveryutil.DoneConflict(topLayer.Name, raft.ID, detail))
		}
	}

	okCheck, checkCode, checkErr := deliveryutil.RunCheck(ctx, e, *raft, initMembers)
	if checkErr != nil {
		return checkErr
	}
	if !okCheck {
		if checkCode == deliveryutil.ExitNotStarted {
			return notStartedErr{}
		}
		return stateutil.CLIFailf("%s check.sh failed; not done", raft.ID)
	}

	if unnamedGuess, gerr := deliveryutil.GuessedGap(e.RepoRoot, tracker, *raft); gerr != nil {
		return stateutil.EngineErr(gerr)
	} else if unnamedGuess != "" {
		return stateutil.CLIFail(unnamedGuess)
	}
	for _, m := range issues {
		if memberGuess, gerr := deliveryutil.GuessedGap(e.RepoRoot, tracker, m); gerr != nil {
			return stateutil.EngineErr(gerr)
		} else if memberGuess != "" {
			return stateutil.CLIFail(memberGuess)
		}
	}

	readyRec := guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	if readyRec.Lands {
		waiting := make([]string, 0)
		for _, m := range issues {
			appPath := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir), query.ApprovalFile)
			appText := ""
			if raw, rerr := os.ReadFile(appPath); rerr == nil {
				appText = string(raw)
			}
			rw, rwErr := deliveryutil.ReworkStateFor(ctx, e, tracker, m, stateutil.LastApprovalWhen(appText))
			if rwErr != nil {
				return rwErr
			}
			if rw.Open && rw.OpenEntry != nil {
				return stateutil.CLIFailf("%s: %s has open rework W%d (%s): finish the rework before ./zn done %s", raft.ID, m.ID, rw.OpenEntry.N, rw.OpenEntry.Stage, raft.ID)
			}
			gap, gerr := deliveryutil.ApprovalGap(e.RepoRoot, tracker.Registry, m)
			if gerr != nil {
				return gerr
			}
			if gap != "" {
				waiting = append(waiting, fmt.Sprintf("%s (%s)", m.ID, gap))
			} else if rw.HasSince {
				waiting = append(waiting, fmt.Sprintf("%s (reworked since approval (W%d))", m.ID, rw.Since))
			}
		}
		if len(waiting) > 0 {
			return stateutil.CLIFailf("%s waits for approval: %s. The person runs ./zn approve <id> in a terminal, from anywhere in the checkout; ./zn guesses %s lists what to review.", raft.ID, strings.Join(waiting, ", "), raft.ID)
		}
	} else {
		for _, m := range initMembers {
			_, _, catCode, catErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", "refs/remotes/origin/main:"+m.Dir+"/"+query.ApprovalFile)
			onMain := catErr == nil && catCode == 0
			if drift := deliveryutil.ApprovalRefusal(e.RepoRoot, tracker.Registry, m, onMain); drift != "" {
				return stateutil.CLIFail(drift)
			}
			appPath := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir), query.ApprovalFile)
			appText := ""
			if raw, rerr := os.ReadFile(appPath); rerr == nil {
				appText = string(raw)
			}
			rw, rwErr := deliveryutil.ReworkStateFor(ctx, e, tracker, m, stateutil.LastApprovalWhen(appText))
			if rwErr != nil {
				return rwErr
			}
			if rw.Open && rw.OpenEntry != nil {
				return stateutil.CLIFailf("%s: %s has open rework W%d (%s): finish the rework before ./zn done %s", raft.ID, m.ID, rw.OpenEntry.N, rw.OpenEntry.Stage, raft.ID)
			}
			if rw.HasSince {
				return stateutil.CLIFailf("%s: reworked since approval (W%d). Run ./zn approve %s again.", m.ID, rw.Since, m.ID)
			}
		}
	}

	verdict := deliveryutil.ReviewVerdict(e.RepoRoot, *raft)
	if verdict == "" {
		return stateutil.CLIFailf("%s has no Verdict line: a verdict nobody wrote is not recorded", raft.ID)
	}
	if len(layers) != len(issues) {
		return stateutil.CLIFailf("%s has %d layer(s) for %d issue(s)", raft.ID, len(layers), len(issues))
	}
	onto, ontoPr, err := guardutil.RaftBase(ctx, e.RepoRoot, e.Environ, tracker, raft.ID)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if ontoPr != "main" {
		on := readyRec.On
		return stateutil.CLIFailf("%s is built on %s, which has not landed: ./zn done %s first, then ./zn restack %s", raft.ID, on, on, raft.ID)
	}
	tip0, ok0 := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layers[0])
	if !ok0 || tip0 == "" {
		return stateutil.CLIFailf("%s has no tip", layers[0].Name)
	}
	onto, _, err = guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, tip0, "")
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	forkBase := onto
	for i, layer := range layers {
		if layer.Position != i+1 || layer.Issue != issues[i].ID {
			return stateutil.CLIFailf("%s layer %d is %s, expected %s", raft.ID, i+1, layer.Name, issues[i].ID)
		}
		tip, okT := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layer)
		if !okT || tip == "" {
			return stateutil.CLIFailf("%s has no tip", layer.Name)
		}
		if !isAncestor(ctx, e, onto, tip) {
			return stateutil.CLIFailf("%s is not stacked on the layer below: ./zn restack %s", layer.Name, raft.ID)
		}
		if !guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, layer, onto) {
			return stateutil.CLIFailf("%s is not finished: ./zn finish %s", layer.Issue, layer.Issue)
		}
		onto = tip
	}

	var traceOut, traceErr bytes.Buffer
	if tCode := trace.Run(ctx, []string{raft.ID}, map[string][]string{"--check": {"true"}}, query.Options{
		Dir:    e.RepoRoot,
		Env:    e.Environ,
		Stdout: &traceOut,
		Stderr: &traceErr,
	}); tCode != 0 {
		return stateutil.CLIFailf("%s trace --check failed:\n%s", raft.ID, strings.TrimRight(traceErr.String(), "\n"))
	}

	bindIDs := make([]string, 0, len(issues))
	for _, issue := range issues {
		bindIDs = append(bindIDs, issue.ID)
	}
	landing := *raft
	raftDiff, err := deliveryutil.DiffPaths(ctx, e, forkBase)
	if err != nil {
		return err
	}
	surfaceAt := func(rev string) (string, bool) {
		revReg, okReg := projectsAt(ctx, e, rev)
		if !okReg {
			return "", false
		}
		rName := ""
		if p, okP := revReg.ProjectOf(landing.Root); okP {
			rName = p.Name
		}
		var extra any
		if deliveryutil.TouchesUnowned(raftDiff, revReg) {
			extra = "ALL"
		} else {
			sp, all := deliveryutil.StaticProjects(revReg, raftDiff)
			if all {
				extra = "ALL"
			} else {
				extra = sp
			}
		}
		return deliveryutil.BlastRadius(ctx, e, rev, rName, revReg, extra)
	}

	forkSurface, _ := surfaceAt(forkBase)
	testedSurface := ""
	hasTestedSurface := false
	var lostRows map[string][]model.SpendRow
	envMap := guardutil.EnvMap(e.Environ)

	for attempt := 1; attempt <= deliveryutil.DoneAttempts; attempt++ {
		var attemptRows map[string][]model.SpendRow
		curRaft := landing
		layerBranch, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
		if err != nil {
			return err
		}

		baseRef, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
		if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main"); ok {
			baseRef = "origin/main"
		} else if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "main"); ok {
			baseRef = "main"
		}
		mergedOnto, _ := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, baseRef)

		if gout, sErr, sCode, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--detach", baseRef); serr != nil || sCode != 0 {
			return deliveryutil.GitFailure([]string{"switch", "--detach", baseRef}, sCode, gout, sErr, serr)
		}
		top := topLayer.Name
		mOut, mErr, mCode, merr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--no-ff", "--no-commit", land)
		if merr != nil || mCode != 0 {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
			if layerBranch != "" {
				if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layerBranch); err != nil {
					return err
				}
			}
			return stateutil.CLIFail(deliveryutil.DoneConflict(top, curRaft.ID, strings.TrimSpace(mErr+mOut)))
		}

		bound := false
		// Refresh tracker on the merged tree.
		workTracker, err := store.OpenTracker(e.RepoRoot)
		if err != nil {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
			if layerBranch != "" {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layerBranch)
			}
			return stateutil.EngineErr(err)
		}
		members, err := workTracker.Members(curRaft.ID)
		if err != nil {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
			if layerBranch != "" {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layerBranch)
			}
			return stateutil.EngineErr(err)
		}

		// Promote sequestered acceptance specs.
		promoted := make([]string, 0)
		for _, m := range members {
			accRel := m.Dir + "/acceptance"
			accAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(accRel))
			entries, rerr := os.ReadDir(accAbs)
			if rerr == nil && len(entries) > 0 {
				destRel := deliveryutil.PromotedDir(workTracker.Registry, m)
				destAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(destRel))
				if mkErr := os.MkdirAll(filepath.Dir(destAbs), 0o755); mkErr != nil {
					_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
					if layerBranch != "" {
						_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layerBranch)
					}
					return stateutil.EngineErr(mkErr)
				}
				if gout, mvErr, mvCode, mvExecErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "mv", accRel, destRel); mvExecErr != nil || mvCode != 0 {
					_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
					if layerBranch != "" {
						_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layerBranch)
					}
					return deliveryutil.GitFailure([]string{"mv", accRel, destRel}, mvCode, gout, mvErr, mvExecErr)
				}
				if destEnts, derr := os.ReadDir(destAbs); derr == nil {
					for _, de := range destEnts {
						if strings.HasSuffix(de.Name(), ".spec.luau") {
							promoted = append(promoted, destRel+"/"+de.Name())
						}
					}
				}
			}
		}

		movedDirs := make([]string, 0, len(members)+1)
		for _, m := range members {
			movedDirs = append(movedDirs, store.DirFor(m.Kind, store.StateDone, m.ID, m.Root))
		}
		movedDirs = append(movedDirs, store.DirFor(curRaft.Kind, store.StateDone, curRaft.ID, curRaft.Root))

		// rollback follows legacy done's: undoing a bound commit raises (sh.git reset --hard), merge --abort and the
		// switch back are best effort (sh.run), and an emptied done/ folder that cannot be removed raises.
		rollback := func() error {
			if bound {
				if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "reset", "--hard", layerBranch); err != nil {
					return err
				}
			} else {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
			}
			if layerBranch != "" {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layerBranch)
			}
			for _, d := range movedDirs {
				abs := filepath.Join(e.RepoRoot, filepath.FromSlash(d))
				if ents, rerr := os.ReadDir(abs); rerr == nil && len(ents) == 0 {
					if err := os.Remove(abs); err != nil {
						return stateutil.EngineErr(err)
					}
				}
			}
			return nil
		}

		doneDirs := map[string]string{
			curRaft.ID: store.DirFor(store.KindRaft, store.StateDone, curRaft.ID, curRaft.Root),
		}
		for _, m := range members {
			doneDirs[m.ID] = store.DirFor(store.KindIssue, store.StateDone, m.ID, m.Root)
		}

		movedItems := make([]store.Item, 0, len(members)+1)
		for _, m := range members {
			mv, mvErr := moveItem(ctx, e, workTracker, m, store.StateDone)
			if mvErr != nil {
				if rerr := rollback(); rerr != nil {
					return rerr
				}
				return mvErr
			}
			movedItems = append(movedItems, mv)
		}

		detail := stateutil.RaftDetail(curRaft.ID, "")
		for _, item := range movedItems {
			if aerr := stateutil.AppendAndStage(ctx, e.RepoRoot, e.Environ, item.Dir, item.ID, "delivered", actor, detail); aerr != nil {
				if rerr := rollback(); rerr != nil {
					return rerr
				}
				return stateutil.CLIFailf("a delivered row could not be written (rolled back): %s", aerr.Error())
			}
		}

		movedRaft, mvErr := moveItem(ctx, e, workTracker, curRaft, store.StateDone)
		if mvErr != nil {
			if rerr := rollback(); rerr != nil {
				return rerr
			}
			return mvErr
		}
		curRaft = movedRaft
		movedItems = append(movedItems, curRaft)

		for _, item := range movedItems {
			checkRel := item.Dir + "/check.sh"
			checkAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(checkRel))
			if raw, rerr := os.ReadFile(checkAbs); rerr == nil {
				text := string(raw)
				rewritten := publish.RewriteCheckPaths(text, doneDirs)
				if rewritten != text {
					if werr := os.WriteFile(checkAbs, []byte(rewritten), 0o755); werr != nil {
						if rerr := rollback(); rerr != nil {
							return rerr
						}
						return stateutil.EngineErr(werr)
					}
					if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "add", checkRel); err != nil {
						if rerr := rollback(); rerr != nil {
							return rerr
						}
						return err
					}
				}
			}
		}

		curSurface, hasCurSurface := surfaceAt(mergedOnto)
		skipGate := hasTestedSurface && hasCurSurface && curSurface == testedSurface
		if skipGate {
			fmt.Fprintln(e.Stdout, deliveryutil.DoneSkipGate(landing.ID, attempt))
		} else if deliveryutil.DoneGate(e.Environ) == "promoted" {
			fmt.Fprintln(e.Stdout, "done: inside a spec run, so the gate is skipped; checking the promoted specs")
			if len(promoted) > 0 {
				fmt.Fprintln(e.Stdout, "\n=== promoted acceptance specs: type check + meta + spec-isolation + run")
				pOK, _, pErr := deliveryutil.PromotedChecksAll(ctx, e, workTracker, curRaft, promoted, true)
				if pErr != nil || !pOK {
					if rerr := rollback(); rerr != nil {
						return rerr
					}
					return stateutil.CLIFail("promoted acceptance specs fail in tests/acceptance (rolled back); fix and retry done" + deliveryutil.RestackHint(landing.ID))
				}
			}
		} else {
			fmt.Fprintln(e.Stdout, "\n=== affected gate on the done tree")
			var gateOK bool
			var gateCode int
			if deliveryutil.DoneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) {
				gateOK, gateCode = deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "bash", "z-nile/check.sh", "--affected", "--base", forkBase)
			} else {
				gateOK, gateCode = deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "bash", "z-nile/check.sh", "--affected")
			}
			if !gateOK {
				if rerr := rollback(); rerr != nil {
					return rerr
				}
				if gateCode == deliveryutil.ExitNotStarted {
					return notStartedErr{}
				}
				return stateutil.CLIFail("the affected gate fails on the done tree (rolled back); fix and retry done" + deliveryutil.RestackHint(landing.ID))
			}
		}
		if !skipGate && hasCurSurface {
			testedSurface = curSurface
			hasTestedSurface = true
		}

		focusAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(deliveryutil.FocusFile))
		if guardutil.IsFile(focusAbs) {
			if err := os.Remove(focusAbs); err != nil {
				if rerr := rollback(); rerr != nil {
					return rerr
				}
				return stateutil.EngineErr(err)
			}
		}
		doneTracePath := store.DirFor(store.KindRaft, store.StateDone, curRaft.ID, curRaft.Root) + "/trace.md"
		reading := deliveryutil.SessionRunning(e.RepoRoot, envMap, guardutil.AgySession(envMap))
		rows, commitErr := deliveryutil.RecordAndCommit(ctx, e, workTracker, deliveryutil.RecordCommitInput{
			Raft:    curRaft,
			Message: deliveryutil.BindMessage(curRaft.ID, bindIDs, verdict, doneTracePath),
			IsDone:  true,
			Phase:   "deliver",
			Reading: &reading,
			Carry:   lostRows,
		})
		if commitErr != nil {
			if rerr := rollback(); rerr != nil {
				return rerr
			}
			return stateutil.CLIFailf("binding commit failed (rolled back): %s", commitErr.Error())
		}
		attemptRows = rows
		bound = true

		type prRetarget struct {
			number string
			base   string
			layer  string
		}
		retargeted := make([]prRetarget, 0)
		lostBases := make([]string, 0)
		restoreBases := func() []string {
			unrestored := make([]string, 0)
			for _, row := range retargeted {
				if row.base != "main" {
					_, _, bCode, bErr := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ, "gh", "pr", "edit", row.number, "--base", row.base)
					if bErr != nil || bCode != 0 {
						unrestored = append(unrestored, row.layer)
						lostBases = append(lostBases, fmt.Sprintf("gh pr edit %s --base %s", row.number, row.base))
					}
				}
			}
			return unrestored
		}

		if deliveryutil.OnGitHub(ctx, e.RepoRoot, e.Environ) {
			for _, layer := range layers {
				lOut, _, lCode, lErr := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ,
					"gh", "pr", "list", "--head", layer.Name, "--state", "open", "--json", "number", "-q", ".[0].number")
				number := ""
				if lErr == nil && lCode == 0 {
					number = strings.TrimSpace(lOut)
				}
				if number != "" && number != "null" {
					vOut, _, vCode, vErr := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ,
						"gh", "pr", "view", number, "--json", "baseRefName", "-q", ".baseRefName")
					oldBase := ""
					if vErr == nil && vCode == 0 {
						oldBase = strings.TrimSpace(vOut)
					}
					if oldBase == "" {
						if rerr := rollback(); rerr != nil {
							return rerr
						}
						return stateutil.CLIFailf("could not read the pull request base for %s (rolled back)", layer.Name)
					}
					_, _, eCode, eErr := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ, "gh", "pr", "edit", number, "--base", "main")
					if eErr != nil || eCode != 0 {
						unrestored := restoreBases()
						if rerr := rollback(); rerr != nil {
							return rerr
						}
						extra := ""
						if len(unrestored) > 0 {
							extra = "; could not put back " + strings.Join(unrestored, ", ")
						}
						return stateutil.CLIFailf("could not retarget the pull request for %s (rolled back)%s", layer.Name, extra)
					}
					retargeted = append(retargeted, prRetarget{number: number, base: oldBase, layer: layer.Name})
				}
			}
		}

		if hasOrigin {
			_, pErr, pCode, perr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "origin", "HEAD:refs/heads/main")
			if perr != nil || pCode != 0 {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin")
				now, hasNow := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main")
				if !hasNow {
					now = mergedOnto
				}
				headNow, herr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
				if herr != nil {
					return herr
				}
				if now == headNow {
					fmt.Fprintln(e.Stdout, deliveryutil.DonePushLanded(landing.ID))
				} else {
					unrestored := restoreBases()
					if rerr := rollback(); rerr != nil {
						return rerr
					}
					extra := ""
					if len(unrestored) > 0 {
						extra = "; could not put back " + strings.Join(unrestored, ", ")
					}
					next := deliveryutil.DoneRetry(now != mergedOnto, attempt, len(unrestored) == 0)
					switch next {
					case "again":
						lostRows = attemptRows
						nextSurface, hasNextSurface := surfaceAt(now)
						if hasTestedSurface && hasNextSurface && nextSurface == testedSurface {
							fmt.Fprintln(e.Stdout, deliveryutil.DoneAgainSkip(landing.ID, attempt+1))
						} else {
							fmt.Fprintln(e.Stdout, deliveryutil.DoneAgain(landing.ID, attempt+1))
						}
						continue
					case "lost":
						return stateutil.CLIFail(deliveryutil.DoneLost(landing.ID, lostBases))
					case "moved":
						return stateutil.CLIFail(deliveryutil.DoneMoved(landing.ID))
					default:
						return stateutil.CLIFailf("could not push the binding commit to main (rolled back)%s: %s", extra, strings.TrimSpace(pErr))
					}
				}
			}
		}
		raft = &curRaft
		break
	}

	if _, _, bfCode, bfErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "-f", "main", "HEAD"); bfErr == nil && bfCode == 0 {
		if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", "main"); err != nil {
			return err
		}
	} else {
		root, rerr := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
		if rerr == nil && root != "" {
			before, berr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "-C", root, "rev-parse", "HEAD")
			if berr != nil {
				return berr
			}
			_, pullErr, pullCode, perr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "-C", root, "pull", "--ff-only", "--quiet")
			if perr == nil && pullCode == 0 {
				after, aerr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "-C", root, "rev-parse", "HEAD")
				if aerr != nil {
					return aerr
				}
				if serr := deliveryutil.SweepStale(ctx, e, root, before, after); serr != nil {
					return serr
				}
			} else {
				fmt.Fprintf(e.Stderr, "landed on origin/main, but pulling the main checkout failed: %s\n", strings.TrimSpace(pullErr))
			}
		}
	}

	emitter := deliveryutil.DefaultEmitter()
	landedFields := map[string]any{"raft": raft.ID}
	if p, ok := tracker.Registry.ProjectOf(raft.Root); ok && p.Name != "" {
		landedFields["project"] = p.Name
	}
	emitter.Emit(ctx, e, "landed", landedFields)
	emitter.ReleaseUnit(ctx, e, raft.ID, "done")
	fmt.Fprintf(e.Stdout, "landed %s\n", raft.ID)
	return nil
}

func moveItem(ctx context.Context, e guardutil.Env, tracker *store.Tracker, item store.Item, state store.State) (store.Item, error) {
	dest := store.DirFor(item.Kind, state, item.ID, item.Root)
	destAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(dest))
	if err := os.MkdirAll(filepath.Dir(destAbs), 0o755); err != nil {
		return store.Item{}, stateutil.EngineErr(err)
	}
	if gout, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "mv", item.Dir, dest); err != nil || code != 0 {
		return store.Item{}, deliveryutil.GitFailure([]string{"mv", item.Dir, dest}, code, gout, stderr, err)
	}
	fresh, err := tracker.Get(item.ID)
	if err != nil {
		return store.Item{}, stateutil.EngineErr(err)
	}
	return *fresh, nil
}

func projectsAt(ctx context.Context, e guardutil.Env, rev string) (projects.Registry, bool) {
	reg, err := projects.AtEnv(ctx, e.RepoRoot, e.Environ, rev)
	if err != nil {
		return projects.Registry{}, false
	}
	return reg, true
}

func isAncestor(ctx context.Context, e guardutil.Env, a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	_, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", "--is-ancestor", a, b)
	return err == nil && code == 0
}
