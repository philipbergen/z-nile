package eval

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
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
	modes := [][]string{
		{"demo"},
		{"calibrate", "demo"},
		{"demo", "--ablate", "lessons"},
		{"demo", "--ab", "HEAD", "HEAD"},
	}
	flags := [][]string{
		{"--max-cost", "5000"},
		{"--max-iters", "5"},
		{"--proposer", "light"},
		{"--proposer-cli", "claude"},
	}
	for _, m := range modes {
		for _, f := range flags {
			args := append(append([]string(nil), m...), f...)
			code, _, errOut := runEvalArgs(t, t.TempDir(), []string{"PATH=/usr/bin:/bin"}, args...)
			if code != exitUsage {
				t.Fatalf("Run(%v): exit=%d, want 2 (stderr=%s)", args, code, errOut)
			}
			if !strings.Contains(errOut, "usage: zn eval") {
				t.Fatalf("Run(%v): missing usage text in stderr=%s", args, errOut)
			}
		}
	}
}

func TestRuleO2_NoFilesOnWorkRootRefusal(t *testing.T) {
	t.Parallel()
	root, pathEnv := initOptimizeEvalFixture(t)
	// Empty HOME and unset ZN_EVAL_WORK_ROOT always triggers resolveWorkRoot refusal (exit 3),
	// whether doctor.Checking is true or false (including when TMPDIR lies inside an outer .cache).
	code, _, errOut := runEvalArgs(t, root, []string{"ZN_CLI=claude", "PATH=" + pathEnv}, "optimize", "demo", "--max-cost", "50000")
	if code != exitRefused {
		t.Fatalf("expected exit 3 on refused work root, got %d (stderr=%s)", code, errOut)
	}
	evalDir := filepath.Join(root, ".cache", "evals", "demo")
	if ents, err := os.ReadDir(evalDir); err == nil && len(ents) > 0 {
		t.Fatalf("expected no lock/log files on exit-3 refusal, found %v", ents)
	}
}

func initOptimizeEvalFixture(t *testing.T) (repoRoot string, pathEnv string) {
	t.Helper()
	repoRoot, pathEnv = initEvalFixture(t)
	graderPath := filepath.Join(repoRoot, "z-nile", "evals", "demo", "grader.md")
	data, err := os.ReadFile(graderPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(data), "judge: final-review/risky\n", "judge: final-review/risky\noptimize_cost_margin: 10\n", 1)
	if err := os.WriteFile(graderPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := eval.ReadSuiteFiles(repoRoot, "demo")
	if err != nil {
		t.Fatal(err)
	}
	lk, err := eval.Relock(eval.Lock{}, files, "2026-12-20", "add margin")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "z-nile", "evals", "demo", "lock.sha256"), []byte(lk.Render()), 0o644); err != nil {
		t.Fatal(err)
	}
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	addCmd := exec.Command(gitBin, "add", "-A")
	addCmd.Dir = repoRoot
	addCmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	if out, err := addCmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	cmd := exec.Command(gitBin, "commit", "-m", "add margin")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	return repoRoot, pathEnv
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
	root, pathEnv := initOptimizeEvalFixture(t)
	dcode, dout, derr := runEvalArgs(t, root, []string{"ZN_CLI=claude", "PATH=" + pathEnv}, "optimize", "demo", "--max-cost", "50000", "--max-iters", "2", "--dry-run")
	if dcode != exitOK {
		t.Fatalf("optimize --dry-run exit=%d stderr=%s", dcode, derr)
	}
	for _, want := range []string{"cost margin 10%", "up to 2 iterations:", "cost cap 50000 tokens", "proposer "} {
		if !strings.Contains(dout, want) {
			t.Fatalf("optimize --dry-run missing %q:\n%s", want, dout)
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
	root, pathEnv := initOptimizeEvalFixture(t)
	// Non-FilesOnly proposer CLI (agy) must be refused with exit 3.
	modelsPath := filepath.Join(root, ".models.toml")
	mbytes, err := os.ReadFile(modelsPath)
	if err != nil {
		t.Fatal(err)
	}
	extra := "\n[clis.agy]\nheavy = { model = \"gemini-4-neon-high\" }\n"
	if err := os.WriteFile(modelsPath, append(mbytes, []byte(extra)...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runEvalArgs(t, root, []string{"ZN_CLI=claude", "PATH=" + pathEnv}, "optimize", "demo", "--max-cost", "50000", "--proposer-cli", "agy", "--dry-run")
	if code != exitRefused || !strings.Contains(errOut, "cannot confine its tools") {
		t.Fatalf("expected non-FilesOnly refusal (exit 3), got %d stderr=%q", code, errOut)
	}
}

func TestRuleO22_CalibrationHelpMention(t *testing.T) {
	t.Parallel()
	root, pathEnv := initOptimizeEvalFixture(t)
	code, out, errOut := runEvalArgs(t, root, []string{"ZN_CLI=claude", "PATH=" + pathEnv}, "optimize", "demo", "--max-cost", "50000", "--dry-run")
	if code != exitOK || !strings.Contains(out, "judge not calibrated (no calibration record)") {
		t.Fatalf("optimize dry-run missing calibration line: code=%d out=%q err=%q", code, out, errOut)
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
