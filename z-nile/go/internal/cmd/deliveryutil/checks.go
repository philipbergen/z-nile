package deliveryutil

import (
	"context"
	"fmt"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/proofcache"
	"znile/internal/store"
)

// RefuseListMode returns a CLI refusal when AC_LIST is set and non-empty.
func RefuseListMode(env []string) error {
	if v := cli.EnvLookup(env, "AC_LIST"); v != "" {
		return stateutil.CLIFail("AC_LIST is set: checks would only be listed, not run; unset it")
	}
	return nil
}

// RunCheck validates list mode, lints check.sh paths/sequestration, and streams bash <item.Dir>/check.sh: true only when it exits 0.
func RunCheck(ctx context.Context, env guardutil.Env, item store.Item, members []store.Item) (bool, error) {
	e := env.Normalized()
	if err := RefuseListMode(e.Environ); err != nil {
		return false, err
	}
	var lintMembers []CheckLintTarget
	if item.Kind == store.KindRaft {
		lintMembers = make([]CheckLintTarget, 0, len(members))
		for _, m := range members {
			lintMembers = append(lintMembers, CheckLintTarget{Dir: m.Dir, ID: m.ID, Kind: m.Kind, State: m.State})
		}
	}
	problems, err := LintCheckItem(e.RepoRoot, CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State}, lintMembers)
	if err != nil {
		return false, err
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintf(e.Stderr, "check.sh lint: %s\n", p)
		}
		return false, nil
	}

	pDir := proofcache.ProofDir(e.Environ)
	hasPDir := pDir != ""
	canCache := hasPDir && (DoneGate(e.Environ) != "promoted" || cli.EnvLookup(e.Environ, "ZN_PROOF_CACHE_DIR") != "")
	recKey := ""
	recHead := ""
	recBlast := ""
	if canCache && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		var mDirs, mIDs []string
		if item.Kind == store.KindRaft {
			mDirs = make([]string, 0, len(members))
			mIDs = make([]string, 0, len(members))
			for _, m := range members {
				mDirs = append(mDirs, m.Dir)
				mIDs = append(mIDs, m.ID)
			}
		}
		if inp, okIn := proofcache.ComputeItemInput(ctx, e.RepoRoot, e.Environ, item.ID, string(item.Kind), item.Dir, mDirs, mIDs); okIn {
			if key, okK := proofcache.ItemCheckKey(inp); okK {
				if _, hit := proofcache.ReadReceipt(pDir, key, proofcache.KindItemCheck); hit {
					fmt.Fprintf(e.Stdout, "proof-cache: hit item-check %s (%s)\n", item.ID, key[:12])
					return true, nil
				}
				if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 {
					recKey = key
					recHead = strings.TrimSpace(hOut)
					recBlast = inp.BlastDigest
				}
			}
		}
	}

	fmt.Fprintf(e.Stdout, "\n=== %s check.sh\n", item.ID)
	if ok, _ := StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "bash", item.Dir+"/check.sh"); ok {
		if recKey != "" && recHead != "" && recBlast != "" && hasPDir && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
			if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 && strings.TrimSpace(hOut) == recHead {
				proofcache.WriteReceipt(pDir, proofcache.Receipt{
					Version:  proofcache.Version,
					Key:      recKey,
					Kind:     proofcache.KindItemCheck,
					OK:       true,
					Head:     recHead,
					BlastSHA: recBlast,
				})
			}
		}
		return true, nil
	}
	return false, nil
}
