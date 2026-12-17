package f0619accept

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// enqueueInOrder starts `zn done` for each raft in ks through d, one after another, each only once the one before holds a
// slot in the train (so the queue's order is ks), and returns the waits for their results.
func (f *fixture) enqueueInOrder(d *daemon, ks ...int) map[int]func() result {
	f.t.Helper()
	return f.enqueueWith(d, d.env(), ks...)
}

// enqueueWith is enqueueInOrder with env (over the fixture's) for every `zn done`.
func (f *fixture) enqueueWith(d *daemon, env []string, ks ...int) map[int]func() result {
	f.t.Helper()
	out := map[int]func() result{}
	for _, k := range ks {
		raft := f.rafts[k].raft()
		out[k] = f.async(k, env)
		if !waitFor(60*time.Second, func() bool {
			st := d.status()
			return st.queued(raft) || st.ended(raft).State != ""
		}) {
			f.t.Fatalf("%s never reached the train:\n%+v", raft, d.status())
		}
	}
	return out
}

// rolledBack fails the test unless raft k's worktree is back on its layer with nothing changed.
func (f *fixture) rolledBack(k int) {
	f.t.Helper()
	wt := f.wt[k]
	if b := f.git(wt, "branch", "--show-current"); b != f.rafts[k].topLayer() {
		f.t.Fatalf("raft %d's worktree is on %q, not back on %s", k, b, f.rafts[k].topLayer())
	}
	if s := f.git(wt, "status", "--porcelain"); s != "" {
		f.t.Fatalf("raft %d's worktree is not clean after the refusal:\n%s", k, s)
	}
	if h := f.git(wt, "rev-parse", "HEAD"); h != f.tips[k] {
		f.t.Fatalf("raft %d's worktree is at %s, not its tip %s", k, h, f.tips[k])
	}
}

// AC2: a raft whose bind conflicts with a raft queued ahead of it fails alone, naming the path and that raft; the raft
// ahead lands, and the raft behind lands on it.
func TestAC2ConflictWithASlotAheadFailsOnlyThatSlot(t *testing.T) {
	f := newFixture(t,
		raftSpec{K: 1, Files: map[string]string{"shared.txt": "one by 1\ntwo\nthree\n", "gate-waits-1.txt": "hold\n"}},
		raftSpec{K: 2, Files: map[string]string{"shared.txt": "one by 2\ntwo\nthree\n"}},
		raftSpec{K: 3})
	d := f.startDaemon(f.main, nil)
	wait := f.enqueueInOrder(d, 1, 2, 3)
	r2 := wait[2]()
	f.release("hold")
	r1, r3 := wait[1](), wait[3]()
	if r1.Code != 0 || r3.Code != 0 {
		t.Fatalf("rafts 1 and 3 must land:\n%+v\n%+v", r1, r3)
	}
	said := r2.Stdout + r2.Stderr
	if r2.Code == 0 || !contains(said, "shared.txt") || !contains(said, "R0001") {
		t.Fatalf("raft 2 must fail naming shared.txt and R0001: %+v", r2)
	}
	if f.bindOf("R0002") != "" || f.onMain(f.tips[2]) {
		t.Fatal("raft 2 reached origin's main")
	}
	if p := f.firstParent(f.bindOf("R0003")); p != f.bindOf("R0001") {
		t.Fatalf("raft 3 landed on %s, not on raft 1's bind %s", p, f.bindOf("R0001"))
	}
	f.rolledBack(2)
}

// AC2: a raft whose check fails on its speculative tree does not land; the raft behind it, which was built on it, is
// re-queued onto the slot ahead and lands; the raft ahead is never disturbed.
func TestAC2FailedSlotRequeuesTheSlotsBehindIt(t *testing.T) {
	f := newFixture(t,
		raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "3\n"}},
		// raft 2 fails its gate, but only once raft 3 is verifying on main+1+2
		raftSpec{K: 2, Files: map[string]string{"gate-fails-2.txt": "x\n", "gate-waits-2.txt": "3\n"}},
		raftSpec{K: 3})
	d := f.startDaemon(f.main, nil)
	wait := f.enqueueInOrder(d, 1, 2, 3)
	r1, r2, r3 := wait[1](), wait[2](), wait[3]()
	if r1.Code != 0 || r3.Code != 0 {
		t.Fatalf("rafts 1 and 3 must land:\n%+v\n%+v", r1, r3)
	}
	if r2.Code == 0 || f.bindOf("R0002") != "" || f.onMain(f.tips[2]) {
		t.Fatalf("raft 2 must not land: %+v", r2)
	}
	b1, b3 := f.bindOf("R0001"), f.bindOf("R0003")
	if f.firstParent(b3) != b1 {
		t.Fatalf("raft 3 landed on %s, not on raft 1's bind %s", f.firstParent(b3), b1)
	}
	// raft 3 was first verified on a tree holding raft 2's work: it was built on raft 2 before raft 2 failed
	first := ""
	for _, l := range f.gateRuns("start 3 ") {
		first = strings.Fields(l)[2]
		break
	}
	if first == "" {
		t.Fatal("raft 3's gate never ran")
	}
	if _, err := f.tryGit(f.main, "cat-file", "-e", first+":work-2.txt"); err != nil {
		t.Fatalf("raft 3's first verification (%s) was not on a tree holding raft 2", first)
	}
	if _, err := f.tryGit(f.origin, "cat-file", "-e", b3+":work-2.txt"); err == nil {
		t.Fatal("raft 3's landed bind holds raft 2's work")
	}
	f.rolledBack(2)
}

// AC2: when origin's main moves under the train, the head slot is rebuilt on the new main and lands on it, and the
// commit that moved main stays.
func TestAC2ExternalAdvanceRebuildsOnTheNewMain(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "hold\n"}}, raftSpec{K: 2})
	d := f.startDaemon(f.main, nil)
	wait := f.enqueueInOrder(d, 1, 2)
	other := f.elsewhere(map[string]string{"elsewhere.txt": "another worker\n"}, "another worker lands")
	f.release("hold")
	r1, r2 := wait[1](), wait[2]()
	if r1.Code != 0 || r2.Code != 0 {
		t.Fatalf("both must land:\n%+v\n%+v", r1, r2)
	}
	b1, b2 := f.bindOf("R0001"), f.bindOf("R0002")
	if !f.onMain(other) {
		t.Fatal("the other worker's commit is gone from main: main was rewound")
	}
	if f.firstParent(b1) != other {
		t.Fatalf("raft 1 landed on %s, not on the moved main %s", f.firstParent(b1), other)
	}
	if f.firstParent(b2) != b1 {
		t.Fatalf("raft 2 landed on %s, not on raft 1's bind %s", f.firstParent(b2), b1)
	}
}

// AC2: canceling a queued raft ends its `zn done` with nothing landed and its worktree rolled back; the raft ahead is not
// disturbed and the raft behind it lands on the raft ahead.
func TestAC2CancelRequeuesTheSlotsBehindIt(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "hold\n"}}, raftSpec{K: 2}, raftSpec{K: 3})
	d := f.startDaemon(f.main, nil)
	wait := f.enqueueInOrder(d, 1, 2, 3)
	if out, err := d.live("train-cancel", "--raft", "R0002"); err != nil {
		t.Fatalf("train-cancel: %v %s", err, out)
	}
	r2 := wait[2]()
	f.release("hold")
	r1, r3 := wait[1](), wait[3]()
	if r1.Code != 0 || r3.Code != 0 {
		t.Fatalf("rafts 1 and 3 must land:\n%+v\n%+v", r1, r3)
	}
	if r2.Code == 0 || !contains(r2.Stdout+r2.Stderr, "cancel") || f.bindOf("R0002") != "" {
		t.Fatalf("raft 2 must end canceled with nothing landed: %+v", r2)
	}
	if f.firstParent(f.bindOf("R0003")) != f.bindOf("R0001") {
		t.Fatal("raft 3 did not land on raft 1's bind")
	}
	if st := d.status().ended("R0002"); st.State != "canceled" {
		t.Fatalf("R0002's slot ended %q, want canceled", st.State)
	}
	f.rolledBack(2)
}

// AC2: a raft already in the train cannot be queued again, and a full queue refuses a newcomer; neither refusal lands
// anything by another path.
func TestAC2QueueBoundsAndOneSlotPerRaft(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "hold\n"}}, raftSpec{K: 2})
	d := f.startDaemon(f.main, nil, "--train-max-queue", "1")
	wait := f.enqueueInOrder(d, 1)
	before := f.originMain()
	held := d.status()
	if len(held.Queue) != 1 {
		t.Fatalf("one slot expected: %+v", held)
	}
	q := held.Queue[0]
	out, code, _ := d.liveCode("train-enqueue", "--repo-root", f.main, "--raft", "R0001", "--bind", q.Bind, "--tip", f.tips[1], "--fork-base", before)
	if code == 0 || code == 3 || !contains(out, "already") {
		t.Fatalf("a second enqueue of R0001 must be refused (not unavailable): code=%d %s", code, out)
	}
	r2 := f.done(2, d.env())
	if r2.Code == 0 || !contains(r2.Stdout+r2.Stderr, "full") {
		t.Fatalf("raft 2 must be refused by the full queue: %+v", r2)
	}
	if f.originMain() != before || f.bindOf("R0002") != "" {
		t.Fatal("a refused raft changed origin's main")
	}
	f.rolledBack(2)
	f.release("hold")
	if r1 := wait[1](); r1.Code != 0 {
		t.Fatalf("raft 1 must land: %+v", r1)
	}
}

// holdingRaftSh is a raft check.sh that marks its start (raftcheck-<k>) and holds until the test writes go-<k> (a bounded
// poll on a marker): it runs after done's fetch, so the test can move origin's main while it holds.
func holdingRaftSh(k string) string {
	return "#!/usr/bin/env bash\n: > \"$F0619_GATE_DIR/raftcheck-" + k + "\"\n" +
		"for _ in $(seq 1 400); do [[ -f \"$F0619_GATE_DIR/go-" + k + "\" ]] && exit 0; sleep 0.05; done\nexit 1\n"
}

func (f *fixture) marked(name string) bool {
	_, err := os.Stat(filepath.Join(f.gateDir, name))
	return err == nil
}

// AC2: origin's main moved by someone else after a raft's fetch (while its own check.sh ran), so its bind is built on a
// main that is no longer origin's and the train does not hold the new main: the raft still lands through the train, on
// the new main, and nothing is rewound.
func TestAC2MainMovedDuringTheRaftCheckLandsOnIt(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, RaftSh: holdingRaftSh("1")})
	d := f.startDaemon(f.main, nil)
	wait := f.async(1, d.env())
	if !waitFor(60*time.Second, func() bool { return f.marked("raftcheck-1") }) {
		t.Fatalf("raft 1's check.sh never started: %+v", wait())
	}
	other := f.elsewhere(map[string]string{"other.txt": "elsewhere\n"}, "another worker's landing")
	writeFile(t, filepath.Join(f.gateDir, "go-1"), "", 0o644)
	r := wait()
	if r.Code != 0 || !contains(r.Stdout, "landed R0001") {
		t.Fatalf("raft 1 must land on the newer main: %+v", r)
	}
	b := f.bindOf("R0001")
	if f.originMain() != b || f.firstParent(b) != other {
		t.Fatalf("raft 1's bind %s must sit on the other landing %s:\n%v", b, other, f.mainLog())
	}
	if s := d.status().ended("R0001"); s.State != "landed" {
		t.Fatalf("raft 1 landed outside the train: %+v", s)
	}
}

// AC2: origin's main moved by someone else while a slot waits in its check, and a raft that fetched the new main joins
// behind it: both land, chained on the new main, and neither ends failed.
func TestAC2MainMovedWhileASlotWaitsRequeuesOntoIt(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "hold\n"}}, raftSpec{K: 2})
	d := f.startDaemon(f.main, nil)
	w1 := f.async(1, d.env())
	if !waitFor(60*time.Second, func() bool { return len(f.gateRuns("start 1 ")) > 0 }) {
		t.Fatalf("raft 1's gate never started: %+v", w1())
	}
	other := f.elsewhere(map[string]string{"other.txt": "elsewhere\n"}, "another worker's landing")
	w2 := f.enqueueInOrder(d, 2)[2]
	f.release("hold")
	r1, r2 := w1(), w2()
	if r1.Code != 0 || r2.Code != 0 {
		t.Fatalf("both rafts must land:\n%+v\n%+v\n%+v", r1, r2, d.status())
	}
	b1, b2 := f.bindOf("R0001"), f.bindOf("R0002")
	if f.originMain() != b2 || f.firstParent(b2) != b1 || f.firstParent(b1) != other {
		t.Fatalf("want other %s <- R0001 %s <- R0002 %s on main's first parents:\n%v", other, b1, b2, f.mainLog())
	}
	for _, raft := range []string{"R0001", "R0002"} {
		if s := d.status().ended(raft); s.State != "landed" {
			t.Fatalf("%s did not end landed: %+v", raft, s)
		}
	}
}

// stackOnFirstPush makes origin put one more commit (another landing) on main right after the first push of main it
// receives, and record that commit's id in <base>/hook-commit.
func (f *fixture) stackOnFirstPush() string {
	f.t.Helper()
	mark := filepath.Join(f.base, "hook-commit")
	writeFile(f.t, filepath.Join(f.origin, "hooks", "post-receive"), "#!/usr/bin/env bash\nwhile read -r old new ref; do\n"+
		"  if [[ $ref == refs/heads/main && ! -f '"+mark+"' ]]; then\n"+
		"    c=$(GIT_AUTHOR_NAME=other GIT_AUTHOR_EMAIL=other@example.invalid GIT_COMMITTER_NAME=other GIT_COMMITTER_EMAIL=other@example.invalid git commit-tree \"$new^{tree}\" -p \"$new\" -m 'another landing right after')\n"+
		"    git update-ref refs/heads/main \"$c\" \"$new\" && echo \"$c\" > '"+mark+"'\n"+
		"  fi\ndone\nexit 0\n", 0o755)
	return mark
}

// AC2: a push that succeeded is a landing even when origin's main has moved on top of it before the train looks: the
// raft's done exits 0 saying it landed, its slot ends landed, the raft behind it lands on the newer main, and nothing is
// rewound.
func TestAC2MainMovedRightAfterAPushKeepsTheLanding(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1, Files: map[string]string{"gate-waits-1.txt": "2\n"}}, raftSpec{K: 2})
	d := f.startDaemon(f.main, nil)
	mark := f.stackOnFirstPush()
	wait := f.enqueueInOrder(d, 1, 2)
	r1, r2 := wait[1](), wait[2]()
	if r1.Code != 0 || !contains(r1.Stdout, "landed R0001") || r2.Code != 0 {
		t.Fatalf("both rafts must land:\n%+v\n%+v\n%+v", r1, r2, d.status())
	}
	hook := strings.TrimSpace(string(must(os.ReadFile(mark))))
	b1, b2 := f.bindOf("R0001"), f.bindOf("R0002")
	if f.originMain() != b2 || f.firstParent(b2) != hook || f.firstParent(hook) != b1 {
		t.Fatalf("want R0001 %s <- other %s <- R0002 %s on main's first parents:\n%v", b1, hook, b2, f.mainLog())
	}
	for _, raft := range []string{"R0001", "R0002"} {
		if s := d.status().ended(raft); s.State != "landed" {
			t.Fatalf("%s did not end landed: %+v", raft, s)
		}
	}
}

// AC2: when main gained a watch file since a raft's bind was built (a slot ahead added it) and the bind renames paths, the
// train does not replay the bind: the owner builds it again on the slot ahead, so the watch file names the paths the
// raft moved, and the landed commit is that second bind with every record a bind carries.
func TestAC2WatchFileAheadRebuildsTheBindBehind(t *testing.T) {
	active := ".trackers/pickman/issues/active/c0002/c0002.md"
	f := newFixture(t,
		raftSpec{K: 1, Files: map[string]string{"sample.watch.txt": active + "\n", "gate-waits-1.txt": "2\n"}},
		raftSpec{K: 2})
	d := f.startDaemon(f.main, nil)
	wait := f.enqueueInOrder(d, 1, 2)
	r1, r2 := wait[1](), wait[2]()
	if r1.Code != 0 || r2.Code != 0 {
		t.Fatalf("both rafts must land:\n%+v\n%+v\n%+v", r1, r2, d.status())
	}
	b1, b2 := f.bindOf("R0001"), f.bindOf("R0002")
	if f.firstParent(b2) != b1 {
		t.Fatalf("R0002 %s must sit on R0001 %s:\n%v", b2, b1, f.mainLog())
	}
	if s := d.status().ended("R0002"); s.State != "landed" || s.Spec != s.Bind || s.Bind != b2 {
		t.Fatalf("R0002 must land as its own bind built again on R0001 (spec == bind == %s): %+v", b2, s)
	}
	if got := f.git(f.origin, "show", b2+":sample.watch.txt"); got != ".trackers/pickman/issues/done/c0002/c0002.md" {
		t.Fatalf("the watch file must name where R0002 moved its issue, got %q", got)
	}
	m1, m2 := f.git(f.origin, "log", "-1", "--format=%B", b1), f.git(f.origin, "log", "-1", "--format=%B", b2)
	if keysOf(m1) != keysOf(m2) {
		t.Fatalf("the rebuilt bind lost records:\nR0001:\n%s\nR0002:\n%s", m1, m2)
	}
}

// keysOf is the sorted keys of a message's "Key: value" lines after its subject.
func keysOf(msg string) string {
	keys := make([]string, 0)
	for _, l := range strings.Split(strings.TrimSpace(msg), "\n")[1:] {
		if k, _, ok := strings.Cut(strings.TrimSpace(l), ": "); ok && !strings.Contains(k, " ") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
