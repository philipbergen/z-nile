package done

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func seedAcceptanceDoneFixture(t *testing.T, withAudit bool, withGuess bool) (root string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root = filepath.Join(base, "main")
	env = gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
		if gerr != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, content string, mode os.FileMode) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}

	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	const (
		raftDir  = ".trackers/z-nile/rafts/active/R0010"
		issueDir = ".trackers/z-nile/issues/active/c0010"
	)
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n", 0o755)
	write("z-nile/lib/ac.sh", "#!/usr/bin/env bash\ncheck() { echo \"PASS  $1\"; }\nfinish() { exit 0; }\n", 0o755)
	write(raftDir+"/R0010.md", "---\nid: R0010\ntype: chore\ntitle: One\nslug: one\nissues: [c0010]\ndesign: ready\nrisk: normal\nstatus: active-a-b-c\n---\n\n# R0010: One\n", 0o644)
	write(raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write(issueDir+"/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-12-06\nidea: challenged\nstatus: active-a-b-c\n---\n\n# c0010: One\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n- D.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- acceptance/a_test.go :: runs -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n", 0o644)
	write(issueDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write(issueDir+"/acceptance/a_test.go", "package a\n// orig\n", 0o644)
	write("z-nile/a.txt", "base\n", 0o644)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "tracker: ready R0010 c0010")
	runGit(root, "push", "-q", "-u", "origin", "main")

	runGit(root, "checkout", "-q", "-b", "R0010/1/c0010")
	write("z-nile/a.txt", "change\n", 0o644)
	write(issueDir+"/acceptance/a_test.go", "package a\n// adapted\n", 0o644)
	if withGuess {
		write(issueDir+"/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", 0o644)
	}
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "c0010: One")
	finishSHA := runGit(root, "rev-parse", "HEAD")

	traceText := "# Trace: R0010\n\nCommit: " + finishSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| c0010:P1: P. | " + issueDir + "/c0010.md:17 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n| c0010:S1: S. | " + issueDir + "/c0010.md:20 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n| c0010:AC1: ok | " + issueDir + "/c0010.md:34 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n\n## Source files\n\n| file | claims |\n|---|---|\n| z-nile/a.txt | c0010:P1, c0010:S1, c0010:AC1 |\n"
	write(raftDir+"/trace.md", traceText, 0o644)
	auditLine := ""
	if withAudit {
		auditLine = "Acceptance audit: c0010 pass — acceptance/a_test.go: preserves AC1\n\n"
	}
	write(raftDir+"/final-review-001.md", "# Review 001: R0010 (final mode)\n\n"+auditLine+"Verdict: approve\n", 0o644)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "R0010: trace and review")
	runGit(root, "push", "-q", "-u", "origin", "R0010/1/c0010")
	return root, env
}

func TestDoneStageAndLegacyAcceptanceRules(t *testing.T) {
	t.Parallel()

	t.Run("stage passes before approval while non-staging refuses legacy unapproved adaptation", func(t *testing.T) {
		t.Parallel()
		root, env := seedAcceptanceDoneFixture(t, true, true)
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0010", "--stage"})
		if code != 0 {
			t.Fatalf("expected --stage to pass before approval, got code=%d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
		}
		out.Reset()
		errBuf.Reset()
		code = Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0010"})
		if code == 0 || !strings.Contains(strings.ToLower(errBuf.String()), "approv") || !strings.Contains(errBuf.String(), "acceptance/a_test.go") {
			t.Fatalf("expected non-staging legacy done to refuse unapproved adaptation, got code=%d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
		}
	})

	t.Run("stage refuses missing Acceptance audit line", func(t *testing.T) {
		t.Parallel()
		root, env := seedAcceptanceDoneFixture(t, false, true)
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0010", "--stage"})
		if code == 0 || !strings.Contains(errBuf.String(), "Acceptance audit") {
			t.Fatalf("expected --stage to refuse missing audit, got code=%d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
		}
	})
}
