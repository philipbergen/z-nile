package gitx_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/gitx"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return gittest.Run(t, dir, gittest.Env(t), args...)
}

func TestPlumbingCommitAndRefCAS(t *testing.T) {
	t.Parallel()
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

	env := gittest.Env(t)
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
		Env:         env,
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
		Env:         env,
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
			Env:         env,
		}); err == nil {
			t.Errorf("badChanges[%d] succeeded, want error", i)
		}
	}
	if err := gitx.UpdateRef(ctx, repo, "refs/zn/test", head, gitx.ZeroOID); err == nil {
		t.Fatal("stale UpdateRef succeeded")
	}
}

func TestWorktreeOperationsAndParser(t *testing.T) {
	t.Parallel()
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

// threeWay makes a repository with a base commit and two branches off it: ours and theirs write files (path -> content).
func threeWay(t *testing.T, ours, theirs map[string]string) (repo, base, o, th string) {
	t.Helper()
	repo = t.TempDir()
	runGit(t, repo, "init", "-q", "-b", "main")
	write := func(files map[string]string) {
		for p, c := range files {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, p)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, p), []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runGit(t, repo, "add", "-A")
	}
	commit := func(msg string) string {
		runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", msg)
		return runGit(t, repo, "rev-parse", "HEAD")
	}
	write(map[string]string{"a.txt": "one\ntwo\nthree\n", "b.txt": "b\n"})
	base = commit("base")
	write(ours)
	o = commit("ours")
	runGit(t, repo, "switch", "-q", "--detach", base)
	write(theirs)
	th = commit("theirs")
	return repo, base, o, th
}

func TestParseMergeTreeOutput(t *testing.T) {
	t.Parallel()
	tree := strings.Repeat("a", 40)
	if r, err := gitx.ParseMergeTreeOutput([]byte(tree+"\x00"), 0, ""); err != nil || r.TreeOID != tree || r.Conflict || len(r.Conflicts) != 0 {
		t.Fatalf("clean: %+v %v", r, err)
	}
	r, err := gitx.ParseMergeTreeOutput([]byte(tree+"\x00a.txt\x00c.txt\x00\x00Auto-merging a.txt\x00"), 1, "")
	if err != nil || !r.Conflict || r.TreeOID != tree || !reflect.DeepEqual(r.Conflicts, []string{"a.txt", "c.txt"}) {
		t.Fatalf("conflict: %+v %v", r, err)
	}
	if _, err := gitx.ParseMergeTreeOutput(nil, 128, "fatal: bad object"); err == nil {
		t.Fatal("exit 128 must be an error")
	}
	if _, err := gitx.ParseMergeTreeOutput([]byte("not a tree\x00"), 0, ""); err == nil {
		t.Fatal("output without a tree must be an error")
	}
	if _, err := gitx.ParseMergeTreeOutput(nil, 129, "error: unknown option `write-tree'"); err == nil || !strings.Contains(err.Error(), gitx.MergeTreeFloor) {
		t.Fatalf("an old git must be the floor's refusal: %v", err)
	}
}

func TestMergeTreeWriteTree(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	env := gittest.Env(t)
	// clean: both sides change different files
	repo, base, o, th := threeWay(t, map[string]string{"c.txt": "c\n"}, map[string]string{"b.txt": "b2\n"})
	head := runGit(t, repo, "rev-parse", "HEAD")
	status := runGit(t, repo, "status", "--porcelain")
	r, err := gitx.MergeTreeWriteTreeEnv(ctx, repo, env, base, o, th)
	if err != nil {
		t.Fatalf("clean merge: %v", err)
	}
	names := runGit(t, repo, "ls-tree", "-r", "--name-only", r.TreeOID)
	if names != "a.txt\nb.txt\nc.txt" || runGit(t, repo, "show", r.TreeOID+":b.txt") != "b2" {
		t.Fatalf("merged tree: %s", names)
	}
	if runGit(t, repo, "rev-parse", "HEAD") != head || runGit(t, repo, "status", "--porcelain") != status {
		t.Fatal("merge-tree touched HEAD, the index or the working tree")
	}
	// conflict: both sides change the same line
	repo, base, o, th = threeWay(t, map[string]string{"a.txt": "one by o\ntwo\nthree\n"}, map[string]string{"a.txt": "one by t\ntwo\nthree\n"})
	r, err = gitx.MergeTreeWriteTreeEnv(ctx, repo, env, base, o, th)
	if !errors.Is(err, gitx.ErrMergeConflict) || !reflect.DeepEqual(r.Conflicts, []string{"a.txt"}) || r.TreeOID == "" {
		t.Fatalf("conflict: %+v %v", r, err)
	}
	// an object the store does not hold: an error that is not a conflict
	if _, err := gitx.MergeTreeWriteTreeEnv(ctx, repo, env, base, o, strings.Repeat("0", 39)+"1"); err == nil || errors.Is(err, gitx.ErrMergeConflict) {
		t.Fatalf("an unknown object must be an error, not a conflict: %v", err)
	}
	if _, err := gitx.MergeTreeWriteTreeEnv(ctx, repo, env, "HEAD", o, th); err == nil {
		t.Fatal("a name that is not an object id is refused")
	}
}

func TestCommitTreeParentsRoundTrip(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	env := gittest.Env(t)
	repo, _, o, th := threeWay(t, map[string]string{"c.txt": "c\n"}, map[string]string{"d.txt": "d\n"})
	tree := runGit(t, repo, "rev-parse", o+"^{tree}")
	who := gitx.CommitIdentity{AuthorName: "Ann Author", AuthorEmail: "ann@example.invalid", AuthorDate: "1700000000 +0100",
		CommitterName: "Cid Committer", CommitterEmail: "cid@example.invalid", CommitterDate: "1700000100 -0800"}
	msg := "R0001: bind c0001\n\nVerdict: approve\nTrace: x/trace.md\n"
	a, err := gitx.CommitTreeParentsEnv(ctx, repo, env, tree, []string{o, th}, msg, who)
	if err != nil {
		t.Fatal(err)
	}
	b, err := gitx.CommitTreeParentsEnv(ctx, repo, env, tree, []string{o, th}, msg, who)
	if err != nil || a != b {
		t.Fatalf("equal inputs give equal ids: %s %s %v", a, b, err)
	}
	m, err := gitx.ReadCommit(ctx, repo, env, a)
	if err != nil {
		t.Fatal(err)
	}
	if m.Tree != tree || !reflect.DeepEqual(m.Parents, []string{o, th}) || m.Message != msg || m.Identity != who {
		t.Fatalf("read back: %+v", m)
	}
	// the commit read back is written again as the same commit
	c, err := gitx.CommitTreeParentsEnv(ctx, repo, env, m.Tree, m.Parents, m.Message, m.Identity)
	if err != nil || c != a {
		t.Fatalf("a commit read and written again: %s, want %s (%v)", c, a, err)
	}
	if swapped, _ := gitx.CommitTreeParentsEnv(ctx, repo, env, tree, []string{th, o}, msg, who); swapped == a {
		t.Fatal("the parents' order is part of the commit")
	}
	if _, err := gitx.CommitTreeParentsEnv(ctx, repo, env, tree, []string{"main"}, msg, who); err == nil {
		t.Fatal("a parent that is not an object id is refused")
	}
	// CommitTreeEnv writes what `git commit-tree -m` writes
	env2 := gittest.Env(t, "GIT_AUTHOR_DATE=1700000000 +0000", "GIT_COMMITTER_DATE=1700000000 +0000",
		"GIT_AUTHOR_NAME=n", "GIT_AUTHOR_EMAIL=n@example.invalid", "GIT_COMMITTER_NAME=n", "GIT_COMMITTER_EMAIL=n@example.invalid")
	got, err := gitx.CommitTreeEnv(ctx, repo, env2, tree, o, "one line", "n", "n@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if want := gittest.Run(t, repo, env2, "commit-tree", tree, "-p", o, "-m", "one line"); got != want {
		t.Fatalf("CommitTreeEnv wrote %s, git commit-tree -m writes %s", got, want)
	}
}

func TestLsRemoteRef(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	env := gittest.Env(t)
	repo, _, o, _ := threeWay(t, map[string]string{"c.txt": "c\n"}, map[string]string{"d.txt": "d\n"})
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, filepath.Dir(bare), "init", "-q", "--bare", "-b", "main", bare)
	runGit(t, repo, "push", "-q", bare, o+":refs/heads/main")
	refsBefore := runGit(t, repo, "for-each-ref")
	got, err := gitx.LsRemoteRef(ctx, repo, env, bare, "refs/heads/main")
	if err != nil || got != o {
		t.Fatalf("ls-remote: %s %v, want %s", got, err, o)
	}
	if runGit(t, repo, "for-each-ref") != refsBefore {
		t.Fatal("ls-remote changed a local ref")
	}
	if _, err := gitx.LsRemoteRef(ctx, repo, env, bare, "refs/heads/nope"); err == nil {
		t.Fatal("a missing ref is an error")
	}
}
