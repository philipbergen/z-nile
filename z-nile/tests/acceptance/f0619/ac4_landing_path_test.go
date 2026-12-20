package f0619accept

import (
	"strings"
	"testing"
)

// AC4: pull requests are reconciled after the push, off the landing path: no gh call comes before the first push, and the
// first raft's reconciliation holds until the second raft has pushed (a landing that waited for gh would never let it).
func TestAC4PullRequestsReconcileAfterThePushAndNeverHoldTheNextLanding(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "2\n"}}, raftSpec{K: 2})
	f.onGitHub()
	f.logPushes()
	d := f.startDaemon(f.main, nil)
	wait := f.enqueueWith(d, append(d.env(), "F0619_GH_HOLD=2"), 1, 2)
	r1, r2 := wait[1](), wait[2]()
	if r1.Code != 0 || r2.Code != 0 {
		t.Fatalf("both must land:\n%+v\n%+v", r1, r2)
	}
	events := lines(f.events)
	pushes, firstPush, firstGh := 0, -1, -1
	for i, e := range events {
		switch {
		case strings.HasPrefix(e, "push "):
			pushes++
			if firstPush < 0 {
				firstPush = i
			}
		case strings.HasPrefix(e, "gh "):
			if firstGh < 0 {
				firstGh = i
			}
		case e == "gh-hold-timeout":
			t.Fatalf("a landing waited for pull-request reconciliation:\n%s", strings.Join(events, "\n"))
		}
	}
	if pushes != 2 || firstGh < 0 || firstGh < firstPush {
		t.Fatalf("want two pushes and every gh call after the first push:\n%s", strings.Join(events, "\n"))
	}
}

// AC4: a gh failure while reconciling is a warning: the raft stays landed and done exits 0.
func TestAC4GhFailureWarnsAndKeepsTheLanding(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1})
	f.onGitHub()
	d := f.startDaemon(f.main, nil)
	r := f.done(1, append(d.env(), "F0619_GH_FAIL=1"))
	if r.Code != 0 || !contains(r.Stdout, "landed R0001") || f.bindOf("R0001") == "" {
		t.Fatalf("a gh failure must not undo or fail the landing: %+v", r)
	}
	if strings.TrimSpace(r.Stderr) == "" {
		t.Fatal("the gh failure was not reported")
	}
}

// AC4: every landing records how long it took from the moment its slot was cleared to push to the moment it landed.
func TestAC4LandingRecordsItsDuration(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1})
	d := f.startDaemon(f.main, nil)
	if r := f.done(1, d.env()); r.Code != 0 {
		t.Fatalf("raft 1 must land: %+v", r)
	}
	st := d.status().ended("R0001")
	if st.State != "landed" || st.LandMs == nil || *st.LandMs < 0 {
		t.Fatalf("the landed slot carries no land_ms: %+v", st)
	}
}
