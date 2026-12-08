--!strict
-- c0520 AC4: z-nile/go/internal/gitx and z-nile/go/internal/publish implement plumbing commits (mktree,
-- commit-tree, update-ref without touching index or HEAD), worktree add/list/remove/prune, and origin/main
-- CAS push/retry for allowed tracker paths.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local GITX_ACCEPTANCE_GO = [==[
package gitx_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gitx"
)

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v\nstdout:\n%s\nstderr:\n%s", args, dir, err, out, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func TestC0520GitxPlumbingAndWorktrees(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	repo := t.TempDir()
	mustGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "keep.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "sub/drop.txt"), []byte("gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "-c", "user.name=c0520-test", "-c", "user.email=c0520-test@example.invalid", "commit", "-qm", "seed")
	headBefore := mustGit(t, repo, "rev-parse", "HEAD")

	// Dirty index and working tree that PlumbingCommit must leave untouched
	if err := os.WriteFile(filepath.Join(repo, "staged.txt"), []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "add", "staged.txt")
	if err := os.WriteFile(filepath.Join(repo, "keep.txt"), []byte("dirty-wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sha, err := gitx.PlumbingCommit(ctx, repo, []gitx.TreeChange{
		{Path: "dir/new.txt", Content: []byte("added\n"), Mode: "100644"},
		{Path: "dir/run.sh", Content: []byte("#!/bin/sh\n"), Mode: "100755"},
		{Path: "sub/drop.txt", Delete: true},
	}, gitx.CommitOptions{
		Parent:      headBefore,
		Message:     "plumbing test commit",
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
		UpdateRef:   "refs/zn/plumbing",
	})
	if err != nil {
		t.Fatalf("PlumbingCommit: %v", err)
	}
	if sha == "" || sha == headBefore {
		t.Fatalf("unexpected commit sha %q", sha)
	}
	if got := mustGit(t, repo, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("HEAD changed from %s to %s", headBefore, got)
	}
	if got := mustGit(t, repo, "rev-parse", "refs/zn/plumbing"); got != sha {
		t.Fatalf("refs/zn/plumbing = %s, want %s", got, sha)
	}
	if got := mustGit(t, repo, "show", sha+":dir/new.txt"); got != "added" {
		t.Fatalf("dir/new.txt = %q", got)
	}
	if got := mustGit(t, repo, "ls-tree", sha, "dir/run.sh"); !strings.HasPrefix(got, "100755 blob ") {
		t.Fatalf("dir/run.sh mode = %q", got)
	}
	if got := mustGit(t, repo, "ls-tree", "-t", "-r", "--name-only", sha); strings.Contains(got, "drop.txt") || strings.Contains(got, "staged.txt") || strings.Contains(got, "\nsub\n") || strings.HasPrefix(got, "sub\n") || strings.HasSuffix(got, "\nsub") || got == "sub" {
		t.Fatalf("unexpected files or unpruned empty subtree in plumbing tree:\n%s", got)
	}
	mustGit(t, repo, "fsck", "--full")
	// Verify staged index and dirty working tree are completely untouched
	if cached := mustGit(t, repo, "diff", "--cached", "--name-only"); cached != "staged.txt" {
		t.Fatalf("index changed: %q", cached)
	}
	if wt, err := os.ReadFile(filepath.Join(repo, "keep.txt")); err != nil || string(wt) != "dirty-wt\n" {
		t.Fatalf("working tree changed: %q, %v", string(wt), err)
	}

	// Initial/orphan PlumbingCommit (Parent == "", empty baseTree)
	orphanSHA, err := gitx.PlumbingCommit(ctx, repo, []gitx.TreeChange{
		{Path: "init/hello.txt", Content: []byte("orphan\n"), Mode: "100644"},
	}, gitx.CommitOptions{
		Message:     "orphan initial commit",
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
		UpdateRef:   "refs/zn/orphan",
		OldRefOID:   gitx.ZeroOID,
	})
	if err != nil || orphanSHA == "" {
		t.Fatalf("orphan PlumbingCommit failed: sha=%q err=%v", orphanSHA, err)
	}
	if cat := mustGit(t, repo, "cat-file", "-p", orphanSHA); strings.Contains(cat, "\nparent ") {
		t.Fatalf("orphan commit unexpectedly has parent:\n%s", cat)
	}
	if got := mustGit(t, repo, "show", orphanSHA+":init/hello.txt"); got != "orphan" {
		t.Fatalf("orphan file = %q", got)
	}

	// File-vs-directory conflict refused (keep.txt is a blob in headBefore)
	if _, err := gitx.PlumbingCommit(ctx, repo, []gitx.TreeChange{
		{Path: "keep.txt/nested", Content: []byte("bad\n")},
	}, gitx.CommitOptions{
		Parent:      headBefore,
		Message:     "file-vs-dir",
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
	}); err == nil {
		t.Fatal("PlumbingCommit accepted file-vs-directory path conflict")
	}

	// CAS UpdateRef fails on wrong oldSHA; PlumbingCommit CAS via OldRefOID also refuses existing ref
	if err := gitx.UpdateRef(ctx, repo, "refs/zn/plumbing", headBefore, gitx.ZeroOID); err == nil {
		t.Fatal("UpdateRef with stale oldSHA succeeded, want error")
	}
	if _, err := gitx.PlumbingCommit(ctx, repo, []gitx.TreeChange{
		{Path: "dir/cas.txt", Content: []byte("cas\n")},
	}, gitx.CommitOptions{
		Parent:      headBefore,
		Message:     "cas conflict",
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
		UpdateRef:   "refs/zn/plumbing",
		OldRefOID:   gitx.ZeroOID,
	}); err == nil {
		t.Fatal("PlumbingCommit with stale OldRefOID succeeded, want error")
	}

	// Worktree add, list, remove, prune
	wt1 := filepath.Join(t.TempDir(), "wt-branch")
	wt2 := filepath.Join(t.TempDir(), "wt-detach")
	if err := gitx.WorktreeAdd(ctx, repo, gitx.WorktreeAddOptions{
		Path:         wt1,
		Branch:       "feat-x",
		CreateBranch: true,
		StartPoint:   "main",
	}); err != nil {
		t.Fatalf("WorktreeAdd branch: %v", err)
	}
	if err := gitx.WorktreeAdd(ctx, repo, gitx.WorktreeAddOptions{
		Path:       wt2,
		StartPoint: "main",
		Detach:     true,
	}); err != nil {
		t.Fatalf("WorktreeAdd detach: %v", err)
	}
	list, err := gitx.WorktreeList(ctx, repo)
	if err != nil {
		t.Fatalf("WorktreeList: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("WorktreeList len = %d, want 3 (%+v)", len(list), list)
	}
	foundBranch, foundDetach := false, false
	for _, w := range list {
		if w.Branch == "feat-x" {
			foundBranch = true
		}
		if w.Detached {
			foundDetach = true
		}
	}
	if !foundBranch || !foundDetach {
		t.Fatalf("WorktreeList missing expected entries: %+v", list)
	}

	if err := gitx.WorktreeRemove(ctx, repo, wt1, false); err != nil {
		t.Fatalf("WorktreeRemove: %v", err)
	}
	if err := os.RemoveAll(wt2); err != nil {
		t.Fatal(err)
	}
	if err := gitx.WorktreePrune(ctx, repo); err != nil {
		t.Fatalf("WorktreePrune: %v", err)
	}
	listAfter, err := gitx.WorktreeList(ctx, repo)
	if err != nil || len(listAfter) != 1 {
		t.Fatalf("WorktreeList after remove+prune = %+v, err=%v (want 1)", listAfter, err)
	}
}
]==]

local PUBLISH_ACCEPTANCE_GO = [==[
package publish_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/frontmatter"
	"znile/internal/publish"
)

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v\nstdout:\n%s\nstderr:\n%s", args, dir, err, out, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestC0520PublishGuardsAndCASRetry(t *testing.T) {
	t.Setenv("ZN_PUBLISH_BROKER", "")
	t.Setenv("ZN_PUBLISH_TOKEN", "")
	roots := []string{".trackers/z-nile"}
	// Pure ItemPath and Allowed guard checks
	if id, rel, root, ok := publish.ItemPath(".trackers/z-nile/issues/c0010/c0010.md"); !ok || id != "c0010" || rel != "c0010.md" || root != ".trackers/z-nile" {
		t.Fatalf("ItemPath valid = %q %q %q %v", id, rel, root, ok)
	}
	for _, badItem := range []string{
		".trackers/z-nile/issues/c0010/.",
		".trackers/z-nile/issues/c0010/..",
		".trackers/z-nile/issues/c0010/sub/../c0010.md",
		".trackers/next/issues/c0010/c0010.md",
		".trackers/watch-passed/issues/c0010/c0010.md",
		".trackers/z-nile/rafts/c0010/c0010.md",
		".trackers/z-nile/issues/R0010/R0010.md",
		"/abs/.trackers/z-nile/issues/c0010/c0010.md",
	} {
		if _, _, _, ok := publish.ItemPath(badItem); ok {
			t.Errorf("ItemPath(%q) = true, want false", badItem)
		}
	}
	if !publish.Allowed(".trackers/next", roots, publish.CounterFile) {
		t.Fatal("Allowed(.trackers/next) = false")
	}
	if !publish.Allowed(".trackers/z-nile/issues/c0010/c0010.md", roots, publish.CounterFile) {
		t.Fatal("Allowed(issue doc) = false")
	}
	for _, bad := range []string{
		"z-nile/projects.toml",
		".trackers/z-nile/.models.toml",
		".trackers/other/issues/c0010/c0010.md",
		".trackers/z-nile/issues/c0010/notes.txt",
		".trackers/z-nile/issues/c0010/.",
		".trackers/z-nile/issues/c0010/..",
		".trackers/z-nile/rafts/c0010/c0010.md",
		".trackers/z-nile/rafts/R0010/spend.md",
		"z-nile/next",
		"../.trackers/next",
	} {
		if publish.Allowed(bad, roots, publish.CounterFile) {
			t.Errorf("Allowed(%q) = true, want false", bad)
		}
	}

	// Counter raise guard: initial creation, valid raise, decrease, tombstoned origin, leading zero
	if err := publish.ValidateCounterRaise("", false, "issue 1 alpha\nraft 1 alpha\n"); err != nil {
		t.Fatalf("ValidateCounterRaise initial: %v", err)
	}
	if err := publish.ValidateCounterRaise("issue 10 alpha\nraft 5 alpha\n", true, "issue 11 beta\nraft 5 beta\n"); err != nil {
		t.Fatalf("ValidateCounterRaise valid: %v", err)
	}
	if err := publish.ValidateCounterRaise("issue 10 alpha\nraft 5 alpha\n", true, "issue 9 beta\nraft 5 beta\n"); err == nil {
		t.Fatal("ValidateCounterRaise allowed decrease")
	}
	if err := publish.ValidateCounterRaise("moved to .trackers/next: tombstone\n", true, "issue 11 beta\nraft 5 beta\n"); err == nil {
		t.Fatal("ValidateCounterRaise allowed overwriting unparseable/tombstoned counter")
	}
	if err := publish.ValidateCounterRaise("issue 10 alpha\nraft 5 alpha\n", true, "issue 011 beta\nraft 5 beta\n"); err == nil {
		t.Fatal("ValidateCounterRaise allowed leading zero")
	}

	// RewriteCheckPaths
	rewritten := publish.RewriteCheckPaths(
		"check .trackers/z-nile/issues/c0010/check.sh and .trackers/z-nile/issues/c00100/x",
		map[string]string{"c0010": ".trackers/z-nile/issues/active/c0010"},
	)
	if !strings.Contains(rewritten, ".trackers/z-nile/issues/active/c0010/check.sh") || !strings.Contains(rewritten, "c00100/x") {
		t.Fatalf("RewriteCheckPaths = %q", rewritten)
	}

	// ValidateExistingEdit guard: status-only & exact close allowed; body/other-key/closed re-edit refused
	baseDoc := "---\nid: c0010\ntype: chore\nslug: alpha\nstatus: new-quiet-copper-falcon\n---\n\n# c0010\n"
	statusOnly := "---\nid: c0010\ntype: chore\nslug: alpha\nstatus: preparing-brisk-amber-otter\n---\n\n# c0010\n"
	validClose := "---\nid: c0010\ntype: chore\nslug: alpha\nstatus: closed-quiet-copper-falcon\nwont_do: superseded\n---\n\n# c0010\n"
	bodyEdit := "---\nid: c0010\ntype: chore\nslug: alpha\nstatus: preparing-brisk-amber-otter\n---\n\n# tampered\n"
	titleEdit := "---\nid: c0010\ntype: chore\nslug: beta\nstatus: preparing-brisk-amber-otter\n---\n\n# c0010\n"
	if err := publish.ValidateExistingEdit("c0010", baseDoc, statusOnly); err != nil {
		t.Fatalf("ValidateExistingEdit status-only: %v", err)
	}
	if err := publish.ValidateExistingEdit("c0010", baseDoc, validClose); err != nil {
		t.Fatalf("ValidateExistingEdit valid close: %v", err)
	}
	if err := publish.ValidateExistingEdit("c0010", validClose, statusOnly); err == nil {
		t.Fatal("ValidateExistingEdit allowed editing a closed doc")
	}
	if err := publish.ValidateExistingEdit("c0010", baseDoc, bodyEdit); err == nil {
		t.Fatal("ValidateExistingEdit allowed body edit")
	}
	if err := publish.ValidateExistingEdit("c0010", baseDoc, titleEdit); err == nil {
		t.Fatal("ValidateExistingEdit allowed non-status frontmatter edit")
	}
	if err := publish.ValidateMovedEdit("c0010", baseDoc, statusOnly); err != nil {
		t.Fatalf("ValidateMovedEdit status-only: %v", err)
	}
	if err := publish.ValidateMovedEdit("c0010", baseDoc, validClose); err == nil {
		t.Fatal("ValidateMovedEdit allowed move-time close")
	}

	// ValidateChanges refusals: CR, existing check.sh rewrite, unconfigured metadata writes (fail closed),
	// move-time close, partial move, done/ move, mismatched move mode
	origFiles := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": baseDoc,
		".trackers/z-nile/issues/c0010/check.sh": "#!/usr/bin/env bash\n",
	}
	origModes := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": "100644",
		".trackers/z-nile/issues/c0010/check.sh": "100755",
	}
	origRead := func(p string) (string, bool, error) {
		v, ok := origFiles[p]
		return v, ok, nil
	}
	badChangeSets := []struct {
		name    string
		changes []publish.Change
	}{
		{"cr", []publish.Change{{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: statusOnly + "\r\n"}}},
		{"rewrite-check-sh", []publish.Change{{Path: ".trackers/z-nile/issues/c0010/check.sh", Content: "#!/usr/bin/env bash\necho hi\n"}}},
		{"unvalidated-provenance", []publish.Change{{Path: ".trackers/z-nile/issues/c0010/provenance.md", Content: "forged\n"}}},
		{"unvalidated-spend", []publish.Change{{Path: ".trackers/z-nile/issues/c0010/spend.md", Content: "forged\n"}}},
		{"unvalidated-rework", []publish.Change{{Path: ".trackers/z-nile/issues/c0010/rework.md", Content: "forged\n"}}},
		{"move-time-close", []publish.Change{
			{From: ".trackers/z-nile/issues/c0010/c0010.md", Path: ".trackers/z-nile/issues/active/c0010/c0010.md", Content: validClose},
			{From: ".trackers/z-nile/issues/c0010/check.sh", Path: ".trackers/z-nile/issues/active/c0010/check.sh", Content: origFiles[".trackers/z-nile/issues/c0010/check.sh"]},
		}},
		{"partial-move", []publish.Change{{From: ".trackers/z-nile/issues/c0010/c0010.md", Path: ".trackers/z-nile/issues/active/c0010/c0010.md", Content: statusOnly}}},
		{"done-move", []publish.Change{
			{From: ".trackers/z-nile/issues/c0010/c0010.md", Path: ".trackers/z-nile/issues/done/c0010/c0010.md", Content: statusOnly},
			{From: ".trackers/z-nile/issues/c0010/check.sh", Path: ".trackers/z-nile/issues/done/c0010/check.sh", Content: origFiles[".trackers/z-nile/issues/c0010/check.sh"]},
		}},
		{"mode-mismatch-move", []publish.Change{
			{From: ".trackers/z-nile/issues/c0010/c0010.md", Path: ".trackers/z-nile/issues/active/c0010/c0010.md", Content: statusOnly},
			{From: ".trackers/z-nile/issues/c0010/check.sh", Path: ".trackers/z-nile/issues/active/c0010/check.sh", Content: origFiles[".trackers/z-nile/issues/c0010/check.sh"], Mode: "100644"},
		}},
	}
	for _, tc := range badChangeSets {
		if err := publish.ValidateChanges(tc.changes, origModes, origRead, roots, publish.CounterFile, publish.GuardOptions{}); err == nil {
			t.Errorf("ValidateChanges(%s) succeeded, want error", tc.name)
		}
	}

	// End-to-end temporary bare origin + two clones for CAS conflict/retry + origin-only registry guard
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tmp := t.TempDir()
	bare := filepath.Join(tmp, "origin.git")
	work := filepath.Join(tmp, "work")
	peer := filepath.Join(tmp, "peer")
	mustGit(t, tmp, "init", "-q", "--bare", bare)
	mustGit(t, tmp, "init", "-q", "-b", "main", work)

	issueDoc := "---\nid: c0010\ntype: chore\nslug: alpha\nstatus: new-quiet-copper-falcon\n---\n\n# c0010\n"
	writeFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, work, ".trackers/next", "issue 11 alpha\nraft 2 alpha\n")
	writeFile(t, work, ".trackers/z-nile/issues/c0010/c0010.md", issueDoc)
	writeFile(t, work, ".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\n# .trackers/z-nile/issues/c0010\n")
	if err := os.Chmod(filepath.Join(work, ".trackers/z-nile/issues/c0010/check.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, work, "add", "-A")
	mustGit(t, work, "-c", "user.name=c0520-test", "-c", "user.email=c0520-test@example.invalid", "commit", "-qm", "seed")
	mustGit(t, work, "remote", "add", "origin", bare)
	mustGit(t, work, "push", "-qu", "origin", "main")
	mustGit(t, tmp, "clone", "-q", bare, peer)

	headBefore := mustGit(t, work, "rev-parse", "HEAD")

	// 1. Disallowed path refused before push (even if working tree widens projects.toml!)
	writeFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"rogue\"\nroot = \".trackers/rogue\"\n")
	_, err := publish.Commit(ctx, work, func(snap publish.Snapshot) ([]publish.Change, error) {
		return []publish.Change{{Path: ".trackers/rogue/issues/c0099/c0099.md", Content: "---\nid: c0099\nslug: r\n---\n"}}, nil
	}, func() string { return "tracker: rogue" }, publish.Options{
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
		RetryDelay:  5 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("publish accepted unregistered working-tree root")
	}

	// 2. CAS conflict + retry loop succeeds on attempt 2
	competed := false
	res, err := publish.Commit(ctx, work, func(snap publish.Snapshot) ([]publish.Change, error) {
		cur, ok, rerr := snap.Read(".trackers/z-nile/issues/c0010/c0010.md")
		if rerr != nil || !ok {
			t.Fatalf("snap.Read c0010: ok=%v err=%v", ok, rerr)
		}
		updated, serr := frontmatter.SetField(cur, "status", "preparing-brisk-amber-otter")
		if serr != nil {
			return nil, serr
		}
		return []publish.Change{{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: updated}}, nil
	}, func() string { return "tracker: c0010 preparing" }, publish.Options{
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
		RetryDelay:  10 * time.Millisecond,
		BeforePush: func(attempt int, _, _ string) {
			if attempt == 1 && !competed {
				competed = true
				writeFile(t, peer, ".trackers/next", "issue 12 beta\nraft 2 beta\n")
				mustGit(t, peer, "add", ".trackers/next")
				mustGit(t, peer, "-c", "user.name=c0520-peer", "-c", "user.email=c0520-peer@example.invalid", "commit", "-qm", "peer race")
				mustGit(t, peer, "push", "-q", "origin", "main")
			}
		},
	})
	if err != nil {
		t.Fatalf("CAS retry Commit failed: %v", err)
	}
	if res.Attempts != 2 || res.SHA == "" {
		t.Fatalf("CAS retry Result = %+v, want Attempts=2 and non-empty SHA", res)
	}
	// Caller's HEAD untouched
	if got := mustGit(t, work, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("caller HEAD changed during publish")
	}
	// Both peer's counter raise AND our status update are present on origin/main
	if got := mustGit(t, bare, "show", "main:.trackers/next"); !strings.Contains(got, "issue 12 beta") {
		t.Fatalf("peer commit lost on origin/main: %q", got)
	}
	if got := mustGit(t, bare, "show", "main:.trackers/z-nile/issues/c0010/c0010.md"); !strings.Contains(got, "preparing-brisk-amber-otter") {
		t.Fatalf("published status missing on origin/main: %q", got)
	}

	// 3. Whole-directory move to active/ with rewritten check.sh
	resMove, err := publish.Commit(ctx, work, func(snap publish.Snapshot) ([]publish.Change, error) {
		doc, ok, rerr := snap.Read(".trackers/z-nile/issues/c0010/c0010.md")
		if rerr != nil || !ok {
			t.Fatalf("read doc: %v", rerr)
		}
		chk, ok, rerr := snap.Read(".trackers/z-nile/issues/c0010/check.sh")
		if rerr != nil || !ok {
			t.Fatalf("read check.sh: %v", rerr)
		}
		docMoved, serr := frontmatter.SetField(doc, "status", "active-jolly-heron-lynx")
		if serr != nil {
			return nil, serr
		}
		chkMoved := publish.RewriteCheckPaths(chk, map[string]string{"c0010": ".trackers/z-nile/issues/active/c0010"})
		return []publish.Change{
			{From: ".trackers/z-nile/issues/c0010/c0010.md", Path: ".trackers/z-nile/issues/active/c0010/c0010.md", Content: docMoved},
			{From: ".trackers/z-nile/issues/c0010/check.sh", Path: ".trackers/z-nile/issues/active/c0010/check.sh", Content: chkMoved},
		}, nil
	}, func() string { return "tracker: move c0010 active" }, publish.Options{
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
		RetryDelay:  5 * time.Millisecond,
	})
	if err != nil || resMove.SHA == "" {
		t.Fatalf("move publish failed: %+v, %v", resMove, err)
	}
	if got := mustGit(t, bare, "show", "main:.trackers/z-nile/issues/active/c0010/check.sh"); !strings.Contains(got, ".trackers/z-nile/issues/active/c0010") {
		t.Fatalf("moved check.sh not rewritten: %q", got)
	}
	if got := mustGit(t, bare, "ls-tree", "main", ".trackers/z-nile/issues/active/c0010/check.sh"); !strings.HasPrefix(got, "100755 blob ") {
		t.Fatalf("moved check.sh mode not preserved: %q", got)
	}

	// 4. Idempotent no-op publish (identical tree) produces zero new commits/pushes
	mainBeforeNoop := mustGit(t, bare, "rev-parse", "main")
	resNoop, err := publish.Commit(ctx, work, func(snap publish.Snapshot) ([]publish.Change, error) {
		cur, ok, rerr := snap.Read(".trackers/z-nile/issues/active/c0010/c0010.md")
		if rerr != nil || !ok {
			t.Fatalf("read active doc: %v", rerr)
		}
		return []publish.Change{{Path: ".trackers/z-nile/issues/active/c0010/c0010.md", Content: cur}}, nil
	}, func() string { return "tracker: noop" }, publish.Options{
		AuthorName:  "c0520-test",
		AuthorEmail: "c0520-test@example.invalid",
	})
	if err != nil || resNoop.SHA != "" {
		t.Fatalf("idempotent no-op publish = %+v, err=%v (want empty SHA)", resNoop, err)
	}
	if got := mustGit(t, bare, "rev-parse", "main"); got != mainBeforeNoop {
		t.Fatalf("idempotent no-op moved origin/main from %s to %s", mainBeforeNoop, got)
	}

	// 5. ZN_PUBLISH_BROKER routing writes JSON request and reads broker response
	brokerDir := filepath.Join(tmp, "broker")
	if err := os.MkdirAll(brokerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	brokerDone := make(chan string, 1)
	go func() {
		defer close(brokerDone)
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			entries, _ := os.ReadDir(brokerDir)
			for _, e := range entries {
				if !strings.HasSuffix(e.Name(), ".req") {
					continue
				}
				reqPath := filepath.Join(brokerDir, e.Name())
				raw, rerr := os.ReadFile(reqPath)
				if rerr != nil {
					continue
				}
				var req struct {
					Token string `json:"token"`
					SHA   string `json:"sha"`
					Base  string `json:"base"`
				}
				_ = json.Unmarshal(raw, &req)
				_ = os.Remove(reqPath)
				okPush := req.Token == "tok-c0520" && req.SHA != "" && req.Base != ""
				if okPush {
					cmd := exec.Command("git", "push", "-q", "origin", req.SHA+":refs/heads/main")
					cmd.Dir = work
					if err := cmd.Run(); err != nil {
						okPush = false
					}
				}
				stem := strings.TrimSuffix(reqPath, ".req")
				resBytes, _ := json.Marshal(map[string]any{"ok": okPush, "message": "brokered"})
				_ = os.WriteFile(stem+".rtmp", resBytes, 0o644)
				_ = os.Rename(stem+".rtmp", stem+".res")
				brokerDone <- req.SHA
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	resBroker, err := publish.Commit(ctx, work, func(snap publish.Snapshot) ([]publish.Change, error) {
		return []publish.Change{{Path: ".trackers/next", Content: "issue 13 gamma\nraft 2 gamma\n"}}, nil
	}, func() string { return "tracker: brokered counter" }, publish.Options{
		AuthorName:    "c0520-test",
		AuthorEmail:   "c0520-test@example.invalid",
		BrokerDir:     brokerDir,
		BrokerToken:   "tok-c0520",
		BrokerTimeout: 10 * time.Second,
	})
	if err != nil || resBroker.SHA == "" {
		t.Fatalf("brokered publish failed: %+v, err=%v", resBroker, err)
	}
	gotBrokerSHA := <-brokerDone
	if gotBrokerSHA != resBroker.SHA {
		t.Fatalf("broker saw sha %q, Commit returned %q", gotBrokerSHA, resBroker.SHA)
	}
	if got := mustGit(t, bare, "show", "main:.trackers/next"); !strings.Contains(got, "issue 13 gamma") {
		t.Fatalf("brokered push missing on origin/main: %q", got)
	}
}
]==]

return t.spec("c0520 AC4 Go internal/gitx and internal/publish", function(it)
	it(
		"z-nile/go/internal/gitx and z-nile/go/internal/publish pass unit tests and black-box plumbing, worktree, allowed-path guard, and CAS push/retry checks",
		function()
			local top = checkout()
			local gitxSrc = `{top}/z-nile/go/internal/gitx`
			local pubSrc = `{top}/z-nile/go/internal/publish`
			t.expect(fs.isDir(gitxSrc)).toBe(true)
			t.expect(fs.isDir(pubSrc)).toBe(true)

			local function hasTest(dir: string): boolean
				for _, name in fs.readDir(dir) do
					if string.match(name, "_test%.go$") then
						return true
					end
				end
				return false
			end
			t.expect(hasTest(gitxSrc)).toBe(true)
			t.expect(hasTest(pubSrc)).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0520-gitx-publish`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			for _, pkg in { "./internal/gitx", "./internal/publish" } do
				local own = runGoTest(godir, env, { "-v", "-count=1", pkg })
				if not own.ok then
					error(`{pkg} unit tests failed:\n{own.stdout}\n{own.stderr}`, 2)
				end
				t.expect(string.find(own.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)
			end

			fs.writeFile(`{godir}/internal/gitx/c0520_acceptance_test.go`, GITX_ACCEPTANCE_GO)
			fs.writeFile(`{godir}/internal/publish/c0520_acceptance_test.go`, PUBLISH_ACCEPTANCE_GO)

			local accGitx =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0520", "./internal/gitx" })
			if not accGitx.ok then
				error(`gitx acceptance failed:\n{accGitx.stdout}\n{accGitx.stderr}`, 2)
			end
			t.expect(
				string.find(accGitx.stdout, "--- PASS: TestC0520GitxPlumbingAndWorktrees ", 1, true) ~= nil
			)
				.toBe(true)

			local accPub =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0520", "./internal/publish" })
			if not accPub.ok then
				error(`publish acceptance failed:\n{accPub.stdout}\n{accPub.stderr}`, 2)
			end
			t.expect(
				string.find(accPub.stdout, "--- PASS: TestC0520PublishGuardsAndCASRetry ", 1, true) ~= nil
			)
				.toBe(true)
		end
	)
end)
