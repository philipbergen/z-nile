package dispatch

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/modelstep"
	"znile/internal/plumbing"
)

// ledgerOf is everything refs/zn/state/spend holds for id.
func (r *rig) ledgerOf(id string) string {
	r.t.Helper()
	listed := strings.TrimSpace(r.git(r.main, "ls-tree", "-r", "--name-only", "refs/zn/state/spend", "items/"+id))
	var all strings.Builder
	for _, p := range strings.Split(listed, "\n") {
		if p != "" {
			all.WriteString(r.git(r.main, "show", "refs/zn/state/spend:"+p))
		}
	}
	return all.String()
}

// stagedRaft puts R0020 on origin/main as `zn new raft` leaves it before it lands (issues: []) and opens its stage,
// whose document lists c0010 and c0011, as a z-raft step leaves it (f0618). It returns the stage's folder.
func (r *rig) stagedRaft() string {
	r.t.Helper()
	r.push(map[string]string{rafts + "R0020/R0020.md": raftDoc("R0020", "new-brisk-otter-quiet", ""), rafts + "R0020/check.sh": raftCheckR20})
	r.git(r.main, "fetch", "-q", "origin")
	_, dir, err := plumbing.OpenStage(context.Background(), r.main, r.environ, plumbing.KindRaft, "R0020")
	if err != nil {
		r.t.Fatalf("open R0020's stage: %v", err)
	}
	r.write(filepath.Join(dir, rafts+"R0020/R0020.md"), raftDoc("R0020", "new-brisk-otter-quiet", "c0010, c0011"))
	return dir
}

// A staged raft's row takes its members from the stage, where its step left them, not from main's stub.
func TestSpendStagedRaftMembers(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	stage := r.stagedRaft()
	d := r.dispatcher()
	need[string](t, "freshMain")(d.freshMain())
	st := blank("R0020", r.home("R0020"))
	d.record(st, "R0020", "prep", []Attempt{{Step: "z-raft", Tokens: 70, Model: "m"}}, "dispatch z-raft", false, stage)
	if len(st.Pending) != 0 {
		t.Errorf("kept as pending %+v; said %q", st.Pending, d.env.Stderr.(*strings.Builder).String())
	}
	if row := r.ledgerOf("c0010"); !strings.Contains(row, "dispatch z-raft") || !strings.Contains(row, "\t70\t") {
		t.Errorf("the lowest member's ledger: %q", row)
	}
	if row := r.ledgerOf("c0011"); !strings.Contains(row, "dispatch z-raft") {
		t.Errorf("the other member's ledger: %q", row)
	}
}

// A raft's pending row that was kept with no members is written once the raft lists members on origin/main.
func TestFlushMemberlessRaftRow(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	r.push(map[string]string{rafts + "R0020/R0020.md": raftDoc("R0020", "new-brisk-otter-quiet", "c0010, c0011"), rafts + "R0020/check.sh": raftCheckR20})
	d := r.dispatcher()
	need[string](t, "freshMain")(d.freshMain())
	kept := d.flushRows([]Row{{ID: "R0020", Phase: "prep", Tokens: 40, Model: "m", Note: "dispatch z-raft"}})
	if len(kept) != 0 {
		t.Errorf("still pending: %+v; said %q", kept, d.env.Stderr.(*strings.Builder).String())
	}
	if row := r.ledgerOf("c0010"); !strings.Contains(row, "dispatch z-raft") || !strings.Contains(row, "\t40\t") {
		t.Errorf("the lowest member's ledger: %q", row)
	}
}

// z-raft dispatched on an issue spends on the raft it makes: its members share the row, the lowest holding the measure.
func TestZRaftOnIssueSpendsOnItsRaft(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	r.drive = func(modelstep.RunRequest) modelstep.RunResult {
		r.stagedRaft()
		return ended("ok", "done", 100)
	}
	r.expect(r.run("z-raft", "c0011", "--cli", "claude"), 0)
	if row := r.ledgerOf("c0010"); !strings.Contains(row, "dispatch z-raft") || !strings.Contains(row, "\t100\t") {
		t.Errorf("the raft's lowest member holds no measure: %q", row)
	}
	if row := r.ledgerOf("c0011"); strings.Contains(row, "\t100\t") {
		t.Errorf("the issue z-raft started on took the raft's measure: %q", row)
	}
}
