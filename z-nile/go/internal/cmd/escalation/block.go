package escalation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/escalation"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
)

// RunBlock executes `./zn block <id> <reason> [--layer <issue>]` and returns its exit code.
func RunBlock(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, map[string]bool{"--layer": true})
	if err := runBlock(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "block", err)
	}
	return 0
}

func currentSessionID(env []string) string {
	for _, pair := range guardutil.SessionVars {
		if v := cli.EnvLookup(env, pair[0]); v != "" {
			return v
		}
	}
	return ""
}

func runBlock(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) < 2 {
		return stateutil.CLIFail("usage: block <id> <reason> [--layer <issue>]")
	}
	id, reason := pos[0], pos[1]
	layerFlag := ""
	if vals := opts["--layer"]; len(vals) > 0 {
		layerFlag = vals[0]
	}

	st, staged, serr := stateutil.FindStaged(ctx, e, id)
	if serr != nil {
		return serr
	}
	workRoot := e.RepoRoot
	if staged {
		workRoot = st.Dir
	} else {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "block", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
	}
	if !escalation.IsReason(reason) {
		return stateutil.CLIFailf("unknown block reason %q (allowed: %s)", reason, strings.Join(escalation.Reasons, ", "))
	}
	if reason == "tripwire" && stateutil.ProvenanceHint(e.Environ).Agent {
		return stateutil.CLIFail("tripwire cannot be filed from an agent session; stop and report to the human")
	}
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("block needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}

	listed, blobs, _, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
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
	busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
	itemState := stateutil.StateOfPath(docPath)
	curStatus, _, _ := stateutil.EffectiveStatusOverlayFor(fm, string(itemState), blobs[docPath], busRecs, id)
	isRaft := store.IsRaftID(id)
	itemDir := path.Dir(docPath)

	// An issue in an active raft must block via its raft.
	if !isRaft && itemState == store.StateActive {
		raftID := fm["raft"]
		if raftID == "" {
			raftID = "<R-id>"
		}
		return stateutil.CLIFailf("%s is a member of active raft %s: block the raft instead with ./zn block %s %s --layer %s", id, raftID, raftID, reason, id)
	}

	refile := false
	if curStatus == "blocked" {
		if fm["blocked"] != "" && fm["blocked"] != reason {
			return stateutil.CLIFailf("%s is already blocked (%s), not %s", id, fm["blocked"], reason)
		}
		origNote, _, ncode, nerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+itemDir+"/"+escalation.FileName)
		if nerr == nil && ncode == 0 {
			if parsed, perr := escalation.Parse(origNote); perr == nil && parsed.Resolution == nil {
				return stateutil.CLIFailf("%s is already blocked with a readable %s", id, escalation.FileName)
			}
		}
		refile = true
	} else if curStatus != "preparing" && curStatus != "active" {
		return stateutil.CLIFailf("%s is %s on origin/main: only preparing or active items can be blocked", id, curStatus)
	}

	// Read and validate draft escalation.md from worktree or stage.
	workNotePath := filepath.Join(workRoot, filepath.FromSlash(itemDir), escalation.FileName)
	rawNoteBytes, err := os.ReadFile(workNotePath)
	if err != nil {
		return stateutil.CLIFailf("cannot read %s/%s: %v", itemDir, escalation.FileName, err)
	}
	rawNote := string(rawNoteBytes)
	parsedNote, err := escalation.Parse(rawNote)
	if err != nil {
		return stateutil.CLIFailf("%s/%s: %v", itemDir, escalation.FileName, err)
	}
	if err := escalation.Check(parsedNote, isRaft); err != nil {
		return stateutil.CLIFailf("%s/%s: %v", itemDir, escalation.FileName, err)
	}

	var activeMembers []string
	layer := ""
	if isRaft && itemState == store.StateActive {
		for _, mid := range frontmatter.IDList(fm["issues"]) {
			mp := stateutil.DocPath(listed, mid)
			if mp != "" && stateutil.StateOfPath(mp) == store.StateActive {
				activeMembers = append(activeMembers, mid)
			}
		}
		if layerFlag != "" {
			found := false
			for _, mid := range activeMembers {
				if mid == layerFlag {
					found = true
					break
				}
			}
			if !found {
				return stateutil.CLIFailf("--layer %s is not an active member of %s", layerFlag, id)
			}
			layer = layerFlag
		} else {
			if len(activeMembers) == 1 {
				layer = activeMembers[0]
			} else {
				return stateutil.CLIFailf("%s has %d active members (%s): pass --layer <issue>", id, len(activeMembers), strings.Join(activeMembers, ", "))
			}
		}
	}

	actor, err := stateutil.LiveActor(ctx, e.RepoRoot, e.Environ, nil)
	if err != nil {
		return err
	}
	session := currentSessionID(e.Environ)
	var openIDs []string
	if reason == "review-exhausted" {
		if localDoc, rerr := os.ReadFile(filepath.Join(workRoot, filepath.FromSlash(docPath))); rerr == nil {
			openIDs = query.OpenPending(string(localDoc))
		}
		if len(openIDs) == 0 && layer != "" {
			if lp := stateutil.DocPath(listed, layer); lp != "" {
				if localLayer, rerr := os.ReadFile(filepath.Join(workRoot, filepath.FromSlash(lp))); rerr == nil {
					openIDs = query.OpenPending(string(localLayer))
				}
			}
		}
		if len(openIDs) == 0 {
			openIDs = query.OpenPending(origDoc)
		}
		if len(openIDs) == 0 && layer != "" {
			if lp := stateutil.DocPath(listed, layer); lp != "" {
				if ldoc, _, lcode, lerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+lp); lerr == nil && lcode == 0 {
					openIDs = query.OpenPending(ldoc)
				}
			}
		}
	}
	fromState := curStatus
	if refile {
		fromState = "preparing"
		if itemState == store.StateActive {
			fromState = "active"
		}
	}
	stamped, err := escalation.Stamp(rawNote, escalation.Header{
		Item:    id,
		Reason:  reason,
		From:    fromState,
		Layer:   layer,
		Actor:   actor,
		Session: session,
		Open:    openIDs,
		When:    stateutil.NowProvenanceUTC(),
	})
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}

	stampVal, err := stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, "blocked")
	if err != nil {
		return err
	}

	guard := stateutil.GuardOptions(nil)
	guard.Escalation = true
	_, err = stateutil.PublishCommit(ctx, e, func(snap publish.Snapshot) ([]publish.Change, error) {
		ed, berr := BlockEdits(snap, BlockArgs{
			ID:            id,
			Reason:        reason,
			StatusStamp:   stampVal,
			StampedNote:   stamped,
			Refile:        refile,
			ActiveMembers: activeMembers,
		})
		if berr != nil {
			return nil, berr
		}
		return ed.Changes, nil
	}, func() string {
		return fmt.Sprintf("tracker: %s blocked %s", id, reason)
	}, publish.Options{Guard: guard, Env: e.Environ})
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}

	// Side effects after publish succeeds.
	_ = os.Remove(workNotePath)

	// Under ZN_DISPATCH, the step runs inside a write-jail and git wrapper that forbid touching
	// mainRoot; the dispatcher performs main sync, prompt.md removal, and claim removal outside the jail.
	if cli.EnvLookup(e.Environ, "ZN_DISPATCH") == "" {
		mainRoot, mrErr := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
		if isRaft && itemState == store.StateActive && mrErr == nil {
			_ = os.Remove(filepath.Join(mainRoot, filepath.FromSlash(itemDir), "prompt.md"))
			stateutil.RemoveClaim(mainRoot, id)
		}
		if pullErr, perr := stateutil.PullMain(ctx, e); perr != nil {
			fmt.Fprintf(e.Stderr, "warning: fast-forward main: %v\n", perr)
		} else if pullErr != "" {
			fmt.Fprintf(e.Stderr, "warning: fast-forward main: %s\n", pullErr)
		}
	}

	if isRaft && itemState == store.StateActive {
		branches := parkedBranches(ctx, e.RepoRoot, e.Environ, id)
		layerBranch := ""
		layerPR := ""
		for _, br := range branches {
			prURL := lookupPR(ctx, e.RepoRoot, e.Environ, br)
			if prURL != "" {
				fmt.Fprintf(e.Stdout, "parked branch: %s (PR: %s)\n", br, prURL)
			} else {
				fmt.Fprintf(e.Stdout, "parked branch: %s\n", br)
			}
			if layer != "" && strings.HasSuffix(br, "/"+layer) {
				layerBranch = br
				layerPR = prURL
			}
		}
		if layerBranch != "" && layerPR != "" {
			body := fmt.Sprintf("BLOCKED: %s: %s", reason, escalation.Question(parsedNote))
			if err := postPRComment(ctx, e.RepoRoot, e.Environ, layerBranch, body); err != nil {
				fmt.Fprintf(e.Stderr, "warning: could not comment on PR for %s: %v\n", layerBranch, err)
			}
		}
	}
	fmt.Fprintf(e.Stdout, "blocked %s (%s)\n", id, reason)
	return nil
}

func parkedBranches(ctx context.Context, dir string, env []string, raftID string) []string {
	seen := make(map[string]bool)
	var out []string
	if bOut, _, code, err := cli.GitRun(ctx, dir, env, "branch", "--list", "--format=%(refname:short)", raftID+"/*"); err == nil && code == 0 {
		for _, line := range strings.Split(bOut, "\n") {
			if b := strings.TrimSpace(line); b != "" && !seen[b] {
				seen[b] = true
				out = append(out, b)
			}
		}
	}
	if rOut, _, code, err := cli.GitRun(ctx, dir, env, "branch", "-r", "--list", "--format=%(refname:short)", "origin/"+raftID+"/*"); err == nil && code == 0 {
		for _, line := range strings.Split(rOut, "\n") {
			b := strings.TrimPrefix(strings.TrimSpace(line), "origin/")
			if b != "" && !seen[b] {
				seen[b] = true
				out = append(out, b)
			}
		}
	}
	return out
}

func lookupPR(ctx context.Context, dir string, env []string, branch string) string {
	cmd := exec.CommandContext(ctx, "gh", "pr", "list", "--head", branch, "--state", "open", "--json", "url", "--jq", ".[0].url")
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func postPRComment(ctx context.Context, dir string, env []string, branch, body string) error {
	cmd := exec.CommandContext(ctx, "gh", "pr", "comment", branch, "--body", body)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
