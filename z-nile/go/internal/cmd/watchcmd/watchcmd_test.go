package watchcmd

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/proc"
	"znile/internal/watchmap"
)

const slug = "watch-map-miss"

type fixture struct {
	t         *testing.T
	main      string
	env       guardutil.Env
	out, said *bytes.Buffer
}

// newFixture makes an origin and a main checkout of it whose gate is a script that answers from the files full and slow beside the
// checkout: an exit code, then what it prints.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, main: filepath.Join(base, "main"), out: &bytes.Buffer{}, said: &bytes.Buffer{}}
	// the fake gate below exits 9 unless the net set ZN_LUAU_SPECS=run, ZN_PROOF_CACHE=off and ZN_STATIC_CACHE=off over
	// the outer values here (R0310 final-review-001 F6): every full and slow run of every test pins the export
	f.env = guardutil.Env{RepoRoot: f.main, Environ: gittest.Env(t, "PICKMAN_WATCH_NET=", "ZN_DISPATCH=", "ZN_PUBLISH_BROKER=", "ZN_PROOF_CACHE=on", "ZN_STATIC_CACHE=on"), Stdout: f.out, Stderr: f.said}
	f.git(base, "init", "-q", "--bare", "-b", "main", "origin.git")
	f.git(base, "clone", "-q", "origin.git", "main")
	for rel, text := range map[string]string{
		"z-nile/projects.toml":                   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/next":                         "issue 7 a-b-c\nraft 3 a-b-c\n",
		".trackers/z-nile/issues/c0009/c0009.md": "---\nid: c0009\n---\nslug: suite-red is only quoted here\n",
		".gitignore":                             ".cache\n.worktree\n",
		"z-nile/tests/a.spec.luau":               "",
		"z-nile/tests/a.watch.txt":               "z-nile/lib/old.luau\n",
		"z-nile/lib/old.luau":                    "",
		"z-nile/check.sh":                        "#!/bin/bash\n[ \"$ZN_LUAU_SPECS\" = run ] || exit 9\n[ \"$ZN_PROOF_CACHE\" = off ] && [ \"$ZN_STATIC_CACHE\" = off ] || exit 9\nfile=\"" + base + "/${1#--}\"\ntail -n +2 \"$file\"\nexit \"$(head -n 1 \"$file\")\"\n",
	} {
		f.write(rel, text)
	}
	f.land("seed")
	f.gate("full", 0, "")
	f.gate("slow", 0, "")
	return f
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(gittest.RealGit(f.t), args...)
	cmd.Dir, cmd.Env = dir, f.env.Environ
	out, err := cmd.Output()
	if err != nil {
		f.t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) write(rel, text string) {
	f.t.Helper()
	p := filepath.Join(f.main, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) land(subject string) {
	f.t.Helper()
	f.git(f.main, "add", "-A")
	f.git(f.main, "commit", "-q", "-m", subject)
	if subject != "seed" {
		f.git(f.main, "pull", "-q", "--rebase", "origin", "main")
	}
	f.git(f.main, "push", "-q", "origin", "HEAD:main")
}

func (f *fixture) gate(mode string, code int, says string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.main, "..", mode), []byte(strconv.Itoa(code)+"\n"+says), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// net runs the net once and gives what it printed.
func (f *fixture) net(want int, args ...string) string {
	f.t.Helper()
	f.out.Reset()
	f.said.Reset()
	if code := RunNet(context.Background(), f.env, args); code != want {
		f.t.Fatalf("exit %d, want %d\n%s%s", code, want, f.out, f.said)
	}
	if guardutil.IsFile(filepath.Join(f.main, ".cache/watch-net/lock")) || guardutil.IsDir(filepath.Join(f.main, ".cache/watch-net/guard")) {
		f.t.Error("the net kept its lock")
	}
	f.git(f.main, "fetch", "-q", "origin")
	return f.out.String() + f.said.String()
}

func (f *fixture) onMain(rel string) string {
	f.t.Helper()
	return f.git(f.main, "show", "origin/main:"+rel)
}

func (f *fixture) has(said string, want ...string) {
	f.t.Helper()
	for _, w := range want {
		if !strings.Contains(said, w) {
			f.t.Errorf("the net did not say %q:\n%s", w, said)
		}
	}
}

func TestNetPassThenNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	head := f.git(f.main, "rev-parse", "HEAD")
	f.has(f.net(0), "fast suite of every project", "pushed main", "slow tier passed")
	if got := f.onMain(".trackers/watch-passed"); got != head {
		t.Errorf("passed on %q, want %q", got, head)
	}
	f.write(".trackers/z-nile/note.md", "x")
	f.land("tracker only")
	if said := f.net(0); said != "watch-net: nothing to do\n" {
		t.Errorf("a landing that changed no source said %q", said)
	}
}

// TestNetMendsTheMap is a failure the watch file did not name the sources of: the file grows, and one chore says why.
func TestNetMendsTheMap(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.net(0)
	f.write("z-nile/lib/new.luau", "")
	f.land("a source")
	commit := f.git(f.main, "rev-parse", "HEAD")
	f.gate("full", 1, "FAIL tests/a.spec.luau :: it\n")
	f.has(f.net(0), "z-nile/tests/a.spec.luau now watches z-nile/lib/new.luau from ", "captured .trackers/z-nile/issues/c0010/c0010.md ("+slug+")", "pushed main")
	if got := f.onMain("z-nile/tests/a.watch.txt"); got != "z-nile/lib/new.luau\nz-nile/lib/old.luau" {
		t.Errorf("the watch file = %q", got)
	}
	if got := f.onMain(".trackers/next"); got != "issue 11 a-b-c\nraft 3 a-b-c" {
		t.Errorf("the counter = %q: c0009 is above it", got)
	}
	f.has(f.onMain(".trackers/z-nile/issues/c0010/c0010.md"), "type: chore\n", "slug: "+slug+"\n", "tributary: gate\n", commit, "- `z-nile/tests/a.spec.luau`", "- z-nile/tests/a.spec.luau (added: z-nile/lib/new.luau)")
	if mode := f.git(f.main, "ls-tree", "origin/main", ".trackers/z-nile/issues/c0010/check.sh"); !strings.HasPrefix(mode, "100755") {
		t.Errorf("its check.sh is %q", mode)
	}
	checkText := f.onMain(".trackers/z-nile/issues/c0010/check.sh")
	f.has(checkText, `"$ZN_ROOT/zn" watch-check`)
	if strings.Contains(checkText, `" true`) {
		t.Errorf("check.sh must not be vacuous true:\n%s", checkText)
	}

	// the same failure again: the map is complete now, so the change itself broke the spec
	f.has(f.net(0), "captured .trackers/z-nile/issues/d0011/d0011.md (suite-red)", "the suite failed; pushed defect suite-red")
	if said := f.net(0); !strings.Contains(said, "defect suite-red is already open") || strings.Contains(said, "nothing to do") {
		t.Errorf("the third run said:\n%s", said)
	}
	if got := f.git(f.main, "log", "-1", "--format=%s", "origin/main"); got != "watch-net: the suite failed" {
		t.Errorf("main's last commit is %q", got)
	}
}

func TestNetMissMultiAndDedupe(t *testing.T) {
	t.Parallel()

	t.Run("multi-spec miss files one chore summarizing both specs", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write("z-nile/tests/b.spec.luau", "")
		f.write("z-nile/tests/b.watch.txt", "z-nile/lib/old.luau\n")
		f.land("add b")
		f.net(0)
		f.write("z-nile/lib/new1.luau", "")
		f.write("z-nile/lib/new2.luau", "")
		f.land("two sources")
		commit := f.git(f.main, "rev-parse", "HEAD")
		f.gate("full", 1, "FAIL tests/a.spec.luau :: it\nFAIL tests/b.spec.luau :: it\n")
		said := f.net(0)
		f.has(said, "captured .trackers/z-nile/issues/c0010/c0010.md (watch-map-miss)", "pushed main")
		if strings.Contains(said, "c0011") || strings.Contains(said, "suite-red") {
			t.Errorf("unexpected extra item:\n%s", said)
		}
		doc := f.onMain(".trackers/z-nile/issues/c0010/c0010.md")
		f.has(doc, "type: chore\n", "slug: watch-map-miss\n", "tributary: gate\n", commit,
			"- z-nile/tests/a.spec.luau (added: z-nile/lib/new1.luau, z-nile/lib/new2.luau)",
			"- z-nile/tests/b.spec.luau (added: z-nile/lib/new1.luau, z-nile/lib/new2.luau)",
			"- `z-nile/tests/a.spec.luau`",
			"- `z-nile/tests/b.spec.luau`",
		)
	})

	t.Run("open watch-map-miss chore suppresses duplicate and suite-red", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write(".trackers/z-nile/issues/c0005/c0005.md", "---\nid: c0005\ntype: chore\nslug: watch-map-miss\nstatus: backlog\n---\n")
		f.land("seed open chore")
		f.net(0)
		f.write("z-nile/lib/new.luau", "")
		f.land("a source")
		f.gate("full", 1, "FAIL tests/a.spec.luau :: it\n")
		said := f.net(0)
		f.has(said, "watch-net: chore watch-map-miss is already open", "pushed main")
		if strings.Contains(said, "captured ") || strings.Contains(said, "suite-red") {
			t.Errorf("unexpected capture on open chore:\n%s", said)
		}
		if got := f.onMain("z-nile/tests/a.watch.txt"); got != "z-nile/lib/new.luau\nz-nile/lib/old.luau" {
			t.Errorf("watch file = %q", got)
		}
	})

	t.Run("done retired closed defect and quoted matches do not suppress", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write(".trackers/z-nile/issues/done/c0001/c0001.md", "---\nid: c0001\ntype: chore\nslug: watch-map-miss\nstatus: done\n---\n")
		f.write(".trackers/z-nile/issues/retired/c0002/c0002.md", "---\nid: c0002\ntype: chore\nslug: watch-map-miss\nstatus: done\n---\n")
		f.write(".trackers/z-nile/issues/c0003/c0003.md", "---\nid: c0003\ntype: chore\nslug: watch-map-miss\nstatus: closed-a-b-c\n---\n")
		f.write(".trackers/z-nile/issues/d0004/d0004.md", "---\nid: d0004\ntype: defect\nslug: watch-map-miss\nstatus: backlog\n---\n")
		f.write(".trackers/z-nile/rafts/R0006/R0006.md", "---\nid: R0006\ntype: chore\nslug: watch-map-miss-2\nstatus: new-a-b-c\n---\n")
		f.write(".trackers/z-nile/issues/c0005/c0005.md", "---\nid: c0005\ntype: chore\nslug: other\nstatus: backlog\n---\nslug: watch-map-miss\n")
		f.land("seed non-blocking docs")
		f.net(0)
		f.write("z-nile/lib/new.luau", "")
		f.land("a source")
		f.gate("full", 1, "FAIL tests/a.spec.luau :: it\n")
		said := f.net(0)
		f.has(said, "captured .trackers/z-nile/issues/c0010/c0010.md (watch-map-miss-2)", "pushed main")
		if strings.Contains(said, "is already open") {
			t.Errorf("non-blocking docs suppressed filing:\n%s", said)
		}
	})
}

func TestNetSlowTierRed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.gate("slow", 1, "FAIL tests/slow.spec.luau :: it\n")
	f.has(f.net(0), "pushed main", "(slow-tier-red)", "the slow tier failed; pushed a defect")
	f.has(f.onMain(".trackers/z-nile/issues/d0010/d0010.md"), "The failing specs: tests/slow.spec.luau.", "`ZN_LUAU_SPECS=run z-nile/check.sh --slow`.")
	f.write("z-nile/lib/old.luau", "-- again")
	f.land("another source")
	f.has(f.net(0), "defect slow-tier-red is already open")
}

// TestNetGateExit75 is a gate that ends 75: since c0545 removed the gate queue it is a failure like any other, never "did not start".
func TestNetGateExit75(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.gate("full", 75, "boom\n")
	f.has(f.net(1), "boom", "the suite failed and named no spec")
	if f.git(f.main, "log", "-1", "--format=%s", "origin/main") != "seed" {
		t.Error("a failed gate was recorded as a pass")
	}
}

func TestNetFailureThatNamesNoSpec(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.gate("full", 1, "boom\n")
	f.has(f.net(1), "boom", "the suite failed and named no spec")
}

// TestNetOutrun is a main that moves on while the suite runs: the pass lands on top of it.
func TestNetOutrun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write("late", "")
	f.git(f.main, "add", "-A")
	f.git(f.main, "commit", "-q", "-m", "late")
	f.gate("full", 0, "")
	f.write("z-nile/check.sh", "#!/bin/bash\n[ \"$1\" = --slow ] || git -C '"+f.main+"' push -q origin HEAD:main\n")
	f.git(f.main, "commit", "-q", "-am", "the gate lands a commit")
	first := f.git(f.main, "rev-parse", "HEAD")
	f.git(f.main, "push", "-q", "origin", "HEAD:main")
	f.git(f.main, "commit", "-q", "--allow-empty", "-m", "late again")
	f.has(f.net(0), "pushed main")
	if got := f.onMain(".trackers/watch-passed"); got != first {
		t.Errorf("passed on %q, want the commit the suite ran on", got)
	}
	if got := f.git(f.main, "log", "-1", "--format=%s", "origin/main~1"); got != "late again" {
		t.Errorf("the pass stands on %q", got)
	}
}

// serial: swaps the package-level guardWait
func TestNetAlreadyRunning(t *testing.T) {
	f := newFixture(t)
	defer func(was time.Duration) { guardWait = was }(guardWait)
	guardWait = 300 * time.Millisecond
	dir := filepath.Join(f.main, ".cache/watch-net")
	start, ok := watchmap.StartOf(os.Getpid())
	if !ok {
		t.Fatal("no start time of this process")
	}
	if err := os.MkdirAll(filepath.Join(dir, "guard"), 0o755); err != nil { // left by a net that died in it
		t.Fatal(err)
	}
	text := watchmap.LockText(os.Getpid(), start)
	if err := os.WriteFile(filepath.Join(dir, "lock"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := RunNet(context.Background(), f.env, nil); code != 0 || !strings.HasPrefix(f.out.String(), watchmap.Already) {
		t.Fatalf("exit %d: %s%s", code, f.out, f.said)
	}
	if !guardutil.IsFile(filepath.Join(dir, "rerun")) {
		t.Error("the running net is not asked for another round")
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "lock")); err != nil || string(raw) != text {
		t.Errorf("the other net's lock = %q, %v", raw, err)
	}
	// its holder is gone: the pid is another process's
	if err := os.WriteFile(filepath.Join(dir, "lock"), []byte(watchmap.LockText(os.Getpid(), "long ago")), 0o644); err != nil {
		t.Fatal(err)
	}
	f.has(f.net(0), "pushed main")
	if guardutil.IsFile(filepath.Join(dir, "rerun")) {
		t.Error("a request the newest main covers stays")
	}
}

// TestNetRerun asks for another round while the suite runs: the net runs it, or, with no time left for one, starts a fresh net.
func TestNetRerun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ask := "[ -e ../../asked ] || : > ../../.cache/watch-net/rerun\n: > ../../asked\n"
	f.write("z-nile/check.sh", "#!/bin/bash\n"+ask)
	f.write("zn", "#!/bin/sh\necho \"zn $*\"\n")
	if err := os.Chmod(filepath.Join(f.main, "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.land("a gate that asks")
	f.has(f.net(0), "a rerun was requested; running again\nwatch-net: nothing to do")
	if err := os.Remove(filepath.Join(f.main, "asked")); err != nil {
		t.Fatal(err)
	}
	f.write("z-nile/lib/old.luau", "-- again")
	f.git(f.main, "add", "z-nile")
	f.git(f.main, "commit", "-q", "-m", "a source")
	f.git(f.main, "pull", "-q", "--rebase", "origin", "main")
	f.git(f.main, "push", "-q", "origin", "HEAD:main")
	f.has(f.net(0, "--limit", "1"), "the rerun goes to a fresh net: zn watch-kick")
}

func TestNetWorktreeInTheWay(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := os.MkdirAll(filepath.Join(f.main, ".worktree/watch-net"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.has(f.net(1), "exists and is not a worktree")
}

func TestKick(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if hard, limited, _ := watchmap.ReadHardCPULimit(); !watchmap.HardCPULimitOK(hard, limited, watchmap.SpecDefaultCPU) {
		t.Skip("no net starts under this CPU limit")
	}
	kick := func(script string, wait int, want bool, says string) {
		t.Helper()
		f.write("zn", "#!/bin/sh\nwhile [ $# -gt 0 ]; do [ \"$1\" = --ready ] && ready=$2; shift; done\n"+script)
		if err := os.Chmod(filepath.Join(f.main, "zn"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.out.Reset()
		f.said.Reset()
		// a kick's files are named by its second and its process; the last kick's launcher may still be writing its exit
		// file after Kick returned (late on a loaded machine), so the removal is tried again until that write is done
		var rmErr error
		for try := 0; try < 100; try++ {
			if rmErr = os.RemoveAll(filepath.Join(f.main, ".cache")); rmErr == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if rmErr != nil {
			t.Fatal(rmErr)
		}
		began := time.Now()
		if got := Kick(context.Background(), f.env, KickOptions{Start: 5, Wait: wait}); got != want {
			t.Errorf("Kick = %v, want %v", got, want)
		}
		f.has(f.out.String()+f.said.String(), says)
		if time.Since(began) > 25*time.Second { // the last net sleeps 30 s
			t.Error("the kick waited past its limit")
		}
	}
	// A kick returns when the net answers or exits, so 20 s is only what a busy machine may need to start a shell.
	kick(": > \"$ready\"\n", 20, true, "watch-net: started, log at ")
	kick("echo '"+watchmap.Already+" (pid 1)'\n", 20, true, watchmap.Already+" (pid 1)\n")
	kick("echo why; exit 1\n", 20, false, "why\nwatch-net: log at ")
	kick("exit 3\n", 20, false, "the net exited (3) before it had its worktree")
	kick("sleep 30\n", 2, false, "no word from the net after 2 s")
	var killed bool
	var group int
	t.Cleanup(func() {
		if killed {
			return
		}
		if group > 1 {
			_ = proc.SignalGroup(group, syscall.SIGKILL)
			return
		}
		if ps, err := filepath.Glob(filepath.Join(f.main, ".cache/watch-net/*.pid")); err == nil {
			for _, pf := range ps {
				if raw, err := os.ReadFile(pf); err == nil {
					if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 1 {
						if g, err := syscall.Getpgid(pid); err == nil && g > 1 && g != syscall.Getpgrp() {
							_ = proc.SignalGroup(g, syscall.SIGKILL)
						}
					}
				}
			}
		}
	})
	pids, err := filepath.Glob(filepath.Join(f.main, ".cache/watch-net/*.pid"))
	if err != nil || len(pids) != 1 {
		t.Fatalf("pid files %q, %v", pids, err)
	}
	raw, err := os.ReadFile(pids[0])
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	group, err = syscall.Getpgid(pid)
	if err != nil || group <= 1 || group == syscall.Getpgrp() {
		t.Fatalf("the net runs in group %d, %v: it must not be the kicker's", group, err)
	}
	if err := proc.SignalGroup(group, syscall.SIGKILL); err != nil {
		t.Error(err)
	}
	killed = true
}

func TestKickStartsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for setting, want := range map[string]bool{"PICKMAN_WATCH_NET=off": true, "ZN_DISPATCH=1": false, "ZN_PUBLISH_BROKER=/b": false} {
		env := f.env
		env.Environ = append([]string{setting}, env.Environ...) // the first value of a name is the one read
		if got := Kick(context.Background(), env, KickOptions{}); got != want {
			t.Errorf("a kick under %s = %v", setting, got)
		}
	}
	if guardutil.IsDir(filepath.Join(f.main, ".cache")) {
		t.Error("a kick that starts nothing left files")
	}
}

func TestIsOpenDefect(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		path, status string
		want         bool
	}{{"i/d0001/d0001.md", "backlog", true}, {"i/done/d0001/d0001.md", "backlog", false}, {"i/d0001/d0001.md", "closed-a-b-c", false}} {
		if got := IsOpenDefect(c.path, "---\nstatus: "+c.status+"\n---\n"); got != c.want {
			t.Errorf("IsOpenDefect(%+v) = %v", c, got)
		}
	}
}

// TestNetDeletedSourcesAndPrune verifies d0605 parity: deleted landed sources are never written into watch files,
// and missing entries already present in a failing spec's watch file are pruned while opening suite-red.
func TestNetDeletedSourcesAndPrune(t *testing.T) {
	t.Parallel()
	t.Run("modified and deleted source writes only live source", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write("z-nile/lib/gone.luau", "")
		f.land("add gone")
		f.net(0)
		f.write("z-nile/lib/live.luau", "")
		f.git(f.main, "rm", "-q", "z-nile/lib/gone.luau")
		f.land("add live and delete gone")
		f.gate("full", 1, "FAIL tests/a.spec.luau :: it\n")
		said := f.net(0)
		f.has(said, "z-nile/tests/a.spec.luau now watches z-nile/lib/live.luau from ", "pushed main")
		if strings.Contains(said, "gone.luau") {
			t.Errorf("deleted source mentioned in output:\n%s", said)
		}
		if got := f.onMain("z-nile/tests/a.watch.txt"); got != "z-nile/lib/live.luau\nz-nile/lib/old.luau" {
			t.Errorf("watch file = %q", got)
		}
		if doc := f.onMain(".trackers/z-nile/issues/c0010/c0010.md"); !strings.Contains(doc, "z-nile/lib/live.luau") || strings.Contains(doc, "gone.luau") {
			t.Errorf("chore body = %q", doc)
		}
	})

	t.Run("deleted-only source leaves watch untouched and opens suite-red", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write("z-nile/lib/gone.luau", "")
		f.land("add gone")
		f.net(0)
		f.git(f.main, "rm", "-q", "z-nile/lib/gone.luau")
		f.land("delete gone only")
		f.gate("full", 1, "FAIL tests/a.spec.luau :: it\n")
		said := f.net(0)
		f.has(said, "captured .trackers/z-nile/issues/d0010/d0010.md (suite-red)", "the suite failed; pushed defect suite-red")
		if got := f.onMain("z-nile/tests/a.watch.txt"); got != "z-nile/lib/old.luau" {
			t.Errorf("watch file changed on deleted-only commit: %q", got)
		}
	})

	t.Run("prunes missing entry from existing watch file and opens suite-red", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.write("z-nile/tests/a.watch.txt", "z-nile/lib/old.luau\nz-nile/lib/stale.luau\n")
		f.land("seed stale watch entry")
		f.net(0)
		f.write("z-nile/lib/old.luau", "-- changed\n")
		f.land("touch old")
		f.gate("full", 1, "FAIL tests/a.spec.luau :: it\n")
		said := f.net(0)
		f.has(said, "z-nile/tests/a.spec.luau pruned missing entries from its watch file", "captured .trackers/z-nile/issues/d0010/d0010.md (suite-red)")
		if strings.Contains(said, slug) {
			t.Errorf("pruning must not file watch-miss defect:\n%s", said)
		}
		if got := f.onMain("z-nile/tests/a.watch.txt"); got != "z-nile/lib/old.luau" {
			t.Errorf("stale entry was not pruned: %q", got)
		}
	})
}

// TestBootstrapSources pins what a spec watches when the commit that added it changed no source: what it requires, or a document it names.
func TestBootstrapSources(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for rel, text := range map[string]string{
		"zn":                               "#!/bin/sh\n",
		"z-nile/tests/req.spec.luau":       "local y = require(\"./lib/y\")\n",
		"z-nile/tests/lib/y.luau":          "return 1\n",
		"z-nile/README.md":                 "",
		"z-nile/tests/tooling/b.spec.luau": "",
	} {
		f.write(rel, text)
	}
	f.land("specs")
	f.write("z-nile/tests/lit.spec.luau", "-- reads z-nile/README.md and not .trackers/x.md\n")
	f.land("the spec names a document")
	f.write("z-nile/tests/pin.spec.luau", "-- runs \"zn\" without requires or slash literals\n")
	f.land("the spec mentions a shared pin")
	f.out.Reset()
	if code := RunBootstrap(context.Background(), f.env, nil); code != 0 {
		t.Fatalf("exit %d: %s", code, f.said)
	}
	f.has(f.out.String(), "specs 5\n", "filled from path literals 1\n", "still empty 0\n")
	for rel, want := range map[string]string{"req": "z-nile/tests/lib/y.luau", "lit": "z-nile/README.md", "pin": "zn"} {
		raw, err := os.ReadFile(filepath.Join(f.main, "z-nile/tests", rel+".watch.txt"))
		if err != nil || !strings.Contains(string(raw), want) {
			t.Errorf("%s watches %q, %v", rel, raw, err)
		}
	}
}

func TestMentions(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{"z-nile/zn": true, "\"z-nile/zn\"": true, "a/z-nile/zn": false, "z-nile/zn.luau z-nile/zn": true, "z-nile/zn2": false} {
		if got := mentions(text, "z-nile/zn"); got != want {
			t.Errorf("mentions(%q) = %v", text, got)
		}
	}
}

// TestBootstrapFallsBackToGo pins c0524's second tier: a z-nile spec that nothing names a source for, in a home with no Luau source
// left, is bound to a Go source of z-nile/go, never to one of its tests.
func TestBootstrapFallsBackToGo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.git(f.main, "rm", "-q", "z-nile/lib/old.luau")
	f.write("z-nile/tests/a.watch.txt", "z-nile/check.sh\n")
	f.write("z-nile/go/a/a_test.go", "package a\n")
	f.write("z-nile/go/b/b.go", "package b\n")
	f.land("only Go")
	f.write("z-nile/tests/tooling/z.spec.luau", "return {}\n")
	f.land("a spec with no source of its own")
	f.out.Reset()
	if code := RunBootstrap(context.Background(), f.env, nil); code != 0 {
		t.Fatalf("exit %d: %s%s", code, f.out, f.said)
	}
	f.has(f.out.String(), "z-nile/tests/tooling/z.spec.luau -> z-nile/go/b/b.go", "still empty 0\n")
}

func TestSanitizeOutcomeSummary(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{"a\nb\rc|d", "a b c/d"},
		{"   \n\r  ", "post-merge check failed"},
		{"ok summary", "ok summary"},
	}
	for _, tc := range cases {
		if got := sanitizeOutcomeSummary(tc.in); got != tc.want {
			t.Errorf("sanitizeOutcomeSummary(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWatchNetRecordOutcomeGuards(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	n := &net{
		env: f.env,
		out: f.out,
		err: f.said,
		wt:  repo{dir: f.main, env: f.env.Environ},
	}

	// Qualifying commit on main.
	f.write("z-nile/go/internal/x/x.go", "package x\n")
	f.land("qual1")
	qual1 := f.git(f.main, "rev-parse", "HEAD")

	// Newer commit on main (simulating concurrent watch-passed ahead of qual1).
	f.write("z-nile/go/internal/y/y.go", "package y\n")
	f.land("qual2")
	qual2 := f.git(f.main, "rev-parse", "HEAD")

	// prevPassed newer than head must fail closed without writing outcomes.md.
	if err := n.recordOutcome(context.Background(), qual2, qual1, "d0900", "suite failed"); err != nil {
		t.Fatalf("recordOutcome newer prevPassed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.main, ".trackers/z-nile/outcomes.md")); !os.IsNotExist(err) {
		t.Fatalf("outcomes.md must not be written when prevPassed is newer than head")
	}

	// Old qualifying commit (> 30 days) must be skipped cleanly.
	oldEnv := append([]string{}, f.env.Environ...)
	oldEnv = append(oldEnv, "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z", "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z")
	f.write("z-nile/go/internal/old/old.go", "package old\n")
	cmdAdd := exec.Command(gittest.RealGit(t), "add", "-A")
	cmdAdd.Dir, cmdAdd.Env = f.main, oldEnv
	if out, err := cmdAdd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, out)
	}
	cmdCommit := exec.Command(gittest.RealGit(t), "commit", "-qm", "old qualifying")
	cmdCommit.Dir, cmdCommit.Env = f.main, oldEnv
	if out, err := cmdCommit.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v %s", err, out)
	}
	oldHead := f.git(f.main, "rev-parse", "HEAD")
	f.git(f.main, "push", "-q", "origin", "HEAD:main")
	f.git(f.main, "fetch", "-q", "origin")
	if err := n.recordOutcome(context.Background(), qual2, oldHead, "d0901", "old fail"); err != nil {
		t.Fatalf("recordOutcome old commit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.main, ".trackers/z-nile/outcomes.md")); !os.IsNotExist(err) {
		t.Fatalf("outcomes.md must not be written for qualifying commit older than 30 days")
	}

	// budgetDefect (go-suite-over-budget) writes no outcomes.md.
	if err := n.writeAndVerifyNoBudgetOutcome(context.Background(), oldHead); err != nil {
		t.Fatalf("budgetDefect check: %v", err)
	}
}

func (n *net) writeAndVerifyNoBudgetOutcome(ctx context.Context, head string) error {
	if _, err := n.write(ctx, budgetDefect("slow\n", head)); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(n.wt.dir, ".trackers/z-nile/outcomes.md")); !os.IsNotExist(err) {
		return os.ErrExist
	}
	return nil
}
