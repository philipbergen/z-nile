package unfold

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

func TestUnfoldLiveAndDeadRaft(t *testing.T) {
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
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/rafts/R0010/R0010.md"), "---\nid: R0010\ntype: chore\ntitle: Bundle\nslug: bundle\nsingle: false\nissues: [c0010, c0011]\ngrouped: [c0010@111111111111, c0011@222222222222]\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# R0010\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0011/c0011.md"), "---\nid: c0011\ntype: chore\ntitle: Two\nslug: two\nraft: R0010\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0011\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0020/c0020.md"), "---\nid: c0020\ntype: chore\ntitle: Orphan\nslug: orphan\nraft: R0099\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0020\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")

	// Live backlog raft unfold.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"R0010", "c0011"})
	if code != 0 || strings.TrimSpace(out.String()) != "unfolded c0011 from R0010" {
		t.Fatalf("unfold live failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	issueRaw, _ := os.ReadFile(filepath.Join(wtDir, ".trackers/demo/issues/c0011/c0011.md"))
	if !strings.Contains(string(issueRaw), "raft: \n") {
		t.Fatalf("expected cleared raft: line:\n%s", string(issueRaw))
	}

	// Dead (missing) raft unfold requires no claim.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"R0099", "c0020"})
	if code != 0 || strings.TrimSpace(out.String()) != "unfolded c0020 from R0099 (missing: nothing to claim)" {
		t.Fatalf("unfold dead failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
