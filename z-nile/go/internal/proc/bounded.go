package proc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Process exit codes and default duration limits. ExitLockHeld is the non-blocking flock refusal (the gate queue that
// used it was removed in c0545); the others match bounded.pl.
const (
	ExitLockHeld    = 75
	ExitStarterGone = 123
	ExitTimeout     = 124
	ExitCPULimit    = 125
	DefaultTimeout  = 60 * time.Second
	MaxTimeout      = 129600 * time.Second
	DefaultGrace    = 2 * time.Second
)

const defaultPollInterval = 200 * time.Millisecond

// RunOptions configures a bounded process-group execution.
type RunOptions struct {
	Dir          string
	Env          []string
	Stdin        io.Reader
	Stdout       io.Writer
	Stderr       io.Writer
	Timeout      time.Duration
	Grace        time.Duration
	PollInterval time.Duration
	StarterGone  func() bool
	Signal       SignalFunc
	// NoDeadlineEnv leaves ZN_BOUNDED_DEADLINE out of the child's environment (one Env already carries stays): for a command a
	// person would run, such as the dispatcher's ./zn done, whose live calls must reach the repository's own daemon and are refused
	// from a check or a probe, which that variable marks.
	NoDeadlineEnv bool
}

// RunResult reports the outcome and measured timing of a RunBounded invocation.
type RunResult struct {
	ExitCode    int
	TimedOut    bool
	StarterGone bool
	Killed      bool
	Timing      Timing
}

func withEnvOverride(base []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(base)+1)
	replaced := false
	for _, entry := range base {
		if strings.HasPrefix(entry, prefix) {
			if !replaced {
				out = append(out, prefix+value)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}

func exitCodeFromState(state *os.ProcessState) int {
	if state == nil {
		return -1
	}
	if ws, ok := state.Sys().(syscall.WaitStatus); ok {
		if ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return ws.ExitStatus()
	}
	return state.ExitCode()
}

// RunBounded runs name with args in its own process group under wall-clock timeout, starter-liveness, and lifeline supervision.
func RunBounded(ctx context.Context, name string, args []string, opts RunOptions) (RunResult, error) {
	if name == "" {
		return RunResult{}, errors.New("bounded: command name is empty")
	}
	if opts.Timeout > MaxTimeout {
		return RunResult{}, fmt.Errorf("bounded: timeout %v exceeds maximum %v", opts.Timeout, MaxTimeout)
	}
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	grace := opts.Grace
	if grace <= 0 {
		grace = DefaultGrace
	}
	poll := opts.PollInterval
	if poll <= 0 {
		poll = defaultPollInterval
	}

	var envBase []string
	if opts.Env == nil {
		envBase = os.Environ()
	} else {
		envBase = append([]string(nil), opts.Env...)
	}
	env := envBase
	if !opts.NoDeadlineEnv {
		deadlineEpoch := time.Now().Add(timeout).Unix()
		env = withEnvOverride(envBase, "ZN_BOUNDED_DEADLINE", strconv.FormatInt(deadlineEpoch, 10))
	}

	cmd := exec.Command(name, args...)
	cmd.Dir = opts.Dir
	cmd.Env = env
	cmd.Stdin = opts.Stdin
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second

	origPPID := os.Getppid()
	t0 := time.Now()
	if err := cmd.Start(); err != nil {
		return RunResult{}, err
	}
	pgid := cmd.Process.Pid
	if pgid <= 1 {
		_ = cmd.Wait()
		return RunResult{}, fmt.Errorf("bounded: %w: pgid %d", ErrInvalidTarget, pgid)
	}

	pipeRead, pipeWrite, err := os.Pipe()
	if err != nil {
		_ = SignalGroupWith(opts.Signal, pgid, syscall.SIGKILL)
		_ = cmd.Wait()
		return RunResult{}, fmt.Errorf("bounded: lifeline pipe: %w", err)
	}

	lifeline := exec.Command(
		"sh",
		"-c",
		BoundedLifelineScript(),
		"sh",
		strconv.Itoa(pgid),
		strconv.FormatFloat(grace.Seconds(), 'f', 3, 64),
	)
	lifeline.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: pgid}
	lifeline.ExtraFiles = []*os.File{pipeRead}
	if err := lifeline.Start(); err != nil {
		_ = pipeRead.Close()
		_ = pipeWrite.Close()
		_ = SignalGroupWith(opts.Signal, pgid, syscall.SIGKILL)
		_ = cmd.Wait()
		return RunResult{}, fmt.Errorf("bounded: start lifeline: %w", err)
	}
	_ = pipeRead.Close()

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	var (
		waitErr     error
		timedOut    bool
		starterGone bool
		ctxCanceled bool
		ctxErr      error
		stopping    bool
		killed      bool
		graceTimer  *time.Timer
		graceC      <-chan time.Time
	)
	defer func() {
		if graceTimer != nil {
			graceTimer.Stop()
		}
	}()

	startStop := func() {
		if stopping {
			return
		}
		stopping = true
		_ = SignalGroupWith(opts.Signal, pgid, syscall.SIGTERM)
		graceTimer = time.NewTimer(grace)
		graceC = graceTimer.C
	}

	done := false
	for !done {
		select {
		case waitErr = <-waitCh:
			done = true
		case <-timer.C:
			if !stopping {
				timedOut = true
				startStop()
			}
		case <-ctx.Done():
			if !stopping {
				ctxCanceled = true
				ctxErr = ctx.Err()
				startStop()
			}
		case <-ticker.C:
			if !stopping && (os.Getppid() != origPPID || (opts.StarterGone != nil && opts.StarterGone())) {
				starterGone = true
				startStop()
			}
		case <-graceC:
			graceC = nil
			killed = true
			_ = SignalGroupWith(opts.Signal, pgid, syscall.SIGKILL)
		}
	}

	// Kill any lingering descendants and the in-group lifeline first, then close the pipe and reap the lifeline.
	_ = SignalGroupWith(opts.Signal, pgid, syscall.SIGKILL)
	_ = pipeWrite.Close()
	_ = lifeline.Wait()

	wall := time.Since(t0)
	var cpu time.Duration
	if cmd.ProcessState != nil {
		cpu = cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	res := RunResult{
		TimedOut:    timedOut,
		StarterGone: starterGone,
		Killed:      killed,
		Timing:      Timing{Wall: wall, CPU: cpu},
	}

	if ctxCanceled {
		res.ExitCode = exitCodeFromState(cmd.ProcessState)
		return res, ctxErr
	}
	if starterGone {
		res.ExitCode = ExitStarterGone
		return res, nil
	}
	if timedOut {
		res.ExitCode = ExitTimeout
		return res, nil
	}

	res.ExitCode = exitCodeFromState(cmd.ProcessState)
	if waitErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(waitErr, &exitErr) && !errors.Is(waitErr, exec.ErrWaitDelay) {
			return res, waitErr
		}
	}
	return res, nil
}
