package rework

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

func TestReworkGuardsAndDesignIdeaPublish(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(base, "wt")
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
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
	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft:\ndepends_on: []\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n\n## Problem\nMissing.\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\ncheck \"AC1\" true\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/guesses.md"), "# guesses\n- G1 (design, 2026-12-01): q. Chose: a. Why: b.\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0011/c0011.md"), "---\nid: c0011\ntype: chore\ntitle: Prep\nslug: prep\nraft:\ndepends_on: []\ndesign: ready\nstatus: preparing-amber-otter-lynx\n---\n\n# c0011\n\n## Problem\nMissing.\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")

	// --help and --lessons work even without TTY.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return false }}, []string{"--help"})
	if code != 0 || !strings.Contains(out.String(), "usage: rework ") {
		t.Fatalf("expected --help exit 0, code=%d out=%q", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return false }}, []string{"--lessons"})
	if code == 0 || !strings.Contains(errBuf.String(), "--lessons is not built yet") {
		t.Fatalf("expected --lessons refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Non-TTY refused.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return false }}, []string{"c0010", "--stage", "design", "--note", "fix"})
	if code == 0 || !strings.Contains(errBuf.String(), "without a terminal on stdin") {
		t.Fatalf("expected non-TTY refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Agent marker refused even with TTY.
	agentEnv := append(append([]string{}, env...), "CLAUDECODE=1")
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: agentEnv, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return true }}, []string{"c0010", "--stage", "design", "--note", "fix"})
	if code == 0 || !strings.Contains(errBuf.String(), "CLAUDECODE is set") {
		t.Fatalf("expected agent marker refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Design rework with TTY publishes rework.md and resets design: draft + new stamp.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return true }}, []string{"c0010", "--stage", "design", "--guess", "G1", "--note", "recheck"})
	if code != 0 || strings.TrimSpace(out.String()) != "reworked c0010 at design stage (W1)" {
		t.Fatalf("rework design failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	rwText := runGit(t, wtDir, env, "show", "origin/main:.trackers/demo/issues/c0010/rework.md")
	if !strings.Contains(rwText, "## W1 (design, ") || !strings.Contains(rwText, "- guess: G1") || !strings.Contains(rwText, "- owner: recheck") {
		t.Fatalf("unexpected rework.md:\n%s", rwText)
	}

	// Idea rework on preparing issue preserves preparing stamp.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return true }}, []string{"c0011", "--stage", "idea", "--note", "rethink"})
	if code != 0 || strings.TrimSpace(out.String()) != "reworked c0011 at idea stage (W1)" {
		t.Fatalf("rework idea failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	doc11 := runGit(t, wtDir, env, "show", "origin/main:.trackers/demo/issues/c0011/c0011.md")
	if !strings.Contains(doc11, "design: draft") || !strings.Contains(doc11, "status: preparing-amber-otter-lynx") {
		t.Fatalf("expected preserved preparing stamp and design: draft:\n%s", doc11)
	}
}
