package conflicts

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func cleanEnv(extra ...string) []string {
	drop := map[string]bool{
		"GIT_DIR":        true,
		"GIT_WORK_TREE":  true,
		"GIT_COMMON_DIR": true,
		"GIT_INDEX_FILE": true,
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			out = append(out, kv)
		}
	}
	return append(out, extra...)
}

func mustGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v failed: %v\nstdout: %s\nstderr: %s", args, err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func newRepo(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	env := cleanEnv()
	mustGit(t, dir, env, "init", "-q", "-b", "main")
	mustGit(t, dir, env, "config", "user.email", "conflicts-test@example.invalid")
	mustGit(t, dir, env, "config", "user.name", "Conflicts Test")
	writeFile(t, dir, "z-nile/projects.toml", `[[project]]
name = "z-nile"
root = ".trackers/z-nile"

[[project]]
name = "pickman"
root = ".trackers/pickman"
`)
	writeFile(t, dir, "z-nile/skills/demo/SKILL.md", "---\nname: demo\ndescription: demo\n---\n# demo\n")
	writeFile(t, dir, ".trackers/z-nile/note.md", "clean\n")
	mustGit(t, dir, env, "add", ".")
	mustGit(t, dir, env, "commit", "-q", "-m", "init")
	return dir, env
}

func TestMarkerLine(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		text string
		want int
	}{
		{"whole conflict", "a\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> branch\nb\n", 2},
		{"crlf conflict", "a\r\n<<<<<<< HEAD\r\nours\r\n=======\r\ntheirs\r\n>>>>>>> branch\r\n", 2},
		{"no separator still whole", "<<<<<<< HEAD\n>>>>>>> branch\n", 1},
		{"second opener after first", "<<<<<<< first\n<<<<<<< second\n>>>>>>> end\n", 1},
		{"lone opener", "<<<<<<< HEAD\nours\n", 0},
		{"closer before opener", ">>>>>>> branch\n<<<<<<< HEAD\n", 0},
		{"equals underline", "Heading\n=======\n\nBody\n", 0},
		{"indented opener", "  <<<<<<< HEAD\n>>>>>>> branch\n", 0},
		{"indented closer", "<<<<<<< HEAD\n  >>>>>>> branch\n", 0},
		{"inline markers", "see `<<<<<<< HEAD` and `>>>>>>> branch`\n", 0},
		{"opener without space", "<<<<<<<\n>>>>>>> branch\n", 0},
		{"closer without space", "<<<<<<< HEAD\n>>>>>>>\n", 0},
		{"empty", "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := MarkerLine(tc.text); got != tc.want {
				t.Fatalf("MarkerLine() = %d, want %d for %q", got, tc.want, tc.text)
			}
		})
	}
}

func TestOutsideRepo(t *testing.T) {
	t.Parallel()
	plain := t.TempDir()
	env := cleanEnv()
	if !OutsideRepo(plain, env) {
		t.Fatalf("expected plain directory with clean env to be outside repo")
	}

	for _, key := range GitEnvVars {
		t.Run("env "+key, func(t *testing.T) {
			t.Parallel()
			if OutsideRepo(plain, cleanEnv(key+"=/nonexistent")) {
				t.Fatalf("expected OutsideRepo false when %s is set", key)
			}
		})
	}

	repo, _ := newRepo(t)
	if OutsideRepo(repo, env) {
		t.Fatalf("expected real repo to be inside repo")
	}

	dangling := t.TempDir()
	if err := os.Symlink(filepath.Join(dangling, "missing-target"), filepath.Join(dangling, ".git")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if OutsideRepo(dangling, env) {
		t.Fatalf("expected dangling .git symlink to fail closed (OutsideRepo == false)")
	}
}

func TestFoldersAndErrors(t *testing.T) {
	t.Parallel()
	dir, _ := newRepo(t)
	got, err := Folders(dir)
	if err != nil {
		t.Fatalf("Folders: %v", err)
	}
	want := []string{".trackers/pickman", ".trackers/z-nile", "pickman/skills", "z-nile/skills"}
	if !slices.Equal(got, want) {
		t.Fatalf("Folders() = %v, want %v", got, want)
	}

	bad := t.TempDir()
	writeFile(t, bad, "z-nile/projects.toml", "not toml = [\n")
	if _, err := Folders(bad); err == nil {
		t.Fatalf("expected error on invalid projects.toml")
	}

	empty := t.TempDir()
	if _, err := Folders(empty); err == nil {
		t.Fatalf("expected error when projects.toml is missing")
	}
}

func TestUnmergedAndMarkedErrors(t *testing.T) {
	t.Parallel()
	dir, env := newRepo(t)
	ctx := context.Background()

	paths, err := Unmerged(ctx, dir, env)
	if err != nil || len(paths) != 0 {
		t.Fatalf("clean Unmerged = (%v, %v), want empty nil", paths, err)
	}

	// Corrupt HEAD fails closed in Unmerged.
	badGit, badEnv := newRepo(t)
	writeFile(t, badGit, ".git/HEAD", "not a valid head\n")
	if _, err := Unmerged(ctx, badGit, badEnv); err == nil {
		t.Fatalf("expected Unmerged error on corrupt HEAD")
	}

	// Marked refuses empty folder list.
	if _, err := Marked(ctx, dir, env, nil); err == nil {
		t.Fatalf("expected Marked error on empty folder list")
	}

	// Marked detects unstaged, staged, and untracked whole conflicts and ignores lone openers.
	writeFile(t, dir, ".trackers/z-nile/a.md", "<<<<<<< HEAD\nours\n>>>>>>> other\n")
	writeFile(t, dir, ".trackers/pickman/b.md", "line1\n<<<<<<< HEAD\nours\n>>>>>>> other\n")
	mustGit(t, dir, env, "add", ".trackers/pickman/b.md")
	writeFile(t, dir, "z-nile/skills/demo/c.md", "<<<<<<< HEAD\nours\n>>>>>>> other\n")
	writeFile(t, dir, ".trackers/z-nile/lone.md", "<<<<<<< HEAD\nno closer\n")

	folders, err := Folders(dir)
	if err != nil {
		t.Fatalf("Folders: %v", err)
	}
	hits, err := Marked(ctx, dir, env, folders)
	if err != nil {
		t.Fatalf("Marked: %v", err)
	}
	want := []MarkerHit{
		{Path: ".trackers/pickman/b.md", Line: 2},
		{Path: ".trackers/z-nile/a.md", Line: 1},
		{Path: "z-nile/skills/demo/c.md", Line: 1},
	}
	if !slices.Equal(hits, want) {
		t.Fatalf("Marked() = %+v, want %+v", hits, want)
	}

	// Refusal names tool, every path:line, and Recovery.
	msg := Refusal(ctx, dir, env, "zn new")
	for _, s := range []string{"zn new", ".trackers/pickman/b.md:2", ".trackers/z-nile/a.md:1", "z-nile/skills/demo/c.md:1", Recovery} {
		if !strings.Contains(msg, s) {
			t.Fatalf("Refusal missing %q in %q", s, msg)
		}
	}

	// Marked fails closed when git grep exits with error (corrupt repo / bad dir).
	if _, err := Marked(ctx, t.TempDir(), env, folders); err == nil {
		t.Fatalf("expected Marked error outside git repo")
	}

	// Refusal skips plain non-git dir.
	if got := Refusal(ctx, t.TempDir(), cleanEnv(), "zn new"); got != "" {
		t.Fatalf("expected empty Refusal outside git repo, got %q", got)
	}
}
