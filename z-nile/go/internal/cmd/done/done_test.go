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
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
	"znile/internal/stageproof"
)

func TestDoneRefusesListModeAndMissingUsage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{
		RepoRoot: t.TempDir(),
		Environ:  []string{"AC_LIST=1"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"R0001"})
	if code != 1 || !strings.Contains(errBuf.String(), "AC_LIST is set") {
		t.Fatalf("expected AC_LIST refusal, got code=%d err=%q", code, errBuf.String())
	}

	errBuf.Reset()
	code = Run(ctx, guardutil.Env{
		RepoRoot: t.TempDir(),
		Environ:  []string{"ZN_LIVE=off"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, nil)
	if code != 1 || !strings.Contains(errBuf.String(), "usage: done <R-id>") {
		t.Fatalf("expected usage refusal, got code=%d err=%q", code, errBuf.String())
	}

	errBuf.Reset()
	code = Run(ctx, guardutil.Env{
		RepoRoot: t.TempDir(),
		Environ:  []string{"ZN_LIVE=off"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"R0001", "--bogus"})
	if code != 1 || !strings.Contains(errBuf.String(), "usage: done <R-id> [--stage] (unknown option --bogus)") {
		t.Fatalf("expected unknown option refusal, got code=%d err=%q", code, errBuf.String())
	}
}

func seedDoneStageFixture(t *testing.T, withOpenRework bool) (root, origin string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin = filepath.Join(base, "origin.git")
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
	write(raftDir+"/R0010.md", "---\nid: R0010\ntype: chore\ntitle: One\nslug: one\nissues: [c0010]\ndesign: ready\nrisk: easy\nstatus: active-a-b-c\n---\n\n# R0010: One\n", 0o644)
	write(raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write(issueDir+"/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-12-06\nidea: challenged\nstatus: active-a-b-c\n---\n\n# c0010: One\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n### Short note\n- Problem: P.\n- Change: C.\n- Files: `z-nile/a.txt`\n- Test: `check.sh`\n- Risk: Low.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n", 0o644)
	write(issueDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write("z-nile/a.txt", "base\n", 0o644)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "tracker: ready R0010 c0010\n\nLands: approved")
	runGit(root, "push", "-q", "-u", "origin", "main")

	runGit(root, "checkout", "-q", "-b", "R0010/1/c0010")
	write("z-nile/a.txt", "change\n", 0o644)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "c0010: One")
	finishSHA := runGit(root, "rev-parse", "HEAD")

	if withOpenRework {
		patchID, pErr := guardutil.PatchID(context.Background(), root, env, finishSHA)
		if pErr != nil || patchID == "" {
			t.Fatalf("PatchID failed: %q %v", patchID, pErr)
		}
		rework := stateutil.RenderRework([]stateutil.ReworkEntry{{
			N:        1,
			Stage:    "code",
			When:     "2026-12-19T00:00:00Z",
			Run:      "20261219T180000Z-aaaa",
			Guess:    "none",
			Rejected: "patch " + patchID,
			Owner:    "fix it",
		}})
		// Commit rework.md on main so ReadOriginRework sees the open code rework.
		runGit(root, "checkout", "-q", "main")
		write(issueDir+"/rework.md", rework, 0o644)
		runGit(root, "add", issueDir+"/rework.md")
		runGit(root, "commit", "-q", "-m", "tracker: rework c0010 code W1")
		runGit(root, "push", "-q", "origin", "main")
		runGit(root, "checkout", "-q", "R0010/1/c0010")
	}
	traceText := "# Trace: R0010\n\nCommit: " + finishSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| c0010:P1: P. | " + issueDir + "/c0010.md:18 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n| c0010:S1: S. | " + issueDir + "/c0010.md:21 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n| c0010:AC1: ok | " + issueDir + "/c0010.md:36 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n\n## Source files\n\n| file | claims |\n|---|---|\n| z-nile/a.txt | c0010:P1, c0010:S1, c0010:AC1 |\n"
	write(raftDir+"/trace.md", traceText, 0o644)
	write(raftDir+"/final-review-001.md", "# Review 001: R0010 (final mode)\n\nNo findings.\n\nVerdict: approve\n", 0o644)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "R0010: trace and review")
	runGit(root, "push", "-q", "-u", "origin", "R0010/1/c0010")
	return root, origin, env
}

func TestDoneStageRefusesNonTopLayerBranchAtSameCommit(t *testing.T) {
	t.Parallel()
	root, origin, env := seedDoneStageFixture(t, false)
	out, errOut, code, err := cli.GitRun(context.Background(), root, env, "switch", "-q", "-c", "wrong-branch")
	if err != nil || code != 0 {
		t.Fatalf("git switch failed (%d, %v): %s %s", code, err, out, errOut)
	}
	beforeOrigin, _, _, _ := cli.GitRun(context.Background(), origin, env, "rev-parse", "refs/heads/R0010/1/c0010")

	var stdout, stderr bytes.Buffer
	exitCode := Run(context.Background(), guardutil.Env{
		RepoRoot: root,
		Environ:  env,
		Stdout:   &stdout,
		Stderr:   &stderr,
	}, []string{"R0010", "--stage"})
	if exitCode == 0 {
		t.Fatalf("expected non-zero exit when staging on wrong-branch, got stdout=%q", stdout.String())
	}
	msg := stderr.String()
	for _, want := range []string{"wrong-branch", "R0010/1/c0010", "git switch R0010/1/c0010"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("expected %q in stderr, got %q", want, msg)
		}
	}
	afterOrigin, _, _, _ := cli.GitRun(context.Background(), origin, env, "rev-parse", "refs/heads/R0010/1/c0010")
	if strings.TrimSpace(afterOrigin) != strings.TrimSpace(beforeOrigin) {
		t.Fatalf("origin/R0010/1/c0010 moved from %s to %s on refused --stage", beforeOrigin, afterOrigin)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".trackers/z-nile/rafts/active/R0010", stageproof.File)); !os.IsNotExist(statErr) {
		t.Fatalf("expected no staged.md written on refused --stage")
	}
}

func TestDoneStageRefusesOpenRework(t *testing.T) {
	t.Parallel()
	root, _, env := seedDoneStageFixture(t, true)
	var stdout, stderr bytes.Buffer
	exitCode := Run(context.Background(), guardutil.Env{
		RepoRoot: root,
		Environ:  env,
		Stdout:   &stdout,
		Stderr:   &stderr,
	}, []string{"R0010", "--stage"})
	if exitCode == 0 {
		t.Fatalf("expected non-zero exit when staging with open rework, got stdout=%q", stdout.String())
	}
	msg := stderr.String()
	for _, want := range []string{"has open rework W1", "./zn done R0010 --stage"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("expected %q in stderr, got %q", want, msg)
		}
	}
	if _, statErr := os.Stat(filepath.Join(root, ".trackers/z-nile/rafts/active/R0010", stageproof.File)); !os.IsNotExist(statErr) {
		t.Fatalf("expected no staged.md written when member has open rework")
	}
}
