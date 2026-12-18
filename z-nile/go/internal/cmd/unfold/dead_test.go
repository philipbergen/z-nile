package unfold

import (
	"strings"
	"testing"
)

// TestClearsRaftOnlyTheRaftLine: an unfold from a dead raft publishes a member's document with its raft: line cleared
// and nothing else changed (R0340 final-review-001 F2).
func TestClearsRaftOnlyTheRaftLine(t *testing.T) {
	t.Parallel()
	doc := "---\nid: c0016\nraft: R0090\nstatus: prepared-a-b-c\n---\n# c0016\n"
	cleared := strings.Replace(doc, "raft: R0090", "raft: ", 1) // the worktree form's tracker.SetFront writes "raft: "
	if err := ClearsRaft("R0090", doc, cleared); err != nil {
		t.Fatalf("a cleared raft: line was refused: %v", err)
	}
	for what, content := range map[string]string{
		"another line changed": strings.Replace(cleared, "status: prepared-a-b-c", "status: closed-a-b-c", 1),
		"another raft named":   strings.Replace(doc, "raft: R0090", "raft: R0091", 1),
		"the body changed":     cleared + "more\n",
	} {
		if err := ClearsRaft("R0090", doc, content); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
	if err := ClearsRaft("R0091", doc, cleared); err == nil {
		t.Error("an unfold from another raft cleared R0090's member")
	}
}
