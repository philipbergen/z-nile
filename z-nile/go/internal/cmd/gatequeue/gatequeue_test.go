package gatequeue_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/gatequeue"
)

func TestParseArgsAndEnvHelpers(t *testing.T) {
	t.Parallel()

	bare, err := gatequeue.ParseArgs(nil)
	if err != nil || !bare.List || bare.Mode != "unknown" {
		t.Fatalf("bare ParseArgs = %+v, err=%v", bare, err)
	}

	pd, err := gatequeue.ParseArgs([]string{"--dir", "/tmp/d", "--print-dir"})
	if err != nil || !pd.PrintDir || pd.Dir != "/tmp/d" {
		t.Fatalf("print-dir ParseArgs = %+v, err=%v", pd, err)
	}

	w, err := gatequeue.ParseArgs([]string{"--dir", "/tmp/q", "--mode", "affected", "--checkout", "/repo", "--", "sh", "-c", "true"})
	if err != nil || w.Dir != "/tmp/q" || w.Mode != "affected" || w.Checkout != "/repo" || strings.Join(w.Command, " ") != "sh -c true" {
		t.Fatalf("wrapper ParseArgs = %+v, err=%v", w, err)
	}

	bad := []struct {
		args []string
		want string
	}{
		{[]string{"--dir"}, "--dir needs a folder"},
		{[]string{"--mode"}, "--mode needs a value"},
		{[]string{"--checkout"}, "--checkout needs a path"},
		{[]string{"--bogus"}, "unknown argument --bogus"},
		{[]string{"--mode", "full"}, "no command"},
		{[]string{"--"}, "no command"},
	}
	for _, tc := range bad {
		if _, err := gatequeue.ParseArgs(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ParseArgs(%v): err=%v, want %q", tc.args, err, tc.want)
		}
	}

	if got := gatequeue.DefaultDir("darwin", 501); got != "/private/tmp/pickman-gate-queue-501" {
		t.Fatalf("DefaultDir darwin = %q", got)
	}
	if got := gatequeue.DefaultDir("linux", 1000); got != "/tmp/pickman-gate-queue-1000" {
		t.Fatalf("DefaultDir linux = %q", got)
	}

	if gatequeue.ParseWaitEnv("") != gatequeue.DefaultWait {
		t.Fatal("empty wait should default")
	}
	if gatequeue.ParseWaitEnv("0") != 0 {
		t.Fatal("0 wait should be 0")
	}
	if gatequeue.ParseWaitEnv("999999") != gatequeue.MaxWait {
		t.Fatal("over-max wait should clamp")
	}
	if gatequeue.ParseWaitEnv("-5") != gatequeue.DefaultWait {
		t.Fatal("negative wait should default")
	}

	if gatequeue.ParseStillEnv("") != gatequeue.DefaultStill {
		t.Fatal("empty still should default")
	}
	if gatequeue.ParseStillEnv("0") != gatequeue.DefaultStill {
		t.Fatal("0 still should default")
	}
	if gatequeue.ParseStillEnv("15") != 15 {
		t.Fatal("15 still should parse")
	}
}

func TestFormatAndDescribeLine(t *testing.T) {
	t.Parallel()

	rec := gatequeue.FormatRecord(42, "/repo/x", "full", 1700000000)
	want := "pid=42\tcheckout=/repo/x\tmode=full\tsince=1700000000\n"
	if rec != want {
		t.Fatalf("FormatRecord = %q, want %q", rec, want)
	}

	loc := time.UTC
	ok := gatequeue.DescribeLine(rec, func(pid int) bool { return pid == 42 }, loc)
	if !ok.Valid || ok.PID != 42 || ok.Text != "pid 42, checkout /repo/x, mode full, since 2023-11-14 22:13:20 UTC" {
		t.Fatalf("DescribeLine valid = %+v", ok)
	}

	partial := gatequeue.DescribeLine("pid=42\tsince=bad\n", func(pid int) bool { return pid == 42 }, loc)
	if !partial.Valid || partial.Text != "pid 42, checkout ?, mode ?, since 1970-01-01 00:00:00 UTC" {
		t.Fatalf("DescribeLine partial = %+v", partial)
	}

	if d := gatequeue.DescribeLine(rec, func(int) bool { return false }, loc); d.Valid {
		t.Fatalf("dead pid accepted: %+v", d)
	}
	if d := gatequeue.DescribeLine("pid=abc\tcheckout=/x\n", func(int) bool { return true }, loc); d.Valid {
		t.Fatalf("non-numeric pid accepted: %+v", d)
	}
}

func TestRunGuardsWaitExpiryAndSignal(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	qdir := filepath.Join(base, "q")

	// Non-directory file at queue path refused with exit 1
	filePath := filepath.Join(base, "notadir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var fileErr bytes.Buffer
	if code := gatequeue.Run(context.Background(), []string{"--dir", filePath, "--list"}, gatequeue.Options{Stderr: &fileErr}); code != 1 || !strings.Contains(fileErr.String(), "not a plain folder") {
		t.Fatalf("file queue dir = %d %q", code, fileErr.String())
	}

	// Missing binary -> exit 127
	var missErr bytes.Buffer
	if code := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--", "no-such-binary-gatequeue-xyz"}, gatequeue.Options{
		Env:    []string{"PATH=" + os.Getenv("PATH")},
		Stderr: &missErr,
	}); code != 127 || !strings.Contains(missErr.String(), "gate: cannot run no-such-binary-gatequeue-xyz:") {
		t.Fatalf("missing binary = %d %q", code, missErr.String())
	}

	// ZN_GATE_HOLDER_PID exported to child
	var outHolder bytes.Buffer
	if code := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--", "sh", "-c", `printf %s "$ZN_GATE_HOLDER_PID"`}, gatequeue.Options{
		Env:    []string{"PATH=" + os.Getenv("PATH")},
		Stdout: &outHolder,
		PID:    7777,
	}); code != 0 || outHolder.String() != "7777" {
		t.Fatalf("holder pid env = (%d, %q)", code, outHolder.String())
	}

	// Hold lock and test wait expiry (75), signal while waiting (128+sig), and starter gone while holding (123)
	upFile := filepath.Join(base, "h.up")
	relFile := filepath.Join(base, "h.rel")
	var holdGone atomic.Bool
	holderDone := make(chan int, 1)
	var holderErr bytes.Buffer
	go func() {
		holderDone <- gatequeue.Run(context.Background(), []string{
			"--dir", qdir, "--mode", "full", "--checkout", "/fx", "--",
			"sh", "-c", `echo up > "$1"; i=0; while [ ! -e "$2" ] && [ $i -lt 400 ]; do sleep 0.05; i=$((i+1)); done`,
			"sh", upFile, relFile,
		}, gatequeue.Options{
			Env:          []string{"PATH=" + os.Getenv("PATH")},
			Stderr:       &holderErr,
			StarterGone:  holdGone.Load,
			PollInterval: 30 * time.Millisecond,
		})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(upFile); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(upFile); err != nil {
		t.Fatal("holder did not start")
	}

	// Signal while waiting -> 128 + SIGTERM and waiter file cleaned up
	sigCh := make(chan os.Signal, 1)
	go func() {
		time.Sleep(80 * time.Millisecond)
		sigCh <- syscall.SIGTERM
	}()
	cSig := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/sig", "--", "true"}, gatequeue.Options{
		Env:          []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_WAIT=10"},
		PollInterval: 25 * time.Millisecond,
		Signals:      sigCh,
		PID:          8888,
	})
	if cSig != 128+int(syscall.SIGTERM) {
		t.Fatalf("signal while waiting = %d, want 143", cSig)
	}
	if _, err := os.Stat(filepath.Join(qdir, "waiting", "8888")); !os.IsNotExist(err) {
		t.Fatalf("waiter file not removed after signal (err=%v)", err)
	}

	// Wait expiry after 1s -> exit 75
	var expErr bytes.Buffer
	cExp := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--mode", "full", "--checkout", "/exp", "--", "true"}, gatequeue.Options{
		Env:          []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_WAIT=1", "ZN_GATE_STILL=1"},
		Stderr:       &expErr,
		PollInterval: 30 * time.Millisecond,
	})
	if cExp != gatequeue.ExitNotStarted || !strings.Contains(expErr.String(), "gave up after") {
		t.Fatalf("wait expiry = %d %q", cExp, expErr.String())
	}

	// Starter gone while holding stops child and returns 123
	holdGone.Store(true)
	if hc := <-holderDone; hc != gatequeue.ExitStarterGone || !strings.Contains(holderErr.String(), "the command was stopped") {
		t.Fatalf("holder starter-gone = %d %q", hc, holderErr.String())
	}
}

func TestRunEnvPathAndPreStartSignals(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	qdir := filepath.Join(base, "q")
	customBin := filepath.Join(base, "custom-bin")
	workDir := filepath.Join(base, "work")
	if err := os.MkdirAll(customBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customBin, "gq-env-only-tool"), []byte("#!/bin/sh\necho env-tool-ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "rel.sh"), []byte("#!/bin/sh\necho rel-ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Bare command resolved from Options.Env PATH
	var envOut, envErr bytes.Buffer
	codeEnv := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--", "gq-env-only-tool"}, gatequeue.Options{
		Dir:    workDir,
		Env:    []string{"PATH=" + customBin + ":/usr/bin:/bin"},
		Stdout: &envOut,
		Stderr: &envErr,
	})
	if codeEnv != 0 || envOut.String() != "env-tool-ran\n" {
		t.Fatalf("env PATH lookup = (%d, out=%q, err=%q)", codeEnv, envOut.String(), envErr.String())
	}

	// 2. Relative ./rel.sh resolved against Options.Dir
	var relOut, relErr bytes.Buffer
	codeRel := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--", "./rel.sh"}, gatequeue.Options{
		Dir:    workDir,
		Env:    []string{"PATH=/usr/bin:/bin"},
		Stdout: &relOut,
		Stderr: &relErr,
	})
	if codeRel != 0 || relOut.String() != "rel-ran\n" {
		t.Fatalf("relative ./rel.sh = (%d, out=%q, err=%q)", codeRel, relOut.String(), relErr.String())
	}

	// 3. Signal arriving between contended lock acquisition and cmd.Start() returns 143, does not start child, and releases lock
	upFile := filepath.Join(base, "hold.up")
	relFile := filepath.Join(base, "hold.rel")
	holderDone := make(chan int, 1)
	go func() {
		holderDone <- gatequeue.Run(context.Background(), []string{
			"--dir", qdir, "--mode", "full", "--checkout", "/fx", "--",
			"sh", "-c", `echo up > "$1"; i=0; while [ ! -e "$2" ] && [ $i -lt 400 ]; do sleep 0.05; i=$((i+1)); done`,
			"sh", upFile, relFile,
		}, gatequeue.Options{
			Env: []string{"PATH=" + os.Getenv("PATH")},
		})
	}()
	waitDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(waitDeadline) {
		if _, err := os.Stat(upFile); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(upFile); err != nil {
		t.Fatal("holder did not start")
	}

	childRanMarker := filepath.Join(base, "child-ran")
	sigCh := make(chan os.Signal, 2)
	var nowCalls atomic.Int32
	var waiterErr bytes.Buffer
	waiterDone := make(chan int, 1)
	go func() {
		waiterDone <- gatequeue.Run(context.Background(), []string{
			"--dir", qdir, "--mode", "full", "--checkout", "/waiter", "--",
			"sh", "-c", `echo ran > "$1"`, "sh", childRanMarker,
		}, gatequeue.Options{
			Env:          []string{"PATH=" + os.Getenv("PATH"), "ZN_GATE_WAIT=10"},
			Stderr:       &waiterErr,
			PollInterval: 20 * time.Millisecond,
			Signals:      sigCh,
			Now: func() time.Time {
				// Call 1: recordLine since, Call 2: wait t0, Call 3: loop left check (release holder so AcquireLock wins),
				// Call 4: "proceeding after waiting" (after AcquireLock succeeded, right before cmd.Start()).
				switch nowCalls.Add(1) {
				case 3:
					_ = os.WriteFile(relFile, nil, 0o644)
				case 4:
					<-holderDone
					sigCh <- syscall.SIGTERM
					for len(sigCh) > 0 {
						time.Sleep(5 * time.Millisecond)
					}
					time.Sleep(20 * time.Millisecond)
				}
				return time.Now()
			},
		})
	}()
	wc := <-waiterDone
	if wc != 128+int(syscall.SIGTERM) {
		t.Fatalf("pre-start SIGTERM exit = %d, want 143 (stderr=%q)", wc, waiterErr.String())
	}
	if !strings.Contains(waiterErr.String(), "gate: proceeding after waiting") {
		t.Fatalf("expected SIGTERM after lock acquisition (proceeding), stderr=%q", waiterErr.String())
	}
	if _, err := os.Stat(childRanMarker); !os.IsNotExist(err) {
		t.Fatalf("child ran despite pre-start SIGTERM (err=%v)", err)
	}
	var listOut bytes.Buffer
	if lc := gatequeue.Run(context.Background(), []string{"--dir", qdir, "--list"}, gatequeue.Options{Stdout: &listOut}); lc != 0 || listOut.String() != "no gate is running\n" {
		t.Fatalf("lock not released after pre-start SIGTERM: (%d, %q)", lc, listOut.String())
	}

	// 4. Two consecutive signals (SIGINT then SIGTERM) after child start are both forwarded to the running child
	readyFile := filepath.Join(base, "trap.ready")
	gotIntFile := filepath.Join(base, "trap.int")
	gotTermFile := filepath.Join(base, "trap.term")
	fwdCh := make(chan os.Signal, 2)
	fwdDone := make(chan int, 1)
	go func() {
		fwdDone <- gatequeue.Run(context.Background(), []string{
			"--dir", qdir, "--mode", "full", "--checkout", "/fwd", "--",
			"sh", "-c", `trap 'echo int > "$2"' INT; trap 'echo term > "$3"; exit 42' TERM; echo ready > "$1"; i=0; while [ $i -lt 200 ]; do sleep 0.05; i=$((i+1)); done; exit 99`,
			"sh", readyFile, gotIntFile, gotTermFile,
		}, gatequeue.Options{
			Env:     []string{"PATH=" + os.Getenv("PATH")},
			Signals: fwdCh,
		})
	}()
	readyDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(readyDeadline) {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(readyFile); err != nil {
		t.Fatal("trap child did not become ready")
	}
	fwdCh <- syscall.SIGINT
	intDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(intDeadline) {
		if _, err := os.Stat(gotIntFile); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(gotIntFile); err != nil {
		t.Fatal("first signal SIGINT was not forwarded to child")
	}
	fwdCh <- syscall.SIGTERM
	fc := <-fwdDone
	if fc != 42 {
		t.Fatalf("second signal SIGTERM child exit = %d, want 42", fc)
	}
	if _, err := os.Stat(gotTermFile); err != nil {
		t.Fatal("second signal SIGTERM was not forwarded to child")
	}
}
