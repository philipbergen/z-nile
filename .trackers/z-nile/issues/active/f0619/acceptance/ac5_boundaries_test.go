package f0619accept

import (
	"bufio"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// noSlot fails the test when raft holds or held any slot in d's train.
func noSlot(t *testing.T, d *daemon, raft string) {
	t.Helper()
	st := d.status()
	if st.queued(raft) || st.ended(raft).State != "" {
		t.Fatalf("%s reached the train:\n%+v", raft, st)
	}
}

// AC5: every refusal of `zn done` (an unapproved guess, an unresolved review finding, a trace that fails its check, a raft
// check.sh that fails) comes before the train: the raft never holds a slot and origin's main does not move.
func TestAC5RefusalsComeBeforeTheTrain(t *testing.T) {
	cases := []struct {
		name string
		spec raftSpec
	}{
		{"unapproved guess", raftSpec{K: 1, Guesses: "# guesses\n- G1 (design, 2026-12-15): how to do it Chose: this way Why: because\n"}},
		{"unresolved review", raftSpec{K: 1, Review: "# Review 001\n\n### F1 [high] the sample is wrong\nWhere: work-1.txt\n\nVerdict: changes\n"}},
		{"failing trace", raftSpec{K: 1, StaleTrace: true}},
		{"failing raft check", raftSpec{K: 1, RaftSh: "#!/usr/bin/env bash\nexit 1\n"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, c.spec)
			d := f.startDaemon(f.main, nil)
			before := f.originMain()
			r := f.done(1, d.env())
			if r.Code == 0 || f.originMain() != before {
				t.Fatalf("done must refuse: %+v", r)
			}
			noSlot(t, d, "R0001")
		})
	}
}

// rawClient is a `znlive train-enqueue` run by the test itself, standing in for a process that talks to the socket
// without `zn done`.
type rawClient struct {
	cmd   *exec.Cmd
	lines chan map[string]any
}

func (d *daemon) rawEnqueue(args ...string) *rawClient {
	d.f.t.Helper()
	cmd := exec.Command(znlive(d.f.t), append([]string{"train-enqueue", "--dir", d.dir}, args...)...)
	cmd.Dir, cmd.Env = d.f.base, d.f.env
	out, err := cmd.StdoutPipe()
	if err != nil {
		d.f.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		d.f.t.Fatal(err)
	}
	c := &rawClient{cmd: cmd, lines: make(chan map[string]any, 64)}
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			var m map[string]any
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				c.lines <- m
			}
		}
		close(c.lines)
	}()
	d.f.t.Cleanup(c.hangUp)
	return c
}

// next is the first line the client prints whose "action" is action (bounded).
func (c *rawClient) next(t *testing.T, action string) map[string]any {
	t.Helper()
	timeout := time.After(60 * time.Second)
	for {
		select {
		case m, ok := <-c.lines:
			if !ok {
				t.Fatalf("the stream ended before a %q line", action)
			}
			if m["action"] == action {
				return m
			}
		case <-timeout:
			t.Fatalf("no %q line within 60 s", action)
		}
	}
}

// hangUp ends the client process, which closes its connection.
func (c *rawClient) hangUp() {
	if c.cmd.ProcessState == nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	}
}

func str(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(v), 10)
	}
	return ""
}

// AC5: the daemon never advances main itself: a client that talks to the socket directly, is told to push, claims a landing
// it never made and hangs up leaves origin's main where it was; the daemon runs no push and its slot does not land.
func TestAC5SocketOnlyEnqueueNeverLands(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1})
	d := f.startDaemon(f.main, nil, "--train-land-timeout", "1")
	before, kept := f.originMain(), f.snapshot()
	tip := f.tips[1]
	bind := f.git(f.main, "commit-tree", tip+"^{tree}", "-p", before, "-p", tip, "-m", "R0001: bind c0001")
	c := d.rawEnqueue("--repo-root", f.main, "--raft", "R0001", "--bind", bind, "--tip", tip, "--fork-base", before)
	v := c.next(t, "verify")
	slotID, gen, spec := str(v, "slot"), str(v, "gen"), str(v, "spec")
	if slotID == "" || gen == "" || spec == "" {
		t.Fatalf("a verify line names its slot, generation and commit: %v", v)
	}
	if out, err := d.live("train-report", "--slot", slotID, "--gen", gen, "--result", "verified-ok"); err != nil {
		t.Fatalf("train-report verified-ok: %v %s", err, out)
	}
	c.next(t, "push")
	if out, code, _ := d.liveCode("train-report", "--slot", slotID, "--gen", gen, "--result", "landed", "--sha", spec); code == 0 {
		t.Fatalf("a landing origin's main does not show must be refused: %s", out)
	}
	c.hangUp()
	if !waitFor(30*time.Second, func() bool { s := d.status().ended("R0001").State; return s != "" }) {
		t.Fatalf("the slot never ended:\n%+v", d.status())
	}
	if s := d.status().ended("R0001"); s.State == "landed" {
		t.Fatalf("a slot nobody pushed ended landed: %+v", s)
	}
	if f.originMain() != before {
		t.Fatal("origin's main moved")
	}
	if now := f.snapshot(); now != kept {
		t.Fatalf("the fixture's refs, HEAD, tree or configuration changed with no owner landing anything:\nbefore:\n%s\nafter:\n%s", kept, now)
	}
	if w := d.daemonWrites(); len(w) != 0 {
		t.Fatalf("the daemon ran git commands that write:\n%s", strings.Join(w, "\n"))
	}
}

// AC5: a daemon on a named state folder takes its train's repository only from --repo-root: started with none (and
// ZN_LIVE_ROOT naming the fixture in its environment) it has no train, answers the train's ops as unavailable, runs no git
// at all, and `zn done` lands directly.
func TestAC5NamedDaemonWithoutRepoRootHasNoTrain(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1})
	d := f.startDaemon("", []string{"ZN_LIVE_ROOT=" + f.main})
	if _, code, _ := d.liveCode("train-status"); code != 3 {
		t.Fatalf("train-status on a daemon with no train: exit %d, want 3", code)
	}
	if _, code, _ := d.liveCode("train-enqueue", "--repo-root", f.main, "--raft", "R0001", "--bind", f.tips[1], "--tip", f.tips[1], "--fork-base", f.originMain()); code != 3 {
		t.Fatalf("train-enqueue on a daemon with no train: exit %d, want 3", code)
	}
	if r := f.done(1, d.env()); r.Code != 0 || !contains(r.Stdout, "landed R0001") {
		t.Fatalf("done must land directly: %+v", r)
	}
	if cmds := d.gitCommands(); len(cmds) != 0 {
		t.Fatalf("a daemon with no train ran git:\n%v", cmds)
	}
}

// AC5: a train serves only its own repository: `zn done` in another repository is not queued there (it lands directly),
// and the daemon runs no git in that repository.
func TestAC5ADaemonServesOnlyItsOwnRepository(t *testing.T) {
	fa := newFixture(t, raftSpec{K: 1})
	fb := newFixture(t, raftSpec{K: 1})
	d := fa.startDaemon(fa.main, nil)
	before := fa.originMain()
	if r := fb.done(1, d.env()); r.Code != 0 || !contains(r.Stdout, "landed R0001") {
		t.Fatalf("done in another repository must land directly: %+v", r)
	}
	if fa.originMain() != before {
		t.Fatal("the daemon's own repository moved")
	}
	noSlot(t, d, "R0001")
	other := []string{fb.base}
	if real, err := filepath.EvalSymlinks(fb.base); err == nil && real != fb.base {
		other = append(other, real)
	}
	for _, l := range lines(d.gitLog) { // the folder it ran in and its arguments (-C <dir>, --git-dir=<dir>)
		for _, o := range other {
			if strings.Contains(l, o) {
				t.Fatalf("the daemon ran git in the other repository: %s", l)
			}
		}
	}
}

// AC5: --direct, ZN_TRAIN=off, ZN_LIVE=off and a dispatched step (ZN_DISPATCH=1) land directly and never queue.
func TestAC5OptOutsLandDirectly(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1}, raftSpec{K: 2}, raftSpec{K: 3}, raftSpec{K: 4})
	d := f.startDaemon(f.main, nil)
	runs := []struct {
		k     int
		env   []string
		extra []string
	}{
		{1, d.env(), []string{"--direct"}},
		{2, append(d.env(), "ZN_TRAIN=off"), nil},
		{3, append(d.env(), "ZN_LIVE=off"), nil},
		{4, append(d.env(), "ZN_DISPATCH=1"), nil},
	}
	for _, r := range runs {
		res := f.done(r.k, r.env, r.extra...)
		raft := f.rafts[r.k].raft()
		if res.Code != 0 || !contains(res.Stdout, "landed "+raft) {
			t.Fatalf("%s must land directly: %+v", raft, res)
		}
		noSlot(t, d, raft)
	}
}

// AC5: a raft already bound on origin's main (its landing process ended after the push, before its own last steps) is
// finished, not landed again: done prints that it landed and origin's main gets no second bind. It does so from where a
// landing leaves the worktree (detached at the landed commit, the raft's folder under done/) and from the layer.
func TestAC5AlreadyBoundRaftIsFinishedNotLandedTwice(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1})
	d := f.startDaemon(f.main, nil)
	if r := f.done(1, d.env()); r.Code != 0 {
		t.Fatalf("raft 1 must land: %+v", r)
	}
	bind := f.bindOf("R0001")
	again := func(where string) {
		t.Helper()
		r := f.done(1, d.env())
		if r.Code != 0 || !contains(r.Stdout, "landed R0001") || !contains(r.Stdout+r.Stderr, "already bound") {
			t.Fatalf("done on a bound raft, %s, must finish it and say so: %+v", where, r)
		}
		if f.originMain() != bind {
			t.Fatalf("origin's main moved past the one bind: %s", f.originMain())
		}
	}
	// as the landing left it
	again("from the worktree the landing left")
	// as if the process had died right after its push with the worktree back on the layer
	f.git(f.wt[1], "switch", "-q", f.rafts[1].topLayer())
	again("from the layer")
	n := 0
	for _, l := range strings.Split(f.git(f.origin, "log", "--format=%s", "main"), "\n") {
		if strings.HasPrefix(l, "R0001: bind ") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("origin's main has %d binds of R0001", n)
	}
}
