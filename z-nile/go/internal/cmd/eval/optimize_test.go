package eval

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func runEvalArgs(t *testing.T, repoRoot string, env []string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot:   repoRoot,
		Environ:    env,
		Stdin:      strings.NewReader(""),
		Stdout:     &stdout,
		Stderr:     &stderr,
		StdinIsTTY: func() bool { return false },
	}, args)
	return code, stdout.String(), stderr.String()
}

func TestRuleO1_OptimizeUsageAndBounds(t *testing.T) {
	t.Parallel()
	bad := [][]string{
		{"optimize"},
		{"optimize", "demo"},
		{"optimize", "demo", "--max-cost", "0"},
		{"optimize", "demo", "--max-cost", "1000000000001"},
		{"optimize", "demo", "--max-cost", "5000", "--max-cost", "6000"},
		{"optimize", "demo", "--max-cost", "5000", "--max-iters", "0"},
		{"optimize", "demo", "--max-cost", "5000", "--max-iters", "101"},
		{"optimize", "demo", "--max-cost", "5000", "--trials", "0"},
		{"optimize", "demo", "--max-cost", "5000", "--trials", "21"},
		{"optimize", "demo", "--max-cost", "5000", "--model", "heavy", "--model", "ultra"},
		{"optimize", "demo", "--max-cost", "5000", "--proposer", "huge"},
		{"optimize", "demo", "--max-cost", "5000", "--proposer-cli", "nope"},
		{"optimize", "demo", "--max-cost", "5000", "--holdout"},
		{"optimize", "demo", "--max-cost", "5000", "--case", "c1"},
		{"optimize", "demo", "--max-cost", "5000", "--relock"},
		{"optimize", "demo", "--max-cost", "5000", "--reason", "x"},
		{"optimize", "demo", "--max-cost", "5000", "--set-baseline", "r.json"},
		{"optimize", "demo", "--max-cost", "5000", "--ablate", "lessons"},
		{"optimize", "demo", "--max-cost", "5000", "--ab", "HEAD", "HEAD"},
		{"optimize", "demo", "--max-cost", "5000", "--seed", "s1"},
	}
	for _, args := range bad {
		if _, err := parseArgs(args); err == nil {
			t.Fatalf("parseArgs(%v) succeeded, want usage error", args)
		}
	}
	if _, err := parseArgs([]string{"optimize", "demo", "--max-cost", "1", "--max-iters", "1", "--trials", "1"}); err != nil {
		t.Fatalf("lower bounds rejected: %v", err)
	}
	if _, err := parseArgs([]string{"optimize", "demo", "--max-cost", "1000000000000", "--max-iters", "100", "--trials", "20"}); err != nil {
		t.Fatalf("upper bounds rejected: %v", err)
	}
}

// TestRuleO1_OptimizeFlagsOutsideOptimize enforces R0312 ruling f0629 G23 (RC11).
func TestRuleO1_OptimizeFlagsOutsideOptimize(t *testing.T) {
	t.Parallel()
	cases := [][]string{
		{"demo", "--max-cost", "5000"},
		{"demo", "--max-iters", "5"},
		{"demo", "--proposer", "light"},
		{"demo", "--proposer-cli", "claude"},
		{"calibrate", "demo", "--max-cost", "5000"},
		{"calibrate", "demo", "--max-iters", "5"},
		{"demo", "--ablate", "lessons", "--proposer", "light"},
		{"demo", "--ab", "HEAD", "HEAD", "--proposer-cli", "claude"},
	}
	for _, args := range cases {
		code, _, errOut := runEvalArgs(t, t.TempDir(), []string{"PATH=/usr/bin:/bin"}, args...)
		if code != exitUsage {
			t.Fatalf("Run(%v): exit=%d, want 2 (stderr=%s)", args, code, errOut)
		}
		if !strings.Contains(errOut, "usage: zn eval") {
			t.Fatalf("Run(%v): missing usage text in stderr=%s", args, errOut)
		}
	}
}

func TestRuleO2_RefusesSymlinkedEvalCache(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(repo, ".cache", "evals")); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runEvalArgs(t, repo, []string{"PATH=/usr/bin:/bin", "ZN_DISPATCH=1"}, "optimize", "demo", "--max-cost", "5000")
	if code != exitRefused {
		t.Fatalf("refused run exit=%d, want 3 (stderr=%s)", code, errOut)
	}
}

func TestRuleO15_HelpDocumentsDryRunAndOptimize(t *testing.T) {
	t.Parallel()
	code, out, errOut := runEvalArgs(t, t.TempDir(), []string{"PATH=/usr/bin:/bin"}, "--help")
	if code != 0 {
		t.Fatalf("--help exit=%d stderr=%s", code, errOut)
	}
	for _, want := range []string{
		"zn eval optimize <target> --max-cost <tokens>",
		"--max-iters", "--proposer <alias>", "--proposer-cli",
		"optimize_cost_margin", ".cache/evals/<target>/optimize-<date>.md",
		"eval-optimize/<target>-<stamp>", "never pushes", "ZN_DISPATCH",
		"the proposer may only read and edit files in its own folder",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("--help missing %q:\n%s", want, out)
		}
	}
}

func TestRuleO16_ExitCodes(t *testing.T) {
	t.Parallel()
	if exitOK != 0 || exitRegress != 1 || exitUsage != 2 || exitRefused != 3 || exitError != 4 || exitTripwire != 5 {
		t.Fatalf("unexpected exit constants")
	}
}

func TestRuleO17_InterruptExitCode(t *testing.T) {
	t.Parallel()
	if exitInterrupt != 130 {
		t.Fatalf("exitInterrupt=%d, want 130", exitInterrupt)
	}
}

func TestRuleO20_FormatPercentBP(t *testing.T) {
	t.Parallel()
	if formatPercentBP(1000) != "10" || formatPercentBP(250) != "2.5" || formatPercentBP(1005) != "10.05" {
		t.Fatalf("formatPercentBP mismatch")
	}
}

func TestRuleO22_CalibrationHelpMention(t *testing.T) {
	t.Parallel()
	code, out, _ := runEvalArgs(t, t.TempDir(), []string{"PATH=/usr/bin:/bin"}, "--help")
	if code != 0 || !strings.Contains(out, "calibrate") {
		t.Fatalf("calibrate missing from help")
	}
}

func TestRuleO23_OfferFailureConstant(t *testing.T) {
	t.Parallel()
	// Ensure exit 6 is distinct from all other exit constants.
	for _, c := range []int{exitOK, exitRegress, exitUsage, exitRefused, exitError, exitTripwire, exitInterrupt} {
		if c == 6 {
			t.Fatalf("exit 6 collides with another constant")
		}
	}
}
