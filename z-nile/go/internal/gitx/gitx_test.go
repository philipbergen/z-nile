package gitx_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gitx"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\nstdout: %s\nstderr: %s", args, err, out, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func TestPlumbingCommitAndRefCAS(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	repo := t.TempDir()
	runGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "old/del.txt"), []byte("bye\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "init")
	head := runGit(t, repo, "rev-parse", "HEAD")

	// Dirty index and worktree
	if err := os.WriteFile(filepath.Join(repo, "staged.txt"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "staged.txt")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sha, err := gitx.PlumbingCommit(ctx, repo, []gitx.TreeChange{
		{Path: "dir/new.txt", Content: []byte("hello\n")},
		{Path: "dir/exec.sh", Content: []byte("#!/bin/sh\n"), Mode: "100755"},
		{Path: "old/del.txt", Delete: true},
	}, gitx.CommitOptions{
		Parent:      head,
		Message:     "plumbing commit",
		AuthorName:  "tester",
		AuthorEmail: "tester@example.invalid",
		UpdateRef:   "refs/zn/test",
		OldRefOID:   gitx.ZeroOID,
	})
	if err != nil {
		t.Fatalf("PlumbingCommit: %v", err)
	}
	if runGit(t, repo, "rev-parse", "HEAD") != head {
		t.Fatal("HEAD modified")
	}
	if runGit(t, repo, "rev-parse", "refs/zn/test") != sha {
		t.Fatal("ref not updated")
	}
	if runGit(t, repo, "diff", "--cached", "--name-only") != "staged.txt" {
		t.Fatal("index modified")
	}
	if b, _ := os.ReadFile(filepath.Join(repo, "a.txt")); string(b) != "dirty\n" {
		t.Fatal("worktree modified")
	}
	if ls := runGit(t, repo, "ls-tree", "-t", "-r", "--name-only", sha); strings.Contains(ls, "old") {
		t.Fatalf("empty subtree not pruned:\n%s", ls)
	}
	runGit(t, repo, "fsck", "--full")

	// Orphan commit
	orphan, err := gitx.PlumbingCommit(ctx, repo, []gitx.TreeChange{
		{Path: "root.txt", Content: []byte("orphan\n")},
	}, gitx.CommitOptions{
		Message:     "orphan",
		AuthorName:  "tester",
		AuthorEmail: "tester@example.invalid",
	})
	if err != nil || orphan == "" {
		t.Fatalf("orphan failed: %q %v", orphan, err)
	}

	// Refusals: bad paths, duplicate paths, bad mode, file-vs-dir, stale CAS
	badChanges := [][]gitx.TreeChange{
		{{Path: "", Content: []byte("x")}},
		{{Path: "/abs", Content: []byte("x")}},
		{{Path: "../up", Content: []byte("x")}},
		{{Path: ".git/config", Content: []byte("x")}},
		{{Path: "x", Content: []byte("1")}, {Path: "x", Content: []byte("2")}},
		{{Path: "x", Content: []byte("1"), Mode: "120000"}},
		{{Path: "a.txt/nested", Content: []byte("1")}},
		{{Path: "dir", Content: []byte("1")}, {Path: "dir/sub", Content: []byte("2")}},
	}
	for i, ch := range badChanges {
		if _, err := gitx.PlumbingCommit(ctx, repo, ch, gitx.CommitOptions{
			Parent:      head,
			Message:     "bad",
			AuthorName:  "tester",
			AuthorEmail: "tester@example.invalid",
		}); err == nil {
			t.Errorf("badChanges[%d] succeeded, want error", i)
		}
	}
	if err := gitx.UpdateRef(ctx, repo, "refs/zn/test", head, gitx.ZeroOID); err == nil {
		t.Fatal("stale UpdateRef succeeded")
	}
}

func TestWorktreeOperationsAndParser(t *testing.T) {
	parsed := gitx.ParseWorktreeList(strings.Join([]string{
		"worktree /repo",
		"HEAD 1111111111111111111111111111111111111111",
		"branch refs/heads/main",
		"",
		"worktree /repo/.worktree/d",
		"HEAD 2222222222222222222222222222222222222222",
		"detached",
		"prunable gitdir file points to non-existent location",
		"",
	}, "\n"))
	if len(parsed) != 2 || parsed[0].Branch != "main" || !parsed[1].Detached || !parsed[1].Prunable {
		t.Fatalf("ParseWorktreeList = %+v", parsed)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	repo := t.TempDir()
	runGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "f.txt")
	runGit(t, repo, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "init")

	wtBranch := filepath.Join(t.TempDir(), "wt-b")
	wtDetach := filepath.Join(t.TempDir(), "wt-d")
	if err := gitx.WorktreeAdd(ctx, repo, gitx.WorktreeAddOptions{
		Path:         wtBranch,
		Branch:       "feat",
		CreateBranch: true,
		StartPoint:   "main",
	}); err != nil {
		t.Fatalf("WorktreeAdd branch: %v", err)
	}
	if err := gitx.WorktreeAdd(ctx, repo, gitx.WorktreeAddOptions{
		Path:       wtDetach,
		StartPoint: "main",
		Detach:     true,
	}); err != nil {
		t.Fatalf("WorktreeAdd detach: %v", err)
	}
	list, err := gitx.WorktreeList(ctx, repo)
	if err != nil || len(list) != 3 {
		t.Fatalf("WorktreeList = %+v, %v", list, err)
	}
	if err := gitx.WorktreeRemove(ctx, repo, wtBranch, false); err != nil {
		t.Fatalf("WorktreeRemove: %v", err)
	}
	if err := os.RemoveAll(wtDetach); err != nil {
		t.Fatal(err)
	}
	if err := gitx.WorktreePrune(ctx, repo); err != nil {
		t.Fatalf("WorktreePrune: %v", err)
	}
	after, err := gitx.WorktreeList(ctx, repo)
	if err != nil || len(after) != 1 {
		t.Fatalf("WorktreeList after prune = %+v, %v", after, err)
	}
}
