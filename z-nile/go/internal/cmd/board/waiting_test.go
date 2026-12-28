package board

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAddIssues_WaitingClearedOnApprovalOrDone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	approvedDir := ".trackers/z-nile/issues/active/c0101"
	if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(approvedDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(approvedDir), "approval.md"), []byte("# ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &collector{
		reader: &reader{
			dir: dir,
			issues: []rawItem{
				{id: "c0100", state: "active", dir: ".trackers/z-nile/issues/active/c0100", front: map[string]string{"type": "chore", "waits": "approval", "found": "rev"}},
				{id: "c0101", state: "active", dir: approvedDir, front: map[string]string{"type": "chore", "waits": "approval", "found": "rev"}},
				{id: "c0102", state: "done", dir: ".trackers/z-nile/issues/done/c0102", front: map[string]string{"type": "chore", "waits": "approval", "found": "rev"}},
			},
		},
		m:      &Model{},
		raftAt: map[string]int{},
	}
	c.addIssues()
	want := map[string]bool{"c0100": true, "c0101": false, "c0102": false}
	for _, iss := range c.m.Issues {
		if iss.Waiting != want[iss.ID] {
			t.Errorf("issue %s Waiting = %v, want %v", iss.ID, iss.Waiting, want[iss.ID])
		}
	}
}
