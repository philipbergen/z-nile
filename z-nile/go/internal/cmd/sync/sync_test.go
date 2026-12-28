package sync

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

type site struct {
	t                  *testing.T
	main, other, short string // the main checkout, a second clone, and the short commit main moved to
	env                []string
}

func (s *site) git(dir string, args ...string) string {
	s.t.Helper()
	return gittest.Run(s.t, dir, s.env, args...)
}

func (s *site) write(path, text string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

const record = ".trackers/z-nile/issues/c0001/provenance.md"

func provenance(rows ...string) string {
	return "# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:ann | - |\n" + strings.Join(rows, "")
}

// newSite is a main checkout one commit behind its origin: there c0002 was removed and c0001's record has one more row.
func newSite(t *testing.T) *site {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, main: filepath.Join(base, "main"), other: filepath.Join(base, "other")}
	s.env = gittest.Env(t, "ZN_LIVE=off", "ZN_DISPATCH=", "ZN_FRONT_DOOR=")
	s.git(base, "init", "-q", "--bare", "-b", "main", "origin.git")
	s.git(base, "init", "-q", "-b", "main", "main")
	s.git(s.main, "remote", "add", "origin", filepath.Join(base, "origin.git"))
	s.write(s.main+"/z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	s.write(s.main+"/.gitignore", "**/prompt.md\n.cache/\n")
	for _, id := range []string{"c0001", "c0002"} {
		s.write(s.main+"/.trackers/z-nile/issues/"+id+"/"+id+".md", "---\nid: "+id+"\ntype: chore\ntitle: T\nslug: s-"+id+"\nstatus: new\ndesign: draft\n---\n")
	}
	s.write(s.main+"/"+record, provenance())
	s.git(s.main, "add", "-A")
	s.git(s.main, "commit", "-qm", "seed")
	s.git(s.main, "push", "-q", "-u", "origin", "main")
	s.git(base, "clone", "-q", "origin.git", "other")
	s.git(s.other, "rm", "-rq", ".trackers/z-nile/issues/c0002")
	s.write(s.other+"/"+record, provenance("| 2026-12-02 01:00 | unblocked | human:bob | - |\n"))
	s.git(s.other, "commit", "-qam", "main moves on")
	s.git(s.other, "push", "-q", "origin", "main")
	s.short = s.git(s.other, "rev-parse", "--short", "HEAD")
	return s
}

// run is `zn sync args` in dir with every step around git recorded; fail is what each of them returns.
func (s *site) run(dir string, fail error, args ...string) (code int, out, errOut string, steps []string) {
	s.t.Helper()
	var said, warned bytes.Buffer
	step := func(name string) error { steps = append(steps, name); return fail }
	code = RunWithOptions(context.Background(), guardutil.Env{RepoRoot: dir, Environ: s.env, Stdout: &said, Stderr: &warned}, args, Options{
		ReapAuto:         func(context.Context, guardutil.Env) { steps = append(steps, "reap") },
		BoardHTML:        func(_ context.Context, _ guardutil.Env, root string) error { return step("page " + root) },
		RefreshApprovals: func(_ context.Context, _ guardutil.Env, root string) error { return step("approvals " + root) },
		RefreshThemes:    func(_ context.Context, _ guardutil.Env, _, commit string) error { return step("themes " + commit) },
		RefreshUnits:     func(_ context.Context, _ guardutil.Env, _, commit string) error { return step("units " + commit) },
	})
	return code, said.String(), warned.String(), steps
}

func TestFetchOnly(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	before := s.git(s.main, "rev-parse", "HEAD")
	code, out, errOut, steps := s.run(s.main, nil, "--fetch")
	if code != 0 || out != "synced to "+s.short+"\n" || !slices.Equal(steps, []string{"reap"}) {
		t.Errorf("exit %d %q %q, steps %q", code, out, errOut, steps)
	}
	if s.git(s.main, "rev-parse", "HEAD") != before {
		t.Error("--fetch moved the checkout")
	}
}

func TestMainCheckout(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	left := filepath.Join(s.main, ".trackers/z-nile/issues/c0002/prompt.md")
	s.write(left, "ignored\n")
	code, out, errOut, steps := s.run(s.main, errors.New("boom\nand more"), "--sync-board")
	if code != 0 || out != "synced to "+s.short+"\n" {
		t.Fatalf("exit %d %q %q", code, out, errOut)
	}
	if want := []string{"reap", "page " + s.main, "approvals " + s.main, "themes " + s.short, "units " + s.short}; !slices.Equal(steps, want) {
		t.Errorf("steps %q, want %q", steps, want)
	}
	if s.git(s.main, "rev-parse", "--short", "HEAD") != s.short {
		t.Error("the main checkout was not fast-forwarded")
	}
	if _, err := os.Stat(filepath.Dir(left)); !os.IsNotExist(err) {
		t.Errorf("the removed ticket's folder is still there: %v", err)
	}
	for _, want := range []string{
		"warning: board: could not rebuild (boom)\n", "warning: approval facts not refreshed (boom): ", "warning: theme facts not written (boom): ", "warning: units index not written (boom): ",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("no %q in %q", want, errOut)
		}
	}
}

func TestMainCheckoutThatCannotFastForward(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.git(s.main, "commit", "-q", "--allow-empty", "-m", "of its own")
	code, out, errOut, steps := s.run(s.main, nil)
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "tracker sync: git merge --ff-only --quiet refs/remotes/origin/main: ") || len(steps) != 1 {
		t.Errorf("exit %d %q %q, steps %q", code, out, errOut, steps)
	}
}

func TestWorktree(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	tree := filepath.Join(filepath.Dir(s.main), "job")
	s.git(s.main, "worktree", "add", "-q", "-b", "job", tree)
	s.write(tree+"/"+record, provenance("| 2026-12-02 02:00 | ranked | human:cat | - |\n"))
	s.git(tree, "commit", "-qam", "a row")
	code, out, errOut, steps := s.run(tree, nil)
	if code != 0 || out != "synced to "+s.short+"\n" || len(steps) != 1 {
		t.Fatalf("exit %d %q %q, steps %q", code, out, errOut, steps)
	}
	raw, err := os.ReadFile(tree + "/" + record)
	if err != nil || !strings.Contains(string(raw), "human:bob") || !strings.Contains(string(raw), "human:cat") {
		t.Errorf("the records were not united: %v\n%s", err, raw)
	}
	if s.git(s.main, "rev-parse", "--short", "HEAD") == s.short {
		t.Error("a sync in a worktree moved the main checkout")
	}
}

func TestNoOrigin(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.git(s.main, "remote", "remove", "origin")
	code, _, errOut, _ := s.run(s.main, nil)
	if code != 1 || !strings.HasPrefix(errOut, "tracker sync: git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main: ") {
		t.Errorf("exit %d %q", code, errOut)
	}
}

// Without hooks one refresh makes the page and all the facts, and nothing in it fails the command.
func TestDefaultRefresh(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	live := filepath.Join(filepath.Dir(s.main), "live")
	s.env = append([]string{"ZN_LIVE_DIR=" + live}, slices.DeleteFunc(s.env, func(kv string) bool { return strings.HasPrefix(kv, "ZN_LIVE") })...)
	var said, warned bytes.Buffer
	run := func(opts Options) {
		t.Helper()
		opts.ReapAuto = func(context.Context, guardutil.Env) {}
		if code := RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s.main, Environ: s.env, Stdout: &said, Stderr: &warned}, []string{"--sync-board"}, opts); code != 0 {
			t.Fatalf("exit %d: %s", code, warned.String())
		}
	}
	run(Options{})
	if !strings.Contains(warned.String(), "warning: board: could not rebuild (") {
		t.Errorf("a checkout without the page's template said %q", warned.String())
	}
	warned.Reset()
	run(Options{BoardHTML: func(context.Context, guardutil.Env, string) error { return nil }})
	for _, name := range []string{"approvals.json", "themes.json", "units.json"} {
		if _, err := os.Stat(filepath.Join(live, name)); err != nil {
			t.Errorf("%s: %v (%s)", name, err, warned.String())
		}
	}
}

func TestBoardOnlySymlinkRefusedAndLockCoalesces(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	tree := filepath.Join(filepath.Dir(s.main), "wt")
	s.git(s.main, "worktree", "add", "-q", "-b", "wt", tree)
	code, _, errOut, _ := s.run(tree, nil, "--board-only")
	if code == 0 || !strings.Contains(errOut, "main checkout") {
		t.Fatalf("worktree --board-only = (%d, %q) want main checkout refusal", code, errOut)
	}

	// Symlink at .cache/sync-board.lock fails closed (O_NOFOLLOW) without writing through to target.
	cacheDir := filepath.Join(s.main, ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(filepath.Dir(s.main), "symtarget")
	if err := os.WriteFile(target, []byte("untouched\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(cacheDir, "sync-board.lock")
	if err := os.Symlink(target, lockPath); err != nil {
		t.Fatal(err)
	}
	code, _, errOut, steps := s.run(s.main, nil, "--board-only")
	if code == 0 || len(steps) != 0 {
		t.Fatalf("symlink sync-board.lock = (%d, err=%q, steps=%v) want fail with 0 refresh steps", code, errOut, steps)
	}
	_ = os.Remove(lockPath)

	// Exclusive lock held -> concurrent --board-only coalesces silently (exit 0, zero refresh steps).
	lf, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lf.Close() }()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	code, out, errOut, steps := s.run(s.main, nil, "--board-only")
	if code != 0 || out != "" || errOut != "" || len(steps) != 0 {
		t.Fatalf("locked --board-only = (%d, out=%q, err=%q, steps=%v) want coalesced noop", code, out, errOut, steps)
	}
}

func TestDetachedBoardSurvivesImmediateStarterExit(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	// affected: z-nile/projects.toml, z-nile/templates/board.html, z-nile/vendor/marked.umd.js
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// affected: z-nile/projects.toml, z-nile/templates/board.html, z-nile/vendor/marked.umd.js
	goDir := filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	top := ""
	for d := goDir; ; {
		if _, serr := os.Stat(filepath.Join(d, "z-nile", "projects.toml")); serr == nil {
			top = d
			break
		}
		parent := filepath.Dir(d)
		if parent == d {
			t.Fatalf("could not locate z-nile/projects.toml above %s", goDir)
		}
		d = parent
	}
	bin := filepath.Join(t.TempDir(), "zn")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	build.Dir = goDir
	if out, berr := build.CombinedOutput(); berr != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", berr, out)
	}
	// Seed board template and projects.toml in s.other (ahead on origin) so `zn sync` fast-forwards s.main and renders .cache/board.html.
	for _, rel := range []string{"z-nile/projects.toml", "z-nile/templates/board.html", "z-nile/vendor/marked.umd.js"} {
		body, rerr := os.ReadFile(filepath.Join(top, rel))
		if rerr != nil {
			t.Fatalf("read %s: %v", rel, rerr)
		}
		s.write(filepath.Join(s.other, rel), string(body))
	}
	s.write(filepath.Join(s.other, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n")
	s.write(filepath.Join(s.other, ".trackers", "next"), "issue = 100\nraft = 10\n")
	s.git(s.other, "add", "-A")
	s.git(s.other, "commit", "-qm", "settings and board template")
	s.git(s.other, "push", "-q", "origin", "main")
	s.git(s.main, "pull", "-q", "--ff-only", "origin", "main")
	s.write(filepath.Join(s.other, ".trackers/z-nile/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Async\nslug: async\nraft: \"\"\ndepends_on: []\n---\n\n# c0010\n")
	s.git(s.other, "add", "-A")
	s.git(s.other, "commit", "-qm", "add c0010")
	s.git(s.other, "push", "-q", "origin", "main")
	boardPath := filepath.Join(s.main, ".cache", "board.html")
	_ = os.Remove(boardPath)

	// Run default `zn sync` from a short-lived starter that exits immediately; board.html must finish cleanly
	// asynchronously after the starter exits (no exit 123 ExitStarterGone).
	starter := exec.Command(bin, "sync")
	starter.Dir = s.main
	starter.Env = append(slices.Clone(s.env), "ZN_LIVE=off")
	out, rerr := starter.CombinedOutput()
	if rerr != nil {
		t.Fatalf("detached zn sync failed: %v\n%s", rerr, out)
	}
	if !strings.Contains(string(out), "synced to ") {
		t.Fatalf("zn sync missing synced to line: %q", out)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(boardPath); err == nil && strings.Contains(string(raw), "c0010") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	probe := exec.Command(bin, "sync", "--board-only")
	probe.Dir = s.main
	probe.Env = starter.Env
	pOut, pErr := probe.CombinedOutput()
	t.Fatalf("detached zn-sync-board did not produce %s within 8s after starter exit (starter=%q; probe err=%v out=%q)", boardPath, out, pErr, pOut)
}
