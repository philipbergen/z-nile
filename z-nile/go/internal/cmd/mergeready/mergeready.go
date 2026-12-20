package mergeready

import (
	"context"
	"fmt"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/trackerstate"
)

const usage = "usage: ./zn merge-ready [<pr>] [--base <sha>] [--head <sha>] [--main <ref>]"

// Run executes `zn merge-ready`.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	opts, err := ParseArgs(args)
	if err != nil {
		fmt.Fprintf(env.Stderr, "merge-ready: %v\n%s\n", err, usage)
		return 2
	}
	if opts.Help {
		fmt.Fprintln(env.Stdout, usage)
		return 0
	}

	ctx, closeSession := gitx.StartSession(ctx)
	defer closeSession()

	headRef := opts.Head
	if headRef == "" {
		headRef = "HEAD"
	}
	mainRef := opts.Main
	if mainRef == "" {
		mainRef = "origin/main"
	}

	if opts.PR != "" {
		out, errOut, code, ghErr := deliveryutil.CaptureCommand(
			ctx, env.RepoRoot, env.Environ,
			"gh", "pr", "view", opts.PR, "--json", "headRefOid,baseRefName,state",
		)
		if ghErr != nil || code != 0 {
			msg := strings.TrimSpace(errOut)
			if msg == "" && ghErr != nil {
				msg = ghErr.Error()
			}
			if msg == "" {
				msg = fmt.Sprintf("exit %d", code)
			}
			fmt.Fprintf(env.Stderr, "merge-ready: gh pr view %s failed: %s\n", opts.PR, msg)
			return 1
		}
		prView, perr := ParsePRJSON(out)
		if perr != nil {
			fmt.Fprintf(env.Stderr, "merge-ready: %v\n", perr)
			return 1
		}
		if opts.Head != "" {
			headSHA, rerr := resolveCommit(ctx, env, opts.Head)
			if rerr != nil {
				fmt.Fprintf(env.Stderr, "merge-ready: %v\n", rerr)
				return 1
			}
			if !strings.EqualFold(headSHA, prView.HeadRefOid) {
				fmt.Fprintf(env.Stderr, "merge-ready: blocked: head mismatch (--head %s != PR %s headRefOid %s)\n", headSHA, opts.PR, prView.HeadRefOid)
				return 1
			}
		} else {
			headRef = prView.HeadRefOid
		}
	}

	headSHA, err := resolveCommit(ctx, env, headRef)
	if err != nil {
		fmt.Fprintf(env.Stderr, "merge-ready: %v\n", err)
		return 1
	}
	mainSHA, err := resolveCommit(ctx, env, mainRef)
	if err != nil {
		fmt.Fprintf(env.Stderr, "merge-ready: %v\n", err)
		return 1
	}

	prBase, err := mergeBase(ctx, env, headSHA, mainSHA)
	if err != nil {
		fmt.Fprintf(env.Stderr, "merge-ready: %v\n", err)
		return 1
	}
	if headSHA == mainSHA || prBase == headSHA {
		fmt.Fprintf(env.Stderr, "merge-ready: blocked: head %s is already in %s\n", headSHA, mainRef)
		return 1
	}

	mainBase := prBase
	if opts.Base != "" {
		baseSHA, berr := resolveCommit(ctx, env, opts.Base)
		if berr != nil {
			fmt.Fprintf(env.Stderr, "merge-ready: %v\n", berr)
			return 1
		}
		_, _, code, aerr := cli.GitRun(ctx, env.RepoRoot, env.Environ, "merge-base", "--is-ancestor", baseSHA, mainSHA)
		if aerr != nil || code != 0 {
			fmt.Fprintf(env.Stderr, "merge-ready: blocked: --base %s is not an ancestor of %s (%s)\n", baseSHA, mainRef, mainSHA)
			return 1
		}
		olderBase, merr := mergeBase(ctx, env, baseSHA, prBase)
		if merr != nil {
			fmt.Fprintf(env.Stderr, "merge-ready: %v\n", merr)
			return 1
		}
		mainBase = olderBase
	}

	if mainBase == mainSHA {
		fmt.Fprintf(env.Stdout, "merge-ready: ok (%s has not moved)\n", mainRef)
		return 0
	}

	var mainEntries []trackerstate.Entry
	commits := 0
	gitFn := func(gargs ...string) (string, bool) {
		out, _, code, gerr := cli.GitRun(ctx, env.RepoRoot, env.Environ, gargs...)
		if gerr != nil || code != 0 {
			return "", false
		}
		if len(gargs) >= 4 && gargs[0] == "diff-tree" && gargs[1] == "-r" && gargs[2] == "--raw" {
			entries, perr := trackerstate.ParseRaw(out)
			if perr != nil {
				return "", false
			}
			mainEntries = append(mainEntries, entries...)
			commits++
		}
		return strings.TrimRight(out, "\r\n"), true
	}
	rootsAt := func(ref string) ([]string, bool) {
		reg, rerr := projects.AtEnv(ctx, env.RepoRoot, env.Environ, ref)
		if rerr != nil {
			return nil, false
		}
		return reg.Roots(), true
	}

	if why := trackerstate.CheckEach(gitFn, mainBase, mainSHA, rootsAt, trackerstate.Options{Sequestered: true}, nil); why != "" {
		fmt.Fprintf(env.Stderr, "merge-ready: blocked: %s\n", why)
		return 1
	}

	prRaw, prErrOut, prCode, prGitErr := cli.GitRun(
		ctx, env.RepoRoot, env.Environ,
		"diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", prBase, headSHA,
	)
	if prGitErr != nil || prCode != 0 {
		msg := strings.TrimSpace(prErrOut)
		if msg == "" && prGitErr != nil {
			msg = prGitErr.Error()
		}
		fmt.Fprintf(env.Stderr, "merge-ready: could not read PR diff %s..%s: %s\n", prBase, headSHA, msg)
		return 1
	}
	prEntries, err := trackerstate.ParseRaw(prRaw)
	if err != nil {
		fmt.Fprintf(env.Stderr, "merge-ready: %v\n", err)
		return 1
	}

	if overlaps := Overlap(prEntries, mainEntries); len(overlaps) > 0 {
		for _, p := range overlaps {
			fmt.Fprintf(env.Stderr, "merge-ready: blocked: %s changed on both %s and the PR\n", p, mainRef)
		}
		return 1
	}

	fmt.Fprintf(env.Stdout, "merge-ready: ok (%d tracker-only commit(s) on %s, disjoint from PR)\n", commits, mainRef)
	return 0
}

func resolveCommit(ctx context.Context, env guardutil.Env, ref string) (string, error) {
	out, _, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || code != 0 {
		return "", fmt.Errorf("cannot resolve commit %q", ref)
	}
	sha := strings.TrimSpace(out)
	if sha == "" {
		return "", fmt.Errorf("cannot resolve commit %q", ref)
	}
	return sha, nil
}

func mergeBase(ctx context.Context, env guardutil.Env, a, b string) (string, error) {
	out, errOut, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, "merge-base", a, b)
	if err != nil || code != 0 {
		msg := strings.TrimSpace(errOut)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return "", fmt.Errorf("merge-base %s %s failed: %s", a, b, msg)
	}
	return strings.TrimSpace(out), nil
}
