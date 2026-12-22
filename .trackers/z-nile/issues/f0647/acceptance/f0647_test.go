package run_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	cmdrun "znile/internal/cmd/run"
	"znile/internal/proc"
)

func TestF0647AC1_DirectExitVsSIGXCPU(t *testing.T) {
	t.Parallel()

	xcpu := 128 + int(syscall.SIGXCPU)

	// Direct SIGXCPU at >= 90% CPU maps to ExitCPULimit (125), even when summed child CPU exceeds the limit.
	for _, tc := range []struct {
		name string
		cpu  float64
		wall float64
		eff  int
	}{
		{name: "single process sigxcpu", cpu: 9.0, wall: 10.0, eff: 10},
		{name: "multi child sigxcpu", cpu: 50.0, wall: 12.0, eff: 10},
	} {
		cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command:      "sh",
			ExitCode:     xcpu,
			TimeSec:      60,
			EffectiveCPU: tc.eff,
			CPUSeconds:   tc.cpu,
			WallSeconds:  tc.wall,
			CommandKind:  cmdrun.CommandKindDirect,
		})
		if cl.ExitCode != cmdrun.ExitCPULimit || !strings.Contains(cl.Stderr, "bounded: stopped at the CPU limit") {
			t.Fatalf("%s: got (%d, %q), want (%d, cpu-limit message)", tc.name, cl.ExitCode, cl.Stderr, cmdrun.ExitCPULimit)
		}
	}

	// Direct command exiting 1 at >= 90% CPU keeps its own exit code 1 with a diagnostic note (R0319 F10).
	for _, tc := range []struct {
		name string
		cmd  string
		cpu  float64
		wall float64
		eff  int
	}{
		{name: "R0319 F10 parallel go test failure", cmd: "bash", cpu: 1464.8, wall: 240.0, eff: 360},
		{name: "single process direct exit 1", cmd: "bash", cpu: 9.5, wall: 12.0, eff: 10},
		{name: "boundary at 90 percent direct exit 1", cmd: "sh", cpu: 9.0, wall: 10.0, eff: 10},
	} {
		cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command:      tc.cmd,
			ExitCode:     1,
			TimeSec:      600,
			EffectiveCPU: tc.eff,
			CPUSeconds:   tc.cpu,
			WallSeconds:  tc.wall,
			CommandKind:  cmdrun.CommandKindDirect,
		})
		if cl.ExitCode != 1 || !strings.Contains(cl.Stderr, "bounded: note: the command and its children used") {
			t.Fatalf("%s: got (%d, %q), want (1, note)", tc.name, cl.ExitCode, cl.Stderr)
		}
		if strings.Contains(cl.Stderr, "bounded: stopped at the CPU limit") {
			t.Fatalf("%s: falsely reported CPU limit kill: %q", tc.name, cl.Stderr)
		}
	}
}

func TestF0647AC2_RokitShimAndLegacyClassify(t *testing.T) {
	t.Parallel()

	// Rokit shim exiting 1 within the single-process CPU profile maps to ExitCPULimit (125).
	for _, tc := range []struct {
		name string
		eff  int
		cpu  float64
		wall float64
	}{
		{name: "rokit lune 1s limit", eff: 1, cpu: 1.013, wall: 4.296},
		{name: "rokit lune 2s limit", eff: 2, cpu: 2.018, wall: 6.903},
		{name: "rokit lune 10s limit", eff: 10, cpu: 10.0, wall: 12.0},
		{name: "rokit shim zero wall within limit", eff: 2, cpu: 1.9, wall: 0},
	} {
		cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command:      "lune",
			ExitCode:     1,
			TimeSec:      60,
			EffectiveCPU: tc.eff,
			CPUSeconds:   tc.cpu,
			WallSeconds:  tc.wall,
			CommandKind:  cmdrun.CommandKindRokitShim,
		})
		if cl.ExitCode != cmdrun.ExitCPULimit || !strings.Contains(cl.Stderr, "bounded: stopped at the CPU limit") {
			t.Fatalf("%s: got (%d, %q), want (%d, cpu-limit message)", tc.name, cl.ExitCode, cl.Stderr, cmdrun.ExitCPULimit)
		}
	}

	// Rokit shim exiting 1 with summed CPU exceeding the single-process profile keeps exit 1 with a note.
	for _, tc := range []struct {
		name string
		eff  int
		cpu  float64
		wall float64
	}{
		{name: "summed cpu exceeds effective limit", eff: 1, cpu: 3.2, wall: 4.0},
		{name: "summed cpu exceeds wall clock", eff: 360, cpu: 350.0, wall: 100.0},
	} {
		cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command:      "lune",
			ExitCode:     1,
			TimeSec:      600,
			EffectiveCPU: tc.eff,
			CPUSeconds:   tc.cpu,
			WallSeconds:  tc.wall,
			CommandKind:  cmdrun.CommandKindRokitShim,
		})
		if cl.ExitCode != 1 || !strings.Contains(cl.Stderr, "bounded: note: the command and its children used") {
			t.Fatalf("%s: got (%d, %q), want (1, note)", tc.name, cl.ExitCode, cl.Stderr)
		}
	}

	// Legacy ClassifyExit callers omitting CommandKind and WallSeconds keep existing c0521 behavior.
	clLegacy := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
		Command:      "spin",
		ExitCode:     1,
		TimeSec:      60,
		EffectiveCPU: 2,
		CPUSeconds:   1.9,
	})
	if clLegacy.ExitCode != cmdrun.ExitCPULimit || !strings.Contains(clLegacy.Stderr, "bounded: stopped at the CPU limit") {
		t.Fatalf("legacy classify: got (%d, %q), want (%d, cpu-limit message)", clLegacy.ExitCode, clLegacy.Stderr, cmdrun.ExitCPULimit)
	}

	// Legacy caller with WallSeconds showing multi-process CPU cannot be a single-process limit kill.
	clLegacyMulti := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
		Command:      "bash",
		ExitCode:     1,
		TimeSec:      600,
		EffectiveCPU: 360,
		CPUSeconds:   1464.8,
		WallSeconds:  200.0,
	})
	if clLegacyMulti.ExitCode != 1 || !strings.Contains(clLegacyMulti.Stderr, "bounded: note: the command and its children used") {
		t.Fatalf("legacy multi-process classify: got (%d, %q), want (1, note)", clLegacyMulti.ExitCode, clLegacyMulti.Stderr)
	}

	// EffectiveCPU <= 0 never triggers a CPU-limit verdict.
	for _, eff := range []int{0, -1} {
		clZero := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command:      "spin",
			ExitCode:     1,
			TimeSec:      60,
			EffectiveCPU: eff,
			CPUSeconds:   0.5,
			CommandKind:  cmdrun.CommandKindRokitShim,
		})
		if clZero.ExitCode != 1 || clZero.Stderr != "" {
			t.Fatalf("EffectiveCPU=%d: got (%d, %q), want (1, empty)", eff, clZero.ExitCode, clZero.Stderr)
		}
	}

	// Run detects a tool under $HOME/.rokit/bin as CommandKindRokitShim, while excluding rokit itself.
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	rokitBin := filepath.Join(home, ".rokit", "bin")
	if err := os.MkdirAll(rokitBin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"lune", "rokit"} {
		p := filepath.Join(rokitBin, tool)
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var luneErr bytes.Buffer
	luneCode := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "2", "--", "lune"}, cmdrun.Options{
		Dir:    tmp,
		Env:    []string{"HOME=" + home, "PATH=/usr/bin:/bin", "ZN_MEASURED=1"},
		Stderr: &luneErr,
		Runner: func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
			return proc.RunResult{
				ExitCode: 1,
				Timing:   proc.Timing{Wall: 3 * time.Second, CPU: 2 * time.Second},
			}, nil
		},
	})
	if luneCode != cmdrun.ExitCPULimit || !strings.Contains(luneErr.String(), "bounded: stopped at the CPU limit") {
		t.Fatalf("Run rokit shim lune: got (%d, %q), want (%d, cpu-limit message)", luneCode, luneErr.String(), cmdrun.ExitCPULimit)
	}

	var rokitErr bytes.Buffer
	rokitCode := cmdrun.Run(context.Background(), []string{"--time", "10", "--cpu", "2", "--", "rokit"}, cmdrun.Options{
		Dir:    tmp,
		Env:    []string{"HOME=" + home, "PATH=/usr/bin:/bin", "ZN_MEASURED=1"},
		Stderr: &rokitErr,
		Runner: func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
			return proc.RunResult{
				ExitCode: 1,
				Timing:   proc.Timing{Wall: 3 * time.Second, CPU: 2 * time.Second},
			}, nil
		},
	})
	if rokitCode != 1 || !strings.Contains(rokitErr.String(), "bounded: note: the command and its children used") {
		t.Fatalf("Run rokit manager binary: got (%d, %q), want (1, note)", rokitCode, rokitErr.String())
	}
}

func TestF0647AC3_RealRunAndLimitCodes(t *testing.T) {
	t.Parallel()

	// Distinct limit codes and child's own 124 exit stay unchanged.
	if cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "sleep", TimedOut: true, TimeSec: 12}); cl.ExitCode != cmdrun.ExitTimeout || !strings.Contains(cl.Stderr, "wall-clock limit (--time 12 s)") {
		t.Fatalf("TimedOut: got (%d, %q)", cl.ExitCode, cl.Stderr)
	}
	if cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "cmd", ExitCode: 124, TimeSec: 12, EffectiveCPU: 12, CPUSeconds: 0.1, CommandKind: cmdrun.CommandKindDirect}); cl.ExitCode != 124 || cl.Stderr != "" {
		t.Fatalf("own exit 124: got (%d, %q), want (124, empty)", cl.ExitCode, cl.Stderr)
	}
	if cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "sleep", StarterGone: true}); cl.ExitCode != cmdrun.ExitStarterGone || !strings.Contains(cl.Stderr, "process that started it is gone") {
		t.Fatalf("StarterGone: got (%d, %q)", cl.ExitCode, cl.Stderr)
	}
	if cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "sleep", Signalled: int(syscall.SIGTERM)}); cl.ExitCode != 128+int(syscall.SIGTERM) || cl.Stderr != "" {
		t.Fatalf("Signalled: got (%d, %q)", cl.ExitCode, cl.Stderr)
	}
	if cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "sh", ExitCode: 1, EffectiveCPU: 2, CPUSeconds: 1.0, WallSeconds: 1.2, CommandKind: cmdrun.CommandKindDirect}); cl.ExitCode != 1 || cl.Stderr != "" {
		t.Fatalf("below 90%% CPU: got (%d, %q), want (1, empty)", cl.ExitCode, cl.Stderr)
	}

	// Real Run: non-Rokit sh spawning parallel children that burn >= --cpu seconds total and exiting 1
	// keeps exit 1 with a note instead of falsely reporting exit 125.
	dir := t.TempDir()
	pathEnv := os.Getenv("PATH")
	var multiErr bytes.Buffer
	multiCode := cmdrun.Run(context.Background(), []string{
		"--time", "20", "--cpu", "3", "--",
		"sh", "-c",
		`perl -e '1 while (times)[0] < 0.8' & perl -e '1 while (times)[0] < 0.8' & perl -e '1 while (times)[0] < 0.8' & wait; exit 1`,
	}, cmdrun.Options{
		Dir:    dir,
		Env:    []string{"PATH=" + pathEnv, "ZN_MEASURED=1"},
		Stderr: &multiErr,
	})
	if multiCode != 1 || !strings.Contains(multiErr.String(), "bounded: note: the command and its children used") {
		t.Fatalf("real multi-child exit 1: got (%d, %q), want (1, note)", multiCode, multiErr.String())
	}
	if strings.Contains(multiErr.String(), "bounded: stopped at the CPU limit") {
		t.Fatalf("real multi-child exit 1 falsely reported CPU limit: %q", multiErr.String())
	}

	// Real Run: direct child killed by ulimit -t exits 125 naming the CPU limit.
	var cpuErr bytes.Buffer
	cpuCode := cmdrun.Run(context.Background(), []string{
		"--time", "15", "--cpu", "1", "--",
		"perl", "-e", "1 while 1",
	}, cmdrun.Options{
		Dir:    dir,
		Env:    []string{"PATH=" + pathEnv, "ZN_MEASURED=1"},
		Stderr: &cpuErr,
	})
	if cpuCode != cmdrun.ExitCPULimit || !strings.Contains(cpuErr.String(), "bounded: stopped at the CPU limit") {
		t.Fatalf("real SIGXCPU perl: got (%d, %q), want (%d, cpu-limit message)", cpuCode, cpuErr.String(), cmdrun.ExitCPULimit)
	}
}
