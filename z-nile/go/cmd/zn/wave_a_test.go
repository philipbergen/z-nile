package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestWaveARunReapNativeWithoutPayload(t *testing.T) {
	t.Parallel()

	// 1. zn run runs natively in Go without embedded payload, without extraction, and without calling lune/perl.
	fRun := newFake(t, false)
	work := resolved(t)
	fRun.d.cwd = func() (string, error) { return work, nil }
	fRun.d.env = append(fRun.d.env, "ZN_MEASURED=1")
	if code := run([]string{"run", "--time", "10", "--", "sh", "-c", "echo wave-a-ok"}, fRun.d); code != 0 {
		t.Fatalf("native zn run exit=%d stdout=%q stderr=%q", code, fRun.out.String(), fRun.errOut.String())
	}
	if fRun.out.String() != "wave-a-ok\n" {
		t.Fatalf("native zn run stdout=%q", fRun.out.String())
	}
	if len(fRun.execs) != 0 {
		t.Fatalf("native zn run invoked exec: execs=%v", fRun.execs)
	}
	if _, err := os.Stat(filepath.Join(homeOf(fRun), ".cache")); err == nil {
		t.Fatal("native zn run extracted payload cache")
	}

	// 2. zn reap runs natively in Go without embedded payload, without extraction, and without calling lune/perl.
	fReap := newFake(t, false)
	if code := run([]string{"reap", "--auto"}, fReap.d); code != 0 {
		t.Fatalf("native zn reap --auto exit=%d stdout=%q stderr=%q", code, fReap.out.String(), fReap.errOut.String())
	}
	if fReap.out.String() != "" || fReap.errOut.String() != "" {
		t.Fatalf("native zn reap --auto output=(%q, %q)", fReap.out.String(), fReap.errOut.String())
	}
	if len(fReap.execs) != 0 {
		t.Fatalf("native zn reap --auto called exec: %v", fReap.execs)
	}
	if _, err := os.Stat(filepath.Join(homeOf(fReap), ".cache")); err == nil {
		t.Fatal("native zn reap extracted payload cache")
	}
}

// TestWaveAReapRunsInAHost: reap passes no front door (c0524): in a host it runs as anywhere else, standalone or a
// checkout's, and starts nothing. Only dry runs: a test never reaps for real.
func TestWaveAReapRunsInAHost(t *testing.T) {
	t.Parallel()
	for _, standalone := range []bool{true, false} {
		fHost, hostDir, _ := initedHost(t)
		f := newFake(t, standalone)
		f.d.env = fHost.d.env
		f.d.cwd = func() (string, error) { return hostDir, nil }
		f.d.reapExec, f.d.reapSignal = reapStandIns(t)
		for _, args := range [][]string{{"reap", "--dry-run"}, {"reap", "--dry-run", "--auto"}} {
			f.out.Reset()
			f.errOut.Reset()
			if code := run(args, f.d); code != 0 || strings.Contains(f.errOut.String(), "host repository") || len(f.execs) != 0 {
				t.Errorf("standalone=%v %v: exit %d, execs %v, stderr %q", standalone, args, code, f.execs, f.errOut.String())
			}
		}
	}
}

// reapStandIns are reap's process listing and signals for a test: git and getconf run for real, every ps and lsof
// answers an empty listing (a sandbox may forbid ps, and a test never reads the machine's processes), and a signal
// fails the test without being sent.
func reapStandIns(t *testing.T) (func(context.Context, string, []string, string, ...string) (string, string, int, error), func(int, syscall.Signal) error) {
	t.Helper()
	execFn := func(ctx context.Context, dir string, env []string, name string, args ...string) (string, string, int, error) {
		prog := name
		if name == "env" {
			for _, a := range args {
				if !strings.Contains(a, "=") {
					prog = a
					break
				}
			}
		}
		if prog == "ps" || prog == "lsof" {
			return "", "", 0, nil
		}
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
		cmd.Env = env
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return out.String(), errOut.String(), exitErr.ExitCode(), nil
		}
		if err != nil {
			return out.String(), errOut.String(), 1, err
		}
		return out.String(), errOut.String(), 0, nil
	}
	signalFn := func(pid int, sig syscall.Signal) error {
		t.Errorf("reap sent signal %v to pid %d in a test", sig, pid)
		return errors.New("no signals in a test")
	}
	return execFn, signalFn
}
