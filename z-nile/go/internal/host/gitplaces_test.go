package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalGitPlacesRepoAndSubdir(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sub := filepath.Join(f.host, "sub", "b", "c")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wantTop, err := resolve(f.host)
	if err != nil {
		t.Fatal(err)
	}
	wantCommon := filepath.Join(wantTop, ".git")

	for _, dir := range []string{f.host, sub} {
		top, common, ok := LocalGitPlacesWithEnv(dir, nil)
		if !ok || top != wantTop || common != wantCommon {
			t.Errorf("LocalGitPlacesWithEnv(%q) = (%q, %q, %v), want (%q, %q, true)", dir, top, common, ok, wantTop, wantCommon)
		}
	}
}

func TestLocalGitPlacesLinkedWorktree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wt := filepath.Join(f.base, "linked-wt")
	run(t, f.host, "worktree", "add", "-q", "--detach", wt)
	sub := filepath.Join(wt, "nested", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wantTop, err := resolve(wt)
	if err != nil {
		t.Fatal(err)
	}
	hostReal, err := resolve(f.host)
	if err != nil {
		t.Fatal(err)
	}
	wantCommon := filepath.Join(hostReal, ".git")

	for _, dir := range []string{wt, sub} {
		top, common, ok := LocalGitPlacesWithEnv(dir, nil)
		if !ok || top != wantTop || common != wantCommon {
			t.Errorf("LocalGitPlacesWithEnv(%q) = (%q, %q, %v), want (%q, %q, true)", dir, top, common, ok, wantTop, wantCommon)
		}
	}
}

func TestLocalGitPlacesSeparateGitDirFile(t *testing.T) {
	t.Parallel()
	root := realTemp(t)
	repo := filepath.Join(root, "repo")
	gitDir := filepath.Join(root, "sep.git")
	run(t, root, "init", "-q", "--separate-git-dir", gitDir, repo)
	run(t, repo, "commit", "-q", "--allow-empty", "-m", "seed")

	top, common, ok := LocalGitPlacesWithEnv(repo, nil)
	if !ok || top != repo || common != gitDir {
		t.Fatalf("LocalGitPlacesWithEnv(%q) = (%q, %q, %v), want (%q, %q, true)", repo, top, common, ok, repo, gitDir)
	}
}

func TestLocalGitPlacesRejectsAnomalies(t *testing.T) {
	t.Parallel()

	t.Run("inside .git directory", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		for _, dir := range []string{filepath.Join(f.host, ".git"), filepath.Join(f.host, ".git", "objects")} {
			if top, common, ok := LocalGitPlacesWithEnv(dir, nil); ok {
				t.Errorf("inside .git (%q) returned (%q, %q, true), want false", dir, top, common)
			}
		}
	})

	t.Run("outside any repository", func(t *testing.T) {
		t.Parallel()
		dir := realTemp(t)
		if top, common, ok := LocalGitPlacesWithEnv(dir, nil); ok {
			t.Errorf("plain dir (%q) returned (%q, %q, true), want false", dir, top, common)
		}
	})

	t.Run("symlinked .git fails closed", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		other := filepath.Join(f.base, "symrepo")
		if err := os.MkdirAll(other, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(f.host, ".git"), filepath.Join(other, ".git")); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := LocalGitPlacesWithEnv(other, nil); ok {
			t.Error("symlinked .git returned ok=true, want false")
		}
	})

	t.Run("damaged HEAD fails closed", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		if err := os.WriteFile(filepath.Join(f.host, ".git", "HEAD"), []byte("not-a-ref\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := LocalGitPlacesWithEnv(f.host, nil); ok {
			t.Error("damaged HEAD returned ok=true, want false")
		}
	})

	t.Run("core.bare = true fails closed", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		run(t, f.host, "config", "core.bare", "true")
		if _, _, ok := LocalGitPlacesWithEnv(f.host, nil); ok {
			t.Error("core.bare=true returned ok=true, want false")
		}
	})

	t.Run("core.worktree override fails closed", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		other := realTemp(t)
		run(t, f.host, "config", "core.worktree", other)
		if _, _, ok := LocalGitPlacesWithEnv(f.host, nil); ok {
			t.Error("core.worktree returned ok=true, want false")
		}
	})

	t.Run("GIT_CEILING_DIRECTORIES stops walk", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		sub := filepath.Join(f.host, "sub", "deep")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		ceil := filepath.Join(f.host, "sub")
		env := []string{"GIT_CEILING_DIRECTORIES=" + ceil}
		if _, _, ok := LocalGitPlacesWithEnv(sub, env); ok {
			t.Error("ceiling did not stop walk")
		}
		// Empty entry in GIT_CEILING_DIRECTORIES fails closed to git rev-parse
		if _, _, ok := LocalGitPlacesWithEnv(sub, []string{"GIT_CEILING_DIRECTORIES=:" + ceil}); ok {
			t.Error("unusual GIT_CEILING_DIRECTORIES with empty segment returned ok=true, want false")
		}
	})
}

func TestLocalGitPlacesDetachedHEAD(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sha := strings.TrimSpace(run(t, f.host, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(f.host, ".git", "HEAD"), []byte(sha+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantTop, err := resolve(f.host)
	if err != nil {
		t.Fatal(err)
	}
	top, common, ok := LocalGitPlacesWithEnv(f.host, nil)
	if !ok || top != wantTop || common != filepath.Join(wantTop, ".git") {
		t.Fatalf("detached HEAD = (%q, %q, %v), want (%q, %q, true)", top, common, ok, wantTop, filepath.Join(wantTop, ".git"))
	}
}
