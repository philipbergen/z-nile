package deliveryutil

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestLayerReworkState_InFrontHigherPosition(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	root := filepath.Join(tmp, "repo")
	env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_PUBLISH=0")
	gittest.Run(t, tmp, env, "init", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "init", "-b", "main", root)
	gittest.Run(t, root, env, "remote", "add", "origin", origin)
	gittest.Run(t, root, env, "config", "user.name", "Test")
	gittest.Run(t, root, env, "config", "user.email", "test@example.invalid")

	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: r\nissues: [c0010, c0100]\nstatus: active-a-b-c\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
	write(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Back\nslug: back\nraft: R0010\nstatus: active-a-b-c\n---\n")
	write(".trackers/z-nile/issues/active/c0100/c0100.md", "---\nid: c0100\ntype: chore\ntitle: Front\nslug: front\nraft: R0010\nwaits: approval\nbefore: c0010\nfound: rev\nstatus: active-a-b-c\n---\n")
	write(".trackers/z-nile/issues/active/c0100/approval.md", "# ok\n")
	gittest.Run(t, root, env, "add", "-A")
	gittest.Run(t, root, env, "commit", "-qm", "seed")
	gittest.Run(t, root, env, "push", "-qu", "origin", "main")

	gittest.Run(t, root, env, "checkout", "-qb", "R0010/2/c0100")
	write("c0100.txt", "front\n")
	gittest.Run(t, root, env, "add", "c0100.txt")
	gittest.Run(t, root, env, "commit", "-qm", "c0100: Front")

	gittest.Run(t, root, env, "checkout", "-qb", "R0010/1/c0010")
	write("c0010.txt", "back\n")
	gittest.Run(t, root, env, "add", "c0010.txt")
	gittest.Run(t, root, env, "commit", "-qm", "c0010: Back")

	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
	stFront, pidFront := LayerReworkState(context.Background(), e, tr, "R0010", "c0100")
	if stFront != "finished" || pidFront == "" {
		t.Fatalf("LayerReworkState(c0100) = (%q, %q), want (finished, non-empty)", stFront, pidFront)
	}
	stBack, pidBack := LayerReworkState(context.Background(), e, tr, "R0010", "c0010")
	if stBack != "finished" || pidBack == "" {
		t.Fatalf("LayerReworkState(c0010) = (%q, %q), want (finished, non-empty)", stBack, pidBack)
	}
}
