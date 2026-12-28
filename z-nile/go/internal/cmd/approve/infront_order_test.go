package approve

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func setupApproveInFront(t *testing.T, withFrontWaiting, withTailWaiting bool) (root string, env []string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	root = filepath.Join(tmp, "repo")
	env = gittest.Env(t, "ZN_LIVE=off", "PICKMAN_PUBLISH=0")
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
	issues := "[c0010, c0100]"
	if withTailWaiting {
		issues = "[c0010, c0100, c0200]"
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: In-front\nslug: in-front\nissues: "+issues+"\nstatus: active-a-b-c\ndesign: ready\ncreated: 2026-12-26\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
	write(".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\n")
	write(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Back\nslug: back\nraft: R0010\nrisk: easy\ndesign: ready\nstatus: active-a-b-c\ncreated: 2026-12-26\n---\n\n# c0010\n")
	write(".trackers/z-nile/issues/active/c0100/c0100.md", "---\nid: c0100\ntype: chore\ntitle: Front\nslug: front\nraft: R0010\nwaits: approval\nbefore: c0010\nfound: rev\nrisk: easy\ndesign: ready\nstatus: active-a-b-c\ncreated: 2026-12-26\n---\n\n# c0100\n")
	if !withFrontWaiting {
		write(".trackers/z-nile/issues/active/c0100/approval.md", "# approval\n")
	}
	if withTailWaiting {
		write(".trackers/z-nile/issues/active/c0200/c0200.md", "---\nid: c0200\ntype: chore\ntitle: Tail\nslug: tail\nraft: R0010\nwaits: approval\nfound: rev\nrisk: easy\ndesign: ready\nstatus: active-a-b-c\ncreated: 2026-12-26\n---\n\n# c0200\n")
	}
	gittest.Run(t, root, env, "add", "-A")
	gittest.Run(t, root, env, "commit", "-qm", "seed")
	gittest.Run(t, root, env, "push", "-qu", "origin", "main")

	if !withFrontWaiting {
		gittest.Run(t, root, env, "checkout", "-qb", "R0010/2/c0100")
		write("c0100.txt", "front\n")
		gittest.Run(t, root, env, "add", "c0100.txt")
		gittest.Run(t, root, env, "commit", "-qm", "c0100: Front")
		gittest.Run(t, root, env, "push", "-qu", "origin", "R0010/2/c0100")
	}
	gittest.Run(t, root, env, "checkout", "-qb", "R0010/1/c0010")
	write("c0010.txt", "back\n")
	gittest.Run(t, root, env, "add", "c0010.txt")
	gittest.Run(t, root, env, "commit", "-qm", "c0010: Back")
	gittest.Run(t, root, env, "push", "-qu", "origin", "R0010/1/c0010")
	return root, env
}

func TestInFrontOrder_CollectLandFactOriginTopAndLayerOf(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("approved in-front higher position", func(t *testing.T) {
		t.Parallel()
		root, env := setupApproveInFront(t, false, false)
		e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
		f := CollectLandFact(ctx, e, root, "R0010", false)
		if !f.LayersFinished || !f.OnTopLayer {
			t.Fatalf("CollectLandFact = %+v, want LayersFinished=true OnTopLayer=true", f)
		}
		r, err := newReader(ctx, e)
		if err != nil {
			t.Fatal(err)
		}
		name, _ := r.originTopLayer("R0010")
		if name != "R0010/1/c0010" {
			t.Fatalf("originTopLayer = %q, want R0010/1/c0010", name)
		}
		g, err := newGatherer(ctx, e, nil)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := store.OpenTracker(root)
		if err != nil {
			t.Fatal(err)
		}
		c0010, _ := tr.Find("c0010")
		if err := g.loadUnit(ticket{unit: "R0010", item: *c0010}); err != nil {
			t.Fatal(err)
		}
		u := g.units["R0010"]
		if got := u.layerOf("c0100"); got != "R0010/2/c0100" {
			t.Fatalf("layerOf(c0100) = %q, want R0010/2/c0100", got)
		}
		if got := u.layerOf("c0010"); got != "R0010/1/c0010" {
			t.Fatalf("layerOf(c0010) = %q, want R0010/1/c0010", got)
		}
	})

	t.Run("tail waiting member keeps prefix landable", func(t *testing.T) {
		t.Parallel()
		root, env := setupApproveInFront(t, false, true)
		e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
		f := CollectLandFact(ctx, e, root, "R0010", false)
		if !f.LayersFinished || !f.OnTopLayer {
			t.Fatalf("CollectLandFact with tail waiter = %+v, want LayersFinished=true OnTopLayer=true", f)
		}
	})

	t.Run("front waiting member blocks and layerOf returns empty", func(t *testing.T) {
		t.Parallel()
		root, env := setupApproveInFront(t, true, false)
		e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
		f := CollectLandFact(ctx, e, root, "R0010", false)
		if f.LayersFinished {
			t.Fatalf("CollectLandFact with front waiter = %+v, want LayersFinished=false", f)
		}
		g, err := newGatherer(ctx, e, nil)
		if err != nil {
			t.Fatal(err)
		}
		tr, _ := store.OpenTracker(root)
		c0010, _ := tr.Find("c0010")
		if err := g.loadUnit(ticket{unit: "R0010", item: *c0010}); err != nil {
			t.Fatal(err)
		}
		if got := g.units["R0010"].layerOf("c0100"); got != "" {
			t.Fatalf("layerOf(waiting c0100) = %q, want empty", got)
		}
		if got := strings.TrimSpace(g.units["R0010"].layerOf("c0010")); got != "R0010/1/c0010" {
			t.Fatalf("layerOf(c0010) = %q, want R0010/1/c0010", got)
		}
	})
}
