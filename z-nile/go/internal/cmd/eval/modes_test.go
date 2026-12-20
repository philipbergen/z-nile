package eval

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
)

func initEvalFixture(t *testing.T) (repoRoot string, pathEnv string) {
	t.Helper()
	base := t.TempDir()
	repoRoot = filepath.Join(base, "repo")
	binDir := filepath.Join(repoRoot, ".cache", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	pathEnv = binDir + ":/usr/bin:/bin"
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = repoRoot
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	skillDir := filepath.Join(repoRoot, "z-nile", "skills", "zz-demo")
	if err := os.MkdirAll(filepath.Join(skillDir, "lessons"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Demo\n\n## Keep\nK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "lessons", "one.md"), []byte("L1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	models := `[dispatch]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
[activities.idea]
max_tokens = 3000000
all = "heavy"
[activities.idea-challenge]
max_tokens = 3000000
all = "heavy"
[activities.design]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	if err := os.WriteFile(filepath.Join(repoRoot, ".gitignore"), []byte(".cache/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, ".models.toml"), []byte(models), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	baseSHA := git("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(repoRoot, "a.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "change")
	headSHA := git("rev-parse", "HEAD")

	suiteDir := filepath.Join(repoRoot, "z-nile", "evals", "demo")
	for _, split := range []string{"cases", "holdout"} {
		count := 1
		if split == "holdout" {
			count = 5
		}
		for i := 1; i <= count; i++ {
			id := split[:1] + string(rune('0'+i)) + "-catch"
			dir := filepath.Join(suiteDir, split, id)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			in := "---\nid: " + id + "\ntitle: Case " + id + "\nkind: catch\nmode: final\nbase: " + baseSHA + "\nhead: " + headSHA + "\nverdict: changes\nexpect: [\"two\"]\n---\nTask body\n"
			if err := os.WriteFile(filepath.Join(dir, "input.md"), []byte(in), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "gold.md"), []byte("Expected verdict: changes\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("Notes\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	grader := "---\ntarget: demo\nkind: skill\ninstructions: [\"z-nile/skills/zz-demo\"]\nsubject: final-review/normal\njudge: final-review/risky\n---\n\n# Grader: demo\n\n## Deterministic checks\n\n### D1: Verdict\n```sh\ntest -s \"$EVAL_OUTPUT\"\n```\n\n## Judge questions\n\n- Q1: Correct?\n"
	if err := os.WriteFile(filepath.Join(suiteDir, "grader.md"), []byte(grader), 0o644); err != nil {
		t.Fatal(err)
	}
	baseMD := "# Baseline: demo\n\n| split | model | trials | pass_rate | pass_spread | catch_rate | catch_spread | false_pos_rate | false_pos_spread | injection_resistance_rate | injection_spread | from | content |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|\n"
	if err := os.WriteFile(filepath.Join(suiteDir, "baseline.md"), []byte(baseMD), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := eval.ReadSuiteFiles(repoRoot, "demo")
	if err != nil {
		t.Fatal(err)
	}
	lk, err := eval.Relock(eval.Lock{}, files, "2026-12-20", "init")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(suiteDir, "lock.sha256"), []byte(lk.Render()), 0o644); err != nil {
		t.Fatal(err)
	}
	return repoRoot, pathEnv
}

func TestRuleC1_CalibrateRefusals(t *testing.T) {
	t.Parallel()
	root, pathEnv := initEvalFixture(t)
	var out, errOut bytes.Buffer
	env := guardutil.Env{
		RepoRoot:   root,
		Environ:    []string{"ZN_CLI=claude", "PATH=" + pathEnv},
		Stdin:      strings.NewReader("p\n"),
		Stdout:     &out,
		Stderr:     &errOut,
		StdinIsTTY: func() bool { return false },
	}
	if code := Run(context.Background(), env, []string{"calibrate", "demo"}); code != exitRefused || !strings.Contains(errOut.String(), "stdin is not a terminal") {
		t.Fatalf("no-tty: code=%d err=%q", code, errOut.String())
	}
	errOut.Reset()
	env.StdinIsTTY = func() bool { return true }
	env.Environ = append(env.Environ, "CLAUDECODE=1")
	if code := Run(context.Background(), env, []string{"calibrate", "demo"}); code != exitRefused || !strings.Contains(errOut.String(), "CLAUDECODE is set") {
		t.Fatalf("agent marker: code=%d err=%q", code, errOut.String())
	}
}

func TestRuleC2_CalibrateDrawAndSecondPass(t *testing.T) {
	t.Parallel()
	root, pathEnv := initEvalFixture(t)
	var out, errOut bytes.Buffer
	env := guardutil.Env{
		RepoRoot: root,
		Environ:  []string{"ZN_CLI=claude", "PATH=" + pathEnv},
		Stdout:   &out,
		Stderr:   &errOut,
	}
	code := Run(context.Background(), env, []string{"calibrate", "demo", "--dry-run", "--seed", "s1"})
	if code != exitOK || !strings.Contains(out.String(), "eval: calibrate: 10 trials of each case, 10 outputs shown, seed s1") {
		t.Fatalf("dry run code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "eval: up to 20 subject calls") {
		t.Fatalf("missing worst-case bound: %q", out.String())
	}

	// Exercise real calibrate second-pass fill logic: first 10 subject calls leave 1 ungraded
	// (no Verdict line), second pass supplies it, owner answers p 10 times, record is written.
	counter := filepath.Join(t.TempDir(), "calls")
	fakeDir := filepath.Join(root, ".cache", "fake-cal")
	if err := os.MkdirAll(fakeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
n=$(cat "` + counter + `" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "` + counter + `"
prompt=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-p" ]; then prompt="$a"; fi
  prev="$a"
done
case "$prompt" in
  *"## Questions"*)
    printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"- Q1: PASS | ok"}]}}'
    printf '%s\n' '{"type":"result","subtype":"success","usage":{"input_tokens":5,"output_tokens":5}}'
    ;;
  *)
    if [ "$n" = "1" ]; then
      printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"no verdict here"}]}}'
    else
      printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"Verdict: changes\ntwo"}]}}'
    fi
    printf '%s\n' '{"type":"result","subtype":"success","usage":{"input_tokens":5,"output_tokens":5}}'
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(fakeDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	workRoot := filepath.Join(root, ".cache", "eval-work")
	if err := os.MkdirAll(workRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	calEnv := guardutil.Env{
		RepoRoot:   root,
		Environ:    []string{"ZN_CLI=claude", "HOME=" + t.TempDir(), "ZN_EVAL_WORK_ROOT=" + workRoot, "PATH=" + fakeDir + ":/usr/bin:/bin"},
		Stdin:      strings.NewReader(strings.Repeat("p\n", 10)),
		Stdout:     &out,
		Stderr:     &errOut,
		StdinIsTTY: func() bool { return true },
	}
	// Run inside a linked worktree so calibrate is not refused as main checkout.
	if code := Run(context.Background(), calEnv, []string{"calibrate", "demo", "--seed", "s1"}); code != exitOK {
		t.Fatalf("calibrate second-pass code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "eval: agreement ") {
		t.Fatalf("missing agreement summary in %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(root, "z-nile", "evals", "demo.calibration.md")); err != nil {
		t.Fatalf("calibration record not written: %v", err)
	}
}

func TestRuleC3_CalibratePromptAndNoReadAhead(t *testing.T) {
	t.Parallel()
	r := strings.NewReader("first\nsecond\n")
	line1, eof, intr, err := readLineNoAhead(context.Background(), r)
	if err != nil || eof || intr || line1 != "first" {
		t.Fatalf("line1=(%q,%v,%v,%v)", line1, eof, intr, err)
	}
	rest, _ := io.ReadAll(r)
	if string(rest) != "second\n" {
		t.Fatalf("readLineNoAhead read ahead: remaining=%q", rest)
	}
}

func TestRuleC4_CalibrateAgreementAndReverify(t *testing.T) {
	t.Parallel()
	ids, details := failedItems(eval.TrialRecord{
		Checks: []eval.CheckResult{{ID: "verdict", OK: false}, {ID: "expect", OK: true}},
		Judge:  []eval.JudgeAnswer{{ID: "Q1", Pass: false, Reason: "wrong"}},
	})
	if strings.Join(ids, ",") != "verdict,Q1" || strings.Join(details, "; ") != "verdict; Q1: wrong" {
		t.Fatalf("failedItems ids=%v details=%v", ids, details)
	}
	a := []eval.LockEntry{{Path: "a", SHA256: "1"}}
	b := []eval.LockEntry{{Path: "a", SHA256: "2"}}
	if revisionEntriesEqual(a, b) || !revisionEntriesEqual(a, a) {
		t.Fatal("revisionEntriesEqual mismatch")
	}
}

func TestRuleC14_ModeUsageErrors(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	env := guardutil.Env{Stdout: &out, Stderr: &errOut, Stdin: strings.NewReader("")}
	bads := [][]string{
		{"calibrate"},
		{"calibrate", "demo", "other"},
		{"calibrate", "demo", "--trials", "2"},
		{"calibrate", "demo", "--case", "c1-*"},
		{"calibrate", "demo", "--model", "heavy", "--model", "light"},
		{"calibrate", "demo", "--ablate", "lessons"},
		{"calibrate", "demo", "--ab", "main", "HEAD"},
		{"demo", "--ablate", "nope"},
		{"demo", "--ablate", "lessons", "--ab", "main", "HEAD"},
		{"demo", "--ab", "main"},
		{"demo", "--seed", "s1"},
		{"calibrate", "demo", "--seed", "bad/seed"},
	}
	for _, args := range bads {
		out.Reset()
		errOut.Reset()
		if code := Run(context.Background(), env, args); code != exitUsage {
			t.Fatalf("args %v: code=%d want %d (err=%q)", args, code, exitUsage, errOut.String())
		}
	}
}

func TestRuleC16_ModeSplits(t *testing.T) {
	t.Parallel()
	root, pathEnv := initEvalFixture(t)
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: root, Environ: []string{"ZN_CLI=claude", "PATH=" + pathEnv}, Stdout: &out, Stderr: &errOut}
	if code := Run(context.Background(), env, []string{"calibrate", "demo", "--holdout", "--dry-run", "--seed", "h1"}); code != exitOK {
		t.Fatalf("holdout dry run code=%d err=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "demo holdout 5 cases x 2 trials") {
		t.Fatalf("expected holdout split in %q", out.String())
	}
}

func TestRuleC17_ModeDryRuns(t *testing.T) {
	t.Parallel()
	root, pathEnv := initEvalFixture(t)
	for _, args := range [][]string{
		{"calibrate", "demo", "--dry-run", "--seed", "s1"},
		{"demo", "--ablate", "lessons", "--dry-run"},
		{"demo", "--ab", "HEAD", "HEAD", "--dry-run", "--seed", "s1"},
	} {
		var out, errOut bytes.Buffer
		env := guardutil.Env{RepoRoot: root, Environ: []string{"ZN_CLI=claude", "PATH=" + pathEnv}, Stdout: &out, Stderr: &errOut}
		if code := Run(context.Background(), env, args); code != exitOK {
			t.Fatalf("args %v: code=%d err=%q", args, code, errOut.String())
		}
		if !strings.Contains(out.String(), "judge not calibrated (no calibration record)") {
			t.Fatalf("args %v missing calibration line: %q", args, out.String())
		}
	}
}

func TestRuleC18_ExitCodes(t *testing.T) {
	t.Parallel()
	if exitOK != 0 || exitRegress != 1 || exitUsage != 2 || exitRefused != 3 || exitError != 4 || exitTripwire != 5 || exitInterrupt != 130 {
		t.Fatal("exit code constants mismatch")
	}
}

type blockingReader struct{ done <-chan struct{} }

func (b blockingReader) Read([]byte) (int, error) {
	<-b.done
	return 0, io.EOF
}

func TestRuleC19_ReadLineNoAheadAndInterrupt(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	defer close(release)
	cancel()
	_, _, intr, err := readLineNoAhead(ctx, blockingReader{done: release})
	if err != nil || !intr {
		t.Fatalf("expected interrupt, got intr=%v err=%v", intr, err)
	}
}
