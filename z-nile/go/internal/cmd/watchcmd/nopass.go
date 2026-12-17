// Package watchcmd is the watch net: the worktree it runs the full suite in after a landing, the pass commit and the defect it
// publishes, and the line that says the last pass is stale.
package watchcmd

import (
	"context"

	"znile/internal/cmd/cli"
	"znile/internal/projects"
	"znile/internal/trackerstate"
	"znile/internal/watchmap"
)

const (
	// NoPassLimitSeconds is how far the newest source commit on main may lie ahead of the last pass commit before the pass is stale.
	NoPassLimitSeconds = 24 * 3600
	// PassSubject is the subject of the commit that records a pass.
	PassSubject = "watch-net: the suite passed"
)

// passedFiles hold the commit the net last passed on, newest layout first.
var passedFiles = []string{".trackers/watch-passed", "z-nile/watch-passed"}

// isTrackerPath reports whether a repo-relative path is tracker state: a pass record, the counter, or under a project root.
func isTrackerPath(path string, roots []string) bool {
	return trackerstate.Under(path, roots) || trackerstate.IsWatchPassed(path)
}

// ReadNoPassLine returns the stale-pass line of the checkout dir from origin/main as it was last fetched, "" when the pass is fresh or
// git cannot say. It reads only: it never fetches.
func ReadNoPassLine(ctx context.Context, dir string, env []string) string {
	passes, _, code, err := cli.GitRun(ctx, dir, env, "log", "-n", "20", "--format=%ct%x09%H%x09%s", "--grep=^"+PassSubject+"$", "origin/main")
	if err != nil || code != 0 {
		return ""
	}
	passed, sha, ok := watchmap.LastPass(passes)
	if !ok {
		return ""
	}
	log, _, code, err := cli.GitRun(ctx, dir, env, "log", "--first-parent", "-m", "--no-renames", "--name-only", "--format=%x01%ct", sha+"..origin/main")
	if err != nil || code != 0 {
		return ""
	}
	reg, err := projects.Load(dir)
	if err != nil {
		return ""
	}
	roots := reg.Roots()
	newest, ok := watchmap.NewestSource(log, func(path string) bool { return isTrackerPath(path, roots) })
	if !ok {
		return ""
	}
	return watchmap.NoPassLine(passed, newest, NoPassLimitSeconds)
}
