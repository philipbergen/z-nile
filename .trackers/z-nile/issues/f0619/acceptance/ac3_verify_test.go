package f0619accept

import (
	"strings"
	"testing"
)

// gateCommit is the commit a gate run checked (the third field of its log line).
func gateCommit(line string) string {
	fs := strings.Fields(line)
	if len(fs) < 3 {
		return ""
	}
	return fs[2]
}

// AC3: slots verify in parallel: the second raft's check runs, on the tree main+first+second, while the first raft's check
// is still running; each raft's check runs on the commit that then lands, and the gate is done's own (`--affected`).
func TestAC3SlotsVerifyInParallelOnSpeculativeTrees(t *testing.T) {
	// raft 1's gate holds until raft 2's gate has started: they overlap, or raft 1 fails
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "2\n"}}, raftSpec{K: 2})
	d := f.startDaemon(f.main, nil)
	wait := f.enqueueInOrder(d, 1, 2)
	r1, r2 := wait[1](), wait[2]()
	if r1.Code != 0 || r2.Code != 0 {
		t.Fatalf("both must land:\n%+v\n%+v\ngate:\n%v", r1, r2, f.gateRuns(""))
	}
	for _, l := range f.gateRuns("end ") {
		if contains(l, "no-overlap") {
			t.Fatalf("the checks did not overlap:\n%v", f.gateRuns(""))
		}
	}
	b1, b2 := f.bindOf("R0001"), f.bindOf("R0002")
	starts1, starts2 := f.gateRuns("start 1 "), f.gateRuns("start 2 ")
	if len(starts1) != 1 || len(starts2) != 1 {
		t.Fatalf("each raft is checked once when nothing fails:\n%v", f.gateRuns(""))
	}
	if gateCommit(starts1[0]) != b1 || gateCommit(starts2[0]) != b2 {
		t.Fatalf("the checked commits are not the landed ones: checked %s and %s, landed %s and %s",
			gateCommit(starts1[0]), gateCommit(starts2[0]), b1, b2)
	}
	if f.firstParent(b2) != b1 {
		t.Fatalf("raft 2 was checked and landed on %s, not on raft 1's bind %s", f.firstParent(b2), b1)
	}
	for _, l := range append(starts1, starts2...) {
		if !contains(l, "--affected") {
			t.Fatalf("the check is not done's affected gate: %s", l)
		}
	}
}

// AC3: with nothing ahead of it a raft is checked exactly once, on the bind `zn done` built, and that bind lands.
func TestAC3AloneMeansOneCheckOnTheBindDoneBuilt(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1})
	d := f.startDaemon(f.main, nil)
	if r := f.done(1, d.env()); r.Code != 0 {
		t.Fatalf("raft 1 must land: %+v", r)
	}
	starts := f.gateRuns("start 1 ")
	if len(starts) != 1 || gateCommit(starts[0]) != f.bindOf("R0001") {
		t.Fatalf("want one check, on the landed bind %s:\n%v", f.bindOf("R0001"), f.gateRuns(""))
	}
}

// AC3: a slot whose check fails does not land and nothing of it reaches origin's main.
func TestAC3FailingCheckNeverLands(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-fails-1.txt": "x\n"}})
	d := f.startDaemon(f.main, nil)
	before := f.originMain()
	r := f.done(1, d.env())
	if r.Code == 0 || f.originMain() != before || f.onMain(f.tips[1]) {
		t.Fatalf("a raft whose check fails must not land: %+v", r)
	}
	if st := d.status().ended("R0001"); st.State != "failed" {
		t.Fatalf("its slot ended %q, want failed", st.State)
	}
	f.rolledBack(1)
}
