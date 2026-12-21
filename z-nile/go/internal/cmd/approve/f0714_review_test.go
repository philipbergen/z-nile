package approve

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestCollectLandFactRejectsPostApprovalGuessDrift(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	wt := filepath.Join(root, ".worktree", "R0010")
	env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
		if gerr != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(dir, rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	const (
		raftDir  = ".trackers/z-nile/rafts/active/R0010"
		issueDir = ".trackers/z-nile/issues/active/f0010"
	)
	write(root, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(root, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(root, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\npurpose = \"Speed.\"\n")
	write(root, raftDir+"/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: One\nslug: one\nsingle: true\nissues: [f0010]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# R0010\n")
	write(root, issueDir+"/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: pre-code\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0010\n\n## Problem\nOne.\n\n## Solution\nOne.\n\n## Design\nOne.\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- Unit test.\n")
	write(root, issueDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tr.Get("f0010")
	if err != nil {
		t.Fatal(err)
	}
	parts, _, err := query.CollectContract(root, tr.Registry, *item)
	if err != nil {
		t.Fatal(err)
	}
	hash := query.HashContract(parts)
	encoded, err := query.EncodePartHashes(query.PartHashes(parts))
	if err != nil {
		t.Fatal(err)
	}
	write(root, issueDir+"/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-19T20:00:00Z\thuman:Pat\t"+hash+"\t"+encoded+"\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "tracker: ready R0010 One")
	runGit(root, "push", "-qu", "origin", "main")

	runGit(root, "worktree", "add", "-q", "-b", "R0010/1/f0010", wt, "origin/main")
	runGit(wt, "config", "user.name", gittest.Name)
	runGit(wt, "config", "user.email", gittest.Email)
	write(wt, "src.txt", "hello\n")
	write(wt, issueDir+"/guesses.md",
		"# guesses\n- G1 (build, 2026-12-19): choice? Chose: option A Why: fastest.\n")
	runGit(wt, "add", "-A")
	runGit(wt, "commit", "-qm", "f0010: One")
	write(wt, raftDir+"/final-review-001.md", "# Review 001: R0010 (final mode)\n\nVerdict: approve\n")
	runGit(wt, "add", "-A")
	runGit(wt, "commit", "-qm", "R0010: final-review-001")
	runGit(wt, "push", "-qu", "origin", "R0010/1/f0010")

	fact := CollectLandFact(context.Background(), guardutil.Env{RepoRoot: wt, Environ: env}, wt, "R0010", false)
	if fact.AllApproved {
		t.Fatalf("expected AllApproved=false after post-approval guess drift, got %+v", fact)
	}
}

func TestCollapsedRaftModeReadsFinalReviewFromWorktreeAndOrigin(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	wt := filepath.Join(root, ".worktree", "R0010")
	env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
		if gerr != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(dir, rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	const (
		raftDir  = ".trackers/z-nile/rafts/active/R0010"
		issueDir = ".trackers/z-nile/issues/active/f0010"
	)
	doc := "---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: auto\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0010\n\n## Problem\nOne.\n\n## Solution\nOne.\n\n## Design\nOne.\n"
	write(root, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(root, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(root, raftDir+"/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: One\nslug: one\nsingle: true\nissues: [f0010]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# R0010\n")
	write(root, issueDir+"/f0010.md", doc)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "tracker: ready R0010 One")
	runGit(root, "push", "-qu", "origin", "main")

	// Put final-review-001.md with Approval: both ONLY in .worktree/R0010 (absent from main).
	runGit(root, "worktree", "add", "-q", "-b", "R0010/1/f0010", wt, "origin/main")
	runGit(wt, "config", "user.name", gittest.Name)
	runGit(wt, "config", "user.email", gittest.Email)
	write(wt, "src.txt", "hello\n")
	write(wt, raftDir+"/final-review-001.md", "# Review 001: R0010 (final mode)\n\nApproval: both\n\nVerdict: approve\n")
	runGit(wt, "add", "-A")
	runGit(wt, "commit", "-qm", "f0010: One")
	runGit(wt, "push", "-qu", "origin", "R0010/1/f0010")

	r, err := newReader(context.Background(), guardutil.Env{RepoRoot: root, Environ: env})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.collapsedRaftMode(tr, "R0010", "f0010", doc); got != "both" {
		t.Fatalf("expected collapsedRaftMode from main to see final-review Approval: both in .worktree/R0010, got %q", got)
	}

	// Remove the local worktree: main must still read Approval: both from origin/R0010/1/f0010.
	runGit(root, "worktree", "remove", "--force", wt)
	r2, err := newReader(context.Background(), guardutil.Env{RepoRoot: root, Environ: env})
	if err != nil {
		t.Fatal(err)
	}
	if got := r2.collapsedRaftMode(tr, "R0010", "f0010", doc); got != "both" {
		t.Fatalf("expected collapsedRaftMode from main to see final-review Approval: both on origin/R0010/1/f0010, got %q", got)
	}
}

func TestApplyRaftApproveRefusesStaleHash(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "main")
	env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
		if gerr != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(".trackers/z-nile/rafts/R0010/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: Pair\nslug: pair\nsingle: false\nissues: [f0010, f0011]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-19\nstatus: prepared-a-b-c\n---\n\n# R0010\n")
	write(".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: pre-code\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: prepared-a-b-c\n---\n\n# f0010\n\n## Problem\nOne.\n\n## Solution\nOne.\n\n## Design\nOne.\n")
	write(".trackers/z-nile/issues/f0011/f0011.md",
		"---\nid: f0011\ntype: feature\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: post-code\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: prepared-a-b-c\n---\n\n# f0011\n\n## Problem\nTwo.\n\n## Solution\nTwo.\n\n## Design\nTwo.\n")
	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "seed")
	runGit(root, "update-ref", "refs/remotes/origin/main", "HEAD")

	var out, errBuf bytes.Buffer
	a := &applier{
		command: &command{
			ctx: context.Background(),
			env: guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf},
		},
		run:  "run-1",
		root: root,
		top:  root,
		queue: []QueueRow{
			{ID: "f0010", Place: "origin/main", Hash: "deadbeef0001", State: "waits", Parts: "design=deadbeef0001", Why: "no approval (0 guesses)"},
			{ID: "f0011", Place: "origin/main", Hash: "deadbeef0002", State: "waits", Parts: "design=deadbeef0002", Why: "no approval (0 guesses)"},
		},
		reworked: make(map[string]bool),
	}
	r := Ruling{Ticket: "R0010", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}
	if err := a.applyRaftApprove(r); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(errBuf.String(), "contract changed since the walkthrough") {
		t.Fatalf("expected stale-hash refusal warning, got out=%q err=%q", out.String(), errBuf.String())
	}
	if len(a.done) != 0 {
		t.Fatalf("stale raft approve must not record applied row: %+v", a.done)
	}
}
