package escalation

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/escalation"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/plumbing"
	"znile/internal/publish"
	"znile/internal/store"
)

// RunResolve executes `./zn resolve <id> <decision> [...]` and returns its exit code.
func RunResolve(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, map[string]bool{
		"--answer":      true,
		"--answer-file": true,
		"--said":        true,
		"--title":       true,
		"--rule":        true,
	})
	if err := runResolve(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "resolve", err)
	}
	return 0
}

// RunRulings executes `./zn rulings <id>` in an item's worktree and returns its exit code.
func RunRulings(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if err := runRulings(ctx, e, pos); err != nil {
		return stateutil.WriteErr(e.Stderr, "rulings", err)
	}
	return 0
}

func runResolve(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) < 2 {
		return stateutil.CLIFail("usage: resolve <id> <decision> [--answer <text> | --answer-file <path>] [--said <text>] [--title <text>] [--rule <Fn>=<ruling>]...")
	}
	id, decision := pos[0], pos[1]

	if cli.EnvLookup(e.Environ, "ZN_DISPATCH") != "" || cli.EnvLookup(e.Environ, "ZN_HEADLESS") != "" {
		return stateutil.CLIFail("resolve is refused in a headless or dispatched session (ZN_DISPATCH / ZN_HEADLESS is set)")
	}
	if !escalation.IsDecision(decision) {
		return stateutil.CLIFailf("unknown resolve decision %q (allowed: %s)", decision, strings.Join(escalation.Decisions, ", "))
	}

	ansVals := opts["--answer"]
	ansFileVals := opts["--answer-file"]
	if len(ansVals) > 0 && len(ansFileVals) > 0 {
		return stateutil.CLIFail("pass either --answer or --answer-file, not both")
	}
	answer := ""
	if len(ansVals) > 0 {
		answer = ansVals[0]
	} else if len(ansFileVals) > 0 {
		raw, err := os.ReadFile(ansFileVals[0])
		if err != nil {
			return stateutil.CLIFailf("cannot read --answer-file %s: %v", ansFileVals[0], err)
		}
		answer = strings.TrimSpace(string(raw))
	}

	said := ""
	if vals := opts["--said"]; len(vals) > 0 {
		said = strings.TrimSpace(vals[0])
	}
	isAgent := stateutil.ProvenanceHint(e.Environ).Agent
	if isAgent && said == "" {
		return stateutil.CLIFail(`resolve in an agent session requires --said "<the user's exact words>"`)
	}

	splitTitle := ""
	if vals := opts["--title"]; len(vals) > 0 {
		splitTitle = strings.TrimSpace(vals[0])
	}
	if decision == "split" {
		if splitTitle == "" {
			return stateutil.CLIFail(`resolve split requires --title "<the new issue's title>"`)
		}
		if strings.ContainsAny(splitTitle, "\r\n") {
			return stateutil.CLIFail("resolve split --title must be a single line")
		}
	}

	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("resolve needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}

	listed, _, _, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	docPath := stateutil.DocPath(listed, id)
	if docPath == "" {
		return stateutil.CLIFailf("%s is not on origin/main", id)
	}
	origDoc, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+docPath)
	if gerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", docPath, strings.TrimSpace(stderr)))
	}
	fm := cli.LenientFront(origDoc)
	curStatus := cli.EffectiveStatus(fm, string(stateutil.StateOfPath(docPath)))
	if curStatus != "blocked" {
		return stateutil.CLIFailf("%s is %s on origin/main, not blocked", id, curStatus)
	}

	itemDir := path.Dir(docPath)
	notePath := itemDir + "/" + escalation.FileName
	origNote, nerrOut, ncode, ngerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+notePath)
	if ngerr != nil || ncode != 0 {
		return stateutil.CLIFailf("%s has no %s on origin/main (%s)", id, escalation.FileName, strings.TrimSpace(nerrOut))
	}
	note, err := escalation.Parse(origNote)
	if err != nil {
		return stateutil.CLIFailf("%s: %v", notePath, err)
	}
	if note.Resolution != nil {
		return stateutil.CLIFailf("%s is already resolved", notePath)
	}

	if note.Header.Session != "" {
		if sess := currentSessionID(e.Environ); sess != "" && sess == note.Header.Session {
			return stateutil.CLIFailf("resolve is refused in the same session (%s) that filed the block", sess)
		}
	}

	isRaft := store.IsRaftID(id)
	plan, err := escalation.PlanOf(note.Header.From, isRaft, decision)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if plan.Refuse != "" {
		return stateutil.CLIFail(plan.Refuse)
	}

	// Parse and validate --rule flags.
	ruled := make(map[string]string)
	for _, raw := range opts["--rule"] {
		k, v, ok := strings.Cut(raw, "=")
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if !ok || k == "" || v == "" {
			return stateutil.CLIFailf(`invalid --rule %q (expected <Fn>="<ruling>")`, raw)
		}
		if _, dup := ruled[k]; dup {
			return stateutil.CLIFailf("duplicate --rule for %s", k)
		}
		ruled[k] = v
	}
	if note.Header.Reason == "review-exhausted" && len(note.Header.Open) > 0 {
		want := make(map[string]bool, len(note.Header.Open))
		for _, oid := range note.Header.Open {
			want[oid] = true
			if _, ok := ruled[oid]; !ok {
				return stateutil.CLIFailf("review-exhausted resolve requires --rule %s=\"<ruling>\"", oid)
			}
		}
		for k := range ruled {
			if !want[k] {
				return stateutil.CLIFailf("unexpected --rule %s (open findings: %s)", k, strings.Join(note.Header.Open, ", "))
			}
		}
	}

	actor, err := stateutil.LiveActor(ctx, e.RepoRoot, e.Environ, nil)
	if err != nil {
		return err
	}
	nowUTC := stateutil.NowProvenanceUTC()
	today := time.Now().UTC().Format("2006-01-02")

	resolvedTxt, err := escalation.AppendResolution(origNote, escalation.Resolution{
		Decision: decision,
		Answer:   answer,
		By:       actor,
		Said:     said,
		Ruled:    ruled,
		When:     nowUTC,
	})
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}

	detail := "decision=" + decision
	if isAgent && said != "" {
		detail = fmt.Sprintf(`decision=%s; said=%q`, decision, said)
	}

	statusStamp, err := stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, plan.Status)
	if err != nil {
		return err
	}
	newStamp, err := stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, "new")
	if err != nil {
		return err
	}

	guard := stateutil.GuardOptions(nil)
	guard.Escalation = true
	var finalEdits Edits
	_, err = stateutil.PublishCommit(ctx, e, func(snap publish.Snapshot) ([]publish.Change, error) {
		ed, rerr := ResolveEdits(snap, ResolveArgs{
			ID:          id,
			Decision:    decision,
			Plan:        plan,
			Note:        note,
			ResolvedTxt: resolvedTxt,
			StatusStamp: statusStamp,
			NewStamp:    newStamp,
			Actor:       actor,
			Detail:      detail,
			NowUTC:      nowUTC,
			Today:       today,
			Answer:      answer,
			Said:        said,
			SplitTitle:  splitTitle,
		})
		if rerr != nil {
			return nil, rerr
		}
		finalEdits = ed
		return ed.Changes, nil
	}, func() string {
		return fmt.Sprintf("tracker: %s resolve %s", id, decision)
	}, publish.Options{Guard: guard, Env: e.Environ})
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}

	if pullErr, perr := stateutil.PullMain(ctx, e); perr != nil {
		fmt.Fprintf(e.Stderr, "warning: fast-forward main: %v\n", perr)
	} else if pullErr != "" {
		fmt.Fprintf(e.Stderr, "warning: fast-forward main: %s\n", pullErr)
	}
	if mainRoot, mrErr := cli.MainRoot(ctx, e.RepoRoot, e.Environ); mrErr == nil {
		if rerr := plumbing.ReconcileStage(ctx, mainRoot, e.Environ, id); rerr != nil {
			fmt.Fprintf(e.Stderr, "warning: reconcile stage for %s: %v\n", id, rerr)
		}
	}

	if isRaft && decision == "abort" {
		branches := parkedBranches(ctx, e.RepoRoot, e.Environ, id)
		for _, br := range branches {
			prURL := lookupPR(ctx, e.RepoRoot, e.Environ, br)
			if prURL != "" {
				fmt.Fprintf(e.Stdout, "parked branch: %s (PR: %s)\n", br, prURL)
			} else {
				fmt.Fprintf(e.Stdout, "parked branch: %s\n", br)
			}
		}
	}
	if finalEdits.NewID != "" {
		fmt.Fprintf(e.Stdout, "resolved %s (%s; created %s)\n", id, decision, finalEdits.NewID)
	} else {
		fmt.Fprintf(e.Stdout, "resolved %s (%s)\n", id, decision)
	}
	return nil
}

func runRulings(ctx context.Context, e guardutil.Env, pos []string) error {
	if len(pos) < 1 {
		return stateutil.CLIFail("usage: rulings <id>")
	}
	id := pos[0]
	st, staged, serr := stateutil.FindStaged(ctx, e, id)
	if serr != nil {
		return serr
	}
	workRoot := e.RepoRoot
	if staged {
		workRoot = st.Dir
	} else {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "rulings", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if staged {
		tracker = store.NewTracker(workRoot, tracker.Registry)
	}
	item, err := tracker.Get(id)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	readNoteFor := func(dir string) (string, error) {
		rawBytes, rerr := os.ReadFile(filepath.Join(workRoot, filepath.FromSlash(dir), escalation.FileName))
		if rerr == nil {
			return string(rawBytes), nil
		}
		if origNote, _, ncode, nerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+dir+"/"+escalation.FileName); nerr == nil && ncode == 0 {
			return origNote, nil
		}
		return "", rerr
	}
	rawNote, err := readNoteFor(item.Dir)
	if err != nil && !store.IsRaftID(id) {
		// Active-raft layer review-exhausted stores escalation.md in the raft's folder.
		if docBytes, derr := os.ReadFile(filepath.Join(workRoot, filepath.FromSlash(item.Doc))); derr == nil {
			if raftID := strings.TrimSpace(cli.LenientFront(string(docBytes))["raft"]); raftID != "" {
				if raftItem, rerr := tracker.Get(raftID); rerr == nil {
					if rNote, nerr := readNoteFor(raftItem.Dir); nerr == nil {
						if parsed, perr := escalation.Parse(rNote); perr == nil && (parsed.Header.Layer == "" || parsed.Header.Layer == id) {
							rawNote = rNote
							err = nil
						}
					}
				}
			}
		}
	}
	if err != nil {
		return stateutil.CLIFailf("cannot read %s/%s: %v", item.Dir, escalation.FileName, err)
	}
	note, err := escalation.Parse(rawNote)
	if err != nil {
		return stateutil.CLIFailf("%s/%s: %v", item.Dir, escalation.FileName, err)
	}
	if note.Resolution == nil {
		return stateutil.CLIFailf("%s/%s has no ## Resolution yet", item.Dir, escalation.FileName)
	}
	targetDoc := item.Doc
	docAbs := filepath.Join(workRoot, filepath.FromSlash(targetDoc))
	rawDoc, err := os.ReadFile(docAbs)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	today := time.Now().UTC().Format("2006-01-02")
	updated, err := escalation.ApplyRulings(string(rawDoc), note, today)
	if err != nil && store.IsRaftID(id) && note.Header.Layer != "" && !strings.Contains(string(rawDoc), "## Open to the human") {
		if layerItem, lerr := tracker.Get(note.Header.Layer); lerr == nil {
			layerAbs := filepath.Join(workRoot, filepath.FromSlash(layerItem.Doc))
			if layerRaw, lrerr := os.ReadFile(layerAbs); lrerr == nil {
				if layerUpdated, luerr := escalation.ApplyRulings(string(layerRaw), note, today); luerr == nil {
					targetDoc = layerItem.Doc
					docAbs = layerAbs
					updated = layerUpdated
					err = nil
				}
			}
		}
	}
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if err := fsx.ReplaceFile(docAbs, []byte(updated), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "applied rulings to %s\n", targetDoc)
	return nil
}
