package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gitx"
)

func gitRevParsePlaces(dir string, env []string) (top, common string, ok bool) {
	lookupEnv := env
	if lookupEnv == nil {
		lookupEnv = readEnv(os.Environ(), "")
	}
	gitPath, err := gitx.LookGitInEnv(dir, lookupEnv)
	if err != nil {
		return "", "", false
	}
	// affected: local (asks git about the fixture's own repository)
	cmd := exec.Command(gitPath, "-C", dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	cmd.Env = lookupEnv
	out, err := cmd.Output()
	if err != nil {
		return "", "", false
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return "", "", false
	}
	t, err1 := resolve(lines[0])
	c, err2 := resolve(lines[1])
	if err1 != nil || err2 != nil {
		return "", "", false
	}
	return t, c, true
}

func makeSeededRepo(t *testing.T, dir string, extraInit ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"init", "-q", "-b", "main"}, extraInit...)
	run(t, dir, args...)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "README.md")
	run(t, dir, "commit", "-q", "-m", "seed")
}

func baseCleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func TestLocalGitPlacesMatchesGit(t *testing.T) {
	t.Parallel()
	root := realTemp(t)

	// Plain repo and subfolder
	repo := filepath.Join(root, "plain")
	makeSeededRepo(t, repo)
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	// Linked worktree with absolute gitdir
	wtAbs := filepath.Join(root, "wt-abs")
	run(t, repo, "worktree", "add", "-q", "--detach", wtAbs)
	wtAbsSub := filepath.Join(wtAbs, "nested")
	if err := os.MkdirAll(wtAbsSub, 0o755); err != nil {
		t.Fatal(err)
	}

	// Linked worktree with relative gitdir
	wtRel := filepath.Join(root, "wt-rel")
	run(t, repo, "worktree", "add", "-q", "--detach", wtRel)
	relTarget, err := filepath.Rel(wtRel, filepath.Join(repo, ".git", "worktrees", "wt-rel"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtRel, ".git"), []byte("gitdir: "+relTarget+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// SHA-256 repository
	shaRepo := filepath.Join(root, "sha256")
	makeSeededRepo(t, shaRepo, "--object-format=sha256")

	// Folder outside any repository (guarded by ceiling at root)
	outside := filepath.Join(root, "outside", "leaf")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}

	// Below ceiling inside repo
	belowCeil := filepath.Join(repo, "ceil-dir", "child")
	if err := os.MkdirAll(belowCeil, 0o755); err != nil {
		t.Fatal(err)
	}
	ceilDir := filepath.Join(repo, "ceil-dir")

	base := baseCleanEnv()
	withCeil := func(c string) []string {
		return append(append([]string(nil), base...), "GIT_CEILING_DIRECTORIES="+c)
	}

	cases := []struct {
		name      string
		dir       string
		env       []string
		wantPlace GitPlace
	}{
		{"plain repo", repo, base, PlaceFound},
		{"plain subfolder", sub, base, PlaceFound},
		{"linked worktree absolute gitdir", wtAbs, base, PlaceFound},
		{"linked worktree subfolder", wtAbsSub, base, PlaceFound},
		{"linked worktree relative gitdir", wtRel, base, PlaceFound},
		{"sha256 repo", shaRepo, base, PlaceFound},
		{"outside repo with ceiling", outside, withCeil(root), PlaceNone},
		{"below ceiling inside repo", belowCeil, withCeil(ceilDir), PlaceNone},
		{"dir equal to ceiling with repo above", ceilDir, withCeil(ceilDir), PlaceFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			top, common, place := LocalGitPlaces(tc.dir, tc.env)
			if place != tc.wantPlace {
				t.Fatalf("LocalGitPlaces(%s) place = %v, want %v (top=%q common=%q)", tc.dir, place, tc.wantPlace, top, common)
			}
			gTop, gCommon, gOK := gitRevParsePlaces(tc.dir, tc.env)
			switch tc.wantPlace {
			case PlaceFound:
				if !gOK {
					t.Fatalf("git rev-parse failed for %s, expected success", tc.dir)
				}
				if top != gTop || common != gCommon {
					t.Errorf("got (%q, %q), git gave (%q, %q)", top, common, gTop, gCommon)
				}
			case PlaceNone:
				if gOK {
					t.Errorf("expected git rev-parse to fail, but it returned (%q, %q)", gTop, gCommon)
				}
			}
		})
	}
}

func TestLocalGitPlacesNoneBelowCeiling(t *testing.T) {
	t.Parallel()
	root := realTemp(t)
	repo := filepath.Join(root, "repo")
	makeSeededRepo(t, repo)
	ceil := filepath.Join(repo, "boundary")
	below := filepath.Join(ceil, "sub")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(baseCleanEnv(), "GIT_CEILING_DIRECTORIES="+ceil)

	// dir strictly below ceiling: PlaceNone even though repo is above
	top, common, place := LocalGitPlaces(below, env)
	if place != PlaceNone {
		t.Fatalf("below ceiling: got (%q, %q, %v), want PlaceNone", top, common, place)
	}
	if gTop, gCommon, gOK := gitRevParsePlaces(below, env); gOK {
		t.Fatalf("git unexpectedly succeeded below ceiling: (%q, %q)", gTop, gCommon)
	}

	// dir equal to ceiling: ceiling is NOT a strict ancestor, so PlaceFound matching git
	top, common, place = LocalGitPlaces(ceil, env)
	if place != PlaceFound {
		t.Fatalf("equal to ceiling: got (%q, %q, %v), want PlaceFound", top, common, place)
	}
	gTop, gCommon, gOK := gitRevParsePlaces(ceil, env)
	if !gOK || top != gTop || common != gCommon {
		t.Fatalf("equal to ceiling: got (%q, %q), git gave (%q, %q, %v)", top, common, gTop, gCommon, gOK)
	}
}

func TestLocalGitPlacesUnknownCases(t *testing.T) {
	t.Parallel()
	base := baseCleanEnv()

	t.Run("symlinked .git", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		moved := filepath.Join(root, "real-git")
		if err := os.Rename(filepath.Join(repo, ".git"), moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, filepath.Join(repo, ".git")); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("symlinked .git: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("core.bare = true", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		run(t, repo, "config", "core.bare", "true")
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("core.bare=true: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("bare key without value", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		cfg := filepath.Join(repo, ".git", "config")
		if err := os.WriteFile(cfg, []byte("[core]\n\tbare\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("bare key: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("core.worktree", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		alt := filepath.Join(root, "alt")
		if err := os.MkdirAll(alt, 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, repo, "config", "core.worktree", alt)
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("core.worktree: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("core.repositoryformatversion = 2", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		cfg := filepath.Join(repo, ".git", "config")
		if err := os.WriteFile(cfg, []byte("[core]\n\trepositoryformatversion = 2\n\tbare = false\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("repositoryformatversion=2: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("[include] section", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		cfg := filepath.Join(repo, ".git", "config")
		b, err := os.ReadFile(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cfg, append(b, []byte("\n[include]\n\tpath = other\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("[include]: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("config continuation backslash", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		cfg := filepath.Join(repo, ".git", "config")
		if err := os.WriteFile(cfg, []byte("[core]\n\tbare = \\\nfalse\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("config trailing backslash: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("config.worktree in common dir", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		if err := os.WriteFile(filepath.Join(repo, ".git", "config.worktree"), []byte("[core]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("config.worktree in common dir: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("decoy .git without refs inside outer repo", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		outer := filepath.Join(root, "outer")
		makeSeededRepo(t, outer)
		inner := filepath.Join(outer, "inner")
		if err := os.MkdirAll(filepath.Join(inner, ".git", "objects"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inner, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gTop, _, gOK := gitRevParsePlaces(inner, base)
		if !gOK || gTop != outer {
			t.Fatalf("git should ignore decoy without refs and resolve outer %q, got (%q, %v)", outer, gTop, gOK)
		}
		if _, _, place := LocalGitPlaces(inner, base); place != PlaceUnknown {
			t.Fatalf("decoy .git without refs: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("decoy .git with HEAD = ref: foo inside outer repo", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		outer := filepath.Join(root, "outer")
		makeSeededRepo(t, outer)
		inner := filepath.Join(outer, "inner")
		for _, sub := range []string{"objects", "refs"} {
			if err := os.MkdirAll(filepath.Join(inner, ".git", sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(inner, ".git", "HEAD"), []byte("ref: foo\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gTop, _, gOK := gitRevParsePlaces(inner, base)
		if !gOK || gTop != outer {
			t.Fatalf("git should ignore decoy with ref: foo and resolve outer %q, got (%q, %v)", outer, gTop, gOK)
		}
		if _, _, place := LocalGitPlaces(inner, base); place != PlaceUnknown {
			t.Fatalf("decoy .git with ref: foo: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("symlinked HEAD", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		target := filepath.Join(root, "real-head")
		if err := os.WriteFile(target, []byte("ref: refs/heads/main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		head := filepath.Join(repo, ".git", "HEAD")
		if err := os.Remove(head); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, head); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("symlinked HEAD: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("env overrides", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		envCases := []struct {
			name  string
			extra []string
		}{
			{"GIT_DIR", []string{"GIT_DIR=" + filepath.Join(repo, ".git")}},
			{"GIT_WORK_TREE", []string{"GIT_WORK_TREE=" + repo}},
			{"GIT_COMMON_DIR", []string{"GIT_COMMON_DIR=" + filepath.Join(repo, ".git")}},
			{"GIT_INDEX_FILE", []string{"GIT_INDEX_FILE=" + filepath.Join(repo, ".git", "index")}},
			{"GIT_OBJECT_DIRECTORY", []string{"GIT_OBJECT_DIRECTORY=" + filepath.Join(repo, ".git", "objects")}},
			{"GIT_DISCOVERY_ACROSS_FILESYSTEM", []string{"GIT_DISCOVERY_ACROSS_FILESYSTEM=1"}},
			{"GIT_CONFIG_PARAMETERS", []string{"GIT_CONFIG_PARAMETERS='core.bare=true'"}},
			{"GIT_CONFIG_COUNT invalid", []string{"GIT_CONFIG_COUNT=x"}},
			{"GIT_CONFIG_KEY_0 core.worktree", []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.worktree", "GIT_CONFIG_VALUE_0=/tmp"}},
			{"GIT_CONFIG_KEY_0 core.bare", []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=Core.Bare", "GIT_CONFIG_VALUE_0=true"}},
			{"GIT_CONFIG_KEY_0 include.path", []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=include.path", "GIT_CONFIG_VALUE_0=/tmp/x"}},
			{"GIT_CONFIG_KEY_0 extensions.worktreeConfig", []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=extensions.worktreeConfig", "GIT_CONFIG_VALUE_0=true"}},
			{"relative ceiling", []string{"GIT_CEILING_DIRECTORIES=rel/path"}},
			{"unresolvable ceiling", []string{"GIT_CEILING_DIRECTORIES=" + filepath.Join(root, "no-such-dir")}},
			{"empty ceiling segment", []string{"GIT_CEILING_DIRECTORIES=" + root + "::" + repo}},
		}
		for _, tc := range envCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				env := append(append([]string(nil), base...), tc.extra...)
				if _, _, place := LocalGitPlaces(repo, env); place != PlaceUnknown {
					t.Fatalf("%s: got %v, want PlaceUnknown", tc.name, place)
				}
			})
		}
		// Benign GIT_CONFIG_KEY_0 (like core.hooksPath from the fence) is allowed.
		benign := append(append([]string(nil), base...), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_0=/dev/null")
		if _, _, place := LocalGitPlaces(repo, benign); place != PlaceFound {
			t.Fatalf("benign GIT_CONFIG_KEY_0: got %v, want PlaceFound", place)
		}
	})

	t.Run("inside .git component", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		if _, _, place := LocalGitPlaces(filepath.Join(repo, ".git"), base); place != PlaceUnknown {
			t.Fatalf("inside .git: got %v, want PlaceUnknown", place)
		}
		if _, _, place := LocalGitPlaces(filepath.Join(repo, ".git", "objects"), base); place != PlaceUnknown {
			t.Fatalf("inside .git/objects: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("foreign owner", func(t *testing.T) {
		t.Parallel()
		if os.Geteuid() != 0 {
			t.Skip("non-root test cannot chown a repository to a foreign uid")
		}
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		if err := os.Chown(filepath.Join(repo, ".git"), 65534, 65534); err != nil {
			t.Skipf("cannot chown: %v", err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("foreign owner: got %v, want PlaceUnknown", place)
		}
	})
}

func TestLocalGitPlacesWorktreeConfigAndExtensions(t *testing.T) {
	t.Parallel()
	base := baseCleanEnv()

	t.Run("extensions.worktreeConfig and config.worktree tested apart", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		wt := filepath.Join(root, "wt")
		run(t, repo, "worktree", "add", "-q", "--detach", wt)
		alt := filepath.Join(root, "alt")
		if err := os.MkdirAll(alt, 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, repo, "config", "extensions.worktreeConfig", "true")
		run(t, wt, "config", "--worktree", "core.worktree", alt)

		gTop, _, gOK := gitRevParsePlaces(wt, base)
		if !gOK || gTop != alt {
			t.Fatalf("git with worktreeConfig core.worktree: got (%q, %v), want %q", gTop, gOK, alt)
		}
		// Both present -> PlaceUnknown
		if _, _, place := LocalGitPlaces(wt, base); place != PlaceUnknown {
			t.Fatalf("both extension and config.worktree: got %v, want PlaceUnknown", place)
		}

		// Only extension (remove config.worktree) -> PlaceUnknown
		wtCfgPath := filepath.Join(repo, ".git", "worktrees", "wt", "config.worktree")
		wtCfgBytes, err := os.ReadFile(wtCfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(wtCfgPath); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(wt, base); place != PlaceUnknown {
			t.Fatalf("extension alone: got %v, want PlaceUnknown", place)
		}

		// Only config.worktree (remove extensions.worktreeConfig) -> PlaceUnknown
		run(t, repo, "config", "--unset", "extensions.worktreeConfig")
		if err := os.WriteFile(wtCfgPath, wtCfgBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(wt, base); place != PlaceUnknown {
			t.Fatalf("config.worktree alone: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("extensions.refStorage is PlaceUnknown", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		makeSeededRepo(t, repo)
		cfg := filepath.Join(repo, ".git", "config")
		if err := os.WriteFile(cfg, []byte("[core]\n\trepositoryformatversion = 1\n\tbare = false\n[extensions]\n\trefStorage = reftable\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, place := LocalGitPlaces(repo, base); place != PlaceUnknown {
			t.Fatalf("extensions.refStorage: got %v, want PlaceUnknown", place)
		}
	})

	t.Run("extensions.objectFormat=sha256 alone is PlaceFound", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "sha256")
		makeSeededRepo(t, repo, "--object-format=sha256")
		top, common, place := LocalGitPlaces(repo, base)
		if place != PlaceFound || top != repo || common != filepath.Join(repo, ".git") {
			t.Fatalf("sha256: got (%q, %q, %v), want (%q, %q, PlaceFound)", top, common, place, repo, filepath.Join(repo, ".git"))
		}
	})
}

func TestLocalGitPlacesBareAndSeparateGitDirs(t *testing.T) {
	t.Parallel()
	base := []string{"HOME=/nonexistent"}

	t.Run("standalone bare repo and refs subdir return PlaceUnknown", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		bare := filepath.Join(root, "bare.git")
		if err := os.MkdirAll(bare, 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, bare, "init", "-q", "--bare")
		for _, dir := range []string{bare, filepath.Join(bare, "refs"), filepath.Join(bare, "refs", "heads")} {
			if _, _, place := LocalGitPlaces(dir, base); place != PlaceUnknown {
				t.Fatalf("LocalGitPlaces(%s) = %v, want PlaceUnknown", dir, place)
			}
		}
		// Ceiling at bare.git stops the walk from bare.git/refs before reaching bare.git -> PlaceNone.
		ceilEnv := []string{"HOME=/nonexistent", "GIT_CEILING_DIRECTORIES=" + bare}
		if _, _, place := LocalGitPlaces(filepath.Join(bare, "refs"), ceilEnv); place != PlaceNone {
			t.Fatalf("LocalGitPlaces(bare.git/refs with ceiling=bare.git) = %v, want PlaceNone", place)
		}
	})

	t.Run("bare repo nested inside outer checkout returns PlaceUnknown", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		outer := filepath.Join(root, "outer")
		makeSeededRepo(t, outer)
		bare := filepath.Join(outer, "bare.git")
		if err := os.MkdirAll(bare, 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, bare, "init", "-q", "--bare")
		for _, dir := range []string{bare, filepath.Join(bare, "refs")} {
			if _, _, place := LocalGitPlaces(dir, base); place != PlaceUnknown {
				t.Fatalf("nested bare LocalGitPlaces(%s) = %v, want PlaceUnknown", dir, place)
			}
		}
	})

	t.Run("separate git dir queried directly returns PlaceUnknown", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "repo")
		sep := filepath.Join(root, "sep")
		makeSeededRepo(t, repo, "--separate-git-dir="+sep)
		for _, dir := range []string{sep, filepath.Join(sep, "refs")} {
			if _, _, place := LocalGitPlaces(dir, base); place != PlaceUnknown {
				t.Fatalf("separate git dir LocalGitPlaces(%s) = %v, want PlaceUnknown", dir, place)
			}
		}
	})
}
