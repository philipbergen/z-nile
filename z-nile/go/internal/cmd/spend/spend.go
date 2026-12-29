// Package spend implements the native Go handler for `./zn spend`.
package spend

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	cmdstats "znile/internal/cmd/stats"
	"znile/internal/gitx"
	"znile/internal/store"
	"znile/internal/workprofile"
)

var spendPhases = []string{"capture", "prep", "design-review", "deliver"}

// Run executes `./zn spend` and returns its CLI exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := run(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "spend", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, nil)
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		if inMain, err := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ); err == nil && inMain {
			return stateutil.CLIFail("spend writes its row on the work branch: run it in that worktree (zn worktree <id>), not the main checkout")
		}
	}
	pub := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if !pub {
		return stateutil.CLIFail("spend needs an origin remote (PICKMAN_PUBLISH=0 disables it); inside a raft, record with zn commit --phase")
	}
	if len(pos) == 0 || !(store.IsIssueID(pos[0]) || store.IsRaftID(pos[0])) {
		return stateutil.CLIFail("usage: spend <id> --phase capture|prep|design-review|deliver [--begin] [--model <id>] [--note <text>]")
	}
	id := pos[0]
	phase := ""
	if vals := opts["--phase"]; len(vals) > 0 {
		phase = vals[0]
	}
	if phase == "build" || phase == "code-review" {
		return stateutil.CLIFailf("%s is recorded with zn commit --phase", phase)
	}
	if !slices.Contains(spendPhases, phase) {
		return stateutil.CLIFail("spend --phase is capture, prep, design-review or deliver")
	}
	if len(opts["--time"]) > 0 || len(opts["--tokens"]) > 0 {
		fmt.Fprintln(e.Stderr, "spend: --time and --tokens are ignored; cost is measured")
	}
	modelID, merr := spendutil.ModelOption("spend", opts)
	if merr != nil {
		return stateutil.CLIFail(merr.Error())
	}
	note := phase
	if vals := opts["--note"]; len(vals) > 0 && vals[0] != "" {
		note = vals[0]
	}
	if store.IsRaftID(id) && phase == "design-review" {
		note = spendutil.RaftSubject(id, note)
	}

	tr, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	var targets []store.Item
	var raftItem *store.Item
	if store.IsRaftID(id) {
		r, ferr := tr.Find(id)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		raftItem = r
		if raftItem != nil {
			m, rerr := tr.Members(id)
			if rerr != nil {
				return stateutil.EngineErr(rerr)
			}
			targets = m
		}
		if raftItem == nil || len(targets) == 0 {
			return stateutil.CLIFail("run zn sync first")
		}
	} else {
		item, ferr := tr.Find(id)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if item != nil {
			targets = []store.Item{*item}
		}
	}

	var stats []spendutil.FileStat
	var owners map[string][]string
	if phase == "prep" {
		if _, stderr, code, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "-q", "origin", "main"); ferr != nil || code != 0 {
			return stateutil.CLIFail("could not fetch origin/main: " + strings.TrimSpace(stderr))
		}
		if store.IsIssueID(id) {
			if len(targets) == 1 {
				stats, owners = spendutil.PrepStats(ctx, e.RepoRoot, e.Environ, targets, nil)
			}
		} else {
			stats, owners = spendutil.PrepStats(ctx, e.RepoRoot, e.Environ, targets, raftItem)
		}
	}

	issues := targets
	if store.IsIssueID(id) && len(targets) == 0 {
		issues = []store.Item{{ID: id, Kind: store.KindIssue, State: store.StateBacklog}}
	}
	var attrStats []spendutil.FileStat
	var attrOwners map[string][]string
	if phase == "prep" {
		attrStats = stats
		attrOwners = owners
	}
	kept := spendutil.Attribute(e.RepoRoot, issues, attrStats, 0, "spend", nil, attrOwners)
	if len(kept) == 0 {
		return stateutil.CLIFail("nothing to record")
	}

	when := stateutil.NowProvenanceUTC()
	activeThere := func(doc, text string) bool {
		return strings.Contains(doc, "/active/") ||
			cli.EffectiveStatus(cli.LenientFront(text), string(stateutil.StateOfPath(doc))) == "active"
	}
	activeReason := func(target string) string {
		if phase == "capture" || phase == "deliver" {
			return fmt.Sprintf("%s is active on origin/main: inside its raft, record with zn commit --phase", target)
		}
		return fmt.Sprintf("%s was readied before its %s spend was recorded: record nothing and report it", target, phase)
	}

	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return err
	}
	if pub {
		if _, stderr, code, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "-q", "origin", "main"); ferr != nil || code != 0 {
			return stateutil.CLIFail("could not fetch origin/main: " + strings.TrimSpace(stderr))
		}
		pathsOnOrigin, ok := stateutil.OriginTree(ctx, e.RepoRoot, e.Environ)
		if !ok {
			return stateutil.CLIFail("could not read origin/main")
		}
		originText := func(doc string) (string, bool) {
			out, _, code, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+doc)
			if rerr != nil || code != 0 {
				return "", false
			}
			return out, true
		}
		if store.IsRaftID(id) {
			if doc := stateutil.DocPath(pathsOnOrigin, id); doc != "" {
				if text, hasText := originText(doc); hasText && activeThere(doc, text) {
					return stateutil.CLIFail(activeReason(id))
				}
			}
		}
		for _, share := range kept {
			doc := stateutil.DocPath(pathsOnOrigin, share.ID)
			text, hasText := "", false
			if doc != "" {
				text, hasText = originText(doc)
			}
			if doc == "" || !hasText {
				return stateutil.CLIFailf("%s is not on origin/main", share.ID)
			}
			if activeThere(doc, text) {
				return stateutil.CLIFail(activeReason(share.ID))
			}
			localItem, ferr := tr.Find(share.ID)
			if ferr != nil {
				return stateutil.EngineErr(ferr)
			}
			if localItem == nil {
				return stateutil.CLIFailf("%s is not in this checkout: run zn sync first", share.ID)
			}
			originState := stateutil.StateOfPath(doc)
			if originState != localItem.State {
				return stateutil.CLIFailf("%s is %s on origin/main and %s in this checkout: run zn sync first", share.ID, originState, localItem.State)
			}
		}
	}

	top := e.RepoRoot
	if topOut, _, topCode, topErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--show-toplevel"); topErr == nil && topCode == 0 {
		if trimmed := strings.TrimSpace(topOut); trimmed != "" {
			top = trimmed
		}
	}
	branch, head := spendutil.BranchOf(ctx, top, e.Environ)
	profile, _ := workprofile.RawFromEnv(e.Environ)
	tp := e.TermProfile()
	if len(opts["--begin"]) > 0 {
		if err := spendutil.AppendBufferLine(top, spendutil.BufferLine{
			MS:          0,
			Kind:        "begin",
			Phase:       phase,
			Subject:     note,
			ID:          id,
			Branch:      branch,
			Head:        head,
			WorkProfile: profile,
		}); err != nil {
			return stateutil.CLIFail("spend: could not record the stage start")
		}
		for _, share := range kept {
			if tp.Layout {
				fmt.Fprintf(e.Stdout, "%s %s %s/%s %s\n", tp.Bold(share.ID), tp.Teal(phase), tp.Green(fmt.Sprintf("+%d", share.Added)), tp.Red(fmt.Sprintf("-%d", share.Removed)), tp.Dim("began"))
			} else {
				fmt.Fprintf(e.Stdout, "%s %s +%d/-%d began\n", share.ID, phase, share.Added, share.Removed)
			}
		}
		return nil
	}

	var ai *float64
	var tok *int64
	modelRead := false
	noteText := note
	openCells := "ai,tokens"

	buf := ""
	bufPath := spendutil.BufferFile(top)
	if guardutil.IsFile(bufPath) {
		if raw, rerr := os.ReadFile(bufPath); rerr == nil {
			buf = string(raw)
		}
	}
	envMap := guardutil.EnvMap(e.Environ)
	agySpan := guardutil.AgySession(envMap)
	var since *spendutil.BufferLine
	parsedBuf := spendutil.ParseBuffer(buf)
	for i := range parsedBuf {
		line := &parsedBuf[i]
		if line.Kind == "begin" && line.Phase == phase {
			match := line.ID == id
			if !match && line.ID == "" {
				match = (line.Branch != "" && line.Branch == branch) || (line.Branch == "" && line.Head != "" && line.Head == head)
			}
			if match {
				since = line
			}
		}
	}
	if since != nil {
		sec := since.MS / 1000
		stamped := time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05") + ".000Z"
		untilISO := time.Now().UTC().Format("2006-01-02T15:04:05") + ".999Z"
		sinceUnix, _ := spendutil.ParseISOUnix(stamped)
		untilUnix, okU := spendutil.ParseISOUnix(untilISO)
		if !okU {
			untilUnix = sinceUnix
		}
		reading := spendutil.SessionSpan(e.RepoRoot, stamped, sinceUnix, untilISO, untilUnix, e.Environ, agySpan, false, nil)
		if reading.HasAI {
			v := reading.AI
			ai = &v
		}
		if reading.HasTokens {
			v := reading.Tokens
			tok = &v
		}
		if reading.Model != "" {
			modelID = reading.Model
			modelRead = true
		}
		if reading.Note != "" {
			noteText = note + " " + reading.Note
		}
		openCells = reading.Unmeasured
	}
	if !modelRead && agySpan {
		if live, _ := guardutil.AgyModel(envMap); live != "" {
			modelID = live
			modelRead = true
		} else if modelID != "" {
			noteText = noteText + " (declared)"
		}
	}
	if !modelRead {
		if declared := spendutil.DeclaredNote(modelID, e.Environ); declared != "" {
			noteText = noteText + " " + declared
		}
	}
	if phase == "design-review" && modelID != "" {
		if reviewed, ferr := tr.Find(id); ferr == nil && reviewed != nil {
			if same := spendutil.ReviewRecNoteFor(tr, *reviewed, "prep", modelID, e.RepoRoot); same != "" {
				noteText = noteText + " " + same
			}
		}
	}
	subNote, serr := substitutionNoteFor(ctx, e, tr, id, phase, note, modelID, envMap, raftItem, targets)
	if serr != nil {
		return serr
	}
	if subNote != "" {
		noteText = noteText + " " + subNote
	}

	homes := make(map[string]string, len(kept)+1)
	extra := make(map[string][]spendutil.Row, len(kept))
	memberIDs := make([]string, 0, len(kept))
	for _, share := range kept {
		memberIDs = append(memberIDs, share.ID)
	}
	sort.Strings(memberIDs)
	primary := memberIDs[0]
	for _, share := range kept {
		item, ferr := tr.Find(share.ID)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if item == nil {
			return stateutil.CLIFailf("%s is not in this checkout: run zn sync first", share.ID)
		}
		homes[share.ID] = item.Dir
		useAI, useTok := ai, tok
		cellFlags := openCells
		if share.ID != primary {
			useAI, useTok = nil, nil
			cellFlags = spendutil.BufferFlags(cellFlags + ",tokens,ai")
			if cellFlags == "" {
				cellFlags = "tokens,ai"
			}
		}
		extra[share.ID] = []spendutil.Row{{
			When:        when,
			Subject:     noteText,
			Added:       share.Added,
			Removed:     share.Removed,
			Minutes:     0,
			How:         "measured",
			Phase:       phase,
			Tokens:      useTok,
			Model:       modelID,
			AI:          useAI,
			Unmeasured:  cellFlags,
			WorkProfile: profile,
		}}
	}
	if store.IsRaftID(id) {
		if raft, ferr := tr.Find(id); ferr == nil && raft != nil {
			homes[id] = raft.Dir
		}
	}

	planned, perr := spendutil.PlanFold(ctx, top, e.Environ, homes, extra, true)
	if perr != nil {
		return stateutil.CLIFail("spend: could not write the measured row")
	}
	sha, werr := spendutil.WriteBusSpend(ctx, e.RepoRoot, e.Environ, planned.AllRows, fmt.Sprintf("tracker: spend %s %s", id, phase))
	if werr != nil || sha == "" {
		if werr != nil {
			return stateutil.CLIFail("spend: could not write the measured row: " + werr.Error())
		}
		return stateutil.CLIFail("spend: could not write the measured row")
	}
	if berr := spendutil.WritePlannedBuffer(top, planned); berr != nil {
		// The row is written on refs/zn/state/spend either way; an unrewritten buffer folds the same
		// measurements into a second row on the next spend, so say so.
		fmt.Fprintf(e.Stderr, "spend: the row is committed, but .cache/measure.tsv was not updated: %v\n", berr)
	}
	stateutil.DefaultEmitter().Poke(ctx, e, "bus:spend", "")
	_, _ = cmdstats.RefreshFacts(ctx, e)
	for _, share := range kept {
		var emitTok *int64
		var emitAI *float64
		if share.ID == primary {
			emitTok = tok
			emitAI = ai
		}
		stateutil.LiveSpent(ctx, e, share.ID, phase, modelID, emitTok, emitAI, nil)
		if tp.Layout {
			fmt.Fprintf(e.Stdout, "%s %s %s/%s %s\n", tp.Bold(share.ID), tp.Teal(phase), tp.Green(fmt.Sprintf("+%d", share.Added)), tp.Red(fmt.Sprintf("-%d", share.Removed)), tp.Green("measured"))
		} else {
			fmt.Fprintf(e.Stdout, "%s %s +%d/-%d measured\n", share.ID, phase, share.Added, share.Removed)
		}
	}
	if tp.Layout {
		fmt.Fprintln(e.Stdout, tp.Dim(sha))
	} else {
		fmt.Fprintln(e.Stdout, sha)
	}
	return nil
}

func substitutionNoteFor(ctx context.Context, e guardutil.Env, tr *store.Tracker, id, phase, note, modelID string, envMap map[string]string, raftItem *store.Item, targets []store.Item) (string, error) {
	consent, cerr := guardutil.LoadConsentAt(func(rel string) (string, bool) {
		out, _, code, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rel)
		if rerr != nil || code != 0 {
			return "", false
		}
		return out, true
	})
	if cerr != nil {
		return "", stateutil.CLIFail(cerr.Error())
	}
	cliName, _ := guardutil.CLIOf("", envMap)
	if cliName == "" {
		return "", nil
	}
	addsReview := phase == "code-review" && !strings.Contains(note, "refute")
	activity := guardutil.ActivityForSpend(phase, store.IsRaftID(id), addsReview)
	if activity == "" {
		return "", nil
	}
	var targetItem *store.Item
	if raftItem != nil {
		targetItem = raftItem
	} else if len(targets) > 0 {
		targetItem = &targets[0]
	}
	walkDir := "."
	level := "normal"
	turn := 0
	if targetItem != nil {
		walkDir = targetItem.Dir
		if lvl, lerr := query.ItemRiskLevel(e.RepoRoot, tr, targetItem); lerr == nil {
			level = lvl
		}
		turn, _ = query.TurnFor(e.RepoRoot, tr, targetItem, activity)
	}
	layers, lerr := guardutil.WalkLayersAt(walkDir, func(rel string) (string, bool) {
		out, _, code, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rel)
		if rerr != nil || code != 0 {
			return "", false
		}
		return out, true
	}, func(string) bool { return false })
	if lerr != nil || len(layers) == 0 {
		return "", nil
	}
	spec, _, serr := guardutil.ResolveReviewWithConsent(layers, cliName, activity, level, nil, "", turn, consent)
	if serr != nil || spec == nil || !spec.Substituted {
		return "", nil
	}
	specID := guardutil.SpecID(*spec)
	if modelID != "" && modelID != spec.Model && modelID != specID {
		return "", nil
	}
	return guardutil.SubstitutionNote(*spec), nil
}
