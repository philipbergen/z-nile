package check

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/proofcache"
	"znile/internal/store"
)

// RunPromoteCheck executes `./zn promote-check <R-id|issue-id>` and returns its exit code. A staged item's runs in a
// throwaway clone with its stage laid over it (f0618).
func RunPromoteCheck(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) > 0 && pos[0] != "" {
		if st, item, found, err := stagedItem(ctx, e, pos[0]); err != nil {
			return stateutil.WriteErr(e.Stderr, "promote-check", err)
		} else if found {
			if err := promoteStaged(ctx, e, st, item); err != nil {
				return stateutil.WriteErr(e.Stderr, "promote-check", err)
			}
			return 0
		}
	}
	if err := runPromoteCheck(ctx, e, pos); err != nil {
		return stateutil.WriteErr(e.Stderr, "promote-check", err)
	}
	return 0
}

func runPromoteCheck(ctx context.Context, e guardutil.Env, pos []string) error {
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: promote-check <R-id|issue-id>")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.EngineErr(err)
	}
	var lintMembers []deliveryutil.CheckLintTarget
	var members []store.Item
	if raft.Kind == store.KindRaft {
		ms, merr := tracker.Members(raft.ID)
		if merr != nil {
			return stateutil.EngineErr(merr)
		}
		if raw := strings.TrimSpace(cli.EnvLookup(e.Environ, "ZN_BIND_MEMBERS")); raw != "" {
			byID := make(map[string]store.Item, len(ms))
			for _, m := range ms {
				byID[m.ID] = m
			}
			filtered := make([]store.Item, 0)
			for _, part := range strings.Split(raw, ",") {
				id := strings.TrimSpace(part)
				if id == "" {
					continue
				}
				m, ok := byID[id]
				if !ok {
					return stateutil.CLIFailf("ZN_BIND_MEMBERS: %s is not a member of %s", id, raft.ID)
				}
				filtered = append(filtered, m)
			}
			ms = filtered
		}
		members = ms
		lintMembers = make([]deliveryutil.CheckLintTarget, 0, len(ms))
		for _, m := range ms {
			lintMembers = append(lintMembers, deliveryutil.CheckLintTarget{Dir: m.Dir, ID: m.ID, Kind: m.Kind, State: m.State})
		}
	}
	lintProblems, err := deliveryutil.LintCheckItem(e.RepoRoot, deliveryutil.CheckLintTarget{Dir: raft.Dir, ID: raft.ID, Kind: raft.Kind, State: raft.State}, lintMembers)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if len(lintProblems) > 0 {
		for _, p := range lintProblems {
			fmt.Fprintf(e.Stderr, "check.sh lint: %s\n", p)
		}
		return stateutil.CLIFail("check.sh static lint failed (see above)")
	}
	pDir := proofcache.ProofDir(e.Environ)
	hasPDir := pDir != ""
	canCache := hasPDir && (deliveryutil.DoneGate(e.Environ) != "promoted" || cli.EnvLookup(e.Environ, "ZN_PROOF_CACHE_DIR") != "")
	recKey := ""
	recHead := ""
	recBlast := ""
	if canCache && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		var mDirs, mIDs []string
		if raft.Kind == store.KindRaft {
			mDirs = make([]string, 0, len(members))
			mIDs = make([]string, 0, len(members))
			for _, m := range members {
				mDirs = append(mDirs, m.Dir)
				mIDs = append(mIDs, m.ID)
			}
		}
		if inp, okIn := proofcache.ComputePromoteInput(ctx, e.RepoRoot, e.Environ, raft.ID, string(raft.Kind), raft.Dir, mDirs, mIDs); okIn {
			if key, okK := proofcache.PromoteCheckKey(inp); okK {
				if _, hit := proofcache.ReadReceipt(pDir, key, proofcache.KindPromoteCheck); hit {
					fmt.Fprintf(e.Stdout, "proof-cache: hit promote-check %s (%s)\n", raft.ID, key[:12])
					fmt.Fprintln(e.Stdout, "promote-check OK")
					return nil
				}
				if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 {
					recKey = key
					recHead = strings.TrimSpace(hOut)
					recBlast = inp.BlastDigest
				}
			}
		}
	}
	fmt.Fprintf(e.Stdout, "=== %s: dry-run promotion of acceptance specs (type check + meta + spec-isolation)\n", raft.ID)
	items := members
	if raft.Kind != store.KindRaft {
		items, err = deliveryutil.PromotedItems(tracker, *raft)
		if err != nil {
			return stateutil.EngineErr(err)
		}
	}
	copied, ok, checkErr := withPromotedCopies(ctx, e, tracker, *raft, items, func(specs []string) (bool, error) {
		fmt.Fprintf(e.Stdout, "copied %d acceptance specs\n", len(specs))
		resOK, _, cerr := deliveryutil.PromotedChecksAll(ctx, e, tracker, *raft, specs, false)
		return resOK, cerr
	})
	_ = copied
	if checkErr != nil {
		return stateutil.EngineErr(checkErr)
	}
	if !ok {
		return stateutil.CLIFail("promoted acceptance specs would break tests/ (see above)")
	}
	if recKey != "" && recHead != "" && recBlast != "" && hasPDir && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 && strings.TrimSpace(hOut) == recHead {
			proofcache.WriteReceipt(pDir, proofcache.Receipt{
				Version:  proofcache.Version,
				Key:      recKey,
				Kind:     proofcache.KindPromoteCheck,
				OK:       true,
				Head:     recHead,
				BlastSHA: recBlast,
			})
		}
	}
	fmt.Fprintln(e.Stdout, "promote-check OK")
	return nil
}

func withPromotedCopies(ctx context.Context, e guardutil.Env, tracker *store.Tracker, _ store.Item, items []store.Item, fn func([]string) (bool, error)) ([]string, bool, error) {
	copied := make([]string, 0)
	for _, m := range items {
		acc := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir), "acceptance")
		destRel := deliveryutil.PromotedDir(tracker.Registry, m)
		dest := filepath.Join(e.RepoRoot, filepath.FromSlash(destRel))
		if guardutil.IsDir(acc) && !guardutil.IsDir(dest) {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return nil, false, err
			}
			entries, rerr := os.ReadDir(acc)
			if rerr != nil {
				return nil, false, rerr
			}
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				raw, ferr := os.ReadFile(filepath.Join(acc, ent.Name()))
				if ferr != nil {
					return nil, false, ferr
				}
				if werr := os.WriteFile(filepath.Join(dest, ent.Name()), raw, 0o644); werr != nil {
					return nil, false, werr
				}
				if strings.HasSuffix(ent.Name(), ".spec.luau") {
					copied = append(copied, destRel+"/"+ent.Name())
				}
			}
		}
	}
	defer func() {
		for _, m := range items {
			destRel := deliveryutil.PromotedDir(tracker.Registry, m)
			dest := filepath.Join(e.RepoRoot, filepath.FromSlash(destRel))
			if guardutil.IsDir(dest) {
				if _, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-files", "--error-unmatch", destRel); err != nil || code != 0 {
					_ = os.RemoveAll(dest)
				}
			}
		}
	}()
	ok, err := fn(copied)
	return copied, ok, err
}
