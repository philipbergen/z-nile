// Package focus implements the native Go handler for `./zn focus <issue-id>`.
package focus

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/store"
)

// Run executes `./zn focus <issue-id>` and returns its exit code.
func Run(_ context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if err := runFocus(e, pos); err != nil {
		return stateutil.WriteErr(e.Stderr, "focus", err)
	}
	return 0
}

func runFocus(e guardutil.Env, pos []string) error {
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: focus <issue-id>")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	issue, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.EngineErr(err)
	}
	cacheDir := filepath.Join(e.RepoRoot, ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	focusPath := filepath.Join(e.RepoRoot, filepath.FromSlash(deliveryutil.FocusFile))
	if err := fsx.ReplaceFile(focusPath, []byte(issue.ID), 0o644); err != nil {
		return stateutil.EngineErr(err)
	}
	fmt.Fprintf(e.Stdout, "focus: %s\n", issue.ID)
	return nil
}
