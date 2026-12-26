package deliveryutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/store"
)

func TestBuildBasePartialLandingAndCacheHit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	mainDir := filepath.Join(root, "main")
	env := []string{
		"PATH=/usr/bin:/bin",
		"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
	}
	mustGit := func(dir string, args ...string) string {
		t.Helper()
		out, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
		if err != nil || code != 0 {
			t.Fatalf("git %v failed (%d %v): %s", args, code, err, stderr)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustGit(root, "init", "--bare", "-b", "main", origin)
	mustGit(root, "clone", origin, mainDir)
	mustGit(mainDir, "checkout", "-b", "main")
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/done/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: A\nslug: a\nissues: [f0010]\ndesign: ready\ncreated: 2026-12-25\nstatus: done-a-b-c\n---\n# R0010\n")
	write(".trackers/z-nile/rafts/active/R0020/R0020.md", "---\nid: R0020\ntype: feature\ntitle: B\nslug: b\nissues: [f0020]\ndesign: ready\ncreated: 2026-12-25\nstatus: active-a-b-c\n---\n# R0020\n")
	write(".trackers/z-nile/rafts/active/R0030/R0030.md", "---\nid: R0030\ntype: feature\ntitle: C\nslug: c\nissues: [f0030]\ndesign: ready\ncreated: 2026-12-25\nstatus: active-a-b-c\n---\n# R0030\n\n## Order & dependencies\nf0030\n")
	write(".trackers/z-nile/issues/active/f0030/f0030.md", "---\nid: f0030\ntype: feature\ntitle: C\nslug: c\nraft: R0030\ndepends_on: [f0010, f0020]\ndesign: ready\ncreated: 2026-12-25\nstatus: active-a-b-c\n---\n# f0030\n")
	write("a.txt", "landed-A\n")
	mustGit(mainDir, "config", "user.name", "T")
	mustGit(mainDir, "config", "user.email", "t@example.invalid")
	mustGit(mainDir, "add", "-A")
	mustGit(mainDir, "commit", "-m", "tracker: ready R0030 C\n\nLands: approved\nOn: R0010 R0020")
	mainSHA := mustGit(mainDir, "rev-parse", "HEAD")
	mustGit(mainDir, "push", "-u", "origin", "main")

	// Create unlanded base R0020 branch with b.txt.
	wtB := filepath.Join(root, "wt-B")
	mustGit(mainDir, "worktree", "add", "-b", "R0020/1/f0020", wtB, "origin/main")
	if err := os.WriteFile(filepath.Join(wtB, "b.txt"), []byte("unlanded-B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(wtB, "add", "b.txt")
	mustGit(wtB, "commit", "-m", "f0020: B")
	mustGit(wtB, "push", "-u", "origin", "R0020/1/f0020")

	tracker, err := store.OpenTracker(mainDir)
	if err != nil {
		t.Fatal(err)
	}
	raft, err := tracker.Get("R0030")
	if err != nil {
		t.Fatal(err)
	}
	genv := guardutil.Env{RepoRoot: mainDir, Environ: env}
	sha1, err := BuildBase(ctx, genv, tracker, *raft)
	if err != nil {
		t.Fatalf("BuildBase: %v", err)
	}
	if sha1 == "" {
		t.Fatalf("expected non-empty base SHA")
	}
	// Must contain both landed a.txt from origin/main and unlanded b.txt from R0020.
	if got := mustGit(mainDir, "show", sha1+":a.txt"); got != "landed-A" {
		t.Fatalf("base a.txt = %q, want landed-A", got)
	}
	if got := mustGit(mainDir, "show", sha1+":b.txt"); got != "unlanded-B" {
		t.Fatalf("base b.txt = %q, want unlanded-B", got)
	}
	body := mustGit(mainDir, "log", "-1", "--format=%B", sha1)
	if !strings.Contains(body, "Base-Tips: ") || !strings.Contains(body, "main="+mainSHA) || !strings.Contains(body, "R0020=") {
		t.Fatalf("expected Base-Tips with main=%s and R0020=, got:\n%s", mainSHA, body)
	}
	// Second call must hit cache and return exact same SHA.
	sha2, err := BuildBase(ctx, genv, tracker, *raft)
	if err != nil || sha2 != sha1 {
		t.Fatalf("expected cached base SHA %s, got %s (err=%v)", sha1, sha2, err)
	}
}
