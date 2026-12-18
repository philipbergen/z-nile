package closecmd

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

func setupCloseFixture(t *testing.T) (wtDir string, env []string) {
	t.Helper()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir = filepath.Join(base, "wt")
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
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
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Leaf\nslug: leaf\nraft:\ndepends_on: []\nstatus: new-amber-otter-lynx\n---\n\n# c0010\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0011/c0011.md"), "---\nid: c0011\ntype: chore\ntitle: Base\nslug: base\nraft:\ndepends_on: []\nstatus: new-amber-otter-lynx\n---\n\n# c0011\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0012/c0012.md"), "---\nid: c0012\ntype: chore\ntitle: Dep\nslug: dep\nraft:\ndepends_on: [c0011]\nstatus: new-amber-otter-lynx\n---\n\n# c0012\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")
	return wtDir, env
}

func TestClosePublishedAndCarryAndDependents(t *testing.T) {
	t.Parallel()
	wtDir, env := setupCloseFixture(t)

	// Refused when a live dependent names c0011.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0011", "--reason", "not needed"})
	if code == 0 || !strings.Contains(errBuf.String(), "depends_on of c0012") {
		t.Fatalf("expected dependent refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Published close on c0010 succeeds.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "--reason", "superseded"})
	if code != 0 || !strings.Contains(out.String(), "closed c0010 on origin/main (") {
		t.Fatalf("close c0010 failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Second close on c0010 is refused as already closed.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0010", "--reason", "again"})
	if code == 0 || !strings.Contains(errBuf.String(), "already closed") {
		t.Fatalf("expected already closed refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Carried close on c0012 edits local tree without pushing.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"c0012", "--reason", "drop locally", "--carry"})
	if code != 0 || !strings.Contains(out.String(), "closed c0012 in this tree (carried)") {
		t.Fatalf("carry close failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	raw, err := os.ReadFile(filepath.Join(wtDir, ".trackers/demo/issues/c0012/c0012.md"))
	if err != nil || !strings.Contains(string(raw), "wont_do: drop locally") {
		t.Fatalf("expected wont_do in c0012.md, err=%v content=%q", err, string(raw))
	}
}
