// Package finish implements the native Go `./zn finish` command.
package finish

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	cmdstats "znile/internal/cmd/stats"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/projects"
	"znile/internal/proofcache"
	"znile/internal/slowtier"
	"znile/internal/store"
	"znile/internal/testsem"
	"znile/internal/watchmap"
	"znile/internal/workprofile"
)

// Run executes `./zn finish <issue-id>` and returns its exit code (0 or 1).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := runFinish(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "finish", err)
	}
	_, _ = cmdstats.RefreshFacts(ctx, e)
	return 0
}

func runFinish(ctx context.Context, e guardutil.Env, args []string) error {
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: finish <issue-id>")
	}
	id := pos[0]
	semCfg, semErr := testsem.FromEnv(e.Environ)
	if semErr != nil {
		return stateutil.CLIFail(semErr.Error())
	}
	stOut, stErr, stCode, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	if err != nil || stCode != 0 {
		return deliveryutil.GitFailure([]string{"status", "--porcelain"}, stCode, stOut, stErr, err)
	}
	if stOut != "" {
		return stateutil.CLIFail("commit everything first (zn commit); finish needs a clean tree")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	issue, err := tracker.Get(id)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if issue.Kind != store.KindIssue {
		return stateutil.CLIFailf("%s is not an issue", id)
	}
	branch, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	if err != nil {
		return err
	}
	layer, ok := guardutil.ParseLayer(branch)
	if !ok || layer.Issue != id {
		return stateutil.CLIFailf("finish %s on its layer branch (this is %s)", id, branch)
	}

	refusal, err := model.Guard(ctx, e, "finish", id, nil)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if refusal != "" {
		return stateutil.CLIFail(refusal)
	}

	hasOrigin := cli.HasOrigin(ctx, e.RepoRoot, e.Environ)
	if hasOrigin {
		if gout, fErr, fCode, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin"}, fCode, gout, fErr, ferr)
		}
	}
	raft, err := tracker.Get(layer.Raft)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if dropped, gerr := deliveryutil.GuessesKept(ctx, e, *issue, []string{"origin/main", "origin/" + branch}); gerr != nil {
		return stateutil.EngineErr(gerr)
	} else if dropped != "" {
		return stateutil.CLIFail(dropped)
	}
	issues, facts, err := deliveryutil.OrderedMembersWithFacts(ctx, e, tracker, *raft)
	if err != nil {
		return err
	}
	factByID := make(map[string]added.Fact, len(facts))
	for _, f := range facts {
		factByID[f.ID] = f
	}
	allLayers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	byIssue := guardutil.LayersByIssue(allLayers)
	for i, iss := range issues {
		if iss.ID != id {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			prev := issues[j]
			if guardutil.Landed(ctx, e.RepoRoot, e.Environ, tracker, prev.ID) {
				continue
			}
			if _, hasLayer := byIssue[prev.ID]; hasLayer {
				break
			}
			if !added.IsWaiting(factByID[prev.ID]) {
				belowName := guardutil.Branch(raft.ID, j+1, prev.ID)
				return stateutil.CLIFailf("%s does not exist: finish the layer below first", belowName)
			}
		}
		break
	}
	mainTip, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
	base, basePr, err := guardutil.LayerBelow(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, issues, allLayers, id, mainTip)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	belowName := basePr
	if basePr == "main" {
		if mbOut, _, mbCode, mbErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", mainTip, "HEAD"); mbErr == nil && mbCode == 0 {
			mbSha := strings.TrimSpace(mbOut)
			if mbSha != "" && mbSha != base && isAncestor(ctx, e, base, mbSha) {
				base = mbSha
			}
		}
	}
	if !isAncestor(ctx, e, base, "HEAD") {
		return stateutil.CLIFailf("%s is not based on the layer below: zn restack %s", branch, raft.ID)
	}
	if mainTip != "" {
		if mbOut, _, mbCode, mbErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", mainTip, "HEAD"); mbErr == nil && mbCode == 0 {
			mbHead := strings.TrimSpace(mbOut)
			if mbHead != "" && !isAncestor(ctx, e, mbHead, base) {
				return stateutil.CLIFailf("%s merged origin/main ahead of %s: commit your changes, run zn restack %s, then zn finish %s", branch, belowName, raft.ID, id)
			}
		}
	}

	readyRec := guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	prof, perr := workprofile.FromEnv(ctx, e.RepoRoot, e.Environ)
	if perr != nil {
		return stateutil.CLIFail(perr.Error())
	}
	inFenceSpec := cli.EnvLookup(e.Environ, "PICKMAN_FENCE_SPECS") == "1" && cli.EnvLookup(e.Environ, "PICKMAN_DONE_GATE") != "1"
	finishGateMode := "affected"
	if !inFenceSpec && prof != nil {
		finishGateMode = prof.Gate.Finish
	}
	if readyRec.Lands {
		gap, gerr := deliveryutil.ApprovalGap(e.RepoRoot, tracker.Registry, *issue)
		if gerr != nil {
			return gerr
		}
		if gap != "" {
			fmt.Fprintf(e.Stdout, "note: %s is not approved (%s): %s will wait for zn approve %s before it lands\n", id, gap, raft.ID, id)
		}
	} else {
		_, _, catCode, catErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", "refs/remotes/origin/main:"+issue.Dir+"/"+query.ApprovalFile)
		onMain := catErr == nil && catCode == 0
		if drift := deliveryutil.ApprovalRefusal(e.RepoRoot, tracker.Registry, *issue, onMain); drift != "" {
			appSyntaxBad := false
			if v, verr := query.CheckApproval(e.RepoRoot, tracker.Registry, *issue); verr != nil || (v != nil && v.State == "bad") {
				appSyntaxBad = true
			}
			allowed := prof != nil && prof.UnapprovedGuesses && !appSyntaxBad
			if onMain && !allowed {
				if v, verr := query.CheckApproval(e.RepoRoot, tracker.Registry, *issue); verr == nil && v != nil && v.State == "changed" {
					if ok, _ := query.CanFinishAdaptationDrift(ctx, e.RepoRoot, e.Environ, tracker.Registry, *issue, v.Changed, "refs/remotes/origin/main"); ok {
						fmt.Fprintf(e.Stdout, "note: %s is not approved (changed: %s): %s will wait for zn approve %s before it lands\n", id, strings.Join(v.Changed, ", "), raft.ID, id)
						allowed = true
					}
				}
			}
			if !allowed {
				return stateutil.CLIFail(drift)
			}
		}
	}

	layerPaths, err := deliveryutil.DiffPaths(ctx, e, base)
	if err != nil {
		return err
	}
	issueDocRaw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc)))
	if err != nil {
		return stateutil.EngineErr(err)
	}
	issueDocText := string(issueDocRaw)
	origGate, gateWarn := host.ReadOriginSettings(ctx, e.RepoRoot, e.Environ)
	if gateWarn != "" {
		fmt.Fprintf(e.Stderr, "%s\n", gateWarn)
	}
	if cli.EnvLookup(e.Environ, "ZN_MUTANTS") == "" && origGate.Mutants == host.SwitchSuspended {
		fmt.Fprintf(e.Stdout, "note: mutants.md check suspended (origin/main:z-nile/settings.toml)\n")
	} else {
		mutantsPath := filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Dir), "mutants.md")
		mutantsText := ""
		hasMutants := false
		if raw, rerr := os.ReadFile(mutantsPath); rerr == nil {
			mutantsText = string(raw)
			hasMutants = true
		}
		if why := deliveryutil.MutantsRefusal(deliveryutil.MutantsInput{
			TestPlan: guardutil.ExtractSection(issueDocText, "Test plan"),
			Risk:     cli.LenientFront(issueDocText)["risk"],
			Paths:    layerPaths,
			HasFile:  hasMutants,
			File:     mutantsText,
			Name:     id,
		}); why != nil {
			return stateutil.CLIFail(why.Error())
		}
	}

	checkLease, lerr := testsem.Acquire(ctx, semCfg, id, func(line string) {
		fmt.Fprintln(e.Stdout, line)
	})
	if lerr != nil {
		return stateutil.CLIFail(lerr.Error())
	}
	okCheck, checkErr := deliveryutil.RunCheck(ctx, e, *issue, nil)
	_ = checkLease.Release()
	if checkErr != nil {
		return checkErr
	}
	if !okCheck {
		return stateutil.CLIFailf("%s check.sh failed; not finished", id)
	}

	paths, err := deliveryutil.DiffPaths(ctx, e, base)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return stateutil.CLIFailf("%s: nothing to finish", id)
	}
	pDir := proofcache.ProofDir(e.Environ)
	hasPDir := pDir != ""
	preflightOn := deliveryutil.PreflightGate(e.Environ) != "promoted"
	specsOn := deliveryutil.DoneGate(e.Environ) != "promoted"
	canCache := hasPDir && preflightOn && specsOn
	canCacheRead := canCache && finishGateMode != "full"
	canCacheWrite := canCache && finishGateMode != "static"
	preFinishKey := ""
	preGateKey := ""
	issueProjName := ""
	if p, okP := tracker.Registry.ProjectOf(issue.Root); okP {
		issueProjName = p.Name
	}
	if canCache && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		if fIn, okF := proofcache.ComputeFinishInput(ctx, e.RepoRoot, e.Environ, id, issue.Dir, base); okF {
			if fk, okK := proofcache.FinishKey(fIn); okK {
				preFinishKey = fk
			}
		}
		mbMain := paths
		if mainTip != "" {
			if mp, mErr := deliveryutil.DiffPaths(ctx, e, mainTip); mErr == nil {
				mbMain = mp
			}
		}
		gPicked := pickedForGate(e.RepoRoot, tracker.Registry, mbMain, issueProjName)
		if gIn, okG := proofcache.ComputeGateInput(ctx, e.RepoRoot, e.Environ, gPicked, "", ""); okG {
			if gk, okK := proofcache.GateKey(gIn); okK {
				preGateKey = gk
			}
		}
	}
	if err := deliveryutil.WatchCapture(ctx, e, id, issue.Dir+"/acceptance", paths); err != nil {
		return err
	}
	cleanAfterWatch := canCache && proofcache.IsCleanExcept(ctx, e.RepoRoot, e.Environ, []string{issue.Dir + "/acceptance/watch.txt"})

	resultsRel := issue.Dir + "/results.txt"
	resultsAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(resultsRel))
	envMap := guardutil.EnvMap(e.Environ)

	var finishHitReceipt proofcache.Receipt
	hasFinishHit := false
	if canCacheRead && cleanAfterWatch && preFinishKey != "" && hasPDir {
		if rec, okR := proofcache.ReadReceipt(pDir, preFinishKey, proofcache.KindFinish); okR {
			finishHitReceipt = rec
			hasFinishHit = true
		}
	}

	if hasFinishHit {
		if err := fsx.ReplaceFile(resultsAbs, []byte(finishHitReceipt.ResultsText), 0o644); err != nil {
			return stateutil.EngineErr(err)
		}
		fmt.Fprintf(e.Stdout, "proof-cache: hit finish %s (%s); skipping preflight and affected specs\n", id, preFinishKey[:12])
	} else {
		gateHit := false
		if canCacheRead && cleanAfterWatch && preGateKey != "" && hasPDir {
			if _, okR := proofcache.ReadReceipt(pDir, preGateKey, proofcache.KindGateAffected); okR {
				gateHit = true
			}
		}
		if err := fsx.ReplaceFile(resultsAbs, nil, 0o644); err != nil {
			return stateutil.EngineErr(err)
		}
		greenPreflight := make([]string, 0)
		preflightOut := ""
		cleanupScratch := func() {
			if preflightOut != "" {
				_ = os.Remove(preflightOut)
			}
		}
		if preflightOn {
			tmpBase := strings.TrimRight(envMap["TMPDIR"], "/")
			if tmpBase == "" {
				tmpBase = "/tmp"
			}
			tmpFile, terr := os.CreateTemp(tmpBase, "zn-preflight-results.*")
			if terr != nil {
				_ = os.Remove(resultsAbs)
				return stateutil.EngineErr(terr)
			}
			preflightOut = tmpFile.Name()
			_ = tmpFile.Close()
			for _, step := range deliveryutil.PreflightSteps() {
				var stepOk bool
				switch step.Kind {
				case "static":
					if gateHit {
						fmt.Fprintf(e.Stdout, "proof-cache: hit gate-affected (%s); skipping preflight static and watch-check\n", preGateKey[:12])
						stepOk = true
					} else {
						stepOk, _ = deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "bash", "z-nile/check.sh", "--static")
					}
				case "watch-check":
					if gateHit {
						stepOk = true
					} else {
						stepOk = deliveryutil.RunTrackerStage(ctx, e, []string{"watch-check"})
					}
				case "zn-help":
					_, hErr, hCode, herr := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ, "./zn", "--help")
					stepOk = herr == nil && hCode == 0
					if !stepOk && hErr != "" {
						fmt.Fprint(e.Stderr, hErr)
					}
				case "go-guard":
					stepOk = deliveryutil.PreflightRunGoGuard(ctx, e, step) == 0
				case "spec":
					if step.Path != "" {
						rel := strings.TrimPrefix(step.Path, "z-nile/")
						stepOk = deliveryutil.RunSpecs(ctx, e, []string{"--project", "z-nile", "--out", preflightOut, "--", rel})
					}
				}
				if !stepOk {
					fmt.Fprintln(e.Stderr, deliveryutil.PreflightLabel(step.Name, "failed"))
					_ = os.Remove(resultsAbs)
					cleanupScratch()
					return stateutil.CLIFailf("finish: preflight %s failed; not finished", step.Name)
				}
				greenPreflight = append(greenPreflight, step.Name)
			}
		}

		if !specsOn {
			fmt.Fprintln(e.Stdout, "finish: inside a spec run, so the affected specs are skipped")
		} else if finishGateMode == "static" {
			fmt.Fprintln(e.Stdout, "finish: gate.finish=static; skipping affected specs")
		} else {
			var verifyLease *testsem.Lease
			acquireVerify := func() error {
				if verifyLease != nil {
					return nil
				}
				var lerr error
				verifyLease, lerr = testsem.Acquire(ctx, semCfg, id, func(line string) {
					fmt.Fprintln(e.Stdout, line)
				})
				if lerr != nil {
					return stateutil.CLIFail(lerr.Error())
				}
				return nil
			}
			releaseVerify := func() {
				if verifyLease != nil {
					_ = verifyLease.Release()
					verifyLease = nil
				}
			}
			if finishGateMode == "full" {
				if aerr := acquireVerify(); aerr != nil {
					_ = os.Remove(resultsAbs)
					cleanupScratch()
					return aerr
				}
				gateOK, _ := deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "bash", "z-nile/check.sh", "--full")
				if !gateOK {
					releaseVerify()
					_ = os.Remove(resultsAbs)
					cleanupScratch()
					return stateutil.CLIFailf("%s: full gate failed", id)
				}
			}
			for _, project := range tracker.Registry.Projects {
				lOut, lErr, lOK := deliveryutil.OwnAcceptanceSpecs(ctx, e, project.Name, paths)
				if !lOK {
					releaseVerify()
					_ = os.Remove(resultsAbs)
					cleanupScratch()
					return stateutil.CLIFailf("affected failed: %s", lErr)
				}
				specs := nonEmptyLines(lOut)
				homePrefix := ""
				if project.Home != "." && project.Home != "" {
					homePrefix = project.Home + "/"
				}
				remaining, satisfied := deliveryutil.PreflightSplit(specs, greenPreflight, homePrefix)
				if len(remaining) > 0 {
					if aerr := acquireVerify(); aerr != nil {
						releaseVerify()
						_ = os.Remove(resultsAbs)
						cleanupScratch()
						return aerr
					}
					sOk := deliveryutil.RunSpecs(ctx, e, append([]string{"--project", project.Name, "--out", resultsRel, "--"}, remaining...))
					if !sOk {
						releaseVerify()
						_ = os.Remove(resultsAbs)
						cleanupScratch()
						return stateutil.CLIFailf("%s: a spec the watch map selects is red", id)
					}
				}
				if len(satisfied) > 0 && preflightOut != "" && guardutil.IsFile(preflightOut) {
					scratchRaw, _ := os.ReadFile(preflightOut)
					curRaw, _ := os.ReadFile(resultsAbs)
					merged := deliveryutil.PreflightMergeResults(string(scratchRaw), string(curRaw), satisfied)
					_ = fsx.ReplaceFile(resultsAbs, []byte(merged), 0o644)
				}
			}
			releaseVerify()
		}
		cleanupScratch()
	}

	saved, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	keepApproval, hasKeepApproval := findPreservableApproval(ctx, e.RepoRoot, e.Environ, base, saved, issue.Dir)
	if gout, rErr, rCode, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "reset", "--soft", base); rerr != nil || rCode != 0 {
		return deliveryutil.GitFailure([]string{"reset", "--soft", base}, rCode, gout, rErr, rerr)
	}

	reading := deliveryutil.SessionRunning(e.RepoRoot, envMap, guardutil.AgySession(envMap))
	fmt.Fprintf(e.Stdout, "session: %s\n", reading.Note)
	rowWritten := false
	if topOut, _, tCode, terr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--show-toplevel"); terr == nil && tCode == 0 {
		top := strings.TrimSpace(topOut)
		var tokPtr *int64
		if reading.HasTokens {
			v := reading.Tokens
			tokPtr = &v
		}
		var aiPtr *float64
		if reading.HasAI {
			v := reading.AI
			aiPtr = &v
		}
		rowProfile, _ := workprofile.RawFromEnv(e.Environ)
		row := model.SpendRow{
			When:        time.Now().UTC().Format("2006-01-02 15:04"),
			Subject:     "finish " + reading.Note,
			Added:       0,
			Removed:     0,
			Minutes:     0,
			How:         "measured",
			Phase:       "build",
			Tokens:      tokPtr,
			Model:       reading.Model,
			AI:          aiPtr,
			Unmeasured:  guardutil.SessionFlags(reading),
			WorkProfile: rowProfile,
		}
		planned := deliveryutil.PlanCostRows(ctx, top, e.Environ, map[string]string{id: issue.Dir}, map[string][]model.SpendRow{id: {row}}, false)
		if _, werr := deliveryutil.WriteCostFiles(top, planned); werr == nil {
			_ = deliveryutil.WriteCostBuffer(top, planned)
			rowWritten = true
		}
	}

	if gout, aErr, aCode, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "-A"); aerr != nil || aCode != 0 {
		return deliveryutil.GitFailure([]string{"add", "-A"}, aCode, gout, aErr, aerr)
	}
	if hasKeepApproval {
		if err := unstageApprovalForBase(ctx, e.RepoRoot, e.Environ, base, keepApproval.relPath); err != nil {
			return err
		}
	}
	cachedOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "diff", "--cached", "--name-only")
	if err != nil {
		return err
	}
	if cachedOut == "" {
		if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "reset", "--hard", saved); err != nil {
			return err
		}
		return stateutil.CLIFailf("%s: nothing to finish", id)
	}
	message := guardutil.FinishSubject(id, guardutil.IssueTitle(e.RepoRoot, *issue))
	if gout, cErr, cCode, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", message); cerr != nil || cCode != 0 {
		return deliveryutil.GitFailure([]string{"commit", "--quiet", "-m", message}, cCode, gout, cErr, cerr)
	}
	if hasKeepApproval {
		if err := replayPreservedApproval(ctx, e.RepoRoot, e.Environ, keepApproval); err != nil {
			return err
		}
	}
	if finishHead, hErr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD"); hErr == nil && canCacheWrite && hasPDir && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		finalResults := ""
		if raw, rErr := os.ReadFile(resultsAbs); rErr == nil {
			finalResults = string(raw)
		}
		if postFIn, okF := proofcache.ComputeFinishInput(ctx, e.RepoRoot, e.Environ, id, issue.Dir, base); okF {
			if postFKey, okK := proofcache.FinishKey(postFIn); okK {
				proofcache.WriteReceipt(pDir, proofcache.Receipt{
					Version:     proofcache.Version,
					Key:         postFKey,
					Kind:        proofcache.KindFinish,
					OK:          true,
					Head:        finishHead,
					BlastSHA:    postFIn.BlastDigest,
					ResultsText: finalResults,
				})
			}
		}
		if postIIn, okI := proofcache.ComputeItemInput(ctx, e.RepoRoot, e.Environ, id, "issue", issue.Dir, nil, nil); okI {
			if postIKey, okK := proofcache.ItemCheckKey(postIIn); okK {
				proofcache.WriteReceipt(pDir, proofcache.Receipt{
					Version:  proofcache.Version,
					Key:      postIKey,
					Kind:     proofcache.KindItemCheck,
					OK:       true,
					Head:     finishHead,
					BlastSHA: postIIn.BlastDigest,
				})
			}
		}
		mbRef := mainTip
		if mbRef == "" {
			mbRef = "main"
		}
		if mbOut, _, mbCode, mbErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", "HEAD", mbRef); mbErr == nil && mbCode == 0 && finishGateMode != "static" {
			mbSha := strings.TrimSpace(mbOut)
			if mbSha != "" && base == mbSha {
				if postDiff, dErr := deliveryutil.DiffPaths(ctx, e, mbSha); dErr == nil {
					postPicked := pickedForGate(e.RepoRoot, tracker.Registry, postDiff, issueProjName)
					if postGIn, okG := proofcache.ComputeGateInput(ctx, e.RepoRoot, e.Environ, postPicked, "", ""); okG {
						if postGKey, okK := proofcache.GateKey(postGIn); okK && gateReceiptEarned(ctx, e, postGIn, tracker.Registry, finalResults) {
							proofcache.WriteReceipt(pDir, proofcache.Receipt{
								Version:  proofcache.Version,
								Key:      postGKey,
								Kind:     proofcache.KindGateAffected,
								OK:       true,
								Head:     finishHead,
								BlastSHA: postGIn.BlastDigest,
							})
						}
					}
				}
			}
		}
	}

	if hasOrigin {
		if !guardutil.Owns(branch, raft.ID) {
			return stateutil.CLIFailf("%s is not a layer of %s", branch, raft.ID)
		}
		remote, hasRemote := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+branch)
		var pushErr string
		var pushCode int
		var perr error
		if hasRemote && remote != "" {
			_, pushErr, pushCode, perr = cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "--force-with-lease=refs/heads/"+branch+":"+remote, "origin", branch)
		} else {
			_, pushErr, pushCode, perr = cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "-u", "origin", branch)
		}
		if perr != nil || pushCode != 0 {
			return stateutil.EngineErr(fmt.Errorf("git push failed: %s", strings.TrimSpace(pushErr)))
		}
		if headOut, _, hCode, herr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD"); herr == nil && hCode == 0 {
			deliveryutil.NotePushed(ctx, e, branch, strings.TrimSpace(headOut))
		}
		deliveryutil.RefreshPRBodies(ctx, e, tracker, *raft)
	}

	emitter := deliveryutil.DefaultEmitter()
	emitter.Emit(ctx, e, "layer-finished", map[string]any{
		"unit":  id,
		"raft":  raft.ID,
		"round": layer.Position,
	})
	if rowWritten {
		var tok int64
		if reading.HasTokens {
			tok = reading.Tokens
		}
		var ai float64
		if reading.HasAI {
			ai = reading.AI
		}
		emitter.Spent(ctx, e, id, "build", reading.Model, tok, ai, 0)
	}
	fmt.Fprintf(e.Stdout, "finished %s: %s\n", branch, message)
	return nil
}

func isAncestor(ctx context.Context, e guardutil.Env, a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	_, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", "--is-ancestor", a, b)
	return err == nil && code == 0
}

func nonEmptyLines(text string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func pickedForGate(root string, reg projects.Registry, diffFiles []string, fallbackProject string) []string {
	sp, all := deliveryutil.StaticProjects(watchmap.FileReader(root), reg, diffFiles)
	if all {
		out := make([]string, 0, len(reg.Projects))
		for _, p := range reg.Projects {
			out = append(out, p.Name)
		}
		return out
	}
	if len(sp) == 0 && fallbackProject != "" {
		return []string{fallbackProject}
	}
	return sp
}

// firstOf is the first n of list, with a count of the rest when it is longer.
func firstOf(list []string, n int) []string {
	if len(list) <= n {
		return list
	}
	return append(append([]string(nil), list[:n]...), fmt.Sprintf("and %d more", len(list)-n))
}

// gateReceiptEarned: a gate receipt from finish stands for the affected gate. Finish ran its static stages in
// preflight, so what is left is the gate's tracker stages (the one list, proofcache.TrackerStages) and every spec the
// gate would select, each in results.txt as passed (R0310 final-review-001 F7). A spec the gate selects and finish did
// not run writes no receipt, and done then runs the gate. Mirrors finish.luau.
func gateReceiptEarned(ctx context.Context, e guardutil.Env, gateInput proofcache.GateKeyInput, reg projects.Registry, resultsText string) bool {
	homes := map[string]string{}
	for _, p := range reg.Projects {
		homes[p.Name] = p.Home
	}
	tier, err := slowtier.Load(e.RepoRoot)
	if err != nil {
		fmt.Fprintf(e.Stdout, "proof-cache: no gate receipt: %v\n", err)
		return false
	}
	missing := proofcache.SpecsMissingFromResults(gateInput.SelectedSpecs, homes, map[string]map[string]bool{"z-nile": tier}, resultsText)
	if len(missing) > 0 {
		fmt.Fprintf(e.Stdout, "proof-cache: no gate receipt: the gate runs %d specs finish did not pass (%s)\n", len(missing), strings.Join(firstOf(missing, 5), ", "))
		return false
	}
	for _, args := range proofcache.TrackerStageCommands("") {
		quiet := e
		quiet.Stdout, quiet.Stderr = io.Discard, io.Discard
		if !deliveryutil.RunTrackerStage(ctx, quiet, args) {
			fmt.Fprintf(e.Stdout, "proof-cache: no gate receipt: z-nile/%s fails\n", args[0])
			return false
		}
	}
	return true
}
