package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWaveARunGateQueueReapNativeWithoutPayload(t *testing.T) {
	t.Parallel()

	// 1. zn run runs natively in Go without embedded payload, without extraction, and without calling lune/perl.
	fRun := newFake(t, false)
	work := resolved(t)
	fRun.d.cwd = func() (string, error) { return work, nil }
	fRun.d.env = append(fRun.d.env, "ZN_MEASURED=1")
	childCalled := false
	fRun.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) {
		childCalled = true
		return 0, nil
	}
	if code := run([]string{"run", "--time", "10", "--", "sh", "-c", "echo wave-a-ok"}, fRun.d); code != 0 {
		t.Fatalf("native zn run exit=%d stdout=%q stderr=%q", code, fRun.out.String(), fRun.errOut.String())
	}
	if fRun.out.String() != "wave-a-ok\n" {
		t.Fatalf("native zn run stdout=%q", fRun.out.String())
	}
	if len(fRun.execs) != 0 || childCalled {
		t.Fatalf("native zn run invoked exec/child: execs=%v child=%v", fRun.execs, childCalled)
	}
	if _, err := os.Stat(filepath.Join(homeOf(fRun), ".cache")); err == nil {
		t.Fatal("native zn run extracted payload cache")
	}

	// 2. zn gate-queue runs natively in Go without embedded payload, without extraction, and without calling lune/perl.
	fGQ := newFake(t, false)
	qdir := filepath.Join(resolved(t), "q")
	fGQ.d.env = append(fGQ.d.env, "ZN_GATE_QUEUE_DIR="+qdir)
	if code := run([]string{"gate-queue"}, fGQ.d); code != 0 {
		t.Fatalf("native zn gate-queue exit=%d stdout=%q stderr=%q", code, fGQ.out.String(), fGQ.errOut.String())
	}
	if fGQ.out.String() != "no gate is running\n" {
		t.Fatalf("native zn gate-queue stdout=%q", fGQ.out.String())
	}
	if len(fGQ.execs) != 0 {
		t.Fatalf("native zn gate-queue called exec: %v", fGQ.execs)
	}
	fPD := newFake(t, false)
	fPD.d.env = append(fPD.d.env, "ZN_GATE_QUEUE_DIR="+qdir)
	if code := run([]string{"gate-queue", "--print-dir"}, fPD.d); code != 0 || fPD.out.String() != qdir+"\n" {
		t.Fatalf("native zn gate-queue --print-dir = (%d, %q)", code, fPD.out.String())
	}

	// 3. zn reap runs natively in Go without embedded payload, without extraction, and without calling lune/perl.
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

func TestWaveAHostRefusal(t *testing.T) {
	t.Parallel()

	for _, embedded := range []bool{true, false} {
		name := "without-payload"
		if embedded {
			name = "with-payload"
		}
		t.Run(name, func(t *testing.T) {
			fHost, hostDir, _ := initedHost(t)
			f := newFake(t, embedded)
			f.d.env = fHost.d.env
			f.d.cwd = func() (string, error) { return hostDir, nil }
			for _, args := range [][]string{
				{"gate-queue"},
				{"gate-queue", "--list"},
				{"reap"},
				{"reap", "--auto"},
			} {
				f.out.Reset()
				f.errOut.Reset()
				code := run(args, f.d)
				if code != exitRefused {
					t.Errorf("embedded=%v args=%v: exit=%d, want %d (stdout=%q stderr=%q)", embedded, args, code, exitRefused, f.out.String(), f.errOut.String())
				}
				if !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
					t.Errorf("embedded=%v args=%v: stderr=%q missing host refusal", embedded, args, f.errOut.String())
				}
				if len(f.execs) != 0 {
					t.Errorf("embedded=%v args=%v: unexpectedly invoked exec %v", embedded, args, f.execs)
				}
			}
		})
	}
}
