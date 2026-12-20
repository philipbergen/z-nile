package host

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/fxtree"
	"znile/internal/gitx"
)

// frontFixture is a host with `zn init` done, so its tracker is a clone of a bare tracker.
type frontFixture struct {
	*initFixture
	pusher string // pushFrom's clone of the tracker, made on its first call
}

// frontTemplate is one frontFixture built once per test binary and kept outside every test's temp folder, so each
// test copies it (a few hundred small files) instead of running the forty-odd git commands of a fresh host and init.
// base is where the template was built: the copies' git config files name base, and are rewritten to the copy's.
var frontTemplate struct {
	once sync.Once
	dir  string // holds base/
	base string // where the template was built
	err  error
}

// copyTree copies src to dst (which must not exist): a copy-on-write clone where the volume can (fxtree), else cp -Rp.
func copyTree(src, dst string) error { return fxtree.Copy(src, dst) }

// buildFrontFixture is a host after zn init, under the fixtures' process-wide HOME (TestMain),
// so it sets no variable and may run in a parallel test.
func buildFrontFixture(t *testing.T) *frontFixture {
	t.Helper()
	f := &frontFixture{initFixture: newInitFixture(t)}
	mustInit(t, f.opts())
	pack(t, f.upstream, f.fork, f.tracker, f.seed, f.host, f.tracker_())
	// the seed only made the upstream's history, and no front-door test reads the upstream or the fork (only the host and the
	// tracker): their repositories are not in the template. The host's config still names them as its remotes. They were
	// half of every copy's entries, made and removed by each of a hundred tests (c0179).
	for _, d := range []string{f.seed, f.upstream, f.fork} {
		if err := os.RemoveAll(d); err != nil {
			t.Fatal(err)
		}
	}
	// the host's remotes now name a folder that plainly is not there, so a test that reached for them fails by that name
	for _, name := range []string{"origin", "fork"} {
		run(t, f.host, "config", "remote."+name+".url", filepath.Join(filepath.Dir(f.host), "missing-in-the-front-door-template", name+".git"))
	}
	return f
}

func newFrontFixture(t *testing.T) *frontFixture {
	t.Helper()
	tp := &frontTemplate
	tp.once.Do(func() {
		f := buildFrontFixture(t)
		tp.base = f.base
		if tp.dir, tp.err = os.MkdirTemp("", "zn-front-template-"); tp.err != nil {
			return
		}
		tp.err = copyTree(f.base, filepath.Join(tp.dir, "base"))
	})
	if tp.err != nil || tp.dir == "" {
		t.Fatalf("the fixture template could not be built (%v): see the first test that built it", tp.err)
	}
	root := realTemp(t)
	base := filepath.Join(root, "base")
	if err := copyTree(filepath.Join(tp.dir, "base"), base); err != nil {
		t.Fatal(err)
	}
	// the git config files name the remotes by absolute path: point them at the copy
	rebase(t, base, tp.base, []string{"host/.trackers/.git/config", "host/.git/config"}) // not seed/.git/config: no seed in the template
	return &frontFixture{initFixture: &initFixture{
		fixture: &fixture{t: t, base: base, upstream: filepath.Join(base, "upstream.git"), fork: filepath.Join(base, "fork.git"),
			host: filepath.Join(base, "host"), seed: filepath.Join(base, "seed")},
		tracker: filepath.Join(base, "tracker.git"), home: os.Getenv("HOME"),
	}}
}

// realHome is the HOME the test binary started with (rokit's tool storage is found there); fixtureHome replaces it for
// every test, so no test reads the user's own git config, and the front-door tests can run in parallel without setting
// a variable.
var realHome = os.Getenv("HOME")

// TestMain sets the fixtures' HOME (a git identity, nothing else) and removes it and the fixture templates at the end.
func TestMain(m *testing.M) {
	if os.Getenv("ZN_HOST_SUBTEST") != "" {
		os.Exit(m.Run())
	}
	fxtree.Sweep(os.TempDir(), time.Hour) // the templates of killed runs, which never released them (c0179)
	home, err := os.MkdirTemp("", "zn-host-home-")
	if err == nil {
		home, err = filepath.EvalSymlinks(home)
	}
	if err == nil { // an identity and nothing else: this file reaches the product's own git (c0179 review F1)
		err = os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Test User\n\temail = 1+test@users.noreply.github.com\n"), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	// Strip dispatched z-nile/bin wrapper entries from PATH (as fence.stepPath does for Lune specs),
	// because host tests scrub ZN_REAL_GIT in readEnv and must invoke the real git binary.
	var keptPath []string
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(strings.TrimRight(entry, "/"))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		keptPath = append(keptPath, entry)
	}
	os.Setenv("PATH", gitx.PreferRealGitPath(strings.Join(keptPath, string(os.PathListSeparator))))
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	code := m.Run()
	os.RemoveAll(home)
	for _, d := range []string{frontTemplate.dir, fixtureTemplate.dir, fixtureGitTemplatePath} {
		if d != "" {
			fxtree.Release(d)
		}
	}
	os.Exit(code)
}

func (f *frontFixture) tracker_() string { return filepath.Join(f.host, ".trackers") }
func (f *frontFixture) standing() string {
	return filepath.Join(f.host, ".trackers", ".worktree", "zn")
}

// hostTree is every file of the host outside .trackers, its .git folder included.
func hostTree(t *testing.T, host string) map[string]string {
	t.Helper()
	all := tree(t, host)
	for k := range all {
		if k == ".trackers/" || strings.HasPrefix(k, ".trackers/") {
			delete(all, k)
		}
	}
	return all
}

func refusal(t *testing.T, err error, want TrackerReason, mention string) {
	t.Helper()
	var r *TrackerRefusal
	if !errors.As(err, &r) {
		t.Fatalf("want a TrackerRefusal %s, got %v", want, err)
	}
	if r.Reason != want {
		t.Errorf("reason %q, want %q (%v)", r.Reason, want, err)
	}
	if !strings.Contains(err.Error(), mention) {
		t.Errorf("the message %q does not name %q", err, mention)
	}
	// I: every refusal says what to do next, as its last sentence; E: it names folders by absolute paths
	if strings.TrimSpace(r.Next) == "" || !strings.HasSuffix(err.Error(), r.Next) {
		t.Errorf("the refusal %q says nothing to do next (%q)", err, r.Next)
	}
	checkAbsolute(t, err.Error())
	// N10(d): the reason is the field's, never a code word in the text the owner reads
	if strings.Contains(err.Error(), string(r.Reason)) {
		t.Errorf("the reason code %q is in the text %q", r.Reason, err)
	}
}

// A: a repository with no .trackers clone at its top has no tracker, whatever else it holds: the engine runs as before.
func TestLocateFindsNoTrackerWhereThereIsNone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if tr, err := Locate(f.host); tr != nil || err != nil {
		t.Fatalf("a plain host: %v, %v", tr, err)
	}
	// a repository like pickman: its tickets live inside it under .trackers/<project>, beside z-nile/go/cmd/zn/main.go and tracked z-nile/projects.toml
	os.MkdirAll(filepath.Join(f.host, ".trackers", "z-nile", "issues"), 0o755)
	os.MkdirAll(filepath.Join(f.host, "z-nile", "go", "cmd", "zn"), 0o755)
	os.WriteFile(filepath.Join(f.host, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644)
	os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("x"), 0o644)
	run(t, f.host, "add", "z-nile/projects.toml")
	for _, dir := range []string{f.host, filepath.Join(f.host, "z-nile"), filepath.Join(f.host, ".trackers", "z-nile", "issues")} {
		if tr, err := Locate(dir); tr != nil || err != nil {
			t.Errorf("%s: %v, %v", dir, tr, err)
		}
	}
	if tr, err := Locate(t.TempDir()); tr != nil || err != nil {
		t.Errorf("a folder outside every repository: %v, %v", tr, err)
	}
	// a linked worktree of such a repository is the same
	wt := filepath.Join(f.base, "wt")
	run(t, f.host, "worktree", "add", "-q", "--detach", wt)
	if tr, err := Locate(wt); tr != nil || err != nil {
		t.Errorf("a linked worktree of a repository with no tracker: %v, %v", tr, err)
	}
}

// A (AC3): every folder of the host, of a linked host worktree, of the tracker and of a tracker worktree resolves the
// one tracker, and the engine runs in the standing worktree unless the caller is in a tracker worktree of its own.
func TestLocateResolvesTheOneTrackerFromEveryFolder(t *testing.T) {
	t.Parallel()
	f := newFrontFixture(t)
	os.MkdirAll(filepath.Join(f.host, "src", "deep"), 0o755)
	hostWt := filepath.Join(f.base, "hostwt")
	run(t, f.host, "worktree", "add", "-q", "--detach", hostWt)
	os.MkdirAll(filepath.Join(hostWt, "sub"), 0o755)
	own := filepath.Join(f.tracker_(), ".worktree", "mine")
	run(t, f.tracker_(), "worktree", "add", "-q", "--detach", own, "refs/remotes/origin/main")
	os.MkdirAll(filepath.Join(own, "upstream"), 0o755)
	stand := f.standing()
	cases := []struct{ from, work string }{
		{f.host, stand}, {filepath.Join(f.host, "src", "deep"), stand}, {hostWt, stand}, {filepath.Join(hostWt, "sub"), stand},
		{f.tracker_(), stand}, {filepath.Join(f.tracker_(), ".trackers", "upstream"), stand},
		{own, own}, {filepath.Join(own, "upstream"), own},
	}
	for _, c := range cases {
		tr, err := Locate(c.from)
		if err != nil || tr == nil {
			t.Fatalf("%s: %v, %v", c.from, tr, err)
		}
		if tr.Host != f.host || tr.Dir != f.tracker_() || tr.Work != c.work {
			t.Errorf("%s: host %s, tracker %s, work %s; want %s, %s, %s", c.from, tr.Host, tr.Dir, tr.Work, f.host, f.tracker_(), c.work)
		}
	}
}

// A: Locate only reads: the host and the tracker are byte for byte what they were.
func TestLocateWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFrontFixture(t)
	hb, tb := hostTree(t, f.host), tree(t, f.tracker_())
	if tr, err := Locate(f.host); err != nil || tr == nil {
		t.Fatalf("%v %v", tr, err)
	}
	sameTree(t, "the host", hb, hostTree(t, f.host))
	sameTree(t, "the tracker", tb, tree(t, f.tracker_()))
}

// C: a tracker that cannot be used is refused naming the cause, and nothing changes in the host or the tracker. (Round 3,
// N4(a): a missing registry and a missing origin/main are Prepare's to judge after its fetch, in
// TestPrepareJudgesTheFetchedMain.)
func TestLocateRefusesAndChangesNothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		break_  func(t *testing.T, f *frontFixture)
		reason  TrackerReason
		mention string
	}{
		{"a folder that is not a clone", func(t *testing.T, f *frontFixture) {
			os.RemoveAll(f.tracker_())
			os.MkdirAll(f.tracker_(), 0o755)
			os.WriteFile(filepath.Join(f.tracker_(), "a"), []byte("a"), 0o644)
		}, ReasonNotClone, ".trackers"},
		{"a link", func(t *testing.T, f *frontFixture) {
			other := filepath.Join(f.base, "elsewhere")
			os.Rename(f.tracker_(), other)
			os.Symlink(other, f.tracker_())
		}, ReasonTrackerLink, "link"},
		{"an untracked file of someone else", func(t *testing.T, f *frontFixture) {
			os.WriteFile(filepath.Join(f.tracker_(), "notes.txt"), []byte("x"), 0o644)
		}, ReasonDirty, "notes.txt"},
		{"a changed tracked file", func(t *testing.T, f *frontFixture) {
			os.WriteFile(filepath.Join(f.tracker_(), "README.md"), []byte("mine\n"), 0o644)
		}, ReasonDirty, "README.md"},
		{"a host that tracks .trackers", func(t *testing.T, f *frontFixture) {
			p := filepath.Join(f.base, "blob")
			os.WriteFile(p, []byte("x"), 0o644)
			h := run(t, f.host, "hash-object", "-w", p)
			run(t, f.host, "update-index", "--add", "--cacheinfo", "100644,"+h+",.trackers/x")
		}, "", ".trackers/x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFrontFixture(t)
			c.break_(t, f)
			hb, tb := hostTree(t, f.host), tree(t, f.tracker_())
			tr, err := Locate(f.host)
			if tr != nil || err == nil {
				t.Fatalf("want a refusal, got %v, %v", tr, err)
			}
			if c.reason == "" { // CheckHost's own refusal, passed through
				var u *UnusualHost
				if !errors.As(err, &u) || u.Reason != ReasonTracked || !strings.Contains(err.Error(), c.mention) {
					t.Fatalf("want the host's tracked-zn-folder refusal, got %v", err)
				}
			} else {
				refusal(t, err, c.reason, c.mention)
			}
			sameTree(t, "the host", hb, hostTree(t, f.host))
			sameTree(t, "the tracker", tb, tree(t, f.tracker_()))
			if _, err := os.Lstat(f.standing()); err == nil {
				t.Error("a standing worktree was made")
			}
		})
	}
}

// A: Prepare makes the standing worktree at the fetched origin/main and links nothing into it (the commands are zn's
// own Go). Nothing in the host changes, and the tracker is clean afterwards.
func TestPrepareMakesTheStandingWorktree(t *testing.T) {
	t.Parallel()
	f := newFrontFixture(t)
	tr, err := Locate(f.host)
	if err != nil || tr == nil {
		t.Fatalf("%v %v", tr, err)
	}
	hostBefore := hostTree(t, f.host)
	hostSnap := snap(t, f.open())
	if _, err := tr.Prepare(); err != nil {
		t.Fatal(err)
	}
	w := f.standing()
	if got, want := run(t, w, "rev-parse", "HEAD"), run(t, f.tracker, "rev-parse", "main"); got != want {
		t.Errorf("the standing worktree is at %s, the tracker's main is %s", got, want)
	}
	if b := run(t, w, "branch", "--show-current"); b != "" {
		t.Errorf("the standing worktree is on branch %q, want detached", b)
	}
	for _, n := range []string{"engine", "lib", "vendor", "templates", "roots.luau", "affected.luau"} {
		if _, err := os.Lstat(filepath.Join(w, "z-nile", n)); err == nil {
			t.Errorf("z-nile/%s is in the standing worktree", n)
		}
	}
	for _, where := range []string{w, f.tracker_()} {
		if st := run(t, where, "status", "--porcelain"); st != "" {
			t.Errorf("tracker status in %s: %q", where, st)
		}
	}
	if st := run(t, f.host, "status", "--porcelain"); st != "" {
		t.Errorf("host status: %q", st)
	}
	sameTree(t, "the host", hostBefore, hostTree(t, f.host))
	if d := Diff(hostSnap, snap(t, f.open())); len(d) != 0 {
		t.Errorf("the host's refs or config changed: %v", d)
	}
}

// A: a second Prepare changes nothing, and a moved origin/main is followed.
func TestPrepareIsIdempotentAndFollowsTheTracker(t *testing.T) {
	t.Parallel()
	f := newFrontFixture(t)
	tr, _ := Locate(f.host)
	if tr == nil {
		t.Fatal("no tracker")
	}
	if _, err := tr.Prepare(); err != nil {
		t.Fatal(err)
	}
	before := tree(t, f.tracker_())
	steps, err := tr.Prepare()
	if err != nil || len(steps) != 0 {
		t.Fatalf("second Prepare: %v %v", steps, err)
	}
	sameTree(t, "the tracker", before, tree(t, f.tracker_()))
	// another machine pushes to the tracker
	other := filepath.Join(f.base, "other")
	run(t, f.base, "clone", "-q", f.tracker, other)
	commit(t, other, "second.txt")
	run(t, other, "push", "-q", "origin", "main")
	want := run(t, other, "rev-parse", "HEAD")
	if _, err := tr.Prepare(); err != nil {
		t.Fatal(err)
	}
	if got := run(t, f.standing(), "rev-parse", "HEAD"); got != want {
		t.Errorf("the standing worktree did not follow the tracker: %s, want %s", got, want)
	}
	if _, err := os.Stat(filepath.Join(f.standing(), "second.txt")); err != nil {
		t.Error("the new file is not in the standing worktree")
	}
	if st := run(t, f.standing(), "status", "--porcelain"); st != "" {
		t.Errorf("tracker status: %q", st)
	}
}

// A: what the engine leaves in the standing worktree (an untracked folder, an ignored cache) never stops the refresh;
// a tracked file someone changed there, or a file under z-nile/ that is not data, stops it with the cause.
func TestPrepareRefusesWhatItCannotOverwrite(t *testing.T) {
	t.Parallel()
	f := newFrontFixture(t)
	tr, _ := Locate(f.host)
	if _, err := tr.Prepare(); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(f.standing(), ".trackers", "upstream", "issues", "f0001"), 0o755)
	os.MkdirAll(filepath.Join(f.standing(), ".cache", "x"), 0o755)
	other := filepath.Join(f.base, "other")
	run(t, f.base, "clone", "-q", f.tracker, other)
	commit(t, other, "second.txt")
	run(t, other, "push", "-q", "origin", "main")
	if _, err := tr.Prepare(); err != nil {
		t.Fatalf("residue stopped the refresh: %v", err)
	}
	// a tracked file changed in the standing worktree
	readme := filepath.Join(f.standing(), "README.md")
	os.WriteFile(readme, []byte("edited\n"), 0o644)
	commit(t, other, "third.txt")
	run(t, other, "push", "-q", "origin", "main")
	_, err := tr.Prepare()
	refusal(t, err, ReasonWorktree, "README.md")
	if got := readText(t, readme); got != "edited\n" {
		t.Errorf("the edit was lost: %q", got)
	}
	os.WriteFile(readme, nil, 0o644)
	run(t, f.standing(), "checkout", "-q", "--", "README.md")
	// a file under z-nile/ that is not data: untracked, so the standing worktree is not zn's (c0524: no engine path is hidden)
	link := filepath.Join(f.standing(), "z-nile", "engine")
	os.WriteFile(link, []byte("mine"), 0o644)
	_, err = tr.Prepare()
	refusal(t, err, ReasonWorktree, "z-nile/engine")
	if got := readText(t, link); got != "mine" {
		t.Errorf("the file was replaced: %q", got)
	}
}

func TestLocateInRepoFailClosedRefusals(t *testing.T) {
	t.Parallel()
	t.Run("symlinked .trackers refused even beside z-nile engine", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, "z-nile", "go", "cmd", "zn"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("x"), 0o644)
		run(t, f.host, "add", "z-nile/projects.toml")
		target := filepath.Join(f.base, "outside")
		os.MkdirAll(target, 0o755)
		if err := os.Symlink(target, filepath.Join(f.host, ".trackers")); err != nil {
			t.Fatal(err)
		}
		_, err := Locate(f.host)
		refusal(t, err, ReasonTrackerLink, ".trackers")
	})
	t.Run("untrusted host without engine and tracked registry is refused", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers", "pickman"), 0o755)
		os.WriteFile(filepath.Join(f.host, ".trackers", "pickman", "x.md"), []byte("x"), 0o644)
		run(t, f.host, "add", ".trackers/pickman/x.md")
		_, err := Locate(f.host)
		refusal(t, err, ReasonHost, ".trackers")
	})
	t.Run("host with engine but untracked projects.toml is refused", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers", "pickman"), 0o755)
		os.MkdirAll(filepath.Join(f.host, "z-nile", "go", "cmd", "zn"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("x"), 0o644)
		_, err := Locate(f.host)
		refusal(t, err, ReasonNotClone, ".trackers")
	})
	t.Run("host with tracked projects.toml but no engine is refused", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers", "pickman"), 0o755)
		os.MkdirAll(filepath.Join(f.host, "z-nile"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("x"), 0o644)
		run(t, f.host, "add", "z-nile/projects.toml")
		_, err := Locate(f.host)
		refusal(t, err, ReasonNotClone, ".trackers")
	})
	t.Run("valid in-repo z-nile repo with .trackers returns nil", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers", "pickman"), 0o755)
		os.MkdirAll(filepath.Join(f.host, "z-nile", "go", "cmd", "zn"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("x"), 0o644)
		run(t, f.host, "add", "z-nile/projects.toml")
		tr, err := Locate(f.host)
		if err != nil || tr != nil {
			t.Fatalf("Locate(in-repo) = (%v, %v), want (nil, nil)", tr, err)
		}
	})
	t.Run("valid in-repo z-nile repo with settings.toml and next returns nil", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers", "__root__", "issues"), 0o755)
		os.MkdirAll(filepath.Join(f.host, "z-nile"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/__root__\"\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, ".trackers", "next"), []byte("issue 1 start\nraft 1 start\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\nproject = \"demo\"\ngitignore = true\n"), 0o644)
		tr, err := Locate(f.host)
		if err != nil || tr != nil {
			t.Fatalf("Locate(in-repo settings) = (%v, %v), want (nil, nil)", tr, err)
		}
	})
	// c0594, the owner's answer to Q1: a registry and a counter are enough when no settings.toml says anything.
	inRepoWithoutEngine := func(t *testing.T) *fixture {
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers", "__root__", "issues"), 0o755)
		os.MkdirAll(filepath.Join(f.host, "z-nile"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/__root__\"\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, ".trackers", "next"), []byte("issue 1 start\nraft 1 start\n"), 0o644)
		return f
	}
	t.Run("registry and next without settings.toml or engine returns nil", func(t *testing.T) {
		t.Parallel()
		f := inRepoWithoutEngine(t)
		tr, err := Locate(f.host)
		if err != nil || tr != nil {
			t.Fatalf("Locate(in-repo, no settings) = (%v, %v), want (nil, nil)", tr, err)
		}
	})
	for name, change := range map[string]func(*fixture) error{
		"no registry": func(f *fixture) error { return os.Remove(filepath.Join(f.host, "z-nile", "projects.toml")) },
		"no next":     func(f *fixture) error { return os.Remove(filepath.Join(f.host, ".trackers", "next")) },
		"a settings.toml of another mode": func(f *fixture) error {
			return os.WriteFile(filepath.Join(f.host, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"repo\"\n"), 0o644)
		},
		"a settings.toml that does not parse": func(f *fixture) error {
			return os.WriteFile(filepath.Join(f.host, "z-nile", "settings.toml"), []byte("mode in-repo\n"), 0o644)
		},
		"a settings.toml that is a folder": func(f *fixture) error {
			return os.Mkdir(filepath.Join(f.host, "z-nile", "settings.toml"), 0o755)
		},
		"a dangling settings.toml link": func(f *fixture) error {
			return os.Symlink(filepath.Join(f.base, "nothing"), filepath.Join(f.host, "z-nile", "settings.toml"))
		},
	} {
		t.Run("without an engine, "+name+" is refused", func(t *testing.T) {
			t.Parallel()
			f := inRepoWithoutEngine(t)
			if err := change(f); err != nil {
				t.Fatal(err)
			}
			_, err := Locate(f.host)
			refusal(t, err, ReasonNotClone, ".trackers")
		})
	}
	t.Run("symlinked settings.toml without engine is refused", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers"), 0o755)
		os.MkdirAll(filepath.Join(f.host, "z-nile"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/__root__\"\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, ".trackers", "next"), []byte("issue 1 start\nraft 1 start\n"), 0o644)
		outside := filepath.Join(f.base, "real-settings.toml")
		os.WriteFile(outside, []byte("[tracker]\nmode = \"in-repo\"\n"), 0o644)
		if err := os.Symlink(outside, filepath.Join(f.host, "z-nile", "settings.toml")); err != nil {
			t.Fatal(err)
		}
		_, err := Locate(f.host)
		refusal(t, err, ReasonNotClone, ".trackers")
	})
	t.Run("external .trackers/.git beside z-nile engine is not treated as in-repo", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		os.MkdirAll(filepath.Join(f.host, ".trackers", ".git"), 0o755)
		os.MkdirAll(filepath.Join(f.host, "z-nile", "go", "cmd", "zn"), 0o755)
		os.WriteFile(filepath.Join(f.host, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644)
		os.WriteFile(filepath.Join(f.host, "z-nile", "projects.toml"), []byte("x"), 0o644)
		run(t, f.host, "add", "z-nile/projects.toml")
		_, err := Locate(f.host)
		refusal(t, err, ReasonNotClone, ".trackers")
	})
}

func TestCheckDataAllowsRootCatchAll(t *testing.T) {
	t.Parallel()
	f := newFrontFixture(t)
	tr, err := openTracker(f.tracker_())
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(f.base, "other-root")
	run(t, f.base, "clone", "-q", f.tracker, other)
	issueDir := filepath.Join(other, ".trackers", "__root__", "issues", "f0001")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "f0001.md"), []byte("---\nid: f0001\nslug: root\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := "[[project]]\nname = \"app\"\nroot = \".trackers/__root__\"\n"
	if err := os.WriteFile(filepath.Join(other, "z-nile", "projects.toml"), []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, other, "add", "-A")
	run(t, other, "commit", "-q", "-m", "add root catch-all tracker item")
	run(t, other, "push", "-q", "origin", "main")
	if err := tr.FetchDefault("origin", "main"); err != nil {
		t.Fatal(err)
	}
	if err := tr.checkData("refs/remotes/origin/main", "tracker origin/main"); err != nil {
		t.Fatalf("checkData rejected .trackers/__root__ item: %v", err)
	}
	// Control: a symlink inside .trackers/__root__ is still rejected as non-data.
	if err := os.Symlink("f0001.md", filepath.Join(issueDir, "link.md")); err != nil {
		t.Fatal(err)
	}
	run(t, other, "add", "-A")
	run(t, other, "commit", "-q", "-m", "add symlink in root tracker")
	run(t, other, "push", "-q", "origin", "main")
	if err := tr.FetchDefault("origin", "main"); err != nil {
		t.Fatal(err)
	}
	if err := tr.checkData("refs/remotes/origin/main", "tracker origin/main"); err == nil {
		t.Fatal("checkData accepted symlink inside .trackers/__root__")
	}
}

func makeRecordingGitStub(t *testing.T, root, logFile string, failing bool) string {
	t.Helper()
	stubDir := filepath.Join(root, "git-stub")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realGit, err := gitx.LookGitInEnv(root, os.Environ())
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	var body string
	if failing {
		body = fmt.Sprintf("#!/bin/sh\nprintf 'GIT:%%s\\n' \"$*\" >> '%s'\nexit 99\n", logFile)
	} else {
		body = fmt.Sprintf("#!/bin/sh\nprintf 'GIT:%%s\\n' \"$*\" >> '%s'\nexec '%s' \"$@\"\n", logFile, realGit)
	}
	if err := os.WriteFile(filepath.Join(stubDir, "git"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return stubDir
}

func runHostSubprocess(t *testing.T, op, dir, stubDir string, extraEnv []string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHostSubprocessHelper$")
	env := make([]string, 0, len(os.Environ())+len(extraEnv)+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_DIR=") || strings.HasPrefix(kv, "GIT_INDEX_FILE=") || strings.HasPrefix(kv, "GIT_WORK_TREE=") || strings.HasPrefix(kv, "GIT_COMMON_DIR=") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			if stubDir != "" {
				env = append(env, "PATH="+stubDir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
				continue
			}
		}
		if strings.HasPrefix(kv, "ZN_HOST_SUBTEST=") || strings.HasPrefix(kv, "ZN_HOST_SUBDIR=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "ZN_HOST_SUBTEST="+op, "ZN_HOST_SUBDIR="+dir)
	env = append(env, extraEnv...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	// Extract the marker line written by TestHostSubprocessHelper so test framework lines do not interfere.
	for _, line := range strings.Split(string(out), "\n") {
		if res, ok := strings.CutPrefix(line, "SUBRESULT:"); ok {
			return res, err
		}
	}
	return string(out), err
}

// serial: a subprocess helper that other tests start
func TestHostSubprocessHelper(t *testing.T) {
	op := os.Getenv("ZN_HOST_SUBTEST")
	if op == "" {
		return
	}
	dir := os.Getenv("ZN_HOST_SUBDIR")
	switch op {
	case "isInRepoTracker":
		fmt.Printf("SUBRESULT:%v\n", isInRepoTracker(dir))
	case "Locate":
		tr, err := Locate(dir)
		if err != nil {
			fmt.Printf("SUBRESULT:err=%s\n", err.Error())
		} else if tr == nil {
			fmt.Printf("SUBRESULT:nil\n")
		} else {
			fmt.Printf("SUBRESULT:host=%s|dir=%s|work=%s\n", tr.Host, tr.Dir, tr.Work)
		}
	default:
		t.Fatalf("unknown op %q", op)
	}
}

func TestInRepoTrackerRefusesIndexedSymlink(t *testing.T) {
	t.Parallel()
	root := realTemp(t)
	hostDir := filepath.Join(root, "host")
	if err := os.MkdirAll(filepath.Join(hostDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(hostDir, "elsewhere"), 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, hostDir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(hostDir, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostDir, "elsewhere", "keep"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("elsewhere", filepath.Join(hostDir, ".trackers")); err != nil {
		t.Fatal(err)
	}
	run(t, hostDir, "add", "-A")
	run(t, hostDir, "commit", "-q", "-m", "seed")
	// Replace working-tree symlink with a real .trackers folder containing next.
	if err := os.Remove(filepath.Join(hostDir, ".trackers")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(hostDir, ".trackers", "z-nile", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostDir, ".trackers", "next"), []byte("issue 1 a-b-c\nraft 1 d-e-f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if isInRepoTracker(hostDir) {
		t.Fatal("isInRepoTracker returned true when index holds .trackers as 120000 symlink")
	}
	_, err := Locate(hostDir)
	if err == nil || !strings.Contains(err.Error(), "already tracks") {
		t.Fatalf("Locate on indexed symlink fixture: got %v, want \"already tracks\" refusal", err)
	}
}

func TestInRepoTrackerFallsBackOnV4AndSplitIndex(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		flag string
	}{
		{"v4 index", "--index-version=4"},
		{"split index", "--split-index"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := realTemp(t)
			repo := filepath.Join(root, "repo")
			makeSeededRepo(t, repo)
			if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "issues"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("issue 1 a-b-c\nraft 1 d-e-f\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, repo, "add", "-A")
			run(t, repo, "commit", "-q", "-m", "inrepo")
			if tc.flag == "--index-version=4" {
				run(t, repo, "update-index", "--index-version", "4")
			} else {
				run(t, repo, "update-index", "--split-index")
			}

			logFile := filepath.Join(root, "git.log")
			stubDir := makeRecordingGitStub(t, root, logFile, false)
			out, err := runHostSubprocess(t, "isInRepoTracker", repo, stubDir, nil)
			if err != nil {
				t.Fatalf("subprocess failed: %v\n%s", err, out)
			}
			if strings.TrimSpace(out) != "true" {
				t.Fatalf("isInRepoTracker(%s) = %q, want true", tc.name, out)
			}
			logged, err := os.ReadFile(logFile)
			if err != nil {
				t.Fatalf("git log missing: %v", err)
			}
			if !strings.Contains(string(logged), "ls-files") {
				t.Fatalf("%s: expected ls-files call on fallback, got:\n%s", tc.name, string(logged))
			}
		})
	}
}

func TestLocateNoGitSpawn(t *testing.T) {
	t.Parallel()
	root := realTemp(t)
	repo := filepath.Join(root, "inrepo")
	makeSeededRepo(t, repo)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("issue 1 a-b-c\nraft 1 d-e-f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, repo, "add", "-A")
	run(t, repo, "commit", "-q", "-m", "inrepo")

	logFile := filepath.Join(root, "git.log")
	stubDir := makeRecordingGitStub(t, root, logFile, true)
	for _, dir := range []string{repo, filepath.Join(repo, "z-nile"), filepath.Join(repo, ".trackers", "z-nile")} {
		out, err := runHostSubprocess(t, "Locate", dir, stubDir, nil)
		if err != nil {
			t.Fatalf("Locate(%s) failed: %v\n%s", dir, err, out)
		}
		if strings.TrimSpace(out) != "nil" {
			t.Fatalf("Locate(%s) = %q, want nil", dir, out)
		}
	}
	if b, err := os.ReadFile(logFile); err == nil && len(b) > 0 {
		t.Fatalf("Locate spawned git in in-repo checkout:\n%s", string(b))
	}
}

func TestLocateIgnoresGitEnvAndCeilingInWorktree(t *testing.T) {
	t.Parallel()
	f := newFrontFixture(t)
	hostWt := filepath.Join(f.base, "hostwt")
	run(t, f.host, "worktree", "add", "-q", "--detach", hostWt)
	sub := filepath.Join(hostWt, "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	decoy := filepath.Join(f.base, "decoy")
	makeSeededRepo(t, decoy)

	out, err := runHostSubprocess(t, "Locate", sub, "", []string{
		"GIT_CEILING_DIRECTORIES=" + hostWt,
		"GIT_DIR=" + filepath.Join(decoy, ".git"),
	})
	if err != nil {
		t.Fatalf("subprocess failed: %v\n%s", err, out)
	}
	want := fmt.Sprintf("host=%s|dir=%s|work=%s", f.host, f.tracker_(), f.standing())
	if strings.TrimSpace(out) != want {
		t.Fatalf("Locate in linked worktree with GIT_CEILING_DIRECTORIES and GIT_DIR = %q, want %q", strings.TrimSpace(out), want)
	}
}

func TestLocateInsideBareRepoRefusesReasonGit(t *testing.T) {
	t.Parallel()
	root := realTemp(t)
	inrepo := filepath.Join(root, "inrepo")
	makeSeededRepo(t, inrepo)
	if err := os.MkdirAll(filepath.Join(inrepo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(inrepo, ".trackers", "z-nile", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inrepo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inrepo, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inrepo, ".trackers", "next"), []byte("issue 1 a-b-c\nraft 1 d-e-f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, inrepo, "add", "-A")
	run(t, inrepo, "commit", "-q", "-m", "inrepo")

	bare := filepath.Join(inrepo, "bare.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, bare, "init", "-q", "--bare")

	for _, dir := range []string{bare, filepath.Join(bare, "refs")} {
		tr, err := Locate(dir)
		if tr != nil || err == nil {
			t.Fatalf("Locate(%s) = (%v, %v), want ReasonGit refusal", dir, tr, err)
		}
		var ref *TrackerRefusal
		if !errors.As(err, &ref) || ref.Reason != ReasonGit {
			t.Fatalf("Locate(%s) err = %v, want ReasonGit", dir, err)
		}
	}
}

func TestReadExactCappedRejectsConcurrentGrowth(t *testing.T) {
	t.Parallel()
	// File reports size=5 at f.Stat() time, but reader supplies 6 bytes (concurrent append).
	if b, ok := readExactCapped(strings.NewReader("123456"), 5, 64); ok || b != nil {
		t.Fatalf("readExactCapped accepted grown input: (%q, %v)", string(b), ok)
	}
	// File reports size=5 at f.Stat() time, but reader supplies 4 bytes (concurrent truncation).
	if b, ok := readExactCapped(strings.NewReader("1234"), 5, 64); ok || b != nil {
		t.Fatalf("readExactCapped accepted truncated input: (%q, %v)", string(b), ok)
	}
	// Exact size succeeds.
	if b, ok := readExactCapped(strings.NewReader("12345"), 5, 64); !ok || string(b) != "12345" {
		t.Fatalf("readExactCapped exact input = (%q, %v), want (\"12345\", true)", string(b), ok)
	}
}
