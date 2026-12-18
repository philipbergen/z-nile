package who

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

func TestWhoMergesGitRecordAndSpendWorker(t *testing.T) {
	t.Parallel()
	baseEnv := cleanTestEnv(t)
	repo := t.TempDir()
	runGit(t, repo, baseEnv, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	issueDir := filepath.Join(repo, ".trackers/z-nile/issues/c0010")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := func(raft, status string) string {
		return "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: " + raft + "\nstatus: " + status + "\n---\n# c0010\n"
	}
	if err := os.WriteFile(filepath.Join(issueDir, "c0010.md"), []byte(doc("", "new-a-b-c")), 0o644); err != nil {
		t.Fatal(err)
	}
	env1 := append(append([]string(nil), baseEnv...), "GIT_AUTHOR_DATE=2026-10-01T09:00:00Z", "GIT_COMMITTER_DATE=2026-10-01T09:00:00Z")
	runGit(t, repo, env1, "add", "-A")
	runGit(t, repo, env1, "commit", "-qm", "tracker: new c0010 one")

	// Move to done/ via --no-ff merge whose second parent carries agent Co-Authored-By trailer.
	runGit(t, repo, env1, "checkout", "-q", "-b", "layer")
	doneDir := filepath.Join(repo, ".trackers/z-nile/issues/done/c0010")
	if err := os.MkdirAll(filepath.Join(doneDir, "spend.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(issueDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "c0010.md"), []byte(doc("R0010", "done-a-b-c")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "provenance.md"), []byte("# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-10-02 10:00 | confirmed | human:Ann | ok |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "spend.d", "host-00000001.tsv"), []byte("when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n2026-10-02 11:00\tdeliver\t10\t2\tdeliver\t200\tclaude-opus-4-6\t\t\t\t\twall,cpu,ai\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env2 := append(append([]string(nil), baseEnv...), "GIT_AUTHOR_DATE=2026-10-02T11:00:00Z", "GIT_COMMITTER_DATE=2026-10-02T11:00:00Z")
	runGit(t, repo, env2, "add", "-A")
	runGit(t, repo, env2, "commit", "-qm", "c0010: done\n\nCo-Authored-By: Claude Opus <noreply@anthropic.com>")
	runGit(t, repo, env2, "checkout", "-q", "main")
	runGit(t, repo, env2, "merge", "--no-ff", "-q", "-m", "R0010: bind c0010", "layer")

	ctx := context.Background()
	runWho := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := Run(ctx, guardutil.Env{RepoRoot: repo, Environ: baseEnv, Stdout: &out, Stderr: &errOut, SkipBeat: true}, args)
		return code, out.String(), errOut.String()
	}

	if code, _, errS := runWho(); code != 1 || !strings.Contains(errS, "usage: who <id>") {
		t.Fatalf("usage failure: code=%d err=%q", code, errS)
	}
	if code, _, errS := runWho("c9999"); code != 1 || !strings.Contains(errS, "who: no such tracker item: c9999") {
		t.Fatalf("missing item failure: code=%d err=%q", code, errS)
	}
	code, out, errS := runWho("c0010")
	if code != 0 {
		t.Fatalf("who c0010 failed: code=%d err=%q", code, errS)
	}
	for _, want := range []string{
		"idea  human:Ann (from git)  (git)",
		"confirmed  human:Ann  ok  (record)",
		"delivered  agent:claude-opus effort unknown (from git)  raft=R0010; worker=claude-opus-4-6  (git)",
		"merged  agent:claude-opus effort unknown (from git)  (git)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("who output missing %q:\n%s", want, out)
		}
	}

	// Malformed provenance.md fails closed
	if err := os.WriteFile(filepath.Join(doneDir, "provenance.md"), []byte("bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errS := runWho("c0010"); code != 1 || !strings.Contains(errS, "who:") {
		t.Fatalf("expected malformed provenance.md to fail closed, got code=%d err=%q", code, errS)
	}
}
