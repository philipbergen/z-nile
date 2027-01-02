package dispatch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/store"
)

func reopenGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func reopenWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRoundStepReopenEpochAndPrompt(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(physBase, "origin.git")
	repo := filepath.Join(physBase, "main")
	reopenGit(t, physBase, "init", "-q", "-b", "main", repo)
	reopenWrite(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	reopenWrite(t, filepath.Join(repo, ".models.toml"),
		"[rounds]\ndesign = { easy = 1, normal = 2, risky = 3 }\n")

	issueDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "f0010")
	docPath := filepath.Join(issueDir, "f0010.md")
	reopenWrite(t, docPath, "---\nid: f0010\ntype: feature\ntitle: Reopen\nslug: reopen\nrisk: risky\ndesign: ready\n---\n")
	for _, n := range []string{"001", "002", "003"} {
		reopenWrite(t, filepath.Join(issueDir, "design-review-"+n+".md"), "### F1 [high] old\nVerdict: revise\n")
		reopenWrite(t, filepath.Join(issueDir, "design-refute-"+n+".md"), "- F1: fixed abc; consequences: none\n")
	}
	reopenGit(t, repo, "add", "-A")
	reopenGit(t, repo, "commit", "-qm", "ready with 3 legacy reviews")

	// Scope-decision reopen: ready -> draft without rework.md.
	reopenWrite(t, docPath, "---\nid: f0010\ntype: feature\ntitle: Reopen\nslug: reopen\nrisk: risky\ndesign: draft\n---\n")
	reopenGit(t, repo, "add", "-A")
	reopenGit(t, repo, "commit", "-qm", "reopen f0010")

	reopenGit(t, physBase, "clone", "--bare", "-q", repo, bare)
	reopenGit(t, repo, "remote", "add", "origin", bare)
	reopenGit(t, repo, "fetch", "-q", "origin", "main")

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tracker.Get("f0010")
	if err != nil {
		t.Fatal(err)
	}

	d := &dispatcher{
		ctx:   context.Background(),
		env:   guardutil.Env{RepoRoot: repo, Environ: os.Environ(), Stdout: &strings.Builder{}, Stderr: &strings.Builder{}}.Normalized(),
		deps:  (Deps{}).withDefaults(),
		root:  repo,
		main:  repo,
		home:  filepath.Join(repo, ".cache", "dispatch"),
		locks: map[string]*os.File{},
	}
	t.Cleanup(d.end)
	r := &modelRun{
		dispatcher: d,
		step:       reviewStep,
		id:         "f0010",
		cwd:        repo,
		item:       item,
		opts:       options{mode: "design"},
	}

	step, err := r.roundStep(tracker)
	if err != nil {
		t.Fatalf("roundStep epoch round 1 failed: %v", err)
	}
	if step.Kind != "file" || step.Number != 4 || step.Max != 6 || r.minRound != 4 {
		t.Fatalf("epoch round 1 = (%+v, minRound=%d), want (file, 4, 6, minRound=4)", step, r.minRound)
	}
	p1 := dispatch.Prompt(dispatch.PromptInput{
		Step:      reviewStep,
		ID:        "f0010",
		Mode:      "design",
		SkillPath: "z-nile/skills/zz-review/SKILL.md",
		Worktree:  repo,
		StateDir:  filepath.Join(physBase, "state"),
		Round:     step.Number,
		MinRound:  r.minRound,
	})
	if strings.Contains(p1, "design-review-003.md") || strings.Contains(p1, "not round 1") {
		t.Fatalf("epoch round 1 prompt should omit stale LaterRule referencing design-review-003.md:\n%s", p1)
	}

	// Add round 4 review + refute; round 5 should be epoch round 2.
	reopenWrite(t, filepath.Join(issueDir, "design-review-004.md"), "### F1 [high] r4\nVerdict: revise\n")
	reopenWrite(t, filepath.Join(issueDir, "design-refute-004.md"), "- F1: fixed def; consequences: none\n")
	step2, err := r.roundStep(tracker)
	if err != nil {
		t.Fatalf("roundStep epoch round 2 failed: %v", err)
	}
	if step2.Kind != "file" || step2.Number != 5 || step2.Max != 6 || r.minRound != 4 {
		t.Fatalf("epoch round 2 = (%+v, minRound=%d), want (file, 5, 6, minRound=4)", step2, r.minRound)
	}
	p2 := dispatch.Prompt(dispatch.PromptInput{
		Step:      reviewStep,
		ID:        "f0010",
		Mode:      "design",
		SkillPath: "z-nile/skills/zz-review/SKILL.md",
		Worktree:  repo,
		StateDir:  filepath.Join(physBase, "state"),
		Round:     step2.Number,
		MinRound:  r.minRound,
	})
	if !strings.Contains(p2, "This is round 2, not round 1.") || !strings.Contains(p2, "design-review-004.md") {
		t.Fatalf("epoch round 2 prompt missing relative round 2 framing:\n%s", p2)
	}
}

func TestRoundStepCapVerificationAndEpochClose(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(physBase, "origin.git")
	repo := filepath.Join(physBase, "main")
	reopenGit(t, physBase, "init", "-q", "-b", "main", repo)
	reopenWrite(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	reopenWrite(t, filepath.Join(repo, ".models.toml"),
		"[rounds]\ndesign = { easy = 1, normal = 2, risky = 3 }\n")
	reopenWrite(t, filepath.Join(repo, "z-nile", "go", "internal", "cmd", "query", "rounds.go"), "package query\n")

	issueDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "f0020")
	reopenWrite(t, filepath.Join(issueDir, "f0020.md"),
		"---\nid: f0020\ntype: feature\ntitle: Cap\nslug: cap\nrisk: normal\nsize: 40\ndesign: draft\nidea: challenged\n---\n\n"+
			"# f0020: Cap\n\n## Problem\n- Fixture.\n\n## Non-goals\n- None.\n\n## Solution\n- Fixture.\n\n"+
			"## Steelman\nPremise: none.\nSimpler: none.\n\n## Design\n- Concrete.\n\n"+
			"### Touched modules\n- `z-nile/go/internal/cmd/query/rounds.go`\n\n### Affected specs\n- none\n\n"+
			"## Unknowns & experiments\n- E1 (reasoned): ok.\n\n## Regression guard\nOverrides: none\n\n"+
			"## Test plan\n- none\n\n## Acceptance criteria\n\n### Checked\n- AC1: Fixture.\n\n### Judged\n### Observed\n\n"+
			"## Implementation steps\n- Step 1.\n\n## Verification log\n\n## Open to the human\nnone\n")
	reopenWrite(t, filepath.Join(issueDir, "check.sh"),
		"#!/usr/bin/env bash\nsource \"$(git -C \"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: fixture\" true\nfinish\n")
	for _, n := range []string{"001", "002"} {
		reopenWrite(t, filepath.Join(issueDir, "design-review-"+n+".md"), "### F1 [high] Bad\nVerdict: changes\n")
		reopenWrite(t, filepath.Join(issueDir, "design-refute-"+n+".md"), "- F1: fixed abc; consequences: none\n")
	}
	reopenGit(t, repo, "add", "-A")
	reopenGit(t, repo, "commit", "-qm", "seed cap issue")
	reopenGit(t, physBase, "clone", "--bare", "-q", repo, bare)
	reopenGit(t, repo, "remote", "add", "origin", bare)
	reopenGit(t, repo, "fetch", "-q", "origin", "main")

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tracker.Get("f0020")
	if err != nil {
		t.Fatal(err)
	}

	d := &dispatcher{
		ctx:   context.Background(),
		env:   guardutil.Env{RepoRoot: repo, Environ: os.Environ(), Stdout: &strings.Builder{}, Stderr: &strings.Builder{}}.Normalized(),
		deps:  (Deps{}).withDefaults(),
		root:  repo,
		main:  repo,
		home:  filepath.Join(repo, ".cache", "dispatch"),
		locks: map[string]*os.File{},
	}
	t.Cleanup(d.end)
	r := &modelRun{
		dispatcher: d,
		step:       reviewStep,
		id:         "f0020",
		cwd:        repo,
		item:       item,
		opts:       options{mode: "design"},
	}

	// At exact cap 2 with all-fixed refute and green readiness, round 3 of 3 is granted.
	step, err := r.roundStep(tracker)
	if err != nil {
		t.Fatalf("roundStep cap verification failed: %v", err)
	}
	if step.Kind != "file" || step.Number != 3 || step.Max != 3 {
		t.Fatalf("cap verification = %+v, want (file, 3, 3)", step)
	}

	// After round 3 returns Verdict: changes and is fixed, epoch closes (settled at 3).
	reopenWrite(t, filepath.Join(issueDir, "design-review-003.md"), "### F1 [high] Still bad\nVerdict: changes\n")
	reopenWrite(t, filepath.Join(issueDir, "design-refute-003.md"), "- F1: fixed def; consequences: none\n")
	stepAfter, err := r.roundStep(tracker)
	if err != nil {
		t.Fatalf("roundStep after N+1 failed: %v", err)
	}
	if stepAfter.Kind != "settled" || stepAfter.Number != 3 {
		t.Fatalf("after N+1 = %+v, want (settled, 3)", stepAfter)
	}
}
