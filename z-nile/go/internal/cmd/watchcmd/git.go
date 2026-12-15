package watchcmd

import (
	"context"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/stateutil"
)

// gitLimit is the longest one git command of the net may take once it has its worktree: a push or a fetch over a slow network.
const gitLimit = 5 * time.Minute

// repo is git in one folder.
type repo struct {
	dir string
	env []string
}

// try runs git and gives its trimmed output, or all it said when it failed.
func (r repo) try(ctx context.Context, args ...string) (out string, said string, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	stdout, stderr, code, err := cli.GitRun(ctx, r.dir, r.env, args...)
	if err != nil && code < 0 {
		return "", err.Error(), false
	}
	return strings.TrimSpace(stdout), stderr + stdout, code == 0
}

// ok reports whether git succeeded.
func (r repo) ok(ctx context.Context, args ...string) bool {
	_, _, ok := r.try(ctx, args...)
	return ok
}

// must runs git and ends the command when it fails.
func (r repo) must(ctx context.Context, args ...string) (string, error) {
	out, said, ok := r.try(ctx, args...)
	if !ok {
		return "", stateutil.CLIFailf("git %s failed: %s", strings.Join(args, " "), said)
	}
	return out, nil
}

func linesOf(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func oneLine(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, " ")
}
