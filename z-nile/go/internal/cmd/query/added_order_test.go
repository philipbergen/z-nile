package query

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/store"
)

func gitRunQuery(t *testing.T, dir string, args ...string) {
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

func writeQueryFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOrderedRaftMembers_ExcludesStaleRejectedWaitingKeepsBranchEmergent(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bare := filepath.Join(tmp, "origin.git")
	work := filepath.Join(tmp, "work")
	gitRunQuery(t, tmp, "init", "--bare", "-b", "main", bare)
	gitRunQuery(t, tmp, "init", "-b", "main", work)
	gitRunQuery(t, work, "remote", "add", "origin", bare)
	writeQueryFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeQueryFile(t, work, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: test-raft\nissues: [c0010]\nstatus: active-a-b-c\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
	writeQueryFile(t, work, ".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: base\nraft: R0010\nstatus: active-a-b-c\n---\n")
	gitRunQuery(t, work, "add", "-A")
	gitRunQuery(t, work, "commit", "-qm", "origin main without rejected c0100")
	gitRunQuery(t, work, "push", "-qu", "origin", "main")

	// Stale local worktree still holds rejected waiting c0100 AND branch-only must-fix emergent d0200 (no waits:).
	writeQueryFile(t, work, ".trackers/z-nile/issues/active/c0100/c0100.md", "---\nid: c0100\ntype: chore\nslug: rejected\nraft: R0010\nwaits: approval\nfound: rev\nstatus: active-a-b-c\n---\n")
	writeQueryFile(t, work, ".trackers/z-nile/issues/active/d0200/d0200.md", "---\nid: d0200\ntype: defect\nslug: emergent\nraft: R0010\nemergent: true\nstatus: active-a-b-c\n---\n")

	tr, err := store.OpenTracker(work)
	if err != nil {
		t.Fatal(err)
	}
	raft, err := tr.Get("R0010")
	if err != nil {
		t.Fatal(err)
	}
	ordered, _, err := OrderedRaftMembers(context.Background(), work, nil, tr, *raft)
	if err != nil {
		t.Fatalf("OrderedRaftMembers failed: %v", err)
	}
	var ids []string
	for _, it := range ordered {
		ids = append(ids, it.ID)
	}
	if slices.Contains(ids, "c0100") {
		t.Fatalf("expected stale rejected waiting c0100 excluded, got %v (%s)", ids, strings.Join(ids, ","))
	}
	if !slices.Contains(ids, "c0010") || !slices.Contains(ids, "d0200") {
		t.Fatalf("expected c0010 and branch-only emergent d0200 retained, got %v", ids)
	}
}
