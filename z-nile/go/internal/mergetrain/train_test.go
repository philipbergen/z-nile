package mergetrain

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// id is a fake commit id for name.
func id(name string) string {
	h := sha1.Sum([]byte(name))
	return hex.EncodeToString(h[:])
}

// fakeOps is a recording Ops over a graph of fake commits, with a fake clock.
type fakeOps struct {
	mu        sync.Mutex
	parents   map[string][]string
	held      map[string]bool
	remote    string
	remoteErr error
	conflicts map[string][]string // bind -> paths in conflict on any base but its own
	rebuild   map[string]string   // bind -> why, on any base but its own
	now       time.Time
	calls     []string
}

func newFake() *fakeOps {
	main := id("main0")
	return &fakeOps{parents: map[string][]string{main: nil}, held: map[string]bool{main: true}, remote: main,
		conflicts: map[string][]string{}, rebuild: map[string]string{}, now: time.Unix(1_700_000_000, 0)}
}

func (f *fakeOps) record(c string) { f.calls = append(f.calls, c) }

// bind makes a binding commit of raft on base: its tip and its bind.
func (f *fakeOps) bind(raft, base string) (tip, bind string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tip, bind = id("tip:"+raft), id("bind:"+raft+":"+base)
	f.parents[tip] = []string{base}
	f.parents[bind] = []string{base, tip}
	f.held[tip], f.held[bind] = true, true
	return tip, bind
}

func (f *fakeOps) Replay(_ context.Context, bind, base string) (ReplayResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("replay " + bind[:6] + " " + base[:6])
	ps := f.parents[bind]
	if len(ps) != 2 {
		return ReplayResult{}, ErrUsage
	}
	if ps[0] == base {
		return ReplayResult{Spec: bind}, nil
	}
	if c := f.conflicts[bind]; len(c) > 0 {
		return ReplayResult{Conflicts: c}, nil
	}
	if why := f.rebuild[bind]; why != "" {
		return ReplayResult{Rebuild: why}, nil
	}
	spec := id("spec:" + bind + ":" + base)
	f.parents[spec] = []string{base, ps[1]}
	f.held[spec] = true
	return ReplayResult{Spec: spec}, nil
}

func (f *fakeOps) RemoteMain(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("ls-remote")
	if f.remoteErr != nil {
		return "", f.remoteErr
	}
	return f.remote, nil
}

func (f *fakeOps) HasCommit(_ context.Context, sha string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.held[sha]
}

func (f *fakeOps) Contains(_ context.Context, a, d string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[string]bool{}
	var walk func(c string) bool
	walk = func(c string) bool {
		if c == a {
			return true
		}
		if seen[c] {
			return false
		}
		seen[c] = true
		for _, p := range f.parents[c] {
			if walk(p) {
				return true
			}
		}
		return false
	}
	return walk(d)
}

func (f *fakeOps) Parents(_ context.Context, sha string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ps, ok := f.parents[sha]
	if !ok {
		return nil, errors.New("no such commit")
	}
	return ps, nil
}

func (f *fakeOps) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeOps) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

// push moves the fake origin's main to sha (a successful push).
func (f *fakeOps) push(sha string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remote = sha
}

func (f *fakeOps) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeOps) main0() string { return id("main0") }

type rig struct {
	t    *testing.T
	ops  *fakeOps
	tr   *Train
	root string
}

func newRig(t *testing.T, cfg Config) *rig {
	t.Helper()
	root := t.TempDir()
	ops := newFake()
	cfg.Root, cfg.Ops = root, ops
	if cfg.TickEvery == 0 {
		cfg.TickEvery = 5 * time.Millisecond
	}
	tr, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return &rig{t: t, ops: ops, tr: tr, root: root}
}

// owner is one slot's owner: its lines.
type owner struct {
	raft, tip, bind string
	lines           <-chan Line
	cancel          context.CancelFunc
}

func (r *rig) enqueue(raft, base string) *owner {
	r.t.Helper()
	tip, bind := r.ops.bind(raft, base)
	ctx, cancel := context.WithCancel(context.Background())
	r.t.Cleanup(cancel)
	ch, err := r.tr.Enqueue(ctx, EnqueueRequest{Root: r.root, Raft: raft, Bind: bind, Tip: tip, ForkBase: base})
	if err != nil {
		r.t.Fatalf("enqueue %s: %v", raft, err)
	}
	o := &owner{raft: raft, tip: tip, bind: bind, lines: ch, cancel: cancel}
	if l := o.next(r.t); l.Action != ActionQueued {
		r.t.Fatalf("%s's first line is %+v, want queued", raft, l)
	}
	return o
}

// next is the owner's next line (bounded).
func (o *owner) next(t *testing.T) Line {
	t.Helper()
	select {
	case l, ok := <-o.lines:
		if !ok {
			t.Fatalf("%s's stream closed", o.raft)
		}
		return l
	case <-time.After(5 * time.Second):
		t.Fatalf("%s got no line within 5 s", o.raft)
	}
	return Line{}
}

// quiet fails the test if the owner gets a line within d.
func (o *owner) quiet(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case l, ok := <-o.lines:
		if ok {
			t.Fatalf("%s got %+v, want nothing", o.raft, l)
		}
	case <-time.After(d):
	}
}

func (r *rig) report(rep Report) error { return r.tr.Report(rep) }

func (r *rig) must(rep Report) {
	r.t.Helper()
	if err := r.tr.Report(rep); err != nil {
		r.t.Fatalf("report %+v: %v", rep, err)
	}
}

func TestTrainChains(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{MaxVerifying: 4})
	main := r.ops.main0()
	a, b, c := r.enqueue("R0001", main), r.enqueue("R0002", main), r.enqueue("R0003", main)
	va, vb, vc := a.next(t), b.next(t), c.next(t)
	if va.Action != ActionVerify || va.Spec != a.bind || va.Base != main {
		t.Fatalf("slot 0 on its own base verifies its bind as it is: %+v", va)
	}
	if vb.Action != ActionVerify || vb.Base != va.Spec || vc.Base != vb.Spec || vb.Spec == b.bind {
		t.Fatalf("slots behind are built on the spec ahead, at once: %+v %+v", vb, vc)
	}
	// green behind slot 0 waits; slot 0 green pushes
	r.must(Report{Slot: vc.Slot, Gen: vc.Gen, Result: ResultVerifiedOK})
	r.must(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultVerifiedOK})
	b.quiet(t, 50*time.Millisecond)
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedOK})
	if p := a.next(t); p.Action != ActionPush || p.Spec != va.Spec {
		t.Fatalf("slot 0 green: want push, got %+v", p)
	}
	for _, step := range []struct {
		o    *owner
		v    Line
		next *owner
	}{{a, va, b}, {b, vb, c}, {c, vc, nil}} {
		r.ops.push(step.v.Spec)
		r.ops.advance(1500 * time.Millisecond)
		r.must(Report{Slot: step.v.Slot, Gen: step.v.Gen, Result: ResultLanded, SHA: step.v.Spec})
		if e := step.o.next(t); e.End != "landed" || e.Landed != step.v.Spec {
			t.Fatalf("%s: want landed, got %+v", step.o.raft, e)
		}
		if step.next != nil {
			if p := step.next.next(t); p.Action != ActionPush {
				t.Fatalf("%s lands next with no rebuild or second verification: %+v", step.next.raft, p)
			}
		}
	}
	st := r.tr.Status("")
	if len(st.Queue) != 0 || len(st.History) != 3 || st.OriginMain != vc.Spec {
		t.Fatalf("status: %+v", st)
	}
	for _, s := range st.History {
		if s.State != StateLanded || s.LandMs == nil || *s.LandMs != 1500 {
			t.Fatalf("landed slot %+v: want land_ms 1500 by the fake clock", s)
		}
	}
	// one slot per raft and a bound on the queue
	r2 := newRig(t, Config{MaxQueue: 1})
	r2.enqueue("R0001", r2.ops.main0())
	tip, bind := r2.ops.bind("R0001", r2.ops.main0())
	if _, err := r2.tr.Enqueue(context.Background(), EnqueueRequest{Root: r2.root, Raft: "R0001", Bind: bind, Tip: tip, ForkBase: r2.ops.main0()}); !errors.Is(err, ErrQueued) || !strings.Contains(err.Error(), "already queued") {
		t.Fatalf("a raft holds one slot: %v", err)
	}
	tip, bind = r2.ops.bind("R0002", r2.ops.main0())
	if _, err := r2.tr.Enqueue(context.Background(), EnqueueRequest{Root: r2.root, Raft: "R0002", Bind: bind, Tip: tip, ForkBase: r2.ops.main0()}); !errors.Is(err, ErrFull) {
		t.Fatalf("a full queue refuses: %v", err)
	}
	if _, err := r2.tr.Enqueue(context.Background(), EnqueueRequest{Root: t.TempDir(), Raft: "R0002", Bind: bind, Tip: tip, ForkBase: r2.ops.main0()}); !errors.Is(err, ErrRoot) {
		t.Fatalf("another repository's request: %v", err)
	}
	// the same folder spelled through a symlink is the train's own
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(r2.root, link); err != nil {
		t.Fatal(err)
	}
	if _, err := r2.tr.Enqueue(context.Background(), EnqueueRequest{Root: link, Raft: "R0002", Bind: bind, Tip: tip, ForkBase: r2.ops.main0()}); !errors.Is(err, ErrFull) {
		t.Fatalf("the root through a symlink is the train's (full, not another repository): %v", err)
	}
}

func TestTrainRequeues(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{MaxVerifying: 4})
	main := r.ops.main0()
	a, b, c := r.enqueue("R0001", main), r.enqueue("R0002", main), r.enqueue("R0003", main)
	va, vb, vc := a.next(t), b.next(t), c.next(t)
	// slot 1 fails its gate: it ends, slot 0 is not touched, slot 2 is rebuilt on slot 0's spec with a new generation
	r.must(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultVerifiedFail, Why: "gate red"})
	if e := b.next(t); e.End != "failed" || !strings.Contains(e.Why, "affected gate fails") {
		t.Fatalf("slot 1: %+v", e)
	}
	v2 := c.next(t)
	if v2.Action != ActionVerify || v2.Gen != vc.Gen+1 || v2.Base != va.Spec {
		t.Fatalf("slot 2 must be rebuilt on slot 0's spec: %+v (slot 0 %s)", v2, va.Spec)
	}
	a.quiet(t, 30*time.Millisecond)
	// a conflict behind a slot fails that slot alone, naming the raft ahead and the paths
	d := r.enqueue("R0004", main)
	r.ops.mu.Lock()
	r.ops.conflicts[d.bind] = []string{"shared.txt"}
	r.ops.mu.Unlock()
	// R0004 was enqueued before the conflict was set up; cancel R0003 to rebuild it on R0001's spec
	if _, err := r.tr.Cancel("R0003"); err != nil {
		t.Fatal(err)
	}
	if e := c.next(t); e.End != "canceled" {
		t.Fatalf("canceled slot: %+v", e)
	}
	for {
		l := d.next(t)
		if l.End != "" {
			if l.End != "failed" || !strings.Contains(l.Why, "conflicts with R0001") || !strings.Contains(l.Why, "shared.txt") {
				t.Fatalf("conflict: %+v", l)
			}
			break
		}
	}
	// moved main (another worker), seen at an enqueue: every slot is rebuilt on it
	other := id("other")
	r.ops.mu.Lock()
	r.ops.parents[other] = []string{main}
	r.ops.held[other] = true
	r.ops.remote = other
	r.ops.mu.Unlock()
	e := r.enqueue("R0005", other)
	if l := a.next(t); l.Action != ActionVerify || l.Base != other || l.Gen != va.Gen+1 {
		t.Fatalf("slot 0 must be rebuilt on the moved main: %+v", l)
	}
	if l := e.next(t); l.Action != ActionVerify || l.Base == other {
		t.Fatalf("the new slot is built on slot 0's new spec: %+v", l)
	}
	// a main the train does not hold: slot 0's owner is told to rebuild on it, never replayed by the daemon
	far := id("far")
	r.ops.mu.Lock()
	r.ops.remote = far
	r.ops.mu.Unlock()
	r.enqueue("R0006", far)
	if l := a.next(t); l.Action != ActionRebuild || l.Base != far {
		t.Fatalf("an unheld main: want a rebuild line on it, got %+v", l)
	}
}

func TestTrainGeneration(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{MaxVerifying: 4})
	main := r.ops.main0()
	a, b := r.enqueue("R0001", main), r.enqueue("R0002", main)
	va, vb := a.next(t), b.next(t)
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedFail})
	a.next(t)
	v2 := b.next(t)
	if v2.Gen != vb.Gen+1 {
		t.Fatalf("new generation: %+v", v2)
	}
	before := r.tr.Status("")
	if err := r.report(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultVerifiedOK}); !errors.Is(err, ErrStale) {
		t.Fatalf("a report for an old generation is stale: %v", err)
	}
	if err := r.report(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedOK}); !errors.Is(err, ErrStale) {
		t.Fatalf("a report for an ended slot is stale: %v", err)
	}
	if after := r.tr.Status(""); after.Queue[0].State != before.Queue[0].State || after.Queue[0].Gen != before.Queue[0].Gen {
		t.Fatalf("a stale report changed the slot: %+v -> %+v", before.Queue[0], after.Queue[0])
	}
	r.must(Report{Slot: v2.Slot, Gen: v2.Gen, Result: ResultVerifiedOK})
	if p := b.next(t); p.Action != ActionPush || p.Spec != b.bind {
		t.Fatalf("the current generation counts: %+v", p)
	}
	// a rebuild asked by the replay: the rebuilt bind replaces the old one and is verified as it is
	_, cb := r.ops.bind("R0003", main)
	r.ops.mu.Lock()
	r.ops.rebuild[cb] = "main changed sample.watch.txt"
	r.ops.mu.Unlock()
	c := r.enqueue("R0003", main)
	tip := c.tip
	rb := c.next(t)
	if rb.Action != ActionRebuild || !strings.Contains(rb.Why, "sample.watch.txt") {
		t.Fatalf("want a rebuild line: %+v", rb)
	}
	nb := id("bind:R0003:rebuilt")
	r.ops.mu.Lock()
	r.ops.parents[nb] = []string{rb.Base, tip}
	r.ops.held[nb] = true
	r.ops.mu.Unlock()
	r.must(Report{Slot: rb.Slot, Gen: rb.Gen, Result: ResultRebuilt, SHA: nb})
	if v := c.next(t); v.Action != ActionVerify || v.Spec != nb {
		t.Fatalf("the rebuilt bind is verified as it is: %+v", v)
	}
	if st := r.tr.Status("R0003"); len(st.Queue) != 1 || st.Queue[0].Bind != nb || st.Queue[0].Spec != nb {
		t.Fatalf("status of R0003: %+v", st)
	}
}

func TestTrainLandingPath(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{MaxVerifying: 4})
	main := r.ops.main0()
	a, b := r.enqueue("R0001", main), r.enqueue("R0002", main)
	va, vb := a.next(t), b.next(t)
	r.must(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultVerifiedOK})
	calls := r.ops.callCount()
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedOK})
	if p := a.next(t); p.Action != ActionPush {
		t.Fatalf("want push: %+v", p)
	}
	if n := r.ops.callCount(); n != calls {
		t.Fatalf("between green and the push line the train asked git %d times: %v", n-calls, r.ops.calls[calls:])
	}
	r.ops.push(va.Spec)
	r.ops.advance(250 * time.Millisecond)
	calls = r.ops.callCount()
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultLanded, SHA: va.Spec})
	if p := b.next(t); p.Action != ActionPush || p.Spec != vb.Spec {
		t.Fatalf("the green slot behind pushes next: %+v", p)
	}
	if got := r.ops.calls[calls:]; len(got) != 1 || got[0] != "ls-remote" {
		t.Fatalf("a landing costs one ls-remote and nothing else: %v", got)
	}
	if st := r.tr.Status("R0001").History; len(st) != 1 || st[0].LandMs == nil || *st[0].LandMs != 250 {
		t.Fatalf("land_ms from the fake clock: %+v", st)
	}
	// a false landing report is refused and changes nothing
	if err := r.report(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultLanded, SHA: vb.Spec}); !errors.Is(err, ErrNotLanded) {
		t.Fatalf("a landing origin does not show: %v", err)
	}
	// main moved on top of a landing before the train looked: still a landing
	r.ops.mu.Lock()
	on := id("on-top")
	r.ops.parents[on] = []string{vb.Spec}
	r.ops.remote = on
	r.ops.mu.Unlock()
	if err := r.report(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultLanded, SHA: vb.Spec}); !errors.Is(err, ErrNotLanded) || !strings.Contains(err.Error(), "not held") {
		t.Fatalf("a main the store does not hold: fetch and report again: %v", err)
	}
	r.ops.mu.Lock()
	r.ops.held[on] = true
	r.ops.mu.Unlock()
	r.must(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultLanded, SHA: vb.Spec})
	if e := b.next(t); e.End != "landed" {
		t.Fatalf("%+v", e)
	}
	if st := r.tr.Status(""); st.OriginMain != on {
		t.Fatalf("origin's main is the commit on top: %+v", st)
	}
	// a rejected push with main moved is retried on the new main; past MaxRetries the slot fails
	r3 := newRig(t, Config{MaxRetries: 1})
	m := r3.ops.main0()
	c := r3.enqueue("R0003", m)
	for i := 0; i < 3; i++ {
		v := c.next(t)
		if v.End != "" {
			if i != 2 || v.End != "failed" || !strings.Contains(v.Why, "main kept moving") {
				t.Fatalf("round %d: %+v", i, v)
			}
			return
		}
		r3.must(Report{Slot: v.Slot, Gen: v.Gen, Result: ResultVerifiedOK})
		if p := c.next(t); p.Action != ActionPush {
			t.Fatalf("%+v", p)
		}
		moved := id("moved" + string(rune('a'+i)))
		r3.ops.mu.Lock()
		r3.ops.parents[moved] = []string{v.Base}
		r3.ops.held[moved] = true
		r3.ops.remote = moved
		r3.ops.mu.Unlock()
		r3.must(Report{Slot: v.Slot, Gen: v.Gen, Result: ResultPushRejected, SHA: moved})
	}
	t.Fatal("the slot never failed")
}

func TestTrainSlowPush(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{LandTimeout: 40 * time.Millisecond})
	a := r.enqueue("R0001", r.ops.main0())
	va := a.next(t)
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedOK})
	a.next(t) // push
	r.ops.push(va.Spec)
	r.ops.advance(time.Second)
	if e := a.next(t); e.End != "landed" {
		t.Fatalf("a push that landed is a landing at the timeout: %+v", e)
	}
	if err := r.report(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultLanded, SHA: va.Spec}); err != nil {
		t.Fatalf("the slow owner's landing report is accepted, never stale: %v", err)
	}
	// a push nobody saw before the timeout, onto a main the train does not hold: timeout; the report after it is tested
	r2 := newRig(t, Config{LandTimeout: 40 * time.Millisecond})
	b := r2.enqueue("R0002", r2.ops.main0())
	vb := b.next(t)
	r2.must(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultVerifiedOK})
	b.next(t)
	far := id("far")
	r2.ops.mu.Lock()
	r2.ops.remote = far
	r2.ops.parents[far] = []string{vb.Spec}
	r2.ops.mu.Unlock()
	r2.ops.advance(time.Second)
	if e := b.next(t); e.End != "timeout" || !strings.Contains(e.Why, "zn done R0002") {
		t.Fatalf("an unheld main at the timeout: %+v", e)
	}
	r2.ops.mu.Lock()
	r2.ops.held[far] = true
	r2.ops.mu.Unlock()
	if err := r2.report(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultLanded, SHA: vb.Spec}); err != nil {
		t.Fatalf("a late landing that origin shows is accepted: %v", err)
	}
	if st := r2.tr.Status("R0002").History; st[0].State != StateLanded {
		t.Fatalf("%+v", st)
	}
}

func TestTrainOwnerGone(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{LandTimeout: 40 * time.Millisecond, MaxVerifying: 4})
	main := r.ops.main0()
	a, b, c := r.enqueue("R0001", main), r.enqueue("R0002", main), r.enqueue("R0003", main)
	va, vb, vc := a.next(t), b.next(t), c.next(t)
	_ = vb
	b.cancel() // R0002's owner goes away before its push line
	if e := b.next(t); e.End != "canceled" || !strings.Contains(e.Why, "owner went away") {
		t.Fatalf("%+v", e)
	}
	if v := c.next(t); v.Action != ActionVerify || v.Gen != vc.Gen+1 || v.Base != va.Spec {
		t.Fatalf("the slot behind is rebuilt on the slot ahead: %+v", v)
	}
	// after its push line the owner goes away and never pushes: the slot fails at the timeout
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedOK})
	a.next(t)
	a.cancel()
	r.ops.advance(time.Second)
	if e := a.next(t); e.End != "failed" || !strings.Contains(e.Why, "never pushed") {
		t.Fatalf("%+v", e)
	}
	if v := c.next(t); v.Action != ActionVerify || v.Base != main {
		t.Fatalf("R0003 is rebuilt on main: %+v", v)
	}
}

func TestTrainClose(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{MaxVerifying: 4})
	main := r.ops.main0()
	a, b := r.enqueue("R0001", main), r.enqueue("R0002", main)
	va := a.next(t)
	b.next(t)
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedOK})
	a.next(t) // push: landing
	done := make(chan struct{})
	go func() { _ = r.tr.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return")
	}
	if e := b.next(t); e.End != "canceled" || e.Why != "znlive stopped" {
		t.Fatalf("a queued slot at Close: %+v", e)
	}
	if _, ok := <-a.lines; ok {
		t.Fatal("the landing slot's stream must close with no end line (its owner pushes anyway)")
	}
	if _, err := r.tr.Enqueue(context.Background(), EnqueueRequest{Root: r.root, Raft: "R0003", Bind: va.Spec, Tip: a.tip, ForkBase: main}); !errors.Is(err, ErrClosed) {
		t.Fatalf("a closed train takes no slot: %v", err)
	}
}

func TestTrainEnqueueWithoutMainIsUnavailable(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{MaxVerifying: 4})
	main := r.ops.main0()
	r.ops.mu.Lock()
	r.ops.remoteErr = errors.New("ls-remote: network down")
	r.ops.mu.Unlock()
	tip, bind := r.ops.bind("R0001", main)
	_, err := r.tr.Enqueue(context.Background(), EnqueueRequest{Root: r.root, Raft: "R0001", Bind: bind, Tip: tip, ForkBase: main})
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "network down") {
		t.Fatalf("an enqueue before the train has ever read origin's main, with origin unreadable, is refused: %v", err)
	}
	r.ops.mu.Lock()
	r.ops.remoteErr = nil
	r.ops.mu.Unlock()
	a := r.enqueue("R0001", main) // the refused enqueue held no slot
	if v := a.next(t); v.Action != ActionVerify || v.Base != main {
		t.Fatalf("once origin reads, the same raft joins: %+v", v)
	}
	r.ops.mu.Lock()
	r.ops.remoteErr = errors.New("ls-remote: network down")
	r.ops.mu.Unlock()
	b := r.enqueue("R0002", main) // a train that holds origin's main keeps serving through a failed read
	if v := b.next(t); v.Action != ActionVerify {
		t.Fatalf("a train that has read origin's main queues through a failed read: %+v", v)
	}
}

func TestTrainSerializesVerifyByDefault(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{})
	main := r.ops.main0()
	a, b := r.enqueue("R0001", main), r.enqueue("R0002", main)
	va := a.next(t)
	if va.Action != ActionVerify {
		t.Fatalf("slot 0: want verify, got %+v", va)
	}
	wb := b.next(t)
	if wb.Action != ActionWaiting || wb.HeldBy != "R0001" {
		t.Fatalf("slot 1: want waiting held by R0001, got %+v", wb)
	}
	b.quiet(t, 40*time.Millisecond)
	if st := r.tr.Status(""); len(st.Queue) != 2 || st.Queue[0].State != StateVerifying || st.Queue[1].State != StateQueued {
		t.Fatalf("expected R0001 verifying and R0002 queued, got %+v", st.Queue)
	}
	r.must(Report{Slot: va.Slot, Gen: va.Gen, Result: ResultVerifiedOK})
	if p := a.next(t); p.Action != ActionPush {
		t.Fatalf("slot 0 push: %+v", p)
	}
	vb := b.next(t)
	if vb.Action != ActionVerify || vb.Spec != wb.Spec {
		t.Fatalf("slot 1 promoted to verify: %+v", vb)
	}
}

func TestTrainMaxVerifyingConfigurable(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{MaxVerifying: 2})
	main := r.ops.main0()
	a, b, c := r.enqueue("R0001", main), r.enqueue("R0002", main), r.enqueue("R0003", main)
	va, vb := a.next(t), b.next(t)
	if va.Action != ActionVerify || vb.Action != ActionVerify {
		t.Fatalf("with MaxVerifying=2 both R0001 and R0002 verify: %+v %+v", va, vb)
	}
	wc := c.next(t)
	if wc.Action != ActionWaiting || wc.HeldBy != "R0001, R0002" {
		t.Fatalf("slot 2: want waiting held by R0001, R0002, got %+v", wc)
	}
	r.must(Report{Slot: vb.Slot, Gen: vb.Gen, Result: ResultVerifiedOK})
	vc := c.next(t)
	if vc.Action != ActionVerify || vc.Spec != wc.Spec {
		t.Fatalf("slot 2 promoted once R0002 left verifying: %+v", vc)
	}
}

func TestTrainWaitingDoesNotExpireVerifyTimeout(t *testing.T) {
	t.Parallel()
	r := newRig(t, Config{VerifyTimeout: 100 * time.Millisecond, SlotLifetime: time.Hour})
	main := r.ops.main0()
	a, b := r.enqueue("R0001", main), r.enqueue("R0002", main)
	_ = a.next(t)
	wb := b.next(t)
	if wb.Action != ActionWaiting {
		t.Fatalf("want waiting, got %+v", wb)
	}
	// Advance past VerifyTimeout: R0001 expires, R0002 is still queued so it must NOT expire,
	// and once R0001 fails, R0002 is rebuilt on main and enters verifying fresh.
	r.ops.advance(150 * time.Millisecond)
	if ea := a.next(t); ea.End != "failed" {
		t.Fatalf("R0001 should expire VerifyTimeout: %+v", ea)
	}
	vb := b.next(t)
	if vb.Action != ActionVerify || vb.Base != main {
		t.Fatalf("R0002 should enter verify fresh, not expire: %+v", vb)
	}
}
