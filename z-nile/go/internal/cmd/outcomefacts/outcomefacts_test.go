package outcomefacts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/store"
)

func putFactFile(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollectChangesFallbackAndCompactExclusion(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)

	// .git-less directory returns nil, nil.
	sandbox := t.TempDir()
	putFactFile(t, sandbox, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	tr, err := store.OpenTracker(sandbox)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := CollectChanges(context.Background(), sandbox, env, tr, "")
	if err != nil || len(changes) != 0 {
		t.Fatalf("sandbox CollectChanges = (%+v, %v), want nil nil", changes, err)
	}

	// Repo without origin falls back to HEAD and excludes tracker: compact commits.
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	putFactFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "init")

	putFactFile(t, repo, "z-nile/tests/acceptance/c0001/a_test.go", "package c0001\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "tracker: compact 2026-12-01")

	putFactFile(t, repo, "z-nile/go/internal/foo/foo.go", "package foo\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "R0010: bind")
	sha := gittest.Run(t, repo, env, "rev-parse", "HEAD")

	tr2, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	changes, err = CollectChanges(context.Background(), repo, env, tr2, "")
	if err != nil {
		t.Fatalf("CollectChanges HEAD: %v", err)
	}
	if len(changes) != 1 || changes[0].SHA != sha[:len(changes[0].SHA)] {
		t.Fatalf("got changes %+v, want single commit %s", changes, sha)
	}
	if _, _, _, err := ResolveChange(context.Background(), repo, env, tr2, "deadbeef"); err == nil {
		t.Error("ResolveChange must reject unknown sha")
	}
}

func TestLoadAllMalformedReturnsFilePath(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	putFactFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	putFactFile(t, repo, ".trackers/z-nile/outcomes.md", "# Outcomes\nbad\n")
	tr, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadAll(repo, tr); err == nil {
		t.Fatal("LoadAll must fail on malformed outcomes.md")
	}
}

func TestResolveChangeRequiresFirstParentAndInvalidApproval(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	putFactFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "init")

	// Branch commit with invalid approval frontmatter, merged as second parent.
	gittest.Run(t, repo, env, "checkout", "-q", "-b", "layer")
	putFactFile(t, repo, ".trackers/z-nile/issues/done/f0201/f0201.md", "---\nid: f0201\ntype: feature\ntitle: Bad\nslug: bad\nrisk: normal\napproval: bogus\nstatus: done-a-b-c\n---\n")
	putFactFile(t, repo, "z-nile/go/internal/layer/layer.go", "package layer\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "f0201: layer commit")
	layerSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	gittest.Run(t, repo, env, "checkout", "-q", "main")
	gittest.Run(t, repo, env, "merge", "--no-ff", "-q", "-m", "R0201: bind f0201", "layer")
	mergeSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	tr, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := CollectChanges(context.Background(), repo, env, tr, "")
	if err != nil {
		t.Fatalf("CollectChanges: %v", err)
	}
	if len(changes) != 1 || changes[0].SHA != mergeSHA {
		t.Fatalf("CollectChanges = %+v, want only merge commit %s", changes, mergeSHA)
	}
	ch, _, _, err := ResolveChange(context.Background(), repo, env, tr, mergeSHA)
	if err != nil {
		t.Fatalf("ResolveChange merge commit failed: %v", err)
	}
	if ch.SHA != mergeSHA {
		t.Fatalf("ResolveChange SHA = %s, want %s", ch.SHA, mergeSHA)
	}
	if ch.Approval != "unknown:unapproved" {
		t.Fatalf("invalid approval frontmatter gave %q, want unknown:unapproved", ch.Approval)
	}
	if _, _, _, err := ResolveChange(context.Background(), repo, env, tr, layerSHA); err == nil || !strings.Contains(err.Error(), "first-parent") {
		t.Fatalf("ResolveChange second-parent commit err = %v, want first-parent refusal", err)
	}
}

func TestMetaCachePrefersDoneOverBacklog(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	putFactFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	putFactFile(t, repo, ".trackers/z-nile/issues/f0101/f0101.md", "---\nid: f0101\ntype: feature\ntitle: Backlog\nslug: b\nrisk: easy\nstatus: new-a-b-c\n---\n")
	putFactFile(t, repo, ".trackers/z-nile/issues/done/f0101/f0101.md", "---\nid: f0101\ntype: feature\ntitle: Done\nslug: d\nrisk: risky\nstatus: done-a-b-c\n---\n")
	tr, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	mc := newMetaCache(tr)
	m, ok := mc.issue("f0101")
	if !ok || m.item.State != store.StateDone || m.risk != "risky" {
		t.Fatalf("expected done risky f0101, got (%+v, %v)", m, ok)
	}
}
