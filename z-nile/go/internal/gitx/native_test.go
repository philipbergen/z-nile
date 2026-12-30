package gitx_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/gitx"
)

// nativeShapes builds the repository shapes Native must answer as git does: refs loose and packed, symbolic refs,
// tags, remotes, linked worktrees (on a branch and detached), a subfolder, an unborn branch, an ambiguous name, a
// rewritten URL, a link to the repository, and config values git quotes and escapes.
func nativeShapes(t *testing.T) ([]string, map[string]string) {
	t.Helper()
	env := gittest.Env(t)
	rewrite := []string{"main/.git/worktrees/wt1/gitdir", "main/.git/worktrees/wt2/gitdir", "wt1/.git", "wt2/.git"}
	root := gittest.Template(t, "native-shapes", rewrite, func(tb testing.TB, dir string) { buildNativeShapes(tb, dir, gittest.Env(tb)) })
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	return env, map[string]string{
		"main": filepath.Join(base, "main"), "sub": filepath.Join(base, "main", "d"), "wt1": filepath.Join(base, "wt1"),
		"wt2": filepath.Join(base, "wt2"), "unborn": filepath.Join(base, "unborn"), "detached": filepath.Join(base, "detached"),
		"ambiguous": filepath.Join(base, "ambiguous"), "rewritten": filepath.Join(base, "rewritten"), "link": filepath.Join(base, "link"),
		"v4": filepath.Join(base, "v4"), "packed": filepath.Join(base, "packed"),
	}
}

// buildNativeShapes builds the shapes under base (once per test binary, through gittest.Template).
func buildNativeShapes(t testing.TB, base string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	g := func(dir string, args ...string) string { return gittest.Run(t, dir, env, args...) }
	write := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	main := filepath.Join(base, "main")
	g(base, "init", "-q", "-b", "main", main)
	write(filepath.Join(main, "a.txt"), "a\n")
	write(filepath.Join(main, "d", "b.txt"), "b\n")
	g(main, "add", "-A")
	g(main, "commit", "-q", "-m", "one")
	g(main, "tag", "-a", "-m", "v1", "v1")
	g(main, "tag", "lw")
	g(main, "branch", "feature")
	g(main, "update-ref", "refs/zn/state/x", "HEAD")
	g(main, "remote", "add", "origin", "https://example.invalid/a.git")
	g(main, "remote", "add", "upstream", "https://example.invalid/up.git")
	g(main, "config", "remote.upstream.pushurl", "ssh://example.invalid/up.git")
	g(main, "update-ref", "refs/remotes/origin/main", "HEAD")
	g(main, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	g(main, "pack-refs", "--all")
	write(filepath.Join(main, "c.txt"), "c\n")
	for _, name := range []string{".Cache/k", ".trackers/z/x.md", "s p.txt", "q\"x.txt", "\u00e9.txt", "d/e/f.txt", "dd.txt"} {
		write(filepath.Join(main, name), name+"\n")
	}
	g(main, "add", "-A")
	g(main, "commit", "-q", "-m", "two")
	g(main, "update-ref", "refs/zn/state/y", "HEAD")
	g(main, "update-ref", "refs/zn-dispatch/run-1/main", "HEAD")
	g(main, "update-ref", "refs/zn-dispatch/run-2/main", "HEAD~1")
	g(main, "config", "user.name", "A Name")
	g(main, "config", "core.ignorecase", "true")
	cfg, err := os.ReadFile(filepath.Join(main, ".git", "config"))
	if err != nil {
		t.Fatal(err)
	}
	extra := "[zz]\n\tq = \"a b\" # c\n\tflag\n\tesc = a\\tb ; d\n\tempty =\n\tyes = on\n[zz \"Sub Sec\"]\n\tkey = v\n[ZZ.Dotted]\n\tKey = w\n"
	write(filepath.Join(main, ".git", "config"), string(cfg)+extra)

	wt1 := filepath.Join(base, "wt1")
	g(main, "worktree", "add", "-q", "-b", "wtb", wt1)
	wt2 := filepath.Join(base, "wt2")
	g(main, "worktree", "add", "-q", "--detach", wt2)

	unborn := filepath.Join(base, "unborn")
	g(base, "init", "-q", "-b", "trunk", unborn)

	detached := filepath.Join(base, "detached")
	g(base, "init", "-q", "-b", "main", detached)
	g(detached, "commit", "-q", "--allow-empty", "-m", "one")
	g(detached, "checkout", "-q", "--detach")

	ambiguous := filepath.Join(base, "ambiguous")
	g(base, "init", "-q", "-b", "main", ambiguous)
	g(ambiguous, "commit", "-q", "--allow-empty", "-m", "one")
	g(ambiguous, "tag", "main")

	rewritten := filepath.Join(base, "rewritten")
	g(base, "init", "-q", "-b", "main", rewritten)
	g(rewritten, "remote", "add", "origin", "https://example.invalid/a.git")
	g(rewritten, "config", "url.https://mirror.invalid/.insteadOf", "https://example.invalid/")

	v4 := filepath.Join(base, "v4") // an index of version 4, whose paths share their prefixes
	g(base, "init", "-q", "-b", "main", v4)
	for _, name := range []string{"aa/bb/c1.txt", "aa/bb/c2.txt", "aa/bc.txt", "ab.txt", ".cache/x", "z.txt"} {
		write(filepath.Join(v4, name), name+"\n")
	}
	g(v4, "add", "-A")
	g(v4, "update-index", "--index-version", "4")
	g(v4, "commit", "-q", "-m", "one")

	packed := filepath.Join(base, "packed") // every object in a pack, a tag of a tag among them
	g(base, "init", "-q", "-b", "main", packed)
	write(filepath.Join(packed, "p.txt"), "p\n")
	g(packed, "add", "-A")
	g(packed, "commit", "-q", "-m", "one")
	g(packed, "tag", "-a", "-m", "v1", "v1")
	g(packed, "tag", "-a", "-m", "v2", "v2", "v1")
	g(packed, "tag", "-a", "-m", "tree", "treetag", "HEAD^{tree}")
	g(packed, "repack", "-a", "-d", "-q")
	g(packed, "prune-packed")

	if err := os.Symlink("main", filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
}

// nativeQueries are the forms Native serves, and their neighbours it must leave to git.
var nativeQueries = []string{
	"rev-parse --show-toplevel", "rev-parse --absolute-git-dir", "rev-parse --path-format=absolute --show-toplevel",
	"rev-parse --path-format=absolute --git-common-dir", "rev-parse --path-format=absolute --git-dir",
	"rev-parse --path-format=absolute --show-toplevel --git-common-dir", "rev-parse --is-bare-repository",
	"rev-parse --is-inside-work-tree", "rev-parse --is-shallow-repository", "rev-parse --show-superproject-working-tree",
	"rev-parse --git-dir", "rev-parse --show-prefix",
	"rev-parse HEAD", "rev-parse --verify HEAD", "rev-parse --verify --quiet HEAD", "rev-parse -q --verify HEAD",
	"rev-parse --verify --quiet refs/zn/state/x", "rev-parse --verify --quiet refs/zn/state/y",
	"rev-parse --verify --quiet refs/zn/state/missing", "rev-parse --verify -q refs/zn/state",
	"rev-parse main", "rev-parse --verify -q main", "rev-parse origin/main", "rev-parse --verify -q origin",
	"rev-parse --verify -q v1", "rev-parse --verify -q lw", "rev-parse --verify -q feature", "rev-parse --verify -q wtb",
	"rev-parse --verify -q refs/remotes/origin/HEAD", "rev-parse --verify -q MERGE_HEAD",
	"rev-parse -q --verify CHERRY_PICK_HEAD", "rev-parse --verify -q nothere", "rev-parse nothere",
	"rev-parse --verify --quiet main^{commit}", "rev-parse --verify -q refs/zn-dispatch/run-1/main",
	"rev-parse --abbrev-ref HEAD", "branch --show-current", "symbolic-ref HEAD", "symbolic-ref -q HEAD",
	"symbolic-ref --short HEAD", "worktree list --porcelain", "worktree list",
	"show-ref --verify -q refs/zn/state/x", "show-ref --verify --quiet refs/zn/state/nope",
	"show-ref --verify refs/heads/main", "show-ref --verify -q refs/remotes/origin/HEAD",
	"for-each-ref --format=%(refname) refs/zn-dispatch/", "for-each-ref --format=%(refname) %(objectname) refs/zn",
	"for-each-ref --format=%(refname) refs/heads refs/remotes/", "for-each-ref --format=%(refname:short) refs/heads",
	"config --get user.name", "config --get core.ignorecase", "config --bool --get core.ignorecase",
	"config --type=bool --get zz.yes", "config --get zz.q", "config --get zz.esc", "config --get zz.empty",
	"config --get zz.flag", "config --get zz.Sub Sec.key", "config --get zz.sub sec.key", "config --get zz.dotted.key",
	"config --get remote.origin.url", "config --get nothere.key", "config --local --list -z", "config --list",
	"config --local --list", "config -l -z", "config --get-regexp ^(remote\\.origin\\.|url\\.)",
	"config --get-regexp ^zz", "config --get-regexp ^nothere", "remote", "remote get-url origin",
	"remote get-url --push upstream", "remote get-url --push origin", "remote get-url nothere",
	"ls-remote --get-url origin", "ls-remote --get-url upstream",
	"-c core.fsmonitor=false -c core.hooksPath=/dev/null rev-parse --show-toplevel",
	"-c core.fsmonitor=false rev-parse --verify --quiet refs/zn/state/x", "-c core.worktree=/x rev-parse --show-toplevel",
	"-c user.name=x config --get user.name", "-c core.fsmonitor=false config --local --list -z",
	"-c core.fsmonitor=false -c gc.auto=0 config --list", "-c core.hooksPath=/dev/null config --bool --get core.ignorecase",
	"-c core.fsmonitor=false remote get-url --all origin", "-c gc.auto=0 remote", "-c user.name=y config --get user.name",
	"-c user.email config --list",
	"check-ref-format refs/heads/main", "check-ref-format refs/heads/a..b", "check-ref-format main",
	"check-ref-format refs/heads/x.lock", "check-ref-format refs/heads/.x", "check-ref-format refs/heads/a@{b",
	"check-ref-format refs/heads/a~b", "check-ref-format refs/zn/state/x",
	"remote get-url --all origin", "remote get-url --push --all upstream", "ls-remote --get-url nothere",
	"config --local --list --includes --show-origin -z", "config --local --list --show-origin -z",
	"config --local --type=bool --get extensions.worktreeconfig",
	"for-each-ref --format=%(refname)%00%(objectname)%00%(symref)",
	"for-each-ref --format=%(refname)%00%(symref) refs/remotes/",
}

// nativeCore are the queries every shape but main is asked (main is asked them all): location, HEAD, the worktree
// list, the local config and remotes, a ref listing, and a query under host's read pins.
var nativeCore = []string{
	"rev-parse --show-toplevel", "rev-parse --absolute-git-dir", "rev-parse --path-format=absolute --show-toplevel --git-common-dir",
	"rev-parse --is-bare-repository", "rev-parse --show-superproject-working-tree", "rev-parse HEAD",
	"rev-parse --verify --quiet HEAD", "rev-parse --verify -q main", "rev-parse --abbrev-ref HEAD", "branch --show-current",
	"symbolic-ref -q HEAD", "worktree list --porcelain", "config --local --list --includes --show-origin -z",
	"remote get-url origin", "ls-remote --get-url origin", "for-each-ref --format=%(refname)%00%(objectname)%00%(symref)",
	"-c core.fsmonitor=false -c core.hooksPath=/dev/null rev-parse --show-toplevel",
}

// nativePeels are the peels of a ref to its commit, through tags, asked of the shapes that hold tags or packs.
var nativePeels = []string{
	"rev-parse --verify -q main^{commit}", "rev-parse --verify main^{commit}", "rev-parse --verify HEAD^{commit}",
	"rev-parse --verify -q v1^{commit}", "rev-parse --verify -q v2^{commit}", "rev-parse --verify -q lw^{commit}",
	"rev-parse --verify -q treetag^{commit}", "rev-parse --verify -q nothere^{commit}", "rev-parse --verify nothere^{commit}",
	"rev-parse --verify --quiet refs/remotes/origin/main^{commit}", "rev-parse --verify --quiet refs/zn/state/x^{commit}",
}

// nativeIndex are the ls-files queries, asked of the shapes whose index differs (or that have none to read).
var nativeIndex = []string{
	"ls-files", "ls-files -z", "ls-files -c -z -- .", "ls-files -s", "ls-files --stage -- d", "ls-files -z -- d",
	"ls-files -z -- :(icase,literal).trackers :(icase,literal).worktree :(icase,literal).cache",
	"ls-files -z -- :(literal).trackers :(literal).worktree :(literal).cache", "ls-files -z -- :(literal).Cache",
	"ls-files -z -- d/b.txt", "ls-files -z -- D", "ls-files -z -- :(icase,literal)D", "ls-files -- d/", "ls-files -z -- d/e",
	"ls-files -z -- aa", "ls-files -z -- aa/bb", "ls-files -z -- *.txt", "ls-files --others", "ls-files -z -- d dd.txt",
	"ls-tree -r HEAD", "ls-tree -r --full-tree HEAD", "ls-tree -r --full-tree -z HEAD", "ls-tree -r --full-tree --name-only -z HEAD",
	"ls-tree -r --name-only --full-tree HEAD -- d/ .trackers/", "ls-tree -r --name-only --full-tree main -- .trackers/z/ d",
	"ls-tree -r --full-tree HEAD -- d/e", "ls-tree -r --full-tree HEAD -- d/b.txt/", "ls-tree -r --full-tree HEAD -- d/b.txt",
	"ls-tree -r --full-tree HEAD -- nothere", "ls-tree -r --full-tree HEAD~1", "ls-tree -r --full-tree -z v1",
	"ls-tree -r --full-tree HEAD -- dd", "ls-tree -r --full-tree -z HEAD^{tree}", "ls-tree --full-tree HEAD",
	"ls-tree -r --name-status --full-tree HEAD -- d", "ls-tree -r --full-tree nothere", "ls-tree -r --full-tree -z HEAD -- d/ d/e/",
	"ls-tree -r --full-tree -z HEAD:d", "ls-tree -r -z --full-tree refs/zn/state/x -- .", "ls-tree -r -z --full-tree HEAD -- *.txt",
}

// nativeLocation are the discovery queries a ceiling can change.
var nativeLocation = []string{
	"rev-parse --show-toplevel", "rev-parse --absolute-git-dir", "rev-parse --path-format=absolute --show-toplevel --git-common-dir",
	"rev-parse --show-superproject-working-tree", "worktree list --porcelain", "rev-parse --verify -q main",
}

// nativeQueriesFor are the queries a shape is asked: main all of them; a ceiling the discovery queries; a system-file
// environment the config and remote reads; the others the core, with the index and peel queries where they differ.
func nativeQueriesFor(name string) []string {
	switch {
	case name == "main":
		return slices.Concat(nativeQueries, nativeCore, nativeIndex, nativePeels)
	case strings.Contains(name, "ceiling"):
		return nativeLocation
	case strings.Contains(name, "system"), strings.Contains(name, "config pairs"):
		var qs []string
		for _, q := range nativeQueries {
			if strings.Contains(q, "config ") || strings.Contains(q, "remote") {
				qs = append(qs, q)
			}
		}
		return qs
	}
	qs := slices.Clone(nativeCore)
	switch name {
	case "sub", "wt1", "v4", "nowhere":
		qs = append(qs, nativeIndex...)
	}
	switch name {
	case "wt1", "packed", "nowhere", "detached":
		qs = append(qs, nativePeels...)
	}
	return qs
}

// splitQuery splits a query at spaces, keeping "zz.Sub Sec.key" and "%(refname) %(objectname)" whole.
func splitQuery(q string) []string {
	for _, whole := range []string{"zz.Sub Sec.key", "zz.sub sec.key", "--format=%(refname) %(objectname)"} {
		if strings.Contains(q, whole) {
			parts := strings.SplitN(q, whole, 2)
			out := strings.Fields(parts[0])
			out = append(out, whole)
			return append(out, strings.Fields(parts[1])...)
		}
	}
	return strings.Fields(q)
}

// Native answers every query of its table exactly as a fresh git does (stdout, stderr and exit status), and answers
// nothing it cannot be sure of.
func TestNativeAnswersAsGitDoes(t *testing.T) {
	t.Parallel()
	env, dirs := nativeShapes(t)
	real := gittest.RealGit(t)
	base := filepath.Dir(dirs["main"])
	type shape struct {
		name, dir string
		env       []string
	}
	var shapes []shape
	for name, dir := range dirs {
		shapes = append(shapes, shape{name, dir, env})
	}
	for label, ceiling := range map[string]string{
		" (ceiling above)":             filepath.Dir(base) + ":/nowhere",
		" (ceiling at the parent)":     base,
		" (ceiling at the repository)": dirs["main"],
	} {
		for _, name := range []string{"main", "wt1"} {
			shapes = append(shapes, shape{name + label, dirs[name], append(append([]string{}, env...), "GIT_CEILING_DIRECTORIES="+ceiling)})
		}
	}
	shapes = append(shapes, shape{"main (config pairs in the environment)", dirs["main"], append(append([]string{}, env...),
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=user.name", "GIT_CONFIG_VALUE_0=from-env", "GIT_CONFIG_KEY_1=credential.helper",
		"GIT_CONFIG_VALUE_1=")})
	// git's build reads its own config files (Apple's git its share/git-core/gitconfig) unless GIT_CONFIG_NOSYSTEM is
	// set, even when GIT_CONFIG_SYSTEM names another file or none
	nowhere := t.TempDir() // in no repository, when the temporary folder is in none
	// Set a ceiling at nowhere's parent so git stops on the same filesystem even when TMPDIR is on a separate volume (e.g. /Volumes/zn-scratch).
	nowhereEnv := append(append([]string{}, env...), "GIT_CEILING_DIRECTORIES="+filepath.Dir(nowhere))
	shapes = append(shapes, shape{"nowhere", nowhere, nowhereEnv})
	probe := exec.Command(real, "rev-parse", "--git-dir")
	probe.Dir, probe.Env = nowhere, nowhereEnv
	inNone := probe.Run() != nil
	var bare []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GIT_CONFIG_SYSTEM=") && !strings.HasPrefix(kv, "GIT_CONFIG_NOSYSTEM=") {
			bare = append(bare, kv)
		}
	}
	shapes = append(shapes, shape{"main (the build's system file)", dirs["main"], bare},
		shape{"main (system file none, not NOSYSTEM)", dirs["main"], append(append([]string{}, bare...), "GIT_CONFIG_SYSTEM="+os.DevNull)})
	var mu sync.Mutex
	answered := map[string]int{}
	// serial: waits for its parallel shape subtests, so the counts below see every answer
	t.Run("shapes", func(t *testing.T) {
		for _, sh := range shapes {
			sh := sh
			t.Run(sh.name, func(t *testing.T) {
				t.Parallel()
				for _, q := range append(nativeQueriesFor(sh.name), "ls-remote --get-url "+sh.dir) {
					args := splitQuery(q)
					out, errOut, code, err, ok := gitx.Native(sh.dir, sh.env, args)
					if !ok {
						continue
					}
					mu.Lock()
					answered[sh.name]++
					mu.Unlock()
					cmd := exec.Command(real, args...)
					cmd.Dir, cmd.Env = sh.dir, sh.env
					var so, se bytes.Buffer
					cmd.Stdout, cmd.Stderr = &so, &se
					runErr := cmd.Run()
					wantCode := 0
					var ee *exec.ExitError
					if errors.As(runErr, &ee) {
						wantCode = ee.ExitCode()
					} else if runErr != nil {
						t.Fatalf("git %s: %v", q, runErr)
					}
					if out != so.String() || errOut != se.String() || code != wantCode {
						t.Errorf("git %s: Native gave %q %q exit %d; git gives %q %q exit %d", q, out, errOut, code,
							so.String(), se.String(), wantCode)
					}
					if (err == nil) != (wantCode == 0) {
						t.Errorf("git %s: Native's error %v for exit %d", q, err, code)
					}
					if errors.As(err, &ee) && ee.ExitCode() != code {
						t.Errorf("git %s: Native's error says exit %d, its code %d", q, ee.ExitCode(), code)
					}
				}
			})
		}
	})
	// What Native must answer by itself (the measured hot forms), per shape.
	for name, least := range map[string]int{"main": 80, "main (the build's system file)": 30, "main (system file none, not NOSYSTEM)": 30, "sub": 14, "wt1": 14, "wt2": 12, "unborn": 6, "detached": 10, "link": 14, "v4": 20, "packed": 20} {
		if answered[name] < least {
			t.Errorf("%s: Native answered %d queries; want at least %d", name, answered[name], least)
		}
	}
	for _, shape := range []string{"main", "packed"} { // a loose tag of a commit, and a packed tag of a tag
		for _, q := range []string{"rev-parse --verify -q v1^{commit}", "rev-parse --verify -q nothere^{commit}"} {
			if _, _, _, _, ok := gitx.Native(dirs[shape], env, splitQuery(q)); !ok {
				t.Errorf("%s: Native left %q to git", shape, q)
			}
		}
	}
	for _, q := range []string{"ls-tree -r --full-tree -z HEAD", "ls-tree -r --name-only --full-tree HEAD -- d/ .trackers/",
		"ls-tree -r --full-tree HEAD -- nothere"} { // the measured listings of a commit's tree
		if _, _, _, _, ok := gitx.Native(dirs["main"], env, splitQuery(q)); !ok {
			t.Errorf("main: Native left %q to git", q)
		}
	}
	if _, _, _, _, ok := gitx.Native(dirs["packed"], env, splitQuery("rev-parse --verify -q v2^{commit}")); !ok {
		t.Error("packed: Native left a packed tag of a tag to git")
	}
	if inNone && answered["nowhere"] < 15 {
		t.Errorf("nowhere: Native answered %d queries outside any repository; want at least 15", answered["nowhere"])
	}
	for _, q := range []string{"rev-parse --verify -q main", "rev-parse --verify -q MERGE_HEAD", "config --get remote.origin.url"} {
		if _, _, _, _, ok := gitx.Native(dirs["ambiguous"], env, splitQuery(q)); ok && q == "rev-parse --verify -q main" {
			t.Errorf("ambiguous: Native answered %q, which git warns about", q)
		}
	}
	if _, _, _, _, ok := gitx.Native(dirs["rewritten"], env, splitQuery("remote get-url origin")); ok {
		t.Error("rewritten: Native answered a URL that url.<base>.insteadOf rewrites")
	}
}

// Native leaves every query to a stand-in git a test puts on PATH, to an environment that moves the repository, and
// to a folder outside any repository.
func TestNativeLeavesItToGit(t *testing.T) {
	t.Parallel()
	env, dirs := nativeShapes(t)
	q := []string{"rev-parse", "--show-toplevel"}
	if _, _, _, _, ok := gitx.Native(dirs["main"], env, q); !ok {
		t.Fatal("Native did not answer the plain query")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nexec "+gittest.RealGit(t)+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	withStub := append(append([]string{}, env...), "PATH="+bin+":/usr/bin:/bin")
	for what, e := range map[string][]string{
		"a stand-in git":          withStub,
		"GIT_DIR":                 append(append([]string{}, env...), "GIT_DIR="+filepath.Join(dirs["main"], ".git")),
		"GIT_CEILING_DIRECTORIES": append(append([]string{}, env...), "GIT_CEILING_DIRECTORIES=/"),
		"GIT_TRACE":               append(append([]string{}, env...), "GIT_TRACE=1"),
	} {
		if _, _, _, _, ok := gitx.Native(dirs["main"], e, q); ok {
			t.Errorf("Native answered under %s", what)
		}
	}
	// outside any repository it answers only git's own refusal, and leaves a listing git still makes there to git
	outside := t.TempDir()
	probe := exec.Command(gittest.RealGit(t), "rev-parse", "--git-dir")
	probe.Dir, probe.Env = outside, env
	if probe.Run() != nil {
		if _, errOut, code, _, ok := gitx.Native(outside, env, q); ok && (code != 128 || !strings.HasPrefix(errOut, "fatal: not a git repository")) {
			t.Errorf("Native answered outside a repository: exit %d %q", code, errOut)
		}
		for _, other := range [][]string{{"config", "--get", "user.name"}, {"ls-remote", "--get-url", "origin"}, {"rev-parse", "--show-toplevel", "-h"}} {
			if _, _, _, _, ok := gitx.Native(outside, env, other); ok {
				t.Errorf("Native answered %v outside a repository", other)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dirs["detached"], ".git", "HEAD"), []byte("garbage\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, ok := gitx.Native(dirs["detached"], env, q); ok {
		t.Error("Native answered in a repository whose HEAD git does not accept")
	}
	if _, _, _, _, ok := gitx.Native(filepath.Join(dirs["main"], ".git"), env, q); ok {
		t.Error("Native answered inside the git directory")
	}
}

// Behind the z-nile git wrapper (first on a dispatched PATH), Native answers as ZN_REAL_GIT, the git the wrapper runs a
// read as at once, and leaves to the wrapper what it sends to zn wrap (a -c) and any wrapper without a real git.
func TestNativeSeesThroughTheGitWrapper(t *testing.T) {
	t.Parallel()
	shared, dirs := nativeShapes(t)
	var env []string
	for _, kv := range shared {
		if !strings.HasPrefix(kv, "ZN_REAL_GIT=") { // a dispatched session's own
			env = append(env, kv)
		}
	}
	// affected: z-nile/bin/git
	wrapper, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "git"))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "z-nile", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "git"), wrapper, 0o755); err != nil {
		t.Fatal(err)
	}
	real := gittest.RealGit(t)
	wrapped := append(append([]string{}, env...), "PATH="+bin+":/usr/bin:/bin", "ZN_REAL_GIT="+real)
	q := []string{"rev-parse", "--show-toplevel"}
	out, _, code, _, ok := gitx.Native(dirs["main"], wrapped, q)
	if !ok || code != 0 {
		t.Fatalf("Native did not answer behind the wrapper (ok %v, exit %d)", ok, code)
	}
	cmd := exec.Command(filepath.Join(bin, "git"), q...)
	cmd.Dir, cmd.Env = dirs["main"], wrapped
	want, err := cmd.Output()
	if err != nil || out != string(want) {
		t.Errorf("Native said %q behind the wrapper; the wrapper says %q (%v)", out, want, err)
	}
	for what, c := range map[string]struct {
		env  []string
		args []string
	}{
		"a -c pair, which the wrapper sends to zn wrap":         {wrapped, append([]string{"-c", "user.name=x"}, q...)},
		"switch, which the wrapper sends to zn wrap":            {wrapped, []string{"switch", "main"}},
		"checkout-index, which the wrapper sends to zn wrap":    {wrapped, []string{"checkout-index", "-f", "a"}},
		"--work-tree, which the wrapper sends to zn wrap":       {wrapped, append([]string{"--work-tree", dirs["main"]}, q...)},
		"GIT_WORK_TREE set, which the wrapper sends to zn wrap": {append(append([]string{}, wrapped...), "GIT_WORK_TREE="+dirs["main"]), q},
		"no ZN_REAL_GIT":                 {append(append([]string{}, env...), "PATH="+bin+":/usr/bin:/bin"), q},
		"a ZN_REAL_GIT that is a script": {append(append([]string{}, env...), "PATH="+bin+":/usr/bin:/bin", "ZN_REAL_GIT="+filepath.Join(bin, "git")), q},
	} {
		if _, _, _, _, ok := gitx.Native(dirs["main"], c.env, c.args); ok {
			t.Errorf("Native answered behind the wrapper with %s", what)
		}
	}
	stub := filepath.Join(t.TempDir(), "z-nile", "bin")
	if err := os.MkdirAll(stub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stub, "git"), []byte("#!/bin/sh\nexec "+real+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, ok := gitx.Native(dirs["main"], append(append([]string{}, env...), "PATH="+stub+":/usr/bin:/bin", "ZN_REAL_GIT="+real), q); ok {
		t.Error("Native answered behind a stand-in named z-nile/bin/git")
	}
}

// ReadAnswer gives git's own stdout, stderr and exit status for every read it serves, a miss included, through one
// Reader process; at a folder below the top it leaves misses to git.
func TestReadAnswerMatchesGit(t *testing.T) {
	t.Parallel()
	env, dirs := nativeShapes(t)
	main := dirs["main"]
	if err := os.WriteFile(filepath.Join(main, "u"), []byte("untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	real := gittest.RealGit(t)
	head := gittest.Run(t, main, env, "rev-parse", "HEAD")
	tree := gittest.Run(t, main, env, "rev-parse", "HEAD^{tree}")
	missing := strings.Repeat("0123456789", 4)
	queries := []string{
		"show main:a.txt", "show main:nope", "show main:u", "show main:d/nope", "show main:a.txt/x", "show v1:nope",
		"show " + tree + ":nope", "show " + head + ":nope", "show " + missing + ":a.txt", "show " + missing + ":nope",
		"show nothere:a.txt", "show refs/zn/state/nope:a.txt", "cat-file -e main:a.txt", "cat-file -e main:nope",
		"cat-file -e main:u", "cat-file -e nothere:a.txt", "cat-file -e " + missing, "cat-file -e " + missing + ":a.txt",
		"cat-file -e nothere", "cat-file -e " + head, "rev-parse --verify -q main:nope", "rev-parse --verify --quiet main:a.txt",
		"rev-parse --verify --quiet nothere^{commit}", "rev-parse --verify -q origin/nothere^{commit}",
		"rev-parse --verify -q " + missing + "^{tree}", "rev-parse --verify -q nothere:a.txt",
		"-c core.fsmonitor=false cat-file -e main:nope",
	}
	ctx, end := gitx.StartSession(context.Background())
	defer end()
	served := 0
	for _, q := range queries {
		args := strings.Fields(q)
		out, errOut, code, err, ok := gitx.ReadAnswer(ctx, main, env, args)
		if !ok {
			continue
		}
		served++
		cmd := exec.Command(real, args...)
		cmd.Dir, cmd.Env = main, env
		var so, se bytes.Buffer
		cmd.Stdout, cmd.Stderr = &so, &se
		runErr := cmd.Run()
		wantCode := 0
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			wantCode = ee.ExitCode()
		}
		if out != so.String() || errOut != se.String() || code != wantCode {
			t.Errorf("git %s: ReadAnswer gave %q %q exit %d; git gives %q %q exit %d", q, out, errOut, code, so.String(), se.String(), wantCode)
		}
		if (err == nil) != (code == 0) || (errors.As(err, &ee) && ee.ExitCode() != code) {
			t.Errorf("git %s: ReadAnswer's error %v for exit %d", q, err, code)
		}
	}
	if served < len(queries)-3 {
		t.Errorf("ReadAnswer served %d of %d reads", served, len(queries))
	}
	if _, _, _, _, ok := gitx.ReadAnswer(ctx, dirs["sub"], env, []string{"show", "main:nope"}); ok {
		t.Error("ReadAnswer served a miss below the top, where git's hint depends on the folder")
	}
	// final-review-001 F2 (a): git reads a path holding a wildcard as a pathspec (`git show 'main:a*b'` prints nothing
	// and exits 0), so such a miss is git's to answer
	for _, q := range []string{"show main:a*b", "show main:d/[x].txt", "show main:what?", `show main:a\b`, "cat-file -e main:a*b"} {
		if out, errOut, code, _, ok := gitx.ReadAnswer(ctx, main, env, strings.Fields(q)); ok {
			t.Errorf("git %s: ReadAnswer answered %q %q exit %d; a wildcard path is git's", q, out, errOut, code)
		}
	}
}

// A Reader answers from the repository's own object files what cat-file would (f0643): the same object, type, size and
// content, and the same misses, for refs, peels and paths; in a repository of loose objects it starts no process.
func TestReaderReadsObjectFilesAsCatFileDoes(t *testing.T) {
	t.Parallel()
	env, dirs := nativeShapes(t)
	revs := []string{"HEAD", "HEAD^{tree}", "HEAD^{commit}", "HEAD:", "HEAD:a.txt", "HEAD:d", "HEAD:d/b.txt", "HEAD:d/e/f.txt",
		"HEAD:nothere", "HEAD:a.txt/x", "HEAD:d/nothere", "v1", "v1^{commit}", "v1^{tree}", "v1:d/b.txt",
		"v2", "v2^{commit}", "v2:p.txt", "treetag", "treetag^{tree}", "lw^{tree}", "nothere", "nothere:a.txt", "main:p.txt",
		"refs/zn/state/x:c.txt", "refs/zn/state/x:a.txt", "aa/bb/c1.txt", "HEAD:aa/bb/c1.txt", "HEAD:aa/bb",
		"4b825dc642cb6eb9a060e54bf8d69288fbee4904", "HEAD:s p.txt", "HEAD:\u00e9.txt"}
	for _, shape := range []string{"main", "packed", "v4", "wt1"} {
		dir := dirs[shape]
		native := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: env, Files: true})
		process := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: append(append([]string{}, env...), "GIT_TRACE=0")})
		all := append([]string{}, revs...)
		if head, ok, err := process.Resolve("HEAD"); err == nil && ok {
			all = append(all, head, head+":a.txt", head+"^{tree}")
		}
		if blob, ok, err := process.Resolve("HEAD:a.txt"); err == nil && ok {
			all = append(all, blob)
		}
		for _, rev := range all {
			got, gotOK, gotErr := native.Read(rev)
			want, wantOK, wantErr := process.Read(rev)
			if (gotErr == nil) != (wantErr == nil) || gotOK != wantOK || got.OID != want.OID || got.Type != want.Type || !bytes.Equal(got.Data, want.Data) {
				t.Errorf("%s: Read(%q) = %v %v %v %q; cat-file %v %v %v %q", shape, rev, gotOK, gotErr, got.OID, got.Type, wantOK, wantErr, want.OID, want.Type)
			}
			oid, typ, size, ok, err := native.Info(rev)
			woid, wtyp, wsize, wok, werr := process.Info(rev)
			if (err == nil) != (werr == nil) || ok != wok || oid != woid || typ != wtyp || size != wsize {
				t.Errorf("%s: Info(%q) = %v %v %s %s %d; cat-file %v %v %s %s %d", shape, rev, ok, err, oid, typ, size, wok, werr, woid, wtyp, wsize)
			}
		}
		if shape == "main" && native.Starts() != 0 {
			t.Errorf("main: the Reader started %d processes for objects that lie loose", native.Starts())
		}
		if process.Starts() == 0 {
			t.Errorf("%s: the Reader under GIT_TRACE answered without git", shape)
		}
		_ = native.Close()
		_ = process.Close()
	}
}

// A fetch FetchChangesNothing calls a no-op changes no ref when git runs it, and the repeated quiet fetches of a local
// origin are called so (f0643).
func TestFetchChangesNothingIsGitsNoOp(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := func(dir string, args ...string) string { return gittest.Run(t, dir, env, args...) }
	origin, here, other := filepath.Join(base, "origin.git"), filepath.Join(base, "here"), filepath.Join(base, "other")
	g(base, "init", "-q", "--bare", "-b", "main", origin)
	g(base, "clone", "-q", origin, other)
	if err := os.WriteFile(filepath.Join(other, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g(other, "add", "-A")
	g(other, "commit", "-q", "-m", "one")
	g(other, "push", "-q", "origin", "HEAD:main", "HEAD:refs/zn/state/status")
	g(base, "clone", "-q", origin, here)
	refs := func() string {
		return g(here, "for-each-ref", "--format=%(refname) %(objectname) %(symref)") + "\n" + g(here, "rev-parse", "HEAD")
	}
	steps := []struct {
		what  string
		args  string
		want  bool
		setup func()
	}{
		{"the tracking ref is current", "fetch -q origin +refs/heads/main:refs/remotes/origin/main", true, nil},
		{"a short source name", "fetch -q origin main", true, nil},
		{"--quiet and --no-tags", "fetch --quiet --no-tags origin main", true, nil},
		{"a destination not made yet", "fetch -q " + origin + " +refs/heads/main:refs/zn-dispatch/run-1/main", false, nil},
		{"the same fetch again", "fetch -q " + origin + " +refs/heads/main:refs/zn-dispatch/run-1/main", true, nil},
		{"a state channel not fetched yet", "fetch -q --no-tags origin +refs/zn/state/status:refs/zn/remote/origin/state/status", false, nil},
		{"a state channel fetched", "fetch -q --no-tags origin +refs/zn/state/status:refs/zn/remote/origin/state/status", true, nil},
		{"not quiet", "fetch origin main", false, nil},
		{"a source origin lacks", "fetch -q origin +refs/heads/nothere:refs/remotes/origin/nothere", false, nil},
		{"the second source origin lacks", "fetch -q --no-tags origin +refs/zn/state/status:refs/zn/remote/origin/state/status refs/zn/state/spend:refs/zn/x", false, nil},
		{"a short source origin lacks", "fetch -q origin nothere", false, nil},
		{"main moved on origin", "fetch -q origin +refs/heads/main:refs/remotes/origin/main", false, func() {
			if err := os.WriteFile(filepath.Join(other, "b.txt"), []byte("b\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			g(other, "add", "-A")
			g(other, "commit", "-q", "-m", "two")
			g(other, "push", "-q", "origin", "HEAD:main")
		}},
		{"a tag git would follow", "fetch -q origin main", false, func() { g(other, "tag", "v1"); g(other, "push", "-q", "origin", "v1") }},
		{"the tag fetched", "fetch -q origin main", true, func() { g(here, "fetch", "-q", "origin", "tag", "v1") }},
		{"a new tag with --no-tags", "fetch -q --no-tags origin main", true, func() { g(other, "tag", "v2"); g(other, "push", "-q", "origin", "v2") }},
		{"prune configured", "fetch -q origin main", false, func() { g(here, "fetch", "-q", "--tags", "origin"); g(here, "config", "fetch.prune", "true") }},
	}
	for _, s := range steps {
		if s.setup != nil {
			s.setup()
		}
		args := strings.Fields(s.args)
		got := gitx.FetchChangesNothing(here, env, args)
		if got != s.want {
			t.Errorf("%s: FetchChangesNothing = %v, want %v", s.what, got, s.want)
		}
		stderr, code, answerErr, answered := gitx.FetchAnswer(here, env, args)
		if refusal := strings.Contains(s.what, "source origin lacks") && !strings.Contains(s.what, "short"); answered != (got || refusal) {
			t.Errorf("%s: FetchAnswer answered %v", s.what, answered)
		}
		before := refs()
		cmd := exec.Command(gittest.RealGit(t), args...)
		var gitErr strings.Builder
		cmd.Dir, cmd.Env, cmd.Stderr = here, env, &gitErr
		runErr := cmd.Run() // a source origin lacks fails, as it should
		if after := refs(); answered && after != before {
			t.Errorf("%s: answered without git, but git's fetch changed the refs:\n%s\n---\n%s", s.what, before, after)
		}
		if answered && (stderr != gitErr.String() || code != cmd.ProcessState.ExitCode() || (answerErr == nil) != (runErr == nil)) {
			t.Errorf("%s: FetchAnswer = %q %d %v; git %q %d %v", s.what, stderr, code, answerErr, gitErr.String(), cmd.ProcessState.ExitCode(), runErr)
		}
	}
}

// gitSays is what the real git prints and exits with for args in dir.
func gitSays(t *testing.T, dir string, env, args []string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir, cmd.Env = dir, env
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	code := 0
	var ee *exec.ExitError
	if err := cmd.Run(); errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return so.String(), se.String(), code
}

// final-review-001 F2 (b): a ref that names an object the store does not hold is a bad ref to git
// (`fatal: git show-ref: bad ref ...`, exit 128); Native answers show-ref --verify only when the object is there.
func TestNativeShowRefOfAMissingObject(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	missing := strings.Repeat("0123456789", 4)
	if err := os.MkdirAll(filepath.Join(dir, ".git", "refs", "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "zn", "broken"), []byte(missing+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"show-ref", "--verify", "refs/zn/broken"}, {"show-ref", "--verify", "--quiet", "refs/zn/broken"},
		{"show-ref", "--verify", "refs/heads/main"},
	} {
		out, errOut, code, _, ok := gitx.Native(dir, env, args)
		if !ok {
			if args[len(args)-1] == "refs/heads/main" {
				t.Error("Native left a good ref's show-ref --verify to git")
			}
			continue
		}
		wantOut, wantErr, wantCode := gitSays(t, dir, env, args)
		if out != wantOut || errOut != wantErr || code != wantCode {
			t.Errorf("git %v: Native gave %q %q exit %d; git gives %q %q exit %d", args, out, errOut, code, wantOut, wantErr, wantCode)
		}
	}
}

// final-review-001 F2 (c): the upload-pack a local fetch starts reads the caller's global file and its GIT_CONFIG_COUNT
// pairs too, so a transfer or uploadpack setting there (hideRefs) can make git refuse a fetch Native would call a
// no-op: FetchAnswer leaves the fetch to git, or answers as git does.
func TestFetchAnswerLeavesHiddenRefsToGit(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := func(dir string, args ...string) string { return gittest.Run(t, dir, env, args...) }
	origin, here := filepath.Join(base, "origin.git"), filepath.Join(base, "here")
	g(base, "init", "-q", "--bare", "-b", "main", origin)
	g(base, "clone", "-q", origin, here)
	if err := os.WriteFile(filepath.Join(here, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g(here, "add", "-A")
	g(here, "commit", "-q", "-m", "one")
	g(here, "push", "-q", "origin", "HEAD:main", "HEAD:refs/zn/a")
	g(here, "update-ref", "refs/zn/a", "HEAD")
	args := []string{"fetch", "-q", "origin", "+refs/zn/a:refs/zn/a"}
	if _, code, _, ok := gitx.FetchAnswer(here, env, args); !ok || code != 0 {
		t.Fatalf("FetchAnswer did not answer the plain no-op fetch: ok %v, exit %d", ok, code)
	}
	global := filepath.Join(base, "global.gitconfig")
	if err := os.WriteFile(global, []byte("[transfer]\n\thideRefs = refs/zn\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for what, e := range map[string][]string{
		"a global transfer.hideRefs":   append(append([]string{}, env...), "GIT_CONFIG_GLOBAL="+global),
		"a pair's uploadpack.hideRefs": append(append([]string{}, env...), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=uploadpack.hideRefs", "GIT_CONFIG_VALUE_0=refs/zn"),
	} {
		stderr, code, _, ok := gitx.FetchAnswer(here, e, args)
		if !ok {
			continue
		}
		_, wantErr, wantCode := gitSays(t, here, e, args)
		if stderr != wantErr || code != wantCode {
			t.Errorf("%s: FetchAnswer = %q exit %d; git %q exit %d", what, stderr, code, wantErr, wantCode)
		}
	}
}

// TestNativeRepoCachesAlternatesReplaceAndPackIdx verifies pack/alternates/replace caches invalidate immediately on change.
func TestNativeRepoCachesAlternatesReplaceAndPackIdx(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "original\n")
	gittest.Run(t, dir, env, "add", "a.txt")
	gittest.Run(t, dir, env, "commit", "-q", "-m", "a")
	origOID := strings.TrimSpace(gittest.Run(t, dir, env, "rev-parse", "HEAD:a.txt"))
	gittest.Run(t, dir, env, "repack", "-a", "-d", "-q")

	r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: env, Files: true})
	defer r.Close()
	obj, ok, err := r.Read(origOID)
	if !ok || err != nil || string(obj.Data) != "original\n" {
		t.Fatalf("initial packed Read = %q, %v, %v", obj.Data, ok, err)
	}
	if r.Starts() != 0 {
		t.Fatalf("expected 0 git starts for packed read, got %d", r.Starts())
	}
	// Create a replace object and verify the Reader immediately stops serving the stale cached object.
	write("b.txt", "replaced\n")
	replOID := strings.TrimSpace(gittest.Run(t, dir, env, "hash-object", "-w", "b.txt"))
	gittest.Run(t, dir, env, "replace", origOID, replOID)

	obj2, ok, err := r.Read(origOID)
	if !ok || err != nil || string(obj2.Data) != "replaced\n" {
		t.Fatalf("replaced Read = %q, %v, %v; want replaced\\n", obj2.Data, ok, err)
	}
	if r.Starts() == 0 {
		t.Fatal("expected Reader to fall back to git after refs/replace was added")
	}
}

// final-review-001 F6: a probe of the git program (`git var`, the build's own config files) that hangs ends at its
// timeout as "cannot say", and is not remembered: a later call, the git answering now, gets the answer.
func TestGitProbesEndAndAreNotRememberedWhenSlow(t *testing.T) {
	t.Parallel()
	const hang, answer = 500 * time.Millisecond, 30 * time.Second // the answering git may be slow to start under load
	bin := t.TempDir()
	git := filepath.Join(bin, "git")
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(git+".new", []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(git+".new", git); err != nil { // a new file each time, so the old one is never run half-written
			t.Fatal(err)
		}
	}
	write("exec sleep 30\n")
	env := []string{"HOME=" + bin, "PATH=/usr/bin:/bin"}
	began := time.Now()
	if _, err := gitx.GitVar(git, env, "GIT_CONFIG_GLOBAL", hang); err == nil {
		t.Error("GitVar answered from a git that hangs")
	}
	if gitx.GitBuildFilesOK(git, hang) {
		t.Error("gitBuildFiles answered from a git that hangs")
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("two probes of a hanging git took %v", took)
	}
	write(`case "$1" in
var) echo /etc/gitconfig ;;
config) printf 'file:/etc/gitconfig\000core.x=y\000' ;;
esac
`)
	if files, err := gitx.GitVar(git, env, "GIT_CONFIG_GLOBAL", answer); err != nil || len(files) != 1 || files[0] != "/etc/gitconfig" {
		t.Errorf("GitVar after the git answers: %v, %v", files, err)
	}
	if !gitx.GitBuildFilesOK(git, answer) {
		t.Error("gitBuildFiles kept the hanging git's silence")
	}
}

// TestNativeLsTreeClosesPackFiles verifies gitx.Native closes packed .idx/.pack descriptors on return.
// serial: measures process-wide /dev/fd count, so parallel tests must not open or close descriptors during measurement.
func TestNativeLsTreeClosesPackFiles(t *testing.T) {
	dir, env := readerRepo(t, "sha1")
	gittest.Run(t, dir, env, "repack", "-a", "-d", "-q")
	countFDs := func() int {
		entries, err := os.ReadDir("/dev/fd")
		if err != nil {
			t.Skipf("/dev/fd unavailable: %v", err)
		}
		return len(entries)
	}
	// Warm up once before measuring.
	if out, _, _, _, ok := gitx.Native(dir, env, []string{"ls-tree", "-r", "--name-only", "HEAD"}); !ok || out == "" {
		t.Fatalf("warm ls-tree failed: ok=%v out=%q", ok, out)
	}
	before := countFDs()
	for i := 0; i < 20; i++ {
		if out, _, _, _, ok := gitx.Native(dir, env, []string{"ls-tree", "-r", "--name-only", "HEAD"}); !ok || out == "" {
			t.Fatalf("ls-tree[%d] failed: ok=%v out=%q", i, ok, out)
		}
	}
	after := countFDs()
	if after > before+2 {
		t.Fatalf("gitx.Native leaked file descriptors: before=%d after=%d (20 iterations)", before, after)
	}
}

// TestNativeWithContextAndReadOnlyAllowlist verifies NativeWithContext parity, FetchAnswerWithContext,
// and edge cases of IsReadOnlyGitArgs including leading -c pairs, symbolic-ref, remote, and config writes.
func TestNativeWithContextAndReadOnlyAllowlist(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	ctx, end := gitx.StartSession(context.Background())
	defer end()

	wantTop := strings.TrimSpace(gittest.Run(t, dir, env, "rev-parse", "--show-toplevel"))
	out, errOut, code, err, ok := gitx.NativeWithContext(ctx, dir, env, []string{"rev-parse", "--show-toplevel"})
	if !ok || err != nil || code != 0 || errOut != "" || strings.TrimSpace(out) != wantTop {
		t.Fatalf("NativeWithContext = (%q, %q, %d, %v, %v), want %q", out, errOut, code, err, ok, wantTop)
	}
	if _, _, _, ok := gitx.FetchAnswerWithContext(ctx, dir, env, []string{"fetch", "-q", "origin"}); ok {
		t.Fatal("FetchAnswerWithContext unexpectedly answered missing origin")
	}

	roCases := [][]string{
		{"rev-parse", "--show-toplevel"},
		{"-c", "core.quotepath=false", "rev-parse", "HEAD"},
		{"symbolic-ref", "--short", "HEAD"},
		{"remote"},
		{"remote", "-v"},
		{"remote", "get-url", "origin"},
		{"worktree", "list", "--porcelain"},
		{"branch", "--show-current"},
		{"config", "--get", "user.name"},
	}
	for _, args := range roCases {
		if !gitx.IsReadOnlyGitArgs(args) {
			t.Errorf("IsReadOnlyGitArgs(%v) = false, want true", args)
		}
	}
	rwCases := [][]string{
		{},
		{"-c"},
		{"-c", "noequals", "rev-parse", "HEAD"},
		{"-c", "=emptykey", "rev-parse", "HEAD"},
		{"symbolic-ref", "HEAD", "refs/heads/main"},
		{"symbolic-ref", "--unknown", "HEAD"},
		{"remote", "add", "origin", "/tmp/x"},
		{"branch", "topic"},
		{"worktree", "add", "/tmp/wt"},
		{"config", "core.worktree", "."},
		{"fetch", "-q", "origin"},
		{"push", "origin", "main"},
		{"unknown"},
	}
	for _, args := range rwCases {
		if gitx.IsReadOnlyGitArgs(args) {
			t.Errorf("IsReadOnlyGitArgs(%v) = true, want false", args)
		}
	}
}
