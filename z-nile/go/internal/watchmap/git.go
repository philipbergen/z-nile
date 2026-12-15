package watchmap

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"znile/internal/gitx"
)

const gitLimit = 30 * time.Second

// runGit runs git in dir and returns what it said and its exit code, -1 when it did not exit by itself.
func runGit(ctx context.Context, dir string, env []string, args ...string) (stdout, stderr string, code int, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	stdout, stderr, err = gitx.RunEnv(ctx, dir, env, nil, args...)
	if err != nil {
		code = -1
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			code = exit.ExitCode()
		}
	}
	return stdout, stderr, code, err
}
