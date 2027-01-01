package approve

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
)

type fileWrite struct {
	rel     string
	abs     string
	content []byte
}

type fileSnapshot struct {
	abs     string
	existed bool
	data    []byte
	mode    os.FileMode
}

const rollbackResetTimeout = 10 * time.Second

var indexLockBackoffs = []time.Duration{
	50 * time.Millisecond,
	100 * time.Millisecond,
	200 * time.Millisecond,
	400 * time.Millisecond,
	800 * time.Millisecond,
}

func isIndexLockError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "index.lock") && strings.Contains(msg, "file exists")
}

func mustGitRetryIndexLock(
	ctx context.Context,
	env guardutil.Env,
	backoffs []time.Duration,
	run func(context.Context, guardutil.Env, ...string) (string, error),
	args ...string,
) (string, error) {
	out, err := run(ctx, env, args...)
	for attempt := 0; err != nil && isIndexLockError(err) && attempt < len(backoffs); attempt++ {
		timer := time.NewTimer(backoffs[attempt])
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
		out, err = run(ctx, env, args...)
	}
	return out, err
}

func snapshotTargets(targets []fileWrite) ([]fileSnapshot, error) {
	snaps := make([]fileSnapshot, len(targets))
	for i, t := range targets {
		info, err := os.Stat(t.abs)
		if errors.Is(err, os.ErrNotExist) {
			snaps[i] = fileSnapshot{abs: t.abs}
			continue
		}
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(t.abs)
		if err != nil {
			return nil, err
		}
		snaps[i] = fileSnapshot{
			abs:     t.abs,
			existed: true,
			data:    data,
			mode:    info.Mode().Perm(),
		}
	}
	return snaps, nil
}

func rollbackFiles(snaps []fileSnapshot) error {
	var errs []error
	for i := len(snaps) - 1; i >= 0; i-- {
		s := snaps[i]
		if s.existed {
			if err := fsx.ReplaceFile(s.abs, s.data, s.mode); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if err := os.Remove(s.abs); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func wrapRollbackErr(primaryErr, rbErr error) error {
	if rbErr == nil {
		return primaryErr
	}
	return fmt.Errorf("%w (rollback failed: %v)", primaryErr, rbErr)
}

func writeAndCommitApprovalFiles(ctx context.Context, env guardutil.Env, targets []fileWrite, commitMsg string) error {
	return writeAndCommitApprovalFilesWith(ctx, env, indexLockBackoffs, stateutil.MustGit, targets, commitMsg)
}

func writeAndCommitApprovalFilesWith(
	ctx context.Context,
	env guardutil.Env,
	backoffs []time.Duration,
	run func(context.Context, guardutil.Env, ...string) (string, error),
	targets []fileWrite,
	commitMsg string,
) error {
	if len(targets) == 0 {
		return nil
	}
	snaps, err := snapshotTargets(targets)
	if err != nil {
		return err
	}
	for i, t := range targets {
		if err := fsx.ReplaceFile(t.abs, t.content, 0o644); err != nil {
			return wrapRollbackErr(err, rollbackFiles(snaps[:i]))
		}
	}
	relPaths := make([]string, len(targets))
	for i, t := range targets {
		relPaths[i] = t.rel
	}
	addArgs := append([]string{"add", "--"}, relPaths...)
	if _, err := mustGitRetryIndexLock(ctx, env, backoffs, run, addArgs...); err != nil {
		return wrapRollbackErr(err, rollbackFiles(snaps))
	}
	commitArgs := append([]string{"commit", "-q", "-m", commitMsg, "--"}, relPaths...)
	if _, err := mustGitRetryIndexLock(ctx, env, backoffs, run, commitArgs...); err != nil {
		baseCtx := ctx
		if baseCtx == nil {
			baseCtx = context.Background()
		}
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(baseCtx), rollbackResetTimeout)
		defer cancel()
		resetArgs := append([]string{"reset", "-q", "HEAD", "--"}, relPaths...)
		_, resetErr := mustGitRetryIndexLock(rollbackCtx, env, backoffs, run, resetArgs...)
		fileErr := rollbackFiles(snaps)
		return wrapRollbackErr(err, errors.Join(resetErr, fileErr))
	}
	return nil
}
