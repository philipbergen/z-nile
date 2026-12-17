package proc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ErrLockHeld indicates another process currently holds the lock.
var ErrLockHeld = errors.New("lock held by another process")

// ErrStarterGone indicates the starter process exited while waiting for the lock.
var ErrStarterGone = errors.New("starter process is gone")

// LockError reports a lock acquisition refusal with its exit code and holder metadata.
type LockError struct {
	ExitCode int
	Holder   string
	Err      error
}

// Error formats the LockError with its exit code, underlying error, and holder metadata.
func (e *LockError) Error() string {
	if e.Holder != "" {
		return fmt.Sprintf("lock failed (exit %d): %v (%s)", e.ExitCode, e.Err, e.Holder)
	}
	return fmt.Sprintf("lock failed (exit %d): %v", e.ExitCode, e.Err)
}

// Unwrap returns the underlying sentinel error.
func (e *LockError) Unwrap() error {
	return e.Err
}

// LockOptions configures AcquireLock contention polling and holder metadata.
type LockOptions struct {
	Wait         time.Duration
	PollInterval time.Duration
	Holder       string
	StarterGone  func() bool
}

// QueueLock represents a held exclusive flock on a lock file (the name is from the gate queue c0545 removed).
type QueueLock struct {
	mu   sync.Mutex
	file *os.File
}

// Release unlocks and closes the held lock file idempotently.
func (l *QueueLock) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	uerr := syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	cerr := f.Close()
	return errors.Join(uerr, cerr)
}

func checkLockParentDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("lock directory %s: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("lock directory %s is a symlink; refusing", dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("lock directory %s is not a directory; refusing", dir)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("lock directory %s: cannot read ownership", dir)
	}
	if st.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("lock directory %s belongs to uid %d, not current uid %d; refusing", dir, st.Uid, os.Getuid())
	}
	return nil
}

func readHolder(f *os.File) string {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return ""
	}
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	if n <= 0 {
		return ""
	}
	return strings.TrimSpace(string(buf[:n]))
}

func writeHolder(f *os.File, holder string) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	if holder == "" {
		return nil
	}
	_, err := f.WriteString(holder + "\n")
	return err
}

func isWouldBlock(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
}

// AcquireLock acquires an exclusive flock on lockPath, optionally polling until Wait expires.
func AcquireLock(ctx context.Context, lockPath string, opts LockOptions) (*QueueLock, error) {
	if lockPath == "" {
		return nil, errors.New("lock path is empty")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkLockParentDir(filepath.Dir(lockPath)); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock %s: %w", lockPath, err)
	}

	finishAcquired := func() (*QueueLock, error) {
		if err := writeHolder(f, opts.Holder); err != nil {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			return nil, fmt.Errorf("write lock holder %s: %w", lockPath, err)
		}
		return &QueueLock{file: f}, nil
	}

	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return finishAcquired()
	}
	if !isWouldBlock(err) {
		_ = f.Close()
		return nil, fmt.Errorf("flock %s: %w", lockPath, err)
	}

	if opts.Wait <= 0 {
		holder := readHolder(f)
		_ = f.Close()
		return nil, &LockError{ExitCode: ExitLockHeld, Holder: holder, Err: ErrLockHeld}
	}

	origPPID := os.Getppid()
	poll := opts.PollInterval
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	deadline := time.NewTimer(opts.Wait)
	defer deadline.Stop()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	for {
		if err := ctx.Err(); err != nil {
			_ = f.Close()
			return nil, err
		}
		if os.Getppid() != origPPID || (opts.StarterGone != nil && opts.StarterGone()) {
			_ = f.Close()
			return nil, &LockError{ExitCode: ExitStarterGone, Err: ErrStarterGone}
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, ctx.Err()
		case <-deadline.C:
			if ferr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); ferr == nil {
				return finishAcquired()
			}
			holder := readHolder(f)
			_ = f.Close()
			return nil, &LockError{ExitCode: ExitLockHeld, Holder: holder, Err: ErrLockHeld}
		case <-ticker.C:
			if os.Getppid() != origPPID || (opts.StarterGone != nil && opts.StarterGone()) {
				_ = f.Close()
				return nil, &LockError{ExitCode: ExitStarterGone, Err: ErrStarterGone}
			}
			ferr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if ferr == nil {
				return finishAcquired()
			}
			if !isWouldBlock(ferr) {
				_ = f.Close()
				return nil, fmt.Errorf("flock %s: %w", lockPath, ferr)
			}
		}
	}
}
