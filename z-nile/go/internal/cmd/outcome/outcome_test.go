package outcome

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func putCmdTestFile(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runOutcome(repo string, env []string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: repo,
		Environ:  env,
		Stdout:   &out,
		Stderr:   &errOut,
		SkipBeat: true,
	}, args)
	return code, out.String(), errOut.String()
}

func TestOutcomeHelpAndEmptyList(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	repo := t.TempDir()
	putCmdTestFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")

	code, out, errS := runOutcome(repo, env, "--help")
	if code != 0 || !strings.Contains(out, "outcome record") || !strings.Contains(out, "outcome list") {
		t.Fatalf("--help: code=%d out=%q err=%q", code, out, errS)
	}
	code, out, errS = runOutcome(repo, env, "list")
	if code != 0 || strings.TrimSpace(out) != "outcomes: none" {
		t.Fatalf("empty list: code=%d out=%q err=%q", code, out, errS)
	}
	code, _, errS = runOutcome(repo, env, "bogus")
	if code == 0 || !strings.Contains(errS, "usage") {
		t.Fatalf("unknown subcommand: code=%d err=%q", code, errS)
	}
}

func TestOutcomeRecordProjectOverrideAndDefaultFiledAt(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	putCmdTestFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "init")

	putCmdTestFile(t, repo, "z-nile/go/internal/a/a.go", "package a\n")
	putCmdTestFile(t, repo, "pickman/src/b.luau", "return 1\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "multi-project change")
	sha := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	ts, err := time.Parse(time.RFC3339, strings.TrimSpace(gittest.Run(t, repo, env, "log", "-1", "--format=%cI", sha)))
	if err != nil {
		t.Fatal(err)
	}
	filed := ts.UTC().Add(time.Hour).Format(time.RFC3339)

	// Record with --project z-nile writes to .trackers/z-nile/outcomes.md.
	code, out, errS := runOutcome(repo, env, "record", "--merged", sha, "--kind", "incident", "--ref", "PR#77", "--summary", "cross project", "--filed-at", filed, "--project", "z-nile")
	if code != 0 || !strings.Contains(out, ".trackers/z-nile/outcomes.md") {
		t.Fatalf("record --project z-nile failed: code=%d out=%q err=%q", code, out, errS)
	}
	code, out, errS = runOutcome(repo, env, "list", "--project", "pickman")
	if code != 0 || strings.TrimSpace(out) != "outcomes: none" {
		t.Fatalf("list pickman should be empty: code=%d out=%q err=%q", code, out, errS)
	}
	code, out, errS = runOutcome(repo, env, "list", "--project", "z-nile")
	if code != 0 || !strings.Contains(out, "PR#77") || !strings.Contains(out, "| no |") {
		t.Fatalf("list z-nile missing row: code=%d out=%q err=%q", code, out, errS)
	}
	code, _, errS = runOutcome(repo, env, "list", "--project", "nope")
	if code == 0 || !strings.Contains(errS, "nope") {
		t.Fatalf("unknown project should fail: code=%d err=%q", code, errS)
	}

	// Cross-ledger duplicate refused when recording the same (merged, kind, ref) into pickman.
	code, _, errS = runOutcome(repo, env, "record", "--merged", sha, "--kind", "incident", "--ref", "PR#77", "--summary", "dup cross ledger", "--filed-at", filed, "--project", "pickman")
	if code == 0 || !strings.Contains(strings.ToLower(errS), "duplicate") {
		t.Fatalf("cross-ledger duplicate should fail: code=%d err=%q", code, errS)
	}
}

func TestOutcomeStrictFlagValidation(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	putCmdTestFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "init")
	putCmdTestFile(t, repo, ".trackers/z-nile/issues/done/f0101/f0101.md", "---\nid: f0101\ntype: feature\ntitle: F\nslug: f\nraft: R0101\nrisk: normal\nstatus: done-a-b-c\n---\n")
	putCmdTestFile(t, repo, ".trackers/z-nile/rafts/done/R0101/R0101.md", "---\nid: R0101\ntype: feature\ntitle: R\nslug: r\nissues: [f0101]\nstatus: done-a-b-c\n---\n")
	putCmdTestFile(t, repo, ".trackers/z-nile/rafts/done/R0101/final-review-001.md", "# Review 001\n\n### F1 [high] Missed nil\n\nVerdict: approve\n")
	putCmdTestFile(t, repo, "z-nile/go/internal/a/a.go", "package a\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "R0101: bind f0101")
	sha := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	ts, err := time.Parse(time.RFC3339, strings.TrimSpace(gittest.Run(t, repo, env, "log", "-1", "--format=%cI", sha)))
	if err != nil {
		t.Fatal(err)
	}
	filed := ts.UTC().Add(time.Hour).Format(time.RFC3339)

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown record flag", []string{"record", "--merged", sha, "--kind", "revert", "--ref", "d1", "--summary", "s", "--flag", "yes"}, "unknown flag"},
		{"unknown list flag", []string{"list", "--proj", "z-nile"}, "unknown flag"},
		{"missing list project value", []string{"list", "--project"}, "non-empty value"},
		{"empty record project value", []string{"record", "--merged", sha, "--kind", "revert", "--ref", "d1", "--summary", "s", "--project", ""}, "non-empty value"},
		{"repeated single-value flag", []string{"record", "--merged", sha, "--merged", sha, "--kind", "revert", "--ref", "d1", "--summary", "s"}, "duplicate flag"},
		{"contradictory match-finding and flagged no", []string{"record", "--merged", sha, "--kind", "revert", "--ref", "d1", "--summary", "s", "--filed-at", filed, "--match-finding", "R0101/final-review-001:F1[high]", "--flagged", "no"}, "contradicts"},
	}
	for _, tc := range cases {
		code, _, errS := runOutcome(repo, env, tc.args...)
		if code == 0 || !strings.Contains(strings.ToLower(errS), tc.want) {
			t.Errorf("%s: code=%d err=%q, want %q", tc.name, code, errS, tc.want)
		}
	}
}
