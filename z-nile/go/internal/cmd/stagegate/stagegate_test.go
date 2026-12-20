package stagegate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sgGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
	}
	return strings.TrimSpace(string(out))
}

func sgWrite(t *testing.T, repo, rel, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func sgCommit(t *testing.T, repo, msg string) string {
	t.Helper()
	sgGit(t, repo, "add", "-A")
	sgGit(t, repo, "commit", "-q", "-m", msg)
	return sgGit(t, repo, "rev-parse", "HEAD")
}

func sgSeed(t *testing.T) (string, string) {
	t.Helper()
	repo := t.TempDir()
	sgGit(t, repo, "init", "-q", "-b", "main")
	sgWrite(t, repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	sgWrite(t, repo, ".trackers/next", "issue 100 clear-sky\nraft 100 clear-sky\n")
	sgWrite(t, repo, ".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: base\nstatus: new\n---\n")
	return repo, sgCommit(t, repo, "seed")
}

func TestAuditBlobReadFailureFailsClosed(t *testing.T) {
	t.Parallel()
	repo, mainSHA := sgSeed(t)
	sgWrite(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: added\nstatus: new\n---\n")
	mergedSHA := sgCommit(t, repo, "add c0011")

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	shimDir := t.TempDir()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	// Fail cat-file --batch with exit 128 to verify Audit fails closed.
	script := "#!/usr/bin/env bash\n" +
		"if [ \"$1\" = \"cat-file\" ] && [ \"$2\" = \"--batch\" ]; then\n" +
		"  echo 'simulated cat-file failure' >&2\n" +
		"  exit 128\n" +
		"fi\n" +
		"exec " + quote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	why, err := Audit(context.Background(), repo, env, t.TempDir(), mainSHA, mergedSHA, []string{".trackers/z-nile"}, nil, "")
	if err != nil {
		t.Fatalf("Audit err=%v", err)
	}
	if !strings.HasPrefix(why, "the main tree could not be read for the audit: ") {
		t.Fatalf("Audit why = %q, want prefix %q", why, "the main tree could not be read for the audit: ")
	}
}

func TestAuditDetectsRetiredRootAndMisplacedSpecAndFailsClosed(t *testing.T) {
	t.Parallel()
	repo, mainSHA := sgSeed(t)
	sgWrite(t, repo, "z-nile/projects.toml", "retired = [\"tracker\"]\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	sgWrite(t, repo, ".trackers/z-nile/issues/done/c0012/c0012.md", "---\nid: c0012\ntype: chore\nslug: done\nstatus: done\n---\n")
	baseSHA := sgCommit(t, repo, "add retired and demo")

	sgWrite(t, repo, "tracker/stale.txt", "stale\n")
	retiredSHA := sgCommit(t, repo, "add retired file")
	why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), baseSHA, retiredSHA, []string{".trackers/z-nile", ".trackers/demo"}, nil, "")
	if err != nil {
		t.Fatalf("Audit(retired) err=%v", err)
	}
	if !strings.Contains(why, "old-root") {
		t.Fatalf("expected old-root refusal, got %q", why)
	}

	sgGit(t, repo, "reset", "-q", "--hard", baseSHA)
	sgWrite(t, repo, "demo/tests/acceptance/c0012/a.spec.luau", "--!strict\n")
	misplacedSHA := sgCommit(t, repo, "add misplaced spec")
	why, err = Audit(context.Background(), repo, os.Environ(), t.TempDir(), baseSHA, misplacedSHA, []string{".trackers/z-nile", ".trackers/demo"}, nil, "")
	if err != nil {
		t.Fatalf("Audit(misplaced) err=%v", err)
	}
	if !strings.Contains(why, "misplaced-spec") {
		t.Fatalf("expected misplaced-spec refusal, got %q", why)
	}

	bad := strings.Repeat("d", 40)
	why, err = Audit(context.Background(), repo, os.Environ(), t.TempDir(), bad, mainSHA, []string{".trackers/z-nile"}, nil, "")
	if err != nil || !strings.Contains(why, "the main tree could not be read for the audit:") {
		t.Fatalf("unreadable main: why=%q err=%v", why, err)
	}
	why, err = Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainSHA, bad, []string{".trackers/z-nile"}, nil, "")
	if err != nil || !strings.Contains(why, "the merged tree could not be read for the audit:") {
		t.Fatalf("unreadable merged: why=%q err=%v", why, err)
	}
}

func TestAuditEmptyMainAndDeletedProjectsTOML(t *testing.T) {
	t.Parallel()
	t.Run("empty_main_fails_closed", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		sgGit(t, repo, "init", "-q", "-b", "main")
		sgWrite(t, repo, "README.md", "empty\n")
		emptyMain := sgCommit(t, repo, "empty main")
		why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), emptyMain, emptyMain, []string{".trackers/z-nile"}, nil, "")
		if err != nil {
			t.Fatalf("Audit returned err: %v", err)
		}
		if !strings.Contains(why, "the main tree could not be prepared for the audit") {
			t.Fatalf("empty main why = %q, want %q", why, "the main tree could not be prepared for the audit")
		}
	})
	t.Run("deleted_projects_toml_refused", func(t *testing.T) {
		t.Parallel()
		repo, mainSHA := sgSeed(t)
		if err := os.Remove(filepath.Join(repo, "z-nile", "projects.toml")); err != nil {
			t.Fatal(err)
		}
		mergedSHA := sgCommit(t, repo, "delete projects.toml")
		why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainSHA, mergedSHA, []string{".trackers/z-nile"}, nil, "")
		if err != nil {
			t.Fatalf("Audit returned err: %v", err)
		}
		if !strings.Contains(why, "its merge would add an audit error: ") || !strings.Contains(why, "registry") {
			t.Fatalf("deleted projects.toml why = %q, want registry audit error", why)
		}
	})
}
