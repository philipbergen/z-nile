package trackerindex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
)

func TestResolveGitDirsAndWorktreeHEADFast(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	wtDir := filepath.Join(tmp, "wt-branch")

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, mainDir)
	if err := os.MkdirAll(filepath.Join(mainDir, "sub/deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "sub/deep/a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, mainDir, env, "add", "-A")
	gittest.Run(t, mainDir, env, "commit", "-qm", "seed")
	gittest.Run(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	mainSHA := strings.TrimSpace(gittest.Run(t, mainDir, env, "rev-parse", "HEAD"))

	// Create a linked worktree on a diverged branch with a new commit (clean working tree).
	gittest.Run(t, mainDir, env, "worktree", "add", "-q", "-b", "feat/diverged", wtDir, "HEAD")
	if err := os.WriteFile(filepath.Join(wtDir, "sub/deep/b.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, wtDir, env, "add", "-A")
	gittest.Run(t, wtDir, env, "commit", "-qm", "diverged")
	wtSHA := strings.TrimSpace(gittest.Run(t, wtDir, env, "rev-parse", "HEAD"))
	if wtSHA == mainSHA {
		t.Fatalf("expected diverged worktree commit != mainSHA")
	}

	// 1. Main checkout + subdirectory resolution.
	mGD, mCD, mRoot := ResolveGitDirs(filepath.Join(mainDir, "sub/deep"), "")
	if mGD == "" || mCD != mGD || filepath.Base(mRoot) != "main" {
		t.Fatalf("main ResolveGitDirs = (%q, %q, %q)", mGD, mCD, mRoot)
	}
	if got, ok := ReadWorktreeHEADFast(mGD, mCD); !ok || got != mainSHA {
		t.Fatalf("main ReadWorktreeHEADFast = (%q, %v), want %q", got, ok, mainSHA)
	}
	if got, ok := ReadTargetMainFast(mCD, "origin"); !ok || got != mainSHA {
		t.Fatalf("ReadTargetMainFast(origin) = (%q, %v), want %q", got, ok, mainSHA)
	}

	// 2. Linked worktree with loose branch ref (including from a subdirectory).
	wGD, wCD, wRoot := ResolveGitDirs(filepath.Join(wtDir, "sub/deep"), "")
	if wGD == "" || wCD == "" || wGD == wCD || filepath.Base(wRoot) != "wt-branch" {
		t.Fatalf("worktree ResolveGitDirs = (%q, %q, %q)", wGD, wCD, wRoot)
	}
	if got, ok := ReadWorktreeHEADFast(wGD, wCD); !ok || got != wtSHA {
		t.Fatalf("linked worktree loose ReadWorktreeHEADFast = (%q, %v), want %q", got, ok, wtSHA)
	}

	// 3. Linked worktree after git pack-refs --all --prune (packed branch ref).
	gittest.Run(t, mainDir, env, "pack-refs", "--all", "--prune")
	if got, ok := ReadWorktreeHEADFast(wGD, wCD); !ok || got != wtSHA {
		t.Fatalf("linked worktree packed ReadWorktreeHEADFast = (%q, %v), want %q", got, ok, wtSHA)
	}

	// 4. GIT_CEILING_DIRECTORIES boundary: uninitialized nested dir inside mainDir must NOT escape to mainDir/.git.
	fenced := filepath.Join(mainDir, "cache/nested/leaf")
	if err := os.MkdirAll(fenced, 0o755); err != nil {
		t.Fatal(err)
	}
	if gd, cd, root := ResolveGitDirs(fenced, filepath.Join(mainDir, "cache")); gd != "" || cd != "" || root != "" {
		t.Fatalf("ceiling boundary breached: got (%q, %q, %q)", gd, cd, root)
	}
	if gd, cd, root := ResolveGitDirs(fenced, mainDir); gd != "" || cd != "" || root != "" {
		t.Fatalf("repo-root ceiling boundary breached: got (%q, %q, %q)", gd, cd, root)
	}

	// 5. Fail closed when linked worktree HEAD points to a missing ref.
	badGD := filepath.Join(tmp, "bad-gd")
	if err := os.MkdirAll(badGD, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badGD, "HEAD"), []byte("ref: refs/heads/does-not-exist\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := ReadWorktreeHEADFast(badGD, wCD); ok || got != "" {
		t.Fatalf("expected fail-closed on missing ref, got (%q, %v)", got, ok)
	}

	// 6. Local-only repository without refs/remotes/origin/main falls back to refs/heads/main.
	localOnly := filepath.Join(tmp, "local-only")
	gittest.Run(t, tmp, env, "init", "-q", "-b", "main", localOnly)
	if err := os.WriteFile(filepath.Join(localOnly, "x.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, localOnly, env, "add", "x.txt")
	gittest.Run(t, localOnly, env, "commit", "-qm", "local seed")
	localSHA := strings.TrimSpace(gittest.Run(t, localOnly, env, "rev-parse", "HEAD"))
	_, lCD, _ := ResolveGitDirs(localOnly, "")
	if got, ok := ReadTargetMainFast(lCD, "origin"); !ok || got != localSHA {
		t.Fatalf("local-only ReadTargetMainFast = (%q, %v), want %q", got, ok, localSHA)
	}
}
