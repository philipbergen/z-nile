// Package worktree implements the native Go handlers for `./zn worktree` and `./zn worktree-prune`.
package worktree

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/scratch"
	"znile/internal/store"
)

// Entry describes one git worktree path and its checked-out branch (empty when detached).
type Entry struct {
	Path   string
	Branch string
}

var (
	raftIDRe    = regexp.MustCompile(`^R\d{4}$`)
	issueIDRe   = regexp.MustCompile(`^[fdc]\d{4}$`)
	namedTreeRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// List parses `git worktree list --porcelain` in dir into worktree entries.
func List(ctx context.Context, dir string, env []string) ([]Entry, error) {
	out, stderr, code, err := cli.GitRun(ctx, dir, env, "worktree", "list", "--porcelain")
	if err != nil || code != 0 {
		return nil, deliveryutil.GitFailure([]string{"worktree", "list", "--porcelain"}, code, out, stderr, err)
	}
	entries := make([]Entry, 0)
	var cur *Entry
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			entries = append(entries, Entry{Path: p})
			cur = &entries[len(entries)-1]
		} else if cur != nil {
			if b, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
				cur.Branch = b
			}
		}
	}
	return entries, nil
}

// Run executes `./zn worktree <R-id|name> [--from <ref>]` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := runWorktree(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "worktree", err)
	}
	return 0
}

func runWorktree(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: worktree <R-id|name>")
	}
	target := pos[0]
	root, err := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	branch := ""
	detach := false
	dirName := ""
	switch {
	case raftIDRe.MatchString(target):
		tracker, terr := store.OpenTracker(e.RepoRoot)
		if terr != nil {
			return stateutil.EngineErr(terr)
		}
		raft, ferr := tracker.Find(target)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if raft == nil {
			return stateutil.CLIFailf("%s is not in this tree; if it was just merged, run %s/zn sync", target, root)
		}
		if raft.State == store.StateDone {
			return stateutil.CLIFailf("%s is done", target)
		}
		dirName = target
		layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)
		if len(layers) > 0 {
			issues, _ := deliveryutil.OrderedMembers(e.RepoRoot, tracker, *raft)
			if top, ok := guardutil.TopLayer(issues, layers, ""); ok {
				branch = top.Name
			} else {
				branch = layers[len(layers)-1].Name
			}
		} else {
			detach = true
		}
	case issueIDRe.MatchString(target):
		return stateutil.CLIFail("give a raft id or a name")
	case len(target) <= 60 && namedTreeRe.MatchString(target):
		branch = target
		dirName = target
	default:
		return stateutil.CLIFailf("invalid worktree name: %s", target)
	}

	from := ""
	if vals := opts["--from"]; len(vals) > 0 && vals[0] != "" {
		from = vals[0]
		if raftIDRe.MatchString(target) {
			return stateutil.CLIFail("--from is for named worktrees")
		}
		if _, _, code, verr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "--quiet", from+"^{commit}"); verr != nil || code != 0 {
			return stateutil.CLIFailf("unknown ref %s", from)
		}
	}

	path := root + "/.worktree/" + dirName
	_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "worktree", "prune")
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "--prune", "origin")
	}
	entries, err := List(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	for _, w := range entries {
		if w.Path == path {
			if raftIDRe.MatchString(target) && branch != "" && w.Branch != branch {
				if st, _, sc, serr := cli.GitRun(ctx, path, e.Environ, "--no-optional-locks", "status", "--porcelain"); serr == nil && sc == 0 && st == "" {
					_, _, _, _ = cli.GitRun(ctx, path, e.Environ, "switch", "--quiet", branch)
				}
			}
			if serr := scratch.StampNoIndex(root + "/.worktree"); serr != nil {
				return stateutil.CLIFail(serr.Error())
			}
			fmt.Fprintln(e.Stdout, path)
			return nil
		}
		if branch != "" && w.Branch == branch {
			return stateutil.CLIFailf("%s is already used by worktree at %s", branch, w.Path)
		}
	}
	base := from
	if base == "" {
		if _, _, code, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show-ref", "--verify", "--quiet", "refs/remotes/origin/main"); rerr == nil && code == 0 {
			base = "origin/main"
		} else {
			base = "main"
		}
	}
	if detach {
		if gout, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "worktree", "add", "--detach", path, base); aerr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"worktree", "add", "--detach", path, base}, code, gout, stderr, aerr)
		}
	} else if branch != "" && refExists(ctx, e.RepoRoot, e.Environ, "refs/heads/"+branch) {
		trackOut, terr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "for-each-ref", "--format=%(upstream:track)", "refs/heads/"+branch)
		if terr != nil {
			return terr
		}
		if trackOut == "[gone]" {
			fmt.Fprintf(e.Stderr, "warning: the upstream of %s is gone (merged?); resuming it anyway: git branch -D %s gives a fresh start\n", branch, branch)
		}
		if gout, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "worktree", "add", path, branch); aerr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"worktree", "add", path, branch}, code, gout, stderr, aerr)
		}
	} else if branch != "" && refExists(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/"+branch) {
		if gout, stderr, code, berr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "--track", branch, "origin/"+branch); berr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"branch", "--track", branch, "origin/" + branch}, code, gout, stderr, berr)
		}
		if gout, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "worktree", "add", path, branch); aerr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"worktree", "add", path, branch}, code, gout, stderr, aerr)
		}
	} else {
		if gout, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "worktree", "add", "--no-track", "-b", branch, path, base); aerr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"worktree", "add", "--no-track", "-b", branch, path, base}, code, gout, stderr, aerr)
		}
	}
	if serr := scratch.StampNoIndex(root + "/.worktree"); serr != nil {
		return stateutil.CLIFail(serr.Error())
	}
	fmt.Fprintln(e.Stdout, path)
	return nil
}

func refExists(ctx context.Context, dir string, env []string, ref string) bool {
	_, _, code, err := cli.GitRun(ctx, dir, env, "show-ref", "--verify", "--quiet", ref)
	return err == nil && code == 0
}
