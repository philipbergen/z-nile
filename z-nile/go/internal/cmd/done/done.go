// Package done implements the native Go `./zn done` command.
package done

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/rework"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	cmdstats "znile/internal/cmd/stats"
	"znile/internal/cmd/trace"
	"znile/internal/cmd/tributarydesc"
	"znile/internal/completion"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/handoff"
	"znile/internal/obsolescence"
	"znile/internal/optstack"
	"znile/internal/projects"
	"znile/internal/proofcache"
	"znile/internal/publish"
	"znile/internal/stageproof"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/watchmap"
	"znile/internal/workprofile"
)

// reviewVerdictRe is legacy Luau's "\n[Vv]erdict:%s*(%a+)": the space class crosses a newline, as Lua's %s does.
var reviewVerdictRe = regexp.MustCompile(`\n[Vv]erdict:\s*([A-Za-z]+)`)

// Run executes `./zn done <R-id>` and returns its exit code (0 or 1).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, end := gitx.StartSession(ctx) // one Reader per repository for the command's reads (f0643 R18)
	defer end()
	e := env.Normalized()
	if err := runDone(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "done", err)
	}
	_, _ = cmdstats.RefreshFacts(ctx, e)
	return 0
}

func reviewProblem(repoRoot string, tracker *store.Tracker, raft store.Item, minRound int) string {
	prob, _ := reviewProblemWithDeferred(context.Background(), nil, repoRoot, tracker, raft, minRound)
	return prob
}

func reviewProblemWithDeferred(ctx context.Context, env []string, repoRoot string, tracker *store.Tracker, raft store.Item, minRound int) (string, bool) {
	reviewPrefix, refutePrefix, latest := deliveryutil.LatestReview(repoRoot, raft)
	if latest == 0 && minRound <= 1 {
		return "no final-review-NNN.md (no review-NNN.md may stand in for the final review): run the final review first", false
	}
	if latest < minRound {
		return fmt.Sprintf("no final-review-%03d.md for this landing (earlier rounds on origin/main cannot stand in for it): run the final review first", minRound), false
	}
	num := fmt.Sprintf("%03d", latest)
	reviewName := fmt.Sprintf("%s-%s.md", reviewPrefix, num)
	refuteName := fmt.Sprintf("%s-%s.md", refutePrefix, num)
	reviewRaw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Dir), reviewName))
	if err != nil {
		return err.Error(), false
	}
	review := "\n" + string(reviewRaw)
	if m := reviewVerdictRe.FindStringSubmatch(review); m != nil && query.VerdictApproves(m[1]) {
		return "", false
	}
	raftDoc := ""
	if raw, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Doc))); rerr == nil {
		raftDoc = string(raw)
	}
	refuteText := ""
	if raw, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(raft.Dir), refuteName)); rerr == nil {
		refuteText = string(raw)
	}
	checks := guardutil.AnswerChecksFor(ctx, repoRoot, env, tracker, raft)
	hasDeferred := query.HasDeferred(refuteText)
	return query.Unanswered(query.JudgedReview{
		Review:     string(reviewRaw),
		Refute:     refuteText,
		Doc:        raftDoc,
		ReviewName: reviewName,
		RefuteName: refuteName,
		IsBacklog:  checks.IsBacklog,
		Checks:     checks,
	}), hasDeferred
}

func resolveLandedBase(ctx context.Context, e guardutil.Env, spec, fallback string) string {
	if spec != "" {
		if parent, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, spec+"^1"); ok && parent != "" {
			return parent
		}
	}
	return fallback
}

func runDone(ctx context.Context, e guardutil.Env, args []string) error {
	if err := deliveryutil.RefuseListMode(e.Environ); err != nil {
		return err
	}
	pos, opts := cli.ParseFlags(args, map[string]bool{"--stage": false, "--direct": false, "--match-head": true, "--actor": true, "--through": true})
	for _, k := range guardutil.SortedKeys(opts) {
		switch k {
		case "--stage", "--direct", "--match-head", "--actor", "--through":
		default:
			return stateutil.CLIFailf("usage: done <R-id> [--stage] (unknown option %s)", k)
		}
	}
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: done <R-id> [--through <issue>] [--stage] [--direct] [--match-head <sha>]")
	}
	staging := len(opts["--stage"]) > 0
	direct := len(opts["--direct"]) > 0
	through := ""
	if v := opts["--through"]; len(v) > 0 {
		through = strings.TrimSpace(v[len(v)-1])
		if through == "" {
			return stateutil.CLIFail("usage: done <R-id> --through <issue>")
		}
	}
	matchHead := ""
	if v := opts["--match-head"]; len(v) > 0 {
		matchHead = strings.TrimSpace(v[len(v)-1])
		if matchHead == "" {
			return stateutil.CLIFail("usage: done <R-id> --match-head <sha>")
		}
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	// D1: a raft already bound on origin's main is finished, never landed twice, from wherever its worktree is
	if finished, ferr := finishBound(ctx, e, tracker, pos[0]); ferr != nil || finished {
		return ferr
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
		return stateutil.CLIFail("commit everything first (zn commit); done needs a clean tree")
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

	issues, facts, err := deliveryutil.OrderedMembersWithFacts(ctx, e, tracker, *raft)
	if err != nil {
		return err
	}
	marked := guardutil.Marked(ctx, e.RepoRoot, e.Environ, *raft)
	if through != "" && !marked {
		return stateutil.CLIFailf("%s was readied before layers were reviewed one by one (no layers: reviewed): it lands whole, so done takes no --through", raft.ID)
	}
	orderedIDs := make([]string, len(issues))
	issueByID := make(map[string]store.Item, len(issues))
	landed := make(map[string]bool, len(issues))
	unlandedCount := 0
	for i, iss := range issues {
		orderedIDs[i] = iss.ID
		issueByID[iss.ID] = iss
		if guardutil.Landed(ctx, e.RepoRoot, e.Environ, tracker, iss.ID) {
			landed[iss.ID] = true
		} else {
			unlandedCount++
		}
	}
	waitingBlocker, waitingBelow := added.Blocker(orderedIDs, facts)
	if waitingBlocker != "" {
		if through == "" {
			if waitingBelow == "" {
				return stateutil.CLIFailf("%s has nothing to land: %s waits for zn approve %s, or zn reject %s", raft.ID, waitingBlocker, waitingBlocker, waitingBlocker)
			}
			through = waitingBelow
			direct = true
		} else {
			tIdx, bIdx := -1, -1
			for i, id := range orderedIDs {
				if id == through {
					tIdx = i
				}
				if id == waitingBlocker {
					bIdx = i
				}
			}
			if tIdx >= 0 && bIdx >= 0 && tIdx >= bIdx {
				return stateutil.CLIFailf("%s cannot land through %s: %s waits for zn approve %s, or zn reject %s", raft.ID, through, waitingBlocker, waitingBlocker, waitingBlocker)
			}
		}
	}
	bindIDs, bErr := completion.BindMembers(orderedIDs, landed, through)
	if bErr != nil {
		return stateutil.CLIFail(bErr.Error())
	}
	early := len(bindIDs) < unlandedCount
	bindIDSet := make(map[string]bool, len(bindIDs))
	bindIssues := make([]store.Item, 0, len(bindIDs))
	for _, id := range bindIDs {
		bindIDSet[id] = true
		bindIssues = append(bindIssues, issueByID[id])
	}
	allLayers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	if len(allLayers) == 0 {
		return stateutil.CLIFailf("%s has no layers: zn start %s", raft.ID, raft.ID)
	}
	byIssue := guardutil.LayersByIssue(allLayers)
	layers := make([]guardutil.Layer, 0, len(bindIssues))
	for _, iss := range bindIssues {
		if l, ok := byIssue[iss.ID]; ok {
			layers = append(layers, l)
		}
	}
	if len(layers) != len(bindIssues) {
		return stateutil.CLIFailf("%s has %d layer(s) for %d issue(s)", raft.ID, len(layers), len(bindIssues))
	}
	topLayer := layers[len(layers)-1]
	for _, m := range bindIssues {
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
		if staging {
			return stateutil.CLIFailf("%s: --stage requires a checked-out branch, not detached HEAD: git switch %s, then zn done %s --stage", raft.ID, topLayer.Name, raft.ID)
		}
		hereName = "detached HEAD"
	} else if staging && hereName != topLayer.Name {
		return stateutil.CLIFailf("%s: --stage requires branch %s, not %s: git switch %s, then zn done %s --stage", raft.ID, topLayer.Name, hereName, topLayer.Name, raft.ID)
	}
	if matchHead != "" && (land != matchHead || here != matchHead) {
		// D2: the dispatcher lands only the head it judged
		return stateutil.CLIFailf("%s is %s, not %s (the head that was judged)", topLayer.Name, land, matchHead)
	}
	if here != land {
		return stateutil.CLIFailf("%s is %s and %s is %s: done checks the commit it lands", hereName, here, topLayer.Name, land)
	}

	minRound := 1
	if marked {
		onMainFinals := guardutil.Rounds(ctx, e.RepoRoot, e.Environ, guardutil.MainRef(ctx, e.RepoRoot, e.Environ), raft.Dir, "final-review-")
		minRound = completion.NextRound(onMainFinals, nil)
	}
	lightVerdict := deliveryutil.LightGitOfSince(ctx, e.RepoRoot, e.Environ, tracker, *raft, minRound)
	if lightVerdict.LevelProblem != "" {
		return stateutil.CLIFailf("%s: %s: fix the review's Level line (easy, normal or risky) before anything lands", raft.ID, lightVerdict.LevelProblem)
	}
	if len(lightVerdict.Raised) > 0 {
		named := make([]string, 0, len(lightVerdict.Raised))
		for ticket, level := range lightVerdict.Raised {
			named = append(named, fmt.Sprintf("%s to %s", ticket, level))
		}
		sort.Strings(named)
		return stateutil.CLIFailf("%s: a final review raised %s: nothing lands. Run zn stop %s (it empties the raft and gives it back to the backlog, publishes each raised risk: and sets each raised ticket back to design: draft; the other members stay prepared with no raft), then z-design in full for each raised ticket (every section, acceptance specs, experiments and size; a design review only for a risky ticket), then zn ready <id> (it readies the ticket alone).", raft.ID, strings.Join(named, ", "), raft.ID)
	}

	// Verify every layer in the binding range is stacked, finished, and complete (risky layers reviewed & current).
	mainSHA, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
	preOntoBase, preOntoPr, err := guardutil.LayerBelow(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, issues, allLayers, bindIssues[0].ID, mainSHA)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	prof, perr := workprofile.FromEnv(ctx, e.RepoRoot, e.Environ)
	if perr != nil {
		return stateutil.CLIFail(perr.Error())
	}
	skipReview := prof != nil && prof.ReviewRounds == 0
	waiveGuesses := prof != nil && prof.UnapprovedGuesses
	inFenceSpec := cli.EnvLookup(e.Environ, "PICKMAN_FENCE_SPECS") == "1" && cli.EnvLookup(e.Environ, "PICKMAN_DONE_GATE") != "1"
	doneGateMode := ""
	if !inFenceSpec && prof != nil {
		doneGateMode = prof.Gate.Done
	}
	checkOnto := preOntoBase
	for i, layer := range layers {
		if layer.Issue != bindIssues[i].ID {
			return stateutil.CLIFailf("%s layer for %s is %s", raft.ID, bindIssues[i].ID, layer.Name)
		}
		tip, okT := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layer)
		if !okT || tip == "" {
			return stateutil.CLIFailf("%s has no tip", layer.Name)
		}
		if !isAncestor(ctx, e, checkOnto, tip) {
			return stateutil.CLIFailf("%s is not stacked on the layer below: zn restack %s", layer.Name, raft.ID)
		}
		// Before reviewProblem, report incomplete finished layers (e.g. unreviewed risky layer);
		// unfinished layers stay reported after reviewProblem/approval checks to preserve existing refusal order.
		if guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, layer, checkOnto) {
			if why := guardutil.CompleteReasonWithWaiver(ctx, e.RepoRoot, e.Environ, tracker, *raft, bindIssues[i], layer, checkOnto, tip, skipReview); why != "" {
				return stateutil.CLIFail(why)
			}
		}
		checkOnto = tip
	}

	if err := checkClosingDone(ctx, e, *raft, bindIssues, marked, minRound); err != nil {
		return err
	}

	hasLegacyDeferred := false
	if !skipReview {
		problem, hadDef := reviewProblemWithDeferred(ctx, e.Environ, e.RepoRoot, tracker, *raft, minRound)
		hasLegacyDeferred = hadDef
		if problem != "" {
			return stateutil.CLIFail(problem)
		}
		if err := enforceFrontierFloor(ctx, e, *raft, issues, minRound); err != nil {
			return stateutil.CLIFail(err.Error())
		}
	}
	if deliveryutil.HarvestOn(ctx, e.RepoRoot, e.Environ) {
		ids := make([]string, 0, 1+len(bindIssues))
		ids = append(ids, raft.ID)
		for _, m := range bindIssues {
			ids = append(ids, m.ID)
		}
		if why := deliveryutil.HarvestProblem(e.RepoRoot, ids); why != "" {
			return stateutil.CLIFail(why)
		}
	}

	accBase := preOntoBase
	if preOntoPr == "main" {
		if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/main"); ok {
			accBase = ""
		}
	}
	accRes, _, accErr := query.CheckRaftAcceptance(ctx, e.RepoRoot, e.Environ, tracker, *raft, bindIssues, accBase, land, minRound)
	if accErr != nil {
		return stateutil.EngineErr(accErr)
	}
	if len(accRes.Problems) > 0 {
		return stateutil.CLIFailf("%s acceptance adaptation refused:\n  - %s", raft.ID, strings.Join(accRes.Problems, "\n  - "))
	}

	if preOntoPr == "main" {
		conflictOnto := mainSHA
		if conflictOnto == "" {
			conflictOnto = preOntoBase
		}
		if clean, detail := deliveryutil.CanMergeCleanly(ctx, e, conflictOnto, land); !clean && !deliveryutil.OnlySpendConflict(detail) {
			return stateutil.CLIFail(deliveryutil.DoneConflict(topLayer.Name, raft.ID, detail))
		}
	}

	requiredGate := deliveryutil.EffectiveDoneGate(e.Environ, prof)
	var curTree string
	var existingProof *stageproof.Proof
	if lsTreeText, _, lsCode, lsErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-tree", "-r", "-z", "--full-tree", land); lsErr == nil && lsCode == 0 && lsTreeText != "" {
		if memberDirs, mErr := guardutil.StagedMemberDirs(ctx, e.RepoRoot, e.Environ, land, lsTreeText, raft.Root, raft.ID); mErr == nil {
			if h, herr := stageproof.NonApprovalTreeHash(lsTreeText, raft.Dir, memberDirs); herr == nil {
				curTree = h
			}
		}
	}
	if rawStaged, _, sCode, sErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", land+":"+raft.Dir+"/"+stageproof.File); sErr == nil && sCode == 0 {
		if p, perr := stageproof.Parse(rawStaged); perr == nil {
			existingProof = p
		}
	}
	preMainSHA := ""
	if s, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main"); ok {
		preMainSHA = s
	} else if s, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "main"); ok {
		preMainSHA = s
	} else if s, merr := guardutil.MainTip(ctx, e.RepoRoot, e.Environ); merr == nil {
		preMainSHA = s
	}
	preProofValid := stageproof.Matches(existingProof, raft.ID, curTree, preMainSHA, requiredGate)

	if !preProofValid {
		checkEnv := e
		checkEnv.Environ = deliveryutil.WithEnvOverride(checkEnv.Environ, "ZN_BIND_MEMBERS", strings.Join(bindIDs, ","))
		if early {
			checkEnv.Environ = deliveryutil.WithEnvOverride(checkEnv.Environ, "ZN_BIND_EARLY", "1")
		}
		okCheck, checkErr := deliveryutil.RunCheck(ctx, checkEnv, *raft, bindIssues)
		if checkErr != nil {
			return checkErr
		}
		if !okCheck {
			return stateutil.CLIFailf("%s check.sh failed; not done", raft.ID)
		}
	}

	if bindIDSet[issues[0].ID] {
		if unnamedGuess, gerr := deliveryutil.GuessedGap(e.RepoRoot, tracker, *raft); gerr != nil {
			return stateutil.EngineErr(gerr)
		} else if unnamedGuess != "" {
			return stateutil.CLIFail(unnamedGuess)
		}
	}
	for _, m := range bindIssues {
		if memberGuess, gerr := deliveryutil.GuessedGap(e.RepoRoot, tracker, m); gerr != nil {
			return stateutil.EngineErr(gerr)
		} else if memberGuess != "" {
			return stateutil.CLIFail(memberGuess)
		}
	}

	readyRec := guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	_, holds, herr := stateutil.ReadEffectiveHoldsWithOpts(ctx, e, tracker, false, cli.HasOrigin(ctx, e.RepoRoot, e.Environ), false)
	if herr != nil {
		return stateutil.CLIFailf("cannot verify stack holds for %s: %v", raft.ID, herr)
	}
	if h, held := holds[raft.ID]; held {
		return stateutil.CLIFail(optstack.FormatHold(h))
	}
	preCodeOff, _ := deliveryutil.PreCodeApprovalOff(ctx, e.RepoRoot, e.Environ)
	floorModes := make(map[string]string, len(bindIssues))
	anyExplicit := false
	anyApprovalRow := false
	totalGuesses := 0
	totalRework := 0
	highestRisk := "easy"
	riskRank := map[string]int{"easy": 0, "normal": 1, "risky": 2}
	digestMembers := make([]trackerfmt.ZeroApprovalMember, 0, len(bindIssues))
	for _, m := range bindIssues {
		mRaw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		bmf := cli.LenientFront(string(mRaw))
		originRaw, _, oCode, oErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+m.Doc)
		ofm := map[string]string{}
		if oErr == nil && oCode == 0 {
			ofm = cli.LenientFront(originRaw)
		}
		if bmf["approval"] != "" || ofm["approval"] != "" {
			anyExplicit = true
		}
		originMode, omErr := trackerfmt.ResolveApprovalMode(ofm["approval"], ofm["risk"], ofm["type"], preCodeOff)
		if omErr != nil {
			return stateutil.CLIFailf("%s: %s (on origin/main)", m.ID, omErr)
		}
		localMode, lmErr := trackerfmt.ResolveApprovalMode(bmf["approval"], bmf["risk"], bmf["type"], preCodeOff)
		if lmErr != nil {
			return stateutil.CLIFailf("%s: %s", m.ID, lmErr)
		}
		floorModes[m.ID] = trackerfmt.EffectiveApprovalFloor(originMode, localMode)
		risk := bmf["risk"]
		if risk == "" {
			risk = "normal"
		}
		if riskRank[risk] > riskRank[highestRisk] {
			highestRisk = risk
		}
		title := bmf["title"]
		if title == "" {
			title = m.Slug
		}
		mType := bmf["type"]
		if mType == "" {
			mType = "chore"
		}
		digestMembers = append(digestMembers, trackerfmt.ZeroApprovalMember{
			ID:       m.ID,
			Title:    title,
			Type:     mType,
			Risk:     risk,
			Approval: floorModes[m.ID],
		})
	}
	var finalTexts []string
	raftAbsDir := filepath.Join(e.RepoRoot, filepath.FromSlash(raft.Dir))
	if entries, rerr := os.ReadDir(raftAbsDir); rerr == nil {
		for _, ent := range entries {
			if !ent.IsDir() && strings.HasPrefix(ent.Name(), "final-review-") && strings.HasSuffix(ent.Name(), ".md") {
				if raw, ferr := os.ReadFile(filepath.Join(raftAbsDir, ent.Name())); ferr == nil {
					finalTexts = append(finalTexts, string(raw))
				}
			}
		}
	}
	approvalRaised, approvalProb := trackerfmt.ApprovalRaisedBy(finalTexts, floorModes)
	if approvalProb != "" {
		return stateutil.CLIFailf("%s: %s: fix the review's Approval line before landing", raft.ID, approvalProb)
	}
	modeList := make([]string, 0, len(bindIssues))
	for _, m := range bindIssues {
		mode := floorModes[m.ID]
		if raised, ok := approvalRaised[m.ID]; ok {
			mode = trackerfmt.EffectiveApprovalFloor(mode, raised)
		}
		modeList = append(modeList, mode)
	}
	raftMode := trackerfmt.StrictestApproval(modeList)
	legacyDone := !anyExplicit && !preCodeOff && !readyRec.Lands && len(approvalRaised) == 0
	for _, m := range bindIssues {
		mDir := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir))
		var rwEntries []trackerfmt.ReworkEntry
		if raw, rerr := os.ReadFile(filepath.Join(mDir, stateutil.ReworkFile)); rerr == nil {
			rwEntries, rerr = stateutil.ParseRework(string(raw))
			if rerr != nil {
				return stateutil.CLIFailf("%s: %s: %s does not parse: %s", raft.ID, m.ID, stateutil.ReworkFile, rerr)
			}
		} else if originEntries, _, oerr := stateutil.ReadOriginRework(ctx, e.RepoRoot, e.Environ, m.ID, "origin/main"); oerr != nil {
			return stateutil.CLIFailf("%s: %s: %s", raft.ID, m.ID, oerr)
		} else {
			rwEntries = originEntries
		}
		if len(rwEntries) > 0 {
			harvestText := ""
			if raw, rerr := os.ReadFile(filepath.Join(mDir, "harvest.md")); rerr == nil {
				harvestText = string(raw)
			}
			if missing := rework.MissingReworkLessonNotes(rwEntries, harvestText); len(missing) > 0 {
				return stateutil.CLIFailf("%s: %s has rework lesson W%d missing its harvest.md note: run zn rework %s --lessons and commit it before zn done %s", raft.ID, m.ID, missing[0].N, m.ID, raft.ID)
			}
		}
	}
	if staging {
		for _, m := range bindIssues {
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
				return stateutil.CLIFailf("%s: %s has open rework W%d (%s): finish the rework before zn done %s --stage", raft.ID, m.ID, rw.OpenEntry.N, rw.OpenEntry.Stage, raft.ID)
			}
		}
	} else if legacyDone {
		for _, m := range initMembers {
			_, _, catCode, catErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", "refs/remotes/origin/main:"+m.Dir+"/"+query.ApprovalFile)
			onMain := catErr == nil && catCode == 0
			if drift := deliveryutil.ApprovalRefusal(e.RepoRoot, tracker.Registry, m, onMain); drift != "" {
				appSyntaxBad := false
				if v, verr := query.CheckApproval(e.RepoRoot, tracker.Registry, m); verr != nil || (v != nil && v.State == "bad") {
					appSyntaxBad = true
				}
				if !waiveGuesses || appSyntaxBad {
					return stateutil.CLIFail(drift)
				}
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
				return stateutil.CLIFailf("%s: %s has open rework W%d (%s): finish the rework before zn done %s", raft.ID, m.ID, rw.OpenEntry.N, rw.OpenEntry.Stage, raft.ID)
			}
			if rw.HasSince && !waiveGuesses {
				return stateutil.CLIFailf("%s: reworked since approval (W%d). Run zn approve %s again.", m.ID, rw.Since, m.ID)
			}
		}
	} else {
		waiting := make([]string, 0)
		for _, m := range bindIssues {
			mDir := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir))
			appText := ""
			hasApp := false
			if raw, rerr := os.ReadFile(filepath.Join(mDir, query.ApprovalFile)); rerr == nil {
				appText = string(raw)
				hasApp = true
				anyApprovalRow = true
			}
			provText := ""
			if raw, rerr := os.ReadFile(filepath.Join(mDir, "provenance.md")); rerr == nil {
				provText = string(raw)
			}
			guessCount := 0
			if raw, rerr := os.ReadFile(filepath.Join(mDir, query.GuessesFile)); rerr == nil {
				if gs, gerr := query.ParseGuesses(string(raw)); gerr == nil {
					guessCount = trackerfmt.CountActiveGuesses(gs)
					totalGuesses += guessCount
				}
			}
			rw, rwErr := deliveryutil.ReworkStateFor(ctx, e, tracker, m, stateutil.LastApprovalWhen(appText))
			if rwErr != nil {
				return rwErr
			}
			if rw.Open && rw.OpenEntry != nil {
				return stateutil.CLIFailf("%s: %s has open rework W%d (%s): finish the rework before zn done %s", raft.ID, m.ID, rw.OpenEntry.N, rw.OpenEntry.Stage, raft.ID)
			}
			if rw.HasSince {
				totalRework++
			}
			appState := "none"
			var changed []string
			hash := ""
			if parts, _, perr := query.CollectContract(e.RepoRoot, tracker.Registry, m); perr != nil {
				waiting = append(waiting, fmt.Sprintf("%s (cannot collect contract: %s)", m.ID, perr))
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
			if rw.HasSince {
				s := rw.Since
				rwSince = &s
			}
			postCodeApproved := hash != "" && trackerfmt.HasPostCodeApproval(provText, hash)
			v := trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{
				Stage:            "built",
				Mode:             raftMode,
				Approval:         appState,
				Changed:          changed,
				Guesses:          guessCount,
				Lands:            readyRec.Lands,
				ReworkOpen:       rw.Open,
				ReworkSince:      rwSince,
				PostCodeApproved: postCodeApproved,
			})
			if v.State != "clear" && (!waiveGuesses || rw.Open || appState == "bad") {
				why := v.Why
				if readyRec.Lands && !anyExplicit && !preCodeOff && len(approvalRaised) == 0 && why == "no approval (0 guesses)" {
					why = "no approval"
				}
				waiting = append(waiting, fmt.Sprintf("%s (%s)", m.ID, why))
			}
		}
		if len(waiting) > 0 {
			return stateutil.CLIFailf("%s waits for approval: %s. The person runs zn approve <id> in a terminal, from anywhere in the checkout; zn guesses %s lists what to review.", raft.ID, strings.Join(waiting, ", "), raft.ID)
		}
	}
	if !staging {
		if len(accRes.ApprovalProblems) > 0 && !waiveGuesses {
			return stateutil.CLIFailf("%s waits for approval:\n  - %s", raft.ID, strings.Join(accRes.ApprovalProblems, "\n  - "))
		}
		if legacyDone {
			adaptedIDs := make(map[string]bool, len(accRes.Reports))
			for _, rep := range accRes.Reports {
				adaptedIDs[rep.Change.IssueID] = true
			}
			for _, m := range bindIssues {
				if !adaptedIDs[m.ID] {
					continue
				}
				if !waiveGuesses {
					if gap := deliveryutil.GuessesWithoutApproval(e.RepoRoot, tracker, m); gap != "" {
						return stateutil.CLIFail(gap)
					}
				}
			}
		}
	}

	useTrain := !staging && !early && through == "" && useTrainPath(e.Environ, hasOrigin, direct)
	if useTrain || matchHead != "" {
		// D4: a landing nobody types (the train's, or the dispatcher's pinned one) never carries an unapproved guess
		for _, m := range bindIssues {
			if !waiveGuesses {
				if gap := deliveryutil.GuessesWithoutApproval(e.RepoRoot, tracker, m); gap != "" {
					return stateutil.CLIFail(gap)
				}
			}
		}
	}

	verdict := deliveryutil.ReviewVerdictSince(e.RepoRoot, *raft, minRound)
	if !skipReview && verdict == "" {
		return stateutil.CLIFailf("%s has no Verdict line: a verdict nobody wrote is not recorded", raft.ID)
	}
	if preOntoPr != "main" {
		ons := readyRec.Ons
		if len(ons) == 0 && readyRec.On != "" {
			ons = []string{readyRec.On}
		}
		var unlanded []string
		for _, onID := range ons {
			done := false
			for _, root := range tracker.Roots() {
				doc := fmt.Sprintf("%s/%s.md", store.DirFor(store.KindRaft, store.StateDone, onID, root), onID)
				if _, _, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", "origin/main:"+doc); cerr == nil && code == 0 {
					done = true
					break
				}
			}
			if !done {
				unlanded = append(unlanded, onID)
			}
		}
		if len(unlanded) <= 1 {
			on := readyRec.On
			if len(unlanded) == 1 {
				on = unlanded[0]
			}
			return stateutil.CLIFailf("%s is built on %s, which has not landed: zn done %s first, then zn restack %s", raft.ID, on, on, raft.ID)
		}
		joined := strings.Join(unlanded, " ")
		return stateutil.CLIFailf("%s is built on %s, which have not landed: zn done %s first, then zn restack %s", raft.ID, joined, unlanded[0], raft.ID)
	}
	forkBase := preOntoBase
	{
		checkOnto := forkBase
		for i, layer := range layers {
			tip, _ := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layer)
			if why := guardutil.CompleteReasonWithWaiver(ctx, e.RepoRoot, e.Environ, tracker, *raft, bindIssues[i], layer, checkOnto, tip, skipReview); why != "" {
				return stateutil.CLIFail(why)
			}
			checkOnto = tip
		}
	}

	if !skipReview {
		traceFlags := map[string][]string{"--check": {"true"}}
		if through != "" {
			traceFlags["--through"] = []string{through}
		}
		var traceOut, traceErr bytes.Buffer
		if tCode := trace.Run(ctx, []string{raft.ID}, traceFlags, query.Options{
			Dir:    e.RepoRoot,
			Env:    e.Environ,
			Stdout: &traceOut,
			Stderr: &traceErr,
		}); tCode != 0 {
			return stateutil.CLIFailf("%s trace --check failed:\n%s", raft.ID, strings.TrimRight(traceErr.String(), "\n"))
		}
	}

	traceName := "trace.md"
	if marked {
		if rounds := guardutil.Rounds(ctx, e.RepoRoot, e.Environ, "", raft.Dir, "trace-"); len(rounds) > 0 {
			traceName = fmt.Sprintf("trace-%03d.md", rounds[len(rounds)-1])
		}
	}

	if staging && preProofValid {
		fmt.Fprintf(e.Stdout, "already staged %s (%s on %s)\n", raft.ID, curTree[:12], preMainSHA[:12])
		return nil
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
			sp, all := deliveryutil.StaticProjects(watchmap.RevReader(ctx, e.RepoRoot, e.Environ, rev), revReg, raftDiff)
			if all {
				extra = "ALL"
			} else {
				extra = sp
			}
		}
		return deliveryutil.BlastRadius(ctx, e, rev, rName, revReg, extra)
	}

	forkSurface, hasForkSurface := surfaceAt(forkBase)
	pDir := proofcache.ProofDir(e.Environ)
	hasPDir := pDir != ""
	canProofCache := hasPDir && deliveryutil.DoneGate(e.Environ) != "promoted" && !early && len(bindIssues) == len(issues)
	landReg := tracker.Registry
	landRaftProjName := ""
	landRaftHome := "."
	if p, okP := landReg.ProjectOf(landing.Root); okP {
		landRaftProjName = p.Name
		landRaftHome = p.Home
	}
	var landExtra any
	landPicked := make([]string, 0)
	if deliveryutil.TouchesUnowned(raftDiff, landReg) {
		landExtra = "ALL"
		for _, p := range landReg.Projects {
			landPicked = append(landPicked, p.Name)
		}
	} else {
		sp, all := deliveryutil.StaticProjects(watchmap.RevReader(ctx, e.RepoRoot, e.Environ, land), landReg, raftDiff)
		if all {
			landExtra = "ALL"
			for _, p := range landReg.Projects {
				landPicked = append(landPicked, p.Name)
			}
		} else {
			landExtra = sp
			landPicked = append(landPicked, sp...)
			if len(landPicked) == 0 && landRaftProjName != "" {
				landPicked = append(landPicked, landRaftProjName)
			}
		}
	}
	landGateKey := ""
	landPromoteKey := ""
	hasPromotedSpecs := false
	if canProofCache && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		if gIn, okG := proofcache.ComputeGateInputAtRev(ctx, e.RepoRoot, e.Environ, land, raftDiff, landPicked, forkBase, ""); okG {
			if gk, okK := proofcache.GateKey(gIn); okK {
				landGateKey = gk
			}
		}
		if landMembers, lmErr := tracker.Members(landing.ID); lmErr == nil {
			mDirs := make([]string, 0, len(landMembers))
			mIDs := make([]string, 0, len(landMembers))
			for _, m := range landMembers {
				mDirs = append(mDirs, m.Dir)
				mIDs = append(mIDs, m.ID)
				accAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir), "acceptance")
				if ents, rerr := os.ReadDir(accAbs); rerr == nil {
					for _, ent := range ents {
						if !ent.IsDir() && strings.HasSuffix(ent.Name(), ".spec.luau") {
							hasPromotedSpecs = true
							break
						}
					}
				}
			}
			if !hasPromotedSpecs {
				raftAccAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(landing.Dir), "acceptance")
				if ents, rerr := os.ReadDir(raftAccAbs); rerr == nil {
					for _, ent := range ents {
						if !ent.IsDir() && strings.HasSuffix(ent.Name(), ".spec.luau") {
							hasPromotedSpecs = true
							break
						}
					}
				}
			}
			if pIn, okP := proofcache.ComputePromoteInput(ctx, e.RepoRoot, e.Environ, landing.ID, "raft", landing.Dir, mDirs, mIDs); okP {
				if pk, okK := proofcache.PromoteCheckKey(pIn); okK {
					landPromoteKey = pk
				}
			}
		}
	}
	mainRoot := ""
	trainBinary := ""
	if useTrain {
		mainRoot, _ = cli.MainRoot(ctx, e.RepoRoot, e.Environ)
		if mainRoot == "" {
			mainRoot = e.RepoRoot
		}
		trainBinary = liveBinary(e.Environ, mainRoot)
	}
	testedSurface := ""
	hasTestedSurface := false
	var lostRows map[string][]model.SpendRow
	envMap := guardutil.EnvMap(e.Environ)

	// rollbackOf undoes one built bind, as legacy done's did: undoing a bound commit raises (sh.git reset --hard), merge
	// --abort and the switch back are best effort (sh.run), and an emptied done/ folder that cannot be removed raises.
	rollbackOf := func(st *bindState) error {
		if st.bound {
			if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "reset", "--hard", st.layerBranch); err != nil {
				return err
			}
		} else {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
		}
		if st.layerBranch != "" {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", st.layerBranch)
		}
		dirs := append([]string(nil), st.movedDirs...)
		sort.SliceStable(dirs, func(i, j int) bool {
			return strings.Count(dirs[i], "/") > strings.Count(dirs[j], "/")
		})
		for _, d := range dirs {
			abs := filepath.Join(e.RepoRoot, filepath.FromSlash(d))
			if ents, rerr := os.ReadDir(abs); rerr == nil && len(ents) == 0 {
				if err := os.Remove(abs); err != nil {
					return stateutil.EngineErr(err)
				}
			}
		}
		return nil
	}
	// failWith rolls st back and returns err (the rollback's own error first).
	failWith := func(st *bindState, err error) error {
		if rerr := rollbackOf(st); rerr != nil {
			return rerr
		}
		return err
	}

	// gateOn runs done's gate on the done tree of st built on mergedOnto (staged on the direct path, the checked-out
	// commit on the train path): skipped when that surface was tested already, the promoted specs inside a spec run, a
	// proof receipt, else the affected gate. It rolls nothing back: the caller does.
	gateOn := func(st *bindState, attempt int, mergedOnto string) error {
		attemptProofValid := !staging && stageproof.Matches(existingProof, landing.ID, curTree, mergedOnto, requiredGate)
		curSurface, hasCurSurface := surfaceAt(mergedOnto)
		skipGate := hasTestedSurface && hasCurSurface && curSurface == testedSurface
		if attemptProofValid {
			fmt.Fprintf(e.Stdout, "done: staged proof matches (%s on %s); skipping affected gate\n", curTree[:12], mergedOnto[:12])
		} else if skipGate {
			fmt.Fprintln(e.Stdout, deliveryutil.DoneSkipGate(landing.ID, attempt))
		} else if deliveryutil.DoneGate(e.Environ) == "promoted" {
			fmt.Fprintln(e.Stdout, "done: inside a spec run, so the gate is skipped; checking the promoted specs")
			if len(st.promoted) > 0 {
				fmt.Fprintln(e.Stdout, "\n=== promoted acceptance specs: type check + meta + spec-isolation + run")
				pOK, _, pErr := deliveryutil.PromotedChecksAll(ctx, e, st.workTracker, st.curRaft, st.promoted, true)
				if pErr != nil || !pOK {
					return stateutil.CLIFail("promoted acceptance specs fail in tests/acceptance (rolled back); fix and retry done" + deliveryutil.RestackHint(landing.ID))
				}
			}
		} else {
			proofMatched := false
			promoteOK := !hasPromotedSpecs
			if !promoteOK && landPromoteKey != "" && hasPDir {
				_, promoteOK = proofcache.ReadReceipt(pDir, landPromoteKey, proofcache.KindPromoteCheck)
			}
			gateRecOK := false
			if landGateKey != "" && hasPDir {
				_, gateRecOK = proofcache.ReadReceipt(pDir, landGateKey, proofcache.KindGateAffected)
			}
			if canProofCache && doneGateMode != "full" && doneGateMode != "static" && hasPDir && hasForkSurface && hasCurSurface && curSurface == forkSurface && gateRecOK && promoteOK {
				doneMemberInfos := make([]proofcache.DoneMemberInfo, 0, len(st.members))
				for _, m := range st.members {
					doneMemberInfos = append(doneMemberInfos, proofcache.DoneMemberInfo{
						ID:          m.ID,
						DoneDir:     st.doneDirs[m.ID],
						ActiveDir:   st.activeDirByID[m.ID],
						PromotedDir: st.promotedDirByID[m.ID],
					})
				}
				raftActiveDir := st.raftActiveDir
				if raftActiveDir == "" {
					raftActiveDir = landing.Dir
				}
				raftInfo := proofcache.DoneRaftInfo{
					ID:          landing.ID,
					DoneDir:     st.doneDirs[landing.ID],
					ActiveDir:   raftActiveDir,
					PromotedDir: st.raftPromotedDir,
				}
				if proofcache.VerifyStagedDoneTree(ctx, e.RepoRoot, e.Environ, land, landRaftProjName, landReg, landExtra, raftInfo, doneMemberInfos) {
					// the done tree's check, in Go, with the harness's rules evaluated from this tree (R0310 final-review-001
					// F3, F5; R0319 final-review-001 F6)
					valOK, valSaid := deliveryutil.ValidateDoneTree(ctx, e.RepoRoot, e.Environ, proofcache.DoneValidateInput{
						Root:         ".",
						Project:      landRaftProjName,
						Home:         landRaftHome,
						CheckResults: true,
						Raft:         raftInfo,
						Members:      doneMemberInfos,
					}, nil)
					if !valOK {
						return stateutil.CLIFailf("done fast validation failed (rolled back); ZN_PROOF_CACHE=off zn done %s runs the gate instead:\n%s", landing.ID, valSaid)
					}
					// a receipt's key leaves the tracker's non-Luau files out, and the gate's tracker stages read them: they
					// run on the done tree as the gate would (R0310 final-review-001 F2, F7); this path is taken only when main's
					// surface did not move, where the gate would take no --base (final-review-002 F5)
					for _, stageArgs := range proofcache.TrackerStageCommands("") {
						if !deliveryutil.RunTrackerStage(ctx, e, stageArgs) {
							return stateutil.CLIFailf("%s fails on the done tree (rolled back); fix and retry done%s", stageArgs[0], deliveryutil.RestackHint(landing.ID))
						}
					}
					fmt.Fprintf(e.Stdout, "done: %s proof receipt matched (%s); verified done/ paths and promoted acceptance specs without re-running gate\n", landing.ID, landGateKey[:12])
					proofMatched = true
				}
			}
			if !proofMatched {
				var gateArgs []string
				gateEnv := e.Environ
				switch doneGateMode {
				case "static":
					fmt.Fprintln(e.Stdout, "\n=== static gate on the done tree")
					gateArgs = []string{"z-nile/check.sh", "--static"}
					gateEnv = append(append([]string(nil), e.Environ...), "ZN_PROOF_CACHE=off")
				case "full":
					fmt.Fprintln(e.Stdout, "\n=== full gate on the done tree")
					gateArgs = []string{"z-nile/check.sh", "--full"}
					gateEnv = append(append([]string(nil), e.Environ...), "ZN_PROOF_CACHE=off")
				default:
					fmt.Fprintln(e.Stdout, "\n=== affected gate on the done tree")
					originMain, _ := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main")
					gateArgs = deliveryutil.DoneGateArgs(mergedOnto, originMain)
				}
				gateOK, _ := deliveryutil.StreamCommand(ctx, e.RepoRoot, gateEnv, e.Stdout, e.Stderr, "bash", gateArgs...)
				if !gateOK {
					return stateutil.CLIFail("the affected gate fails on the done tree (rolled back); fix and retry done" + deliveryutil.RestackHint(landing.ID))
				}
			}
		}
		if !skipGate && hasCurSurface {
			testedSurface = curSurface
			hasTestedSurface = true
		}
		return nil
	}

	// buildBind builds the done tree on baseRef (origin/main, else main, when empty) and commits the bind with every record
	// (moves, promotion, delivered rows, check.sh rewrite, RecordAndCommit); with gateFirst done's gate runs on the staged
	// tree before the commit, as the direct path always has. On an error it has rolled back.
	buildBind := func(attempt int, baseRef string, gateFirst bool) (*bindState, error) {
		st := &bindState{}
		curRaft := landing
		layerBranch, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
		if err != nil {
			return nil, err
		}
		st.layerBranch = layerBranch

		if baseRef == "" {
			baseRef, _ = guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
			if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main"); ok {
				baseRef = "origin/main"
			} else if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "main"); ok {
				baseRef = "main"
			}
		}
		mergedOnto, _ := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, baseRef)
		st.mergedOnto = mergedOnto

		if gout, sErr, sCode, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--detach", baseRef); serr != nil || sCode != 0 {
			return nil, deliveryutil.GitFailure([]string{"switch", "--detach", baseRef}, sCode, gout, sErr, serr)
		}
		top := topLayer.Name
		mOut, mErr, mCode, merr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--no-ff", "--no-commit", land)
		if merr != nil || mCode != 0 {
			settled, _ := deliveryutil.SettleDoneSpendConflicts(ctx, e)
			if !settled {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
				if layerBranch != "" {
					if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layerBranch); err != nil {
						return nil, err
					}
				}
				return nil, stateutil.CLIFail(deliveryutil.DoneConflict(top, curRaft.ID, strings.TrimSpace(mErr+mOut)))
			}
		}

		// Refresh tracker on the merged tree.
		workTracker, err := store.OpenTracker(e.RepoRoot)
		if err != nil {
			return nil, failWith(st, stateutil.EngineErr(err))
		}
		st.workTracker = workTracker
		allMembers, err := workTracker.Members(curRaft.ID)
		if err != nil {
			return nil, failWith(st, stateutil.EngineErr(err))
		}
		members := make([]store.Item, 0, len(bindIDs))
		for _, m := range allMembers {
			if bindIDSet[m.ID] {
				members = append(members, m)
			}
		}
		st.members = members

		// Promote sequestered acceptance specs.
		st.activeDirByID = make(map[string]string, len(members))
		st.promotedDirByID = make(map[string]string, len(members))
		for _, m := range members {
			st.activeDirByID[m.ID] = m.Dir
			accRel := m.Dir + "/acceptance"
			accAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(accRel))
			entries, rerr := os.ReadDir(accAbs)
			if rerr == nil && len(entries) > 0 {
				destRel := deliveryutil.PromotedDir(workTracker.Registry, m)
				st.promotedDirByID[m.ID] = destRel
				destAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(destRel))
				if mkErr := mkdirTracked(&st.movedDirs, e.RepoRoot, destRel); mkErr != nil {
					return nil, failWith(st, stateutil.EngineErr(mkErr))
				}
				if gout, mvErr, mvCode, mvExecErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "mv", accRel, destRel); mvExecErr != nil || mvCode != 0 {
					return nil, failWith(st, deliveryutil.GitFailure([]string{"mv", accRel, destRel}, mvCode, gout, mvErr, mvExecErr))
				}
				if destEnts, derr := os.ReadDir(destAbs); derr == nil {
					for _, de := range destEnts {
						if strings.HasSuffix(de.Name(), ".spec.luau") {
							st.promoted = append(st.promoted, destRel+"/"+de.Name())
						}
					}
				}
			} else {
				st.promotedDirByID[m.ID] = ""
			}
		}

		st.raftActiveDir = curRaft.Dir
		if !early {
			accRel := curRaft.Dir + "/acceptance"
			accAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(accRel))
			entries, rerr := os.ReadDir(accAbs)
			if rerr == nil && len(entries) > 0 {
				destRel := deliveryutil.PromotedDir(workTracker.Registry, curRaft)
				st.raftPromotedDir = destRel
				destAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(destRel))
				if mkErr := mkdirTracked(&st.movedDirs, e.RepoRoot, destRel); mkErr != nil {
					return nil, failWith(st, stateutil.EngineErr(mkErr))
				}
				if gout, mvErr, mvCode, mvExecErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "mv", accRel, destRel); mvExecErr != nil || mvCode != 0 {
					return nil, failWith(st, deliveryutil.GitFailure([]string{"mv", accRel, destRel}, mvCode, gout, mvErr, mvExecErr))
				}
				hasRaftSpec := false
				hasRaftWatch := false
				if destEnts, derr := os.ReadDir(destAbs); derr == nil {
					for _, de := range destEnts {
						if !de.IsDir() && strings.HasSuffix(de.Name(), ".spec.luau") {
							st.promoted = append(st.promoted, destRel+"/"+de.Name())
							hasRaftSpec = true
						}
						if !de.IsDir() && de.Name() == "watch.txt" {
							hasRaftWatch = true
						}
					}
				}
				if hasRaftSpec && !hasRaftWatch {
					if werr := deliveryutil.WatchCaptureFolder(ctx, e, curRaft.ID, destRel, raftDiff); werr != nil {
						return nil, failWith(st, werr)
					}
				}
			}
		}

		for _, m := range members {
			st.movedDirs = append(st.movedDirs, store.DirFor(m.Kind, store.StateDone, m.ID, m.Root))
		}
		if !early {
			st.movedDirs = append(st.movedDirs, store.DirFor(curRaft.Kind, store.StateDone, curRaft.ID, curRaft.Root))
		}

		st.doneDirs = make(map[string]string, len(members)+1)
		if !early {
			st.doneDirs[curRaft.ID] = store.DirFor(store.KindRaft, store.StateDone, curRaft.ID, curRaft.Root)
		}
		for _, m := range members {
			st.doneDirs[m.ID] = store.DirFor(store.KindIssue, store.StateDone, m.ID, m.Root)
		}

		movedItems := make([]store.Item, 0, len(members)+1)
		for _, m := range members {
			mv, mvErr := moveItem(ctx, e, workTracker, m, store.StateDone)
			if mvErr != nil {
				return nil, failWith(st, mvErr)
			}
			movedItems = append(movedItems, mv)
		}

		detail := stateutil.RaftDetail(curRaft.ID, "")
		for _, item := range movedItems {
			if aerr := stateutil.AppendAndStage(ctx, e.RepoRoot, e.Environ, item.Dir, item.ID, "delivered", actor, detail); aerr != nil {
				return nil, failWith(st, stateutil.CLIFailf("a delivered row could not be written (rolled back): %s", aerr.Error()))
			}
		}

		if !early {
			movedRaft, mvErr := moveItem(ctx, e, workTracker, curRaft, store.StateDone)
			if mvErr != nil {
				return nil, failWith(st, mvErr)
			}
			curRaft = movedRaft
			movedItems = append(movedItems, curRaft)
		}
		st.curRaft = curRaft

		for _, item := range movedItems {
			checkRel := item.Dir + "/check.sh"
			checkAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(checkRel))
			if raw, rerr := os.ReadFile(checkAbs); rerr == nil {
				text := string(raw)
				rewritten := publish.RewriteCheckPaths(text, st.doneDirs)
				if rewritten != text {
					if werr := os.WriteFile(checkAbs, []byte(rewritten), 0o755); werr != nil {
						return nil, failWith(st, stateutil.EngineErr(werr))
					}
					if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "add", checkRel); err != nil {
						return nil, failWith(st, err)
					}
				}
			}
		}

		// f0627: the landing removes the raft's handoff.md, so main never carries one
		handoffRel := curRaft.Dir + "/" + handoff.FileName
		if guardutil.IsFile(filepath.Join(e.RepoRoot, filepath.FromSlash(handoffRel))) {
			if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rm", "-q", "-f", "--", handoffRel); err != nil {
				return nil, failWith(st, err)
			}
			fmt.Fprintf(e.Stdout, "removed %s from the landing: main never carries a handoff\n", handoffRel)
		}

		if gateFirst {
			if gerr := gateOn(st, attempt, mergedOnto); gerr != nil {
				return nil, failWith(st, gerr)
			}
		}

		if staging {
			return st, nil
		}

		if !early {
			if err := removeFocus(e); err != nil {
				return nil, failWith(st, err)
			}
		}
		doneTracePath := curRaft.Dir + "/" + traceName
		if !early {
			doneTracePath = store.DirFor(store.KindRaft, store.StateDone, curRaft.ID, curRaft.Root) + "/" + traceName
		}
		reading := deliveryutil.SessionRunning(e.RepoRoot, envMap, guardutil.AgySession(envMap))
		rows, commitErr := deliveryutil.RecordAndCommit(ctx, e, workTracker, deliveryutil.RecordCommitInput{
			Raft:    curRaft,
			Message: deliveryutil.BindMessage(curRaft.ID, bindIDs, verdict, doneTracePath),
			IsDone:  !early,
			Phase:   "deliver",
			Reading: &reading,
			Carry:   lostRows,
		})
		if commitErr != nil {
			return nil, failWith(st, stateutil.CLIFailf("binding commit failed (rolled back): %s", commitErr.Error()))
		}
		st.rows = rows
		st.bound = true
		return st, nil
	}

	if staging {
		st, err := buildBind(1, "", true)
		if err != nil {
			return err
		}
		if rerr := rollbackOf(st); rerr != nil {
			return rerr
		}
		if curTree == "" || st.mergedOnto == "" {
			return stateutil.CLIFailf("%s: cannot write %s (missing tree hash or base main commit)", landing.ID, stageproof.File)
		}
		stagedRel := landing.Dir + "/" + stageproof.File
		stagedAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(stagedRel))
		content := stageproof.Render(stageproof.Proof{
			Raft: landing.ID,
			Main: st.mergedOnto,
			Tree: curTree,
			Gate: requiredGate,
			When: time.Now().UTC().Format(time.RFC3339),
		})
		if werr := fsx.ReplaceFile(stagedAbs, []byte(content), 0o644); werr != nil {
			return stateutil.EngineErr(werr)
		}
		if gout, aErr, aCode, aExecErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", "--", stagedRel); aExecErr != nil || aCode != 0 {
			return deliveryutil.GitFailure([]string{"add", "--", stagedRel}, aCode, gout, aErr, aExecErr)
		}
		if gout, cErr, cCode, cExecErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "-q", "-m", landing.ID+": stage", "--", stagedRel); cExecErr != nil || cCode != 0 {
			return deliveryutil.GitFailure([]string{"commit", "-q", "-m", landing.ID + ": stage", "--", stagedRel}, cCode, gout, cErr, cExecErr)
		}
		if hasOrigin {
			pOut, pErr, pCode, pExecErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "-q", "origin", "HEAD:refs/heads/"+topLayer.Name)
			if pExecErr != nil || pCode != 0 {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "reset", "--hard", "HEAD~1")
				detail := strings.TrimSpace(pErr + pOut)
				if pExecErr != nil && detail == "" {
					detail = pExecErr.Error()
				}
				return stateutil.CLIFailf("%s: git push origin %s failed after staging (reverted local stage commit): %s. Fix the push issue, then run zn done %s --stage again.", landing.ID, topLayer.Name, detail, landing.ID)
			}
			if headSHA, herr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD"); herr == nil && headSHA != "" {
				deliveryutil.NotePushed(ctx, e, topLayer.Name, headSHA)
			}
		}
		fmt.Fprintf(e.Stdout, "staged %s (%s on %s)\n", landing.ID, curTree[:12], st.mergedOnto[:12])
		return nil
	}

	onTrain := useTrain
	viaTrain := false
	landedBase := ""
	landedSHA := ""
	for attempt := 1; attempt <= deliveryutil.DoneAttempts; attempt++ {
		st, err := buildBind(attempt, "", !onTrain)
		if err != nil {
			return err
		}
		if onTrain {
			out := landOnTrain(ctx, e, trainBinary, trainAsk{Root: mainRoot, Raft: landing.ID, Tip: land, ForkBase: forkBase}, trainHooks{
				bind: func() string { return headOf(ctx, e) },
				verify: func(spec, base string) error {
					if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "checkout", "--quiet", "--detach", spec); err != nil {
						return err
					}
					return gateOn(st, attempt, base)
				},
				rebuild: func(base string) (string, error) {
					carry := st.rows
					if err := rollbackOf(st); err != nil {
						return "", err
					}
					st.bound = false // back on the layer: nothing of this bind is left to undo
					if _, _, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", base+"^{commit}"); cerr != nil || code != 0 {
						if gout, fErr, fCode, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
							return "", deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin"}, fCode, gout, fErr, ferr)
						}
					}
					lostRows = carry
					next, berr := buildBind(attempt, base, false)
					if berr != nil {
						return "", berr // buildBind rolled back what it made
					}
					st = next
					return headOf(ctx, e), nil
				},
				push: func(spec string) (bool, string) {
					_, pErr, pCode, perr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "origin", spec+":refs/heads/main")
					if perr != nil || pCode != 0 {
						why := strings.TrimSpace(pErr)
						if perr != nil {
							why = perr.Error()
						}
						return false, why
					}
					return true, ""
				},
				fetched: func() string {
					_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin")
					now, _ := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main")
					return now
				},
			})
			switch out.kind {
			case trainLanded:
				if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "checkout", "--quiet", "--detach", out.spec); err != nil {
					return err
				}
				landedBase = resolveLandedBase(ctx, e, out.spec, st.mergedOnto)
				landedSHA = out.spec
				raft = &st.curRaft
				viaTrain = true
			case trainFailed:
				if !st.bound && out.err != nil {
					return out.err // a rebuild that failed has rolled back already
				}
				if rerr := rollbackOf(st); rerr != nil {
					return rerr
				}
				if out.err != nil {
					return out.err
				}
				return stateutil.CLIFail(out.why)
			case trainUnavailable:
				// no train answered and nothing was queued: the direct path from the committed bind, its gate on it, then the push
				fmt.Fprintf(e.Stdout, "train: %s; landing directly\n", out.why)
				onTrain = false
				if gerr := gateOn(st, attempt, st.mergedOnto); gerr != nil {
					return failWith(st, gerr)
				}
			case trainLost:
				// the daemon went away with nothing of this raft pushed: only this process pushes, so the direct path is safe
				fmt.Fprintf(e.Stdout, "train: %s; landing directly\n", out.why)
				onTrain = false
				lostRows = st.rows
				if rerr := rollbackOf(st); rerr != nil {
					return rerr
				}
				continue
			}
			if viaTrain {
				break
			}
		}
		attemptRows := st.rows
		mergedOnto := st.mergedOnto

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
					if rerr := rollbackOf(st); rerr != nil {
						return rerr
					}
					next := deliveryutil.DoneRetry(now != mergedOnto, attempt, true)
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
						return stateutil.CLIFail(deliveryutil.DoneLost(landing.ID, nil))
					case "moved":
						return stateutil.CLIFail(deliveryutil.DoneMoved(landing.ID))
					default:
						return stateutil.CLIFailf("could not push the binding commit to main (rolled back): %s", strings.TrimSpace(pErr))
					}
				}
			}
		}
		landedBase = st.mergedOnto
		landedSHA = headOf(ctx, e)
		raft = &st.curRaft
		break
	}

	obsTracker := tracker
	if freshTracker, terr := store.OpenTracker(e.RepoRoot); terr == nil {
		obsTracker = freshTracker
	}
	obsStdout := ""
	obsPRSection := ""
	if obsReport, obsErr := deliveryutil.RunObsolescenceSweep(ctx, e, obsTracker, *raft, bindIDs, landedBase, landedSHA); obsErr != nil {
		fmt.Fprintf(e.Stderr, "warning: obsolescence sweep failed: %v\n", obsErr)
	} else {
		obsStdout = obsolescence.FormatStdout(obsReport)
		obsPRSection = obsolescence.FormatPRSection(obsReport)
	}

	reconcile := func() {
		if hasOrigin && deliveryutil.OnGitHub(ctx, e.RepoRoot, e.Environ) {
			remoteURL, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "config", "--get", "remote.origin.url")
			layerNames := make([]string, 0, len(layers)+1)
			for _, layer := range layers {
				layerNames = append(layerNames, layer.Name)
			}
			if early {
				lastID := bindIssues[len(bindIssues)-1].ID
				for i, iss := range issues {
					if iss.ID == lastID && i+1 < len(issues) {
						if nxt, ok := byIssue[issues[i+1].ID]; ok {
							layerNames = append(layerNames, nxt.Name)
						}
						break
					}
				}
			}
			report := ReconcilePRs(ctx, strings.TrimSpace(remoteURL), layerNames, func(callCtx context.Context, ghArgs ...string) (string, string, int, error) {
				return deliveryutil.CaptureCommand(callCtx, e.RepoRoot, e.Environ, "gh", ghArgs...)
			})
			for _, w := range report.Warnings {
				fmt.Fprintln(e.Stderr, w)
			}
			deliveryutil.RefreshPRBodies(ctx, e, tracker, *raft)
			if obsPRSection != "" {
				deliveryutil.UpdateObsolescencePR(ctx, e, topLayer.Name, obsPRSection)
			}
			deliveryutil.CloseDoneDraftPRs(ctx, e, obsTracker, raft.ID, bindIDs, early)
		}
	}
	zeroDigest := ""
	if !staging && raftMode == "auto" && !readyRec.Lands && totalGuesses == 0 && totalRework == 0 && !anyApprovalRow {
		zeroDigest = trackerfmt.FormatZeroApprovalDigest(trackerfmt.ZeroApprovalDigest{
			Raft:    raft.ID,
			Mode:    raftMode,
			Risk:    highestRisk,
			Verdict: verdict,
			Guesses: 0,
			Rework:  0,
			Members: digestMembers,
		})
	}
	landNote := ""
	if early {
		landNote = fmt.Sprintf("through %s", bindIDs[len(bindIDs)-1])
	}
	if waitingBlocker != "" && early {
		landNote = fmt.Sprintf("through %s: %s waits for zn approve %s", bindIDs[len(bindIDs)-1], waitingBlocker, waitingBlocker)
	}
	if hasLegacyDeferred {
		fmt.Fprintln(e.Stdout, "deferred is legacy (c0394): answer dropped or added")
	}
	if viaTrain {
		// the train gave the next slot its push when it accepted this landing: the pull requests are reconciled after it,
		// off the landing path
		if obsStdout != "" {
			fmt.Fprint(e.Stdout, obsStdout)
		}
		if zeroDigest != "" {
			fmt.Fprintln(e.Stdout, zeroDigest)
		}
		if err := afterLanding(ctx, e, tracker, *raft, true, early, landNote); err != nil {
			return err
		}
		reconcile()
		return nil
	}
	reconcile()
	if obsStdout != "" {
		fmt.Fprint(e.Stdout, obsStdout)
	}
	if zeroDigest != "" {
		fmt.Fprintln(e.Stdout, zeroDigest)
	}
	return afterLanding(ctx, e, tracker, *raft, true, early, landNote)
}

// bindState is one bind `zn done` built: what its rollback, its gate and its records need.
type bindState struct {
	curRaft         store.Item
	workTracker     *store.Tracker
	members         []store.Item
	promoted        []string
	activeDirByID   map[string]string
	promotedDirByID map[string]string
	raftActiveDir   string
	raftPromotedDir string
	doneDirs        map[string]string
	movedDirs       []string
	mergedOnto      string
	layerBranch     string
	rows            map[string][]model.SpendRow
	bound           bool
}

// removeFocus removes the checkout's focus file.
func removeFocus(e guardutil.Env) error {
	focusAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(deliveryutil.FocusFile))
	if guardutil.IsFile(focusAbs) {
		if err := os.Remove(focusAbs); err != nil {
			return stateutil.EngineErr(err)
		}
	}
	return nil
}

// headOf is HEAD's commit, "" when it cannot be read.
func headOf(ctx context.Context, e guardutil.Env) string {
	h, _ := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
	return h
}

// afterLanding is what follows a landing: main moved to HEAD in this checkout when it can be (moveMain), else the main
// checkout fast-forwarded and its stale folders swept; the landed event, the unit released and `landed R`, with note
// after it when not empty.
func afterLanding(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raft store.Item, moveMain, early bool, note string) error {
	moved := false
	if moveMain {
		if _, _, bfCode, bfErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "-f", "main", "HEAD"); bfErr == nil && bfCode == 0 {
			if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", "main"); err != nil {
				return err
			}
			moved = true
		}
	}
	refreshEnv := e
	if !moved {
		root, rerr := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
		if rerr == nil && root != "" {
			mainEnv := e
			mainEnv.RepoRoot = root
			words, perr := deliveryutil.PullMain(ctx, mainEnv)
			if perr != nil {
				return perr
			}
			if words != "" {
				fmt.Fprintf(e.Stderr, "landed on origin/main, but pulling the main checkout failed: %s\n", words)
			} else {
				refreshEnv.RepoRoot = root
			}
		}
	}

	emitter := deliveryutil.DefaultEmitter()
	landedFields := map[string]any{"raft": raft.ID}
	if p, ok := tracker.Registry.ProjectOf(raft.Root); ok && p.Name != "" {
		landedFields["project"] = p.Name
	}
	emitter.Emit(ctx, e, "landed", landedFields)
	if !early {
		emitter.ReleaseUnit(ctx, e, raft.ID, "done")
	}
	if note != "" {
		fmt.Fprintf(e.Stdout, "landed %s (%s)\n", raft.ID, note)
	} else {
		fmt.Fprintf(e.Stdout, "landed %s\n", raft.ID)
	}
	tributarydesc.TriggerAsync(ctx, refreshEnv, tributarydesc.TargetsForRaft(refreshEnv.RepoRoot, tracker, raft))
	return nil
}

// mkdirTracked records non-existent destRel and its parent directory (child before parent, deduplicated)
// before creating the parent directory for git mv, so rollbackOf removes any empty dirs it introduced.
func mkdirTracked(moved *[]string, repoRoot, destRel string) error {
	appendUnique := func(rel string) {
		for _, existing := range *moved {
			if existing == rel {
				return
			}
		}
		*moved = append(*moved, rel)
	}
	parentRel := path.Dir(destRel)
	for _, rel := range []string{destRel, parentRel} {
		if rel == "." || rel == "/" || rel == "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(repoRoot, filepath.FromSlash(rel))); os.IsNotExist(err) {
			appendUnique(rel)
		}
	}
	return os.MkdirAll(filepath.Join(repoRoot, filepath.FromSlash(parentRel)), 0o755)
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

func checkFrontierFloor(raftID string, reviewModels, frontier []string) error {
	if ok, prob := guardutil.CheckFrontier(reviewModels, frontier); !ok {
		return fmt.Errorf("%s: %s; run zn dispatch zz-review %s --mode final --frontier", raftID, prob, raftID)
	}
	return nil
}

func enforceFrontierFloor(ctx context.Context, e guardutil.Env, raft store.Item, bindIssues []store.Item, minRound int) error {
	ref := guardutil.MainRef(ctx, e.RepoRoot, e.Environ)
	read := func(rel string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", ref+":"+rel)
		return out, err == nil && code == 0
	}
	layers, err := guardutil.WalkLayersAt(raft.Dir, read, nil)
	if err != nil {
		return err
	}
	frontier := guardutil.FrontierOf(layers)
	if len(frontier) == 0 {
		return nil
	}
	var allRows []spendutil.Row
	owners := append([]store.Item{raft}, bindIssues...)
	for _, owner := range owners {
		dir := filepath.Join(e.RepoRoot, filepath.FromSlash(owner.Dir))
		lifeCut := spendutil.ItemLifeCut(filepath.Join(e.RepoRoot, filepath.FromSlash(owner.Doc)))
		rows, rerr := spendutil.RowsForItem(ctx, e.RepoRoot, e.Environ, owner.ID, dir, lifeCut, false)
		if rerr != nil {
			continue
		}
		allRows = append(allRows, rows...)
	}
	reviewModels := spendutil.CompletedReviewModels(allRows, "final-review", raft.ID, minRound)
	return checkFrontierFloor(raft.ID, reviewModels, frontier)
}
