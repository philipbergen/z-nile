// Package sync brings origin/main into a checkout: `zn sync` fast-forwards the main checkout and renews what it shows, and merges into a
// worktree; `zn sync --fetch` only updates origin/main.
package sync

import (
	"context"
	"fmt"
	"os"

	"znile/internal/cmd/approve"
	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/reap"
	"znile/internal/cmd/stateutil"
)

// Options are what a caller replaces of the steps around the fetch and the merge; nil is the real one. When one of the four of the page
// and the facts is given, each of the four runs by itself; when none is, one read of the tracker serves them all.
type Options struct {
	ReapAuto         func(ctx context.Context, env guardutil.Env)
	BoardHTML        func(ctx context.Context, env guardutil.Env, mainRoot string) error
	RefreshApprovals func(ctx context.Context, env guardutil.Env, mainRoot string) error
	RefreshThemes    func(ctx context.Context, env guardutil.Env, mainRoot, commit string) error
	RefreshUnits     func(ctx context.Context, env guardutil.Env, mainRoot, commit string) error
}

// Run executes `zn sync [--fetch]` in env and returns the exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	return RunWithOptions(ctx, env, args, Options{})
}

// RunWithOptions is Run with steps replaced.
func RunWithOptions(ctx context.Context, env guardutil.Env, args []string, opts Options) int {
	env = env.Normalized()
	if env.Environ == nil {
		env.Environ = os.Environ()
	}
	_, flags := cli.ParseFlags(args, nil)
	if err := run(ctx, env, len(flags["--fetch"]) > 0, opts); err != nil {
		return stateutil.WriteErr(env.Stderr, "sync", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env, fetchOnly bool, opts Options) error {
	if opts.ReapAuto == nil {
		opts.ReapAuto = reapAuto
	}
	opts.ReapAuto(ctx, env)
	if _, err := stateutil.MustGit(ctx, env, "fetch", "--quiet", "origin", "main"); err != nil {
		return err
	}
	if !fetchOnly {
		if err := bring(ctx, env, opts); err != nil {
			return err
		}
	}
	short, err := stateutil.MustGit(ctx, env, "rev-parse", "--short", "origin/main")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(env.Stdout, "synced to %s\n", short)
	return err
}

// reapAuto stops what an earlier session left running. Its exit code is its own report's, never this command's.
func reapAuto(ctx context.Context, env guardutil.Env) {
	reap.Run(ctx, []string{"--auto"}, reap.Runner{Dir: env.RepoRoot, Env: env.Environ, Stdout: env.Stdout, Stderr: env.Stderr, UID: os.Getuid()})
}

// bring fast-forwards the main checkout, or merges into a worktree, where the records of both sides are united.
func bring(ctx context.Context, env guardutil.Env, opts Options) error {
	top, err := stateutil.MustGit(ctx, env, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	mainRoot, err := cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	if err != nil {
		return err
	}
	if top != mainRoot {
		return stateutil.MergeOrigin(ctx, env.RepoRoot, env.Environ)
	}
	before, err := stateutil.MustGit(ctx, env, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if _, err := stateutil.MustGit(ctx, env, "pull", "--quiet", "--ff-only"); err != nil {
		return err
	}
	after, err := stateutil.MustGit(ctx, env, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if err := stateutil.SweepStale(ctx, mainRoot, env.Environ, env.Stderr, before, after); err != nil {
		return err
	}
	refresh(ctx, env, mainRoot, opts)
	return nil
}

func boardHTML(ctx context.Context, env guardutil.Env, mainRoot string) error {
	page, _, _, err := board.BuildHTML(ctx, env, mainRoot, board.Deps{})
	if err != nil {
		return err
	}
	return board.WriteMainBoardHTML(mainRoot, page)
}

// refresh renews the main checkout's page and the app's facts. What fails is a warning: the checkout is in sync without it.
func refresh(ctx context.Context, env guardutil.Env, mainRoot string, opts Options) {
	warn := func(form string, err error) {
		if err != nil {
			board.Warn(env, form, err)
		}
	}
	if opts.BoardHTML == nil && opts.RefreshApprovals == nil && opts.RefreshThemes == nil && opts.RefreshUnits == nil {
		warn(board.WarnPage, board.RefreshMainCheckout(ctx, env, mainRoot, board.Deps{RefreshApprovals: approve.Refresh}))
		return
	}
	if opts.BoardHTML == nil {
		opts.BoardHTML = boardHTML
	}
	if opts.RefreshApprovals == nil {
		opts.RefreshApprovals = approve.Refresh
	}
	if opts.RefreshThemes == nil {
		opts.RefreshThemes = board.RefreshThemes
	}
	if opts.RefreshUnits == nil {
		opts.RefreshUnits = board.RefreshUnits
	}
	commit, _, ok := stateutil.TryGit(ctx, env, "rev-parse", "--short", "HEAD")
	if !ok {
		commit = "" // the facts name no commit
	}
	warn(board.WarnPage, opts.BoardHTML(ctx, env, mainRoot))
	warn(board.WarnApprovals, opts.RefreshApprovals(ctx, env, mainRoot))
	warn(board.WarnThemes, opts.RefreshThemes(ctx, env, mainRoot, commit))
	warn(board.WarnUnits, opts.RefreshUnits(ctx, env, mainRoot, commit))
}
