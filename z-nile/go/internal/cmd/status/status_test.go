package status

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
	"znile/internal/statebus"
)

func testCleanPath() string {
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

func testRealGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return gitx.PreferRealGit(rg)
	}
	for _, seg := range filepath.SplitList(testCleanPath()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return gitx.PreferRealGit(cand)
		}
	}
	t.Fatal("git not found")
	return ""
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(testRealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\nstderr: %s", args, err, errBuf.String())
	}
	return string(out)
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupStatusFixture(t *testing.T) (wtDir string, env []string) {
	t.Helper()
	base := t.TempDir()
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir = filepath.Join(base, "wt")
	env = []string{
		"PATH=" + testCleanPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
	}

	runGit(t, base, env, "init", "--bare", "-b", "main", bare)
	runGit(t, base, env, "clone", bare, mainDir)
	runGit(t, mainDir, env, "checkout", "-b", "main")

	writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Demo chore\nslug: demo-chore\nraft:\ndepends_on: []\ndesign: draft\nidea: challenged\nstatus: new-amber-otter-lynx\n---\n\n# c0010: Demo chore\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0011/c0011.md"), "---\nid: c0011\ntype: chore\ntitle: Unchallenged\nslug: unchallenged\nraft:\ndepends_on: []\ndesign: draft\nidea: unchallenged\nstatus: new-amber-otter-lynx\n---\n\n# c0011\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")
	return wtDir, env
}

func TestStatusListShowAndTransitions(t *testing.T) {
	t.Parallel()
	wtDir, env := setupStatusFixture(t)

	// List all statuses.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, nil)
	if code != 0 {
		t.Fatalf("status list failed: code=%d stderr=%q", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "c0010 new Demo chore\n") {
		t.Fatalf("unexpected list output: %q", out.String())
	}

	// Show one status.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010"})
	if code != 0 || strings.TrimSpace(out.String()) != "new" {
		t.Fatalf("status c0010 failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Refused for unchallenged idea.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0011", "preparing"})
	if code == 0 || !strings.Contains(errBuf.String(), "idea-review-001.md") {
		t.Fatalf("expected unchallenged refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Claim c0010 preparing -> succeeds and remembers claim.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "preparing"})
	if code != 0 {
		t.Fatalf("status c0010 preparing failed: code=%d stderr=%q", code, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(wtDir, ".cache/tracker-claim-c0010")); err != nil {
		t.Fatalf("expected remembered claim file: %v", err)
	}

	// Give back c0010 new -> records unblocked metadata on refs/zn/state/status and clears claim.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "new"})
	if code != 0 {
		t.Fatalf("status c0010 new failed: code=%d stderr=%q", code, errBuf.String())
	}
	bus := &statebus.Bus{RepoRoot: wtDir, Remote: "origin", Env: env}
	recs, _, rerr := bus.ReadStatusAll(context.Background())
	if rerr != nil || recs["c0010"].Unblocked == nil {
		t.Fatalf("expected unblocked metadata on refs/zn/state/status, rec=%+v err=%v", recs["c0010"], rerr)
	}

	// Refused prepared under ZN_FRONT_DOOR=1.
	frontEnv := append(append([]string{}, env...), "ZN_FRONT_DOOR=1")
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: frontEnv, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "prepared"})
	if code == 0 || !strings.Contains(errBuf.String(), "not yet available in a host repository") {
		t.Fatalf("expected front-door refusal for prepared, code=%d stderr=%q", code, errBuf.String())
	}
}

func TestStatusPreparedCountsUncommittedAndUntrackedPrepLines(t *testing.T) {
	t.Parallel()
	wtDir, env := setupStatusFixture(t)

	// Claim c0010 preparing on origin/main.
	var out, errBuf bytes.Buffer
	if code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "preparing"}); code != 0 {
		t.Fatalf("claim c0010 preparing failed: code=%d stderr=%q", code, errBuf.String())
	}

	// Write a valid ready easy short-note design, an uncommitted edit to check.sh (+2/-0 vs origin/main),
	// an untracked acceptance spec (4 lines with trailing newline), and an untracked experiment (2 lines, no trailing newline).
	readyDoc := strings.Join([]string{
		"---",
		"id: c0010",
		"type: chore",
		"title: Demo chore",
		"slug: demo-chore",
		"raft:",
		"depends_on: []",
		"risk: easy",
		"design: ready",
		"idea: challenged",
		"status: preparing-amber-otter-lynx",
		"---",
		"",
		"# c0010: Demo chore",
		"",
		"## Problem",
		"- Need prep spend parity.",
		"",
		"## Solution",
		"- Count working-tree and untracked prep lines.",
		"",
		"## Design",
		"### Short note",
		"Problem: prep spend parity.",
		"Change: count working-tree and untracked files.",
		"Files: demo/a.luau",
		"Test: demo/a.spec.luau",
		"Risk: low",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- demo/a.spec.luau :: works -> AC1",
		"",
		"## Acceptance criteria",
		"### Checked",
		"- AC1: works",
		"",
		"### Judged",
		"none",
		"",
		"### Observed",
		"none",
		"",
	}, "\n")
	writeFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/c0010.md"), readyDoc)
	writeFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: works\" true\nfinish\n")
	writeFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/acceptance/a.spec.luau"), "line1\nline2\nline3\nline4\n")
	writeFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/experiments/probe.txt"), "exp1\nexp2")

	// Run `status c0010 prepared` under ZN_DISPATCH=1 before committing prep files.
	dispEnv := append(append([]string{}, env...), "ZN_DISPATCH=1")
	out.Reset()
	errBuf.Reset()
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: dispEnv, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "prepared"})
	if code != 0 {
		t.Fatalf("status c0010 prepared failed: code=%d out=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if spendFiles, _ := filepath.Glob(filepath.Join(wtDir, ".trackers/demo/issues/c0010/spend.d/*.tsv")); len(spendFiles) != 0 {
		t.Fatalf("expected zero spend.d tsv files, got %v", spendFiles)
	}
	bus := &statebus.Bus{RepoRoot: wtDir, Remote: "origin", Env: env}
	blobs, berr := bus.ReadSpendForItem(context.Background(), "c0010")
	if berr != nil || len(blobs) != 1 {
		t.Fatalf("expected 1 spend bus entry for c0010, got %v err=%v", blobs, berr)
	}
	var raw string
	for _, v := range blobs {
		raw = v
	}
	// check.sh (3 untracked lines) + acceptance/a.spec.luau (4 lines) + experiments/probe.txt (2 lines) = 9 added, 0 removed.
	if !strings.Contains(raw, "\tprep lines; measure in dispatch row\t9\t0\tprep\t") {
		t.Fatalf("expected prep spend row with added=9 removed=0, got:\n%s", raw)
	}
}

func TestStatusPreparedRefusesBadCheckPath(t *testing.T) {
	t.Parallel()
	wtDir, env := setupStatusFixture(t)

	var out, errBuf bytes.Buffer
	if code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "preparing"}); code != 0 {
		t.Fatalf("claim c0010 preparing failed: code=%d stderr=%q", code, errBuf.String())
	}
	readyDoc := strings.Join([]string{
		"---",
		"id: c0010",
		"type: chore",
		"title: Demo chore",
		"slug: demo-chore",
		"raft:",
		"depends_on: []",
		"risk: easy",
		"design: ready",
		"idea: challenged",
		"status: preparing-amber-otter-lynx",
		"---",
		"",
		"# c0010: Demo chore",
		"",
		"## Problem",
		"- Need checkpaths lint on status prepared.",
		"",
		"## Solution",
		"- Refuse missing check.sh paths before stamping prepared.",
		"",
		"## Design",
		"### Short note",
		"Problem: bad check.sh paths slip through status prepared.",
		"Change: lint check.sh in status prepared.",
		"Files: demo/a.luau",
		"Test: demo/a.spec.luau",
		"Risk: low",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- demo/a.spec.luau :: works -> AC1",
		"",
		"## Acceptance criteria",
		"### Checked",
		"- AC1: works",
		"",
		"### Judged",
		"none",
		"",
		"### Observed",
		"none",
		"",
	}, "\n")
	docPath := filepath.Join(wtDir, ".trackers/demo/issues/c0010/c0010.md")
	writeFile(t, docPath, readyDoc)
	writeFile(t, filepath.Join(wtDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\ntest -f tests/missing-status.spec.luau\ncheck \"AC1: works\" true\nfinish\n")

	out.Reset()
	errBuf.Reset()
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "prepared"})
	if code == 0 || !strings.Contains(errBuf.String(), "tests/missing-status.spec.luau") {
		t.Fatalf("expected refusal naming missing path, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	gotDoc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(gotDoc), "status: prepared-") {
		t.Fatalf("document was stamped prepared despite bad check.sh path")
	}
}
