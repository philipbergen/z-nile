package recombine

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

func TestRecombineRetiresEmptyOther(t *testing.T) {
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
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/rafts/R0010/R0010.md"), "---\nid: R0010\ntype: chore\ntitle: Keeper\nslug: keeper\nsingle: false\nissues: [c0010]\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# R0010\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/rafts/R0020/R0020.md"), "---\nid: R0020\ntype: chore\ntitle: Other\nslug: other\nsingle: false\nissues: [c0020]\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# R0020\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0020/c0020.md"), "---\nid: c0020\ntype: chore\ntitle: Two\nslug: two\nraft: R0020\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0020\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")

	// Duplicate member ID refused.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"R0010", "R0020", "c0020", "c0020"})
	if code == 0 || !strings.Contains(errBuf.String(), "is named twice") {
		t.Fatalf("expected duplicate refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Recombine moves c0020 into R0010 and retires R0020.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"R0010", "R0020"})
	if code != 0 {
		t.Fatalf("recombine failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "recombined R0020 into R0010: c0020\n") || !strings.Contains(out.String(), "retired R0020: its folder moves to .trackers/demo/rafts/retired/R0020 in this branch\n") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
	retiredDoc := filepath.Join(wtDir, ".trackers/demo/rafts/retired/R0020/R0020.md")
	raw, err := os.ReadFile(retiredDoc)
	if err != nil || !strings.Contains(string(raw), "retired: R0010") {
		t.Fatalf("expected retired R0020 doc, err=%v content=%q", err, string(raw))
	}
}
