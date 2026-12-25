package dream

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rules "znile/internal/dream"
	"znile/internal/modelstep"
)

func initArtifactRepo(t *testing.T) (repo, origin string, runGit func(dir string, args ...string) string) {
	t.Helper()
	realGit := os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		realGit = "git"
	}
	base := t.TempDir()
	origin = filepath.Join(base, "origin.git")
	repo = filepath.Join(base, "repo")
	runGit = func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(realGit, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "clone", "-q", origin, repo)
	runGit(repo, "config", "user.name", "T")
	runGit(repo, "config", "user.email", "t@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", ".")
	runGit(repo, "commit", "-q", "-m", "seed")
	runGit(repo, "push", "-q", "origin", "HEAD:main")
	return repo, origin, runGit
}

func TestCommitArtifactOrphanRerunAndRefusals(t *testing.T) {
	t.Parallel()
	repo, origin, runGit := initArtifactRepo(t)
	var stderr bytes.Buffer
	wall := 0.25
	r := &run{
		ctx:     context.Background(),
		root:    repo,
		environ: os.Environ(),
		stderr:  &stderr,
	}
	baseMetrics := rules.RunMetrics{
		When:    "2026-12-21T03:00:00Z",
		Subject: "dream 2026-12-21 (1d)",
		Minutes: 0.0,
		Records: 1,
		Wall:    &wall,
	}

	// First commit creates orphan root.
	sha1, err := r.commitArtifact("2026-12-21", "1d", "# line1\n# line2\n", baseMetrics)
	if err != nil {
		t.Fatalf("first commitArtifact: %v", err)
	}
	if len(sha1) == 0 {
		t.Fatal("empty short sha")
	}
	if parents := runGit(repo, "log", "-1", "--format=%P", rules.DreamLogRef); parents != "" {
		t.Fatalf("first commit has parents %q", parents)
	}
	if originTip := runGit(origin, "rev-parse", rules.DreamLogRef); originTip != runGit(repo, "rev-parse", rules.DreamLogRef) {
		t.Errorf("origin dream-log tip %s != local tip", originTip)
	}

	// Same-day rerun appends spend row and diffs lines.
	tip1 := runGit(repo, "rev-parse", rules.DreamLogRef)
	_, err = r.commitArtifact("2026-12-21", "1d", "# line1\n# line2-mod\n# line3\n", baseMetrics)
	if err != nil {
		t.Fatalf("second commitArtifact: %v", err)
	}
	if parent := runGit(repo, "log", "-1", "--format=%P", rules.DreamLogRef); parent != tip1 {
		t.Fatalf("second commit parent = %s, want %s", parent, tip1)
	}
	spendText := runGit(repo, "show", rules.DreamLogRef+":"+rules.DreamSpendPath)
	rows, err := rules.ParseSpendTSV(spendText)
	if err != nil {
		t.Fatalf("ParseSpendTSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}
	if rows[0].Added != 2 || rows[0].Removed != 0 {
		t.Errorf("row 0 diff = +%d -%d, want +2 -0", rows[0].Added, rows[0].Removed)
	}
	if rows[1].Added != 2 || rows[1].Removed != 1 {
		t.Errorf("row 1 diff = +%d -%d, want +2 -1", rows[1].Added, rows[1].Removed)
	}

	// Checked-out worktree refusal.
	wt := filepath.Join(t.TempDir(), "wt-dream")
	runGit(repo, "worktree", "add", "-q", wt, rules.DreamLogBranch)
	if _, err := r.commitArtifact("2026-12-21", "1d", "# nope\n", baseMetrics); err == nil || !strings.Contains(err.Error(), rules.DreamLogRef) {
		t.Errorf("checked-out refusal err = %v, want mention of %s", err, rules.DreamLogRef)
	}
	runGit(repo, "worktree", "remove", "-f", wt)

	// Offline push warning keeps local commit and returns nil error.
	hook := filepath.Join(origin, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho nope >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	tip2 := runGit(repo, "rev-parse", rules.DreamLogRef)
	stderr.Reset()
	if _, err := r.commitArtifact("2026-12-22", "1d", "# day2\n", baseMetrics); err != nil {
		t.Fatalf("offline push commitArtifact err = %v, want nil", err)
	}
	if !strings.Contains(stderr.String(), "dream: warning: could not push dream-log:") {
		t.Errorf("stderr = %q, want warning", stderr.String())
	}
	if runGit(repo, "rev-parse", rules.DreamLogRef) == tip2 {
		t.Error("expected local dream-log commit to be retained on push failure")
	}
}

func TestAuditCapturesMetricsEvenOnFailure(t *testing.T) {
	t.Parallel()
	repo, sha, _ := initDreamRepo(t, testModelsTOML)
	w := 1.5
	c := 0.25
	r := &run{
		ctx:     context.Background(),
		root:    repo,
		rev:     sha,
		tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
		environ: []string{"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin"},
		now:     time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC),
		driveFn: func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
			if req.Pricing != nil {
				t.Errorf("Pricing must be nil so cost_usd comes only from CLI stream")
			}
			return modelstep.Driven{
				Outcome: "error",
				Detail:  "boom",
				Attempts: []modelstep.Attempt{
					{Tokens: 42, CostUSD: 0.015, Wall: &w, CPU: &c},
				},
			}
		},
	}
	out := r.audit("claude", []string{"AGENTS.md"})
	if !strings.Contains(out, "doc audit skipped:") {
		t.Fatalf("expected skip output, got %q", out)
	}
	if !r.auditRan || r.auditTokens != 42 || r.auditCostUSD != 0.015 {
		t.Errorf("audit metrics not captured on failure: ran=%v tokens=%d cost=%f", r.auditRan, r.auditTokens, r.auditCostUSD)
	}
	if r.auditWall == nil || *r.auditWall != 1.5 || r.auditCPU == nil || *r.auditCPU != 0.25 {
		t.Errorf("audit wall/cpu not captured: wall=%v cpu=%v", r.auditWall, r.auditCPU)
	}
}
