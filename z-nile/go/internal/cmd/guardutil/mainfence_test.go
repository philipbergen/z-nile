package guardutil

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/gittest"
)

func physTemp(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func makeGitWithWT(t *testing.T) (mainDir, wtDir string, env []string) {
	t.Helper()
	base := physTemp(t)
	mainDir = filepath.Join(base, "main")
	wtDir = filepath.Join(mainDir, ".worktree", "R0010")
	env = gittest.Env(t)
	gittest.Run(t, base, env, "init", "-q", "-b", "main", mainDir)
	if err := os.WriteFile(filepath.Join(mainDir, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, mainDir, env, "add", "-A")
	gittest.Run(t, mainDir, env, "commit", "-q", "-m", "seed")
	gittest.Run(t, mainDir, env, "worktree", "add", "-q", "-b", "R0010/1/d0001", wtDir, "HEAD")
	return mainDir, wtDir, env
}

func TestResolveExistingPrefix(t *testing.T) {
	t.Parallel()
	base := physTemp(t)
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}

	got := ResolveExistingPrefix(filepath.Join(link, "new", "sub", "file.txt"))
	want := filepath.Join(realDir, "new", "sub", "file.txt")
	if got != want {
		t.Fatalf("ResolveExistingPrefix = %q, want %q", got, want)
	}

	// dangling symlink resolves to its target path (relative, direct, intermediate, and multi-hop)
	dangling := filepath.Join(base, "dangling")
	if err := os.Symlink(filepath.Join(base, "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dangling, "file.txt")
	wantDangling := filepath.Join(base, "missing", "file.txt")
	if got, err := ResolveExistingPrefixStrict(target); err != nil || got != wantDangling {
		t.Fatalf("dangling ResolveExistingPrefixStrict = (%q, %v), want %q", got, err, wantDangling)
	}

	relLink := filepath.Join(base, "rel-dangling")
	if err := os.Symlink("rel-missing/new.md", relLink); err != nil {
		t.Fatal(err)
	}
	wantRel := filepath.Join(base, "rel-missing", "new.md")
	if got, err := ResolveExistingPrefixStrict(relLink); err != nil || got != wantRel {
		t.Fatalf("relative dangling ResolveExistingPrefixStrict = (%q, %v), want %q", got, err, wantRel)
	}

	hop2 := filepath.Join(base, "hop2")
	hop1 := filepath.Join(base, "hop1")
	if err := os.Symlink("missing-dir", hop2); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(hop2, hop1); err != nil {
		t.Fatal(err)
	}
	wantHop := filepath.Join(base, "missing-dir", "sub", "file.txt")
	if got, err := ResolveExistingPrefixStrict(filepath.Join(hop1, "sub", "file.txt")); err != nil || got != wantHop {
		t.Fatalf("multi-hop dangling ResolveExistingPrefixStrict = (%q, %v), want %q", got, err, wantHop)
	}

	// symlink loop fails closed with an error
	loopA := filepath.Join(base, "loop-a")
	loopB := filepath.Join(base, "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveExistingPrefixStrict(loopA); err == nil {
		t.Fatalf("expected symlink loop error, got %q", got)
	}

	// F1: <allowed>/sublink/../README.md must expand sublink BEFORE applying ".."
	subDir := filepath.Join(base, "sub")
	cacheDir := filepath.Join(base, ".cache")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subLink := filepath.Join(cacheDir, "sublink")
	if err := os.Symlink(subDir, subLink); err != nil {
		t.Fatal(err)
	}
	wantParent := filepath.Join(base, "README.md")
	if got, err := ResolveExistingPrefixStrict(subLink + "/../README.md"); err != nil || got != wantParent {
		t.Fatalf("sublink/.. ResolveExistingPrefixStrict = (%q, %v), want %q", got, err, wantParent)
	}
	if got, err := ResolveExistingPrefixStrict(subLink + "/.."); err != nil || got != base {
		t.Fatalf("sublink/.. dir ResolveExistingPrefixStrict = (%q, %v), want %q", got, err, base)
	}
}

func TestCleanGitPlacesEnv(t *testing.T) {
	t.Parallel()
	in := []string{
		"PATH=/usr/bin",
		"GIT_DIR=/bad",
		"GIT_WORK_TREE=/bad",
		"GIT_COMMON_DIR=/bad",
		"GIT_INDEX_FILE=/bad",
		"GIT_OBJECT_DIRECTORY=/bad",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=/bad",
		"GIT_DISCOVERY_ACROSS_FILESYSTEM=1",
		"GIT_CONFIG_PARAMETERS='a=b'",
		"GIT_CEILING_DIRECTORIES=/keep",
		"ZN_CHECKOUT=/keep-co",
	}
	got := cleanGitPlacesEnv(in)
	want := []string{
		"PATH=/usr/bin",
		"GIT_CEILING_DIRECTORIES=/keep",
		"ZN_CHECKOUT=/keep-co",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("cleanGitPlacesEnv = %v, want %v", got, want)
	}
}

func TestResolveSessionFence(t *testing.T) {
	t.Parallel()
	mainDir, wtDir, baseEnv := makeGitWithWT(t)
	outside := physTemp(t)
	stageDir := filepath.Join(mainDir, ".cache", "plumbing", "d0738")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("human main checkout unfenced", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+mainDir)
		f := ResolveSessionFence(env, mainDir, nil)
		if f.Fenced || f.Dispatched || f.MainRoot != mainDir {
			t.Fatalf("got %+v", f)
		}
	})

	t.Run("human linked worktree fenced", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+wtDir)
		f := ResolveSessionFence(env, wtDir, nil)
		if !f.Fenced || f.Dispatched || f.MainRoot != mainDir || f.Worktree != wtDir {
			t.Fatalf("got %+v", f)
		}
	})

	t.Run("worktree session stays fenced after cd to main", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+wtDir)
		f := ResolveSessionFence(env, mainDir, nil)
		if !f.Fenced || f.MainRoot != mainDir || f.Worktree != wtDir {
			t.Fatalf("got %+v", f)
		}
	})

	t.Run("exported GIT_WORK_TREE does not poison resolution", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+wtDir, "GIT_WORK_TREE="+mainDir)
		f := ResolveSessionFence(env, wtDir, nil)
		if !f.Fenced || f.MainRoot != mainDir || f.Worktree != wtDir {
			t.Fatalf("got %+v", f)
		}
	})

	t.Run("dispatched staged step keeps StageDir", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...),
			"ZN_DISPATCH=1", "ZN_CHECKOUT="+mainDir, "ZN_STAGE_DIR="+stageDir, "ZN_STAGE_ROOT="+mainDir)
		f := ResolveSessionFence(env, mainDir, nil)
		if !f.Fenced || !f.Dispatched || f.MainRoot != mainDir || f.Worktree != "" || f.StageDir != stageDir {
			t.Fatalf("got %+v", f)
		}
	})

	t.Run("ZN_DISPATCH_HOME fallback from outside repo", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...),
			"ZN_DISPATCH=1", "ZN_DISPATCH_HOME="+filepath.Join(mainDir, ".cache", "dispatch"))
		f := ResolveSessionFence(env, outside, nil)
		if !f.Fenced || !f.Dispatched || f.MainRoot != mainDir {
			t.Fatalf("got %+v", f)
		}
	})

	t.Run("ZN_DISPATCH_DIR fallback from outside repo", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...),
			"ZN_DISPATCH_DIR="+filepath.Join(mainDir, ".cache", "dispatch", "R0010"))
		f := ResolveSessionFence(env, outside, nil)
		if !f.Fenced || !f.Dispatched || f.MainRoot != mainDir {
			t.Fatalf("got %+v", f)
		}
	})

	t.Run("ZN_DISPATCH_HOME wins over cwd fixture repo", func(t *testing.T) {
		t.Parallel()
		fxDir := filepath.Join(mainDir, ".cache", "fx")
		if err := os.MkdirAll(fxDir, 0o755); err != nil {
			t.Fatal(err)
		}
		gittest.Run(t, fxDir, baseEnv, "init", "-q", "-b", "main", fxDir)
		env := append(append([]string{}, baseEnv...),
			"ZN_DISPATCH=1", "ZN_DISPATCH_HOME="+filepath.Join(mainDir, ".cache", "dispatch"))
		f := ResolveSessionFence(env, fxDir, nil)
		if !f.Fenced || !f.Dispatched || f.MainRoot != mainDir {
			t.Fatalf("got %+v, want MainRoot=%q", f, mainDir)
		}
	})

	t.Run("unrelated repo worktree does not claim main checkout fence", func(t *testing.T) {
		t.Parallel()
		otherMain, otherWT, _ := makeGitWithWT(t)
		env := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+mainDir)
		f := ResolveSessionFence(env, otherWT, nil)
		if f.Fenced || f.MainRoot != mainDir || f.Worktree != "" {
			t.Fatalf("otherMain=%q otherWT=%q got %+v, want unfenced MainRoot=%q", otherMain, otherWT, f, mainDir)
		}
	})

	t.Run("human main ZN_CHECKOUT working in own linked worktree stays fenced", func(t *testing.T) {
		t.Parallel()
		env := append(append([]string{}, baseEnv...), "ZN_CHECKOUT="+mainDir)
		f := ResolveSessionFence(env, wtDir, nil)
		if !f.Fenced || f.Dispatched || f.MainRoot != mainDir || f.Worktree != wtDir {
			t.Fatalf("got %+v, want fenced MainRoot=%q Worktree=%q", f, mainDir, wtDir)
		}
	})

	t.Run("separate git dir is not misread as linked worktree", func(t *testing.T) {
		t.Parallel()
		sepBase := physTemp(t)
		sepWork := filepath.Join(sepBase, "work")
		sepGit := filepath.Join(sepBase, "gitdir")
		gittest.Run(t, sepBase, baseEnv, "init", "-q", "-b", "main", "--separate-git-dir", sepGit, sepWork)
		gitFn := func(dir string, env []string, args ...string) (string, error) {
			return strings.TrimSpace(gittest.Run(t, dir, env, args...)), nil
		}
		top, main := ResolveGitTop(sepWork, baseEnv, gitFn)
		if top != sepWork || main != sepWork {
			t.Fatalf("separate git dir: top=%q main=%q, want both %q", top, main, sepWork)
		}
	})
}
