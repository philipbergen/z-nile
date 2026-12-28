// Package rework implements the tracker CLI `rework` command (human-terminal owner rework publishing).
package rework

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"znile/internal/agentenv"
	"znile/internal/cmd/board"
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

type ownerExitError struct {
	code int
	msg  string
}

func (e ownerExitError) Error() string { return e.msg }

func ownerErr(code int, format string, args ...any) error {
	return ownerExitError{code: code, msg: fmt.Sprintf(format, args...)}
}

var (
	reworkOptAllowed = map[string]bool{
		"--stage":       true,
		"--guess":       true,
		"--note":        true,
		"--note-stdin":  true,
		"--hash":        true,
		"--owner-apply": true,
		"--lesson":      true,
		"--ask":         true,
		"--into":        true,
		"--lessons":     true,
		"--help":        true,
	}
	reworkValuedFlags = map[string]bool{
		"--stage":       true,
		"--guess":       true,
		"--note":        true,
		"--note-stdin":  false,
		"--hash":        true,
		"--owner-apply": false,
		"--lesson":      true,
		"--ask":         true,
		"--into":        true,
		"--lessons":     false,
		"--help":        false,
	}
	reworkGuessRe = regexp.MustCompile(`^G[1-9]\d*$`)
	reworkRunRe   = regexp.MustCompile(`^\d{8}T\d{6}Z-[0-9a-fA-F]{4}$`)
	reworkHex64Re = regexp.MustCompile(`^[0-9a-f]{64}$`)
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
		return stateutil.CLIFailf("%s%s is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a %s. Write rulings with zn approve --ruling, then ask the person to run zn approve --apply %s in a terminal.", lead, cmdName, cmdName, session)
	}
	if marker := agentenv.FirstSet(func(k string) string { return cli.EnvLookup(env.Environ, k) }, agentenv.Markers); marker != "" {
		return stateutil.CLIFailf("%s%s is refused inside an agent session (%s is set): only the person records a %s, in their own terminal. If this is your own terminal, open a new one that no agent CLI started.", lead, cmdName, marker, cmdName)
	}
	if !env.IsTTY() {
		return stateutil.CLIFailf("%s%s is refused without a terminal on stdin. Run %s yourself, in a terminal.", lead, cmdName, hint)
	}
	return nil
}

func refuseOwnerAgent(env guardutil.Env, what, hint string) error {
	lead := ""
	if what != "" {
		lead = what + ": "
	}
	if cli.EnvLookup(env.Environ, "ZN_DISPATCH") != "" {
		return ownerErr(3, "%srework is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.", lead, hint)
	}
	if session := cli.EnvLookup(env.Environ, "ZN_APPROVE_SESSION"); session != "" {
		return ownerErr(3, "%srework is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a rework.", lead)
	}
	if marker := agentenv.FirstSet(func(k string) string { return cli.EnvLookup(env.Environ, k) }, agentenv.Markers); marker != "" {
		return ownerErr(3, "%srework is refused inside an agent session (%s is set): only the person records a rework.", lead, marker)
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

// Options lets callers wire acyclic post-rework hooks without creating import cycles.
type Options struct {
	RefreshApprovals func(context.Context, guardutil.Env, string) (bool, error)
}

// Run executes `zn rework ...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	return RunWithOptions(ctx, env, args, Options{})
}

// RunWithOptions executes `zn rework ...` with optional callbacks.
func RunWithOptions(ctx context.Context, env guardutil.Env, args []string, rOpts Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, reworkValuedFlags)
	if err := run(ctx, e, pos, opts, rOpts); err != nil {
		var oe ownerExitError
		if errors.As(err, &oe) {
			if oe.msg != "" {
				fmt.Fprintln(e.Stderr, oe.msg)
			}
			return oe.code
		}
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

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string, rOpts Options) error {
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
		return runLessons(ctx, e, pos, opts)
	}
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	hint := `zn rework <issue-id> --stage idea|design|code --note "..."`
	if id != "" {
		hint = fmt.Sprintf(`zn rework %s --stage idea|design|code --note "..."`, id)
	}
	ownerApply := len(opts["--owner-apply"]) > 0
	noteStdin := len(opts["--note-stdin"]) > 0
	wantHash := firstTrimmed(opts, "--hash")
	if ownerApply {
		if err := refuseOwnerAgent(e, id, hint); err != nil {
			return err
		}
		if len(pos) != 1 || !store.IsIssueID(id) {
			return ownerErr(2, "%s", reworkUsage)
		}
		if !reworkHex64Re.MatchString(wantHash) {
			return ownerErr(2, "%s: --owner-apply requires a 64-hex --hash", id)
		}
	} else {
		if err := RefuseAgentFor(e, "rework", id, hint); err != nil {
			return err
		}
		if len(pos) != 1 || !store.IsIssueID(id) {
			return stateutil.CLIFail(reworkUsage)
		}
	}

	stage := firstTrimmed(opts, "--stage")
	if stage != "idea" && stage != "design" && stage != "code" {
		if ownerApply {
			return ownerErr(2, `%s: --stage must be idea, design, or code (got %q)`, id, stage)
		}
		return stateutil.CLIFailf(`%s: --stage must be idea, design, or code (got %q)`, id, stage)
	}
	note := firstTrimmed(opts, "--note")
	if noteStdin {
		raw, rerr := io.ReadAll(io.LimitReader(e.Stdin, 64<<10))
		if rerr != nil {
			if ownerApply {
				return ownerErr(2, "%s: cannot read --note-stdin: %s", id, rerr)
			}
			return stateutil.CLIFailf("%s: cannot read --note-stdin: %s", id, rerr)
		}
		note = strings.TrimSpace(string(raw))
	}
	if note == "" {
		if ownerApply {
			return ownerErr(2, "%s: --note must be non-empty", id)
		}
		return stateutil.CLIFailf("%s: --note must be non-empty", id)
	}
	guess := firstTrimmed(opts, "--guess")
	if guess == "" {
		guess = "none"
	}
	if guess != "none" && !reworkGuessRe.MatchString(guess) {
		if ownerApply {
			return ownerErr(2, `%s: --guess must be G<n> or none (got %q)`, id, guess)
		}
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
		if ownerApply {
			return ownerErr(3, "%s is not an issue on origin/main", id)
		}
		return stateutil.CLIFailf("%s is not an issue on origin/main", id)
	}
	if itemState == store.StateDone {
		if ownerApply {
			return ownerErr(3, "%s is done on origin/main: cannot rework a done issue", id)
		}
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
		if ownerApply {
			return ownerErr(3, "%s is closed (won't do) on origin/main: cannot rework a closed issue", id)
		}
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
	prepGuessText := ""
	hasPrepGuess := false
	slug := originFront["slug"]
	if itemState == store.StateActive && raftID != "" {
		layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raftID)
		if topLayer, okTop := guardutil.OrderedTopLayer(ctx, e.RepoRoot, e.Environ, nil, raftID, layers); okTop {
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
	} else if itemState == store.StateBacklog && slug != "" {
		mainRoot := mainCheckoutRoot(ctx, e)
		if prepWt, _, it, ok := resolveReadyPrepWorktree(mainRoot, id, slug); ok {
			if raw, rerr := os.ReadFile(filepath.Join(prepWt, filepath.FromSlash(it.Dir), query.GuessesFile)); rerr == nil {
				prepGuessText = string(raw)
				hasPrepGuess = true
			}
		}
	}
	if guess != "none" {
		if !(stateutil.GuessesHas(originGuessText, hasOriginGuess, guess) ||
			stateutil.GuessesHas(layerGuessText, hasLayerGuess, guess) ||
			stateutil.GuessesHas(prepGuessText, hasPrepGuess, guess)) {
			if ownerApply {
				return ownerErr(3, "%s: guess %s is not in guesses.md", id, guess)
			}
			return stateutil.CLIFailf("%s: guess %s is not in guesses.md", id, guess)
		}
	}
	layerOnlyGuess := guess != "none" && !stateutil.GuessesHas(originGuessText, hasOriginGuess, guess) && stateutil.GuessesHas(layerGuessText, hasLayerGuess, guess)
	prepOnlyGuess := guess != "none" && !stateutil.GuessesHas(originGuessText, hasOriginGuess, guess) && !stateutil.GuessesHas(layerGuessText, hasLayerGuess, guess) && stateutil.GuessesHas(prepGuessText, hasPrepGuess, guess)

	// Verify live contract hash (active layer, prep-<slug>, or origin/main) BEFORE any stop or mutation.
	matchedOrigin := false
	if ownerApply && wantHash != "" {
		liveHash, place := resolveOwnerLiveHash(ctx, e, reg, id, itemDir, itemState, raftID, originFront["slug"])
		if liveHash == "" {
			return ownerErr(3, "%s: cannot build contract hash", id)
		}
		if liveHash != wantHash {
			return ownerErr(3, "%s: hash mismatch (expected %s, current %s)", id, wantHash, liveHash)
		}
		matchedOrigin = place == "origin"
	}

	codeRejected := ""
	if stage == "code" {
		if itemState != store.StateActive || raftID == "" {
			if ownerApply {
				return ownerErr(3, "%s: code rework requires an active issue with a finished layer", id)
			}
			return stateutil.CLIFailf("%s: code rework requires an active issue with a finished layer", id)
		}
		pid, _, perr := guardutil.FinishPatchID(ctx, e.RepoRoot, e.Environ, raftID, id, nil)
		if perr != nil || pid == "" {
			if ownerApply {
				return ownerErr(3, "%s: has no finished layer in %s (run zn finish %s first, or rework at design/idea stage)", id, raftID, id)
			}
			return stateutil.CLIFailf("%s: has no finished layer in %s (run zn finish %s first, or rework at design/idea stage)", id, raftID, id)
		}
		codeRejected = "patch " + pid
	} else if itemState == store.StateActive {
		if raftID == "" {
			if ownerApply {
				return ownerErr(3, "%s is active on origin/main with no raft: stop it first", id)
			}
			return stateutil.CLIFailf("%s is active on origin/main with no raft: stop it first", id)
		}
		inMain, merr := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ)
		if merr != nil || !inMain {
			if ownerApply {
				return ownerErr(3, "%s is active in %s: run zn rework %s --stage %s from the main checkout, or run zn stop %s first", id, raftID, id, stage, raftID)
			}
			return stateutil.CLIFailf("%s is active in %s: run zn rework %s --stage %s from the main checkout, or run zn stop %s first", id, raftID, id, stage, raftID)
		}
		if serr := stateutil.StopActiveRaft(ctx, e, raftID); serr != nil {
			if ownerApply {
				return ownerErr(3, "%s", serr.Error())
			}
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
			var parts map[string]string
			var perr error
			if stage == "design" {
				parts, perr = stateutil.TreeDesignReworkParts(ctx, e.RepoRoot, e.Environ, id, curDir, snap.Paths, snap.Read)
			} else {
				parts, perr = stateutil.TreeParts(ctx, e.RepoRoot, e.Environ, id, curDir, snap.Paths, snap.Read)
			}
			if perr != nil || parts == nil {
				return nil, fmt.Errorf("%s: cannot build contract hash on origin/main", id)
			}
			rejected = query.HashContract(parts)
		}
		if ownerApply && wantHash != "" && matchedOrigin {
			liveHash := ""
			if parts, perr := stateutil.TreeParts(ctx, e.RepoRoot, e.Environ, id, curDir, snap.Paths, snap.Read); perr == nil && parts != nil {
				liveHash = query.HashContract(parts)
			}
			if liveHash == "" || liveHash != wantHash {
				return nil, fmt.Errorf("%s: hash mismatch (expected %s, current %s)", id, wantHash, liveHash)
			}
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
		if ownerApply {
			return ownerErr(3, "%s", perr.Error())
		}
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
		if _, pullErr := stateutil.PullMain(ctx, e); pullErr != nil {
			fmt.Fprintf(e.Stderr, "warning: main checkout not fast-forwarded (%s)\n", pullErr)
		}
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
	if ownerApply {
		if rOpts.RefreshApprovals != nil {
			if _, err := rOpts.RefreshApprovals(ctx, e, e.RepoRoot); err != nil {
				fmt.Fprintf(e.Stderr, "warning: approval facts not refreshed (%s)\n", err)
			}
		}
		if err := board.RefreshThemesAndUnits(ctx, e, e.RepoRoot); err != nil {
			fmt.Fprintf(e.Stderr, "warning: theme facts not refreshed (%s)\n", err)
		}
		stateutil.LiveFactsPoke(ctx, e, "approvals")
	}
	if prepOnlyGuess && slug != "" {
		fmt.Fprintf(e.Stdout, "Note: %s was recorded in prep-%s; carry %s into guesses.md during re-prep.\n", guess, slug, guess)
	}
	fmt.Fprintf(e.Stdout, "reworked %s at %s stage (W%d)\n", id, stage, chosenN)
	return nil
}

func mainCheckoutRoot(ctx context.Context, e guardutil.Env) string {
	mainRoot := e.RepoRoot
	if out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--path-format=absolute", "--git-common-dir"); err == nil && code == 0 {
		if cd := strings.TrimSpace(out); cd != "" && filepath.Base(cd) == ".git" {
			mainRoot = filepath.Dir(cd)
		}
	}
	return mainRoot
}

func resolveReadyPrepWorktree(mainRoot, id, slug string) (string, *store.Tracker, *store.Item, bool) {
	if slug == "" {
		return "", nil, nil, false
	}
	prepWt := filepath.Join(mainRoot, ".worktree", "prep-"+slug)
	st, err := os.Stat(prepWt)
	if err != nil || !st.IsDir() {
		return "", nil, nil, false
	}
	tr, terr := store.OpenTracker(prepWt)
	if terr != nil {
		return "", nil, nil, false
	}
	it, gerr := tr.Get(id)
	if gerr != nil {
		return "", nil, nil, false
	}
	raw, rerr := os.ReadFile(filepath.Join(prepWt, filepath.FromSlash(it.Doc)))
	if rerr != nil || cli.LenientFront(string(raw))["design"] != "ready" {
		return "", nil, nil, false
	}
	return prepWt, tr, it, true
}

func resolveOwnerLiveHash(ctx context.Context, e guardutil.Env, reg projects.Registry, id, itemDir string, itemState store.State, raftID, slug string) (string, string) {
	mainRoot := mainCheckoutRoot(ctx, e)
	if itemState == store.StateActive && raftID != "" {
		// Prefer .worktree/<raftID> when present on the raft's top layer; else read the top layer tip ref.
		raftWt := filepath.Join(mainRoot, ".worktree", raftID)
		if st, err := os.Stat(raftWt); err == nil && st.IsDir() {
			if tr, terr := store.OpenTracker(raftWt); terr == nil {
				if it, gerr := tr.Get(id); gerr == nil {
					if parts, _, perr := query.CollectContract(raftWt, tr.Registry, *it); perr == nil && len(parts) > 0 {
						return query.HashContract(parts), "worktree"
					}
				}
			}
		}
		layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raftID)
		if topLayer, okTop := guardutil.OrderedTopLayer(ctx, e.RepoRoot, e.Environ, nil, raftID, layers); okTop {
			if tip, ok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, topLayer); ok && tip != "" {
				if h := treeHashAtRef(ctx, e, tip, id, itemDir); h != "" {
					return h, "layer"
				}
			}
		}
	}
	if itemState == store.StateBacklog && slug != "" {
		if prepWt, tr, it, ok := resolveReadyPrepWorktree(mainRoot, id, slug); ok {
			if parts, _, perr := query.CollectContract(prepWt, tr.Registry, *it); perr == nil && len(parts) > 0 {
				return query.HashContract(parts), "worktree"
			}
		}
	}
	_ = reg
	if h := treeHashAtRef(ctx, e, "origin/main", id, itemDir); h != "" {
		return h, "origin"
	}
	return "", ""
}

func treeHashAtRef(ctx context.Context, e guardutil.Env, ref, id, itemDir string) string {
	listOut, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-tree", "-r", "-z", "--full-tree", ref, "--", itemDir+"/")
	if err != nil || code != 0 {
		return ""
	}
	blobs := originBlobs(listOut)
	paths := make([]string, 0, len(blobs))
	for p := range blobs {
		paths = append(paths, p)
	}
	data, rerr := gitx.BatchReadEnv(ctx, e.RepoRoot, e.Environ, ref, paths)
	if rerr != nil {
		return ""
	}
	read := func(p string) (string, bool, error) {
		b, ok := data[p]
		return string(b), ok, nil
	}
	parts, perr := stateutil.TreeParts(ctx, e.RepoRoot, e.Environ, id, itemDir, paths, read)
	if perr != nil || parts == nil {
		return ""
	}
	return query.HashContract(parts)
}
