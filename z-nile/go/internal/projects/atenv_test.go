package projects

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gitx"
)

func cleanTestPath() string {
	var kept []string
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.Clean(seg), string(filepath.Separator)+"z-nile"+string(filepath.Separator)+"bin") || filepath.Clean(seg) == "z-nile/bin" {
			continue
		}
		kept = append(kept, seg)
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

// serial: changes the process's environment (t.Setenv)
func TestAtEnvIsolatesProcessGitDir(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	other := t.TempDir()

	cleanEnv := []string{"PATH=" + cleanTestPath(), "HOME=" + t.TempDir()}
	runGit := func(cwd string, args ...string) {
		t.Helper()
		cmd, err := gitCmdEnv(ctx, cwd, cleanEnv, args...)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGit(dir, "init", "-q", "-b", "main")
	runGit(other, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, File), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(dir, "add", "-A")
	runGit(dir, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-qm", "seed")

	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	reg, err := AtEnv(ctx, dir, cleanEnv, "HEAD")
	if err != nil {
		t.Fatalf("AtEnv failed under hostile GIT_DIR: %v", err)
	}
	if len(reg.Projects) != 1 || reg.Projects[0].Name != "z-nile" {
		t.Fatalf("unexpected registry: %+v", reg)
	}
}
