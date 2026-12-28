package guardutil

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/store"
)

func gitRunGU(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func writeGUFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOrderedTopLayerAndReworkState_InFrontHigherPosition(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bare := filepath.Join(tmp, "origin.git")
	work := filepath.Join(tmp, "work")
	gitRunGU(t, tmp, "init", "--bare", "-b", "main", bare)
	gitRunGU(t, tmp, "init", "-b", "main", work)
	gitRunGU(t, work, "remote", "add", "origin", bare)
	writeGUFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeGUFile(t, work, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: test-raft\nissues: [c0010, c0100]\nstatus: active-a-b-c\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: back\nraft: R0010\nstatus: active-a-b-c\n---\n")
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0100/c0100.md", "---\nid: c0100\ntype: chore\nslug: front\nraft: R0010\nwaits: approval\nbefore: c0010\nfound: rev\nstatus: active-a-b-c\n---\n")
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0100/approval.md", "# ok\n")
	gitRunGU(t, work, "add", "-A")
	gitRunGU(t, work, "commit", "-qm", "seed")
	gitRunGU(t, work, "push", "-qu", "origin", "main")

	// Stack R0010/2/c0100 BELOW R0010/1/c0010 (execution order [c0100, c0010]).
	gitRunGU(t, work, "checkout", "-qb", "R0010/2/c0100")
	writeGUFile(t, work, "c0100.txt", "c0100\n")
	gitRunGU(t, work, "add", "c0100.txt")
	gitRunGU(t, work, "commit", "-qm", "c0100: front")
	gitRunGU(t, work, "checkout", "-qb", "R0010/1/c0010")
	writeGUFile(t, work, "c0010.txt", "c0010\n")
	gitRunGU(t, work, "add", "c0010.txt")
	gitRunGU(t, work, "commit", "-qm", "c0010: back")

	tr, err := store.OpenTracker(work)
	if err != nil {
		t.Fatal(err)
	}
	layers := LayersOf(context.Background(), work, nil, "R0010")
	top, ok := OrderedTopLayer(context.Background(), work, nil, tr, "R0010", layers)
	if !ok || top.Name != "R0010/1/c0010" {
		t.Fatalf("OrderedTopLayer = (%+v, %v), want R0010/1/c0010", top, ok)
	}
	st, _, _, err := LayerReworkState(context.Background(), work, nil, "R0010", "c0100", nil)
	if err != nil || st == "backlog" {
		t.Fatalf("LayerReworkState(c0100) = (%q, %v), want finished (not backlog)", st, err)
	}
	if !strings.HasPrefix(top.Name, "R0010/1/") {
		t.Fatalf("unexpected top layer %s", top.Name)
	}
}

func TestOrderedLayers_RespectsDependsOnWithEmptyOrderSection(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bare := filepath.Join(tmp, "origin.git")
	work := filepath.Join(tmp, "work")
	gitRunGU(t, tmp, "init", "--bare", "-b", "main", bare)
	gitRunGU(t, tmp, "init", "-b", "main", work)
	gitRunGU(t, work, "remote", "add", "origin", bare)
	writeGUFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeGUFile(t, work, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: dep-raft\nissues: [c0010, c0020]\nstatus: active-a-b-c\n---\n\n# R0010\n\n## Order & dependencies\n")
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: upper\nraft: R0010\ndepends_on: [c0020]\nstatus: active-a-b-c\n---\n")
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\nslug: lower\nraft: R0010\nstatus: active-a-b-c\n---\n")
	gitRunGU(t, work, "add", "-A")
	gitRunGU(t, work, "commit", "-qm", "seed")
	gitRunGU(t, work, "push", "-qu", "origin", "main")

	// R0010/1/c0020 sits BELOW R0010/2/c0010 (c0010 depends_on c0020).
	gitRunGU(t, work, "checkout", "-qb", "R0010/1/c0020")
	writeGUFile(t, work, "c0020.txt", "c0020\n")
	gitRunGU(t, work, "add", "c0020.txt")
	gitRunGU(t, work, "commit", "-qm", "c0020: lower")
	gitRunGU(t, work, "checkout", "-qb", "R0010/2/c0010")
	writeGUFile(t, work, "c0010.txt", "c0010\n")
	gitRunGU(t, work, "add", "c0010.txt")
	gitRunGU(t, work, "commit", "-qm", "c0010: upper")

	tr, err := store.OpenTracker(work)
	if err != nil {
		t.Fatal(err)
	}
	layers := LayersOf(context.Background(), work, nil, "R0010")
	ordered := OrderedLayers(context.Background(), work, nil, tr, "R0010", layers)
	if len(ordered) != 2 || ordered[0].Name != "R0010/1/c0020" || ordered[1].Name != "R0010/2/c0010" {
		t.Fatalf("OrderedLayers = %+v, want [R0010/1/c0020 R0010/2/c0010]", ordered)
	}
	top, ok := OrderedTopLayer(context.Background(), work, nil, tr, "R0010", layers)
	if !ok || top.Name != "R0010/2/c0010" {
		t.Fatalf("OrderedTopLayer = (%+v, %v), want R0010/2/c0010", top, ok)
	}
	if st, _, _, err := LayerReworkState(context.Background(), work, nil, "R0010", "c0020", nil); err != nil || st == "backlog" {
		t.Fatalf("LayerReworkState(c0020) = (%q, %v), want non-backlog", st, err)
	}
	if st, _, _, err := LayerReworkState(context.Background(), work, nil, "R0010", "c0010", nil); err != nil || st == "backlog" {
		t.Fatalf("LayerReworkState(c0010) = (%q, %v), want non-backlog", st, err)
	}
}

func TestCompleteReason_ReadsNotWorthDoingLessonFromLayerTip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	bare := filepath.Join(tmp, "origin.git")
	work := filepath.Join(tmp, "work")
	gitRunGU(t, tmp, "init", "--bare", "-b", "main", bare)
	gitRunGU(t, tmp, "init", "-b", "main", work)
	gitRunGU(t, work, "remote", "add", "origin", bare)
	writeGUFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeGUFile(t, work, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: tip-lesson\nissues: [c0010]\nlayers: reviewed\nstatus: active-a-b-c\n---\n\n# R0010\n")
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Risky\nslug: risky\nraft: R0010\nrisk: risky\nstatus: active-a-b-c\n---\n\n# c0010\n")
	gitRunGU(t, work, "add", "-A")
	gitRunGU(t, work, "commit", "-qm", "seed")
	gitRunGU(t, work, "push", "-qu", "origin", "main")
	mainSHA, _ := SHAOf(ctx, work, nil, "main")

	gitRunGU(t, work, "checkout", "-qb", "R0010/1/c0010")
	writeGUFile(t, work, "z-nile/src.txt", "change\n")
	writeGUFile(t, work, "z-nile/skills/zz-rules/lessons/skip-x.md", "---\ntags: [not-worth-doing]\nwhen: build\n---\n\n# Skip X\n")
	gitRunGU(t, work, "add", "-A")
	gitRunGU(t, work, "commit", "-qm", "c0010: Risky")
	finishSHA, _ := SHAOf(ctx, work, nil, "HEAD")
	patchID, _ := PatchID(ctx, work, nil, finishSHA)
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0010/review-001.md", "Commit: "+finishSHA+"\nPatch: "+patchID+"\n# Review 001\n\n### F1 [low] minor\n\nVerdict: approve\n")
	writeGUFile(t, work, ".trackers/z-nile/issues/active/c0010/refute-001.md", "Commit: "+finishSHA+"\nPatch: "+patchID+"\n# Refute 001\n\n- F1: dropped zz-rules/skip-x: minor\n")
	gitRunGU(t, work, "add", "-A")
	gitRunGU(t, work, "commit", "-qm", "c0010: review-001 and refute-001")
	tipSHA, _ := SHAOf(ctx, work, nil, "HEAD")

	// Return to main where z-nile/skills/zz-rules/lessons/skip-x.md does NOT exist on disk.
	gitRunGU(t, work, "checkout", "-q", "main")

	tr, err := store.OpenTracker(work)
	if err != nil {
		t.Fatal(err)
	}
	raftItem, _ := tr.Get("R0010")
	issueItem, _ := tr.Get("c0010")
	layers := LayersOf(ctx, work, nil, "R0010")
	if why := CompleteReason(ctx, work, nil, tr, *raftItem, *issueItem, layers[0], mainSHA, tipSHA); why != "" {
		t.Fatalf("expected CompleteReason to accept not-worth-doing lesson on layer tip, got: %s", why)
	}
}
