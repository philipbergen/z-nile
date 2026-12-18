package record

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
		"GIT_AUTHOR_NAME=Rec Tester",
		"GIT_AUTHOR_EMAIL=rec@example.invalid",
		"GIT_COMMITTER_NAME=Rec Tester",
		"GIT_COMMITTER_EMAIL=rec@example.invalid",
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

func TestRecordReportUnmeasuredAndSymlinkRefusal(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	repo := t.TempDir()
	runGit(t, repo, env, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "add", "f.txt")
	runGit(t, repo, env, "commit", "-qm", "init")

	reportPath := filepath.Join(repo, "rpt.txt")
	if err := os.WriteFile(reportPath, []byte("wall=1.500\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: repo,
		Environ:  append(env, "ZN_TOP="+repo),
		Stdout:   &out,
		Stderr:   &errOut,
		SkipBeat: true,
	}, []string{"--id", "c0010", "--phase", "test", "--subject", "suite", "--report", "rpt.txt"})
	if code != 0 {
		t.Fatalf("record failed: code=%d stderr=%q", code, errOut.String())
	}
	bufPath := strings.TrimSpace(out.String())
	raw, err := os.ReadFile(bufPath)
	if err != nil {
		t.Fatal(err)
	}
	line := string(raw)
	// test defaults to wall=1.500, missing cpu from report recorded in unmeasured
	if !strings.Contains(line, "\ttest\ttest\tsuite\t1.500\t\t\t1.500\t\t\tcpu\tc0010\tmain\t") {
		t.Fatalf("unexpected measure.tsv line: %q", line)
	}

	// Symlinked .cache must be refused
	symRepo := t.TempDir()
	realCache := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(realCache, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realCache, filepath.Join(symRepo, ".cache")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: symRepo,
		Environ:  append(env, "ZN_TOP="+symRepo),
		Stdout:   &out,
		Stderr:   &errOut,
		SkipBeat: true,
	}, []string{"--id", "c0010", "--phase", "other", "--wall", "0.5"})
	if code != 1 || !strings.Contains(errOut.String(), "record: could not append the measurement") {
		t.Fatalf("expected symlink refusal, got code=%d stderr=%q", code, errOut.String())
	}
}
