package stateutil

import (
	"context"
	"fmt"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
)

// gitLimit bounds one git command of TryGit and MustGit: a fetch, or a push with its hooks, outlasts cli.GitRun's own limit.
const gitLimit = 5 * time.Minute

// TryGit runs git in the command's checkout and returns its trimmed outputs; ok is false when it fails, and stderr says why.
func TryGit(ctx context.Context, env guardutil.Env, args ...string) (stdout, stderr string, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	out, words, code, err := cli.GitRun(ctx, env.RepoRoot, env.Environ, args...)
	if code < 0 && err != nil && words == "" {
		words = err.Error()
	}
	return strings.TrimSpace(out), strings.TrimSpace(words), err == nil && code == 0
}

// MustGit runs git and returns its trimmed output, or an error with git's own words.
func MustGit(ctx context.Context, env guardutil.Env, args ...string) (string, error) {
	out, words, ok := TryGit(ctx, env, args...)
	if !ok {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), RemoteWords(ctx, env.RepoRoot, env.Environ, words))
	}
	return out, nil
}
