package proc_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
)

func TestTimingFormatAndWrite(t *testing.T) {
	t.Parallel()
	tm := proc.Timing{Wall: 1250 * time.Millisecond, CPU: 50 * time.Millisecond}
	if got := tm.Format(); got != "wall=1.250 cpu=0.050" {
		t.Fatalf("Format() = %q", got)
	}
	neg := proc.Timing{Wall: -time.Second, CPU: -time.Millisecond}
	if got := neg.Format(); got != "wall=0.000 cpu=0.000" {
		t.Fatalf("negative Format() = %q", got)
	}
	p := filepath.Join(t.TempDir(), "t.txt")
	if err := proc.WriteTiming(p, tm); err != nil {
		t.Fatalf("WriteTiming: %v", err)
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "wall=1.250 cpu=0.050\n" {
		t.Fatalf("WriteTiming content = %q, err = %v", string(b), err)
	}
}

// f0619 (final-review-001 F2): NoDeadlineEnv adds no ZN_BOUNDED_DEADLINE, and keeps one the given environment carries.
func TestRunBoundedNoDeadlineEnv(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		env  []string
		want string
	}{
		{[]string{"PATH=" + os.Getenv("PATH")}, "none"},
		{[]string{"PATH=" + os.Getenv("PATH"), "ZN_BOUNDED_DEADLINE=42"}, "42"},
	} {
		var out bytes.Buffer
		res, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "echo ${ZN_BOUNDED_DEADLINE:-none}"}, proc.RunOptions{
			Env: c.env, Stdout: &out, Timeout: 5 * time.Second, NoDeadlineEnv: true,
		})
		if err != nil || res.ExitCode != 0 || strings.TrimSpace(out.String()) != c.want {
			t.Errorf("env %v: got %q (%+v, %v), want %q", c.env, out.String(), res, err, c.want)
		}
	}
}

func TestRunBoundedNormalAndErrors(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	res, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "echo $ZN_BOUNDED_DEADLINE; exit 0"}, proc.RunOptions{
		Stdout:  &out,
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("RunBounded normal: %v", err)
	}
	if res.ExitCode != 0 || res.TimedOut || res.StarterGone {
		t.Fatalf("unexpected res: %+v", res)
	}
	if _, err := strconv.ParseInt(strings.TrimSpace(out.String()), 10, 64); err != nil {
		t.Fatalf("bad ZN_BOUNDED_DEADLINE: %q", out.String())
	}
	if !regexp.MustCompile(`^wall=\d+\.\d{3} cpu=\d+\.\d{3}$`).MatchString(res.Timing.Format()) {
		t.Fatalf("bad timing format: %q", res.Timing.Format())
	}

	resNZ, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "exit 42"}, proc.RunOptions{Timeout: 5 * time.Second})
	if err != nil || resNZ.ExitCode != 42 {
		t.Fatalf("non-zero exit = %+v, %v", resNZ, err)
	}

	// Signal termination without timeout -> 128 + sig
	resSig, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "kill -9 $$"}, proc.RunOptions{Timeout: 5 * time.Second})
	if err != nil || resSig.ExitCode != 128+int(syscall.SIGKILL) {
		t.Fatalf("signal exit = %+v, %v", resSig, err)
	}

	if _, err := proc.RunBounded(context.Background(), "", nil, proc.RunOptions{}); err == nil {
		t.Fatal("empty command name succeeded")
	}
	if _, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "exit 0"}, proc.RunOptions{Timeout: proc.MaxTimeout + time.Second}); err == nil {
		t.Fatal("Timeout > MaxTimeout succeeded")
	}
}

func TestRunBoundedTimeoutStarterGoneAndContextCancel(t *testing.T) {
	t.Parallel()
	// Timeout with TERM trap -> grace -> KILL -> exit 124. The script writes its pid file only after its trap is set; a
	// TERM that came before the shell set it (a loaded machine can take longer than the timeout to start sh) proves
	// nothing about the grace, so that run alone is made again with a longer timeout.
	const grace = 250 * time.Millisecond
	var (
		resTO   proc.RunResult
		elapsed time.Duration
		pidFile string
		timeout time.Duration
	)
	for _, timeout = range []time.Duration{200 * time.Millisecond, time.Second, 3 * time.Second} {
		pidFile = filepath.Join(t.TempDir(), "gc.pid")
		t0 := time.Now()
		var err error
		resTO, err = proc.RunBounded(context.Background(), "sh", []string{
			"-c", `trap '' TERM; sleep 30 & echo $! > "$1"; wait`, "sh", pidFile,
		}, proc.RunOptions{Timeout: timeout, Grace: grace})
		elapsed = time.Since(t0)
		if err != nil {
			t.Fatalf("timeout err: %v", err)
		}
		if _, serr := os.Stat(pidFile); serr == nil || resTO.Killed {
			break
		}
		t.Logf("TERM came at %v before sh set its trap (%+v); again with a longer timeout", timeout, resTO)
	}
	if resTO.ExitCode != proc.ExitTimeout || !resTO.TimedOut || !resTO.Killed {
		t.Fatalf("timeout res = %+v", resTO)
	}
	if elapsed < timeout+grace-50*time.Millisecond {
		t.Fatalf("returned too early (%v), grace skipped", elapsed)
	}
	if b, rerr := os.ReadFile(pidFile); rerr == nil {
		if gpid, perr := strconv.Atoi(strings.TrimSpace(string(b))); perr == nil && gpid > 0 {
			time.Sleep(50 * time.Millisecond)
			if proc.ProbePID(gpid) == nil {
				_ = proc.SignalPID(gpid, syscall.SIGKILL)
				t.Fatalf("grandchild %d survived", gpid)
			}
		}
	}

	// StarterGone -> exit 123
	var gone atomic.Bool
	go func() {
		time.Sleep(120 * time.Millisecond)
		gone.Store(true)
	}()
	resSG, err := proc.RunBounded(context.Background(), "sh", []string{"-c", "sleep 30"}, proc.RunOptions{
		Timeout:      10 * time.Second,
		Grace:        150 * time.Millisecond,
		PollInterval: 25 * time.Millisecond,
		StarterGone:  gone.Load,
	})
	if err != nil {
		t.Fatalf("starter-gone err: %v", err)
	}
	if resSG.ExitCode != proc.ExitStarterGone || !resSG.StarterGone {
		t.Fatalf("starter-gone res = %+v", resSG)
	}

	// Context cancel returns ctx.Err()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, err = proc.RunBounded(ctx, "sh", []string{"-c", "sleep 30"}, proc.RunOptions{
		Timeout: 10 * time.Second,
		Grace:   150 * time.Millisecond,
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ctx cancel err = %v, want DeadlineExceeded", err)
	}
}

func TestAcquireLockContentionReleaseAndValidation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "q.lock")

	lk1, err := proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{
		Holder: "pid=100\tcheckout=alpha",
	})
	if err != nil {
		t.Fatalf("first AcquireLock: %v", err)
	}

	// Non-blocking contention -> ExitLockHeld (75)
	_, err = proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{Wait: 0})
	if !errors.Is(err, proc.ErrLockHeld) {
		t.Fatalf("contended err = %v", err)
	}
	var le *proc.LockError
	if !errors.As(err, &le) || le.ExitCode != proc.ExitLockHeld || !strings.Contains(le.Holder, "checkout=alpha") {
		t.Fatalf("LockError = %+v", le)
	}

	// Wait and acquire after release, truncating holder to empty
	go func() {
		time.Sleep(80 * time.Millisecond)
		_ = lk1.Release()
		_ = lk1.Release() // idempotent
	}()
	lk2, err := proc.AcquireLock(context.Background(), lockPath, proc.LockOptions{
		Wait:         2 * time.Second,
		PollInterval: 20 * time.Millisecond,
		Holder:       "",
	})
	if err != nil {
		t.Fatalf("AcquireLock after release: %v", err)
	}
	b, err := os.ReadFile(lockPath)
	if err != nil || len(b) != 0 {
		t.Fatalf("empty Holder should truncate lock file, got %q, err=%v", string(b), err)
	}
	if err := lk2.Release(); err != nil {
		t.Fatalf("lk2.Release: %v", err)
	}

	// Symlink parent dir refused
	symDir := filepath.Join(dir, "sym-dir")
	if err := os.Symlink(dir, symDir); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.AcquireLock(context.Background(), filepath.Join(symDir, "lock"), proc.LockOptions{}); err == nil {
		t.Fatal("AcquireLock accepted symlink parent dir")
	}

	// Symlink lock path refused
	symLock := filepath.Join(dir, "sym-lock")
	if err := os.Symlink(filepath.Join(dir, "target"), symLock); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.AcquireLock(context.Background(), symLock, proc.LockOptions{}); err == nil {
		t.Fatal("AcquireLock accepted symlink lock path")
	}
}
