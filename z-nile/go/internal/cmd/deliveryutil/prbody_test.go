package deliveryutil

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestRefreshPRBodiesWarnsOnFailedEdit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin-github.com", "x", "y.git")
	repo := filepath.Join(tmp, "repo")
	bin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(origin), 0o755); err != nil {
		t.Fatal(err)
	}
	ghStub := "#!/bin/sh\ncase \"$1 $2\" in\n  \"pr list\") echo 11; exit 0 ;;\n  \"pr edit\") echo \"gh: HTTP 502\" >&2; exit 1 ;;\nesac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(ghStub), 0o755); err != nil {
		t.Fatal(err)
	}
	env := gittest.Env(t, "ZN_LIVE=off", "PATH="+bin+":/usr/bin:/bin")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeRel := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeRel("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeRel(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Stack\nslug: stack\nlayers: reviewed\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# R0010\n\n## Theme\nTheme text.\n\n## Order & dependencies\nc0010\n")
	writeRel(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0010\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")
	gittest.Run(t, repo, env, "checkout", "-q", "-b", "R0010/1/c0010")
	writeRel("z-nile/a.txt", "a\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0010: One")

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	raftItem, _ := tracker.Get("R0010")
	var out, errBuf bytes.Buffer
	RefreshPRBodies(ctx, guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}, tracker, *raftItem)
	if !strings.Contains(errBuf.String(), "warning: could not update PR #11 body") {
		t.Fatalf("expected warning on failed gh pr edit, got stderr=%q", errBuf.String())
	}
}
