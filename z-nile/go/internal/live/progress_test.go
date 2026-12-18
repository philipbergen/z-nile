package live_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
)

func (r *rig) progress(session, now string) live.Reply {
	return r.c.Do(live.Request{Op: "progress", Session: session, Now: now})
}

func (r *rig) session(session string) live.Reply {
	return r.c.Do(live.Request{Op: "session", Session: session})
}

func progressOf(r live.Reply) *live.Progress {
	p, _ := r["progress"].(*live.Progress)
	return p
}

func TestProgressValidationAndEviction(t *testing.T) {
	t.Parallel()
	r := newRig(time.Hour)
	bad := []live.Request{
		{Op: "progress"},
		{Op: "session"},
		{Op: "progress", Session: "no good"},
		{Op: "progress", Session: "s", Skill: "a\nb"},
		{Op: "progress", Session: "s", Done: "a\x01b"},
		{Op: "progress", Session: "s", Now: strings.Repeat("x", 501)},
		{Op: "progress", Session: "s", Next: "\t"},
		{Op: "progress", Session: "s", Status: "bogus"},
		{Op: "progress", Session: "s", DoneCount: -1},
		{Op: "progress", Session: "s", Total: -1},
		{Op: "progress", Session: "s", DoneCount: 4, Total: 3},
	}
	for _, q := range bad {
		if rep := r.c.Do(q); rep.OK() || rep.Refused() != "usage" {
			t.Errorf("accepted %+v: %v", q, rep)
		}
	}
	for _, status := range []string{"", "working", "waiting", "blocked", "done"} {
		if rep := r.c.Do(live.Request{Op: "progress", Session: "ok", Status: status}); !rep.OK() {
			t.Errorf("status %q refused: %v", status, rep)
		}
	}
	// without a total the done count is unbounded
	if rep := r.c.Do(live.Request{Op: "progress", Session: "ok", DoneCount: 2}); !rep.OK() {
		t.Errorf("done count without total: %v", rep)
	}
	events := len(r.m.kinds())

	r = newRig(time.Hour)
	for i := 0; i < live.MaxProgress; i++ {
		r.progress(fmt.Sprintf("s%03d", i), "n")
		r.ck.Add(time.Second)
	}
	r.progress("s000", "again") // an update is no insert: nothing is evicted, and s000 is now the newest
	if n := len(r.c.Snapshot().Progress); n != live.MaxProgress {
		t.Fatalf("after update %d", n)
	}
	r.progress("new", "n")
	if progressOf(r.session("s001")) != nil || progressOf(r.session("s000")) == nil || progressOf(r.session("new")) == nil {
		t.Fatal("the oldest entry was not the one evicted")
	}
	if n := len(r.c.Snapshot().Progress); n != live.MaxProgress {
		t.Fatalf("after eviction %d", n)
	}

	// a tie on the time is broken by the smallest session
	r = newRig(time.Hour)
	for i := live.MaxProgress - 1; i >= 0; i-- {
		r.progress(fmt.Sprintf("s%03d", i), "n")
	}
	r.progress("z", "n")
	if progressOf(r.session("s000")) != nil || progressOf(r.session("s001")) == nil {
		t.Fatal("tie not broken by the smallest session")
	}
	if events != 0 || len(r.m.kinds()) != 0 {
		t.Fatalf("progress appended events: %v", r.m.kinds())
	}
}

func TestProgressSnapshotAndGonePrune(t *testing.T) {
	t.Parallel()
	r := newRig(time.Hour)
	r.reg(t, "w1", 11, "shared")
	r.reg(t, "w2", 12, "shared")
	r.reg(t, "w3", 13, "solo")
	r.progress("shared", "a")
	r.progress("solo", "b")
	r.progress("nobody", "c")

	snap := r.c.Snapshot()
	var names []string
	for _, p := range snap.Progress {
		names = append(names, p.Session)
	}
	if strings.Join(names, " ") != "nobody shared solo" {
		t.Fatalf("snapshot order %v", names)
	}
	again := newRig(time.Hour)
	again.c.Restore(&snap, nil)
	if p := progressOf(again.session("solo")); p == nil || p.Now != "b" {
		t.Fatalf("not restored: %v", p)
	}

	r.c.Do(live.Request{Op: "gone", Worker: "w1"})
	if progressOf(r.session("shared")) == nil {
		t.Fatal("pruned while another worker shares the session")
	}
	r.c.Do(live.Request{Op: "gone", Worker: "w2"})
	r.c.Do(live.Request{Op: "gone", Worker: "w3"})
	if progressOf(r.session("shared")) != nil || progressOf(r.session("solo")) != nil {
		t.Fatal("not pruned when the worker exited")
	}
	if progressOf(r.session("nobody")) == nil {
		t.Fatal("progress with no worker was pruned")
	}
}

func TestSessionJoin(t *testing.T) {
	t.Parallel()
	r := newRig(time.Hour)
	rep := r.session("s")
	if !rep.OK() || rep["worker"] != nil || rep["claim"] != nil || rep["progress"] != nil {
		t.Fatalf("empty: %v", rep)
	}
	r.reg(t, "w1", 11, "s")
	r.reg(t, "w2", 12, "other")
	r.claim("w1", "R0243", "implement")
	r.progress("s", "a")
	rep = r.session("s")
	w, _ := rep["worker"].(*live.Worker)
	cl, _ := rep["claim"].(*live.Claim)
	if w == nil || w.ID != "w1" || cl == nil || cl.Unit != "R0243" || progressOf(rep).Now != "a" {
		t.Fatalf("joined: %v", rep)
	}
	rep = r.session("other")
	w, _ = rep["worker"].(*live.Worker)
	if w == nil || w.ID != "w2" || rep["claim"] != nil || rep["progress"] != nil {
		t.Fatalf("other: %v", rep)
	}
	// two workers of one session: the one holding a claim is reported, though the other comes first by id
	r.reg(t, "a1", 13, "shared")
	r.reg(t, "b1", 14, "shared")
	r.claim("b1", "R0244", "implement")
	rep = r.session("shared")
	w, _ = rep["worker"].(*live.Worker)
	cl, _ = rep["claim"].(*live.Claim)
	if w == nil || w.ID != "b1" || cl == nil || cl.Unit != "R0244" {
		t.Fatalf("claim holder: %v", rep)
	}
}
