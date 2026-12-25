package metrics

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
)

func cleanTestPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func cleanTestEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	base := t.TempDir()
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + cleanTestPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Metrics Tester",
		"GIT_AUTHOR_EMAIL=metrics@example.invalid",
		"GIT_COMMITTER_NAME=Metrics Tester",
		"GIT_COMMITTER_EMAIL=metrics@example.invalid",
		"ZN_LIVE=off",
	}
	if td := os.Getenv("TMPDIR"); td != "" {
		env = append(env, "TMPDIR="+td)
	}
	return append(env, extra...)
}

func runGit(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		var err error
		gitBin, err = exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
	}
	gitBin = gitx.PreferRealGit(gitBin)
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func TestMetricsGitRepoAndNoGitSandbox(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	repo := t.TempDir()
	runGit(t, repo, env, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "skills", "z-design", "lessons"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "skills", "z-design", "SKILL.md"), []byte("---\nname: z-design\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "skills", "z-design", "lessons", "sample.md"), []byte("---\ntitle: Sample\nwhen: design\ntags: [scope]\ncheck: Ok?\n---\nBody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f10 := filepath.Join(repo, ".trackers/z-nile/issues/done/f0010")
	if err := os.MkdirAll(filepath.Join(f10, "spend.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f10, "f0010.md"), []byte("---\nid: f0010\ntype: feature\ntitle: F\nslug: f\nraft: R0010\nsize: 50\ncreated: 2026-10-05\nstatus: done-a-b-c\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f10, "spend.d", "host-00000001.tsv"), []byte("when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n2026-10-05 10:00\tbuild\t40\t10\tbuild\t500\tclaude-opus-4-6\t2.500\t1.000\t3.000\t\t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f10, "design-review-001.md"), []byte("# Review 001\n\nConsequences: ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f10, "harvest.md"), []byte("- design-review-001 F1 (erred z-design): z-design/sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h64 := strings.Repeat("a", 64)
	if err := os.WriteFile(filepath.Join(f10, "approval.md"), []byte("# approval\nwhen\twho\thash\tparts\n2026-10-05T09:00:00Z\tAnn\t"+h64+"\tdesign="+h64+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r10 := filepath.Join(repo, ".trackers/z-nile/rafts/done/R0010")
	if err := os.MkdirAll(r10, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r10, "R0010.md"), []byte("---\nid: R0010\ntype: feature\ntitle: R\nslug: r\nissues: [f0010]\ncreated: 2026-10-05\nstatus: done-a-b-c\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c30 := filepath.Join(repo, ".trackers/z-nile/issues/active/c0030")
	if err := os.MkdirAll(c30, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c30, "c0030.md"), []byte("---\nid: c0030\ntype: chore\ntitle: C\nslug: c\nstatus: active-a-b-c\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-qm", "seed")

	if err := os.MkdirAll(filepath.Join(repo, ".cache/dispatch/f0099"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".cache/dispatch/f0099/state.json"), []byte(`{"pending":[{"id":"f0099","phase":"prep","tokens":1234,"minutes":12.5,"model":"claude-opus-4-6","note":"dispatch z-design"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true}, []string{"f0010"})
	if code != 0 {
		t.Fatalf("metrics f0010 failed: code=%d err=%q", code, errOut.String())
	}
	s := out.String()
	for _, want := range []string{
		"| f0010 | feature | R0010 | 40 | 10 |",
		"Stages for f0010.",
		"Approvals for f0010: 1 (re-approvals 0).",
		"| R0010 | 1 | 0 | second-order |",
		"| f0010 | 50 | 50 | 1.00 |",
		"| scope | 1 | 1 |",
		`unrecorded spend: f0099 prep 1234 tokens, 12.5 min, claude-opus-4-6, note "dispatch z-design"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("metrics output missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "| c0030 |") {
		t.Error("active c0030 should not appear without --include-active")
	}

	out.Reset()
	errOut.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true}, []string{"--include-active"})
	if code != 0 || !strings.Contains(out.String(), "| c0030 | chore |") {
		t.Fatalf("metrics --include-active failed: code=%d err=%q", code, errOut.String())
	}

	// .git-less sandbox
	sandbox := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sandbox, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sandbox, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: sandbox, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true}, nil)
	if code != 0 || !strings.Contains(out.String(), "no readable git history here:") {
		t.Fatalf("metrics in .git-less sandbox failed: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestMetricsSkipsADivergedLedger(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	runGit(t, tmp, env, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, tmp, env, "init", "-q", "-b", "main", repo)
	runGit(t, repo, env, "remote", "add", "origin", origin)
	write := func(rel, text string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	const dir = ".trackers/z-nile/issues/done/f0010"
	write(dir+"/f0010.md", "---\nid: f0010\ntype: feature\ntitle: F\nslug: f\nraft: R0010\ncreated: 2026-10-05\nstatus: done-a-b-c\n---\n")
	write(".trackers/z-nile/rafts/done/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: R\nslug: r\nissues: [f0010]\ncreated: 2026-10-05\nstatus: done-a-b-c\n---\n")
	ledger := func(rows ...string) string {
		return "# Spend: f0010 F\n\n| # | when | commit | +lines | -lines | minutes | attribution |\n|---|---|---|---|---|---|---|\n" + strings.Join(rows, "")
	}
	row1 := "| 1 | 2026-10-05 10:00 | f0010: a | 40 | 10 | 5.0 | focus |\n"
	write(dir+"/spend.md", ledger(row1, "| 2 | 2026-10-05 11:00 | f0010: origin's | 7 | 0 | 1.0 | focus |\n"))
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-qm", "seed")
	runGit(t, repo, env, "push", "-q", "-u", "origin", "main")

	run := func() (string, string) {
		var out, errOut bytes.Buffer
		if code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true}, nil); code != 0 {
			t.Fatalf("metrics: code=%d err=%q", code, errOut.String())
		}
		return out.String(), errOut.String()
	}

	// the working tree's second row differs from origin's: neither ledger extends the other
	write(dir+"/spend.md", ledger(row1, "| 2 | 2026-10-05 11:00 | f0010: local | 900 | 0 | 1.0 | focus |\n"))
	out, errS := run()
	if !strings.Contains(errS, "metrics: f0010 spend.md on origin/main and in the working tree have diverged; skipped") {
		t.Fatalf("a diverged ledger must be named and skipped: %q", errS)
	}
	if strings.Contains(out, "| f0010 | feature | R0010 |") {
		t.Fatalf("a diverged ledger must not be counted:\n%s", out)
	}

	// a working tree that extends origin's ledger is the one counted
	write(dir+"/spend.md", ledger(row1, "| 2 | 2026-10-05 11:00 | f0010: origin's | 7 | 0 | 1.0 | focus |\n",
		"| 3 | 2026-10-05 12:00 | f0010: more | 3 | 1 | 1.0 | focus |\n"))
	out, errS = run()
	if strings.Contains(errS, "diverged") || !strings.Contains(out, "| f0010 | feature | R0010 | 50 | 11 |") {
		t.Fatalf("an extending ledger must be counted: err=%q\n%s", errS, out)
	}
}

func TestMetricsOutcomesEmptyAndNotCounted(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	repo := t.TempDir()
	runGit(t, repo, env, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers/z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	orphan := "# Outcomes\n\n| merged | merged_at | filed_at | kind | ref | risk | approval | findings | flagged | summary |\n|---|---|---|---|---|---|---|---|---|---|\n| " + strings.Repeat("f", 40) + " | 2026-12-01T00:00:00Z | 2026-12-02T00:00:00Z | revert | d0099 | normal | auto:unapproved | - | no | orphan |\n"
	if err := os.WriteFile(filepath.Join(repo, ".trackers/z-nile/outcomes.md"), []byte(orphan), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-qm", "init")
	var out, errOut bytes.Buffer
	if code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true}, nil); code != 0 {
		t.Fatalf("metrics: code=%d err=%q", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{
		"Reviewer miss share: n/a (0 outcomes recorded)",
		"Not counted: 1 unmatched merged SHA.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}

	// Duplicate across two project ledgers is deduplicated and reported in Not counted.
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers/pickman"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers/pickman/outcomes.md"), []byte(orphan), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Run(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true}, nil); code != 0 {
		t.Fatalf("metrics dup: code=%d err=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "1 duplicate outcome row") {
		t.Errorf("missing duplicate outcome row count in:\n%s", out.String())
	}
}
