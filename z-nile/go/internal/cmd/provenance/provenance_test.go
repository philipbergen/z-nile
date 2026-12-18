package provenance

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
		"GIT_AUTHOR_NAME=Ann",
		"GIT_AUTHOR_EMAIL=ann@example.invalid",
		"GIT_COMMITTER_NAME=Ann",
		"GIT_COMMITTER_EMAIL=ann@example.invalid",
		"ZN_LIVE=off",
	}
	if td := os.Getenv("TMPDIR"); td != "" {
		env = append(env, "TMPDIR="+td)
	}
	return append(env, extra...)
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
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
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s%s", args, dir, err, string(out), errBuf.String())
	}
	return strings.TrimSpace(string(out))
}

func setupRepo(t *testing.T) (mainDir, wtDir string, env []string) {
	t.Helper()
	env = cleanTestEnv(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir = filepath.Join(tmp, "main")
	wtDir = filepath.Join(tmp, "wt")
	runGit(t, tmp, env, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, tmp, env, "init", "-q", "-b", "main", mainDir)
	runGit(t, mainDir, env, "remote", "add", "origin", origin)
	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "lib", "fence.sh"), []byte("pickman_guarded() { echo unguarded; return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, ".gitignore"), []byte(".cache/\n.worktree/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mkItem := func(rel, id, status string) {
		p := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		doc := "---\nid: " + id + "\ntype: chore\ntitle: T\nslug: t\nraft: \ndepends_on: []\nstatus: " + status + "\n---\n# " + id + "\n"
		if err := os.WriteFile(filepath.Join(p, id+".md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkItem(".trackers/z-nile/issues/c0010", "c0010", "new-a-b-c")
	mkItem(".trackers/z-nile/issues/active/c0020", "c0020", "active-a-b-c")
	mkItem(".trackers/z-nile/issues/done/c0030", "c0030", "done-a-b-c")
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-qm", "seed")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-q", "-b", "work", wtDir, "origin/main")
	return mainDir, wtDir, env
}

func TestProvenanceRecordRefusalsAndPublishing(t *testing.T) {
	t.Parallel()
	mainDir, wtDir, env := setupRepo(t)
	ctx := context.Background()

	runCmd := func(dir string, e []string, args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := Run(ctx, guardutil.Env{RepoRoot: dir, Environ: e, Stdout: &out, Stderr: &errOut, SkipBeat: true}, args)
		return code, out.String(), errOut.String()
	}

	if code, _, errS := runCmd(wtDir, env, "bogus"); code != 1 || !strings.Contains(errS, "usage: provenance record") {
		t.Fatalf("bad subcommand: code=%d err=%q", code, errS)
	}
	if code, _, errS := runCmd(mainDir, env, "record", "c0010", "confirmed"); code != 1 || !strings.Contains(errS, "worktree") {
		t.Fatalf("main checkout refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runCmd(wtDir, append(env, "PICKMAN_PUBLISH=0"), "record", "c0010", "confirmed"); code != 1 || !strings.Contains(errS, "origin remote") {
		t.Fatalf("offline refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runCmd(wtDir, env, "record", "c0010", "approved"); code != 1 || !strings.Contains(errS, "record publishes unblocked, confirmed, ranked only") {
		t.Fatalf("bad event refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runCmd(wtDir, env, "record", "c0030", "confirmed"); code != 1 || !strings.Contains(errS, "is done") {
		t.Fatalf("done refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runCmd(wtDir, env, "record", "c0020", "confirmed"); code != 1 || !strings.Contains(errS, "only an unblocked row") {
		t.Fatalf("active confirmed refusal: code=%d err=%q", code, errS)
	}

	// Valid publish using git author fallback (no --actor) and --detail
	if code, _, errS := runCmd(wtDir, env, "record", "c0010", "confirmed", "--detail", "note=ok"); code != 0 {
		t.Fatalf("publish confirmed failed: code=%d err=%q", code, errS)
	}
	raw, err := os.ReadFile(filepath.Join(wtDir, ".trackers/z-nile/issues/c0010/provenance.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "| confirmed | human:Ann | note=ok |") {
		t.Fatalf("unexpected provenance.md:\n%s", string(raw))
	}

	// Active item allows unblocked
	if code, _, errS := runCmd(wtDir, env, "record", "c0020", "unblocked", "--actor", "human:Bob"); code != 0 {
		t.Fatalf("publish active unblocked failed: code=%d err=%q", code, errS)
	}
	raw2, err := os.ReadFile(filepath.Join(wtDir, ".trackers/z-nile/issues/active/c0020/provenance.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw2), "| unblocked | human:Bob |  |") {
		t.Fatalf("unexpected active provenance.md:\n%s", string(raw2))
	}
}
