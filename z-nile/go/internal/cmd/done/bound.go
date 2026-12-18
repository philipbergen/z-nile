package done

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/store"
)

// finishBound is D1: it fetches origin and, when the raft is already bound on its main, runs the after-landing steps and
// says so; nothing is pushed and the worktree is left where it is. It reports whether it finished the raft.
func finishBound(ctx context.Context, e guardutil.Env, tracker *store.Tracker, id string) (bool, error) {
	if !cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		return false, nil
	}
	// best effort: a fetch that fails here fails again, with today's message, where done fetches before it lands
	if _, _, fCode, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
		return false, nil
	}
	sha, root := deliveryutil.BoundOnMain(ctx, e.RepoRoot, e.Environ, id, "origin/main")
	if sha == "" {
		return false, nil
	}
	if err := removeFocus(e); err != nil {
		return true, err
	}
	raft := store.Item{ID: id, Kind: store.KindRaft, State: store.StateDone, Root: root, Dir: store.DirFor(store.KindRaft, store.StateDone, id, root)}
	return true, afterLanding(ctx, e, tracker, raft, false, "already bound on main as "+sha)
}

// guessesWithoutApproval is D4's refusal for a member with any guess whose approval does not hold, "" otherwise.
func guessesWithoutApproval(dir string, tracker *store.Tracker, m store.Item) string {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Dir), "guesses.md"))
	if err != nil {
		return ""
	}
	list, perr := query.ParseGuesses(string(raw))
	if perr == nil && len(list) == 0 {
		return ""
	}
	gap, gerr := deliveryutil.ApprovalGap(dir, tracker.Registry, m)
	if gerr != nil {
		return fmt.Sprintf("%s has guesses with no approval (%s): ./zn approve %s", m.ID, gerr.Error(), m.ID)
	}
	if gap == "" {
		return ""
	}
	return fmt.Sprintf("%s has guesses with no approval (%s): ./zn approve %s", m.ID, gap, m.ID)
}
