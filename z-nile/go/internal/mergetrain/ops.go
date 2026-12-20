package mergetrain

import (
	"context"
	"strings"
	"time"

	"znile/internal/gitx"
)

// GitOps is Ops on a repository: every call runs git in Dir with Env and is a read, or writes objects only.
type GitOps struct {
	Dir string
	Env []string
}

// Replay replays bind onto base (Replay).
func (g GitOps) Replay(ctx context.Context, bind, base string) (ReplayResult, error) {
	return Replay(ctx, g.Dir, g.Env, bind, base)
}

// RemoteMain is origin's main, read with git ls-remote.
func (g GitOps) RemoteMain(ctx context.Context) (string, error) {
	return gitx.LsRemoteRef(ctx, g.Dir, g.Env, "origin", "refs/heads/main")
}

// HasCommit reports whether the object store holds sha as a commit.
func (g GitOps) HasCommit(ctx context.Context, sha string) bool {
	if sha == "" || strings.HasPrefix(sha, "-") {
		return false
	}
	_, _, err := gitx.RunEnv(ctx, g.Dir, g.Env, nil, "cat-file", "-e", sha+"^{commit}")
	return err == nil
}

// Contains reports whether ancestor is an ancestor of descendant (git merge-base --is-ancestor).
func (g GitOps) Contains(ctx context.Context, ancestor, descendant string) bool {
	if ancestor == "" || descendant == "" || strings.HasPrefix(ancestor, "-") || strings.HasPrefix(descendant, "-") {
		return false
	}
	_, _, err := gitx.RunEnv(ctx, g.Dir, g.Env, nil, "merge-base", "--is-ancestor", ancestor, descendant)
	return err == nil
}

// Parents is a commit's parents (git cat-file).
func (g GitOps) Parents(ctx context.Context, sha string) ([]string, error) {
	m, err := gitx.ReadCommit(ctx, g.Dir, g.Env, sha)
	if err != nil {
		return nil, err
	}
	return m.Parents, nil
}

// Now is the wall clock.
func (GitOps) Now() time.Time { return time.Now() }
