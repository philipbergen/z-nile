// Package designrecord implements the native Go handler for `./zn design-record <issue-id>`.
package designrecord

import (
	"context"
	"fmt"
	"os"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

// Run executes `./zn design-record <issue-id>` and returns its exit code.
func Run(ctx context.Context, pos []string, _ map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	fail := func(msg string) int {
		fmt.Fprintln(stderr, msg)
		return 1
	}

	if len(pos) != 1 || !store.IsIssueID(pos[0]) {
		return fail("usage: design-record <issue-id> (issue IDs only, e.g. c0010, f0010, d0010)")
	}
	id := pos[0]
	e := guardutil.Env{
		RepoRoot: dir,
		Environ:  opts.Env,
		Stdout:   stdout,
		Stderr:   stderr,
	}

	var files map[string]string
	inMain, _ := cli.InMainCheckout(ctx, dir, opts.Env)
	if inMain && cli.HasOrigin(ctx, dir, opts.Env) {
		st, found, serr := stateutil.FindStaged(ctx, e, id)
		if serr != nil {
			return fail("design-record: " + serr.Error())
		}
		if !found {
			return fail(fmt.Sprintf("design-record must run in the prep worktree or with a stage for %s", id))
		}
		view, verr := stateutil.OpenStageView(ctx, opts.Env, st)
		if verr != nil {
			return fail("design-record: " + verr.Error())
		}
		defer view.Close()
		item, gerr := view.Tracker.Get(id)
		if gerr != nil {
			return fail("design-record: " + gerr.Error())
		}
		var ferr error
		files, ferr = stateutil.FolderFilesOnDisk(view.Dir, item.Dir)
		if ferr != nil {
			return fail("design-record: " + ferr.Error())
		}
	} else {
		tracker, err := store.OpenTracker(dir)
		if err != nil {
			return fail("design-record: " + err.Error())
		}
		item, gerr := tracker.Get(id)
		if gerr != nil {
			return fail("design-record: " + gerr.Error())
		}
		var ferr error
		files, ferr = stateutil.GitFolderFiles(ctx, dir, opts.Env, item.Dir, false)
		if ferr != nil {
			return fail("design-record: " + ferr.Error())
		}
	}

	fmt.Fprintln(stdout, stateutil.DesignRecord(id, files))
	return 0
}
