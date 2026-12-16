package f0619accept

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// okSpec is an acceptance spec a raft carries; done promotes it (the fixture's gate stub never runs it).
const okSpec = "--!strict\nreturn {}\n"

// AC1: three finished rafts whose `zn done` runs at once land through znlive's train as three two-parent binding commits on
// origin's main, chained by their first parents, each with its raft's tip as second parent and the one shape `zn done`
// gives a bind; the daemon builds the speculative commits in memory and changes nothing else in the repository.
func TestAC1ThreeConcurrentRaftsLandAsChainedBinds(t *testing.T) {
	// raft 1's gate holds until raft 3's gate has started: all three are in the train before the first lands
	f := newFixture(t,
		raftSpec{K: 1, Spec: okSpec, Files: map[string]string{"gate-waits-1.txt": "3\n"}},
		raftSpec{K: 2}, raftSpec{K: 3})
	d := f.startDaemon(f.main, nil)
	before := f.originMain()
	for _, r := range f.together(d.env(), 1, 2, 3) {
		if r.Code != 0 || !contains(r.Stdout, "landed "+f.rafts[r.K].raft()) {
			t.Fatalf("raft %d did not land: code=%d\nstdout=%s\nstderr=%s", r.K, r.Code, r.Stdout, r.Stderr)
		}
	}
	binds := map[string]bool{}
	for k := 1; k <= 3; k++ {
		raft, issue := f.rafts[k].raft(), f.rafts[k].issue()
		b := f.bindOf(raft)
		if b == "" {
			t.Fatalf("origin's main has no %s: bind commit:\n%v", raft, f.mainLog())
		}
		binds[b] = true
		ps := f.parents(b)
		if len(ps) != 2 || ps[1] != f.tips[k] {
			t.Fatalf("%s's bind %s has parents %v: want two, the second its tip %s", raft, b, ps, f.tips[k])
		}
		msg := f.git(f.origin, "log", "-1", "--format=%B", b)
		for _, want := range []string{raft + ": bind " + issue, "\nVerdict: approve", "Trace: .trackers/pickman/rafts/done/" + raft + "/trace.md", "Issue: " + issue + " "} {
			if !contains(msg, want) {
				t.Fatalf("%s's bind message lacks %q:\n%s", raft, want, msg)
			}
		}
		tree := "\n" + f.git(f.origin, "ls-tree", "-r", "--name-only", b) + "\n"
		for _, want := range []string{"\n.trackers/pickman/rafts/done/" + raft + "/" + raft + ".md\n", "\n.trackers/pickman/issues/done/" + issue + "/" + issue + ".md\n", "\n.trackers/pickman/issues/done/" + issue + "/provenance.md\n"} {
			if !contains(tree, want) {
				t.Fatalf("%s's bind tree lacks %s", raft, strings.TrimSpace(want))
			}
		}
		if contains(tree, "\n.trackers/pickman/rafts/active/"+raft+"/") || contains(tree, "\n.trackers/pickman/issues/active/"+issue+"/") {
			t.Fatalf("%s's bind tree still holds its active folders", raft)
		}
		prov := f.git(f.origin, "show", b+":.trackers/pickman/issues/done/"+issue+"/provenance.md")
		if !contains(prov, "| delivered |") || !contains(prov, "raft="+raft) {
			t.Fatalf("%s has no delivered row:\n%s", issue, prov)
		}
	}
	// the first parents chain the three binds onto the main they found
	chain := strings.Split(f.git(f.origin, "rev-list", "--first-parent", "--max-count=4", "main"), "\n")
	if len(chain) != 4 || chain[3] != before {
		t.Fatalf("origin's main is not three binds on %s:\n%v", before, chain)
	}
	for _, c := range chain[:3] {
		if !binds[c] {
			t.Fatalf("%s on main's first-parent line is not one of the three binds:\n%v", c, f.mainLog())
		}
	}
	// raft 1's spec is promoted, not left in its done folder
	tree1 := f.git(f.origin, "ls-tree", "-r", "--name-only", f.bindOf("R0001"))
	if !contains("\n"+tree1, "tests/acceptance/c0001/ok.spec.luau") || contains(tree1, ".trackers/pickman/issues/done/c0001/acceptance/") {
		t.Fatalf("c0001's acceptance spec was not promoted:\n%s", tree1)
	}
	// the daemon replayed at least one bind onto a slot ahead of it, in memory, and wrote no ref (beyond f0617's bus
	// state), index, working tree or configuration
	merges := 0
	for _, c := range d.gitCommands() {
		if subcommand(c) == "merge-tree" {
			merges++
		}
	}
	if w := d.daemonWrites(); len(w) != 0 {
		t.Fatalf("the daemon ran git commands that write:\n%s", strings.Join(w, "\n"))
	}
	if merges == 0 {
		t.Fatalf("the daemon built no speculative tree (no git merge-tree):\n%v", d.gitCommands())
	}
}

// AC1: the train lands the same shape `zn done --direct` lands: the same paths in the tree, the same subject, verdict and
// trace lines and the same trailer keys, two parents; and with nothing ahead of it the commit that lands is the one done
// built, not a replay of it.
func TestAC1TrainAndDirectLandTheSameShape(t *testing.T) {
	ft := newFixture(t, raftSpec{K: 1, Spec: okSpec})
	d := ft.startDaemon(ft.main, nil)
	if r := ft.done(1, d.env()); r.Code != 0 || !contains(r.Stdout, "landed R0001") {
		t.Fatalf("train landing: %+v", r)
	}
	fd := newFixture(t, raftSpec{K: 1, Spec: okSpec})
	if r := fd.done(1, nil, "--direct"); r.Code != 0 || !contains(r.Stdout, "landed R0001") {
		t.Fatalf("direct landing: %+v", r)
	}
	bt, bd := ft.bindOf("R0001"), fd.bindOf("R0001")
	if bt == "" || bd == "" {
		t.Fatalf("no bind: train %q direct %q", bt, bd)
	}
	// a spend file is named by its writer (host and worktree), which differs between two fixtures
	writer := regexp.MustCompile(`spend\.d/[^/\n]+\.tsv`)
	pt := writer.ReplaceAllString(ft.git(ft.origin, "ls-tree", "-r", "--name-only", bt), "spend.d/<writer>.tsv")
	pd := writer.ReplaceAllString(fd.git(fd.origin, "ls-tree", "-r", "--name-only", bd), "spend.d/<writer>.tsv")
	if pt != pd {
		t.Fatalf("the trees differ in their paths:\ntrain:\n%s\ndirect:\n%s", pt, pd)
	}
	mt, md := ft.git(ft.origin, "log", "-1", "--format=%B", bt), fd.git(fd.origin, "log", "-1", "--format=%B", bd)
	if shapeOf(mt) != shapeOf(md) {
		t.Fatalf("the messages differ in shape:\ntrain:\n%s\ndirect:\n%s", mt, md)
	}
	if len(ft.parents(bt)) != 2 || ft.parents(bt)[1] != ft.tips[1] {
		t.Fatalf("train bind parents %v", ft.parents(bt))
	}
	st := d.status().ended("R0001")
	if st.State != "landed" || st.Spec == "" || st.Spec != st.Bind || st.Spec != bt {
		t.Fatalf("with nothing ahead, the landed commit must be the bind done built: %+v, main's bind %s", st, bt)
	}
}

// shapeOf is a bind message's subject, its Verdict and Trace lines and the sorted keys of its other "Key: value" lines.
func shapeOf(msg string) string {
	ls := strings.Split(strings.TrimSpace(msg), "\n")
	keys := make([]string, 0)
	fixed := []string{ls[0]}
	for _, l := range ls[1:] {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "Verdict:"), strings.HasPrefix(l, "Trace:"):
			fixed = append(fixed, l)
		case strings.Contains(l, ": "):
			k, _, _ := strings.Cut(l, ": ")
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return strings.Join(fixed, "\n") + "\n" + strings.Join(keys, ",")
}

// forbiddenForDaemon are the git commands that write a ref, the index, a working tree or the configuration, or talk to
// a remote to change it: the train runs none of them (it writes only objects, and reads origin with ls-remote); the rest
// of the daemon runs them only on f0617's bus refs (daemonWrites).
var forbiddenForDaemon = map[string]bool{
	"push": true, "fetch": true, "pull": true, "update-ref": true, "symbolic-ref": true, "checkout": true, "switch": true,
	"reset": true, "branch": true, "tag": true, "config": true, "worktree": true, "gc": true, "commit": true, "merge": true,
	"rebase": true, "cherry-pick": true, "add": true, "rm": true, "mv": true, "stash": true, "notes": true, "replace": true,
	"restore": true, "read-tree": true, "update-index": true, "clean": true, "remote": true, "prune": true, "repack": true,
}

// subcommand is the git subcommand in a logged argument line, past -C/-c pairs and --options.
func subcommand(args string) string {
	fs := strings.Fields(args)
	for i := 0; i < len(fs); i++ {
		switch {
		case fs[i] == "-C" || fs[i] == "-c":
			i++
		case strings.HasPrefix(fs[i], "-"):
		default:
			return fs[i]
		}
	}
	return ""
}
