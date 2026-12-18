package mergetrain

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"znile/internal/gitx"
	"znile/internal/watchmap"
)

// ReplayResult is the commit a bind lands as on a base, or why it cannot.
type ReplayResult struct {
	Spec      string   // the commit to verify and push ("" when Conflicts or Rebuild is set)
	Conflicts []string // paths in conflict with the base
	Rebuild   string   // why the owner must build its bind again on the base, "" when not
}

// Replay returns the commit that lands bind on base: bind itself when base is bind's first parent, else a commit whose
// tree is base plus bind's change from its first parent, with bind's message and identity and parents base and bind^2.
// It writes git objects only.
func Replay(ctx context.Context, dir string, env []string, bind, base string) (ReplayResult, error) {
	meta, err := gitx.ReadCommit(ctx, dir, env, bind)
	if err != nil {
		return ReplayResult{}, err
	}
	if len(meta.Parents) != 2 {
		return ReplayResult{}, fmt.Errorf("%w: %s is not a binding commit (it has %d parents)", ErrUsage, bind, len(meta.Parents))
	}
	if base == meta.Parents[0] {
		return ReplayResult{Spec: bind}, nil
	}
	if watch, err := watchAhead(ctx, dir, env, meta.Parents[0], bind, base); err != nil {
		return ReplayResult{}, err
	} else if watch != "" {
		return ReplayResult{Rebuild: "main changed " + watch + " since the bind " + short(bind) + " was built"}, nil
	}
	res, err := gitx.MergeTreeWriteTreeEnv(ctx, dir, env, meta.Parents[0], base, bind)
	if errors.Is(err, gitx.ErrMergeConflict) {
		return ReplayResult{Conflicts: res.Conflicts}, nil
	}
	if err != nil {
		return ReplayResult{}, err
	}
	spec, err := gitx.CommitTreeParentsEnv(ctx, dir, env, res.TreeOID, []string{base, meta.Parents[1]}, meta.Message, meta.Identity)
	if err != nil {
		return ReplayResult{}, err
	}
	return ReplayResult{Spec: spec}, nil
}

// watchAhead is the first watch file base changed since bind's own base when the bind renames or deletes a path (its
// owner's watch-file upkeep rewrote only the watch files it saw), "" otherwise.
func watchAhead(ctx context.Context, dir string, env []string, from, bind, base string) (string, error) {
	out, stderr, err := gitx.RunEnv(ctx, dir, env, nil, "diff-tree", "-r", "--name-status", "-M", from, bind)
	if err != nil {
		return "", fmt.Errorf("git diff-tree: %s (%w)", strings.TrimSpace(stderr), err)
	}
	moves := false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "R") || strings.HasPrefix(line, "D") {
			moves = true
			break
		}
	}
	if !moves {
		return "", nil
	}
	out, stderr, err = gitx.RunEnv(ctx, dir, env, nil, "diff-tree", "-r", "--name-only", from, base)
	if err != nil {
		return "", fmt.Errorf("git diff-tree: %s (%w)", strings.TrimSpace(stderr), err)
	}
	for _, p := range strings.Split(out, "\n") {
		if p = strings.TrimSpace(p); p != "" && watchmap.IsWatch(p) {
			return p, nil
		}
	}
	return "", nil
}

// short is a commit id's first 12 characters.
func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
