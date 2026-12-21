package trackerindex_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"znile/internal/statebus"
	"znile/internal/trackerindex"
)

func TestWorktreeApprovalsLayerBuiltOrderAndRefsSigInvalidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := t.TempDir()
	gitDir := filepath.Join(repo, ".git")
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "config", "user.name", "Idx Tester")
	gitRun(t, repo, "config", "user.email", "idx@example.invalid")

	write := func(dir, rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(repo, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(repo, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\npurpose = \"Speed.\"\n")
	write(repo, ".trackers/z-nile/rafts/active/R0010/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: Pair\nslug: pair\nsingle: false\nissues: [f0010, f0011]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# R0010\n")
	write(repo, ".trackers/z-nile/issues/active/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: post-code\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0010\n\n## Problem\nOne.\n\n## Solution\nOne.\n\n## Design\nOne.\n")
	write(repo, ".trackers/z-nile/issues/active/f0011/f0011.md",
		"---\nid: f0011\ntype: feature\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: [f0010]\ntributary: velocity\nrisk: normal\napproval: post-code\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0011\n\n## Problem\nTwo.\n\n## Solution\nTwo.\n\n## Design\nTwo.\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "seed")
	gitRun(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")

	// Layer 1 has real code; layer 2 has ONLY `tracker: start` stacked on layer 1.
	wt := filepath.Join(repo, ".worktree", "R0010")
	gitRun(t, repo, "checkout", "-qb", "R0010/1/f0010")
	write(repo, "l1.txt", "layer 1\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "f0010: One")
	gitRun(t, repo, "checkout", "-q", "main")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "R0010/2/f0011", wt, "R0010/1/f0010")
	gitRun(t, wt, "config", "user.name", "Idx Tester")
	gitRun(t, wt, "config", "user.email", "idx@example.invalid")
	gitRun(t, wt, "commit", "--allow-empty", "-qm", "tracker: start R0010/2/f0011")

	idx := trackerindex.New(trackerindex.Config{
		RepoRoot:        repo,
		GitCommonDir:    gitDir,
		Bus:             &statebus.Bus{RepoRoot: repo},
		LostAfter:       900 * time.Second,
		LostRemoveAfter: 1800 * time.Second,
		Clock:           func() time.Time { return time.Unix(1_797_400_000, 0) },
	})
	snap1, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !snap1.Items["f0010"].Built {
		t.Fatalf("expected layer 1 f0010 to be Built=true")
	}
	if snap1.Items["f0011"].Built {
		t.Fatalf("expected layer 2 f0011 (only tracker: start on top of layer 1) to be Built=false")
	}

	// Now add a source-only commit on layer 2 (RefsSig changes, WorktreesSig/MainCommitSHA unchanged).
	write(wt, "l2.txt", "layer 2\n")
	gitRun(t, wt, "add", "-A")
	gitRun(t, wt, "commit", "-qm", "f0011: Two")
	snap2, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !snap2.Items["f0011"].Built {
		t.Fatalf("expected layer 2 f0011 to flip to Built=true after source-only commit")
	}
	if snap2.Items["f0011"].ApprovalWhy == "" || snap2.Items["f0011"].ApprovalWhy == "nothing to approve" {
		t.Fatalf("expected f0011 ApprovalWhy to refresh on Built transition, got %q", snap2.Items["f0011"].ApprovalWhy)
	}

	// Invalid worktree approval mode fails closed in WorktreeApprovals.
	write(wt, ".trackers/z-nile/issues/active/f0011/f0011.md",
		"---\nid: f0011\ntype: feature\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: [f0010]\ntributary: velocity\nrisk: normal\napproval: bogus\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0011\n\n## Problem\nTwo.\n\n## Solution\nTwo.\n\n## Design\nTwo.\n")
	snap3, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	foundBad := false
	for _, w := range snap3.WorktreeApprovals {
		if w.ID == "f0011" {
			foundBad = true
		}
	}
	if !foundBad {
		t.Fatalf("expected worktree f0011 with approval: bogus to fail closed in WorktreeApprovals, got %+v", snap3.WorktreeApprovals)
	}
}
