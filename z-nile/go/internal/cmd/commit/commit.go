// Package commit implements the native Go `./zn commit` command.
package commit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	cmdstats "znile/internal/cmd/stats"
	"znile/internal/completion"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/store"
)

const usageCommit = "usage: commit -m <msg> [--issue <id>]... [--phase build|code-review|deliver] [--model <id>]"

var layerRevFileRe = regexp.MustCompile(`/issues/(?:active/)?[fdc][0-9]{4}/(review|refute)-([0-9]+)\.md$`)
var promotedCopyRe = regexp.MustCompile(`^(?:.+/)?tests/acceptance/([fdc][0-9]{4})(?:/|$)`)

// Run executes `./zn commit` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if err := runCommit(ctx, e, args); err != nil {
		return stateutil.WriteErr(e.Stderr, "commit", err)
	}
	_, _ = cmdstats.RefreshFacts(ctx, e)
	return 0
}

func runCommit(ctx context.Context, e guardutil.Env, args []string) error {
	_, opts := cli.ParseFlags(args, nil)
	msgList := opts["-m"]
	message := ""
	if len(msgList) > 0 {
		message = msgList[0]
	}
	if message == "" {
		return stateutil.CLIFail(usageCommit)
	}
	phase := "build"
	if pList := opts["--phase"]; len(pList) > 0 {
		phase = pList[0]
		switch phase {
		case "capture", "prep", "design-review":
			return stateutil.CLIFailf("%s is recorded with zn spend", phase)
		case "build", "code-review", "deliver":
		default:
			return stateutil.CLIFail("commit --phase is build, code-review or deliver")
		}
	}
	if len(opts["--tokens"]) > 0 || len(opts["--time"]) > 0 {
		fmt.Fprintln(e.Stderr, "commit: --time and --tokens are ignored; cost is measured")
	}
	modelName, err := deliveryutil.ModelOption("commit", opts)
	if err != nil {
		return err
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := stateutil.CurrentRaft(ctx, e.RepoRoot, e.Environ, tracker)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	// Every read below raises like legacy sh.git: a read git cannot give is never an empty branch or a clean tree.
	if raft == nil {
		branch, berr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
		if berr != nil {
			return berr
		}
		return stateutil.CLIFailf("not on an active raft's branch (%s): run it in the raft's worktree (zn worktree <R-id>)", branch)
	}

	// Lifecycle model guard before anything is staged.
	branch, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	if err != nil {
		return err
	}
	parsedLayer, isLayer := guardutil.ParseLayer(branch)
	onLayer := isLayer && parsedLayer.Raft == raft.ID
	porcelain, pErr, pCode, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain", "--untracked-files=all")
	if err != nil || pCode != 0 {
		return deliveryutil.GitFailure([]string{"status", "--porcelain", "--untracked-files=all"}, pCode, porcelain, pErr, err)
	}
	targets := deliveryutil.AddedReviewTargets(porcelain)
	if len(targets) > 1 {
		paths := make([]string, len(targets))
		for i, t := range targets {
			paths[i] = t.Path
		}
		return stateutil.CLIFailf("cannot commit more than one added review file at once: %s", strings.Join(paths, ", "))
	}
	reviewFile := ""
	reviewIssue := ""
	if len(targets) == 1 {
		reviewFile = targets[0].Stem
		reviewIssue = targets[0].IssueID
	}
	addsReview := reviewFile != ""
	key := "commit-" + phase
	if addsReview {
		key = "commit-final-review"
	}
	targetID := raft.ID
	if reviewIssue != "" {
		targetID = reviewIssue
	} else if onLayer && !addsReview {
		targetID = parsedLayer.Issue
	}
	refusal, err := model.Guard(ctx, e, key, targetID, &model.GuardExtra{
		Review: reviewFile,
		Issue:  reviewIssue,
		Flag:   modelName,
		Raft:   raft.ID,
		Phase:  phase,
	})
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if refusal != "" {
		return stateutil.CLIFail(refusal)
	}

	if err := rejectLeftoverPromotedCopies(tracker, porcelain); err != nil {
		return err
	}

	if err := checkAndStampLayerReviews(ctx, e, tracker, *raft, parsedLayer, onLayer, porcelain); err != nil {
		return err
	}

	if phase == "code-review" && modelName != "" {
		if same := deliveryutil.ReviewNoteFor(e.RepoRoot, tracker, *raft, "build", modelName); same != "" {
			message = message + " " + same
		}
	}
	envMap := guardutil.EnvMap(e.Environ)
	if declared := deliveryutil.DeclaredNote(modelName, envMap); declared != "" {
		message = message + " " + declared
	}
	if !addsReview {
		if said := deliveryutil.SessionNote(modelName, envMap); said != "" {
			message = message + " " + said
		}
	}
	if err := applyCommitSubstitution(ctx, e, tracker, *raft, parsedLayer, onLayer, phase, addsReview, modelName, opts["--issue"], &message); err != nil {
		return err
	}
	_, err = deliveryutil.RecordAndCommit(ctx, e, tracker, deliveryutil.RecordCommitInput{
		Raft:     *raft,
		Message:  message,
		IssueIDs: opts["--issue"],
		Phase:    phase,
		Model:    modelName,
	})
	return err
}

func porcelainEntryPath(rest string) string {
	if _, newP, isRen := strings.Cut(rest, " -> "); isRen {
		rest = newP
	}
	rest = strings.TrimSpace(rest)
	if len(rest) >= 2 && rest[0] == '"' && rest[len(rest)-1] == '"' {
		if unq, err := strconv.Unquote(rest); err == nil {
			rest = unq
		}
	}
	return filepath.ToSlash(rest)
}

func isAddedOrUntracked(st string) bool {
	return st == "??" || st[0] == 'A' || st[1] == 'A' || st[0] == 'R' || st[0] == 'C'
}

func rejectLeftoverPromotedCopies(tracker *store.Tracker, porcelain string) error {
	if porcelain == "" {
		return nil
	}
	found := make(map[string]*store.Item)
	offendingSet := make(map[string]struct{})
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 || line[2] != ' ' {
			continue
		}
		if !isAddedOrUntracked(line[:2]) {
			continue
		}
		p := porcelainEntryPath(line[3:])
		m := promotedCopyRe.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		id := m[1]
		item, cached := found[id]
		if !cached {
			var err error
			item, err = tracker.Find(id)
			if err != nil {
				return stateutil.EngineErr(err)
			}
			found[id] = item
		}
		if item == nil || item.State == store.StateDone {
			continue
		}
		expected := deliveryutil.PromotedDir(tracker.Registry, *item)
		if expected != "" && (p == expected || strings.HasPrefix(p, expected+"/")) {
			offendingSet[expected] = struct{}{}
		}
	}
	if len(offendingSet) == 0 {
		return nil
	}
	offending := make([]string, 0, len(offendingSet))
	for d := range offendingSet {
		offending = append(offending, d)
	}
	sort.Strings(offending)
	return stateutil.CLIFailf("leftover promoted acceptance copies for unfinished issue(s) (likely left by an interrupted promote-check): %s; remove them before committing (e.g. rm -rf <dir> or git rm -rf <dir>)", strings.Join(offending, ", "))
}

// checkAndStampLayerReviews enforces rules 9-13 on issue-folder review-NNN.md / refute-NNN.md files.
func checkAndStampLayerReviews(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raft store.Item, layer guardutil.Layer, onLayer bool, porcelain string) error {
	if porcelain == "" {
		return nil
	}
	type revEntry struct {
		status string
		path   string
		kind   string
	}
	var entries []revEntry
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 || line[2] != ' ' {
			continue
		}
		st := line[:2]
		rest := line[3:]
		if oldP, newP, isRen := strings.Cut(rest, " -> "); isRen {
			if layerRevFileRe.MatchString(oldP) {
				return stateutil.CLIFailf("cannot delete or rename committed %s", oldP)
			}
			if m := layerRevFileRe.FindStringSubmatch(newP); m != nil {
				entries = append(entries, revEntry{status: st, path: newP, kind: m[1]})
			}
			continue
		}
		m := layerRevFileRe.FindStringSubmatch(rest)
		if m == nil {
			continue
		}
		if st[0] == 'D' || st[1] == 'D' {
			return stateutil.CLIFailf("cannot delete committed %s", rest)
		}
		entries = append(entries, revEntry{status: st, path: rest, kind: m[1]})
	}
	if len(entries) == 0 {
		return nil
	}

	var (
		stampLoaded bool
		finishSHA   string
		patchID     string
		finishOK    bool
	)
	loadFinish := func() (string, string, bool) {
		if stampLoaded {
			return finishSHA, patchID, finishOK
		}
		stampLoaded = true
		if !onLayer {
			return "", "", false
		}
		issues, err := deliveryutil.OrderedMembers(e.RepoRoot, tracker, raft)
		if err != nil {
			return "", "", false
		}
		allLayers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)
		mainSHA, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
		base, _, bErr := guardutil.LayerBelow(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, issues, allLayers, layer.Issue, mainSHA)
		if bErr != nil || base == "" {
			return "", "", false
		}
		headSHA, hOK := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "HEAD")
		if !hOK {
			return "", "", false
		}
		finishSHA, patchID, finishOK = guardutil.FinishStamp(ctx, e.RepoRoot, e.Environ, tracker, layer, base, headSHA)
		return finishSHA, patchID, finishOK
	}

	for _, ent := range entries {
		abs := filepath.Join(e.RepoRoot, filepath.FromSlash(ent.path))
		headText, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "HEAD:"+ent.path)
		inHead := hErr == nil && hCode == 0
		rawBytes, rErr := os.ReadFile(abs)
		if rErr != nil {
			return stateutil.EngineErr(rErr)
		}
		curText := string(rawBytes)

		if inHead {
			oldC, oldP := completion.StampsOf(headText)
			newC, newP := completion.StampsOf(curText)
			if oldC != newC || oldP != newP {
				return stateutil.CLIFailf("cannot edit Commit: or Patch: stamp of committed %s", ent.path)
			}
			continue
		}

		// Rule 13: refuse fresh re-add of a round deleted earlier by plain git unless bytes match.
		delOut, _, dCode, dErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "log", "-1", "--diff-filter=D", "--format=%H", "--", ent.path)
		if dErr == nil && dCode == 0 {
			if delSHA := strings.TrimSpace(delOut); delSHA != "" {
				origText, _, oCode, oErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", delSHA+"^:"+ent.path)
				if oErr == nil && oCode == 0 && origText != curText {
					return stateutil.CLIFailf("%s was deleted in %s; restore it with git checkout %s^ -- %s", ent.path, delSHA, delSHA, ent.path)
				}
				continue
			}
		}

		// Rule 9: refuse new layer review or refute on an unfinished layer.
		fSHA, fPatch, ok := loadFinish()
		if !ok {
			who := raft.ID
			if onLayer {
				who = layer.Issue
			}
			return stateutil.CLIFailf("%s is not finished: zn finish %s", who, who)
		}

		// Rule 10: accept an existing stamp only when it is true.
		if completion.HasStamp(curText) {
			c, pt := completion.StampsOf(curText)
			actualPatch := ""
			if c != "" {
				if resolved, rok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, c); rok {
					actualPatch, _ = guardutil.PatchID(ctx, e.RepoRoot, e.Environ, resolved)
				}
			}
			if c == "" || pt == "" || actualPatch == "" || actualPatch != pt {
				return stateutil.CLIFailf("%s has no commit's own stamp (Commit: %s Patch: %s)", ent.path, c, pt)
			}
			continue
		}

		// Rule 11: unstamped new review-NNN.md must name finishSHA or a commit with finishPatchID on Inputs:, then stamp it.
		if ent.kind == "review" {
			shas := completion.ReviewedShas(curText)
			matched := false
			for _, s := range shas {
				if strings.HasPrefix(fSHA, s) || strings.HasPrefix(s, fSHA) {
					matched = true
					break
				}
				if resolved, rok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, s); rok {
					if pid, _ := guardutil.PatchID(ctx, e.RepoRoot, e.Environ, resolved); pid != "" && pid == fPatch {
						matched = true
						break
					}
				}
			}
			if !matched {
				return stateutil.CLIFailf("%s Inputs: must name finish commit %s or a commit with patch %s", ent.path, fSHA, fPatch)
			}
			stamped := completion.Stamp(curText, fSHA, fPatch)
			if err := fsx.ReplaceFile(abs, []byte(stamped), 0o644); err != nil {
				return stateutil.EngineErr(err)
			}
		} else if ent.kind == "refute" {
			// Refutes carry no Inputs: line, only Commit:/Patch: stamps from the finished layer (Rules 6, 9, 10).
			stamped := completion.Stamp(curText, fSHA, fPatch)
			if err := fsx.ReplaceFile(abs, []byte(stamped), 0o644); err != nil {
				return stateutil.EngineErr(err)
			}
		}
	}
	return nil
}

func applyCommitSubstitution(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raft store.Item, parsedLayer guardutil.Layer, onLayer bool, phase string, addsReview bool, modelName string, issueFlags []string, message *string) error {
	envMap := guardutil.EnvMap(e.Environ)
	consent, cerr := guardutil.LoadConsentAt(func(rel string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rel)
		if err != nil || code != 0 {
			return "", false
		}
		return out, true
	})
	if cerr != nil {
		return stateutil.CLIFail(cerr.Error())
	}
	cliName, _ := guardutil.CLIOf("", envMap)
	activity := guardutil.ActivityForSpend(phase, false, addsReview)
	if cliName == "" || activity == "" {
		return nil
	}
	item := &raft
	if onLayer && !addsReview {
		if it, ferr := tracker.Find(parsedLayer.Issue); ferr == nil && it != nil {
			item = it
		}
	}
	layers, lerr := guardutil.WalkLayersAt(item.Dir, func(rel string) (string, bool) {
		out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rel)
		if err != nil || code != 0 {
			return "", false
		}
		return out, true
	}, func(string) bool { return false })
	if lerr != nil || len(layers) == 0 {
		return nil
	}
	level, rerr := query.ItemRiskLevel(e.RepoRoot, tracker, item)
	if rerr != nil {
		level = "normal"
	}
	turn, _ := query.TurnFor(e.RepoRoot, tracker, item, activity)
	spec, _, serr := guardutil.ResolveReviewWithConsent(layers, cliName, activity, level, nil, "", turn, consent)
	if serr != nil || spec == nil || !spec.Substituted {
		return nil
	}
	specID := guardutil.SpecID(*spec)
	if modelName != "" && modelName != spec.Model && modelName != specID {
		return nil
	}
	if subNote := guardutil.SubstitutionNote(*spec); subNote != "" {
		*message = *message + " " + subNote
	}
	var targets []store.Item
	if len(issueFlags) > 0 {
		for _, id := range issueFlags {
			if it, ferr := tracker.Find(id); ferr == nil && it != nil && it.Kind == store.KindIssue && it.State != store.StateDone {
				targets = append(targets, *it)
			}
		}
	} else if item.Kind == store.KindIssue && item.State != store.StateDone {
		targets = append(targets, *item)
	} else if members, merr := tracker.Members(raft.ID); merr == nil {
		for _, m := range members {
			if m.State != store.StateDone {
				targets = append(targets, m)
			}
		}
	}
	when := stateutil.TodayUTC()
	for _, t := range targets {
		gPath := filepath.Join(e.RepoRoot, filepath.FromSlash(t.Dir), query.GuessesFile)
		existing := ""
		if raw, rerr := os.ReadFile(gPath); rerr == nil {
			existing = string(raw)
		}
		updated, _, added, aerr := query.AppendSubstitutionGuess(existing, "build", when, activity, spec.SubstitutedFrom, spec.StandInAlias, specID)
		if aerr != nil {
			return stateutil.CLIFail(aerr.Error())
		}
		if added {
			if err := os.MkdirAll(filepath.Dir(gPath), 0o755); err != nil {
				return stateutil.EngineErr(err)
			}
			if err := fsx.ReplaceFile(gPath, []byte(updated), 0o644); err != nil {
				return stateutil.EngineErr(err)
			}
		}
	}
	return nil
}
