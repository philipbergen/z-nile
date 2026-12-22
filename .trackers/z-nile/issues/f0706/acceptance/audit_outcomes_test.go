package audit

// f0706 AC5 (sequestered): ./zn audit (both filesystem RunAudit and in-memory GitTree.RunAudit) validates every
// registered project's <root>/outcomes.md through outcomes.Parse and reports error bad-outcomes on malformed files.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/outcomes"
)

func f0706AudPut(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestF0706AC5_AuditOutcomes(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	f0706AudPut(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	mergedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Unix()
	valid, err := outcomes.Append("", false, outcomes.Record{
		Merged:   strings.Repeat("c", 40),
		MergedAt: mergedAt,
		FiledAt:  mergedAt + 3600,
		Kind:     "post-merge-check",
		Ref:      "d0401",
		Risk:     "normal",
		Approval: "auto:unapproved",
		Flagged:  false,
		Summary:  "suite red",
	})
	if err != nil {
		t.Fatal(err)
	}
	f0706AudPut(t, repo, ".trackers/z-nile/outcomes.md", valid)
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "valid outcomes")

	for _, p := range RunAudit(context.Background(), repo, env) {
		if p.Code == "bad-outcomes" {
			t.Fatalf("unexpected bad-outcomes error on valid file: %+v", p)
		}
	}

	// Replace with malformed outcomes.md and verify both RunAudit and GitTree.RunAudit report bad-outcomes.
	f0706AudPut(t, repo, ".trackers/z-nile/outcomes.md", "# Outcomes\nnot a table\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "bad outcomes")

	hasBad := func(probs []Problem) bool {
		for _, p := range probs {
			if p.Level == "error" && p.Code == "bad-outcomes" && p.Path == ".trackers/z-nile/outcomes.md" {
				return true
			}
		}
		return false
	}
	if probs := RunAudit(context.Background(), repo, env); !hasBad(probs) {
		t.Fatalf("RunAudit missed bad-outcomes: %+v", probs)
	}
	gt, err := OpenTree(context.Background(), repo, env, "HEAD", NewTreeCache())
	if err != nil {
		t.Fatal(err)
	}
	if probs := gt.RunAudit(); !hasBad(probs) {
		t.Fatalf("GitTree.RunAudit missed bad-outcomes: %+v", probs)
	}
}
