package worktree

import (
	"context"
	"fmt"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/projects"
)

// RunPrune executes `./zn worktree-prune` and returns its exit code.
func RunPrune(ctx context.Context, env guardutil.Env, _ []string) int {
	e := env.Normalized()
	failed, err := runPrune(ctx, e)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "worktree-prune", err)
	}
	if failed {
		return 1
	}
	return 0
}

func runPrune(ctx context.Context, e guardutil.Env) (bool, error) {
	root, err := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return false, stateutil.EngineErr(err)
	}
	_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "worktree", "prune")
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "--prune", "origin")
	}
	base := "main"
	if refExists(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/main") {
		base = "origin/main"
	}
	hereOut, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--show-toplevel")
	if err != nil || code != 0 {
		return false, deliveryutil.GitFailure([]string{"rev-parse", "--show-toplevel"}, code, hereOut, stderr, err)
	}
	here := strings.TrimSpace(hereOut)
	prefix := root + "/.worktree/"
	baseReg, regErr := projects.AtEnv(ctx, root, e.Environ, base)
	if regErr != nil {
		return false, stateutil.CLIFailf("worktree-prune: %s", regErr.Error())
	}
	doneRoots := baseReg.AllRoots()
	isDone := func(name string) bool {
		for _, r := range doneRoots {
			out, _, c, gerr := cli.GitRun(ctx, root, e.Environ, "ls-tree", "-d", base, r+"/rafts/done/"+name)
			if gerr == nil && c == 0 && strings.TrimSpace(out) != "" {
				return true
			}
		}
		return false
	}

	entries, err := List(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return false, err
	}
	failed := false
	for _, w := range entries {
		name, ok := strings.CutPrefix(w.Path, prefix)
		if !ok || strings.Contains(name, "/") {
			continue
		}
		if !raftIDRe.MatchString(name) {
			fmt.Fprintf(e.Stdout, "kept %s (named worktree: remove it when its PR has merged)\n", w.Path)
			continue
		}
		if !isDone(name) {
			continue
		}
		if w.Path == here {
			fmt.Fprintf(e.Stdout, "skipped %s (it is the current directory)\n", w.Path)
			continue
		}
		_, rmErr, rmCode, rerr := cli.GitRun(ctx, root, e.Environ, "worktree", "remove", w.Path)
		if rerr == nil && rmCode == 0 {
			if w.Branch != "" {
				if _, berr := deliveryutil.Git(ctx, root, e.Environ, "-C", root, "branch", "-D", w.Branch); berr != nil {
					return false, berr
				}
			}
			fmt.Fprintf(e.Stdout, "removed %s\n", w.Path)
		} else {
			fmt.Fprintf(e.Stderr, "kept %s: %s\n", w.Path, strings.TrimSpace(rmErr))
			failed = true
		}
	}

	afterEntries, err := List(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return failed, err
	}
	for _, w := range afterEntries {
		if w.Path != root && !strings.HasPrefix(w.Path, prefix) {
			fmt.Fprintf(e.Stderr, "warning: %s is outside .worktree/: move it with git worktree move, or remove it\n", w.Path)
		}
	}
	return failed, nil
}
