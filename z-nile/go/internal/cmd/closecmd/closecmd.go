// Package closecmd implements the tracker CLI `close` command (closing issues as won't do).
package closecmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
)

// IsLiveDependent reports whether document path with text is a live (non-done, non-retired, non-closed) item depending on id.
func IsLiveDependent(p, text, id string) bool {
	pid, rel, _, ok := publish.ItemPath(p)
	if !ok || pid == id || rel != pid+".md" || stateutil.StateOfPath(p) == store.StateDone {
		return false
	}
	if strings.Contains(p, "/rafts/retired/") {
		return false
	}
	fm := cli.LenientFront(text)
	if cli.IsClosed(fm) {
		return false
	}
	return slices.Contains(frontmatter.IDList(fm["depends_on"]), id)
}

// Run executes `zn close <issue> --reason "<why>" [--carry]` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "close", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) != 1 || pos[0] == "" {
		return stateutil.CLIFail(`usage: zn close <issue> --reason "<why>" [--carry]`)
	}
	id := pos[0]
	reasonArg := ""
	hasReason := false
	if vals := opts["--reason"]; len(vals) > 0 {
		reasonArg = vals[0]
		hasReason = true
	}
	if bad := stateutil.CheckCloseReason(reasonArg, hasReason); bad != "" {
		return stateutil.CLIFail(bad)
	}
	reason := strings.TrimSpace(reasonArg)
	carry := len(opts["--carry"]) > 0

	kind := "issue"
	if store.IsRaftID(id) {
		kind = "raft"
	}

	if carry {
		// a carried close edits this tree: never the main checkout (f0618 keeps --carry in a worktree)
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "close --carry", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
		pub := stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
		if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
			return err
		}
		tracker, err := store.OpenTracker(e.RepoRoot)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		item, err := tracker.Find(id)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		facts := stateutil.CloseFacts{
			ID:         id,
			Kind:       kind,
			Where:      "none",
			Dependents: []string{},
		}
		if item != nil {
			raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(item.Doc)))
			if rerr != nil {
				return stateutil.EngineErr(rerr)
			}
			fm := cli.LenientFront(string(raw))
			facts.Where = string(item.State)
			facts.Status = cli.EffectiveStatus(fm, string(item.State))
			facts.Raft = fm["raft"]
			for _, k := range []store.Kind{store.KindIssue, store.KindRaft} {
				all, aerr := tracker.All(k)
				if aerr != nil {
					return stateutil.EngineErr(aerr)
				}
				for _, other := range all {
					if other.State == store.StateDone {
						continue
					}
					ob, oerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(other.Doc)))
					if oerr != nil {
						return stateutil.EngineErr(oerr)
					}
					if IsLiveDependent(other.Doc, string(ob), id) {
						facts.Dependents = append(facts.Dependents, other.ID)
					}
				}
			}
			sort.Strings(facts.Dependents)
		}
		if refused := stateutil.CloseRefusal(facts, "this tree"); refused != "" {
			return stateutil.CLIFail(refused)
		}
		doc := item.Doc
		absDoc := filepath.Join(e.RepoRoot, filepath.FromSlash(doc))
		raw, err := os.ReadFile(absDoc)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		stamp, err := cli.CryptoStamp("closed")
		if err != nil {
			return stateutil.EngineErr(err)
		}
		edited, ok := stateutil.CloseEdit(string(raw), reason, stamp)
		if !ok {
			return stateutil.CLIFailf("%s has no frontmatter", doc)
		}
		if err := fsx.ReplaceFile(absDoc, []byte(edited), 0o644); err != nil {
			return stateutil.EngineErr(err)
		}
		fmt.Fprintf(e.Stdout, "closed %s in this tree (carried): commit it; it merges with this branch's pull request\n", id)
		return nil
	}

	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFailf(`close needs an origin remote (PICKMAN_PUBLISH=0 disables it): zn close %s --reason "<why>" --carry closes it in this tree`, id)
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}

	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		p := stateutil.DocPath(snap.Paths, id)
		text := ""
		hasText := false
		if p != "" {
			var rerr error
			text, hasText, rerr = snap.Read(p)
			if rerr != nil {
				return nil, rerr
			}
		}
		facts := stateutil.CloseFacts{
			ID:         id,
			Kind:       kind,
			Where:      "none",
			Dependents: []string{},
		}
		if p != "" && hasText {
			fm := cli.LenientFront(text)
			facts.Where = string(stateutil.StateOfPath(p))
			busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
			blob := stateutil.OriginBlobSHA(ctx, e.RepoRoot, e.Environ, p)
			facts.Status, _, _ = stateutil.EffectiveStatusOverlayFor(fm, facts.Where, blob, busRecs, id)
			facts.Raft = fm["raft"]

			grepArgs := make([]string, 0, len(snap.Roots)*2+10)
			grepArgs = append(grepArgs, "grep", "-l", "-w", "-e", id, "--and", "-e", "^depends_on:", snap.Base, "--")
			for _, root := range snap.Roots {
				grepArgs = append(grepArgs, root+"/issues/", root+"/rafts/")
			}
			grepOut, _, grepCode, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, grepArgs...)
			hits, grepErr := stateutil.GrepHits(grepOut, grepCode)
			if grepErr != nil {
				return nil, grepErr
			}
			prefix := snap.Base + ":"
			for _, hit := range hits {
				hp := strings.TrimPrefix(hit, prefix)
				dtext, okRead, _ := snap.Read(hp)
				dep, _, _, okPath := publish.ItemPath(hp)
				if okRead && okPath && IsLiveDependent(hp, dtext, id) && !slices.Contains(facts.Dependents, dep) {
					facts.Dependents = append(facts.Dependents, dep)
				}
			}
			sort.Strings(facts.Dependents)
		}
		if refused := stateutil.CloseRefusal(facts, "origin/main"); refused != "" {
			return nil, fmt.Errorf("%s", refused)
		}
		stamp, serr := cli.CryptoStamp("closed")
		if serr != nil {
			return nil, serr
		}
		edited, ok := stateutil.CloseEdit(text, reason, stamp)
		if !ok {
			return nil, fmt.Errorf("%s has no frontmatter", p)
		}
		return []publish.Change{{Path: p, Content: edited}}, nil
	}

	res, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: close %s won't do\n\nReason: %s", id, reason)
	}, publish.Options{
		Guard: stateutil.GuardOptions(nil),
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFailf("close: %s", perr.Error())
	}
	// worktree-free (f0618): the close went to origin/main alone; a clean main checkout is brought up to it
	if inMain, merr := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ); merr == nil && inMain {
		_, _ = stateutil.PullMain(ctx, e)
	}
	deliveryutil.CloseClosedIssueDraftPRs(ctx, e, id, reason)
	fmt.Fprintf(e.Stdout, "closed %s on origin/main (%s): %s\n", id, res.SHA, reason)
	return nil
}
