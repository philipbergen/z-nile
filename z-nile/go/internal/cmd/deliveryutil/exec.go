// Package deliveryutil provides shared delivery-lifecycle utilities for Wave C commands.
package deliveryutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/stateutil"
	"znile/internal/proc"
)

// ExitNotStarted is the gate-queue exit code when a check or gate did not start.
const ExitNotStarted = proc.ExitLockHeld

// LookPathInEnv delegates to stateutil.LookPathInEnv: a bare name resolves strictly against env's PATH and dir.
func LookPathInEnv(name, dir string, env []string) (string, error) {
	return stateutil.LookPathInEnv(name, dir, env)
}

// CommandInEnv delegates to stateutil.CommandInEnv: an exec.Cmd whose bare name resolves against env's PATH and dir.
func CommandInEnv(ctx context.Context, dir string, env []string, name string, args ...string) (*exec.Cmd, error) {
	return stateutil.CommandInEnv(ctx, dir, env, name, args...)
}

// StreamCommand runs a command in dir with env streaming stdout and stderr, returning ok and exit code.
func StreamCommand(ctx context.Context, dir string, env []string, stdout, stderr io.Writer, name string, args ...string) (bool, int) {
	cmd, err := CommandInEnv(ctx, dir, env, name, args...)
	if err != nil {
		if stderr != nil {
			_, _ = io.WriteString(stderr, err.Error()+"\n")
		}
		return false, 1
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	runErr := cmd.Run()
	if runErr == nil {
		return true, 0
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return false, exitErr.ExitCode()
	}
	if stderr != nil {
		_, _ = io.WriteString(stderr, runErr.Error()+"\n")
	}
	return false, 1
}

// CaptureCommand runs a command in dir with env capturing stdout and stderr, returning raw outputs and exit code.
func CaptureCommand(ctx context.Context, dir string, env []string, name string, args ...string) (stdout, stderr string, exitCode int, err error) {
	cmd, lookErr := CommandInEnv(ctx, dir, env, name, args...)
	if lookErr != nil {
		return "", "", -1, lookErr
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	if runErr != nil {
		code := -1
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			code = exitErr.ExitCode()
		}
		return outBuf.String(), errBuf.String(), code, runErr
	}
	return outBuf.String(), errBuf.String(), 0, nil
}

// WithEnvOverride delegates to stateutil.WithEnvOverride: env with key set to value, replacing any earlier value.
func WithEnvOverride(env []string, key, value string) []string {
	return stateutil.WithEnvOverride(env, key, value)
}

// GitLines runs git in dir with env and returns non-empty stdout lines.
func GitLines(ctx context.Context, dir string, env []string, args ...string) ([]string, error) {
	out, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return nil, errors.New(strings.TrimSpace(stderr))
	}
	lines := make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// NotStartedMessage is the line legacy Luau's sh.exitIfNotStarted writes to stderr before it exits 75.
const NotStartedMessage = "the gate did not start: another gate held the machine; run it again (./zn gate-queue shows who runs)"

// ExitGateNotStarted writes NotStartedMessage to stderr and returns ExitNotStarted, as sh.exitIfNotStarted does.
func ExitGateNotStarted(stderr io.Writer) int {
	if stderr == nil {
		stderr = os.Stderr
	}
	_, _ = io.WriteString(stderr, NotStartedMessage+"\n")
	return ExitNotStarted
}

// GitFailure formats a failed git run as legacy Luau's sh.git raises it: "git <args> failed (<code>):\n<stderr><stdout>".
func GitFailure(args []string, code int, stdout, stderr string, runErr error) error {
	if runErr != nil && code < 0 {
		return stateutil.EngineErr(fmt.Errorf("git %s failed: %v", strings.Join(args, " "), runErr))
	}
	return stateutil.EngineErr(fmt.Errorf("git %s failed (%d):\n%s%s", strings.Join(args, " "), code, stderr, stdout))
}

// Git runs git like legacy Luau's sh.git: it returns trimmed stdout, or GitFailure's engine error when git fails.
func Git(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	out, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return "", GitFailure(args, code, out, stderr, err)
	}
	return strings.TrimSpace(out), nil
}
