package reject

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupRejectRepo(t *testing.T) (bare, work string) {
	t.Helper()
	tmp := t.TempDir()
	bare = filepath.Join(tmp, "origin.git")
	work = filepath.Join(tmp, "work")
	runGit(t, tmp, "init", "--bare", "-b", "main", bare)
	runGit(t, tmp, "init", "-b", "main", work)
	runGit(t, work, "remote", "add", "origin", bare)
	runGit(t, work, "config", "user.name", "Test")
	runGit(t, work, "config", "user.email", "test@example.invalid")

	writeFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	for _, rel := range []string{"z-nile/lib/fence.sh", "z-nile/lib/gitpath.sh"} {
		// affected: local (copies repo fence helpers into a throwaway fixture repo)
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		writeFile(t, work, rel, string(b))
	}
	writeFile(t, work, "z-nile/skills/zz-rules/lessons/not-worth.md", "---\ntitle: Not worth\nwhen: both\ntags: [not-worth-doing]\ncheck: Skip?\n---\n\nWhy.\n")
	writeFile(t, work, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: test-raft\nissues: [c0100, c0101]\nstatus: active-a-b-c\n---\n\n# R0010\n")
	writeFile(t, work, ".trackers/z-nile/issues/active/c0100/c0100.md", "---\nid: c0100\ntype: chore\nslug: first\nraft: R0010\nwaits: approval\nfound: rev\nstatus: active-a-b-c\n---\n\n# c0100\n")
	writeFile(t, work, ".trackers/z-nile/issues/active/c0101/c0101.md", "---\nid: c0101\ntype: chore\nslug: second\nraft: R0010\nwaits: approval\nbefore: c0100\nfound: rev\nstatus: active-a-b-c\n---\n\n# c0101\n")
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-qm", "seed")
	runGit(t, work, "push", "-qu", "origin", "main")
	return bare, work
}

// serial: swaps package-level isTerminal for the duration of the test
func TestReject_GuardsAndFollowerRepointAndDoneRaft(t *testing.T) {
	origTTY := isTerminal
	isTerminal = func(uintptr) bool { return true }
	defer func() { isTerminal = origTTY }()

	_, work := setupRejectRepo(t)
	cleanPath := "/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin"
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		cleanPath = filepath.Dir(rg) + ":" + cleanPath
	}
	env := func(extra ...string) guardutil.Env {
		return guardutil.Env{
			RepoRoot: work,
			Environ: append([]string{
				"PATH=" + cleanPath,
				"HOME=" + os.Getenv("HOME"),
				"GIT_CONFIG_NOSYSTEM=1",
				"PICKMAN_PUBLISH=1",
			}, extra...),
			Stdout: &bytes.Buffer{},
			Stderr: &bytes.Buffer{},
		}
	}

	// Refuse under ZN_DISPATCH=1.
	e := env("ZN_DISPATCH=1")
	if err := runReject(context.Background(), e, []string{"c0100", "--lesson", "zz-rules/not-worth"}); err == nil || !strings.Contains(err.Error(), "ZN_DISPATCH") {
		t.Fatalf("expected ZN_DISPATCH refusal, got %v (stderr: %s)", err, e.Stderr)
	}

	// Approve c0100 on origin/main: reject must refuse.
	writeFile(t, work, ".trackers/z-nile/issues/active/c0100/approval.md", "# approval\n")
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-qm", "approve c0100")
	runGit(t, work, "push", "-q", "origin", "main")
	eApp := env()
	if err := runReject(context.Background(), eApp, []string{"c0100", "--lesson", "zz-rules/not-worth"}); err == nil || !strings.Contains(err.Error(), "already approved") {
		t.Fatalf("expected already approved refusal, got %v (stderr: %s)", err, eApp.Stderr)
	}
	runGit(t, work, "rm", "-q", ".trackers/z-nile/issues/active/c0100/approval.md")
	runGit(t, work, "commit", "-qm", "unapprove c0100")
	runGit(t, work, "push", "-q", "origin", "main")

	// Create layer branch for c0100: reject must refuse.
	runGit(t, work, "branch", "R0010/1/c0100")
	if err := runReject(context.Background(), env(), []string{"c0100", "--lesson", "zz-rules/not-worth"}); err == nil || !strings.Contains(err.Error(), "layer branch") {
		t.Fatalf("expected layer branch refusal, got %v", err)
	}
	runGit(t, work, "branch", "-D", "R0010/1/c0100")

	// Reject c0100: re-points follower c0101 (clears before: c0100).
	if err := runReject(context.Background(), env(), []string{"c0100", "--lesson", "zz-rules/not-worth"}); err != nil {
		t.Fatalf("reject c0100 failed: %v", err)
	}
	c0101 := runGit(t, work, "show", "origin/main:.trackers/z-nile/issues/active/c0101/c0101.md")
	if strings.Contains(c0101, "before:") {
		t.Fatalf("follower c0101 still has before: after rejecting c0100:\n%s", c0101)
	}

	// Reject c0101: empties raft and moves R0010 to done/.
	if err := runReject(context.Background(), env(), []string{"c0101", "--lesson", "zz-rules/not-worth"}); err != nil {
		t.Fatalf("reject c0101 failed: %v", err)
	}
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	if _, err := exec.Command(gitBin, "-C", work, "cat-file", "-e", "origin/main:.trackers/z-nile/rafts/done/R0010/R0010.md").CombinedOutput(); err != nil {
		t.Fatalf("expected emptied raft R0010 in done/ on origin/main, got err: %v", err)
	}
}
