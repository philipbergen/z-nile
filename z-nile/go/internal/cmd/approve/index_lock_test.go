package approve

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
)

func TestIsIndexLockError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "git index.lock exists",
			err:  errors.New("fatal: Unable to create '/tmp/repo/.git/worktrees/R0593/index.lock': File exists."),
			want: true,
		},
		{
			name: "case insensitive match",
			err:  errors.New("UNABLE TO CREATE INDEX.LOCK: FILE EXISTS"),
			want: true,
		},
		{
			name: "index.lock without file exists",
			err:  errors.New("fatal: Unable to create 'index.lock': Permission denied"),
			want: false,
		},
		{
			name: "file exists without index.lock",
			err:  errors.New("fatal: Unable to create 'packed-refs.lock': File exists."),
			want: false,
		},
		{
			name: "hook failure",
			err:  errors.New("simulated pre-commit failure"),
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isIndexLockError(tc.err); got != tc.want {
				t.Fatalf("isIndexLockError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestMustGitRetryIndexLock(t *testing.T) {
	t.Parallel()

	lockErr := errors.New("fatal: Unable to create '/repo/.git/index.lock': File exists.")
	fastBackoffs := []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}

	t.Run("succeeds on first attempt", func(t *testing.T) {
		t.Parallel()
		calls := 0
		out, err := mustGitRetryIndexLock(context.Background(), guardutil.Env{}, fastBackoffs, func(_ context.Context, _ guardutil.Env, _ ...string) (string, error) {
			calls++
			return "ok", nil
		}, "add", "--", "a.md")
		if err != nil || out != "ok" || calls != 1 {
			t.Fatalf("got out=%q err=%v calls=%d, want ok/nil/1", out, err, calls)
		}
	})

	t.Run("retries transient lock until cleared", func(t *testing.T) {
		t.Parallel()
		calls := 0
		out, err := mustGitRetryIndexLock(context.Background(), guardutil.Env{}, fastBackoffs, func(_ context.Context, _ guardutil.Env, _ ...string) (string, error) {
			calls++
			if calls < 3 {
				return "", lockErr
			}
			return "done", nil
		}, "add", "--", "a.md")
		if err != nil || out != "done" || calls != 3 {
			t.Fatalf("got out=%q err=%v calls=%d, want done/nil/3", out, err, calls)
		}
	})

	t.Run("does not retry non-lock errors", func(t *testing.T) {
		t.Parallel()
		calls := 0
		hookErr := errors.New("pre-commit hook rejected commit")
		_, err := mustGitRetryIndexLock(context.Background(), guardutil.Env{}, fastBackoffs, func(_ context.Context, _ guardutil.Env, _ ...string) (string, error) {
			calls++
			return "", hookErr
		}, "commit")
		if !errors.Is(err, hookErr) || calls != 1 {
			t.Fatalf("got err=%v calls=%d, want hookErr/1", err, calls)
		}
	})

	t.Run("exhausts backoffs and returns last error", func(t *testing.T) {
		t.Parallel()
		calls := 0
		_, err := mustGitRetryIndexLock(context.Background(), guardutil.Env{}, fastBackoffs, func(_ context.Context, _ guardutil.Env, _ ...string) (string, error) {
			calls++
			return "", fmt.Errorf("attempt %d: %w", calls, lockErr)
		}, "add")
		wantCalls := 1 + len(fastBackoffs)
		if calls != wantCalls {
			t.Fatalf("got calls=%d, want %d", calls, wantCalls)
		}
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("attempt %d:", wantCalls)) {
			t.Fatalf("expected last attempt error, got %v", err)
		}
	})

	t.Run("returns ctx.Err immediately on cancellation during backoff", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := 0
		start := time.Now()
		_, err := mustGitRetryIndexLock(ctx, guardutil.Env{}, []time.Duration{5 * time.Second}, func(_ context.Context, _ guardutil.Env, _ ...string) (string, error) {
			calls++
			go func() {
				time.Sleep(10 * time.Millisecond)
				cancel()
			}()
			return "", lockErr
		}, "add")
		if err == nil || !strings.Contains(err.Error(), "context canceled") {
			t.Fatalf("expected context canceled error, got %v", err)
		}
		if calls != 1 {
			t.Fatalf("expected 1 call before cancel, got %d", calls)
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("cancellation waited too long: %v", elapsed)
		}
	})
}

func TestWriteAndCommitApprovalFilesRollback(t *testing.T) {
	t.Parallel()

	t.Run("aborts before writing when snapshot fails with non-NotExist error", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		first := filepath.Join(dir, "first.md")
		badDir := filepath.Join(dir, "is-a-dir")
		if err := os.Mkdir(badDir, 0o755); err != nil {
			t.Fatal(err)
		}

		err := writeAndCommitApprovalFilesWith(context.Background(), guardutil.Env{RepoRoot: dir}, nil, func(_ context.Context, _ guardutil.Env, _ ...string) (string, error) {
			t.Fatalf("git should not be called when snapshot fails")
			return "", nil
		}, []fileWrite{
			{rel: "first.md", abs: first, content: []byte("new")},
			{rel: "is-a-dir", abs: badDir, content: []byte("x")},
		}, "tracker: approve c0001")
		if err == nil {
			t.Fatalf("expected snapshot error, got nil")
		}
		if _, statErr := os.Stat(first); !os.IsNotExist(statErr) {
			t.Fatalf("expected first.md not to be written before snapshot error, statErr=%v", statErr)
		}
	})

	t.Run("rolls back earlier writes on mid-write ReplaceFile error and preserves mode", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		existing := filepath.Join(dir, "existing.md")
		if err := os.WriteFile(existing, []byte("original-content"), 0o600); err != nil {
			t.Fatal(err)
		}
		created := filepath.Join(dir, "created.md")
		missingParent := filepath.Join(dir, "no-such-dir", "fail.md")

		err := writeAndCommitApprovalFilesWith(context.Background(), guardutil.Env{RepoRoot: dir}, nil, func(_ context.Context, _ guardutil.Env, _ ...string) (string, error) {
			t.Fatalf("git should not be called when ReplaceFile fails")
			return "", nil
		}, []fileWrite{
			{rel: "existing.md", abs: existing, content: []byte("modified")},
			{rel: "created.md", abs: created, content: []byte("new-file")},
			{rel: "no-such-dir/fail.md", abs: missingParent, content: []byte("boom")},
		}, "tracker: approve c0001")
		if err == nil {
			t.Fatalf("expected ReplaceFile error, got nil")
		}
		got, readErr := os.ReadFile(existing)
		if readErr != nil || string(got) != "original-content" {
			t.Fatalf("expected existing.md restored, got %q err=%v", string(got), readErr)
		}
		info, statErr := os.Stat(existing)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("expected existing.md mode 0600 preserved, got %#o", info.Mode().Perm())
		}
		if _, statErr := os.Stat(created); !os.IsNotExist(statErr) {
			t.Fatalf("expected created.md removed on rollback, statErr=%v", statErr)
		}
	})

	t.Run("commit failure restores files and wraps reset error when git reset also hits index.lock", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		existing := filepath.Join(dir, "provenance.md")
		if err := os.WriteFile(existing, []byte("orig-prov"), 0o600); err != nil {
			t.Fatal(err)
		}
		created := filepath.Join(dir, "approval.md")

		commitErr := errors.New("pre-commit hook failed")
		resetLockErr := errors.New("fatal: Unable to create '/repo/.git/index.lock': File exists.")
		resetCalls := 0
		var resetArgs []string

		runGit := func(_ context.Context, _ guardutil.Env, args ...string) (string, error) {
			switch args[0] {
			case "add":
				return "", nil
			case "commit":
				return "", commitErr
			case "reset":
				resetCalls++
				resetArgs = append([]string(nil), args...)
				return "", resetLockErr
			default:
				return "", fmt.Errorf("unexpected git command: %v", args)
			}
		}

		backoffs := []time.Duration{time.Millisecond, time.Millisecond}
		err := writeAndCommitApprovalFilesWith(context.Background(), guardutil.Env{RepoRoot: dir}, backoffs, runGit, []fileWrite{
			{rel: "approval.md", abs: created, content: []byte("new-approval")},
			{rel: "provenance.md", abs: existing, content: []byte("updated-prov")},
		}, "tracker: approve c0001")
		if err == nil {
			t.Fatalf("expected commit error, got nil")
		}
		if !errors.Is(err, commitErr) {
			t.Fatalf("expected primary commitErr wrapped, got %v", err)
		}
		if !strings.Contains(err.Error(), "rollback failed:") || !strings.Contains(err.Error(), "index.lock") {
			t.Fatalf("expected rollback failure details in error, got %v", err)
		}
		if wantResetCalls := 1 + len(backoffs); resetCalls != wantResetCalls {
			t.Fatalf("expected git reset retried %d times, got %d", wantResetCalls, resetCalls)
		}
		wantArgs := []string{"reset", "-q", "HEAD", "--", "approval.md", "provenance.md"}
		if strings.Join(resetArgs, " ") != strings.Join(wantArgs, " ") {
			t.Fatalf("got reset args %v, want %v", resetArgs, wantArgs)
		}
		// Even though git reset failed, working-tree files must still be restored/removed.
		got, readErr := os.ReadFile(existing)
		if readErr != nil || string(got) != "orig-prov" {
			t.Fatalf("expected provenance.md restored despite reset failure, got %q err=%v", string(got), readErr)
		}
		info, statErr := os.Stat(existing)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected provenance.md mode 0600 preserved, got mode=%v err=%v", info.Mode().Perm(), statErr)
		}
		if _, statErr := os.Stat(created); !os.IsNotExist(statErr) {
			t.Fatalf("expected approval.md removed despite reset failure, statErr=%v", statErr)
		}
	})

	t.Run("real repo commit failure unstages and preserves mode", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		envVars := gittest.Env(t)
		git := func(args ...string) string {
			t.Helper()
			return strings.TrimSpace(gittest.Run(t, dir, envVars, args...))
		}
		git("init", "-q", "-b", "main")
		git("config", "user.name", gittest.Name)
		git("config", "user.email", gittest.Email)

		provPath := filepath.Join(dir, "provenance.md")
		if err := os.WriteFile(provPath, []byte("seed-prov\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "provenance.md")
		git("commit", "-q", "-m", "seed")

		hooksDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(hooksDir, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		git("config", "core.hooksPath", hooksDir)

		env := guardutil.Env{RepoRoot: dir, Environ: envVars}
		appPath := filepath.Join(dir, "approval.md")
		err := writeAndCommitApprovalFiles(context.Background(), env, []fileWrite{
			{rel: "approval.md", abs: appPath, content: []byte("new-app\n")},
			{rel: "provenance.md", abs: provPath, content: []byte("seed-prov\napproved\n")},
		}, "tracker: approve c0001")
		if err == nil {
			t.Fatalf("expected commit failure from pre-commit hook")
		}
		if cached := git("diff", "--cached", "--name-only"); cached != "" {
			t.Fatalf("expected nothing staged, got %q", cached)
		}
		if st := git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree, got %q", st)
		}
		if _, statErr := os.Stat(appPath); !os.IsNotExist(statErr) {
			t.Fatalf("expected approval.md removed, statErr=%v", statErr)
		}
		got, readErr := os.ReadFile(provPath)
		if readErr != nil || string(got) != "seed-prov\n" {
			t.Fatalf("expected provenance.md restored, got %q err=%v", string(got), readErr)
		}
		info, statErr := os.Stat(provPath)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected provenance.md mode 0600 preserved, got %#o err=%v", info.Mode().Perm(), statErr)
		}
	})

	t.Run("commit retries transient index.lock and succeeds", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		existing := filepath.Join(dir, "provenance.md")
		if err := os.WriteFile(existing, []byte("orig-prov"), 0o600); err != nil {
			t.Fatal(err)
		}
		created := filepath.Join(dir, "approval.md")

		lockErr := errors.New("fatal: Unable to create '/repo/.git/index.lock': File exists.")
		commitCalls := 0
		resetCalls := 0
		runGit := func(_ context.Context, _ guardutil.Env, args ...string) (string, error) {
			switch args[0] {
			case "add":
				return "", nil
			case "commit":
				commitCalls++
				if commitCalls < 3 {
					return "", lockErr
				}
				return "", nil
			case "reset":
				resetCalls++
				return "", nil
			default:
				return "", fmt.Errorf("unexpected git command: %v", args)
			}
		}

		backoffs := []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
		err := writeAndCommitApprovalFilesWith(context.Background(), guardutil.Env{RepoRoot: dir}, backoffs, runGit, []fileWrite{
			{rel: "approval.md", abs: created, content: []byte("new-approval")},
			{rel: "provenance.md", abs: existing, content: []byte("updated-prov")},
		}, "tracker: approve c0001")
		if err != nil {
			t.Fatalf("expected nil after transient commit lock clears, got %v", err)
		}
		if commitCalls != 3 || resetCalls != 0 {
			t.Fatalf("got commitCalls=%d resetCalls=%d, want 3/0", commitCalls, resetCalls)
		}
		gotApp, err := os.ReadFile(created)
		if err != nil || string(gotApp) != "new-approval" {
			t.Fatalf("expected approval.md preserved after commit retry, got %q err=%v", string(gotApp), err)
		}
		gotProv, err := os.ReadFile(existing)
		if err != nil || string(gotProv) != "updated-prov" {
			t.Fatalf("expected provenance.md preserved after commit retry, got %q err=%v", string(gotProv), err)
		}
	})

	t.Run("commit exhausts retries on persistent index.lock and rolls back", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		existing := filepath.Join(dir, "provenance.md")
		if err := os.WriteFile(existing, []byte("orig-prov"), 0o600); err != nil {
			t.Fatal(err)
		}
		created := filepath.Join(dir, "approval.md")

		lockErr := errors.New("fatal: Unable to create '/repo/.git/index.lock': File exists.")
		commitCalls := 0
		resetCalls := 0
		runGit := func(_ context.Context, _ guardutil.Env, args ...string) (string, error) {
			switch args[0] {
			case "add":
				return "", nil
			case "commit":
				commitCalls++
				return "", lockErr
			case "reset":
				resetCalls++
				return "", nil
			default:
				return "", fmt.Errorf("unexpected git command: %v", args)
			}
		}

		backoffs := []time.Duration{time.Millisecond, time.Millisecond}
		err := writeAndCommitApprovalFilesWith(context.Background(), guardutil.Env{RepoRoot: dir}, backoffs, runGit, []fileWrite{
			{rel: "approval.md", abs: created, content: []byte("new-approval")},
			{rel: "provenance.md", abs: existing, content: []byte("updated-prov")},
		}, "tracker: approve c0001")
		if !errors.Is(err, lockErr) {
			t.Fatalf("expected lockErr, got %v", err)
		}
		if want := 1 + len(backoffs); commitCalls != want {
			t.Fatalf("got commitCalls=%d, want %d", commitCalls, want)
		}
		if resetCalls != 1 {
			t.Fatalf("got resetCalls=%d, want 1", resetCalls)
		}
		if _, statErr := os.Stat(created); !os.IsNotExist(statErr) {
			t.Fatalf("expected approval.md removed, statErr=%v", statErr)
		}
		gotProv, readErr := os.ReadFile(existing)
		if readErr != nil || string(gotProv) != "orig-prov" {
			t.Fatalf("expected provenance.md restored, got %q err=%v", string(gotProv), readErr)
		}
		info, statErr := os.Stat(existing)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected provenance.md mode 0600 preserved, got %#o err=%v", info.Mode().Perm(), statErr)
		}
	})

	t.Run("add exhausts retries on persistent index.lock and rolls back", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		existing := filepath.Join(dir, "provenance.md")
		if err := os.WriteFile(existing, []byte("orig-prov"), 0o600); err != nil {
			t.Fatal(err)
		}
		created := filepath.Join(dir, "approval.md")

		lockErr := errors.New("fatal: Unable to create '/repo/.git/index.lock': File exists.")
		addCalls := 0
		commitCalls := 0
		resetCalls := 0
		runGit := func(_ context.Context, _ guardutil.Env, args ...string) (string, error) {
			switch args[0] {
			case "add":
				addCalls++
				return "", lockErr
			case "commit":
				commitCalls++
				return "", nil
			case "reset":
				resetCalls++
				return "", nil
			default:
				return "", fmt.Errorf("unexpected git command: %v", args)
			}
		}

		backoffs := []time.Duration{time.Millisecond, time.Millisecond}
		err := writeAndCommitApprovalFilesWith(context.Background(), guardutil.Env{RepoRoot: dir}, backoffs, runGit, []fileWrite{
			{rel: "approval.md", abs: created, content: []byte("new-approval")},
			{rel: "provenance.md", abs: existing, content: []byte("updated-prov")},
		}, "tracker: approve c0001")
		if !errors.Is(err, lockErr) {
			t.Fatalf("expected lockErr, got %v", err)
		}
		if want := 1 + len(backoffs); addCalls != want {
			t.Fatalf("got addCalls=%d, want %d", addCalls, want)
		}
		if commitCalls != 0 || resetCalls != 0 {
			t.Fatalf("got commitCalls=%d resetCalls=%d, want 0/0", commitCalls, resetCalls)
		}
		if _, statErr := os.Stat(created); !os.IsNotExist(statErr) {
			t.Fatalf("expected approval.md removed, statErr=%v", statErr)
		}
		gotProv, readErr := os.ReadFile(existing)
		if readErr != nil || string(gotProv) != "orig-prov" {
			t.Fatalf("expected provenance.md restored, got %q err=%v", string(gotProv), readErr)
		}
		info, statErr := os.Stat(existing)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected provenance.md mode 0600 preserved, got %#o err=%v", info.Mode().Perm(), statErr)
		}
	})

	t.Run("canceled ctx during commit still runs git reset with live bounded context", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		existing := filepath.Join(dir, "provenance.md")
		if err := os.WriteFile(existing, []byte("orig-prov"), 0o600); err != nil {
			t.Fatal(err)
		}
		created := filepath.Join(dir, "approval.md")

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		resetCalls := 0
		var resetCtxErr error
		var resetHasDeadline bool
		runGit := func(rctx context.Context, _ guardutil.Env, args ...string) (string, error) {
			switch args[0] {
			case "add":
				return "", nil
			case "commit":
				cancel()
				return "", rctx.Err()
			case "reset":
				resetCalls++
				resetCtxErr = rctx.Err()
				_, resetHasDeadline = rctx.Deadline()
				return "", nil
			default:
				return "", fmt.Errorf("unexpected git command: %v", args)
			}
		}

		err := writeAndCommitApprovalFilesWith(ctx, guardutil.Env{RepoRoot: dir}, []time.Duration{time.Millisecond}, runGit, []fileWrite{
			{rel: "approval.md", abs: created, content: []byte("new-approval")},
			{rel: "provenance.md", abs: existing, content: []byte("updated-prov")},
		}, "tracker: approve c0001")
		if err == nil || !strings.Contains(err.Error(), "context canceled") {
			t.Fatalf("expected context canceled error, got %v", err)
		}
		if resetCalls != 1 {
			t.Fatalf("expected git reset called once, got %d", resetCalls)
		}
		if resetCtxErr != nil {
			t.Fatalf("expected live rollback context, got Err=%v", resetCtxErr)
		}
		if !resetHasDeadline {
			t.Fatalf("expected rollback context to carry a deadline")
		}
		if _, statErr := os.Stat(created); !os.IsNotExist(statErr) {
			t.Fatalf("expected approval.md removed, statErr=%v", statErr)
		}
		gotProv, readErr := os.ReadFile(existing)
		if readErr != nil || string(gotProv) != "orig-prov" {
			t.Fatalf("expected provenance.md restored, got %q err=%v", string(gotProv), readErr)
		}
	})

	t.Run("real repo canceled ctx during commit unstages and leaves worktree clean", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		envVars := gittest.Env(t)
		git := func(args ...string) string {
			t.Helper()
			return strings.TrimSpace(gittest.Run(t, dir, envVars, args...))
		}
		git("init", "-q", "-b", "main")
		git("config", "user.name", gittest.Name)
		git("config", "user.email", gittest.Email)

		provPath := filepath.Join(dir, "provenance.md")
		if err := os.WriteFile(provPath, []byte("seed-prov\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "provenance.md")
		git("commit", "-q", "-m", "seed")

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		runGit := func(rctx context.Context, env guardutil.Env, args ...string) (string, error) {
			if len(args) > 0 && args[0] == "commit" {
				cancel()
			}
			return stateutil.MustGit(rctx, env, args...)
		}

		env := guardutil.Env{RepoRoot: dir, Environ: envVars}
		appPath := filepath.Join(dir, "approval.md")
		err := writeAndCommitApprovalFilesWith(ctx, env, []time.Duration{time.Millisecond}, runGit, []fileWrite{
			{rel: "approval.md", abs: appPath, content: []byte("new-app\n")},
			{rel: "provenance.md", abs: provPath, content: []byte("seed-prov\napproved\n")},
		}, "tracker: approve c0001")
		if err == nil || !strings.Contains(err.Error(), "context canceled") {
			t.Fatalf("expected context canceled error, got %v", err)
		}
		if cached := git("diff", "--cached", "--name-only"); cached != "" {
			t.Fatalf("expected nothing staged after canceled commit rollback, got %q", cached)
		}
		if st := git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree after canceled commit rollback, got %q", st)
		}
		if _, statErr := os.Stat(appPath); !os.IsNotExist(statErr) {
			t.Fatalf("expected approval.md removed, statErr=%v", statErr)
		}
		got, readErr := os.ReadFile(provPath)
		if readErr != nil || string(got) != "seed-prov\n" {
			t.Fatalf("expected provenance.md restored, got %q err=%v", string(got), readErr)
		}
		info, statErr := os.Stat(provPath)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("expected provenance.md mode 0600 preserved, got %#o err=%v", info.Mode().Perm(), statErr)
		}
	})
}
