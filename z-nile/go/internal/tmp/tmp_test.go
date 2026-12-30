package tmp

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"znile/internal/proc"
)

func TestNeutralizer(t *testing.T) {
	t.Parallel()
	out, err := Neutralizer([]Ancestor{
		{Path: "/a/.luaurc", Text: `{"languageMode":"strict","aliases":{"Extra":"./lib","znile":"./zn"}}`},
	})
	if err != nil {
		t.Fatalf("Neutralizer error: %v", err)
	}
	for _, want := range []string{`"languageMode": "nonstrict"`, `"extra": "./.isolated-no-such-folder"`, `"znile": "./.isolated-no-such-folder"`} {
		if !strings.Contains(out, want) {
			t.Errorf("Neutralizer missing %s in:\n%s", want, out)
		}
	}
	if _, err := Neutralizer([]Ancestor{{Path: "/a/.luaurc", Text: `{"lint":{"*":true}}`}}); err == nil || !strings.Contains(err.Error(), "lint") {
		t.Fatalf("expected unknown key refusal naming lint, got %v", err)
	}
	if _, err := Neutralizer([]Ancestor{{Path: "/a/.luaurc", Text: `{not json`}}); err == nil {
		t.Fatal("expected invalid JSON refusal")
	}
}

func TestRokitToolsAndLeaks(t *testing.T) {
	t.Parallel()
	tools, err := RokitTools("[tools]\nlune = \"lune-org/lune@0.10.5\"\n# comment\nselene = \"Kampfkarren/selene@0.28.0\"\n[other]\nfoo = \"bar\"\n")
	if err != nil {
		t.Fatalf("RokitTools error: %v", err)
	}
	if !slices.Equal(tools, []string{"lune", "selene"}) {
		t.Fatalf("got %v", tools)
	}
	leaks, err := RokitLeaks(
		[]Ancestor{{Path: "/a/rokit.toml", Text: "[tools]\nlune = \"a\"\nselene = \"b\"\n"}},
		[]Ancestor{{Path: "/b/rokit.toml", Text: "[tools]\nlune = \"a\"\n"}},
	)
	if err != nil {
		t.Fatalf("RokitLeaks error: %v", err)
	}
	if !slices.Equal(leaks, []string{"selene"}) {
		t.Fatalf("got leaks %v, want [selene]", leaks)
	}
}

func TestIsStaleAndParseOwner(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		e    Entry
		occ  bool
		want bool
	}{
		{"unowned young", Entry{Name: "a.1", Newest: now.Add(-23 * time.Hour)}, false, false},
		{"unowned old", Entry{Name: "a.1", Newest: now.Add(-25 * time.Hour)}, false, true},
		{"owned dead young", Entry{Name: "a.1", Owner: "99", OwnerAlive: false, Newest: now.Add(-30 * time.Minute)}, false, false},
		{"owned dead old", Entry{Name: "a.1", Owner: "99", OwnerAlive: false, Newest: now.Add(-2 * time.Hour)}, false, true},
		{"owned alive old", Entry{Name: "a.1", Owner: "99", OwnerAlive: true, Newest: now.Add(-48 * time.Hour)}, false, false},
		{"occupied", Entry{Name: "a.1", Newest: now.Add(-48 * time.Hour)}, true, false},
		{"link", Entry{Name: "a.1", Link: true, Newest: now.Add(-48 * time.Hour)}, false, false},
		{"dotfile", Entry{Name: ".luaurc", Newest: now.Add(-48 * time.Hour)}, false, false},
	}
	for _, tc := range cases {
		if got := IsStale(tc.e, now, tc.occ); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if pid, start, ok := ParseOwner("1234\t1700.5\n"); !ok || pid != 1234 || start != "1700.5" {
		t.Fatalf("ParseOwner tab failed: %d %q %v", pid, start, ok)
	}
	if pid, start, ok := ParseOwner("5678 boot:99\n"); !ok || pid != 5678 || start != "boot:99" {
		t.Fatalf("ParseOwner space failed: %d %q %v", pid, start, ok)
	}
	if _, _, ok := ParseOwner("bad"); ok {
		t.Fatal("ParseOwner should reject malformed line")
	}
}

func TestSweepFailClosedAndRemove(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root, err := Root(dir)
	if err != nil {
		t.Fatalf("Root: %v", err)
	}
	old := filepath.Join(root, "old.A")
	if err := os.Mkdir(old, 0o755); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	_ = os.WriteFile(filepath.Join(old, OwnerFileName), []byte("9999\tdead\n"), 0o644)
	_ = os.Chtimes(filepath.Join(old, OwnerFileName), past, past)
	_ = os.Chtimes(old, past, past)

	var stderr bytes.Buffer
	// StartID returns non-ESRCH error -> treat owner as alive.
	_, _ = Sweep(dir, false, Probes{
		WorkingDirs: func() ([]string, error) { return nil, nil },
		StartOf:     func(int) (string, error) { return "", errors.New("ps unavailable") },
	}, &stderr)
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("expected old tree kept when StartOf cannot tell: %v", err)
	}

	// StartID returns ErrNoSuchProcess -> dead owner swept after 1h.
	stderr.Reset()
	removed, err := Sweep(dir, false, Probes{
		WorkingDirs: func() ([]string, error) { return nil, nil },
		StartOf:     func(int) (string, error) { return "", proc.ErrNoSuchProcess },
	}, &stderr)
	if err != nil || len(removed) != 1 {
		t.Fatalf("removed=%v err=%v", removed, err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old tree removed, got %v", err)
	}
}

func TestPrepareCachesAndJailProfile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root, err := Root(dir)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := New(root, "unguarded", "", RealProbes())
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(tree, "repo", "z-nile", ".tracker"), 0o755)
	_ = os.WriteFile(filepath.Join(tree, "repo", ".git"), []byte("gitdir: x\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(tree, "docs"), 0o755)
	caches, err := PrepareCaches(tree)
	if err != nil {
		t.Fatal(err)
	}
	if len(caches) != 2 {
		t.Fatalf("caches=%v, want 2", caches)
	}
	prof := JailProfile(tree, caches)
	for _, want := range []string{
		`(deny file-write* (subpath "/"))`,
		`(allow file-write* (subpath "/dev"))`,
		`(deny signal (with no-log))`,
		`(allow signal (target same-sandbox))`,
	} {
		if !strings.Contains(prof, want) {
			t.Errorf("JailProfile missing %s", want)
		}
	}
}

func TestLeftoversNoLsof(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	_ = os.Mkdir(filepath.Join(base, "tmp.AAA"), 0o755)
	items, err := Leftovers([]string{"tmp.AAA"}, base, Probes{
		WorkingDirs: func() ([]string, error) { return nil, errors.New("no lsof") },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].InUse != "IN USE?" || items[0].Removed {
		t.Fatalf("got %+v, want IN USE? and not removed", items)
	}
}

func TestPrepareCachesProjectsTomlAndSymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root, err := Root(dir)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := New(root, "unguarded", "", RealProbes())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(tree, "repo")
	_ = os.MkdirAll(repo, 0o755)
	_ = os.WriteFile(filepath.Join(repo, ".git"), []byte("gitdir: x\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755)
	_ = os.MkdirAll(filepath.Join(repo, "pickman"), 0o755)
	_ = os.MkdirAll(filepath.Join(repo, "docs"), 0o755)
	_ = os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile"), 0o755)
	_ = os.MkdirAll(filepath.Join(repo, ".trackers", "pickman"), 0o755)
	outside := t.TempDir()
	_ = os.Symlink(outside, filepath.Join(repo, "symhome"))
	toml := "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n" +
		"[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n" +
		"[[project]]\nname = \"symhome\"\nroot = \".trackers/symhome\"\n"
	_ = os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte(toml), 0o644)
	_ = os.MkdirAll(filepath.Join(repo, ".trackers", "symhome"), 0o755)

	caches, err := PrepareCaches(tree)
	if err != nil {
		t.Fatal(err)
	}
	physTree, _ := filepath.EvalSymlinks(tree)
	want := []string{
		filepath.Join(physTree, "repo", ".cache"),
		filepath.Join(physTree, "repo", "pickman", ".cache"),
		filepath.Join(physTree, "repo", "z-nile", ".cache"),
	}
	if !slices.Equal(caches, want) {
		t.Fatalf("PrepareCaches got %v, want %v", caches, want)
	}
	if _, err := os.Lstat(filepath.Join(outside, ".cache")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected symlinked home skipped, but %s/.cache exists", outside)
	}
}

func TestBuildJailPlanWorktreeCommonDirAndNoExport(t *testing.T) {
	t.Parallel()
	mainCO := t.TempDir()
	mainGit := filepath.Join(mainCO, ".git")
	wtGit := filepath.Join(mainGit, "worktrees", "wt1")
	_ = os.MkdirAll(wtGit, 0o755)
	_ = os.WriteFile(filepath.Join(wtGit, "commondir"), []byte("../..\n"), 0o644)

	wtCO := t.TempDir()
	_ = os.WriteFile(filepath.Join(wtCO, ".git"), []byte("gitdir: "+wtGit+"\n"), 0o644)
	root, err := Root(wtCO)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := New(root, "unguarded", "", RealProbes())
	if err != nil {
		t.Fatal(err)
	}

	plan, err := BuildJailPlan(tree, []string{"true"}, Inherited{Ceilings: "/c", RealGit: "/r"})
	if err != nil {
		t.Fatal(err)
	}
	physMainGit, _ := filepath.EvalSymlinks(mainGit)
	var gotRealGit string
	for _, kv := range plan.Env {
		if strings.HasPrefix(kv, "GIT_COMMON_DIR=") {
			t.Fatalf("plan.Env must not export GIT_COMMON_DIR, got %q", kv)
		}
		if strings.HasPrefix(kv, "PICKMAN_FENCE_REAL_GIT=") {
			gotRealGit = strings.TrimPrefix(kv, "PICKMAN_FENCE_REAL_GIT=")
		}
	}
	if gotRealGit != "/r:"+physMainGit {
		t.Fatalf("PICKMAN_FENCE_REAL_GIT=%q, want %q", gotRealGit, "/r:"+physMainGit)
	}

	// Explicit inh.Common is appended to PICKMAN_FENCE_REAL_GIT and still never exported.
	plan2, err := BuildJailPlan(tree, []string{"true"}, Inherited{Common: "/explicit/.git"})
	if err != nil {
		t.Fatal(err)
	}
	var gotRealGit2 string
	for _, kv := range plan2.Env {
		if strings.HasPrefix(kv, "GIT_COMMON_DIR=") {
			t.Fatalf("plan2.Env must not export GIT_COMMON_DIR, got %q", kv)
		}
		if strings.HasPrefix(kv, "PICKMAN_FENCE_REAL_GIT=") {
			gotRealGit2 = strings.TrimPrefix(kv, "PICKMAN_FENCE_REAL_GIT=")
		}
	}
	if gotRealGit2 != "/explicit/.git" {
		t.Fatalf("PICKMAN_FENCE_REAL_GIT=%q, want %q", gotRealGit2, "/explicit/.git")
	}
}

func TestTmpShSymlinkGuards(t *testing.T) {
	t.Parallel()
	// affected: local (reads z-nile/lib/tmp.sh to test pickman_tmp_new symlink guards)
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tmpSh := filepath.Join(repoRoot, "z-nile", "lib", "tmp.sh")
	run := func(cwd, tmpdir string) (string, string, error) {
		cmd := exec.Command("sh", "-c", `. "$1" && pickman_tmp_new probe`, "_", tmpSh)
		cmd.Dir = cwd
		cmd.Env = []string{"PATH=/usr/bin:/bin", "TMPDIR=" + tmpdir}
		var out, errb bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errb
		err := cmd.Run()
		return strings.TrimSpace(out.String()), errb.String(), err
	}

	// (a) TMPDIR=<co>/.cache/.tmp where <co>/.cache is a symlink to a directory containing .tmp.
	coA := t.TempDir()
	outsideA := t.TempDir()
	_ = os.Mkdir(filepath.Join(outsideA, ".tmp"), 0o755)
	_ = os.Symlink(outsideA, filepath.Join(coA, ".cache"))
	if _, errb, err := run(coA, filepath.Join(coA, ".cache", ".tmp")); err == nil || !strings.Contains(errb, "not a plain folder") {
		t.Fatalf("(a) expected symlink refusal, got err=%v stderr=%q", err, errb)
	}
	if entries, _ := os.ReadDir(filepath.Join(outsideA, ".tmp")); len(entries) != 0 {
		t.Fatalf("(a) wrote through symlink: %v", entries)
	}

	// (b) TMPDIR=<co>/.cache/.tmp/link/sub where link is a symlink.
	coB := t.TempDir()
	rootB := filepath.Join(coB, ".cache", ".tmp")
	_ = os.MkdirAll(rootB, 0o755)
	outsideB := t.TempDir()
	_ = os.Mkdir(filepath.Join(outsideB, "sub"), 0o755)
	_ = os.Symlink(outsideB, filepath.Join(rootB, "link"))
	if _, errb, err := run(coB, filepath.Join(rootB, "link", "sub")); err == nil || !strings.Contains(errb, "not a plain folder") {
		t.Fatalf("(b) expected symlink refusal, got err=%v stderr=%q", err, errb)
	}
	if entries, _ := os.ReadDir(filepath.Join(outsideB, "sub")); len(entries) != 0 {
		t.Fatalf("(b) wrote through symlink: %v", entries)
	}

	// (c) TMPDIR=<other>/.cache/.tmp where .tmp is a symlink while cwd is a different checkout.
	other := t.TempDir()
	cwdC := t.TempDir()
	outsideC := t.TempDir()
	_ = os.MkdirAll(filepath.Join(other, ".cache"), 0o755)
	_ = os.Symlink(outsideC, filepath.Join(other, ".cache", ".tmp"))
	if _, errb, err := run(cwdC, filepath.Join(other, ".cache", ".tmp")); err == nil || !strings.Contains(errb, "not a plain folder") {
		t.Fatalf("(c) expected symlink refusal (must not fall back), got err=%v stderr=%q", err, errb)
	}
	if _, err := os.Lstat(filepath.Join(cwdC, ".cache")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("(c) fell back to cwd checkout instead of refusing")
	}
}

func TestPlaceJailedAndRemoveTreeIn(t *testing.T) {
	t.Parallel()
	cwd := t.TempDir()
	jailedTmp := t.TempDir()
	physJailed, err := filepath.EvalSymlinks(jailedTmp)
	if err != nil {
		t.Fatal(err)
	}

	// Inside a jail with TMPDIR outside .cache/.tmp, PlaceJailed uses TMPDIR directly.
	got, err := PlaceJailed("", jailedTmp, cwd, cwd, true)
	if err != nil {
		t.Fatalf("PlaceJailed(jailed=true): %v", err)
	}
	if got != physJailed {
		t.Fatalf("PlaceJailed(jailed=true) = %q, want %q", got, physJailed)
	}

	// Outside a jail, PlaceJailed still falls back to <cwd>/.cache/.tmp.
	gotUnjailed, err := PlaceJailed("", jailedTmp, cwd, cwd, false)
	if err != nil {
		t.Fatalf("PlaceJailed(jailed=false): %v", err)
	}
	physCwdCache, _ := filepath.EvalSymlinks(filepath.Join(cwd, ".cache", ".tmp"))
	if gotUnjailed != physCwdCache {
		t.Fatalf("PlaceJailed(jailed=false) = %q, want %q", gotUnjailed, physCwdCache)
	}

	// RemoveTreeIn removes a direct plain child of allowedParent, and refuses outside allowedParent or without it.
	tree, err := New(physJailed, "deploy-beta", "", Probes{})
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveTreeIn(tree, ""); err == nil {
		t.Fatal("RemoveTreeIn without allowedParent removed non-.cache/.tmp tree")
	}
	other := t.TempDir()
	if err := RemoveTreeIn(tree, other); err == nil {
		t.Fatal("RemoveTreeIn with unrelated allowedParent removed tree")
	}
	if err := RemoveTreeIn(tree, jailedTmp); err != nil {
		t.Fatalf("RemoveTreeIn with matching allowedParent failed: %v", err)
	}
	if _, err := os.Stat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tree still exists after RemoveTreeIn: %v", err)
	}
}
