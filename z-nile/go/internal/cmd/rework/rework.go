// Package rework implements the tracker CLI `rework` command (human-terminal owner rework publishing).
package rework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/store"
)

const reworkUsage = `usage: rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons`

var (
	reworkOptAllowed = map[string]bool{
		"--stage":   true,
		"--guess":   true,
		"--note":    true,
		"--lesson":  true,
		"--ask":     true,
		"--into":    true,
		"--lessons": true,
		"--help":    true,
	}
	reworkValuedFlags = map[string]bool{
		"--stage":   true,
		"--guess":   true,
		"--note":    true,
		"--lesson":  true,
		"--ask":     true,
		"--into":    true,
		"--lessons": false,
		"--help":    false,
	}
	reworkGuessRe = regexp.MustCompile(`^G[1-9]\d*$`)
	reworkRunRe   = regexp.MustCompile(`^\d{8}T\d{6}Z-[0-9a-fA-F]{4}$`)
)

// ValidApproveRun reports whether run matches the YYYYMMDDTHHMMSSZ-xxxx walkthrough run ID grammar.
func ValidApproveRun(run string) bool {
	return reworkRunRe.MatchString(run)
}

// RefuseAgentFor enforces approvewalk.refuseAgentFor: refuses ZN_DISPATCH, ZN_APPROVE_SESSION, agent markers, or non-TTY stdin.
func RefuseAgentFor(env guardutil.Env, cmdName, what, hint string) error {
	lead := ""
	if what != "" {
		lead = what + ": "
	}
	if cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" {
		return stateutil.CLIFailf("%s%s is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.", lead, cmdName, hint)
	}
	if session := cli.EnvLookup(env.Environ, "ZN_APPROVE_SESSION"); session != "" {
		return stateutil.CLIFailf("%s%s is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a %s. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply %s in a terminal.", lead, cmdName, cmdName, session)
	}
	if marker := stateutil.FirstSetEnv(env.Environ, stateutil.AgentMarkers); marker != "" {
		return stateutil.CLIFailf("%s%s is refused inside an agent session (%s is set): only the person records a %s, in their own terminal. If this is your own terminal, open a new one that no agent CLI started.", lead, cmdName, marker, cmdName)
	}
	if !env.IsTTY() {
		return stateutil.CLIFailf("%s%s is refused without a terminal on stdin. Run %s yourself, in a terminal.", lead, cmdName, hint)
	}
	return nil
}

// originBlobs is the set of file paths in a git ls-tree -r -z listing (submodules and trees aside).
func originBlobs(listing string) map[string]bool {
	out := make(map[string]bool)
	for _, rec := range strings.Split(listing, "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		if !ok || path == "" {
			continue
		}
		if fields := strings.Fields(meta); len(fields) == 3 && fields[1] == "blob" {
			out[path] = true
		}
	}
	return out
}

// Run executes `zn rework ...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, reworkValuedFlags)
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "rework", err)
	}
	return 0
}

func firstTrimmed(opts map[string][]string, key string) string {
	vals := opts[key]
	if len(vals) == 0 {
		return ""
	}
	return strings.TrimSpace(vals[0])
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	for _, k := range guardutil.SortedKeys(opts) {
		if !reworkOptAllowed[k] {
			return stateutil.CLIFailf("%s (unknown option %s)", reworkUsage, k)
		}
	}
	if len(opts["--help"]) > 0 {
		fmt.Fprintln(e.Stdout, reworkUsage)
		return nil
	}
	if len(opts["--lessons"]) > 0 {
		return stateutil.CLIFail("rework: --lessons is not built yet (f0423)")
	}
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	hint := `./zn rework <issue-id> --stage idea|design|code --note "..."`
	if id != "" {
		hint = fmt.Sprintf(`./zn rework %s --stage idea|design|code --note "..."`, id)
	}
	if err := RefuseAgentFor(e, "rework", id, hint); err != nil {
		return err
	}
	if len(pos) != 1 || !store.IsIssueID(id) {
		return stateutil.CLIFail(reworkUsage)
	}

	stage := firstTrimmed(opts, "--stage")
	if stage != "idea" && stage != "design" && stage != "code" {
		return stateutil.CLIFailf(`%s: --stage must be idea, design, or code (got %q)`, id, stage)
	}
	note := firstTrimmed(opts, "--note")
	if note == "" {
		return stateutil.CLIFailf("%s: --note must be non-empty", id)
	}
	guess := firstTrimmed(opts, "--guess")
	if guess == "" {
		guess = "none"
	}
	if guess != "none" && !reworkGuessRe.MatchString(guess) {
		return stateutil.CLIFailf(`%s: --guess must be G<n> or none (got %q)`, id, guess)
	}
	lesson := firstTrimmed(opts, "--lesson")
	ask := firstTrimmed(opts, "--ask")
	into := firstTrimmed(opts, "--into")
	if (lesson != "") != (ask != "") {
		return stateutil.CLIFailf("%s: --lesson and --ask must be given together", id)
	}
	if ask != "" && !strings.Contains(ask, "?") {
		return stateutil.CLIFailf("%s: --ask must contain a question mark (?)", id)
	}
	if into != "" && lesson == "" {
		return stateutil.CLIFailf("%s: --into requires --lesson and --ask", id)
	}
	walkRun := cli.EnvLookup(e.Environ, "ZN_APPROVE_RUN")
	if walkRun != "" && !ValidApproveRun(walkRun) {
		return stateutil.CLIFailf("%s: ZN_APPROVE_RUN is not a run id (YYYYMMDDTHHMMSSZ-xxxx)", id)
	}
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("rework needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	}

	_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "-q", "origin")
	reg, regErr := projects.AtEnv(ctx, e.RepoRoot, e.Environ, "origin/main")
	if regErr != nil {
		return stateutil.CLIFailf("%s: cannot read projects at origin/main: %s", id, regErr.Error())
	}
	roots := reg.Roots()

	// One ls-tree of every folder the issue may live in, under every root, and one batched read of its document and
	// guesses.md: the git processes do not grow with the roots or the issue's files (f0618 §4.2).
	states := []store.State{store.StateActive, store.StateBacklog, store.StateDone}
	listArgs := make([]string, 0, 6+len(roots)*len(states))
	listArgs = append(listArgs, "ls-tree", "-r", "-z", "--full-tree", "origin/main", "--")
	for _, r := range roots {
		for _, st := range states {
			listArgs = append(listArgs, store.DirFor(store.KindIssue, st, id, r)+"/")
		}
	}
	onOrigin := map[string]bool{}
	if len(roots) > 0 { // with no pathspec ls-tree would list the whole tree
		listOut, listErr, listCode, lerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, listArgs...)
		if lerr != nil || listCode != 0 {
			return stateutil.EngineErr(fmt.Errorf("git ls-tree origin/main: %s", strings.TrimSpace(listErr)))
		}
		onOrigin = originBlobs(listOut)
	}
	itemDir := ""
	itemRoot := ""
	var itemState store.State
	for _, r := range roots {
		for _, st := range states {
			d := store.DirFor(store.KindIssue, st, id, r)
			if onOrigin[fmt.Sprintf("%s/%s.md", d, id)] {
				itemDir, itemRoot, itemState = d, r, st
				break
			}
		}
		if itemDir != "" {
			break
		}
	}
	if itemDir == "" || itemRoot == "" {
		return stateutil.CLIFailf("%s is not an issue on origin/main", id)
	}
	if itemState == store.StateDone {
		return stateutil.CLIFailf("%s is done on origin/main: cannot rework a done issue", id)
	}
	docPath := fmt.Sprintf("%s/%s.md", itemDir, id)
	guessPath := itemDir + "/" + query.GuessesFile
	want := []string{docPath}
	if onOrigin[guessPath] {
		want = append(want, guessPath)
	}
	originFiles, rerr := gitx.BatchReadEnv(ctx, e.RepoRoot, e.Environ, "origin/main", want)
	if rerr != nil {
		return stateutil.EngineErr(fmt.Errorf("git cat-file --batch origin/main:%s: %w", docPath, rerr))
	}
	originDocBytes, ok := originFiles[docPath]
	if !ok {
		return stateutil.EngineErr(fmt.Errorf("git cat-file --batch origin/main:%s: missing", docPath))
	}
	originDoc := string(originDocBytes)
	if stateutil.ClosedDoc(originDoc) {
		return stateutil.CLIFailf("%s is closed (won't do) on origin/main: cannot rework a closed issue", id)
	}
	originFront := cli.LenientFront(originDoc)
	raftID := originFront["raft"]

	originGuessText := ""
	hasOriginGuess := false
	if og, ok := originFiles[guessPath]; ok {
		originGuessText = string(og)
		hasOriginGuess = true
	}
	layerGuessText := ""
	hasLayerGuess := false
	layerAppWhen := ""
	topLayerName := ""
	if itemState == store.StateActive && raftID != "" {
		layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raftID)
		if len(layers) > 0 {
			topLayer := layers[len(layers)-1]
			topLayerName = topLayer.Name
			if tip, ok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, topLayer); ok && tip != "" {
				// the layer's guesses.md and approval.md in one batched read; a layer whose files cannot be read has neither
				if layerFiles, lerr := gitx.BatchReadEnv(ctx, e.RepoRoot, e.Environ, tip, []string{guessPath, itemDir + "/" + query.ApprovalFile}); lerr == nil {
					if lg, ok := layerFiles[guessPath]; ok {
						layerGuessText = string(lg)
						hasLayerGuess = true
					}
					if la, ok := layerFiles[itemDir+"/"+query.ApprovalFile]; ok {
						layerAppWhen = stateutil.LastApprovalWhen(string(la))
					}
				}
			}
		}
	}
	if guess != "none" {
		if !(stateutil.GuessesHas(originGuessText, hasOriginGuess, guess) || stateutil.GuessesHas(layerGuessText, hasLayerGuess, guess)) {
			return stateutil.CLIFailf("%s: guess %s is not in guesses.md", id, guess)
		}
	}
	layerOnlyGuess := guess != "none" && !stateutil.GuessesHas(originGuessText, hasOriginGuess, guess)

	codeRejected := ""
	if stage == "code" {
		if itemState != store.StateActive || raftID == "" {
			return stateutil.CLIFailf("%s: code rework requires an active issue with a finished layer", id)
		}
		pid, _, perr := guardutil.FinishPatchID(ctx, e.RepoRoot, e.Environ, raftID, id, nil)
		if perr != nil || pid == "" {
			return stateutil.CLIFailf("%s: has no finished layer in %s (run ./zn finish %s first, or rework at design/idea stage)", id, raftID, id)
		}
		codeRejected = "patch " + pid
	} else if itemState == store.StateActive {
		if raftID == "" {
			return stateutil.CLIFailf("%s is active on origin/main with no raft: stop it first", id)
		}
		inMain, merr := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ)
		if merr != nil || !inMain {
			return stateutil.CLIFailf("%s is active in %s: run ./zn rework %s --stage %s from the main checkout, or run ./zn stop %s first", id, raftID, id, stage, raftID)
		}
		if serr := stateutil.StopActiveRaft(ctx, e, raftID); serr != nil {
			return serr
		}
		if layerOnlyGuess && topLayerName != "" {
			slug := originFront["slug"]
			if slug == "" {
				slug = id
			}
			fmt.Fprintf(e.Stdout, "Note: %s was recorded on layer branch %s; carry %s into guesses.md during prep-%s.\n", guess, topLayerName, guess, slug)
		}
	}

	chosenN := 0
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}
	busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
	var reanchorDoc string
	var reanchorOld statebus.StatusRecord
	var needReanchor bool
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		reanchorDoc = ""
		needReanchor = false
		doc := stateutil.DocPath(snap.Paths, id)
		if doc == "" {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		curDoc, exists, rerr := snap.Read(doc)
		if rerr != nil || !exists {
			return nil, fmt.Errorf("%s is not on origin/main", id)
		}
		stNow := stateutil.StateOfPath(doc)
		if stNow == store.StateDone {
			return nil, fmt.Errorf("%s is done on origin/main: cannot rework a done issue", id)
		}
		if stateutil.ClosedDoc(curDoc) {
			return nil, fmt.Errorf("%s is closed (won't do) on origin/main: cannot rework a closed issue", id)
		}
		if stage == "code" && stNow != store.StateActive {
			return nil, fmt.Errorf("%s is %s on origin/main: code rework requires an active issue", id, stNow)
		}
		if stage != "code" && stNow != store.StateBacklog {
			return nil, fmt.Errorf("%s is %s on origin/main: %s rework requires a backlog issue", id, stNow, stage)
		}
		curDir := doc[:len(doc)-len(id)-4]
		existingRw, hasRw, _ := snap.Read(curDir + "/" + stateutil.ReworkFile)
		existingApp, _, _ := snap.Read(curDir + "/" + query.ApprovalFile)
		afterWhen := stateutil.LastApprovalWhen(existingApp)
		if layerAppWhen != "" && (afterWhen == "" || layerAppWhen > afterWhen) {
			afterWhen = layerAppWhen
		}
		if hasRw && existingRw != "" {
			prev, perr := stateutil.ParseRework(existingRw)
			if perr != nil {
				return nil, fmt.Errorf("%s: %s does not parse: %s", id, stateutil.ReworkFile, perr.Error())
			}
			if len(prev) > 0 {
				lastRw := prev[len(prev)-1].When
				if afterWhen == "" || lastRw > afterWhen {
					afterWhen = lastRw
				}
			}
		}
		rejected := codeRejected
		if rejected == "" {
			parts, perr := stateutil.TreeParts(ctx, e.RepoRoot, e.Environ, id, curDir, snap.Paths, snap.Read)
			if perr != nil || parts == nil {
				return nil, fmt.Errorf("%s: cannot build contract hash on origin/main", id)
			}
			rejected = query.HashContract(parts)
		}
		when := stateutil.AfterISO(time.Now().UTC().Format("2006-01-02T15:04:05Z"), afterWhen)
		newRw, n, aerr := stateutil.AppendRework(existingRw, stateutil.NewReworkEntry{
			Stage:    stage,
			When:     when,
			Guess:    guess,
			Rejected: rejected,
			Owner:    note,
			Lesson:   lesson,
			Ask:      ask,
			Into:     into,
			Run:      walkRun,
		})
		if aerr != nil {
			return nil, fmt.Errorf("%s: %s", id, aerr.Error())
		}
		chosenN = n
		changes := []publish.Change{
			{Path: curDir + "/" + stateutil.ReworkFile, Content: newRw},
		}
		if stage == "idea" || stage == "design" {
			fm := cli.LenientFront(curDoc)
			updated, werr := stateutil.WithFront(curDoc, "design", "draft")
			if werr != nil {
				return nil, werr
			}
			preBlob := stateutil.OriginBlobSHA(ctx, e.RepoRoot, e.Environ, doc)
			eff, _, overlaid := stateutil.EffectiveStatusOverlayFor(fm, "backlog", preBlob, busRecs, id)
			if overlaid && eff == "preparing" {
				reanchorDoc = doc
				reanchorOld = busRecs[id]
				needReanchor = true
			} else if eff != "preparing" {
				stamp, serr := cli.CryptoStamp("new")
				if serr != nil {
					return nil, serr
				}
				updated, werr = stateutil.WithFront(updated, "status", stamp)
				if werr != nil {
					return nil, werr
				}
			}
			changes = append(changes, publish.Change{Path: doc, Content: updated})
		}
		return changes, nil
	}
	res, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: rework %s %s W%d", id, stage, chosenN)
	}, publish.Options{
		Guard: stateutil.GuardOptions(nil),
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFail(perr.Error())
	}
	if needReanchor && reanchorDoc != "" && res.SHA != "" {
		if newBlobOut, _, bcode, berr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "--quiet", res.SHA+":"+reanchorDoc); berr == nil && bcode == 0 {
			newBlob := strings.TrimSpace(newBlobOut)
			if newBlob != "" {
				bus := stateutil.NewBus(e)
				_, _ = bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
					next := make(map[string]statebus.StatusRecord, len(cur)+1)
					for k, v := range cur {
						next[k] = v
					}
					rec := reanchorOld
					if existing, ok := cur[id]; ok {
						rec = existing
					}
					rec.BaseDocBlob = newBlob
					rec.UpdatedAt = float64(time.Now().UnixMilli()) / 1000.0
					next[id] = rec
					return next, fmt.Sprintf("tracker: rework %s re-anchor preparing claim", id), nil
				})
			}
		}
	}
	if inMain, merr := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ); merr == nil && inMain {
		_, _ = stateutil.PullMain(ctx, e)
	}
	if itemState == store.StateActive && raftID != "" {
		tr, _ := store.OpenTracker(e.RepoRoot)
		detail := fmt.Sprintf("rework W%d (%s) on %s in %s", chosenN, stage, id, raftID)
		held, herr := stateutil.PropagateStackHold(ctx, e, tr, raftID, statebus.HoldCauseRework, detail)
		if herr != nil {
			fmt.Fprintf(e.Stderr, "warning: could not record stack hold on refs/zn/state/stack-hold for %s: %v (live derived holds still apply)\n", raftID, herr)
		} else {
			for _, u := range held {
				fmt.Fprintf(e.Stdout, "held %s in inbox (stacked on %s: rework W%d (%s) on %s)\n", u, raftID, chosenN, stage, id)
			}
		}
	}
	fmt.Fprintf(e.Stdout, "reworked %s at %s stage (W%d)\n", id, stage, chosenN)
	return nil
}
