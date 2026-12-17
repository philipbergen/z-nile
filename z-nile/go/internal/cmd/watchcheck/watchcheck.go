// Package watchcheck is `zn watch-check`: the gate's check of every watch file. It ports z-nile/watch-check.luau.
package watchcheck

import (
	"context"
	"fmt"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/watchmap"
)

// Run prints one problem per line and returns 1, or prints nothing and returns 0 when every watch file is sound.
func Run(_ context.Context, env guardutil.Env, _ []string) int {
	e := env.Normalized()
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
		return 1
	}
	if facts, problems := watchmap.BuildContext(e.RepoRoot, reg); facts == nil {
		fmt.Fprintln(e.Stderr, strings.Join(problems, "\n"))
		return 1
	}
	return 0
}
